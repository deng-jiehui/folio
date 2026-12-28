# 结果与原始记录

| 核对内容 | 结果 | 原始数据 |
| --- | --- | --- |
| 5 GiB 问答加 1 GiB 新博客 | [数据与实验](BLOG.md) · [复验](BLOG_RUN.md) | [新库核对](evidence/blog/checked.json) |
| 126 题检索与解答 | [首轮](BLOG_FIRST_CASES.md) · [复测](BLOG_CASES.md) | [复测分项与区间](evidence/blog-final/metrics.json) |
| 40 客户端搜索 | [热点与不同标题](BLOG_SEARCH.md) | [八批补测](evidence/blog-final/repeat/summary.json) |
| 简答要求与失败成本 | [候选策略](BLOG_FOCUS.md) · [每题变动](BLOG_FOCUS_CASES.md) | [等待时间](evidence/blog-latency.json) |
| 生成后选择公开引文 | [离线回放](BLOG_CITATIONS.md) | [原文匹配](evidence/blog-citations/summary.json) · [最终集成](evidence/blog-citations/integration.json) |
| 点点并发与等待 | [端到端试跑](BLOG_CAPACITY.md) · [网络异常对照](BLOG_DEVELOPMENT.md#并发一高就会断网吗) | [生成服务直连](evidence/blog/capacity/summary.json) |
| 5 GiB 技术问答的规模与导入 | [导入和检索](SCALE.md) | [导入对账](evidence/scale/full-load.json) |
| 中文与英文问法的首屏 | [跨语言召回](RELEVANCE.md) | [判读池](evidence/relevance/pool-hybrid.json) |
| 热词与长尾查询 | [性能瓶颈](SEARCH_PERFORMANCE.md) | [分阶段测量](evidence/assessment/performance/) |
| API 生成、引用和追问 | [同题实测](RAG.md) · [逐题对照](RAG_CASES.md) | [核心统计](evidence/rag/scores.json) |
| 程序可运行性 | [Go 多轮示例](CHAT.md) | [隔离执行](evidence/rag/after/examples.json) |

完整结果仅按同一份数据、同一题面、同一生成服务及同一判准比较。对单独的搜索请求可直接复查命中编号。对生成答案还要核对事实、来源和结束状态。复算入口见[评测与核验](EVALUATION.md)。
