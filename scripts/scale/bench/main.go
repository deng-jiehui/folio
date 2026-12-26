package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type report struct {
	Started  time.Time `json:"started"`
	Mode     string    `json:"mode"`
	Workload string    `json:"workload_sha256"`
	List     []query   `json:"queries,omitempty"`
	First    *run      `json:"first_pass,omitempty"`
	Runs     []run     `json:"runs"`
}

func main() {
	port := flag.Int("port", 28080, "本机小年书 API 端口")
	mode := flag.String("mode", "keyword", "keyword/zh/mixed/filter/suggest/probe/unique")
	levels := flag.String("levels", "1,5,20", "闭环并发数")
	cycles := flag.Int("cycles", 10, "每档完整轮数")
	input := flag.String("input", "", "unique 模式输入，JSON 字符串数组")
	out := flag.String("out", "", "原始 JSON，已存在时拒绝覆盖")
	flag.Parse()
	if *port < 1024 || *port > 65535 || *cycles < 1 || *cycles > 100 || *out == "" {
		log.Fatal("参数范围错误或未提供 -out")
	}
	var conc []int
	for _, v := range strings.Split(*levels, ",") {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 64 {
			log.Fatal("并发须为 1 到 64")
		}
		conc = append(conc, n)
	}
	list := queries(*mode)
	unique := *mode == "unique"
	if unique {
		data, err := os.ReadFile(*input)
		if err != nil {
			log.Fatal(err)
		}
		var values []string
		if err := json.Unmarshal(data, &values); err != nil {
			log.Fatal(err)
		}
		seen := map[string]bool{}
		for _, q := range values {
			if seen[q] || len(q) < 3 || len(q) > 128 {
				log.Fatal("长尾词需非空、去重且不超过 128 字节")
			}
			list = append(list, query{Q: q})
			seen[q] = true
		}
		if *cycles != 1 {
			log.Fatal("每档长尾词只请求一次，请指定 -cycles 1")
		}
	}
	if len(list) < 1 || len(list) > 20000 {
		log.Fatal("查询集合无效")
	}
	f, err := os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatal(err)
	}
	base := fmt.Sprintf("http://127.0.0.1:%d/api/v1/search", *port)
	client := &http.Client{
		Transport:     &http.Transport{MaxIdleConns: 64, MaxIdleConnsPerHost: 64, IdleConnTimeout: 60 * time.Second},
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	encoded, _ := json.Marshal(list)
	r := report{Started: time.Now().UTC(), Mode: *mode, Workload: fmt.Sprintf("%x", sha256.Sum256(encoded))}
	if !unique {
		r.List = list
		first := measure(client, base, list, 1, 1)
		r.First = &first
	}
	for _, c := range conc {
		measured := measure(client, base, list, c, *cycles)
		r.Runs = append(r.Runs, measured)
		s := measured.Summary
		fmt.Printf("%s 并发 %d 请求 %d P50 %.2f P95 %.2f P99 %.2f QPS %.2f 错误 %d 空 %d\n", *mode, c, s.N, s.P50, s.P95, s.P99, s.QPS, s.Failures, s.Empty)
	}
	if err := json.NewEncoder(f).Encode(r); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
