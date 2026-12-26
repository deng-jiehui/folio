# 小年书

一个可以边读技术帖、边提问的开发者社区。用 Markdown 记录排错过程，按关键词或标签找帖子，也可以直接提问。回答中带编号的段落能跳回原帖，核对上下文后还能接着问。

[快速启动](#快速启动) · [多轮问答](#多轮问答) · [208 万篇帖子搜索实测](#搜索实测) · [代码导航](#代码导航) · [六册手册](#文档)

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

以 **go语言有什么特点** 为例，首轮解释语法、并发、标准库和工具链。接着可以问「用 channel 写个最小例子」，再问「如果任务最多只能等两秒，怎么改？」。三轮回答和示例程序的运行结果见[实测记录](docs/tech-community/CHAT.md)。

<details>
<summary>查看首轮回答和原帖引用</summary>

![Go 语言问题的实测回答，末段引用社区中关于接收方提前退出的帖子](docs/tech-community/evidence/chat/search-1440.png)

</details>

- **开启对话**。按[本地模型部署步骤](docs/tech-community/DEPLOY.md#新电脑或干净目录)准备并启动 Qwen3 和 BGE。若应用已在运行，先执行 `./scripts/community.ps1 stop @app`，再执行 `./scripts/community.ps1 up @app -LocalModels`。
- **核对来源**。模型可以用已有知识展开解释。引用编号对应已核对的帖子版本和段落，其他表述仍需自行验证。未找到合适来源时，回答可以不带引用。
- **连续追问**。页面支持停止、重试和继续提问。每次请求最多带入六轮压缩历史。刷新页面、切换账号或超过 30 分钟未续答后，需要重新开始。

应用与模型独立运行。关闭所有使用模型的应用后，可执行 `./scripts/tech-community/models.ps1 stop` 停止本地模型。

## 搜索实测

从 Stack Overflow、Ask Ubuntu 等 8 个社区的公开归档中导入 **2,086,416 个问题和 2,406,494 个回答**。每个问题及其回答组成一篇帖子，净正文共 5,368,709,825 字节，约 5 GiB。标题、署名、索引和中间文件另计。

下表测量本机 Go 搜索接口。常用词取索引合并后的复测，长尾查询使用 20,000 个不同短语。P95 表示 95% 的请求在该时间内返回。

| 查询类型 | 并发数 | 请求数 | P95 | 每秒请求数 | 失败数 |
| --- | ---: | ---: | ---: | ---: | ---: |
| [常用词](docs/tech-community/evidence/scale/postmerge/verified.json) | 20 | 3,200 | 108.4 ms | 309.3 | 0 |
| 常用词 | 40 | 3,200 | 245.3 ms | 299.0 | 0 |
| 常用词 | 60 | 3,200 | 311.7 ms | 328.9 | 0 |
| [不同短语](docs/tech-community/evidence/scale/endurance-unique.json) | 20 | 20,000 | 233.1 ms | 138.4 | 0 |

常用词并发从 20 提高到 60，吞吐量只增加约 6%，P95 接近原来的 3 倍。测试机为 Ryzen 7 9700X、32 GB 内存，数据以英文为主。结果不包含浏览器渲染或模型生成时间，也不能推断中文问句的相关性或公网延迟。

仓库提供[采集与导入脚本](scripts/scale/)、[逐次测量数据](docs/tech-community/evidence/scale/)和[研究过程](docs/tech-community/manuals/06-大规模搜索实测.md)。原始语料、数据库、索引和模型权重留在本机。复现前请阅读[磁盘需求与独立实验环境说明](docs/tech-community/SCALE.md#占用与可重复性)。

## 代码导航

小年书从 [Folio 后端](docs/tech-community/BASELINE.md)演进而来，沿用 `folio` 模块名。发布时，Go API 在同一事务中保存发布版本与待投递事件。后台进程经 Kafka 更新索引和缓存。读者查看正文、图片或引用时，API 再核对版本与访问权限。

| 模块 | 入口 | 主要职责 |
| --- | --- | --- |
| Web | [Vue 3 与 TypeScript](web/src/) | 浏览、搜索、Markdown 发帖、讨论和流式问答 |
| API | [路由](cmd/api/router.go) · [帖子](internal/post/) | Gin 接口、草稿与发布、私有对象读取 |
| 检索与问答 | [搜索](internal/search/) · [段落](internal/passage/) · [回答](internal/answer/) | 标题联想、全文搜索、原文定位、对话上下文 |
| 后台任务 | [Worker](cmd/worker/) · [消息](internal/messaging/) | 事件投递、索引更新、缓存失效和过期对象清理 |
| 本地环境 | [启动脚本](scripts/community.ps1) · [Compose](deploy/docker-compose.yaml) | MySQL、Redis、Kafka、Elasticsearch 和 MinIO |

### 开发检查

从仓库根目录执行。前端已通过 `up` 安装依赖时，可跳过 `npm ci`。以下命令不需要启动数据库或模型，完整集成测试见[复验说明](docs/tech-community/EVALUATION.md)。

```powershell
go test ./...
go vet ./...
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

前四册记录早期原文选句版本。当前问答行为和大规模检索结果分别见第五、六册。更多资料见[项目文档目录](docs/tech-community/README.md)。
