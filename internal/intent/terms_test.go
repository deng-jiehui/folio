package intent

import (
	"strings"
	"testing"
)

func TestConcepts(t *testing.T) {
	for _, tc := range []struct{ query, want, avoid string }{
		{"日志文件如何按日期过滤？", "date", ""},
		{"怎样评估滑动窗口的时间复杂度？", "sliding window", ""},
		{"二叉查找树的中序遍历", "binary search tree", ""},
		{"如何实现请求限流？", "rate limiting", ""},
		{"共享缓存的过期时间", "shared cache", ""},
		{"配置反向代理后，如何处理跨域？", "reverse proxy", ""},
		{"如何在数据库中使用连接池？", "connection pool", "join"},
		{"修改已提交的配置文件，如何生成补丁", "commit", ""},
		{"如何使用 curl 获取请求头", "curl", ""},
		{"SQL 查询时间戳中的空值", "timestamp", ""},
		{"时间戳时间戳时间戳", "timestamp", ""},
	} {
		got := Parse(tc.query)
		hint := got.Hint()
		if !got.Chinese || !strings.Contains(hint, tc.want) || (tc.avoid != "" && strings.Contains(hint, tc.avoid)) || strings.Count(hint, tc.want) != 1 {
			t.Errorf("%s => %s", tc.query, hint)
		}
	}
	if got := Parse("How to print a file?"); got.Chinese || len(got.Concepts) > 0 {
		t.Fatal("英文查询不得在这里改写")
	}
	if got := Parse("如何执行 " + strings.Repeat("Version42 日志 文件 目录 命令 端口 程序 数据库 进程 内存 服务器 用户 注册表 循环 ", 20)); len(got.Concepts) > 10 || len(got.Hint()) > 240 {
		t.Fatal("过多的检索子句")
	}
}

func TestDefinitions(t *testing.T) {
	if len(dictionary) < 100 {
		t.Fatal("术语表未加载")
	}
	for _, invalid := range []string{"token secret", "中文", "中文 key\n中文 data", "中,英 test", "错误 x|y|z|z|z"} {
		if _, err := parseTable(invalid); err == nil {
			t.Errorf("未报告术语错误 %s", invalid)
		}
	}
}
