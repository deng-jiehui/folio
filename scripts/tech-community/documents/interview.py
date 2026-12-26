"""用一次实测的请求复盘并发、数据一致性和技术决策。"""

from layout import DOCS, PROOF, SRC, Book, proof
from results import (
    FIRST,
    LATEST,
    METHOD,
    WORDING,
    evidence,
    interval,
    load_results,
    ranking,
    subset,
)


def walk(b, demo):
    events = demo["result"]["events"]
    s1, s2 = [e["sources"][0] for e in events if e["event"] == "sources"]
    end = events[-1]
    t = end["timings"]
    assert end["code"] == "ok" and end["mode"] == "model"
    assert t["shared_candidates"] and t["model_calls"] == 1
    b.page(
        intro=(
            "面试时，我会先请对方看这一条真实请求。从用户的疑问出发，"
            "解释两个并行请求如何共享候选，"
            "再说明为什么每个引用仍要向主库查证。"
        )
    )
    b.h("用户看到了什么")
    b.text(demo["question"], lead="读者的问题")
    b.text(s1["quote"] + " [1]")
    b.text(s2["quote"] + " [2]")
    b.h("打开任一引用就能检查它")
    b.table(
        ["编号", "帖子与段落", "如何复核"],
        [
            (
                f"[{s['number']}]",
                s["title"],
                f"修订 {s['revision']}，{s['anchor']}，{s['heading']}。",
            )
            for s in (s1, s2)
        ],
        [11, 54, 35],
        center=(0,),
    )
    b.text(
        "这次有两项判断。第一条解释仓库里的特定规则，第二条给出实际跑过的"
        "对照命令。只有第一条时，"
        "读者还不知道怎样区分文件不存在和工具主动忽略。",
        before=10,
    )
    b.h("怎样从日志之外找到这次调用")
    b.code(
        "request_id  "
        + end["request_id"]
        + "\n"
        + s1["url"]
        + "\n"
        + s2["url"]
    )
    b.text(
        "同一提交的列表与问答共用请求编号。演示脚本保存的是自建数据的"
        "完整响应，应用运行日志不需要为此写入原始提问、签名或访问凭据。"
    )
    b.links(
        ("实际事件", PROOF + "showcase14/demo.json"),
        ("命令输出", PROOF + "find-contrast.txt"),
        ("脚本", SRC + "demo.mjs"),
        ("定位逻辑", "web/src/views/PostView.vue"),
    )


def parallel(b, demo):
    t = demo["result"]["events"][-1]["timings"]
    follow = demo["follow"]["events"][-1]["timings"]
    b.page(
        "一次回车为什么要发两条请求",
        (
            "普通列表必须能在模型繁忙、额度用完甚至关闭时独立工作。"
            "浏览器给两条请求同一个编号，"
            "服务器只共享其中可安全复用的那一页关键词候选。"
        ),
    )
    b.table(
        ["参与者", "并行动作", "边界"],
        [
            (
                "浏览器",
                "GET 搜索与 POST 解答同时发起，分别更新卡片与列表。",
                "换词时中止旧流，晚到的编号不能更新当前页面。",
            ),
            (
                "关键词任务",
                "以提交编号、问题和标签为键。"
                "后台协程请求 ES，关闭完成通道通知等待者。",
                "共享表只存候选。任务最多 3 秒，完成后再保留 1.5 秒。",
            ),
            (
                "候选处理",
                "可与关键词并行请求向量，"
                "融合后批读段落。先选出处，再读权威原文。",
                "向量或重排未按时完成，转用关键词候选。",
            ),
            (
                "查证与模型",
                "短段落并行读原文，再次批查可见性。一次推理选择编号。",
                "有效来源和段落逐次复核，任一失效就停流。",
            ),
        ],
        [19, 43, 38],
        size=10.5,
        pad=70,
    )
    b.h("这次演示实际用时")
    b.table(
        ["调用", "检索", "核验", "模型", "首段发出", "总计"],
        [
            (
                name,
                *(
                    f"{stats[k + '_ms']:.1f}"
                    for k in (
                        "retrieval",
                        "verification",
                        "model",
                        "first",
                        "total",
                    )
                ),
            )
            for name, stats in (("原问题", t), ("追问", follow))
        ],
        [18, 16, 16, 16, 18, 16],
        center=range(1, 6),
    )
    b.note(
        "单位为毫秒，来自这一次服务端事件。首段时长是发送时间，"
        "不能代替浏览器可见帧的 P95。追问使用新的上下文重新检索。"
    )
    b.text(
        "共享任务与任意一名等待者的取消分开处理。"
        "若读者点“停止”，列表仍在等，"
        "就让查询继续。最后一名等待者退出时，才取消底层任务。"
        "记录到期按原任务指针清理，防止老定时器误删同键的新查询。"
    )
    b.links(
        ("合并与取消", "internal/search/pair.go"),
        ("取消测试", "internal/search/upgrade_test.go"),
        ("前端读取", "web/src/stream.ts"),
        ("模型调用", "internal/answer/model.go"),
    )


