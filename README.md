# 小年书

一个可以边读技术帖、边提问的开发者社区。用 Markdown 记录排错过程，按关键词或标签找帖子，也可以直接提问。回答中带编号的段落能跳回原帖，核对上下文后还能接着问。

[快速启动](#快速启动) · [多轮问答](#多轮问答) · [220 万篇扩容实测](docs/tech-community/BLOG.md) · [搜索实测](#搜索实测) · [RAG 同模型对照](docs/tech-community/RAG.md) · [逐题复核](docs/tech-community/BLOG_CASES.md) · [代码导航](#代码导航) · [六册手册](#文档)

![小年书首页，搜索框下方按主题展示 Go 并发、数据库和 Git 技术帖](docs/tech-community/evidence/showcase14/home.png)

## 快速启动

以下步骤用于 **Windows 本机开发**。准备 PowerShell 7.4 及以上、Docker Desktop（Linux 容器和 Compose）、Go 1.26.8、Node.js 24、npm 和 OpenSSL。首次启动需要联网下载镜像和依赖，无需模型或实验语料。

```powershell
git clone https://github.com/deng-jiehui/folio.git
Set-Location folio
$app = @{ Project = 'xnsfinal01'; LocalCodes = $true }
./scripts/community.ps1 up @app
./scripts/community.ps1 status @app
Invoke-RestMethod -NoProxy http://127.0.0.1:18080/readyz
```

打开 [本机首页](http://127.0.0.1:5173/)。新库为空，可以注册发帖，也可以在同一个 PowerShell 窗口运行以下命令，发布两篇示例帖并检查搜索和引用。

```powershell
$env:XNS_PROJECT = $app.Project
$env:XNS_API = 'http://127.0.0.1:18080'
node scripts/tech-community/demo.mjs
```

试着搜索 **为什么 find 找到了 node_modules 里的日志，fd 却没找到？** 点击回答下的引用，查看忽略规则和对照命令。默认模式使用关键词搜索和原文摘录。

> `-LocalCodes` 会在本机接口中返回测试验证码，仅用于隔离开发环境。示例配置不能直接用于公网。已有 Folio 数据库请先[备份并迁移](docs/tech-community/DEPLOY.md#从旧版升级与安全回退)，自动建表仅适用于新卷。

用完后执行 `./scripts/community.ps1 down @app`。这会停止应用并移除该项目的容器和网络，保留命名数据卷。再次启动用同一项目名执行 `up`。[端口、离线镜像和故障排查](docs/tech-community/DEPLOY.md)

## 多轮问答

以 **go语言有什么特点** 为例，首轮解释语法、并发、标准库和工具链。接着问「针对你刚才说的并发，给一个最小可运行的 Go 例子，代码里用 channel。」再问「把上面的例子改成带超时的版本，解释改了哪里。」[本轮三次问答](docs/tech-community/evidence/rag/after/example.json)和[示例运行结果](docs/tech-community/evidence/rag/after/examples.json)可直接核对，也可查看[最初的界面与回答](docs/tech-community/CHAT.md)。

[查看三轮实际回答和运行路径](docs/tech-community/CHAT.md) · [API 实验步骤](docs/tech-community/RAG_RUN.md)

- **生成评测**使用授权的 HTTPS API。参见[扩容评测与启动命令](docs/tech-community/BLOG_RUN.md)，令牌只在终端无回显输入。日常离线演示与生成评测分开配置。
- **可选离线演示**。按[本地模型部署步骤](docs/tech-community/DEPLOY.md#新电脑或干净目录)准备并启动 Qwen3.5-4B 和 BGE。若应用已在运行，先执行 `./scripts/community.ps1 stop @app`，再执行 `./scripts/community.ps1 up @app -LocalModels`。
- **跨语言找帖**。含汉字的查询默认补充英文技术词。按[标题索引部署说明](docs/tech-community/DEPLOY.md#中文检索和本机标题索引)建好当前站点的索引后，启动应用时加 `-TitleSearch` 可启用多语种标题召回与重排。
- **执行命令前先检查**。对可能覆盖文件的 `git checkout --` 和容易误在宿主机执行安装的 `docker exec` 组合，页面会提示具体风险。[示例与适用范围](docs/tech-community/RELEVANCE.md#两类命令需要额外核对)
- **为回答找资料**。开启对话并启用 `-TitleSearch` 后，点点可以在原有列表之外补查正文，从同一回答里提取相邻的解释和代码。适用范围与核验步骤见 [RAG 实验](docs/tech-community/RAG_RUN.md)。
- **核对来源**。模型可以用已有知识展开解释。引用编号对应已核对的帖子版本和段落，其他表述仍需自行验证。未找到合适来源时，回答可以不带引用。
- **连续追问**。页面支持停止、重试和继续提问。每次请求最多带入六轮压缩历史。刷新页面、切换账号或超过 30 分钟未续答后，需要重新开始。

应用与模型独立运行。关闭所有使用模型的应用后，可执行 `./scripts/tech-community/models.ps1 stop` 停止本地模型。

## 搜索实测

从 Stack Overflow、Ask Ubuntu 等 8 个社区的公开归档中导入 **2,086,416 个问题和 2,406,494 个回答**。每个问题及其回答组成一篇帖子，净正文共 5,368,709,825 字节，约 5 GiB。标题、署名、索引和中间文件另计。

### 新增 1 GiB 博客后的实验库

原 5 GiB 问答与 120,776 篇新博客共 2,207,192 篇，MySQL 与 Elasticsearch 计数一致。查询使用双语术语、标题召回和重排。正文选段兼顾长文、表格行列及多段代码。生成端直连已测试 6、12、20、40 路，点点评测两版合计上限 20 路，控制发题间隔以减少检索回退。

| 同库 126 道技术题 | 扩容前程序 | 检索和选段改进版 |
| --- | ---: | ---: |
| 搜索首查 P95 | 577 ms | 342 ms |
| 立即重查 P95 | 195 ms | 47 ms |
| 前五能直接解决 | 75 题 | 79 题 |
| 严格答对 | 114 题 | 120 题 |
| 首段在 5 秒内，完整在 10 秒内且答对 | 102 题 | 110 题 |
| 正常生成的完整回答 P95 | 6.93 s | 7.37 s |

这组同题回归中，搜索等待明显缩短。正确率配对差的 95% 区间跨零，生成长尾没有稳定改善。直连 20 和 40 路均完成 40 次请求，40 路没有带来明显的整批加速。后续[简答提示试验](docs/tech-community/BLOG_FOCUS.md)未达到速度标准，保留原提示。最终[引文修订](docs/tech-community/BLOG_CITATIONS.md)用固定答卷离线核对，表中保留真实在线成绩。

[扩容与数据核对](docs/tech-community/BLOG.md) · [首屏和并发](docs/tech-community/BLOG_SEARCH.md) · [生成并发实测](docs/tech-community/BLOG_CAPACITY.md) · [逐题复测](docs/tech-community/BLOG_CASES.md) · [复验流程](docs/tech-community/BLOG_RUN.md)

### 上一轮 5 GiB 点点 RAG 同题复测

在同一份 5 GiB 归档上，旧版与最终版都调用 `gpt-6.1-terra`，峰值并发 6。项目默认的本机 Qwen3.5-4B 仍保留。开启 `-TitleSearch` 和对话后，点点会为适合的首轮技术问题补查正文，给模型最多三组原句，答后核对命令和参数，再选出有依据的引文。

| 同一组 90 个问法 | 旧版 | 最终版 |
| --- | ---: | ---: |
| 正文严格通过 | 84/90 | 85/90 |
| 正文通过且至少一段引用直接支持 | 15/90 | 50/90 |
| 引文直接支持率 | 16/33（48.5%） | 63/83（75.9%） |
| 中文简问严格通过 | 26/30 | 27/30 |
| 混合与英文主测严格通过 | 58/60 | 58/60 |

检索列表的完整顺序不变。正文只有 2 题改对、1 题改错。固定指令、仅替换原文的中文对照两组均通过 28/30，暂不能确认正文准确率有稳定提升。追加问法的首次预算失败与独立重测分开记录。

[结果与反例](docs/tech-community/RAG.md) · [逐题判读](docs/tech-community/RAG_CASES.md) · [从原始数据复算](docs/tech-community/RAG_RUN.md)

### 中文跨语言检索

归档主体是英文。在同一份库里用三种问法各测 30 个意图。Elasticsearch 的正文向量字段仍为空。融合搜索另用覆盖 208 万个公开标题的本机索引。

| 检索指标 | 原版 | 双语词法 | 加标题召回与重排 |
| --- | ---: | ---: | ---: |
| 纯中文，前五有解题信息 | 0/30 | 22/30 | **28/30** |
| 纯中文，前五有直接解答 | 0/30 | 12/30 | **14/30** |
| 中英混合，前五有解题信息 | 14/30 | 27/30 | **28/30** |
| 英文，前五有解题信息 | 24/30 | 24/30 | 24/30 |
| 补充的中文问题，指定原帖进前五 | 5/25 | 11/25 | 14/25 |

[排序改动及首屏指标](docs/tech-community/RELEVANCE.md) · [同题问答与引用](docs/tech-community/RAG.md)

### 已定位的搜索瓶颈

下列性能数据来自加入跨语言检索前的版本。[检索质量](docs/tech-community/SEARCH_QUALITY.md) · [逐题复核](docs/tech-community/BLOG_CASES.md) · [接口计时](docs/tech-community/SEARCH_PERFORMANCE.md)

[早期压测](docs/tech-community/evidence/scale/postmerge/verified.json)中，常用词并发从 20 增加到 60，吞吐仅从 309.3 增至 328.9 QPS。当时的分段测量和开关实验发现，主要成本在 Elasticsearch 重复生成高亮及同机 CPU 竞争。优化后复用经过当前命中顺序和版本校验的高亮，继续向主库核验可见性，并改善连接复用。

| 32 个热词循环搜索 | 旧版 → 新版 QPS | 旧版 → 新版 P95 |
| --- | ---: | ---: |
| 20 并发 | 368.9 → 1,291.2 | 81.1 → 28.1 毫秒 |
| 40 并发 | 391.0 → 1,610.3 | 169.5 → 36.7 毫秒 |
| 60 并发 | 402.9 → 1,795.6 | 242.0 → 51.1 毫秒 |

上表取同机新旧代码四轮配对重测的中位数。在 40 并发混合实验中，热词占 50% 时吞吐增加 31.7%，占 80% 时增加 84.0%。60 并发热词的 4.46 倍结果不能直接用于全新短语，长尾交叉对照中新旧各赢一轮。3,000 次找帖、90 个自然问法、263 页响应和 185 个问答位置回归一致。计时为本机搜索列表，不含模型或浏览器。上表没有启用多语种标题服务，不能用来预测新问题重排的吞吐。

[热点、长尾与冷热混合实测](docs/tech-community/SEARCH_PERFORMANCE.md) · [复算和重跑](docs/tech-community/ASSESSMENT_RUN.md) · [评测代码](scripts/assessment/)

仓库提供[采集与导入脚本](scripts/scale/)、[逐次测量数据](docs/tech-community/evidence/scale/)和[研究过程](docs/tech-community/manuals/06-大规模搜索实测.md)。原始语料、数据库、索引和模型权重留在本机。复现前请阅读[磁盘需求与独立实验环境说明](docs/tech-community/SCALE.md#占用与可重复性)。

## 代码导航

小年书从 [Folio 后端](docs/tech-community/BASELINE.md)演进而来，沿用 `folio` 模块名。发布时，Go API 在同一事务中保存发布版本与待投递事件。后台进程经 Kafka 更新索引和缓存。读者查看正文、图片或引用时，API 再核对版本与访问权限。

| 模块 | 入口 | 主要职责 |
| --- | --- | --- |
| Web | [Vue 3 与 TypeScript](web/src/) | 浏览、搜索、Markdown 发帖、讨论和流式问答 |
| API | [路由](cmd/api/router.go) · [帖子](internal/post/) | Gin 接口、草稿与发布、私有对象读取 |
| 检索与问答 | [搜索](internal/search/) · [术语](internal/intent/) · [段落](internal/passage/) · [回答](internal/answer/) | 标题联想、全文搜索、原文定位、对话上下文 |
| 博客扩容 | [采集与同题测量](scripts/blog/) · [补充题与公式](bench/blog/PROTOCOL.md) | 博客归档、分段核验、API 并发、按时答对率 |
| 评测 | [题集与标准](bench/assessment/) · [原评测](scripts/assessment/) · [升级对照](scripts/relevance/) | 相关性、事实判读、引用、追问、性能与干预对照 |
| 后台任务 | [Worker](cmd/worker/) · [消息](internal/messaging/) | 事件投递、索引更新、缓存失效和过期对象清理 |
| 本地环境 | [启动脚本](scripts/community.ps1) · [Compose](deploy/docker-compose.yaml) | MySQL、Redis、Kafka、Elasticsearch 和 MinIO |

### 开发检查

从仓库根目录执行。前端已通过 `up` 安装依赖时，可跳过 `npm ci`。以下命令不需要启动数据库或模型，完整集成测试见[复验说明](docs/tech-community/EVALUATION.md)。

```powershell
go test ./...
go vet ./...
# Python 3.12，仅使用标准库复算本次实测记录
python scripts/assessment/check_results.py
python scripts/relevance/prior.py verify --relevance
python scripts/relevance/prior.py verify
python scripts/relevance/prior.py verify --api
python scripts/rag/rag_ratings.py check
python scripts/rag/rag_scores.py verify
python scripts/rag/rag_counter.py verify
python scripts/rag/rag_cases.py --check
python scripts/blog/report.py verify
python scripts/blog/focus_eval.py verify
python scripts/blog/service_levels.py verify
python scripts/blog/citation_eval.py verify
python scripts/blog/by_question.py --check
python scripts/blog/by_question.py --root docs/tech-community/evidence/blog --check
python scripts/blog/by_question.py --root docs/tech-community/evidence/blog-focus --check
npm.cmd --prefix web ci
npm.cmd --prefix web test
npm.cmd --prefix web run build
```

## 文档

| 手册 | 适合查阅的内容 |
| --- | --- |
| [01 · 产品与验收](docs/tech-community/manuals/01-产品与验收.md) | 发帖、浏览、搜索与权限场景 |
| [02 · 架构与搜索问答](docs/tech-community/manuals/02-架构与搜索问答.md) | 数据流、召回、引用和降级 |
| [03 · 部署与实测](docs/tech-community/manuals/03-部署与实测.md) | 环境准备、迁移与回退 |
| [04 · 后端面试复盘](docs/tech-community/manuals/04-后端面试复盘.md) | 一致性、故障处理与设计取舍 |
| [05 · 多轮问答实测](docs/tech-community/manuals/05-多轮问答实测.md) | 真实问答、代码运行结果与模型局限 |
| [06 · 大规模搜索实测](docs/tech-community/manuals/06-大规模搜索实测.md) | 采集、去重、导入、检索压测与复算 |

前四册记录早期原文选句版本。第五、六册记录多轮交互和首次大库压测。后续有[质量基线](docs/tech-community/SEARCH_QUALITY.md)、[瓶颈定位](docs/tech-community/SEARCH_PERFORMANCE.md)、[中文检索复测](docs/tech-community/RELEVANCE.md)和[RAG 实测](docs/tech-community/RAG.md)。更多资料见[项目文档目录](docs/tech-community/README.md)。
