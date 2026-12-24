// Package relation 管理关注关系，在同一张表中按两个方向查询。
package relation

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"folio/internal/ratelimit"
	"folio/internal/user"
)

// limitRule 是每个用户关注、取关操作合计的限流：最多连续 10 次，平均每秒 1 次。
var limitRule = ratelimit.Rule{Capacity: 10, Rate: 1}

// 业务错误。
var (
	ErrFollowSelf      = errors.New("cannot follow yourself")
	ErrTooManyRequests = errors.New("too many follow operations, slow down")
)

// Service 是关注关系的业务逻辑。
type Service struct {
	db    *sqlx.DB
	rdb   *redis.Client
	users *user.Service
}

// NewService 创建关注服务。
func NewService(db *sqlx.DB, rdb *redis.Client, users *user.Service) *Service {
	return &Service{db: db, rdb: rdb, users: users}
}

// Follow 让 userID 关注 targetID，返回关系是否真的发生了变化（已关注时为 false）。
//
// 被关注者不存在时返回 user.ErrUserNotFound。
func (s *Service) Follow(ctx context.Context, userID, targetID uint64) (bool, error) {
	if err := s.check(ctx, userID, targetID); err != nil {
		return false, err
	}
	if _, err := s.users.Get(ctx, targetID); err != nil {
		return false, err
	}

	return insertFollowing(ctx, s.db, userID, targetID)
}

// Unfollow 取消关注，返回关系是否真的发生了变化（本来就没关注时为 false）。
func (s *Service) Unfollow(ctx context.Context, userID, targetID uint64) (bool, error) {
	if err := s.check(ctx, userID, targetID); err != nil {
		return false, err
	}

	return deleteFollowing(ctx, s.db, userID, targetID)
}

// check 做关注、取关共同的前置检查：不能关注自己，以及限流。
func (s *Service) check(ctx context.Context, userID, targetID uint64) error {
	if userID == targetID {
		return ErrFollowSelf
	}
	allowed, err := ratelimit.Allow(ctx, s.rdb, "relation:"+strconv.FormatUint(userID, 10), limitRule)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrTooManyRequests
	}
	return nil
}

// Status 是两个用户之间的关注状态。
type Status struct {
	Following  bool `json:"following"`   // 我关注了对方
	FollowedBy bool `json:"followed_by"` // 对方关注了我
}

// Status 查询 userID 与 otherID 之间的关注状态，两个方向都查关注表（权威数据）。
func (s *Service) Status(ctx context.Context, userID, otherID uint64) (Status, error) {
	var followers []uint64
	err := s.db.SelectContext(ctx, &followers,
		`SELECT user_id FROM follows
		 WHERE (user_id = ? AND followee_id = ?) OR (user_id = ? AND followee_id = ?)`,
		userID, otherID, otherID, userID)
	if err != nil {
		return Status{}, fmt.Errorf("query relation %d<->%d: %w", userID, otherID, err)
	}

	var st Status
	for _, f := range followers {
		switch f {
		case userID:
			st.Following = true
		case otherID:
			st.FollowedBy = true
		}
	}
	return st, nil
}

// Followings 返回 userID 关注的人（按关注时间倒序的一页）与下一页的游标。
func (s *Service) Followings(ctx context.Context, userID uint64, cursor string, limit int) ([]uint64, string, error) {
	return s.page(ctx, followings, userID, cursor, limit)
}

// Followers 返回 userID 的粉丝（按关注时间倒序的一页）与下一页的游标。
func (s *Service) Followers(ctx context.Context, userID uint64, cursor string, limit int) ([]uint64, string, error) {
	return s.page(ctx, followers, userID, cursor, limit)
}
