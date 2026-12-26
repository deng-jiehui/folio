"""从逐组试验结果生成部署、回退、性能、质量与成本说明。"""

import json

from layout import DOCS, PROOF, ROOT, SRC, Book, data, proof
from results import (
    ACCEPT,
    BASE,
    BLIND,
    FIRST,
    FOURTH,
    INITIAL,
    LATEST,
    METHOD,
    MIDDLE,
    PAIRS,
    RETEST,
    WORDING,
    evidence,
    interval,
    load_results,
    peak,
    performance,
    subset,
)


def environment(b):
    b.page(
        intro=(
            "要复看演示，先查本地服务状态。要复现实测，另建空库，"
            "使用同一批公开帖并核对原文。以下结果来自单机回环和合成数据，"
            "外部服务与生产容量尚未验证。"
        )
    )
    b.h("这台电脑的实测环境")
    b.table(
        ["项目", "版本或设置"],
        [
            (
                "主机",
                "Windows 11 专业版 26100，Ryzen "
                "7 9700X，8 核 16 线程，32 GB 内存",
            ),
            ("显卡", "RTX 5060，显存 8151 MiB，驱动 621.01，Vulkan 后端"),
            (
                "构建",
                "PowerShell 7.6.9，Go 1.26.8，Node "
                "24.19.0，npm 11.17.0，Vite 7.3.8",
            ),
            ("浏览器", "Chrome 159.0.8154.113，性能测试视口 1440 × 1000"),
            ("容器", "Docker Engine 29.2.1，Compose 5.0.2，Linux 容器"),
            ("数据库与消息", "MySQL 8.4.10，Redis 8.2.4，Kafka 4.3.1"),
            (
                "检索与对象",
                "Elasticsearch 8.19.25 配同版本 "
                "IK，MinIO 2024-12-18T13-15-44Z",
            ),
            (
                "证据选句",
                "Qwen3-1.7B Q8_0，llama.cpp b13368，"
                "5 路并行，总上下文 20480，关闭思考",
            ),
            (
                "向量",
                "bge-small-zh-v1.5，ONNX Runtime 1.20.1，"
                "CPU，512 维归一化向量，Python 3.10.20",
            ),
        ],
        [23, 77],
    )
    b.h("从已有演示库开始")
    b.code(
        "./scripts/tech-community/models.ps1 status\n"
        "./scripts/community.ps1 status -Project xnsfinal -Offline\n"
        "Invoke-RestMethod -NoProxy http://127.0.0.1:18080/readyz"
    )
    b.text(
        "在原工作区运行。服务就绪后访问 http://127.0.0.1:5173。"
        "新工作区请用不同项目名，并确保同一组端口空闲。"
        "文首的应用指纹取应用清单 SHA-256 前 12 位。"
    )
    b.links(
        ("版本清单", PROOF + "version.json"),
        ("部署手册", DOCS + "DEPLOY.md"),
        ("本地镜像", "deploy/tech-community/offline.yaml"),
        ("模型摘要", SRC + "models.ps1"),
    )


def startup(b):
    b.page(
        "在空库启动演示",
        (
            "在仓库根目录用 PowerShell 7 操作。"
            "需要 OpenSSL、Go、Node、Chrome 和 "
            "Docker。默认仅用已核验原文。以下步骤启用本机模型与演示验证码。"
        ),
    )
    b.h("使用 Python 3.10 准备模型与依赖")
    b.code(
        "python -m venv tmp/xns-python\n"
        "$py = (Resolve-Path tmp/xns-python/Scripts/python.exe).Path\n"
        "& $py -m pip install -r scripts/tech-community/requirements.txt\n"
        "./scripts/tech-community/models.ps1 fetch\n"
        "./scripts/tech-community/models.ps1 start -Python $py"
    )
    b.text(
        "fetch 核验四份文件，start 核对运行库并预热。Qwen 和 BGE 分别绑定本机 "
        "18450 和 18451。模型、容器镜像和本机密钥不随源码包分发。"
    )
    b.h("启动本地镜像并发布示例")
    b.code(
        "$app = @{Project='xnsfinal4'; Offline=$true; LocalCodes=$true;\n"
        "         LocalModels=$true}\n"
        "./scripts/community.ps1 up @app\n"
        "$env:XNS_PROJECT = $app.Project\n"
        "node scripts/tech-community/demo.mjs\n"
        "node web/bench/covers.mjs\n"
        "node scripts/tech-community/gallery.mjs\n"
        "./scripts/community.ps1 pause-worker @app\n"
        "./scripts/community.ps1 worker @app\n"
        "node scripts/tech-community/demo.mjs\n"
        "node web/bench/showcase.mjs"
    )
    b.text(
        "本机拉取 Docker Hub 时遇到 TLS 错误，采用预置的替代镜像。"
        "按手册准备离线镜像，或在原镜像可用时去掉 Offline。"
        "重启 worker 刷新热门榜。示例图位于项目的 tmp 子目录。"
    )
    b.h("停机保留数据卷")
    b.code(
        "./scripts/community.ps1 down @app\n"
        "./scripts/tech-community/models.ps1 stop"
    )
    b.links(
        ("启动器", "scripts/community.ps1"),
        ("镜像构建", "scripts/build-community-deps.ps1"),
        ("发帖脚本", SRC + "demo.mjs"),
        ("截图检查", "web/bench/showcase.mjs"),
    )


