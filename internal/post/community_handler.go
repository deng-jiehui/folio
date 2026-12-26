package post

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/passage"
	"folio/internal/ratelimit"
)

// passages 提供与索引同源的段落，旧引用不能跳到新版同一行。
func (h *Handler) passages(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	ctx, viewer := c.Request.Context(), httpx.OptionalUserID(c)
	p, err := h.svc.Get(ctx, viewer, id)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	if !p.Published() {
		httpx.WriteError(c, toHTTPError(ErrPostNotFound))
		return
	}
	if rev := c.Query("revision"); rev != "" && rev != strconv.FormatUint(p.Revision, 10) {
		httpx.WriteError(c, httpx.NewError(http.StatusConflict, httpx.CodeConflict, "原文已更新，引用版本失效"))
		return
	}
	body, err := h.svc.Content(ctx, p)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	current, err := h.svc.Get(ctx, viewer, id)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	if current.Revision != p.Revision || current.ContentKey != p.ContentKey {
		httpx.WriteError(c, httpx.NewError(http.StatusConflict, httpx.CodeConflict, "原文已更新，请刷新"))
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(200, gin.H{"blocks": passage.Split(body), "revision": p.Revision, "title": current.Title})
}

func communityCursor(c *gin.Context) (uint64, bool) {
	n, err := strconv.ParseUint(c.DefaultQuery("cursor", "0"), 10, 64)
	if err != nil {
		httpx.WriteError(c, invalidArgument(errors.New("无效游标")))
		return 0, false
	}
	return n, true
}

func (h *Handler) comments(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	cursor, ok := communityCursor(c)
	if !ok {
		return
	}
	rows, err := h.svc.listComments(c.Request.Context(), id, cursor)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	next := ""
	if len(rows) > discussionSize {
		rows = rows[:discussionSize]
		next = strconv.FormatUint(rows[len(rows)-1].ID, 10)
	}
	c.JSON(200, gin.H{"items": rows, "next_cursor": next})
}

func (h *Handler) discussionWrite(c *gin.Context, req any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(req); err != nil {
		httpx.WriteError(c, invalidArgument(errors.New("请求字段有误")))
		return false
	}
	key := "discussion:" + strconv.FormatUint(httpx.UserID(c), 10)
	allowed, err := ratelimit.Allow(c.Request.Context(), h.rdb, key, ratelimit.Rule{Capacity: 20, Rate: 2})
	if err != nil {
		httpx.WriteError(c, err)
		return false
	}
	if !allowed {
		httpx.WriteError(c, httpx.NewError(429, httpx.CodeTooManyRequests, "操作过快，请稍后再试"))
		return false
	}
	return true
}

func (h *Handler) comment(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	var req struct {
		Body   string `json:"body"`
		Parent uint64 `json:"parent_id"`
	}
	if !h.discussionWrite(c, &req) {
		return
	}
	key, err := h.svc.addComment(c.Request.Context(), id, httpx.UserID(c), req.Parent, req.Body)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(201, gin.H{"id": key})
}

type moderationRequest struct {
	Comment uint64 `json:"comment_id"`
	Reason  string `json:"reason"`
	Action  string `json:"action"`
}

func (h *Handler) report(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	var req moderationRequest
	if !h.discussionWrite(c, &req) {
		return
	}
	err := h.svc.addReport(c.Request.Context(), id, httpx.UserID(c), req.Comment, req.Reason)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(201, gin.H{"received": true})
}

func (h *Handler) moderate(c *gin.Context) {
	id, ok := ParsePathID(c)
	if !ok {
		return
	}
	var req moderationRequest
	if !h.discussionWrite(c, &req) {
		return
	}
	err := h.svc.moderate(c.Request.Context(), id, httpx.UserID(c), req.Comment, req.Action, req.Reason)
	if err != nil {
		httpx.WriteError(c, toHTTPError(err))
		return
	}
	c.JSON(200, gin.H{"hidden": req.Action == "hide"})
}

func (h *Handler) reports(c *gin.Context) {
	cursor, ok := communityCursor(c)
	if !ok {
		return
	}
	rows, err := h.svc.listReports(c.Request.Context(), httpx.UserID(c), cursor, c.Query("scope") == "hidden")
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	next := ""
	if len(rows) > discussionSize {
		rows = rows[:discussionSize]
		next = strconv.FormatUint(rows[len(rows)-1].ID, 10)
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(200, gin.H{"items": rows, "next_cursor": next})
}

func (h *Handler) moderator(c *gin.Context) {
	ok, err := h.svc.isModerator(c.Request.Context(), httpx.UserID(c))
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	c.JSON(200, gin.H{"moderator": ok})
}
