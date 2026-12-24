package post

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"folio/internal/httpx"
	"folio/internal/idgen"
	"folio/internal/ratelimit"
	"folio/internal/user"
)

// Handler 把笔记模块的业务暴露为 HTTP 接口。
type Handler struct {
	svc    *Service
	users  *user.Service
	rdb    *redis.Client
	flight singleflight.Group
}

// NewHandler 创建笔记模块的 HTTP handler。users 用于在详情中带上作者资料。
func NewHandler(svc *Service, users *user.Service, rdb *redis.Client) *Handler {
	return &Handler{svc: svc, users: users, rdb: rdb}
}

// RegisterRoutes 在 api 路由组下注册笔记接口。
// requireAuth 挂在只有作者能调用的接口上；optionalAuth 挂在详情上（作者能看到自己的草稿）。
func (h *Handler) RegisterRoutes(api *gin.RouterGroup, requireAuth, optionalAuth gin.HandlerFunc) {
	api.POST("/posts", requireAuth, h.createDraft)
	api.POST("/posts/:id/uploads", requireAuth, h.presignUpload)
	api.PUT("/posts/:id/images", requireAuth, h.confirmImage)
	api.GET("/posts/:id/images/:name", optionalAuth, h.image)
	api.GET("/posts/:id/edit", requireAuth, h.edit)
	api.POST("/posts/:id/edit/publish", requireAuth, h.publishEdit)
	api.DELETE("/posts/:id/edit", requireAuth, h.discardEdit)
	api.PATCH("/posts/:id", requireAuth, h.update)
	api.POST("/posts/:id/publish", requireAuth, h.publish)
	api.POST("/posts/:id/restore", requireAuth, h.trashAction)
	api.DELETE("/posts/:id/permanent", requireAuth, h.trashAction)
	api.DELETE("/posts/:id", requireAuth, h.delete)
	api.GET("/posts/:id", optionalAuth, h.get)
}

type postFields struct {
	ID          idgen.ID     `json:"id"`
	Author      user.Profile `json:"author"`
	Status      string       `json:"status"`
	Visibility  string       `json:"visibility,omitempty"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Tags        []string     `json:"tags"`
	CoverURL    string       `json:"cover_url"`
	CreatedAt   time.Time    `json:"created_at"`
	PublishedAt *time.Time   `json:"published_at"`
}

// PostResponse 在笔记信息之外按请求附上临时下载地址，编辑版本只返回给作者。
type PostResponse struct {
	postFields
	ContentURL  string `json:"content_url"`
	EditVersion uint64 `json:"edit_version,omitempty"`
	*Counts
}

// respond 写出笔记，并带上作者的公开资料。
func (h *Handler) respond(c *gin.Context, status int, p *Post) {
	detail, err := h.buildResponse(c.Request.Context(), p)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	detail.EditVersion = p.EditVersion
	c.Header("Cache-Control", "private, no-store")
	c.JSON(status, detail)
}

func (h *Handler) buildResponse(ctx context.Context, p *Post) (*PostResponse, error) {
	author, err := h.users.Get(ctx, p.AuthorID)
	if err != nil {
		return nil, err
	}
	detail := &PostResponse{postFields: fieldsFromPost(p, user.ToProfile(author))}
	detail.ContentURL, err = h.svc.storage.presignGet(ctx, p.ContentKey)
	return detail, err
}

func fieldsFromPost(p *Post, author user.Profile) postFields {
	return postFields{
		ID:          p.ID,
		Author:      author,
		Status:      p.Status,
		Visibility:  p.Visibility,
		Title:       p.Title,
		Description: p.Description,
		Tags:        p.Tags,
		CoverURL:    p.CoverURL,
		CreatedAt:   p.CreatedAt,
		PublishedAt: p.PublishedAt,
	}
}

type createDraftResponse struct {
	ID          idgen.ID `json:"id"`
	EditVersion uint64   `json:"edit_version"`
}

// createDraft 创建空草稿，返回笔记 ID。
func (h *Handler) createDraft(c *gin.Context) {
	id, err := h.svc.CreateDraft(c.Request.Context(), httpx.UserID(c))
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(http.StatusCreated, createDraftResponse{ID: id, EditVersion: firstDraftVersion})
}

type presignUploadRequest struct {
	Kind        string `json:"kind" binding:"required,oneof=content image"`
	ContentType string `json:"content_type" binding:"required"`
}

type presignUploadResponse struct {
	ObjectKey string    `json:"object_key"`
	UploadURL string    `json:"upload_url"`
	ImageURL  string    `json:"image_url,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

var uploadLimit = ratelimit.Rule{Capacity: 20, Rate: 2}

// presignUpload 返回预签名上传 URL。
func (h *Handler) presignUpload(c *gin.Context) {
	postID, ok := ParsePathID(c)
	if !ok {
		return
	}
	var req presignUploadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}

	ctx, userID := c.Request.Context(), httpx.UserID(c)
	allowed, err := ratelimit.Allow(ctx, h.rdb, "post-upload:"+strconv.FormatUint(userID, 10), uploadLimit)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	if !allowed {
		c.Writer.Header().Set("Retry-After", "1")
		httpx.WriteError(c, httpx.NewError(http.StatusTooManyRequests, httpx.CodeTooManyRequests, "too many upload address requests, slow down"))
		return
	}

	up, err := h.svc.PresignUpload(ctx, userID, postID, uploadKind(req.Kind), req.ContentType)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(http.StatusOK, presignUploadResponse(up))
}