def settings(b):
    b.page(
        "控制模型和服务边界",
        (
            "下表变量均加 XNS_ 前缀。修改后在同一个隔离项目先 stop 再 start。"
            "自定义模型时去掉 -LocalModels，"
            "该选项会覆盖生成地址、模型和检索配置。"
        ),
    )
    b.table(
        ["环境变量后缀", "默认值或可选值", "影响范围"],
        [
            (
                "ANSWER_MODE",
                "extract、model、off",
                "原文摘录、模型选句或关闭解答。关闭仍返回帖子。",
            ),
            (
                "RETRIEVAL",
                "keyword、hybrid、rerank",
                "关键词、双路融合或补充重排。普通列表只走关键词。",
            ),
            (
                "EMBED_URL",
                "本机 18451 的 /embed",
                "索引与查询应使用同一向量模型。查询限 420 ms。",
            ),
            (
                "ANSWER_URL\nMODEL",
                "本机 18450 的聊天接口，qwen3-1.7b",
                "显式启用实模时使用。浏览器不能提供模型地址。",
            ),
            (
                "AUTHORIZED_ORIGIN\nAPI_KEY",
                "默认空",
                "非本机服务须另获授权并指定匹配的 "
                "HTTPS 来源。只在服务端注入。",
            ),
            (
                "PROMPT_FILE",
                "默认内嵌提示词",
                "自定义文件非空且不超过 8192 字节。",
            ),
            (
                "ANSWER_TIMEOUT_MS\nMODEL_TIMEOUT_MS\nRERANK_TIMEOUT_MS",
                "8000\n2200\n60",
                "总时限、一次模型调用和本地重排。到限后停止或降级。",
            ),
            (
                "ANSWER_CONCURRENCY\nANSWER_RATE",
                "8 路\n每秒 2 次",
                "单进程并发限制，按账号或访客地址限流。",
            ),
            (
                "TOKEN_BUDGET\nDAILY_BUDGET",
                "3500\n100 万",
                "按保守上界预扣。仅本机有效回执可返还差额。",
            ),
        ],
        [34, 25, 41],
        size=10,
        pad=62,
    )
    b.h("注册和授权")
    b.text(
        "LocalCodes 只供回环演示。反向代理也可能来自回环，对外须禁用。"
        "真实邮件需 SMTP_ADDR、SMTP_FROM、SMTP_PASSWORD，使用隐式 TLS。"
        "管理员由受信运维维护，注册用户不能自授。"
    )
    b.links(
        ("模型限制", "internal/answer/options.go"),
        ("提示词", "internal/answer/prompt.txt"),
        ("邮件投递", "internal/user/delivery.go"),
        ("向量实现", SRC + "embedding.py"),
    )


