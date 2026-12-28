package answer

import (
	"strings"
	"testing"
)

func TestUserProvidedDataAndGeneralMethods(t *testing.T) {
	for _, input := range []string{
		"给定配置中写着 listen 8123;，监听的端口是多少？",
		"某程序退出状态显示 43，退出码是多少？",
		"如何重新执行上次失败的自动构建？",
		"怎样撤回上次合并的修改？",
	} {
		if !canExplain(Question{Question: input}, conversation{}) {
			t.Errorf("不应拒绝 %s", input)
		}
	}
	for _, input := range []string{
		"上次运行具体用了几秒？",
		"给定端口的示例代码，昨天服务实际监听哪个端口？",
		"输出共 58 行，最后一次的退出码是多少？",
		"配置文件创建于 2022 年，监听端口是多少？",
		"某进程退出后显示异常，退出码是多少？",
		"程序标准输出显示 43，退出码是多少？",
		"我的虚拟环境里安装的依赖版本是什么？",
		"我们线上服务一共有几个副本？",
		"如何判断这台机器昨天的实际请求数是多少？",
	} {
		if canExplain(Question{Question: input}, conversation{}) {
			t.Errorf("没有现场依据 %s", input)
		}
	}
}

func TestShortAnswersExplainScopeAndChangesWithoutDictatingValues(t *testing.T) {
	for _, tc := range []struct{ q, want string }{
		{"数据库查询怎样统计各类记录？", "统计范围"},
		{"追加到容器中的列表，为什么需要接收返回结果？", "长度"},
		{"What happens to the original slice when appending an item?", "长度"},
	} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: tc.q}, conversation{}, nil)
		content := msgs[len(msgs)-1].Content
		if !strings.Contains(content, tc.want) || strings.Contains(content, "COUNT(*)") {
			t.Error("缺少通用解释要求或直接写入答案", tc.q)
		}
	}
	msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: "只给一行 SQL，不用解释。"}, conversation{}, nil)
	if strings.Contains(msgs[len(msgs)-1].Content, "统计范围") {
		t.Fatal("不能覆盖用户指定的输出")
	}
}

func TestAnswerArrayAfterEmphasisAndTentativeVerb(t *testing.T) {
	for _, text := range []string{
		"排序后的顺序为 [8,2,1]。", "结果应为 [0,5]。", "答案是：**[2, 9]**。",
		"对应的值是 [2,3]。", "筛选后的元素为 [11,13]。", "**[4, 5, 2]**", "输出应该是 **[5,1,3]**。", "结果为 **[8]**。",
	} {
		if value := cleanProse(text, true); value != text {
			t.Errorf("题设数据被当作引文 %q -> %q", text, value)
		}
	}
	for _, text := range []string{"参见 **[8,2]**。", "参考文献为 **[3]**", "来源应为 [4]"} {
		if strings.Contains(cleanProse(text, true), "[") {
			t.Errorf("不能把来源编号保留下来 %q", text)
		}
	}
}

func TestDataQuestionsDoNotRequestChecklists(t *testing.T) {
	for _, q := range []Question{{Question: "给定读数为 12 和 7，相差多少？"}, {Question: "温度是 12。", FollowUp: "现在增加 4 度，结果呢？"}} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, q, conversation{}, nil)
		last := msgs[len(msgs)-1].Content
		if !strings.Contains(last, "一句") || !strings.Contains(last, "结果") {
			t.Errorf("明确给出具体结果，再简要说明 %s", last)
		}
	}
}

func TestStandaloneFunctionRespectsInputContract(t *testing.T) {
	for _, ask := range []string{"编写函数把每行文本转为小写。只给代码。", "Write a function to filter invalid dates."} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: ask}, conversation{}, nil)
		if !strings.Contains(msgs[0].Content, "输入条件") || !strings.Contains(msgs[0].Content, "函数签名") || !strings.Contains(msgs[0].Content, "独立") || !strings.Contains(msgs[0].Content, "依赖") {
			t.Errorf("函数请求缺少输入输出约定 %q", ask)
		}
	}
	for _, ask := range []string{"请写一个完整的命令行程序", "什么是哈希函数？", "写一个最小的可执行程序"} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: ask}, conversation{}, nil)
		if strings.Contains(msgs[0].Content, "函数签名") {
			t.Errorf("不要把非函数请求改成函数实现 %q", ask)
		}
	}
}

