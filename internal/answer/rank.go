package answer

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"folio/internal/idgen"
	"folio/internal/passage"
	"folio/internal/search"
)

// 独立的参考链接、图片不是能解释问题的原文段落。
var linkText = regexp.MustCompile(`!?\[[^\]\n]*\]\([^\n)]*\)|(?i:https?://[^\s<>]+)`)
var linkLabel = regexp.MustCompile(`(?i)^(?:参考(?:资料|文档|链接)?|相关链接|延伸阅读|相关阅读|出处|来源|资料|链接|文档|更多|references?|sources?|links?)$`)

func onlyLinks(text string) bool {
	if !linkText.MatchString(text) {
		return false
	}
	left := strings.TrimFunc(linkText.ReplaceAllString(text, ""), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return left == "" || linkLabel.MatchString(left)
}

var versionTerm = regexp.MustCompile(`^v?[0-9]+(?:\.[0-9]+){1,3}(?:-[a-z0-9.]+)?$`)
var risk = regexp.MustCompile(`(?i)(?:^|\s)(?:rm|del|rmdir|truncate|drop|delete|mkfs|dd|reset --hard|push --force)(?:\s|$)|覆盖(?:已有|文件|目录|记录|原有|数据|[ ，。]|$)|删除|清空|销毁`)
var verification = regexp.MustCompile(`复现|复核|对照|验证|实测步骤|依次运行|两次运行`)
var cause = regexp.MustCompile(`原因|规则|导致|默认|由于|因此|因为|表示|缘于|生效|取决于`)
var stop = regexp.MustCompile(`为什么|怎么做|怎么样|怎样|如何|是否|哪个|什么|怎么|有关|具体|这个|那个|一下|哪里|有没有|可以|应该|哪些|请问|请帮我|怎么办|里面|里的|找到|看不到|出现|没找到|却没|与|以及|问题|办法|处理|需要`)

// 保留版本、错误码、命令行参数、对象路径及带下划线的标识符。中文用双字词组补充。
func terms(text string) []string {
	text = passage.Redact(text)
	text = strings.ReplaceAll(text, "[已脱敏]", " ")
	var terms []string
	seen := map[string]bool{}
	add := func(word string) {
		if word != "" && !seen[word] {
			terms = append(terms, word)
			seen[word] = true
		}
	}
	for _, token := range passage.TechnicalTokens(text) {
		token = normalizeToken(token)
		if token == "" || strings.Contains(" the how what why is of to and in on for with ", " "+token+" ") {
			continue
		}
		add(token)
	}
	for _, part := range strings.FieldsFunc(stop.ReplaceAllString(text, " "), func(c rune) bool { return !unicode.Is(unicode.Han, c) }) {
		r := []rune(part)
		for i := 1; i < len(r); i++ {
			add(string(r[i-1 : i+1]))
		}
	}
	return terms
}

type Source struct {
	Number   int      `json:"number"`
	PostID   idgen.ID `json:"post_id"`
	Revision uint64   `json:"revision"`
	Title    string   `json:"title"`
	Anchor   string   `json:"anchor"`
	Heading  string   `json:"heading"`
	Quote    string   `json:"quote"`
	URL      string   `json:"url"`
}

type evidence struct {
	Source
	score                        int
	archive                      bool
	blog                         bool
	bundle                       int
	subject                      string
	raw                          string
	matches                      map[string]bool
	technical, required, present int
}

func technicalTerm(t string) bool { return t != "" && t[0] < utf8.RuneSelf }

func lexicon(text string) map[string]bool {
	set := map[string]bool{}
	for _, token := range passage.TechnicalTokens(text) {
		token = normalizeToken(token)
		set[token] = true
		if len(token) > 1 && token[0] == '-' && token[1] >= '0' && token[1] <= '9' {
			set[token[1:]] = true
		}
		for _, p := range strings.FieldsFunc(token, func(r rune) bool { return r == '/' || r == ':' || r == '@' }) {
			set[strings.ToLower(p)] = true
			if !versionTerm.MatchString(p) {
				parts := strings.Split(p, ".")
				// 包.类型.方法 同时可以作为“包.类型”的证据，不能只匹配相同方法名。
				if len(parts) >= 3 && len(parts) <= 8 && !strings.ContainsAny(p, "-+#") {
					for i := 2; i < len(parts); i++ {
						set[strings.ToLower(strings.Join(parts[:i], "."))] = true
					}
				}
				for _, name := range parts {
					if name != "" {
						set[strings.ToLower(name)] = true
					}
				}
			}
		}
	}
	return set
}

// 同一类型的几个方法常在一段里互相对照。相关性接近时，优先采用先讲目标方法的原文。
var methodName = regexp.MustCompile(`^(?:[a-z_]\w*\.)+[a-z_]\w*$`)

func leadsMethod(text, word string) bool {
	if !strings.Contains(word, ".") || !methodName.MatchString(word) {
		return false
	}
	owner := word[:strings.LastIndexByte(word, '.')+1]
	for _, token := range passage.TechnicalTokens(text) {
		token = normalizeToken(token)
		if strings.HasPrefix(token, owner) && methodName.MatchString(token) {
			return word == token
		}
	}
	return false
}

func containsTerm(word, text string, tokens map[string]bool) bool {
	if !technicalTerm(word) {
		return strings.Contains(text, word)
	}
	if versionTerm.MatchString(word) {
		return tokens[strings.TrimPrefix(word, "v")] || tokens["v"+strings.TrimPrefix(word, "v")]
	}
	return tokens[word]
}

func selectSources(ctx context.Context, docs []search.Candidate, question, follow string) ([]evidence, bool) {
	keys := terms(question)
	phrases := technicalPhrases(question)
	subject := comparisonSubject(question)
	tasks := classifyTasks(question)
	pair := coordinated.FindStringSubmatch(question)
	scope := platformTool.FindStringSubmatch(question)
	if len(keys) == 0 {
		return nil, false
	}
	followKeys := terms(follow)
	var selected []evidence
	seen := map[idgen.ID]bool{}
	for rank, doc := range docs {
		if ctx.Err() != nil {
			return nil, false
		}
		if seen[doc.ID] || passage.Unsafe(doc.Title) {
			continue
		}
		seen[doc.ID] = true
		hasScope := len(scope) == 3 && slices.ContainsFunc(doc.Tags, func(tag string) bool {
			return strings.EqualFold(tag, scope[1])
		})
		var best evidence
		for _, b := range doc.Blocks {
			if b.Kind == "heading" || len(b.Text) > 32768 || len(b.Heading) > 2048 {
				continue
			}
			// 拒绝指令注入片段。技术讨论中的代码不执行，最多作为带来源的纯文本。
			if passage.Unsafe(b.Text) || passage.Unsafe(b.Heading) {
				continue
			}
			text := strings.TrimSpace(b.Text)
			if b.Kind != "code" && onlyLinks(text) {
				continue
			}
			if b.Kind == "code" {
				lines := strings.Split(text, "\n")
				if len(lines) < 3 {
					continue
				}
				text = strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
			}
			if text == "" {
				continue
			}
			// 只截取一个能独立阅读的短段落，防止截断选项、否定或版本条件。
			if utf8.RuneCountInString(text) > 220 {
				if end := strings.IndexAny(passage.Short(text, 220), "。！？\n"); end >= 0 {
					_, width := utf8.DecodeRuneInString(text[end:])
					text = strings.TrimSpace(text[:end+width])
				} else {
					continue
				}
			}
			if text == "" || passage.Redact(text) != text || !supportsObservation(question, text) || !supportsObservation(follow, text) {
				continue
			}
			all := doc.Title + " " + b.Heading + " " + text
			// 标签控制检索范围，正文判断中不能把标签当作命令或版本证据。
			words := lexicon(all)
			matches := map[string]bool{}
			quoteWords := lexicon(text)
			if hasScope && quoteWords[normalizeToken(scope[2])] {
				words[normalizeToken(scope[1])] = true
			}
			var hits, required, technicalHits, present, total, score int
			var focus, inQuote int
			var named, matchedName bool
			repeated := false
			mismatch := false
			for _, term := range keys {
				ok := containsTerm(term, all, words)
				if technicalTerm(term) {
					required++
					// 只共享示例数字时，不能把另一个工具的操作当作补充证据。
					if !numericExample.MatchString(term) {
						named = true
						matchedName = matchedName || ok
					}
					if ok {
						technicalHits++
						score += 8
						if leadsMethod(text, term) {
							score += 2
						}
					}
					if !ok && requiredEverywhere(term) {
						mismatch = true
					}
				}
				if ok {
					hits++
					matches[term] = true
					score += 2
					inText := containsTerm(term, text, quoteWords)
					if inText {
						score += 4
						present++
					}
					if !technicalTerm(term) && !genericAction.MatchString(term) {
						focus++
						if inText {
							inQuote++
							repeated = repeated || strings.Contains(doc.Title, term) || strings.Contains(b.Heading, term)
						}
					}
				}
				total++
			}
			// 拒绝仅标题命中、缺少明确环境或只共享宽泛名词的相似文章。
			partial := tasks.multiple && technicalHits > 0 && present >= 3 && technicalHits*2 >= required
			if mismatch || present == 0 || hits == 0 || !partial && required > 0 && technicalHits*3 < required*2 || required == 0 && hits*2 < total {
				continue
			}
			// 分清检查有效性和启动服务这两种意图。验证命令未必重复问题里的否定条件。
			validates := validationQuestion.MatchString(question) && validationAction.MatchString(text)
			// 长中文提问会产生许多跨词的双字组合。关注原文里出现的主题，
			// 同时避免只凭一个命令、标签或“使用、查看”等通用词作答。
			if required == 1 && total >= 3 && hits*3 < total && !validates {
				if inQuote == 0 || focus < 2 && !repeated {
					continue
				}
			}
			if len(phrases) > 0 && total-required >= 6 && focus == 0 && !validates && !asksCause.MatchString(question) {
				continue
			}
			if required > 0 && technicalHits == 0 || named && !matchedName {
				continue
			}
			// 同时覆盖命令和对象的原句应排在只命中工具名的通用操作前。
			if subject != "" && strings.Contains(text, subject) {
				score += 16
			}
			if explainsTerm(pair, text) {
				score += 14
			}
			if required > 1 && technicalHits == required {
				score += 8
			}
			for _, phrase := range phrases {
				if strings.Contains(strings.ToLower(text), phrase) {
					score += 10
				}
			}
			if b.Kind == "code" {
				score -= 4
			}
			if cause.MatchString(text) {
				score += 6
				if follow == "" && asksCause.MatchString(question) {
					score += 15
				}
			}
			if validates {
				score += 16
			} else if verification.MatchString(b.Heading+" "+text) && follow == "" {
				score -= 3
			}
			if follow != "" {
				unsupported := false
				for _, term := range followKeys {
					if containsTerm(term, all, words) {
						score += 8
						matches[term] = true
					} else if technicalTerm(term) && !slices.Contains(keys, term) {
						unsupported = true
					}
				}
				if unsupported {
					continue
				}
				if verification.MatchString(follow) && verification.MatchString(b.Heading+" "+text) {
					score += 20
				}
			}
			if score > best.score {
				best = evidence{Source: Source{PostID: doc.ID, Title: passage.Redact(doc.Title), Revision: doc.Revision, Anchor: b.Anchor, Heading: passage.Redact(b.Heading), Quote: text}, raw: b.Text, score: score, matches: matches, technical: technicalHits, required: required, present: present}
			}
		}
		if best.score > 0 {
			best.score = best.score*10 - rank
			selected = append(selected, best)
		}
	}
	slices.SortStableFunc(selected, func(a, b evidence) int { return b.score - a.score })
	if conflictingDefaults(selected) {
		return nil, true
	}
	return chooseComplementary(selected, keys, question, follow, phrases, tasks), false
}

func supplemental(question string) string {
	words := terms(question)
	var query []string
	for _, term := range words {
		if technicalTerm(term) {
			query = append(query, term)
		}
	}
	if len(query) == 0 {
		query = words
	}
	return strings.Join(query, " ")
}
