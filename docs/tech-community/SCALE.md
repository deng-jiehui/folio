# 小年书 · 5 GiB 公开技术帖搜索实测

[第六册 · 完整研究过程](manuals/06-大规模搜索实测.md) · [交互报告](SCALE-REPORT.html) · [逐次 HTTP 记录](evidence/scale/) · [本机实验站](http://127.0.0.1:5186/search?q=git%20merge) · [采集与压测代码](../../scripts/scale/)

2026-12-26 在本机完成。沿用小年书的 Go API、前端、MySQL、MinIO 和 Elasticsearch，使用独立的 `xnsscale01` 数据卷。原先 5173 演示站保留 11 篇样例。此次不连接生产库，不对外发布归档。

**结论**　写入 2,086,416 篇后，20 并发常用词在 3,200 次连续请求中的 P95 为 106.2 毫秒，60 并发为 300.8 毫秒。并发从 20 增至 60，吞吐仅从 303.5 增至 331.6 次/秒，等待时间显著上升。20 并发连续查询 20,000 个不同短语，P95 为 233.1 毫秒。三档常用词和两组长尾压测合计 33,600 次，没有失败或空结果。36 次响应超过 500 毫秒，其中常用词 60 并发 4 次，2 万条长尾测试 32 次。最长 718.5 毫秒。这台机器上的全文搜索可在该规模快速返回，不能据此承诺公网延迟、冷启动表现或线上容量。

[索引合并后复测](manuals/06-大规模搜索实测.md#同为-20-并发为什么有多个结果)另查了 12,800 次常用词，20 并发的 P95 为 108.4 毫秒。上面的 33,600 次为首批压测，两批合计 46,400 次。复测数据见[逐次记录](evidence/scale/postmerge/keyword.json)和[复算摘要](evidence/scale/postmerge/verified.json)。

## 入库与完整性

| 计量对象 | 数值 | 可核对记录 |
| --- | ---: | --- |
| 纳入清单的 25 个输入文件 | 6,322,851,639 字节 | [归档和清洗摘要](evidence/scale/corpus.json) |
| 清洗后待选的问题 / 回答 | 2,113,476 / 2,430,112 | 5,440,058,911 字节净文字 |
| 已导入的问题 / 回答 | 2,086,416 / 2,406,494 | [批次终点与站点分布](evidence/scale/full-load.json) |
| 净正文 | **5,368,709,825 字节** | 5 GiB 再加 705 字节 |
| 附带引用、许可与 Markdown 的正文 | 6,545,715,813 字节 | [全量回读](evidence/scale/full-audit.json) |
| Elasticsearch 主索引阶段快照 | 12,762,391,740 字节 | [后台当时仍有 3 个合并任务](evidence/scale/full-snapshot.json) |

数据来自 Stack Overflow、Ask Ubuntu、Unix & Linux、DBA、Software Engineering、Code Review、Data Science 和 DevOps。入库过程中遇到 21,390 条重复来源 ID 和 117 条重复正文，达到目标后停止读取。共有 2,086,416 行帖子、相同数量的来源和可见索引文档。全量检查通过 8,346 个对象包的 SHA-256，并逐篇核对正文范围、标题、作者账号、版本与公开状态，耗时 634.8 秒。

[固定原题](evidence/scale/full-check.json) 100 个全部排在第一位。另从[全库 400 个不同批次](evidence/scale/full-spread.json)各抽一题，399 个排在第一位，1 个在第二位。连续翻阅 10 页得到 200 个不同的帖子 ID。20 篇详情的原文与许可入口通过检查，20 次故意请求错误版本均返回 409。

## 应用接口

表中延迟均为毫秒。P95 表示 95% 的请求在该时间内返回，QPS 为每秒完成的请求数。下表取修复联想后的[复测](evidence/scale/fixed-keyword.json)。各时段保留原始记录，未挑选最小值。

| 类型 | 并发 | 请求数 | P50 | P95 | P99 | 最长 | QPS | 空结果 | 失败 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 常用词 | 1 | 320 | 23.7 | 35.5 | 46.4 | 59.4 | 40.1 | 0 | 0 |
| 常用词 | 5 | 320 | 26.2 | 42.8 | 50.6 | 60.3 | 178.0 | 0 | 0 |
| 常用词 | 20 | 320 | 60.9 | 95.6 | 127.2 | 173.1 | 306.7 | 0 | 0 |
| 长尾短语 | 20 | 320 | 70.7 | 110.2 | 143.1 | 155.4 | 264.8 | 0 | 0 |
| 标签 | 20 | 80 | 19.0 | 27.9 | 35.0 | 35.0 | 931.0 | 0 | 0 |
| 联想 | 20 | 80 | 11.3 | 17.3 | 25.0 | 25.0 | 1502.4 | 0 | 0 |
| 纯中文 | 20 | 160 | 34.3 | 57.6 | 65.7 | 73.6 | 539.0 | 10 | 0 |
| 中英混合 | 20 | 160 | 90.5 | 135.1 | 144.2 | 157.0 | 206.3 | 0 | 0 |

**中文检索的局限**　这批问答以英文为主。[纯中文](evidence/scale/fixed-zh.json)的 16 个问题中，`负载均衡` 在各档均未命中，其余结果可能只匹配到少数汉字。[中英混合](evidence/scale/fixed-mixed.json)都能返回条目，例如 `go语言有什么特点`，但命中数量不能替代语义相关性评估。[无匹配对照](evidence/scale/fixed-probe.json)按预期为空。复核时可对比 `容器启动失败` 与 `docker compose`，或 `数据库索引` 与 `mysql index`。

**中英文查询对照**　用[搜索结果中的现有标签](evidence/scale/query-tag-pairs.json)做一个可直接复核的对照。每格显示“带指定标签的帖子数 / 首页返回数”。查询时不指定标签。标签可能缺失、被截取，结果也可能与问题的细节无关，这些数字只描述首页。

| 对照标签 | 中文或混合查询 | 命中 / 返回 | 对照词 | 命中 / 返回 |
| --- | --- | ---: | --- | ---: |
| load-balancing | 负载均衡 | 0 / 0 | load balancing | 9 / 20 |
| thread-safety | 线程安全 | 0 / 20 | thread safety | 4 / 20 |
| indexing | 数据库索引 | 0 / 20 | database index | 3 / 20 |
| Go | go语言有什么特点 | 18 / 20 | golang features | 11 / 20 |

对这批问答，实际使用时可在中文描述中保留技术名、英文错误信息，或用英文关键词再查一次。拿这些数据验证纯中文场景，还需要补充中文语料和人工相关性判断。

### 持续压力

[常用词 9,600 次](evidence/scale/steady-keyword.json)和[新长尾短语 4,000 次](evidence/scale/steady-unique.json)在全量入库后单独测量。该组测量早于标题联想修复，关键词、标签和正文查询逻辑在修复中未改变。

| 类型 | 并发 | 请求数 | P50 | P95 | P99 | 最长 | QPS | 空结果 | 失败 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 常用词 | 20 | 3,200 | 61.9 | 106.2 | 136.8 | 219.7 | 303.5 | 0 | 0 |
| 常用词 | 40 | 3,200 | 115.5 | 241.6 | 281.0 | 353.0 | 309.9 | 0 | 0 |
| 常用词 | 60 | 3,200 | 168.7 | 300.8 | 396.4 | 514.7 | 331.6 | 0 | 0 |
| 新长尾短语 | 20 | 4,000 | 132.0 | 211.6 | 280.5 | 351.0 | 143.2 | 0 | 0 |

### 连续查询 2 万个不同短语

完成全量回读后，从 25 份清洗文件各取 800 条短语，排除前面的 320 条及 4,000 条，三组共 24,320 个不同短语。使用[最终代码跑 20 并发](evidence/scale/endurance-unique.json)，共 144.5 秒。每条只请求一次，未清空系统与索引缓存。输入保留在本机，交付的记录给出词表摘要和每次请求的序号。

| 请求数 | P50 | P95 | P99 | 最长 | QPS | 空结果 | 失败 | 超过 500 毫秒 |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 20,000 | 133.6 | 233.1 | 309.2 | 718.5 | 138.4 | 0 | 0 | 32 |

按分发顺序每 5,000 次分为一段，四段的 P95 依次为 248.5、244.1、215.0、218.9 毫秒。这组和前面 4,000 次的查询集合、运行时段都不同。

### 同一批词随数据规模的变化

每行的各档并发均使用相同的 320 次关键词请求和 320 次长尾查询，均在修改联想逻辑之前测量。20 并发的常用词与长尾结果在全量时仍然可用。耗时没有随篇数单调增加，受缓存、索引分段、机器负载和数据构成的共同影响。

| 帖子数 | 1 并发 P95 | 5 并发 P95 | 20 并发 P95 | 20 并发长尾 P95 | 20 并发常用词 QPS |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 万 | 33.7 | 43.4 | 75.3 | 105.7 | 380.5 |
| 10 万 | 31.4 | 33.1 | 91.7 | 169.0 | 338.2 |
| 30 万（限额后） | 33.5 | 48.8 | 91.7 | 80.6 | 347.8 |
| 100 万 | 37.2 | 100.6 | 135.3 | 172.5 | 246.0 |
| 150 万 | 36.1 | 71.4 | 120.9 | 181.4 | 273.1 |
| 208.64 万 | 36.7 | 52.2 | 105.0 | 116.2 | 283.6 |

### 写入期间的并发搜索

取三段正在写入的窗口。每个窗口测试 5、20 并发各 320 次，起止值来自索引累计写入操作数，包含当时尚未刷新的记录。图表只选取确有新增写入的时间窗，跳过检查点回放。数字只反映抽样窗口，不能保证每一时刻都能达到同样延迟。

| 开始写入数 | 结束写入数 | 5 并发 P95 | 20 并发 P95 | 20 并发 QPS | 失败 |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 830,110 | 845,393 | 65.7 | 146.4 | 225.4 | 0 |
| 1,025,500 | 1,031,500 | 90.2 | 233.7 | 167.9 | 0 |
| 1,906,750 | 1,917,365 | 56.3 | 116.5 | 252.5 | 0 |

### 标题联想修复

[初测](evidence/scale/full-suggest.json)时 `python` 前缀有时返回空列表。[Elasticsearch 的联想字段](https://www.elastic.co/guide/en/elasticsearch/reference/8.19/completion.html)默认限制单个联想输入的长度。应用用截短的联想文本和主库完整标题比较，误删了有效候选。索引合并期间候选排序也会变化。

[修复前](evidence/scale/suggest-before-inspect.json)核查 8 个前缀，40 个候选中有 23 个联想文本短于完整标题，仅返回 17 个。[修复后](evidence/scale/suggest-after-inspect.json)同组共返回 40 个完整标题。[查询逻辑](../../internal/search/service.go)只额外读取标题、版本和可见性，仍须经主库复核标题和版本。无需重建索引。[复测](evidence/scale/fixed-suggest.json)各档 80 次均无空结果。因缓存状态不同，前后延迟差异不应全部归因于代码改动。

## 浏览器实测

[关闭解答](evidence/scale/full-off-browser.json)与[本地模型开启](evidence/scale/full-chat-browser.json)使用同一组检索词。耗时从回车到真实帖子进入视口。最后一列只统计页面上出现了模型生成正文的次数，不评价内容对错，也不表示答案生成已包含在首帖时间内。

| 视口宽度 | 社区解答 | 次数 | P50 | P95 | 最长 | `go语言有什么特点` | 有模型正文 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 桌面 1440 | 关闭 | 33 | 62 | 89 | 228 | 75 | 0 |
| 桌面 1440 | 本地 Qwen3 | 33 | 87 | 179 | 204 | 90 | 33 |
| 手机模拟 390 | 关闭 | 33 | 60 | 79 | 82 | 65 | 0 |
| 手机模拟 390 | 本地 Qwen3 | 33 | 125 | 173 | 237 | 135 | 33 |

以 500 毫秒为本次检查的参考线，四组首帖可见 P95 都低于它。结果以本机 Chrome 测量为限。搜索页可点击帖子查看原题、代码和回答，生成的解答可在页面上继续追问。

[解答接口计时](evidence/scale/full-chat-http.json)取服务端请求日志，将两组 66 次搜索和 66 次解答按提交顺序与浏览器记录核对。完整解答流的服务端 P95 分别为 2.204 秒和 2.282 秒。单看 `go语言有什么特点`，桌面和手机模拟的首帖可见时间为 90 和 135 毫秒，对应解答接口耗时为 4.110 和 3.933 秒。这里计到服务端关闭流，浏览器渲染还有额外时间。本地使用 RTX 5060 上的 Qwen3-4B-Instruct-2507。66 次都显示了模型生成的正文，64 次附有至少一处引用，长回答展开后可能把帖子推到视口下方，可用收起按钮查看列表。

[桌面 Go](evidence/scale/full-chat-go-1440.png) · [手机 Go](evidence/scale/full-chat-go-390.png) · [Git 搜索](evidence/scale/full-chat-search-1440.png) · [关闭解答](evidence/scale/full-off-search-1440.png)

### 读库、搜索和多轮解答同时发生时

独立加测期间，后台在做全量正文回读。将 `XNS_WEB` 指向 `http://127.0.0.1:5186`，用[多轮浏览器脚本](../../web/bench/conversation.mjs)分别在桌面和手机模拟提交 Go 首问，再追问 channel 示例和超时改写。[六次生成](evidence/scale/dialog-conversation.json)都成功并保留上下文。此问题没有引用社区原文。生成了带缓冲 channel 和 select 的[超时示例](evidence/scale/dialog-turn-2-1440.png)。这轮仅检查回复内容和结构，未执行生成的代码。

同期发起的[20 并发常用词检索](evidence/scale/dialog-while-audit-keyword.json)有 3,200 次，P95 为 138.1 毫秒，每秒完成 256.1 次，失败和空结果均为零。对照[请求时间窗口](evidence/scale/dialog-window.json)，桌面三轮和手机首问与正式压测时段存在重合，手机后两次追问在并发测试结束后发生。这是一次混合运行样本，无法单独分解读库和模型的开销。

## 占用与可重复性

- [磁盘抽样](evidence/scale/space-snapshot.json)中，实验栈的容器数据目录合计约 24.74 GiB，其中 MySQL 约 5.24 GiB、Elasticsearch 约 13.28 GiB、MinIO 约 6.21 GiB。两个本机工作目录文件合计约 14.21 GiB。两类目录合计约 **38.95 GiB**。这是目录用量估算，包含采集原件、中间结果、专用环境和运行文件。未测系统盘剩余空间变化，Docker 虚拟磁盘及模型另计。索引在合并时还会变动。
- 已保留 `tmp/scale-01` 下的原始文件、清洗分片和未采用的采集临时文件。额外候选及中断的分片均不计入 5 GiB。`tmp/xnsscale01` 存放该站的启动配置、密钥、进程记录与日志，两个目录均未进入交付包。
- [完整重放](evidence/scale/full-reload.json)耗时 165.0 秒。重读所有选中输入后，帖子数、正文大小和批次统计保持一致。索引累计写入操作仍为 2,086,416 次。另从 25 个原始文件各取前 100 个有效问题[重新清洗对照](evidence/scale/source-sample.json)，2,500 个问题及 2,953 条回答均与对应清洗记录一致。
- [回归记录](evidence/scale/regression.log)包含 Go 单元测试、vet、5 个包的竞争检测、单独启动 MySQL、Redis、MinIO 和 Elasticsearch 后运行的 4 项联想集成测试，以及前端 7 项测试和生产构建。[增加持续压测后](evidence/scale/extended-checks.log)复跑了 19 个采集与报告测试和 5 个打包测试。报告在 4 种视口宽度下切换 48 个组合，核对百分位、吞吐、图表和页面宽度。

## 这 5 GiB 怎样计算

- 使用 [Stack Exchange 2025 公开归档](https://huggingface.co/datasets/HuggingFaceTB/stackexchange_2025_md) 与 [ClickHouse 的 Stack Overflow 月度 Parquet 数据](https://clickhouse.com/docs/concepts/best-practices/select-data-type)。通过 HTTPS 批量采集固定归档，避免向问答网站逐页发请求。采集过程支持分段续传和退避，每份输入最终核对长度和 SHA-256。首个来源的版本号写在[采集器](../../scripts/scale/fetch.py)中，按该版本的 LFS 摘要校验。[月度文件](https://datasets-documentation.s3.eu-west-3.amazonaws.com/?list-type=2&prefix=stackoverflow/parquet/posts/by_month/)首次采集时还按 S3 清单尺寸与 ETag 比对，复现使用实测的完整文件摘要。
- [输入清单](../../scripts/scale/sources.jsonl)给出正式使用的文件。归档顺序决定选取范围。起始四份在有数据时轮流选题，其后按清单次序添加。采集失败的额外候选文件、断点临时文件和未使用的清洗尾部均不计入入库量。
- 一个问题及其收录的回答对应小年书的一篇帖子，采纳回答优先，其他回答按分数排序。仅合并能确认父问题的回答。月度文件只收录同月问答，跨月追加的答案可能缺失。归档有发布时间差异，不声称是原网站的实时全量副本。
- 解析正文和代码，过滤不适用的许可、空内容和超限数据。标题最多保留 128 字符，单篇清洗后文本为 80 字节至 256 KiB。对常见邮箱、地址、密钥等做规则脱敏，仍应将源文件视为未经人工审核的外部输入。文本和示例代码仅供阅读，不运行帖子中的指令。
- 先按站点与原问题 ID 去重，再按问题及回答正文的 SHA-256 去重。净正文只统计清洗后的文字和代码的 UTF-8 字节。标题、署名、分隔符、代码围栏、JSON 结构、索引和临时文件均不计入。达到 5 × 1,024³ 字节时，保留跨过目标的那一篇完整帖子。
- 保留原问题、回答、可用的作者名或用户 ID、用户页和对应 CC BY-SA 许可链接，并标注转换和脱敏。作者缺失时保留原帖入口。可核对 [Stack Overflow 许可说明](https://stackoverflow.com/help/licensing)。实验站仅监听本机，压缩包不附带问答正文库。对外发布前仍需按各条许可和内容核验署名与展示范围。

## 数据怎样进入小年书

[批量导入器](../../scripts/scale/loader)要求 `xnsscale*` 专用项目，核验容器标签、回环端口、索引别名和数据库归属。检测到普通帖子时拒绝混写。按来源建立禁用密码登录的归档账号，不冒用原作者。MySQL 的 `posts` 存放公开帖，`scale_origins` 保存来源和摘要，`scale_batches` 保存检查点。

每批最多 250 篇。原文合并为私有对象，按整包 SHA-256 命名。数据库存放包名、偏移、长度和绑定帖子 ID 的正文摘要。详情接口复用原可见性与版本校验，并由服务端[按范围读取](../../internal/postpack/pack.go)。浏览器不获取整包地址。正常发帖仍使用原来的对象路径。

历史导入复用[应用的索引文档构造逻辑](../../internal/search/indexer.go)，批量写入现有 `folio_posts_v3`，从 `folio_posts_read` 检索。逐项核对批量响应，不为每篇历史帖广播 Kafka 发布事件，也不预先计算整库向量。点点可在关键词候选上使用本地模型。基准测量的是应用公开搜索接口并包含数据库回查。

导入进程持有数据库互斥锁。重跑会重读已校验分片，按批次指纹跳过已完成的数据，补齐未索引批次。重跑日志中已完成的前缀包含跳过的旧批次。若改变输入顺序、格式或内容，检查点会拒绝续写，请保留旧库并使用新的隔离项目。不要直接重建原站或实验库的数据卷。

## 如何解读测量

- 客户端和服务端在同一台 Windows 主机，Docker 内运行单节点 Elasticsearch、MySQL、Redis、MinIO 和 Kafka。具体配置见[环境快照](evidence/scale/environment.json)。30 万篇首次测试后增加了容器内存限制，30 万篇图表采用限额后的 `300k-bounded` 复测。1 万和 10 万篇保留早期配置。每次测量前刷新索引并核对数据量，未强制合并分段，不清空系统缓存。
- 使用 [Go 压测工具](../../scripts/scale/bench)向 `/api/v1/search` 和 `/api/v1/search/suggest` 发起回环 HTTP 请求，不带登录信息和页面共享请求 ID。闭环并发 1、5、20，每个客户端完成一次请求再发下一次。计时截止收到最后一个字节，单独校验响应结构、ID 和标签。QPS 用该组全部尝试次数除以墙钟时间，吞吐包含客户端校验开销。
- 常用词为 32 条技术词和报错短语，按固定种子打乱，每档 10 轮。长尾查询从最初四份各取 80 个不同的标题末尾四词短语，每档仅查一次。标签和标题联想每档各 8 种、10 轮。除长尾外，首遍顺序访问单独保存在 `first_pass`，不纳入 `runs`，首遍不等同于冷启动。
- 另测 16 条纯中文、16 条中英混合查询，以及 9 个诊断问题。持续压测每档 3,200 次常用词，另从前 20 个完整分片各选 200 个不同短语，剔除先前的 320 个，单独进行 20 并发测试。延迟按最近秩计算，所有失败、超时和空结果都保留，空结果与失败分别计数。
- 固定样本在最初四组原题中每组取 25 条。跨批次复核在首尾之间等距抽取 400 批，每批按 ID 排序并轮换抽取位置。直接用原标题搜索并核对原帖 ID。两个样本用于确认可找回性，不能衡量开放问题的回答准确率。单独核对 20 篇详情、版本冲突、搜索连续翻页和无匹配对照。
- [浏览器脚本](../../web/bench/scale.mjs)在本地 Chrome 中模拟 1440 × 960 与 390 × 844。每档 32 个技术词加 `go语言有什么特点`，逐次回车，校验新请求和第一条返回的帖子 ID，取第一个标题进入视口的动画帧。等待解答结束后再提下一问，停顿不计入耗时。另查详情、原题入口、许可与横向溢出。手机为模拟视口，未模拟公网延迟或低端设备。

## 本机复现

使用 PowerShell 7，在仓库根目录执行。准备可用的 Go 1.26、Docker Compose、Python 3.12、OpenSSL、Node.js 和 Chrome，详细依赖见[部署说明](DEPLOY.md)。本机使用已有离线镜像。新机器按部署说明准备镜像，也可以在允许在线拉取的机器上去掉 `-Offline`。模型服务按[本机模型启动方法](DEPLOY.md)单独启动，其余检索检查可独立运行。

### 启动现有实验站

保留本机原有的社区站点和数据。若实验站已运行，可直接访问 [5186 上的搜索页](http://127.0.0.1:5186/search?q=git%20merge)。同一份代码、独立数据卷，接口在 28080。状态检查和停机恢复均须传递相同项目名和端口偏移。

```powershell
$site = @{ Project = 'xnsscale01'; Offset = 20000; WebPort = 5186; Offline = $true }
./scripts/community.ps1 status @site
# 重启电脑后需要恢复容器和应用时使用
./scripts/community.ps1 deps @site
# 如果本机模型服务尚未启动，可去掉 -LocalModels，只启动搜索和原文摘录
./scripts/community.ps1 start @site -LocalModels
./scripts/scale/run.ps1 check
```

只要原数据卷还在就不必重新下载。停止实验应用用 `./scripts/community.ps1 stop @site`，需要同时停掉该栈的容器用 `./scripts/community.ps1 down @site`。这两个动作都保留命名卷。避免直接对其他项目执行命令。此实验库用于检索验证，继续向其中发普通帖会触发导入器的混写保护。

### 从干净环境重新采集和导入

使用全新的 `xnsscale*` 项目及空闲端口。若已有 Vite 站点使用这份目录，请在独立解压目录操作，避免构建覆盖前端产物。先为输入、清洗中间文件、对象、索引、数据库及容器临时合并预留充足空间，建议合计至少 50 GiB，再加镜像和模型空间。正式数据保存在本机卷和 `tmp`。源码包保留下载清单与校验摘要。

```powershell
$site = @{ Project = 'xnsscale02'; Offset = 21000; WebPort = 5187; Offline = $true }
./scripts/community.ps1 up @site
./scripts/scale/run.ps1 collect -Jobs 1 -Python python
./scripts/scale/run.ps1 load -Project $site.Project -Jobs 2
./scripts/scale/run.ps1 check -Project $site.Project
./scripts/scale/run.ps1 measure -Project $site.Project
./scripts/scale/run.ps1 sample -Project $site.Project
./scripts/scale/run.ps1 stress -Project $site.Project
./scripts/scale/run.ps1 audit -Project $site.Project
./scripts/scale/run.ps1 endurance -Project $site.Project
```

- `collect` 在 `tmp/scale-01/env` 建立专用 Python 环境。下载只访问输入清单对应的公开归档，失败时重跑可续传。上游文件若改变会停在摘要校验，避免将不同版本混在一起。测试期间曾遇到文件分发节点的 TLS 连接中断，未完成的候选不纳入清单。
- `load` 默认以净正文 5 GiB 为目标。若要观察增长曲线，在新库首次全量导入前按顺序使用 `-Limit 10000`、`100000`、`300000`、`1000000` 和 `1500000`，每一步完成后执行 `measure`。最后不传 `-Limit` 继续至完整目标。不能用较小的上限回退已有库。
- `measure` 每档默认 10 轮，`unique` 的短语在每档内只访问一次。`stress` 需要完整导入和前 20 份清洗文件。`sample` 通过实际应用 API 进行跨批次原题抽样。`audit` 耗时较长，逐包回读原文、回查索引并逐篇核对。`endurance` 使用全部 25 份清洗文件，发起 2 万次不同查询。建议按顺序运行，避免其他任务干扰计时。
- 检查结果存入 `tmp/<项目名>/runs/<UTC 时间>`，每次使用新目录。交付的[原始测量](evidence/scale)保持不变。下列浏览器命令在同一个新站上分别关闭和开启模型，切换时只短暂停止该项目的 API。第二轮需要本地模型已启动。

```powershell
$stats = Get-ChildItem "tmp/$($site.Project)/runs" -Directory |
    Where-Object { Test-Path (Join-Path $_.FullName 'keyword.json') } |
    Sort-Object Name -Descending | Select-Object -First 1
$cases = Join-Path $stats.FullName 'keyword.json'
./scripts/community.ps1 pause-api @site
$env:XNS_ANSWER_MODE = 'off'
./scripts/community.ps1 api @site
./scripts/scale/run.ps1 browser -Project $site.Project -WebPort $site.WebPort -Workload $cases
./scripts/community.ps1 pause-api @site
$env:XNS_ANSWER_MODE = $null
./scripts/community.ps1 api @site -LocalModels
./scripts/scale/run.ps1 browser -Project $site.Project -WebPort $site.WebPort -Workload $cases
```

### 复算现有报告和回归测试

下列第一条只使用包内的测量记录和 Python 标准库，输出本地报告，可离线执行。浏览器复验默认读取随包的 `SCALE-REPORT.html`，需先安装 web 依赖。复核原始归档时在完成 `collect` 后运行 `./tmp/scale-01/env/Scripts/python.exe scripts/scale/corpus.py --out tmp/corpus-check.json`，另选一个未占用的输出文件名即可再次执行。

```powershell
python scripts/scale/report.py --out ./search-report.html
go test -buildvcs=false ./...
go vet -buildvcs=false ./...
./tmp/scale-01/env/Scripts/python.exe -m unittest discover -s scripts/scale
python -m unittest discover -s scripts/tech-community -p test_release.py
npm.cmd --prefix web test
node web/bench/scale-report.mjs
python scripts/tech-community/release.py verify
```