func TestDoNotAskForInventedPreconditions(t *testing.T) {
	for _, ask := range []string{"怎么按文件名查找文件？", "Python 怎样用列表推导式将单词转成大写？", "数组怎么用列表切片取前五个元素？"} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: ask}, conversation{}, nil)
		last := msgs[len(msgs)-1].Content
		if !strings.Contains(last, preciseAdvice) || strings.Contains(last, "必要条件") || strings.Contains(last, "最简写法") {
			t.Errorf("关注题设限制，避免强求最简方案和未指定的条件 %q", ask)
		}
	}
	for _, ask := range []string{"用列表展示选项", "请以列表的方式比较两者", "请用列表回答", "用列表，比较几个发行版"} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: ask}, conversation{}, nil)
		if msgs[len(msgs)-1].Content != ask {
			t.Errorf("尊重输出格式指示 %q", ask)
		}
	}
}

func TestCommandEditsDoNotTurnIntoProgramRequests(t *testing.T) {
	c := conversation{Turns: []exchange{{
		Ask:   "查最近两行，给出一条终端命令",
		Reply: "```bash\ntail -n 2 tasks.log\n```",
	}}}
	for _, prompt := range []string{
		"行数改成五，只输出新的命令。", "换成标准输入，仅返回命令。",
		"改成读取另一个目录，只返回结果。",
	} {
		q := Question{Question: c.Turns[0].Ask, FollowUp: prompt}
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, q, c, nil)
		if last := msgs[len(msgs)-1].Content; last != prompt {
			t.Errorf("本轮的显式格式要求被覆盖 %q", last)
		}
	}
	if got := writingAdvice("参数改成 -f，给命令。", c); strings.Contains(got, "完整") {
		t.Error("单行命令被误认为程序", got)
	}
	if got := writingAdvice("改为一个完整的检查脚本", c); !strings.Contains(got, "程序") {
		t.Error("显式请求脚本时仍需满足程序要求", got)
	}
}

func TestSequenceProvidedWithoutArrayDelimiters(t *testing.T) {
	for _, input := range []string{
		"一天的读数为 34、56、72、34，出现了几个 34？",
		"请把 -3, 9, 17 按降序排好。",
		"原序列有三个元素，请按先后顺序写出。",
	} {
		f := newFixture()
		s, _ := chatFixture(t, f, "得到的序列为 [17, 9, -3]。输入[34,56,72,34]。参考 [7,8]。")
		_, done, a := turn(t, s, Question{Question: input}, nil)
		if done.Code != "ok" || !strings.Contains(a, "[34,56,72,34]") || strings.Contains(a, "[7,8]") {
			t.Errorf("输入序列和引用应分开处理 %q %q %q", input, done.Code, a)
		}
	}
}

func TestServiceInstanceIsNotAnExampleRequest(t *testing.T) {
	for _, q := range []string{
		"如何查询应用实例的数量？", "怎样停用实例？", "怎么列出数据库实例？", "如何连接到另一个实例？", "检查实例状态",
		"实例化这个类型要传递什么参数？", "虚拟机的实例编号从哪儿查？",
		"为什么运行实例与预期不一致？", "如何获取对象实例？",
	} {
		msgs, n := chatMessages(Options{Prompt: chatPrompt}, Question{Question: q}, conversation{}, nil)
		if n > 896 || strings.Contains(msgs[len(msgs)-1].Content, "分步演示") {
			t.Errorf("将运行实体当成举例指令 %q", q)
		}
	}
	for _, q := range []string{
		"举个实例说明归并排序", "用实际例子展示两个队列的区别", "请给我一个实例",
		"通过实例讲解递归", "请给一个简单的实例", "以 HTTP 为例解释握手",
	} {
		if !exampleRequested.MatchString(q) {
			t.Errorf("漏掉举例请求 %q", q)
		}
	}
}

func TestFocusedGuidanceIsLimitedToShortTechnicalTasks(t *testing.T) {
	for _, input := range []string{
		"JavaScript 怎样读取数组最后一项？",
		"文本文件在两种系统下为何显示的换行不同？",
	} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: input}, conversation{}, nil)
		last := msgs[len(msgs)-1].Content
		if !strings.Contains(last, preciseAdvice) || !strings.Contains(last, "两三句") ||
			strings.Contains(msgs[0].Content, "反例") {
			t.Errorf("简短操作和原理题不应要求额外举例 %q", input)
		}
	}
	for _, input := range []string{
		"一步一步讲解部署过程", "说明几个常见的反例", "逐步展示排查方法",
		"写一份入门教程", "请逐行分析下面的命令", "Give a detailed explanation of TCP flow control",
		"List three different ways to convert strings to numbers",
	} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: input}, conversation{}, nil)
		if strings.Contains(msgs[len(msgs)-1].Content, preciseAdvice) {
			t.Errorf("应保留用户指定的深度和举例要求 %q", input)
		}
	}
}

