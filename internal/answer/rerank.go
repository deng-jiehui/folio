package answer

import (
	"context"
	"slices"
	"strings"
	"time"

	"folio/internal/passage"
	"folio/internal/search"
)

// 仅对已通过主库可见性检查的有限候选做本地、可取消的短语重排。
// 分数仅用于选择检索次序，不能绕过下游正文核对或产生额外结论。
func (s *Service) rank(parent context.Context, selection search.Selection, q string, stats *Stats) []search.Candidate {
	if parent.Err() != nil {
		return nil
	}
	if s.options.Retrieval != "rerank" || !selection.Vector {
		return selection.Posts
	}
	start := time.Now()
	defer func() { stats.RerankMS += elapsed(start) }()
	ctx, cancel := context.WithTimeout(parent, s.options.RerankTimeout)
	defer cancel()
	keys := terms(q)
	scores := make([]int, len(selection.Posts))
	order := make([]int, len(scores))
	for i, d := range selection.Posts {
		if ctx.Err() != nil {
			break
		}
		order[i] = i
		parts := []string{d.Title, strings.Join(d.Tags, " ")}
		for j, b := range d.Blocks {
			if j >= 12 || ctx.Err() != nil {
				break
			}
			parts = append(parts, passage.Short(b.Text, 340))
		}
		body := strings.Join(parts, " ")
		words := lexicon(body)
		for j, k := range keys {
			if ctx.Err() != nil {
				break
			}
			if containsTerm(k, body, words) {
				scores[i] += 2
				if technicalTerm(k) {
					scores[i] += 6
				}
				if strings.Contains(d.Title, k) {
					scores[i] += 2
				}
			} else if requiredEverywhere(k) {
				scores[i] -= 12
			}
			if j > 0 && strings.Contains(body, keys[j-1]+" "+k) {
				scores[i] += 3
			}
		}
	}
	slices.SortStableFunc(order, func(i, j int) int { return scores[j] - scores[i] })
	if parent.Err() != nil {
		return nil
	}
	if ctx.Err() != nil || time.Since(start) >= s.options.RerankTimeout {
		stats.RankingFallback = "rerank_timeout"
		return selection.Keyword
	}
	ranked := make([]search.Candidate, 0, len(order))
	for _, pos := range order {
		ranked = append(ranked, selection.Posts[pos])
	}
	return ranked
}
