// seed-notes 把本地的 Markdown 学习笔记（连同图片）经 api 发布，作为开发与评测用的种子数据。
// 每个主题一位作者；走与客户端相同的发布流程：建草稿 → 图片直传 → 正文直传并确认 → 元数据 → 发布。
//
// 运行（先启动依赖、api 与 worker）：make seed-notes DIR=<笔记根目录>
//
// 注册需要验证码，api 不真实发送验证码，这里直接从 Redis 读取（只用于本地开发）。
// 已存在同名笔记的会跳过，重复运行不会重复发布。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"

	"folio/internal/config"
)

// topic 是一个笔记主题：笔记所在的子目录、发布时的标签、标题前缀与作者。
type topic struct {
	dir      string
	tag      string
	prefix   string // 标题里没有主题名时加上，如「持久化」→「Redis 持久化」；为空不加
	account  string
	nickname string
}

var topics = []topic{
	{dir: "redis", tag: "redis", prefix: "Redis", account: "seed-redis@example.com", nickname: "Redis 学习笔记"},
	{dir: "mysql", tag: "mysql", prefix: "MySQL", account: "seed-mysql@example.com", nickname: "MySQL 学习笔记"},
	{dir: "golang", tag: "go", prefix: "Go", account: "seed-go@example.com", nickname: "Go 学习笔记"},
	{dir: "mq", tag: "kafka", prefix: "Kafka", account: "seed-kafka@example.com", nickname: "Kafka 学习笔记"},
	// Agent 主题下是大模型、RAG、AI 编程等笔记，标题前加「Agent」反而不通顺
	{dir: "agent", tag: "agent", prefix: "", account: "seed-agent@example.com", nickname: "Agent 学习笔记"},
}

const (
	password       = "password123" // 种子账号的密码，只用于本地开发
	maxTitle       = 128           // 与发布接口的限制一致（按字符计）
	maxDescription = 120           // 摘要截取的长度，接口上限是 256
)

// imageLink 匹配正文中引用本地图片的位置，如 ](figures/05-rdb.png)。
var imageLink = regexp.MustCompile(`\]\((figures/[^)\s]+\.png)\)`)

func main() {
	configPath := flag.String("config", "configs/folio.yaml", "配置文件路径（读取 Redis 地址）")
	dir := flag.String("dir", "", "笔记根目录，其下有 redis、mysql、golang、mq、agent 等子目录")
	apiBase := flag.String("api", "http://127.0.0.1:8080/api/v1", "api 地址")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if *dir == "" {
		slog.Error("missing -dir")
		os.Exit(2)
	}
	if err := run(*configPath, *dir, *apiBase); err != nil {
		slog.Error("seed notes failed", "err", err)
		os.Exit(1)
	}
}

func run(configPath, dir, apiBase string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	rdb := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr})
	defer func() { _ = rdb.Close() }()

	ctx := context.Background()
	api := &client{base: apiBase, http: http.DefaultClient}
	total := 0
	for _, t := range topics {
		token, err := api.ensureAccount(ctx, rdb, t)
		if err != nil {
			return err
		}
		existing, err := api.myTitles(ctx, token)
		if err != nil {
			return err
		}

		files, err := filepath.Glob(filepath.Join(dir, t.dir, "[0-9][0-9]-*.md"))
		if err != nil {
			return err
		}
		sort.Strings(files)
		for _, file := range files {
			n, err := readNote(file, t)
			if err != nil {
				return err
			}
			if existing[n.title] {
				// 之前已经发布过：跳过
				slog.Info("skip existing note", "title", n.title)
				continue
			}
			id, err := api.publish(ctx, token, n, filepath.Dir(file))
			if err != nil {
				return fmt.Errorf("publish %s: %w", file, err)
			}
			slog.Info("note published", "id", id, "title", n.title)
			total++
		}
	}
	slog.Info("seed notes done", "published", total)
	return nil
}

// note 是从一个 Markdown 文件中读出的笔记。
type note struct {
	title       string
	description string
	tag         string
	body        string // 去掉了一级标题的正文，图片仍是本地路径
}

// readNote 读取一篇笔记：第一行的一级标题作为标题（必要时加主题前缀），第一段正文作为摘要。
func readNote(file string, t topic) (note, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return note{}, err
	}
	first, body, _ := strings.Cut(string(raw), "\n")
	title, ok := strings.CutPrefix(first, "# ")
	if !ok {
		return note{}, fmt.Errorf("%s: first line is not a level-1 heading", file)
	}
	if t.prefix != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(t.prefix)) {
		title = t.prefix + " " + title
	}
	return note{
		title:       truncate(title, maxTitle),
		description: truncate(firstParagraph(body), maxDescription),
		tag:         t.tag,
		body:        strings.TrimLeft(body, "\n"),
	}, nil
}

// firstParagraph 返回第一段普通文字：跳过标题、表格、代码、图片、列表与引用。
func firstParagraph(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			// 空行
			continue
		case strings.ContainsAny(line[:1], "#|`!->*"):
			// 标题、表格、代码、图片、列表、引用
			continue
		default:
			return line
		}
	}
	return ""
}

// truncate 截取前 n 个字符，截断时加省略号。
func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// client 调用 api 的 HTTP 接口。
type client struct {
	base string
	http *http.Client
}

