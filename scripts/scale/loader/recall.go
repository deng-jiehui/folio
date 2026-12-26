package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"time"

	"folio/internal/idgen"
)

// 跨批次检查新旧内容，避免固定的首万篇样本掩盖后续导入的问题。
func sampleBatches(total, requested int) []int {
	n := min(total, requested)
	if n <= 0 {
		return nil
	}
	if n == 1 {
		return []int{(total + 1) / 2}
	}
	out := make([]int, n)
	for i := range n {
		out[i] = 1 + i*(total-1)/(n-1)
	}
	return out
}

type rankCounts struct {
	Queries int `json:"queries"`
	Top1    int `json:"top1"`
	Top20   int `json:"top20"`
}

func (s *rankCounts) add(rank int) {
	s.Queries++
	if rank == 1 {
		s.Top1++
	}
	if rank >= 1 && rank <= 20 {
		s.Top20++
	}
}

func (w *writer) titleRank(ctx context.Context, title string, want idgen.ID) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+w.api+"/api/v1/search?q="+url.QueryEscape(title), nil)
	if err != nil {
		return 0, fmt.Errorf("创建原题请求失败")
	}
	res, err := w.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("原题搜索连接失败或超时")
	}
	defer func() { _ = res.Body.Close() }()
	var page struct{ Items []struct{ ID string } }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&page) != nil || page.Items == nil || len(page.Items) > 20 {
		return 0, fmt.Errorf("原题搜索响应无效，状态 %d", res.StatusCode)
	}
	for j, hit := range page.Items {
		if hit.ID == want.String() {
			return j + 1, nil
		}
	}
	return 0, nil
}

func (w *writer) recall(ctx context.Context, t totals, n int) (map[string]any, error) {
	if !regexp.MustCompile(`^127\.0\.0\.1:[0-9]{2,5}$`).MatchString(w.api) {
		return nil, fmt.Errorf("原题检查仅可访问本地应用")
	}
	start := time.Now()
	var packs []archiveInfo
	if err := w.deps.MySQL.SelectContext(ctx, &packs, "SELECT seq,posts FROM scale_batches WHERE indexed=1 ORDER BY seq"); err != nil {
		return nil, err
	}
	selected := sampleBatches(len(packs), n)
	if len(packs) != t.Batches || len(selected) == 0 {
		return nil, fmt.Errorf("采样批次异常")
	}
	var total rankCounts
	bySite := map[string]*rankCounts{}
	ranks := make([]int, 0, len(selected))
	for i, seq := range selected {
		p := packs[seq-1]
		if p.Seq != seq || p.Posts < 1 {
			return nil, fmt.Errorf("批次不连续")
		}
		// 同一批按 ID 排序后取不同位置，每次复测抽取相同记录，只保留排名和站点。
		var id idgen.ID
		var site, title string
		err := w.deps.MySQL.QueryRowContext(ctx, `SELECT o.post_id,o.site,p.title FROM scale_origins o
            JOIN posts p ON p.id=o.post_id WHERE o.seq=? ORDER BY o.post_id LIMIT 1 OFFSET ?`,
			seq, (i*73)%p.Posts).Scan(&id, &site, &title)
		if err != nil {
			return nil, err
		}
		rank, err := w.titleRank(ctx, title, id)
		if err != nil {
			return nil, fmt.Errorf("第 %d 批检查失败，%w", seq, err)
		}
		if bySite[site] == nil {
			bySite[site] = new(rankCounts)
		}
		total.add(rank)
		bySite[site].add(rank)
		ranks = append(ranks, rank)
	}
	return map[string]any{
		"started": start.UTC(), "seconds": time.Since(start).Seconds(), "total": total, "by_site": bySite,
		"packs": len(packs), "first_seq": slices.Min(selected), "last_seq": slices.Max(selected), "ranks": ranks,
	}, nil
}
