package user

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// 第五次尝试时，计数窗口切换为冷却期。密码正确会立即清除计数。
const (
	loginMaxAttempts = 5
	loginWindowTTL   = 5 * time.Minute
	loginLockTTL     = time.Minute
)

var (
	//go:embed login_attempt.lua
	loginAttemptLua    string
	loginAttemptScript = redis.NewScript(loginAttemptLua)
)

// loginAttemptsKey 返回登录和改密共用的尝试计数键。
func loginAttemptsKey(account string) string {
	return "auth:login_attempts:{" + account + "}"
}

// takeLoginAttempt 在核对密码之前为 account 记一次尝试。已被锁定时返回 ErrLoginLocked。
func takeLoginAttempt(ctx context.Context, rdb *redis.Client, account string) error {
	result, err := loginAttemptScript.Run(ctx, rdb,
		[]string{loginAttemptsKey(account)},
		loginMaxAttempts, int(loginWindowTTL.Seconds()), int(loginLockTTL.Seconds()),
	).Int()
	if err != nil {
		return fmt.Errorf("take login attempt: %w", err)
	}

	switch result {
	case 1:
		// 还有机会
		return nil
	case 0:
		// 连续失败次数已用完，锁定中
		return ErrLoginLocked
	default:
		return fmt.Errorf("login_attempt.lua returned unexpected %d", result)
	}
}

// resetLoginAttempts 在登录成功后清除 account 的尝试计数。
func resetLoginAttempts(ctx context.Context, rdb *redis.Client, account string) error {
	if err := rdb.Del(ctx, loginAttemptsKey(account)).Err(); err != nil {
		return fmt.Errorf("reset login attempts: %w", err)
	}
	return nil
}
