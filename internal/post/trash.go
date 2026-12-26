package post

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/jmoiron/sqlx"

	"folio/internal/idgen"
	"folio/internal/messaging"
)

const trashCutoff = `NOW(3) - INTERVAL 30 DAY`

// TrashItem 向作者展示可恢复的笔记及恢复后沿用的可见性。
type TrashItem struct {
	ID          idgen.ID  `db:"id" json:"id"`
	Title       string    `db:"title" json:"title"`
	Visibility  string    `db:"visibility" json:"visibility"`
	DeletedAt   time.Time `db:"deleted_at" json:"deleted_at"`
	ExpiresAt   time.Time `db:"expires_at" json:"expires_at"`
	EditVersion uint64    `db:"edit_version" json:"edit_version"`
}

// Trash 返回仍在恢复期内的笔记，删除时间相同时按 ID 排序。
func (s *Service) Trash(ctx context.Context, author uint64, before time.Time, id idgen.ID, limit int) ([]TrashItem, error) {
	query := `SELECT id,title,visibility,deleted_at,deleted_at + INTERVAL 30 DAY AS expires_at,edit_version
		FROM posts WHERE author_id=? AND deleted_at > ` + trashCutoff
	args := []any{author}
	if !before.IsZero() {
		query += ` AND (deleted_at < ? OR (deleted_at = ? AND id < ?))`
		args = append(args, before, before, id)
	}
	rows := make([]TrashItem, 0, limit)
	err := s.db.SelectContext(ctx, &rows, query+` ORDER BY deleted_at DESC,id DESC LIMIT ?`, append(args, limit)...)
	return rows, err
}

// Restore 恢复笔记并保留删除前的可见性。版本号区分同一篇笔记先后两次进入回收站。
func (s *Service) Restore(ctx context.Context, author uint64, id idgen.ID, version uint64) error {
	return s.changeTrash(ctx, author, id, version, true)
}

// Purge 永久移除回收站中的笔记，关联数据由后台分批清理。
func (s *Service) Purge(ctx context.Context, author uint64, id idgen.ID, version uint64) error {
	return s.changeTrash(ctx, author, id, version, false)
}

func (s *Service) changeTrash(ctx context.Context, author uint64, id idgen.ID, version uint64, restore bool) error {
	return s.writePost(ctx, func(tx *sqlx.Tx) error {
		p, err := lockPost(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.AuthorID != author || p.Status != statusDeleted {
			return ErrPostNotFound
		}
		if p.EditVersion != version {
			return ErrTrashConflict
		}
		if !restore {
			return purgePublication(ctx, tx, id)
		}
		res, err := tx.ExecContext(ctx, `UPDATE posts SET deleted_at=NULL,revision=revision+1,edit_version=edit_version+1
			WHERE id=? AND deleted_at > `+trashCutoff, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrPostNotFound
		}
		return s.appendPostMessage(ctx, tx, p, messaging.PostUpdated)
	})
}

func purgePublication(ctx context.Context, tx *sqlx.Tx, id idgen.ID) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM posts WHERE id=?`, id); err != nil {
		return err
	}
	return enqueuePurge(ctx, tx, id)
}

func (s *Service) expirePost(ctx context.Context, id idgen.ID) error {
	return s.writePost(ctx, func(tx *sqlx.Tx) error {
		var locked idgen.ID
		err := tx.GetContext(ctx, &locked, `SELECT id FROM posts WHERE id=? AND deleted_at <= `+trashCutoff+` FOR UPDATE`, id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return purgePublication(ctx, tx, id)
	})
}

func (s *Service) cleanTrash(ctx context.Context) error {
	var expired []idgen.ID
	if err := s.db.SelectContext(ctx, &expired, `SELECT id FROM posts WHERE deleted_at <= `+trashCutoff+` ORDER BY deleted_at,id LIMIT 100`); err != nil {
		return err
	}
	for _, id := range expired {
		if err := s.expirePost(ctx, id); err != nil {
			slog.WarnContext(ctx, "expire post failed", "post_id", id, "err", err)
		}
	}
	return ctx.Err()
}

// RunTrashExpiry 扫描到期的回收站记录，过期和手动彻底删除共用删除逻辑。
func (s *Service) RunTrashExpiry(ctx context.Context) error {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := s.cleanTrash(ctx); err != nil && ctx.Err() == nil {
				slog.WarnContext(ctx, "expire trash failed", "err", err)
			}
		}
	}
}
