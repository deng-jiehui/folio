package answer

import (
	"html"
	"regexp"
	"slices"
	"strings"
)

var shellSymbols = regexp.MustCompile(`(?:^|[\s，。；、：（('"]|[\p{Han}])(--?[a-zA-Z][a-zA-Z0-9-]*(?:=[\w.-]+)?|[0-9]*[<>]&[0-9-]+)`)
var refersAway = regexp.MustCompile(`(?i)(?:\b(?:go to this link|look at this link|as you mentioned|i was wondering|you said you|as stated above|as (?:in|per) (?:the|your) question|avoid using|see the above|see (?:here|this link)|as in the example above|in your screenshot)\b|^\.{3} )`)
var commandExample = regexp.MustCompile(`(?i)(?:\b[\w.-]+\s+(?:--?[a-zA-Z]\w*|[\w./-]+\s+--?[a-zA-Z])|\b[\w.]+\([^)]{0,64}\)|\$\d+\b|\b(?:\w+\[[^\]\n]{0,36}\]|[\w.]+)\s*:?=\s*\w+|[0-9]*[<>]&[0-9])`)
var directExplanation = regexp.MustCompile(`(?i)\b(?:instead|because|otherwise|before|after|unless|whereas|different|compares?|unlike|only if|must|cannot|by default|if you|will not|in contrast)\b`)

// 词法分析器会丢失重定向的方向和选项大小写。在去除标记的原句中重新核对这些强约束。
func requiredSymbols(text string) []string {
	var out []string
	for _, m := range shellSymbols.FindAllStringSubmatch(html.UnescapeString(text), 16) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

func (r constraints) accepts(text string, hasTool bool) bool {
	if !hasTool && !lexicon(text)[r.tool] || refersAway.MatchString(text) {
		return false
	}
	if len(r.symbols) != 0 {
		actual := requiredSymbols(text)
		if !slices.ContainsFunc(r.symbols, func(s string) bool { return slices.Contains(actual, s) }) {
			return false
		}
	}
	return true
}

// 命令和因果说明通常比输出样例、复述问题以及依赖上文的回复更容易独立使用。
func utility(p window) float64 {
	var score float64
	text := p.text()
	if commandExample.MatchString(text) {
		score += 0.8
	}
	if directExplanation.MatchString(text) {
		score += 0.45
	}
	if p.other != nil && strings.HasSuffix(p.Heading, "已采纳") {
		score += 0.25
	}
	if strings.HasSuffix(p.Heading, "已采纳") {
		score += 0.5
	}
	if p.block > 0 && p.block < 10 {
		score += 0.2
	}
	return score
}

// 短小的完整命令或表达式在翻译成自然语言后往往缺少主语。用成对的上下文分辨用途。
func compactCode(w window) bool {
	if !w.code || len(w.Quote) > 125 || strings.Count(w.Quote, "\n") > 3 {
		return false
	}
	return commandExample.MatchString(w.Quote) || len(requiredSymbols(w.Quote)) > 0
}
