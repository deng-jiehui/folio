package answer

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"folio/internal/intent"
	"folio/internal/passage"
	"folio/internal/search"
)

const (
	quoteLimit  = 296
	windowLimit = 32
)

var sentenceEnd = regexp.MustCompile(`[.!?。！？](?:[ \t\n]+|$)`)
var outputLabel = regexp.MustCompile(`(?i)^(?:expected |example |actual )?(?:output|results?|example run|console|logs?|traceback|stack trace|输出|结果)\s*[:：]?$`)
var dangerousArchive = regexp.MustCompile(`(?i)(?:\bgit\s+(?:clean\b|reset\s+--hard\b|push\s+(?:-f|--force)\b|checkout\s+--|restore\s+--\s)|\bdocker\s+(?:stop|kill|(?:system\s+|image\s+|volume\s+|container\s+|network\s+)?prune|rmi)\b|\b(?:systemctl\s+(?:stop|disable)|shutdown|reboot|chmod\s+-R|sudo\s+rm)\b)`)

var attribution = regexp.MustCompile(`(?i)(?:^|[\s(])@[\pL\pN][\pL\pN_-]+(?:[\s.,:;!?)]|$)`)
var uncertainExample = regexp.MustCompile(`(?i)\b(?:untested|not tested|haven't tested|not sure (?:if|whether)|can't verify|don't know if|doesn't work|does not work|incorrect example|this fails)\b`)
var nonProgram = regexp.MustCompile(`(?i)^(?:[^\pL]+|(?:map\[.+\]\s*)+|(?:[a-f0-9]{12,}\s*)+)$`)
var writesData = regexp.MustCompile(`(?im)^\s*(?:[$#>]\s*)?(?:update\s+\S+\s+set\b|insert\s+into\b|alter\s+|git\s+(?:push|commit|merge|rebase|pull|checkout|switch)\b|docker\s+(?:run|build|push|pull)\b|(?:cp|mv|touch|mkdir|chmod)\s+)`)
var readOnly = regexp.MustCompile(`(?i)只读|不(?:要|会|用|需|能|再|想)?(?:提交|推送|修改|改动|变更|复制|覆盖)|保留原数据|without (?:push|copy|committ|writ|chang|modif)|\bread[- ]only\b`)

// 每个窗口都是可逐字回查的连续原文。只在完整句末换窗口，代码围栏不得截断。
func archivePieces(b passage.Block) []string {
	if !answerHeading.MatchString(b.Heading) {
		return nil
	}
	return excerptPieces(b)
}

func excerptPieces(b passage.Block) []string {
	if len(b.Text) > 32768 || passage.Unsafe(b.Text) || passage.Unsafe(b.Heading) || passage.Redact(b.Heading) != b.Heading {
		return nil
	}
	text := strings.TrimSpace(b.Text)
	if strings.Contains(text, "已脱敏") || strings.Contains(text, "[原回答]") || strings.HasPrefix(text, "节选自") ||
		linkText.MatchString(text) || passage.Redact(text) != text || risk.MatchString(text) || dangerousArchive.MatchString(text) {
		return nil
	}
	switch b.Kind {
	case "code":
		lines := strings.Split(text, "\n")
		if len(lines) < 3 || (!strings.HasPrefix(lines[0], "```") && !strings.HasPrefix(lines[0], "~~~")) {
			return nil
		}
		tick := lines[0][:1]
		fence := len(lines[0]) - len(strings.TrimLeft(lines[0], tick))
		last := strings.TrimSpace(lines[len(lines)-1])
		if len(last) < fence || strings.Trim(last, tick) != "" {
			return nil
		}
		code := strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
		if len(code) < 5 || nonProgram.MatchString(code) || utf8.RuneCountInString(code) > quoteLimit {
			return nil
		}
		return []string{code}
	case "text":
		if outputLabel.MatchString(text) || attribution.MatchString(text) {
			return nil
		}
	default:
		return nil
	}
	var out []string
	emit := func(s string) {
		s = strings.TrimSpace(s)
		if len(s) >= 16 && utf8.RuneCountInString(s) <= quoteLimit &&
			!strings.HasSuffix(s, "?") && !strings.HasSuffix(s, "？") && !strings.HasSuffix(s, ":") && !strings.HasSuffix(s, "：") {
			out = append(out, s)
		}
	}
	if utf8.RuneCountInString(text) <= quoteLimit {
		emit(text)
		return out
	}
	start, prev := 0, 0
	for _, m := range sentenceEnd.FindAllStringIndex(text, 80) {
		if utf8.RuneCountInString(text[start:m[1]]) > quoteLimit {
			emit(text[start:prev])
			start = prev
			if len(out) >= 5 {
				return out
			}
		}
		prev = m[1]
	}
	if utf8.RuneCountInString(text[start:]) > quoteLimit {
		emit(text[start:prev])
		start = prev
	}
	emit(text[start:])
	return out
}

// 一个概念的多个译名只贡献一次。数字、短参数和命令不能用任意子串匹配。
type signal struct {
	words  []string
	weight float64
}