type updateRequest struct {
	ObjectKey   *string   `json:"object_key"`
	Title       *string   `json:"title" binding:"omitempty,max=128"`
	Description *string   `json:"description" binding:"omitempty,max=256"`
	Tags        *[]string `json:"tags" binding:"omitempty,max=5,dive,min=1,max=20"`
	CoverURL    *string   `json:"cover_url" binding:"omitempty,max=512"`
	Visibility  *string   `json:"visibility" binding:"omitempty,oneof=public private"`
	EditVersion uint64    `json:"edit_version"`
}

// update 保存草稿或单独调整已发布笔记的可见性。
func (h *Handler) update(c *gin.Context) {
	postID, ok := ParsePathID(c)
	if !ok {
		return
	}
	var req updateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}

	upd := DraftUpdate{
		Title: req.Title, Description: req.Description, Tags: req.Tags,
		CoverURL: req.CoverURL, ObjectKey: req.ObjectKey, EditVersion: req.EditVersion,
	}
	ctx, author := c.Request.Context(), httpx.UserID(c)
	var p *Post
	var err error
	if req.Visibility != nil {
		if upd.ObjectKey != nil || upd.hasMetadata() {
			httpx.WriteError(c, invalidArgument(ErrMixedVisibility))
			return
		}
		p, err = h.svc.SetVisibility(ctx, author, postID, *req.Visibility)
	} else {
		if req.EditVersion == 0 {
			httpx.WriteError(c, invalidArgument(errors.New("edit_version is required for content changes")))
			return
		}
		p, err = h.svc.SaveDraft(ctx, author, postID, upd)
	}
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	h.respond(c, http.StatusOK, p)
}

func (h *Handler) edit(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	p, err := h.svc.Edit(c.Request.Context(), httpx.UserID(c), id)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	h.respond(c, http.StatusOK, p)
}

func (h *Handler) publishEdit(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	var req struct {
		Version uint64 `json:"edit_version" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}
	p, err := h.svc.PublishEdit(c.Request.Context(), httpx.UserID(c), id, req.Version)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	h.respond(c, http.StatusOK, p)
}

func (h *Handler) discardEdit(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	version, err := strconv.ParseUint(c.Query("edit_version"), 10, 64)
	if err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}
	if err := h.svc.DiscardEdit(c.Request.Context(), httpx.UserID(c), id, version); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) confirmImage(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	var req struct {
		ObjectKey string `json:"object_key" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), confirmTimeout)
	defer cancel()
	if _, err := h.svc.editablePost(ctx, httpx.UserID(c), id); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	if !validKey(req.ObjectKey, id, kindImage) {
		httpx.WriteError(c, toHTTPError(ErrObjectKeyMismatch))
		return
	}
	if err := h.svc.storage.confirmImage(ctx, req.ObjectKey); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) image(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	name := c.Param("name")
	key := "posts/" + id.String() + "/" + name
	if !validKey(key, id, kindImage) {
		httpx.WriteError(c, toHTTPError(ErrPostNotFound))
		return
	}
	ctx, viewer := c.Request.Context(), httpx.OptionalUserID(c)
	if err := h.checkImage(ctx, viewer, id, name); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	u, err := h.svc.storage.presignGet(ctx, key)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Redirect(http.StatusTemporaryRedirect, u)
}

// checkImage 检查当前读者能否查看这篇笔记的图片，作者还可以预览自己的图片。
func (h *Handler) checkImage(ctx context.Context, viewer uint64, id idgen.ID, name string) error {
	d, err := h.cachedPublic(ctx, viewer, id)
	if err != nil {
		return err
	}
	if d != nil {
		return nil
	}
	_, err = h.svc.Get(ctx, viewer, id)
	return err
}

