// api 是 Folio 的 HTTP 服务进程，负责同步主链路：写权威数据、读缓存。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"

	"folio/internal/answer"
	"folio/internal/auth"
	"folio/internal/config"
	"folio/internal/counter"
	"folio/internal/feed"
	"folio/internal/infra"
	"folio/internal/interaction"
	"folio/internal/post"
	"folio/internal/relation"
	"folio/internal/safelog"
	"folio/internal/search"
	"folio/internal/user"
)

func main() {
	configPath := flag.String("config", "configs/folio.yaml", "配置文件路径")
	flag.Parse()

	slog.SetDefault(safelog.New(os.Stdout))

	if err := run(*configPath); err != nil {
		slog.Error("api exited", "err", err)
		os.Exit(1)
	}
}

// run 启动 HTTP 服务，直到收到 SIGINT / SIGTERM 后优雅退出。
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

	// 启动只要求核心依赖可用，和就绪检查一致。
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := infra.FirstError(deps.Check(ctx, infra.DepMySQL, infra.DepRedis)); err != nil {
		return fmt.Errorf("dependency unavailable: %w", err)
	}
	if err := infra.CheckCommunitySchema(ctx, deps.MySQL); err != nil {
		slog.Error("无法核验社区表结构，请确认数据库权限及 deploy/mysql/migrate-community.sql 执行记录")
		return err
	}

	svc, err := newServices(cfg, deps)
	if err != nil {
		return err
	}

	gin.SetMode(gin.ReleaseMode)
	srv := &http.Server{
		Addr:    cfg.API.Addr,
		Handler: newRouter(deps, svc),
	}

	// ListenAndServe 在 Shutdown 后返回 http.ErrServerClosed，这属于正常退出
	serveErr := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", cfg.API.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
		close(serveErr)
	}()

	select {
	case err := <-serveErr:
		// 监听失败（如端口被占用）：直接退出
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
		// 收到退出信号：停止接收新连接，等待处理中的请求完成，最多等 shutdown_timeout
		slog.Info("api shutting down", "timeout", cfg.API.ShutdownTimeout)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.API.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}
	slog.Info("api stopped")
	return nil
}

// newServices 创建全部业务服务。
func newServices(cfg *config.Config, deps *infra.Deps) (services, error) {
	authSvc, err := auth.NewService(cfg.Auth.PrivateKeyPath, cfg.Auth.PublicKeyPath, deps.Redis)
	if err != nil {
		return services{}, err
	}

	userSvc := user.NewService(deps.MySQL, deps.Redis)
	postSvc := post.NewService(deps.MySQL, deps.MinIO, deps.MinIOUpload, cfg.MinIO.Bucket, cfg.MinIO.PublicBaseURL)
	interactionSvc := interaction.NewService(deps.MySQL, deps.Redis)
	counterSvc := counter.NewService(deps.MySQL)
	feedSvc := feed.NewService(deps.Redis, postSvc, userSvc, counterSvc, interactionSvc)
	searchSvc := search.NewService(deps.ES, deps.Redis, feedSvc, postSvc)
	return services{
		auth:        authSvc,
		user:        userSvc,
		post:        postSvc,
		interaction: interactionSvc,
		counter:     counterSvc,
		relation:    relation.NewService(deps.MySQL, deps.Redis, userSvc),
		feed:        feedSvc,
		search:      searchSvc,
		answer:      answer.New(searchSvc, postSvc, deps.Redis, answer.FromEnv()),
	}, nil
}
