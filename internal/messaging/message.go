// Package messaging 负责异步消息的存储、转发和消费（design/02-messaging.md）。
// 业务把笔记变更消息和数据清理消息写入 outbox，worker 批量领取并按类型转发到 Kafka。
// 下游通过独立消费组更新索引、清理缓存或回收文件（Consumer）。
package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"folio/internal/idgen"
)

// PostTopic 是笔记变更消息所在的 Kafka 主题，由 make deps-up 创建。
const PostTopic = "folio.events"

// CleanupTopic 由清理组独立订阅，搜索组和缓存组无需读取清理消息。
const CleanupTopic = "folio.cleanup"

// 笔记变更按当前状态处理，清理消息按文件名或笔记 ID 定位待回收的数据。
const (
	ContentCleanup = "post.content.cleanup"
	PostPurge      = "post.purge"
	PostPublished  = "post.published" // 草稿发布
	PostUpdated    = "post.updated"   // 发布修改、变更可见性或从回收站恢复
	PostDeleted    = "post.deleted"   // 已发布的笔记移入回收站
)

// TopicFor 根据消息类型选择目标主题。重发时沿用同一路由。
func TopicFor(typ string) string {
	if typ == ContentCleanup || typ == PostPurge {
		return CleanupTopic
	}
	return PostTopic
}

// Message 是写入 outbox 并转发到 Kafka 的消息，Type 决定主题和载荷格式。
type Message struct {
	ID          idgen.ID        `json:"id" db:"id"`               // UUIDv7，用于定位和排查消息
	Aggregate   string          `json:"aggregate" db:"aggregate"` // 实体类型，如 post
	AggregateID idgen.ID        `json:"aggregate_id" db:"aggregate_id"`
	Type        string          `json:"type" db:"type"`
	Payload     json.RawMessage `json:"payload" db:"payload"`
	CreatedAt   time.Time       `json:"created_at" db:"created_at"`
}

// PostPayload 是笔记变更消息的载荷。
type PostPayload struct {
	AuthorID uint64 `json:"author_id,string"`
}

// Append 在业务事务中写入一条提交后即可领取的消息。
func Append(ctx context.Context, tx sqlx.ExecerContext,
	aggregate string, aggregateID idgen.ID, typ string, payload any) error {
	_, err := appendAfter(ctx, tx, aggregate, aggregateID, typ, payload, 0)
	return err
}

// ScheduleCleanup 写入最早十分钟后可领取的清理消息，给文件读写留出时间。
func ScheduleCleanup(ctx context.Context, db sqlx.ExecerContext, postID idgen.ID, typ string, payload any) (idgen.ID, error) {
	return appendAfter(ctx, db, "post", postID, typ, payload, 10*60)
}

func appendAfter(ctx context.Context, db sqlx.ExecerContext, aggregate string, aggregateID idgen.ID,
	typ string, payload any, seconds int) (idgen.ID, error) {
	id, err := idgen.New()
	if err != nil {
		return idgen.ID{}, err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return idgen.ID{}, fmt.Errorf("marshal %s payload: %w", typ, err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO outbox (id, aggregate, aggregate_id, type, payload, available_at)
		VALUES (?, ?, ?, ?, ?, TIMESTAMPADD(SECOND, ?, UTC_TIMESTAMP(3)))`,
		id, aggregate, aggregateID, typ, data, seconds)
	if err != nil {
		return idgen.ID{}, fmt.Errorf("append %s message: %w", typ, err)
	}
	return id, nil
}

// CancelUnclaimed 只撤回尚未领取的正文清理消息。领取后即使租约过期，消息也可能已送达。
func CancelUnclaimed(ctx context.Context, tx *sqlx.Tx, id idgen.ID) error {
	res, err := tx.ExecContext(ctx, `DELETE FROM outbox WHERE id=? AND type=?
		AND sent_at IS NULL AND claim_token IS NULL`, id, ContentCleanup)
	if err != nil {
		return fmt.Errorf("cancel cleanup %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check cleanup cancellation %s: %w", id, err)
	}
	if n != 1 {
		return fmt.Errorf("cleanup %s is no longer cancellable", id)
	}
	return nil
}
