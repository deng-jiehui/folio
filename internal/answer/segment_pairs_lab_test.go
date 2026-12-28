//go:build lab

package answer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"folio/internal/semantic"
)

// 只在独立实验库中对同一组原句重新打分。查询变化不能影响候选及先验权重。
func TestFixedArchiveExcerpts(t *testing.T) {
	if os.Getenv("XNS_SEGMENT_PAIRS") != "1" {
		t.Skip("仅限本地实验站")
	}
	t.Setenv("XNS_TITLE_URL", "http://127.0.0.1:18452")
	var prompts map[string][2]string
	if err := json.Unmarshal([]byte(os.Getenv("XNS_PAIR_INPUTS")), &prompts); err != nil || len(prompts) != 60 {
		t.Fatal("需 60 组查询")
	}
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
			questions, ok := prompts[row.Key]
			if !ok {
				continue
			}
			if questions[0] != row.Prompt || questions[1] == "" {
				t.Fatal("请求错位", row.Key)
			}
			delete(prompts, row.Key)
			fixed := archiveChoices(readArchiveCandidates(t.Context(), t, row), row.Prompt)
			if len(fixed) == 0 {
				t.Fatal("无候选", row.Key)
			}
			texts := make([]string, 0, 2*len(fixed))
			offsets := make(map[string]int)
			for _, part := range fixed {
				texts = append(texts, part.Quote)
			}
			for _, part := range fixed {
				if _, ok := offsets[part.Title]; !ok {
					offsets[part.Title] = len(texts)
					texts = append(texts, part.Title)
				}
			}
			var variants [2][]traceCandidate
			for j, question := range questions {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				values, err := semantic.Rescore(ctx, question, texts)
				cancel()
				if err != nil {
					t.Fatal(row.Key, err)
				}
				for i, part := range fixed {
					digest := sha256.Sum256([]byte(part.Quote))
					variants[j] = append(variants[j], traceCandidate{
						Rank: slices.Index(row.IDs, part.PostID.String()) + 1, Anchor: part.Anchor,
						Digest: hex.EncodeToString(digest[:]), Weight: part.weight,
						Title: values[offsets[part.Title]], Body: values[i],
					})
				}
			}
			// 调用者只在内存里读候选，供判读的原句另存到实验目录。
			packet, err := json.Marshal(map[string]any{"key": row.Key, "variants": variants, "quotes": texts[:len(fixed)]})
			if err != nil {
				t.Fatal(err)
			}
			fmt.Printf("XNS_PAIR %s\n", packet)
		}
	}
	if len(prompts) != 0 {
		t.Fatal("有遗漏的题号")
	}
}
