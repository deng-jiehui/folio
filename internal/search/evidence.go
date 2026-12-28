package search

import (
	"context"
	"strings"

	"github.com/elastic/go-elasticsearch/v8/esapi"

	"folio/internal/esutil"
	"folio/internal/idgen"
	"folio/internal/intent"
	"folio/internal/post"
)

const bodyLimit = 12

// 在全文中找同一主题下能覆盖多个概念的帖子。每组只取最高分，避免一个同义词反复加权。
func bodyQuery(parsed intent.EvidenceQuery, tag string) map[string]any {
	const commonTerms = " file data user value return contains distinct preserve current running first task access record only command output specific local text object changes default example "
	groups := make([]any, 0, len(parsed.Groups))
	for _, terms := range parsed.Groups {
		choices := make([]any, 0, len(terms))
		for i, word := range terms {
			match := map[string]any{"fields": []string{"body", "title^1.2"}, "query": word}
			if i > 0 {
				match["boost"] = 0.8
			}
			if strings.Contains(word, " ") {
				match["type"] = "phrase"
			}
			choices = append(choices, map[string]any{"multi_match": match})
		}
		boost := 1.0
		if strings.Contains(commonTerms, " "+terms[0]+" ") {
			boost = 0.5
		}
		groups = append(groups, map[string]any{"dis_max": map[string]any{"queries": choices, "boost": boost}})
	}
	filters := []any{map[string]any{"term": map[string]any{"visible": true}}}
	if tag != "" {
		filters = append(filters, map[string]any{"term": map[string]any{"tags": tag}})
	}
	query := map[string]any{
		"filter": filters,
		"must":   []any{map[string]any{"bool": map[string]any{"should": groups, "minimum_should_match": max(2, (len(groups)+1)/2)}}},
	}
	if len(parsed.Tags) > 0 {
		query["should"] = []any{fixedMatch(map[string]any{"terms": map[string]any{"tags": parsed.Tags}}, 26)}
	}
	return map[string]any{
		"size": bodyLimit, "track_total_hits": false, "_source": []string{"post_id", "revision", "blocks"},
		"query": map[string]any{"bool": query},
		"sort":  []any{map[string]any{"_score": "desc"}, map[string]any{"post_id": "desc"}},
	}
}

func visibleBodies(docs []Candidate, rows map[idgen.ID]*post.Post, tag string) []Candidate {
	var result []Candidate
	for _, src := range docs {
		if !matches(rows, src.ID, src.Revision, tag) || rows[src.ID].Hidden {
			continue
		}
		src.Title = rows[src.ID].Title
		src.Tags = rows[src.ID].Tags
		result = append(result, src)
	}
	return result
}

// BodyCandidates 不发布、不缓存索引中的段落。主库版本不符、下架或越过标签范围的候选直接丢弃。
func (s *Service) BodyCandidates(ctx context.Context, parsed intent.EvidenceQuery, tag string) ([]Candidate, error) {
	if len(parsed.Groups) < 2 {
		return nil, nil
	}
	body, err := esutil.JSONBody(bodyQuery(parsed, tag))
	if err != nil {
		return nil, err
	}
	var page struct {
		Hits struct {
			Hits []struct {
				ID     string    `json:"_id"`
				Source Candidate `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	err = esutil.Do(ctx, s.es, esapi.SearchRequest{Index: []string{readIndex}, Body: body}, &page)
	if err != nil {
		return nil, err
	}
	var ids []idgen.ID
	var docs []Candidate
	for _, hit := range page.Hits.Hits {
		src := hit.Source
		if src.Revision > 0 && src.ID.String() == hit.ID {
			docs = append(docs, src)
			ids = append(ids, src.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.posts.PublicPosts(ctx, ids)
	if err != nil {
		return nil, err
	}
	return visibleBodies(docs, rows, tag), nil
}
