"""保留部署与回退步骤的辅助排版函数，第三册正文以现有 Markdown 为准。"""

from layout import BOOKS, DOCS, OUT, PROOF, SRC, proof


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
                "生成评测",
                "授权 HTTPS API，gpt-6.1-terra，最多 6 个并发任务",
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
            "Docker。默认仅用已核验原文。以下步骤启用演示验证码，生成评测另由授权 API 执行。"
        ),
    )
    b.text("生成实验使用独立环境。密钥在终端无回显输入，脚本只启动标题检索服务。")
    b.h("启动本地镜像并发布示例")
    b.code(
        "$app = @{Project='xnsfinal4'; Offline=$true; LocalCodes=$true}\n"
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
    b.code("./scripts/community.ps1 down @app")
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
                "extract、model、chat、off",
                "原文摘录、模型选句、多轮生成或关闭解答。关闭仍返回帖子。",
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
                "授权站点下的 /v1/chat/completions 与 gpt-6.1-terra",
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


def deployment():
    # 旧的测量表已退役。现有部署说明不应被缺少原始证据的旧模板覆盖。
    from verify import check_file

    check_file(OUT / BOOKS[2])


if __name__ == "__main__":
    deployment()
