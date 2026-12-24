package feed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/redis/go-redis/v9"

	"folio/internal/auth"
	"folio/internal/counter"
	"folio/internal/httpx"
	"folio/internal/idgen"
	"folio/internal/interaction"
	"folio/internal/messaging"
	"folio/internal/post"
	"folio/internal/user"
)

// 集成测试连接 make deps-up 启动的 MySQL 与 Redis，以 FOLIO_INTEGRATION=1 门控。

type testEnv struct {
	svc *Service
	db  *sqlx.DB
	rdb *redis.Client
}

func integrationEnv(t testing.TB) testEnv {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	db, err := sqlx.Open("mysql", "folio:folio@tcp(127.0.0.1:3306)/folio?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() {
		_ = rdb.Close()
		_ = db.Close()
	})
	posts := post.NewService(db, nil, nil, "", "")
	users := user.NewService(db, rdb)
	svc := NewService(rdb, posts, users, counter.NewService(db), interaction.NewService(db, rdb))

	return testEnv{svc: svc, db: db, rdb: rdb}
}

// seedPosts 为一个新作者插入 n 篇已发布的公开笔记，返回它们的 ID（按发布时间从新到旧）。
// 发布时间放在未来，并且随真实时间增长（真实的 1 毫秒对应 10 毫秒），每篇间隔 1 毫秒：
// 后插入的一批总比之前插入的都新，保证它们排在 Feed 最前面。
func seedPosts(t testing.TB, env testEnv, n int) (authorID uint64, newestFirst []idgen.ID) {
	t.Helper()
	ctx := context.Background()
	res, err := env.db.ExecContext(ctx, "INSERT INTO users (email, password_hash, nickname) VALUES (?, 'x', 'feed-author')",
		fmt.Sprintf("feed-%d@example.com", rand.Uint64()))
	if err != nil {
		t.Fatal(err)
	}
	author, _ := res.LastInsertId()

	elapsed := time.Since(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	base := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC).Add(elapsed.Truncate(time.Millisecond) * 10)
	for i := range n {
		id, err := idgen.New()
		if err != nil {
			t.Fatal(err)
		}
		_, err = env.db.ExecContext(ctx,
			`INSERT INTO posts (id, author_id, visibility, title, tags, published_at)
			 VALUES (?, ?, 'public', ?, '["go"]', ?)`,
			id, author, fmt.Sprintf("post %d", i), base.Add(time.Duration(i)*time.Millisecond))
		if err != nil {
			t.Fatal(err)
		}
		newestFirst = append(newestFirst, id)
	}
	slices.Reverse(newestFirst)
	return uint64(author), newestFirst
}

func TestTrashPaginationWithSameDeletionTime(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	author, ids := seedPosts(t, env, PageSize+1)
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET deleted_at=NOW(3) WHERE author_id=?", author); err != nil {
		t.Fatal(err)
	}
	first, err := env.svc.MyTrash(ctx, author, "")
	if err != nil || len(first.Items) != PageSize || first.NextCursor == "" {
		t.Fatalf("first trash page: %+v, %v", first, err)
	}
	second, err := env.svc.MyTrash(ctx, author, first.NextCursor)
	if err != nil || len(second.Items) != 1 || second.NextCursor != "" {
		t.Fatalf("second trash page: %+v, %v", second, err)
	}
	seen := make(map[idgen.ID]bool)
	for _, item := range slices.Concat(first.Items, second.Items) {
		seen[item.ID] = true
	}
	for _, id := range ids {
		if !seen[id] {
			t.Fatalf("missing trash item %s", id)
		}
	}
}

