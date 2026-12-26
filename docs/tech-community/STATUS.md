# 小年书升级进度

2026-12-26　本机隔离验证。每次接手先读本页，再核对实际文件与最新结果。[开工差异](BASELINE.md) · [分阶段记录和失败样例](HISTORY.md) · [演示](README.md) · [部署与恢复](DEPLOY.md) · [复验命令](EVALUATION.md)

演示站、实验站及共享模型在测试结束后已关闭，保留了两个项目的命名卷。下文所有回环地址和端口记录均用于本机复验。新环境请按[部署步骤](DEPLOY.md#新电脑或干净目录)启动，实验语料需[另行导入](SCALE.md#本机复现)。

## 公开技术问答与搜索实测

[第六册 · 大规模搜索实测](manuals/06-大规模搜索实测.md) · [5186 实验站](http://127.0.0.1:5186/search?q=git%20merge) · [方法与复现](SCALE.md) · [交互报告](SCALE-REPORT.html) · [原始记录](evidence/scale/) · [应用及采集程序清单](evidence/scale-version.json)

- 将 8 个技术问答社区中的 2,086,416 个问题和 2,406,494 个回答导入独立的 `xnsscale01`。净正文 5,368,709,825 字节，未计标题、署名、索引和中间文件。原演示数据保持不变。
- 通过小年书接口持续搜索，常用词在 20 并发下 P95 为 106.2 毫秒，60 并发下为 300.8 毫秒。跨 400 个批次原题抽查全部进入前 20。数据以英文为主，中文自然问句命中和相关性仍有限。
- 修复长标题在联想过程中因截短而被误过滤的问题。8 个前缀实际返回的完整候选从 17 个增至 40 个，保留版本和可见性检查。搜索表现不代表模型生成时间或全库向量检索性能。

## 多轮解答升级

[本机体验](http://127.0.0.1:5173/) · [实测与复现](CHAT.md) · [第五册 · 多轮问答实测](manuals/05-多轮问答实测.md) · [新版应用指纹](evidence/chat-version.json) `0f513e4c055a`，154 项。原版四册及下方统计对应原文选句流程。

- [生成和流式显示](../../internal/answer/generate.go)允许结合通用知识。概念问题先解释，相关原文按需引用，筛掉了独立的链接行。`scripts/community.ps1` 在 `-LocalModels` 下默认启用对话模式。测试时的[运行检查](evidence/chat/ports.json)为 Qwen3-4B-Instruct-2507、BGE、网页、API、依赖共 10 个本机监听。
- 在[网页实测](evidence/chat/conversation.json)提交 `go语言有什么特点`，再追问并发例子与超时改写。桌面首问首段 909 毫秒、完成 4138 毫秒，窄屏 816、4046 毫秒。两组样本每轮一次实际模型请求，均可跳转第 3 行并返回。四份[原样程序](evidence/chat/example-runs.json)与[调整耗时的对照](evidence/chat/timeout-check.json)均运行通过。
- [前端](../../web/src/answer.ts)支持连续追问、停止、重试末轮。修复了追问前文约定的端口被当成现场观测的问题，[独立八轮](evidence/chat/memory.json)最终正确保留名称、最新端口和刷新时间。模型读取最多六轮压缩上下文，页面刷新会失去对话。版本、并发和性能表述仍需复核，不能以旧评测推断本次生成质量。
- [独立浏览器检查](evidence/chat/browser.log)带模型 13 项、关闭模型 2 项均通过。隔离库验证了举报、撤回、恢复，临时管理员剩余 0 人。[撤回与预算](evidence/chat/withdrawal.log)将 ES 和 Redis 同时滞后时的撤回测试扩到六个时点，未检测到撤回后新增泄露。[集成与竞争检测](evidence/chat/integration.log)使用独立库。未连接生产环境。

## 历史版本 · 原文选句

- 原始 267 项与 Folio 65514f7 一致，开工时本地 main 尚无提交和远端。[应用清单](evidence/version.json)为 e7f102713534，148 项。Go 后端在 internal/post、search、answer、passage、semantic，Vue 页面在 web/src，启动器为 scripts/community.ps1。
- xnsfinal 在 [本机](http://127.0.0.1:5173/)提供 11 篇演示帖，API 18080，模型 18450、18451。已核对[双帖和引用](evidence/showcase14/showcase.json)、[触摸](evidence/touch/touch.json)、[键盘](evidence/keyboard/keyboard.json)。只签上传，阅读重查版本权限，解答只用核验过的原句，完整答案缓存关闭。
- 核心路径和逐项测试见[开发入口](README.md#继续开发)。前端采用低饱和雾蓝玻璃卡片，强调搜索、发帖、解答和引用。草稿冲突保留输入。权限和修订变化时停止后续输出。
- [原版升级演练](evidence/upgrade-verified/rehearsal.jsonl)已核对还原、重复迁移、历史回填、积压、回退及再切入。未修改生产库。

## 原文选句版的复验结果

- 干净副本 validation-14 的[集成及竞争检测](evidence/checks/release-integration.log)、[撤回](evidence/checks/release-withdrawal.log)、[重放](evidence/checks/release-replay.log)、[13 条 Chrome 流程](evidence/checks/release-browser.log)和[无模型浏览器验证](evidence/checks/extract-browser.log)通过。ES 与 Redis 同时滞后时，在四个时点撤回，新增越权 0 次。授权时已经交付的字节不能追回。
- validation-15 新库[集成清单](evidence/checks/go-integration.json)含 17 个测试包，149 项、99 个子用例，0 失败、0 跳过。另有 7 个包无测试文件。再次通过 13 项权限与版本检查、6 项重试与重放。[工具测试](evidence/checks/archive-tools.log)含 31 条脚本、4 条前端和 8 条 Python 测试，使用本地 BGE 实模。两套测试项目均已停机，保留隔离卷。
- [五套同题回归](RESULTS.md)共 8000 次浏览器提交，80/80 组达标。列表、带引首段和完成的最慢组 P95 为 247.5、483.8、488.1 ms。请求故障 0。b03 的 C20 重排超时 1 次，回退后正确拒答。[独立新题首测](evidence/fresh/x01-report.json)最低完整 76/80，引文支持 86/87。均为本机合成题程序初评，未独立人工复核。
- [14 批复算](evidence/checks/all-runs.log)逐项核对 22400 次提交和 4200 次选证，保留 u01、a01、h01 未达标记录。[离线复核](REVIEW.html)可按题对照，已做[四档宽度断网检查](evidence/checks/offline-review.log)。[前四册](README.md#系列手册)已转为 Markdown。[早期版式核查记录](evidence/checks/word-verified.log)保留了当时的 42 页、16 处插图和 198 个链接。
- 真实手机、真实流量、外部 SMTP、远程模型和生产部署未验证。恢复命令及旧凭据的生效范围见[部署手册](DEPLOY.md)。模型、镜像、私钥、现场备份和测试卷不随源码分发。

## 从这里继续

从仓库根目录运行 `node web/bench/conversation.mjs` 验证原题和追问，使用 `node web/bench/long-conversation.mjs` 验证更长对话。核对旧归档时再运行 `node scripts/tech-community/verify-runs.mjs` 与 `node scripts/tech-community/summary.mjs`。如需重测，请按[复验手册](EVALUATION.md)新建隔离项目和数据目录，保留现有样本。
