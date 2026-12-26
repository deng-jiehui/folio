package passage

import (
	"strings"
	"testing"
)

func TestHeadingsAndFencesKeepTheirOriginalLines(t *testing.T) {
	raw := "# 构建\r\n\r\n## Go 1.23\r\n路径 ./pkg/a.go:28\r\n\r\n~~~~sh\r\n# 不是标题\r\n\r\ngo test -v ./...\r\n~~~~\r\n下一段\r\n# 结论\r\n检查输出。"
	blocks := Split(raw)
	if len(blocks) != 7 || blocks[2].Anchor != "L4" || blocks[2].Heading != "构建 / Go 1.23" || blocks[2].Text != "路径 ./pkg/a.go:28" {
		t.Fatalf("标题或行号错误 %#v", blocks)
	}
	if blocks[3].Kind != "code" || blocks[3].Anchor != "L6" || !strings.Contains(blocks[3].Text, "# 不是标题\n\ngo test -v ./...") || blocks[4].Anchor != "L11" || blocks[6].Heading != "结论" {
		t.Fatalf("代码被切开或跨章节 %#v", blocks)
	}
}

func TestBacktickFenceAndLongUnclosedSections(t *testing.T) {
	body := "````go\n```\n\n# inner\n````\n\n" + strings.Repeat("字", 65537) + "\n```\na"
	blocks := Split(body)
	if len(blocks) != 3 || blocks[0].Kind != "code" || blocks[1].Anchor != "L7" || len([]rune(blocks[1].Text)) != 65537 || blocks[2].Text != "```\na" {
		t.Fatalf("未闭合代码或长行丢失，块数 %d", len(blocks))
	}
	if len(Split(" \n\r\n")) != 0 {
		t.Error("纯空行不应成为证据")
	}
}
