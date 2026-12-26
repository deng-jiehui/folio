package post

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"folio/internal/idgen"
	"folio/internal/infra"
)

// 笔记的状态。
const (
	statusDraft     = "draft"
	statusPublished = "published"
	statusDeleted   = "deleted"
)

// visibilityPublic 表示所有人可见；另一个取值 private 表示只有作者可见。
const visibilityPublic = "public"

// Post 表示发布版或作者当前编辑的内容。
type Post struct {
	ID          idgen.ID   `db:"id"`
	AuthorID    uint64     `db:"author_id"`
	Status      string     `db:"status"`
	Visibility  string     `db:"visibility"`
	Title       string     `db:"title"`
	Description string     `db:"description"`
	Tags        Tags       `db:"tags"`
	CoverURL    string     `db:"cover_url"`
	ContentKey  string     `db:"content_key"`
	ContentSize int64      `db:"content_size"`
	EditVersion uint64     `db:"edit_version"`
	Revision    uint64     `db:"revision"`
	Hidden      bool       `db:"hidden"`
	CreatedAt   time.Time  `db:"created_at"`
	PublishedAt *time.Time `db:"published_at"`
}

// Published 判断笔记是否处于已发布状态。
func (p *Post) Published() bool {
	return p.Status == statusPublished
}

// Tags 是标签列表，在数据库中存为 JSON 数组。
type Tags []string

// Value 把标签编码为 JSON 写入数据库；nil 写成空数组。
func (t Tags) Value() (driver.Value, error) {
	if t == nil {
		return "[]", nil
	}
	b, err := json.Marshal([]string(t))
	return string(b), err
}

// Scan 从数据库读出的 JSON 解码标签。
func (t *Tags) Scan(src any) error {
	b, ok := src.([]byte)
	if !ok {
		return fmt.Errorf("scan tags: unexpected type %T", src)
	}
	return json.Unmarshal(b, (*[]string)(t))
}

const postColumns = `posts.id, posts.author_id, IF(posts.deleted_at IS NULL,'published','deleted') AS status, posts.visibility, posts.title,
	posts.description, posts.tags, posts.cover_url, posts.content_key, posts.content_size,
	posts.created_at, posts.published_at, posts.edit_version, posts.revision, posts.hidden_at IS NOT NULL AS hidden`

const interactionVisibility = "posts.deleted_at IS NULL AND posts.hidden_at IS NULL AND (posts.visibility = 'public' OR posts.author_id = ?)"

const firstDraftVersion = 1

// insertDraft 插入一篇空草稿。
func insertDraft(ctx context.Context, db *sqlx.DB, id idgen.ID, authorID uint64) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO post_drafts (post_id, author_id, tags, draft_version)
		VALUES (?, ?, ?, ?)`, id, authorID, Tags(nil), firstDraftVersion)
	if err != nil {
		return fmt.Errorf("insert draft: %w", err)
	}
	return nil
}

// 首发前只有新稿。已发布笔记的修改稿不能出现在普通详情中。
const initialDraft = `SELECT post_id AS id, author_id, 'draft' AS status,
	'' AS visibility, title, description, tags, cover_url, content_key, content_size,
	created_at, NULL AS published_at, draft_version AS edit_version, 1 AS revision, 0 AS hidden
	FROM post_drafts WHERE post_id=? AND draft_version IS NOT NULL`

func findPost(ctx context.Context, db *sqlx.DB, id idgen.ID) (*Post, error) {
	return getPost(ctx, db, "SELECT "+postColumns+" FROM posts WHERE id = ? UNION ALL "+initialDraft, id, id)
}

// 首发前 posts 中没有对应行。读已提交避免并发首发在空位置持有间隙锁后互相等待插入。
func (s *Service) writePost(ctx context.Context, fn func(*sqlx.Tx) error) error {
	return infra.InTxWithOptions(ctx, s.db, &sql.TxOptions{Isolation: sql.LevelReadCommitted}, fn)
}

func lockPost(ctx context.Context, tx *sqlx.Tx, id idgen.ID) (*Post, error) {
	const publication = "SELECT " + postColumns + " FROM posts WHERE id = ? FOR UPDATE"
	p, err := getPost(ctx, tx, publication, id)
	if !errors.Is(err, ErrPostNotFound) {
		return p, err
	}
	p, err = getPost(ctx, tx, initialDraft+" FOR UPDATE", id)
	if !errors.Is(err, ErrPostNotFound) {
		return p, err
	}
	// 等待新稿行锁期间，另一事务可能已将它发布并移出草稿箱。
	return getPost(ctx, tx, publication, id)
}

func getPost(ctx context.Context, q sqlx.QueryerContext, query string, id idgen.ID, args ...any) (*Post, error) {
	var p Post
	err := sqlx.GetContext(ctx, q, &p, query, append([]any{id}, args...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPostNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query post %s: %w", id, err)
	}
	return &p, nil
}

// markPublished 把已锁定的新稿移入发布表，沿用创建时的 ID 和时间。
func markPublished(ctx context.Context, tx *sqlx.Tx, p *Post) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO posts (id,author_id,visibility,title,description,tags,
		cover_url,content_key,content_size,created_at,published_at,edit_version)
		SELECT post_id,author_id,?,title,description,tags,cover_url,content_key,
		content_size,created_at,NOW(3),draft_version+1 FROM post_drafts WHERE post_id=?`, p.Visibility, p.ID); err != nil {
		return fmt.Errorf("publish post %s: %w", p.ID, err)
	}
	if err := removeDraft(ctx, tx, p.ID); err != nil {
		return err
	}
	var publishedAt time.Time
	if err := tx.GetContext(ctx, &publishedAt, "SELECT published_at FROM posts WHERE id = ?", p.ID); err != nil {
		return fmt.Errorf("read publication time for post %s: %w", p.ID, err)
	}
	p.Status, p.PublishedAt = statusPublished, &publishedAt
	p.EditVersion++
	return nil
}

// markDeleted 软删除笔记。
func markDeleted(ctx context.Context, db sqlx.ExecerContext, id idgen.ID) error {
	_, err := db.ExecContext(ctx, "UPDATE posts SET deleted_at=NOW(3), revision=revision+1, edit_version=edit_version+1 WHERE id=?", id)
	if err != nil {
		return fmt.Errorf("delete post %s: %w", id, err)
	}
	return nil
}

// CheckInteraction 以主库查询时的可见性判断用户能否新增点赞或收藏。
func CheckInteraction(ctx context.Context, db *sqlx.DB, viewerID uint64, postID idgen.ID) error {
	var id idgen.ID
	err := db.GetContext(ctx, &id, "SELECT id FROM posts WHERE id = ? AND "+interactionVisibility, postID, viewerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPostNotFound
	}
	if err != nil {
		return fmt.Errorf("check interaction on post %s: %w", postID, err)
	}
	return nil
}
