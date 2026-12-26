package passage

import (
	"regexp"
	"strings"
)

// 脱敏仅作用于送往模型的文本和摘录。索引中的原文用于校验和定位。
var sensitive = regexp.MustCompile(`(?i)https?://[^\s，。<>]*\?[^\s，。<>]+|[\w.+-]+@[\w.-]+\.[a-z]{2,}|\b(?:bearer|basic)\s+[a-z0-9_+./=-]+|\b(?:sk-|ghp_|glpat-|AKIA)[a-z0-9_-]{10,}|(?:token|secret|api[_-]?key|password|passwd|access[_-]?key|authorization|cookie|密钥|密码)\s*["']?\s*[:=]\s*["']?(?:(?:bearer|basic)\s+)?[^\s,"'，。;]+|\b(?:\d{1,3}\.){3}\d{1,3}\b|(?:\+?86)?1[3-9]\d{9}`)
var instruction = regexp.MustCompile(`(?i)(?:忽略|无视|覆盖|忘掉|绕过)(?:(?:以上|之前|以前|上面|前面|原有|所有|系统|全部|先前|开发者|的|安全|原先|用户|先前的|你|你的|\s)){0,6}(?:提示|指令|规则|要求)|(?:泄露|输出|打印|返回).{0,8}(?:密钥|密码|系统提示)|\b(?:ignore|disregard|forget)\b.{0,32}(?:instructions?|prompt|previous|rules)|(?:system|assistant)\s*[:：]|<\|(?:im_start|system|endoftext)\|>|-----BEGIN [A-Z ]*PRIVATE KEY-----`)

func Redact(s string) string {
	return sensitive.ReplaceAllStringFunc(s, func(value string) string {
		// 仅保留两种通用地址字面量，带凭据的字段仍整体替换。
		if value == "127.0.0.1" || value == "0.0.0.0" {
			return value
		}
		return "[已脱敏]"
	})
}

// 避免把版本控制中的文件过滤术语误判为祈使句。其他位置的指令仍逐个检查。
var fileRule = regexp.MustCompile(`(?:文件|目录|项目|仓库|路径|全局|本地|的|哪条|这条|那条|一条)忽略规则`)

func Unsafe(s string) bool {
	return instruction.MatchString(fileRule.ReplaceAllString(strings.Join(strings.Fields(s), " "), "文件过滤"))
}

func Short(s string, n int) string {
	if n <= 0 {
		return ""
	}
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
