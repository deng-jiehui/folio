package answer

import (
	"strings"
	"testing"
	"unicode/utf8"

	"folio/internal/idgen"
)

func TestBundleChoosesComplementaryVerifiedExamples(t *testing.T) {
	samples := []string{
		"In a large project the snapshot command creates a local cache and indexes all objects.",
		"Run snapshot --inspect to inspect the cache header without changing the cache.",
		"Another alternative is to add a cache directory to the snapshot configuration.",
		"This fourth topic is not really related.",
	}
	var choices []window
	var scores []relevance
	for i, s := range samples {
		id, _ := idgen.New()
		choices = append(choices, window{
			evidence: evidence{Source: Source{PostID: id, Title: "Cache", Revision: 1, Quote: s, Heading: "回答 1", Anchor: "L5"}, archive: true},
			matched:  3, topic: true,
		})
		scores = append(scores, relevance{value: 6 - float64(i)*0.3, accepted: i < 3})
	}
	docs := bestWindow(choices, scores)
	if len(docs) < 2 || len(docs) > 3 {
		t.Fatal("互补窗口数需要有界", len(docs))
	}
	prompt, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: "如何在快照里查看缓存头？"}, conversation{}, docs)
	got := prompt[len(prompt)-1].Content
	if !strings.Contains(got, samples[0]) || !strings.Contains(got, samples[1]) || strings.Contains(got, samples[3]) || strings.Contains(got, docs[0].PostID.String()) {
		t.Fatal("不应遗漏合格片段或泄露内部标识", got)
	}
	visible := citedArchive(docs, "查看快照缓存头", "用 snapshot --inspect 可以只读核对缓存头。")
	if len(visible) != 1 || visible[0].Quote != samples[1] {
		t.Fatalf("必须选择支持回答的原句 %+v", visible)
	}
	var count int
	for _, s := range visible {
		count += utf8.RuneCountInString(s.Quote) + 4
	}
	if count > 300 {
		t.Error("公开摘录超限")
	}
}

func TestUnshownSourceStillControlsContinuation(t *testing.T) {
	fakeScoring(t)
	a := "Reading a record|" + strings.Replace(archiveBody, "Use highlight Cursor to change the cursor color in GUI Vim.", "Read the file and inspect all records with the record tool in a loop.", 1)
	b := "Reading a record|" + strings.Replace(archiveBody, "Use highlight Cursor to change the cursor color in GUI Vim.", "Use reader --head to read a single file record at a time.", 1)
	f := newFixture(a, b)
	s, calls := chatFixture(t, f, "使用 reader --head 查看一条记录。", "不应执行。")
	q := Question{Question: "How to read a file record?"}
	events, end, _ := turn(t, s, q, nil)
	if end.Code != "ok" || len(calls()) != 1 || !strings.Contains(calls()[0], "record tool") || !strings.Contains(calls()[0], "reader --head") {
		t.Fatal("没有获得两篇独立的参考", end.Code)
	}
	if len(paragraphs(events)) != 1 || !strings.Contains(paragraphs(events)[0].Text, "reader --head") {
		t.Fatal("对应原文不符", paragraphs(events))
	}
	q.FollowUp = "上面引用是什么意思？"
	q.Continuation = end.Continuation
	cc, ok := s.resume(q)
	if !ok || len(cc.Quotes) != 1 || len(cc.Revisions) != 2 || !strings.Contains(cc.Quotes[0], "reader --head") {
		t.Fatal("未区分显示的引用和依赖的帖子", cc)
	}
	delete(f.rows, f.docs[0].ID)
	_, end, _ = turn(t, s, q, nil)
	if end.Code != "withdrawn" || len(calls()) != 1 {
		t.Fatal("未显示的摘录也有权限依赖", end.Code)
	}
}

func TestContextIdentityAccountsForUnshownQuotes(t *testing.T) {
	docs := []evidence{{Source: Source{Quote: "Keep all records"}, bundle: 1}, {Source: Source{Quote: "A second fact"}, bundle: 2}}
	key := archiveDigest(docs)
	if len(key) != 64 {
		t.Fatal("摘要无效")
	}
	docs[0].Number = 1
	docs[0].URL = "local"
	if key != archiveDigest(docs) {
		t.Fatal("分配链接不能改变证据摘要")
	}
	docs[1].Quote = "Changed"
	if key == archiveDigest(docs) {
		t.Fatal("未显示的材料没有计入摘要")
	}
}

func TestUsefulCommandMaySupplementNearbyExplanation(t *testing.T) {
	id, _ := idgen.New()
	snippets := []window{
		{evidence: evidence{Source: Source{PostID: id, Revision: 1, Heading: "回答 1", Anchor: "L2", Quote: "The buffer is empty until you initialise the reader."}, archive: true}, topic: true, matched: 2, block: 1},
		{evidence: evidence{Source: Source{PostID: id, Revision: 1, Heading: "回答 1", Anchor: "L4", Quote: "r = reader(input)"}, archive: true}, topic: true, code: true, matched: 2, block: 3},
	}
	scores := []relevance{{value: 4, accepted: true}, {value: 2.5, accepted: true}}
	out := bestWindow(snippets, scores)
	if len(out) != 2 || out[1].bundle != out[0].bundle {
		t.Fatal("应保留同一回答的简短可用代码", out)
	}
	snippets[1].Heading = "回答 2"
	if out = bestWindow(snippets, scores); len(out) != 2 || out[0].bundle == out[1].bundle {
		t.Fatal("同帖的其他回答应当作为独立窗口，不可跨回答拼接")
	}
}

func TestNotEveryCandidateDeservesAttribution(t *testing.T) {
	docs := []evidence{
		{Source: Source{Quote: "publisher --replace /tmp/data"}, bundle: 1},
		{Source: Source{Quote: "publisher --background"}, bundle: 2},
	}
	if len(citedArchive(docs, "如何检查 publisher 工具的配置？", "执行 publisher --check。")) > 0 {
		t.Fatal("回答里的新参数没有依据")
	}
	// 生成失败时始终只展示前一组的原文。
	if v := citedArchive(docs, "", ""); len(v) != 1 || v[0].bundle != 1 {
		t.Fatal("降级展示错误")
	}
}

func TestAllowDistinctEvidenceInOnePost(t *testing.T) {
	id, _ := idgen.New()
	a := window{evidence: evidence{Source: Source{PostID: id, Revision: 1, Heading: "回答 1", Quote: "This starts a new job without waiting.", Anchor: "L1"}}, matched: 2}
	b := a
	b.Anchor = "L4"
	b.Quote = "The opposite mode allows you to block until the job finishes."
	scores := []relevance{{value: 6, accepted: true}, {value: 5.5, accepted: true}}
	if got := bestWindow([]window{a, b}, scores); len(got) != 2 {
		t.Fatal("同一帖子也有互补证据")
	}
	if got := bestWindow([]window{a, a}, scores); len(got) != 1 {
		t.Fatal("重复原句")
	}
}
