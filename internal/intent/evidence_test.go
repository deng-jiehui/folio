package intent

import (
	"slices"
	"strings"
	"testing"
)

func TestEvidenceTopics(t *testing.T) {
	for _, x := range []struct{ question, tag, want string }{
		{"Go 语言的文件如何按行读取？", "Go", "file"},
		{"Python 如何等待并发任务退出？", "Python", "wait"},
		{"并发操作的通道被关闭怎么办？", "Go", "channel"},
		{"如何在容器中启动脚本？", "Docker", "script"},
		{"How do I filter records in a left join?", "SQL", "filter"},
		{"How to use grep with a pipeline?", "Bash", "grep"},
		{"GitHub 开源项目的 Git 分支如何重命名？", "Git", "branch"},
		{"How does the java stream API use a map?", "Java", "stream"},
	} {
		q := ForEvidence(x.question)
		if !slices.Contains(q.Tags, x.tag) || !slices.ContainsFunc(q.Groups, func(g []string) bool { return slices.Contains(g, x.want) }) {
			t.Errorf("未识别主题或技术词 %q %+v", x.question, q)
		}
	}
	if q := ForEvidence("which is it?"); len(q.Groups) != 0 {
		t.Error("疑问词不能作为检索词", q)
	}
	if q := ForEvidence(strings.Repeat("header flags packet docker path values strings ", 70)); len(q.Groups) > 12 {
		t.Error("超出上限", q)
	}
}

func TestRetrievalSeparatesActionsFromPlaceholderNames(t *testing.T) {
	for _, sample := range []struct{ text, subject, term string }{
		{"How can I go back to a previous branch in git?", "Git", "branch"},
		{"How to go to another directory in bash?", "Bash", "directory"},
		{"How to rebase a local git branch?", "Git", "rebase"},
		{"SQL 如何按每周记录行数？", "SQL", "count"},
		{"SQL aggregate timestamps that match", "SQL", "timestamp"},
		{"How do I configure shell in a container using Docker?", "Docker", "shell"},
	} {
		q := ForEvidence(sample.text)
		if len(q.Tags) == 0 || q.Tags[0] != sample.subject || !slices.ContainsFunc(q.Groups, func(g []string) bool { return slices.Contains(g, sample.term) }) {
			t.Error(sample.text, q)
		}
	}
}

func TestVocabularyMatchesScope(t *testing.T) {
	for _, x := range []struct {
		question  string
		tag, term string
	}{
		{"How to compare different revisions in git?", "Git", "diff"},
		{"数据库里如何合并查询的结果？", "SQL", "union"},
		{"Java 高并发有哪些锁？", "Java", "concurrency"},
		{"容器里怎么使用交互式命令解释器？", "Docker", "shell"},
		{"Go 中怎么遍历列表？", "Go", "slice"},
	} {
		q := ForEvidence(x.question)
		if !slices.Contains(q.Tags, x.tag) || !slices.ContainsFunc(q.Groups, func(g []string) bool { return slices.Contains(g, x.term) }) {
			t.Errorf("语境扩展错误 %+v", q)
		}
	}
	q := ForEvidence("在表格里能否按日期去重？")
	if q.Explicit {
		t.Error("隐含的主题不能标成用户明确指定")
	}
	if len(ForEvidence("手动调用模型的 .Read() 选项").Groups) == 0 {
		t.Error("不应丢弃用户标识符")
	}
}

func TestEvidencePreservesCompoundDomainTerms(t *testing.T) {
	for _, x := range []struct{ query, word string }{
		{"如何列出有 owner=team 的容器？", "label"},
		{"如何取消某个目录下所有文件的暂存？", "unstage"},
		{"JSON 数据怎样按第二级属性排序？", "depth"},
		{"SQL 表里每一列的最大值是多少？", "column"},
		{"如何按记录里嵌套的分数排序？", "score"},
	} {
		q := ForEvidence(x.query)
		if !slices.ContainsFunc(q.Groups, func(v []string) bool { return slices.Contains(v, x.word) }) {
			t.Error(x, q)
		}
	}
}
