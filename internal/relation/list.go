package relation

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type listKind string

const (
	followings listKind = "followings"
	followers  listKind = "followers"
)

var errBadCursor = errors.New("cursor must be a value returned by the previous page")

// decodeCursor 解析排序时间和对方用户 ID，空游标表示第一页。
func decodeCursor(cursor string) (time.Time, uint64, error) {
	if cursor == "" {
		return time.Time{}, 0, nil
	}
	msPart, idPart, ok := strings.Cut(cursor, "-")
	if !ok {
		return time.Time{}, 0, errBadCursor
	}
	ms, err := strconv.ParseInt(msPart, 10, 64)
	if err != nil || ms < 0 {
		return time.Time{}, 0, errBadCursor
	}
	at := time.UnixMilli(ms).UTC()
	id, err := strconv.ParseUint(idPart, 10, 64)
	if err != nil || id == 0 || at.Year() > 9999 {
		return time.Time{}, 0, errBadCursor
	}
	return at, id, nil
}

// page 多查一条判断是否还有下一页，游标记录本页最后一条关系的排序值。
func (s *Service) page(ctx context.Context, kind listKind, userID uint64, cursor string, limit int) ([]uint64, string, error) {
	at, otherID, err := decodeCursor(cursor)
	if err != nil {
		return nil, "", err
	}
	entries, err := listFromDB(ctx, s.db, kind, userID, at, otherID, limit+1)
	if err != nil {
		return nil, "", err
	}
	var next string
	if len(entries) > limit {
		entries = entries[:limit]
		last := entries[limit-1]
		next = fmt.Sprintf("%d-%d", last.CreatedAt.UnixMilli(), last.UserID)
	}
	ids := make([]uint64, len(entries))
	for i, e := range entries {
		ids[i] = e.UserID
	}
	return ids, next, nil
}
