package post

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jmoiron/sqlx"

	"folio/internal/idgen"
)

// FeedPosition 是公开笔记在时间线中的位置，按发布时间和 ID 倒序排列。
// 它同时用作游标：下一页从上一页最后一篇的位置之后开始。零值表示从头开始。
type FeedPosition struct {
	PublishedAt time.Time `db:"published_at"`
	ID          idgen.ID  `db:"id"`
}

// IsZero 判断是否为零值（第一页）。
func (p FeedPosition) IsZero() bool {
	return p.ID == (idgen.ID{})
}

const publicPositionsQuery = "SELECT id, published_at FROM posts WHERE deleted_at IS NULL AND hidden_at IS NULL AND visibility = 'public'"

// ListPublicPositions 返回已发布且公开的笔记中，排在 after 之后的最多 limit 篇的位置，以及后面是否还有。
// 查询走索引 (deleted_at, visibility, published_at, id) 的范围扫描。
func (s *Service) ListPublicPositions(ctx context.Context, after FeedPosition, limit int) ([]FeedPosition, bool, error) {
	return s.listPositions(ctx, publicPositionsQuery, nil, after, limit)
}

// ListAuthorPublicPositions 按首次发布时间和 ID 倒序返回指定作者的公开笔记位置。
func (s *Service) ListAuthorPublicPositions(ctx context.Context, authorID uint64, after FeedPosition, limit int) ([]FeedPosition, bool, error) {
	const query = publicPositionsQuery + " AND author_id = ?"
	return s.listPositions(ctx, query, []any{authorID}, after, limit)
}

func (s *Service) listPositions(ctx context.Context, query string, args []any, after FeedPosition, limit int) ([]FeedPosition, bool, error) {
	if !after.IsZero() {
		query += " AND (published_at < ? OR (published_at = ? AND id < ?))"
		args = append(args, after.PublishedAt, after.PublishedAt, after.ID)
	}
	query += " ORDER BY published_at DESC, id DESC LIMIT ?"
	// 多查一篇来判断还有没有下一页。
	var rows []FeedPosition
	if err := s.db.SelectContext(ctx, &rows, query, append(args, limit+1)...); err != nil {
		return nil, false, fmt.Errorf("query feed page: %w", err)
	}

	if len(rows) > limit {
		return rows[:limit], true, nil
	}
	return rows, false, nil
}

// PublicPosts 批量读取笔记，只返回已发布且公开的；其余（不存在、已删除、私密、管理员下架）不在结果中。
func (s *Service) PublicPosts(ctx context.Context, ids []idgen.ID) (map[idgen.ID]*Post, error) {
	if len(ids) == 0 {
		return map[idgen.ID]*Post{}, nil
	}
	query, args, err := sqlx.In("SELECT "+postColumns+
		" FROM posts WHERE id IN (?) AND deleted_at IS NULL AND hidden_at IS NULL AND visibility = 'public'", ids)
	if err != nil {
		return nil, fmt.Errorf("build posts query: %w", err)
	}

	var rows []Post
	if err := s.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("query posts: %w", err)
	}
	posts := make(map[idgen.ID]*Post, len(rows))
	for i := range rows {
		posts[rows[i].ID] = &rows[i]
	}
	return posts, nil
}

