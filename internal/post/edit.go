package post

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"folio/internal/idgen"
	"folio/internal/messaging"
)

// Edit 返回作者当前的工作副本。没有另存编辑稿时，从当前版本开始编辑。
func (s *Service) Edit(ctx context.Context, author uint64, id idgen.ID) (*Post, error) {
	p, err := getPost(ctx, s.db, `SELECT p.id, p.author_id, IF(p.deleted_at IS NULL,'published','deleted') AS status, p.visibility,
		COALESCE(e.title,p.title) title, COALESCE(e.description,p.description) description,
		COALESCE(e.tags,p.tags) tags, COALESCE(e.cover_url,p.cover_url) cover_url,
		COALESCE(e.content_key,p.content_key) content_key, COALESCE(e.content_size,p.content_size) content_size,
		p.created_at,p.published_at,p.edit_version,p.revision,p.hidden_at IS NOT NULL AS hidden
		FROM posts p LEFT JOIN post_drafts e ON e.post_id=p.id WHERE p.id=? UNION ALL `+initialDraft, id, id)
	if err != nil {
		return nil, err
	}
	if err := checkEditable(p, author); err != nil {
		return nil, err
	}
	return p, nil
}

// 修改稿只覆盖内容字段，权限和发布时间始终取自已锁定的发布版。
func loadEdit(ctx context.Context, tx *sqlx.Tx, p *Post) (bool, error) {
	err := tx.GetContext(ctx, p, `SELECT title, description, tags, cover_url, content_key, content_size
		FROM post_drafts WHERE post_id = ? AND draft_version IS NULL`, p.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load edit for post %s: %w", p.ID, err)
	}
	return true, nil
}

func saveDraft(ctx context.Context, tx *sqlx.Tx, p *Post) error {
	var version any
	if !p.Published() {
		p.EditVersion++
		version = p.EditVersion
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO post_drafts
		(post_id, author_id, draft_version, title, description, tags, cover_url, content_key, content_size)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) AS incoming ON DUPLICATE KEY UPDATE
		draft_version=incoming.draft_version, updated_at=NOW(3),
		title=incoming.title, description=incoming.description, tags=incoming.tags,
		cover_url=incoming.cover_url, content_key=incoming.content_key, content_size=incoming.content_size`,
		p.ID, p.AuthorID, version, p.Title, p.Description, p.Tags, p.CoverURL, p.ContentKey, p.ContentSize)
	if err != nil {
		return fmt.Errorf("save edit for post %s: %w", p.ID, err)
	}
	if p.Published() {
		return advanceEdit(ctx, tx, p)
	}
	return nil
}

func advanceEdit(ctx context.Context, tx *sqlx.Tx, p *Post) error {
	p.EditVersion++
	_, err := tx.ExecContext(ctx, "UPDATE posts SET edit_version=? WHERE id=?", p.EditVersion, p.ID)
	if err != nil {
		return fmt.Errorf("advance edit version for post %s: %w", p.ID, err)
	}
	return nil
}

func removeDraft(ctx context.Context, tx *sqlx.Tx, id idgen.ID) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM post_drafts WHERE post_id=?", id)
	if err != nil {
		return fmt.Errorf("remove edit for post %s: %w", id, err)
	}
	return nil
}

// discardEdit 只回收编辑稿独占的正文。仅修改标题时两个版本仍共用正文。
func discardEdit(ctx context.Context, tx *sqlx.Tx, p *Post) error {
	edit := *p
	found, err := loadEdit(ctx, tx, &edit)
	if err != nil || !found {
		return err
	}
	if edit.ContentKey != p.ContentKey {
		if _, err := scheduleContentCleanup(ctx, tx, p.ID, edit.ContentKey); err != nil {
			return err
		}
	}
	return removeDraft(ctx, tx, p.ID)
}

// DiscardEdit 撤销尚未发布的修改，旧窗口不能用原版本号再次覆盖。
func (s *Service) DiscardEdit(ctx context.Context, author uint64, id idgen.ID, version uint64) error {
	return s.writePost(ctx, func(tx *sqlx.Tx) error {
		p, err := s.lockEditablePost(ctx, tx, author, id)
		if err != nil {
			return err
		}
		if !p.Published() || version != p.EditVersion {
			return ErrEditConflict
		}
		if err := discardEdit(ctx, tx, p); err != nil {
			return err
		}
		return advanceEdit(ctx, tx, p)
	})
}

// PublishEdit 一次切换整份内容。重复提交旧版本返回冲突，不会发布后来保存的另一份稿子。
func (s *Service) PublishEdit(ctx context.Context, author uint64, id idgen.ID, version uint64) (*Post, error) {
	var p *Post
	err := s.writePost(ctx, func(tx *sqlx.Tx) error {
		var err error
		p, err = s.lockEditablePost(ctx, tx, author, id)
		if err != nil {
			return err
		}
		if !p.Published() || version != p.EditVersion {
			return ErrEditConflict
		}
		oldKey := p.ContentKey
		found, err := loadEdit(ctx, tx, p)
		if err != nil {
			return err
		}
		if !found {
			return ErrEditConflict
		}
		if p.Title == "" || p.ContentKey == "" {
			return ErrNotReadyToPublish
		}
		if oldKey != p.ContentKey {
			if _, err := scheduleContentCleanup(ctx, tx, id, oldKey); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE posts SET title=?, description=?, tags=?, cover_url=?,
			content_key=?, content_size=?, edit_version=edit_version+1, revision=revision+1 WHERE id=?`,
			p.Title, p.Description, p.Tags, p.CoverURL, p.ContentKey, p.ContentSize, id)
		if err != nil {
			return fmt.Errorf("publish edit for post %s: %w", id, err)
		}
		p.EditVersion++
		p.Revision++
		if err := removeDraft(ctx, tx, id); err != nil {
			return err
		}
		return s.appendPostMessage(ctx, tx, p, messaging.PostUpdated)
	})
	return p, err
}