func TestDraftBoxAndPublications(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	author, ids := seedPosts(t, env, 1)
	other, _ := seedPosts(t, env, 0)
	title := "待发布的修改"
	if _, err := env.svc.posts.SaveDraft(ctx, author, ids[0], post.DraftUpdate{Title: &title, EditVersion: 1}); err != nil {
		t.Fatal(err)
	}
	for range PageSize {
		if _, err := env.svc.posts.CreateDraft(ctx, author); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE post_drafts SET updated_at='2026-01-01 00:00:00.123' WHERE author_id=?", author); err != nil {
		t.Fatal(err)
	}
	first, err := env.svc.MyDrafts(ctx, author, "")
	if err != nil || len(first.Items) != PageSize || first.NextCursor == "" {
		t.Fatalf("first: %+v, %v", first, err)
	}
	second, err := env.svc.MyDrafts(ctx, author, first.NextCursor)
	if err != nil || len(second.Items) != 1 || second.NextCursor != "" {
		t.Fatalf("second: %+v, %v", second, err)
	}
	seen := map[idgen.ID]bool{}
	for _, item := range slices.Concat(first.Items, second.Items) {
		if seen[item.ID] || (item.PublishedAt != nil) != (item.ID == ids[0]) || (item.ID == ids[0] && item.Title != title) {
			t.Fatalf("unexpected draft: %+v", item)
		}
		seen[item.ID] = true
	}
	if !seen[ids[0]] {
		t.Fatal("missing edit")
	}
	if page, err := env.svc.MyPosts(ctx, author, ""); err != nil || len(page.Items) != 1 || page.Items[0].Title != "post 0" || page.Items[0].Visibility != "public" {
		t.Fatalf("published: %+v, %v", page, err)
	}
	if items, err := env.svc.Items(ctx, other, ids); err != nil || len(items) != 1 || items[0].Visibility != "" {
		t.Fatalf("公开卡片不应带管理字段，错误 %v", err)
	}
	if _, err := env.svc.posts.SetVisibility(ctx, author, ids[0], "private"); err != nil {
		t.Fatal(err)
	}
	if page, err := env.svc.MyPosts(ctx, author, ""); err != nil || len(page.Items) != 1 || page.Items[0].Visibility != "private" {
		t.Fatalf("作者应能看到私密状态，错误 %v", err)
	}
	if page, err := env.svc.MyDrafts(ctx, other, ""); err != nil || len(page.Items) != 0 {
		t.Fatalf("other author: %+v, %v", page, err)
	}
}

func TestMyPostsCursorUsesCreationTime(t *testing.T) {
	env := integrationEnv(t)
	ctx := context.Background()
	author, ids := seedPosts(t, env, PageSize+2)
	const fixedTime = "2026-01-01 09:00:00.005"
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET created_at = ? WHERE author_id = ?", fixedTime, author); err != nil {
		t.Fatal(err)
	}
	// 让最小的 UUID 对应最新创建时间，其他记录时间相同并跨越分页边界。
	oldestID := ids[len(ids)-1]
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET created_at = ? WHERE id = ?", "2026-01-01 09:00:01.005", oldestID); err != nil {
		t.Fatal(err)
	}
	want := append([]idgen.ID{oldestID}, ids[:len(ids)-1]...)
	first, err := env.svc.MyPosts(ctx, author, "")
	if err != nil || first.NextCursor == "" || !slices.Equal(itemIDs(first.Items), want[:PageSize]) {
		t.Fatalf("first page = %v (next %q), err %v; want %v", itemIDs(first.Items), first.NextCursor, err, want[:PageSize])
	}
	second, err := env.svc.MyPosts(ctx, author, first.NextCursor)
	if err != nil || second.NextCursor != "" || !slices.Equal(itemIDs(second.Items), want[PageSize:]) {
		t.Fatalf("second page = %v (next %q), err %v; want %v", itemIDs(second.Items), second.NextCursor, err, want[PageSize:])
	}
}

