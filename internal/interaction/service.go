// Package interaction 保存用户与笔记之间的点赞和收藏关系。
package interaction

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"folio/internal/idgen"
	"folio/internal/post"
	"folio/internal/ratelimit"
)

var limitRule = ratelimit.Rule{Capacity: 20, Rate: 5}

// ErrTooManyRequests 表示操作太频繁，被限流。
var ErrTooManyRequests = errors.New("too many like or favorite operations, slow down")

type relationship string

const (
	like     relationship = "post_likes"
	favorite relationship = "post_favorites"
)

// Service 管理点赞和收藏的权威关系。
type Service struct {
	db  *sqlx.DB
	rdb *redis.Client
}

// NewService 创建点赞和收藏服务。
func NewService(db *sqlx.DB, rdb *redis.Client) *Service {
	return &Service{db: db, rdb: rdb}
}

// set 更新用户与笔记的关系，返回关系是否实际发生变化。
func (s *Service) set(ctx context.Context, userID uint64, postID idgen.ID, relation relationship, on bool) (bool, error) {
	allowed, err := ratelimit.Allow(ctx, s.rdb, "interaction:"+strconv.FormatUint(userID, 10), limitRule)
	if err != nil {
		return false, err
	}
	if !allowed {
		return false, ErrTooManyRequests
	}

	if !on {
		result, err := s.db.ExecContext(ctx, "DELETE FROM "+string(relation)+" WHERE user_id = ? AND post_id = ?", userID, postID)
		if err != nil {
			return false, fmt.Errorf("delete %s for user %d and post %s: %w", relation, userID, postID, err)
		}
		rows, err := result.RowsAffected()
		return rows > 0 && err == nil, err
	}

	if err := post.CheckInteraction(ctx, s.db, userID, postID); err != nil {
		return false, err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO "+string(relation)+" (user_id, post_id) VALUES (?, ?)", userID, postID)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("insert %s for user %d and post %s: %w", relation, userID, postID, err)
	}
	return true, nil
}

// State 是用户对一篇笔记的点赞和收藏状态。
type State struct {
	Liked bool `json:"liked"`
	Faved bool `json:"faved"`
}

// States 从 MySQL 批量读取用户对一页笔记的状态。
func (s *Service) States(ctx context.Context, userID uint64, postIDs []idgen.ID) (map[idgen.ID]State, error) {
	states := make(map[idgen.ID]State, len(postIDs))
	if len(postIDs) == 0 {
		return states, nil
	}
	query, args, err := sqlx.In(`SELECT post_id, 1 AS liked FROM post_likes WHERE user_id = ? AND post_id IN (?)
		UNION ALL
		SELECT post_id, 0 AS liked FROM post_favorites WHERE user_id = ? AND post_id IN (?)`, userID, postIDs, userID, postIDs)
	if err != nil {
		return nil, fmt.Errorf("build interaction query: %w", err)
	}
	var rows []struct {
		PostID idgen.ID `db:"post_id"`
		Liked  bool     `db:"liked"`
	}
	if err := s.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("get interaction states for user %d: %w", userID, err)
	}
	for _, row := range rows {
		state := states[row.PostID]
		state.Liked = state.Liked || row.Liked
		state.Faved = state.Faved || !row.Liked
		states[row.PostID] = state
	}
	return states, nil
}
