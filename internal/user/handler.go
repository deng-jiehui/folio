package user

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
)

// Handler 把用户模块的业务暴露为 HTTP 接口。
type Handler struct {
	svc *Service
}

// NewHandler 创建用户模块的 HTTP handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes 在 api 路由组下注册用户模块的接口。
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	api.POST("/auth/codes", h.sendCode)
	api.POST("/auth/register", h.register)
	api.GET("/users/:id", h.getProfile)
	api.PATCH("/users/me", requireAuth, h.updateMyProfile)
}

// Profile 是对外公开的用户资料，不含邮箱等隐私字段。
type Profile struct {
	ID       uint64 `json:"id"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Bio      string `json:"bio"`
}

// ToProfile 取出用户的公开资料。
func ToProfile(u *User) Profile {
	return Profile{ID: u.ID, Nickname: u.Nickname, Avatar: u.Avatar, Bio: u.Bio}
}

type sendCodeRequest struct {
	Account string `json:"account" binding:"required"`
}

// sendCode 发送注册验证码。
func (h *Handler) sendCode(c *gin.Context) {
	var req sendCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}
	if err := h.svc.SendCode(c.Request.Context(), req.Account); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.Status(http.StatusNoContent)
}

type registerRequest struct {
	Account  string `json:"account" binding:"required"`
	Code     string `json:"code" binding:"required,len=6"`
	Password string `json:"password" binding:"required,min=8"` // 上限按字节数，由 Register 检查
	Nickname string `json:"nickname" binding:"required,max=32"`
}

// register 用验证码注册，返回新用户的公开资料。
func (h *Handler) register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}
	// 两个结构体字段完全相同（只有标签不同），可以直接转换；字段不一致时编译会报错
	u, err := h.svc.Register(c.Request.Context(), RegisterInput(req))
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusCreated, ToProfile(u))
}

// getProfile 返回任意用户的公开资料，不需要登录。
func (h *Handler) getProfile(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, "id must be a positive integer"))
		return
	}
	u, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, ToProfile(u))
}

// updateProfileRequest 中的字段都是可选的，不传表示不修改。
type updateProfileRequest struct {
	Nickname *string `json:"nickname" binding:"omitempty,min=1,max=32"`
	Avatar   *string `json:"avatar" binding:"omitempty,max=512"`
	Bio      *string `json:"bio" binding:"omitempty,max=256"`
}

// updateMyProfile 修改当前登录用户自己的资料。
func (h *Handler) updateMyProfile(c *gin.Context) {
	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}
	u, err := h.svc.UpdateProfile(c.Request.Context(), httpx.UserID(c), ProfileUpdate(req))
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, ToProfile(u))
}

func invalidArgument(err error) error {
	return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
}

// toHTTPError 把业务错误转换成 HTTP 错误；不认识的错误原样返回，由 WriteError 按内部错误处理。
func toHTTPError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidAccount):
		// 账号格式不对
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrPasswordTooLong):
		// 密码超过 bcrypt 能处理的长度
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrCodeCooldown):
		// 发送太频繁
		return httpx.NewError(http.StatusTooManyRequests, httpx.CodeTooManyRequests, err.Error())
	case errors.Is(err, ErrCodeDailyLimit):
		// 24 小时内发送次数用完
		return httpx.NewError(http.StatusTooManyRequests, httpx.CodeTooManyRequests, err.Error())
	case errors.Is(err, ErrCodeWrong):
		// 验证码错误，还能再试
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrCodeExpired):
		// 验证码过期或不存在，需要重新获取
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrCodeAttemptsExceeded):
		// 输错次数用完，需要重新获取
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrAccountTaken):
		// 账号已注册
		return httpx.NewError(http.StatusConflict, httpx.CodeConflict, err.Error())
	case errors.Is(err, ErrUserNotFound):
		// 查询的用户不存在
		return httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, err.Error())
	default:
		return err
	}
}
