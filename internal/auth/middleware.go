package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
)

// RequireAuth 返回鉴权中间件：要求请求头带 `Authorization: Bearer <access token>`，
// 校验通过后把用户 ID 放进上下文（httpx.UserID 读取）；令牌无效返回 401，
// 无法完成校验（Redis 不可用）返回 503。
func RequireAuth(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c)
		if !ok {
			httpx.WriteError(c, httpx.NewError(http.StatusUnauthorized, httpx.CodeUnauthenticated, "missing bearer token"))
			return
		}
		authenticate(c, svc, token)
	}
}

// OptionalAuth 返回可选的鉴权中间件，用于登录与否都能访问、但登录后看到的内容不同的接口：
// 没带令牌时按未登录处理（httpx.OptionalUserID 返回 0）；带了令牌但无效时返回 401，
// 让客户端知道该刷新令牌，而不是悄悄把它当成未登录。
func OptionalAuth(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c)
		if !ok {
			c.Next()
			return
		}
		authenticate(c, svc, token)
	}
}

// bearerToken 取出请求头中的 Bearer 令牌。
func bearerToken(c *gin.Context) (string, bool) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	return token, ok && token != ""
}

// authenticate 校验 access token：通过时把用户 ID 放进上下文并继续。
func authenticate(c *gin.Context, svc *Service, token string) {
	userID, err := svc.VerifyAccess(c.Request.Context(), token)
	switch {
	case err == nil:
		// 校验通过
		httpx.SetUserID(c, userID)
		c.Next()
	case errors.Is(err, ErrInvalidToken):
		// 令牌无效、过期或已被全端下线：返回 401，客户端去刷新或重新登录
		httpx.WriteError(c, httpx.NewError(http.StatusUnauthorized, httpx.CodeUnauthenticated, ErrInvalidToken.Error()))
	default:
		// 无法完成校验：返回 503 而不是 401，令牌本身没有问题，客户端不应该因此刷新或清除令牌
		slog.ErrorContext(c.Request.Context(), "verify access token failed", "err", err)
		httpx.WriteError(c, httpx.NewError(http.StatusServiceUnavailable, httpx.CodeUnavailable, "authentication temporarily unavailable"))
	}
}
