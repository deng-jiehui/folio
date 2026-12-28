# 小年书技术社区

[220 万篇实验库与博客扩容](BLOG.md) · [检索与选段优化](BLOG_DEVELOPMENT.md) · [生成并发与延迟](BLOG_CAPACITY.md) · [复验步骤](BLOG_RUN.md)

开发者可以写 Markdown 技术帖、用关键词或问题检索、核对答案引用，并在原帖继续讨论。5173 演示站使用本地样例。5186 搜索实验站使用从公开归档导入的技术问答，二者的数据卷相互独立。

在 220 万篇的新库上，同一组 126 道技术题的搜索首查 P95 从 577 ms 降到 342 ms，点点严格答对 114 → 120 题。完整回答的尾延迟仍有波动。[同题结果](BLOG_CASES.md) · [搜索并发](BLOG_SEARCH.md) · [简答试验](BLOG_FOCUS.md) · [引文回放](BLOG_CITATIONS.md)

[此前 5 GiB 库的 API 对照](RAG.md) · [逐题进退](RAG_CASES.md) · [核验和复跑](RAG_RUN.md)

[中文首屏检索](RELEVANCE.md) · [索引构建](RELEVANCE_RUN.md) · [检索质量](SEARCH_QUALITY.md) · [瓶颈定位](SEARCH_PERFORMANCE.md)

