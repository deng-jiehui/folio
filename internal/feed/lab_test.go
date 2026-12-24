//go:build lab

package feed

import (
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"folio/internal/idgen"
	"folio/internal/post"
)

// TestLabReads 使用固定的 ID 和时间分布。独立统计账号避免探针计入被测请求。
func TestLabReads(t *testing.T) {
	if os.Getenv("FOLIO_LAB") != "1" {
		t.Skip("仅限 scripts/lab.sh")
	}
	env := integrationEnv(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	admin, err := sqlx.Open("mysql", "root:root@tcp(127.0.0.1:3306)/")
	check(err)
	defer func() { check(admin.Close()) }()
	exec := func(q string, args ...any) { t.Helper(); _, err := env.db.ExecContext(ctx, q, args...); check(err) }
	rows := func() int64 {
		var n int64
		check(admin.GetContext(ctx, &n, `SELECT SUM(SUM_ROWS_EXAMINED) FROM performance_schema.events_statements_summary_by_user_by_event_name
		WHERE USER='folio' AND EVENT_NAME IN ('statement/com/Execute','statement/sql/select')`))
		return n
	}
	measure := func(label string, fn func() error) {
		for range 3 {
			check(fn())
		}
		before := rows()
		var times []time.Duration
		for range 21 {
			start := time.Now()
			check(fn())
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		t.Logf("%s p50=%s p95=%s examined=%.1f", label, times[10], times[19], float64(rows()-before)/21)
	}
	exec("CREATE TABLE lab_numbers(n INT PRIMARY KEY)")
	exec(`INSERT INTO lab_numbers WITH RECURSIVE seq AS (SELECT 0 n UNION ALL SELECT n+1 FROM seq WHERE n<999)
		SELECT a.n*1000+b.n+1 FROM seq a JOIN seq b WHERE a.n<100`)
	// 保持其他 19 篇各 10 赞，只有第一篇的点赞数发生变化。
	exec(`INSERT INTO post_likes SELECT u.n,UNHEX(CONCAT('00000000000070008000',LPAD(HEX(p.n),12,'0')))
		FROM lab_numbers u JOIN lab_numbers p WHERE p.n BETWEEN 2 AND 20 AND u.n<=10`)
	var ids []idgen.ID
	for i := 1; i <= 20; i++ {
		id, err := idgen.Parse(fmt.Sprintf("00000000-0000-7000-8000-%012x", i))
		check(err)
		ids = append(ids, id)
	}
	last := 0
	for _, n := range []int{10, 1000, 100000} {
		exec("INSERT INTO post_likes SELECT n,? FROM lab_numbers WHERE n>? AND n<=?", ids[0], last, n)
		last = n
		measure(fmt.Sprintf("likes=%d", n), func() error {
			counts, err := post.ReadCounts(ctx, env.db, ids)
			if err == nil && int(counts[ids[0]].Likes) != n {
				t.Fatal("count mismatch")
			}
			return err
		})
	}
	// 未来时间仅用于把实验窗口与其他笔记分离，整个窗口内每隔一秒一篇。
	now := time.Date(2035, 1, 1, 0, 0, 0, 0, time.UTC)
	last = 0
	for _, n := range []int{1000, 10000, 100000} {
		exec(`INSERT INTO posts(id,author_id,title,tags,published_at)
			SELECT UNHEX(CONCAT('00000000000170008000',LPAD(HEX(n),12,'0'))),10000+MOD(n,1000),CONCAT('笔记',n),JSON_ARRAY('go'),TIMESTAMPADD(SECOND,-n,?)
			FROM lab_numbers WHERE n>? AND n<=?`, now, last, n)
		exec(`INSERT INTO post_likes SELECT u.n,UNHEX(CONCAT('00000000000170008000',LPAD(HEX(p.n),12,'0')))
			FROM lab_numbers p JOIN lab_numbers u ON u.n<=10 WHERE p.n>? AND p.n<=?`, last, n)
		exec(`INSERT INTO post_favorites(user_id,post_id) SELECT 1,UNHEX(CONCAT('00000000000170008000',LPAD(HEX(n),12,'0'))) FROM lab_numbers WHERE n>? AND n<=?`, last, n)
		last = n
		measure(fmt.Sprintf("hot=%d", n), func() error { return refreshHot(ctx, env.db, env.rdb, now) })
	}
	exec("ANALYZE TABLE posts")
	measure("author public posts", func() error {
		positions, more, err := env.svc.posts.ListAuthorPublicPositions(ctx, 10001, post.FeedPosition{}, PageSize)
		if err == nil && (!more || len(positions) != PageSize) {
			t.Fatal("short author page")
		}
		return err
	})
}

// TestLabCountScan 统计存储引擎按索引向前读的次数。聚合后的结果行数不能代表底层扫描量。
func TestLabCountScan(t *testing.T) {
	if os.Getenv("FOLIO_LAB") != "1" {
		t.Skip("仅限 scripts/lab.sh")
	}
	env := integrationEnv(t)
	ctx := t.Context()
	admin, err := sqlx.Open("mysql", "root:root@tcp(127.0.0.1:3306)/")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := admin.Close(); err != nil {
			t.Error(err)
		}
	}()
	scan := func() int64 {
		var n int64
		if err := admin.GetContext(ctx, &n, `SELECT VARIABLE_VALUE FROM performance_schema.status_by_user WHERE USER='folio' AND VARIABLE_NAME='Handler_read_next'`); err != nil {
			t.Fatal(err)
		}
		return n
	}
	ids := make([]idgen.ID, 20)
	for i := range ids {
		id, err := idgen.Parse(fmt.Sprintf("00000000-0000-7000-8000-%012x", i+1))
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
	}
	for _, n := range []int{100000, 1000, 10} {
		if _, err := env.db.ExecContext(ctx, "DELETE FROM post_likes WHERE post_id=? AND user_id>?", ids[0], n); err != nil {
			t.Fatal(err)
		}
		before := scan()
		for range 10 {
			counts, err := post.ReadCounts(ctx, env.db, ids)
			if err != nil || int(counts[ids[0]].Likes) != n {
				t.Fatal("count mismatch", err)
			}
		}
		t.Logf("likes=%d handler_read_next=%.1f", n, float64(scan()-before)/10)
	}
}

// TestLabPlans 对比作者公开笔记查询和只使用个人列表索引的执行计划。
func TestLabPlans(t *testing.T) {
	if os.Getenv("FOLIO_LAB") != "1" {
		t.Skip("仅限 scripts/lab.sh")
	}
	env := integrationEnv(t)
	ctx := t.Context()
	if _, err := env.db.ExecContext(ctx, "ANALYZE TABLE posts"); err != nil {
		t.Fatal(err)
	}
	for _, index := range []string{"", "FORCE INDEX(idx_author)"} {
		query := `SELECT id,published_at FROM posts ` + index + ` WHERE deleted_at IS NULL AND visibility='public'
			AND author_id=? ORDER BY published_at DESC,id DESC LIMIT 21`
		var plan string
		if err := env.db.GetContext(ctx, &plan, "EXPLAIN ANALYZE "+query, 10001); err != nil {
			t.Fatal(err)
		}
		var times []time.Duration
		for j := range 24 {
			var pos []post.FeedPosition
			start := time.Now()
			if err := env.db.SelectContext(ctx, &pos, query, 10001); err != nil || len(pos) != 21 {
				t.Fatalf("positions %d: %v", len(pos), err)
			}
			if j >= 3 {
				times = append(times, time.Since(start))
			}
		}
		slices.Sort(times)
		t.Logf("index=%s p50=%s p95=%s\n%s", index, times[10], times[19], plan)
	}
}
