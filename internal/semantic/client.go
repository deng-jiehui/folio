// Package semantic 连接可选的本机向量服务。未配置、超时或输入不合规时保留关键词结果。
package semantic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"folio/internal/passage"
)

const Dims = 512

func Local(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.User == nil && u.RawQuery == "" && u.Fragment == "" && (u.Scheme == "http" || u.Scheme == "https") && net.ParseIP(u.Hostname()).IsLoopback()
}

func Enabled() bool { return Local(os.Getenv("XNS_EMBED_URL")) }

var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func Embed(ctx context.Context, text string, query bool) ([]float32, error) {
	address := os.Getenv("XNS_EMBED_URL")
	if !Local(address) {
		return nil, errors.New("local embedding disabled")
	}
	input := passage.Short(passage.Redact(strings.TrimSpace(text)), 1024)
	if input == "" || passage.Unsafe(input) {
		return nil, errors.New("empty or unsafe input")
	}
	data, err := json.Marshal(map[string]any{"input": input, "query": query})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var decoded struct {
		Vector []float32 `json:"vector"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 32<<10)).Decode(&decoded) != nil || len(decoded.Vector) != Dims {
		return nil, errors.New("invalid embedding response")
	}
	var norm float32
	for _, v := range decoded.Vector {
		norm += v * v
	}
	if norm < 0.95 || norm > 1.05 {
		return nil, errors.New("embedding must be normalized")
	}
	return decoded.Vector, nil
}