def upgrades(b):
    prefix = "upgrade-verified/"
    base = proof(prefix + "baseline.json")
    after = proof(prefix + "recovered.json")
    ready = proof(prefix + "enqueue.json")
    legacy = proof(prefix + "legacy.json")
    restored = proof(prefix + "restore.json")
    assert restored["consistentIDsAuthorsTitlesAndRevisions"] == 2
    assert restored["objects"]["restored"] == 2
    assert restored["objects"]["matchedBytes"] == 2
    b.page(
        "迁移、积压和回退演练",
        (
            "演练脚本检查基线提交、独立项目、端口和卷。原版仅写入合成数据。"
            "不在生产库执行，也不回退本地工作区。"
        ),
    )
    b.code(
        "git clone https://github.com/deng-jiehui/folio.git "
        "tmp/folio-reference\n"
        "$lab = @{Reference='tmp/folio-reference'; Project='xnsbaseline51'}\n"
        "./scripts/tech-community/upgrade-lab.ps1 @lab"
    )
    b.h("由原版走到新版再回查")
    b.table(
        ["步骤", "执行与核验", "隔离库记录"],
        [
            (
                "基线",
                "从提交 65514f7 构建，原 API 写入两帖。"
                "对同一个问题查询 100 次。",
                f"HTTP P50 {base['p50']:.2f} ms，P95 {base['p95']:.2f} ms，"
                f"失败 {base['failures']} 次。",
            ),
            (
                "停写与迁移",
                "在临时断网实例恢复数据库与两篇正文，"
                "核对对象摘要。两次执行增量 SQL。",
                "原始两篇逐字节相符。新增字段、表和索引，DDL 重复执行通过。",
            ),
            (
                "历史回填",
                "先建 v3，再回填并刷新。以原子操作切换读别名，保留 v2。",
                "原来的两篇均命中，摘录方式给出两条引用。",
            ),
            (
                "暂停消费",
                "再发九帖，分别下架、转私密、删除一篇。"
                "恢复 worker 后轮询检索。",
                f"积压 {ready['pending']} 条，"
                f"{after['catchUp'] / 1000:.3f} 秒后"
                f"{after['visible']} 篇可见，{after['excluded']} 篇排除。",
            ),
            (
                "隔离回退",
                "停新版，将下架帖转私密。核对 v2 只含两篇仍有效的帖，"
                "换空 Redis。",
                f"原版只读命中 {legacy['baselineHits']} 篇。"
                "无下架且公开的记录。",
            ),
            (
                "再次前切",
                "停旧 API，复用有可见性过滤的 v3，重验全部样例。",
                "待发消息归零。保留审核历史，临时管理员剩余 0。",
            ),
        ],
        [16, 47, 37],
        size=10.5,
        pad=66,
    )
    b.h("不允许直接把受限数据交回旧程序")
    b.text(
        "回退 SQL 不删新增列和表。原版不识别下架状态，"
        "旧索引或缓存可能泄露正文。"
        "仅允许经过核验的隔离只读回查。再次上线前同步受影响记录，"
        "逐篇人工复核，不能自动改为公开。"
    )
    b.links(
        ("迁移", "deploy/mysql/migrate-community.sql"),
        ("回退", "deploy/mysql/rollback-community.sql"),
        ("演练", SRC + "upgrade-lab.ps1"),
        ("检查点", PROOF + prefix + "rehearsal.jsonl"),
        ("还原检查", PROOF + prefix + "restore.json"),
        ("积压恢复", PROOF + prefix + "recovered.json"),
    )


def measurements(b):
    b.page(
        "复跑五套百题",
        (
            "在另一个空库中评测。先开启两项本机模型，使用 23080 管理测试账号，"
            "另用 23081 与 5176 采样。"
            "下面的命令把结果放进 tmp，保留随包的原始记录。"
        ),
    )
    b.code(
        "$a = @{Project='xnseval51'; Offset=15000; Offline=$true;\n"
        "       SkipWeb=$true; LocalCodes=$true; LocalModels=$true;\n"
        "       WebPort=5175}\n"
        "npm.cmd --prefix web ci --no-audit --no-fund\n"
        "./scripts/community.ps1 up @a\n"
        "$m = @{Project=$a.Project; Corpus='v1'; Batch='run51';\n"
        "       Evidence='tmp/bench51'}\n"
        "./scripts/tech-community/assess.ps1 run @m\n"
        "./scripts/community.ps1 down @a"
    )
    b.text(
        "再测 v2 到 v5。项目、批次、目录编号依次改为 52 到 55。"
        "停上一组后另建新库。"
        "把 run 换成 report 即可离线复算题集、来源和逐题统计。"
    )
    b.h("怎样测算")
    b.table(
        ["项目", "固定规则"],
        [
            (
                "样本",
                "每套 90 篇合成公开帖、80 道可答和 20 道无证据题。"
                "五个领域各 16 加 4 题，共 10 道需两篇互补证据。",
            ),
            (
                "对照",
                "关闭、关键词、混合和重排分别跑并发 "
                "1 与 5。每位读者用独立账号。"
                "每组 100 题，两种页面状态，共 1600 次。",
            ),
            (
                "冷热",
                "冷为新的浏览器上下文首提，热为同页重提。请求编号每次更新。"
                "服务、依赖和模型常驻，未测整机冷启动。",
            ),
            (
                "浏览器",
                "从提交标记到首篇标题可见、含引用结论可见和结束。"
                "记录同一 SSE 的副本，不二次发问。"
                "占位、拒答和空页不计作首段。",
            ),
            (
                "分位数",
                "原始耗时升序排列，取样本数乘比例后向上取整的位次。"
                "比较各组 P95，不把组间分位数再平均。",
            ),
        ],
        [18, 82],
        size=10.5,
        pad=62,
    )
    b.links(
        ("固定题集", "bench/community/corpus-v1.json"),
        ("新问法", "bench/community/corpus-v2.json"),
        ("新帖", "bench/community/corpus-v3.json"),
        ("第四套", "bench/community/corpus-v4.json"),
        ("独立新题", "bench/community/corpus-v5.json"),
        ("启动脚本", SRC + "assess.ps1"),
        ("计时", "web/bench/measure.mjs"),
        ("初评规则", SRC + "judge.mjs"),
    )


