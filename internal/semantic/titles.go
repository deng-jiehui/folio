package semantic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"

	"folio/internal/idgen"
	"folio/internal/intent"
	"folio/internal/passage"
)

// TitleHit 只携带候选编号、当时的发布版本和排序信号，不授予访问权。
type TitleHit struct {
	ID       idgen.ID `json:"id"`
	Revision uint64   `json:"revision"`
	Score    float64  `json:"score,omitempty"`
}

var errTitles = errors.New("local title service unavailable")

func titleOrigin() string {
	raw := strings.TrimRight(os.Getenv("XNS_TITLE_URL"), "/")
	if !Local(raw) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Path != "" || u.ForceQuery {
		return ""
	}
	return raw
}

func TitlesEnabled() bool { return titleOrigin() != "" }

func postLocal(ctx context.Context, route string, body any, out any) error {
	origin := titleOrigin()
	if origin == "" {
		return errTitles
	}
	buf, err := json.Marshal(body)
	if err != nil || len(buf) > 128<<10 {
		return errTitles
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+route, bytes.NewReader(buf))
	if err != nil {
		return errTitles
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return errTitles
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errTitles
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	if err != nil || len(data) >= 16<<10 || json.Unmarshal(data, out) != nil {
		return errTitles
	}
	return nil
}

func Related(ctx context.Context, text, hint string, first []TitleHit) ([]TitleHit, error) {
	if passage.Unsafe(text) || passage.Unsafe(hint) || strings.TrimSpace(text) == "" || len(first) > 32 {
		return nil, errTitles
	}
	if first == nil {
		first = []TitleHit{}
	}
	var reply struct {
		Hits []TitleHit `json:"hits"`
	}
	err := postLocal(ctx, "/related", map[string]any{
		"input": passage.Short(passage.Redact(text), 802),
		"hint":  passage.Short(passage.Redact(hint), 240),
		"hits":  first,
		"fast":  true,
	}, &reply)
	if err != nil || reply.Hits == nil || len(reply.Hits) > 24 {
		return nil, errTitles
	}
	seen := make(map[idgen.ID]bool, len(reply.Hits))
	prev := math.Inf(1)
	for _, hit := range reply.Hits {
		if hit.ID == (idgen.ID{}) || seen[hit.ID] || hit.Revision == 0 || math.Abs(hit.Score) > 100 || hit.Score > prev {
			return nil, errTitles
		}
		seen[hit.ID] = true
		prev = hit.Score
	}
	return reply.Hits, nil
}

// Rescore 只给已筛选的候选打分。服务不得提供新文本、定位信息或引用编号。
func Rescore(ctx context.Context, text string, snippets []string) ([]float64, error) {
	return scoreTexts(ctx, text, snippets, false)
}

// RescoreArchive 在段落排序中使用主题词，保留原问句。不会改变站点标题检索。
func RescoreArchive(ctx context.Context, text string, snippets []string) ([]float64, error) {
	return scoreTexts(ctx, text, snippets, true)
}

func scoreTexts(ctx context.Context, text string, snippets []string, archive bool) ([]float64, error) {
	if len(snippets) == 0 || len(snippets) > 64 || strings.TrimSpace(text) == "" || passage.Unsafe(text) {
		return nil, errTitles
	}
	clean := make([]string, len(snippets))
	for i, s := range snippets {
		if strings.TrimSpace(s) == "" || passage.Unsafe(s) {
			return nil, errTitles
		}
		clean[i] = passage.Short(passage.Redact(s), 768)
	}
	var reply struct {
		Scores []float64 `json:"scores"`
	}
	input := passage.Short(passage.Redact(text), 1024)
	hint := intent.Parse(input).Hint()
	if archive {
		hint = intent.PassageHint(input)
	}
	payload := map[string]any{"input": input, "texts": clean, "hint": hint, "fast": archive}
	fetch := func() ([]float64, error) {
		err := postLocal(ctx, "/rank", payload, &reply)
		if err != nil || len(reply.Scores) != len(snippets) {
			return nil, errTitles
		}
		for _, v := range reply.Scores {
			if math.Abs(v) > 100 {
				return nil, errTitles
			}
		}
		return reply.Scores, nil
	}
	if archive {
		return recentScores.lookup(ctx, payload, fetch)
	}
	return fetch()
}
