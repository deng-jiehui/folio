package search

import (
	"strings"

	"folio/internal/intent"
)

// 同一概念的近义词只取最高分。短语按词序匹配，保留命令、标识符原有的加权路径。
func translatedMatch(c intent.Concept) map[string]any {
	var choices []any
	var words []string
	match := func(text string, phrase bool) any {
		m := map[string]any{
			"fields": []string{"title^3.5", "description^1.5", "body^0.65"},
			"query":  text,
		}
		if phrase {
			m["type"] = "phrase"
		}
		return map[string]any{"multi_match": m}
	}
	for _, word := range c.English {
		if strings.Contains(word, " ") {
			choices = append(choices, match(word, true))
		} else {
			words = append(words, word)
		}
	}
	if len(words) > 0 {
		choices = append(choices, match(strings.Join(words, " "), false))
	}
	boost := 1.0
	if c.Identifier {
		boost = 1.6
	}
	return map[string]any{"dis_max": map[string]any{"queries": choices, "boost": boost}}
}

// 中文与英文术语分别召回。同一个文档若同时命中不同语言，避免重复累加整句的得分。
func keywordQuery(text, tag string, parsed intent.Query) map[string]any {
	query := searchQuery(text, tag)
	concepts := parsed.Concepts
	if len(concepts) == 0 || concepts[len(concepts)-1].Identifier {
		return query
	}
	clauses := make([]any, 0, len(concepts))
	for _, c := range concepts {
		clauses = append(clauses, translatedMatch(c))
	}
	b := query["query"].(map[string]any)["bool"].(map[string]any)
	literal := map[string]any{"must": b["must"]}
	if anchors, ok := b["should"]; ok {
		literal["should"] = anchors
		delete(b, "should")
	}
	expanded := map[string]any{"should": clauses, "minimum_should_match": max(1, (len(clauses)+1)/2)}
	b["must"] = []any{map[string]any{"dis_max": map[string]any{
		"queries": []any{map[string]any{"bool": literal}, map[string]any{"bool": expanded}},
	}}}
	return query
}
