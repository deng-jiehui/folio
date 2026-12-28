// Package intent 提取中文技术问句中可用于跨语言检索的独立概念。
package intent

import (
	_ "embed"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"folio/internal/passage"
)

//go:embed terminology.txt
var glossary string

type Concept struct {
	Original   string
	English    []string
	Identifier bool
}

type Query struct {
	Chinese  bool
	Concepts []Concept
}

var dictionary = func() map[string][]string {
	terms, err := parseTable(glossary)
	if err != nil {
		panic(err)
	}
	return terms
}()

const maxWord = 8

func parseTable(data string) (map[string][]string, error) {
	m := make(map[string][]string)
	for i, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		names, translation, ok := strings.Cut(line, " ")
		alternatives := strings.Split(translation, "|")
		invalid := fmt.Errorf("技术术语表第 %d 行无效", i+1)
		if !ok || len(alternatives) > 4 {
			return nil, invalid
		}
		for _, e := range alternatives {
			if strings.TrimSpace(e) == "" || len(e) > 42 {
				return nil, invalid
			}
		}
		for _, name := range strings.Split(names, "/") {
			if n := utf8.RuneCountInString(name); n < 2 || n > maxWord || m[name] != nil ||
				strings.IndexFunc(name, func(r rune) bool { return !unicode.Is(unicode.Han, r) }) >= 0 {
				return nil, invalid
			}
			m[name] = alternatives
		}
	}
	return m, nil
}

func Parse(text string) Query {
	var q Query
	if strings.IndexFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) < 0 {
		return q
	}
	q.Chinese = true
	seen := make(map[string]bool)
	add := func(c Concept) {
		key := strings.ToLower(c.English[0])
		if !seen[key] && len(q.Concepts) < 10 {
			q.Concepts = append(q.Concepts, c)
			seen[key] = true
		}
	}
	for _, token := range passage.TechnicalTokens(text) {
		if len(token) < 2 || len(token) > 48 || strings.IndexFunc(token, unicode.IsLetter) < 0 {
			continue
		}
		name := strings.Trim(token, "-.")
		if len(name) < 2 {
			continue
		}
		add(Concept{Original: token, English: []string{name}, Identifier: true})
		if len(q.Concepts) >= 5 {
			break
		}
	}
	// 最长词优先，避免把“连接池”拆成“连接”，或把“时间戳”拆成“时间”。
	runes := []rune(text)
	for i := 0; i < len(runes) && len(q.Concepts) < 10; {
		end := i + 1
		if unicode.Is(unicode.Han, runes[i]) {
			for j := min(i+maxWord, len(runes)); j > i+1; j-- {
				name := string(runes[i:j])
				if words := dictionary[name]; len(words) > 0 {
					add(Concept{Original: name, English: words})
					end = j
					break
				}
			}
		}
		i = end
	}
	return q
}

// Hint 只提供简短概念名。原问题保留否定词、操作顺序和完整的代码片段。
func (q Query) Hint() string {
	var words []string
	size := 0
	for _, c := range q.Concepts {
		word := c.English[0]
		if size+len(word) > 240 {
			break
		}
		words = append(words, word)
		size += len(word) + 1
	}
	return strings.Join(words, " ")
}
