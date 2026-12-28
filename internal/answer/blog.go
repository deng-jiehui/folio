package answer

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"folio/internal/passage"
	"folio/internal/search"
)

// 识别由博客导入器产生的文章边界。仅有同名标签的社区帖仍走原路径。
var blogByline = regexp.MustCompile(`^\[博客原文\]\(https://(?:dev\.to|www\.cnblogs\.com|my\.oschina\.net)/[^)\s]+\) · `)

func articleEnd(p search.Candidate) int {
	if !slices.Contains(p.Tags, "技术博客") || len(p.Blocks) < 4 {
		return 0
	}
	n := len(p.Blocks)
	if p.Blocks[n-3].Text != "---" || !blogByline.MatchString(p.Blocks[n-2].Text) ||
		!strings.HasPrefix(p.Blocks[n-1].Text, "仅供本机检索研究，") {
		return 0
	}
	return n - 3
}

var reportQuestion = regexp.MustCompile(`(?i)那篇|文章中|文章里|那次实验|该文|(?:的|中)实测|作者(?:具体|建议|认为|把|如何)|(?:博客|文章|(?:的|中)实测).{0,42}(?:分别|结果|建议|记录|具体)|according to (?:the|this) (?:article|blog|post)`)
var privateReport = regexp.MustCompile(`这台|我的|我这|本机|我们|线上|生产环境|本项目|这个仓库|昨天|本次|这次|实时|现在的`)
var demonstrative = regexp.MustCompile(`这次(?:查找|访问|查询|请求|调用|读取|扫描|运算|拷贝)`)
var reportMetric = regexp.MustCompile(`(?:^|[^\pL])\d[\d,.]*%?`)
var reportSource = regexp.MustCompile(`(?i)博客|文章|那篇|那次实验|该文|作者|(?:^|\s)(?:dev|medium|blog|article|post)(?:\s|$)`)

// 指明第三方资料时，只能用实际检到并回查的原文回答；指向读者现场的值另行处理。
func isArticleQuestion(q string) bool {
	return reportQuestion.MatchString(q) && reportSource.MatchString(q) && !privateReport.MatchString(q) && !specificRun.MatchString(q)
}

var tableLine = regexp.MustCompile(`\s\|\s`)
var explanationZH = regexp.MustCompile(`(?:因此|因为|从而|原因|意味着|避免|只有|必须|可以|也就是说|如果|当.+时|改为|而不是|导致|不同|无需)`)

// 中文双字词组只作筛选信号。英文标识符仍由技术词边界和原有术语组核对。
func chineseOverlap(body string, words []string) float64 {
	n := 0
	for _, word := range words {
		if !technicalTerm(word) && strings.Contains(body, word) && !strings.Contains("文章中那个这个用户具体给出提供技术问题", word) {
			n++
		}
	}
	return min(3.6, 0.66*float64(n))
}

