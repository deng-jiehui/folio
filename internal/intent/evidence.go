package intent

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"folio/internal/passage"
)

// EvidenceQuery 只用在解答的正文补查。一个近义词组只计一次；推断出的主题不是用户指定的过滤条件。
type EvidenceQuery struct {
	Groups   [][]string
	Tags     []string
	Explicit bool
}

type topic struct {
	names, tags, cues string
}

var topics = []topic{
	{"python python3 pandas numpy", "Python python-3.x pandas numpy", "dictionary list tuple comprehension"},
	{"go golang", "Go golang", "goroutine channel nil slice"},
	{"git", "Git git", "branch staged staging unstage untracked stash commit upstream"},
	{"docker dockerfile", "Docker 容器 dockerfile", "container image"},
	{"kubernetes kubectl k8s", "Kubernetes kubernetes", "ingress pod"},
	{"sql mysql postgresql oracle sqlite", "SQL 数据库 MySQL PostgreSQL sql sqlite oracle", "query table null column join salary database aggregate timestamp"},
	{"bash shell awk linux unix grep gnu zsh", "Bash Linux 命令行 shell awk grep unix", "stdout stderr wildcard directory subdirectories script shell"},
	{"java jdk jvm", "Java java", "jvm"},
	{"javascript js nodejs", "JavaScript Node.js javascript node.js", "promise"},
	{"typescript", "TypeScript typescript", ""},
	{"rust", "Rust rust", ""},
	{"php", "PHP php", ""},
	{"redis", "Redis redis", ""},
	{"nginx", "Nginx nginx", ""},
	{"kafka", "Kafka kafka apache-kafka", ""},
	{"elasticsearch", "Elasticsearch elasticsearch", ""},
}

// 从技术术语和用户给出的语言名判断检索方向。显式技术名比语境猜测优先。
func topicTags(present, literal map[string]bool) ([]string, bool) {
	has := func(terms string) bool {
		return slices.ContainsFunc(strings.Fields(terms), func(term string) bool { return present[term] })
	}
	for _, t := range topics {
		if slices.ContainsFunc(strings.Fields(t.names), func(term string) bool { return literal[term] }) {
			return strings.Fields(t.tags), true
		}
	}
	switch {
	case present["map"] && has("write append uninitialized") || present["concurrency"] && has("task wait"):
		return []string{"Go"}, false
	case has("file text log") && has("column first second separated line space"):
		return []string{"Bash", "Linux", "命令行", "awk", "shell"}, false
	}
	for _, t := range topics {
		if has(t.cues) {
			return strings.Fields(t.tags), false
		}
	}
	return nil, false
}

const ignored = " a all an and are as at be by can cannot could did do does each for from has have how i if in into is it of on or should than that the their them there this to use using was what which who why will with without would your my only when where "

// 通用组合短语有时被分隔词拆开，或由数字与量词组成，不适合直接放进字典。
var qualifiers = []struct {
	pattern *regexp.Regexp
	words   string
}{
	{regexp.MustCompile(`(?:取消|撤销)[^，。？]{0,16}暂存`), "unstage|unstaging"},
	{regexp.MustCompile(`(?:第一|首|每|一|该|某|这|那|指定)列`), "column|columns|field"},
	{regexp.MustCompile(`(?:数据|左|右|非空|空|两)表`), "table|tables"},
	{regexp.MustCompile(`(?:[一二三四五六七八九十0-9]+[级层]|层级|深度)`), "depth|level"},
	{regexp.MustCompile(`分数|评分|得分`), "score|scores"},
	{regexp.MustCompile(`(?:次数|频次|频数)`), "count|occurrences|frequency"},
	{regexp.MustCompile(`(?:升序|降序|排列|排序)`), "sort|sorted|sorting|order"},
	{regexp.MustCompile(`相等|等于`), "equal|equals"},
	{regexp.MustCompile(`键值|某个键|指定键|键对应`), "key|keys"},
	{regexp.MustCompile(`属性|成员变量`), "property|properties|attribute"},
	{regexp.MustCompile(`底层|共用|共享`), "shared|underlying|backing"},
	{regexp.MustCompile(`不存在|缺失|找不到`), "missing|not found"},
	{regexp.MustCompile(`并列|并排`), "ties|same"},
	{regexp.MustCompile(`(?:为零|为0|零值)`), "zero"},
	{regexp.MustCompile(`当前目录|工作目录`), "directory|directories"},
}
var verbGo = regexp.MustCompile(`(?i)\bgo\s+(?:back|forward|to|through|into|from|over|out|up|down|away|ahead|wrong|well|bad)\b`)
var keyValue = regexp.MustCompile(`[a-zA-Z][\w.-]*\s*=\s*[\w.-]+`)

