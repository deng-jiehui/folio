# 小年书技术问答采集和搜索验证

[完整操作与实测](../../docs/tech-community/SCALE.md) · [离线交互报告](../../docs/tech-community/SCALE-REPORT.html) · [已保存的测量记录](../../docs/tech-community/evidence/scale/)

在项目根目录用 PowerShell 7 调用 `./scripts/scale/run.ps1`。默认实验项目为 `xnsscale01`。首次运行、建立其他项目和恢复已存在的库请先看[部署步骤](../../docs/tech-community/SCALE.md#本机复现)。导入只用于独立的 `xnsscale*` 环境，不能指定线上数据库地址。

| 子命令 | 用途 |
| --- | --- |
| `collect` | 按 [25 个归档文件的清单](sources.jsonl)下载、核对字节数和 SHA-256、清洗问答，支持断点续传 |
| `load` | 按站点、原题 ID 和正文去重，写入 MySQL、私有对象存储和搜索索引，净正文目标为 5 GiB |
| `check` | 刷新索引并核对帖子、来源、批次和可见文档数量 |
| `measure` | 使用实际搜索接口测量关键词、长尾、标签、联想、中文与混合查询，同时验证详情和连续翻页 |
| `sample` | 按批次抽取 400 个标题，检查原帖能否被找回 |
| `stress` | 常用词在 20、40、60 并发下各查 3,200 次，另查 4,000 个不同短语 |
| `audit` | 逐包核对摘要、正文区间、可见性和索引正文 |
| `endurance` | 20 并发连续查询 2 万个不同短语，排除前两组的 4,320 个短语 |
| `browser` | 以真实浏览器核对列表标题首次出现在视口中的时间和原帖可读性 |

输入文件只保存到 `tmp/scale-01`，实验结果另存到 `tmp/<项目名>/runs` 的独立子目录。运行导入时不要同时运行另一条导入或校验命令。每次新测量都保留失败和空结果。`report.py` 读取交付时的历史记录，按原始样本重算和验证结果。新跑的某一阶段不会替换这份记录。

本地代码入口有 [HTTP 下载](fetch.py)、[问答清洗](prepare.py)、[同月回答归并](monthly.py)、[批量入库与回读](loader/)、[应用接口压测](bench/) 和[浏览器检查](../../web/bench/scale.mjs)。
