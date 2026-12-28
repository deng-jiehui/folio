//go:build lab

package answer

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"
	"time"

	"folio/internal/search"
	"folio/internal/semantic"
)

// 诊断段落选择。每题只给指定博客，完全绕过标题召回，不能把数字当作线上检索或回答分数。
func TestBlogPassageProbe(t *testing.T) {
	if os.Getenv("XNS_PROBE_BLOG_INPUT") == "" {
		t.Skip("需要本机博客段落")
	}
	if !semantic.TitlesEnabled() {
		t.Fatal("需要本机检索重排器")
	}
	var cases []struct{ Key, Question, Post string }
	raw, err := os.ReadFile(os.Getenv("XNS_PROBE_BLOG_CASES"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(os.Getenv("XNS_PROBE_BLOG_INPUT"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	docs := map[string]search.Candidate{}
	s := bufio.NewScanner(in)
	s.Buffer(make([]byte, 64<<10), 4<<20)
	for s.Scan() {
		var item struct {
			search.Candidate
			Labels []string `json:"labels"`
		}
		if err = json.Unmarshal(s.Bytes(), &item); err != nil {
			t.Fatal(err)
		}
		item.Candidate.Tags = item.Labels
		if articleEnd(item.Candidate) == 0 {
			t.Fatal("缺少来源署名")
		}
		docs[item.ID.String()] = item.Candidate
	}
	if s.Err() != nil || len(docs) != len(cases) {
		t.Fatal("题源不完整")
	}
	out, err := os.OpenFile(os.Getenv("XNS_PROBE_BLOG_OUTPUT"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := out.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, row := range cases {
		post, ok := docs[row.Post]
		if !ok {
			t.Fatal("缺少目标博客", row.Key)
		}
		list := []search.Candidate{post}
		query := row.Question
		first := time.Now()
		original, conflict := selectSources(t.Context(), list, query, "")
		baseline := elapsed(first)
		then := time.Now()
		candidates := windowsFor(list, query)
		top := archiveSource(t.Context(), list, query)
		spend := elapsed(then)
		ids := func(values []evidence) []string {
			var chosen []string
			for _, v := range values {
				for i, block := range post.Blocks {
					if block.Anchor == v.Anchor && block.Text == v.raw && i < articleEnd(post) {
						chosen = append(chosen, block.Anchor)
					}
				}
			}
			return chosen
		}
		var options []string
		shortlist := candidates[:min(len(candidates), 16)]
		var features [][]any
		if len(shortlist) > 0 {
			scores, err := semantic.RescoreArchive(t.Context(), query, rankingTexts(shortlist))
			if err != nil {
				t.Fatal("无法读取重排器分数", err)
			}
			for i, r := range windowScores(shortlist, scores) {
				w := shortlist[i]
				other := ""
				if w.other != nil {
					other = w.other.Anchor
				}
				features = append(features, []any{w.Anchor, other, w.topic, w.titleMatch, w.matched, r.body, r.joint, r.value, r.accepted})
			}
		}
		for _, w := range shortlist {
			options = append(options, w.Anchor)
			if w.other != nil {
				options = append(options, w.other.Anchor)
			}
		}
		info := map[string]any{
			"key": row.Key, "before": ids(original), "before_ms": baseline, "conflict": conflict, "selected": ids(top), "ms": spend,
			"features": features, "options": options, "report": reportQuestion.MatchString(query),
			"independent": canExplain(Question{Question: query}, conversation{}),
			"supplied":    taskData(query), "overview": explainSubject.MatchString(query),
		}
		if err = json.NewEncoder(out).Encode(info); err != nil {
			t.Fatal(err)
		}
	}
}
