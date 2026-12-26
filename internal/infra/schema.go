package infra

import (
	"context"
	"database/sql"
	"fmt"
)

// CheckCommunitySchema 只解析升级依赖的关键表和列。缺迁移时在接受写入和消费事件之前退出。
func CheckCommunitySchema(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) error {
	probe, cancel := context.WithTimeout(ctx, 3*checkTimeout)
	defer cancel()
	rows, err := db.QueryContext(probe, `SELECT p.revision,p.edit_version,p.hidden_at,
        c.post_id,c.parent_id,c.hidden_at,m.user_id,r.reporter_id,a.moderator_id,a.action,a.reason
        FROM posts p, post_comments c, community_moderators m, post_reports r, moderation_actions a
        WHERE FALSE`)
	if err != nil {
		return fmt.Errorf("check community schema: %w", err)
	}
	return rows.Close()
}