// ensureAccount 登录主题的作者账号；账号不存在时先注册（验证码从 Redis 读取）。返回 access token。
func (c *client) ensureAccount(ctx context.Context, rdb *redis.Client, t topic) (string, error) {
	token, err := c.login(ctx, t.account)
	if err == nil {
		return token, nil
	}

	if err := c.call(ctx, http.MethodPost, "/auth/codes", "", map[string]string{"account": t.account}, nil); err != nil {
		return "", err
	}
	code, err := rdb.HGet(ctx, "auth:code:{"+t.account+"}", "code").Result()
	if err != nil {
		return "", fmt.Errorf("read verification code of %s: %w", t.account, err)
	}
	register := map[string]string{"account": t.account, "code": code, "password": password, "nickname": t.nickname}
	if err := c.call(ctx, http.MethodPost, "/auth/register", "", register, nil); err != nil {
		return "", err
	}
	return c.login(ctx, t.account)
}

func (c *client) login(ctx context.Context, account string) (string, error) {
	var resp struct {
		Tokens struct {
			AccessToken string `json:"access_token"`
		} `json:"tokens"`
	}
	err := c.call(ctx, http.MethodPost, "/auth/login", "", map[string]string{"account": account, "password": password}, &resp)
	return resp.Tokens.AccessToken, err
}

// myTitles 返回作者已有笔记的标题。
func (c *client) myTitles(ctx context.Context, token string) (map[string]bool, error) {
	titles := make(map[string]bool)
	cursor := ""
	for {
		var page struct {
			Items []struct {
				Title string `json:"title"`
			} `json:"items"`
			NextCursor string `json:"next_cursor"`
		}
		if err := c.call(ctx, http.MethodGet, "/users/me/posts?cursor="+cursor, token, nil, &page); err != nil {
			return nil, err
		}
		for _, it := range page.Items {
			titles[it.Title] = true
		}
		if page.NextCursor == "" {
			return titles, nil
		}
		cursor = page.NextCursor
	}
}

// upload 是申请上传的结果。
type upload struct {
	ObjectKey string `json:"object_key"`
	UploadURL string `json:"upload_url"`
	ImageURL  string `json:"image_url"`
}

// publish 按客户端的流程发布一篇笔记，返回笔记 ID。图片相对 noteDir 解析。
func (c *client) publish(ctx context.Context, token string, n note, noteDir string) (string, error) {
	var draft struct {
		ID          string `json:"id"`
		EditVersion uint64 `json:"edit_version"`
	}
	if err := c.call(ctx, http.MethodPost, "/posts", token, nil, &draft); err != nil {
		return "", err
	}
	postPath := "/posts/" + draft.ID

	// 图片确认后把本地路径换成稳定引用，第一张作为封面。
	body := n.body
	cover := ""
	for _, m := range imageLink.FindAllStringSubmatch(n.body, -1) {
		local := m[1]
		if !strings.Contains(body, "]("+local+")") {
			// 同一张图出现多次：前面已经换过了
			continue
		}
		data, err := os.ReadFile(filepath.Join(noteDir, local))
		if err != nil {
			return "", err
		}
		up, err := c.upload(ctx, token, postPath, "image", "image/png", data)
		if err != nil {
			return "", err
		}
		if err := c.call(ctx, http.MethodPut, postPath+"/images", token, map[string]string{"object_key": up.ObjectKey}, nil); err != nil {
			return "", err
		}
		body = strings.ReplaceAll(body, "]("+local+")", "]("+up.ImageURL+")")
		if cover == "" {
			cover = up.ImageURL
		}
	}

	// 直传后把正文对象名和其他改动一起保存。
	up, err := c.upload(ctx, token, postPath, "content", "text/markdown", []byte(body))
	if err != nil {
		return "", err
	}
	meta := map[string]any{"object_key": up.ObjectKey, "title": n.title, "description": n.description, "tags": []string{n.tag}, "edit_version": draft.EditVersion}
	if cover != "" {
		meta["cover_url"] = cover
	}
	if err := c.call(ctx, http.MethodPatch, postPath, token, meta, &draft); err != nil {
		return "", err
	}
	if err := c.call(ctx, http.MethodPost, postPath+"/publish", token, map[string]any{"visibility": "public", "edit_version": draft.EditVersion}, nil); err != nil {
		return "", err
	}
	return draft.ID, nil
}

// upload 申请预签名地址并把 data 直传到对象存储。
func (c *client) upload(ctx context.Context, token, postPath, kind, contentType string, data []byte) (upload, error) {
	var up upload
	req := map[string]string{"kind": kind, "content_type": contentType}
	path := postPath + "/uploads"
	err := c.call(ctx, http.MethodPost, path, token, req, &up)
	// 按签发接口的 Retry-After 等一秒，再申请一次地址。
	if errors.Is(err, errRateLimited) {
		select {
		case <-ctx.Done():
			return upload{}, ctx.Err()
		case <-time.After(time.Second):
		}
		err = c.call(ctx, http.MethodPost, path, token, req, &up)
	}
	if err != nil {
		return upload{}, err
	}

	put, err := http.NewRequestWithContext(ctx, http.MethodPut, up.UploadURL, bytes.NewReader(data))
	if err != nil {
		return upload{}, err
	}
	res, err := c.http.Do(put)
	if err != nil {
		return upload{}, fmt.Errorf("put object: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(res.Body)
		return upload{}, fmt.Errorf("put object: %s: %s", res.Status, raw)
	}
	return up, nil
}

var errRateLimited = errors.New("429 Too Many Requests")

// call 调用一个 JSON 接口：in 不为 nil 时作为请求体，out 不为 nil 时解码响应体。
func (c *client) call(ctx context.Context, method, path, token string, in, out any) error {
	var reqBody io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reqBody)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode == http.StatusTooManyRequests {
			return fmt.Errorf("%s %s: %w: %s", method, path, errRateLimited, raw)
		}
		return fmt.Errorf("%s %s: %s: %s", method, path, res.Status, raw)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}
