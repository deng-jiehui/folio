package post

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/redis/go-redis/v9"

	"folio/internal/httpx"
	"folio/internal/idgen"
	"folio/internal/messaging"
	"folio/internal/user"
)

// 集成测试连接 make deps-up 启动的 MySQL、Redis 与 MinIO，以 FOLIO_INTEGRATION=1 门控。

func integrationService(t *testing.T) *Service {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	db, err := sqlx.Open("mysql", "folio:folio@tcp(127.0.0.1:3306)/folio?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	mc, err := minio.New("127.0.0.1:9000", &minio.Options{Creds: credentials.NewStaticV4("folio", "folio-secret", "")})
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureBucket(context.Background(), mc, "folio"); err != nil {
		t.Fatal(err)
	}

	return NewService(db, mc, mc, "folio", "http://127.0.0.1:8080")
}

// postMessageTypes 只看发往笔记主题的变更消息，按写入顺序。
func postMessageTypes(t *testing.T, svc *Service, postID idgen.ID) []string {
	t.Helper()
	var types []string
	err := svc.db.SelectContext(context.Background(), &types,
		"SELECT type FROM outbox WHERE aggregate = 'post' AND aggregate_id = ? AND type IN (?,?,?) ORDER BY id", postID, messaging.PostPublished, messaging.PostUpdated, messaging.PostDeleted)
	if err != nil {
		t.Fatal(err)
	}
	return types
}

func randomAuthorID() uint64 {
	return 1_000_000_000 + rand.Uint64N(1_000_000_000)
}

// uploadContent 模拟客户端：申请预签名 URL，再用 HTTP PUT 直传正文。
func uploadContent(t *testing.T, svc *Service, authorID uint64, postID idgen.ID, body []byte) Upload {
	t.Helper()
	up, err := svc.PresignUpload(context.Background(), authorID, postID, kindContent, "text/markdown")
	if err != nil {
		t.Fatalf("presign: %v", err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPut, up.UploadURL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("put to presigned url: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put to presigned url: status %d", resp.StatusCode)
	}
	return up
}

func TestPresignUploadRateLimit(t *testing.T) {
	svc := integrationService(t)
	ctx := t.Context()
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() { _ = rdb.Close() })
	author, other := randomAuthorID(), randomAuthorID()
	draft := func(authorID uint64) idgen.ID {
		t.Helper()
		id, err := svc.CreateDraft(ctx, authorID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = svc.db.ExecContext(context.Background(), "DELETE FROM post_drafts WHERE post_id = ?", id)
		})
		return id
	}
	first, second, otherPost := draft(author), draft(author), draft(other)
	newRouter := func(userID uint64) *gin.Engine {
		router := gin.New()
		NewHandler(svc, nil, rdb).RegisterRoutes(router.Group("/api/v1"), func(c *gin.Context) {
			httpx.SetUserID(c, userID)
		}, func(*gin.Context) {})
		return router
	}
	request := func(router *gin.Engine, postID idgen.ID, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		path := "/api/v1/posts/" + postID.String() + "/uploads"
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodPost, path, bytes.NewBufferString(body)))
		if response.Code != want {
			t.Fatalf("presign for %s returned %d, want %d: %s", postID, response.Code, want, response.Body)
		}
		return response
	}
	const content = `{"kind":"content","content_type":"text/markdown"}`
	const image = `{"kind":"image","content_type":"image/png"}`
	firstRouter, secondRouter := newRouter(author), newRouter(author)
	for range uploadLimit.Capacity {
		request(firstRouter, first, content, http.StatusOK)
	}
	limited := request(secondRouter, second, image, http.StatusTooManyRequests)
	if limited.Header().Get("Retry-After") != "1" || !bytes.Contains(limited.Body.Bytes(), []byte(httpx.CodeTooManyRequests)) {
		t.Fatalf("unexpected rate limit response: %v, %s", limited.Header(), limited.Body)
	}
	request(newRouter(other), otherPost, image, http.StatusOK)
}