// 全文先做低成本筛选，精排只读少数候选及相邻块，长文章末尾也有入选机会。
// 不改写原文，保留原来的锚点、章节与段落序号供最终核验。
func articleBlocks(blocks []passage.Block, words []string, facts bool) map[int]bool {
	type match struct {
		at    int
		score float64
	}
	ranked := make([]match, 0, len(blocks))
	for i, b := range blocks {
		if len(b.Text) > 32768 || b.Kind == "heading" {
			continue
		}
		lower := strings.ToLower(b.Text)
		var val float64
		for _, word := range words {
			if !strings.Contains(lower, word) {
				continue
			}
			switch {
			case technicalTerm(word) && len(word) > 2:
				val += 1.35
			case !technicalTerm(word):
				val += 0.64
			default:
				val += 0.32
			}
		}
		if b.Kind == "code" {
			val += configLabel(b.Text, words)
		} else if term := termLead.FindStringSubmatch(b.Text); len(term) > 0 && slices.Contains(words, strings.ToLower(term[1])) {
			val += 2.5
		}
		if explanationZH.MatchString(b.Text) || directExplanation.MatchString(b.Text) {
			val += 0.45
		}
		if facts && tableLine.MatchString(b.Text) {
			val += 1.8
			label, _, _ := strings.Cut(strings.TrimPrefix(lower, "|"), "|")
			if slices.Contains(words, strings.TrimSpace(label)) {
				val += 5
			}
		}
		if utf8.RuneCountInString(b.Text) < 10 {
			val *= 0.35
		}
		ranked = append(ranked, match{i, val})
	}
	slices.SortStableFunc(ranked, func(a, b match) int { return descending(a.score, b.score) })
	keep := map[int]bool{0: true, 1: true}
	for _, item := range ranked[:min(10, len(ranked))] {
		keep[item.at] = true
		keep[item.at-1] = true
		keep[item.at+1] = true
		if facts && tableLine.MatchString(blocks[item.at].Text) {
			// 当选中的是数据行时，同时保留同一小表的列头和经过的行。
			for j := item.at - 1; j >= 0 && j >= item.at-12 && tableLine.MatchString(blocks[j].Text); j-- {
				keep[j] = true
				if !numericColumn.MatchString(blocks[j].Text) {
					break
				}
			}
		}
	}
	return keep
}

var numericCell = regexp.MustCompile(`[0-9]+(?:,[0-9]{3})*(?:\.[0-9]+)?`)
var introducingQuestion = regexp.MustCompile(`(?i)(?:问你|问道|有人问|面试题|这篇文章|本文将|\b(?:what is|in this (?:post|article|tutorial)|you will learn|we'll explore|we will explore)\b)`)

func valuesIn(text string) map[string]bool {
	set := map[string]bool{}
	for _, v := range numericCell.FindAllString(text, 128) {
		set[strings.ReplaceAll(v, ",", "")] = true
	}
	return set
}

