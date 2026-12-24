package messaging

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	outboxCleanInterval = 10 * time.Minute
	outboxCleanBatch    = 1000 // 每次最多删除的行数，避免一次大删除长时间持有锁
)

// RunOutboxCleaner 定期删除超过保留期的已发送消息，直到 ctx 取消。
func RunOutboxCleaner(ctx context.Context, db *sqlx.DB, retention time.Duration) error {
	ticker := time.NewTicker(outboxCleanInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := cleanOutbox(ctx, db, retention); err != nil && ctx.Err() == nil {
				// 清理失败不影响主流程，下一轮再试
				slog.Warn("clean outbox failed", "err", err)
			}
		}
	}
}

// cleanOutbox 分批删除超过保留期的消息，直到删完。
func cleanOutbox(ctx context.Context, db *sqlx.DB, retention time.Duration) error {
	cutoff := time.Now().UTC().Add(-retention)
	for {
		res, err := db.ExecContext(ctx, "DELETE FROM outbox WHERE sent_at < ? LIMIT ?", cutoff, outboxCleanBatch)
		if err != nil {
			return fmt.Errorf("delete old outbox rows: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("delete old outbox rows: %w", err)
		}
		if n < outboxCleanBatch {
			return nil
		}
	}
}