func TestDraftPublicationHandoff(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	private := "private"
	draft, err := s.Edit(ctx, author, id)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.GetContext(ctx, &count, "SELECT COUNT(*) FROM posts WHERE id=?", id); err != nil || count != 0 {
		t.Fatalf("publication before publish: %d, %v", count, err)
	}
	done := make(chan error, 8)
	for range cap(done) {
		go func() { _, err := s.Publish(ctx, author, id, private, draft.EditVersion); done <- err }()
	}
	for range cap(done) {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.Get(ctx, author, id)
	if err != nil || p.Visibility != private || !p.CreatedAt.Equal(draft.CreatedAt) || p.EditVersion != draft.EditVersion+1 {
		t.Fatalf("publication: %+v, %v", p, err)
	}
	if rows, err := s.AuthorDrafts(ctx, author, time.Time{}, idgen.ID{}, 2); err != nil || len(rows) != 0 {
		t.Fatalf("draft remained: %+v, %v", rows, err)
	}
	title := "B"
	if _, err = s.SaveDraft(ctx, author, id, DraftUpdate{Title: &title, EditVersion: p.EditVersion}); err != nil {
		t.Fatal(err)
	}
	if retry, err := s.Publish(ctx, author, id, visibilityPublic, 3); err != nil || retry.Title != p.Title || retry.Visibility != private {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	if edit, err := s.Edit(ctx, author, id); err != nil || edit.Title != title {
		t.Fatalf("lost edit: %+v, %v", edit, err)
	}
	if messages := postMessageTypes(t, s, id); !slices.Equal(messages, []string{messaging.PostPublished}) {
		t.Fatalf("messages: %v", messages)
	}
}

func TestDeletedNewDraftCannotPublish(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	for range 2 {
		if err := s.Delete(ctx, author, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Publish(ctx, author, id, visibilityPublic, 3); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("publish deleted draft: %v", err)
	}
	cleanupMessage(t, s, id, messaging.PostPurge)
	if rows, err := s.AuthorDrafts(ctx, author, time.Time{}, idgen.ID{}, 2); err != nil || len(rows) != 0 || len(postMessageTypes(t, s, id)) != 0 {
		t.Fatalf("deleted draft: %+v, %v", rows, err)
	}
}

func TestPublishFlow(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	author := randomAuthorID()

	postID, err := svc.CreateDraft(ctx, author)
	if err != nil {
		t.Fatal(err)
	}

	// 没有标题和正文时不能发布
	if _, err := svc.Publish(ctx, author, postID, visibilityPublic, 1); !errors.Is(err, ErrNotReadyToPublish) {
		t.Fatalf("publish empty draft: got %v, want ErrNotReadyToPublish", err)
	}

	body := []byte("# Redis 位图\n\n用 SETBIT 记录点赞。\n")
	up := uploadContent(t, svc, author, postID, body)
	if _, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: 0}); !errors.Is(err, ErrEditConflict) {
		t.Fatalf("missing version on first save: %v", err)
	}
	p, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: 1})
	if err != nil {
		t.Fatalf("save content: %v", err)
	}
	if _, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: 1}); !errors.Is(err, ErrEditConflict) {
		t.Fatalf("旧版本重复保存应冲突，实际错误 %v", err)
	}
	if p.ContentSize != int64(len(body)) {
		t.Fatalf("content size = %d, want %d", p.ContentSize, len(body))
	}

	title := "Redis 位图实践"
	tags := []string{"redis"}
	if _, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{Title: &title, Tags: &tags, EditVersion: p.EditVersion}); err != nil {
		t.Fatalf("update meta: %v", err)
	}
	// 草稿保存不通知搜索和缓存
	if got := postMessageTypes(t, svc, postID); len(got) != 0 {
		t.Fatalf("messages for draft: %v, want none", got)
	}

	first, err := svc.Publish(ctx, author, postID, visibilityPublic, 3)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	// 重复发布：幂等，发布时间不变
	second, err := svc.Publish(ctx, author, postID, visibilityPublic, 3)
	if err != nil {
		t.Fatalf("publish again: %v", err)
	}
	if first.Status != statusPublished || !first.PublishedAt.Equal(*second.PublishedAt) {
		t.Fatalf("publish not idempotent: %v vs %v", first.PublishedAt, second.PublishedAt)
	}

	// 已发布且公开：未登录也能看到
	got, err := svc.Get(ctx, 0, postID)
	if err != nil || got.Title != title || len(got.Tags) != 1 {
		t.Fatalf("anonymous get: %+v, %v", got, err)
	}

	// 别人不能修改
	if _, err := svc.SaveDraft(ctx, author+1, postID, DraftUpdate{Title: &title}); !errors.Is(err, ErrNotAuthor) {
		t.Fatalf("update by other: got %v, want ErrNotAuthor", err)
	}

	// 改为私密：别人看不到，作者能看到
	private := "private"
	if _, err := svc.SetVisibility(ctx, author, postID, private); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, 0, postID); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("anonymous get private: got %v, want ErrPostNotFound", err)
	}
	if _, err := svc.Get(ctx, author, postID); err != nil {
		t.Fatalf("author get private: %v", err)
	}

	// 删除两次都成功；删除后谁都看不到
	if err := svc.Delete(ctx, author, postID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, author, postID); err != nil {
		t.Fatalf("delete again: %v", err)
	}
	if _, err := svc.Get(ctx, author, postID); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("get deleted: got %v, want ErrPostNotFound", err)
	}

	// 发布一次（重复发布不再写）、发布后修改一次（改为私密）、删除一次（重复删除不再写）
	want := []string{"post.published", "post.updated", "post.deleted"}
	if got := postMessageTypes(t, svc, postID); !slices.Equal(got, want) {
		t.Fatalf("outbox messages = %v, want %v", got, want)
	}
}

