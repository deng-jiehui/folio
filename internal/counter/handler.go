package counter

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/idgen"
	"folio/internal/post"
	"folio/internal/user"
)

// Handler 把计数暴露为 HTTP 接口。
type Handler struct {
	svc   *Service
	posts *post.Service
	users *user.Service
}

// NewHandler 创建计数的 HTTP handler。posts、users 用于确认笔记、用户存在且可见：
// 通过检查后再查询计数。
func NewHandler(svc *Service, posts *post.Service, users *user.Service) *Handler {
	return &Handler{svc: svc, posts: posts, users: users}
}

// RegisterRoutes 在 api 路由组下注册接口。
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, optionalAuth gin.HandlerFunc) {
	api.GET("/posts/:id/stats", optionalAuth, h.postStats)
	api.GET("/users/:id/stats", h.userStats)
}

// postStats 返回笔记的点赞数与收藏数。
func (h *Handler) postStats(c *gin.Context) {
	postID, ok := post.ParsePathID(c)
	if !ok {
		return
	}

	if _, err := h.posts.Get(c.Request.Context(), httpx.OptionalUserID(c), postID); err != nil {
		if errors.Is(err, post.ErrPostNotFound) {
			err = httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, err.Error())
		}
		httpx.WriteError(c, err)
		return
	}

	counts, err := h.svc.PostCounts(c.Request.Context(), []idgen.ID{postID})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, counts[postID])
}

// userStats 返回用户的关注数、粉丝数、发布数、获赞数与获收藏数。
func (h *Handler) userStats(c *gin.Context) {
	userID, ok := pathID(c)
	if !ok {
		return
	}

	if _, err := h.users.Get(c.Request.Context(), userID); err != nil {
		if errors.Is(err, user.ErrUserNotFound) {
			err = httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, err.Error())
		}
		httpx.WriteError(c, err)
		return
	}

	counts, err := h.svc.UserCounts(c.Request.Context(), userID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, counts)
}

// pathID 解析路径中的 ID，失败时写出 400 并返回 false。
func pathID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, "id must be a positive integer"))
		return 0, false
	}
	return id, true
}