func TestNumericOperandsAreNotCitations(t *testing.T) {
	for _, input := range []string{
		"末尾追加 [6,7] 后再处理。", "把 [2] 反转。", "子序列 [2,7] 含有两个数。",
		"[2,3] 贡献两个元素。", "删除 [2, 7] 再插入 [-1]。",
		"原矩阵是 [[2,6],[],[9]]，更新后得到 [2,6,9]。", "Append [6, 7] to the list.",
	} {
		if value := cleanProse(input, true); value != input {
			t.Errorf("误删数组 %q -> %q", input, value)
		}
	}
	for _, input := range []string{"参考 [3]", "其他来源 [2,7]", "按上述操作即可 [3]。", "参考文献：[1, 3]"} {
		if strings.Contains(cleanProse(input, true), "[") {
			t.Errorf("不能伪造来源 %s", input)
		}
	}
}

func TestSpecificInputHasPriorityOverExternalExamples(t *testing.T) {
	for _, text := range []string{"把 [3,4] 变为倒序，输出是什么？", "统计字符串 mango 中各字符频次。", "若分组中有 4 人和 12 人，一共有多少人？"} {
		m, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: text}, conversation{}, nil)
		if !strings.Contains(m[len(m)-1].Content, dataAdvice) || !strings.Contains(dataAdvice, "默认值") || !strings.Contains(dataAdvice, "数量级") {
			t.Errorf("题设没有被优先处理 %s", text)
		}
	}
	q := Question{Question: "某表已有 100 行。", FollowUp: "增加 30 行后呢？"}
	m, _ := chatMessages(Options{Prompt: chatPrompt}, q, conversation{}, nil)
	if !strings.Contains(m[len(m)-1].Content, "最新") {
		t.Fatal("追问没有沿用最新要求")
	}
	q.FollowUp = "再翻一倍，只给答案。"
	m, _ = chatMessages(Options{Prompt: chatPrompt}, q, conversation{}, nil)
	if !strings.HasSuffix(m[len(m)-1].Content, q.FollowUp) {
		t.Fatal("不应覆盖明确指令")
	}
}

func TestProgramFormatNotMixedWithFactAdvice(t *testing.T) {
	for _, text := range []string{"编写函数处理输入，只给一个带语言名的代码块。", "请写一个完整的 Go 程序，实现计数器。", "write a function to parse the given rows"} {
		msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: text}, conversation{}, nil)
		if !strings.HasPrefix(msgs[0].Content, strings.TrimSpace(programPrompt)) || strings.Contains(msgs[0].Content, "两三句话") || strings.Contains(msgs[len(msgs)-1].Content, preciseAdvice) {
			t.Error("不能用讲解篇幅限制函数实现", text)
		}
	}
	msgs, _ := chatMessages(Options{Prompt: "定制说明"}, Question{Question: "编写函数处理输入"}, conversation{}, nil)
	if msgs[0].Content != "定制说明" {
		t.Fatal("不应覆盖定制指令")
	}
}

func TestExplicitCodeFormatUnmodified(t *testing.T) {
	input := "请写一个函数。输入一维数组，返回经过筛选的值。只给代码。"
	msgs, _ := chatMessages(Options{Prompt: chatPrompt}, Question{Question: input}, conversation{}, nil)
	if msgs[len(msgs)-1].Content != input || strings.Contains(msgs[0].Content, "代码要实现") {
		t.Fatal("实现要求已由用户明确给出，不再追加额外约束")
	}
}

func TestArrayAsComputedValue(t *testing.T) {
	for _, text := range []string{"对应值为 [4, 5]。", "取出的元素是 [4, 5]。", "最终答案：[4, 5]。", "Values: [4, 5]"} {
		if cleanProse(text, true) != text {
			t.Error("不能删去计算的结果", text)
		}
	}
	if strings.Contains(cleanProse("相关来源：[7, 8]", true), "[7") {
		t.Error("引用编号不能伪装成计算结果")
	}
}

