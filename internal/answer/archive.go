package answer

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"folio/internal/intent"
	"folio/internal/passage"
	"folio/internal/search"
	"folio/internal/semantic"
)

// 归档同时保存问题、答案和署名。问题复述、导入说明以及作者链接都不能当成解答。
var originalQuestion = regexp.MustCompile(`^\[原问题\]\(https://[a-z.]+/q/[0-9]+\)`)
var answerHeading = regexp.MustCompile(`^回答 [0-9]+(?: · 已采纳)?$`)

func partitionArchive(posts []search.Candidate) (native, archive []search.Candidate) {
	for _, post := range posts {
		if articleEnd(post) > 0 || slices.ContainsFunc(post.Blocks, func(b passage.Block) bool { return originalQuestion.MatchString(b.Text) }) {
			archive = append(archive, post)
			continue
		}
		native = append(native, post)
	}
	return native, archive
}

// 若问题明确指定了工具，其他工具的同类操作不应被当成直接依据。
var namedTool = regexp.MustCompile(`(?i)(?:使用|利用|通过|用|\busing\s+|\bvia\s+|\buse\s+)\s*` + "[\x60'\"]?" + `([a-z][a-z0-9_+.#-]{1,30})`)

// 同一个窗口分别计算独立正文和带标题的上下文得分。标题相关性单独看词法重合。
func rankingTexts(options []window) []string {
	texts := make([]string, 0, 64)
	for _, w := range options {
		texts = append(texts, w.text())
	}
	for _, w := range options {
		texts = append(texts, passage.Short(w.Title, 156)+"\n"+w.text())
	}
	return texts
}

type relevance struct {
	title, body, joint, value float64
	accepted                  bool
}

func windowScores(options []window, scores []float64) []relevance {
	n := len(options)
	out := make([]relevance, n)
	for i, w := range options {
		title := min(4, w.titleMatch)
		body, joint := scores[i], scores[i+n]
		// 原文明确时，较弱的标题不再一票否决。代码缺乏自然语言主语时还需上下文和术语同时匹配。
		eligible := body >= 0 && (joint >= -2 || body >= 1.5 || w.matched >= 2) ||
			(body >= -3.5 && joint >= 1 && w.matched >= 0.9) ||
			(w.matched >= 1.8 && joint >= -2.5 && body >= -5.5 && w.topic && (title >= 1.8 || w.matched >= 3)) ||
			(w.topic && title >= 1 && w.matched >= 1.5 && w.code && body >= -5 && joint >= -4.5 && compactCode(w))
		value := utility(w) + 0.44*body + 0.28*joint + 0.18*title + 0.76*min(6, w.matched) - 0.065*float64(w.pos)
		if w.blog && w.code && w.label > 0 && w.matched > 0 && (w.topic || title >= 1.5) && joint >= -2.5 {
			value += w.label
			// 小型配置片段只保留少量键，更容易看出题目所指字段的用法。
			if len([]rune(w.Quote)) <= 120 && w.pos < 3 {
				value += 1.85
			}
			eligible = true
		}
		if w.blog && !w.code {
			value += w.label
			if w.report && w.label >= 2 && title >= 1 && w.matched >= 1 && joint >= 0 {
				eligible = true
			}
			// 专名、中文概念与数字表格是独立信号，只有正文同时匹配时才可补救跨语种的低分。
			text := w.text()
			table := w.report && tableLine.MatchString(text) && reportMetric.MatchString(text)
			if introducingQuestion.MatchString(text) && !explanationZH.MatchString(text) {
				value -= 3.5
			}
			if (explanationZH.MatchString(text) || implementationNote.MatchString(text) || directExplanation.MatchString(text)) && w.matched >= 1.5 && (w.topic || title >= 1.5) && body >= -2 && joint >= -2 {
				if !eligible {
					value += 1.35
				}
				eligible = true
			}
			if definedConcept.MatchString(text) && w.topic && w.matched >= 1 && body >= -6 && joint >= -2 && (title >= 1 || body >= -4) {
				value += 2.1
				eligible = true
			}
			if table && w.matched >= 1.5 && (title >= 0.9 || w.topic) && joint >= -4 {
				value += 2.6
				eligible = true
			}
			if w.han >= 1.95 && w.matched >= 2.6 && (title >= 0.6 || w.topic) && body >= -5 && joint >= -5 {
				value += 1.9
				eligible = true
			}
			if w.matched >= 1.5 && (title >= 1.5 || w.topic) && body >= -1.6 && joint >= -1 {
				eligible = true
			}
		}
		if compactCode(w) && w.matched >= 1.5 {
			value += 0.7
		}
		if w.topic {
			// 近似同分时优先选择已匹配技术栈的段落，保留未标注但分数足够高的解释。
			value += 1.35
		}
		if strings.HasSuffix(w.Heading, "已采纳") {
			value += 0.35
		}
		if w.other != nil {
			value += 0.35
			if !w.code && directExplanation.MatchString(w.Quote) && directExplanation.MatchString(w.other.Quote) {
				value += 0.85
			}
		}
		out[i] = relevance{title, body, joint, value, eligible && value >= 1.65}
	}
	return out
}

