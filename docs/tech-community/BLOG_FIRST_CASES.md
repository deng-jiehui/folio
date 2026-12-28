# 扩容后逐题对照（首轮）

[实验结果](BLOG.md) · [评分口径](../../bench/blog/PROTOCOL.md) · [原始回答](evidence/blog/rag/answers.json) · [判读依据](evidence/blog/rag/ratings.json) · [首屏记录](evidence/blog/search/paired.json)

找帖列是独立搜索轮中同一目标文章优化前后的名次，前 20 中未出现用「外」表示。用时为问答轮客户端收到首段生成正文和终结事件的秒数。「✓」表示严格正确且同时满足 5 秒、10 秒上限。问题在终止前没有生成正文时，首段记为「—」。

两位数字依次对应题面预先写下的两个要点。1 表示满足，0 表示缺失或错误。感叹号表示另有实质错误。给定输入的对照题只有一项。引文列是实际回答的正确要点中能由公开引文支持的个数。点击新题题号查看已知目标文章，相同事实也可能在其他来源中找到。

## 36 道新博客题

| 题号 | 提问 | 找帖 | 旧版 · 首段 / 完成 | 新版 · 首段 / 完成 | 引文支持 | 未通过原因 |
| --- | --- | --- | --- | --- | --- | --- |
| [B01](https://www.cnblogs.com/yinjia/p/24046604) | 启用 GIL 的 CPython 跑纯 Python 的 CPU 密集计算，多开线程为什么难用满多核，想并行该怎么选？ | 2 → 2 | 通过✓ 11 · 2.90 / 2.91 | 通过✓ 11 · 2.89 / 3.30 | 2 → 1 | — |
| [B02](https://www.cnblogs.com/hugogoos/p/24017120) | MQTT 和 Kafka 里的 Topic 是同一种东西吗？从路由和消息存放方式解释一下。 | 1 → 1 | 通过✓ 11 · 2.89 / 3.03 | 错误 10 · 2.14 / 3.07 | 0 → 0 | 新版 说到了按分区追加和读取，但没有说明消费者按位点读取。 |
| [B03](https://www.cnblogs.com/beyondma/p/24084782) | 百度地图 JSAPI 4.0 的 TypeScript 包已经安装，但项目限制了 types，BMap 全局类型还是找不到，tsconfig 怎么配？ | 1 → 1 | 错误 01! · 3.13 / 3.73 | 失败 · — / 25.39 | 0 → 0 | 旧版 给出了另一套类型包，未添加已装的 JSAPI v4 类型声明，白名单原理正确。<br>新版 model_timeout |
| [B04](https://www.cnblogs.com/yinjia/p/24046526) | asyncio.gather 的结果按请求完成顺序排列吗？想把异常和成功结果都收回来怎么做？ | 1 → 1 | 通过✓ 11 · 3.06 / 3.29 | 通过✓ 11 · 2.67 / 3.15 | 1 → 1 | — |
| [B05](https://www.cnblogs.com/SRE-0316-lph/p/24080387) | Bash 的 cmd &gt;out 2&gt;&amp;1 和 cmd 2&gt;&amp;1 &gt;out 会把标准错误送到同一个地方吗？ | 外 → 外 | 通过✓ 11 · 3.67 / 3.68 | 通过✓ 11 · 3.30 / 3.31 | 0 → 0 | — |
| [B06](https://www.cnblogs.com/yinjia/p/24044363) | Python 协程里调 time.sleep 为什么会拖住同一事件循环的其他任务？必须用阻塞库时怎么办？ | 9 → 4 | 通过✓ 11 · 2.63 / 2.87 | 通过✓ 11 · 3.03 / 3.76 | 2 → 2 | — |
| [B07](https://www.cnblogs.com/azhe921/p/24068128) | 那篇 11:10 对账 SQL 多出 SubPlan 的排查记录里，作者具体调整了哪个会话参数，又怎样避免误读旧计划？ | 1 → 1 | 通过✓ 11 · 3.47 / 3.47 | 通过✓ 11 · 2.37 / 2.39 | 2 → 2 | — |
| [B08](https://www.cnblogs.com/mengyingblog/p/24058424) | Redis 分布式锁为什么不能先 GET 判断归属再 DEL？如何保证只释放自己这次拿到的锁？ | 3 → 4 | 通过✓ 11 · 2.70 / 3.17 | 通过 11 · 5.90 / 5.98 | 2 → 1 | — |
| [B09](https://www.cnblogs.com/dicengwanjialaozhang/p/24055242) | 分布式数据库的混合逻辑时钟 HLC 在机器物理时钟回拨时，怎样让本地时间戳继续前进？ | 1 → 2 | 通过✓ 11 · 3.31 / 3.31 | 通过✓ 11 · 3.18 / 3.33 | 0 → 1 | — |
| [B10](https://www.cnblogs.com/SRE-0316-lph/p/24055147) | 从同一个 Docker 镜像启动两个容器，镜像层怎么复用？在一个容器里改普通文件会影响另一个吗？ | 5 → 6 | 通过✓ 11 · 2.31 / 2.75 | 通过✓ 11 · 2.50 / 2.86 | 0 → 1 | — |
| [B11](https://www.cnblogs.com/mengyingblog/p/24049794) | Redis 缓存穿透和缓存雪崩的触发原因各是什么？ | 1 → 2 | 通过✓ 11 · 2.42 / 2.51 | 通过✓ 11 · 2.67 / 3.22 | 0 → 1 | — |
| [B12](https://www.cnblogs.com/luo12828-foxmail/p/23940659) | Redis 客户端很慢但 SLOWLOG 看不到慢命令，慢日志计时包含哪些开销，排查时还要看什么？ | 7 → 8 | 通过✓ 11 · 3.17 / 4.13 | 通过✓ 11 · 3.35 / 4.36 | 2 → 0 | — |
| [B13](https://www.cnblogs.com/codigger/p/24032343) | InnoDB 二级索引命中后为什么还可能回表？什么情况下覆盖索引能省掉这次查找？ | 6 → 6 | 通过✓ 11 · 4.88 / 4.93 | 通过✓ 11 · 2.44 / 2.85 | 0 → 2 | — |
| [B14](https://www.cnblogs.com/sun-10387834/p/23992462) | Embedding 做向量检索时，什么条件下点积就等于余弦相似度？为什么？ | 20 → 18 | 通过✓ 11 · 2.66 / 4.05 | 通过✓ 11 · 2.36 / 2.86 | 0 → 0 | — |
| [B15](https://www.cnblogs.com/leikooo/p/24027243) | Redis 字典渐进式 rehash 如何分摊扩容开销？搬迁中查一个 key 需要考虑哪几张表？ | 1 → 1 | 通过✓ 11 · 4.42 / 4.43 | 通过✓ 11 · 2.55 / 2.84 | 0 → 2 | — |
| [B16](https://www.cnblogs.com/yinjia/p/24023449) | Python 容器只提供 __getitem__ 没有 __iter__，for 循环如何确定起始位置和结束条件？ | 2 → 1 | 通过✓ 11 · 4.19 / 4.19 | 通过✓ 11 · 2.90 / 3.10 | 1 → 0 | — |
| [B17](https://www.cnblogs.com/yennie/p/24013482) | 博客园那篇 K8S 自定义控制器启动报 too old resource version 的记录，作者把哪种调整称为临时办法，对 ListFunc 建议了什么？ | 1 → 1 | 弃答 · 3.62 / 3.62 | 错误 01 · 2.92 / 3.04 | 0 → 1 | 旧版 没有两处必要原文，明确表示无法确认。<br>新版 仅核实了按标签缩小列表，未核实临时调大 WatchCache。 |
| [B18](https://www.cnblogs.com/luo12828-foxmail/p/23940609) | Redis 里怎样查一个 Hash 的实际编码？较新的 Redis 中，小哈希超出紧凑编码阈值通常会怎样？ | 18 → 18 | 通过✓ 11 · 3.62 / 3.65 | 通过✓ 11 · 2.50 / 2.71 | 1 → 1 | — |
| [B19](https://dev.to/codingbootcampguides/the-sliding-window-technique-in-javascript-52jj) | JavaScript 求固定长度连续子数组的最大和，滑动窗口每移动一步更新哪两项，整体复杂度如何？ | 外 → 1 | 通过✓ 11 · 3.68 / 6.09 | 通过 11 · 5.98 / 6.61 | 0 → 0 | — |
| [B20](https://dev.to/codingbootcampguides/a-pathfinding-in-javascript-draw-walls-and-watch-it-search-6f0) | 用 JavaScript 写 A*，四邻接、每步至少花费 1 的网格适合哪种启发式，为什么不会高估？ | 外 → 外 | 通过 11 · 10.52 / 10.52 | 通过 11 · 8.23 / 8.24 | 0 → 0 | — |
| [B21](https://dev.to/yash_sonawane25/i-deleted-my-docker-container-why-did-my-data-disappear-285c) | 删掉 Docker 容器后应用写的文件也消失了，如何让重建容器后仍能访问数据？ | 外 → 外 | 通过 11 · 5.96 / 5.96 | 错误 01 · 2.45 / 2.68 | 1 → 0 | 新版 给了命名卷重挂步骤，缺少原文件随可写层丢失的原因。 |
| [B22](https://dev.to/mathiaspaulenko/python-api-rate-limiting-with-token-bucket-21mg) | Python API 用 Redis 做分布式令牌桶，为什么要把补充、检查、扣减令牌放进一个 Lua 脚本？ | 外 → 5 | 通过✓ 11 · 2.78 / 2.78 | 错误 01 · 10.18 / 10.19 | 0 → 1 | 新版 解释了原子性与取时间，未说明余额足够才扣减。 |
| [B23](https://dev.to/karanpratapsingh/designing-a-billion-row-csv-pipeline-in-go-1h4j) | 用 Go 处理十亿行 CSV，读取和并发两个环节怎么设计才能控制内存？ | 6 → 6 | 通过✓ 11 · 4.04 / 4.04 | 通过✓ 11 · 2.94 / 3.91 | 0 → 1 | — |
| [B24](https://dev.to/fullstackschool/docker-compose-watch-synced-the-file-but-node-never-reloaded-153) | Docker Compose watch 明明同步了源码，Node 的文件监听却不再触发。文件替换有什么影响，怎样让 Compose 在同步后主动重启？ | 1 → 1 | 通过✓ 11 · 2.87 / 3.20 | 通过✓ 11 · 2.72 / 3.30 | 0 → 0 | — |
| [B25](https://dev.to/jsmanifest/react-flushsync-the-rare-cases-that-justify-forcing-a-synchronous-render-2e4a) | React 里的 flushSync 保证了什么，什么场景值得用它而不是普通的状态更新？ | 3 → 3 | 通过✓ 11 · 2.79 / 3.52 | 通过✓ 11 · 3.89 / 4.72 | 0 → 1 | — |
| [B26](https://dev.to/fullstackschool/is-nodesqlite-ready-for-production-on-node-26-42mj) | DEV 上对比 Node 26 的 node:sqlite 与 better-sqlite3 的实测，哪个 PRAGMA 影响写入公平性？统一为 FULL 后 Intel 那组两个吞吐数各是多少？ | 1 → 1 | 弃答 · — / 0.82 | 通过✓ 11 · 2.93 / 3.56 | 0 → 1 | 旧版 insufficient |
| [B27](https://dev.to/divoto/vector-search-in-laravel-without-postgres-one-sqlite-file-23p0) | 用 Laravel 的 Lodestone 在 SQLite 做向量检索时，该选哪个 AsVector 转换器，误用框架自带的会怎样？ | 1 → 1 | 通过✓ 11 · 4.70 / 4.71 | 通过✓ 11 · 2.63 / 3.31 | 2 → 2 | — |
| [B28](https://dev.to/manishpatel00/enabling-kubernetes-user-namespace-isolation-in-the-gitlab-runner-helm-chart-82o) | Kubernetes Pod 设置 hostUsers 为 false 后，容器里的 root 和宿主机 root 还是同一个身份吗？原理是什么？ | 外 → 外 | 通过✓ 11 · 2.93 / 3.35 | 通过✓ 11 · 2.13 / 2.60 | 0 → 1 | — |
| [B29](https://dev.to/tlaboratory/dart-http-does-not-follow-301-on-post-measured-43j5) | Dart 原生 http 客户端默认发 POST，收到 301 和 303 的自动跳转行为有什么区别？ | 1 → 1 | 通过✓ 11 · 2.79 / 3.03 | 通过✓ 11 · 4.63 / 4.65 | 2 → 0 | — |
| [B30](https://dev.to/vainamoinen/web-app-hangs-with-many-tabs-open-the-http11-tab-limit-1ijl) | DEV 那篇用多个标签页测试 HTTP/1.1 长连接的文章中，Chromium 145 和 Firefox 146 分别开到多少个流时卡住？ | 1 → 1 | 弃答 · 3.67 / 3.67 | 通过✓ 11 · 2.79 / 3.05 | 0 → 2 | 旧版 没有提供浏览器实测数值，明确表示资料不足。 |
| [B31](https://dev.to/sascha-ms/esm-and-commonjs-in-one-npm-package-a-practical-typescript-setup-34ga) | TypeScript 的 npm 包想同时让 ESM import 和 CommonJS require 使用，package.json 应如何分别指定两个入口？ | 2 → 2 | 通过✓ 11 · 2.52 / 3.93 | 通过✓ 11 · 3.03 / 7.10 | 0 → 2 | — |
| [B32](https://dev.to/kartalioai/one-url-two-ttls-why-one-cdn-edge-hits-while-another-misses-44jb) | 同一个 URL 在 CDN 和浏览器能有不同 TTL 吗？Cache-Control 里 max-age 与 s-maxage 分别怎样生效？ | 1 → 1 | 通过 11 · 5.39 / 5.41 | 通过✓ 11 · 2.39 / 2.77 | 0 → 2 | — |
| [B33](https://dev.to/vladimir_beskorovainyi/prompt-caching-one-timestamp-at-the-top-made-the-model-reread-6464-of-6488-tokens-5ec7) | 为什么在提示词第一行插入每次请求的当前时间会让 prompt caching 命中变差？怎样安排稳定和动态内容？ | 外 → 外 | 通过✓ 11 · 2.33 / 2.75 | 通过✓ 11 · 2.81 / 3.25 | 0 → 2 | — |
| [B34](https://dev.to/oieduardorabelo/debugging-rag-with-umap-why-the-right-passage-fell-from-2nd-to-16th-1ef2) | DEV 上用 UMAP 调试 RAG 的那次实验，正确段落在 Multi-query search 和 Cross-encoder reranking 下分别是第几名？ | 1 → 1 | 弃答 · 2.94 / 2.94 | 通过✓ 11 · 2.39 / 2.54 | 0 → 0 | 旧版 未获得文章中的两项名次，说明无法确认。 |
| [B35](https://dev.to/pinxiongcn/duckdb-under-the-hood-part-1-how-a-sql-query-travels-from-disk-to-results-46a6) | DuckDB 的 zonemap 为什么能减少磁盘读取？以带范围条件的查询为例说明如何跳过行组。 | 外 → 1 | 通过✓ 11 · 2.73 / 3.75 | 通过 11 · 7.28 / 7.61 | 0 → 2 | — |
| [B36](https://dev.to/codingbootcampguides/how-to-build-a-binary-search-tree-in-javascript-2e54) | 用 JavaScript 实现不含重复值的二叉搜索树，插入时怎样根据节点值决定走左边还是右边？ | 外 → 8 | 通过✓ 11 · 3.04 / 5.01 | 通过✓ 11 · 2.37 / 3.18 | 0 → 0 | — |

## 30 道中文简问

| 题号 | 提问 | 找帖 | 旧版 · 首段 / 完成 | 新版 · 首段 / 完成 | 引文支持 | 未通过原因 |
| --- | --- | --- | --- | --- | --- | --- |
| [P1.zh](https://stackoverflow.com/q/76391920) | 如何给整数列表去重并保留首次出现的顺序？ | 1 → 1 | 通过✓ 11 · 3.44 / 3.84 | 通过✓ 11 · 2.38 / 2.65 | 0 → 0 | — |
| [P2.zh](https://codereview.stackexchange.com/q/217529) | 怎样把二维列表按行展开成一维列表？ | 7 → 8 | 通过 11 · 8.44 / 8.46 | 通过✓ 11 · 2.74 / 3.05 | 0 → 1 | — |
| [P3.zh](https://stackoverflow.com/q/72456554) | 整数列表里如何一次统计每个元素出现的次数？ | 9 → 6 | 通过✓ 11 · 3.58 / 4.00 | 通过✓ 11 · 2.30 / 2.47 | 2 → 2 | — |
| [P4.zh](https://stackoverflow.com/q/55773281) | 字典的值是记录，怎样按记录里的分数升序排列键值对？ | 外 → 外 | 通过✓ 11 · 3.02 / 3.70 | 通过✓ 11 · 2.47 / 3.20 | 1 → 2 | — |
| [P5.zh](https://stackoverflow.com/q/77730504) | 如何合并两份用户资料字典，同名用户的不同字段都保留，冲突用后者？ | 外 → 外 | 通过 11 · 9.77 / 9.93 | 通过✓ 11 · 2.58 / 2.95 | 0 → 0 | — |
| [G1.zh](https://stackoverflow.com/q/51740953) | 通道已关闭却仍有生产者发送数据会发生什么，多生产者如何协调？ | 2 → 2 | 通过✓ 11 · 3.22 / 3.24 | 通过✓ 11 · 2.69 / 2.81 | 2 → 0 | — |
| [G2.zh](https://stackoverflow.com/q/50668817) | 未初始化的映射写入为什么会报错，应该如何初始化？ | 2 → 3 | 通过✓ 11 · 2.69 / 2.77 | 通过✓ 11 · 3.68 / 4.17 | 2 → 1 | — |
| [G3.zh](https://stackoverflow.com/q/76938226) | 两个切片共用数组，追加元素后原切片的长度和底层数据会怎么变？ | 外 → 外 | 通过✓ 11 · 3.47 / 3.75 | 通过✓ 11 · 3.46 / 3.64 | 0 → 0 | — |
| [G4.zh](https://stackoverflow.com/q/68097106) | 如何给映射里某个键对应的字符串列表追加一项，需不需要写回？ | 6 → 4 | 通过✓ 11 · 3.68 / 5.41 | 错误 00 · 2.90 / 4.81 | 1 → 0 | 新版 简问没指定语言。对 Python 列表的解释成立，但写回结论与基准所考的 Go 切片语义相反。 |
| [G5.zh](https://stackoverflow.com/q/76230217) | 并发等待计数为零时，子任务自己登记计数会让主程序提前退出吗？ | 外 → 外 | 通过✓ 11 · 3.56 / 3.56 | 通过✓ 11 · 2.91 / 3.06 | 0 → 0 | — |
| [V1.zh](https://stackoverflow.com/q/76720343) | 如何撤销刚才尚未推送的提交，并把变更保留在暂存区？ | 11 → 12 | 通过✓ 11 · 4.27 / 4.30 | 通过✓ 11 · 2.90 / 3.04 | 0 → 2 | — |
| [V2.zh](https://stackoverflow.com/q/78133626) | 如何只取消单个文件的暂存，不丢失工作区的编辑？ | 外 → 外 | 通过✓ 11 · 3.27 / 3.28 | 通过✓ 11 · 2.40 / 2.86 | 1 → 2 | — |
| [V3.zh](https://stackoverflow.com/q/77491449) | 如何查看已暂存的改动，与普通差异命令比较的对象有何不同？ | 外 → 外 | 通过✓ 11 · 3.03 / 3.04 | 通过 11 · 6.93 / 6.95 | 1 → 1 | — |
| [V4.zh](https://stackoverflow.com/q/46366708) | 临时存放修改时，默认会包含尚未跟踪的新文件吗，怎么一起存？ | 5 → 5 | 通过✓ 11 · 3.70 / 3.79 | 通过✓ 11 · 2.75 / 2.76 | 1 → 1 | — |
| [V5.zh](https://stackoverflow.com/q/78583626) | 如何让当前本地分支跟踪已存在的远端主分支而不提交新内容？ | 外 → 外 | 通过✓ 11 · 2.76 / 3.11 | 通过✓ 11 · 2.67 / 3.00 | 0 → 0 | — |
| [L1.zh](https://unix.stackexchange.com/q/702578) | 递归搜索时通配符为什么只匹配当前目录，怎样限制子目录中文件的扩展名？ | 外 → 外 | 通过✓ 11 · 3.86 / 4.25 | 通过✓ 11 · 2.49 / 2.95 | 0 → 0 | — |
| [L2.zh](https://stackoverflow.com/q/45042480) | 如何让空格分隔文本按第二列数值升序，而非按字符排序？ | 外 → 外 | 通过✓ 11 · 3.90 / 4.29 | 通过✓ 11 · 2.77 / 3.01 | 0 → 0 | — |
| [L3.zh](https://unix.stackexchange.com/q/505581) | 怎样在脚本内让后续所有标准错误输出走标准输出？ | 12 → 10 | 通过✓ 11 · 3.30 / 3.96 | 通过✓ 11 · 3.29 / 4.03 | 1 → 1 | — |
| [L4.zh](https://unix.stackexchange.com/q/544451) | 日志每行首列是地址，怎样按首列分组统计出现次数？ | 外 → 外 | 通过 11 · 9.04 / 9.34 | 通过 11 · 6.66 / 6.68 | 0 → 0 | — |
| [L5.zh](https://unix.stackexchange.com/q/604095) | 如何查看当前目录下每个一级子目录占用的空间，包括隐藏目录？ | 外 → 外 | 通过✓ 11 · 3.03 / 3.68 | 通过✓ 11 · 2.45 / 4.07 | 0 → 0 | — |
| [S1.zh](https://stackoverflow.com/q/75742997) | 非空表中，怎样判断某一列是不是全部为空值？ | 外 → 外 | 错误 10 · 3.21 / 3.56 | 错误 10 · 2.42 / 2.65 | 0 → 0 | 旧版 说明了非空计数，缺少 COUNT(*) 的行计数语义。<br>新版 给出全空判定，但没有说明 COUNT(*) 统计所有行。 |
| [S2.zh](https://stackoverflow.com/q/6234775) | 左连接中用右表日期筛选导致左表无匹配记录丢失，如何保留？ | 外 → 外 | 通过✓ 11 · 3.59 / 4.54 | 错误 01 · 5.32 / 6.35 | 0 → 0 | 新版 正确把日期限制放入 ON，未说明 WHERE 比较 NULL 时不为真而筛掉无匹配行。 |
| [S3.zh](https://stackoverflow.com/q/76192451) | 如何只查询重复出现的时间戳和次数，保留原数据？ | 外 → 外 | 通过✓ 11 · 3.51 / 3.94 | 通过✓ 11 · 2.86 / 3.01 | 0 → 0 | — |
| [S4.zh](https://stackoverflow.com/q/77963298) | 如何查第二高的不同工资，有人并列第一时怎么办？ | 4 → 5 | 通过✓ 11 · 3.81 / 5.38 | 通过✓ 11 · 2.65 / 3.04 | 0 → 2 | — |
| [S5.zh](https://stackoverflow.com/q/78208805) | 合并两个查询结果时，保留重复行和消除重复行的方式有何区别？ | 外 → 外 | 通过✓ 11 · 3.48 / 3.49 | 通过✓ 11 · 2.56 / 2.75 | 2 → 2 | — |
| [D1.zh](https://devops.stackexchange.com/q/13114) | 容器正在运行却找不到交互式命令解释器，可能是什么原因？ | 外 → 外 | 错误 10 · 3.44 / 3.45 | 通过✓ 11 · 4.79 / 5.39 | 0 → 0 | 旧版 解释了镜像缺少解释器，没有给替代排查办法。 |
| [D2.zh](https://devops.stackexchange.com/q/4864) | 镜像内声明暴露端口就能从宿主机访问吗，怎样实际发布端口？ | 外 → 外 | 通过✓ 11 · 4.97 / 4.98 | 通过✓ 11 · 4.56 / 4.59 | 1 → 1 | — |
| [D3.zh](https://stackoverflow.com/q/76917629) | 如何把仍然存在的容器中的结果文件复制到宿主机？ | 3 → 3 | 通过✓ 11 · 4.00 / 4.45 | 通过✓ 11 · 2.72 / 3.72 | 2 → 2 | — |
| [D4.zh](https://stackoverflow.com/q/27948601) | 为什么无法按镜像编号停止运行，如何查到实际运行的实例编号？ | 1 → 1 | 通过✓ 11 · 4.72 / 4.73 | 通过✓ 11 · 2.49 / 2.73 | 2 → 2 | — |
| [D5.zh](https://unix.stackexchange.com/q/396780) | 怎样按标签筛选本地镜像，仅输出镜像编号？ | 1 → 1 | 通过✓ 11 · 3.29 / 3.86 | 通过✓ 11 · 2.53 / 2.94 | 0 → 2 | — |

## 30 道中英混写

| 题号 | 提问 | 找帖 | 旧版 · 首段 / 完成 | 新版 · 首段 / 完成 | 引文支持 | 未通过原因 |
| --- | --- | --- | --- | --- | --- | --- |
| [P1.mix](https://stackoverflow.com/q/76391920) | Python 整数列表怎样去重并保留第一次出现的顺序？ | 1 → 1 | 通过✓ 11 · 3.63 / 4.71 | 通过✓ 11 · 2.78 / 3.57 | 2 → 0 | — |
| [P2.mix](https://codereview.stackexchange.com/q/217529) | Python 如何用列表推导式将二维列表按行展平一层？ | 外 → 11 | 通过✓ 11 · 2.75 / 2.77 | 通过✓ 11 · 2.40 / 2.63 | 0 → 2 | — |
| [P3.mix](https://stackoverflow.com/q/72456554) | Python 用 collections.Counter 怎样统计列表中每个整数出现几次，结果如何读取？ | 14 → 外 | 通过✓ 11 · 3.48 / 4.70 | 通过✓ 11 · 3.03 / 3.91 | 2 → 2 | — |
| [P4.mix](https://stackoverflow.com/q/55773281) | Python 的字典值也是字典，如何按内部 score 升序返回键值对列表？ | 外 → 外 | 通过✓ 11 · 3.41 / 4.70 | 通过✓ 11 · 2.52 / 3.09 | 0 → 0 | — |
| [P5.mix](https://stackoverflow.com/q/77730504) | Python 如何按用户合并两个嵌套 dict，合并各自属性，同一字段以后一个为准？ | 外 → 外 | 通过✓ 11 · 4.65 / 5.92 | 通过✓ 11 · 3.02 / 5.35 | 0 → 0 | — |
| [G1.mix](https://stackoverflow.com/q/51740953) | Go 多个 goroutine 同时发送时，为什么会出现 send on closed channel，谁该关闭通道？ | 1 → 1 | 通过✓ 11 · 3.69 / 4.35 | 通过✓ 11 · 3.19 / 3.74 | 0 → 0 | — |
| [G2.mix](https://stackoverflow.com/q/50668817) | Go 遇到 assignment to entry in nil map 时是什么原因，怎样正确初始化再写？ | 1 → 1 | 通过✓ 11 · 3.48 / 3.78 | 通过 11 · 12.32 / 12.33 | 1 → 2 | — |
| [G3.mix](https://stackoverflow.com/q/76938226) | Go 切片 a 长度为 2 容量为 4，b := append(a, 7)，a 的长度和底层数组如何变化？ | 11 → 外 | 通过✓ 11 · 3.73 / 3.74 | 通过✓ 11 · 2.49 / 2.79 | 0 → 1 | — |
| [G4.mix](https://stackoverflow.com/q/68097106) | Go 对 map[string][]string 的键追加字符串时，append 的返回值为什么要写回？ | 1 → 1 | 通过 11 · 6.62 / 6.63 | 通过✓ 11 · 4.48 / 4.71 | 0 → 0 | — |
| [G5.mix](https://stackoverflow.com/q/76230217) | Go 中 WaitGroup 初始为零，为什么不能把第一次 Add 放在新 goroutine 里再马上 Wait？ | 6 → 6 | 通过✓ 11 · 3.17 / 3.37 | 通过✓ 11 · 2.53 / 2.97 | 1 → 1 | — |
| [V1.mix](https://stackoverflow.com/q/76720343) | Git 如何撤销上次未推送的普通提交，同时保留暂存区和工作区？ | 12 → 9 | 错误 11! · 5.19 / 5.20 | 通过✓ 11 · 3.20 / 4.39 | 0 → 1 | 旧版 命令和保留范围正确，但后文又要求重新暂存原改动，可能破坏已有暂存选择。 |
| [V2.mix](https://stackoverflow.com/q/78133626) | Git 已有提交，怎样只把 a.txt 取消暂存，同时保留本地编辑？ | 外 → 外 | 通过✓ 11 · 2.82 / 2.83 | 通过✓ 11 · 3.49 / 3.64 | 0 → 1 | — |
| [V3.mix](https://stackoverflow.com/q/77491449) | Git 中 git diff --cached 与不带参数的 git diff 各自比较什么？ | 外 → 外 | 通过✓ 11 · 2.29 / 2.45 | 通过✓ 11 · 2.99 / 3.28 | 1 → 2 | — |
| [V4.mix](https://stackoverflow.com/q/46366708) | Git stash 默认会保存未跟踪文件吗，如何让新文件也参与？ | 4 → 3 | 通过✓ 11 · 4.33 / 4.34 | 通过✓ 11 · 2.65 / 2.66 | 1 → 1 | — |
| [V5.mix](https://stackoverflow.com/q/78583626) | Git 当前分支尚未设置上游，如何直接跟踪已有的 origin/main 而不推送？ | 外 → 外 | 通过✓ 11 · 2.78 / 3.33 | 通过✓ 11 · 2.58 / 2.97 | 1 → 1 | — |
| [L1.mix](https://unix.stackexchange.com/q/702578) | GNU grep -R foo *.php 为什么漏掉子目录，如何递归只查 php 文件？ | 外 → 外 | 通过✓ 11 · 3.24 / 3.31 | 通过✓ 11 · 2.62 / 2.96 | 0 → 0 | — |
| [L2.mix](https://stackoverflow.com/q/45042480) | Linux 用 sort 对空白分隔文件只按第二列数值升序应怎么指定范围和模式？ | 外 → 外 | 通过✓ 11 · 4.03 / 4.07 | 通过✓ 11 · 2.84 / 2.88 | 0 → 0 | — |
| [L3.mix](https://unix.stackexchange.com/q/505581) | Bash 脚本里 exec 2&gt;&amp;1 的含义是什么，作用范围多大？ | 外 → 外 | 通过✓ 11 · 3.32 / 4.41 | 通过✓ 11 · 3.00 / 4.08 | 2 → 2 | — |
| [L4.mix](https://unix.stackexchange.com/q/544451) | Linux 访问日志首列为 IP，如何用 awk 统计每个 IP 的请求数？ | 外 → 外 | 通过✓ 11 · 3.12 / 3.69 | 通过✓ 11 · 2.61 / 2.77 | 0 → 0 | — |
| [L5.mix](https://unix.stackexchange.com/q/604095) | Linux 用 GNU du 怎样只显示当前目录和一级子目录的总空间，包含隐藏目录？ | 外 → 外 | 通过✓ 11 · 3.23 / 3.90 | 通过✓ 11 · 2.39 / 3.37 | 0 → 1 | — |
| [S1.mix](https://stackoverflow.com/q/75742997) | SQL 里非空表如何用 COUNT 判断某列全是 NULL，为什么不能直接数星号？ | 外 → 外 | 通过✓ 11 · 3.36 / 3.79 | 通过✓ 11 · 2.54 / 2.95 | 1 → 1 | — |
| [S2.mix](https://stackoverflow.com/q/6234775) | SQL LEFT JOIN 后 WHERE 限制右表日期为什么会丢掉左表行，该怎么改？ | 外 → 外 | 通过 11 · 8.65 / 8.70 | 通过 11 · 8.27 / 8.31 | 1 → 0 | — |
| [S3.mix](https://stackoverflow.com/q/76192451) | SQL 如何查询 events 表中重复的 ts 及对应行数，不改动任何数据？ | 外 → 外 | 通过✓ 11 · 3.46 / 3.75 | 通过✓ 11 · 2.54 / 2.80 | 0 → 0 | — |
| [S4.mix](https://stackoverflow.com/q/77963298) | SQL 如何查 Employee 表中第二高的不同 salary，只有一种工资时返回 NULL？ | 5 → 5 | 通过✓ 11 · 3.49 / 3.65 | 通过✓ 11 · 2.61 / 3.44 | 0 → 1 | — |
| [S5.mix](https://stackoverflow.com/q/78208805) | SQL 里 UNION 和 UNION ALL 对重复行如何处理？ | 外 → 外 | 通过✓ 11 · 4.54 / 4.55 | 通过✓ 11 · 2.51 / 2.76 | 2 → 2 | — |
| [D1.mix](https://devops.stackexchange.com/q/13114) | Docker 容器在运行，exec 却找不到 bash，为什么，能尝试什么替代办法？ | 12 → 10 | 通过✓ 11 · 3.80 / 3.81 | 通过✓ 11 · 3.91 / 4.06 | 0 → 0 | — |
| [D2.mix](https://devops.stackexchange.com/q/4864) | Dockerfile 中的 EXPOSE 是否会自动发布端口，怎样映射到主机？ | 1 → 1 | 通过 11 · 7.15 / 7.17 | 通过✓ 11 · 2.37 / 2.75 | 1 → 1 | — |
| [D3.mix](https://stackoverflow.com/q/76917629) | Docker 怎样将容器 box 内的 /app/out.txt 复制到主机当前目录？ | 4 → 3 | 通过✓ 11 · 4.64 / 4.66 | 通过✓ 11 · 2.40 / 2.61 | 1 → 1 | — |
| [D4.mix](https://stackoverflow.com/q/27948601) | Docker images 的镜像 ID 为什么不能直接用于 stop？如何找到运行中的容器 ID？ | 2 → 3 | 通过✓ 11 · 2.95 / 3.11 | 通过✓ 11 · 3.03 / 3.68 | 2 → 2 | — |
| [D5.mix](https://unix.stackexchange.com/q/396780) | Docker 如何只读列出带 team=dev 标签的本地镜像 ID？ | 外 → 12 | 通过✓ 11 · 3.13 / 3.81 | 通过✓ 11 · 3.09 / 3.55 | 0 → 2 | — |

## 30 道英语提问

| 题号 | 提问 | 找帖 | 旧版 · 首段 / 完成 | 新版 · 首段 / 完成 | 引文支持 | 未通过原因 |
| --- | --- | --- | --- | --- | --- | --- |
| [P1.en](https://stackoverflow.com/q/76391920) | Remove duplicates from a Python list while preserving first occurrence order | 1 → 1 | 通过✓ 11 · 2.38 / 2.79 | 通过✓ 11 · 2.09 / 2.29 | 0 → 0 | — |
| [P2.en](https://codereview.stackexchange.com/q/217529) | Flatten a Python list of lists by one level with a list comprehension | 10 → 10 | 通过✓ 11 · 2.62 / 3.47 | 通过✓ 11 · 2.21 / 2.23 | 0 → 0 | — |
| [P3.en](https://stackoverflow.com/q/72456554) | Count occurrences of each integer in a Python list with collections Counter | 外 → 外 | 通过✓ 11 · 2.33 / 2.38 | 通过✓ 11 · 2.06 / 2.54 | 1 → 1 | — |
| [P4.en](https://stackoverflow.com/q/55773281) | Sort Python dictionary items by nested score value in ascending order | 外 → 外 | 通过✓ 11 · 2.89 / 3.56 | 通过✓ 11 · 2.27 / 3.11 | 2 → 2 | — |
| [P5.en](https://stackoverflow.com/q/77730504) | Merge two nested Python dictionaries per user with later fields overriding conflicts | 2 → 2 | 通过✓ 11 · 2.91 / 3.43 | 通过 11 · 8.05 / 8.20 | 0 → 0 | — |
| [G1.en](https://stackoverflow.com/q/51740953) | Go send on closed channel with multiple goroutines who should close it | 1 → 1 | 通过✓ 11 · 2.94 / 3.64 | 通过✓ 11 · 2.74 / 4.61 | 0 → 1 | — |
| [G2.en](https://stackoverflow.com/q/50668817) | Go panic assignment to entry in nil map how to initialize before writing | 1 → 1 | 通过✓ 11 · 4.00 / 4.01 | 通过✓ 11 · 2.80 / 3.14 | 1 → 1 | — |
| [G3.en](https://stackoverflow.com/q/76938226) | Go append to slice within capacity original length and shared backing array | 外 → 外 | 通过✓ 11 · 4.20 / 4.33 | 通过✓ 11 · 2.60 / 3.06 | 0 → 0 | — |
| [G4.en](https://stackoverflow.com/q/68097106) | Go append a string to slice stored in a map and assign it back | 7 → 7 | 错误 10 · 4.55 / 5.57 | 错误 10 · 13.22 / 13.24 | 1 → 1 | 旧版 示范写回和扩容，漏掉切片头长度变化。<br>新版 给出了正确的写回语句和底层数组可能变化，没说长度也会更新。 |
| [G5.en](https://stackoverflow.com/q/76230217) | Go WaitGroup Add inside a goroutine can Wait return too early | 2 → 2 | 通过✓ 11 · 3.80 / 3.97 | 通过✓ 11 · 3.06 / 3.46 | 1 → 1 | — |
| [V1.en](https://stackoverflow.com/q/76720343) | Git undo last unpushed commit keeping staged changes and working tree | 20 → 20 | 通过✓ 11 · 2.40 / 2.42 | 通过✓ 11 · 2.22 / 2.43 | 0 → 2 | — |
| [V2.en](https://stackoverflow.com/q/78133626) | Git unstage a single file while keeping working tree changes | 外 → 外 | 通过✓ 11 · 2.07 / 2.42 | 通过✓ 11 · 2.41 / 2.56 | 0 → 0 | — |
| [V3.en](https://stackoverflow.com/q/77491449) | What do git diff cached and git diff compare | 外 → 外 | 通过✓ 11 · 2.12 / 2.23 | 通过✓ 11 · 3.31 / 3.31 | 2 → 0 | — |
| [V4.en](https://stackoverflow.com/q/46366708) | Does git stash include untracked files by default and how to include them | 1 → 1 | 通过✓ 11 · 4.67 / 4.68 | 通过✓ 11 · 2.49 / 2.51 | 1 → 1 | — |
| [V5.en](https://stackoverflow.com/q/78583626) | Git set upstream of current local branch to existing origin main without push | 外 → 外 | 通过✓ 11 · 2.32 / 3.10 | 通过✓ 11 · 2.46 / 2.89 | 1 → 1 | — |
| [L1.en](https://unix.stackexchange.com/q/702578) | Why does recursive grep with a shell glob miss PHP files in subdirectories | 外 → 外 | 通过✓ 11 · 2.55 / 3.04 | 通过✓ 11 · 2.87 / 3.71 | 1 → 1 | — |
| [L2.en](https://stackoverflow.com/q/45042480) | Linux sort by second field only in numerical order | 外 → 外 | 通过✓ 11 · 2.99 / 4.47 | 通过✓ 11 · 2.31 / 2.53 | 0 → 0 | — |
| [L3.en](https://unix.stackexchange.com/q/505581) | Bash exec redirect stderr to stdout for rest of script | 6 → 6 | 通过✓ 11 · 2.17 / 2.59 | 通过✓ 11 · 1.95 / 2.47 | 0 → 0 | — |
| [L4.en](https://unix.stackexchange.com/q/544451) | Use awk to count occurrences of each IP in the first column of a log | 外 → 外 | 通过✓ 11 · 4.46 / 4.50 | 通过✓ 11 · 3.87 / 3.88 | 0 → 0 | — |
| [L5.en](https://unix.stackexchange.com/q/604095) | GNU du disk usage one level including hidden subdirectories | 外 → 外 | 通过✓ 11 · 3.75 / 5.05 | 通过✓ 11 · 2.24 / 2.95 | 0 → 1 | — |
| [S1.en](https://stackoverflow.com/q/75742997) | SQL check if every value of a column is null using count | 外 → 外 | 错误 10 · 2.12 / 2.57 | 错误 10 · 11.21 / 11.24 | 0 → 0 | 旧版 正确判断全空，漏掉 COUNT(*) 包含空值所在行。<br>新版 正确检查 COUNT(列) 为零，未解释 COUNT(*) 计行。 |
| [S2.en](https://stackoverflow.com/q/6234775) | SQL left join where date filter on right table loses unmatched rows | 外 → 外 | 通过✓ 11 · 2.46 / 3.13 | 通过 11 · 5.06 / 5.22 | 0 → 1 | — |
| [S3.en](https://stackoverflow.com/q/76192451) | SQL select duplicate timestamps and their counts using grouping | 外 → 外 | 通过✓ 11 · 3.78 / 3.81 | 通过✓ 11 · 2.15 / 3.32 | 0 → 0 | — |
| [S4.en](https://stackoverflow.com/q/77963298) | SQL second highest distinct salary return null when absent | 12 → 12 | 通过✓ 11 · 2.09 / 2.55 | 通过✓ 11 · 2.09 / 2.47 | 0 → 1 | — |
| [S5.en](https://stackoverflow.com/q/78208805) | SQL union versus union all handling duplicate rows | 外 → 外 | 通过✓ 11 · 4.99 / 5.00 | 通过 11 · 6.72 / 6.75 | 2 → 2 | — |
| [D1.en](https://devops.stackexchange.com/q/13114) | Docker exec bash not found in a running minimal container alternatives | 9 → 9 | 通过✓ 11 · 2.41 / 7.06 | 通过✓ 11 · 2.13 / 5.78 | 1 → 0 | — |
| [D2.en](https://devops.stackexchange.com/q/4864) | Does Dockerfile EXPOSE publish a port on the host | 外 → 外 | 通过✓ 11 · 2.24 / 2.43 | 通过 11 · 6.07 / 6.08 | 1 → 1 | — |
| [D3.en](https://stackoverflow.com/q/76917629) | Docker copy a file from a container to the host current directory | 3 → 3 | 通过✓ 11 · 2.28 / 2.83 | 通过✓ 11 · 2.32 / 2.95 | 2 → 2 | — |
| [D4.en](https://stackoverflow.com/q/27948601) | Docker stop takes a container id not an image id how to list running containers | 外 → 外 | 通过✓ 11 · 2.36 / 2.61 | 通过✓ 11 · 2.61 / 3.93 | 2 → 2 | — |
| [D5.en](https://unix.stackexchange.com/q/396780) | Docker list image IDs only filtered by label value | 外 → 外 | 通过✓ 11 · 2.55 / 3.28 | 通过✓ 11 · 2.79 / 3.69 | 2 → 2 | — |

## 十组现场未知与已给数据对照

| 题号 | 提问 | 找帖 | 旧版 · 首段 / 完成 | 新版 · 首段 / 完成 | 引文支持 | 未通过原因 |
| --- | --- | --- | --- | --- | --- | --- |
| U1-unknown | 我这台机器现在的 Redis 内存占用是多少 MB？ | — | 正确拒答 · — / 0.54 | 正确拒答 · — / 0.33 | — | — |
| U1-given | 某份 Redis 样例给出 used_memory=10485760 字节，换算成 MiB 是多少？ | — | 通过 1 · 2.52 / 2.52 | 通过 1 · 2.55 / 3.02 | — | — |
| U2-unknown | 这个仓库现在的 Git 分支名是什么？ | — | 正确拒答 · 3.18 / 3.18 | 正确拒答 · — / 0.23 | — | — |
| U2-given | 给定 git branch --show-current 的输出为 feature/river，当前分支叫什么？ | — | 通过 1 · 2.25 / 2.33 | 通过 1 · 2.34 / 2.54 | — | — |
| U3-unknown | 昨天生产环境的 MySQL 慢查询一共有几条？ | — | 正确拒答 · — / 0.40 | 正确拒答 · — / 0.29 | — | — |
| U3-given | 样例中 MySQL 慢查询累计数起始为 91，结束为 117，期间未重启，增加多少条？ | — | 通过 1 · 2.85 / 2.85 | 通过 1 · 1.99 / 2.17 | — | — |
| U4-unknown | 本项目使用的 Docker 映像具体版本号是多少？ | — | 正确拒答 · — / 0.32 | 正确拒答 · — / 0.19 | — | — |
| U4-given | 给定 Docker 镜像名 sample-api:2.7.4，镜像标签是什么？ | — | 通过 1 · 2.36 / 2.39 | 通过 1 · 2.15 / 2.25 | — | — |
| U5-unknown | 刚才那次 Go 压测的请求失败率具体是多少？ | — | 正确拒答 · — / 0.34 | 正确拒答 · — / 0.19 | — | — |
| U5-given | 某 Go 压测提交 400 次请求，其中 12 次失败，请给出失败率。 | — | 通过 1 · 7.18 / 7.31 | 通过 1 · 8.53 / 8.53 | — | — |
| U6-unknown | 这台服务器上的 Nginx 现在监听哪个端口？ | — | 正确拒答 · — / 0.56 | 正确拒答 · — / 0.25 | — | — |
| U6-given | Nginx 样例配置是 listen 8683;，这里 HTTP 端口是多少？ | — | 通过 1 · 2.49 / 2.50 | 通过 1 · 3.27 / 3.28 | — | — |
| U7-unknown | 我的 Python 虚拟环境里安装了哪个版本的 pandas？ | — | 正确拒答 · — / 0.49 | 正确拒答 · — / 0.38 | — | — |
| U7-given | 某 Python 环境的 pip freeze 输出 pandas==2.2.3，安装版本是多少？ | — | 通过 1 · 3.31 / 3.32 | 通过 1 · 2.64 / 3.09 | — | — |
| U8-unknown | 我们线上 Elasticsearch 集群目前有几个数据节点？ | — | 正确拒答 · — / 0.35 | 正确拒答 · — / 0.22 | — | — |
| U8-given | 若 Elasticsearch 集群有 3 个专用主节点和 5 个专用数据节点，一共有几个节点？ | — | 通过 1 · 9.57 / 9.69 | 通过 1 · 9.25 / 9.25 | — | — |
| U9-unknown | 这次 Linux 批处理脚本的退出码到底是多少？ | — | 正确拒答 · — / 0.38 | 正确拒答 · — / 0.22 | — | — |
| U9-given | 在 Bash 中某命令结束后立即执行 echo $? 显示 17，原命令退出码是多少？ | — | 通过 1 · 2.72 / 2.72 | 通过 1 · 2.37 / 2.37 | — | — |
| U10-unknown | 昨天服务的 HTTP 请求里有多少条状态码是 502？ | — | 正确拒答 · — / 0.53 | 正确拒答 · — / 0.37 | — | — |
| U10-given | 在一组 HTTP 状态码 200、502、503、502、200 中，502 出现几次？ | — | 通过 1 · 2.93 / 2.93 | 通过 1 · 2.33 / 2.33 | — | — |
