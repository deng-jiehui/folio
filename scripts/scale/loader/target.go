package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"folio/internal/config"
	"folio/internal/infra"
)

var validProject = regexp.MustCompile(`^xnsscale[a-z0-9-]{1,18}$`)

// 固定读取本项目生成的配置，同时要求 Compose 项目标签、服务标签及映射端口都一致。
func openTarget(ctx context.Context, project string) (*writer, error) {
	if !validProject.MatchString(project) {
		return nil, fmt.Errorf("只能写入 xnsscale 专用实验项目")
	}
	cfg, err := config.Load(filepath.Join("tmp", project, "local.yaml"))
	if err != nil {
		return nil, err
	}
	dsn, err := mysql.ParseDSN(cfg.MySQL.DSN)
	addresses := cfg.Elasticsearch.Addresses
	if err != nil || dsn.DBName != "folio" || dsn.Net != "tcp" || cfg.MinIO.Bucket != "folio" || cfg.MinIO.UseSSL || len(addresses) != 1 || !strings.HasPrefix(addresses[0], "http://127.0.0.1:") {
		return nil, fmt.Errorf("仅允许本机专用库、索引和私有桶")
	}
	for _, target := range []struct{ service, port, address string }{
		{"mysql", "3306", dsn.Addr}, {"elasticsearch", "9200", strings.TrimPrefix(addresses[0], "http://")}, {"minio", "9000", cfg.MinIO.Endpoint},
	} {
		format := fmt.Sprintf(`{{index .Config.Labels "com.docker.compose.project"}} {{index .Config.Labels "com.docker.compose.service"}} {{(index (index .NetworkSettings.Ports "%s/tcp") 0).HostIp}}:{{(index (index .NetworkSettings.Ports "%s/tcp") 0).HostPort}}`, target.port, target.port)
		name := project + "-" + target.service + "-1"
		got, err := exec.CommandContext(ctx, "docker", "inspect", "--format", format, name).Output()
		if err != nil || !strings.HasPrefix(target.address, "127.0.0.1:") || strings.TrimSpace(string(got)) != project+" "+target.service+" "+target.address {
			return nil, fmt.Errorf("无法确认 %s 归属及回环地址", name)
		}
	}
	deps, err := infra.Open(cfg)
	if err != nil {
		return nil, err
	}
	w := &writer{deps: deps, api: cfg.API.Addr, url: addresses[0], bucket: cfg.MinIO.Bucket, client: &http.Client{
		Timeout:       120 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	alias, err := w.request(ctx, "GET", "/_alias/folio_posts_read", nil)
	var targets map[string]json.RawMessage
	if err != nil || json.Unmarshal(alias, &targets) != nil || len(targets) != 1 || targets[index] == nil {
		deps.Close()
		return nil, fmt.Errorf("请先启动 worker 并确认读别名指向 %s", index)
	}
	return w, nil
}

var schema = []string{
	`CREATE TABLE IF NOT EXISTS scale_batches (
    seq INT UNSIGNED PRIMARY KEY, fingerprint BINARY(32) NOT NULL,
    object_key VARCHAR(96) NOT NULL UNIQUE, posts INT UNSIGNED NOT NULL,
    answers INT UNSIGNED NOT NULL, text_bytes BIGINT UNSIGNED NOT NULL,
    stored_bytes BIGINT UNSIGNED NOT NULL, indexed BOOLEAN NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)) ENGINE=InnoDB`,
	`CREATE TABLE IF NOT EXISTS scale_origins (
    post_id BINARY(16) PRIMARY KEY, seq INT UNSIGNED NOT NULL,
    site VARCHAR(64) CHARACTER SET ascii NOT NULL, source_id BIGINT UNSIGNED NOT NULL,
    body_sha256 BINARY(32) NOT NULL UNIQUE, text_bytes INT UNSIGNED NOT NULL,
    answers INT UNSIGNED NOT NULL, UNIQUE KEY uk_site_id (site,source_id),
    KEY idx_seq(seq)) ENGINE=InnoDB`,
}

const lockedAccount = "!readonly-archive-v1"

func (w *writer) initialize(ctx context.Context) (map[string]uint64, error) {
	db := w.deps.MySQL
	var foreign bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM posts WHERE content_key NOT LIKE 'archive/v1/%')`).Scan(&foreign); err != nil {
		return nil, err
	}
	if foreign {
		return nil, fmt.Errorf("发现非归档帖子，停止导入")
	}
	for _, ddl := range schema {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			return nil, err
		}
	}
	var count, origins int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM posts),(SELECT COUNT(*) FROM scale_origins)`).Scan(&count, &origins); err != nil {
		return nil, err
	}
	if count != origins {
		return nil, fmt.Errorf("帖子和归档来源数量不一致")
	}
	authors := map[string]uint64{}
	var names []string
	for name := range sites {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, site := range names {
		email := "archive-" + site + "@example.invalid"
		// 站点馆藏号仅标识来源，不伪造原作者账号，bcrypt 不接受该锁定值。
		_, err := db.ExecContext(ctx, `INSERT INTO users (email,password_hash,nickname,bio)
         SELECT ?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM users WHERE email=?)`,
			email, lockedAccount, sites[site]+" · 归档", "公开问答归档，原作者、链接和授权版本见每篇正文。", email)
		if err != nil {
			return nil, err
		}
		var id uint64
		if err = db.QueryRowContext(ctx, `SELECT id FROM users WHERE email=? AND password_hash=?`, email, lockedAccount).Scan(&id); err != nil {
			return nil, fmt.Errorf("归档账号冲突 %s: %w", site, err)
		}
		authors[site] = id
	}
	return authors, nil
}

type totals struct {
	Posts       int   `json:"mysql_posts"`
	Origins     int   `json:"origins"`
	Search      int   `json:"search_posts"`
	Indexed     int   `json:"indexed_posts"`
	Answers     int   `json:"answers"`
	TextBytes   int64 `json:"text_bytes"`
	StoredBytes int64 `json:"stored_bytes"`
	Batches     int   `json:"packs"`
}

func (w *writer) verify(ctx context.Context) (totals, error) {
	var t totals
	if _, err := w.request(ctx, "POST", "/"+index+"/_refresh", nil); err != nil {
		return t, err
	}
	data, err := w.request(ctx, "GET", "/folio_posts_read/_count", nil)
	if err != nil {
		return t, err
	}
	var visible struct{ Count int }
	if err := json.Unmarshal(data, &visible); err != nil {
		return t, err
	}
	t.Search = visible.Count
	err = w.deps.MySQL.QueryRowContext(ctx, `SELECT
    (SELECT COUNT(*) FROM posts), (SELECT COUNT(*) FROM scale_origins),
    COALESCE(SUM(IF(indexed,posts,0)),0),COALESCE(SUM(answers),0),
    COALESCE(SUM(text_bytes),0),COALESCE(SUM(stored_bytes),0),COUNT(*) FROM scale_batches`).Scan(
		&t.Posts, &t.Origins, &t.Indexed, &t.Answers, &t.TextBytes, &t.StoredBytes, &t.Batches)
	if err != nil {
		return t, err
	}
	if t.Posts != t.Search || t.Origins != t.Search || t.Indexed != t.Search {
		return t, fmt.Errorf("库表、索引或检查点未对齐: %+v", t)
	}
	return t, nil
}
