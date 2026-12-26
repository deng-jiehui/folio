package answer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"folio/internal/httpx"
	"folio/internal/idgen"
	"folio/internal/ratelimit"
)

func (s *Service) RegisterRoutes(api *gin.RouterGroup, optional gin.HandlerFunc) {
	api.POST("/search/answer", optional, s.handle)
}

var validRequest = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,80}$`)

func parseQuestion(r io.Reader) (Question, bool) {
	var q Question
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF {
		return q, false
	}
	q.Question = strings.TrimSpace(q.Question)
	q.FollowUp = strings.TrimSpace(q.FollowUp)
	q.Tag = strings.TrimSpace(q.Tag)
	if len(q.Continuation) > 24<<10 || q.Continuation != "" && q.FollowUp == "" {
		return q, false
	}
	if q.RequestID == "" {
		id, err := idgen.New()
		if err != nil {
			return q, false
		}
		q.RequestID = id.String()
	}
	return q, q.Question != "" && utf8.RuneCountInString(q.Question) <= 500 && utf8.RuneCountInString(q.Tag) <= 20 && utf8.RuneCountInString(q.FollowUp) <= 300 && validRequest.MatchString(q.RequestID)
}

func (s *Service) handle(c *gin.Context) {
	q, ok := parseQuestion(http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10))
	if !ok {
		httpx.WriteError(c, httpx.NewError(400, httpx.CodeInvalidArgument, "请输入 1 至 500 字的问题，追问不超过 300 字"))
		return
	}
	busy := func() {
		c.Header("Retry-After", "2")
		httpx.WriteError(c, httpx.NewError(429, httpx.CodeTooManyRequests, "解答请求较多，请稍后重试。"))
	}
	ctx := c.Request.Context()
	q.viewer = httpx.OptionalUserID(c)
	if s.redis != nil && s.options.Mode != "off" {
		who := "ip:" + c.RemoteIP()
		if id := q.viewer; id > 0 {
			who = "user:" + strconv.FormatUint(id, 10)
		}
		limited, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
		rate := s.options.Rate
		allowed, err := ratelimit.Allow(limited, s.redis, "answer:"+who, ratelimit.Rule{Capacity: max(5, rate*3), Rate: float64(rate)})
		cancel()
		if err != nil {
			httpx.WriteError(c, httpx.NewError(503, httpx.CodeUnavailable, "社区解答暂不可用，仍可浏览帖子。"))
			return
		}
		if !allowed {
			busy()
			return
		}
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		busy()
		return
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Accel-Buffering", "no")
	c.Header("X-Content-Type-Options", "nosniff")
	controller := http.NewResponseController(c.Writer)
	s.Run(ctx, q, func(e Event) error {
		data, err := json.Marshal(e)
		if err != nil {
			return err
		}
		_ = controller.SetWriteDeadline(time.Now().Add(2 * time.Second))
		defer controller.SetWriteDeadline(time.Time{})
		if _, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", e.Name, data); err != nil {
			return err
		}
		return controller.Flush()
	})
}
