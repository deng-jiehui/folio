package search

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"folio/internal/intent"
)

func TestBilingualExpansion(t *testing.T) {
	for _, q := range []string{"git commit --amend", "2026"} {
		if !reflect.DeepEqual(keywordQuery(q, "", intent.Parse(q)), searchQuery(q, "")) {
			t.Errorf("非中文查询发生变化 %s", q)
		}
	}
	const q = "Bash 脚本如何重定向标准输入和日志文件？"
	query := keywordQuery(q, "命令行", intent.Parse(q))
	buf, _ := json.Marshal(query)
	for _, term := range []string{q, "Bash", "redirect", "standard input", "log", "file", "minimum_should_match"} {
		if !strings.Contains(string(buf), term) {
			t.Errorf("缺少 %q", term)
		}
	}
	old := searchQuery(q, "命令行")
	filter := func(d map[string]any) any { return d["query"].(map[string]any)["bool"].(map[string]any)["filter"] }
	if !reflect.DeepEqual(filter(old), filter(query)) || !reflect.DeepEqual(old["sort"], query["sort"]) {
		t.Fatal("不得丢失标签条件或排序")
	}
}

func TestLocalTitleRerank(t *testing.T) {
	s, _ := fixtureES(t)
	var calls atomic.Int32
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"hits":[{"id":"01887ceb-f95d-71a7-9800-d889da667c49","revision":74,"score":1.25}]}`)
	}))
	defer service.Close()
	t.Setenv("XNS_TITLE_URL", service.URL)
	q := "如何在日志中查找请求头"
	query, sig := s.rankedQuery(t.Context(), q, "Go")
	buf, _ := json.Marshal(query)
	for _, token := range []string{"01887ceb-f95d-71a7-9800-d889da667c49", `"revision":74`, `"tags":"Go"`, `"visible":true`} {
		if !strings.Contains(string(buf), token) {
			t.Fatalf("重排丢失约束 %s", token)
		}
	}
	again, same := s.rankedQuery(t.Context(), q, "Go")
	if sig == "" || same != sig || calls.Load() != 1 || !reflect.DeepEqual(again, query) {
		t.Fatal("同一查询未复用召回信号")
	}
	_, diff := s.rankedQuery(t.Context(), q, "Java")
	if diff == same || calls.Load() != 2 {
		t.Fatal("标签之间错误复用")
	}
	cursor := "6.25_01887ceb-f95d-71a7-9800-d889da667c49"
	raw, expected, err := splitRanking(sig+"~"+cursor, false)
	if err != nil || expected != sig || raw != cursor {
		t.Fatal("检索游标丢失")
	}
	for _, broken := range []string{"abc~" + cursor, sig + "~", sig + "~~" + cursor} {
		if _, _, err := splitRanking(broken, false); err == nil {
			t.Errorf("接受了错误游标 %s", broken)
		}
	}
	if _, _, err := splitRanking(sig+"~"+cursor, true); err == nil {
		t.Fatal("不能用相关性游标翻浏览页")
	}
	if _, err := s.nextKeyword(t.Context(), q, "Go", diff); err == nil {
		t.Fatal("排序已变化仍继续翻页")
	}
	fallback, err := s.nextKeyword(t.Context(), q, "Go", "")
	if err != nil || !reflect.DeepEqual(fallback, keywordQuery(q, "Go", intent.Parse(q))) {
		t.Fatal("恢复服务后旧翻页不能突然引入重排")
	}
}

func TestUnavailableTitleServiceKeepsLexical(t *testing.T) {
	s, _ := fixtureES(t)
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer service.Close()
	t.Setenv("XNS_TITLE_URL", service.URL)
	for _, q := range []string{"git commit", "如何通过端口找到进程？", "日志文件"} {
		got, sig := s.rankedQuery(t.Context(), q, "")
		if sig != "" || !reflect.DeepEqual(got, keywordQuery(q, "", intent.Parse(q))) {
			t.Errorf("故障时未正确降级 %s", q)
		}
	}
}
