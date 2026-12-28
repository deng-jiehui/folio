package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"folio/internal/passage"
	"folio/internal/post"
	"folio/internal/postpack"
)

// 以已核验的问答包为前缀。扩展仅使用新的本机实验卷，避免修改原来的基准。
const (
	basePacks      = 8346
	basePosts      = 2086416
	baseNetBytes   = 5368709825
	baseAnswers    = 2406494
	blogBatchBytes = 3 << 20
)

type importedBlog struct {
	Source, URL, Author, Title string
	Published                  time.Time
	Tags                       []string
	Blocks                     []block
	Bytes                      int
}
type blogManifest struct {
	Posts     int    `json:"posts"`
	TextBytes int64  `json:"text_bytes"`
	Size      int64  `json:"size"`
	Target    int64  `json:"target"`
	SHA256    string `json:"sha256"`
}

var blogURLs = map[string]*regexp.Regexp{
	"osc": regexp.MustCompile(`^https://my\.oschina\.net/(?:u/[0-9]{1,12}|[a-zA-Z][a-zA-Z0-9_-]{0,48})/blog/[0-9]{4,12}$`),
	"cn":  regexp.MustCompile(`^https://www\.cnblogs\.com/[a-zA-Z0-9_-]{1,72}/p/[\pL\pN_-]{1,92}(?:\.html)?$`),
	"dev": regexp.MustCompile(`^https://dev\.to/[a-zA-Z0-9_-]{1,50}/[a-zA-Z0-9_-]{3,220}$`),
}
var blogHosts = map[string]string{"cn": "www.cnblogs.com", "dev": "dev.to", "osc": "my.oschina.net"}

func validateBlogProject(project string) error {
	if !validProject.MatchString(project) || !strings.HasPrefix(project, "xnsscaleblog") {
		return fmt.Errorf("博客仅可导入独立的 xnsscaleblog 实验卷")
	}
	return nil
}

func materializeBlog(entry importedBlog, user uint64) (article, error) {
	link := blogURLs[entry.Source]
	title := strings.TrimSpace(entry.Title)
	author := strings.Join(strings.Fields(entry.Author), " ")
	if link == nil || !link.MatchString(entry.URL) || user == 0 || title == "" || author == "" ||
		utf8.RuneCountInString(title) > 128 || utf8.RuneCountInString(author) > 80 ||
		entry.Published.Year() < 2026 || entry.Published.After(time.Now().UTC().Add(time.Minute)) {
		return article{}, fmt.Errorf("文章来源、时间、标题或作者不符合采集约定")
	}
	created := entry.Published.UTC().Truncate(time.Millisecond)
	sum := sha256.Sum256([]byte(entry.URL))
	id := int64(binary.BigEndian.Uint64(sum[:8]) >> 1)
	host := blogHosts[entry.Source]
	tags := post.Tags{"技术博客"}
	if len(entry.Tags) > 0 {
		more := tagsFor(entry.Tags)
		if more[0] != "技术问答" {
			tags = append(tags, more[:min(4, len(more))]...)
		}
	}
	row := article{Site: host, SourceID: id}
	row.Post = post.Post{
		ID: stableID("blog/"+host, id, created), AuthorID: user,
		Status: "published", Visibility: "public", Title: title, Tags: tags,
		Revision: 1, EditVersion: 1, CreatedAt: created, PublishedAt: &created,
	}
	var text, summary strings.Builder
	hash := sha256.New()
	for i, b := range entry.Blocks {
		if strings.TrimSpace(b.Text) == "" || !utf8.ValidString(b.Text) || len(b.Text) > 28000 {
			return article{}, fmt.Errorf("空文本或过长段落")
		}
		if i > 0 {
			text.WriteString("\n\n")
		}
		rendered := renderBlock(b)
		if !b.Code {
			// 普通段中的波浪线是正文，不能打开围栏吞掉后面的段落或文末署名。
			rendered = strings.ReplaceAll(rendered, "~~~", "\\~\\~\\~")
		}
		text.WriteString(rendered)
		row.Bytes += len(b.Text)
		hash.Write([]byte(b.Text))
		if !b.Code && summary.Len() < 720 {
			summary.WriteString(b.Text)
			summary.WriteByte(' ')
		}
	}
	if row.Bytes != entry.Bytes || row.Bytes == 0 {
		return article{}, fmt.Errorf("正文净字节与清单不一致")
	}
	if summary.Len() == 0 {
		summary.WriteString(title)
	}
	// 保留原作者、来源和日期，明确这不是问答社区的 CC 归档。
	fmt.Fprintf(&text, "\n\n---\n\n[博客原文](%s) · %s · %s · %s\n\n仅供本机检索研究，正文已提取和脱敏，著作权与许可信息以原站为准。",
		entry.URL, escapeText.Replace(author), host, created.Format("2006-01-02"))
	row.Body = text.String()
	blocks := passage.Split(row.Body)
	n := len(blocks)
	if n < 4 || blocks[n-3].Text != "---" || !strings.HasPrefix(blocks[n-2].Text, "[博客原文]("+entry.URL+")") ||
		!strings.HasPrefix(blocks[n-1].Text, "仅供本机检索研究，") {
		return article{}, fmt.Errorf("博客正文与署名边界不符")
	}
	row.Post.Description = passage.Short(strings.Join(strings.Fields(summary.String()), " "), 180)
	row.Post.ContentSize = int64(len(row.Body))
	if len(row.Body) > postpack.MaxBodySize {
		return article{}, fmt.Errorf("博客超过正文限制")
	}
	copy(row.Digest[:], hash.Sum(nil))
	return row, nil
}