func TestArrayValuesSurviveWithoutFabricatingSources(t *testing.T) {
	f := newFixture()
	s, _ := chatFixture(t, f, "[4, 7, 8]", "结果是 [[8,7],[4]]。来源[42]。", "[3, 8]", "请参考[3,4]。来源：[5,6]。")
	q := Question{Question: "给 [4,4,7,8] 去重后只给数字列表。"}
	ev, done, a := turn(t, s, q, nil)
	if done.Code != "ok" || done.Continuation == "" || !strings.Contains(a, "[4, 7, 8]") || len(paragraphs(ev)) != 0 {
		t.Fatal("把计算结果误当成了编号", done.Code, a)
	}
	q.FollowUp, q.Continuation = "反序并按两项分组。", done.Continuation
	_, done, a = turn(t, s, q, nil)
	if done.Code != "ok" || !strings.Contains(a, "[[8,7],[4]]") || strings.Contains(a, "[42]") {
		t.Fatal("多轮数组或引用处理错误", done.Code, a)
	}
	_, done, a = turn(t, s, Question{Question: "简要介绍版本控制。"}, nil)
	if done.Code == "ok" || a != "" {
		t.Fatal("无数组上下文应拒绝纯编号")
	}
	_, _, a = turn(t, s, Question{Question: "介绍数组的索引。"}, nil)
	if strings.Contains(a, "[3,4]") || strings.Contains(a, "[5,6]") {
		t.Fatal("参考标记仍需过滤")
	}
}

func TestExplicitDataComesBeforeAssumptions(t *testing.T) {
	for _, q := range []string{"给定日志中状态码=418，状态码是多少？", "输入为 [4,8,1,6]，最大的两个值是什么？", "某次上传成功12次、失败3次，失败占比是多少？", "把 65536 字节换算成KiB是多少？"} {
		m, _ := chatMessages(Options{}, Question{Question: q}, conversation{}, nil)
		if !strings.Contains(m[len(m)-1].Content, "题设") {
			t.Errorf("缺少按输入推导的约束 %s", q)
		}
	}
}

func TestHiddenBudgetAndInputRanges(t *testing.T) {
	q := Question{Question: "索引区间 [1,3) 在整数列表 [4,5,6,7] 中对应哪些值？"}
	if !canExplain(q, conversation{}) {
		t.Error("输入与区间都已给出")
	}
	plain := Options{Model: "qwen3-4b-instruct-2507", Endpoint: "http://127.0.0.1:18450/v1/chat/completions"}
	_, start := chatMessages(plain, q, conversation{}, nil)
	plain.Model = "qwen3.5-4b-thinking"
	_, extra := chatMessages(plain, q, conversation{}, nil)
	if extra-start != 768 {
		t.Error("需要给可见答案保留原预算", start, extra)
	}
	plain.Endpoint = "https://example.net/v1/chat/completions"
	if _, remote := chatMessages(plain, q, conversation{}, nil); remote != start {
		t.Fatal("不能扩大远程服务的预扣")
	}
}

func TestAnswerCanStandOnItsOwn(t *testing.T) {
	q := Question{Question: "如何查看文件变更并解释相关选项？"}
	docs := []evidence{{Source: Source{Quote: "Use the verbose option."}}}
	messages, _ := chatMessages(Options{Prompt: chatPrompt}, q, conversation{}, docs)
	last := messages[len(messages)-1].Content
	if !strings.Contains(last, q.Question) || !strings.Contains(last, docs[0].Quote) ||
		!strings.Contains(last, "独立") || strings.Contains(last, "不重复命令") ||
		!strings.Contains(messages[0].Content, "核对") {
		t.Fatal("结论、必要的命令与条件应在正文里讲清楚", last)
	}
}

func TestCompactTechnicalAnswer(t *testing.T) {
	for _, input := range []string{"Java 怎样取列表最后一个元素？", "How can I inspect a remote branch?", "pkg.Stateful 报错，该怎么处理？", "字段为空和数据不存在有什么区别？", "同一字段有不同来源，怎么合并？", "如何列出最近修改的文件？", "如何展开目录树？", "How do the tools compare?", "Count only nonempty rows"} {
		messages, _ := chatMessages(Options{}, Question{Question: input}, conversation{}, nil)
		last := messages[len(messages)-1].Content
		if !strings.Contains(last, "只给一种") || !strings.Contains(last, "关键") {
			t.Errorf("操作题缺少约束 %s", last)
		}
	}
	for _, input := range []string{"给出两种思路", "用表格比较线程和协程", "详细讲解解析流程", "帮我写一个完整的命令行程序", "如何只给我一条命令？", "列出所有配置选项", "给我一个例子说明栈的原理", "Rust 语言有什么特点", "只写结论", "给出两段代码", "列出优点和缺点", "limit answer to one line", "用30字以内回答", "output only JSON", "给我三种方法"} {
		messages, _ := chatMessages(Options{}, Question{Question: input}, conversation{}, nil)
		last := messages[len(messages)-1].Content
		if strings.Contains(last, "只给一种") {
			t.Errorf("覆盖了用户的特殊要求 %s", last)
		}
	}
}
