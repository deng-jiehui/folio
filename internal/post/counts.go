package post

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"

	"folio/internal/idgen"
)

// Counts 是一篇笔记的计数。
type Counts struct {
	Likes uint32 `json:"likes" db:"likes"`
	Favs  uint32 `json:"favs" db:"favs"`
}

// ReadCounts 按笔记 ID 批量统计关系，零条关系的笔记返回零值。
func ReadCounts(ctx context.Context, db *sqlx.DB, ids []idgen.ID) (map[idgen.ID]Counts, error) {
	counts := make(map[idgen.ID]Counts, len(ids))
	if len(ids) == 0 {
		return counts, nil
	}
	query, args, err := sqlx.In(`SELECT post_id, SUM(likes) AS likes, SUM(favs) AS favs FROM (
		SELECT post_id, COUNT(*) AS likes, 0 AS favs FROM post_likes WHERE post_id IN (?) GROUP BY post_id
		UNION ALL
		SELECT post_id, 0, COUNT(*) FROM post_favorites WHERE post_id IN (?) GROUP BY post_id
	) AS stats GROUP BY post_id`, ids, ids)
	if err != nil {
		return nil, fmt.Errorf("build post counts query: %w", err)
	}
	var rows []struct {
		PostID idgen.ID `db:"post_id"`
		Counts
	}
	if err := db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, fmt.Errorf("query post counts: %w", err)
	}
	for _, id := range ids {
		counts[id] = Counts{}
	}
	for _, row := range rows {
		counts[row.PostID] = row.Counts
	}
	return counts, nil
}
