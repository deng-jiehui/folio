// Package passage 为索引、原文阅读和引用校验提供同一套 Markdown 分段规则。
package passage

import (
	"strconv"
	"strings"
)

// Block 通过所属文档的 ID、revision 和起始行共同定位。Text 保留 Markdown 源码。
type Block struct {
	Anchor  string `json:"anchor"`
	Heading string `json:"heading,omitempty"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
}

// Split 按章节、空行和围栏切分。围栏内的空行、井号和较短的围栏都属于代码。
func Split(markdown string) []Block {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	var path [6]string
	var blocks []Block
	heading := ""
	add := func(kind string, start, end int) {
		blocks = append(blocks, Block{
			Anchor: "L" + strconv.Itoa(start+1), Heading: heading, Kind: kind, Text: strings.Join(lines[start:end], "\n"),
		})
	}
	for i := 0; i < len(lines); {
		line := strings.TrimLeft(lines[i], " ")
		if strings.TrimSpace(line) == "" {
			i++
			continue
		}
		if fence := marker(line); fence != "" {
			start := i
			i++
			for i < len(lines) {
				closing := strings.TrimSpace(lines[i])
				i++
				if strings.HasPrefix(closing, fence) && strings.Trim(closing, fence[:1]) == "" {
					break
				}
			}
			add("code", start, i)
			continue
		}
		if level := headingLevel(line); level > 0 {
			path[level-1] = strings.TrimSpace(strings.TrimRight(line[level:], "#"))
			clear(path[level:])
			var parts []string
			for _, part := range path {
				if part != "" {
					parts = append(parts, part)
				}
			}
			heading = strings.Join(parts, " / ")
			add("heading", i, i+1)
			i++
			continue
		}
		start := i
		for i++; i < len(lines); i++ {
			next := strings.TrimLeft(lines[i], " ")
			if strings.TrimSpace(next) == "" || headingLevel(next) > 0 || marker(next) != "" {
				break
			}
		}
		add("text", start, i)
	}
	return blocks
}

func marker(line string) string {
	if !strings.HasPrefix(line, "```") && !strings.HasPrefix(line, "~~~") {
		return ""
	}
	return line[:len(line)-len(strings.TrimLeft(line, line[:1]))]
}

func headingLevel(line string) int {
	n := len(line) - len(strings.TrimLeft(line, "#"))
	if n == 0 || n > 6 || (len(line) > n && line[n] != ' ' && line[n] != '\t') {
		return 0
	}
	return n
}
