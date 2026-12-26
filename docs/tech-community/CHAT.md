# 小年书多轮问答实测

[本机体验](http://127.0.0.1:5173/) · [第五册 · 多轮问答实测](manuals/05-多轮问答实测.md) · [大规模语料下的同题实测](manuals/06-大规模搜索实测.md#再问一次go语言有什么特点) · [桌面首屏](evidence/chat/search-1440.png) · [窄屏回答](evidence/chat/overview-390.png) · [启动与切换](DEPLOY.md)

2026 年 12 月 26 日，在本机 Chrome 159 的小年书首页提交原问题 **go语言有什么特点**，同一页面再追问两次。原版只允许模型挑选原句，刚好挑中了文末两条链接。现在普通技术问题可结合模型已有知识展开，相关原帖按段标注编号。没有对应帖子时可以直接解释，正文不再按知识来源拆成两份。

## 这次实际答了什么

页面先概括 Go 的用途，分四点讲语法与类型推断、并发、标准库和工具链。最后以多城市天气查询为例，讲如何同时请求数据、用 `channel` 汇总结果、再返回 JSON。原帖第 3 行另提供了接收方提前退出时的处理办法。点击 [1] 定位到《Go 并发里，接收方提前退出怎么办？》的发布版本，返回页面仍保留三轮原文，没有重新生成。

![首轮实测。点击并发案例后的编号可查看原帖](evidence/chat/overview-1440.png)

**阅读提醒**　图中“能自动处理版本冲突”概括得过宽。Go 会按模块依赖要求选择版本，接口不兼容时仍需检查代码和依赖。见 [Go 模块参考手册的最小版本选择](https://go.dev/ref/mod#minimal-version-selection)。截图保留模型原话，引用只核验对应的原文段落。

| 同一会话中的输入 | 桌面 1440 像素 | 窄屏 390 像素 | 屏幕记录 |
| --- | --- | --- | --- |
| go语言有什么特点 | 0.91 秒 / 4.14 秒 | 0.82 秒 / 4.05 秒 | [桌面](evidence/chat/search-1440.png) · [窄屏](evidence/chat/search-390.png) |
| 针对你刚才说的并发，给一个最小可运行的 Go 例子，代码里用 channel。 | 0.95 秒 / 1.65 秒 | 0.92 秒 / 1.62 秒 | [桌面](evidence/chat/turn-1-1440.png) · [窄屏](evidence/chat/turn-1-390.png) |
| 把上面的例子改成带超时的版本，解释改了哪里。 | 1.54 秒 / 2.17 秒 | 1.42 秒 / 2.06 秒 | [桌面](evidence/chat/turn-2-1440.png) · [窄屏](evidence/chat/turn-2-390.png) |

每格为从提交到第一段正文可见、到本轮完成的时间。用浏览器动画帧计时，排除加载提示。首轮概述的引用在正文后显示。每个宽度各测一组，六次回答每次调用一次语言模型，全部正常结束。窄屏使用浏览器模拟。数据是单次观察，不能作为 P95 或准确率。原始问题、回答、模型用量、服务端耗时和跳转结果见[本次浏览器记录](evidence/chat/conversation.json)。

## 代码能否运行

逐份阅读页面中第一个代码块，确认只涉及标准输出、通道与计时。使用 Windows 版 Go 1.26.4，禁用模块及下载后执行 `go run -race`。两个视口共四份程序均按原文运行，退出码均为 0，未报告数据竞争。网页本身不会执行生成的代码。

| 实验 | 实际观察 |
| --- | --- |
| 第二轮原始程序 | 后台任务发送字符串，主程序输出“主程序收到结果: 任务完成” |
| 第三轮原始程序 | 任务延迟 3 秒，最多等待 2 秒，输出“任务超时，未在 2 秒内完成” |
| 额外对照 | 仅在桌面端第三轮副本把模拟延迟从 3 秒改到 1 秒，等待上限保持 2 秒，输出“主程序收到结果: 任务完成” |

[原样运行记录](evidence/chat/example-runs.json) · [副本改动及输出](evidence/chat/timeout-check.json)。示例展示结束等待。实际服务若要终止后台工作，还需让任务处理取消信号。

## 多轮与引用

- [连续八轮](evidence/chat/memory.png)讨论名为“青禾”的日志采集工具。第二轮设定端口 7412，第五轮改成 8623，第六轮设定刷新间隔 15 秒。第七轮只回答 8623，第八轮同时说出了最初工具名、新端口和刷新间隔。[请求与回复](evidence/chat/memory.json)保留了当次原话。第六轮有关负载的推断没有测量依据。
- [没有对应帖子的提问](evidence/chat/retry.png)也能得到解答。用在有序数组里寻找 37 的例子讲解二分查找，再问要找哪个数字，模型只回答 37。停止并重试最后一轮，前两轮保持不变。
- [切换到 find 与 fd](evidence/chat/reference.png)后，旧会话不再沿用。新问题引用两篇文章，继续问第一条引用里的文件名，得到 `.gitignore`。还核对了 320 像素窄屏的收起与展开。[交互记录](evidence/chat/actions.json)只记录是否携带前文，不保存对话凭据。
- [浏览器回归](evidence/chat/browser.log)在独立空库中完成，带本机模型 13 项、关闭模型 2 项。另有[集成与竞争检测](evidence/chat/integration.log)、[撤回和预算测试](evidence/chat/withdrawal.log)、[演示应用和模型日志检查](evidence/chat/audit-local.json)、[隔离项目日志检查](evidence/chat/audit-isolated.json)。撤回时点由可控探针触发，和模型回答质量分别验证。

## 实现与限制

- 本机采用 [Qwen3-4B-Instruct-2507 Q5_K_M](https://huggingface.co/unsloth/Qwen3-4B-Instruct-2507-GGUF) 与 BGE。选用这一配置的依据是 8 GB 显存下可本地运行，原题和追问都能在几秒内完成。模型可能答错，尤其是版本差异、性能保证和并发边界。用户自己的仓库状态、机器参数等事实仍需可用资料。模型没有自行读取用户机器、执行命令和查询外网的权限。
- [生成](../../internal/answer/generate.go)按需要将输出上限设为 256、896 或 1408 个 token，结合[系统指令](../../internal/answer/chat.txt)、用户要求及历史问答。服务端过滤伪造的引用号和链接，完整代码块闭合后才显示。[引用](../../internal/answer/chat.go)经过候选选择、原文定位、发布版本与公开权限复核，纯链接行不参与答案选段。
- [会话](../../internal/answer/conversation.go)在页面内存携带短期加密凭据，绑定初始问题、标签和访问身份。可连续追问，模型读取的历史最多六轮，并受 5500 字节的问答文本预算和单请求预算限制。中间轮次、长代码或长回答可能被压缩。每次成功续答重新计时 30 分钟，刷新、换词、切换账号或重启 API 后需要重新开始。多实例需另行设计凭据共享或会话路由。
- [前端](../../web/src/components/AnswerCard.vue)可复制代码、展开来源、停止生成、重试本轮。点原文再返回会核查引用。来源失效时停止继续输出，已发送给读者或模型的内容无法追回。帖子列表仍可独立浏览。
- 新版[应用清单](evidence/chat-version.json)与[回环监听检查](evidence/chat/ports.json)可单独核对。原有四册及[旧评测](RESULTS.md)对应原文选句版本。生成正文没有复用旧版成绩。本轮未接入付费接口，也没有测试生产流量或实体手机。

## 重现

在原工作区按[部署说明](DEPLOY.md)确认模型服务、演示项目和浏览器依赖可用。`-LocalModels` 默认启用多轮问答，另加 `-QuoteOnly` 可使用旧版模型选句。未设置其他环境变量且不加载模型时使用关键词与原文摘录。模型权重和测试库不随源码分发。新库要核对原帖编号时需先准备同样的公开帖子。

在仓库根目录用 PowerShell 7 执行以下命令。每个浏览器脚本默认建立新的临时证据目录，不覆盖本次记录。回答为实时生成，具体措辞、示例和时间可能改变。

```powershell
./scripts/tech-community/models.ps1 status
./scripts/community.ps1 status -Project xnsfinal -Offline
$env:XNS_WEB = 'http://127.0.0.1:5173'
$env:XNS_BROWSER = 'chrome'
node web/bench/conversation.mjs
node web/bench/dialog-actions.mjs
node web/bench/long-conversation.mjs
```

[原题脚本](../../web/bench/conversation.mjs)检查正文、引用跳转和完整程序结构。[交互脚本](../../web/bench/dialog-actions.mjs)使用双帖演示数据。[八轮脚本](../../web/bench/long-conversation.mjs)检查用户明确修改过的参数。生成代码应先人工审查，脚本不自动执行模型输出。
