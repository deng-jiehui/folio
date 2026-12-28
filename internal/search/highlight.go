package search

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"
)

// 只保留关键词首屏的片段。候选、顺序、游标仍由本次 ES 查询决定，
// 可见性、发布版本和用户状态照常在 DiscoveryItems 里核对。
const (
	maxHighlightPages = 128
	maxHighlightBytes = 64 << 10
	highlightLifetime = 2 * time.Minute
)

type pageKey [sha256.Size]byte

func highlightKey(q, tag string) pageKey {
	// 固定长度的键，避免在池中保存用户原始问题。
	b, _ := json.Marshal([2]string{q, tag})
	return sha256.Sum256(b)
}

type fragment struct {
	index, id, score         string
	sequence, term, revision uint64
	text                     Highlight
}

type highlightPage struct {
	expires   time.Time
	used      time.Time
	fragments []fragment
}

// 固定容量。仅访问一次的条目优先被淘汰，命中时更新使用时间但不续期。
type highlightCache struct {
	mu    sync.Mutex
	pages map[pageKey]*highlightPage
	keys  [maxHighlightPages]pageKey
	next  int
}

func (c *highlightCache) get(key pageKey, now time.Time) *highlightPage {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.pages[key]
	if p != nil && !now.Before(p.expires) {
		c.pages[key] = nil
		return nil
	}
	if p != nil {
		p.used = now
	}
	return p
}

// 冷条目按插入次序循环使用。若所有槽位都是热点，淘汰最久未命中者。
// 调用者持有互斥锁，已经发布的片段数据本身始终只读。
func (c *highlightCache) victim(now time.Time) int {
	var earliest time.Time
	chosen := c.next
	for i := range len(c.keys) {
		slot := (c.next + i) % len(c.keys)
		page := c.pages[c.keys[slot]]
		if page == nil || !now.Before(page.expires) || page.used.IsZero() {
			return slot
		}
		if earliest.IsZero() || page.used.Before(earliest) {
			earliest, chosen = page.used, slot
		}
	}
	return chosen
}

func (c *highlightCache) put(key pageKey, resp searchResponse) {
	hits := resp.Hits.Hits
	if len(hits) == 0 || len(hits) > pageSize+1 {
		return
	}
	items := make([]fragment, len(hits))
	size := 0
	for i, h := range hits {
		if h.ID == "" || h.Index == "" || h.Term == 0 || h.Sequence == nil || len(h.Sort) != 2 ||
			len(h.Fields.Revision) != 1 || h.Fields.Revision[0] == 0 {
			return
		}
		text := Highlight{Title: first(h.Highlight["title"]), Body: first(h.Highlight["body"])}
		size += len(h.ID) + len(h.Index) + len(h.Sort[0]) + len(text.Title) + len(text.Body)
		if size > maxHighlightBytes {
			return
		}
		items[i] = fragment{index: h.Index, id: h.ID, score: string(h.Sort[0]), sequence: *h.Sequence,
			term: h.Term, revision: h.Fields.Revision[0], text: text}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pages == nil {
		c.pages = make(map[pageKey]*highlightPage)
	}
	if _, ok := c.pages[key]; !ok {
		c.next = c.victim(time.Now())
		delete(c.pages, c.keys[c.next])
		c.keys[c.next] = key
		c.next = (c.next + 1) % len(c.keys)
	}
	c.pages[key] = &highlightPage{expires: time.Now().Add(highlightLifetime), fragments: items}
}

func (p *highlightPage) apply(resp searchResponse) bool {
	hits := resp.Hits.Hits
	if len(hits) != len(p.fragments) {
		return false
	}
	for i, h := range hits {
		old := p.fragments[i]
		if old.id != h.ID || old.index != h.Index || h.Sequence == nil || *h.Sequence != old.sequence ||
			h.Term != old.term || len(h.Fields.Revision) != 1 || h.Fields.Revision[0] != old.revision ||
			len(h.Sort) != 2 || string(h.Sort[0]) != old.score {
			return false
		}
	}
	for i, f := range p.fragments {
		hits[i].Highlight = map[string][]string{"title": {f.text.Title}, "body": {f.text.Body}}
	}
	return true
}

func (s *Service) firstKeywordPage(ctx context.Context, q, tag string) (searchResponse, error) {
	query, ranking := s.rankPage(ctx, q, tag, true)
	query["seq_no_primary_term"] = true
	// 分片缓存能复用查询阶段，但仍会重复计算 fetch 阶段的高亮。
	// 复查全部首屏的当前版本，再决定能否复用片段。
	key := highlightKey(q, tag)
	if cached := s.fragments.get(key, time.Now()); cached != nil {
		// 重复查询用相同的排序和过滤条件取当前版本，不重复分析正文。
		// 只有这条轻量校验请求使用 ES 分片缓存，一次性长尾词不会挤占它。
		spec := query["highlight"]
		delete(query, "highlight")
		current, err := s.executeWithCache(ctx, query, new(true))
		if err != nil {
			return searchResponse{}, err
		}
		if cached.apply(current) {
			current.ranking = ranking
			return current, nil
		}
		query["highlight"] = spec
	}
	full, err := s.execute(ctx, query)
	if err == nil {
		full.ranking = ranking
		s.fragments.put(key, full)
	}
	return full, err
}
