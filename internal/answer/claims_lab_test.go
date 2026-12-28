//go:build lab

package answer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

type replayClaim struct {
	Post     string `json:"post"`
	Revision uint64 `json:"revision"`
	Anchor   string `json:"anchor"`
	SHA      string `json:"sha"`
	Group    int    `json:"group"`
}

type scopedClaim struct {
	Source
	Group int
	Topic string
}

func claimList(parts []evidence) []replayClaim {
	output := make([]replayClaim, 0, len(parts))
	for _, part := range parts {
		sum := sha256.Sum256([]byte(part.Quote))
		output = append(output, replayClaim{part.PostID.String(), part.Revision, part.Anchor, hex.EncodeToString(sum[:]), part.bundle})
	}
	return output
}

// 只读固定原句和生成正文。无数据库、无网络、无答案判分或目标行号传入选择器。
func TestArticleAttributionReplay(t *testing.T) {
	path := os.Getenv("XNS_ARTICLE_REPLAY")
	if path == "" {
		t.Skip("仅限本地引文核验")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Questions map[string]string
		Rows      []struct {
			Run, Key, Reply, Digest string
			Parts                   []scopedClaim
		}
	}
	if err = json.Unmarshal(content, &input); err != nil {
		t.Fatal(err)
	}
	iterations := 1
	if os.Getenv("XNS_ARTICLE_BATCH") == "1" {
		iterations = 32
	}
	var enabled []string
	for id, q := range input.Questions {
		if isArticleQuestion(q) {
			enabled = append(enabled, id)
		}
	}
	slices.Sort(enabled)
	var records []map[string]any
	for _, row := range input.Rows {
		var docs []evidence
		for _, p := range row.Parts {
			docs = append(docs, evidence{Source: p.Source, bundle: p.Group, subject: p.Topic, archive: true, blog: true})
		}
		if archiveDigest(docs) != row.Digest || row.Reply == "" {
			t.Fatal("未复原实际材料", row.Key)
		}
		question := input.Questions[row.Key]
		selectors := []func([]evidence, string, string) []evidence{bestGroup, citedArchive}
		var results [2][]replayClaim
		var times [2][]int64
		for i, fn := range selectors {
			results[i] = claimList(fn(docs, question, row.Reply))
		}
		for epoch := range 40 {
			for j := range selectors {
				i := (epoch + j) % 2
				begin := time.Now()
				var chosen []evidence
				for range iterations {
					chosen = selectors[i](docs, question, row.Reply)
				}
				times[i] = append(times[i], time.Since(begin).Nanoseconds())
				if !slices.Equal(results[i], claimList(chosen)) {
					t.Fatal("结果不稳定", row.Key)
				}
			}
		}
		records = append(records, map[string]any{"run": row.Run, "key": row.Key, "digest": row.Digest, "refs": results, "ns": times})
	}
	out, err := os.OpenFile(os.Getenv("XNS_ARTICLE_RESULTS"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
	}()
	if err = json.NewEncoder(out).Encode(map[string]any{"enabled": enabled, "rows": records, "iterations": iterations}); err != nil {
		t.Fatal(err)
	}
}
