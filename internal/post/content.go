package post

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/idgen"
)

// 只向浏览器提供站内读取地址。授权由请求时的登录身份、状态和版本共同决定。
func (s *storage) contentURL(id idgen.ID, key string, revision, editVersion uint64) string {
	if key == "" {
		return ""
	}
	param, version := "revision", revision
	if editVersion > 0 {
		param, version = "edit_version", editVersion
	}
	return fmt.Sprintf("%s/api/v1/posts/%s/content?%s=%d", s.publicBaseURL, id, param, version)
}

func (h *Handler) content(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	privateResponse(c)
	q, err := url.ParseQuery(c.Request.URL.RawQuery)
	edit := q.Has("edit_version")
	name := "revision"
	if edit {
		name = "edit_version"
	}
	version, parseErr := strconv.ParseUint(q.Get(name), 10, 64)
	if err != nil || len(q) != 1 || len(q[name]) != 1 || parseErr != nil || version == 0 {
		httpx.WriteError(c, invalidArgument(errors.New("请指定唯一有效的正文版本")))
		return
	}
	ctx, viewer := c.Request.Context(), httpx.OptionalUserID(c)
	current := func() (*Post, error) {
		if edit {
			if viewer == 0 {
				return nil, ErrPostNotFound
			}
			p, err := h.svc.Edit(ctx, viewer, id)
			if errors.Is(err, ErrNotAuthor) {
				return nil, ErrPostNotFound
			}
			if err == nil && p.EditVersion != version {
				return nil, ErrEditConflict
			}
			return p, err
		}
		p, err := h.svc.Get(ctx, viewer, id)
		if err != nil {
			return nil, err
		}
		if !p.Published() {
			return nil, ErrPostNotFound
		}
		if p.Revision != version {
			return nil, httpx.NewError(409, httpx.CodeConflict, "原文版本已变化，请重新打开")
		}
		return p, nil
	}
	p, err := current()
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	body, err := h.svc.Content(ctx, p)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	latest, err := current()
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	if latest.ContentKey != p.ContentKey {
		httpx.WriteError(c, httpx.NewError(409, httpx.CodeConflict, "原文已更新，请刷新"))
		return
	}
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(body))
}

func privateResponse(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
}

// 与前端的站内图片规则一致。允许旧站点绝对路径与相对路径，不能跨帖子或用部分文件名命中。
var inlineImage = regexp.MustCompile(`!\[[^\]\r\n]*\]\([ \t]*<?(?:https?://[^/\s?#<>]+)?(/api/v1/posts/[a-f0-9-]+/images/[a-z2-7]+\.(?:png|jpg|webp))>?(?:[ \t]+(?:"[^"\r\n]*"|'[^'\r\n]*'))?[ \t]*\)`)

func imagePublished(cover, body, route string) bool {
	if u, err := url.Parse(cover); err == nil && u.Path == route {
		return true
	}
	for _, match := range inlineImage.FindAllStringSubmatch(body, -1) {
		if match[1] == route {
			return true
		}
	}
	return false
}

// 修改稿可以和公开文章共用 ID，但新上传的图片只有在公开版实际引用后访客才可见。
func (h *Handler) imagePost(ctx context.Context, viewer uint64, id idgen.ID, name string) (*Post, error) {
	p, err := h.svc.Get(ctx, viewer, id)
	if err != nil {
		return nil, err
	}
	route := "/api/v1/posts/" + id.String() + "/images/" + name
	if p.isAuthor(viewer) || imagePublished(p.CoverURL, "", route) {
		return p, nil
	}
	body, err := h.svc.Content(ctx, p)
	if err != nil {
		return nil, err
	}
	if !imagePublished("", body, route) {
		return nil, ErrPostNotFound
	}
	return p, nil
}

// 大图读取限制并发，避免无限堆积未完成授权复核的文件。
func (h *Handler) image(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	privateResponse(c)
	name := c.Param("name")
	key := "posts/" + id.String() + "/" + name
	if !validKey(key, id, kindImage) {
		httpx.WriteError(c, toHTTPError(ErrPostNotFound))
		return
	}
	ctx, viewer := c.Request.Context(), httpx.OptionalUserID(c)
	select {
	case h.imageSlots <- struct{}{}:
		defer func() { <-h.imageSlots }()
	case <-ctx.Done():
		return
	}
	p, err := h.imagePost(ctx, viewer, id, name)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	data, err := h.svc.storage.readBounded(ctx, key, maxImageSize)
	if errors.Is(err, ErrContentNotUploaded) {
		err = ErrPostNotFound
	}
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	typ := http.DetectContentType(data)
	if len(data) > maxImageSize || allowedTypes[kindImage][typ] != path.Ext(name) {
		httpx.WriteError(c, toHTTPError(ErrPostNotFound))
		return
	}
	latest, err := h.svc.Get(ctx, viewer, id)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	if latest.Revision != p.Revision || latest.ContentKey != p.ContentKey || latest.CoverURL != p.CoverURL {
		httpx.WriteError(c, toHTTPError(ErrPostNotFound))
		return
	}
	c.Data(http.StatusOK, typ, data)
}
