package main

import (
	"encoding/json"
	"testing"
)

func TestRejectWrongTarget(t *testing.T) {
	for _, s := range []string{"xnsfinal", "xnsdemo", "xnsscale/../../data", "xnsscale", "xnsscale_1"} {
		if validProject.MatchString(s) {
			t.Fatal("可写入非实验项目")
		}
	}
	if !validProject.MatchString("xnsscale01") {
		t.Fatal("合法项目未被接受")
	}
}

func TestDedupAndLimit(t *testing.T) {
	r := sampleThread()
	s := newSelection(map[string]uint64{r.Site: 2}, 300, 0)
	add := func(row thread) bool {
		data, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		accepted, err := s.add(data)
		if err != nil {
			t.Fatal(err)
		}
		return accepted
	}
	if !add(r) || add(r) {
		t.Fatal("重复来源未移除")
	}
	r.Parts[0].ID += 1
	if add(r) {
		t.Fatal("重复正文未移除")
	}
	r.Parts[0].ID += 1
	r.Parts[0].Blocks[0].Text += "different"
	if !add(r) || s.Stats.DuplicateID != 1 || s.Stats.DuplicateText != 1 || s.Stats.Posts != 2 {
		t.Fatalf("去重统计异常 %+v", s.Stats)
	}
	b, err := s.batch()
	if err != nil || len(b.Rows) != 2 || int64(b.TextBytes) != s.Stats.TextBytes || b.Rows[0].Post.ContentKey == b.Rows[1].Post.ContentKey {
		t.Fatalf("分包异常 %v", err)
	}
	if s.done() {
		t.Fatal("错误结束")
	}
	s.target = s.Stats.TextBytes
	if !s.done() {
		t.Fatal("未按正文字节数停止")
	}
}

func TestBulkItemFailure(t *testing.T) {
	for _, bad := range []string{
		`{"errors":false,"items":[]}`,
		`{"errors":true,"items":[{"index":{"status":400}}]}`,
		`{"errors":false,"items":[{"index":{"status":429}}]}`,
		`{"errors":false,"items":[{"index":{"status":200,"_id":"wrong"}}]}`,
	} {
		if checkBulk([]byte(bad), []string{"first"}) == nil {
			t.Fatal("未识别单项错误", bad)
		}
	}
	if checkBulk([]byte(`{"errors":false,"items":[{"index":{"status":201,"_id":"first"}}]}`), []string{"first"}) != nil {
		t.Fatal("正常写入被拒绝")
	}
}