func TestSaveContentRejects(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	author := randomAuthorID()

	postID, err := svc.CreateDraft(ctx, author)
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := svc.CreateDraft(ctx, author)
	if err != nil {
		t.Fatal(err)
	}

	// 不支持的类型
	if _, err := svc.PresignUpload(ctx, author, postID, kindContent, "application/pdf"); !errors.Is(err, ErrUnsupportedUpload) {
		t.Fatalf("pdf: got %v, want ErrUnsupportedUpload", err)
	}

	// 尝试引用另一篇笔记的正文
	up := uploadContent(t, svc, author, otherID, []byte("x"))
	if _, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: 1}); !errors.Is(err, ErrObjectKeyMismatch) {
		t.Fatalf("other post's key: got %v, want ErrObjectKeyMismatch", err)
	}

	// 申请了 URL 但还没上传
	notUploaded, err := svc.PresignUpload(ctx, author, postID, kindContent, "text/markdown")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{ObjectKey: &notUploaded.ObjectKey, EditVersion: 1}); !errors.Is(err, ErrContentNotUploaded) {
		t.Fatalf("not uploaded: got %v, want ErrContentNotUploaded", err)
	}

	// 超过 1 MiB
	tooLarge := uploadContent(t, svc, author, postID, bytes.Repeat([]byte("a"), maxContentSize+1))
	if _, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{ObjectKey: &tooLarge.ObjectKey, EditVersion: 1}); !errors.Is(err, ErrContentTooLarge) {
		t.Fatalf("too large: got %v, want ErrContentTooLarge", err)
	}
}