type bodyFinder interface {
	BodyCandidates(context.Context, intent.EvidenceQuery, string) ([]search.Candidate, error)
}

type bodyResult struct {
	candidates []search.Candidate
	failed     bool
	millis     float64
}

// 正文查询只依赖本轮的题面与标签。与首屏并行，共用两次检索的额度。
// 只向有界通道写一次，主请求提前结束时也不会阻塞。
func (s *Service) startBody(ctx context.Context, q Question, stats *Stats) <-chan bodyResult {
	fetch, ok := s.finder.(bodyFinder)
	if !ok || !semantic.TitlesEnabled() || ctx.Err() != nil {
		return nil
	}
	focus := intent.ForEvidence(q.Question)
	if len(focus.Groups) < 2 {
		return nil
	}
	stats.Searches++
	done := make(chan bodyResult, 1)
	go func() {
		begin := time.Now()
		local, stop := context.WithTimeout(ctx, 750*time.Millisecond)
		defer stop()
		more, err := fetch.BodyCandidates(local, focus, q.Tag)
		done <- bodyResult{more, err != nil || local.Err() != nil, elapsed(begin)}
	}()
	return done
}

func mergeBody(ctx context.Context, primary []search.Candidate, done <-chan bodyResult, stats *Stats) []search.Candidate {
	if done == nil {
		return primary
	}
	select {
	case <-ctx.Done():
		return primary
	case r := <-done:
		stats.BodyMS = r.millis
		if r.failed {
			stats.BodyFallback = true
			return primary
		}
		pool := archivePool(primary, r.candidates)
		stats.BodyAdded = max(0, len(pool)-len(primary))
		return pool
	}
}

func archiveSource(ctx context.Context, posts []search.Candidate, q string) []evidence {
	if len(posts) == 0 || !semantic.TitlesEnabled() {
		return nil
	}
	local, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	options := windowsFor(posts, q)
	if len(options) == 0 || local.Err() != nil {
		return nil
	}
	// 每个入选窗口实际要打两份文本的分。先保留有差异的头部，再做联合编码。
	options = options[:min(16, len(options))]
	texts := rankingTexts(options)
	scores, err := semantic.RescoreArchive(local, q, texts)
	if err != nil {
		return nil
	}
	return bestWindow(options, windowScores(options, scores))
}

// 两路按名次交替入选。重复帖子仅保留首个版本，最终引用仍按主库和原始文件复查。
func archivePool(primary, body []search.Candidate) []search.Candidate {
	_, additional := partitionArchive(body)
	out := make([]search.Candidate, 0, len(primary)+len(additional))
	for i := range max(len(primary), len(additional)) {
		for _, docs := range [][]search.Candidate{primary, additional} {
			if i >= len(docs) || slices.ContainsFunc(out, func(doc search.Candidate) bool { return doc.ID == docs[i].ID }) {
				continue
			}
			out = append(out, docs[i])
		}
	}
	return out
}
