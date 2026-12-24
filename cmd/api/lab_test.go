//go:build lab

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"golang.org/x/sync/errgroup"

	"folio/internal/config"
	"folio/internal/feed"
	"folio/internal/infra"
	"folio/internal/messaging"
	"folio/internal/post"
	"folio/internal/search"
)

// TestLabHTTP 在空实验库中先测发布到搜索，再固定笔记和首页候选测缓存。两个阶段不并发。
func TestLabHTTP(t *testing.T) {
	if os.Getenv("FOLIO_LAB") != "1" {
		t.Skip("仅限 scripts/lab.sh")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load("../../configs/folio.yaml")
	check(err)
	cfg.Auth.PrivateKeyPath = "../../" + cfg.Auth.PrivateKeyPath
	cfg.Auth.PublicKeyPath = "../../" + cfg.Auth.PublicKeyPath
	d, err := infra.Open(cfg)
	check(err)
	defer d.Close()
	var n int
	check(d.MySQL.GetContext(ctx, &n, "SELECT COUNT(*) FROM posts"))
	if n != 0 {
		t.Fatal("需要空实验库")
	}
	s, err := newServices(cfg, d)
	check(err)
	old := slog.Default()
	defer slog.SetDefault(old)
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	server := httptest.NewServer(newRouter(d, s))
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	get := func(path, token string) ([]byte, time.Duration) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/v1/"+path, nil)
		check(err)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		start := time.Now()
		res, err := client.Do(req)
		check(err)
		raw, err := io.ReadAll(res.Body)
		check(err)
		check(res.Body.Close())
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d %s", path, res.StatusCode, raw)
		}
		return raw, time.Since(start)
	}
	ix := search.NewIndexer(d.ES, s.post)
	check(ix.PrepareIndex(ctx))
	kafka := messaging.ConsumerConfig{Brokers: cfg.Kafka.Brokers}
	publisher := messaging.NewPublisher(d.MySQL, d.Kafka)
	work, stop := context.WithCancel(ctx)
	var group errgroup.Group
	defer func() {
		if work.Err() == nil {
			stop()
			check(group.Wait())
		}
	}()
	for range 2 {
		index, err := ix.NewConsumer(kafka)
		check(err)
		cache, err := feed.NewInvalidator(kafka, d.Redis)
		check(err)
		group.Go(func() error { return index.Run(work) })
		group.Go(func() error { return cache.Run(work) })
	}
	var delays []time.Duration
	for i := range 31 {
		author := uint64(i + 1)
		_, err := d.MySQL.ExecContext(ctx, "INSERT INTO users(id,email,nickname,password_hash) VALUES (?,?,?,'x')", author, fmt.Sprintf("lab-%d@example.com", author), fmt.Sprintf("作者%d", author))
		check(err)
		id, err := s.post.CreateDraft(ctx, author)
		check(err)
		up, err := s.post.PresignUpload(ctx, author, id, "content", "text/markdown")
		check(err)
		put, err := http.NewRequestWithContext(ctx, "PUT", up.UploadURL, bytes.NewBufferString(strings.Repeat("学习笔记。", 256)))
		check(err)
		res, err := client.Do(put)
		check(err)
		check(res.Body.Close())
		if res.StatusCode != 200 {
			t.Fatal(res.StatusCode)
		}
		word := fmt.Sprintf("folioexample%c%c", 'a'+i/26, 'a'+i%26)
		title := "Go 事务隔离与索引实践 " + word
		desc := strings.Repeat("记录一次慢查询的排查过程。", 6)
		draft, err := s.post.SaveDraft(ctx, author, id, post.DraftUpdate{Title: &title, Description: &desc, ObjectKey: &up.ObjectKey, EditVersion: 1})
		check(err)
		_, err = s.post.Publish(ctx, author, id, "public", draft.EditVersion)
		check(err)
		start := time.Now()
		if i == 0 {
			time.Sleep(2 * time.Second)
			check(d.MySQL.GetContext(ctx, &n, "SELECT COUNT(*) FROM outbox WHERE sent_at IS NULL"))
			if n != 1 {
				t.Fatal(n)
			}
			for range 2 {
				group.Go(func() error { return publisher.Run(work) })
			}
		}
		for {
			raw, _ := get("search?q="+word, "")
			var page search.Page
			check(json.Unmarshal(raw, &page))
			if len(page.Items) == 1 && page.Items[0].ID == id {
				break
			}
			if time.Since(start) > 15*time.Second {
				t.Fatalf("search timeout: %s", word)
			}
			time.Sleep(50 * time.Millisecond)
		}
		if i == 0 {
			t.Logf("暂停转发 2s，首条可搜 %s", time.Since(start))
		} else {
			delays = append(delays, time.Since(start))
		}
		// 打散下一次提交相对于轮询、刷新周期的位置。
		time.Sleep(time.Duration(i*137%500) * time.Millisecond)
	}
	slices.Sort(delays)
	t.Logf("可搜 n=30 p50=%s p95=%s max=%s", delays[14], delays[28], delays[29])
	stop()
	check(group.Wait())
	path := "feed/latest"
	raw, _ := get(path, "")
	var page feed.Page
	check(json.Unmarshal(raw, &page))
	if len(page.Items) != 20 {
		t.Fatal(len(page.Items))
	}
	var keys []string
	for i, item := range page.Items {
		keys = append(keys, post.DetailCacheKey(item.ID))
		_, err := d.MySQL.ExecContext(ctx, `INSERT INTO post_likes(user_id,post_id) WITH RECURSIVE seq AS
			(SELECT 1 n UNION ALL SELECT n+1 FROM seq WHERE n<?) SELECT n,? FROM seq`, 1000/(i+1), item.ID)
		check(err)
	}
	// 选取样本页时已经回填了点赞前的详情。
	check(d.Redis.Del(ctx, keys...).Err())
	pair, err := s.auth.IssueTokens(ctx, 1000)
	check(err)
	admin, err := sqlx.Open("mysql", "root:root@tcp(127.0.0.1:3306)/")
	check(err)
	defer func() { check(admin.Close()) }()
	meter := func() int {
		var v int
		check(admin.GetContext(ctx, &v, `SELECT SUM(COUNT_STAR) FROM performance_schema.events_statements_summary_by_user_by_event_name
		WHERE USER='folio' AND EVENT_NAME IN ('statement/com/Execute','statement/sql/select')`))
		return v
	}
	// 同一篇真实发布的笔记，交替测量详情命中与强制回源。删除缓存不计入请求耗时。
	detailPath := "posts/" + page.Items[0].ID.String()
	for round := range 3 {
		for j := range 2 {
			hit := (round+j)%2 == 1
			for range 10 {
				get(detailPath, "")
			}
			before := meter()
			var samples []time.Duration
			for range 100 {
				if !hit {
					check(d.Redis.Del(ctx, keys[0]).Err())
				}
				body, elapsed := get(detailPath, "")
				var got post.PostResponse
				check(json.Unmarshal(body, &got))
				if got.ID != page.Items[0].ID || got.Title != page.Items[0].Title || got.ContentURL == "" || got.Counts == nil || got.Likes != 1000 {
					t.Fatal("详情内容或计数不符")
				}
				samples = append(samples, elapsed)
			}
			queries := meter() - before
			slices.Sort(samples)
			t.Logf("detail round=%d hit=%t n=100 p50=%s p95=%s sql=%d", round, hit, samples[49], samples[94], queries)
		}
	}
	for round := range 3 {
		for j := range 3 {
			hits := ((j + round) % 3) * 10
			check(d.Redis.Del(ctx, keys...).Err())
			for _, it := range page.Items[:hits] {
				get("posts/"+it.ID.String(), "")
			}
			for _, token := range []string{"", pair.AccessToken} {
				// 列表会主动回填，计时前恢复本组约定的未命中项。
				resetMisses := func() {
					if hits < len(keys) {
						check(d.Redis.Del(ctx, keys[hits:]...).Err())
					}
				}
				for range 10 {
					resetMisses()
					get(path, token)
				}
				before := meter()
				var samples []time.Duration
				for range 100 {
					resetMisses()
					raw, latency := get(path, token)
					samples = append(samples, latency)
					var got feed.Page
					check(json.Unmarshal(raw, &got))
					if len(got.Items) != 20 {
						t.Fatal("short page")
					}
					for i, it := range got.Items {
						if it.ID != page.Items[i].ID || *it.Likes != uint32(1000/(i+1)) {
							t.Fatal("candidate or count changed")
						}
					}
				}
				queries := meter() - before
				count, err := d.Redis.Exists(ctx, keys...).Result()
				check(err)
				if count != int64(len(keys)) {
					t.Fatal("列表未回填整页公开详情")
				}
				slices.Sort(samples)
				t.Logf("round=%d hits=%d login=%t n=100 p50=%s p95=%s sql=%d", round, hits, token != "", samples[49], samples[94], queries)
			}
		}
	}
}
