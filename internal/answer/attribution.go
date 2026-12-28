package answer

import (
	"html"
	"regexp"
	"slices"
	"strings"

	"folio/internal/intent"
)

// 识别可执行操作而非只有工具名的重合。选项保留大小写，函数保留最终方法名。
var cliAction = regexp.MustCompile(`(?i)\b(git|docker|npm|pnpm|yarn|pip3?|cargo|rustup|kubectl|helm|systemctl|conda|apt|terraform|podman)[ \t]+([a-z][a-z0-9-]{1,25})\b`)
var invocation = regexp.MustCompile(`(?i)\b([a-z_][a-z0-9_]*)[ \t]*\(`)
var technicalName = regexp.MustCompile(`\b(?:[a-zA-Z][a-zA-Z0-9_]*\.[A-Za-z_][\w.]*|[A-Z]{2,}\w*|[a-zA-Z]\w*[a-z][A-Z]\w*|[A-Za-z]+_\w+)\b`)

var failedExample = regexp.MustCompile(`(?im)^(?:[$>#]\s*)?(?:permission denied|traceback|error[: ]|(?:OCI )?runtime .*failed:|fatal:|exception:)|\[\s*\.{3}\s*\]`)
var fieldName = regexp.MustCompile(`\[\s*['"]([a-zA-Z_]\w*)['"]\s*\]`)
var orphanText = regexp.MustCompile(`(?i)(?:#\d+.{0,40}#\d+|\.{3}\s*$|\b(?:this example|your question|my answer|you can see|you can try)\b.*[:,]\s*$|,\s*(?:say|run|try)\s*$|\bfor example\s*:?$)`)
var implementationNote = regexp.MustCompile(`(?i)\b(?:will|must|need|only|before|after|ignore|ignores|compares?|instead|means|because|whether|allows?|possible|doesn't|cannot|when|different|won't|preserve|supports?)\b`)
var fieldNumber = regexp.MustCompile(`\$[0-9]+\b`)
var sqlExample = regexp.MustCompile(`(?is)\bselect\b.*?\bfrom\b`)
var numericPlaceholder = regexp.MustCompile(`^(?:N|NUM|SIZE|COUNT|PORT|[0-9]+)$`)

const sqlSyntax = " select from where by group order limit having desc asc distinct and or in join left with right outer inner as when then case end else on not table "
const proseWords = " the in it are if to and for this that with as be by at has is its no like can use only then not on a an one any when or so from was there these example which all have after before been you your we more return output file do of would will also code run value name data key id text first second list line log method using function result command set map table how each new foo bar "
const weakMethods = " if then not or and else while for in a by from on of that this use as list print println len items int str string bool dict range get value out values "

type indicators struct {
	words                                        map[string]bool
	methods, actions, names, flags, fields, keys []string
	sql                                          bool
	hints                                        []signal
}

func summarizeReply(text string) indicators {
	s := indicators{words: lexicon(text), flags: requiredSymbols(text), fields: fieldNumber.FindAllString(text, 24), sql: sqlExample.MatchString(text)}
	for _, m := range fieldName.FindAllStringSubmatch(text, 12) {
		s.keys = append(s.keys, m[1])
	}
	for _, m := range cliAction.FindAllStringSubmatch(text, 36) {
		sub := strings.ToLower(m[2])
		if strings.Contains(proseWords, " "+sub+" ") && sub != "run" {
			continue
		}
		s.actions = append(s.actions, strings.ToLower(m[1])+" "+sub)
	}
	for _, m := range invocation.FindAllStringSubmatch(text, 48) {
		fn := strings.ToLower(m[1])
		if !strings.Contains(weakMethods, " "+fn+" ") && !slices.Contains(s.methods, fn) {
			s.methods = append(s.methods, fn)
		}
	}
	for _, m := range technicalName.FindAllString(text, 48) {
		name := strings.ToLower(m)
		if !strings.Contains(sqlSyntax, " "+name+" ") && !slices.Contains(s.names, name) {
			s.names = append(s.names, name)
		}
	}
	return s
}

func matchesCount(a, b []string) int {
	n := 0
	for _, item := range a {
		if slices.Contains(b, item) {
			n++
		}
	}
	return n
}

// 接受参数手册中的数字占位符，但不能混用具体值或忽略多余的排序键。
func optionAgreement(src, dest []string) (int, bool) {
	var common int
	for _, option := range src {
		if slices.Contains(dest, option) {
			common++
			continue
		}
		if strings.HasPrefix(option, "-k") && len(option) > 2 && option[2] >= '0' && option[2] <= '9' && len(dest) > 0 {
			return 0, false
		}
		flag, v, found := strings.Cut(option, "=")
		if !found {
			continue
		}
		for _, arg := range dest {
			key, value, ok := strings.Cut(arg, "=")
			if !ok || key != flag {
				continue
			}
			if numericPlaceholder.MatchString(v) && v[0] >= 'A' && v[0] <= 'Z' && numericExample.MatchString(value) {
				common++
				break
			}
			return 0, false
		}
	}
	return common, common > 0 || len(src) == 0 || len(dest) == 0
}

