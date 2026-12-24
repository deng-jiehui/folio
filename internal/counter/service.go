// Package counter 从 MySQL 的笔记和关系表读取展示计数。
package counter

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"

	"folio/internal/idgen"
	"folio/internal/post"
)

// Service 按实体批量读取计数。
type Service struct{ db *sqlx.DB }

// NewService 创建计数服务。
func NewService(db *sqlx.DB) *Service { return &Service{db: db} }

// PostCounts 是一篇笔记的计数。
type PostCounts = post.Counts

// PostCounts 按笔记 ID 批量统计互动关系。
func (s *Service) PostCounts(ctx context.Context, ids []idgen.ID) (map[idgen.ID]PostCounts, error) {
	return post.ReadCounts(ctx, s.db, ids)
}

// UserCounts 是一个用户的计数。
type UserCounts struct {
	Followings    uint32 `json:"followings" db:"followings"`
	Followers     uint32 `json:"followers" db:"followers"`
	Posts         uint32 `json:"posts" db:"posts"`
	LikesReceived uint32 `json:"likes_received" db:"likes_received"`
	FavsReceived  uint32 `json:"favs_received" db:"favs_received"`
}

// UserCounts 查询关注、发布和获赞收藏计数。已删除笔记仍计入历史获得的互动。
func (s *Service) UserCounts(ctx context.Context, id uint64) (UserCounts, error) {
	var counts UserCounts
	err := s.db.GetContext(ctx, &counts, `SELECT
		(SELECT COUNT(*) FROM follows WHERE user_id = ?) AS followings,
		(SELECT COUNT(*) FROM follows WHERE followee_id = ?) AS followers,
		(SELECT COUNT(*) FROM posts WHERE author_id = ? AND deleted_at IS NULL) AS posts,
		(SELECT COUNT(*) FROM posts p JOIN post_likes l ON l.post_id = p.id
		 WHERE p.author_id = ? AND p.published_at IS NOT NULL) AS likes_received,
		(SELECT COUNT(*) FROM posts p JOIN post_favorites f ON f.post_id = p.id
		 WHERE p.author_id = ? AND p.published_at IS NOT NULL) AS favs_received`, id, id, id, id, id)
	if err != nil {
		return UserCounts{}, fmt.Errorf("query counts for user %d: %w", id, err)
	}
	return counts, nil
}
