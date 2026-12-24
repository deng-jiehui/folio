//go:build lab

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/elastic/go-elasticsearch/v8/esapi"
	"golang.org/x/sync/errgroup"

	"folio/internal/config"
	"folio/internal/esutil"
	"folio/internal/idgen"
	"folio/internal/infra"
	"folio/internal/messaging"
	"folio/internal/post"
	"folio/internal/search"
)

type revisedNote struct {
	ID       idgen.ID
	Author   uint64
	Title    string
	Revision uint64
}

// 每轮修改同一批笔记，上一轮的索引不能计入本轮结果。
func recoveryLab(t *testing.T, d *infra.Deps, cfg *config.Config, mode string) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := newServices(cfg, d)
	check(err)
	var notes []revisedNote
	check(d.MySQL.SelectContext(ctx, &notes, `SELECT p.id,p.author_id author,p.title,p.revision FROM lab_posts l JOIN posts p ON l.id=p.id WHERE l.n<10000 ORDER BY l.n`))
	if len(notes) != 10000 {
		t.Fatal("需要先构造样本")
	}
	if mode == "edit" {
		p := notes[0]
		cur, err := s.post.Edit(ctx, p.Author, p.ID)
		check(err)
		title := fmt.Sprintf("labrecovered%d", p.Revision+1)
		draft, err := s.post.SaveDraft(ctx, p.Author, p.ID, post.DraftUpdate{Title: &title, EditVersion: cur.EditVersion})
		check(err)
		_, err = s.post.PublishEdit(ctx, p.Author, p.ID, draft.EditVersion)
		check(err)
		t.Logf("发布成功 %s %s", p.ID, title)
		return
	}
	if mode == "queue" {
		tx, err := d.MySQL.BeginTxx(ctx, nil)
		check(err)
		defer func() { _ = tx.Rollback() }()
		_, err = tx.ExecContext(ctx, `UPDATE posts p JOIN lab_posts l ON l.id=p.id SET title=CONCAT('变更',revision+1,' ',p.title),revision=revision+1,edit_version=edit_version+1 WHERE l.n<10000`)
		check(err)
		for _, p := range notes {
			check(messaging.Append(ctx, tx, "post", p.ID, messaging.PostUpdated, messaging.PostPayload{AuthorID: p.Author}))
		}
		check(tx.Commit())
		return
	}
	var group errgroup.Group
	work, stop := context.WithCancel(ctx)
	defer func() { stop(); check(group.Wait()) }()
	start := time.Now()
	if mode == "send" {
		pending := func() int {
			var n int
			check(d.MySQL.GetContext(ctx, &n, "SELECT COUNT(*) FROM outbox WHERE sent_at IS NULL"))
			return n
		}
		if pending() != len(notes) {
			t.Fatal("待发送数量不符")
		}
		pub := messaging.NewPublisher(d.MySQL, d.Kafka)
		start = time.Now()
		for range 2 {
			group.Go(func() error { return pub.Run(work) })
		}
		for pending() > 0 {
			time.Sleep(20 * time.Millisecond)
		}
		t.Logf("10000 条全部确认 %v", time.Since(start))
		return
	}
	if mode != "verify" {
		ix := search.NewIndexer(d.ES, s.post)
		workers := 1
		if mode == "two" {
			workers = 2
		}
		for range workers {
			c, err := ix.NewConsumer(messaging.ConsumerConfig{Brokers: cfg.Kafka.Brokers})
			check(err)
			group.Go(func() error { return c.Run(work) })
		}
	}
	// 使用搜索接口而非实时按 ID 读取，计入索引刷新时间。最后逐条核对 ID、标题和版本。
	type hit struct {
		ID     idgen.ID    `json:"_id"`
		Source revisedNote `json:"_source"`
	}
	query := func(size int) (int, []hit) {
		body, err := esutil.JSONBody(map[string]any{"query": map[string]any{"term": map[string]any{"revision": notes[0].Revision}}, "size": size, "track_total_hits": true, "_source": []string{"title", "revision"}})
		check(err)
		var resp struct {
			Hits struct {
				Total struct{ Value int }
				Hits  []hit
			}
		}
		check(esutil.Do(ctx, d.ES, esapi.SearchRequest{Index: []string{"folio_posts_read"}, Body: body, AllowPartialSearchResults: new(false)}, &resp))
		return resp.Hits.Total.Value, resp.Hits.Hits
	}
	for {
		n, _ := query(0)
		if n == len(notes) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	elapsed := time.Since(start)
	_, hits := query(len(notes))
	if len(hits) != len(notes) {
		t.Fatal("返回数量不符")
	}
	want := make(map[idgen.ID]string)
	for _, p := range notes {
		want[p.ID] = p.Title
	}
	for _, h := range hits {
		if want[h.ID] != h.Source.Title || h.Source.Revision != notes[0].Revision {
			t.Fatalf("索引不符: %v", h)
		}
		delete(want, h.ID)
	}
	if len(want) != 0 {
		t.Fatalf("缺少 %d 篇", len(want))
	}
	t.Logf("%s 10000 篇可搜 %v，逐篇核对通过", mode, elapsed)
}
