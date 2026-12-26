package post

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"folio/internal/idgen"
)

const recentViewLimit = 20

//go:embed recent_views.lua
var recentViewsLua string

var recordView = redis.NewScript(recentViewsLua)

func recentKey(viewer uint64) string { return "post:recent:" + strconv.FormatUint(viewer, 10) }

// RecordView 将刚打开的笔记移到浏览记录首位。
func RecordView(ctx context.Context, rdb *redis.Client, viewer uint64, id idgen.ID) error {
	return recordView.Run(ctx, rdb, []string{recentKey(viewer)}, id.String(), recentViewLimit).Err()
}

// RecentPosts 按浏览顺序返回当前仍可见的已发布笔记。
func (s *Service) RecentPosts(ctx context.Context, rdb *redis.Client, viewer uint64) ([]*Post, error) {
	values, err := rdb.LRange(ctx, recentKey(viewer), 0, recentViewLimit-1).Result()
	if err != nil {
		return nil, fmt.Errorf("read recent views: %w", err)
	}
	posts := make([]*Post, 0, len(values))
	if len(values) == 0 {
		return posts, nil
	}
	ids := make([]idgen.ID, len(values))
	for i, value := range values {
		ids[i], err = idgen.Parse(value)
		if err != nil {
			return nil, fmt.Errorf("parse recent post: %w", err)
		}
	}
	query, args, err := sqlx.In("SELECT "+postColumns+` FROM posts WHERE id IN (?)
		AND deleted_at IS NULL AND hidden_at IS NULL AND (author_id = ? OR visibility = 'public')`, ids, viewer)
	if err != nil {
		return nil, err
	}
	var rows []Post
	if err := s.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("query recent posts: %w", err)
	}
	byID := make(map[idgen.ID]*Post, len(rows))
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
	}
	for _, id := range ids {
		if p := byID[id]; p != nil {
			posts = append(posts, p)
		}
	}
	return posts, nil
}
