package messaging

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/twmb/franz-go/pkg/kgo"

	"folio/internal/idgen"
)

const (
	publishBatchSize = 100
	publishInterval  = 500 * time.Millisecond
	publishTimeout   = 10 * time.Second
	claimSeconds     = 15
)

const claimQuery = `SELECT id, aggregate, aggregate_id, type, payload, created_at
	FROM outbox WHERE sent_at IS NULL AND available_at <= UTC_TIMESTAMP(3)
	ORDER BY available_at, id LIMIT ? FOR UPDATE SKIP LOCKED`

// Publisher 从 outbox 转发笔记变更消息和清理消息。多个任务可以并行领取。
type Publisher struct {
	db    *sqlx.DB
	kafka *kgo.Client
}

type claimedBatch struct {
	messages []Message
	ids      []idgen.ID
	token    idgen.ID
}

// NewPublisher 创建 outbox 发布任务。
func NewPublisher(db *sqlx.DB, kafka *kgo.Client) *Publisher {
	return &Publisher{db: db, kafka: kafka}
}

// Run 分批转发到期的消息。只有收到 Kafka 确认后才标记该批已发送。
func (p *Publisher) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		batchCtx, cancel := context.WithTimeout(ctx, publishTimeout)
		n, err := p.publishBatch(batchCtx)
		cancel()
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			pipeline.Add("publish_failures", 1)
			slog.Warn("publish outbox batch failed, will retry", "err", err)
		}
		if err != nil || n < publishBatchSize {
			if !sleep(ctx, publishInterval) {
				break
			}
		}
	}
	return nil
}

func (p *Publisher) claim(ctx context.Context) (claimedBatch, error) {
	var batch claimedBatch
	// 按范围领取时用 READ COMMITTED，避免间隙锁阻塞新消息入队。
	tx, err := p.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return batch, fmt.Errorf("begin outbox claim: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := tx.SelectContext(ctx, &batch.messages, claimQuery, publishBatchSize); err != nil {
		return claimedBatch{}, fmt.Errorf("select available outbox messages: %w", err)
	}
	if len(batch.messages) == 0 {
		return batch, nil
	}
	batch.token, err = idgen.New()
	if err != nil {
		return claimedBatch{}, fmt.Errorf("generate outbox claim token: %w", err)
	}
	batch.ids = make([]idgen.ID, len(batch.messages))
	for i, msg := range batch.messages {
		batch.ids[i] = msg.ID
	}
	query, args, err := sqlx.In(`UPDATE outbox
		SET claim_token = ?, available_at = TIMESTAMPADD(SECOND, ?, UTC_TIMESTAMP(3))
		WHERE id IN (?)`, batch.token, claimSeconds, batch.ids)
	if err != nil {
		return claimedBatch{}, fmt.Errorf("build outbox claim: %w", err)
	}
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return claimedBatch{}, fmt.Errorf("claim outbox batch: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return claimedBatch{}, fmt.Errorf("commit outbox claim: %w", err)
	}
	return batch, nil
}

func (p *Publisher) publishBatch(ctx context.Context) (int, error) {
	batch, err := p.claim(ctx)
	if err != nil || len(batch.messages) == 0 {
		return 0, err
	}
	pipeline.Add("claimed_batches", 1)
	pipeline.Add("claimed_messages", int64(len(batch.messages)))
	start := time.Now()
	err = p.send(ctx, batch.messages)
	pipeline.Add("send_us", time.Since(start).Microseconds())
	if err != nil {
		pipeline.Add("send_failures", 1)
		return 0, err
	}
	n, err := p.confirm(ctx, batch)
	pipeline.Add("confirmed", int64(n))
	return n, err
}

func (p *Publisher) confirm(ctx context.Context, batch claimedBatch) (int, error) {
	query, args, err := sqlx.In(`UPDATE outbox SET sent_at = UTC_TIMESTAMP(3), claim_token = NULL
		WHERE id IN (?) AND sent_at IS NULL AND claim_token = ?`, batch.ids, batch.token)
	if err != nil {
		return 0, fmt.Errorf("build outbox confirmation: %w", err)
	}
	result, err := p.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("confirm outbox batch: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count confirmed outbox messages: %w", err)
	}
	return int(n), nil
}

func (p *Publisher) send(ctx context.Context, messages []Message) error {
	records := make([]*kgo.Record, len(messages))
	for i, msg := range messages {
		value, err := json.Marshal(msg)
		if err != nil {
			return fmt.Errorf("encode outbox message %s: %w", msg.ID, err)
		}
		key := fmt.Sprintf("%s:%s", msg.Aggregate, msg.AggregateID)
		records[i] = &kgo.Record{Topic: TopicFor(msg.Type), Key: []byte(key), Value: value}
	}
	if err := p.kafka.ProduceSync(ctx, records...).FirstErr(); err != nil {
		return fmt.Errorf("send outbox batch starting at %s: %w", messages[0].ID, err)
	}
	return nil
}
