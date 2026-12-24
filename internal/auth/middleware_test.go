package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// Redis 不可用时：令牌无效仍返回 401；令牌有效但无法确认是否已被全端下线，返回 503。
func TestRequireAuthWhenRedisDown(t *testing.T) {
	gin.SetMode(gin.TestMode)
	key := testKey(t)
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 100 * time.Millisecond, MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	svc := &Service{privateKey: key, publicKey: &key.PublicKey, rdb: rdb}

	r := gin.New()
	r.GET("/me", RequireAuth(svc), func(c *gin.Context) { c.Status(http.StatusOK) })

	signed, err := signToken(key, typeAccess, 42, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		token string
		want  int
	}{
		{"valid token", signed.value, http.StatusServiceUnavailable},
		{"invalid token", "not-a-jwt", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/me", nil)
			req.Header.Set("Authorization", "Bearer "+tt.token)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}
