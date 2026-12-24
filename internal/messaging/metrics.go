package messaging

import (
	"context"
	"expvar"
	"log/slog"
	"time"

	"github.com/jmoiron/sqlx"
)

// 计数器属于 worker 进程，不注册到 API 的 /debug/vars。
var pipeline = new(expvar.Map).Init()

// ReportPipeline 周期记录进程累计值与数据库积压。空闲时也采样，以便发现转发停滞。
func ReportPipeline(ctx context.Context, db *sqlx.DB) error {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			var backlog struct {
				Pending int64 `db:"pending"`
				Oldest  int64 `db:"oldest_ms"`
			}
			probe, cancel := context.WithTimeout(ctx, 2*time.Second)
			err := db.GetContext(probe, &backlog, `SELECT COUNT(*) pending,
				COALESCE(TIMESTAMPDIFF(MICROSECOND, MIN(available_at), UTC_TIMESTAMP(3)) DIV 1000, 0) oldest_ms
				FROM outbox WHERE sent_at IS NULL AND available_at <= UTC_TIMESTAMP(3)`)
			cancel()
			if err != nil {
				slog.WarnContext(ctx, "outbox sample failed", "err", err, "totals", pipeline.String())
				continue
			}
			slog.InfoContext(ctx, "message pipeline", "ready", backlog.Pending, "oldest_ready_ms", backlog.Oldest, "totals", pipeline.String())
		}
	}
}
