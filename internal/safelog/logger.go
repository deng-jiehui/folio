// Package safelog 统一业务进程日志中的敏感字段边界。
package safelog

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// New 保留路由、错误类别和跟踪编号，不将依赖错误的完整 URL、请求内容或认证材料写到日志。
func New(w io.Writer) *slog.Logger {
	options := &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if err, ok := a.Value.Any().(error); ok {
			return slog.String("error_type", fmt.Sprintf("%T", err))
		}
		switch strings.ToLower(a.Key) {
		case "err", "error", "prompt", "messages", "question", "body", "content", "title", "payload", "reason", "url", "upload_url", "content_url", "password", "token", "access_token", "refresh_token", "api_key", "cookie", "authorization", "code", "email", "account":
			return slog.Attr{}
		}
		return a
	}}
	return slog.New(slog.NewTextHandler(w, options))
}
