package relation

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/user"
)

// 列表每页的条数。
const (
	defaultPageSize = 20
	maxPageSize     = 50
)

// Handler 把关注关系暴露为 HTTP 接口。
type Handler struct {
	svc   *Service
	users *user.Service
}

// NewHandler 创建关注关系的 HTTP handler。users 用于把列表中的用户 ID 转成公开资料。
func NewHandler(svc *Service, users *user.Service) *Handler {
	return &Handler{svc: svc, users: users}
}

// RegisterRoutes 在 api 路由组下注册接口。
// 关注用 PUT（设为已关注）与 DELETE（设为未关注），两者都是幂等的。
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	api.PUT("/users/:id/follow", requireAuth, h.follow)
	api.DELETE("/users/:id/follow", requireAuth, h.unfollow)
	api.GET("/users/:id/relation", requireAuth, h.status)
	api.GET("/users/:id/followings", h.list(followings))
	api.GET("/users/:id/followers", h.list(followers))
}

type followResponse struct {
	Following bool `json:"following"` // 操作后是否处于关注状态
	Changed   bool `json:"changed"`   // 这次请求是否改变了关系；重复操作为 false
}

func (h *Handler) follow(c *gin.Context) {
	targetID, ok := pathID(c)
	if !ok {
		return
	}
	changed, err := h.svc.Follow(c.Request.Context(), httpx.UserID(c), targetID)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, followResponse{Following: true, Changed: changed})
}

func (h *Handler) unfollow(c *gin.Context) {
	targetID, ok := pathID(c)
	if !ok {
		return
	}
	changed, err := h.svc.Unfollow(c.Request.Context(), httpx.UserID(c), targetID)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, followResponse{Following: false, Changed: changed})
}

// status 返回当前用户与路径中用户之间的关注状态。
func (h *Handler) status(c *gin.Context) {
	otherID, ok := pathID(c)
	if !ok {
		return
	}
	st, err := h.svc.Status(c.Request.Context(), httpx.UserID(c), otherID)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, st)
}

type listResponse struct {
	Users []user.Profile `json:"users"`
	// NextCursor 是下一页的游标，传给 ?cursor=；为空表示没有下一页。
	NextCursor string `json:"next_cursor"`
}

// list 返回关注列表或粉丝列表的一页，?cursor= 为上一页返回的游标，?limit= 默认 20、最多 50。
func (h *Handler) list(kind listKind) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, ok := pathID(c)
		if !ok {
			return
		}
		cursor, limit, err := pageParams(c)
		if err != nil {
			httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error()))
			return
		}

		var ids []uint64
		var next string
		switch kind {
		case followings:
			ids, next, err = h.svc.Followings(c.Request.Context(), userID, cursor, limit)
		case followers:
			ids, next, err = h.svc.Followers(c.Request.Context(), userID, cursor, limit)
		}
		if err != nil {
			httpx.WriteError(c, toHTTPError(err))
			return
		}

		users, err := h.users.GetMany(c.Request.Context(), ids)
		if err != nil {
			httpx.WriteError(c, err)
			return
		}
		resp := listResponse{Users: make([]user.Profile, len(users)), NextCursor: next}
		for i, u := range users {
			resp.Users[i] = user.ToProfile(u)
		}
		c.JSON(http.StatusOK, resp)
	}
}

// pageParams 解析游标与每页条数。
func pageParams(c *gin.Context) (cursor string, limit int, err error) {
	cursor = c.Query("cursor")
	limit = defaultPageSize
	if v := c.Query("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 || limit > maxPageSize {
			return "", 0, errors.New("limit must be between 1 and 50")
		}
	}
	return cursor, limit, nil
}

// pathID 解析路径中的用户 ID，失败时写出 400 并返回 false。
func pathID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, "user id must be a positive integer"))
		return 0, false
	}
	return id, true
}

// toHTTPError 把业务错误转换成 HTTP 错误；不认识的错误原样返回，由 WriteError 按内部错误处理。
func toHTTPError(err error) error {
	switch {
	case errors.Is(err, ErrFollowSelf), errors.Is(err, errBadCursor):
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrTooManyRequests):
		// 操作太频繁
		return httpx.NewError(http.StatusTooManyRequests, httpx.CodeTooManyRequests, err.Error())
	case errors.Is(err, user.ErrUserNotFound):
		// 被关注的用户不存在
		return httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, err.Error())
	default:
		return err
	}
}
