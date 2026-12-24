package user

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// 注册验证码的规则。
const (
	codeTTL         = 5 * time.Minute  // 验证码有效期
	codeCooldown    = 60 * time.Second // 同一账号两次发送的最小间隔
	codeDailyLimit  = 10               // 同一账号 24 小时内最多发送几次
	codeMaxAttempts = 5                // 同一个验证码最多输错几次
)

var (
	//go:embed send_code.lua
	sendCodeLua    string
	sendCodeScript = redis.NewScript(sendCodeLua)

	//go:embed verify_code.lua
	verifyCodeLua    string
	verifyCodeScript = redis.NewScript(verifyCodeLua)
)

// codeKeys 返回一个账号的验证码相关 key。
// 花括号是 Redis Cluster 的 hash tag：三个 key 落在同一个槽位，才能在一个 Lua 脚本里同时操作。
func codeKeys(account string) (code, cooldown, daily string) {
	return "auth:code:{" + account + "}",
		"auth:code_cooldown:{" + account + "}",
		"auth:code_daily:{" + account + "}"
}

// saveCode 为 account 写入新的验证码。冷却中返回 ErrCodeCooldown，达到上限返回 ErrCodeDailyLimit。
func saveCode(ctx context.Context, rdb *redis.Client, account, code string) error {
	codeKey, cooldownKey, dailyKey := codeKeys(account)
	result, err := sendCodeScript.Run(ctx, rdb,
		[]string{codeKey, cooldownKey, dailyKey},
		code, int(codeTTL.Seconds()), int(codeCooldown.Seconds()), codeDailyLimit,
	).Int()
	if err != nil {
		return fmt.Errorf("save verification code: %w", err)
	}

	switch result {
	case 1:
		// 已写入
		return nil
	case 0:
		// 上一次发送还在冷却期
		return ErrCodeCooldown
	case -1:
		// 24 小时内发送次数已用完
		return ErrCodeDailyLimit
	default:
		return fmt.Errorf("send_code.lua returned unexpected %d", result)
	}
}

// verifyCode 校验 account 的验证码，正确时返回 nil，并且验证码随即失效。
func verifyCode(ctx context.Context, rdb *redis.Client, account, input string) error {
	codeKey, _, _ := codeKeys(account)
	result, err := verifyCodeScript.Run(ctx, rdb, []string{codeKey}, input, codeMaxAttempts).Int()
	if err != nil {
		return fmt.Errorf("verify verification code: %w", err)
	}

	switch result {
	case 1:
		// 正确
		return nil
	case 0:
		// 错误，但还能再试
		return ErrCodeWrong
	case -1:
		// 没发过、已过期或已被使用
		return ErrCodeExpired
	case -2:
		// 这一次输错后次数用完，验证码已作废
		return ErrCodeAttemptsExceeded
	default:
		return fmt.Errorf("verify_code.lua returned unexpected %d", result)
	}
}