def consistency(b):
    b.page(
        "让旧任务不能恢复已撤回的内容",
        (
            "面试官若问为什么不依赖 ES 的最新版本，我会先画出一个反例。"
            "用户正在读一篇公开帖，作者已改为私密，两个副本还没来得及失效。"
        ),
    )
    b.h("以修订 7 转到修订 8 为例")
    b.note(
        "以下用简化版本号说明一种可能顺序，真实撤回时点和观察结果见下表。"
    )
    b.table(
        ["顺序", "可能发生的事", "系统采取的措施"],
        [
            (
                "一",
                "旧任务读到公开版 7，开始下载原文。",
                "下载期间不占用发布事务的行锁。",
            ),
            (
                "二",
                "作者转私密。主库写入修订 8 与 outbox。",
                "旧版缓存和检索候选的权限立即需要复核。",
            ),
            (
                "三",
                "新任务先把撤回标记写入 ES。",
                "标记只含必要状态，别名过滤不可见项。",
            ),
            (
                "四",
                "下载完毕的旧任务尝试写回版本 7。",
                "external_gte 拒绝低版本覆盖。同版本重投应得到一致状态。",
            ),
        ],
        [12, 42, 46],
        center=(0,),
        pad=65,
    )
    b.h("故意让索引和详情缓存同时过期")
    b.table(
        ["撤回时点", "撤回前已发送", "之后新增越权", "复检和追问"],
        [
            ("候选已返回", "0 段", "0 次", "证据不足"),
            ("模型探针调用中", "0 段", "0 次", "证据不足"),
            ("首条来源已发", "0 段", "0 次", "证据不足"),
            ("首段文字已发", "1 段", "0 次", "证据不足"),
        ],
        [29, 24, 24, 23],
        center=(1, 2, 3),
        pad=60,
    )
    b.text(
        "权限核对必须紧邻模型调用，"
        "也要在发送每条来源、段落和完成事件前重新执行。"
        "模型哪怕只选中第一条，生成过程中用过的其他来源也要继续核查。"
        "只查一次主库无法覆盖流式发送期间发生的变化。",
        before=10,
    )
    b.links(
        ("索引消费", "internal/search/indexer.go"),
        ("发布", "internal/post/service.go"),
        ("发流检查", "internal/answer/engine.go"),
        ("撤回实测", PROOF + "checks/release-withdrawal.log"),
    )


def accuracy(b):
    old, now = load_results(FIRST), load_results(WORDING)
    b.page(
        "衡量检索和回答各自的收益",
        (
            "我先看帖子列表，再看候选和回答。只要有一篇来源被检出，"
            "前五命中就会得分。对需要两篇互补证据的题，两篇都正确引用才算完整。"
        ),
    )
    b.h("同一套新问法的前后对照")
    rows = []
    for report in (old, now):
        for key in ("keyword", "hybrid", "rerank"):
            group = subset(report, key)[0]
            assert group["concurrency"] == 1 and group["phase"] == "cold"
            s = group["stats"]
            rows.append(
                (
                    report["label"],
                    METHOD[key],
                    str(s["hit5"]),
                    str(s["correct"]),
                    f"{s['supported']}/{s['judgments']}",
                    str(s["refused"]),
                    f"{s['first']['p95']:.1f}",
                )
            )
    b.table(
        ["批次", "方案", "前五", "完整", "支持", "拒答", "首段 P95"],
        rows,
        [11, 15, 12, 12, 17, 14, 19],
        center=range(7),
        size=10.5,
    )
    b.note(
        "仅比较单并发冷组。前五和完整的分母是 80，拒答是 20，首段单位为毫秒。"
        "同题调优后的数值是回归成绩，时间变化不能解释为单一代码改动的效果。"
    )
    b.h("为什么 Git 工作树题看上去答对了却被扣分")
    b.text(
        "用户问每个工作树的位置和分支。原答案先给出 git worktree list，"
        "随后又建议读取当前分支。第二条只能反映所在工作树，缺乏独立贡献。"
        "对照后发现，“核对”这类动词被当成新证据，"
        "未匹配工作树的教程也被保留。"
    )
    b.text(
        "修改时保留原关键词召回和标签过滤。中英文混排时，若同一字段包含命令及"
        "其参数，就增加相关性得分。选句时优先完整覆盖技术对象的段落，"
        "补充来源还必须证明另一项条件、步骤或适用版本。"
    )
    b.text(
        "另一类问题是用查看日志的方法回答实际订单号。故障现场的数值需要对应的"
        "观测记录。即便教程匹配所有工具名，也不能从一条查看命令推断历史值。"
    )
    b.links(
        ("修订前", evidence(FIRST, "keyword-1-cold.jsonl")),
        ("修订后", evidence(WORDING, "keyword-1-cold.jsonl")),
        ("选句规则", "internal/answer/relevance.go"),
        ("独立反例", "internal/answer/relevance_test.go"),
    )


