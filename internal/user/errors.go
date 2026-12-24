package user

import "errors"

// 业务错误。handler 按它们决定 HTTP 状态码，错误信息直接返回给客户端。
var (
	ErrInvalidAccount       = errors.New("account must be an email address")
	ErrCodeCooldown         = errors.New("verification code was sent recently, try again later")
	ErrCodeDailyLimit       = errors.New("too many verification codes sent in 24 hours")
	ErrCodeWrong            = errors.New("verification code is wrong")
	ErrCodeExpired          = errors.New("verification code is expired or not requested, request a new one")
	ErrCodeAttemptsExceeded = errors.New("too many wrong attempts, request a new verification code")
	ErrAccountTaken         = errors.New("account is already registered")
	ErrPasswordTooLong      = errors.New("password must be at most 72 bytes")
	ErrLoginPassword        = errors.New("incorrect password")
	ErrLoginLocked          = errors.New("too many password attempts, try again later")
	ErrWrongPassword        = errors.New("current password is wrong")
	ErrUserNotFound         = errors.New("user not found")
)
