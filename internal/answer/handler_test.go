package answer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"folio/internal/search"
	"github.com/gin-gonic/gin"
)

func endpoint(s *Service) http.Handler {
	r := gin.New()
	s.RegisterRoutes(r.Group("/api/v1"), func(c *gin.Context) { c.Next() })
	return r
}
func request(t *testing.T, r http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/search/answer", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}
func TestHTTPStream(t *testing.T) {
	f := sample()
	srv := New(f, f, nil, Options{})
	r := endpoint(srv)
	for _, bad := range []string{`{}`, `{"question":" "}`, `{"question":"ok","request_id":"a\nb"}`, `{"question":"x","follow_up":"y","history":[1]}`, `{"question":"ok"}{}`, `{"question":"` + strings.Repeat("题", 501) + `"}`} {
		if w := request(t, r, bad); w.Code != 400 {
			t.Errorf("无效参数未被拦截 %d", w.Code)
		}
	}
	const q = `{"request_id":"request-123","question":"` + question + `"}`
	w := request(t, r, q)
	if !w.Flushed || w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/event-stream") || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Accel-Buffering") != "no" {
		t.Fatal("SSE 响应头错误", w.Header())
	}
	data := w.Body.String()
	if !strings.HasPrefix(data, "event: status\n") || !strings.Contains(data, "event: paragraph\n") || !strings.Contains(data, "event: done\n") || strings.Count(data, `"request_id":"request-123"`) != 6 {
		t.Fatal("响应顺序错误", data)
	}
	srv.slots <- struct{}{}
	limit := New(f, f, nil, Options{Concurrency: 1})
	limit.slots <- struct{}{}
	if w := request(t, endpoint(limit), q); w.Code != 429 {
		t.Error("超出并发限制")
	}
	before := f.calls
	disabled := request(t, endpoint(New(f, f, nil, Options{Mode: "off"})), q)
	if !strings.Contains(disabled.Body.String(), `"code":"disabled"`) || before != f.calls {
		t.Error("关闭问答后仍检索")
	}
}

type blocked struct{}

func (blocked) Candidates(ctx context.Context, q, tag, id string, hybrid bool) (search.Selection, error) {
	<-ctx.Done()
	return search.Selection{}, ctx.Err()
}
func TestTimeoutDisconnectAndUnrelatedFollowUp(t *testing.T) {
	f := sample()
	s := New(blocked{}, f, nil, Options{Timeout: 20 * time.Millisecond})
	var last Event
	s.Run(t.Context(), Question{Question: question}, func(e Event) error { last = e; return nil })
	if last.Code != "timeout" {
		t.Fatal("未在总超时内中断")
	}
	n := 0
	New(f, f, nil, Options{}).Run(t.Context(), Question{Question: question}, func(e Event) error { n++; return errors.New("disconnected") })
	if f.calls != 0 || n != 1 {
		t.Fatal("断开后仍继续检索")
	}
	if got := paragraphs(record(t, f, Question{Question: question, FollowUp: "MongoDB 9.13 的用法？"}, Options{}, nil)); len(got) > 0 {
		t.Fatal("追问未重新核查")
	}
}
func TestModelBoundaries(t *testing.T) {
	for _, bad := range []string{"http://not-authorized.invalid/v1/chat/completions", "https://other.invalid/chat", "http://127.0.0.1:1/?token=x", "https://me@example.test/chat", "ftp://127.0.0.1/chat"} {
		if (Options{Endpoint: bad, AuthorizedOrigin: "https://example.test"}).authorized() {
			t.Error("越权模型地址", bad)
		}
	}
	for _, bad := range []string{`{"citations":[1,1]}`, `{"citations":[0]}`, `{"citations":[4]}`, `{"citations":null}`, `{"citations":[1],"message":"伪造"}`, `{"citations":[1]} trailing`, `{}`} {
		if _, ok := selection(bad, 3); ok {
			t.Error("接受了无效模型选择", bad)
		}
	}
	f := sample()
	ev := record(t, f, Question{Question: question}, Options{Mode: "model", Endpoint: "http://127.0.0.1:1/", Model: "fixture", TokenBudget: 1}, nil)
	stats := ev[len(ev)-1].Stats
	if stats.Fallback != "budget" || stats.ModelCalls != 0 {
		t.Error("令牌预算失效", stats)
	}
}