// 控制缓存失效时机，对照作者、普通读者与内部回查各自看到的版本。
func TestDetailCache(t *testing.T) {
	svc := integrationService(t)
	ctx := t.Context()
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() { _ = rdb.Close() })

	res, err := svc.db.ExecContext(ctx, "INSERT INTO users (email, password_hash, nickname) VALUES (CONCAT(UUID(), '@example.com'), 'x', '原昵称')")
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	author := uint64(id)
	draft, err := svc.CreateDraft(ctx, author)
	if err != nil {
		t.Fatal(err)
	}
	key := DetailCacheKey(draft)
	objectKey := "posts/" + draft.String() + "/test.md"
	contentURL := "http://127.0.0.1:9000/folio/" + objectKey + "?"
	t.Cleanup(func() {
		ctx := context.Background()
		_ = rdb.Del(ctx, key, recentKey(author), recentKey(author+1)).Err()
		_, _ = svc.db.ExecContext(ctx, "DELETE FROM posts WHERE id = ?", draft)
		_, _ = svc.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", author)
	})
	newRouter := func(handler *Handler) *gin.Engine {
		router := gin.New()
		router.GET("/api/v1/posts/:id", func(c *gin.Context) {
			switch c.GetHeader("X-Test-Viewer") {
			case "author":
				httpx.SetUserID(c, author)
			case "reader":
				httpx.SetUserID(c, author+1)
			}
		}, handler.get)
		handler.RegisterInternalRoutes(router.Group("/internal/v1"))
		return router
	}
	request := func(router *gin.Engine, path, viewer string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, path+draft.String(), nil)
		req.Header.Set("X-Test-Viewer", viewer)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("GET %s as %q: got %d, want %d, body %s", path, viewer, rec.Code, status, rec.Body)
		}
		return rec
	}
	const detailPath = "/api/v1/posts/"
	assertDetail := func(rec *httptest.ResponseRecorder, title, nickname, visibility, url string) {
		t.Helper()
		if strings.Contains(rec.Body.String(), `"content_key"`) {
			t.Fatal("响应不应包含内部文件名字段")
		}
		var detail PostResponse
		if err := json.NewDecoder(rec.Body).Decode(&detail); err != nil {
			t.Fatal(err)
		}
		if detail.ID != draft || detail.Author.ID != author || detail.Title != title ||
			detail.Author.Nickname != nickname || detail.Visibility != visibility || !strings.HasPrefix(detail.ContentURL, url) || (url == "") != (detail.ContentURL == "") {
			t.Fatalf("detail = %+v, want title %q, author %q, visibility %q and content URL %q", detail, title, nickname, visibility, url)
		}
	}
	assertTTL := func(base time.Duration) {
		t.Helper()
		ttl, err := rdb.PTTL(ctx, key).Result()
		if err != nil || ttl < base-time.Second || ttl >= base+base/10 {
			t.Fatalf("cache TTL = %s, err %v, want within [%s, %s)", ttl, err, base-time.Second, base+base/10)
		}
	}
	missing, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	missingKey := DetailCacheKey(missing)
	missingReq := httptest.NewRequestWithContext(ctx, http.MethodGet, detailPath+missing.String(), nil)
	missingRec := httptest.NewRecorder()
	handler := NewHandler(svc, user.NewService(svc.db, rdb), rdb)
	router := newRouter(handler)
	router.ServeHTTP(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("missing post: got %d, want 404", missingRec.Code)
	}
	if value, err := rdb.Get(ctx, missingKey).Result(); err != nil || value != missingDetail {
		t.Fatalf("missing post cache = %q, %v, want marker %q", value, err, missingDetail)
	}
	if err := rdb.Set(ctx, key, missingDetail, missingDetailTTL).Err(); err != nil {
		t.Fatal(err)
	}
	assertDetail(request(router, detailPath, "author", http.StatusOK), "", "原昵称", "", "")
	if err := rdb.Del(ctx, key, missingKey).Err(); err != nil {
		t.Fatal(err)
	}
	request(router, detailPath, "reader", http.StatusNotFound)
	if n, err := rdb.Exists(ctx, key).Result(); err != nil || n != 0 {
		t.Fatalf("draft cached: %d, %v", n, err)
	}
	assertDetail(request(router, detailPath, "author", http.StatusOK), "", "原昵称", "", "")
	if n, err := rdb.LLen(ctx, recentKey(author)).Result(); err != nil || n != 0 {
		t.Fatalf("预览新稿后最近浏览应为空，实际长度 %d，错误 %v", n, err)
	}

	// 直接更新数据以控制事务提交和失效的顺序，无需启动 worker。
	const title = "原标题"
	if _, err := svc.db.ExecContext(ctx, "UPDATE post_drafts SET title = ?, content_key = ? WHERE post_id = ?", title, objectKey, draft); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, author, draft, visibilityPublic, 1); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	assertDetail(request(router, detailPath, "author", http.StatusOK), title, "原昵称", visibilityPublic, contentURL)
	assertTTL(detailTTL)
	// 读者先查到旧版，作者发布新版后才加入这次回源。
	previous, err := handler.fetchDetail(ctx, draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := rdb.PExpire(ctx, key, 10*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, "UPDATE posts SET title = '新版' WHERE id = ?", draft); err != nil {
		t.Fatal(err)
	}
	latest, err := handler.detailForViewer(ctx, previous, author, true)
	if err != nil || latest.Title != "新版" || previous.public.Title != title {
		t.Fatalf("等待的作者应读到新版，原查询结果保持不变：%+v，%v", latest, err)
	}
	// 作者重查主库只改变自己的响应，不替换其他读者仍在使用的缓存。
	assertDetail(request(router, detailPath, "author", http.StatusOK), "新版", "原昵称", visibilityPublic, contentURL)
	assertDetail(request(router, detailPath, "reader", http.StatusOK), title, "原昵称", visibilityPublic, contentURL)
	if ttl, err := rdb.PTTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > 10*time.Second {
		t.Fatalf("作者回源后原缓存剩余期限 %s，错误 %v", ttl, err)
	}
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	assertDetail(request(router, detailPath, "reader", http.StatusOK), "新版", "原昵称", visibilityPublic, contentURL)
	assertTTL(detailTTL)
	if _, err := svc.db.ExecContext(ctx, "UPDATE posts SET title = ? WHERE id = ?", title, draft); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	assertDetail(request(router, detailPath, "", http.StatusOK), title, "原昵称", visibilityPublic, contentURL)
	assertTTL(detailTTL)

	raw, err := rdb.Get(ctx, key).Result()
	if err != nil || strings.Contains(raw, "X-Amz") || strings.Contains(raw, "content_url") ||
		strings.Contains(raw, "edit_version") || !strings.Contains(raw, title) || !strings.Contains(raw, objectKey) {
		t.Fatalf("公开缓存应保留标题和正文文件名，排除签名和编辑版本，错误 %v", err)
	}
	// 缩短剩余时间，检查读者命中时不会续期。
	if err := rdb.Set(ctx, key, raw, 10*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, "UPDATE users SET nickname = '新昵称' WHERE id = ?", author); err != nil {
		t.Fatal(err)
	}
	privateKey := "posts/" + draft.String() + "/private.md"
	if _, err := svc.db.ExecContext(ctx, "UPDATE posts SET title = '新标题', content_key = ?, visibility = 'private' WHERE id = ?", privateKey, draft); err != nil {
		t.Fatal(err)
	}
	assertDetail(request(router, detailPath, "author", http.StatusOK), "新标题", "新昵称", "private", "http://127.0.0.1:9000/folio/"+privateKey+"?")
	if id, err := rdb.LIndex(ctx, recentKey(author), 0).Result(); err != nil || id != draft.String() {
		t.Fatalf("最近浏览应记录作者的私密发布版，实际 ID %q，错误 %v", id, err)
	}
	request(router, "/internal/v1/posts/", "", http.StatusNotFound)
	for _, viewer := range []string{"", "reader"} {
		assertDetail(request(router, detailPath, viewer, http.StatusOK), title, "原昵称", visibilityPublic, contentURL)
	}
	if ttl, err := rdb.PTTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > 10*time.Second {
		t.Fatalf("命中后剩余期限 %s，错误 %v", ttl, err)
	}
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	request(router, detailPath, "", http.StatusNotFound)
	request(router, detailPath, "reader", http.StatusNotFound)
	request(router, detailPath, "author", http.StatusOK)
	if n, err := rdb.Exists(ctx, key).Result(); err != nil || n != 0 {
		t.Fatalf("私密笔记进入缓存，键数 %d，错误 %v", n, err)
	}

	// 恢复原先的公开快照，模拟删除消息尚未送达。
	if err := rdb.Set(ctx, key, raw, detailTTL).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, "UPDATE posts SET deleted_at=NOW(3) WHERE id=?", draft); err != nil {
		t.Fatal(err)
	}
	request(router, detailPath, "author", http.StatusNotFound)
	assertDetail(request(router, detailPath, "", http.StatusOK), title, "原昵称", visibilityPublic, contentURL)
	if err := rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	request(router, detailPath, "", http.StatusNotFound)
	request(router, detailPath, "reader", http.StatusNotFound)
	request(router, detailPath, "author", http.StatusNotFound)
	if n, err := rdb.Exists(ctx, key).Result(); err != nil || n != 0 {
		t.Fatalf("已删除的笔记不应写入空值：%d，%v", n, err)
	}
}