def timings(b, reports):
    b.page(
        "服务阶段和传输差额",
        "仅看问答请求。下表取并发 5 的冷组，"
        "按 P50 / P95 列出耗时，单位为毫秒。",
    )
    rows = []
    for batch, report in reports.items():
        for row in subset(report):
            if row["phase"] != "cold" or row["concurrency"] != 5:
                continue
            s = row["stats"]
            times = [
                interval(s[k])
                for k in ("retrieve", "verify", "inference", "transport")
            ]
            rows.append((batch[1], METHOD[row["method"]], *times))
    b.table(
        ["批次", "检索", "候选与选句", "权限与原文", "模型", "传输差额"],
        rows,
        [10, 12, 20, 19, 21, 18],
        center=range(6),
        size=10,
        pad=38,
    )
    b.h("为什么表内各列不能直接相加")
    b.text(
        "检索列含候选、可选重排和选句，补检时累积。核验列统计主库及原文检查，"
        "模型列只计真实发起的请求。无证据时可能提前结束，各列样本数不同，"
        "分位数也不一定来自同一条请求。"
    )
    b.text(
        "传输差额用浏览器资源计时的问答请求持续时间减去服务端总时长，"
        "包括本机调度、排队、代理、传输与计时误差。"
        "从提交到读者看到首段还要等浏览器渲染，二者应分开使用。"
    )
    b.h("重新核算")
    b.text(
        "用同组 JSONL 核对逐题 CSV 的阶段耗时、候选复用及回退记录。"
        "报告另列程序、浏览器、题集摘要和耗时分布。"
    )
    b.links(
        ("浏览器测量", "web/bench/measure.mjs"),
        ("服务端计时", "internal/answer/engine.go"),
        ("统计方法", SRC + "statistics.mjs"),
        ("复算入口", SRC + "report.mjs"),
    )


def degradation(b, reports):
    """以一次自然发生的检索超时说明统计边界。"""
    path = evidence(BASE, "rerank-5-cold.jsonl")
    records = (ROOT / path).read_text(encoding="utf-8").splitlines()
    item = next(r for r in map(json.loads, records) if r["id"] == "C20")
    corpus = data("bench/community/corpus-v1.json")
    case = next(r for r in corpus["cases"] if r["id"] == item["id"])
    t = item["timings"]
    assert t["ranking_fallback"] == "rerank_timeout"
    assert t["model_calls"] == 0 and not item["paragraphs"]
    assert item["grade"]["refused"] and item.get("firstMS") is None
    b.page(
        "一次真实的重排超时",
        (
            "b03 的五并发冷组出现检索回退。"
            "这里用 C20 的原始计时说明为何检索超时、生成超时和请求失败"
            "需要各自计数。此样本保留在正常测试内。"
        ),
    )
    b.text(case["question"], lead="用户提问　")
    b.text(
        "社区里只有查看日志的做法，没有那次订单的日志。"
        "依据现有材料，不能推断具体订单。"
    )
    b.table(
        ["实测节点", "耗时", "解释"],
        [
            (
                "首篇标题可见",
                f"{item['listMS']:.1f} ms",
                "列表请求独立显示，无须等待模型。",
            ),
            (
                "本地重排",
                f"{t['rerank_ms']:.3f} ms",
                "已超过 60 毫秒，放弃重排结果，回到关键词顺序。",
            ),
            (
                "检索与选句",
                f"{t['retrieval_ms']:.3f} ms",
                f"共 {t['searches']} 次检索。含上述重排及补检时间。",
            ),
            (
                "模型调用",
                f"{t['model_ms']:.1f} ms",
                "没有可靠证据，生成调用为零。",
            ),
            (
                "服务端总计",
                f"{t['total_ms']:.3f} ms",
                "以证据不足结束，没有伪造来源。",
            ),
            (
                "页面拒答可见",
                f"{item['completeMS']:.1f} ms",
                "记录拒答时延，不计入首段和正常回答的分位数。",
            ),
        ],
        [24, 19, 57],
        size=10.5,
        pad=65,
    )
    b.h("如何理解这次降级")
    b.text(
        "重排在循环内与返回前检查截止时间。检查时可能已超过时限，"
        "记录保留实际耗时，不把测量值截成 60 毫秒。"
        "这次有正常的拒答事件，没有发生生成超时和请求失败。"
    )
    b.h("五套回归中的回退次数")
    counts = []
    for batch, report in reports.items():
        count = report["totals"]["rankingFallbacks"]
        counts.append(f"{batch[1]} 为 {count} 次")
    b.text("、".join(counts) + "。详见实测汇总。")
    b.links(
        ("原始行", path),
        ("截止时间", "internal/answer/rerank.go"),
        ("全部回退", DOCS + "RESULTS.md"),
        ("查看同题", DOCS + "REVIEW.html"),
    )


