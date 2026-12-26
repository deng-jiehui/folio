// 本地归档导入工具。一个问题及其回答对应小年书的一篇笔记。
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"folio/internal/idgen"
	"folio/internal/passage"
	"folio/internal/post"
	"folio/internal/postpack"
)

var sites = map[string]string{
	"stackoverflow.com":                     "Stack Overflow",
	"devops.stackexchange.com":              "DevOps",
	"unix.stackexchange.com":                "Unix & Linux",
	"dba.stackexchange.com":                 "DBA",
	"serverfault.com":                       "Server Fault",
	"askubuntu.com":                         "Ask Ubuntu",
	"codereview.stackexchange.com":          "Code Review",
	"datascience.stackexchange.com":         "Data Science",
	"softwareengineering.stackexchange.com": "Software Engineering",
	"superuser.com":                         "Super User",
}

type thread struct {
	Site, Title string
	Created     time.Time
	Tags        []string
	Parts       []part
}
type part struct {
	ID, UID       int64
	Name, Licence string
	Accepted      bool
	Blocks        []block
}
type block struct {
	Text string
	Code bool
}
type article struct {
	Post           post.Post
	Body, Site     string
	SourceID       int64
	Bytes, Answers int
	Digest         [32]byte
}

var tagChars = regexp.MustCompile(`^[a-zA-Z0-9.+#_-]{1,20}$`)
var tagNames = map[string]string{
	"go": "Go", "golang": "Go", "git": "Git", "linux": "Linux", "python": "Python", "mysql": "MySQL",
	"postgresql": "PostgreSQL", "javascript": "JavaScript", "java": "Java", "sql": "SQL", "docker": "Docker",
	"kubernetes": "Kubernetes", "ubuntu": "Ubuntu", "redis": "Redis", "elasticsearch": "Elasticsearch",
	"nginx": "Nginx", "rust": "Rust", "c#": "C#", "c++": "C++", "css": "CSS", "html": "HTML", "bash": "Bash",
}

func tagsFor(tags []string) post.Tags {
	var out post.Tags
	add := func(name string) {
		if len(out) < 5 && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, raw := range tags {
		if !tagChars.MatchString(raw) {
			continue
		}
		name := tagNames[raw]
		if name == "" {
			name = raw
		}
		add(name)
		switch raw {
		case "database", "oracle", "mysql", "postgresql", "sql", "sql-server", "mongodb", "sqlite", "redis":
			add("数据库")
		case "docker", "kubernetes", "docker-compose", "containers":
			add("容器")
		case "bash", "shell", "command-line", "zsh":
			add("命令行")
		}
	}
	if len(out) == 0 {
		add("技术问答")
	}
	return out
}

// 时间戳保留原帖时间；随机位由站点和原始 ID 派生，断点续写后链接不变。
func stableID(site string, id int64, created time.Time) idgen.ID {
	sum := sha256.Sum256([]byte(fmt.Sprintf("stack-v1/%s/%d", site, id)))
	var out idgen.ID
	binary.BigEndian.PutUint64(out[:8], uint64(created.UnixMilli())<<16)
	copy(out[6:], sum[:10])
	out[6] = (out[6] & 0x0f) | 0x70
	out[8] = (out[8] & 0x3f) | 0x80
	return out
}

var escapeText = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`, "<", "&lt;", ">", "&gt;", "`", "\\`")
var ticks = regexp.MustCompile("`{3,}")

func renderBlock(b block) string {
	if !b.Code {
		return escapeText.Replace(b.Text)
	}
	n := 3
	for _, match := range ticks.FindAllStringIndex(b.Text, -1) {
		n = max(n, match[1]-match[0]+1)
	}
	fence := strings.Repeat("`", n)
	return fence + "\n" + b.Text + "\n" + fence
}

func credit(site string, p part, i int) (string, error) {
	version := strings.TrimPrefix(p.Licence, "CC BY-SA ")
	if p.ID < 1 || p.Licence != "CC BY-SA "+version || (version != "2.5" && version != "3.0" && version != "4.0") {
		return "", fmt.Errorf("原帖标识或许可无效")
	}
	kind, link := "原问题", "q"
	if i > 0 {
		kind, link = "原回答", "a"
	}
	author := escapeText.Replace(strings.Join(strings.Fields(p.Name), " "))
	author = strings.NewReplacer("(", "\\(", ")", "\\)").Replace(author)
	if author == "" || strings.HasPrefix(author, "username_") {
		author = "原作者"
		if p.UID > 0 {
			author = fmt.Sprintf("用户 %d", p.UID)
		}
	}
	if p.UID > 0 {
		author = fmt.Sprintf("[%s](https://%s/users/%d)", author, site, p.UID)
	}
	return fmt.Sprintf("[%s](https://%s/%s/%d) · %s · [%s](https://creativecommons.org/licenses/by-sa/%s/)", kind, site, link, p.ID, author, p.Licence, version), nil
}

func materialize(t thread, author uint64) (article, error) {
	if sites[t.Site] == "" || author == 0 || len(t.Parts) == 0 || strings.TrimSpace(t.Title) == "" || utf8.RuneCountInString(t.Title) > 128 || t.Created.Year() < 2008 || t.Created.Year() > 2025 {
		return article{}, fmt.Errorf("来源、日期或标题无效")
	}
	created := t.Created.UTC().Truncate(time.Millisecond)
	row := article{Site: t.Site, SourceID: t.Parts[0].ID, Answers: len(t.Parts) - 1}
	row.Post = post.Post{
		ID: stableID(t.Site, row.SourceID, created), AuthorID: author,
		Status: "published", Visibility: "public", Title: t.Title, Tags: tagsFor(t.Tags),
		Revision: 1, EditVersion: 1, CreatedAt: created, PublishedAt: &created,
	}
	var body, summary strings.Builder
	h := sha256.New()
	for i, p := range t.Parts {
		meta, err := credit(t.Site, p, i)
		if err != nil || len(p.Blocks) == 0 {
			return article{}, fmt.Errorf("原帖 %d 信息不全", p.ID)
		}
		if i > 0 {
			label := fmt.Sprintf("回答 %d", i)
			if p.Accepted {
				label += " · 已采纳"
			}
			fmt.Fprintf(&body, "\n\n## %s\n\n", label)
		}
		for j, b := range p.Blocks {
			if strings.TrimSpace(b.Text) == "" {
				return article{}, fmt.Errorf("空文本块")
			}
			// 计量只包含清洗后的可见文字及代码，不含标题、署名、分隔、代码围栏。
			row.Bytes += len(b.Text)
			h.Write([]byte(b.Text))
			if i == 0 && summary.Len() < 700 {
				summary.WriteString(b.Text)
				summary.WriteByte(' ')
			}
			if j > 0 {
				body.WriteString("\n\n")
			}
			body.WriteString(renderBlock(b))
		}
		body.WriteString("\n\n" + meta)
		if body.Len() > postpack.MaxBodySize {
			return article{}, fmt.Errorf("正文超过大小限制")
		}
	}
	body.WriteString("\n\n---\n\n节选自 " + sites[t.Site] + " 公开归档，已转换格式并做脱敏处理。各段按所标许可共享。")
	row.Post.Description = passage.Short(strings.Join(strings.Fields(summary.String()), " "), 180)
	row.Body = body.String()
	row.Post.ContentSize = int64(len(row.Body))
	if len(row.Body) > postpack.MaxBodySize || row.Bytes == 0 {
		return article{}, fmt.Errorf("正文大小无效")
	}
	copy(row.Digest[:], h.Sum(nil))
	return row, nil
}
