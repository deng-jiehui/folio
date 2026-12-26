package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
	"github.com/redis/go-redis/v9"

	"folio/internal/esutil"
)

const (
	activeTagsKey = "feed:tags"
	tagLimit      = 10
	tagWindow     = 30 * 24 * time.Hour
	tagInterval   = time.Hour
)

// RunActiveTags 在公开索引就绪后立即统计近期活跃标签，此后每小时更新。
func RunActiveTags(ctx context.Context, es *elasticsearch.Client, rdb *redis.Client) error {
	ticker := time.NewTicker(tagInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		runCtx, cancel := context.WithTimeout(ctx, time.Minute)
		err := refreshActiveTags(runCtx, es, rdb, readIndex, time.Now().UTC())
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "refresh active tags failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
	return nil
}

// 时间窗口只决定首页展示哪些标签，按标签浏览时仍可查到更早的笔记。
func refreshActiveTags(ctx context.Context, es *elasticsearch.Client, rdb *redis.Client, index string, now time.Time) error {
	body, err := esutil.JSONBody(map[string]any{
		"size": 0,
		"query": map[string]any{
			"range": map[string]any{
				// 用毫秒时间戳固定边界，避免整秒字符串的上界包含这一秒内稍晚的笔记。
				"published_at": map[string]int64{"gte": now.Add(-tagWindow).UnixMilli(), "lte": now.UnixMilli()},
			},
		},
		"aggs": map[string]any{
			"tags": map[string]any{"terms": map[string]any{"field": "tags", "size": tagLimit}},
		},
	})
	if err != nil {
		return err
	}
	var resp struct {
		Aggregations struct {
			Tags struct {
				Buckets []struct {
					Key string `json:"key"`
				} `json:"buckets"`
			} `json:"tags"`
		} `json:"aggregations"`
	}
	req := esapi.SearchRequest{Index: []string{index}, Body: body, AllowPartialSearchResults: new(false)}
	if err := esutil.Do(ctx, es, req, &resp); err != nil {
		return fmt.Errorf("aggregate public post tags: %w", err)
	}
	tags := make([]string, 0, tagLimit)
	for _, bucket := range resp.Aggregations.Tags.Buckets {
		tags = append(tags, bucket.Key)
	}
	data, err := json.Marshal(tags)
	if err != nil {
		return err
	}
	if err := rdb.Set(ctx, activeTagsKey, data, 3*tagInterval).Err(); err != nil {
		return fmt.Errorf("publish active tags: %w", err)
	}
	return nil
}

// ActiveTags 返回最新发布页的近期活跃标签。尚未生成或已过期时只展示「全部」。
func (s *Service) ActiveTags(ctx context.Context) ([]string, error) {
	data, err := s.rdb.Get(ctx, activeTagsKey).Bytes()
	if errors.Is(err, redis.Nil) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read active tags: %w", err)
	}
	var tags []string
	if err := json.Unmarshal(data, &tags); err != nil {
		return nil, fmt.Errorf("decode active tags: %w", err)
	}
	if len(tags) > tagLimit {
		tags = tags[:tagLimit]
	}
	return s.posts.VisibleTags(ctx, tags)
}
