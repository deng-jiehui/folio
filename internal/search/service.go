package search

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
	"github.com/redis/go-redis/v9"

	"folio/internal/esutil"
	"folio/internal/feed"
	"folio/internal/idgen"
	"folio/internal/passage"
	"folio/internal/post"
)

// 搜索的参数。
const (
	pageSize    = feed.PageSize
	suggestSize = 5
)

var errBadCursor = errors.New("cursor must be a value returned by the previous page")

// Service 执行搜索，结果的展示复用 Feed。
type Service struct {
	es        *elasticsearch.Client
	rdb       *redis.Client
	feed      *feed.Service
	posts     *post.Service
	pairs     pairedQueries
	fragments highlightCache
	titles    titleCache
}

// NewService 创建搜索服务。
func NewService(es *elasticsearch.Client, rdb *redis.Client, feed *feed.Service, posts *post.Service) *Service {
	return &Service{es: es, rdb: rdb, feed: feed, posts: posts}
}

// Highlight 是命中片段，关键词用 <em></em> 包裹。
type Highlight struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
}

// Result 是一条搜索结果：Feed 中的展示数据加上命中片段。
type Result struct {
	feed.Item
	Highlight Highlight `json:"highlight"`
}

// Page 是一页搜索结果。
type Page struct {
	Items      []Result `json:"items"`
	NextCursor string   `json:"next_cursor"` // 为空表示没有下一页
}

// searchResponse 是 ES 搜索响应中用到的部分。
type searchResponse struct {
	ranking string
	Hits    struct {
		Hits []struct {
			ID        string              `json:"_id"`
			Index     string              `json:"_index"`
			Sequence  *uint64             `json:"_seq_no"`
			Term      uint64              `json:"_primary_term"`
			Sort      []json.RawMessage   `json:"sort"`
			Highlight map[string][]string `json:"highlight"`
			Fields    struct {
				Revision []uint64 `json:"revision"`
			} `json:"fields"`
		} `json:"hits"`
	} `json:"hits"`
}

// Search 有关键词时按相关性搜索，否则按首次发布时间浏览。两种查询都可以限定标签。
func (s *Service) Search(ctx context.Context, viewerID uint64, q, tag, cursor string) (Page, error) {
	return s.searchPage(ctx, viewerID, q, tag, cursor, "")
}

func (s *Service) searchPage(ctx context.Context, viewerID uint64, q, tag, cursor, requestID string) (Page, error) {
	byTime := q == ""
	raw, signature, err := splitRanking(cursor, byTime)
	if err != nil {
		return Page{}, err
	}
	after, err := decodeCursor(raw, byTime, tag)
	if err != nil {
		return Page{}, err
	}
	var resp searchResponse
	if !byTime && after == nil {
		resp, _, err = s.keyword(ctx, q, tag, requestID)
	} else {
		query := latestQuery(tag)
		if !byTime {
			query, err = s.nextKeyword(ctx, q, tag, signature)
			if err != nil {
				return Page{}, err
			}
		}
		if after != nil {
			query["search_after"] = after
		}
		resp, err = s.execute(ctx, query)
	}
	if err != nil {
		return Page{}, err
	}

	hits := resp.Hits.Hits
	hasMore := len(hits) > pageSize
	if hasMore {
		hits = hits[:pageSize]
	}
	ids := make([]idgen.ID, 0, len(hits))
	var highlights map[idgen.ID]Highlight
	filter := feed.DiscoveryFilter{Tag: tag}
	if !byTime {
		highlights = make(map[idgen.ID]Highlight, len(hits))
		filter.Revisions = make(map[idgen.ID]uint64, len(hits))
	}
	for _, h := range hits {
		id, err := idgen.Parse(h.ID)
		if err != nil {
			return Page{}, fmt.Errorf("bad document id %q: %w", h.ID, err)
		}
		if !byTime {
			// 无法确认命中片段属于哪一版时跳过该条，游标仍按原始候选计算。
			if len(h.Fields.Revision) != 1 || h.Fields.Revision[0] == 0 {
				continue
			}
			filter.Revisions[id] = h.Fields.Revision[0]
			highlights[id] = Highlight{Title: first(h.Highlight["title"]), Body: first(h.Highlight["body"])}
		}
		ids = append(ids, id)
	}

	items, err := s.feed.DiscoveryItems(ctx, viewerID, ids, filter)
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: make([]Result, 0, len(items))}
	for _, it := range items {
		page.Items = append(page.Items, Result{Item: it, Highlight: highlights[it.ID]})
	}
	if hasMore {
		last := hits[len(hits)-1]
		page.NextCursor = encodeCursor(last.Sort[0], last.ID, byTime, tag)
		if after == nil {
			signature = resp.ranking
		}
		if signature != "" {
			page.NextCursor = signature + "~" + page.NextCursor
		}
	}
	return page, nil
}

