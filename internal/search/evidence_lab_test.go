//go:build lab

package search

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"folio/internal/intent"
)

// 仅用本地公开归档回放，供实验对照。生产的版本与权限复核另经站点 API 实测。
func TestBodyReplay(t *testing.T) {
	dest := os.Getenv("XNS_BODY_DEBUG")
	if dest == "" {
		t.Skip("只在已核验的实验站上运行")
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if e := out.Close(); e != nil {
			t.Fatal(e)
		}
	}()
	enc := json.NewEncoder(out)
	const path = "../../docs/tech-community/evidence/rag/control/"
	const endpoint = "http://127.0.0.1:29200/folio_posts_read/_search"
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	files := []string{path + "chinese.json", path + "facts.json"}
	if name := os.Getenv("XNS_BLOG_REPLAY"); name != "" {
		files = []string{name}
	}
	for _, file := range files {
		data, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		var batch struct {
			Rows []struct {
				Key    string
				Prompt string
			}
		}
		if e = json.Unmarshal(data, &batch); e != nil {
			t.Fatal(e)
		}
		for _, row := range batch.Rows {
			parsed := intent.ForEvidence(row.Prompt)
			query := bodyQuery(parsed, "")
			query["_source"] = []string{"post_id", "revision", "title", "tags", "blocks"}
			payload, e := json.Marshal(query)
			if e != nil {
				t.Fatal(e)
			}
			req, e := http.NewRequestWithContext(t.Context(), http.MethodPost, endpoint, bytes.NewReader(payload))
			if e != nil {
				t.Fatal(e)
			}
			req.Header.Set("Content-Type", "application/json")
			start := time.Now()
			res, e := client.Do(req)
			if e != nil {
				t.Fatal(e)
			}
			var packet struct {
				Hits struct {
					Hits []struct {
						Source json.RawMessage `json:"_source"`
					}
				}
			}
			e = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&packet)
			_ = res.Body.Close()
			if res.StatusCode != http.StatusOK || e != nil {
				t.Fatal(res.StatusCode, e)
			}
			ms := time.Since(start).Milliseconds()
			var docs []json.RawMessage
			for _, h := range packet.Hits.Hits {
				docs = append(docs, h.Source)
			}
			if e = enc.Encode(map[string]any{"key": row.Key, "query": parsed, "ms": ms, "docs": docs}); e != nil {
				t.Fatal(e)
			}
		}
	}
}
