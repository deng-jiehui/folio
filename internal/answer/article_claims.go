package answer

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"folio/internal/passage"
)

// 仅针对读者指定的文章。短标签后的动作与具体技术对象须在答案中同时出现。
// 不能只因为背景段也含有对象名称就把它当作操作依据。
const actionVerb = `扩大|缩小|增大|减少|调高|调低|提高|降低|启用|禁用|切换到|关闭|开启|配置|加`

var recommendedStep = regexp.MustCompile(`(?:` + actionVerb + `)([A-Za-z][A-Za-z0-9_.-]{3,})`)
var conflictingStep = regexp.MustCompile(`(?i)禁止|不[应要可能再宜得必用]|无须|无需|避免|错误|未[能使设]|不建议|不支持|无效|不生效|而非|并非|不是|反对|没有|从未|取消|不允许|勿|别|[未不](?:` + actionVerb + `)|\b(?:not|never|without|avoid|incorrect)\b`)
var actionFormat = strings.NewReplacer(" ", "", "\t", "", "\x60", "", "*", "", "添加", "加", "增加", "加")

var joinTech = regexp.MustCompile(`([a-zA-Z0-9_])的([a-zA-Z])`)

func actionText(phrase string) string {
	return joinTech.ReplaceAllString(actionFormat.Replace(phrase), "${1}${2}")
}

func stepTarget(quote, reply string) string {
	if !shortLabel.MatchString(quote) || conflictingStep.MatchString(quote) ||
		strings.ContainsAny(quote, "|\n<>=") || len(requiredSymbols(quote)) > 0 ||
		cliAction.MatchString(quote) || invocation.MatchString(quote) || failedExample.MatchString(quote) {
		return ""
	}
	quote = actionText(quote)
	if conflictingStep.MatchString(quote) || uncertainExample.MatchString(quote) {
		return ""
	}
	for _, match := range recommendedStep.FindAllStringSubmatch(quote, 8) {
		for _, clause := range strings.FieldsFunc(reply, func(c rune) bool { return strings.ContainsRune("。；;\n！？", c) }) {
			clause = actionText(clause)
			if conflictingStep.MatchString(clause) {
				continue
			}
			for _, use := range recommendedStep.FindAllStringSubmatch(clause, 12) {
				if use[0] == match[0] {
					return match[1]
				}
			}
		}
	}
	return ""
}

var reportAssignment = regexp.MustCompile(`\b([a-zA-Z_][a-zA-Z_0-9.]+)\s*=\s*([A-Za-z][A-Za-z0-9_-]+)\b`)

// 保留负号、百分号和常用单位，避免相同的数字掩盖量纲差异。
var resultValue = regexp.MustCompile(`[-+−]?` + numericCell.String() + `(?:[ \t]*(?:[%％]|ms\b|ns\b|µs\b|us\b|s\b|KB\b|MB\b|GB\b|KiB\b|MiB\b|GiB\b|毫秒|秒))?`)

func measuredValues(text string, asked map[string]bool) []string {
	var values []string
	for _, match := range resultValue.FindAllString(text, 48) {
		v := strings.ReplaceAll(strings.Join(strings.Fields(match), ""), ",", "")
		if !asked[v] {
			values = append(values, v)
		}
	}
	return values
}

// 叙述型实测可能先给旧值，再给调整后的结果。必须有同名同值设置，
// 且之后的两项结果均与答案一致，不接受只对上其中一个数字。
func measuredPair(quote, question, reply string) bool {
	if !strings.Contains(quote, "=") || strings.ContainsAny(quote, "|\n") ||
		failedExample.MatchString(quote) || conflictingStep.MatchString(quote) || uncertainExample.MatchString(quote) ||
		len(requiredSymbols(quote)) > 0 || cliAction.MatchString(quote) {
		return false
	}
	setting := reportAssignment.FindAllStringSubmatchIndex(quote, 2)
	if len(setting) != 1 {
		return false
	}
	s := setting[0]
	name, value := quote[s[2]:s[3]], quote[s[4]:s[5]]
	seen := false
	for _, clause := range strings.FieldsFunc(reply, func(c rune) bool { return strings.ContainsRune("。；;\n！？", c) }) {
		for _, key := range reportAssignment.FindAllStringSubmatch(clause, 24) {
			if key[1] == name {
				if key[2] != value || conflictingStep.MatchString(clause) {
					return false
				}
				seen = true
			}
		}
	}
	if !seen {
		return false
	}
	asked := valuesIn(question)
	figures := measuredValues(quote[s[1]:], asked)
	if len(figures) != 2 || figures[0] == figures[1] || !slices.Equal(figures, measuredValues(reply, asked)) {
		return false
	}
	return sameComparison(quote, question, reply, name, value, s[0])
}

// 两个比较对象必须在问题、文章和回答中保持相同顺序。
func sameComparison(quote, question, reply, name, value string, start int) bool {
	before := strings.Fields(quote[:start])
	qualifier := ""
	if len(before) > 0 {
		qualifier = before[len(before)-1]
	}
	var objects []string
	tokens := func(text string) []string {
		list := passage.TechnicalTokens(text)
		for i, t := range list {
			list[i] = strings.TrimRight(t, ".:")
		}
		return list
	}
	source, answer := tokens(quote), tokens(reply)
	for _, word := range tokens(question) {
		if word != name && word != value && word != qualifier && len(word) >= 4 &&
			!strings.Contains(proseWords, " "+strings.ToLower(word)+" ") &&
			slices.Contains(source, word) && slices.Contains(answer, word) && !slices.Contains(objects, word) {
			objects = append(objects, word)
		}
	}
	return len(objects) == 2 && slices.Index(source, objects[0]) < slices.Index(source, objects[1]) &&
		slices.Index(answer, objects[0]) < slices.Index(answer, objects[1])
}

func articleEvidence(docs []evidence, question, reply string) []evidence {
	if len(docs) < 2 || !docs[0].blog || !isArticleQuestion(question) {
		return nil
	}
	base := docs[0]
	for _, d := range docs {
		if !d.archive || !d.blog || d.PostID != base.PostID || d.Revision != base.Revision || d.subject != base.subject {
			return nil
		}
	}
	var actions []evidence
	var targets []string
	for _, d := range docs {
		if measuredPair(d.Quote, question, reply) {
			return []evidence{d}
		}
		if target := stepTarget(d.Quote, reply); target != "" && !slices.Contains(targets, target) {
			actions = append(actions, d)
			targets = append(targets, target)
		}
	}
	if len(actions) != 2 || actions[0].Heading != actions[1].Heading ||
		actions[0].Anchor == actions[1].Anchor || utf8.RuneCountInString(actions[0].Quote)+utf8.RuneCountInString(actions[1].Quote) > 292 {
		return nil
	}
	return actions
}
