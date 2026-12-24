package relation

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

// insertFollowing 插入一条关注关系，返回是否真的插入了（已关注时为 false）。
// 用 ON DUPLICATE KEY UPDATE 的空更新而不是 INSERT IGNORE：IGNORE 会把其他错误（如数据截断）也降级为警告。
func insertFollowing(ctx context.Context, tx sqlx.ExecerContext, userID, followeeID uint64) (bool, error) {
	res, err := tx.ExecContext(ctx,
		"INSERT INTO follows (user_id, followee_id) VALUES (?, ?) ON DUPLICATE KEY UPDATE user_id = user_id",
		userID, followeeID)
	if err != nil {
		return false, fmt.Errorf("insert following %d->%d: %w", userID, followeeID, err)
	}
	return affectedOne(res)
}

// deleteFollowing 删除一条关注关系，返回是否真的删除了（本来就没关注时为 false）。
func deleteFollowing(ctx context.Context, tx sqlx.ExecerContext, userID, followeeID uint64) (bool, error) {
	res, err := tx.ExecContext(ctx,
		"DELETE FROM follows WHERE user_id = ? AND followee_id = ?", userID, followeeID)
	if err != nil {
		return false, fmt.Errorf("delete following %d->%d: %w", userID, followeeID, err)
	}
	return affectedOne(res)
}

func affectedOne(res sql.Result) (bool, error) {
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("rows affected: %w", err)
	}
	return n == 1, nil
}

// entry 是关注列表或粉丝列表中的一项。
type entry struct {
	UserID    uint64    `db:"uid"`
	CreatedAt time.Time `db:"created_at"`
}

// listFromDB 沿对应方向的索引按关注时间和对方用户 ID 倒序取一页。
func listFromDB(ctx context.Context, db *sqlx.DB, kind listKind, userID uint64, before time.Time, otherID uint64, limit int) ([]entry, error) {
	ownerColumn, otherColumn := "user_id", "followee_id"
	if kind == followers {
		ownerColumn, otherColumn = otherColumn, ownerColumn
	}
	query := "SELECT " + otherColumn + " AS uid, created_at FROM follows WHERE " + ownerColumn + " = ?"
	args := []any{userID}
	if !before.IsZero() {
		query += " AND (created_at < ? OR (created_at = ? AND " + otherColumn + " < ?))"
		args = append(args, before, before, otherID)
	}
	query += " ORDER BY created_at DESC, " + otherColumn + " DESC LIMIT ?"
	args = append(args, limit)

	var entries []entry
	if err := db.SelectContext(ctx, &entries, query, args...); err != nil {
		return nil, fmt.Errorf("list %s of user %d: %w", kind, userID, err)
	}
	return entries, nil
}
