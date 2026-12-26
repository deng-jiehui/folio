package feed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"

	"folio/internal/idgen"
)

const (
	hotCurrent   = "feed:hot:current"
	hotPrefix    = "feed:hot:version:"
	hotLimit     = 100
	hotWindow    = 7 * 24 * time.Hour
	hotInterval  = 15 * time.Minute
	hotRetention = 30 * time.Minute
)

var (
	errHotExpired     = errors.New("hot feed version expired, refresh the feed")
	errHotUnavailable = errors.New("hot feed has no available version")
)

// RunHotRanking 立即生成一版近期热门，此后每十五分钟刷新。
func RunHotRanking(ctx context.Context, db *sqlx.DB, rdb *redis.Client) error {
	ticker := time.NewTicker(hotInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		runCtx, cancel := context.WithTimeout(ctx, time.Minute)
		err := refreshHot(runCtx, db, rdb, time.Now().UTC())
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "refresh hot feed failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
	return nil
}

func refreshHot(ctx context.Context, db *sqlx.DB, rdb *redis.Client, now time.Time) error {
	ids := make([]idgen.ID, 0, hotLimit)
	err := db.SelectContext(ctx, &ids, `SELECT p.id FROM posts p
  WHERE p.deleted_at IS NULL AND p.hidden_at IS NULL AND p.visibility = 'public' AND p.published_at >= ? AND p.published_at <= ?
  ORDER BY ((SELECT COUNT(*) FROM post_likes l WHERE l.post_id = p.id) +
        2 * (SELECT COUNT(*) FROM post_favorites f WHERE f.post_id = p.id)) DESC,
        p.published_at DESC, p.id DESC LIMIT ?`, now.Add(-hotWindow), now, hotLimit)
	if err != nil {
		return fmt.Errorf("rank recent public posts: %w", err)
	}
	version, err := idgen.New()
	if err != nil {
		return err
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	_, err = rdb.TxPipelined(ctx, func(tx redis.Pipeliner) error {
		tx.Set(ctx, hotPrefix+version.String(), data, hotRetention+hotInterval)
		tx.Set(ctx, hotCurrent, version.String(), hotRetention+hotInterval)
		return nil
	})
	if err != nil {
		return fmt.Errorf("publish hot version %s: %w", version, err)
	}
	return nil
}

// Hot 沿榜单版本及位置读取下一页，榜单刷新后原游标仍指向旧版。
func (s *Service) Hot(ctx context.Context, viewer uint64, cursor string) (Page, error) {
	var version string
	offset := 0
	if cursor == "" {
		var err error
		version, err = s.rdb.Get(ctx, hotCurrent).Result()
		if errors.Is(err, redis.Nil) {
			return Page{}, errHotUnavailable
		}
		if err != nil {
			return Page{}, fmt.Errorf("read current hot version: %w", err)
		}
	} else {
		var ok bool
		var position string
		version, position, ok = strings.Cut(cursor, "_")
		_, idErr := idgen.Parse(version)
		var offsetErr error
		offset, offsetErr = strconv.Atoi(position)
		if !ok || idErr != nil || offsetErr != nil || offset <= 0 || offset >= hotLimit || offset%PageSize != 0 {
			return Page{}, errBadCursor
		}
	}
	raw, err := s.rdb.Get(ctx, hotPrefix+version).Bytes()
	if errors.Is(err, redis.Nil) {
		if cursor == "" {
			return Page{}, errHotUnavailable
		}
		return Page{}, errHotExpired
	}
	if err != nil {
		return Page{}, fmt.Errorf("read hot version %s: %w", version, err)
	}
	var ids []idgen.ID
	if err := json.Unmarshal(raw, &ids); err != nil {
		return Page{}, fmt.Errorf("decode hot version %s: %w", version, err)
	}
	if offset > 0 && offset >= len(ids) {
		return Page{}, errBadCursor
	}
	end := min(offset+PageSize, len(ids))
	items, err := s.DiscoveryItems(ctx, viewer, ids[offset:end], DiscoveryFilter{})
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: items}
	if end < len(ids) {
		page.NextCursor = version + "_" + strconv.Itoa(end)
	}
	return page, nil
}