def quality(b, reports):
    b.page(
        "可答题和无证据题的初评",
        (
            "每个方案有 4 组，下面每列分别取其中最低的比率。"
            "同一行的最低值可能来自不同并发或冷热条件。所有比率均为程序初评。"
        ),
    )
    rows = []
    for batch, report in reports.items():
        for method in ("keyword", "hybrid", "rerank"):
            tests = subset(report, method)
            cols = [
                f"{min(r['metrics'][key] for r in tests):.1%}"
                for key in ("hit5", "correct", "support", "refuse")
            ]
            length = max(r["stats"]["longest"] for r in tests)
            rows.append((batch[1], METHOD[method], *cols, str(length)))
    b.table(
        [
            "批次",
            "方案",
            "前五命中",
            "完整正确",
            "引用支持",
            "正确拒答",
            "最长字数",
        ],
        [("目标", "各组", "≥ 90%", "≥ 85%", "≥ 95%", "≥ 95%", "≤ 300"), *rows],
        [10, 12, 16, 16, 16, 16, 14],
        center=range(7),
        size=10,
        pad=35,
    )
    b.h("如何判断一条回答")
    b.text(
        "前五命中要求普通列表前五篇至少包含一篇标注来源。"
        "完整正确要求全部必要判断都有对应原句，必要证据缺一条就扣掉整题。"
        "每组分母固定为全部 80 道可答题，不能排除拒答或故障。"
    )
    b.text(
        "引用支持率的分母是所有实际返回的关键判断。逐条核对来源编号、"
        "帖子、修订、锚点、链接、摘录和标注，额外的泛相关句也要扣分。"
        "无证据题中只有明确提示不足且没有段落及来源才算正确拒答。"
    )
    b.note(
        "表中五批为交付版的同集复测。第五套独立新题首测另列。"
        "未由独立评审者逐题核对，不代表真实社区的通用准确率。"
    )
    b.links(
        *((k[2], evidence(k, "items.csv")) for k in reports),
        ("严格判分", SRC + "judge.mjs"),
    )


def comparison(b, reports):
    b.page(
        "候选排名与运行成本",
        "各方案每套另查 100 次问答候选，关闭生成。普通列表始终使用关键词。",
    )
    rows = []
    for batch, report in reports.items():
        for s in report["scores"]:
            rows.append(
                (
                    batch[1],
                    METHOD[s["method"]],
                    str(s["hit1"]),
                    str(s["hit5"]),
                    str(s["all5"]),
                    f"{s['mrr']:.4f}",
                    interval(s["candidates"]),
                )
            )
    b.table(
        ["批次", "方案", "首篇", "前五", "前五齐全", "MRR", "候选耗时"],
        rows,
        [10, 14, 10, 10, 17, 14, 25],
        center=range(7),
        size=10,
        pad=22,
    )
    b.note(
        "命中数分母都是 80。齐全要求所需帖子都在前五。"
        "MRR 为首个标注帖排名倒数的均值，"
        "未命中记零。耗时为 100 次候选请求的 P50 / P95，单位毫秒。"
    )
    b.h("每批 1600 次页面提交的实际用量")
    rows = []
    for batch, report in reports.items():
        t = report["totals"]
        rows.append(
            (
                batch[1],
                str(t["shared"]),
                str(t["supplements"]),
                str(t["vectors"]),
                str(t["modelCalls"]),
                f"{t['inputTokens']:,}",
                f"{t['outputTokens']:,}",
            )
        )
    b.table(
        [
            "批次",
            "复用候选",
            "补检",
            "用向量",
            "模型调用",
            "输入令牌",
            "输出令牌",
        ],
        rows,
        [10, 16, 10, 13, 16, 18, 17],
        center=range(7),
        size=10,
        pad=23,
    )
    b.note(
        "同次提交可复用候选，完整答案缓存命中 0。按本地模型回执统计，"
        "外部推理费用为 0 元。未计电费、折旧、预热、故障注入和只读排名。"
    )
    b.links(
        ("候选融合", "internal/search/candidates.go"),
        ("重排规则", "internal/answer/rerank.go"),
        ("只读测量", "internal/answer/measurement_lab_test.go"),
        ("令牌核算", "internal/answer/model.go"),
    )


