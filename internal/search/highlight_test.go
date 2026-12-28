package search

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
)

type highlightServer struct {
	mu     sync.Mutex
	calls  []string
	change string
	fail   bool
}

func (f *highlightServer) serve(w http.ResponseWriter, req *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("X-Elastic-Product", "Elasticsearch")
	w.Header().Set("Content-Type", "application/json")
	var q map[string]any
	if err := json.NewDecoder(req.Body).Decode(&q); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	path := "完整"
	if q["highlight"] == nil {
		path = "校验"
	}
	if req.URL.Query().Get("request_cache") == "true" {
		path += "缓存"
	}
	if q["seq_no_primary_term"] != true {
		path += "缺版本"
	}
	f.calls = append(f.calls, path)
	if f.fail {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"type":"probe_failure"}}`))
		return
	}
	hit := map[string]any{
		"_index": "v1", "_id": "id-a", "_seq_no": 0, "_primary_term": 2,
		"sort": []any{3.1, "id-a"}, "fields": map[string]any{"revision": []int{2}},
	}
	switch f.change {
	case "改内容":
		hit["_seq_no"] = 1
	case "换主分片":
		hit["_primary_term"] = 3
	case "切索引":
		hit["_index"] = "v2"
	case "换帖子":
		hit["_id"] = "id-b"
	case "修订":
		hit["fields"] = map[string]any{"revision": []int{3}}
	case "缺版本":
		delete(hit, "_seq_no")
	case "无修订":
		delete(hit, "fields")
	case "换分数":
		hit["sort"] = []any{2.3, "id-a"}
	}
	if q["highlight"] != nil {
		hit["highlight"] = map[string][]string{"body": {"正文" + f.change}, "title": {"标题"}}
	}
	hits := []any{hit}
	if f.change == "删除" {
		hits = nil
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{"hits": hits}})
}

func fixtureES(t *testing.T) (*Service, *highlightServer) {
	t.Helper()
	fake := new(highlightServer)
	server := httptest.NewServer(http.HandlerFunc(fake.serve))
	t.Cleanup(server.Close)
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	return NewService(client, nil, nil, nil), fake
}

func (f *highlightServer) next(change string, fail bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.change, f.fail = change, fail
}

func (f *highlightServer) expect(t *testing.T, want ...string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !reflect.DeepEqual(f.calls, want) {
		t.Fatalf("ES 调用 %v，预期 %v", f.calls, want)
	}
}

func TestRepeatKeywordRevalidatesEveryTimeAndIsolatesTags(t *testing.T) {
	s, fake := fixtureES(t)
	for _, q := range [][3]string{{"docker", "Go", ""}, {"docker", "Go", "paired"}, {"docker", "go", ""}, {"Docker", "Go", ""}, {"docker", "Go", ""}} {
		result, _, err := s.keyword(t.Context(), q[0], q[1], q[2])
		if err != nil {
			t.Fatal(err)
		}
		h := result.Hits.Hits[0]
		if first(h.Highlight["body"]) != "正文" || first(h.Highlight["title"]) != "标题" {
			t.Fatal("丢失高亮")
		}
		// 修改返回对象不能污染后续请求的片段。
		h.Highlight["body"][0] = "污染"
	}
	fake.expect(t, "完整", "校验缓存", "完整", "完整", "校验缓存")
}

func TestStaleHighlightsAlwaysRecomputed(t *testing.T) {
	for _, change := range []string{"改内容", "换主分片", "切索引", "换帖子", "修订", "缺版本", "无修订", "换分数", "删除"} {
		t.Run(change, func(t *testing.T) {
			s, fake := fixtureES(t)
			if _, _, err := s.keyword(t.Context(), "q", "", ""); err != nil {
				t.Fatal(err)
			}
			fake.next(change, false)
			result, _, err := s.keyword(t.Context(), "q", "", "")
			if err != nil {
				t.Fatal(err)
			}
			if change == "删除" {
				if len(result.Hits.Hits) != 0 {
					t.Fatal("不能恢复已删除的帖子")
				}
			} else if first(result.Hits.Hits[0].Highlight["body"]) != "正文"+change {
				t.Fatal("错误地复用了旧片段")
			}
			fake.expect(t, "完整", "校验缓存", "完整")
		})
	}
}

func TestProbeFailureNeverReturnsEarlierContent(t *testing.T) {
	s, fake := fixtureES(t)
	if _, _, err := s.keyword(t.Context(), "q", "", ""); err != nil {
		t.Fatal(err)
	}
	fake.next("", true)
	result, _, err := s.keyword(t.Context(), "q", "", "")
	if err == nil || len(result.Hits.Hits) != 0 {
		t.Fatal("查询失败时不能兜底旧片段")
	}
	fake.expect(t, "完整", "校验缓存")
}

func TestNoReuseOfUnverifiableOrOversizedPages(t *testing.T) {
	for _, state := range []string{"无修订", "缺版本", strings.Repeat("x", 70*1024)} {
		s, fake := fixtureES(t)
		fake.next(state, false)
		for range 2 {
			if _, _, err := s.keyword(t.Context(), "q", "", ""); err != nil {
				t.Fatal(err)
			}
		}
		fake.expect(t, "完整", "完整")
	}
}

func TestHighlightCacheExpiryAndCapacity(t *testing.T) {
	s, fake := fixtureES(t)
	for i := 0; i < 129; i++ {
		if _, _, err := s.keyword(t.Context(), string(rune('一'+i)), "", ""); err != nil {
			t.Fatal(err)
		}
	}
	fake.mu.Lock()
	fake.calls = nil
	fake.mu.Unlock()
	if _, _, err := s.keyword(t.Context(), "一", "", ""); err != nil {
		t.Fatal(err)
	}
	fake.expect(t, "完整")
	key := highlightKey("一", "")
	if s.fragments.get(key, time.Now().Add(5*time.Minute)) != nil {
		t.Fatal("过期片段不能再次使用")
	}
	if _, _, err := s.keyword(t.Context(), "一", "", ""); err != nil {
		t.Fatal(err)
	}
	fake.expect(t, "完整", "完整")
}

func TestConcurrentHighlightReuse(t *testing.T) {
	s, _ := fixtureES(t)
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			for range 3 {
				res, _, err := s.keyword(t.Context(), "q", "", "")
				if err != nil || len(res.Hits.Hits) != 1 || first(res.Hits.Hits[0].Highlight["body"]) != "正文" {
					t.Errorf("并发高亮异常 %v", err)
				}
			}
		})
	}
	wg.Wait()
}