// 仅在中文和技术标识符混排时补充相关性信号。纯数字、纯中文和纯命令沿用原查询。
func focusTerms(q string) string {
	if strings.IndexFunc(q, func(r rune) bool { return unicode.Is(unicode.Han, r) }) < 0 {
		return ""
	}
	tokens := passage.TechnicalTokens(q)
	for _, t := range tokens {
		if strings.IndexFunc(t, unicode.IsLetter) >= 0 {
			return strings.Join(tokens, " ")
		}
	}
	return ""
}

// searchQuery 构造搜索的查询 DSL：
//
//   - 召回：multi_match 在标题、摘要、正文中匹配，权重 3 : 2 : 1，标题命中最重要。
//   - 过滤：标签放在 bool.filter 中，只筛选、不参与打分，结果还可以被 ES 缓存。
//   - 排序：按内容相关性得分倒序，同分时按笔记 ID 倒序，让 search_after 能定位到唯一的位置。
func searchQuery(q, tag string) map[string]any {
	fields := []string{"title^3", "description^2", "body"}
	boolQuery := map[string]any{
		"must": []any{
			map[string]any{"multi_match": map[string]any{
				"query":  q,
				"fields": fields,
			}},
		},
	}
	// 同一字段同时提到命令及其参数、错误码的文章优先，仍允许不同文章各回答一部分。
	if focus := focusTerms(q); focus != "" {
		boolQuery["should"] = []any{map[string]any{"multi_match": map[string]any{
			"query": focus, "fields": fields, "operator": "and",
		}}}
	}
	if tag != "" {
		boolQuery["filter"] = []any{map[string]any{"term": map[string]any{"tags": tag}}}
	}

	return map[string]any{
		"size":             pageSize + 1,
		"_source":          false,
		"track_total_hits": false,
		"docvalue_fields":  []string{"revision"},
		"query":            map[string]any{"bool": boolQuery},
		"sort": []any{
			map[string]any{"_score": "desc"},
			map[string]any{"post_id": "desc"},
		},
		"highlight": map[string]any{
			"pre_tags":  []string{"<em>"},
			"post_tags": []string{"</em>"},
			"fields": map[string]any{
				"title": map[string]any{"number_of_fragments": 0},                      // 整个标题
				"body":  map[string]any{"fragment_size": 80, "number_of_fragments": 1}, // 正文中的一个片段
			},
		},
	}
}

// latestQuery 按首次发布时间和笔记 ID 倒序浏览，可选一个标签精确筛选。
func latestQuery(tag string) map[string]any {
	query := map[string]any{
		"size":             pageSize + 1,
		"_source":          false,
		"track_total_hits": false,
		"sort": []any{
			map[string]any{"published_at": "desc"},
			map[string]any{"post_id": "desc"},
		},
	}
	if tag != "" {
		query["query"] = map[string]any{"bool": map[string]any{
			"filter": map[string]any{"term": map[string]any{"tags": tag}},
		}}
	}
	return query
}

