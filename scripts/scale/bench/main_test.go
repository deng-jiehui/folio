package main

import (
	"testing"
	"time"
)

func TestTimingsKeepErrorsAndEmptyResponses(t *testing.T) {
	rows := make([]sample, 100)
	for i := range rows {
		rows[i] = sample{Status: 200, Hits: 2, MS: float64(i + 1)}
	}
	rows[0].Hits = 0
	rows[98].Error = "timeout"
	r := summarize(rows, 2*time.Second)
	if r.N != 100 || r.P50 != 50 || r.P95 != 95 || r.P99 != 99 || r.QPS != 50 || r.Failures != 1 || r.Empty != 1 || r.Hits != 98 {
		t.Fatalf("统计口径错误 %+v", r)
	}
}

func TestResultValidation(t *testing.T) {
	test := query{Q: "git"}
	for _, body := range []string{`{"message":"ok"}`, `{"items":null}`, `{"items":[{"id":"a"},{"id":"a"}]}`, `{"items":[{}]}`} {
		if _, err := validate(test, []byte(body)); err == nil {
			t.Fatal("错误结果未被识别")
		}
	}
	if n, err := validate(test, []byte(`{"items":[]}`)); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if n, err := validate(query{Prefix: "go"}, []byte(`{"titles":["Go basics"]}`)); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestChineseSearchCases(t *testing.T) {
	for _, mode := range []string{"zh", "mixed"} {
		seen := map[string]bool{}
		for _, q := range queries(mode) {
			if q.Q == "" || q.Tag != "" || q.Prefix != "" || seen[q.Q] {
				t.Fatalf("测试词无效 %+v", q)
			}
			seen[q.Q] = true
		}
		if len(seen) != 16 || (mode == "mixed" && !seen["go语言有什么特点"]) {
			t.Fatalf("%s 样本有误 %d", mode, len(seen))
		}
	}
}