// publish 发布草稿。
func (h *Handler) publish(c *gin.Context) {
	postID, ok := ParsePathID(c)
	if !ok {
		return
	}
	var req struct {
		Visibility string `json:"visibility" binding:"required,oneof=public private"`
		Version    uint64 `json:"edit_version" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, invalidArgument(err))
		return
	}
	p, err := h.svc.Publish(c.Request.Context(), httpx.UserID(c), postID, req.Visibility, req.Version)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	h.respond(c, http.StatusOK, p)
}

func (h *Handler) trashAction(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	version, err := strconv.ParseUint(c.Query("edit_version"), 10, 64)
	if err != nil || version == 0 {
		httpx.WriteError(c, invalidArgument(errors.New("edit_version is required")))
		return
	}
	action := h.svc.Restore
	if c.Request.Method == http.MethodDelete {
		action = h.svc.Purge
	}
	if err := action(c.Request.Context(), httpx.UserID(c), id, version); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.Status(http.StatusNoContent)
}

// delete 删除笔记。
func (h *Handler) delete(c *gin.Context) {
	postID, ok := ParsePathID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), httpx.UserID(c), postID); err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.Status(http.StatusNoContent)
}

// get 返回笔记详情。
func (h *Handler) get(c *gin.Context) {
	postID, ok := ParsePathID(c)
	if !ok {
		return
	}
	ctx, viewer := c.Request.Context(), httpx.OptionalUserID(c)
	detail, err := h.detail(ctx, viewer, postID)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	if viewer != 0 && detail.Status == statusPublished {
		if err := RecordView(ctx, h.rdb, viewer, postID); err != nil {
			slog.WarnContext(ctx, "record recent view failed", "post_id", postID, "err", err)
		}
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, detail)
}

// RegisterInternalRoutes 注册内部回查接口。
func (h *Handler) RegisterInternalRoutes(internal *gin.RouterGroup) {
	internal.GET("/posts/:id", h.getSource)
}

// sourceResponse 是笔记当前的状态。只有对公众可见的笔记才会返回。
type sourceResponse struct {
	ID         idgen.ID `json:"id"`
	Title      string   `json:"title"`
	ContentURL string   `json:"content_url"`
}

// getSource 返回一篇已发布、公开的笔记当前的状态：直接读数据库，不经详情缓存；不可见时返回 404。
//
// 下游按消息回查时，详情缓存可能尚未失效。
func (h *Handler) getSource(c *gin.Context) {
	postID, ok := ParsePathID(c)
	if !ok {
		return
	}
	posts, err := h.svc.PublicPosts(c.Request.Context(), []idgen.ID{postID})
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	p, found := posts[postID]
	if !found {
		httpx.WriteError(c, toHTTPError(ErrPostNotFound))
		return
	}
	u, err := h.svc.storage.presignGet(c.Request.Context(), p.ContentKey)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, sourceResponse{ID: p.ID, Title: p.Title, ContentURL: u})
}

// ParsePathID 解析路径中的笔记 ID，格式错误时返回 HTTP 400。
func ParsePathID(c *gin.Context) (idgen.ID, bool) {
	id, err := idgen.Parse(c.Param("id"))
	if err != nil {
		httpx.WriteError(c, httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, "post id must be a UUIDv7"))
		return idgen.ID{}, false
	}
	return id, true
}

func invalidArgument(err error) error {
	return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
}

// toHTTPError 把业务错误转换成 HTTP 错误；不认识的错误原样返回，由 WriteError 按内部错误处理。
func toHTTPError(err error) error {
	switch {
	case errors.Is(err, ErrPostNotFound):
		// 笔记不存在、已删除，或对当前用户不可见
		return httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, err.Error())
	case errors.Is(err, ErrNotAuthor):
		// 不是作者却要修改
		return httpx.NewError(http.StatusForbidden, httpx.CodePermissionDenied, err.Error())
	case errors.Is(err, ErrUnsupportedUpload), errors.Is(err, ErrEmptyDraftUpdate), errors.Is(err, ErrInvalidVisibility), errors.Is(err, ErrInvalidImage):
		// 上传的用途或类型不支持
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrObjectKeyMismatch):
		// 上传路径与笔记或文件类型不符
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrContentNotUploaded):
		// 对象还不存在
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrEditConflict), errors.Is(err, ErrTrashConflict):
		return httpx.NewError(http.StatusConflict, httpx.CodeConflict, err.Error())
	case errors.Is(err, ErrContentTooLarge):
		// 正文超过大小上限
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	case errors.Is(err, ErrNotReadyToPublish):
		// 缺标题或正文就发布
		return httpx.NewError(http.StatusBadRequest, httpx.CodeInvalidArgument, err.Error())
	default:
		return err
	}
}
