package semantic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddingIsLocalSanitizedAndBounded(t *testing.T) {
	var seen string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		seen = req.Input
		v := make([]float32, 512)
		v[0] = 1
		_ = json.NewEncoder(w).Encode(map[string]any{"vector": v})
	}))
	defer server.Close()
	t.Setenv("XNS_EMBED_URL", "https://other.example/vectors")
	if Enabled() {
		t.Fatal("未授权的远端服务被启用")
	}
	t.Setenv("XNS_EMBED_URL", server.URL)
	vec, err := Embed(t.Context(), "user@demo.net "+strings.Repeat("x", 4000), false)
	if err != nil || len(vec) != 512 || strings.Contains(seen, "user@") || len(seen) > 2600 {
		t.Errorf("向量或输入错误 %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Embed(ctx, "query", true); err == nil {
		t.Error("取消后仍在执行")
	}
}

func TestVectorRejectsCorruptData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"vector":[0,0]}`)) }))
	defer srv.Close()
	t.Setenv("XNS_EMBED_URL", srv.URL)
	if _, err := Embed(t.Context(), "redis", true); err == nil {
		t.Fatal("接受错误维度向量")
	}
}