def cost(b):
    report = load_results(LATEST)
    t = report["totals"]
    b.page(
        "多用一路召回值不值得",
        (
            "把同一方案在浏览器端的耗时和服务端的排序拆开看。"
            "下表用第五套的 90 篇帖子和 100 道回归题，只读问答候选。"
        ),
    )
    b.table(
        ["方案", "首篇命中", "前五命中", "前五齐全", "候选耗时"],
        [
            (
                METHOD[s["method"]],
                f"{s['hit1']}/80",
                f"{s['hit5']}/80",
                f"{s['all5']}/80",
                interval(s["candidates"]),
            )
            for s in report["scores"]
        ],
        [17, 18, 18, 18, 29],
        center=range(1, 5),
        size=10.5,
    )
    a = ranking(report, "keyword")
    c = ranking(report, "rerank")
    delta = c["hit1"] - a["hit1"]
    dms = c["candidates"]["p95"] - a["candidates"]["p95"]
    b.note("候选耗时为 100 次只读候选请求的 P50 / P95，单位毫秒，不含生成。")
    b.text(
        f"与关键词相比，重排首篇命中数的变化为 {delta:+d} 题，"
        f"候选 P95 的变化为 {dms:+.1f} 毫秒。普通列表仍按关键词排序，"
        "即使重排提高了问答候选的名次，也不会自动提高普通列表的前五命中率。"
    )
    b.h("读者实际要等多久")
    rows = []
    for row in report["batches"]:
        if row["concurrency"] == 5 and row["phase"] == "cold":
            stats = row["stats"]
            rows.append(
                (
                    METHOD[row["method"]],
                    interval(stats["list"]),
                    interval(stats["first"]),
                    interval(stats["complete"]),
                )
            )
    b.table(
        ["方案", "列表可见", "带引首段", "完整回答"],
        rows,
        [19, 27, 27, 27],
        center=range(1, 4),
    )
    b.note("第五套回归，并发 5，冷组。各列为可见帧 P50 / P95，单位毫秒。")
    b.text(
        f"本轮 1200 次启用问答的页面提交中，{t['shared']} 次复用了关键词候选，"
        f"{t['supplements']} 次补检，共发起 {t['modelCalls']} 次本机选句。"
        "可用原文摘录作为低成本起点，在相似干扰多的环境再比较重排。"
    )
    b.links(
        ("候选排名", evidence(LATEST, "rank.jsonl")),
        ("实测分组", evidence(LATEST, "groups.csv")),
        ("重排实现", "internal/answer/rerank.go"),
        ("用量", evidence(LATEST, "report.json")),
    )


def questions(b):
    b.page(
        "五个常见追问",
        (
            "每个回答都给出验证入口。"
            "演示时可以先看测试和事件记录，再打开相应实现。"
        ),
    )
    b.h("一　为什么不缓存完整答案")
    b.text(
        "完整答案依赖全部证据的版本、标签和权限。引用任意一篇发生变化，"
        "整条答案都需要重新授权。当前仅短时共享候选，"
        "重提与追问仍按主库重新核验。"
    )
    b.links(
        ("查询合并", "internal/search/pair.go"),
        ("过期副本测试", "internal/answer/withdrawal_integration_test.go"),
    )
    b.h("二　只验证引用编号够不够")
    b.text(
        "编号合法只说明来源存在。这里还核对发布版原文、标题路径和锚点。"
        "模型只返回编号，正文由服务端取原句并编号。"
        "逐题初评继续检查原句是否真正回答问题。"
    )
    b.links(
        ("编号解析", "internal/answer/model.go"),
        ("逐题复核", DOCS + "REVIEW.html"),
    )
    b.h("三　事务提交后消息发送失败怎么办")
    b.text(
        "帖子变更和 outbox 在同一事务落库。发布进程可重拾未确认的事件，"
        "消费按当前版本重建。"
        "超过重试限制的事件进入死信队列，修复后可单独重放。"
    )
    b.links(
        ("发布器", "internal/messaging/publisher.go"),
        ("重放工具", "cmd/dlq/main.go"),
        ("演练", PROOF + "checks/release-replay.log"),
    )
    b.h("四　怎么证明超时没有拖垮普通搜索")
    b.text(
        "把一次真实模型请求限制到 30 毫秒，核对页面保留帖子和已验证摘录。"
        "再关闭问答，检查搜索仍可翻到第二页，翻页过程中新增问答调用为零。"
    )
    b.links(
        ("故障注入", "web/bench/failure.mjs"),
        ("实际结果", evidence(LATEST, "failures/checks.json")),
    )
    b.h("五　权限违规为零能保证任何时刻都安全吗")
    b.text(
        "它只说明覆盖到的撤回时点没有新增越权。"
        "主库核对和网络发送之间仍有窗口，"
        "授权有效时已交给读者或模型的数据也无法追回。日志只留必要状态。"
    )
    b.links(
        ("撤回日志", PROOF + "checks/release-withdrawal.log"),
        ("对象复核", "internal/post/content.go"),
    )


def interview():
    b = Book(4, "后端面试复盘", "以一次双帖请求解释并发、版本和实测收益")
    demo = proof("showcase14/demo.json")
    walk(b, demo)
    parallel(b, demo)
    consistency(b)
    accuracy(b)
    cost(b)
    questions(b)
    b.save()


if __name__ == "__main__":
    interview()
