package post

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/minio/minio-go/v7"

	"folio/internal/idgen"
	"folio/internal/messaging"
)

// CleanupGroup 只处理清理主题，独立于搜索和缓存的消费进度。
const CleanupGroup = "post-cleanup"

type cleanupPayload struct {
	ObjectKey string `json:"object_key,omitempty"`
}

func scheduleContentCleanup(ctx context.Context, db sqlx.ExecerContext, id idgen.ID, key string) (idgen.ID, error) {
	return messaging.ScheduleCleanup(ctx, db, id, messaging.ContentCleanup, cleanupPayload{ObjectKey: key})
}

func enqueuePurge(ctx context.Context, tx *sqlx.Tx, id idgen.ID) error {
	_, err := messaging.ScheduleCleanup(ctx, tx, id, messaging.PostPurge, cleanupPayload{})
	return err
}

// HandleCleanup 供消费组和死信重放共用。先核对目标范围，避免错误消息删除在用文件。
func (s *Service) HandleCleanup(ctx context.Context, msg messaging.Message) error {
	id := msg.AggregateID
	var target *cleanupPayload
	if msg.Aggregate != "post" || id == (idgen.ID{}) || json.Unmarshal(msg.Payload, &target) != nil || target == nil {
		return fmt.Errorf("%w: invalid cleanup target", messaging.ErrInvalidData)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	switch msg.Type {
	case messaging.ContentCleanup:
		if !validKey(target.ObjectKey, id, kindContent) {
			return fmt.Errorf("%w: invalid content key for post %s", messaging.ErrInvalidData, id)
		}
		// 正文对象不可重新挂接。这里还检查回收站中的发布版和未发布的稿件。
		var used bool
		if err := s.db.GetContext(ctx, &used, `SELECT EXISTS(SELECT 1 FROM posts WHERE id=? AND content_key=?)
			OR EXISTS(SELECT 1 FROM post_drafts WHERE post_id=? AND content_key=?)`, id, target.ObjectKey, id, target.ObjectKey); err != nil {
			return fmt.Errorf("check references to %s: %w", target.ObjectKey, err)
		}
		if used {
			return fmt.Errorf("%w: content %s still referenced", messaging.ErrInvalidData, target.ObjectKey)
		}
		return s.removeFile(ctx, target.ObjectKey)
	case messaging.PostPurge:
		if target.ObjectKey != "" {
			return fmt.Errorf("%w: unexpected object for post purge", messaging.ErrInvalidData)
		}
		var exists bool
		if err := s.db.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM posts WHERE id=?)
			OR EXISTS(SELECT 1 FROM post_drafts WHERE post_id=?)`, id, id); err != nil {
			return fmt.Errorf("check purged post %s: %w", id, err)
		}
		if exists {
			return fmt.Errorf("%w: post %s still exists", messaging.ErrInvalidData, id)
		}
		return s.cleanPurgedPost(ctx, id)
	default:
		return fmt.Errorf("%w: unknown cleanup type %q", messaging.ErrInvalidData, msg.Type)
	}
}

func (s *Service) removeFile(ctx context.Context, key string) error {
	err := s.storage.mc.RemoveObject(ctx, s.storage.bucket, key, minio.RemoveObjectOptions{})
	if err != nil && minio.ToErrorResponse(err).Code != minio.NoSuchKey {
		return fmt.Errorf("remove file %s: %w", key, err)
	}
	return nil
}

func (s *Service) cleanPurgedPost(ctx context.Context, id idgen.ID) error {
	// 每批独立提交。失败重试时，已经删掉的关系和文件不会再次出现。
	for _, table := range []string{"post_likes", "post_favorites", "post_comments", "post_reports"} {
		for {
			res, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE post_id=? LIMIT 500`, id)
			if err != nil {
				return fmt.Errorf("purge %s for post %s: %w", table, id, err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("count purged %s for post %s: %w", table, id, err)
			}
			if n < 500 {
				break
			}
		}
	}
	opts := minio.ListObjectsOptions{Prefix: "posts/" + id.String() + "/", Recursive: true}
	for obj := range s.storage.mc.ListObjectsIter(ctx, s.storage.bucket, opts) {
		if obj.Err != nil {
			return fmt.Errorf("list objects for post %s: %w", id, obj.Err)
		}
		if err := s.removeFile(ctx, obj.Key); err != nil {
			return err
		}
	}
	return ctx.Err()
}
