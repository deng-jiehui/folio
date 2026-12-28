package search

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"

	"folio/internal/esutil"
	"folio/internal/idgen"
	"folio/internal/post"
)

func TestStaleIndexCannotRestoreWithdrawnBody(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	title := secretWord()
	id := addPost(t, env, title, "# 章节\n\n某个报错 EADDRINUSE 1.2.3", []string{"dev"})
	old, err := env.svc.posts.Get(ctx, 0, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.posts.SetVisibility(ctx, env.author, id, "private"); err != nil {
		t.Fatal(err)
	}
	if err = env.indexer.sync(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = env.indexer.upsert(ctx, old); err != nil {
		t.Fatal(err)
	}
	refresh(t, env)
	var res struct {
		Source json.RawMessage `json:"_source"`
	}
	if err = esutil.Do(ctx, env.es, esapi.GetRequest{Index: indexName, DocumentID: id.String()}, &res); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(res.Source), title) || strings.Contains(string(res.Source), "EADDRINUSE") {
		t.Fatal("旧任务覆写撤回标记")
	}
	if _, err = env.svc.posts.SetVisibility(ctx, env.author, id, "public"); err != nil {
		t.Fatal(err)
	}
	if err = env.indexer.sync(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = env.indexer.sync(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = env.indexer.upsert(ctx, old); err != nil {
		t.Fatal(err)
	}
	refresh(t, env)
	got, err := env.svc.Candidates(ctx, title, "dev", "", false)
	if err != nil || len(got.Posts) != 1 || got.Posts[0].Revision != 3 || len(got.Posts[0].Blocks) != 2 || got.Posts[0].Blocks[1].Anchor != "L3" {
		t.Fatalf("索引中的修订或定位错误 %v %v", got, err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET hidden_at=NOW(3),revision=revision+1 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	got, err = env.svc.Candidates(ctx, title, "dev", "", false)
	if err != nil || len(got.Posts) != 0 {
		t.Fatal("滞后索引命中了下架帖")
	}
}

func TestPairedRequestsReuseOnlyTheSameKeywordPage(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hits":{"hits":[]}}`))
	}))
	defer server.Close()
	es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(es, nil, nil, post.NewService(nil, nil, nil, "", ""))
	for _, v := range []struct {
		q, tag, id string
		want       int32
	}{
		{"git", "go", "abc-123", 1}, {"git", "go", "abc-123", 1}, {"git", "db", "abc-123", 2}, {"git", "go", "other", 3}, {"git", "", "", 4}, {"git", "", "", 5},
	} {
		_, _, err := s.keyword(t.Context(), v.q, v.tag, v.id)
		if err != nil || calls.Load() != v.want {
			t.Fatalf("%s: %v, ES 请求 %d，期望 %d", v.q, err, calls.Load(), v.want)
		}
	}
}

func TestCancelLastSearchWaiterStopsElasticsearch(t *testing.T) {
	started := make(chan struct{})
	ended := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		close(started)
		select {
		case <-r.Context().Done():
			close(ended)
		case <-time.After(4 * time.Second):
		}
	}))
	defer server.Close()
	es, _ := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{server.URL}})
	s := NewService(es, nil, nil, nil)
	go func() { _, _, _ = s.keyword(ctx, "X", "", "only-reader") }()
	select {
	case <-started:
		cancel()
	case <-time.After(3 * time.Second):
		t.Fatal("检索没有开始")
	}
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("断开后仍在检索")
	}
}

func TestRetrievalRejectsStaleBatchAndTagMismatch(t *testing.T) {
	id, _ := idgen.New()
	pub := map[idgen.ID]*post.Post{id: {ID: id, Revision: 2, Tags: post.Tags{"db"}}}
	if !matches(pub, id, 2, "db") || matches(pub, id, 1, "db") || matches(pub, id, 2, "linux") || matches(nil, id, 2, "") {
		t.Fatal("必须同时匹配来源、修订和标签")
	}
}

func TestConcurrentListJoinsOnlyWhileInFlight(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-time.After(3 * time.Second):
			}
		}
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hits":{"hits":[]}}`))
	}))
	defer server.Close()
	es, _ := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{server.URL}})
	s := NewService(es, nil, nil, nil)
	result := make(chan bool, 2)
	query := func() {
		_, shared, err := s.keyword(t.Context(), "keyword", "tag", "")
		if err != nil {
			t.Error(err)
		}
		result <- shared
	}
	go query()
	<-entered
	go query()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		s.pairs.mu.Lock()
		task := s.pairs.active[pairKey{"", "keyword", "tag"}]
		joined := task != nil && task.waiters == 2
		s.pairs.mu.Unlock()
		if joined || calls.Load() > 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	first, next := <-result, <-result
	if first == next || calls.Load() != 1 {
		t.Fatal("同一首屏并发未合并")
	}
	query()
	if <-result || calls.Load() != 2 {
		t.Fatal("新的 HTTP 请求没有重新查询")
	}
}