// 只扩展检索用的同义表达。避免改变传给模型的问题、首屏排序、游标和缓存键。
func ForEvidence(text string) EvidenceQuery {
	text = passage.Redact(text)
	var out EvidenceQuery
	seen := map[string]bool{}
	present := map[string]bool{}
	add := func(words []string) {
		if len(words) == 0 || len(out.Groups) >= 12 || seen[words[0]] {
			return
		}
		out.Groups = append(out.Groups, words)
		seen[words[0]] = true
		for _, w := range strings.Fields(words[0]) {
			present[w] = true
		}
	}
	for _, token := range passage.TechnicalTokens(text) {
		word := strings.ToLower(strings.Trim(token, "-.:/"))
		if len(word) < 2 || len(word) > 48 || strings.IndexFunc(word, unicode.IsLetter) < 0 || strings.Contains(ignored, " "+word+" ") {
			continue
		}
		if strings.ContainsAny(word, "./:") {
			for _, part := range strings.FieldsFunc(word, func(c rune) bool { return c == '.' || c == '/' || c == ':' }) {
				if len(part) > 1 && strings.IndexFunc(part, unicode.IsLetter) >= 0 {
					add([]string{part})
				}
			}
		} else {
			add([]string{word})
		}
	}
	literal := map[string]bool{}
	for w := range present {
		literal[w] = true
	}
	for _, c := range Parse(text).Concepts {
		if !c.Identifier {
			add(c.English)
		}
	}
	for _, row := range qualifiers {
		if row.pattern.MatchString(text) {
			add(strings.Split(row.words, "|"))
		}
	}
	if literal["go"] && verbGo.MatchString(text) {
		delete(literal, "go")
	}
	out.Tags, out.Explicit = topicTags(present, literal)
	if len(out.Tags) > 0 && out.Tags[0] == "Docker" && keyValue.MatchString(text) {
		add([]string{"label", "labels"})
	}
	out.expand()
	return out
}

// 技术社区里的通用词在不同主题中有不同的叫法。它们只影响召回和段落排序，不作为事实写入提示词。
var relatedTerms = map[string]map[string]string{
	"Go": {
		"concurrency": "goroutines concurrent", "goroutine": "goroutines", "wait": "waitgroup waiting", "task": "goroutine goroutines",
		"list": "slice", "array": "backing underlying", "append": "appending", "channel": "chan channels", "close": "closing closed",
		"length": "len", "capacity": "cap", "map": "maps", "uninitialized": "nil", "lock": "mutex", "pointer": "pointers",
	},
	"Python": {
		"dictionary": "dict dictionaries", "dictionaries": "dict dictionary", "dict": "dictionary dictionaries", "list": "lists",
		"multidimensional": "nested", "items": "keys", "iterate": "iteration iterating", "sort": "sorted sorting", "ascending": "sorted",
		"merge": "merging merged", "initialize": "init", "inherit": "subclass", "exception": "exceptions", "occurrences": "counts",
	},
	"Git": {
		"compare": "diff differences", "staging": "cached", "staged": "index cached staging", "unstage": "unstaged staged index",
		"upstream": "tracking", "track": "upstream tracking", "tracking": "upstream", "working directory": "worktree",
		"undo": "undone", "changes": "changed", "branch": "branches", "history": "commits", "patch": "diff", "remote": "remotes",
	},
	"Docker": {
		"image": "images", "images": "image", "container": "containers", "volumes": "mount", "label": "labels", "tag": "labels",
		"expose": "publish", "publish": "mapping", "id": "ids", "ids": "id", "running": "run", "filter": "filtered", "shell": "bash sh",
	},
	"Bash": {
		"space": "whitespace", "subdirectories": "subdirectory", "script": "scripting", "disk space": "du", "usage": "du",
		"numeric": "numerical numerically", "numerical": "numeric numerically", "recursive": "recursively", "wildcard": "globbing",
		"hidden": "dotfiles", "log": "logs", "pattern": "regex", "separated": "delimiter", "command": "commands", "column": "field",
	},
	"SQL": {
		"merge": "union", "duplicate": "duplicates", "duplicates": "duplicate", "count": "counts", "grouping": "groups", "timestamps": "timestamp", "timestamp": "timestamps",
		"rows": "records", "column": "columns", "table": "tables", "query": "queries", "select": "query", "join": "joins",
		"sort": "order", "filter": "filtering", "ranking": "rank", "aggregate": "aggregation", "field": "column",
	},
}

func (q *EvidenceQuery) expand() {
	if len(q.Tags) == 0 {
		return
	}
	terms := relatedTerms[q.Tags[0]]
	for i, g := range q.Groups {
		related := terms[g[0]]
		if related == "" {
			continue
		}
		// 术语表由所有请求共享，不修改底层切片。
		words := slices.Clone(g)
		for _, alternative := range strings.Fields(related) {
			if len(words) < 5 && !slices.Contains(words, alternative) {
				words = append(words, alternative)
			}
		}
		q.Groups[i] = words
	}
}

// PassageHint 只对含中文的问句生成一个短搜索式。主题和常用技术别称有助于匹配省略主语的英文回答。
func PassageHint(text string) string {
	if !Parse(text).Chinese {
		return ""
	}
	q := ForEvidence(text)
	var head, more []string
	if len(q.Tags) > 0 {
		head = append(head, strings.ToLower(q.Tags[0]))
	}
	for _, g := range q.Groups {
		if !slices.Contains(head, g[0]) {
			head = append(head, g[0])
		}
		if len(q.Tags) > 0 {
			terms := strings.Fields(relatedTerms[q.Tags[0]][g[0]])
			if len(terms) > 0 {
				more = append(more, terms[0])
			}
		}
	}
	for _, s := range more {
		if !slices.Contains(head, s) && len(head) < 14 {
			head = append(head, s)
		}
	}
	return passage.Short(strings.Join(head, " "), 235)
}
