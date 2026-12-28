package search

import (
	"context"
	"slices"
	"time"

	"github.com/elastic/go-elasticsearch/v8/esapi"

	"folio/internal/esutil"
	"folio/internal/idgen"
	"folio/internal/passage"
	"folio/internal/post"
	"folio/internal/semantic"
)

type Candidate struct {
	ID       idgen.ID        `json:"post_id"`
	Title    string          `json:"title"`
	Tags     []string        `json:"-"`
	Revision uint64          `json:"revision"`
	Blocks   []passage.Block `json:"blocks"`
}

type Selection struct {
	Posts       []Candidate
	Keyword     []Candidate
	Shared      bool
	Vector      bool
	TitleRanked bool
}

type rankedID struct {
	id      idgen.ID
	version uint64
	score   float64
}

func hitsForAnswer(response searchResponse) []rankedID {
	hits := make([]rankedID, 0, pageSize)
	for _, h := range response.Hits.Hits {
		id, err := idgen.Parse(h.ID)
		if err != nil || len(h.Fields.Revision) != 1 || h.Fields.Revision[0] == 0 {
			continue
		}
		hits = append(hits, rankedID{id: id, version: h.Fields.Revision[0]})
		if len(hits) == pageSize {
			break
		}
	}
	return hits
}

// 使用倒数排名融合，保留原排名解决同分。候选只信任主库核验过的发布版本。
func fuse(a, b []rankedID) []rankedID {
	merged := make([]rankedID, 0, len(a)+len(b))
	positions := map[idgen.ID]int{}
	for _, list := range [][]rankedID{a, b} {
		for rank, hit := range list {
			pos, exists := positions[hit.id]
			if !exists {
				pos = len(merged)
				positions[hit.id] = pos
				merged = append(merged, hit)
			}
			merged[pos].score += 1 / float64(60+rank+1)
		}
	}
	slices.SortStableFunc(merged, func(i, j rankedID) int {
		if i.score > j.score {
			return -1
		}
		if i.score < j.score {
			return 1
		}
		return 0
	})
	return merged
}

const candidateLimit = 10

// 旧帖或向量服务短暂不可用时，单路精确命中可能被两路都命中的泛相关帖挤出窗口。
// 已查主库的关键词前三若有缺失，保留这三篇，剩余位置按融合次序补齐，不增加 ES 请求。
func preserveKeywords(fused, plain []idgen.ID) []idgen.ID {
	strong := plain[:min(3, len(plain))]
	if !slices.ContainsFunc(strong, func(id idgen.ID) bool { return !slices.Contains(fused, id) }) {
		return fused
	}
	result := slices.Clone(strong)
	for _, id := range fused {
		if !slices.Contains(strong, id) {
			result = append(result, id)
		}
		if len(result) == candidateLimit {
			break
		}
	}
	return result
}

func matches(rows map[idgen.ID]*post.Post, id idgen.ID, revision uint64, tag string) bool {
	p := rows[id]
	return p != nil && revision > 0 && p.Revision == revision && (tag == "" || slices.Contains(p.Tags, tag))
}

// Candidates 与 GET 复用首屏；向量路径有独立时间上限，失败保留关键词路径。
func (s *Service) Candidates(ctx context.Context, q, tag, requestID string, hybrid bool) (Selection, error) {
	var result Selection
	var vectors chan []rankedID
	if hybrid && semantic.Enabled() {
		vctx, cancel := context.WithTimeout(ctx, 420*time.Millisecond)
		defer cancel()
		vectors = make(chan []rankedID, 1)
		go func() { vectors <- s.nearest(vctx, q, tag) }()
	}
	resp, shared, err := s.keyword(ctx, q, tag, requestID)
	if err != nil {
		return result, err
	}
	result.Shared = shared
	result.TitleRanked = resp.ranking != ""
	keyword := hitsForAnswer(resp)
	ranked := keyword
	if vectors != nil {
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case additional := <-vectors:
			if len(additional) > 0 {
				result.Vector = true
				ranked = fuse(ranked, additional)
			}
		}
	}
	if len(ranked) == 0 {
		return result, nil
	}
	ids := make([]idgen.ID, 0, len(ranked))
	for _, r := range ranked {
		ids = append(ids, r.id)
	}
	visible, err := s.posts.PublicPosts(ctx, ids)
	if err != nil {
		return result, err
	}
	var docs []string
	versions := make(map[idgen.ID]uint64)
	// 一次批读两种排名需要的并集，重排失败时不必再请求一次关键词检索。
	top := func(hits []rankedID) []idgen.ID {
		var out []idgen.ID
		for _, r := range hits {
			if !matches(visible, r.id, r.version, tag) {
				continue
			}
			if _, ok := versions[r.id]; !ok {
				docs = append(docs, r.id.String())
				versions[r.id] = r.version
			}
			out = append(out, r.id)
			if len(out) == candidateLimit {
				break
			}
		}
		return out
	}
	fused, plain := top(ranked), top(keyword)
	fused = preserveKeywords(fused, plain)
	if len(docs) == 0 {
		return result, nil
	}
	body, err := esutil.JSONBody(map[string]any{"ids": docs})
	if err != nil {
		return result, err
	}
	var batch struct {
		Docs []struct {
			ID     string    `json:"_id"`
			Found  bool      `json:"found"`
			Source Candidate `json:"_source"`
		} `json:"docs"`
	}
	err = esutil.Do(ctx, s.es, esapi.MgetRequest{Index: readIndex, Body: body, SourceIncludes: []string{"post_id", "revision", "blocks"}}, &batch)
	if err != nil {
		return result, err
	}
	found := map[idgen.ID]Candidate{}
	for _, d := range batch.Docs {
		src := d.Source
		if !d.Found || src.ID.String() != d.ID || src.Revision == 0 || versions[src.ID] != src.Revision {
			continue
		}
		src.Title = visible[src.ID].Title
		src.Tags = visible[src.ID].Tags
		found[src.ID] = src
	}
	inOrder := func(ids []idgen.ID) []Candidate {
		var available []Candidate
		for _, id := range ids {
			if src, ok := found[id]; ok {
				available = append(available, src)
			}
		}
		return available
	}
	result.Posts, result.Keyword = inOrder(fused), inOrder(plain)
	return result, nil
}

func (s *Service) nearest(ctx context.Context, q, tag string) []rankedID {
	vec, err := semantic.Embed(ctx, q, true)
	if err != nil {
		return nil
	}
	knn := map[string]any{"field": "embedding", "query_vector": vec, "k": 15, "num_candidates": 60}
	if tag != "" {
		knn["filter"] = map[string]any{"term": map[string]any{"tags": tag}}
	}
	response, err := s.execute(ctx, map[string]any{"size": 15, "knn": knn, "_source": false, "docvalue_fields": []string{"revision"}})
	if err != nil {
		return nil
	}
	return hitsForAnswer(response)
}
