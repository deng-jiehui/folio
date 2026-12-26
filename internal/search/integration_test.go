package search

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

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/elastic/go-elasticsearch/v8/esapi"
	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/redis/go-redis/v9"

	"folio/internal/auth"
	"folio/internal/counter"
	"folio/internal/esutil"
	"folio/internal/feed"
	"folio/internal/idgen"
	"folio/internal/interaction"
	"folio/internal/messaging"
	"folio/internal/post"
	"folio/internal/user"
)

// 集成测试连接 make deps-up 启动的全部依赖，以 FOLIO_INTEGRATION=1 门控。
// 每个测试用一个随机生成的英文单词作为「暗号」写进标题或正文，搜索它就只会命中本测试的数据。

type testEnv struct {
	svc     *Service
	indexer *Indexer
	es      *elasticsearch.Client
	db      *sqlx.DB
	mc      *minio.Client
	author  uint64
}

func integrationEnv(t *testing.T) testEnv {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	ctx := context.Background()
	db, err := sqlx.Open("mysql", "folio:folio@tcp(127.0.0.1:3306)/folio?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() {
		_ = rdb.Close()
		_ = db.Close()
	})
	es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{"http://127.0.0.1:9200"}})
	if err != nil {
		t.Fatal(err)
	}
	mc, err := minio.New("127.0.0.1:9000", &minio.Options{Creds: credentials.NewStaticV4("folio", "folio-secret", "")})
	if err != nil {
		t.Fatal(err)
	}
	if err := post.EnsureBucket(ctx, mc, "folio"); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureIndex(ctx, es); err != nil {
		t.Fatal(err)
	}

	if err := activateIndex(ctx, es); err != nil {
		t.Fatal(err)
	}

	posts := post.NewService(db, mc, mc, "folio", "http://127.0.0.1:8080")
	users := user.NewService(db, rdb)
	counters := counter.NewService(db)
	feedSvc := feed.NewService(rdb, posts, users, counters, interaction.NewService(db, rdb))

	res, err := db.ExecContext(ctx, "INSERT INTO users (email, password_hash, nickname) VALUES (?, 'x', 'search-author')",
		fmt.Sprintf("search-%d@example.com", rand.Uint64()))
	if err != nil {
		t.Fatal(err)
	}
	author, _ := res.LastInsertId()

	return testEnv{
		svc: NewService(es, rdb, feedSvc, posts), indexer: NewIndexer(es, posts),
		es: es, db: db, mc: mc, author: uint64(author),
	}
}

// secretWord 返回一个随机的小写英文单词，IK 会把它当作一个整词。
func secretWord() string {
	b := make([]byte, 10)
	for i := range b {
		b[i] = byte('a' + rand.IntN(26))
	}
	return string(b)
}

// addPost 插入一篇已发布的公开笔记（正文写入对象存储），并同步到索引。
func addPost(t *testing.T, env testEnv, title, body string, tags []string) idgen.ID {
	t.Helper()
	return addPostAt(t, env, title, body, tags, time.Now())
}

