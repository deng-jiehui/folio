//go:build focus

package answer

import (
	"strings"
	"testing"
)

// 只用于检验候选短答策略。普通讲解、明确要求的深度、代码和追问须走原路径。
func TestFocusAdviceCoverage(t *testing.T) {
	for _, q := range []string{"为何有些后台任务不能并行？", "通过限制条件时如何改变计数？", "怎么比较两个迭代器？"} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: q}, conversation{}, nil)
		got := msgs[len(msgs)-1].Content
		if !strings.Contains(got, "机制") || !strings.Contains(got, "不点评") ||
			strings.Contains(got, "常见误区") || !strings.Contains(got, "两三句") {
			t.Errorf("简问需要说明具体原因，避免展开无关评论 %q", q)
		}
	}
	for _, q := range []string{"Go 语言有哪些特点？", "写一个完整的程序", "请详细解释工作原理", "只给命令", "以堵车为例解释排队"} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: q}, conversation{}, nil)
		if strings.Contains(msgs[len(msgs)-1].Content, preciseAdvice) {
			t.Errorf("简答要求不应改变指定格式或教程 %q", q)
		}
	}
	if !strings.Contains(shortGuidance("为什么有些记录不参与统计？"), "统计范围") ||
		!strings.Contains(shortGuidance("怎样追加元素？"), "长度") {
		t.Fatal("遗漏操作的语义范围")
	}
}