def lessons(b, reports):
    before = load_results(FIRST)
    initial = subset(before, "keyword")[0]["stats"]
    after = subset(reports[WORDING], "keyword")[0]["stats"]
    b.page(
        "从失败判断该改哪里",
        (
            "调试先走 HTTP，正式组才用浏览器计时。"
            "初次关键词测试前五命中 80 道，"
            "完整正确只有 68 道。仅看召回率会漏掉选句和拒答问题。"
        ),
    )
    rows = []
    for task in ("p01-keyword", "p02-keyword", "p03-keyword", "p04-hybrid"):
        file = f"evaluation/{task}-http.json"
        t = proof(file)["stats"]
        rows.append(
            (
                (task[:3], PROOF + file),
                "混合" if "hybrid" in task else "关键词",
                f"{t['correct']}/80",
                f"{t['supported']}/{t['judgments']}",
                f"{t['refused']}/20",
            )
        )
    b.table(
        ["批次", "方案", "完整正确", "引用支持", "正确拒答"],
        rows,
        [15, 19, 22, 22, 22],
        center=range(5),
        size=10.5,
    )
    b.h("换个问法后再次暴露误判")
    b.text(
        "保留换问法后的完整批次。对比单并发冷组的关键词解答，"
        f"h01 引用支持为 {initial['supported']}/{initial['judgments']}，"
        f"h03 为 {after['supported']}/{after['judgments']}。"
        "下面三个问题使用相同的标注和原文复验。"
    )
    b.table(
        ["问题", "失分原因", "修改办法"],
        [
            (
                "Git 工作树的路径与分支",
                "已经给出工作树列表，又混入只读当前分支的命令。",
                "额外段落须补充独立条件。通用动作词不单独构成第二项证据。",
            ),
            (
                "昨日支付异常订单号",
                "只有查看容器日志的教程，却用它回答历史数值。",
                "区分具体事件和查询方法。缺时间和数值记录时拒答。",
            ),
            (
                "脚本中 grep 返回 1",
                "原列表前五漏掉标注帖，问答从更多候选找到了原句。",
                "中文与命令混排时，额外考虑同字段同时命中命令与状态码。",
            ),
        ],
        [24, 37, 39],
        size=10,
        pad=64,
    )
    b.note(
        "固定集和新问法集均保留了修订前的失败记录。"
        "同集复测能说明回归情况，独立合成题的结果须分开看。"
    )
    b.links(
        ("修订前", evidence(FIRST, "keyword-1-cold.jsonl")),
        ("修订后", evidence(WORDING, "keyword-1-cold.jsonl")),
        ("选句", "internal/answer/relevance.go"),
        ("普通检索", "internal/search/service.go"),
    )


def generalization(b):
    b.page(
        "新帖首次测量与同集复测",
        (
            "第三、四套各有 90 篇新帖和 100 道新题。"
            "首次测量前先记录当时的应用和题集摘要。"
            "后续针对失分修改过代码，复测只说明相同问题上的变化。"
        ),
    )
    rows = []
    for batch in (INITIAL, MIDDLE, RETEST, BLIND, FOURTH):
        report = load_results(batch)
        row = next(
            r for r in subset(report, "keyword")
            if r["phase"] == "cold" and r["concurrency"] == 1
        )
        s = row["stats"]
        rows.append(
            (
                (batch[1], evidence(batch, "keyword-1-cold.jsonl")),
                batch[2],
                f"{s['hit5']}/80",
                f"{s['correct']}/80",
                f"{s['supported']}/{s['judgments']}",
                f"{s['refused']}/20",
            )
        )
    b.table(
        ["批次", "用途", "前五命中", "完整正确", "引用支持", "正确拒答"],
        rows,
        [10, 22, 17, 17, 17, 17],
        center=range(6),
        size=10,
    )
    b.note("上表只比较单并发、冷组、关键词。点击批次可查原始回答。")
    b.h("同一批帖子，为什么前五命中却答不全")
    b.text(
        "第三套 LX05 问如何跳过两行表头。"
        "长中文句中真正相关的词被大量双字组合稀释。"
        "在正文中核对命令和操作主题后，能够选中带行号的原句。"
    )
    b.text(
        "第四套 u01 的 20 道无证据题中有两道误答，低于 95% 目标。"
        "SH19 要容器里当场打印的用户名，RS19 要服务每秒少分配多少次内存。"
        "定义与使用教程都不能代替现场记录。"
    )
    b.text(
        "另有六道可答题失分。一个例子是 IM15 只想跟踪停止事件，"
        "排除网络和卷，却多给了查看网络的指令。"
        "另一个是 RS11 只答了计时方法，漏掉序列化后的时钟限制。"
    )
    b.h("如何复查")
    b.text(
        "打开离线复核页，切到初次批次，筛选失分并选题。"
        "保持并发和冷热条件，用同题对照切换批次，"
        "核对标注、原文行号、实际段落和拒答理由。"
    )
    b.links(
        ("离线复核", DOCS + "REVIEW.html"),
        ("指标与差距", DOCS + "RESULTS.md"),
        ("第三套冻结", PROOF + "checks/acceptance-before-run.json"),
        ("第四套冻结", PROOF + "checks/holdout-before-run.json"),
        ("补充反例", "internal/answer/relevance_test.go"),
    )


