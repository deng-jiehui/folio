package feed

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/idgen"
)

// Handler 把 Feed 暴露为 HTTP 接口。
type Handler struct {
	svc *Service
}

// NewHandler 创建 Feed 的 HTTP handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// RegisterRoutes 在 api 路由组下注册接口。
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, requireAuth, optionalAuth gin.HandlerFunc) {
	api.GET("/feed/hot", optionalAuth, h.hot)
	api.GET("/users/me/recently-viewed", requireAuth, h.recent)
	api.GET("/users/:id/posts", optionalAuth, h.authorPublicPosts)
	api.GET("/users/me/posts", requireAuth, h.myPosts)
	api.GET("/users/me/drafts", requireAuth, h.myDrafts)
	api.GET("/users/me/trash", requireAuth, h.myTrash)
	api.GET("/users/me/favorites", requireAuth, h.myFavorites)
	api.GET("/posts/cards", optionalAuth, h.cards)
}

// RegisterInternalRoutes 注册用于索引回灌的公开笔记枚举接口。
func (h *Handler) RegisterInternalRoutes(internal *gin.RouterGroup) {
	internal.GET("/posts", h.catalog)
}

func (h *Handler) catalog(c *gin.Context) {
	page, err := h.svc.PublicCatalog(c.Request.Context(), c.Query("cursor"))
	writePage(c, page, err)
}

func (h *Handler) hot(c *gin.Context) {
	page, err := h.svc.Hot(c.Request.Context(), httpx.OptionalUserID(c), c.Query("cursor"))
	writePage(c, page, err)
}

func (h *Handler) recent(c *gin.Context) {
	page, err := h.svc.Recent(c.Request.Context(), httpx.UserID(c))
	writePage(c, page, err)
}

func writePage(c *gin.Context, page Page, err error) {
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *Handler) authorPublicPosts(c *gin.Context) {
	authorID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || authorID == 0 {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, "user id must be a positive integer"))
		return
	}
	page, err := h.svc.AuthorPublicPosts(c.Request.Context(), authorID, httpx.OptionalUserID(c), c.Query("cursor"))
	writePage(c, page, err)
}

func (h *Handler) myTrash(c *gin.Context) {
	page, err := h.svc.MyTrash(c.Request.Context(), httpx.UserID(c), c.Query("cursor"))
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *Handler) myDrafts(c *gin.Context) {
	page, err := h.svc.MyDrafts(c.Request.Context(), httpx.UserID(c), c.Query("cursor"))
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, page)
}

// myPosts 返回当前用户已发布的笔记。
func (h *Handler) myPosts(c *gin.Context) {
	page, err := h.svc.MyPosts(c.Request.Context(), httpx.UserID(c), c.Query("cursor"))
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, page)
}

// myFavorites 返回当前用户收藏的笔记。
func (h *Handler) myFavorites(c *gin.Context) {
	page, err := h.svc.MyFavorites(c.Request.Context(), httpx.UserID(c), c.Query("cursor"))
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, page)
}

// maxCardIDs 是一次批量读取卡片的笔记数上限。
const maxCardIDs = 50

// cards 批量返回笔记的卡片（?ids=1,2,3），顺序与 ids 相同；不存在或不可见的笔记不出现在结果中。
// 返回 {"items": [...]}，条目与 Feed 相同。供上层应用（如 Quill）按 ID 取笔记的展示信息，
// 可见性的规则只在 Folio 里实现一份。
func (h *Handler) cards(c *gin.Context) {
	ids, err := parseIDs(c.Query("ids"))
	if err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error()))
		return
	}
	items, err := h.svc.Items(c.Request.Context(), httpx.OptionalUserID(c), ids)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// parseIDs 解析逗号分隔的笔记 ID，至少 1 个、最多 maxCardIDs 个。
func parseIDs(raw string) ([]idgen.ID, error) {
	if raw == "" {
		return nil, errors.New("ids is required")
	}
	parts := strings.Split(raw, ",")
	if len(parts) > maxCardIDs {
		return nil, fmt.Errorf("at most %d ids", maxCardIDs)
	}
	ids := make([]idgen.ID, len(parts))
	for i, p := range parts {
		id, err := idgen.Parse(strings.TrimSpace(p))
		if err != nil {
			return nil, fmt.Errorf("bad id %q", p)
		}
		ids[i] = id
	}
	return ids, nil
}

func toHTTPError(err error) error {
	if errors.Is(err, errHotExpired) {
		return httpx.NewError(http.StatusGone, httpx.CodeInvalidArgument, err.Error())
	}
	if errors.Is(err, errHotUnavailable) {
		return httpx.NewError(http.StatusServiceUnavailable, "hot_feed_unavailable", err.Error())
	}
	if errors.Is(err, errBadCursor) {
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	}
	return err
}
