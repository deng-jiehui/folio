package answer

import (
	"regexp"
	"strings"
)

// “如何查某个值”和“当时的值是多少”需要不同证据。教程不能替代观测记录。
var measurement = regexp.MustCompile(`(?:多少|几秒|几毫秒|几次|哪个|哪一个|哪条|对应的?|具体|到底).{0,8}(?:号|端口|值|编号|行数|地址|退出码|耗时|请求|进程)|(?:[点条次]数|编号|行号|端口|提交号|请求号|订单号|进程号|耗时|容量|行数|吞吐量|退出码|状态码|真实|当场|实测|现场|昨天|本月|最近一次|上次|这次).{0,20}(?:多少|几秒|几次|几条|哪个|是什么|是谁)`)
var specificRun = regexp.MustCompile(`(?:实际|当时|自己的|我的|这台)[^，,。；;？?]{0,24}(?:多少|几次|几秒|哪个(?:端口|地址|账号|用户名|文件名)|(?:输出|打印|返回|分配到|设置|映射到|用了|记录)[^，,。；;？?]{0,12}(?:是(?:什么|谁|几)|哪个|哪一|哪里|什么值))`)
var procedure = regexp.MustCompile(`怎么|如何|怎样|哪条命令|用什么命令|什么方法|哪个(?:选项|参数|命令|方法)|如何查看`)
var observed = regexp.MustCompile(`(?i)(?:编号|端口|行数|记录|耗时|结果|地址|实测|提交号|进程号|订单号|返回|状态码|退出码|行号|请求号|吞吐量|日志|输出).{0,10}(?:[0-9]{2,}|\b[a-f0-9]{7,40}\b|[:：=是为]\s*[a-z0-9][a-z0-9_./:-]*)`)
var valueLabel = regexp.MustCompile(`任务编号|请求编号|编号|端口|行号|请求号|订单号|进程号|提交号|耗时|行数|退出码|状态码|吞吐量`)
var observedAt = regexp.MustCompile(`上次|昨天|这次|本月|今天|上周|本次|最近一次`)
var concreteValue = regexp.MustCompile(`(?:找出|查到|确定|提供|给出|告诉我|对应|关联|查一下|查出来|找到了|记得).{0,24}(?:编号|行号|订单号|进程号|端口|提交号|请求号|实际值|耗时|地址|状态码|退出码)|(?:编号|行号|订单号|进程号|端口|提交号|请求号|实际值).{0,6}(?:吗|呢|是几|是哪|能查到)`)

// 补充原因需要直接因果依据。仅描述默认值不能解释另一个动作。
var directCause = regexp.MustCompile(`原因|规则|导致|由于|因此|因为|表示|缘于|取决于|否则`)
var numericExample = regexp.MustCompile(`(?i)^v?[0-9]+(?:\.[0-9]+)*$`)
var asksCause = regexp.MustCompile(`为什么|原因|为何|何故`)
var combined = regexp.MustCompile(`同时|并且|以及|另外|[，,？?].*(?:还|也|又|怎么|如何|怎样|为什么|吗|何时|哪|确认|代表|说明)|和|并(?:单独|分别|统计|计算|确认|查|检查|列出|验证|区分)|及其`)

// 常见修饰语和用来发问的动作词不是补充段落的新信息。名词、字段和独立任务仍可提供互补证据。
var genericAction = regexp.MustCompile(`^(?:普通|常规|常见|一般|全部|部分|查看|查询|核对|确认|给出|执行|直接|显示|检查|运行|使用|列出|获取|统计|输出|操作|验证|所有|包括|提供|已经|通过|正常|条件|保留|工作|当前|分别|命令|返回|失败|结果|同时|同一|一个|多个|两个|一些|这些|那个|每个|发生|进行|出现)$`)
var validationQuestion = regexp.MustCompile(`有效性|能否通过|是否合法|语法(?:是否|有无)|(?:验证|校验|检查).{0,20}(?:配置|格式|语法|有效|合法)`)
var validationAction = regexp.MustCompile(`验证|校验|语法检查|检查.{0,12}(?:配置|语法|格式)`)
var operation = regexp.MustCompile(`(?:执行|运行|可用|使用|先用|可通过|输入|调用|命令|对照|验证|检查|统计|分组).{0,28}(?:[a-zA-Z]|参数)`)
var limitation = regexp.MustCompile(`无法|不代表|并不|不保证|不能|只会|只能|仅限|仅在|不足以|只要|限定`)
var numericVersion = regexp.MustCompile(`(?i)\bv?[0-9]+(?:\.[0-9]+){1,3}\b`)

