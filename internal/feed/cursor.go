package feed

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"folio/internal/idgen"
)

// encodeCursor 用排序时间的毫秒值和笔记 ID 生成游标。
func encodeCursor(at time.Time, id idgen.ID) string {
	return fmt.Sprintf("%d-%s", at.UnixMilli(), id)
}

// errBadCursor 表示客户端传来的游标格式不对。
var errBadCursor = errors.New("cursor must be a value returned by the previous page")

// decodeCursor 解析游标，空字符串表示第一页（零值）。
func decodeCursor(cursor string) (time.Time, idgen.ID, error) {
	if cursor == "" {
		return time.Time{}, idgen.ID{}, nil
	}
	msPart, idPart, ok := strings.Cut(cursor, "-")
	if !ok {
		return time.Time{}, idgen.ID{}, errBadCursor
	}
	ms, err := strconv.ParseInt(msPart, 10, 64)
	if err != nil {
		return time.Time{}, idgen.ID{}, errBadCursor
	}
	id, err := idgen.Parse(idPart)
	if err != nil {
		return time.Time{}, idgen.ID{}, errBadCursor
	}
	return time.UnixMilli(ms).UTC(), id, nil
}
