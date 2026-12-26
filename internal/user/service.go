// Package user 管理用户账号：注册验证码、注册、密码登录、改密码与公开资料。
package user

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"folio/internal/infra"
)

// maxPasswordBytes 是密码的最大字节数：bcrypt 只接受 72 字节以内的输入。
// 按字节而不是字符计算，中文等多字节字符的密码也不会超出。
const maxPasswordBytes = 72

// Service 是用户模块的业务逻辑。
type Service struct {
	db  *sqlx.DB
	rdb *redis.Client
}

// NewService 创建用户服务。
func NewService(db *sqlx.DB, rdb *redis.Client) *Service {
	return &Service{db: db, rdb: rdb}
}

// SendCode 保存验证码，供已有的内部调用方使用。对外注册需要在回包前完成投递。
func (s *Service) SendCode(ctx context.Context, rawAccount string) error {
	_, _, err := s.issueCode(ctx, rawAccount)
	return err
}

func (s *Service) issueCode(ctx context.Context, rawAccount string) (string, string, error) {
	email, err := normalizeEmail(rawAccount)
	if err != nil {
		return "", "", err
	}
	code, err := randomCode()
	if err != nil {
		return "", "", err
	}
	if err = saveCode(ctx, s.rdb, email, code); err != nil {
		return "", "", err
	}
	return email, code, nil
}

// RegisterInput 是注册所需的信息。
type RegisterInput struct {
	Account  string
	Code     string
	Password string
	Nickname string
}

// Register 校验验证码后创建用户。
//
// 先查账号是否已注册：已注册时直接返回，不消耗验证码。这一步只是为了体验，
// 并发注册同一账号时真正兜底的是 users 表的唯一索引。
func (s *Service) Register(ctx context.Context, in RegisterInput) (*User, error) {
	email, err := normalizeEmail(in.Account)
	if err != nil {
		return nil, err
	}
	if len(in.Password) > maxPasswordBytes {
		return nil, ErrPasswordTooLong
	}

	_, err = findUserByEmail(ctx, s.db, email)
	switch {
	case err == nil:
		// 已注册
		return nil, ErrAccountTaken
	case errors.Is(err, ErrUserNotFound):
		// 未注册：继续
	default:
		return nil, err
	}

	if err := verifyCode(ctx, s.rdb, email, in.Code); err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	id, err := insertUser(ctx, s.db, email, string(hash), in.Nickname)
	if err != nil {
		return nil, err
	}
	return findUserByID(ctx, s.db, id)
}

// Authenticate 核对邮箱与密码，通过时返回用户（签发令牌由 auth 包负责）。
func (s *Service) Authenticate(ctx context.Context, rawAccount, password string) (*User, error) {
	email, err := normalizeEmail(rawAccount)
	if err != nil {
		return nil, err
	}
	u, err := findUserByEmail(ctx, s.db, email)
	if err != nil {
		return nil, err
	}

	if err := takeLoginAttempt(ctx, s.rdb, email); err != nil {
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, ErrLoginPassword
	}
	if err := resetLoginAttempts(ctx, s.rdb, email); err != nil {
		return nil, err
	}
	return u, nil
}

// ChangePassword 核对旧密码后把密码改成 newPassword。让其他设备下线由调用方（auth 包）负责。
//
// 旧密码输错与登录失败共用同一个计数：拿到 access token 的攻击者不能借这个接口无限次地猜旧密码。
// 旧密码错误返回 ErrWrongPassword，次数用完返回 ErrLoginLocked。
func (s *Service) ChangePassword(ctx context.Context, userID uint64, oldPassword, newPassword string) error {
	if len(newPassword) > maxPasswordBytes {
		return ErrPasswordTooLong
	}
	u, err := findUserByID(ctx, s.db, userID)
	if err != nil {
		return err
	}

	// 先记一次尝试再核对旧密码，理由同 Authenticate
	if err := takeLoginAttempt(ctx, s.rdb, u.Email); err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(oldPassword)); err != nil {
		return ErrWrongPassword
	}
	if err := resetLoginAttempts(ctx, s.rdb, u.Email); err != nil {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	return updatePasswordHash(ctx, s.db, userID, string(hash))
}

// Get 按 ID 返回用户，不存在时返回 ErrUserNotFound。
func (s *Service) Get(ctx context.Context, id uint64) (*User, error) {
	return findUserByID(ctx, s.db, id)
}

// GetMany 按 ids 的顺序返回存在的用户，不存在的跳过。一次查询，用于列表展示。
func (s *Service) GetMany(ctx context.Context, ids []uint64) ([]*User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := findUsersByIDs(ctx, s.db, ids)
	if err != nil {
		return nil, err
	}

	byID := make(map[uint64]*User, len(rows))
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
	}
	users := make([]*User, 0, len(ids))
	for _, id := range ids {
		if u, ok := byID[id]; ok {
			users = append(users, u)
		}
	}
	return users, nil
}

// ProfileUpdate 是要修改的资料字段，nil 表示不修改。
type ProfileUpdate struct {
	Nickname *string
	Avatar   *string
	Bio      *string
}

// UpdateProfile 修改用户自己的资料，返回修改后的用户。
// 先读出当前资料、合并要修改的字段，再整行写回：SQL 固定，不需要按字段拼接。
//
// 读出、合并、写回都在锁住这一行的事务里：同一个用户的两次并发修改（比如一次改昵称、一次改头像）排队执行，
// 后一次在前一次的结果上合并，不会互相覆盖（与笔记的元数据修改相同，design/03-post.md 第 9 节）。
func (s *Service) UpdateProfile(ctx context.Context, id uint64, upd ProfileUpdate) (*User, error) {
	var u *User
	err := infra.InTx(ctx, s.db, func(tx *sqlx.Tx) error {
		var err error
		u, err = lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if upd.Nickname != nil {
			u.Nickname = *upd.Nickname
		}
		if upd.Avatar != nil {
			u.Avatar = *upd.Avatar
		}
		if upd.Bio != nil {
			u.Bio = *upd.Bio
		}
		return updateProfile(ctx, tx, u)
	})
	if err != nil {
		return nil, err
	}
	return u, nil
}

// randomCode 生成 6 位数字验证码。用 crypto/rand 而不是 math/rand，验证码不能被预测。
func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generate verification code: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