def gate_summary(b, report):
    tests = subset(report)
    missed = sorted(
        {m["id"] for group in tests for m in group["missed"]}
    )
    verdict = "通过" if report["passed"] else "未通过"
    b.page(
        "第五套首测与目标的差距",
        (
            "在 a2ddf68c0412 固定后另编帖子与问题。首测前仅修复账号切换和"
            "返回页复核，检索与问答未改。新库回查原文和向量后实测 16 组，"
            f"浏览器速度与质量门槛{verdict}。权限须看另页的撤回测试。"
        ),
    )
    rows = []
    for name, field, limit in [
        ("列表可见", "list", 500),
        ("带引首段", "first", 3000),
        ("完整回答", "complete", 10000),
    ]:
        value = peak(report, field)
        rows.append(
            (
                name,
                f"≤ {limit} ms",
                f"{value:.1f} ms",
                f"{limit - value:+.1f} ms",
            )
        )
    for name, field, limit in [
        ("前五命中", "hit5", 0.90),
        ("完整正确", "correct", 0.85),
        ("引用支持", "support", 0.95),
        ("正确拒答", "refuse", 0.95),
    ]:
        groups = report["batches"] if field == "hit5" else tests
        value = min(r["metrics"][field] for r in groups)
        rows.append(
            (
                name,
                f"≥ {limit:.0%}",
                f"{value:.2%}",
                f"{(value - limit) * 100:+.2f} 个百分点",
            )
        )
    b.table(
        ["指标", "目标", "最差组", "达标余量"],
        rows,
        [22, 22, 25, 31],
        center=(1, 2, 3),
        size=10.5,
    )
    b.note(
        "速度取有样本各组的最大 P95。前五命中取 16 组最低值，"
        "其余质量指标取开启解答的 12 组最低值。"
        "正数表示达标后仍有余量，负数表示差距，零表示恰好达到。"
    )
    b.h("程序核对出了哪些问题")
    if missed:
        b.text(
            f"有 {len(missed)} 道题在至少一组失分。"
            "同一问题即使反复失分，这里只列一次。"
            + "、".join(missed)
            + "。可在离线复核页的失分筛选项中逐条查看。"
        )
    else:
        b.text(
            "在当前合成样例上，12 组均未发现漏答、额外判断或误拒。"
            "该结论限于固定题目和运行条件。"
        )
    t = report["totals"]
    b.text(
        f"共 {t['n']} 次页面提交，列表故障 {t['listErrors']} 次，"
        f"解答故障 {t['errors']} 次，超时 {t['timeouts']} 次。"
        "同一组百题重复运行，故障、拒答、空页数量及逐组样本见前表。"
        "分数由程序按标注计算，尚未由独立评审者逐条签认。"
    )
    b.links(
        ("冻结记录", PROOF + "checks/fresh-before-run.json"),
        ("前端变更", PROOF + "checks/fresh-web-before-run.json"),
        ("原始行", evidence(ACCEPT, "items.csv")),
        ("组间比较", evidence(ACCEPT, "groups.csv")),
        ("初评规则", SRC + "statistics.mjs"),
        ("逐题复核", DOCS + "REVIEW.html"),
    )


def correction(b, before, after):
    b.page(
        "第五套复测中的连续操作",
        (
            "首测 x01 使用 6f9fb434861e。按首测错例修订选段后，"
            "用新库和相同的问题运行 x02。以下是单并发冷组的结果。"
            "相同题集上的回归不能替代未见问题上的检验。"
        ),
    )
    rows = []
    for report in (before, after):
        for key in ("keyword", "hybrid", "rerank"):
            row = next(
                r for r in subset(report, key)
                if r["phase"] == "cold" and r["concurrency"] == 1
            )
            s = row["stats"]
            rows.append(
                (
                    report["label"],
                    METHOD[key],
                    f"{s['hit5']}/80",
                    f"{s['correct']}/80",
                    f"{s['supported']}/{s['judgments']}",
                    f"{s['refused']}/20",
                    f"{s['first']['p95']:.1f}",
                )
            )
    b.table(
        ["批次", "方案", "前五", "完整", "支持", "拒答", "首段 P95"],
        rows,
        [11, 15, 13, 13, 17, 13, 18],
        center=range(7),
        size=10.5,
    )
    b.note("首段单位为毫秒。表中四项质量均按每组实际作答和标注初评。")
    b.h("引用正确仍可能漏掉一半答案")
    b.text(
        "UX05 同时问八进制权限和字节大小，首测只引用了权限。"
        "SC05 问提交的文件名和标签，RT10 问怎样追加和读出全部值。"
        "三题在关键词组都只给了一项。原来依赖“先……再……”等明确结构，"
        "会漏掉省略“先”的连续操作。现在结合分句后的动作与独立证据来判断。"
    )
    b.h("方法名出现在原文中，还要看原文的主语")
    b.text(
        "RT16 问 Header.Set 的替换行为。混合检索首测选了一篇讲 "
        "Header.Add 的帖子，其中也提到替换，但未命中标注的完整原句。"
        "统计仍按原标准计失分。新版在相关性接近时优先选择先解释目标方法的段落，"
        "并限制仅因样例数字相同引入其他工具的做法。"
    )
    b.links(
        ("首测", evidence(ACCEPT, "hybrid-1-cold.jsonl")),
        ("同集复测", evidence(LATEST, "hybrid-1-cold.jsonl")),
        ("反例", "internal/answer/relevance_test.go"),
        ("分句", "internal/answer/relevance.go"),
        ("排序", "internal/answer/rank.go"),
    )


