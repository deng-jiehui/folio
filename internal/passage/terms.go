package passage

import "regexp"

// 命令、参数、路径和版本在检索及证据核对时使用相同的切词边界，保留大小写。
var technical = regexp.MustCompile(`(?i)(?:--?|\./|\.\./|/)?[a-z0-9_][a-z0-9_./:+#@-]*`)

func TechnicalTokens(text string) []string {
	return technical.FindAllString(text, -1)
}
