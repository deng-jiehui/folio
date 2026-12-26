"""从代码与真实请求整理发布、检索、问答和治理边界。"""

from layout import PROOF, SRC, Book, proof


def architecture():
    b = Book(2, "架构与搜索问答", "从发布事务到可核实的原文引用")
    demo = proof("showcase14/demo.json")
    events = demo["result"]["events"]
    cite = next(e["sources"][0] for e in events if e["event"] == "sources")
    assert cite["quote"] == events[2]["text"] and cite["anchor"] == "L3"
    b.page(
        intro=(
            "发布成功只说明 MySQL 已提交。搜索由 worker 异步更新，引用还要核对"
            "当前权限与 MinIO 原文。以下时序从作者保存一份新稿开始。"
        )
    )
    b.picture(
        "publish",
        "从发布到检索。实线表示请求或数据传递，虚线表示响应",
        6.57,
        "figures",
    )
    b.h("为何读写对象时不持有稿件行锁")
    b.text(
        "API 预读编辑版本，登记待清理对象并复制临时正文，"
        "然后在行锁内再比对版本。"
        "保存成功时挂接新对象并撤销清理。旧窗口会收到冲突提示，"
        "迟到的上传不会覆盖发布版。"
    )
    b.links(
        ("保存与发布", "internal/post/service.go"),
        ("修改稿", "internal/post/edit.go"),
        ("索引消费", "internal/search/indexer.go"),
        ("时序图源", "web/bench/diagrams.mjs"),
    )
    b.page(
        "版本与数据结构",
        (
            "新稿只存在 post_drafts。首次发布后，posts 维护读者所见的版本。"
            "作者此后再存草稿，公开正文与公开引用保持原样。"
        ),
    )
    b.table(
        ["字段", "何时变化", "解决的问题"],
        [
            ("draft_version", "新稿保存时递增", "识别新稿的过期编辑请求"),
            (
                "edit_version",
                "已发布帖保存或撤销工作稿时推进",
                "阻止旧窗口误发另一份修改",
            ),
            (
                "revision",
                "发布、改版、权限或可见性变化",
                "决定搜索及引用能否继续使用",
            ),
            (
                "hidden_at",
                "下架写入时间，恢复时清空",
                "与作者私密和回收站独立",
            ),
        ],
        [23, 37, 40],
    )
    b.h("新增表与访问路径")
    b.table(
        ["表名", "约束或索引", "读取和写入规则"],
        [
            (
                "post_comments",
                "idx_comment_thread\nidx_comment_page",
                "按帖和编号分页。回复只能挂在同帖的可见根评论下。",
            ),
            (
                "post_reports",
                "uk_report",
                "同一人重复举报同一对象时，更新原因。",
            ),
            (
                "community_moderators",
                "user_id 主键",
                "受信任运维维护，注册及个人资料接口不能自授权限。",
            ),
            (
                "moderation_actions",
                "idx_action",
                "保存对象、管理员、动作和原因。按对象取最后一条动作。",
            ),
        ],
        [30, 26, 44],
        size=10.5,
    )
    b.h("从旧索引切到新索引")
    b.text(
        "worker 按每页 100 条回填公开帖。"
        "folio_posts_v3 增加 revision、visible、"
        "blocks 和可选的 512 维余弦向量 "
        "embedding。blocks 在原始文档中保存锚点、"
        "章节、类型和 Markdown，关闭二次索引。"
    )
    b.text(
        "回填后先刷新，再原子切换 folio_posts_read，"
        "别名只查 visible 为真的文档。"
        "保留旧物理索引。启动时若缺升级字段，"
        "API 与 worker 会在提供服务前拒绝启动。"
    )
    b.links(
        ("建库脚本", "deploy/mysql/init.sql"),
        ("增量迁移", "deploy/mysql/migrate-community.sql"),
        ("启动检查", "internal/infra/schema.go"),
        ("索引切换", "internal/search/index.go"),
    )
    b.page(
        "一次搜索如何成为引用",
        (
            "读者按回车后，浏览器同时发送普通检索与问答请求。列表不等待模型。"
            "图中展示启用向量和本机模型时的一种返回顺序，"
            "两条请求可以先后完成。"
        ),
    )
    b.picture(
        "answer",
        "从提交到核对原文。模型只做证据选择，编号和链接由服务端生成",
        6.57,
        "figures",
    )
    b.h("复用候选时仍要重新检查访问权限")
    b.text(
        "同一进程内，请求编号、原问题和标签完全相同才共享关键词首屏。"
        "最多保留 128 个任务，任务上限 3 秒，结束后保留 1.5 秒。"
        "两边分别向主库核验，最后一个等待者取消时也取消任务。完整答案不缓存。"
    )
    b.links(
        ("请求合并", "internal/search/pair.go"),
        ("候选检索", "internal/search/candidates.go"),
        ("核验与发送", "internal/answer/engine.go"),
    )
    b.page(
        "保存与发布接口",
        (
            "以下路径统一加 /api/v1。写入请求携带当前账号的 Bearer 凭证，"
            "服务端从登录态确定身份。"
            "示例中的稿件标识与版本要替换为实际返回值。"
        ),
    )
    b.table(
        ["方法和资源", "提交字段或返回内容"],
        [
            ("POST /posts", "创建空稿，返回 id 和 edit_version。"),
            (
                "POST /posts/:id/uploads",
                "给出 kind 和 content_type，取得短期上传地址与 object_key。",
            ),
            (
                "PUT /posts/:id/images",
                "完成图片直传后，用 object_key 确认图片。",
            ),
            (
                "PATCH /posts/:id",
                "保存标题、正文对象名、摘要、"
                "标签和编辑版本。切换可见性需单独提交。",
            ),
            (
                "POST /posts/:id/publish",
                "首次发布，传 visibility 与最新 edit_version。",
            ),
            (
                "POST /posts/:id/edit/publish",
                "对已发布帖应用修改，传最新 edit_version。",
            ),
        ],
        [42, 58],
    )
    b.h("一次新稿请求的字段示例")
    b.code(
        "POST /posts/:id/uploads\n"
        '{"kind":"content","content_type":"text/markdown"}\n\n'
        "PATCH /posts/:id\n"
        '{"title":"确认项目根目录","tags":["Git"],\n'
        ' "object_key":"<上传返回的对象名>","edit_version":1}\n\n'
        "POST /posts/:id/publish\n"
        '{"visibility":"public","edit_version":2}'
    )
    b.text(
        "申请上传之后，客户端先用 PUT 向返回的临时地址写入 Markdown 字节。"
        "版本不一致时保留输入，重新读取 /posts/:id/edit 或另存新稿。"
    )
    b.h("上传与读取分开授权")
    b.text(
        "签名仅用于上传临时文件。正式正文通过 /posts/:id/content 读取，"
        "传 revision 读发布版，传 edit_version "
        "读作者工作稿，两个参数只能选一个。"
        "读后再次查库，版本冲突就停发。"
    )
    b.links(
        ("路由", "internal/post/handler.go"),
        ("按版本读取", "internal/post/content.go"),
        ("存储限制", "internal/post/storage.go"),
        ("实发客户端", SRC + "client.mjs"),
    )
    b.page(
        "讨论与审核",
        "讨论仅对当前公开帖开放。发言、举报和治理需要登录。"
        "作者可以处理自己的稿件，管理员还须通过独立的名单校验。",
    )
    b.table(
        ["请求", "提交内容或查询条件", "返回或约束"],
        [
            (
                "GET /posts/:id/comments",
                "cursor 从上次分页结果取得",
                "每页最多 50 条，返回 items 与 next_cursor",
            ),
            (
                "POST /posts/:id/comments",
                "body，回复时加 parent_id",
                "201 返回编号，不允许跨帖回复",
            ),
            (
                "POST /posts/:id/reports",
                "comment_id 与 reason",
                "201 确认收到举报",
            ),
            (
                "GET /admin/reports",
                "scope=hidden 查已下架项",
                "仅管理员可访问",
            ),
            (
                "POST /posts/:id/moderation",
                "action、comment_id 和 reason",
                "仅管理员可下架或恢复",
            ),
        ],
        [38, 30, 32],
    )
    b.h("以帖子下架为例")
    b.text(
        "当举报目标为帖子时 comment_id 为 0。"
        "管理员在审核列表中查看被举报内容，"
        "核对后发起如下请求。对评论执行相同操作时改用真实评论编号。"
    )
    b.code(
        'POST /api/v1/posts/:id/moderation\n'
        '{"comment_id":0,"action":"hide","reason":"正文待核准"}'
    )
    b.text(
        "恢复时 action 改为 restore，并写明复核依据。管理员资格在服务端核查。"
        "帖子状态和审核记录一起提交，评论单独隐藏。"
    )
    b.h("图片与已发正文的权限边界")
    b.text(
        "只有作者可以预览未公开的新图。"
        "访客读取时先核对发布版封面或正文图片引用，"
        "再读私有桶并复核版本和可见性。"
        "浏览器获取受限字节，不再跳转到存储直链。"
    )
    b.text(
        "切换前已签发的下载凭据依然受原有效期约束。更新旧实例时先停发旧地址，"
        "核对已发凭据的最长期限，在过渡期隔离旧存储入口。"
    )
    b.links(
        ("讨论接口", "internal/post/community_handler.go"),
        ("审核事务", "internal/post/community.go"),
        ("正文授权测试", "internal/post/content_integration_test.go"),
        ("图片测试", "internal/post/edit_integration_test.go"),
    )
    b.page(
        "列表与事件流协议",
        (
            "输入时只联想标题。提交问题时，列表请求头和问答请求体使用"
            "同一新编号。"
        ),
    )
    b.code(
        "GET /api/v1/search/suggest?prefix=fd\n"
        "GET /api/v1/search?q=fd&tag=Linux\n"
        "X-Search-Request: req-42\n\n"
        "POST /api/v1/search/answer\n"
        "Content-Type: application/json\n"
        "Accept: text/event-stream\n"
        '{"request_id":"req-42","question":"fd","tag":"Linux"}'
    )
    b.text(
        "用 next_cursor 作为 cursor，带原 q 与 "
        "tag 翻页。翻页和仅浏览标签都不触发问答。"
        "追问一次时换新编号，重发原问题和标签，"
        "在 follow_up 写补充问题，重新查证。"
    )
    b.h("事件如何到达卡片")
    b.table(
        ["事件名", "内容", "浏览器行为"],
        [
            ("status", "text 和可选降级码", "展示查找状态，不计入首段"),
            (
                "sources",
                "编号、帖子、版本、锚点、原句及链接",
                "保存可展开的来源",
            ),
            ("paragraph", "text、citations、mode", "让读者看到完整短句与引用"),
            ("done", "ok 或 insufficient，含 timings", "结束或解释证据不足"),
            (
                "error",
                "withdrawn、timeout、disabled 或 unavailable",
                "停流并提示，清掉失效来源",
            ),
        ],
        [18, 41, 41],
    )
    b.h("真实请求的状态事件与首条引用地址")
    b.code(
        "event: status\n"
        f'data: {{"request_id":"{events[0]["request_id"]}",'
        '"text":"正在查找相关帖子"}\n\n' + cite["url"],
        size=10,
    )
    b.text(
        "浏览器用 fetch 读取 UTF-8 分片，以空行分隔事件。换词、停止或离开时"
        "取消旧请求，并丢弃编号不匹配的事件。"
        "引用请求带 revision，旧版本返回 409。"
    )
    b.links(
        ("完整事件", PROOF + "showcase14/demo.json"),
        ("问答入口", "internal/answer/handler.go"),
        ("流式解码", "web/src/stream.ts"),
        ("段落回查", "internal/post/community_handler.go"),
    )
    b.page(
        "如何选择和验证证据",
        (
            "列表以关键词排序。问答可额外启用语义候选和本地重排。"
            "三个方案使用相同原文、相同权限条件和相同引用检查。"
        ),
    )
    b.table(
        ["步骤", "规则", "为什么需要这一步"],
        [
            (
                "关键词",
                "标题、摘要、正文权重依次为 3、2、1。标签精确过滤。",
                "中文混排时，同字段命中命令及参数会额外加分。",
            ),
            (
                "语义候选",
                "本机 BGE 编码，余弦近邻取 15 条，候选参数为 60。",
                "补充同义说法。向量查询限时 420 毫秒。",
            ),
            (
                "融合",
                "每路按名次 r 累加 1/(60+r)，从 1 起算，按帖去重。",
                "保留核验后的关键词前三，避免缺少向量的旧文被挤出前十。",
            ),
            (
                "本地重排",
                "最多 10 篇，每篇最多 12 块。核对技术词、短语与标题。",
                "60 毫秒超时就选关键词顺序。两路段落一次批读。",
            ),
        ],
        [18, 40, 42],
    )
    b.h("从命中帖选出能独立核对的段落")
    b.text(
        "按 Markdown 标题层级、空行和围栏切分。围栏中的空行、井号不切开代码。"
        "L3 指源文件第三行，必须和帖子编号、revision 合用。"
        "单段超过 220 字只保留能完整截取的短句，否则跳过。"
    )
    b.text(
        "每帖至多一段，最多三帖。问题中明确的环境标签可辅助限定工具，命令仍须有原文依据。"
        "优先匹配版本、参数与独立任务，至多补检一次。默认值冲突时先问版本。"
        "没有实测记录时，通用教程不能充当现场读数。"
    )
    b.h("模型只返回候选编号")
    b.code('{"citations":[1,2]}')
    b.text(
        "先比对私有桶原文，再紧邻模型调用批查全部来源。只发送脱敏问题、"
        "候选编号、标题与短句。多余字段、"
        "尾随数据、重复或越界编号触发原文降级，"
        "空数组则拒答。服务端按证据顺序重新编号，风险提示和编号计入 300 字。"
    )
    b.links(
        ("分段", "internal/passage/split.go"),
        ("互补条件", "internal/answer/relevance.go"),
        ("重排", "internal/answer/rerank.go"),
        ("选句约束", "internal/answer/model.go"),
        ("提示词", "internal/answer/prompt.txt"),
    )
    b.page(
        "权限变化和故障处理",
        (
            "只允许已发布、公开、未删除且未下架的当前版本进入解答。"
            "命中旧 ES 或 Redis 时，主库仍然决定能否展示。"
            "主库或原文不可核对就停止。"
        ),
    )
    b.table(
        ["触发条件", "服务端行为", "读者看到的结果"],
        [
            (
                "消息乱序或重复",
                "按当前状态重建，使用 external_gte "
                "写入。不可见时写无正文的撤回标记。",
                "旧任务不能用低版本覆盖新版本。",
            ),
            (
                "读取缓存",
                "公开详情命中与并发等待者都复核主库版本和正文对象名。",
                "缓存不再具备单独授权能力。",
            ),
            (
                "模型调用中撤回",
                "回包后再次核验。每次发来源、段落以及结束前检查全部相关帖。",
                "停止输出并清掉失效引用，提示重新检索。",
            ),
            (
                "模型超时或超预算",
                "不重试生成。权限仍有效时改为已核验原文。",
                "提示降级，列表仍可用。",
            ),
            (
                "用户限流或服务繁忙",
                "登录按账号、游客按地址限流。进程并发槽满时返回 429。",
                "等待后可重试，帖子请求独立。",
            ),
            (
                "指令注入或危险标记",
                "过滤可疑片段，不运行代码。"
                "关闭原始 HTML，渲染后按白名单净化。",
                "只展示转义后的安全内容和受限链接。",
            ),
        ],
        [22, 47, 31],
    )
    b.h("撤回测试的可证明范围")
    b.text(
        "实际暂停索引消费并保留过期详情缓存。分别在检索后、模型探针调用中、"
        "来源已发和首段已发四个时点撤回。四次后续新增泄露均为 0，"
        "再次检索与追问都返回证据不足。"
        "首段已发一例中，撤回前已有一段到达读者。"
    )
    b.text(
        "数据库复核与网络发送之间仍有时间窗口。无法追回已发字节，也无法撤销"
        "模型在授权有效时已收到的证据。"
        "四次测试只覆盖实测时点，不能证明所有并发时序。"
    )
    b.links(
        ("撤回实测", PROOF + "checks/release-withdrawal.log"),
        ("消息重放", PROOF + "checks/release-replay.log"),
        ("缓存", "internal/post/cache.go"),
        ("页面净化", "web/src/markdown.ts"),
        ("脱敏", "internal/passage/safety.go"),
    )
    b.save()


if __name__ == "__main__":
    architecture()
