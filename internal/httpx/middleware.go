package httpx

import (
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

// RequestLogger 为每个请求记录一行日志，包括方法、路由、状态码、耗时和连接对端 IP。
// 路由用注册时的模板（如 /posts/:id），而不是实际路径，便于按接口聚合。
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		attrs := []any{
			"method", c.Request.Method,
			"route", c.FullPath(),
			"status", status,
			"latency_ms", time.Since(start).Milliseconds(),
			"client_ip", c.RemoteIP(),
		}
		switch {
		case status >= 500:
			// 服务端错误：需要关注
			slog.ErrorContext(c.Request.Context(), "request", attrs...)
		case status >= 400:
			// 客户端错误：通常是参数或权限问题，记为警告
			slog.WarnContext(c.Request.Context(), "request", attrs...)
		default:
			// 正常请求
			slog.InfoContext(c.Request.Context(), "request", attrs...)
		}
	}
}

// Recovery 捕获 handler 中的 panic，按统一格式返回 500，避免连接被直接断开。
func Recovery() gin.HandlerFunc {
	// Gin 默认会转储请求头和 URL。禁止输出原始请求、凭据和 panic 载荷。
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		if c.Writer.Written() {
			c.Abort()
			return
		}
		WriteError(c, errors.New("handler panic"))
	})
}
