package main

import (
	"expvar"
	"net/http"

	"github.com/gin-gonic/gin"

	"folio/internal/answer"
	"folio/internal/auth"
	"folio/internal/counter"
	"folio/internal/feed"
	"folio/internal/httpx"
	"folio/internal/infra"
	"folio/internal/interaction"
	"folio/internal/post"
	"folio/internal/relation"
	"folio/internal/search"
	"folio/internal/user"
)

// services 是 api 进程用到的全部业务服务，在 main 中创建。
type services struct {
	auth        *auth.Service
	user        *user.Service
	post        *post.Service
	interaction *interaction.Service
	counter     *counter.Service
	relation    *relation.Service
	feed        *feed.Service
	search      *search.Service
	answer      *answer.Service
}

// newRouter 注册全部路由。
func newRouter(deps *infra.Deps, svc services) *gin.Engine {
	r := gin.New()
	r.Use(httpx.Recovery(), httpx.RequestLogger())

	// 未注册的路由也按统一的错误格式返回，而不是 gin 默认的纯文本
	r.NoRoute(func(c *gin.Context) {
		httpx.WriteError(c, httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, "route not found"))
	})

	// /readyz 检查核心依赖，/healthz 列出全部依赖的状态。
	r.GET("/readyz", readyz(deps))
	r.GET("/healthz", healthz(deps))
	// 输出运行时指标。
	r.GET("/debug/vars", gin.WrapH(expvar.Handler()))

	requireAuth := auth.RequireAuth(svc.auth)
	optionalAuth := auth.OptionalAuth(svc.auth)

	api := r.Group("/api/v1")
	user.NewHandler(svc.user).RegisterRoutes(api, requireAuth)
	auth.NewHandler(svc.auth, svc.user).RegisterRoutes(api, requireAuth)
	postHandler := post.NewHandler(svc.post, svc.user, deps.Redis)
	postHandler.RegisterRoutes(api, requireAuth, optionalAuth)
	interaction.NewHandler(svc.interaction).RegisterRoutes(api, requireAuth)
	counter.NewHandler(svc.counter, svc.post, svc.user).RegisterRoutes(api, optionalAuth)
	relation.NewHandler(svc.relation, svc.user).RegisterRoutes(api, requireAuth)
	feedHandler := feed.NewHandler(svc.feed)
	feedHandler.RegisterRoutes(api, requireAuth, optionalAuth)
	search.NewHandler(svc.search).RegisterRoutes(api, optionalAuth)
	if svc.answer != nil {
		svc.answer.RegisterRoutes(api, optionalAuth)
	}

	// 只供内部服务调用的接口：部署时网关不转发 /internal 前缀，只有内网的服务能访问
	internal := r.Group("/internal/v1")
	postHandler.RegisterInternalRoutes(internal)
	feedHandler.RegisterInternalRoutes(internal)
	return r
}

// healthzResponse 列出每个依赖的状态："ok" 或错误信息。
type healthzResponse struct {
	Status string            `json:"status"` // "ok" 或 "degraded"
	Deps   map[string]string `json:"deps"`
}

// readyz 检查 MySQL 和 Redis。Kafka、ES 和对象存储的故障只影响对应业务，由 healthz 报告。
func readyz(deps *infra.Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		writeDeps(c, deps.Check(c.Request.Context(), infra.DepMySQL, infra.DepRedis))
	}
}

// healthz 检查全部依赖，有故障时返回 503 并列出错误。
func healthz(deps *infra.Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		writeDeps(c, deps.Check(c.Request.Context()))
	}
}

// writeDeps 按检查结果返回：都可用时 200，否则 503，响应里列出每个依赖的状态。
func writeDeps(c *gin.Context, results []infra.CheckResult) {
	resp := healthzResponse{Status: "ok", Deps: make(map[string]string, len(results))}
	for _, r := range results {
		if r.Err == nil {
			resp.Deps[r.Name] = "ok"
		} else {
			resp.Deps[r.Name] = "unavailable"
			resp.Status = "degraded"
		}
	}

	if resp.Status == "ok" {
		c.JSON(http.StatusOK, resp)
	} else {
		c.JSON(http.StatusServiceUnavailable, resp)
	}
}
