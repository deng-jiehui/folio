package answer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elastic/go-elasticsearch/v8/esapi"
	"github.com/minio/minio-go/v7"

	"folio/internal/config"
	"folio/internal/counter"
	"folio/internal/esutil"
	"folio/internal/feed"
	"folio/internal/idgen"
	"folio/internal/infra"
	"folio/internal/interaction"
	"folio/internal/messaging"
	"folio/internal/post"
	"folio/internal/search"
	"folio/internal/user"
)

// 保留真实 ES 查询，在返回服务层的那一刻改变主库权限。
type interceptFinder struct {
	finder
	after func()
}

func (i *interceptFinder) Candidates(ctx context.Context, q, tag, id string, hybrid bool) (search.Selection, error) {
	result, err := i.finder.Candidates(ctx, q, tag, id, hybrid)
	if i.after != nil {
		i.after()
		i.after = nil
	}
	return result, err
}

func testStack(t *testing.T) (*infra.Deps, *post.Service, *search.Service, *search.Indexer) {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("只连接独立集成环境")
	}
	cfg, err := config.Load("../../configs/folio.yaml")
	if err != nil {
		t.Fatal(err)
	}
	deps, err := infra.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { deps.Close() })
	posts := post.NewService(deps.MySQL, deps.MinIO, deps.MinIOUpload, cfg.MinIO.Bucket, cfg.MinIO.PublicBaseURL)
	ix := search.NewIndexer(deps.ES, posts)
	if err := ix.PrepareIndex(t.Context()); err != nil {
		t.Fatal(err)
	}
	users := user.NewService(deps.MySQL, deps.Redis)
	f := feed.NewService(deps.Redis, posts, users, counter.NewService(deps.MySQL), interaction.NewService(deps.MySQL, deps.Redis))
	return deps, posts, search.NewService(deps.ES, deps.Redis, f, posts), ix
}

