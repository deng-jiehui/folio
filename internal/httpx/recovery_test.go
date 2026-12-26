package httpx

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRecoveryDoesNotDumpQuestionOrSecrets(t *testing.T) {
	var out bytes.Buffer
	previous := gin.DefaultErrorWriter
	gin.DefaultErrorWriter = &out
	t.Cleanup(func() { gin.DefaultErrorWriter = previous })
	router := gin.New()
	router.Use(Recovery(), RequestLogger())
	router.GET("/search", func(c *gin.Context) { panic("private-error") })
	req := httptest.NewRequest("GET", "/search?q=secret-body", nil)
	req.Header.Set("Cookie", "sensitive-token")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 500 {
		t.Fatal("panic 未被拦截")
	}
	for _, text := range []string{"private-error", "secret-body", "sensitive-token"} {
		if strings.Contains(out.String()+w.Body.String(), text) {
			t.Error("日志或响应泄露请求")
		}
	}
}
