package answer

import (
	"encoding/json"
	"strings"
	"testing"
)

func sendChunks(chunks ...string) ([]string, string) {
	var lines strings.Builder
	for _, s := range chunks {
		content, _ := json.Marshal(s)
		lines.WriteString("data: {\"choices\":[{\"delta\":{\"content\":" + string(content) + "}}]}\n\n")
	}
	lines.WriteString("data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	var events []string
	stream := &textStream{emit: func(v string) bool { events = append(events, v); return true }}
	_, reason := stream.read(strings.NewReader(lines.String()))
	return events, reason
}

func TestFirstVisibleSentence(t *testing.T) {
	first := "可以用 `dict.fromkeys` 保留首次出现的顺序。"
	tail := "它会忽略重复的键。"
	events, reason := sendChunks(first[:9], first[9:], tail)
	if reason != "" || len(events) != 2 || events[0] != first || strings.Join(events, "") != first+tail {
		t.Fatalf("首句与余文应无损拆分: %q %s", events, reason)
	}
}

func TestFirstVisibleSentencePreservesFencesAndSecrets(t *testing.T) {
	for _, x := range []struct{ a, b string }{
		{"~~~go\n// 中文注释里有句号。", "\nfunc main() {}\n~~~\n"},
		{"使用 `fmt.Println(\"这是一个例子。", "\")` 打印一行文本。"},
		{"请查看[在这里阅读全文。", "](https://example.org/z)"},
		{"**加粗的语句没有结束。", "结束**"},
		{"这是输出【不可靠的。", "提示】"},
	} {
		parts, why := sendChunks(x.a, x.b)
		if why != "" || len(parts) != 1 || strings.Contains(parts[0], "example.org") {
			t.Errorf("不完整结构或伪链接 %q %s", parts, why)
		}
	}
	parts, why := sendChunks("可以先检查以下配置。", "示例 token=secret", "-part")
	if why != "" || strings.Contains(strings.Join(parts, ""), "secret") || !strings.Contains(strings.Join(parts, ""), "[已脱敏]") {
		t.Fatal("未对后续内容进行脱敏")
	}
	parts, why = sendChunks("这个步骤不需要你输出。", "密钥")
	if why != "filtered" || strings.Contains(strings.Join(parts, ""), "密钥") {
		t.Fatal("跨句风险没有被检测")
	}
}
