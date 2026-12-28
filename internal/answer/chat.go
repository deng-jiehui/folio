package answer

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"folio/internal/idgen"
)

// 普通知识可以脱离社区独立解释。涉及现场事实、站内指代和指定标签的提问仍要有实际来源。
var needsRecord = regexp.MustCompile(`(?:这台|这个仓库|该仓库|本仓库|本项目|该项目|这次|上次|昨天|刚才那次|本次|现场|生产环境的|社区里|这篇帖|这篇文章|原帖|帖子里|哪篇帖|站内|文中提到)`)
var overview = regexp.MustCompile(`(?i)特点|特性|优缺点|优点|缺点|优势|劣势|概述|讲讲|介绍|通俗|入门|原理|适合|用途|举例|例子|对比|有什么用|是什么|什么是|解释|区别|相比|设计思路|总结|示例|写一|代码|how does|what (?:is|are)|explain|overview`)

var previousReference = regexp.MustCompile(`(?:引用|原帖|上面那篇|这篇帖|该帖|文中提到|这篇文章|社区案例|\[\d{1,3}\])`)

func asksAboutSource(q Question, c conversation) bool {
	return q.FollowUp != "" && len(c.Quotes) > 0 && len(c.Revisions) > 0 && previousReference.MatchString(q.FollowUp)
}

var personal = regexp.MustCompile(`我(?:这边|们)?的|我们(?:线上|生产|部署|运行|环境)|本机(?:当前|现在|实际)`)

// 回退、重跑等操作的相对位置不要求知道实际运行结果。其他现场描述仍需依据。
var relativeStep = regexp.MustCompile(`(?:上次|上一次|刚才那次|这次|本次)`)

// 用户提供的结构化数据可以直接解释。标签要与取值对应，不能用任意出现的数字代替。
var suppliedField = []struct {
	label string
	value *regexp.Regexp
}{
	{"端口", regexp.MustCompile(`(?i)(?:\b(?:listen|port|bind)\b|(?:监听)?端口)\s*(?:[:=是为]|显示|设置为|为)?\s*(?:(?:[0-9.]+|\[::\]):)?[0-9]{1,5}\b`)},
	{"退出码", regexp.MustCompile(`(?i)(?:\$\?|\b(?:exit[ _-]?(?:code|status)|errorlevel)\b|退出(?:状态|码))\s*(?:[:=是为]|显示|输出|返回)?\s*-?[0-9]{1,4}\b`)},
	{"状态码", regexp.MustCompile(`(?i)(?:\bHTTP/[12](?:\.[01])?|(?:响应)?状态码|status(?:_code)?)\s*(?:[:=是为]|显示|返回)?\s*[1-5][0-9]{2}\b`)},
}

var literalSeries = regexp.MustCompile(`[\[（(]\s*-?\d+(?:\s*[,，]\s*-?\d+){2,}\s*[\]）)]`)

func suppliedObservation(q string) bool {
	if observedAt.MatchString(q) || specificRun.MatchString(q) || personal.MatchString(q) {
		return false
	}
	// 列表、区间等题设中的值可以由输入推算，不能用来推测机器的端口等观测量。
	if literalSeries.MatchString(q) && valueLabel.FindString(q) == "" && !strings.Contains(q, "实际") {
		return true
	}
	// 多个不同数值不能确定属于哪一次，继续走原有的证据检查。
	for _, f := range suppliedField {
		if strings.Contains(q, f.label) && len(f.value.FindAllString(q, 2)) == 1 {
			return true
		}
	}
	return false
}

var unknownIdentifier = regexp.MustCompile(`^[A-Za-z0-9_.-]{14,}$`)
var compoundName = regexp.MustCompile(`[a-z][A-Z]|[a-z][._-][a-z]`)

var usesConversation = regexp.MustCompile(`刚才|上文|上面|前面|之前|最初|最早|约定|说过|提到|设定|修改后|改完|示例中|例子里|对话中`)
var suppliedNumber = regexp.MustCompile(`^\s*(?:改成|改为|换成|调整为|设置成|设置为|设成|设为|定为|等于|为|是|[:：=])?\s*[\x60"“]?[+-]?[0-9]+`)

// 用户在对话里约定的参数可以复述。不能拿上次模型举的数字回答机器实际用了多少。
func recallsSetting(q string, c conversation) bool {
	if !usesConversation.MatchString(q) || specificRun.MatchString(q) || observedAt.MatchString(q) {
		return false
	}
	label := valueLabel.FindString(q)
	if label == "" {
		return false
	}
	for i := len(c.Turns) - 1; i >= 0; i-- {
		ask := c.Turns[i].Ask
		for _, index := range valueLabel.FindAllStringIndex(ask, -1) {
			if ask[index[0]:index[1]] == label && suppliedNumber.MatchString(ask[index[1]:]) {
				return true
			}
		}
	}
	return false
}

