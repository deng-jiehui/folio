// Package esutil 是 Elasticsearch 底层 client 的几个辅助函数。查询 DSL 直接用 map 按官方文档的 JSON 形状书写。
package esutil

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
)

// ResponseError 保留 ES 的结构化错误类型，调用方无需匹配错误文本。
type ResponseError struct {
	Status int
	Type   string
	body   string
}

func (e *ResponseError) Error() string { return fmt.Sprintf("elasticsearch %d: %s", e.Status, e.body) }

// Do 执行一个 ES 请求，out 不为 nil 时把响应解码到 out。
func Do(ctx context.Context, es *elasticsearch.Client, req esapi.Request, out any) error {
	res, err := req.Do(ctx, es)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()

	if res.IsError() {
		raw, _ := io.ReadAll(res.Body)
		var detail struct {
			Error struct {
				Type string `json:"type"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &detail)
		return &ResponseError{Status: res.StatusCode, Type: detail.Error.Type, body: string(raw)}
	}
	if out == nil {
		return nil
	}
	// UseNumber：解码到 any 的数字保留原文（json.Number），用于精确保留动态字段中的数字
	dec := json.NewDecoder(res.Body)
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("decode elasticsearch response: %w", err)
	}
	return nil
}

// JSONBody 把 v 编码为请求体。
func JSONBody(v any) (io.Reader, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encode elasticsearch request: %w", err)
	}
	return bytes.NewReader(b), nil
}

// EnsureIndex 确保索引存在（不存在时按 mapping 创建），返回这次是否新建了它。
func EnsureIndex(ctx context.Context, es *elasticsearch.Client, name string, mapping map[string]any) (created bool, err error) {
	res, err := esapi.IndicesExistsRequest{Index: []string{name}}.Do(ctx, es)
	if err != nil {
		return false, fmt.Errorf("check index %s: %w", name, err)
	}
	_ = res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		// 已存在
		return false, nil
	case http.StatusNotFound:
		// 不存在：按 mapping 创建
		body, err := JSONBody(mapping)
		if err != nil {
			return false, err
		}
		if err := Do(ctx, es, esapi.IndicesCreateRequest{Index: name, Body: body}, nil); err != nil {
			return false, fmt.Errorf("create index %s: %w", name, err)
		}
		return true, nil
	default:
		return false, fmt.Errorf("check index %s: unexpected status %d", name, res.StatusCode)
	}
}