func addPostAt(t *testing.T, env testEnv, title, body string, tags []string, publishedAt time.Time) idgen.ID {
	t.Helper()
	ctx := context.Background()
	id, err := idgen.New()
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("posts/%s/test.md", id)
	_, err = env.mc.PutObject(ctx, "folio", key, strings.NewReader(body), int64(len(body)), minio.PutObjectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = env.db.ExecContext(ctx,
		`INSERT INTO posts (id, author_id, visibility, title, tags, content_key, published_at)
		 VALUES (?, ?, 'public', ?, ?, ?, ?)`,
		id, env.author, title, post.Tags(tags), key, publishedAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.indexer.sync(ctx, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// refresh 让刚写入的文档立即可搜（ES 默认每秒刷新一次）。
func refresh(t *testing.T, env testEnv) {
	t.Helper()
	if err := esutil.Do(context.Background(), env.es, esapi.IndicesRefreshRequest{Index: []string{indexName}}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestMissingBodyIsIsolatedAndRepairable(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	id := addPost(t, env, secretWord(), "test", nil)
	key := fmt.Sprintf("posts/%s/test.md", id)
	if err := env.mc.RemoveObject(ctx, "folio", key, minio.RemoveObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	msg := messaging.Message{Type: messaging.PostUpdated, AggregateID: id}
	if err := env.indexer.Handle(ctx, msg); !errors.Is(err, messaging.ErrInvalidData) {
		t.Errorf("missing object: %v", err)
	}
	if _, err := env.mc.PutObject(ctx, "folio", key, strings.NewReader("test"), 4, minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := env.indexer.Handle(ctx, msg); err != nil {
		t.Fatal(err)
	}
}

func resultIDs(p Page) []idgen.ID {
	ids := make([]idgen.ID, len(p.Items))
	for i, r := range p.Items {
		ids[i] = r.ID
	}
	return ids
}

func TestSearchRankingFilterAndRemoval(t *testing.T) {
	env := integrationEnv(t)
	ctx := context.Background()
	w := secretWord()

	inTitle := addPost(t, env, "Redis 分片位图 "+w, "用 SETBIT 记录点赞。", []string{"redis"})
	inBody := addPost(t, env, "Go 并发模式", "文中顺带提到了 "+w+" 这个词。", []string{"go"})
	addPost(t, env, "MySQL 索引", "与暗号无关的内容。", []string{"mysql"})
	refresh(t, env)

	page, err := env.svc.Search(ctx, 0, w, "", "")
	if err != nil {
		t.Fatal(err)
	}
	// 标题命中的权重更高，排在正文命中之前；无关的那篇不出现
	if got := resultIDs(page); !slices.Equal(got, []idgen.ID{inTitle, inBody}) {
		t.Fatalf("search %q = %v, want [%s %s]", w, got, inTitle, inBody)
	}
	if !strings.Contains(page.Items[0].Highlight.Title, "<em>"+w+"</em>") {
		t.Errorf("title highlight = %q", page.Items[0].Highlight.Title)
	}
	if !strings.Contains(page.Items[1].Highlight.Body, "<em>"+w+"</em>") {
		t.Errorf("body highlight = %q", page.Items[1].Highlight.Body)
	}
	if page.Items[0].Author.Nickname != "search-author" {
		t.Errorf("item not assembled from feed: %+v", page.Items[0].Item)
	}

	// 按标签过滤
	tagged, err := env.svc.Search(ctx, 0, w, "go", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := resultIDs(tagged); !slices.Equal(got, []idgen.ID{inBody}) {
		t.Fatalf("search %q with tag go = %v, want [%s]", w, got, inBody)
	}

	// 改为私密后同步：从索引中删除
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility = 'private' WHERE id = ?", inTitle); err != nil {
		t.Fatal(err)
	}
	if err := env.indexer.sync(ctx, inTitle); err != nil {
		t.Fatal(err)
	}
	refresh(t, env)
	page, err = env.svc.Search(ctx, 0, w, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := resultIDs(page); !slices.Equal(got, []idgen.ID{inBody}) {
		t.Fatalf("search after hiding = %v, want [%s]", got, inBody)
	}
}

func TestSearchLikesAffectCardsNotRanking(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	word := secretWord()
	first := addPost(t, env, word, "正文", nil)
	second := addPost(t, env, word, "正文", nil)
	if first.String() < second.String() {
		first, second = second, first
	}

	// 两篇内容相同，给 ID 较小的那篇点赞并重新同步，排名仍应按 ID 倒序。
	viewer := env.author + 1
	if _, err := env.db.ExecContext(ctx, "INSERT INTO post_likes (user_id, post_id) VALUES (?, ?)", viewer, second); err != nil {
		t.Fatal(err)
	}
	if err := env.indexer.sync(ctx, second); err != nil {
		t.Fatal(err)
	}
	refresh(t, env)
	check := func(wantLikes uint32, wantLiked bool) {
		t.Helper()
		page, err := env.svc.Search(ctx, viewer, word, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if got := resultIDs(page); !slices.Equal(got, []idgen.ID{first, second}) {
			t.Fatalf("search order = %v, want [%s %s]", got, first, second)
		}
		likes := page.Items[1].Likes
		if likes == nil || *likes != wantLikes || page.Items[1].Liked != wantLiked {
			t.Fatalf("expected likes=%d liked=%t, got %+v", wantLikes, wantLiked, page.Items[1].Item)
		}
	}
	check(1, true)

	// 取消点赞后个人状态立即变化，公开总数到缓存失效后再更新。
	if _, err := env.db.ExecContext(ctx, "DELETE FROM post_likes WHERE user_id = ? AND post_id = ?", viewer, second); err != nil {
		t.Fatal(err)
	}
	check(1, false)
	if err := env.svc.rdb.Del(ctx, post.DetailCacheKey(second)).Err(); err != nil {
		t.Fatal(err)
	}
	check(0, false)
}

func TestKeywordSearchReusesOnlyMatchingDetails(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	word, tag := secretWord(), secretWord()
	id := addPost(t, env, "旧标题", word, []string{tag})
	refresh(t, env)
	key := post.DetailCacheKey(id)
	check := func(viewer uint64, wantTitle string) {
		t.Helper()
		page, err := env.svc.Search(ctx, viewer, word, tag, "")
		if err != nil {
			t.Fatal(err)
		}
		if wantTitle == "" {
			if len(page.Items) != 0 {
				t.Fatalf("unexpected search result: %+v", page.Items)
			}
			return
		}
		if len(page.Items) != 1 || page.Items[0].Title != wantTitle ||
			!strings.Contains(page.Items[0].Highlight.Body, "<em>"+word+"</em>") {
			t.Fatalf("want %q with body highlight, got %+v", wantTitle, page.Items)
		}
	}

	// 用标签页回填旧版。发布后索引和缓存都没更新，所有人都必须跳过旧片段。
	if _, err := env.svc.Search(ctx, 0, "", tag, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET title='新标题', revision=revision+1 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	check(0, "")
	check(env.author, "")

	// 索引先更新，回源后可以展示新版，但不能覆盖原缓存或续期。
	if err := env.indexer.sync(ctx, id); err != nil {
		t.Fatal(err)
	}
	refresh(t, env)
	if err := env.svc.rdb.PExpire(ctx, key, 10*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	check(0, "新标题")
	cached, err := post.CachedDetails(ctx, env.svc.rdb, 0, []idgen.ID{id})
	if err != nil || cached[id] == nil || cached[id].Title != "旧标题" {
		t.Fatalf("unexpected cached detail: %v, %v", cached[id], err)
	}
	if ttl, err := env.svc.rdb.PTTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > 10*time.Second {
		t.Fatalf("unexpected TTL after search: %v, %v", ttl, err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility='private' WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	check(0, "")
}

func TestSearchHidesPreviousRevision(t *testing.T) {
	env := integrationEnv(t)
	w := secretWord()
	id := addPost(t, env, w, w, []string{"go"})
	refresh(t, env)
	if _, err := env.db.ExecContext(t.Context(), "UPDATE posts SET revision=revision+1, title='新版' WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	page, err := env.svc.Search(t.Context(), 0, w, "", "")
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("stale highlight: %v %v", page, err)
	}
	// 旧命中被跳过，回查到的新版仍可供其他列表复用。
	cached, err := post.CachedDetails(t.Context(), env.svc.rdb, 0, []idgen.ID{id})
	if err != nil || cached[id] == nil || cached[id].Revision != 2 || cached[id].Title != "新版" {
		t.Fatalf("missing new detail: %v, %v", cached[id], err)
	}
	page, err = env.svc.Search(t.Context(), 0, w, "", "")
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("old highlight mixed with new cached title: %v %v", page, err)
	}
	titles, err := env.svc.Suggest(t.Context(), w)
	if err != nil || len(titles) != 0 {
		t.Fatalf("stale suggestion: %v %v", titles, err)
	}
}

func TestSearchPagination(t *testing.T) {
	env := integrationEnv(t)
	ctx := context.Background()
	w := secretWord()
	for i := range 25 {
		addPost(t, env, fmt.Sprintf("%s 第 %d 篇", w, i), "正文", nil)
	}
	refresh(t, env)

	first, err := env.svc.Search(ctx, 0, w, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != pageSize || first.NextCursor == "" {
		t.Fatalf("first page: %d items, cursor %q", len(first.Items), first.NextCursor)
	}
	second, err := env.svc.Search(ctx, 0, w, "", first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	all := append(resultIDs(first), resultIDs(second)...)
	unique := make(map[idgen.ID]struct{}, len(all))
	for _, id := range all {
		unique[id] = struct{}{}
	}
	if len(unique) != 25 || len(all) != 25 {
		t.Fatalf("two pages returned %d results (%d unique), want 25 without overlap", len(all), len(unique))
	}

	// 页末候选的缓存已失效，主库已更新而索引仍是旧版。
	last := first.Items[pageSize-1].ID
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET revision=revision+1, title='新版' WHERE id=?", last); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.rdb.Del(ctx, post.DetailCacheKey(last)).Err(); err != nil {
		t.Fatal(err)
	}
	filtered, err := env.svc.Search(ctx, 0, w, "", "")
	if err != nil || filtered.NextCursor != first.NextCursor ||
		!slices.Equal(resultIDs(filtered), resultIDs(first)[:pageSize-1]) {
		t.Fatalf("filtered page: %v, cursor %q, err %v", resultIDs(filtered), filtered.NextCursor, err)
	}
}

func TestTagBrowsePagination(t *testing.T) {
	env := integrationEnv(t)
	ctx := context.Background()
	tag := secretWord()
	at := time.Date(2026, 1, 1, 0, 0, 0, 123000000, time.UTC)
	var tied []idgen.ID
	for i := range pageSize + 2 {
		tied = append(tied, addPostAt(t, env, fmt.Sprintf("第 %d 篇", i), "正文", []string{tag}, at))
	}
	slices.SortFunc(tied, func(a, b idgen.ID) int { return strings.Compare(b.String(), a.String()) })
	newest := addPostAt(t, env, "最新", "正文", []string{tag}, at.Add(time.Millisecond))
	addPostAt(t, env, "标签名不同", "正文", []string{tag + "x"}, at.Add(time.Second))
	refresh(t, env)

	// 模拟数据库已更新、索引尚未追上，两条过滤记录中有一条恰好在第一页末尾。
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility = 'private' WHERE id = ?", tied[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET tags = JSON_ARRAY() WHERE id = ?", tied[pageSize-2]); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	NewHandler(env.svc).RegisterRoutes(router.Group("/api/v1"), auth.OptionalAuth(nil))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/search?tag="+tag, nil))
	if response.Code != http.StatusOK {
		t.Fatalf("tag browse: status %d, body %s", response.Code, response.Body)
	}
	var first Page
	if err := json.NewDecoder(response.Body).Decode(&first); err != nil {
		t.Fatal(err)
	}
	wantFirst := append([]idgen.ID{newest}, tied[1:pageSize-2]...)
	if first.NextCursor == "" || !slices.Equal(resultIDs(first), wantFirst) {
		t.Fatalf("first page = %v (next %q), want %v", resultIDs(first), first.NextCursor, wantFirst)
	}
	if first.Items[0].Highlight != (Highlight{}) {
		t.Errorf("tag browse returned highlight: %+v", first.Items[0].Highlight)
	}
	second, err := env.svc.Search(ctx, 0, "", tag, first.NextCursor)
	if err != nil || second.NextCursor != "" || !slices.Equal(resultIDs(second), tied[pageSize-1:]) {
		t.Fatalf("second page = %v (next %q), err %v; want %v", resultIDs(second), second.NextCursor, err, tied[pageSize-1:])
	}
	empty, err := env.svc.Search(ctx, 0, "", secretWord(), "")
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != "" {
		t.Fatalf("empty page = %+v, err %v", empty, err)
	}
}

func TestSuggestFailsClosedWithoutMySQL(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	prefix, tag := secretWord(), secretWord()
	title := prefix + " 分片位图"
	addPost(t, env, title, "test", []string{tag})
	refresh(t, env)
	if _, err := env.svc.Search(ctx, 0, "", tag, ""); err != nil {
		t.Fatal(err)
	}
	// 主库不可达时，即使缓存命中也不泄露未核验的标题。
	if err := env.db.Close(); err != nil {
		t.Fatal(err)
	}
	titles, err := env.svc.Suggest(ctx, prefix)
	if err == nil || len(titles) != 0 {
		t.Fatalf("suggest without authority: %v, %v", titles, err)
	}
}

func TestSuggestRechecksAllCandidatesAgainstPrimary(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	prefix, tag := secretWord(), secretWord()
	hitTitle, oldTitle := prefix+" 标题未变", prefix+" 旧标题"
	newTitle, coldTitle := prefix+" 新标题", prefix+" 未缓存"
	hit := addPost(t, env, hitTitle, "test", []string{tag})
	renamed := addPost(t, env, oldTitle, "test", []string{tag})
	cold := addPost(t, env, coldTitle, "test", nil)
	refresh(t, env)

	// 标签页只缓存前两篇。第一篇撤下后，ES 和缓存暂时仍是旧公开版。
	if _, err := env.svc.Search(ctx, 0, "", tag, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility='private' WHERE id=?", hit); err != nil {
		t.Fatal(err)
	}
	// 第二篇的索引先更新，候选标题和缓存不同，应查主库确认新标题。
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET title=?, revision=revision+1 WHERE id=?", newTitle, renamed); err != nil {
		t.Fatal(err)
	}
	if err := env.indexer.sync(ctx, renamed); err != nil {
		t.Fatal(err)
	}
	refresh(t, env)
	titles, err := env.svc.Suggest(ctx, prefix)
	if err != nil || len(titles) != 2 || slices.Contains(titles, hitTitle) ||
		!slices.Contains(titles, newTitle) || !slices.Contains(titles, coldTitle) {
		t.Fatalf("mixed suggestions: %v, %v", titles, err)
	}
	details, err := post.CachedDetails(ctx, env.svc.rdb, 0, []idgen.ID{renamed, cold})
	if err != nil || details[renamed] == nil || details[renamed].Title != oldTitle || details[cold] != nil {
		t.Fatalf("unexpected cache after suggestion: %v, %v", details, err)
	}

	// 缓存失效不应再次改变已核验的联想顺序。
	if err := env.svc.rdb.Del(ctx, post.DetailCacheKey(hit)).Err(); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, title := range titles {
		if title != hitTitle {
			want = append(want, title)
		}
	}
	got, err := env.svc.Suggest(ctx, prefix)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("suggestions after invalidation: %v, %v, want %v", got, err, want)
	}
}

func TestSuggest(t *testing.T) {
	env := integrationEnv(t)
	w := secretWord()
	title := w + " 分片位图实践"
	id := addPost(t, env, title, "正文", nil)
	refresh(t, env)

	ctx := context.Background()
	titles, err := env.svc.Suggest(ctx, w[:5])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(titles, title) {
		t.Fatalf("suggest %q = %v, want to contain %q", w[:5], titles, title)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility = 'private' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	titles, err = env.svc.Suggest(ctx, w[:5])
	if err != nil || slices.Contains(titles, title) {
		t.Fatalf("suggest %q after post became private = %v, %v", w[:5], titles, err)
	}
}

func TestSuggestLongTitleAndStalePrefix(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	prefix := secretWord()
	common := prefix + " " + strings.Repeat("a", 50)
	title := common + " 数据库连接超时"
	id := addPost(t, env, title, "正文", nil)
	refresh(t, env)
	titles, err := env.svc.Suggest(ctx, prefix)
	if err != nil || !slices.Equal(titles, []string{title}) {
		t.Fatalf("长标题联想 %v，错误 %v", titles, err)
	}
	// 索引尚未更新。新旧名称共享相同的联想前缀，二者都不能从旧候选返回。
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET title=?, revision=revision+1 WHERE id=?", common+" 新标题", id); err != nil {
		t.Fatal(err)
	}
	if titles, err := env.svc.Suggest(ctx, prefix); err != nil || len(titles) != 0 {
		t.Fatalf("索引滞后时错误返回 %v，错误 %v", titles, err)
	}
}

func TestLatestPaginationAndRefresh(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	tag := secretWord()
	at := time.Now().UTC().Truncate(time.Millisecond)
	ids := make([]idgen.ID, pageSize+1)
	for i := range ids {
		ids[i] = addPostAt(t, env, "最新发布", "正文", nil, at.Add(-time.Duration(i)*time.Millisecond))
	}
	refresh(t, env)
	router := gin.New()
	NewHandler(env.svc).RegisterRoutes(router.Group("/api/v1"), auth.OptionalAuth(nil))
	get := func(query string) Page {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/feed/latest"+query, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("latest: status %d, body %s", response.Code, response.Body)
		}
		var page Page
		if err := json.NewDecoder(response.Body).Decode(&page); err != nil {
			t.Fatal(err)
		}
		return page
	}

	first := get("")
	if first.NextCursor == "" || !slices.Equal(resultIDs(first), ids[:pageSize]) {
		t.Fatalf("latest first page: %v, %q", resultIDs(first), first.NextCursor)
	}
	newest := addPostAt(t, env, "新笔记", "正文", []string{tag}, at.Add(time.Millisecond))
	refresh(t, env)
	second := get("?cursor=" + first.NextCursor)
	if len(second.Items) == 0 || second.Items[0].ID != ids[pageSize] {
		t.Fatalf("latest after new post: %v", resultIDs(second))
	}
	if updated := get(""); len(updated.Items) == 0 || updated.Items[0].ID != newest {
		t.Fatalf("latest refresh: %v", resultIDs(updated))
	}
	// 首页标签栏只统计最近 30 天，但选中标签后仍能浏览更早的笔记。
	older := addPostAt(t, env, "早期笔记", "正文", []string{tag}, at.Add(-31*24*time.Hour))
	refresh(t, env)
	if tagged := get("?tag=" + tag); !slices.Equal(resultIDs(tagged), []idgen.ID{newest, older}) {
		t.Fatalf("latest tag: %v", resultIDs(tagged))
	}
}

func TestActiveTags(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	// 排名取决于整个索引，避免已有笔记挤掉本次测试的标签。
	index := "folio_tags_test_" + secretWord()
	if _, err := esutil.EnsureIndex(ctx, env.es, index, mapping); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := esutil.Do(ctx, env.es, esapi.IndicesDeleteRequest{Index: []string{index}}, nil); err != nil {
			t.Error(err)
		}
	}()
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	start := now.Add(-30 * 24 * time.Hour)
	posts := []struct {
		publishedAt time.Time
		tags        []string
	}{
		{start.Add(-time.Millisecond), []string{"old"}},
		{start, []string{"redis", "go", "go", "go"}},
		{now.Add(-24 * time.Hour), []string{"mysql"}},
		{now, []string{"redis"}},
		{now.Add(time.Millisecond), []string{"future"}},
	}
	for i, p := range posts {
		body, err := esutil.JSONBody(map[string]any{"tags": p.tags, "published_at": p.publishedAt})
		if err != nil {
			t.Fatal(err)
		}
		if err := esutil.Do(ctx, env.es, esapi.IndexRequest{Index: index, DocumentID: fmt.Sprint(i), Body: body}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := esutil.Do(ctx, env.es, esapi.IndicesRefreshRequest{Index: []string{index}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := refreshActiveTags(ctx, env.es, env.svc.rdb, index, now); err != nil {
		t.Fatal(err)
	}
	addPost(t, env, "公开标签", "当前仍可浏览", []string{"redis", "go", "mysql"})
	if ttl := env.svc.rdb.TTL(ctx, activeTagsKey).Val(); ttl < 3*time.Hour-time.Minute || ttl > 3*time.Hour {
		t.Fatalf("active tags TTL = %v, want 3h", ttl)
	}
	router := gin.New()
	NewHandler(env.svc).RegisterRoutes(router.Group("/api/v1"), auth.OptionalAuth(nil))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/feed/tags", nil))
	var result struct {
		Tags []string `json:"tags"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || !slices.Equal(result.Tags, []string{"redis", "go", "mysql"}) {
		t.Fatalf("active tags: status %d, tags %v", response.Code, result.Tags)
	}
	// 即使没有新发布，旧笔记也会移出统计窗口，空结果要覆盖原来的标签栏。
	if err := refreshActiveTags(ctx, env.es, env.svc.rdb, index, now.Add(31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if tags, err := env.svc.ActiveTags(ctx); err != nil || tags == nil || len(tags) != 0 {
		t.Fatalf("active tags after window elapsed = %v, err %v", tags, err)
	}
}

func TestOnlyCurrentPublicTags(t *testing.T) {
	env := integrationEnv(t)
	ctx := t.Context()
	one, two, three := secretWord(), secretWord(), secretWord()
	first := addPost(t, env, "公开记录", "第一个标签", []string{one})
	second := addPost(t, env, "治理记录", "第二个标签", []string{two})
	addPost(t, env, "另一篇", "第三个标签", []string{three})
	cached, _ := json.Marshal([]string{three, two, one})
	if err := env.svc.rdb.Set(ctx, activeTagsKey, cached, time.Hour).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET visibility='private' WHERE id=?", first); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE posts SET hidden_at=NOW(3) WHERE id=?", second); err != nil {
		t.Fatal(err)
	}
	if got, err := env.svc.ActiveTags(ctx); err != nil || !slices.Equal(got, []string{three}) {
		t.Fatal("旧聚合包含不再公开的独有标签", got, err)
	}
}