func canExplain(q Question, c conversation) bool {
	current := q.Question
	if q.FollowUp != "" {
		current = q.FollowUp
	}
	if asksAboutSource(q, c) {
		return slices.ContainsFunc(c.Quotes, func(text string) bool { return supportsObservation(current, text) })
	}
	method := procedure.MatchString(current) && !measurement.MatchString(current) && !specificRun.MatchString(current)
	record := current
	if method {
		record = relativeStep.ReplaceAllString(record, "")
	} else if !measurement.MatchString(current) && !specificRun.MatchString(current) && !concreteValue.MatchString(current) {
		record = demonstrative.ReplaceAllString(record, "")
	}
	if needsRecord.MatchString(record) || personal.MatchString(current) && !method {
		return false
	}
	if !supportsObservation(current, "") && !suppliedObservation(current) {
		return q.FollowUp != "" && recallsSetting(current, c)
	}
	if len(c.Turns) > 0 {
		return true
	}
	// 限定标签的搜索只在问题明确涉及该主题时独立讲解，否则不能跨标签引入内容。
	if len(terms(q.Question)) == 0 || (q.Tag != "" && !containsTerm(normalizeToken(q.Tag), q.Question, lexicon(q.Question))) {
		return false
	}
	// 随机标识符或项目内部代号很容易被误当作真实的技术名词。
	return !unknownIdentifier.MatchString(strings.TrimSpace(current)) || compoundName.MatchString(current)
}

func (s *Service) checkHistory(ctx context.Context, c conversation, tag string) error {
	if len(c.Revisions) == 0 {
		return nil
	}
	ids := make([]idgen.ID, 0, len(c.Revisions))
	for id := range c.Revisions {
		ids = append(ids, id)
	}
	rows, err := s.posts.PublicPosts(ctx, ids)
	if err != nil {
		return err
	}
	for id, v := range c.Revisions {
		row := rows[id]
		if row == nil || row.Hidden || row.Revision != v || tag != "" && !slices.Contains(row.Tags, tag) {
			return errWithdrawn
		}
	}
	return nil
}

// 概述题可选用讨论同一主题的案例，相关性还要用生成后的正文再次确认。
func exampleSubject(q Question) string {
	if q.FollowUp != "" || !overview.MatchString(q.Question) || !canExplain(q, conversation{}) || verification.MatchString(q.Question) {
		return ""
	}
	var topic string
	for _, word := range terms(q.Question) {
		if !technicalTerm(word) {
			continue
		}
		if topic != "" || len(word) < 2 || numericExample.MatchString(word) {
			return ""
		}
		topic = word
	}
	return topic
}

