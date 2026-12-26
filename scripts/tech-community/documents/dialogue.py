"""读取浏览器输出与程序运行记录，生成多轮问答的独立补充册。"""

from layout import DOCS, PROOF, Book, proof

CHAT = PROOF + "chat/"


def overview(b, cases):
    first = cases[0]["turns"][0]
    b.page(
        "多轮问答实测",
        f"在小年书搜索「{first['prompt']}」。原先只出现两条资料链接。"
        "这次先解释语言的用途，再分四点展开，最后以多城市天气查询为例，"
        "说明怎样让不同任务同时取数、汇总结果并返回给前端。",
    )
    b.picture(
        "overview-1440",
        "首轮回答原图。编号 [1] 指向并发案例，点击后定位到原帖第 3 行。",
        folder="chat",
    )
    b.h("从提交到看到回答")
    rows = []
    for case in cases:
        turn = case["turns"][0]
        rows.append(
            (
                f"{case['width']} 像素",
                f"{turn['visibleMS'] / 1000:.2f} 秒",
                f"{turn['elapsedMS'] / 1000:.2f} 秒",
                f"{len(case['turns'])} 轮均完成",
            )
        )
    b.table(
        ("浏览器宽度", "看见正文", "首问答完", "含两次追问"),
        rows,
        [25, 22, 22, 31],
        center=(1, 2, 3),
    )
    b.note(
        "2026 年 12 月 26 日，本机 Chrome 159，Qwen3-4B-Instruct-2507。"
        "两种视口各测一次，首段不含加载提示。引用在正文之后显示，窄屏由浏览器模拟。"
    )
    b.links(
        ("浏览器记录", CHAT + "conversation.json"),
        ("完整首屏", CHAT + "search-1440.png"),
        ("窄屏回答", CHAT + "overview-390.png"),
        ("实测说明", DOCS + "CHAT.md"),
    )


def programs(b, turns):
    samples = proof("chat/example-runs.json")["examples"]
    change = proof("chat/timeout-check.json")
    assert len(samples) == 4 and all(row["exit"] == 0 for row in samples)
    b.page("追问能否沿用上一轮程序")
    b.text(turns[1]["prompt"], lead="第二轮")
    b.text(turns[2]["prompt"], lead="第三轮")
    b.picture(
        "turn-2-1440",
        "第三轮原图。后台任务保留，主程序改用 select 同时等结果和计时器。",
        width=5.35,
        folder="chat",
    )
    b.h("实际运行两条路径")
    rows = [
        ("最小程序", "收到通道结果", samples[0]["stdout"].splitlines()[-1]),
        ("原始超时版", "任务 3 秒，等待 2 秒", samples[1]["stdout"].strip()),
        ("单独修改的副本", "任务 1 秒，等待 2 秒", change["stdout"]),
    ]
    b.table(("代码", "条件", "实际输出"), rows, [24, 34, 42])
    b.note(
        "审查代码后，用 go run -race 运行两种视口的四份原始程序。"
        "第三行仅在桌面端副本调整模拟任务耗时。超时让主程序结束等待，"
        "不代表真实后台任务已被取消。"
    )
    b.links(
        ("最小程序", CHAT + "turn-1-1440.png"),
        ("原样运行", CHAT + "example-runs.json"),
        ("单项调整", CHAT + "timeout-check.json"),
    )


def context(b):
    trace = proof("chat/memory.json")["turns"]
    assert len(trace) == 8 and all(item["code"] == "ok" for item in trace)
    b.page(
        "追问时，哪些信息能沿用",
        "在同一页面讨论日志采集工具，先约定读取端口为 7412，"
        "第五轮改为 8623，第六轮设置每 15 秒刷新一次。"
        "第八轮问工具名、当前端口和刷新间隔，页面回答如下。",
    )
    b.text("“" + trace[-1]["reply"] + "”", lead="第八轮")
    b.h("换个问题，再指定一条引用")
    b.picture(
        "reference",
        "搜索 find 和 fd 的差异，继续追问第一段引用中的文件名。",
        width=6.34,
        folder="chat",
    )
    b.text(
        "点击编号可查对应的社区段落。重试只替换最后一轮。换词、切换账号或刷新"
        "会重开对话。模型最多读取六轮压缩的问答，长内容可能被截短。",
        lead="对话范围",
    )
    b.text(
        "引用只支持对应段落。首轮回答提到自动处理版本冲突，"
        "更准确的理解是 Go 按规则选择模块版本，仍需检查接口兼容性。"
        "刷新周期改变对负载的影响也需要另行测量。",
        lead="阅读提醒",
    )
    b.links(
        ("八轮实录", CHAT + "memory.png"),
        ("交互检查", CHAT + "actions.json"),
        ("上下文代码", "internal/answer/conversation.go"),
        ("本机启动", DOCS + "DEPLOY.md"),
    )


def dialogue():
    cases = proof("chat/conversation.json")["cases"]
    b = Book(5, "多轮问答实测", "小年书搜索问答升级与本地程序核验")
    overview(b, cases)
    programs(b, cases[0]["turns"])
    context(b)
    b.save()


if __name__ == "__main__":
    dialogue()
