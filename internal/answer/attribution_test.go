package answer

import (
	"testing"

	"folio/internal/idgen"
)

func citeFixture(sets ...[]string) []evidence {
	var docs []evidence
	for i, group := range sets {
		id, _ := idgen.New()
		for _, text := range group {
			docs = append(docs, evidence{Source: Source{PostID: id, Revision: 1, Quote: text}, bundle: i + 1, archive: true})
		}
	}
	return docs
}

func TestAttributionMustMatchTheActualOperation(t *testing.T) {
	for _, item := range []struct{ question, reply, unrelated string }{
		{"Git how to change branch settings?", "使用 git branch --unset-upstream。", "git push --unset-upstream origin topic"},
		{"How to undo a local change in git?", "可以执行 git reset --keep HEAD~1。", "git reset --mixed HEAD~1"},
		{"如何更改包管理器设置？", "使用 npm config set color false。", "npm install color"},
		{"How to sort records by a field?", "使用 sorted(rows, key=lambda x: x.key)。", "list(set(rows))"},
		{"如何按参数选择？", "用工具 tool --mode=safe 查看。", "Run tool --mode=force to update."},
		{"怎样查磁盘空间？", "运行 du -sh . 查看当前用量。", "This works for me, I hope it helps!"},
		{"如何用 Python 统计频率？", "调用 Counter(data) 得出结果。", "print(len(data))"},
	} {
		docs := citeFixture([]string{item.unrelated})
		if got := citedArchive(docs, item.question, item.reply); len(got) != 0 {
			t.Errorf("同主题的其他操作不应作为依据 %q: %v", item.unrelated, got)
		}
	}
}

func TestCiteOnlyCompatibleExamples(t *testing.T) {
	for _, tc := range []struct{ answer, raw string }{
		{"对行分组执行 SELECT name, count(*) FROM log GROUP BY name HAVING COUNT(*) > 2", "SELECT COUNT(DISTINCT name) FROM log"},
		{"用 awk '{total[$2]++}' files 聚合第二列。", "awk '{total[$4]++}' files"},
		{"sorted(events, key=lambda e: e['date'])", "sorted(events, key=lambda e: e['id'])"},
		{"git restore --staged -- config puts HEAD in the index.", "To see changes between HEAD and the worktree for config.txt, run"},
		{"SELECT MAX(price) FROM products WHERE price < 100", "SELECT price FROM products ORDER BY price LIMIT 1"},
		{"Run git push --tags for all tags.", "In the second example #1 and #2 use git push --tags."},
		{"执行 sort -k3,3n list", "sort -k1,1 -k3,3n list"},
		{"用 ssh -p 10022 host 连接。", "ssh -p 10022 host\nPermission denied (publickey)"},
	} {
		if len(citedArchive(citeFixture([]string{tc.raw}), "", tc.answer)) > 0 {
			t.Errorf("不同条件或错误演示进入引用 %q", tc.raw)
		}
	}
	if len(citedArchive(citeFixture([]string{"Specify --jobs=N to set the worker count."}), "", "可以传入 --jobs=4 允许并行。")) == 0 {
		t.Error("不应丢掉带占位符的同一参数的解释")
	}
}

func TestKeepOnlySupportingSentenceWithinBundle(t *testing.T) {
	const good = "The parser accepts a custom separator using parse_data(source, sep)."
	const reply = "可以把分隔符作为第二个位置参数传给 parse_data(source, sep)。"
	for _, texts := range [][]string{
		{good, "Thanks and have fun!"},
		{"This is my favourite solution.", good},
	} {
		options := citeFixture([]string{"You can find a similar parser: read_data(source)."}, texts)
		got := citedArchive(options, "如何自定义解析分隔符？", reply)
		if len(got) != 1 || got[0].Quote != good || got[0].bundle != 2 {
			t.Errorf("必须只展示有用的原句 %+v", got)
		}
	}
}

func TestNeverLoseBothHalvesOfSupportedComparison(t *testing.T) {
	options := citeFixture([]string{"Use cloudctl list --all to show all tasks.", "Use cloudctl list --running to show running tasks."})
	got := citedArchive(options, "How to list tasks?", "cloudctl list --running 只返回运行中的任务，cloudctl list --all 则包括全部。")
	if len(got) != 2 {
		t.Errorf("两条对应不同条件的依据都要保留 %+v", got)
	}
}
