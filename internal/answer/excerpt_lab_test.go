//go:build lab

package answer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"folio/internal/search"
	"folio/internal/semantic"
)

// 离线诊断只重放归档筛选，不走会话、不生成回答、不改写主库或索引。
type traceCandidate struct {
	Rank   int     `json:"rank"`
	Anchor string  `json:"anchor"`
	Digest string  `json:"digest"`
	Weight float64 `json:"weight"`
	Title  float64 `json:"title"`
	Body   float64 `json:"body"`
}

type traceRow struct {
	Key    string   `json:"key"`
	Prompt string   `json:"prompt"`
	IDs    []string `json:"ids"`
}

func readArchiveCandidates(ctx context.Context, t *testing.T, row traceRow) []search.Candidate {
	t.Helper()
	if len(row.IDs) < 10 {
		t.Fatalf("%s 的首屏不足 10 篇", row.Key)
	}
	payload, err := json.Marshal(map[string]any{"ids": row.IDs[:10]})
	if err != nil {
		t.Fatal(err)
	}
	const endpoint = "http://127.0.0.1:29200/folio_posts_read/_mget?_source=post_id,revision,title,blocks,tags"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var packet struct {
		Docs []struct {
			Found  bool `json:"found"`
			Source struct {
				search.Candidate
				Tags []string `json:"tags"`
			} `json:"_source"`
		} `json:"docs"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&packet) != nil || len(packet.Docs) != 10 {
		t.Fatalf("%s 的索引内容不可用", row.Key)
	}
	posts := make([]search.Candidate, 0, len(packet.Docs))
	for i, entry := range packet.Docs {
		c := entry.Source.Candidate
		c.Tags = entry.Source.Tags
		if !entry.Found || c.ID.String() != row.IDs[i] || c.Title == "" || c.Revision == 0 {
			t.Fatalf("%s 的编号或版本不完整", row.Key)
		}
		posts = append(posts, c)
	}
	regular, archives := partitionArchive(posts)
	if len(regular) > 0 {
		t.Fatalf("%s 中混有原生文档，不能仅重放归档筛选", row.Key)
	}
	return archives
}

// 与线上相同的原始候选及重排输入。只留排名、段落锚点、摘要和分数。
func inspectArchive(ctx context.Context, t *testing.T, row traceRow) (string, []traceCandidate) {
	t.Helper()
	q := row.Prompt
	if !canExplain(Question{Question: q}, conversation{}) {
		return "unsupported", nil
	}
	if explainSubject.MatchString(q) || taskData(q) || requestsProgram.MatchString(q) {
		return "format", nil
	}
	choices := archiveChoices(readArchiveCandidates(ctx, t, row), q)
	if len(choices) == 0 {
		return "", nil
	}
	var texts []string
	offsets := map[string]int{}
	for _, item := range choices {
		texts = append(texts, item.Quote)
	}
	for _, item := range choices {
		if _, exists := offsets[item.Title]; !exists {
			offsets[item.Title] = len(texts)
			texts = append(texts, item.Title)
		}
	}
	c, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	values, err := semantic.Rescore(c, q, texts)
	if err != nil {
		t.Fatal(row.Key, err)
	}
	items := make([]traceCandidate, 0, len(choices))
	for i, item := range choices {
		digest := sha256.Sum256([]byte(item.Quote))
		items = append(items, traceCandidate{
			Rank: 1 + slices.Index(row.IDs, item.PostID.String()), Anchor: item.Anchor,
			Digest: hex.EncodeToString(digest[:]), Weight: item.weight,
			Title: values[offsets[item.Title]], Body: values[i],
		})
	}
	return "", items
}

func TestArchiveExcerptAudit(t *testing.T) {
	if os.Getenv("XNS_EXCERPT_AUDIT") != "1" {
		t.Skip("仅限已核实的本地 5 GiB 实验库")
	}
	t.Setenv("XNS_TITLE_URL", "http://127.0.0.1:18452")
	const root = "../../docs/tech-community/evidence/rag/control/"
	for _, group := range []string{"chinese", "facts"} {
		raw, err := os.ReadFile(root + group + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var batch struct {
			Rows []traceRow `json:"rows"`
		}
		if err := json.Unmarshal(raw, &batch); err != nil {
			t.Fatal(err)
		}
		for _, row := range batch.Rows {
			gate, items := inspectArchive(t.Context(), t, row)
			buf, err := json.Marshal(map[string]any{"key": row.Key, "gate": gate, "items": items})
			if err != nil {
				t.Fatal(err)
			}
			fmt.Printf("XNS_TRACE %s\n", buf)
		}
	}
}
