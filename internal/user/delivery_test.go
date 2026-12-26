package user

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCodeDeliveryIsExplicitAndLocalOnly(t *testing.T) {
	db, rdb := integrationDeps(t)
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	router := gin.New()
	NewHandler(NewService(db, rdb)).RegisterRoutes(router.Group("/api/v1"), func(c *gin.Context) { c.Next() })
	for _, tc := range []struct {
		addr, dev string
		want      int
	}{
		{"127.0.0.1:3501", "", http.StatusServiceUnavailable},
		{"192.0.2.1:3501", "1", http.StatusServiceUnavailable},
		{"127.0.0.1:3501", "1", http.StatusOK},
	} {
		t.Setenv("XNS_LOCAL_CODES", tc.dev)
		email := randomEmail()
		req := httptest.NewRequest("POST", "/api/v1/auth/codes", strings.NewReader(`{"account":"`+email+`"}`))
		req.RemoteAddr = tc.addr
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d want %d", tc.addr, rec.Code, tc.want)
		}
		if strings.Contains(buf.String(), email) || strings.Contains(buf.String(), "code=") {
			t.Error("验证码或邮箱被写入日志")
		}
		if tc.want == 200 {
			var out struct {
				Code string `json:"dev_code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Code != storedCode(t, rdb, email) || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
				t.Error("本机模式未得到可用且禁止缓存的验证码")
			}
		}
	}
}