func questionSignals(q intent.EvidenceQuery) []signal {
	const commonHints = " data file field first record user contains preserve distinct local command changes value output task read text only return running current default instance object specific access number "
	var list []signal
	for _, g := range q.Groups {
		weight := 1.0
		if strings.Contains(commonHints, " "+g[0]+" ") {
			weight = 0.55
		} else if len(q.Tags) > 0 && strings.EqualFold(q.Tags[0], g[0]) {
			weight = 0.3
		}
		list = append(list, signal{words: g, weight: weight})
	}
	return list
}

func coverage(text string, signals []signal) float64 {
	tokens := lexicon(text)
	for t := range tokens {
		if strings.HasPrefix(t, "--") {
			tokens[strings.TrimPrefix(t, "--")] = true
		}
	}
	body := " " + strings.Join(strings.Fields(strings.ToLower(text)), " ") + " "
	var value float64
	for _, s := range signals {
		for _, w := range s.words {
			if tokens[w] || (strings.Contains(w, " ") && strings.Contains(body, " "+w+" ")) {
				value += s.weight
				break
			}
		}
	}
	return value
}

func tagMatch(tags, candidates []string) bool {
	return slices.ContainsFunc(tags, func(v string) bool { return slices.Contains(candidates, v) })
}

type window struct {
	evidence
	other             *evidence
	pos, block        int
	code              bool
	topic             bool
	titleMatch        float64
	priority, matched float64
	han               float64
	report            bool
	label             float64
}

func (p window) text() string {
	if p.other != nil {
		return p.Quote + "\n" + p.other.Quote
	}
	return p.Quote
}

func pairable(a, b window) bool {
	return a.Quote != b.Quote && a.Heading == b.Heading && (!a.code || !b.code) && b.block == a.block+1 &&
		utf8.RuneCountInString(a.Quote)+utf8.RuneCountInString(b.Quote) <= 292
}

var ascending = regexp.MustCompile(`(?i)升序|从小到大|\bascending\b`)
var descendingOnly = regexp.MustCompile(`(?i)reverse\s*=\s*true|\blambda\s+\w+\s*:\s*\(?\s*-\w+|\border by\s+\S+\s+desc\b|降序排列|sorted? (?:in )?descending order`)
var exampleOutput = regexp.MustCompile(`(?im)^\s*(?:\[\s*\.{3}\s*\]\s*$|error:\s+|REPOSITORY\s+TAG|CONTAINER ID\s+IMAGE|Traceback \(most recent|ERROR\s+\d+|Remote branches?:\s*$|(?:[0-9]+|[a-f0-9]{12})\s+(?:[0-9]+|[a-f0-9]{12})\s+)`)

type constraints struct {
	signals       []signal
	tool          string
	focus         intent.EvidenceQuery
	readonly      bool
	ascendingOnly bool
	symbols       []string
	words         []string
	query         string
	report        bool
}