func TestMyFavoritesPagination(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	router := gin.New()
	NewHandler(env.svc).RegisterRoutes(router.Group("/api/v1"), auth.RequireAuth(nil), auth.OptionalAuth(nil))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/users/me/favorites", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("favorites without credentials: status %d, want 401", response.Code)
	}

	viewer, private := seedPosts(t, env, 1)
	other, public := seedPosts(t, env, PageSize+4)
	for _, change := range []struct {
		query string
		args  []any
	}{
		{"INSERT INTO post_favorites (user_id, post_id, created_at) SELECT ?, id, '2026-01-01 09:00:00.005' FROM posts WHERE author_id = ?", []any{viewer, other}},
		{"INSERT INTO post_favorites (user_id, post_id, created_at) VALUES (?, ?, '2026-01-01 09:00:01.005')", []any{viewer, private[0]}},
		{"INSERT INTO post_favorites (user_id, post_id) VALUES (?, ?)", []any{other, private[0]}},
		{"UPDATE posts SET visibility = 'private' WHERE id IN (?, ?)", []any{private[0], public[0]}},
		{"UPDATE posts SET deleted_at=NOW(3) WHERE id = ?", []any{public[1]}},
		{"DELETE FROM posts WHERE id = ?", []any{public[2]}},
		{"INSERT INTO post_likes (user_id, post_id) VALUES (?, ?)", []any{viewer, private[0]}},
	} {
		if _, err := env.db.ExecContext(ctx, change.query, change.args...); err != nil {
			t.Fatal(err)
		}
	}
	want := append(slices.Clone(private), public[3:]...)
	first, err := env.svc.MyFavorites(ctx, viewer, "")
	if err != nil || first.NextCursor == "" || !slices.Equal(itemIDs(first.Items), want[:PageSize]) {
		t.Fatalf("first favorite page = %v (next %q), err %v; want %v", itemIDs(first.Items), first.NextCursor, err, want[:PageSize])
	}
	if item := first.Items[0]; !item.Liked || !item.Faved || item.Author.ID != viewer || item.Favs == nil || *item.Favs != 2 {
		t.Fatalf("favorite item not assembled: %+v", item)
	}
	second, err := env.svc.MyFavorites(ctx, viewer, first.NextCursor)
	if err != nil || second.NextCursor != "" || !slices.Equal(itemIDs(second.Items), want[PageSize:]) {
		t.Fatalf("second favorite page = %v (next %q), err %v; want %v", itemIDs(second.Items), second.NextCursor, err, want[PageSize:])
	}
	empty, err := env.svc.MyFavorites(ctx, other, "")
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != "" {
		t.Fatalf("other user's favorites = %+v, err %v; want empty page", empty, err)
	}
}

