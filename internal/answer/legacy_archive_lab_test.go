//go:build lab

package answer

import (
	"slices"
	"strings"
	"unicode/utf8"

	"folio/internal/intent"
	"folio/internal/passage"
	"folio/internal/search"
)

// 仅供原文候选重放实验使用，复现上一版的段落截断与权重。
func archiveExcerpt(b passage.Block) string {
	if !answerHeading.MatchString(b.Heading) || len(b.Text) > 32768 || passage.Unsafe(b.Text) {
		return ""
	}
	text := strings.TrimSpace(b.Text)
	// 归档中的占位符可能被 Markdown 转义，代码也可能已失去执行所需的参数。
	if strings.Contains(text, "已脱敏") {
		return ""
	}
	switch b.Kind {
	case "code":
		lines := strings.Split(text, "\n")
		if len(lines) < 3 || (!strings.HasPrefix(lines[0], "```") && !strings.HasPrefix(lines[0], "~~~")) || !strings.HasPrefix(lines[len(lines)-1], lines[0][:3]) {
			return ""
		}
		text = strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
		if len(text) < 6 || utf8.RuneCountInString(text) > 220 {
			return ""
		}
	case "text":
		if strings.HasPrefix(text, "节选自") || strings.Contains(text, "[原回答]") || linkText.MatchString(text) {
			return ""
		}
		if utf8.RuneCountInString(text) > 220 {
			// 英文句号必须跟空格，不能把版本号或文件路径截成半句。
			short := passage.Short(text, 220)
			end := strings.LastIndex(short, ". ")
			if end < 0 {
				return ""
			}
			text = short[:end+1]
		}
		if len(text) < 20 || strings.HasSuffix(text, "?") || strings.HasSuffix(text, ":") || strings.HasSuffix(text, "？") {
			return ""
		}
	default:
		return ""
	}
	if passage.Redact(text) != text || risk.MatchString(text) {
		return ""
	}
	return text
}

type excerpt struct {
	evidence
	weight float64
}

func archiveTerms(q string) []string {
	var keys []string
	for _, t := range terms(q) {
		if technicalTerm(t) && len(t) > 1 && !numericExample.MatchString(t) {
			keys = append(keys, strings.ToLower(t))
		}
	}
	for _, c := range intent.Parse(q).Concepts {
		if !c.Identifier {
			keys = append(keys, c.English...)
		}
	}
	return keys
}

func archiveChoices(posts []search.Candidate, q string) []excerpt {
	var tool string
	if match := namedTool.FindStringSubmatch(q); len(match) > 1 {
		tool = strings.TrimRight(strings.ToLower(match[1]), ".")
	}
	keys := archiveTerms(q)
	var choices []excerpt
	for pos, doc := range posts[:min(6, len(posts))] {
		if passage.Unsafe(doc.Title) {
			continue
		}
		var candidates []excerpt
		for _, block := range doc.Blocks[:min(64, len(doc.Blocks))] {
			text := archiveExcerpt(block)
			if text == "" {
				continue
			}
			content := strings.ToLower(text)
			if tool != "" && !strings.Contains(content, tool) && !strings.Contains(strings.ToLower(doc.Title), tool) {
				continue
			}
			matched := 0
			for _, word := range keys {
				if strings.Contains(content, word) {
					matched++
				}
			}
			weight := 0.4*float64(min(5, matched)) - 0.26*float64(pos)
			if strings.Contains(block.Heading, "已采纳") {
				weight += 0.42
			}
			if block.Kind == "code" {
				weight += 0.3
			}
			ev := evidence{
				Source: Source{PostID: doc.ID, Revision: doc.Revision, Title: passage.Redact(doc.Title), Anchor: block.Anchor, Heading: block.Heading, Quote: text},
				raw:    block.Text, archive: true,
			}
			candidates = append(candidates, excerpt{ev, weight})
		}
		slices.SortStableFunc(candidates, func(a, b excerpt) int {
			if a.weight > b.weight {
				return -1
			}
			if a.weight < b.weight {
				return 1
			}
			return 0
		})
		choices = append(choices, candidates[:min(4, len(candidates))]...)
	}
	return choices
}