func TestSaveDraftRollbackAfterUpload(t *testing.T) {
	s := integrationService(t)
	ctx, author := t.Context(), randomAuthorID()
	id := readyDraft(t, s, author)
	before, err := s.Edit(ctx, author, id)
	if err != nil {
		t.Fatal(err)
	}
	up := uploadContent(t, s, author, id, []byte("替换正文"))
	// 绕过 HTTP 的长度检查，在 MySQL 写草稿时触发列长度错误。
	title := strings.Repeat("x", 129)
	change := DraftUpdate{Title: &title, ObjectKey: &up.ObjectKey, EditVersion: before.EditVersion}
	if _, err := s.SaveDraft(ctx, author, id, change); err == nil {
		t.Fatal("超长标题写入应失败")
	}
	orphan := cleanupMessage(t, s, id, messaging.ContentCleanup)
	var payload cleanupPayload
	if err := json.Unmarshal(orphan.Payload, &payload); err != nil || payload.ObjectKey == before.ContentKey {
		t.Fatalf("回滚后只能保留孤立文件的清理消息：%v，%v", payload, err)
	}
	if _, err := s.storage.mc.StatObject(ctx, s.storage.bucket, payload.ObjectKey, minio.StatObjectOptions{}); err != nil {
		t.Fatalf("正式文件应已写入：%v", err)
	}
	after, err := s.Edit(ctx, author, id)
	if err != nil || after.Title != before.Title || after.ContentKey != before.ContentKey || after.EditVersion != before.EditVersion {
		t.Fatalf("回滚后草稿发生变化：%+v，%v", after, err)
	}
	title = "替换标题"
	saved, err := s.SaveDraft(ctx, author, id, change)
	if err != nil || saved.Title != title || saved.ContentKey == payload.ObjectKey || saved.EditVersion != before.EditVersion+1 {
		t.Fatalf("重新保存结果不符：%+v，%v", saved, err)
	}
	if err := s.HandleCleanup(ctx, orphan); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, s, payload.ObjectKey)
	if body, err := s.Content(ctx, saved); err != nil || body != "替换正文" {
		t.Fatalf("回收误删了重试后的正文：%v", err)
	}
}