func supportsObservation(q, text string) bool {
	// “能从当时记录里找出编号吗”也在询问具体结果，即使没有问“多少”。
	incident := specificRun.MatchString(q) || observedAt.MatchString(q) && (concreteValue.MatchString(q) || strings.Contains(q, "多少"))
	if procedure.MatchString(q) || !measurement.MatchString(q) && !incident {
		return true
	}
	if !observed.MatchString(text) {
		return false
	}
	if when := observedAt.FindString(q); when != "" && !strings.Contains(text, when) {
		return false
	}
	if label := valueLabel.FindString(q); label != "" && !strings.Contains(text, label) {
		return false
	}
	return true
}

// 参数和文件路径区分大小写。普通技术词不区分大小写。
func normalizeToken(word string) string {
	word = strings.TrimRight(word, ".:")
	if strings.HasPrefix(word, "-") || strings.Contains(word, "/") {
		return word
	}
	return strings.ToLower(word)
}

func requiredEverywhere(key string) bool {
	return versionTerm.MatchString(key) || strings.HasPrefix(key, "-") || strings.Contains(key, "/")
}

// 排除条件里的并列名词限定同一操作，不能据此引入另一个操作。
var excludes = regexp.MustCompile(`(?:不看|不想看|不包括|排除掉?|无需|不需要|不要|忽略掉|不用管)[^，,。？?；;]*`)

// 比较两个技术概念时，正文直接解释该概念比在其他命令的参数里出现更有用。
var coordinated = regexp.MustCompile(`(?i)\b([a-z][a-z0-9._]*)\s*(?:与|和|、|或|以及|vs\.?)\s*([a-z][a-z0-9._]*)\b`)
var predicate = regexp.MustCompile(`(?i)\b([a-z][a-z0-9._]*)\s*(?:是|在|用于|用来|对应|可以|表示|先|须|负责|只|执行|发生|应|控制|将|能|给|返回|要求|把|对|以|必须|不会|默认|：)`)

func explainsTerm(pair []string, text string) bool {
	if len(pair) != 3 {
		return false
	}
	for _, match := range predicate.FindAllStringSubmatch(text, -1) {
		if strings.EqualFold(match[1], pair[1]) || strings.EqualFold(match[1], pair[2]) {
			return true
		}
	}
	return false
}

// 连续操作不一定带“先”。只在分句后识别动作，避免把“并发”“并没有”当作另一项操作。
var continuation = regexp.MustCompile(`[，,；;]\s*(?:再|并|随后|接着|然后)\s*(?:按|用|从|看|取|读|列出|查|确认|统计|核对|计算|输出|导出|写入|显示|验证|检查|获取)`)

type taskScope struct {
	multiple bool
	distinct bool
}

func classifyTasks(question string) taskScope {
	tasks := excludes.ReplaceAllString(question, " ")
	linked := continuation.MatchString(tasks)
	return taskScope{
		multiple: linked || combined.MatchString(tasks),
		distinct: (linked || twoTasks.MatchString(tasks)) && comparisonSubject(question) == "",
	}
}

