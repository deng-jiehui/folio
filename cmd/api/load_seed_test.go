//go:build lab

package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/minio/minio-go/v7"
	"golang.org/x/sync/errgroup"

	"folio/internal/config"
	"folio/internal/idgen"
	"folio/internal/infra"
	"folio/internal/messaging"
	"folio/internal/search"
)

var topics = []string{"索引", "事务", "缓存", "队列", "分片", "排序", "并发", "网络", "锁", "日志"}

func TestLoadLab(t *testing.T) {
	args := strings.Fields(os.Getenv("LOAD_CASE"))
	if os.Getenv("FOLIO_LAB") != "1" || len(args) == 0 {
		t.Skip("仅限 scripts/load-lab.sh")
	}
	cfg, err := config.Load("configs/folio.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d, err := infra.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	switch args[0] {
	case "seed":
		seedCommunity(t, d, cfg)
	case "detail", "read", "mixed", "burst":
		runLoad(t, d, cfg, args)
	case "queue", "send", "one", "two", "verify", "edit":
		recoveryLab(t, d, cfg, args[0])
	default:
		t.Fatal("未知场景")
	}
}

func seedCommunity(t *testing.T, d *infra.Deps, cfg *config.Config) {
	ctx := t.Context()
	exec := func(q string) {
		t.Helper()
		if _, err := d.MySQL.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var total int
	if err := d.MySQL.GetContext(ctx, &total, "SELECT (SELECT COUNT(*) FROM posts)+(SELECT COUNT(*) FROM users)"); err != nil || total != 0 {
		t.Fatalf("需要空实验库: %d %v", total, err)
	}
	s, err := newServices(cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	ix := search.NewIndexer(d.ES, s.post)
	if err := ix.PrepareIndex(ctx); err != nil {
		t.Fatal(err)
	}
	exec("CREATE TABLE lab_posts(n INT PRIMARY KEY,id BINARY(16) UNIQUE)")
	exec("INSERT INTO users(id,email,password_hash,nickname) WITH RECURSIVE nums AS (SELECT 1 n UNION ALL SELECT n+1 FROM nums WHERE n<100) SELECT n,CONCAT(n,'@example.com'),'x',CONCAT('用户',n) FROM (SELECT (a.n-1)*100+b.n n FROM nums a CROSS JOIN nums b) u")
	var g errgroup.Group
	for thread := range 12 {
		g.Go(func() error {
			for n := thread; n < 50000; n += 12 {
				if err := seedNote(ctx, d, ix, n); err != nil {
					return fmt.Errorf("笔记 %d: %w", n, err)
				}
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	// 每篇笔记的互动者从不同位置开始，步长与用户数互质，避免重复关系。
	exec(`INSERT INTO post_likes(user_id,post_id) SELECT 1+MOD(p.n*97+u.id*13,10000),p.id FROM lab_posts p JOIN users u ON u.id<=CASE WHEN p.n<500 THEN 600 WHEN p.n<10000 THEN 20 WHEN p.n<20000 THEN 1 ELSE 0 END WHERE p.n<20000 AND u.id<=600`)
	exec(`INSERT INTO post_favorites(user_id,post_id) SELECT 1+MOD(p.n*97+u.id*13,10000),p.id FROM lab_posts p JOIN users u ON u.id<=CASE WHEN p.n<500 THEN 100 WHEN p.n<10000 THEN 5 ELSE 1 END WHERE p.n<12500 AND u.id<=100`)
	exec(`INSERT INTO follows(user_id,followee_id) SELECT a.id,1+MOD(a.id-1+b.id,10000) FROM users a JOIN users b ON b.id<=10`)
}

func sampleNote(n int) (title, summary, body string) {
	topic := topics[n%len(topics)]
	title = fmt.Sprintf("%s原理与实践 %05d", topic, n)
	summary = "整理" + topic + "的常用方法、适用条件与性能分析。"
	body = "# " + title + "\n" + strings.Repeat("\n## "+topic+"与性能\n"+summary+"记录测试环境、输入规模、结果与局限。\n", 10+(n*17)%72)
	return title, summary, body
}

func seedNote(ctx context.Context, d *infra.Deps, ix *search.Indexer, n int) error {
	id, err := idgen.New()
	if err != nil {
		return err
	}
	topic := topics[n%len(topics)]
	title, summary, body := sampleNote(n)
	key := "posts/" + id.String() + "/lab.md"
	if _, err = d.MinIO.PutObject(ctx, "folio", key, strings.NewReader(body), int64(len(body)), minio.PutObjectOptions{ContentType: "text/markdown"}); err != nil {
		return err
	}
	author := 1 + (n*71)%3000
	if n%3 == 0 {
		author = 1 + (n/3)%100
	}
	age := n * 631 % 31536000
	if n < 500 {
		age = n * 1151
	}
	if _, err = d.MySQL.ExecContext(ctx, `INSERT INTO posts(id,author_id,title,description,tags,content_key,content_size,created_at,published_at)
 VALUES (?,?,?,?,JSON_ARRAY(?,?),?,?,UTC_TIMESTAMP()-INTERVAL ? SECOND,UTC_TIMESTAMP()-INTERVAL ? SECOND)`, id, author, title, summary, topic, fmt.Sprintf("%s专题%d", topic, n/10%10), key, len(body), age, age); err != nil {
		return err
	}
	if _, err = d.MySQL.ExecContext(ctx, "INSERT INTO lab_posts VALUES(?,?)", n, id); err != nil {
		return err
	}
	return ix.Handle(ctx, messaging.Message{Type: messaging.PostPublished, AggregateID: id})
}
