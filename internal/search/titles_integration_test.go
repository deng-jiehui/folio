package search

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"folio/internal/idgen"
	"folio/internal/semantic"
)

// 模拟一个已落后于主库的标题快照，真实执行 ES 过滤、翻页、主库及对象正文检查。
func TestRankedPageRechecksPublishedRevisions(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	tag := secretWord()
	q := "如何调整日期边界"
	add := func(label string, revision uint64) semantic.TitleHit {
		id := addPost(t, env, secretWord(), secretWord(), []string{label})
		return semantic.TitleHit{ID: id, Revision: revision, Score: 3}
	}
	candidates := []semantic.TitleHit{add(secretWord(), 1), add(tag, 2)}
	want := make([]idgen.ID, pageSize+1)
	for i := range want {
		hit := add(tag, 1)
		candidates = append(candidates, hit)
		want[i] = hit.ID
	}
	refresh(t, env)
	var offline atomic.Bool
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path != "/related" {
			t.Error("意外请求", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": candidates})
	}))
	defer model.Close()
	t.Setenv("XNS_TITLE_URL", model.URL)

	first, err := env.svc.Search(ctx, 0, q, tag, "")
	if err != nil || len(first.Items) != pageSize || first.NextCursor == "" {
		t.Fatalf("重排首屏异常 %v %d", err, len(first.Items))
	}
	for i, it := range first.Items {
		if it.ID != want[i] {
			t.Fatalf("错误排序、标签或版本 %d", i)
		}
	}
	last, err := env.svc.Search(ctx, 0, q, tag, first.NextCursor)
	if err != nil || len(last.Items) != 1 || last.Items[0].ID != want[pageSize] || last.NextCursor != "" {
		t.Fatalf("跨页重复或遗漏 %v %d", err, len(last.Items))
	}
	// ES 还没有同步。热缓存仍会选中旧编号，不能返回私有或修订后的内容。
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility='private' WHERE id=?", want[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET revision=revision+1 WHERE id=?", want[1]); err != nil {
		t.Fatal(err)
	}
	again, err := env.svc.Search(ctx, env.author, q, tag, "")
	if err != nil || len(again.Items) != pageSize-2 || again.Items[0].ID != want[2] {
		t.Fatalf("旧快照绕过了列表核验 %v %d", err, len(again.Items))
	}
	selected, err := env.svc.Candidates(ctx, q, tag, "", false)
	if err != nil || !selected.TitleRanked || len(selected.Posts) == 0 || selected.Posts[0].ID != want[2] {
		t.Fatalf("问答未核验最新版本 %v", err)
	}
	for _, row := range selected.Posts {
		if row.ID == want[0] || row.ID == want[1] {
			t.Fatal("失效来源进入问答候选")
		}
	}
	offline.Store(true)
	env.svc.titles.mu.Lock()
	delete(env.svc.titles.recent, highlightKey(q, tag))
	env.svc.titles.mu.Unlock()
	if _, err := env.svc.Search(ctx, 0, q, tag, first.NextCursor); !errors.Is(err, errBadCursor) {
		t.Fatal("失效的排序不能拼接到词法页", err)
	}
	plain, err := env.svc.Search(ctx, 0, q, tag, "")
	if err != nil || len(plain.Items) != 0 {
		t.Fatalf("服务中断未降级至原查询 %v", err)
	}
}

// 在同一份真实 ES 索引上逐页对照未收窄的完整打分，尤其覆盖词法前 32 以外的候选。
func TestBoundedFirstPageMatchesFullRanking(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	marker, tag := secretWord(), secretWord()
	text := "文档缓存版本 " + marker
	var ids []idgen.ID
	for i := 0; i < 43; i++ {
		title := secretWord()
		if i%4 == 0 {
			title = "缓存版本 " + title
		}
		ids = append(ids, addPost(t, env, title, strings.Repeat(marker+" ", i%5+1), []string{tag}))
	}
	boosted := addPost(t, env, "另一个标题", secretWord(), []string{tag})
	ids = append(ids, boosted)
	refresh(t, env)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": []semantic.TitleHit{{ID: boosted, Revision: 1, Score: 4}, {ID: ids[3], Revision: 1, Score: 2}}})
	}))
	defer server.Close()
	t.Setenv("XNS_TITLE_URL", server.URL)
	compare := func() {
		t.Helper()
		full, sig := env.svc.rankedQuery(ctx, text, tag)
		full["size"] = 100
		result, err := env.svc.execute(ctx, full)
		if err != nil || sig == "" || len(result.Hits.Hits) != len(ids) {
			t.Fatalf("对照召回异常 %d %v", len(result.Hits.Hits), err)
		}
		cursor := ""
		count := 0
		for {
			page, err := env.svc.Search(ctx, 0, text, tag, cursor)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range page.Items {
				if count >= len(ids) || entry.ID.String() != result.Hits.Hits[count].ID {
					t.Fatalf("排序分歧 %d", count)
				}
				count++
			}
			if page.NextCursor == "" {
				break
			}
			if count >= len(ids) || page.NextCursor == cursor {
				t.Fatal("游标没有前进")
			}
			cursor = page.NextCursor
		}
		if count != len(ids) {
			t.Fatalf("翻页遗漏 %d / %d", count, len(ids))
		}
	}
	compare()
	ids = append(ids, addPost(t, env, text, "新增标题应被首屏检索", []string{tag}))
	refresh(t, env)
	compare()
}
