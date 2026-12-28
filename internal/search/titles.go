package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sync/singleflight"

	"folio/internal/idgen"
	"folio/internal/intent"
	"folio/internal/passage"
	"folio/internal/semantic"
)

// 仅复用排序提示，不能缓存权限、正文或最终列表。每次请求仍经过 ES 和主库的当前版本验证。
type titleOrder struct {
	hits    []semantic.TitleHit
	expires time.Time
	used    time.Time
}

type titleCache struct {
	mu     sync.Mutex
	flight singleflight.Group
	recent map[pageKey]titleOrder
}

func (c *titleCache) retrieve(ctx context.Context, key pageKey, fetch func() ([]semantic.TitleHit, error)) []semantic.TitleHit {
	result, err, _ := c.flight.Do(string(key[:]), func() (any, error) {
		c.mu.Lock()
		item, found := c.recent[key]
		now := time.Now()
		if found && now.Before(item.expires) {
			item.used = now
			c.recent[key] = item
			c.mu.Unlock()
			return item.hits, nil
		}
		c.mu.Unlock()
		hits, err := fetch()
		if err != nil || ctx.Err() != nil {
			return []semantic.TitleHit(nil), err
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.recent == nil {
			c.recent = make(map[pageKey]titleOrder)
		}
		if _, ok := c.recent[key]; !ok && len(c.recent) >= maxHighlightPages {
			// 优先逐出过期项，其次是只来过一次的长尾，最后按热点使用时间淘汰。
			var victim pageKey
			var least titleOrder
			for k, v := range c.recent {
				if !now.Before(v.expires) {
					victim = k
					break
				}
				if least.expires.IsZero() || v.used.Before(least.used) ||
					(v.used.Equal(least.used) && v.expires.Before(least.expires)) {
					victim, least = k, v
				}
			}
			delete(c.recent, victim)
		}
		c.recent[key] = titleOrder{hits: hits, expires: time.Now().Add(highlightLifetime)}
		return hits, nil
	})
	if err != nil {
		return nil
	}
	hits, _ := result.([]semantic.TitleHit)
	return hits
}

func (s *Service) titleCandidates(ctx context.Context, text, tag string, parsed intent.Query) ([]semantic.TitleHit, error) {
	request := keywordQuery(text, tag, parsed)
	delete(request, "highlight")
	request["size"] = 32
	request["track_total_hits"] = false
	// 精确标题也会提分，所以必须在划定首屏候选边界前参与打分。
	b := request["query"].(map[string]any)["bool"].(map[string]any)
	b["must"] = []any{map[string]any{"dis_max": map[string]any{"queries": titleMatches(b, text)}}}
	result, err := s.executeWithCache(ctx, request, new(true))
	if err != nil {
		return nil, err
	}
	first := make([]semantic.TitleHit, 0, len(result.Hits.Hits))
	for _, h := range result.Hits.Hits {
		id, err := idgen.Parse(h.ID)
		if err == nil && len(h.Fields.Revision) == 1 && h.Fields.Revision[0] > 0 {
			first = append(first, semantic.TitleHit{ID: id, Revision: h.Fields.Revision[0]})
		}
	}
	return first, nil
}

func fixedMatch(filter any, boost float64) any {
	return map[string]any{"constant_score": map[string]any{"filter": filter, "boost": boost}}
}

func titleMatches(b map[string]any, text string) []any {
	return []any{b["must"].([]any)[0], fixedMatch(map[string]any{"match_phrase": map[string]any{"title": text}}, 500)}
}

// 初排已按最终的基础分和相同的次序取出 32 个候选。最终只给明确的 ID 加分，
// 因而首屏之外能跨入前 21 位的只有加分名单中的帖子。翻页始终使用完整查询。
func candidateIDs(first, boosted []semantic.TitleHit) []string {
	if len(first) <= pageSize {
		return nil
	}
	seen := make(map[idgen.ID]bool)
	ids := make([]string, 0, len(first)+len(boosted))
	for _, list := range [][]semantic.TitleHit{first, boosted} {
		for _, h := range list {
			if !seen[h.ID] {
				seen[h.ID] = true
				ids = append(ids, h.ID.String())
			}
		}
	}
	return ids
}

func (s *Service) rankedQuery(ctx context.Context, text, tag string) (map[string]any, string) {
	return s.rankPage(ctx, text, tag, false)
}

func (s *Service) rankPage(ctx context.Context, text, tag string, firstPage bool) (map[string]any, string) {
	parsed := intent.Parse(text)
	query := keywordQuery(text, tag, parsed)
	if !parsed.Chinese || !semantic.TitlesEnabled() || utf8.RuneCountInString(text) < 4 || passage.Unsafe(text) {
		return query, ""
	}
	key := highlightKey(text, tag)
	local, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	// 本次首屏的词法候选来自当前 ES 快照，绝不沿用旧的 ID 范围。
	var first []semantic.TitleHit
	if firstPage {
		var err error
		first, err = s.titleCandidates(local, text, tag, parsed)
		if err != nil {
			return query, ""
		}
	}
	hits := s.titles.retrieve(ctx, key, func() ([]semantic.TitleHit, error) {
		if !firstPage {
			var err error
			first, err = s.titleCandidates(local, text, tag, parsed)
			if err != nil {
				return nil, err
			}
		}
		return semantic.Related(local, text, parsed.Hint(), first)
	})
	if len(hits) == 0 {
		return query, ""
	}

	b := query["query"].(map[string]any)["bool"].(map[string]any)
	// 不在 Go 中重排已分页的数据。ES 对候选编号与修订同时校验后再打分、排序和翻页。
	if firstPage {
		if ids := candidateIDs(first, hits); len(ids) > 0 {
			filters, _ := b["filter"].([]any)
			b["filter"] = append(filters, map[string]any{"terms": map[string]any{"post_id": ids}})
		}
	}
	choices := titleMatches(b, text)
	for i, row := range hits {
		filter := map[string]any{"bool": map[string]any{"filter": []any{
			map[string]any{"term": map[string]any{"post_id": row.ID.String()}},
			map[string]any{"term": map[string]any{"revision": row.Revision}},
			map[string]any{"term": map[string]any{"visible": true}},
		}}}
		// 强候选保留模型次序，低相关候选允许被高分的词法匹配超过。
		boost := float64(230-5*i) + 8*min(0, row.Score)
		choices = append(choices, fixedMatch(filter, max(1, boost)))
	}
	b["must"] = []any{map[string]any{"dis_max": map[string]any{"queries": choices}}}
	data, _ := json.Marshal(hits)
	sum := sha256.Sum256(append(key[:], data...))
	return query, hex.EncodeToString(sum[:12])
}

// 新游标携带顺序摘要。无摘要的旧游标或降级页始终沿用词法路径。
// 模型故障、换索引或候选顺序改变时要求重搜，不能静默跳过结果或重复上一页。
func splitRanking(cursor string, byTime bool) (string, string, error) {
	sig, raw, ok := strings.Cut(cursor, "~")
	if !ok {
		return cursor, "", nil
	}
	if _, err := hex.DecodeString(sig); err != nil || len(sig) != 24 || byTime || raw == "" || strings.Contains(raw, "~") {
		return "", "", errBadCursor
	}
	return raw, sig, nil
}

func (s *Service) nextKeyword(ctx context.Context, text, tag, expected string) (map[string]any, error) {
	if expected == "" {
		return keywordQuery(text, tag, intent.Parse(text)), nil
	}
	query, got := s.rankedQuery(ctx, text, tag)
	if got != expected {
		return nil, errBadCursor
	}
	return query, nil
}