func postWindows(doc search.Candidate, pos int, rules constraints) []window {
	if passage.Unsafe(doc.Title) || doc.Title == "" || doc.Revision == 0 {
		return nil
	}
	title := passage.Redact(doc.Title)
	signals, tool := rules.signals, rules.tool
	topical := tagMatch(doc.Tags, rules.focus.Tags)
	if rules.focus.Explicit && !topical && len(doc.Tags) > 0 && !lexicon(title)[strings.ToLower(rules.focus.Tags[0])] {
		return nil
	}
	var parts []window
	blocks := doc.Blocks[:min(len(doc.Blocks), 128)]
	var keep map[int]bool
	blog := articleEnd(doc) > 0
	if blog {
		blocks = doc.Blocks[:articleEnd(doc)]
		keep = articleBlocks(blocks, rules.words, rules.report)
	}
	for i, b := range blocks {
		if blog && (!keep[i] || blogMeta.MatchString(strings.TrimSpace(b.Text))) {
			continue
		}
		if b.Kind == "code" && (i > 0 && outputLabel.MatchString(strings.TrimSpace(doc.Blocks[i-1].Text)) || exampleOutput.MatchString(b.Text)) {
			continue
		}
		pieces := archivePieces
		if blog {
			pieces = excerptPieces
		}
		for _, text := range pieces(b) {
			if rules.ascendingOnly && descendingOnly.MatchString(text) || uncertainExample.MatchString(text) ||
				rules.readonly && (writesData.MatchString(text) || strings.Contains(strings.ToLower(text), "git push ")) {
				continue
			}
			ev := evidence{Source: Source{PostID: doc.ID, Revision: doc.Revision, Title: title, Anchor: b.Anchor, Heading: b.Heading, Quote: text}, archive: true, blog: blog, raw: b.Text}
			if topical {
				ev.subject = rules.focus.Tags[0]
			}
			w := window{evidence: ev, pos: pos, block: i, code: b.Kind == "code"}
			if blog {
				if w.code {
					w.label = configLabel(text, rules.words)
				} else {
					w.label = leadValue(text, rules.query, rules.words)
				}
			}
			parts = append(parts, w)
		}
	}
	var candidates []window
	titleHasTool := tool == "" || lexicon(title)[tool]
	titleMatch := coverage(title, signals)
	if blog {
		titleMatch += chineseOverlap(title, rules.words)
	}
	for i, p := range parts {
		if i+1 < len(parts) && pairable(p, parts[i+1]) && (!blog || (parts[i+1].label >= 0 && p.label >= 0)) {
			next := parts[i+1]
			// 一段例子或比较可跨两个连续原文块。首尾各自保留证据，避免错配不同答案。
			if p.code || next.code || coverage(next.Quote, signals) > 0 && coverage(p.Quote, signals) > 0 ||
				blog && (chineseOverlap(p.Quote+next.Quote, rules.words) > 0 || (tableLine.MatchString(p.Quote) && tableLine.MatchString(next.Quote))) {
				p.other = &parts[i+1].evidence
			}
		}
		if blog && rules.report {
			if row := matchingTableRow(parts, i, rules.words); row != nil {
				p.other = row
			}
		}
		body := p.text()
		if !rules.accepts(body, titleHasTool) {
			continue
		}
		p.matched = coverage(body, signals)
		if blog {
			p.han = chineseOverlap(body, rules.words)
			p.matched += p.han
			p.report = rules.report
		}
		p.topic, p.titleMatch = topical, titleMatch
		p.priority = utility(p) + math.Min(6, p.matched) + 0.40*math.Min(5, titleMatch) - 0.10*float64(pos)
		if topical {
			p.priority += 1.5
		}
		if blog {
			p.priority += p.label
			if p.other != nil && i+1 < len(parts) && p.other.Anchor == parts[i+1].Anchor && parts[i+1].label > 0 {
				p.priority += 0.55 * parts[i+1].label
			}
		}
		if blog && definedConcept.MatchString(body) {
			p.priority += 0.68
		}
		if blog && introducingQuestion.MatchString(body) && !explanationZH.MatchString(body) {
			p.priority -= 1.7
		}
		if blog && rules.report && tableLine.MatchString(body) {
			p.priority += 1.5
		}
		if strings.HasSuffix(p.Heading, "已采纳") {
			p.priority += 0.55
		}
		if p.other != nil {
			p.priority += 0.65
		} else if p.code {
			p.priority += 0.25
		}
		candidates = append(candidates, p)
	}
	slices.SortStableFunc(candidates, func(a, b window) int { return descending(a.priority, b.priority) })
	// 首选不同回答，保留同一回答的其他段落在第二轮竞争。
	var diverse, rest []window
	seen := map[string]bool{}
	for _, p := range candidates {
		if seen[p.Heading] {
			rest = append(rest, p)
			continue
		}
		seen[p.Heading] = true
		diverse = append(diverse, p)
	}
	return append(diverse, rest...)
}

func descending(a, b float64) int {
	if a > b {
		return -1
	}
	if a < b {
		return 1
	}
	return 0
}

func windowsFor(posts []search.Candidate, query string) []window {
	var tool string
	if match := namedTool.FindStringSubmatch(query); len(match) > 1 {
		tool = strings.TrimRight(strings.ToLower(match[1]), ".")
		if tool == "the" || tool == "an" || tool == "this" {
			tool = ""
		}
	}
	focus := intent.ForEvidence(query)
	rules := constraints{symbols: requiredSymbols(query), signals: questionSignals(focus), tool: tool, focus: focus, readonly: readOnly.MatchString(query), ascendingOnly: ascending.MatchString(query) && !strings.Contains(strings.ToLower(query), "descending") && !strings.Contains(query, "降序")}
	rules.query = query
	rules.words = terms(query)
	// 长文筛选也要看双语主题词，避免中文提问只能匹配到英文标题中的语言名。
	for _, group := range focus.Groups {
		for _, word := range group[:min(len(group), 2)] {
			if len(word) > 2 && !slices.Contains(rules.words, word) {
				rules.words = append(rules.words, word)
			}
		}
	}
	rules.words = rules.words[:min(40, len(rules.words))]
	rules.report = isArticleQuestion(query)
	var candidates []window
	for i, p := range posts[:min(22, len(posts))] {
		options := postWindows(p, i, rules)
		for j, opt := range options[:min(8, len(options))] {
			// 优先保留不同帖的代表片段，避免一篇长帖占满整批。
			switch j {
			case 0:
				opt.priority += 2.5
			case 1:
				opt.priority += 0.55
			}
			candidates = append(candidates, opt)
		}
	}
	slices.SortStableFunc(candidates, func(a, b window) int { return descending(a.priority, b.priority) })
	seen := map[string]bool{}
	selected := make([]window, 0, windowLimit)
	for _, p := range candidates {
		text := p.text()
		if seen[text] {
			continue
		}
		seen[text] = true
		selected = append(selected, p)
		if len(selected) == windowLimit {
			break
		}
	}
	return selected
}