// readyDraft 建一篇有标题和正文、可以发布的草稿。
func readyDraft(t *testing.T, svc *Service, author uint64) idgen.ID {
	t.Helper()
	ctx := context.Background()
	postID, err := svc.CreateDraft(ctx, author)
	if err != nil {
		t.Fatal(err)
	}
	up := uploadContent(t, svc, author, postID, []byte("# 并发测试\n"))
	p, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	title := "并发测试"
	if _, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{Title: &title, EditVersion: p.EditVersion}); err != nil {
		t.Fatal(err)
	}
	return postID
}

// holdPublish 开一个事务把草稿改为已发布并写入发布消息，但先不提交：模拟一次进行到一半的发布，
// 它持有这一行的锁，直到调用方提交。
func holdPublish(t *testing.T, svc *Service, postID idgen.ID) *sqlx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := svc.db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	p, err := lockPost(ctx, tx, postID)
	if err != nil {
		t.Fatal(err)
	}
	p.Visibility = visibilityPublic
	if err := markPublished(ctx, tx, p); err != nil {
		t.Fatal(err)
	}
	if err := svc.appendPostMessage(ctx, tx, p, messaging.PostPublished); err != nil {
		t.Fatal(err)
	}
	return tx
}

// mustBlock 确认 done 在一段时间内没有返回：请求正在等这一行的锁。
func mustBlock(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		t.Fatalf("request finished before the row lock was released: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
}

// 清空标题的事务先拿到锁，发布必须等它提交后再检查标题。
func TestPublishChecksTitleAfterConcurrentEdit(t *testing.T) {
	svc := integrationService(t)
	author := randomAuthorID()
	postID := readyDraft(t, svc, author)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx, err := svc.db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	p, err := lockPost(ctx, tx, postID)
	if err != nil {
		t.Fatal(err)
	}
	p.Title = ""
	if err := saveDraft(ctx, tx, p); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := svc.Publish(ctx, author, postID, visibilityPublic, 3)
		done <- err
	}()
	mustBlock(t, done)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrEditConflict) {
		t.Fatalf("publish after title was cleared: got %v, want ErrEditConflict", err)
	}

	p, err = findPost(ctx, svc.db, postID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != statusDraft || p.PublishedAt != nil {
		t.Fatalf("incomplete note was published: status %s, published at %v", p.Status, p.PublishedAt)
	}
	if got := postMessageTypes(t, svc, postID); len(got) != 0 {
		t.Fatalf("outbox messages = %v, want none", got)
	}
}

