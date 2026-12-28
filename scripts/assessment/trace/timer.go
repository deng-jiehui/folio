// Package trace 只由实验构建通过 overlay 引用。
package trace

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

type key struct{}

const (
	Search = iota + 1
	Redis
	MySQL
	Refill
)

// 一个列表请求在同一协程内依次写入，时间使用微秒，ES 的 took 保留其原有毫秒单位。
type Trace struct {
	start time.Time
	data  [10]int64
}

func Begin(ctx context.Context) (context.Context, *Trace) {
	rec := &Trace{start: time.Now()}
	return context.WithValue(ctx, key{}, rec), rec
}

func End(ctx context.Context, i int) func() {
	rec, _ := ctx.Value(key{}).(*Trace)
	t0 := time.Now()
	return func() {
		if rec != nil {
			rec.data[i] += time.Since(t0).Microseconds()
		}
	}
}

func Took(ctx context.Context, ms int64) {
	if rec, _ := ctx.Value(key{}).(*Trace); rec != nil {
		rec.data[5] = ms
	}
}

func Missing(ctx context.Context, n int) {
	if rec, _ := ctx.Value(key{}).(*Trace); rec != nil {
		rec.data[6] = int64(n)
	}
}

func Pool(ctx context.Context, s sql.DBStats) {
	if rec, _ := ctx.Value(key{}).(*Trace); rec != nil {
		rec.data[7] = s.WaitCount
		rec.data[8] = s.WaitDuration.Microseconds()
		rec.data[9] = int64(s.InUse)
	}
}

func (r *Trace) Header() string {
	r.data[0] = time.Since(r.start).Microseconds()
	b, _ := json.Marshal(r.data)
	return string(b)
}
