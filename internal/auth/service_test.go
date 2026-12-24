package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// 查不到全端下线的时间（Redis 不可用）时拒绝，并且错误不是 ErrInvalidToken：
// 中间件据此返回 503，而不是让客户端以为令牌失效。
func TestVerifyAccessRejectsWhenRedisDown(t *testing.T) {
	key := testKey(t)
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 100 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	svc := &Service{privateKey: key, publicKey: &key.PublicKey, rdb: rdb}

	signed, err := signToken(key, typeAccess, 42, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.VerifyAccess(context.Background(), signed.value)
	if err == nil || errors.Is(err, ErrInvalidToken) {
		t.Fatalf("VerifyAccess err = %v; want a non-ErrInvalidToken error", err)
	}
}