// 每个补充段必须回答不同的子问题、给出对照实验，或说明另一项适用条件。
func chooseComplementary(sorted []evidence, keys []string, question, follow string, phrases []string, scope taskScope) []evidence {
	if len(sorted) == 0 {
		return nil
	}
	kept := make([]evidence, 0, 3)
	covered := make(map[string]bool)
	secondTask := scope.distinct
	needsProof := verification.MatchString(question+" "+follow) || strings.Contains(question, "为什么")
	first := sorted[0].Quote
	for i, e := range sorted {
		if i > 0 {
			// 已有逐字匹配的命令时，不能用另一个子命令的操作来补充。
			if separatedCommand(phrases, first, e.Quote) {
				continue
			}
			extra, extraTechnical := 0, false
			for key := range e.matches {
				if !covered[key] && !genericAction.MatchString(key) {
					extra++
					extraTechnical = extraTechnical || technicalTerm(key)
				}
			}
			// 先确认是否真有第二个操作。已有完整技术条件时，不再用另一个工具替代。
			pairAction := secondTask && len(kept) == 1 && e.technical >= 2 && operation.MatchString(e.Quote)
			if e.technical < e.required && !extraTechnical &&
				(!secondTask || extra == 0 && !pairAction || len(kept) > 1) {
				continue
			}
			if validationQuestion.MatchString(question) && validationAction.MatchString(first) &&
				!validationAction.MatchString(e.Quote) && !extraTechnical && !secondTask {
				continue
			}
			proof := needsProof && verification.MatchString(e.Heading+" "+e.Quote) && !verification.MatchString(first) && e.technical == e.required
			why := directCause.MatchString(e.Quote) && !cause.MatchString(first) && asksCause.MatchString(question) && e.technical == e.required
			pair := operation.MatchString(e.Quote) && limitation.MatchString(first) || limitation.MatchString(e.Quote) && operation.MatchString(first)
			v1, v2 := numericVersion.FindString(first), numericVersion.FindString(e.Quote)
			conditions := v1 != "" && v2 != "" && v1 != v2 && e.technical == e.required && e.score*3 >= sorted[0].score*2
			relatedAction := secondTask && len(kept) == 1 && e.present > e.technical && e.score*2 >= sorted[0].score && (e.technical == e.required || extraTechnical || pairAction)
			if !(conditions || proof || why || scope.multiple && (extraTechnical || secondTask && extra > 0 || relatedAction || pair && e.present > e.technical && e.technical == e.required)) {
				continue
			}
			if e.score*3 < sorted[0].score && !(proof || conditions) {
				continue
			}
		}
		kept = append(kept, e)
		for key := range e.matches {
			covered[key] = true
		}
		if len(kept) == 3 {
			break
		}
	}
	// 一篇帖子可以只负责其中一个操作，但不能把不同版本、缺失的测试名或错误码混接起来。
	for _, key := range keys {
		if technicalTerm(key) && !covered[key] {
			return nil
		}
	}
	if follow != "" {
		for _, key := range terms(follow) {
			if technicalTerm(key) && !covered[key] {
				return nil
			}
		}
	}
	return kept
}

// 例如“Linux 的 stat”可以由主库中的 Linux 环境标签限定，stat 仍须出现在正文。
var platformTool = regexp.MustCompile(`(?i)^(?:在|使用)?([a-z][a-z0-9]{1,20})\s*(?:平台|系统|环境|下|中|的|上)\s*([a-z][a-z0-9._-]*)\b`)

var alternative = regexp.MustCompile(`(\p{Han}{2})(?:到底|究竟|应当|应该|属于|算)?是[^，。？]{1,20}还是`)

// “某对象是甲还是乙”中，甲和乙是可能的结果，不能只按选项数量决定相关性。
func comparisonSubject(question string) string {
	if m := alternative.FindStringSubmatch(question); len(m) > 1 {
		return m[1]
	}
	return ""
}

var commandText = regexp.MustCompile(`(?i)\b[a-z][a-z0-9.]*\s+[a-z][a-z0-9._-]*\b`)
var twoTasks = regexp.MustCompile(`同时|和|(?:原因|为什么|为何).*(?:如何|怎么|怎样|该用)|先.+再|(?:吗|多少|哪里|什么|为何|原因|还没|无法|不能).*[，,？?].*(?:为什么|为何|怎样|如何|怎么)|(?:如何|怎么|怎样).*[，,？?].*(?:为什么|为何)|并(?:单独|分别|统计|计算|确认|查|检查|列出|验证|区分)|另外|以及|又(?:如何|该|怎样|有|能|要)|[，,？?].*(?:代表|证明|还(?:能|要|应|需)|又如何|(?:为什么|为何).{0,10}(?:还|要|需))`)

func technicalPhrases(q string) []string {
	return commandText.FindAllString(strings.ToLower(q), -1)
}
func separatedCommand(phrases []string, first, other string) bool {
	for _, phrase := range phrases {
		if !strings.Contains(strings.ToLower(first), phrase) || strings.Contains(strings.ToLower(other), phrase) {
			continue
		}
		parts := strings.Fields(phrase)
		words := lexicon(other)
		if words[parts[0]] && words[parts[1]] {
			return true
		}
	}
	return false
}

var switchState = regexp.MustCompile(`(?i)默认(?:值为|为|是|处于|状态为|\s)*(开启|启用|关闭|禁用|打开|on\b|off\b|true\b|false\b)`)

func conflictingDefaults(items []evidence) bool {
	var earlier *evidence
	var previous bool
	for i, e := range items {
		state := switchState.FindStringSubmatch(strings.ToLower(e.Quote))
		if len(state) == 0 || e.technical != e.required || e.score*2 < items[0].score {
			continue
		}
		open := state[1] == "开启" || state[1] == "启用" || state[1] == "打开" || state[1] == "on" || state[1] == "true"
		if earlier != nil && previous != open {
			a, b := numericVersion.FindString(earlier.Quote), numericVersion.FindString(e.Quote)
			if a == "" || b == "" || a == b {
				return true
			}
		}
		earlier = &items[i]
		previous = open
	}
	return false
}