// 特定实测表需同时命中标签和结果单元格。标题或用户已经给出的版本号不能代替数据。
func tableEvidence(quote, question, reply string) bool {
	if !isArticleQuestion(question) || !tableLine.MatchString(quote) {
		return true
	}
	header, cells, _ := strings.Cut(quote, "|")
	numbers := valuesIn(cells)
	if len(numbers) == 0 {
		return true
	}
	asked := valuesIn(question)
	// 如果回答将多个指标分句列举，数值必须出现在指标所在句。排除行号与版本号。
	names, given := lexicon(header), valuesIn(header)
	questionTerms := lexicon(question)
	hasNamedValues := false
	for _, line := range strings.FieldsFunc(reply, func(r rune) bool { return strings.ContainsRune("。；，;\n", r) }) {
		terms := lexicon(line)
		matched := false
		for w := range names {
			if len(w) >= 3 && terms[w] && questionTerms[w] && !numericExample.MatchString(w) && !strings.Contains(proseWords, " "+w+" ") {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		for v := range valuesIn(line) {
			if asked[v] || given[v] {
				continue
			}
			hasNamedValues = true
			if numbers[v] {
				return true
			}
		}
	}
	if hasNamedValues {
		return false
	}
	for v := range valuesIn(reply) {
		if numbers[v] && !asked[v] {
			return true
		}
	}
	return false
}

var settingKey = regexp.MustCompile(`(?m)(?:^|[\s,{])["']?([a-zA-Z_][a-zA-Z0-9_.-]{2,48})(?:["']\s*:\s*|\s*:\s+)[^\s:=]`)

// 明确出现用户所问字段的配置片段优先于安装记录或版本介绍。
func configLabel(text string, words []string) float64 {
	for _, m := range settingKey.FindAllStringSubmatch(text, 20) {
		if slices.Contains(words, strings.ToLower(m[1])) {
			return 3
		}
	}
	return 0
}

// 只有同时包含多组题面之外的连续汉字才补充中文引文。操作符和命令沿用精确对齐。
func chineseSupport(quote string, words []string, asked map[string]bool) float64 {
	if strings.ContainsAny(quote, "|=<>\x60") || cliAction.MatchString(quote) || invocation.MatchString(quote) || sqlExample.MatchString(quote) || len(requiredSymbols(quote)) > 0 {
		return 0
	}
	count := 0
	for _, w := range words {
		if !technicalTerm(w) && !asked[w] && strings.Contains(quote, w) {
			count++
		}
	}
	if count < 5 {
		return 0
	}
	return 1.35 + 0.30*float64(min(8, count))
}

var blogMeta = regexp.MustCompile(`(?i)^(?:最后(?:校验|更新|修订)(?:版本|时间|日期)?|(?:本|这)篇文章解决什么问题|版权声明|公众号[：:]|扫码关注|原文地址|相关链接|免责声明|关注作者|更新日志|copyright|last updated|table of contents|follow me|share this (?:post|article)|thanks for reading)`)
var numericColumn = regexp.MustCompile(`\|\s*[~≈<>=+\-]?\s*\d`)
var definedConcept = regexp.MustCompile(`(?i)\b(?:is (?:a|an|the)|refers to|means|also called|must never|how (?:it|they) works?|are used|is used|is called|should be|can only)\b|标准答案|通常是|是指|也称为|具体做法|根本办法`)

// 列头紧跟的第一行往往是默认条件。若问题明确给出行名，在同一连续表格中匹配行名。
// 各段在独立锚点校验，绝不把跨行拼接的字符串当作一句原文。
func matchingTableRow(parts []window, index int, words []string) *evidence {
	header := parts[index]
	if header.code || !tableLine.MatchString(header.Quote) || numericColumn.MatchString(header.Quote) {
		return nil
	}
	count := strings.Count(header.Quote, "|")
	for j := index + 1; j < len(parts) && j <= index+12; j++ {
		next := parts[j]
		if next.block != header.block+j-index || next.Heading != header.Heading || next.code ||
			strings.Count(next.Quote, "|") != count || !tableLine.MatchString(next.Quote) {
			break
		}
		label, _, _ := strings.Cut(strings.TrimPrefix(next.Quote, "|"), "|")
		label = strings.ToLower(strings.TrimSpace(label))
		if label != "" && slices.Contains(words, label) && utf8.RuneCountInString(header.Quote)+utf8.RuneCountInString(next.Quote) <= 292 {
			return &parts[j].evidence
		}
	}
	return nil
}

var termLead = regexp.MustCompile(`^([A-Z][A-Za-z0-9_+#.-]{1,24})\s*(?:的|[:：]|是|is\s|refers\s)`)
var shortLabel = regexp.MustCompile(`^([\p{Han}]{3,12})\s*[:：]`)

// 对比题里经常有多段平行定义。优先保留问题点名的对象或栏目，避免下一段引入无关对象。
func leadValue(t string, query string, words []string) float64 {
	if m := shortLabel.FindStringSubmatch(t); len(m) > 0 && strings.Contains(query, m[1]) {
		return 2.4
	}
	if m := termLead.FindStringSubmatch(t); len(m) > 0 {
		if slices.Contains(words, strings.ToLower(m[1])) {
			return 1.8
		}
		if len(m[1]) >= 3 && m[1] == strings.ToUpper(m[1]) {
			return -1.6
		}
	}
	return 0
}

// 表格须先通过数值检查。再确认第一列的指标名称也出现在问题和回答中。
func namedMeasurement(text string, query, response map[string]bool) bool {
	name, values, found := strings.Cut(strings.TrimPrefix(text, "|"), "|")
	if !found || !reportMetric.MatchString(values) {
		return false
	}
	for word := range lexicon(name) {
		if len(word) >= 3 && !numericExample.MatchString(word) && !strings.Contains(proseWords, " "+word+" ") && query[word] && response[word] {
			return true
		}
	}
	return false
}
