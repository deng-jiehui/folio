// worker 是 Folio 的后台任务进程，负责转发 outbox、更新搜索与缓存、清理旧数据。
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"folio/internal/config"
	"folio/internal/feed"
	"folio/internal/infra"
	"folio/internal/messaging"
	"folio/internal/post"
	"folio/internal/safelog"
	"folio/internal/search"
)

func main() {
	configPath := flag.String("config", "configs/folio.yaml", "配置文件路径")
	flag.Parse()

	slog.SetDefault(safelog.New(os.Stdout))

	if err := run(*configPath); err != nil {
		slog.Error("worker exited", "err", err)
		os.Exit(1)
	}
}

// run 启动全部后台任务，直到收到 SIGINT / SIGTERM，或任意一个任务出错。
//
// 退出时取消各任务，等待它们结束，超过 shutdown_timeout 时强制退出。
// 未提交位点的批次会在下次启动后重新处理，因此消费者必须幂等。
func run(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	deps, err := infra.Open(cfg)
	if err != nil {
		return err
	}
	defer deps.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := infra.FirstError(deps.Check(ctx, infra.DepMySQL, infra.DepRedis, infra.DepKafka, infra.DepElasticsearch, infra.DepMinIO)); err != nil {
		return fmt.Errorf("dependency unavailable: %w", err)
	}
	if err := infra.CheckCommunitySchema(ctx, deps.MySQL); err != nil {
		slog.Error("无法核验社区表结构，请确认数据库权限及 deploy/mysql/migrate-community.sql 执行记录")
		return err
	}

	kafka := messaging.ConsumerConfig{Brokers: cfg.Kafka.Brokers}
	publisher := messaging.NewPublisher(deps.MySQL, deps.Kafka)

	// worker 不创建笔记，post.Service 用来读取笔记与正文，以及清理旧正文，因此不需要 ID 生成器
	posts := post.NewService(deps.MySQL, deps.MinIO, deps.MinIOUpload, cfg.MinIO.Bucket, cfg.MinIO.PublicBaseURL)
	searchIndexer := search.NewIndexer(deps.ES, posts)
	// 任意一个任务返回错误时，gctx 被取消，其余任务随之退出
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return messaging.ReportPipeline(gctx, deps.MySQL) })
	for range cfg.Worker.OutboxConcurrency {
		g.Go(func() error { return publisher.Run(gctx) })
	}
	for range cfg.Worker.CacheConsumers {
		g.Go(func() error {
			consumer, err := feed.NewInvalidator(kafka, deps.Redis)
			if err != nil {
				return err
			}
			return consumer.Run(gctx)
		})
	}

	searchReady := make(chan struct{})
	g.Go(func() error {
		if err := searchIndexer.PrepareIndex(gctx); err != nil {
			return err
		}
		close(searchReady)
		return search.RunActiveTags(gctx, deps.ES, deps.Redis)
	})
	for range cfg.Worker.SearchConsumers {
		g.Go(func() error {
			select {
			case <-gctx.Done():
				return nil
			case <-searchReady:
			}
			consumer, err := searchIndexer.NewConsumer(kafka)
			if err != nil {
				return err
			}
			return consumer.Run(gctx)
		})
	}
	g.Go(func() error { return feed.RunHotRanking(gctx, deps.MySQL, deps.Redis) })
	g.Go(func() error { return posts.RunTrashExpiry(gctx) })
	g.Go(func() error {
		c, err := messaging.NewCleanupConsumer(kafka, post.CleanupGroup, posts.HandleCleanup)
		if err != nil {
			return err
		}
		return c.Run(gctx)
	})
	g.Go(func() error { return messaging.RunOutboxCleaner(gctx, deps.MySQL, cfg.Worker.OutboxRetention) })
	slog.Info("worker started", "outbox_concurrency", cfg.Worker.OutboxConcurrency,
		"search_consumers", cfg.Worker.SearchConsumers, "cache_consumers", cfg.Worker.CacheConsumers)
	<-gctx.Done()
	slog.Info("worker shutting down", "timeout", cfg.Worker.ShutdownTimeout)

	done := make(chan error, 1)
	go func() { done <- g.Wait() }()

	select {
	case err := <-done:
		// 所有任务都已返回
		if err != nil {
			return fmt.Errorf("background task failed: %w", err)
		}
		slog.Info("worker stopped")
		return nil
	case <-time.After(cfg.Worker.ShutdownTimeout):
		// 有任务没在时限内返回：放弃等待，未提交位点的 Kafka 批次会重新处理。
		return fmt.Errorf("background tasks did not stop within %s", cfg.Worker.ShutdownTimeout)
	}
}
