package answer

import (
	"strings"
	"testing"

	"folio/internal/idgen"
)

func taggedAdvice() []evidence {
	makePart := func(group int, anchor, quote string) evidence {
		return evidence{blog: true, archive: true, bundle: group, subject: "Index", Source: Source{
			PostID: idgen.ID{0: 1, 6: 112, 8: 128, 15: 31}, Revision: 2, Anchor: anchor, Heading: "处置", Quote: quote,
		}}
	}
	return []evidence{
		makePart(1, "L2", "首选方案：启用索引过滤器，启用 fastPredicate。"),
		makePart(1, "L4", "当时的实例名是 NodePoolA。"),
		makePart(2, "L6", "过渡方案：扩大 EdgeNode QueryCache 的容量。"),
		makePart(3, "L8", "QueryCache 的容量是 256。"),
		makePart(3, "L10", "此处记录了 NodePoolA 的 fastPredicate 初值。"),
	}
}

func TestTwoActionClaimsUseIndependentAnchors(t *testing.T) {
	q := "那篇文章中作者提出哪两项处置措施？"
	a := "过渡方案是扩大 EdgeNode 的 QueryCache 的容量。然后启用 fastPredicate，减轻检索负担。"
	docs := taggedAdvice()
	got := citedArchive(docs, q, a)
	if len(got) != 2 || got[0].Anchor != "L2" || got[1].Anchor != "L6" {
		t.Fatalf("每条建议都需单独指向其所在原句 %v", got)
	}
}

func TestDualReferenceMustNotMixSources(t *testing.T) {
	for _, change := range []func([]evidence){
		func(d []evidence) { d[2].PostID[15]++ },
		func(d []evidence) { d[2].Revision++ },
		func(d []evidence) { d[2].Heading = "另一种条件" },
		func(d []evidence) { d[2].blog = false },
		func(d []evidence) { d[2].Quote = "过渡方案：禁止扩大 EdgeNode QueryCache。" },
	} {
		docs := taggedAdvice()
		change(docs)
		got := citedArchive(docs, "作者在那篇文章中有什么建议？", "扩大 EdgeNode QueryCache。启用 fastPredicate。")
		if len(got) == 2 && got[0].bundle != got[1].bundle {
			t.Fatal("不得从其他文章、版本、章节或相反建议补齐引文")
		}
	}
}

func TestAttributePairsToSettingNotAnUnrelatedNote(t *testing.T) {
	q := "作者在那篇文章中给出的 DriverA 和 DriverB 结果是什么？"
	docs := taggedAdvice()[:3]
	docs[0].Quote = "DriverA and DriverB use the same BatchWriter. They are designed differently."
	docs[1].Quote = "DriverA and DriverB both call BatchWriter to flush."
	docs[2].Quote = "For DriverA and DriverB, after mode = STRICT they delivered 7,621 and 8,900 writes."
	reply := "DriverA 的 BatchWriter 达到 7621，DriverB 为 8900。这里 mode = STRICT。"
	got := citedArchive(docs, q, reply)
	if len(got) == 0 || got[0].Anchor != "L6" {
		t.Fatalf("包含完整参数与两项结果的句子应优先 %v", got)
	}
}

func TestMeasurementNeedsTheRightDirectionAndObjects(t *testing.T) {
	q := "文章中两组 ProviderA 和 ProviderB 将 OPTION 设置为 SAFE 后的吞吐是多少？"
	quote := "The experiment compared ProviderA and ProviderB. Both used OPTION mode = SAFE, delivering 5,100 and 6,400."
	ok := "ProviderA 为 5100，ProviderB 为 6400，设置是 OPTION mode = SAFE。"
	if !measuredPair(quote, q, ok) {
		t.Fatal("有效数据配对未通过")
	}
	for _, bad := range []string{
		"ProviderA 为 6400，ProviderB 为 5100，设置是 mode = SAFE。",
		"ProviderB 为 5100，ProviderA 为 6400，设置是 mode = SAFE。",
		"ProviderA 为 5100，ProviderB 为 6400，设置是 mode = FAST。",
		"ProviderA 为 5100，ProviderB 为 8400，设置是 mode = SAFE。",
		"ProviderA 为 -5100，ProviderB 为 6400，设置是 mode = SAFE。",
		"ProviderA 为 5100%，ProviderB 为 6400%，设置是 mode = SAFE。",
		"ProviderA 为 5100，ProviderB 为 6400，未使用 mode = SAFE。",
		"ProviderA 为 5100，ProviderB 为 6400，设置是 mode = SAFE，另有 mode = FAST。",
	} {
		if measuredPair(quote, q, bad) {
			t.Fatal("数值、对象或设置不同", bad)
		}
	}
}

func TestStepMustBeAffirmativeAndSpecific(t *testing.T) {
	for _, answer := range []string{"不用启用 QueryCache。", "启用 QueryCacheV2。", "不启用 QueryCache。", "不要启用 QueryCache。", "改为关闭 QueryCache。"} {
		if stepTarget("实际方案：启用 QueryCache。", answer) != "" {
			t.Fatal("相反含义或不同对象", answer)
		}
	}
}

func TestArticleSourcesRemainSeparateAcrossFollowup(t *testing.T) {
	fakeScoring(t)
	const title = "索引检索延时升高时的处置措施"
	const temporary = "过渡方案：扩大 EdgeNode QueryCache 的容量。"
	const regular = "长期方案：启用 fastPredicate，降低索引检索压力。"
	f := newFixture(title + "|" + strings.Join([]string{
		temporary,
		"这项临时措施不会改变分词结果。",
		"缓存观察指标可以通过面板查看。",
		regular,
		"观察新的过滤条件是否能降低索引检索压力。",
	}, "\n\n") + blogFooter)
	f.docs[0].Tags = []string{"技术博客", "索引"}
	s, calls := chatFixture(t, f, "扩大 EdgeNode 的 QueryCache 容量。长期启用 fastPredicate。", "第二条依据来自同一篇文章。")
	q := Question{Question: "那篇文章中索引检索延时升高的过渡方案和长期方案是什么？"}
	events, end, _ := turn(t, s, q, nil)
	ps := paragraphs(events)
	if end.Code != "ok" || end.Stats == nil || end.Stats.ArchiveChoice == 0 || end.Stats.ArchiveSecondary <= end.Stats.ArchiveChoice || len(ps) != 2 {
		t.Fatalf("未提供两组依据 %s %+v %+v", end.Code, end.Stats, ps)
	}
	expected := map[string]bool{temporary: true, regular: true}
	for j, p := range ps {
		if !expected[p.Text] || len(p.Citations) != 1 || p.Citations[0] != j+1 {
			t.Fatalf("原句和编号不符 %+v", ps)
		}
		delete(expected, p.Text)
	}
	q.Continuation = end.Continuation
	q.FollowUp = "这两条引用原文分别在说什么？"
	_, follow, _ := turn(t, s, q, nil)
	seen := calls()
	if follow.Code != "ok" || len(seen) != 2 || !strings.Contains(seen[1], temporary) || !strings.Contains(seen[1], regular) {
		t.Fatalf("追问没有带上已展示的原句 %s %d", follow.Code, len(seen))
	}
	f.rows[f.docs[0].ID].Revision++
	_, next, _ := turn(t, s, Question{Question: q.Question, FollowUp: "再说明一下第二条引用。", Continuation: follow.Continuation}, nil)
	if next.Code != "withdrawn" || len(calls()) != 2 {
		t.Fatal("修订后不能继续使用原文", next.Code)
	}
}
