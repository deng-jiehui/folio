package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
)

type options struct {
	project, dir, blogs      string
	target                   int64
	end, limit, jobs, sample int
	check, audit             bool
}

func main() {
	var opts options
	flag.StringVar(&opts.project, "project", "xnsscale01", "专用 Compose 项目")
	flag.StringVar(&opts.blogs, "blogs", "", "追加冻结博客 JSONL，仅限独立实验卷")
	flag.StringVar(&opts.dir, "dir", "tmp/scale-01/ready", "已校验的问答分片")
	flag.IntVar(&opts.end, "end", 4, "使用清单前几片，至少 4")
	flag.IntVar(&opts.limit, "limit", 0, "在 N 帖暂停做阶段测试，0 表示按目标字节数完成")
	flag.Int64Var(&opts.target, "target", 5<<30, "纯正文 UTF-8 字节数")
	flag.IntVar(&opts.jobs, "jobs", 2, "并行写入批次数，1 到 4")
	flag.BoolVar(&opts.check, "check", false, "只刷新并核对已导入批次")
	flag.BoolVar(&opts.audit, "audit", false, "逐包回读私有正文和索引，比对数据库")
	flag.IntVar(&opts.sample, "sample", 0, "跨批次抽查原题排名，最多 1000 篇")
	flag.Parse()
	if opts.sample < 0 || opts.sample > 1000 || (opts.sample > 0 && (opts.audit || opts.check)) {
		log.Fatal("请选择单独的原题抽查模式，数量 1 到 1000")
	}
	if opts.target < 1 || opts.limit < 0 || opts.limit%batchSize != 0 || opts.jobs < 1 || opts.jobs > 4 || opts.end < 4 {
		log.Fatal("目标必须为正，阶段帖数为 250 的倍数，并发 1 到 4，分片至少 4")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, opts); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, opts options) error {
	if opts.blogs != "" {
		if err := validateBlogProject(opts.project); err != nil {
			return err
		}
		if opts.limit != 0 || opts.audit || opts.check || opts.sample > 0 {
			return fmt.Errorf("博客追加与其他操作必须分开")
		}
	}
	start := time.Now()
	w, err := openTarget(ctx, opts.project)
	if err != nil {
		return err
	}
	defer w.deps.Close()
	conn, err := w.deps.MySQL.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	var locked int
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK('xns-scale-import-v1',0)").Scan(&locked); err != nil || locked != 1 {
		return fmt.Errorf("无法独占导入任务，请检查有无进程正在执行")
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "DO RELEASE_LOCK('xns-scale-import-v1')") }()
	if opts.check || opts.audit || opts.sample > 0 {
		totals, err := w.verify(ctx)
		if err != nil {
			return err
		}
		if opts.sample > 0 {
			result, err := w.recall(ctx, totals, opts.sample)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(result)
		}
		if opts.audit {
			result, err := w.audit(ctx, totals)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(result)
		}
		return json.NewEncoder(os.Stdout).Encode(totals)
	}
	authors, err := w.initialize(ctx)
	if err != nil {
		return err
	}
	if opts.blogs != "" {
		return w.appendBlogs(ctx, opts.blogs)
	}
	sel := newSelection(authors, opts.target, opts.limit)
	batches := make(chan *batch, opts.jobs)
	group, child := errgroup.WithContext(ctx)
	var completed atomic.Int64
	group.Go(func() error {
		defer close(batches)
		return sel.stream(opts.dir, opts.end, func(b *batch) error {
			select {
			case batches <- b:
				return nil
			case <-child.Done():
				return child.Err()
			}
		})
	})
	for range opts.jobs {
		group.Go(func() error {
			for b := range batches {
				if err := w.retry(child, b); err != nil {
					return err
				}
				n := completed.Add(int64(len(b.Rows)))
				if n%10000 == 0 || n == batchSize {
					log.Printf("完成 %d 篇，累计 %.2f 秒", n, time.Since(start).Seconds())
				}
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return err
	}
	actual, err := w.verify(ctx)
	if err != nil {
		return err
	}
	if !sel.done() {
		return fmt.Errorf("分片不足，已写 %d 帖，正文 %d 字节。增加 -end 继续", actual.Posts, actual.TextBytes)
	}
	if actual.Posts != sel.Stats.Posts || actual.TextBytes != sel.Stats.TextBytes || actual.StoredBytes != sel.Stats.StoredBytes || actual.Answers != sel.Stats.Answers {
		return fmt.Errorf("库中统计与输入不一致，已存 %d，当前计划 %d", actual.Posts, sel.Stats.Posts)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{
		"input": sel.Stats, "verified": actual, "seconds": time.Since(start).Seconds(),
		"target_bytes": opts.target, "target_reached": actual.TextBytes >= opts.target,
	})
}
