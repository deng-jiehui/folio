package post

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"folio/internal/httpx"
	"folio/internal/messaging"
	"folio/internal/user"
)

func createEditor(t *testing.T, s *Service) uint64 {
	t.Helper()
	res, err := s.db.ExecContext(t.Context(), "INSERT INTO users (email, nickname, password_hash) VALUES (CONCAT(UUID(), '@example.com'), 'editor', 'x')")
	if err != nil {
		t.Fatal(err)
	}
	uid, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return uint64(uid)
}

func TestEditHTTP(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), createEditor(t, s)
	id := readyDraft(t, s, author)
	h := NewHandler(s, user.NewService(s.db, nil), nil)
	router := gin.New()
	owner := func(c *gin.Context) { httpx.SetUserID(c, author) }
	h.RegisterRoutes(router.Group("/api/v1"), owner, owner)
	call := func(method, suffix, body string, want int) PostResponse {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, "/api/v1/posts/"+id.String()+suffix, strings.NewReader(body))
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		if r.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, suffix, r.Code, want)
		}
		var p PostResponse
		if want == 200 {
			if err := json.Unmarshal(r.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}
	call("PATCH", "", `{"title":"缺少版本"}`, 400)
	call("PATCH", "", `{"object_key":"missing-version"}`, 400)
	draft := call("GET", "/edit", "", 200)
	call("PATCH", "", fmt.Sprintf(`{"edit_version":%d}`, draft.EditVersion), 400)
	up := uploadContent(t, s, author, id, []byte("首发正文"))
	change := fmt.Sprintf(`{"title":"首发标题","description":"摘要","tags":["Go"],"object_key":%q,"edit_version":%d}`, up.ObjectKey, draft.EditVersion)
	// 模拟保存成功后响应丢失，重试不能推进版本，读稿能核对同一份内容。
	call("PATCH", "", change, 200)
	call("PATCH", "", change, 409)
	saved := call("GET", "/edit", "", 200)
	if saved.EditVersion != draft.EditVersion+1 ||
		saved.Title != "首发标题" || saved.Description != "摘要" || len(saved.Tags) != 1 || saved.Tags[0] != "Go" || saved.ContentURL == "" {
		t.Fatalf("重新读稿结果不符，标题 %q，版本 %d", saved.Title, saved.EditVersion)
	}
	if strings.Contains(saved.ContentURL, "X-Amz-") || !strings.HasSuffix(saved.ContentURL, fmt.Sprintf("/content?edit_version=%d", saved.EditVersion)) {
		t.Fatal("读稿必须使用本站的编辑版本地址")
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, saved.ContentURL, nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || rr.Body.String() != "首发正文" {
		t.Fatalf("作者读取正文失败，状态 %d", rr.Code)
	}
	call("PATCH", "", `{"visibility":"private"}`, 400)
	call("POST", "/publish", `{}`, 400)
	call("POST", "/publish", `{"visibility":"friends"}`, 400)
	call("POST", "/publish", `{"visibility":"public"}`, 400)
	call("POST", "/publish", fmt.Sprintf(`{"visibility":"public","edit_version":%d}`, draft.EditVersion), 409)
	call("POST", "/publish", fmt.Sprintf(`{"visibility":"public","edit_version":%d}`, draft.EditVersion+1), 200)
	initial := call("GET", "/edit", "", 200)
	patch := fmt.Sprintf(`{"title":"新标题","edit_version":%d}`, initial.EditVersion)
	saved = call("PATCH", "", patch, 200)
	if saved.EditVersion != initial.EditVersion+1 || saved.Title != "新标题" {
		t.Fatal("只改标题也应递增版本")
	}
	call("PATCH", "", patch, 409)
	call("PATCH", "", fmt.Sprintf(`{"visibility":"private","object_key":%q}`, up.ObjectKey), 400)
	call("PATCH", "", `{"visibility":"private","title":"不能混改"}`, 400)
	call("PATCH", "", `{"visibility":"private"}`, 200)
	body := fmt.Sprintf(`{"edit_version":%d}`, saved.EditVersion)
	published := call("POST", "/edit/publish", body, 200)
	if published.Title != "新标题" || published.Visibility != "private" {
		t.Fatal("unexpected publication")
	}
	call("POST", "/edit/publish", body, 409)
	second := call("PATCH", "", fmt.Sprintf(`{"title":"放弃","edit_version":%d}`, published.EditVersion), 200)
	call("DELETE", fmt.Sprintf("/edit?edit_version=%d", second.EditVersion), "", 204)
	if p := call("GET", "/edit", "", 200); p.Title != published.Title {
		t.Fatal("discarded edit still visible")
	}
}

func TestPublishEditAtomic(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	old, err := s.Publish(ctx, author, id, visibilityPublic, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Edit(ctx, author+1, id); !errors.Is(err, ErrNotAuthor) {
		t.Fatal(err)
	}
	up := uploadContent(t, s, author, id, []byte("新版正文"))
	title := "新版标题"
	edit, err := s.SaveDraft(ctx, author, id, DraftUpdate{Title: &title, ObjectKey: &up.ObjectKey, EditVersion: old.EditVersion})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveDraft(ctx, author, id, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: old.EditVersion}); !errors.Is(err, ErrEditConflict) {
		t.Fatalf("late save: %v", err)
	}
	if edit.EditVersion != old.EditVersion+1 {
		t.Fatal("合并保存只能递增一次版本")
	}
	for _, viewer := range []uint64{0, author, author + 1} {
		p, err := s.Get(ctx, viewer, id)
		if err != nil || p.Title != old.Title || p.ContentKey != old.ContentKey {
			t.Fatalf("mixed publication: %v %v", p, err)
		}
	}
	preview, err := s.Edit(ctx, author, id)
	if err != nil || preview.ContentKey != edit.ContentKey || preview.Title != title || preview.EditVersion != edit.EditVersion {
		t.Fatalf("edit: %v %v", preview, err)
	}
	private := "private"
	if _, err := s.SetVisibility(ctx, author, id, private); err != nil {
		t.Fatal(err)
	}
	if got := postMessageTypes(t, s, id); !slices.Equal(got, []string{messaging.PostPublished, messaging.PostUpdated}) {
		t.Fatal(got)
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := s.PublishEdit(ctx, author, id, edit.EditVersion); results <- err }()
	}
	a, b := <-results, <-results
	if (a != nil || !errors.Is(b, ErrEditConflict)) && (b != nil || !errors.Is(a, ErrEditConflict)) {
		t.Fatalf("publish: %v %v", a, b)
	}
	p, err := s.Get(ctx, author, id)
	if err != nil || p.Visibility != private || p.Title != title || p.ContentKey != edit.ContentKey || !p.PublishedAt.Equal(*old.PublishedAt) || p.Revision != old.Revision+2 {
		t.Fatalf("publication: %v %v", p, err)
	}
	if got := postMessageTypes(t, s, id); !slices.Equal(got, []string{messaging.PostPublished, messaging.PostUpdated, messaging.PostUpdated}) {
		t.Fatal(got)
	}
	var keys []string
	if err := s.db.SelectContext(ctx, &keys, "SELECT payload->>'$.object_key' FROM outbox WHERE aggregate_id=? AND type=?", id, messaging.ContentCleanup); err != nil || !slices.Equal(keys, []string{old.ContentKey}) {
		t.Fatalf("cleanup %v %v", keys, err)
	}
	up = uploadContent(t, s, author, id, []byte("撤销"))
	edit, err = s.SaveDraft(ctx, author, id, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: p.EditVersion})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DiscardEdit(ctx, author, id, edit.EditVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishEdit(ctx, author, id, edit.EditVersion); !errors.Is(err, ErrEditConflict) {
		t.Fatal(err)
	}
	current, err := s.Edit(ctx, author, id)
	if err != nil || current.ContentKey != p.ContentKey {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, author, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishEdit(ctx, author, id, current.EditVersion); !errors.Is(err, ErrPostNotFound) {
		t.Fatal(err)
	}
}

func TestPrivateObjects(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), createEditor(t, s)
	id, err := s.CreateDraft(ctx, author)
	if err != nil {
		t.Fatal(err)
	}
	image, err := s.PresignUpload(ctx, author, id, kindImage, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveDraft(ctx, author, id, DraftUpdate{ObjectKey: &image.ObjectKey, EditVersion: 1}); !errors.Is(err, ErrObjectKeyMismatch) {
		t.Fatal(err)
	}
	check := func(method, raw string, body []byte, want int) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, raw, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s: got %d want %d", method, resp.StatusCode, want)
		}
	}
	check("PUT", image.UploadURL, []byte("\x89PNG\r\n\x1a\n"), 200)
	if err := s.storage.confirmImage(ctx, image.ObjectKey); err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() { _ = rdb.Close() })
	handler := NewHandler(s, user.NewService(s.db, rdb), rdb)
	router := gin.New()
	router.GET("/api/v1/posts/:id/images/:name", func(c *gin.Context) {
		if c.GetHeader("X-Author") != "" {
			httpx.SetUserID(c, author)
		}
	}, handler.image)
	readImage := func(owner bool, want int) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, "GET", image.ImageURL, nil)
		if owner {
			req.Header.Set("X-Author", "1")
		}
		r := httptest.NewRecorder()
		router.ServeHTTP(r, req)
		if r.Code != want {
			t.Fatalf("image status %d want %d", r.Code, want)
		}
		if want == 200 && (r.Header().Get("Location") != "" || r.Header().Get("Content-Type") != "image/png" ||
			r.Header().Get("Cache-Control") != "private, no-store" || r.Body.String() != "\x89PNG\r\n\x1a\n") {
			t.Fatal("图片必须直接读取，不能给出绕过权限复核的临时地址")
		}
	}
	readImage(false, 404)
	readImage(true, 200)
	illustration := image
	body := "![图](" + image.ImageURL + ")"
	up := uploadContent(t, s, author, id, []byte(body))
	p, err := s.SaveDraft(ctx, author, id, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	check("PUT", up.UploadURL, []byte("覆盖"), 200)
	if got, err := s.Content(ctx, p); err != nil || got != body {
		t.Fatalf("content %q %v", got, err)
	}
	// 即使知道对象名，私有桶也不接受游客直读。
	check("GET", "http://127.0.0.1:9000/folio/"+p.ContentKey, nil, 403)
	title := "图片权限"
	if _, err := s.SaveDraft(ctx, author, id, DraftUpdate{Title: &title, EditVersion: p.EditVersion}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(ctx, author, id, visibilityPublic, 3); err != nil {
		t.Fatal(err)
	}
	// 读详情缓存第一版，后续图片请求仍然要核对当前发布版。
	if _, err := handler.detail(ctx, 0, id); err != nil {
		t.Fatal(err)
	}
	readImage(false, 200)
	// 公开帖下刚确认的图片仍属于作者的工作稿，读者必须等到正式发布。
	image, err = s.PresignUpload(ctx, author, id, kindImage, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	check("PUT", image.UploadURL, []byte("\x89PNG\r\n\x1a\n"), 200)
	router.PUT("/api/v1/posts/:id/images", func(c *gin.Context) {
		httpx.SetUserID(c, author)
	}, handler.confirmImage)
	confirm := httptest.NewRequestWithContext(ctx, "PUT", "/api/v1/posts/"+id.String()+"/images",
		strings.NewReader(fmt.Sprintf(`{"object_key":%q}`, image.ObjectKey)))
	r := httptest.NewRecorder()
	router.ServeHTTP(r, confirm)
	if r.Code != http.StatusNoContent {
		t.Fatalf("confirm image: %d", r.Code)
	}
	current, err := s.Edit(ctx, author, id)
	if err != nil {
		t.Fatal(err)
	}
	edit, err := s.SaveDraft(ctx, author, id, DraftUpdate{CoverURL: &image.ImageURL, EditVersion: current.EditVersion})
	if err != nil {
		t.Fatal(err)
	}
	readImage(false, 404)
	readImage(true, 200)
	if _, err := s.PublishEdit(ctx, author, id, edit.EditVersion); err != nil {
		t.Fatal(err)
	}
	// 发布新版本后仍然公开，可以继续读取图片。
	readImage(false, 200)
	if err := rdb.Del(ctx, DetailCacheKey(id)).Err(); err != nil {
		t.Fatal(err)
	}
	readImage(false, 200)
	if _, err := handler.detail(ctx, 0, id); err != nil {
		t.Fatal(err)
	}
	private := "private"
	if _, err := s.SetVisibility(ctx, author, id, private); err != nil {
		t.Fatal(err)
	}
	readImage(false, 404)
	image = illustration
	readImage(false, 404)
	if err := rdb.Del(ctx, DetailCacheKey(id)).Err(); err != nil {
		t.Fatal(err)
	}
	readImage(false, 404)
	readImage(true, 200)
	if err := s.Delete(ctx, author, id); err != nil {
		t.Fatal(err)
	}
	readImage(true, 404)
}
