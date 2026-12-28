package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"folio/internal/passage"
)

func localBlogRecord(seq int) importedBlog {
	data := fmt.Sprintf("在 Go 服务中设置明确的请求期限可以避免一直占用连接。编号 %d。", seq)
	code := "fmt.Println(\"完成\")"
	return importedBlog{
		Title: "Go 服务的超时处理", Author: "测试作者", URL: fmt.Sprintf("https://www.cnblogs.com/test/p/%d", seq),
		Published: time.Date(2026, 12, 24, 7, 30, 0, 0, time.UTC), Source: "cn", Tags: []string{"go", "api"},
		Blocks: []block{{Text: data}, {Text: code, Code: true}}, Bytes: len(data) + len(code),
	}
}

func TestBlogArticleIsNotAnAnswerOrPublicLicense(t *testing.T) {
	blog := localBlogRecord(101)
	r, err := materializeBlog(blog, 8)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Body, blog.URL) || !strings.Contains(r.Body, blog.Author) || strings.Contains(r.Body, "原回答") || strings.Contains(r.Body, "CC BY-SA") || r.Answers != 0 {
		t.Fatal("来源或者类型错误")
	}
	if r.Bytes != blog.Bytes || r.Post.ContentSize <= int64(blog.Bytes) || r.Post.Tags[0] != "技术博客" || r.Post.Tags[1] != "Go" {
		t.Fatal("计量应排除署名和标记，并保留技术栈")
	}
	again, _ := materializeBlog(blog, 8)
	if r.Post.ID != again.Post.ID || r.SourceID != again.SourceID {
		t.Fatal("重放改变标识")
	}
	for _, bad := range []string{
		"https://www.cnblogs.com/test/p/101?key=abc",
		"https://dev.to/test/entry",
		"https://www.cnblogs.com@bad.site/test/p/101",
		"http://www.cnblogs.com/test/p/101",
		"https://www.cnblogs.com/test/p/101)[x](https://example.org)",
	} {
		b := blog
		b.URL = bad
		if _, e := materializeBlog(b, 8); e == nil {
			t.Error("错误来源未拒绝", bad)
		}
	}
	blog.Bytes++
	if _, e := materializeBlog(blog, 8); e == nil {
		t.Error("字节差异未被发现")
	}
}

func TestBlogInputRecheckedBeforeFirstWrite(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "posts.jsonl")
	blog := localBlogRecord(200)
	data, _ := json.Marshal(blog)
	data = append(data, '\n')
	meta := blogManifest{Posts: 1, TextBytes: int64(blog.Bytes), Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data)), Target: 1}
	write := func(src []byte) {
		t.Helper()
		if err := os.WriteFile(file, src, 0600); err != nil {
			t.Fatal(err)
		}
		m, _ := json.Marshal(meta)
		if err := os.WriteFile(file+".meta.json", m, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(data)
	n := 0
	emit := func(b *batch) error {
		if b.Number != basePacks+1 || len(b.Rows) != 1 || b.Rows[0].Post.ContentKey == "" {
			t.Error("原有批次被覆盖或正文引用缺失")
		}
		n++
		return nil
	}
	if _, e := streamBlogs(file, map[string]uint64{"cn": 8}, emit); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	data[1] = '!'
	write(data)
	if _, e := streamBlogs(file, map[string]uint64{"cn": 8}, emit); e == nil || n != 1 {
		t.Fatal("损坏的文件在核验前触发了写入")
	}
}

func TestBlogProjectIsIsolated(t *testing.T) {
	for _, project := range []string{"xnsscale01", "xnsdemo", "xnsscale0101"} {
		if validateBlogProject(project) == nil {
			t.Error("不能改写原问答实验卷", project)
		}
	}
	if err := validateBlogProject("xnsscaleblog"); err != nil {
		t.Fatal(err)
	}
}

func TestBlogPermanentPermalink(t *testing.T) {
	item := localBlogRecord(999)
	item.Source = "osc"
	item.URL = "https://my.oschina.net/u/786218/blog/123456"
	if doc, err := materializeBlog(item, 42); err != nil || !strings.Contains(doc.Body, item.URL) {
		t.Fatal("公开技术博客的永久链接没有保留", err)
	}
	item.URL += ".html.md"
	if _, err := materializeBlog(item, 42); err == nil {
		t.Fatal("错误使用采集地址作为规范地址")
	}
}

func TestLiteralTildeCannotHideAttribution(t *testing.T) {
	for _, line := range []string{"~~~", "~~~~ 输出", "~~~text\n精简示例", "  ~~~文字"} {
		item := localBlogRecord(888)
		item.Blocks = append(item.Blocks, block{Text: line})
		item.Bytes += len(line)
		doc, err := materializeBlog(item, 8)
		if err != nil {
			t.Fatal(err)
		}
		blocks := passage.Split(doc.Body)
		if len(blocks) != len(item.Blocks)+3 || blocks[1].Kind != "code" || blocks[2].Kind == "code" ||
			!strings.HasPrefix(blocks[len(blocks)-2].Text, "[博客原文]") || doc.Bytes != item.Bytes {
			t.Fatal("字面波浪线不能改变正文类型、来源边界或计量", line)
		}
	}
}
