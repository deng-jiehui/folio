// Package search 用 Elasticsearch 实现笔记的全文搜索、标签浏览与联想（design/07-search.md）。
// ES 负责召回与排序，搜索结果复用 Feed 的批量卡片组装。
package search

import (
	"context"
	"fmt"
	"net/http"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"

	"folio/internal/esutil"
	"folio/internal/semantic"
)

// indexName 是笔记索引的名字。
const (
	indexName = "folio_posts_v3"
	readIndex = "folio_posts_read"
)

// mapping 是笔记索引的结构。
//
//   - title、description、body：全文检索。建索引时用 ik_max_word（切得最细，召回多），
//     查询时用 ik_smart（切得粗，查询词不会被拆得太碎）。
//   - tags：keyword，用于精确匹配；纯标签浏览按 published_at 倒序。
//   - post_id：用于排序兜底（search_after 需要唯一的排序）。
//   - title_suggest：completion 类型，用于输入框联想（前缀匹配，常驻内存，很快）。
var mapping = map[string]any{
	"settings": map[string]any{"number_of_shards": 1, "number_of_replicas": 0},
	"mappings": map[string]any{
		"properties": map[string]any{
			"post_id":       map[string]any{"type": "keyword"},
			"revision":      map[string]any{"type": "long"},
			"visible":       map[string]any{"type": "boolean"},
			"blocks":        map[string]any{"type": "object", "enabled": false},
			"embedding":     map[string]any{"type": "dense_vector", "dims": semantic.Dims, "index": true, "similarity": "cosine"},
			"author_id":     map[string]any{"type": "long"},
			"title":         map[string]any{"type": "text", "analyzer": "ik_max_word", "search_analyzer": "ik_smart"},
			"description":   map[string]any{"type": "text", "analyzer": "ik_max_word", "search_analyzer": "ik_smart"},
			"body":          map[string]any{"type": "text", "analyzer": "ik_max_word", "search_analyzer": "ik_smart"},
			"tags":          map[string]any{"type": "keyword"},
			"published_at":  map[string]any{"type": "date"},
			"title_suggest": map[string]any{"type": "completion"},
		},
	},
}

// EnsureIndex 创建物理索引。读别名在回灌完成后才指向该索引。
func EnsureIndex(ctx context.Context, es *elasticsearch.Client) (bool, error) {
	return esutil.EnsureIndex(ctx, es, indexName, mapping)
}

// PrepareIndex 重试时通过版本控制重复写入，避免删除其他 worker 正在回填的索引。
func (ix *Indexer) PrepareIndex(ctx context.Context) error {
	res, err := (esapi.IndicesExistsAliasRequest{Index: []string{indexName}, Name: []string{readIndex}}).Do(ctx, ix.es)
	if err != nil {
		return fmt.Errorf("check Folio search alias: %w", err)
	}
	_ = res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
	default:
		return fmt.Errorf("check Folio search alias: %s", res.Status())
	}
	if _, err := EnsureIndex(ctx, ix.es); err != nil {
		return err
	}
	if err := ix.Backfill(ctx); err != nil {
		return fmt.Errorf("backfill Folio search index: %w", err)
	}
	return activateIndex(ctx, ix.es)
}

func activateIndex(ctx context.Context, es *elasticsearch.Client) error {
	if err := esutil.Do(ctx, es, esapi.IndicesRefreshRequest{Index: []string{indexName}}, nil); err != nil {
		return err
	}
	// 原子切换读别名，旧物理索引留给回滚；撤回标记无正文，也不参加公开检索。
	body, err := esutil.JSONBody(map[string]any{"actions": []any{
		map[string]any{"remove": map[string]any{"index": "folio_posts_v*", "alias": readIndex, "must_exist": false}},
		map[string]any{"add": map[string]any{"index": indexName, "alias": readIndex, "filter": map[string]any{"term": map[string]bool{"visible": true}}}},
	}})
	if err != nil {
		return err
	}
	return esutil.Do(ctx, es, esapi.IndicesUpdateAliasesRequest{Body: body}, nil)
}