func TestPublicCatalogPagination(t *testing.T) {
	env := integrationEnv(t)
	ctx := context.Background()
	_, newest := seedPosts(t, env, 26)
	// 从本次写入的第一篇之后开始，不依赖其他用例是否留下时间更晚的笔记。
	var start time.Time
	if err := env.db.GetContext(ctx, &start, "SELECT published_at FROM posts WHERE id=?", newest[0]); err != nil {
		t.Fatal(err)
	}
	first, err := env.svc.PublicCatalog(ctx, encodeCursor(start, newest[0]))
	newest = newest[1:]
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(itemIDs(first.Items), newest[:PageSize]) || first.NextCursor == "" {
		t.Fatalf("first page = %v (next %q), want %v", itemIDs(first.Items), first.NextCursor, newest[:PageSize])
	}
	if first.Items[0].Author.Nickname != "feed-author" || first.Items[0].Tags[0] != "go" {
		t.Fatalf("item not assembled: %+v", first.Items[0])
	}

	second, err := env.svc.PublicCatalog(ctx, first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	// 第二页先是剩下的 5 篇，之后是库里更早的笔记
	if got := itemIDs(second.Items)[:5]; !slices.Equal(got, newest[PageSize:]) {
		t.Fatalf("second page starts with %v, want %v", got, newest[PageSize:])
	}

}

func TestAuthorPublicPostsPagination(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	viewer, _ := seedPosts(t, env, 0)
	author, ids := seedPosts(t, env, PageSize+3)
	seedPosts(t, env, 1)

	for _, change := range []struct {
		statement string
		args      []any
	}{
		{"UPDATE posts SET published_at = ? WHERE author_id = ?", []any{"2026-01-01 09:00:00.123", author}},
		{"UPDATE posts SET published_at = ? WHERE id = ?", []any{"2026-01-01 09:00:00.124", ids[0]}},
		{"UPDATE posts SET deleted_at = NOW(3) WHERE id = ?", []any{ids[1]}},
		{"UPDATE posts SET visibility = 'private' WHERE id = ?", []any{ids[2]}},
		{"INSERT INTO post_likes (user_id, post_id) VALUES (?, ?)", []any{viewer, ids[0]}},
		{"INSERT INTO post_favorites (user_id, post_id) VALUES (?, ?)", []any{viewer, ids[0]}},
	} {
		if _, err := env.db.ExecContext(ctx, change.statement, change.args...); err != nil {
			t.Fatal(err)
		}
	}
	tied := slices.Clone(ids[3:])
	slices.SortFunc(tied, func(a, b idgen.ID) int { return strings.Compare(b.String(), a.String()) })
	want := append([]idgen.ID{ids[0]}, tied...)

	// 作者本人也不能通过公开入口看到私密笔记。读者无需先关注。
	for _, reader := range []uint64{0, viewer, author} {
		first, err := env.svc.AuthorPublicPosts(ctx, author, reader, "")
		if err != nil || first.NextCursor == "" || !slices.Equal(itemIDs(first.Items), want[:PageSize]) {
			t.Fatalf("reader %d: first page = %v, err %v", reader, itemIDs(first.Items), err)
		}
		if item := first.Items[0]; item.Liked != (reader == viewer) || item.Faved != (reader == viewer) {
			t.Fatalf("reader %d: liked=%v, faved=%v", reader, item.Liked, item.Faved)
		}
		second, err := env.svc.AuthorPublicPosts(ctx, author, reader, first.NextCursor)
		if err != nil || second.NextCursor != "" || !slices.Equal(itemIDs(second.Items), want[PageSize:]) {
			t.Fatalf("reader %d: second page = %v, err %v", reader, itemIDs(second.Items), err)
		}
	}
	empty, err := env.svc.AuthorPublicPosts(ctx, viewer, author, "")
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != "" {
		t.Fatalf("empty author page = %+v, err %v", empty, err)
	}
}

func TestAuthorPublicPostsRoutes(t *testing.T) {
	env := integrationEnv(t)
	author, ids := seedPosts(t, env, 1)
	router := gin.New()
	NewHandler(env.svc).RegisterRoutes(router.Group("/api/v1"), auth.RequireAuth(nil), auth.OptionalAuth(nil))
	path := fmt.Sprintf("/users/%d/posts", author)
	for _, tc := range []struct {
		path string
		want int
	}{
		{path, http.StatusOK},
		{path + "?cursor=bad", http.StatusBadRequest},
		{"/users/0/posts", http.StatusBadRequest},
		{"/users/bad/posts", http.StatusBadRequest},
		{"/users/me/posts", http.StatusUnauthorized},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1"+tc.path, nil))
		if response.Code != tc.want || (tc.want == http.StatusOK && !strings.Contains(response.Body.String(), ids[0].String())) {
			t.Fatalf("%s: status %d, body %s", tc.path, response.Code, response.Body.String())
		}
	}
}

// 用户态只在返回给这个用户的副本上，不会写进共享的 Redis 页面。
func TestViewerStateNotShared(t *testing.T) {
	env := integrationEnv(t)
	ctx := context.Background()
	_, newest := seedPosts(t, env, 3)
	viewer := uint64(1 + rand.IntN(1000))
	if _, err := env.db.ExecContext(ctx, `INSERT INTO post_likes (user_id, post_id) VALUES (?, ?)`, viewer, newest[0]); err != nil {
		t.Fatal(err)
	}

	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET published_at = NOW(3) WHERE id = ?", newest[0]); err != nil {
		t.Fatal(err)
	}
	if err := refreshHot(ctx, env.db, env.rdb, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	// 在页面中按 ID 找到这篇笔记（同一次运行中其他测试插入的笔记可能排在它前面）
	find := func(p Page) Item {
		for _, it := range p.Items {
			if it.ID == newest[0] {
				return it
			}
		}
		t.Fatalf("post %s not on the first page", newest[0])
		return Item{}
	}

	mine, err := env.svc.Hot(ctx, viewer, "")
	if err != nil {
		t.Fatal(err)
	}
	if !find(mine).Liked {
		t.Fatal("viewer's like not overlaid")
	}

	anonymous, err := env.svc.Hot(ctx, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if find(anonymous).Liked {
		t.Fatal("viewer state leaked into the shared page")
	}
}

func TestDiscoverySkipsIncompleteDetails(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	_, ids := seedPosts(t, env, 3)
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET author_id=0 WHERE id=?", ids[1]); err != nil {
		t.Fatal(err)
	}
	items, err := env.svc.DiscoveryItems(ctx, 0, ids, DiscoveryFilter{})
	if err != nil || !slices.Equal(itemIDs(items), []idgen.ID{ids[0], ids[2]}) {
		t.Fatalf("不完整的详情影响了其他卡片：%v，%v", itemIDs(items), err)
	}
	if n, err := env.rdb.Exists(ctx, post.DetailCacheKey(ids[1])).Result(); err != nil || n != 0 {
		t.Fatalf("缺少作者资料的详情不应回填：%d，%v", n, err)
	}
}

func TestDiscoveryLateFillKeepsNewerDetail(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	_, ids := seedPosts(t, env, 1)
	id := ids[0]
	old, err := env.svc.loadPublicDetails(ctx, ids)
	if err != nil || len(old) != 1 {
		t.Fatalf("读取旧版：%v，%v", old, err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET title='新版', content_key='new.md' WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.DiscoveryItems(ctx, 0, ids, DiscoveryFilter{}); err != nil {
		t.Fatal(err)
	}
	if err := post.FillPublicDetails(ctx, env.rdb, old); err != nil {
		t.Fatal(err)
	}
	got, err := post.CachedDetails(ctx, env.rdb, 0, ids)
	if err != nil || got[id] == nil || got[id].Title != "新版" || got[id].ContentKey != "new.md" {
		t.Fatalf("迟到的回填覆盖了新版：%+v，%v", got[id], err)
	}
}

func TestDiscoveryMissChecksVisibilityAndInvalidates(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	_, ids := seedPosts(t, env, 2)
	postID := ids[0]
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility = 'private' WHERE id = ?", postID); err != nil {
		t.Fatal(err)
	}
	items, err := env.svc.DiscoveryItems(ctx, 0, ids, DiscoveryFilter{})
	if err != nil || !slices.Equal(itemIDs(items), ids[1:]) {
		t.Fatalf("未命中时应排除私密笔记：%v，%v", itemIDs(items), err)
	}
	if n, err := env.rdb.Exists(ctx, post.DetailCacheKey(postID)).Result(); err != nil || n != 0 {
		t.Fatalf("私密笔记不应写入缓存：%d，%v", n, err)
	}
	postID = ids[1]
	if n, err := env.rdb.Exists(ctx, post.DetailCacheKey(postID)).Result(); err != nil || n != 1 {
		t.Fatalf("公开笔记未回填：%d，%v", n, err)
	}
	for range 2 {
		if err := invalidate(ctx, env.rdb, messaging.Message{Type: messaging.PostUpdated, AggregateID: postID}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := env.rdb.Exists(ctx, post.DetailCacheKey(postID)).Result(); err != nil || n != 0 {
		t.Fatalf("stale keys remaining: %d, %v", n, err)
	}

	// 模拟第一次删除之后，旧详情被读请求写回。
	detailKey := post.DetailCacheKey(postID)
	if err := env.rdb.Set(ctx, detailKey, "old detail", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-deadline.Done():
			t.Fatal("delayed deletion did not remove the refilled detail")
		case <-ticker.C:
			n, err := env.rdb.Exists(deadline, detailKey).Result()
			if err != nil {
				t.Fatal(err)
			}
			if n == 0 {
				return
			}
		}
	}
}

func TestHotCursorKeepsPreviousVersion(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	author, ids := seedPosts(t, env, PageSize+2)
	// 独立时间窗口，避免上次运行留下的高分笔记占据榜首。
	now := time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
	t.Cleanup(func() {
		if _, err := env.db.ExecContext(context.Background(), "UPDATE posts SET deleted_at=NOW(3) WHERE author_id=?", author); err != nil {
			t.Error(err)
		}
	})
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET published_at = ? WHERE author_id = ?", now.Add(-time.Second), author); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "INSERT INTO post_favorites (user_id, post_id) VALUES (?, ?)", author, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := refreshHot(ctx, env.db, env.rdb, now); err != nil {
		t.Fatal(err)
	}
	first, err := env.svc.Hot(ctx, 0, "")
	if err != nil || first.NextCursor == "" || first.Items[0].ID != ids[0] {
		t.Fatalf("first hot page: %+v, %v", first, err)
	}
	version, _, _ := strings.Cut(first.NextCursor, "_")
	if _, err := env.db.ExecContext(ctx, "INSERT INTO post_favorites (user_id, post_id) VALUES (?, ?), (?, ?)", author, ids[len(ids)-1], author+10000, ids[len(ids)-1]); err != nil {
		t.Fatal(err)
	}
	if err := refreshHot(ctx, env.db, env.rdb, now); err != nil {
		t.Fatal(err)
	}
	fresh, err := env.svc.Hot(ctx, 0, "")
	if err != nil || fresh.Items[0].ID != ids[len(ids)-1] {
		t.Fatalf("fresh hot page: %+v, %v", fresh, err)
	}
	second, err := env.svc.Hot(ctx, 0, first.NextCursor)
	if err != nil || !slices.Contains(itemIDs(second.Items), ids[len(ids)-1]) {
		t.Fatalf("second hot page: %+v, %v", second, err)
	}
	for _, item := range first.Items {
		if slices.Contains(itemIDs(second.Items), item.ID) {
			t.Fatalf("repeated hot note: %s", item.ID)
		}
	}
	if err := env.rdb.Del(ctx, hotPrefix+version).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Hot(ctx, 0, first.NextCursor); !errors.Is(err, errHotExpired) {
		t.Fatalf("expired hot cursor: %v", err)
	}
}

func TestPrivatePostRejectsInteractionsWhileDetailIsCached(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	author, ids := seedPosts(t, env, 1)
	id := ids[0]
	router := gin.New()
	reader := func(c *gin.Context) { httpx.SetUserID(c, author+1) }
	api := router.Group("/api/v1")
	post.NewHandler(env.svc.posts, env.svc.users, env.rdb).RegisterRoutes(api, reader, reader)
	interaction.NewHandler(env.svc.interactions).RegisterRoutes(api, reader)
	request := func(method, suffix string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequestWithContext(ctx, method, "/api/v1/posts/"+id.String()+suffix, nil))
		if w.Code != want {
			t.Fatalf("%s %s 状态码 %d，期望 %d", method, suffix, w.Code, want)
		}
	}
	request("GET", "", 200)
	if _, err := env.svc.posts.SetVisibility(ctx, author, id, "private"); err != nil {
		t.Fatal(err)
	}
	request("GET", "", 200)
	request("PUT", "/like", 404)
	request("PUT", "/fav", 404)
	items, err := env.svc.DiscoveryItems(ctx, 0, ids, DiscoveryFilter{})
	if err != nil || !slices.Equal(itemIDs(items), ids) {
		t.Fatalf("失效前应与详情共用旧公开版：%v，%v", items, err)
	}
	if mine, err := env.svc.DiscoveryItems(ctx, author, ids, DiscoveryFilter{}); err != nil || len(mine) != 0 {
		t.Fatalf("作者的首页应排除已转私密的笔记：%v，%v", mine, err)
	}
	if err := invalidate(ctx, env.rdb, messaging.Message{Type: messaging.PostUpdated, AggregateID: id}); err != nil {
		t.Fatal(err)
	}
	request("GET", "", 404)
	if items, err = env.svc.DiscoveryItems(ctx, 0, ids, DiscoveryFilter{}); err != nil || len(items) != 0 {
		t.Fatalf("失效后仍展示私密笔记：%v，%v", items, err)
	}
}

func TestDiscoverySharesDetailCacheAndRefillsMiss(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	author, ids := seedPosts(t, env, 2)
	router := gin.New()
	post.NewHandler(env.svc.posts, user.NewService(env.db, env.rdb), env.rdb).RegisterRoutes(router.Group("/api/v1"), auth.RequireAuth(nil), auth.OptionalAuth(nil))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/posts/"+ids[0].String(), nil))
	if response.Code != http.StatusOK {
		t.Fatalf("detail status = %d: %s", response.Code, response.Body)
	}
	viewer := author + 1
	if _, err := env.db.ExecContext(ctx, "INSERT INTO post_likes (user_id, post_id) VALUES (?, ?), (?, ?)", viewer, ids[0], viewer, ids[1]); err != nil {
		t.Fatal(err)
	}
	items, err := env.svc.DiscoveryItems(ctx, viewer, ids, DiscoveryFilter{Tag: "go"})
	if err != nil || len(items) != 2 || *items[0].Likes != 0 || *items[1].Likes != 1 || !items[0].Liked || !items[1].Liked {
		t.Fatalf("discovery items: %+v, %v", items, err)
	}
	key := post.DetailCacheKey(ids[1])
	if ttl, err := env.rdb.PTTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > 33*time.Second {
		t.Fatalf("列表回填有效期：%s，%v", ttl, err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET title='新版', tags=JSON_ARRAY('new') WHERE id=?", ids[1]); err != nil {
		t.Fatal(err)
	}
	if err := env.rdb.PExpire(ctx, key, 10*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	mine, err := env.svc.DiscoveryItems(ctx, author, ids, DiscoveryFilter{})
	if err != nil || len(mine) != 2 || mine[1].Title != "新版" || *mine[0].Likes != 1 || mine[0].Liked {
		t.Fatalf("作者未看到当前发布版：%v，%v", mine, err)
	}
	items, err = env.svc.DiscoveryItems(ctx, 0, ids, DiscoveryFilter{Tag: "go"})
	if err != nil || !slices.Equal(itemIDs(items), ids) || items[1].Liked || items[1].Title != "post 0" {
		t.Fatalf("旧公开版或个人状态错误：%v，%v", items, err)
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/posts/"+ids[1].String(), nil))
	var detail post.PostResponse
	if err := json.Unmarshal(response.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || detail.Title != "post 0" || detail.Counts == nil || detail.Likes != 1 {
		t.Fatalf("详情未复用列表回填：%d %s", response.Code, response.Body)
	}
	if ttl, err := env.rdb.PTTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > 10*time.Second {
		t.Fatalf("命中后不应续期：%s，%v", ttl, err)
	}
	if err := env.rdb.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	items, err = env.svc.DiscoveryItems(ctx, 0, ids, DiscoveryFilter{Tag: "go"})
	if err != nil || !slices.Equal(itemIDs(items), ids[:1]) {
		t.Fatalf("失效后应按新版标签筛选：%v，%v", items, err)
	}
	items, err = env.svc.DiscoveryItems(ctx, 0, ids, DiscoveryFilter{Tag: "new"})
	if err != nil || !slices.Equal(itemIDs(items), ids[1:]) || items[0].Title != "新版" {
		t.Fatalf("命中时应按缓存标签筛选：%v，%v", items, err)
	}
}

func TestRecentDeduplicatesAndChecksCurrentAccess(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	author, ids := seedPosts(t, env, 22)
	viewer := author + 10000
	for _, id := range ids {
		if err := post.RecordView(ctx, env.rdb, viewer, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := post.RecordView(ctx, env.rdb, viewer, ids[3]); err != nil {
		t.Fatal(err)
	}
	page, err := env.svc.Recent(ctx, viewer)
	if err != nil || len(page.Items) != 20 || page.Items[0].ID != ids[3] || page.Items[1].ID != ids[21] {
		t.Fatalf("recent views: %+v, %v", page, err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility = 'private' WHERE id = ?", ids[3]); err != nil {
		t.Fatal(err)
	}
	page, err = env.svc.Recent(ctx, viewer)
	if err != nil || len(page.Items) != 19 || slices.Contains(itemIDs(page.Items), ids[3]) {
		t.Fatalf("recent views after visibility change: %+v, %v", page, err)
	}
}

func TestRecentOnlyShowsPublishedPosts(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	author, ids := seedPosts(t, env, 1)
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility='private' WHERE id=?", ids[0]); err != nil {
		t.Fatal(err)
	}
	draft, err := env.svc.posts.CreateDraft(ctx, author)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟旧浏览记录中同时存在作者的私密发布版和新稿。
	for _, id := range []idgen.ID{ids[0], draft} {
		if err := post.RecordView(ctx, env.rdb, author, id); err != nil {
			t.Fatal(err)
		}
	}
	page, err := env.svc.Recent(ctx, author)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != ids[0] {
		t.Fatalf("最近浏览应只保留私密发布版，实际 ID %v，错误 %v", itemIDs(page.Items), err)
	}
}
