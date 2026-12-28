package search

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// 同一组查询在真实索引刷新、主库先撤回和切换读者身份后均不能回显旧高亮。
func TestWarmPageTracksRefreshAndVisibility(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	q, tag := secretWord(), secretWord()
	a := addPost(t, env, "首篇", q, []string{tag})
	refresh(t, env)
	check := func(viewer uint64, want int) Page {
		t.Helper()
		page, err := env.svc.Search(ctx, viewer, q, tag, "")
		if err != nil || len(page.Items) != want {
			t.Fatalf("期望 %d 条，实际 %d，err=%v", want, len(page.Items), err)
		}
		for _, item := range page.Items {
			if !strings.Contains(item.Highlight.Body, "<em>"+q+"</em>") {
				t.Fatal("高亮遗漏")
			}
		}
		return page
	}
	first := check(0, 1)
	if !reflect.DeepEqual(first, check(0, 1)) {
		t.Fatal("重复请求响应变化")
	}
	if env.svc.fragments.get(highlightKey(q, tag), time.Now()) == nil {
		t.Fatal("实库未存入可复用片段")
	}
	b := addPost(t, env, "新增", q, []string{tag})
	refresh(t, env)
	check(0, 2)
	check(env.author, 2)
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility='private' WHERE id=?", a); err != nil {
		t.Fatal(err)
	}
	for _, viewer := range []uint64{0, env.author} {
		if check(viewer, 1).Items[0].ID != b {
			t.Fatal("索引和缓存滞后时出现旧内容")
		}
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET revision=revision+1 WHERE id=?", b); err != nil {
		t.Fatal(err)
	}
	check(0, 0)
	if err := env.indexer.sync(ctx, b); err != nil {
		t.Fatal(err)
	}
	refresh(t, env)
	check(0, 1)
}
