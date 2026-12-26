package search

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestCursorRoundTrip(t *testing.T) {
	const id = "019b76da-a800-7123-89ab-0123456789ab"
	got, err := decodeCursor(encodeCursor(json.RawMessage("12.3456789"), id, false, ""), false, "")
	if err != nil {
		t.Fatal(err)
	}
	if got[0].(float64) != 12.3456789 || got[1] != id {
		t.Fatalf("round trip = %v", got)
	}
}

func TestLatestCursorRoundTrip(t *testing.T) {
	const id = "019b76da-a800-7123-89ab-0123456789ab"
	const millis = 1767212345678
	const tag = "C++_并发"
	cursor := encodeCursor(json.RawMessage("1767212345678"), id, true, tag)
	got, err := decodeCursor(cursor, true, tag)
	if err != nil || got[0] != int64(millis) || got[1] != id {
		t.Fatalf("round trip = %v, %v", got, err)
	}
	if _, err := decodeCursor(cursor, false, tag); !errors.Is(err, errBadCursor) {
		t.Errorf("keyword search accepted tag cursor: %v", err)
	}
	for _, changed := range []string{"", "redis"} {
		if _, err := decodeCursor(cursor, true, changed); !errors.Is(err, errBadCursor) {
			t.Errorf("latest accepted cursor from a different tag: %v", err)
		}
	}
	if _, err := decodeCursor("1.5_"+id, true, ""); !errors.Is(err, errBadCursor) {
		t.Errorf("tag browse accepted keyword cursor: %v", err)
	}
}

func TestDecodeCursorRejectsGarbage(t *testing.T) {
	for _, c := range []string{"abc", "1.5", "x_1", "1.5_x", "NaN_019b76da-a800-7123-89ab-0123456789ab"} {
		if _, err := decodeCursor(c, false, ""); !errors.Is(err, errBadCursor) {
			t.Errorf("decodeCursor(%q) error = %v, want errBadCursor", c, err)
		}
	}
}

func TestSearchQuery(t *testing.T) {
	plain := searchQuery("位图", "")
	boolQuery := plain["query"].(map[string]any)["bool"].(map[string]any)
	if _, ok := boolQuery["filter"]; ok {
		t.Error("no tag: should not have filter")
	}

	tagged := searchQuery("位图", "redis")
	boolQuery = tagged["query"].(map[string]any)["bool"].(map[string]any)
	if _, ok := boolQuery["filter"]; !ok {
		t.Error("tag given: should have filter")
	}
}

func TestTechnicalAnchorBoost(t *testing.T) {
	cases := []struct{ query, phrase string }{
		{"终端中打出 rsync 错误码 23，是否复制成功？", "rsync 23"},
		{"为何用 gcc -Werror 检查 /tmp/a.c 会报错", "gcc -Werror /tmp/a.c"},
		{"编译器为什么返回 2", ""},
		{"Linux 6.1 怎么看内核版本号", "Linux 6.1"},
		{"只看标题关键词", ""},
	}
	for _, tc := range cases {
		q := searchQuery(tc.query, "排查")
		b := q["query"].(map[string]any)["bool"].(map[string]any)
		if b["filter"] == nil || b["must"] == nil {
			t.Fatal("原有关键词匹配和标签约束不能改变")
		}
		if tc.phrase == "" {
			if b["should"] != nil {
				t.Errorf("无技术词时不额外加权 %q", tc.query)
			}
			continue
		}
		clauses, ok := b["should"].([]any)
		if !ok || len(clauses) != 1 {
			t.Errorf("技术条件未分开加权 %q", tc.query)
			continue
		}
		anchor := clauses[0].(map[string]any)["multi_match"].(map[string]any)
		if anchor["query"] != tc.phrase || anchor["operator"] != "and" {
			t.Errorf("技术条件被拆散 %v", anchor)
		}
	}
}