// IndexState 在一次查询中取到当前发布版本和访问状态，撤回时不传递任何正文。
// UUID 永不复用，彻底删除的主键用最高版本阻止迟到的旧任务重新写回。
func (s *Service) IndexState(ctx context.Context, id idgen.ID) (*Post, uint64, error) {
	p, err := getPost(ctx, s.db, "SELECT "+postColumns+" FROM posts WHERE id=?", id)
	if errors.Is(err, ErrPostNotFound) {
		return nil, math.MaxInt64, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if !p.public() {
		return nil, p.Revision, nil
	}
	return p, p.Revision, nil
}

// AuthorPosts 返回作者已发布的公开和私密笔记，按创建时间和 ID 倒序。
// 游标位置为零时从头查询，索引前两列限定作者和未删除状态。
func (s *Service) AuthorPosts(ctx context.Context, authorID uint64, before time.Time, beforeID idgen.ID, limit int) ([]*Post, error) {
	const base = "SELECT " + postColumns + " FROM posts WHERE author_id = ? AND deleted_at IS NULL"
	const order = " ORDER BY created_at DESC, id DESC LIMIT ?"

	var rows []Post
	var err error
	if before.IsZero() {
		err = s.db.SelectContext(ctx, &rows, base+order, authorID, limit)
	} else {
		err = s.db.SelectContext(ctx, &rows, base+" AND (created_at < ? OR (created_at = ? AND id < ?))"+order,
			authorID, before, before, beforeID, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("query posts of author %d: %w", authorID, err)
	}

	posts := make([]*Post, len(rows))
	for i := range rows {
		posts[i] = &rows[i]
	}
	return posts, nil
}

// DraftSummary 是草稿箱中的一条记录。修改稿保留原笔记的首次发布时间。
type DraftSummary struct {
	ID          idgen.ID   `db:"post_id" json:"id"`
	Title       string     `db:"title" json:"title"`
	Description string     `db:"description" json:"description"`
	Tags        Tags       `db:"tags" json:"tags"`
	CoverURL    string     `db:"cover_url" json:"cover_url"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
	PublishedAt *time.Time `db:"published_at" json:"published_at"`
}

// AuthorDrafts 只读当前作者的草稿，按最后保存时间和笔记 ID 倒序。
func (s *Service) AuthorDrafts(ctx context.Context, author uint64, before time.Time, id idgen.ID, limit int) ([]DraftSummary, error) {
	query := `SELECT d.post_id,d.title,d.description,d.tags,d.cover_url,d.updated_at,p.published_at
		FROM post_drafts d LEFT JOIN posts p ON p.id=d.post_id
		WHERE d.author_id=?`
	args := []any{author}
	if !before.IsZero() {
		query += ` AND (d.updated_at < ? OR (d.updated_at = ? AND d.post_id < ?))`
		args = append(args, before, before, id)
	}
	query += ` ORDER BY d.updated_at DESC,d.post_id DESC LIMIT ?`
	rows := make([]DraftSummary, 0, limit)
	if err := s.db.SelectContext(ctx, &rows, query, append(args, limit)...); err != nil {
		return nil, fmt.Errorf("query drafts of author %d: %w", author, err)
	}
	return rows, nil
}

// VisibleTags 按原排名返回仍属于至少一篇公开帖的标签，不信任 Redis 聚合的可见性。
// 一次查询核对有限的候选；精确匹配 JSON 字符串，大小写不混用。
func (s *Service) VisibleTags(ctx context.Context, tags []string) ([]string, error) {
	available := []string{}
	if len(tags) == 0 {
		return available, nil
	}
	raw, err := json.Marshal(tags)
	if err != nil {
		return nil, err
	}
	const q = `SELECT candidate.name FROM
		JSON_TABLE(?, '$[*]' COLUMNS (pos FOR ORDINALITY, name VARCHAR(80) PATH '$')) AS candidate
		WHERE EXISTS(SELECT 1 FROM posts p WHERE p.deleted_at IS NULL AND p.hidden_at IS NULL
			AND p.visibility='public' AND JSON_CONTAINS(p.tags,JSON_QUOTE(candidate.name)))
		ORDER BY candidate.pos`
	if err := s.db.SelectContext(ctx, &available, q, string(raw)); err != nil {
		return nil, fmt.Errorf("recheck public tags: %w", err)
	}
	return available, nil
}

// FavoritePost 包含收藏列表用的笔记和收藏时间。
type FavoritePost struct {
	Post
	FavoritedAt time.Time `db:"favorited_at"`
}

// ListFavoritePosts 按收藏时间和笔记 ID 倒序读取一页，并在分页前过滤不可见的笔记。
func (s *Service) ListFavoritePosts(ctx context.Context, viewerID uint64, before time.Time, beforeID idgen.ID, limit int) ([]FavoritePost, error) {
	query := "SELECT " + postColumns + `, f.created_at AS favorited_at
		FROM post_favorites f JOIN posts ON posts.id = f.post_id
		WHERE f.user_id = ? AND ` + interactionVisibility
	args := []any{viewerID, viewerID}
	if !before.IsZero() {
		query += " AND (f.created_at < ? OR (f.created_at = ? AND f.post_id < ?))"
		args = append(args, before, before, beforeID)
	}
	query += " ORDER BY f.created_at DESC, f.post_id DESC LIMIT ?"
	var rows []FavoritePost
	if err := s.db.SelectContext(ctx, &rows, query, append(args, limit)...); err != nil {
		return nil, fmt.Errorf("query favorite posts of user %d: %w", viewerID, err)
	}
	return rows, nil
}
