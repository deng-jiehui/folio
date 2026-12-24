package ratelimit

import (
	"context"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// 集成测试连接 make deps-up 启动的 Redis，以 FOLIO_INTEGRATION=1 门控。
func TestTokenBucket(t *testing.T) {
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	defer func() { _ = rdb.Close() }()
	ctx := context.Background()
	key := "it:" + strconv.FormatUint(rand.Uint64(), 36)
	rule := Rule{Capacity: 3, Rate: 2}

	allow := func() bool {
		ok, err := Allow(ctx, rdb, key, rule)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	// 新桶是满的：可以连续突发 3 次，第 4 次被拒绝
	for i := 1; i <= 3; i++ {
		if !allow() {
			t.Fatalf("request %d rejected, want allowed", i)
		}
	}
	if allow() {
		t.Fatal("request 4 allowed, want rejected")
	}

	// 每秒补 2 个：等 600 毫秒后至少补回 1 个
	time.Sleep(600 * time.Millisecond)
	if !allow() {
		t.Fatal("request after refill rejected, want allowed")
	}
}
