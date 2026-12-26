// Package httpx 提供 HTTP 层的公共约定：错误响应格式与通用中间件。
//
// 响应约定：
//   - 成功：HTTP 2xx，body 直接是数据，不再包一层 {code, data}。
//   - 失败：HTTP 状态码表示错误类别，body 是 {"code": "...", "message": "..."}。
//     code 是稳定的字符串，供客户端分支判断；message 给人看，不保证稳定。
package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
)

// 错误码。用到时再新增，并且只在客户端需要据此做不同处理时才新增。
const (
	CodeInvalidArgument             = "invalid_argument"
	CodeUnauthenticated             = "unauthenticated"
	CodePermissionDenied            = "permission_denied"
	CodeNotFound                    = "not_found"
	CodeConflict                    = "conflict"
	CodeTooManyRequests             = "too_many_requests"
	CodeUnavailable                 = "unavailable"
	CodePasswordChangedLogoutFailed = "password_changed_logout_failed"
	CodeInternal                    = "internal"
)

// Error 是可以直接返回给客户端的错误。handler 把业务错误转换成它，再交给 WriteError。
type Error struct {
	Status  int    // HTTP 状态码
	Code    string // 错误码，见上面的常量
	Message string // 给人看的说明
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// NewError 创建一个返回给客户端的错误。
func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// errorBody 是错误响应的 JSON 结构。
type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WriteError 写出错误响应并终止后续 handler。
// err 是 *Error 时按它的状态码与错误码返回；其他错误都视为服务端内部错误：
// 仅记录错误类型，但只给客户端一个笼统的说明，避免泄露内部细节。
func WriteError(c *gin.Context, err error) {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		// 预期内的错误：原样返回
		c.AbortWithStatusJSON(apiErr.Status, errorBody{Code: apiErr.Code, Message: apiErr.Message})
	} else {
		// 预期外的错误：避免输出带查询参数的错误，对外只说「内部错误」
		slog.ErrorContext(c.Request.Context(), "internal error",
			"method", c.Request.Method, "path", c.FullPath(), "error_type", fmt.Sprintf("%T", err))
		c.AbortWithStatusJSON(http.StatusInternalServerError, errorBody{Code: CodeInternal, Message: "internal error"})
	}
}