[六册手册目录](#系列手册) · [第六册 · 大规模搜索实测](manuals/06-大规模搜索实测.md) · [在 2,086,416 篇真实技术帖中搜索](http://127.0.0.1:5186/search?q=git%20merge) · [5 GiB 实测与复现](SCALE.md) · [离线搜索报告](SCALE-REPORT.html) · [采集和压测工程](../../scripts/scale/)

以下发帖、编辑和治理演示请在 5173 进行。5186 用于搜索、原帖核对和追问，避免修改数据影响基准。

在首页提交 `go语言有什么特点`，点 **继续追问**，可让它给出并发示例，再改成带超时的版本。支持连续提问和只重试最后一问。引用编号指向相应帖子的发布版本和行号。刷新或更换搜索词会新建对话。

[本机演示](http://127.0.0.1:5173/) · [API 多轮问答](CHAT.md) · [测试与数据](RESULTS.md) · [启动与迁移](DEPLOY.md) · [实验步骤](EVALUATION.md) · [项目基线](BASELINE.md) · [当前进度](STATUS.md)

![小年书首页的搜索区、标签和卡片](evidence/showcase14/home.png)

## 三分钟核对搜索和引用

下方早期示例图保留于原文选句版本。新版答疑卡的实际效果见[多轮界面与测试](CHAT.md)。

1. 打开首页，切换最新、热门及标签。桌面按 `/` 聚焦搜索框。输入一部分词时仅显示[标题联想](evidence/keyboard/suggest.png)，按 `↓` 可选择，按 `Esc` 可退出。按回车提交问题。
2. 点首页的「find 和 fd 的区别」，或输入「为什么 find 找到了 node_modules 里的日志，fd 却没找到？」。先看到独立的帖子列表和查找提示，回答会按段显示。
3. 第一处引用指向仓库的 `.gitignore`，本例里 `node_modules/` 受到忽略规则约束。点 **[1]** 打开帖子，核对高亮的原文。返回后展开来源，再点 **[2]** 看三条命令的对照。原样例的两段都在对应帖子第 3 行。
4. 结果中选 Linux，追问「具体验证步骤是什么？」。再把范围切到数据库，应提示「社区暂未找到可靠答案」，不沿用先前的引用。也可单独测试换词、停止、重试、展开和收起。
5. [对照命令](evidence/find-contrast.txt)可以独立运行。改变正文、标签或权限后，重新打开来源验证是否仍能访问。

| 筛选或点击 | 本机记录 |
| --- | --- |
| 搜索并定位 | [桌面解答](evidence/showcase14/answer.png) · [手机解答](evidence/showcase14/mobile-answer.png) · [原文定位](evidence/showcase14/citation.png) |
| 复查范围 | [追问](evidence/showcase14/follow.png) · [证据不足](evidence/showcase14/insufficient-detail.png) · [浏览器检查](evidence/showcase14/showcase.json) |
| 编辑与治理 | [写帖](evidence/showcase14/editor.png) · [移动预览](evidence/showcase14/mobile-preview.png) · [冲突保护](evidence/showcase14/11-conflict-detail.png) · [审核记录](evidence/showcase14/13-moderation-detail.png) |
| 窄屏与触摸 | [320 像素宽注册](evidence/touch/320-account.png) · [手机原文](evidence/touch/390-source.png) · [平板追问](evidence/touch/768-follow.png) · [触摸检查](evidence/touch/touch.json) |

## 用自己的帖子验证

在本机点击「登录」进入注册，使用独立的测试邮箱地址并按页面提示输入验证码。本机模式只在回环接口返回测试码。演示中不要放真实凭据或个人资料。

- 点击「发帖」选择教程、排错或提问模板。补上环境、操作、预期与实际现象，插入代码块或图片，添加标签并预览。草稿可在草稿箱继续编辑。
- 选择公开发布，等待异步索引可见。用正文中的独有术语提问，点编号核实原段。普通技术问题可结合通用知识作答。所引原文经过权限与版本核对，引用按本轮顺序编号。需要现场数据时仍可能提示证据不足。
- 发布后再编辑，保存草稿不会改变读者能看到的版本。两个窗口同时改稿时会提示冲突，可以另存新稿。转私密、删除或下架后，未获授权的读者不能再打开原文。已发送的字节无法追回。
- 登录后可以点赞、收藏、关注、评论、回复和举报。在测试环境要验证下架与恢复，使用[隔离浏览器用例](../../web/e2e/privacy.spec.ts)。普通注册不会获得管理权限，审核会记录原因。
- 已登录用户可打开个人主页、草稿和收藏。首版未包含私信、视频、商城和个性化推荐。

## 启动与交付

已在此电脑启动过演示时，从原工作区根目录执行以下只读检查。若还未启动、已停机或换电脑，请按[部署手册](DEPLOY.md)准备依赖与独立项目。只有空库可以自动建表，已有库需先停写、验证备份并执行增量迁移。

```powershell
./scripts/community.ps1 status -Project xnsfinal -Offline
./scripts/tech-community/models.ps1 status
Invoke-RestMethod -NoProxy http://127.0.0.1:18080/readyz
```

评测使用统一的外部生成 API。服务端读取临时凭据，列表和引用核验始终在本机进行。未启用生成时仍可单独检索。

## 系列手册

六册均为 Markdown 文件。前四册记录早期原文选句流程，第五册介绍多轮问答，第六册记录 5 GiB 语料的采集、入库和搜索压测。解压后请保留目录结构，便于打开截图、代码和原始记录。

[逐题对照](RAG_CASES.md)按技术领域列出问题、资料覆盖与判读理由，点击报告中的原始记录可核对正文。

| 文件 | 可核查内容 |
| --- | --- |
| [01 产品与验收](manuals/01-产品与验收.md) | 用户流程、真实截图、验收状态与证据 |
| [02 架构与搜索问答](manuals/02-架构与搜索问答.md) | 发布、索引、SSE、引用、权限和失败处理 |
| [03 部署与实测](manuals/03-部署与实测.md) | 主机环境、命令、迁移回退、分组实测、失败样例 |
| [04 后端面试复盘](manuals/04-后端面试复盘.md) | 沿一次请求梳理并发和一致性，附五个核查问题 |
| [05 多轮问答实测](manuals/05-多轮问答实测.md) | 新版原题实测、两次追问、代码运行和八轮上下文 |
| [06 大规模搜索实测](manuals/06-大规模搜索实测.md) | 采集和入库、数据完整性、并发压测、中文检索、联想修复和复测命令 |

## 继续开发

| 要调整的部分 | 入口 |
| --- | --- |
| 导航与视觉 | [路由](../../web/src/main.ts) · [页面](../../web/src/views/) · [低饱和配色与玻璃卡片](../../web/src/styles/) |
| 登录、发帖、权限与讨论 | [用户](../../internal/user/) · [编辑发布](../../internal/post/edit.go) · [正文](../../internal/post/content.go) · [治理](../../internal/post/community.go) |
| 异步索引与关键词 | [worker](../../cmd/worker/) · [消费者](../../internal/search/indexer.go) · [检索](../../internal/search/service.go) · [候选共享](../../internal/search/pair.go) |
| 解答与引用 | [切段](../../internal/passage/) · [候选](../../internal/search/candidates.go) · [选段](../../internal/answer/rank.go) · [核验与发送](../../internal/answer/engine.go) · [浏览器读取](../../web/src/answer.ts) |
| 多轮解答 | [知识与原文](../../internal/answer/chat.go) · [上下文](../../internal/answer/conversation.go) · [流式生成](../../internal/answer/generate.go) · [答疑卡](../../web/src/components/AnswerCard.vue) · [新版指纹](evidence/chat-version.json) |
| 复验和再生成 | [评测数据](../../bench/community/) · [脚本](../../scripts/tech-community/) · [手册源文件](manuals/) · [旧版指纹](evidence/version.json) |

## 按问题定位测试

[新版集成检查](evidence/chat/integration.log)按包列出结果。[旧版用例清单](evidence/checks/go-integration.json)区分顶层测试和子测试。以下用例名可直接在文件内搜索，运行方式见[复验手册](EVALUATION.md)。

| 要核实的问题 | 对应检查 |
| --- | --- |
| 发布后继续写，读者能否看到未发布的修改 | [TestPublishEditAtomic](../../internal/post/edit_integration_test.go) 检查发布事务，[TestDraftConcurrentUpdatesConflict](../../internal/post/integration_test.go) 覆盖冲突，[两个浏览器窗口](../../web/e2e/privacy.spec.ts)核实输入保留与另存 |
| 私密图片与旧链接能否绕过正文授权 | [TestPublishedImageReferences](../../internal/post/content_integration_test.go) 核对实际引用，[TestWaiterInvalidatedBeforeDetailSigning](../../internal/post/community_integration_test.go) 覆盖并发读取撤回，另有[真实浏览器记录](evidence/checks/release-browser.log) |
| 搜索缓存同时滞后，回答发到一半才撤回 | [TestWithdrawWithBothStoresDelayed](../../internal/answer/withdrawal_integration_test.go) 分四个时点检查模型输入、后续事件、再次搜索与追问。[逐次运行](evidence/checks/release-withdrawal.log) |
| 翻页或换词是否会重复提交 | [前端回归测试](../../web/e2e/community.spec.ts) |
| 两次请求能否共享，断开是否取消工作 | [TestPairedRequestsReuseOnlyTheSameKeywordPage 和 TestCancelLastSearchWaiterStopsElasticsearch](../../internal/search/upgrade_test.go) 检查共享条件和最后一位等待者取消。[TestTimeoutDisconnectAndUnrelatedFollowUp](../../internal/answer/handler_test.go) 检查解答中断 |
| 哪些内容会交给模型或写入日志 | [TestModelReceivesOnlyValidRedactedEvidence](../../internal/answer/engine_test.go)、[向量输入](../../internal/semantic/client_test.go)、[日志字段](../../internal/safelog/logger_test.go)与[合成样例抽查](evidence/checks/audit-demo-release.json)分开验证 |
| 旧事件晚到、积压或投递失败怎么办 | [TestStaleIndexCannotRestoreWithdrawnBody](../../internal/search/upgrade_test.go) 核查旧任务，[积压恢复](evidence/upgrade-verified/recovered.json)与[重试、死信重放](evidence/checks/release-replay.log)分别保留结果 |
