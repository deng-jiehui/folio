package main

import (
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"folio/internal/idgen"
	"folio/internal/postpack"
)

func sampleThread() thread {
	return thread{
		Site: "stackoverflow.com", Title: "Go test", Created: time.Date(2022, 2, 1, 7, 43, 0, 0, time.UTC),
		Tags: []string{"go", "git", "mysql", "go", "untrusted<markup>"},
		Parts: []part{
			{ID: 17, UID: 1, Name: "A [B](bad)", Licence: "CC BY-SA 4.0", Blocks: []block{{Text: "汉字 hello"}}},
			{ID: 21, UID: 22, Name: "Lin", Accepted: true, Licence: "CC BY-SA 3.0", Blocks: []block{{Text: "a\n```\nb", Code: true}}},
		},
	}
}

func TestPostUsesRealTextAndAttribution(t *testing.T) {
	input := sampleThread()
	a, err := materialize(input, 12)
	if err != nil {
		t.Fatal(err)
	}
	raw := "汉字 helloa\n```\nb"
	if a.Bytes != len(raw) || a.Digest != sha256.Sum256([]byte(raw)) || len(a.Body) <= a.Bytes || a.Answers != 1 {
		t.Fatal("字节口径或回答计数错误")
	}
	for _, m := range []string{"https://stackoverflow.com/q/17", "https://stackoverflow.com/a/21", "/users/22", "licenses/by-sa/3.0/", "licenses/by-sa/4.0/", "````\na\n```\nb\n````", "采纳"} {
		if !strings.Contains(a.Body, m) {
			t.Errorf("缺少 %s", m)
		}
	}
	if strings.Contains(a.Body, "](bad)") || strings.Join(a.Post.Tags, ",") != "Go,Git,MySQL,数据库" {
		t.Fatal("特殊字符或标签处理错误", a.Post.Tags)
	}
	if _, err := idgen.Parse(a.Post.ID.String()); err != nil {
		t.Fatal(err)
	}
	input.Title = "Another title"
	input.Parts[0].Name = "Other"
	b, err := materialize(input, 13)
	if err != nil || a.Digest != b.Digest || a.Post.ID != b.Post.ID || a.Body == b.Body {
		t.Fatal("署名或标题影响去重")
	}
	input.Site = "unix.stackexchange.com"
	b, err = materialize(input, 13)
	if err != nil || a.Post.ID == b.Post.ID {
		t.Fatal("不同来源 ID 冲突")
	}
}

func TestRejectInvalidInput(t *testing.T) {
	for _, mutate := range []func(*thread){
		func(r *thread) { r.Site = "evil.test" },
		func(r *thread) { r.Parts[0].ID = 0 },
		func(r *thread) { r.Parts[1].Licence = "unknown" },
		func(r *thread) { r.Parts = nil },
		func(r *thread) { r.Parts[0].Blocks[0].Text = strings.Repeat("x", postpack.MaxBodySize) },
	} {
		r := sampleThread()
		mutate(&r)
		if _, err := materialize(r, 12); err == nil {
			t.Fatal("未拒绝非法输入")
		}
	}
}