def limits(b):
    lab = "checks/"
    checks = proof(LATEST[0] + "/" + LATEST[1] + "-failures/checks.json")
    timeout, off = checks
    assert timeout["timings"]["fallback"] == "model_timeout"
    assert off["code"] == "disabled"
    assert all(item["afterReturn"]["repeated"] == 0 for item in checks)
    assert all(item["afterReturn"]["prompt"] for item in checks)
    pager = off["pagination"]
    b.page(
        "故障演练与验收边界",
        (
            "下表使用独立故障请求和权限测试。故障注入不混入正常百题的失败率。"
            "第五套的超时和关闭两例都保留了提示，从帖子返回后均未重复提问。"
            "撤回时机由可控探针复现。"
        ),
    )
    b.table(
        ["场景", "操作", "观察结果"],
        [
            (
                "模型超时",
                f"把模型时限压至 {timeout['timeout']} ms，保持真实本机服务。",
                "只调用一次，改用已核验原文，仍显示 "
                f"{timeout['visiblePosts']} 篇帖子。",
            ),
            (
                "服务关闭",
                "关闭解答后再搜相同问题。",
                "页面给出停用提示，保留 "
                f"{off['visiblePosts']} 篇帖子，模型调用 0 次。",
            ),
            (
                "翻页",
                "用跨领域关键词加载第二页。",
                f"由 {pager['first']} 篇增到 {pager['second']} "
                "篇，无重复。新增问答请求 0 次。",
            ),
            (
                "过期副本",
                "保持 ES 和 Redis 同时滞后，在四个时点撤回。",
                "主库复核阻止后续泄露。撤回后检索和追问均显示证据不足。",
            ),
            (
                "提示注入",
                "发一篇含越权指令的技术帖。",
                "允许安全展示原文，不把指令当成可信结论。",
            ),
            (
                "对象越权",
                "访问私密、未发布图片、旧修订。",
                "旧修订冲突，不可见的对象返回未找到。公开读取不再返回签名。",
            ),
        ],
        [18, 36, 46],
        size=10.5,
        pad=68,
    )
    b.h("哪些情况仍未验证")
    b.text(
        "本轮未对外发邮件、调用付费或外部模型，也没有生产迁移或上线。"
        "恢复外部验证需要先获得授权并提供凭据。"
        "按部署手册注入变量，去掉两个本机开关，在隔离实例中执行以下命令。"
    )
    b.code(
        "./scripts/community.ps1 stop -Project xnsfinal4 -Offline\n"
        "./scripts/community.ps1 start -Project xnsfinal4 -Offline"
    )
    b.note(
        "已发送的字节、"
        "撤回前模型已收到的请求和旧实例发出的有效下载凭据无法追回。"
        "测试只证明覆盖时点内没有新增越权输出。"
    )
    b.links(
        ("故障", evidence(LATEST, "failures/checks.json")),
        ("浏览器", PROOF + lab + "release-browser.log"),
        ("撤回", PROOF + lab + "release-withdrawal.log"),
        ("部署与恢复", DOCS + "DEPLOY.md"),
    )


def deployment():
    b = Book(3, "部署与实测", "从空库启动、迁移回退到浏览器分组验收")
    reports = {batch: load_results(batch) for batch in PAIRS}
    environment(b)
    startup(b)
    settings(b)
    upgrades(b)
    measurements(b)
    for batch, report in reports.items():
        performance(b, batch, report)
    first_pass = load_results(ACCEPT)
    performance(b, ACCEPT, first_pass)
    timings(b, reports)
    degradation(b, reports)
    quality(b, reports)
    comparison(b, reports)
    lessons(b, reports)
    generalization(b)
    gate_summary(b, first_pass)
    correction(b, first_pass, reports[LATEST])
    limits(b)
    b.save()


if __name__ == "__main__":
    deployment()
