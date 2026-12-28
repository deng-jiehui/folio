package trace

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
)

func TestHeaderIsPerRequestAndTracksPool(t *testing.T) {
	a, first := Begin(context.Background())
	_, second := Begin(context.Background())
	End(a, Search)()
	Took(a, 6)
	Missing(a, 13)
	Pool(a, sql.DBStats{WaitCount: 7, WaitDuration: 8000, InUse: 5})
	var x, y []int64
	if json.Unmarshal([]byte(first.Header()), &x) != nil || json.Unmarshal([]byte(second.Header()), &y) != nil {
		t.Fatal("诊断头应为 JSON 数组")
	}
	if len(x) != 10 || x[5] != 6 || x[6] != 13 || x[7] != 7 || x[8] != 8 || x[9] != 5 {
		t.Fatalf("记录不完整 %v", x)
	}
	if x[0] < x[1] || y[5] != 0 || y[6] != 0 || y[7] != 0 {
		t.Fatal("请求间串扰或计时越界")
	}
}

func TestNoSideEffectsOnUnobservedRoute(t *testing.T) {
	ctx := context.Background()
	End(ctx, Redis)()
	Pool(ctx, sql.DBStats{})
	Took(ctx, 0)
	Missing(ctx, 1)
}
