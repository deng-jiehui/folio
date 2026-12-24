package httpx

import "github.com/gin-gonic/gin"

// userIDKey 是当前登录用户 ID 在 gin.Context 中的键。
// 放在 httpx 而不是 auth 包里：业务模块只需要读出用户 ID，不必依赖 auth 包。
const userIDKey = "folio.user_id"

// SetUserID 由鉴权中间件在校验 access token 后调用。
func SetUserID(c *gin.Context, id uint64) {
	c.Set(userIDKey, id)
}

// UserID 返回当前登录用户的 ID。只能在挂了 RequireAuth 的路由里调用。
func UserID(c *gin.Context) uint64 {
	return c.MustGet(userIDKey).(uint64)
}

// OptionalUserID 返回当前登录用户的 ID，未登录时返回 0。用于挂了 OptionalAuth 的路由。
func OptionalUserID(c *gin.Context) uint64 {
	id, _ := c.Get(userIDKey)
	uid, _ := id.(uint64)
	return uid
}
