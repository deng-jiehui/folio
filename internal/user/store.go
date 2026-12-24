package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

// mysqlDuplicateEntry 是 MySQL「违反唯一约束」的错误码。
const mysqlDuplicateEntry = 1062

// User 对应 users 表的一行。
type User struct {
	ID           uint64    `db:"id"`
	Email        string    `db:"email"`
	PasswordHash string    `db:"password_hash"`
	Nickname     string    `db:"nickname"`
	Avatar       string    `db:"avatar"`
	Bio          string    `db:"bio"`
	CreatedAt    time.Time `db:"created_at"`
}

const userColumns = "id, email, password_hash, nickname, avatar, bio, created_at"

// insertUser 插入新用户并返回自增 ID。邮箱已被注册时返回 ErrAccountTaken。
func insertUser(ctx context.Context, db *sqlx.DB, email, passwordHash, nickname string) (uint64, error) {
	res, err := db.ExecContext(ctx,
		"INSERT INTO users (email, password_hash, nickname) VALUES (?, ?, ?)",
		email, passwordHash, nickname)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == mysqlDuplicateEntry {
			return 0, ErrAccountTaken
		}
		return 0, fmt.Errorf("insert user: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get inserted user id: %w", err)
	}
	return uint64(id), nil
}

// updateProfile 写回用户的昵称、头像与简介。
func updateProfile(ctx context.Context, db sqlx.ExecerContext, u *User) error {
	_, err := db.ExecContext(ctx,
		"UPDATE users SET nickname = ?, avatar = ?, bio = ? WHERE id = ?",
		u.Nickname, u.Avatar, u.Bio, u.ID)
	if err != nil {
		return fmt.Errorf("update user profile: %w", err)
	}
	return nil
}

// updatePasswordHash 写入用户的新密码哈希。
func updatePasswordHash(ctx context.Context, db *sqlx.DB, id uint64, passwordHash string) error {
	_, err := db.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, id)
	if err != nil {
		return fmt.Errorf("update user password: %w", err)
	}
	return nil
}

func findUserByEmail(ctx context.Context, db *sqlx.DB, email string) (*User, error) {
	return getUser(ctx, db, "SELECT "+userColumns+" FROM users WHERE email = ?", email)
}

// findUserByID 按 ID 查找用户，不存在时返回 ErrUserNotFound。
func findUserByID(ctx context.Context, db *sqlx.DB, id uint64) (*User, error) {
	return getUser(ctx, db, "SELECT "+userColumns+" FROM users WHERE id = ?", id)
}

// lockUser 在事务中按 ID 读出用户并锁住这一行（FOR UPDATE），直到事务结束。不存在时返回 ErrUserNotFound。
func lockUser(ctx context.Context, tx *sqlx.Tx, id uint64) (*User, error) {
	return getUser(ctx, tx, "SELECT "+userColumns+" FROM users WHERE id = ? FOR UPDATE", id)
}

// findUsersByIDs 批量查询用户，不存在的 ID 被忽略，返回的顺序不保证。
func findUsersByIDs(ctx context.Context, db *sqlx.DB, ids []uint64) ([]User, error) {
	query, args, err := sqlx.In("SELECT "+userColumns+" FROM users WHERE id IN (?)", ids)
	if err != nil {
		return nil, fmt.Errorf("build users query: %w", err)
	}
	var users []User
	if err := db.SelectContext(ctx, &users, query, args...); err != nil {
		return nil, fmt.Errorf("query users: %w", err)
	}
	return users, nil
}

func getUser(ctx context.Context, q sqlx.QueryerContext, query string, arg any) (*User, error) {
	var u User
	err := sqlx.GetContext(ctx, q, &u, query, arg)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}
	return &u, nil
}