func parseBlogFile(path string, authors map[string]uint64, visit func(article) error) (blogManifest, error) {
	var meta blogManifest
	data, err := os.ReadFile(path + ".meta.json")
	if err != nil {
		return meta, err
	}
	if err = json.Unmarshal(data, &meta); err != nil {
		return meta, err
	}
	in, err := os.Open(path)
	if err != nil {
		return meta, err
	}
	defer func() { _ = in.Close() }()
	h := sha256.New()
	size, err := io.Copy(h, in)
	if err != nil || size != meta.Size || fmt.Sprintf("%x", h.Sum(nil)) != meta.SHA256 ||
		meta.Target <= 0 || meta.Posts < 1 || meta.TextBytes < meta.Target {
		return meta, fmt.Errorf("博客清单与输入文件不一致")
	}
	if _, err = in.Seek(0, io.SeekStart); err != nil {
		return meta, err
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 128<<10), 4<<20)
	var previous time.Time
	var total int64
	var number int
	for scanner.Scan() {
		number++
		var item importedBlog
		if err = json.Unmarshal(scanner.Bytes(), &item); err != nil {
			return meta, fmt.Errorf("第 %d 行解析失败: %w", number, err)
		}
		if !previous.IsZero() && item.Published.After(previous) {
			return meta, fmt.Errorf("发布日期乱序，行 %d", number)
		}
		previous = item.Published
		row, e := materializeBlog(item, authors[item.Source])
		if e != nil {
			return meta, fmt.Errorf("博客第 %d 行: %w", number, e)
		}
		if total >= meta.Target {
			return meta, fmt.Errorf("达到目标后仍有多余输入")
		}
		total += int64(row.Bytes)
		if e = visit(row); e != nil {
			return meta, e
		}
	}
	if err = scanner.Err(); err != nil {
		return meta, err
	}
	if number != meta.Posts || total != meta.TextBytes {
		return meta, fmt.Errorf("净字节或条数不符")
	}
	return meta, nil
}

