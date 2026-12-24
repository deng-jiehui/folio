package auth

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/user"
)

// Handler 提供登录、刷新、登出与改密码接口。
type Handler struct {
	svc   *Service
	users *user.Service
}

// NewHandler 创建认证模块的 HTTP handler。登录时由 users 核对账号密码。
func NewHandler(svc *Service, users *user.Service) *Handler {
	return &Handler{svc: svc, users: users}
}

// RegisterRoutes 在 api 路由组下注册认证接口。
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	api.POST("/auth/login", h.login)
	api.POST("/auth/refresh", h.refresh)
	api.POST("/auth/logout", h.logout)
	api.POST("/auth/logout-all", requireAuth, h.logoutAll)
	api.POST("/auth/password", requireAuth, h.changePassword)
}

type loginRequest struct {
	Account  string `json:"account" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type loginResponse struct {
	User   user.Profile `json:"user"`
	Tokens TokenPair    `json:"tokens"`
}

// login 核对账号密码后签发一对令牌。
func (h *Handler) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error()))
		return
	}

	u, err := h.users.Authenticate(c.Request.Context(), req.Account, req.Password)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	tokens, err := h.svc.IssueTokens(c.Request.Context(), u.ID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, loginResponse{User: user.ToProfile(u), Tokens: tokens})
}

type refreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// refresh 用 refresh token 换一对新令牌。
func (h *Handler) refresh(c *gin.Context) {
	var req refreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error()))
		return
	}

	tokens, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, tokens)
}

// logout 让当前设备下线。只需要 refresh token：access token 过期后客户端也应能登出。
func (h *Handler) logout(c *gin.Context) {
	var req refreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error()))
		return
	}

	if err := h.svc.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.Status(http.StatusNoContent)
}

// logoutAll 让当前用户的所有设备下线。
func (h *Handler) logoutAll(c *gin.Context) {
	if err := h.svc.LogoutAll(c.Request.Context(), httpx.UserID(c)); err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type changePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=8"` // 上限按字节数，由 ChangePassword 检查
}

// changePassword 核对旧密码后修改密码，然后让所有设备（包括当前设备）下线，都要用新密码重新登录。
//
// 先改密码再下线：反过来的话，下线之后、改密码之前，攻击者还能用旧密码登录，拿到的令牌在改密码后仍然有效。
// 下线失败时返回错误，此时密码已经改好，客户端重试全端下线即可。
func (h *Handler) changePassword(c *gin.Context) {
	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error()))
		return
	}

	userID := httpx.UserID(c)
	if err := h.users.ChangePassword(c.Request.Context(), userID, req.OldPassword, req.NewPassword); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	if err := h.svc.LogoutAll(c.Request.Context(), userID); err != nil {
		slog.ErrorContext(c.Request.Context(), "logout after password change failed", "user_id", userID, "err", err)
		httpx.WriteError(c, httpx.NewError(http.StatusServiceUnavailable, httpx.CodePasswordChangedLogoutFailed,
			"password changed, existing sessions may still be active; sign in with the new password and retry logout on all devices"))
		return
	}
	c.Status(http.StatusNoContent)
}

// toHTTPError 把认证相关的业务错误转换成 HTTP 错误；不认识的错误原样返回，按内部错误处理。
func toHTTPError(err error) error {
	switch {
	case errors.Is(err, user.ErrInvalidAccount):
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, user.ErrUserNotFound):
		return httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, "account not found")
	case errors.Is(err, user.ErrLoginPassword):
		return httpx.NewError(http.StatusUnauthorized, httpx.CodeUnauthenticated, err.Error())
	case errors.Is(err, user.ErrLoginLocked):
		// 连续失败次数过多，账号暂时锁定
		return httpx.NewError(http.StatusTooManyRequests, httpx.CodeTooManyRequests, err.Error())
	case errors.Is(err, user.ErrWrongPassword):
		// 改密码时旧密码错误。用 403 而不是 401：令牌本身有效，客户端不应该去刷新
		return httpx.NewError(http.StatusForbidden, httpx.CodePermissionDenied, err.Error())
	case errors.Is(err, user.ErrPasswordTooLong):
		// 新密码超过 bcrypt 能处理的长度
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrInvalidToken):
		// refresh token 无效或过期：需要重新登录
		return httpx.NewError(http.StatusUnauthorized, httpx.CodeUnauthenticated, ErrInvalidToken.Error())
	case errors.Is(err, ErrRefreshReused):
		// refresh token 被重复使用：已全端下线，需要重新登录
		return httpx.NewError(http.StatusUnauthorized, httpx.CodeUnauthenticated, err.Error())
	default:
		return err
	}
}