// 删除时笔记正在被发布：删除要等发布提交，按「已发布」处理并写「已删除」消息，
// 否则下游收到了发布消息，却收不到删除消息。
func TestDeleteDuringPublish(t *testing.T) {
	svc := integrationService(t)
	author := randomAuthorID()
	postID := readyDraft(t, svc, author)

	tx := holdPublish(t, svc, postID)
	done := make(chan error, 1)
	go func() { done <- svc.Delete(context.Background(), author, postID) }()
	mustBlock(t, done)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("delete: %v", err)
	}

	want := []string{messaging.PostPublished, messaging.PostDeleted}
	if got := postMessageTypes(t, svc, postID); !slices.Equal(got, want) {
		t.Fatalf("outbox messages = %v, want %v", got, want)
	}
}

// 发布抢先提交时，草稿窗口里发出的保存请求必须冲突。
func TestSaveContentDuringPublish(t *testing.T) {
	svc := integrationService(t)
	author := randomAuthorID()
	postID := readyDraft(t, svc, author)
	up := uploadContent(t, svc, author, postID, []byte("# 新的正文\n"))

	tx := holdPublish(t, svc, postID)
	done := make(chan error, 1)
	go func() {
		_, err := svc.SaveDraft(context.Background(), author, postID, DraftUpdate{ObjectKey: &up.ObjectKey, EditVersion: 3})
		done <- err
	}()
	mustBlock(t, done)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrEditConflict) {
		t.Fatalf("save content: %v", err)
	}

	want := []string{messaging.PostPublished}
	if got := postMessageTypes(t, svc, postID); !slices.Equal(got, want) {
		t.Fatalf("outbox messages = %v, want %v", got, want)
	}
}

// 两个窗口基于同一版本保存不同字段，也只有先拿到锁的请求能成功。
func TestDraftConcurrentUpdatesConflict(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	author := randomAuthorID()
	postID := readyDraft(t, svc, author)
	up := uploadContent(t, svc, author, postID, []byte("与新标题一起保存的正文"))

	// 先锁住这一行，让两个窗口基于同一版本分别提交标题和正文、标签。
	tx, err := svc.db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := lockPost(ctx, tx, postID); err != nil {
		t.Fatal(err)
	}

	title := "新标题"
	tags := []string{"go"}
	done := make(chan error, 2)
	go func() {
		_, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{Title: &title, ObjectKey: &up.ObjectKey, EditVersion: 3})
		done <- err
	}()
	go func() {
		_, err := svc.SaveDraft(ctx, author, postID, DraftUpdate{Tags: &tags, EditVersion: 3})
		done <- err
	}()
	mustBlock(t, done)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	first, second := <-done, <-done
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrEditConflict) {
		t.Fatalf("expected one success and one conflict: %v, %v", first, second)
	}

	p, err := findPost(ctx, svc.db, postID)
	if err != nil {
		t.Fatal(err)
	}
	body, err := svc.Content(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	savedTitle := p.Title == title
	if p.EditVersion != 4 || savedTitle == slices.Equal(p.Tags, tags) || savedTitle != (body == "与新标题一起保存的正文") {
		t.Fatalf("unexpected draft after concurrent updates: %+v", p)
	}
}
