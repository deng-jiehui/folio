package auth

import "errors"

// 业务错误。handler 与中间件把它们都转换成 401。
var (
	// ErrInvalidToken 表示令牌无法通过校验（格式、签名、过期、类型等），或 refresh token 已被登出。
	ErrInvalidToken = errors.New("invalid or expired token")
	// ErrRefreshReused 表示一个已经轮换掉的 refresh token 又被使用了，令牌可能已经泄露，该用户已被全端下线。
	ErrRefreshReused = errors.New("refresh token reused, all sessions revoked, please log in again")
)
