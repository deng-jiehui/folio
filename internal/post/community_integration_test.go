package post

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"folio/internal/httpx"
	"folio/internal/idgen"
	"folio/internal/user"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// 仅授权本次新建的账号。出现断言失败或提前退出也撤回该条权限。
func grantTestModerator(t *testing.T, s *Service, admin uint64) {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), "INSERT INTO community_moderators(user_id) VALUES(?)", admin); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := s.db.Exec("DELETE FROM community_moderators WHERE user_id=?", admin); err != nil {
			t.Error(err)
		}
	})
}

func TestCommunityModerationAndComments(t *testing.T) {
	svc := integrationService(t)
	ctx := t.Context()
	author, admin, reader := createEditor(t, svc), createEditor(t, svc), createEditor(t, svc)
	published := func() idgen.ID {
		id := readyDraft(t, svc, author)
		if _, err := svc.Publish(ctx, author, id, "public", 3); err != nil {
			t.Fatal(err)
		}
		return id
	}
	id, second := published(), published()
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	defer rdb.Close()
	router := gin.New()
	var viewer uint64
	auth := func(c *gin.Context) { httpx.SetUserID(c, viewer) }
	NewHandler(svc, user.NewService(svc.db, rdb), rdb).RegisterRoutes(router.Group("/api/v1"), auth, auth)
	call := func(uid uint64, method, path, body string, want int) string {
		t.Helper()
		viewer = uid
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, method, "/api/v1"+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s 返回 %d，预期 %d", method, path, rec.Code, want)
		}
		return rec.Body.String()
	}
	base := "/posts/" + id.String()
	if raw := call(reader, "GET", base+"/passages?revision=1", "", 200); !strings.Contains(raw, "并发测试") || !strings.Contains(raw, "L1") {
		t.Fatal("段落或锚点缺失")
	}
	call(reader, "GET", base+"/passages?revision=2", "", 409)
	call(reader, "GET", base, "", 200)
	call(reader, "POST", base+"/comments", `{"body":"   "}`, 400)
	root := call(reader, "POST", base+"/comments", `{"body":"有性能数据吗？"}`, 201)
	var comment struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(root), &comment); err != nil || comment.ID == 0 {
		t.Fatal("没有返回评论编号")
	}
	reply := fmt.Sprintf(`{"body":"见附录","parent_id":%d}`, comment.ID)
	call(author, "POST", "/posts/"+second.String()+"/comments", reply, 400)
	response := call(author, "POST", base+"/comments", reply, 201)
	var child struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(response), &child); err != nil || child.ID == 0 {
		t.Fatal("没有回复编号")
	}
	call(reader, "POST", base+"/comments", fmt.Sprintf(`{"body":"跨层","parent_id":%d}`, child.ID), 400)
	if raw := call(reader, "GET", base+"/comments", "", 200); !strings.Contains(raw, "见附录") || !strings.Contains(raw, "有性能数据吗") {
		t.Fatal("缺少评论或回复")
	}
	report := fmt.Sprintf(`{"reason":"不恰当回复","comment_id":%d}`, child.ID)
	call(reader, "POST", base+"/reports", report, 201)
	call(reader, "POST", base+"/reports", `{"reason":"内容失效"}`, 201)
	hide := `{"action":"hide","reason":"违规内容"}`
	call(reader, "POST", base+"/moderation", hide, 403)
	call(reader, "GET", "/admin/reports", "", 403)
	grantTestModerator(t, svc, admin)
	if reports := call(admin, "GET", "/admin/reports", "", 200); !strings.Contains(reports, "内容失效") {
		t.Fatal("管理员看不到举报")
	}
	call(admin, "POST", base+"/moderation", `{"action":"hide","reason":" "}`, 400)
	action := fmt.Sprintf(`{"action":"hide","reason":"移除不当回复","comment_id":%d}`, child.ID)
	call(admin, "POST", base+"/moderation", action, 200)
	if strings.Contains(call(reader, "GET", base+"/comments", "", 200), "见附录") {
		t.Error("回复下架后仍可见")
	}
	other := "/posts/" + second.String() + "/moderation"
	call(admin, "POST", other, hide, 200)
	call(reader, "GET", "/admin/reports?scope=hidden", "", 403)
	if got := call(admin, "GET", "/admin/reports?scope=hidden", "", 200); !strings.Contains(got, second.String()) || !strings.Contains(got, "移除不当回复") {
		t.Fatal("未被举报的下架目标也应能恢复")
	}
	call(admin, "POST", other, `{"action":"restore","reason":"复核通过"}`, 200)
	if strings.Contains(call(admin, "GET", "/admin/reports?scope=hidden", "", 200), second.String()) {
		t.Fatal("已恢复帖子仍在待恢复列表")
	}
	call(admin, "POST", base+"/moderation", hide, 200)
	call(reader, "GET", base, "", 404)
	call(reader, "GET", base+"/passages?revision=1", "", 404)
	call(reader, "GET", base+"/comments", "", 404)
	call(reader, "POST", base+"/comments", reply, 404)
	if err := CheckInteraction(ctx, svc.db, reader, id); !errors.Is(err, ErrPostNotFound) {
		t.Fatal("下架帖可被点赞")
	}
	if posts, err := svc.PublicPosts(ctx, []idgen.ID{id}); err != nil || len(posts) != 0 {
		t.Fatal("下架帖仍被公开查询命中")
	}
	if _, err := svc.SetVisibility(ctx, author, id, "private"); err != nil {
		t.Fatal(err)
	}
	call(admin, "POST", base+"/moderation", `{"action":"restore","reason":"已复核"}`, 200)
	call(reader, "GET", base, "", 404)
	p, err := svc.SetVisibility(ctx, author, id, "public")
	if err != nil || p.Revision != 5 {
		t.Fatalf("发布修订未追踪可见性，%v", err)
	}
	call(reader, "GET", base+"/passages?revision=1", "", 409)
	call(reader, "GET", base+"/passages?revision=5", "", 200)
	var audit int
	if err := svc.db.GetContext(ctx, &audit, "SELECT COUNT(*) FROM moderation_actions WHERE post_id=? AND moderator_id=? AND reason<>''", id, admin); err != nil || audit != 3 {
		t.Errorf("审计记录 %d %v", audit, err)
	}
	if n := len(postMessageTypes(t, svc, id)); n != 5 {
		t.Errorf("状态变化缺少 outbox，%d", n)
	}
}

func TestWaiterInvalidatedBeforeDetailSigning(t *testing.T) {
	svc := integrationService(t)
	ctx := t.Context()
	author := createEditor(t, svc)
	id := readyDraft(t, svc, author)
	if _, err := svc.Publish(ctx, author, id, "public", 3); err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	defer rdb.Close()
	handler := NewHandler(svc, user.NewService(svc.db, rdb), rdb)
	shared, err := handler.fetchDetail(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SetVisibility(ctx, author, id, "private"); err != nil {
		t.Fatal(err)
	}
	for _, waited := range []bool{true, false} {
		if _, err = handler.detailForViewer(ctx, shared, 0, waited); !errors.Is(err, ErrPostNotFound) {
			t.Fatal("回源期间权限变化后仍复用了快照")
		}
	}
}
