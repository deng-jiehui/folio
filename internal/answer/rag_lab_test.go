//go:build lab

package answer

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"folio/internal/search"
	"folio/internal/semantic"
)

// 只读实验站数据，在独立目录输出待判读的段落。不把实验材料交给线上逻辑。
func TestRAGReplay(t *testing.T) {
	dest := os.Getenv("XNS_RAG_DEBUG")
	if dest == "" {
		t.Skip("只在已核验的实验库中运行")
	}
	t.Setenv("XNS_TITLE_URL", "http://127.0.0.1:18452")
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
	extra := map[string][]search.Candidate{}
	if path := os.Getenv("XNS_RAG_BODY"); path != "" {
		f, e := os.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		defer func() { _ = f.Close() }()
		r := bufio.NewScanner(f)
		r.Buffer(nil, 16<<20)
		for r.Scan() {
			var packet struct {
				Key  string
				Docs []struct {
					search.Candidate
					Tags []string
				}
			}
			if e = json.Unmarshal(r.Bytes(), &packet); e != nil {
				t.Fatal(e)
			}
			for _, doc := range packet.Docs {
				doc.Candidate.Tags = doc.Tags
				extra[packet.Key] = append(extra[packet.Key], doc.Candidate)
			}
		}
		if e = r.Err(); e != nil {
			t.Fatal(e)
		}
	}
	const path = "../../docs/tech-community/evidence/rag/control/"
	files := []string{path + "chinese.json", path + "facts.json"}
	if name := os.Getenv("XNS_BLOG_REPLAY"); name != "" {
		files = []string{name}
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var batch struct {
			Rows []traceRow `json:"rows"`
		}
		if err = json.Unmarshal(data, &batch); err != nil {
			t.Fatal(err)
		}
		for _, row := range batch.Rows {
			ctx := t.Context()
			posts := readArchiveCandidates(ctx, t, row)
			posts = archivePool(posts, extra[row.Key])
			q := row.Prompt
			if os.Getenv("XNS_BLOG_REPLAY") != "" && isArticleQuestion(q) {
				blogs := posts[:0]
				for _, p := range posts {
					if articleEnd(p) > 0 {
						blogs = append(blogs, p)
					}
				}
				posts = blogs
			}
			options := windowsFor(posts, q)
			if os.Getenv("XNS_BLOG_REPLAY") != "" {
				options = options[:min(16, len(options))]
			}
			texts := rankingTexts(options)
			if len(texts) > 64 {
				t.Fatal("超过单批限制", row.Key, len(texts))
			}
			var scored []relevance
			begin := time.Now()
			if len(texts) > 0 {
				call, stop := context.WithTimeout(ctx, 6*time.Second)
				values, e := semantic.RescoreArchive(call, q, texts)
				stop()
				if e != nil {
					t.Fatal(row.Key, e)
				}
				scored = windowScores(options, values)
			}
			elapsedMS := elapsed(begin)
			cited := bestWindow(options, scored)
			var labels []int
			var subjects []string
			for _, v := range cited {
				labels = append(labels, v.bundle)
				subjects = append(subjects, v.subject)
			}
			var items []map[string]any
			for i, w := range options {
				score := scored[i]
				parts := []Source{w.Source}
				if w.other != nil {
					parts = append(parts, w.other.Source)
				}
				items = append(items, map[string]any{
					"rank": w.pos + 1, "parts": parts, "match": w.matched,
					"title": score.title, "body": score.body, "joint": score.joint,
					"topic": w.topic, "pri": w.priority, "value": score.value, "eligible": score.accepted,
				})
			}
			if err := enc.Encode(map[string]any{"key": row.Key, "ms": elapsedMS, "items": items, "selected": cited, "labels": labels, "digest": archiveDigest(cited), "topics": subjects}); err != nil {
				t.Fatal(err)
			}
		}
	}
}
