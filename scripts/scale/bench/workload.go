// 通过应用公开 HTTP 搜索接口测量完整响应。客户端只访问本机，始终不携带登录信息。
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type query struct {
	Q      string `json:"q,omitempty"`
	Tag    string `json:"tag,omitempty"`
	Prefix string `json:"prefix,omitempty"`
}

var terms = []string{
	"linux", "python", "git", "java", "mysql", "docker", "javascript", "server",
	"postgresql", "ubuntu", "nginx", "redis", "bash", "database", "ssh", "kubernetes",
	"git merge", "docker compose", "python pandas", "linux kernel", "sql server", "java string", "http request", "mysql index",
	"permission denied", "connection refused", "out of memory", "file not found", "null pointer exception", "access denied", "bad gateway", "connection timeout",
}

func queries(mode string) []query {
	var result []query
	switch mode {
	case "keyword":
		for _, q := range terms {
			result = append(result, query{Q: q})
		}
	case "zh":
		for _, q := range []string{
			"数据库索引", "容器启动失败", "文件权限不足", "连接超时",
			"撤销提交", "内存泄漏", "进程间通信", "命令行参数",
			"负载均衡", "反向代理", "死锁排查", "缓存失效",
			"数组越界", "磁盘空间不足", "线程安全", "事务隔离级别",
		} {
			result = append(result, query{Q: q})
		}
	case "mixed":
		for _, q := range []string{
			"go语言有什么特点", "git 撤销提交", "linux 权限不足", "docker 容器启动失败",
			"mysql 索引失效", "python 读取文件", "nginx 反向代理", "redis 缓存穿透",
			"java 内存泄漏", "kubernetes 服务发现", "ssh 连接超时", "http 502 怎么处理",
			"postgresql 事务隔离", "bash 字符串替换", "go channel 关闭", "javascript 异步请求",
		} {
			result = append(result, query{Q: q})
		}
	case "filter":
		for _, tag := range []string{"数据库", "Linux", "Git", "Python", "容器", "命令行", "Java", "MySQL"} {
			result = append(result, query{Tag: tag})
		}
	case "suggest":
		for _, prefix := range []string{"git", "how", "linux", "docker", "java", "python", "mysql", "ubuntu"} {
			result = append(result, query{Prefix: prefix})
		}
	case "probe":
		for _, q := range []string{"go语言有什么特点", "git 撤销提交", "容器启动失败", "数据库索引", "linux 权限不足", "goroutine channel", "HTTP 502", "ERR_CONNECTION_REFUSED", "zzznomatchxns271828"} {
			result = append(result, query{Q: q})
		}
	}
	return result
}

type sample struct {
	ID     int     `json:"id"`
	MS     float64 `json:"ms"`
	Status int     `json:"status"`
	Hits   int     `json:"hits"`
	Error  string  `json:"error,omitempty"`
}

type summary struct {
	N        int     `json:"n"`
	Hits     int     `json:"nonempty"`
	Empty    int     `json:"empty"`
	Failures int     `json:"failures"`
	P50      float64 `json:"p50_ms"`
	P95      float64 `json:"p95_ms"`
	P99      float64 `json:"p99_ms"`
	Max      float64 `json:"max_ms"`
	QPS      float64 `json:"qps"`
	Time     float64 `json:"duration_s"`
}

func round(x float64) float64 { return math.Round(x*1000) / 1000 }
func summarize(rows []sample, d time.Duration) summary {
	var r summary
	r.N = len(rows)
	if r.N == 0 {
		return r
	}
	r.Time = round(d.Seconds())
	r.QPS = round(float64(r.N) / d.Seconds())
	times := make([]float64, 0, r.N)
	for _, s := range rows {
		times = append(times, s.MS)
		switch {
		case s.Error != "" || s.Status != http.StatusOK:
			r.Failures++
		case s.Hits == 0:
			r.Empty++
		default:
			r.Hits++
		}
	}
	sort.Float64s(times)
	pct := func(n int) float64 { return times[(len(times)*n+99)/100-1] }
	r.P50, r.P95, r.P99, r.Max = pct(50), pct(95), pct(99), pct(100)
	return r
}

func validate(q query, body []byte) (int, error) {
	if q.Prefix != "" {
		var doc struct{ Titles []string }
		if err := json.Unmarshal(body, &doc); err != nil || doc.Titles == nil || len(doc.Titles) > 5 {
			return 0, fmt.Errorf("联想格式异常")
		}
		return len(doc.Titles), nil
	}
	var page struct {
		Items []struct {
			ID   string
			Tags []string
		}
	}
	if err := json.Unmarshal(body, &page); err != nil || page.Items == nil || len(page.Items) > 20 {
		return 0, fmt.Errorf("搜索响应格式异常")
	}
	seen := map[string]bool{}
	for _, it := range page.Items {
		if it.ID == "" || seen[it.ID] {
			return 0, fmt.Errorf("重复或缺失帖子 ID")
		}
		if q.Tag != "" && !slices.Contains(it.Tags, q.Tag) {
			return 0, fmt.Errorf("标签不符")
		}
		seen[it.ID] = true
	}
	return len(page.Items), nil
}

func (q query) endpoint(base string) string {
	if q.Prefix != "" {
		return base + "/suggest?prefix=" + url.QueryEscape(q.Prefix)
	}
	return base + "?q=" + url.QueryEscape(q.Q) + "&tag=" + url.QueryEscape(q.Tag)
}

func one(c *http.Client, base string, id int, q query) sample {
	s := sample{ID: id}
	endpoint := q.endpoint(base)
	start := time.Now()
	res, err := c.Get(endpoint)
	if err != nil {
		s.MS = round(float64(time.Since(start)) / 1e6)
		s.Error = "连接失败或超时"
		return s
	}
	s.Status = res.StatusCode
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	_ = res.Body.Close()
	// 计时截止到最后一个字节，独立校验响应也会占用压测客户端的吞吐。
	s.MS = round(float64(time.Since(start)) / 1e6)
	if err != nil || s.Status != 200 {
		s.Error = "HTTP 或读取失败"
		return s
	}
	s.Hits, err = validate(q, data)
	if err != nil {
		s.Error = err.Error()
	}
	return s
}

type run struct {
	Concurrency int      `json:"concurrency"`
	Summary     summary  `json:"summary"`
	Samples     []sample `json:"samples"`
}

func measure(c *http.Client, base string, list []query, workers, cycles int) run {
	// 每轮随机排列但使用固定种子，任何数据规模和优化版本获得相同查询序列。
	rng := rand.New(rand.NewPCG(20261226, 1))
	var order []int
	for range cycles {
		order = append(order, rng.Perm(len(list))...)
	}
	result := run{Concurrency: workers, Samples: make([]sample, len(order))}
	var wg sync.WaitGroup
	var i atomic.Int64
	start := time.Now()
	for range workers {
		wg.Go(func() {
			for {
				pos := int(i.Add(1)) - 1
				if pos >= len(order) {
					return
				}
				id := order[pos]
				result.Samples[pos] = one(c, base, id, list[id])
			}
		})
	}
	wg.Wait()
	result.Summary = summarize(result.Samples, time.Since(start))
	return result
}
