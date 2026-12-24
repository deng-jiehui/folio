//go:build lab

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"folio/internal/config"
	"folio/internal/idgen"
	"folio/internal/infra"
	"folio/internal/post"
)

type loadRequest struct {
	method, path, token, kind, id string
	sample                        int
}
type loadResult struct {
	elapsed          time.Duration
	detail, download time.Duration
	status           int
	kind             string
}

type loadPage struct {
	Items []struct {
		ID string `json:"id"`
	} `json:"items"`
	Cursor string `json:"next_cursor"`
}

func (r loadRequest) send(ctx context.Context, c *http.Client) loadResult {
	req, err := http.NewRequestWithContext(ctx, r.method, "http://127.0.0.1:8080/api/v1/"+r.path, nil)
	if err != nil {
		panic(err)
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	result := loadResult{kind: r.kind}
	start := time.Now()
	resp, err := c.Do(req)
	if err != nil {
		return result
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	result.elapsed = time.Since(start)
	if err != nil {
		return result
	}
	result.status = resp.StatusCode
	if result.status != 200 {
		return result
	}
	ok := false
	switch r.kind {
	case "detail", "read":
		var note struct {
			ID  string
			URL string `json:"content_url"`
		}
		ok = json.Unmarshal(raw, &note) == nil && note.ID == r.id && note.URL != ""
		if ok && r.kind == "read" {
			result.detail = result.elapsed
			// 客户端直接访问签名地址，不向对象存储转发登录令牌。
			get, err := http.NewRequestWithContext(ctx, http.MethodGet, note.URL, nil)
			if err != nil {
				result.status = -1
				return result
			}
			downloadStart := time.Now()
			file, err := c.Do(get)
			if err != nil {
				result.status = 0
				return result
			}
			body, err := io.ReadAll(file.Body)
			_ = file.Body.Close()
			result.download = time.Since(downloadStart)
			result.elapsed = time.Since(start)
			_, _, expected := sampleNote(r.sample)
			ok = err == nil && file.StatusCode == http.StatusOK && string(body) == expected
		}
	case "write":
		var state struct{ Active *bool }
		ok = json.Unmarshal(raw, &state) == nil && state.Active != nil && *state.Active == (r.method == "PUT")
	case "following":
		var page struct{ Users []json.RawMessage }
		ok = json.Unmarshal(raw, &page) == nil && len(page.Users) > 0
	default:
		var page loadPage
		ok = json.Unmarshal(raw, &page) == nil && len(page.Items) > 0 && page.Items[0].ID != ""
	}
	if !ok {
		result.status = -1
	}
	return result
}

func runLoad(t *testing.T, d *infra.Deps, cfg *config.Config, args []string) {
	if len(args) != 3 {
		t.Fatal("detail|read|mixed|burst 每秒请求数 秒数（突发时为并发数和轮数）")
	}
	rate, _ := strconv.Atoi(args[1])
	seconds, _ := strconv.Atoi(args[2])
	if rate < 1 || rate > 5000 || seconds < 1 || seconds > 180 || (args[0] == "burst" && rate > 256) {
		t.Fatal("无效负载")
	}
	var ids []idgen.ID
	if err := d.MySQL.SelectContext(t.Context(), &ids, "SELECT id FROM lab_posts ORDER BY n"); err != nil || len(ids) != 50000 {
		t.Fatalf("样本不足: %v", err)
	}
	s, err := newServices(cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	tokens := make([]string, 256)
	for i := range tokens {
		pair, err := s.auth.IssueTokens(t.Context(), uint64(9001+i))
		if err != nil {
			t.Fatal(err)
		}
		tokens[i] = pair.AccessToken
	}
	c := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 256}}
	defer c.CloseIdleConnections()
	var first loadPage
	if args[0] == "mixed" {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/api/v1/feed/latest", nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		err = json.NewDecoder(res.Body).Decode(&first)
		_ = res.Body.Close()
		if err != nil || first.Cursor == "" || len(first.Items) == 0 {
			t.Fatalf("首页不可用: %v", err)
		}
	}
	count := rate * seconds
	reqs := make([]loadRequest, count)
	rng := rand.New(rand.NewPCG(42, 23))
	for i := range reqs {
		n := rng.IntN(500)
		if rng.IntN(5) == 0 {
			n = 500 + rng.IntN(len(ids)-500)
		}
		token := tokens[rng.IntN(len(tokens))]
		r := loadRequest{method: "GET", kind: "detail", id: ids[n].String()}
		if args[0] == "read" {
			r.kind, r.sample = "read", n
		}
		if rng.IntN(2) == 0 {
			r.token = token
		}
		if args[0] == "burst" {
			r.id = ids[0].String()
			r.token = ""
		}
		r.path = "posts/" + r.id
		if args[0] == "mixed" {
			x := rng.IntN(100)
			switch {
			case x < 10:
				r.id = first.Items[rng.IntN(len(first.Items))].ID
				r.path = "posts/" + r.id
			case x < 50:
			case x < 75:
				page := rng.IntN(3)
				r.kind = []string{"latest", "next", "hot"}[page]
				r.path = []string{"feed/latest", "feed/latest?cursor=" + url.QueryEscape(first.Cursor), "feed/hot"}[page]
			case x < 90:
				scope := rng.IntN(2)
				r.kind = []string{"search", "tag"}[scope]
				r.path = []string{"search?q=", "search?tag="}[scope] + url.QueryEscape(topics[rng.IntN(len(topics))])
			case x < 98:
				r.kind = "write"
				r.token = token
				r.method = []string{"PUT", "DELETE"}[rng.IntN(2)]
				r.path += []string{"/like", "/fav"}[rng.IntN(2)]
			default:
				author, view := 1+rng.IntN(100), rng.IntN(2)
				r.kind = []string{"author", "following"}[view]
				r.path = fmt.Sprintf("users/%d/%s", author, []string{"posts", "followings"}[view])
			}
		}
		reqs[i] = r
	}
	admin, err := sqlx.Open("mysql", "root:root@tcp(127.0.0.1:3306)/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close() }()
	meter := func() int64 {
		var n int64
		if err := admin.GetContext(t.Context(), &n, "SELECT SUM(COUNT_STAR) FROM performance_schema.events_statements_summary_by_user_by_event_name WHERE USER='folio' AND EVENT_NAME IN ('statement/com/Execute','statement/sql/select')"); err != nil {
			t.Fatal(err)
		}
		return n
	}
	results := make([]loadResult, count)
	before := meter()
	start := time.Now()
	var wg sync.WaitGroup
	if args[0] == "burst" {
		for k := range seconds {
			if err := d.Redis.Del(t.Context(), post.DetailCacheKey(ids[0])).Err(); err != nil {
				t.Fatal(err)
			}
			gate := make(chan struct{})
			for j := range rate {
				i := k*rate + j
				wg.Go(func() { <-gate; results[i] = reqs[i].send(t.Context(), c) })
			}
			close(gate)
			wg.Wait()
		}
	} else {
		// 根据计划时间发出请求。并发已满时单独计为未发出，避免把客户端排队当成服务端吞吐。
		busy := make(chan struct{}, 256)
		for i, r := range reqs {
			time.Sleep(time.Until(start.Add(time.Duration(i) * time.Second / time.Duration(rate))))
			select {
			case busy <- struct{}{}:
				wg.Go(func() { results[i] = r.send(t.Context(), c); <-busy })
			default:
				results[i].status = -2
			}
		}
		wg.Wait()
	}
	duration := time.Since(start)
	queries := meter() - before
	stats := map[string][]time.Duration{}
	failed := map[int]int{}
	for i, v := range results {
		if v.status != 200 {
			if failed[v.status] == 0 {
				t.Logf("首次失败：%s 状态 %d", reqs[i].kind, v.status)
			}
			failed[v.status]++
			continue
		}
		stats[v.kind] = append(stats[v.kind], v.elapsed)
		if v.kind == "read" {
			stats["detail"] = append(stats["detail"], v.detail)
			stats["download"] = append(stats["download"], v.download)
		}
		stats["all"] = append(stats["all"], v.elapsed)
	}
	for key, samples := range stats {
		slices.Sort(samples)
		t.Logf("%s n=%d P50=%v P95=%v P99=%v", key, len(samples), samples[(len(samples)-1)/2], samples[(len(samples)*95-1)/100], samples[(len(samples)*99-1)/100])
	}
	t.Logf("%v ok/s=%.1f SQL=%d errors=%v", args, float64(len(stats["all"]))/duration.Seconds(), queries, failed)
	if len(failed) > 0 {
		t.Fail()
	}
}