type suggestion struct {
	ID     string `json:"_id"`
	Text   string `json:"text"`
	Source struct {
		Title    string `json:"title"`
		Revision uint64 `json:"revision"`
		Visible  bool   `json:"visible"`
	} `json:"_source"`
}

// 联想字段可能只保存标题前段。只展示索引完整标题、版本和主库公开记录都一致的标题。
func (o suggestion) currentTitle(p *post.Post) string {
	if p == nil || !o.Source.Visible || o.Source.Revision == 0 || o.Source.Revision != p.Revision ||
		o.Source.Title != p.Title || o.Text == "" || !strings.HasPrefix(p.Title, o.Text) {
		return ""
	}
	return p.Title
}

// Suggest 返回标题以 prefix 开头的笔记标题，用于输入框联想。
func (s *Service) Suggest(ctx context.Context, prefix string) ([]string, error) {
	body, err := esutil.JSONBody(map[string]any{
		"size":    0,
		"_source": []string{"title", "revision", "visible"},
		"suggest": map[string]any{"titles": map[string]any{
			"prefix": prefix,
			"completion": map[string]any{
				"field":           "title_suggest",
				"size":            suggestSize,
				"skip_duplicates": true,
			},
		}},
	})
	if err != nil {
		return nil, err
	}

	var resp struct {
		Suggest struct {
			Titles []struct {
				Options []suggestion `json:"options"`
			} `json:"titles"`
		} `json:"suggest"`
	}
	if err := esutil.Do(ctx, s.es, esapi.SearchRequest{Index: []string{readIndex}, Body: body, AllowPartialSearchResults: new(false)}, &resp); err != nil {
		return nil, fmt.Errorf("suggest: %w", err)
	}

	ids := make([]idgen.ID, 0, suggestSize)
	candidates := make(map[idgen.ID]suggestion, suggestSize)
	for _, t := range resp.Suggest.Titles {
		for _, o := range t.Options {
			id, err := idgen.Parse(o.ID)
			if err != nil {
				return nil, fmt.Errorf("bad suggestion id %q: %w", o.ID, err)
			}
			ids = append(ids, id)
			candidates[id] = o
		}
	}
	// 联想同样可能命中已撤下的标题，整批查询当前公开版。
	visible, err := s.posts.PublicPosts(ctx, ids)
	if err != nil {
		return nil, err
	}
	titles := make([]string, 0, len(ids))
	for _, id := range ids {
		if title := candidates[id].currentTitle(visible[id]); title != "" {
			titles = append(titles, title)
		}
	}
	return titles, nil
}

// encodeCursor 保留 ES 返回的数值精度，并区分得分与发布时间游标。
func encodeCursor(value json.RawMessage, id string, byTime bool, tag string) string {
	cursor := string(value) + "_" + id
	if byTime {
		return "latest_" + cursor + "_" + base64.RawURLEncoding.EncodeToString([]byte(tag))
	}
	return cursor
}

// decodeCursor 把游标还原为 search_after 的参数，空字符串表示第一页。
func decodeCursor(cursor string, byTime bool, tag string) ([]any, error) {
	if cursor == "" {
		return nil, nil
	}
	cursor, timeCursor := strings.CutPrefix(cursor, "latest_")
	value, idPart, ok := strings.Cut(cursor, "_")
	if !ok || timeCursor != byTime {
		return nil, errBadCursor
	}
	if byTime {
		// 切换标签后沿用旧位置会跳过新列表开头的笔记。
		var cursorTag string
		idPart, cursorTag, ok = strings.Cut(idPart, "_")
		if !ok || cursorTag != base64.RawURLEncoding.EncodeToString([]byte(tag)) {
			return nil, errBadCursor
		}
	}
	id, err := idgen.Parse(idPart)
	if err != nil {
		return nil, errBadCursor
	}
	if byTime {
		millis, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return nil, errBadCursor
		}
		return []any{millis, id.String()}, nil
	}
	score, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(score) || math.IsInf(score, 0) {
		return nil, errBadCursor
	}
	return []any{score, id.String()}, nil
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}
