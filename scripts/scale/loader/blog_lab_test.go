//go:build lab

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"folio/internal/passage"
)

// 在临时目录复查实际输入，不接触任何数据库或应用进程。
func TestFrozenBlogFile(t *testing.T) {
	input := os.Getenv("XNS_BLOG_LAB_INPUT")
	if input == "" {
		t.Skip("未提供本机博客快照")
	}
	authors := map[string]uint64{"cn": 1, "dev": 2, "osc": 3}
	bySite := map[string]int{}
	posts, code, paragraphs := 0, 0, 0
	var selected map[string]bool
	var out *os.File
	if path := os.Getenv("XNS_BLOG_LAB_SELECTION"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, &selected); err != nil {
			t.Fatal(err)
		}
		out, err = os.OpenFile(os.Getenv("XNS_BLOG_LAB_OUT"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := out.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	result, err := streamBlogs(input, authors, func(b *batch) error {
		for _, r := range b.Rows {
			posts++
			bySite[r.Site]++
			blocks := passage.Split(r.Body)
			n := len(blocks)
			if n < 4 || blocks[n-3].Text != "---" || !strings.HasPrefix(blocks[n-2].Text, "[博客原文](https://"+r.Site+"/") ||
				!strings.HasPrefix(blocks[n-1].Text, "仅供本机检索研究") || !slices.Contains(r.Post.Tags, "技术博客") || r.Post.Revision != 1 {
				return fmt.Errorf("正文截断、标记或署名错误 %s", r.Post.ID)
			}
			for _, p := range blocks[:n-3] {
				paragraphs++
				if p.Kind == "code" {
					code++
				}
			}
			if selected[r.Post.ID.String()] {
				if err := json.NewEncoder(out).Encode(map[string]any{"post_id": r.Post.ID, "title": r.Post.Title, "revision": r.Post.Revision, "labels": r.Post.Tags, "blocks": blocks}); err != nil {
					return err
				}
				delete(selected, r.Post.ID.String())
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if posts != result.Posts || len(selected) != 0 {
		t.Fatalf("缺少 %d 个指定来源", len(selected))
	}
	t.Logf("博客 %d，净字节 %d，归档包 %d，段落 %d，代码块 %d，来源 %v", posts, result.TextBytes, result.Batches, paragraphs, code, bySite)
}
