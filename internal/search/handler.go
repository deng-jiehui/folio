package search

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
)

// Handler 把搜索暴露为 HTTP 接口。
type Handler struct {
	svc *Service
}

// NewHandler 创建搜索的 HTTP handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes 在 api 路由组下注册接口。
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, optionalAuth gin.HandlerFunc) {
	api.GET("/feed/latest", optionalAuth, h.latest)
	api.GET("/feed/tags", h.activeTags)
	api.GET("/search", optionalAuth, h.search)
	api.GET("/search/suggest", h.suggest)
}

func (h *Handler) activeTags(c *gin.Context) {
	tags, err := h.svc.ActiveTags(c.Request.Context())
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tags": tags})
}

func (h *Handler) latest(c *gin.Context) {
	h.list(c, "", c.Query("tag"))
}

// search 按关键词搜索或按标签浏览笔记，q 和 tag 至少传一个。
func (h *Handler) search(c *gin.Context) {
	q, tag := strings.TrimSpace(c.Query("q")), c.Query("tag")
	if q == "" && tag == "" {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, "q or tag is required"))
		return
	}
	h.list(c, q, tag)
}

func (h *Handler) list(c *gin.Context, q, tag string) {
	if utf8.RuneCountInString(tag) > 20 {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, "tag must be at most 20 characters"))
		return
	}
	if utf8.RuneCountInString(q) > 500 {
		httpx.WriteError(c, httpx.NewError(400, httpx.CodeInvalidArgument, "搜索内容最多 500 字"))
		return
	}
	c.Header("Cache-Control", "no-store")
	page, err := h.svc.searchPage(c.Request.Context(), httpx.OptionalUserID(c), q, tag, c.Query("cursor"), c.GetHeader("X-Search-Request"))
	if err != nil {
		if errors.Is(err, errBadCursor) {
			err = httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
		}
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

type suggestResponse struct {
	Titles []string `json:"titles"`
}

// suggest 返回标题联想：?prefix= 输入框中的前缀（必填）。
func (h *Handler) suggest(c *gin.Context) {
	prefix := c.Query("prefix")
	if prefix == "" || utf8.RuneCountInString(prefix) > 500 {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, "prefix is required"))
		return
	}
	titles, err := h.svc.Suggest(c.Request.Context(), prefix)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, suggestResponse{Titles: titles})
}
