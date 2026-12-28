package semantic

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func TestScoreReuseKeysIncludeWordsAndOrder(t *testing.T) {
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		_, _ = io.WriteString(w, `{"scores":[1,2]}`)
	}))
	defer server.Close()
	t.Setenv("XNS_TITLE_URL", server.URL)
	var wait sync.WaitGroup
	for range 18 {
		wait.Go(func() {
			scores, err := RescoreArchive(t.Context(), "路径排序", []string{"A", "B"})
			if err != nil || len(scores) != 2 || scores[0] != 1 {
				t.Error("缓存结果有误", err)
				return
			}
			scores[0] = 18
		})
	}
	wait.Wait()
	for _, q := range [][]string{{"A", "B"}, {"B", "A"}, {"A", "C"}} {
		scores, err := RescoreArchive(t.Context(), "路径排序", q)
		if err != nil || scores[0] != 1 {
			t.Fatal("不同输入污染", err)
		}
	}
	if n.Load() != 3 {
		t.Fatalf("相同问题和段落次序只能请求一次，实际 %d", n.Load())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := RescoreArchive(ctx, "路径排序", []string{"A", "B"}); err == nil {
		t.Fatal("取消后不应继续")
	}
}

func TestRankingFailuresNeverPersist(t *testing.T) {
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) == 1 {
			_, _ = io.WriteString(w, `{"scores":[1,2]}`)
			return
		}
		_, _ = io.WriteString(w, `{"scores":[3]}`)
	}))
	defer server.Close()
	t.Setenv("XNS_TITLE_URL", server.URL)
	if _, err := RescoreArchive(t.Context(), "按日期排序", []string{"A"}); err == nil {
		t.Fatal("错位分数")
	}
	score, err := RescoreArchive(t.Context(), "按日期排序", []string{"A"})
	if err != nil || score[0] != 3 {
		t.Error("失败后未重试")
	}
}