func streamBlogs(path string, authors map[string]uint64, send func(*batch) error) (stats, error) {
	s := newSelection(authors, 0, 0)
	s.Stats.Batches = basePacks
	flush := func() error {
		if len(s.pending) == 0 {
			return nil
		}
		b, err := s.batch()
		if err != nil {
			return err
		}
		return send(b)
	}
	_, err := parseBlogFile(path, authors, func(r article) error {
		sid := sourceID{author: r.Post.AuthorID, id: r.SourceID}
		if _, exists := s.seenID[sid]; exists {
			return fmt.Errorf("冻结后发现重复源")
		}
		if _, exists := s.seenText[r.Digest]; exists {
			return fmt.Errorf("冻结后发现重复正文")
		}
		s.seenID[sid] = struct{}{}
		s.seenText[r.Digest] = struct{}{}
		if s.size+len(r.Body) > blogBatchBytes || len(s.pending) == batchSize {
			if e := flush(); e != nil {
				return e
			}
		}
		s.pending = append(s.pending, r)
		s.size += len(r.Body)
		s.Stats.Posts++
		s.Stats.TextBytes += int64(r.Bytes)
		s.Stats.StoredBytes += int64(len(r.Body))
		s.Stats.BySite[r.Site]++
		return nil
	})
	if err == nil {
		err = flush()
	}
	s.Stats.Batches -= basePacks
	return s.Stats, err
}

func (w *writer) appendBlogs(ctx context.Context, path string) error {
	db := w.deps.MySQL
	start := time.Now()
	var packs, posts, answers int
	var size, stored int64
	err := db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(posts),0),COALESCE(SUM(text_bytes),0),
        COALESCE(SUM(stored_bytes),0), COALESCE(SUM(answers),0) FROM scale_batches WHERE seq BETWEEN 1 AND ? AND indexed=1`, basePacks).
		Scan(&packs, &posts, &size, &stored, &answers)
	if err != nil {
		return err
	}
	if packs != basePacks || posts != basePosts || size != baseNetBytes || answers != baseAnswers {
		return fmt.Errorf("问答基准不完整，不能追加")
	}
	authors := make(map[string]uint64)
	for _, site := range []string{"cn", "dev", "osc"} {
		email := "archive-blog-" + site + "@example.invalid"
		_, err = db.ExecContext(ctx, `INSERT INTO users(email,password_hash,nickname,bio)
            SELECT ?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM users WHERE email=?)`,
			email, lockedAccount, blogHosts[site]+" · 技术博客", "本机搜索实验归档，原作者和来源见正文。", email)
		if err != nil {
			return err
		}
		var author uint64
		if err = db.QueryRowContext(ctx, "SELECT id FROM users WHERE email=? AND password_hash=?", email, lockedAccount).Scan(&author); err != nil {
			return err
		}
		authors[site] = author
	}
	// 第一遍完整解析并确认清单。第二遍才提交，任何中断都沿用上一批指纹继续。
	preview, err := streamBlogs(path, authors, func(*batch) error { return nil })
	if err != nil {
		return err
	}
	if preview.TextBytes < 1<<30 {
		return fmt.Errorf("追加量不足 1 GiB")
	}
	stats, err := streamBlogs(path, authors, func(b *batch) error {
		if e := w.retry(ctx, b); e != nil {
			return e
		}
		if (b.Number-basePacks)%25 == 0 {
			log.Printf("博客已写入 %d 包", b.Number-basePacks)
		}
		return nil
	})
	if err != nil {
		return err
	}
	full, err := w.verify(ctx)
	if err != nil {
		return err
	}
	if full.Posts != basePosts+stats.Posts || full.Answers != baseAnswers || full.TextBytes != baseNetBytes+stats.TextBytes ||
		full.StoredBytes != stored+stats.StoredBytes || full.Batches != basePacks+stats.Batches || preview.TextBytes != stats.TextBytes {
		return fmt.Errorf("追加后全库与原始清单不吻合")
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"blogs": stats, "verified": full, "seconds": time.Since(start).Seconds()})
}
