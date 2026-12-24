package interaction

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/idgen"
	"folio/internal/post"
)

// Handler 把点赞与收藏暴露为 HTTP 接口。
type Handler struct {
	svc *Service
}

// NewHandler 创建点赞与收藏的 HTTP handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes 在 api 路由组下注册接口，全部需要登录。
// PUT 表示「设为已点赞」、DELETE 表示「设为未点赞」，两者都是幂等的，客户端重试不会多算。
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	api.PUT("/posts/:id/like", requireAuth, h.set(like, true))
	api.DELETE("/posts/:id/like", requireAuth, h.set(like, false))
	api.PUT("/posts/:id/fav", requireAuth, h.set(favorite, true))
	api.DELETE("/posts/:id/fav", requireAuth, h.set(favorite, false))
	api.GET("/posts/:id/interaction", requireAuth, h.state)
}

type setResponse struct {
	Active  bool `json:"active"`  // 操作后的状态：是否已点赞（或已收藏）
	Changed bool `json:"changed"` // 这次请求是否改变了状态；重复操作为 false
}

// set 返回设置指定关系状态的 handler。
func (h *Handler) set(relation relationship, on bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		postID, ok := post.ParsePathID(c)
		if !ok {
			return
		}
		changed, err := h.svc.set(c.Request.Context(), httpx.UserID(c), postID, relation, on)
		if err != nil {
			httpx.WriteError(c, toHTTPError(err))
			return
		}
		c.JSON(http.StatusOK, setResponse{Active: on, Changed: changed})
	}
}

// state 返回当前用户对笔记的点赞、收藏状态。
func (h *Handler) state(c *gin.Context) {
	postID, ok := post.ParsePathID(c)
	if !ok {
		return
	}
	states, err := h.svc.States(c.Request.Context(), httpx.UserID(c), []idgen.ID{postID})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, states[postID])
}

// toHTTPError 把业务错误转换成 HTTP 错误；不认识的错误原样返回，由 WriteError 按内部错误处理。
func toHTTPError(err error) error {
	switch {
	case errors.Is(err, post.ErrPostNotFound):
		// 笔记不存在、未发布或对当前用户不可见
		return httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, err.Error())
	case errors.Is(err, ErrTooManyRequests):
		// 操作太频繁
		return httpx.NewError(http.StatusTooManyRequests, httpx.CodeTooManyRequests, err.Error())
	default:
		return err
	}
}