// 生成的 Markdown 与可定位的逐字摘录走不同事件。模型没有创建链接和来源编号的权限。
func (s *Service) reply(ctx context.Context, q Question, c conversation, docs []evidence, stats *Stats, start time.Time, send func(Event) bool, fail func(error)) {
	mode := "chat"
	emit := func(e Event) bool { e.Mode = mode; return send(e) }
	check := func(original bool) bool {
		then := time.Now()
		err := s.checkHistory(ctx, c, q.Tag)
		if err == nil && len(docs) > 0 {
			err = s.verify(ctx, docs, q.Tag, original)
		}
		stats.VerificationMS += elapsed(then)
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			fail(err)
			return false
		}
		return true
	}
	if !check(true) {
		return
	}
	current := q.Question
	if q.FollowUp != "" {
		current = q.FollowUp
	}
	// 概念题先讲清主题，不能让主题相近的局部排错帖子代替概述。
	broad := overview.MatchString(current) && !needsRecord.MatchString(current) && supportsObservation(current, "")
	if q.FollowUp != "" && !verification.MatchString(current) && !needsRecord.MatchString(current) {
		// 上文的示例不能挤掉新的问题，必要的旧材料已包含在经重新核验的上下文中。
		docs = slices.DeleteFunc(docs, func(v evidence) bool { _, old := c.Revisions[v.PostID]; return old })
	}
	if verification.MatchString(current) {
		broad = false
	}
	if broad && len(docs) > 1 && !docs[0].archive {
		docs = docs[:1]
	}
	var answer strings.Builder
	first := func() {
		if stats.FirstMS == 0 {
			stats.FirstMS = elapsed(start)
		}
	}
	shown := docs
	cite := func() bool {
		for i, v := range shown {
			v.Number = i + 1
			if !check(false) || !emit(Event{Name: "sources", Sources: []Source{v.Source}}) {
				return false
			}
			text := v.Quote
			if risk.MatchString(text) {
				text = warning + text
			}
			if !check(false) || !emit(Event{Name: "paragraph", Text: text, Citations: []int{v.Number}}) {
				return false
			}
			if v.archive {
				if stats.ArchiveChoice == 0 {
					stats.ArchiveChoice = v.bundle
				} else if v.bundle != stats.ArchiveChoice {
					// 同篇文章的两项独立建议保留各自的原始组号和定位。
					stats.ArchiveSecondary = v.bundle
				}
			}
			first()
			answer.WriteString(text + "\n")
		}
		return true
	}
	// 归档回答先作为经核验的依据，正文后再展示原句，避免英文摘录挤掉直接解答。
	archived := len(docs) > 0 && docs[0].archive
	if archived {
		stats.ArchiveDigest = archiveDigest(docs)
		stats.ArchiveWindows = docs[len(docs)-1].bundle
		shown = citedArchive(docs, current, "")
	}
	if !broad && !archived && !cite() {
		return
	}
	if !emit(Event{Name: "status", Code: "writing", Text: "正在组织回答"}) {
		return
	}
	var prose strings.Builder
	started := time.Now()
	before := stats.VerificationMS
	var stopped bool
	write := func(text string) bool {
		if !check(false) || !emit(Event{Name: "prose", Text: text}) {
			stopped = true
			return false
		}
		first()
		prose.WriteString(text)
		answer.WriteString(text)
		return true
	}
	// 泛问只提供问题和历史，避免相近的一个检索片段主导整篇解释。
	grounding := docs
	if broad && !archived {
		grounding = nil
	}
	reason := s.complete(ctx, q, c, grounding, stats, func() bool { return check(false) }, write)
	stats.ModelMS = max(0, elapsed(started)-(stats.VerificationMS-before))
	if stopped || reason == "failed_check" || !check(false) {
		return
	}
	switch {
	case reason != "":
		stats.Fallback = reason
		if prose.Len() != 0 {
			emit(Event{Name: "error", Code: reason, Text: "生成中断，已保留收到的内容，可重试本轮。"})
			return
		}
		if len(docs) == 0 {
			emit(Event{Name: "error", Code: reason, Text: "暂时无法生成解答，请稍后重试。"})
			return
		}
		mode = "extract"
		if !emit(Event{Name: "status", Code: reason, Text: "模型暂不可用，以下为已核验原文。"}) {
			return
		}
		if (broad || archived) && !cite() {
			return
		}
	case archived:
		shown = citedArchive(docs, current, prose.String())
		if !cite() {
			return
		}
	case broad:
		// 只有涉及同一具体技术点时才附原帖案例，没有相符资料则只输出正文。
		if len(docs) > 0 && relatedExample(prose.String(), current, docs[0].Quote) {
			if !cite() {
				return
			}
		} else {
			docs = nil
		}
	}
	if !check(false) {
		return
	}
	// 后附的社区案例不是用户要求实现的功能。保留权限依赖，不将案例混入模型对上轮回答的记忆。
	history := answer.String()
	if (broad || archived) && mode == "chat" {
		history = prose.String()
	}
	if archived {
		// 追问原文只用读者看到的编号。所有参与生成的材料都必须随上下文继续做权限复核。
		if c.Revisions == nil {
			c.Revisions = map[idgen.ID]uint64{}
		}
		for _, doc := range docs {
			c.Revisions[doc.PostID] = doc.Revision
		}
		c.Quotes = nil
		docs = shown
	}
	token := s.remember(c, q, history, docs)
	emit(Event{Name: "done", Code: "ok", Continuation: token})
}

// 同一技术概念可能在帖子用中文、在讲解中用英文。别名只补足概念匹配，不改变原文。
var conceptNames = map[string]string{
	"channel": "通道", "goroutine": "协程", "coroutine": "协程",
	"index": "索引", "transaction": "事务", "timeout": "超时", "concurrency": "并发",
	"cache": "缓存", "deadlock": "死锁", "thread": "线程", "compiler": "编译",
}

func relatedExample(answer, question, quote string) bool {
	original := terms(question)
	words := lexicon(answer)
	for word, alias := range conceptNames {
		if words[word] || words[word+"s"] {
			answer += " " + alias
		}
	}
	count := 0
	for _, term := range terms(quote) {
		if slices.Contains(original, term) || genericAction.MatchString(term) {
			continue
		}
		if containsTerm(term, answer, words) {
			if technicalTerm(term) && utf8.RuneCountInString(term) >= 3 {
				return true
			}
			count++
		}
	}
	return count >= 2
}