// 完整查询的聚合、去重、连接和筛选结构要与解答一致。正文中的概念说明不按整段 SQL 处理。
func (s indicators) incompatible(other indicators) bool {
	if len(s.keys) > 0 && len(other.keys) > 0 && matchesCount(s.keys, other.keys) == 0 {
		return true
	}
	if len(s.fields) > 0 && len(other.fields) > 0 && matchesCount(s.fields, other.fields) != len(s.fields) {
		return true
	}
	if s.sql {
		if !other.sql {
			return true
		}
		for _, word := range []string{"distinct", "having", "group", "join", "over", "union", "limit", "offset"} {
			if s.words[word] != other.words[word] {
				return true
			}
		}
	}
	return false
}

// 只给实际匹配的句子计分。同组的相邻块不能凭另一段的得分一起得到引用。
func supportStrength(quote string, response indicators, query map[string]bool) float64 {
	plain := html.UnescapeString(quote)
	snippet := summarizeReply(plain)
	actions := matchesCount(snippet.actions, response.actions)
	flags, compatible := optionAgreement(snippet.flags, response.flags)
	methods := matchesCount(snippet.methods, response.methods)
	names := matchesCount(snippet.names, response.names)
	if len(snippet.actions) > 0 && len(response.actions) > 0 && actions != len(snippet.actions) {
		return 0
	}
	if !compatible || snippet.incompatible(response) || failedExample.MatchString(plain) || orphanText.MatchString(plain) {
		return 0
	}
	if len(snippet.methods) > 0 && len(response.methods) > 0 && methods == 0 && actions == 0 && flags == 0 {
		return 0
	}
	var same, novel int
	for word := range snippet.words {
		if !response.words[word] || len(word) < 2 || numericExample.MatchString(word) || strings.Contains(proseWords, " "+word+" ") {
			continue
		}
		if strings.Contains(sqlSyntax, " "+word+" ") {
			continue
		}
		if query[word] {
			same++
		} else {
			novel++
		}
	}
	related := coverage(plain, response.hints)
	weight := float64(actions*4 + methods*3 + names*2 + flags*3)
	value := weight + 0.45*min(5, related) + 0.48*float64(same) + float64(novel)
	if actions+flags == 0 && len(response.actions) > 0 && same+novel < 3 && !implementationNote.MatchString(plain) {
		return 0
	}
	if len(snippet.flags) > 0 && flags == 0 && actions == 0 && methods == 0 {
		return 0
	}
	if len(response.flags) > 0 && methods+names+actions+flags == 0 && same+novel < 3 {
		return 0
	}
	if len(response.methods) > 0 && len(snippet.methods) == 0 && names == 0 && novel == 0 && same < 2 {
		return 0
	}
	if (len(response.methods) > 0 || len(response.actions) > 0) && len(snippet.methods)+len(snippet.actions) > 0 && actions+flags+methods == 0 && names == 0 {
		return 0
	}
	if methods+flags+actions == 0 && names > 0 && same+novel < 2 && related < 1.8 {
		return 0
	}
	if weight == 0 && (same+novel == 0 || value < 2.45) {
		// 中英文完全不共享词形时，只考虑命中多项独立概念的正文。
		if len(response.words) > 0 || related < 1.8 {
			return 0
		}
	}
	if implementationNote.MatchString(plain) {
		value += 1.35
	}
	if len(snippet.methods) > 0 && methods > 0 && !strings.Contains(plain, "=") {
		value += 0.35
	}
	return value
}

func citedArchive(docs []evidence, question, reply string) []evidence {
	if reply != "" && len(docs) > 1 && docs[0].blog {
		if chosen := articleEvidence(docs, question, reply); len(chosen) > 0 {
			return chosen
		}
	}
	return bestGroup(docs, question, reply)
}

func bestGroup(docs []evidence, question, reply string) []evidence {
	if len(docs) == 0 {
		return nil
	}
	if reply == "" {
		// 模型无输出时，降级展示原帖本身，不声称它和某个模型结论一致。
		end := 1
		for end < len(docs) && docs[end].bundle == docs[0].bundle {
			end++
		}
		return docs[:end]
	}
	response := summarizeReply(reply)
	response.hints = questionSignals(intent.ForEvidence(reply))
	query := lexicon(question)
	var words []string
	var asked map[string]bool
	if slices.ContainsFunc(docs, func(d evidence) bool { return d.blog }) {
		words = terms(reply)
		asked = make(map[string]bool)
		for _, w := range terms(question) {
			asked[w] = true
		}
	}
	var best []evidence
	var high float64
	for i := 0; i < len(docs); {
		j := i
		var current []evidence
		var score, second float64
		for j < len(docs) && docs[j].bundle == docs[i].bundle {
			n := supportStrength(docs[j].Quote, response, query)
			if docs[j].blog {
				if !tableEvidence(docs[j].Quote, question, reply) {
					n = 0
				} else if isArticleQuestion(question) && namedMeasurement(docs[j].Quote, query, response.words) {
					n = max(5, n)
				} else if n == 0 && len(response.flags) == 0 && len(response.actions) == 0 && !response.sql {
					n = chineseSupport(docs[j].Quote, words, asked)
				}
			}
			if n > 0 {
				current = append(current, docs[j])
				if n > score {
					second, score = score, n
				} else {
					second = n
				}
			}
			j++
		}
		// 保留第二条有独立支持的原文。若两组接近，使用原检索顺序破同分。
		if v := score + 0.25*second; len(current) > 0 && v > high {
			best, high = current, v
		}
		i = j
	}
	return best
}
