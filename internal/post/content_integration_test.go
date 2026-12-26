package post

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/user"
)

// 使用同一个读地址反复检查。任何一次读取都不能继承前一次的权限或误读新版。
func TestVersionedBodyReads(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), createEditor(t, s)
	id := readyDraft(t, s, author)
	h := NewHandler(s, user.NewService(s.db, nil), nil)
	router := gin.New()
	identity := func(c *gin.Context) {
		if c.GetHeader("X-Author") != "" {
			httpx.SetUserID(c, author)
		}
	}
	h.RegisterRoutes(router.Group("/api/v1"), identity, identity)
	check := func(owner bool, query string, status int, fragment string) {
		t.Helper()
		path := "/api/v1/posts/" + id.String() + "/content" + query
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		if owner {
			req.Header.Set("X-Author", "1")
		}
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		if r.Code != status || r.Header().Get("Location") != "" {
			t.Fatalf("作者 %v，查询 %q，状态 %d，预期 %d", owner, query, r.Code, status)
		}
		if status == http.StatusOK {
			if !strings.Contains(r.Body.String(), fragment) || r.Header().Get("Cache-Control") != "private, no-store" ||
				r.Header().Get("X-Content-Type-Options") != "nosniff" || r.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
				t.Fatal("正文与版本或下载响应头不符")
			}
		} else if strings.Contains(r.Body.String(), "并发测试") || strings.Contains(r.Body.String(), "修改稿内容") {
			t.Fatal("拒绝读取时不得附带原文")
		}
	}
	check(false, "?revision=1", 404, "")
	check(true, "?edit_version=3", 200, "并发测试")
	check(false, "?edit_version=3", 404, "")
	p, err := s.Publish(ctx, author, id, visibilityPublic, 3)
	if err != nil {
		t.Fatal(err)
	}
	check(false, "?revision=1", 200, "并发测试")
	check(true, "?edit_version=3", 409, "")
	for _, q := range []string{"", "?revision=0", "?revision=1&revision=2", "?revision=1&edit_version=4", "?edit_version=bad"} {
		check(true, q, 400, "")
	}
	up := uploadContent(t, s, author, id, []byte("修改稿内容"))
	edit, err := s.SaveDraft(ctx, author, id, DraftUpdate{EditVersion: p.EditVersion, ObjectKey: &up.ObjectKey})
	if err != nil {
		t.Fatal(err)
	}
	editPath := fmt.Sprintf("?edit_version=%d", edit.EditVersion)
	check(true, editPath, 200, "修改稿内容")
	check(false, editPath, 404, "")
	check(false, "?revision=1", 200, "并发测试")
	if _, err := s.PublishEdit(ctx, author, id, edit.EditVersion); err != nil {
		t.Fatal(err)
	}
	check(false, "?revision=1", 409, "")
	check(false, "?revision=2", 200, "修改稿内容")
	admin := createEditor(t, s)
	grantTestModerator(t, s, admin)
	if err := s.moderate(ctx, id, admin, 0, "hide", "测试读取权限"); err != nil {
		t.Fatal(err)
	}
	check(false, "?revision=2", 404, "")
	check(false, "?revision=3", 404, "")
	if err := s.moderate(ctx, id, admin, 0, "restore", "复核通过"); err != nil {
		t.Fatal(err)
	}
	check(false, "?revision=2", 409, "")
	check(false, "?revision=4", 200, "修改稿内容")
	if _, err := s.SetVisibility(ctx, author, id, "private"); err != nil {
		t.Fatal(err)
	}
	check(false, "?revision=4", 404, "")
	check(true, "?revision=5", 200, "修改稿内容")
	if err := s.Delete(ctx, author, id); err != nil {
		t.Fatal(err)
	}
	check(true, "?revision=5", 404, "")
}

func TestPublishedImageReferences(t *testing.T) {
	const route = "/api/v1/posts/01234567-abcd-4321-bdef-0123456789ab/images/abc234.png"
	const full = "http://127.0.0.1:8080" + route
	for _, tc := range []struct {
		cover, body string
		want        bool
	}{
		{full, "", true},
		{"", "![配图](" + full + ")", true},
		{"", "![截图](<" + route + "> \"说明\")", true},
		{"", route, false},
		{"", "[外链](" + full + ")", false},
		{"", "![错误范围](" + full + ".png)", false},
		{"", "![其他帖子](" + strings.Replace(full, "01234567", "fedcba98", 1) + ")", false},
		{"", "![未确认]()", false},
	} {
		if imagePublished(tc.cover, tc.body, route) != tc.want {
			t.Errorf("图片引用判定不符，期望 %v", tc.want)
		}
	}
}
