// Package ratelimit 提供基于 Redis 的令牌桶限流，多个 api 实例共享同一个桶。
package ratelimit

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/redis/go-redis/v9"
)

var (
	//go:embed token_bucket.lua
	tokenBucketLua    string
	tokenBucketScript = redis.NewScript(tokenBucketLua)
)

// Rule 是一条限流规则：最多突发 Capacity 次，长期平均每秒 Rate 次。
type Rule struct {
	Capacity int
	Rate     float64
}

// Allow 判断 key 对应的桶是否还有令牌，有则消耗一个并返回 true。
func Allow(ctx context.Context, rdb *redis.Client, key string, rule Rule) (bool, error) {
	allowed, err := tokenBucketScript.Run(ctx, rdb, []string{"rl:" + key}, rule.Capacity, rule.Rate).Int()
	if err != nil {
		return false, fmt.Errorf("rate limit %s: %w", key, err)
	}
	return allowed == 1, nil
}