func TestWithdrawWithBothStoresDelayed(t *testing.T) {
	deps, posts, service, ix := testStack(t)
	ctx := t.Context()
	for _, phase := range []string{"retrieved", "generating", "sources", "paragraph", "prose", "history"} {
		t.Run(phase, func(t *testing.T) {
			// 使用纯字母标记。十六进制 UUID 偶尔会出现 11 位手机号形态，触发正常的脱敏拒答。
			key := "clock" + strings.Map(func(r rune) rune {
				if r == '-' {
					return -1
				}
				if r >= '0' && r <= '9' {
					return 'g' + r - '0'
				}
				return r
			}, mustID(t).String())
			row, err := deps.MySQL.ExecContext(ctx, "INSERT INTO users(email,password_hash,nickname) VALUES (?,'x','延迟验证')", key+"@example.test")
			if err != nil {
				t.Fatal(err)
			}
			aid, err := row.LastInsertId()
			if err != nil {
				t.Fatal(err)
			}
			uid := uint64(aid)
			var ids []idgen.ID
			for n, text := range []string{" 默认选择本机目录。", " 验证时先看路径配置。"} {
				id := mustID(t)
				ids = append(ids, id)
				object := "posts/" + id.String() + "/current.md"
				body := "# 目录\n\n" + key + text
				_, err = deps.MinIO.PutObject(ctx, "folio", object, strings.NewReader(body), int64(len(body)), minio.PutObjectOptions{})
				if err != nil {
					t.Fatal(err)
				}
				_, err = deps.MySQL.ExecContext(ctx, `INSERT INTO posts(id,author_id,visibility,title,tags,content_key,published_at,edit_version)
    VALUES(?,?,'public',?,?,?,NOW(3),17)`, id, uid, key+fmt.Sprint(n), post.Tags{"lag"}, object)
				if err != nil {
					t.Fatal(err)
				}
				if err := ix.Handle(ctx, messaging.Message{Type: messaging.PostPublished, AggregateID: id}); err != nil {
					t.Fatal(err)
				}
			}
			if err := esutil.Do(ctx, deps.ES, esapi.IndicesRefreshRequest{Index: []string{"folio_posts_v3"}}, nil); err != nil {
				t.Fatal(err)
			}
			page, err := service.Search(ctx, 0, key, "lag", "")
			if err != nil || len(page.Items) != 2 {
				t.Fatalf("公开对照应有两篇 %v %d", err, len(page.Items))
			}
			var revoked atomic.Bool
			var modelCalls atomic.Int32
			var leaks atomic.Int32
			revoke := func() {
				if revoked.Swap(true) {
					return
				}
				// 没有启动 worker，事件仍在 outbox。两个派生存储应保持原样。
				for _, id := range ids {
					if _, e := posts.SetVisibility(ctx, uid, id, "private"); e != nil {
						t.Error(e)
					}
				}
			}
			source := &interceptFinder{finder: service}
			if phase == "retrieved" {
				source.after = revoke
			}
			mode := "model"
			if phase == "prose" || phase == "history" {
				mode = "chat"
			}
			// 仅用于检查调用边界与控制撤回时刻。该探针不参与问答性能或质量测量。
			probe := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				if revoked.Load() {
					leaks.Add(1)
				}
				if !strings.Contains(string(data), key) {
					t.Error("探针未收到公开证据")
				}
				modelCalls.Add(1)
				if phase == "generating" {
					revoke()
				}
				if mode == "chat" {
					w.Header().Set("Content-Type", "text/event-stream")
					for _, text := range []string{"第一句解释。\n", "第二句解释。\n"} {
						payload, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": text}}}})
						fmt.Fprintf(w, "data: %s\n\n", payload)
						w.(http.Flusher).Flush()
					}
					fmt.Fprint(w, "data: {\"choices\":[{\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"citations":[1,2]}`}}}})
			}))
			defer probe.Close()
			srv := New(source, posts, deps.Redis, Options{Mode: mode, Model: "probe", Endpoint: probe.URL})
			q := Question{Question: key, RequestID: key, Tag: "lag"}
			var end, token string
			sent, prose := 0, 0
			run := func() {
				srv.Run(ctx, q, func(e Event) error {
					if revoked.Load() && (e.Name == "sources" || e.Name == "paragraph" || e.Name == "prose" || e.Continuation != "") {
						leaks.Add(1)
					}
					if e.Name == "paragraph" {
						sent++
					}
					if e.Name == "prose" {
						prose++
					}
					if e.Continuation != "" {
						token = e.Continuation
					}
					if phase == e.Name {
						revoke()
					}
					end = e.Code
					return nil
				})
			}
			run()
			if phase == "history" {
				if end != "ok" || token == "" || prose != 2 {
					t.Fatalf("首轮没有正确完成 %s %d", end, prose)
				}
				revoke()
				q.FollowUp, q.Continuation = "能继续解释吗？", token
				run()
				q.FollowUp, q.Continuation = "", ""
			}
			if phase == "prose" && (prose != 1 || token != "") {
				t.Fatalf("首次解释发出后未能停止 %d", prose)
			}
			invalidCount := mode == "chat" && sent == 0 || mode == "model" && (phase == "paragraph" && sent != 1 || phase != "paragraph" && sent != 0)
			if end != "withdrawn" || !revoked.Load() || invalidCount {
				t.Fatalf("撤回后未正确停流 %s %d", end, sent)
			}
			for _, id := range ids {
				cached, err := deps.Redis.Get(ctx, post.DetailCacheKey(id)).Result()
				if err != nil || !strings.Contains(cached, key) {
					t.Fatal("Redis 需要有旧快照")
				}
				var doc struct {
					Source struct {
						Body string `json:"body"`
					} `json:"_source"`
				}
				if err := esutil.Do(ctx, deps.ES, esapi.GetRequest{Index: "folio_posts_v3", DocumentID: id.String()}, &doc); err != nil || !strings.Contains(doc.Source.Body, key) {
					t.Fatal("ES 需要有旧正文")
				}
			}
			// 即使在 1.5 秒复用窗口内使用同一请求编号，或发起一次新追问，也不能复用权限。
			run()
			q.FollowUp = "还有什么验证步骤？"
			run()
			if got, err := service.Search(ctx, 0, key, "lag", ""); err != nil || len(got.Items) != 0 {
				t.Fatal("旧详情穿透")
			}
			if titles, err := service.Suggest(ctx, key); err != nil || len(titles) != 0 {
				t.Fatal("联想仍包含撤回标题")
			}
			expected := int32(1)
			if phase == "retrieved" {
				expected = 0
			}
			if modelCalls.Load() != expected || leaks.Load() != 0 || end != "insufficient" {
				t.Fatal("存在越权或追问重用了旧内容")
			}
			t.Logf("延迟 ES + Redis，撤回前原句 %d，正文 %d，探针调用 %d，撤回后泄露 %d，复检及追问 %s", sent, prose, modelCalls.Load(), leaks.Load(), end)
			// 重复投递过时的发布消息，索引只能成为不含正文的撤回标记。
			for _, id := range ids {
				for range 2 {
					if err := ix.Handle(ctx, messaging.Message{Type: messaging.PostPublished, AggregateID: id}); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func mustID(t *testing.T) idgen.ID {
	t.Helper()
	id, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestBudgetRateAndConcurrency(t *testing.T) {
	deps, posts, service, _ := testStack(t)
	s := New(service, posts, deps.Redis, Options{Mode: "extract", Rate: 1, Concurrency: 2, Timeout: time.Second})
	h := endpoint(s)
	code := 0
	addr := fmt.Sprintf("[::%x]:1234", time.Now().Nanosecond()%65535)
	for range 8 {
		r := httptest.NewRequest("POST", "/api/v1/search/answer", strings.NewReader(`{"question":"?"}`))
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code == 429 {
			code++
		}
	}
	if code == 0 {
		t.Fatal("用户限流未生效")
	}
	if _, ok := s.budget(t.Context(), s.options.TokenBudget+1); ok {
		t.Fatal("超出预算仍获许可")
	}
}

func TestAccountingOnDedicatedRedisKey(t *testing.T) {
	deps, posts, svc, _ := testStack(t)
	s := New(svc, posts, deps.Redis, Options{Endpoint: "http://127.0.0.1:18450/answer"})
	ctx := t.Context()
	key := "test:budget:" + mustID(t).String()
	due := ticket{key: key, tokens: 700}
	var res modelResponse
	res.Usage.Prompt = 250
	res.Usage.Completion = 10
	res.Usage.Total = 260
	s.reconcile(ctx, due, res)
	if deps.Redis.Exists(ctx, key).Val() != 0 {
		t.Fatal("不得为已过期的令牌键重建负余额")
	}
	if err := deps.Redis.Set(ctx, key, 1040, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	s.reconcile(ctx, due, res)
	if deps.Redis.Get(ctx, key).Val() != "600" || deps.Redis.TTL(ctx, key).Val() <= 0 {
		t.Fatal("结算未保留其他请求预算或有效期")
	}
	if ok, err := reserve.Run(ctx, deps.Redis, []string{key}, 401, 1000).Int(); err != nil || ok != 0 {
		t.Fatal("日预算限制失效")
	}
}
