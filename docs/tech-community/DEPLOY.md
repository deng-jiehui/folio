# 隔离部署、迁移与回退

以下命令从仓库根目录的 Windows PowerShell 7.4 及以上运行（备份的二进制重定向须保留字节）。先确认项目名、端口和卷属于本次隔离环境。不要连接真实用户库。脚本只管理对应的 `xns*` 项目和在本目录登记的进程。开发配置里的示例口令不适合共享服务器。演示用验证码会在本机 API 响应中返回，严禁反向代理到公网。

## 在这台电脑继续演示

当前 `-LocalModels` 默认启用[多轮解答](CHAT.md)，仍需先启动本机模型。可加 `-QuoteOnly` 使用原文选句模式。已运行的进程不会自动重读新配置。

已建的 `xnsfinal` 演示库保留示例。先查状态，再打开 [小年书](http://127.0.0.1:5173)。[演示步骤](README.md) · [使用远端生成 API 的评测配置](RAG_RUN.md)。

```powershell
./scripts/tech-community/models.ps1 status
./scripts/community.ps1 status -Project xnsfinal -Offline
Invoke-RestMethod -NoProxy http://127.0.0.1:18080/readyz
```

如已关停，请先激活已安装向量依赖的 Python 3.10 环境，再在原工作区按下列命令启动。模型缓存只在本机临时目录存在，迁机或临时目录失效时按下节重建。

```powershell
$weights = Join-Path $env:TEMP 'xns-models-01a2'
$py = (Get-Command python -CommandType Application | Select-Object -First 1).Source
./scripts/tech-community/models.ps1 start -Directory $weights -Python $py
./scripts/community.ps1 up -Project xnsfinal -Offline -LocalModels -LocalCodes
```

按需停止。`stop` 只停应用，`down` 另停并移除该项目的容器和网络，两者保留命名卷。模型为本机各实验共享，待所有实验结束再停。

```powershell
./scripts/community.ps1 down -Project xnsfinal -Offline
./scripts/tech-community/models.ps1 stop
```

## 新电脑或干净目录

实测环境为 Windows 11 专业版 26100、PowerShell 7.6.9、Docker Engine 29.2.1 / Compose 5.0.2（Linux 容器）、Go 1.26.8、Node 24.19.0 / npm 11.17.0、OpenSSL、Chrome 159。Go 的 race 测试还需可用的 C 编译器。主机为 Ryzen 7 9700X、32 GB、RTX 5060 8151 MiB，显卡驱动 621.01。构建会读取 go.sum 和 web/package-lock.json。手册校验和打包使用 Python 3.12，向量进程实测使用 Python 3.10.20。

**可选的模型**。不装模型也可用关键词和经核对的摘录。要复测实模，先在可访问公开源的网络准备下载，安装支持 Vulkan 的显卡驱动。`fetch` 仅下载已列明的文件，按 SHA-256 核验，断点文件使用后缀 `.part`。校验失败时保留文件供检查，不能跳过校验。模型和二进制不随包再分发。

```powershell
$py310 = 'python'  # 在新电脑上使用已激活的 Python 3.10
& $py310 -m venv tmp/xns-python
$py = (Resolve-Path tmp/xns-python/Scripts/python.exe).Path
& $py -m pip install -r scripts/tech-community/requirements.txt
./scripts/tech-community/models.ps1 fetch
./scripts/tech-community/models.ps1 check
./scripts/tech-community/models.ps1 start -Python $py
```

[模型来源、摘要与脚本](../../scripts/tech-community/models.ps1)默认锁定 [Qwen3.5-4B](https://huggingface.co/Qwen/Qwen3.5-4B) 的 [Q5_K_M 文本权重](https://huggingface.co/unsloth/Qwen3.5-4B-GGUF)、llama.cpp b13368 Windows Vulkan、Xenova/bge-small-zh-v1.5 ONNX 和分词器。生成服务端口 18450，2 路并行、总上下文 16384，关闭 Web UI，先发本地预热请求。向量服务端口 18451，CPU 上取 CLS 并归一化，维度 512。两者仅监听回环。启动前已有其他服务占用这些端口时不会接管。

`fetch`、`check`、`start`、`switch` 应使用相同的 `-Directory` 与 `-Size`。默认 `4B` 指向 `3.5-4B-Think`，即 Qwen3.5-4B，开启推理，离线模式仅用于本机演示。生成质量统一通过[API 配置](RAG_RUN.md)测量。

**应用与存储**。用新的项目编号，默认端口未占用时再运行。已准备下节本地镜像时给 `$app` 加 `Offline=$true`。需要实模时取消相应注释。`up` 顺序执行依赖初始化、编译、启动和就绪检查。只有全新卷自动使用 [init.sql](../../deploy/mysql/init.sql)。

```powershell
$app = @{Project='xnsfinal4'; LocalCodes=$true}
# $app.Offline = $true
# $app.LocalModels = $true
./scripts/community.ps1 up @app
./scripts/community.ps1 status @app
Invoke-RestMethod -NoProxy http://127.0.0.1:18080/readyz
```

应用端口固定为 8080 加偏移，依赖端口同步偏移，Web 独立由 `-WebPort` 设置。以默认偏移 10000 为例，API 18080，MySQL 13306，Redis 16379，Kafka 19092，ES 19200，MinIO 19000 / 19001，Web 5173。`tmp/<项目名>/` 中的配置、密钥、日志、PID 和服务文件只属于本机。不要打包、上传或混用这些目录。Web 的 Vite preview 仅用于本机验证。

**装入自建演示内容**。本段要求 `xnsfinal数字`、默认端口、空库和已安装的 Chrome。前两篇用于指定问题，另外九篇用于浏览和讨论。示例作者及互动为脚本创建的测试数据，未使用用户资料。换机不要沿用旧库的帖子 ID。

```powershell
$env:XNS_PROJECT = $app.Project
$env:XNS_API = 'http://127.0.0.1:18080'
$env:XNS_WEB = 'http://127.0.0.1:5173'
$env:XNS_BROWSER = 'chrome'
node scripts/tech-community/demo.mjs
node web/bench/covers.mjs
node scripts/tech-community/gallery.mjs
./scripts/community.ps1 pause-worker @app
./scripts/community.ps1 worker @app
node scripts/tech-community/demo.mjs
node web/bench/showcase.mjs
```

重启 worker 使定时榜单和热门标签在演示前重算。截图默认存入 `tmp/<项目名>/screens`，再次截图须指定全新的 `$env:XNS_SHOTS`。脚本在提交后等待异步索引可查，失败时先看本项目 worker 日志与 ES 别名。`demo.mjs` 复用当前项目已登记的双帖，旧标签页不会自动重发请求。

## Docker Hub 不通时使用本机镜像

默认路径尝试拉取 [Compose 原镜像](../../deploy/docker-compose.yaml) 并为 Elasticsearch 安装 IK。本次 Docker Hub 出现 TLS 连接失败，实测采用 [离线覆盖配置](../../deploy/tech-community/offline.yaml)。`-Offline` 表示 Compose 使用已有镜像、禁止拉取。它不替代 Go 模块、npm 依赖、浏览器或模型的准备。

本机已构建 `xns-local-tools:8.19.25-4.3.1` 和 `xns-local-redis:8.2.4`。若重建，先在可信网络准备以下镜像和发行包，使用相同名称。构建脚本验证 ES、Kafka 的 SHA-512 与 IK、Redis 的 SHA-256，失败即停止。

| 文件名 | 发行包 |
| --- | --- |
| es.tgz | [Elasticsearch 8.19.25 linux-x86_64](https://artifacts.elastic.co/downloads/elasticsearch/elasticsearch-8.19.25-linux-x86_64.tar.gz) |
| ik.zip | [IK 8.19.25](https://release.infinilabs.com/analysis-ik/stable/elasticsearch-analysis-ik-8.19.25.zip) |
| kafka.tgz | [Kafka 4.3.1 Scala 2.13](https://archive.apache.org/dist/kafka/4.3.1/kafka_2.13-4.3.1.tgz) |
| redis.tgz | [Redis 8.2.4](https://download.redis.io/releases/redis-8.2.4.tar.gz) |

```powershell
docker pull debian:bookworm-20261123-slim
docker pull quay.io/pypa/manylinux2014_x86_64:2024.06.08.2
docker pull docker.m.daocloud.io/library/mysql:8.4.10
docker pull docker.m.daocloud.io/milvusdb/minio:RELEASE.2024-12-18T13-15-44Z
./scripts/build-community-deps.ps1 -Packages ./tmp/packages
```

只在构建机已有上述镜像时执行最后一行即可。脚本使用 `--network none`，Redis 采用本地无 TLS 构建，仅限本机隔离实验。MySQL、MinIO 走独立镜像，ES 和 Kafka 共用工具镜像、运行于不同容器。不要把实验端口绑定改为所有网卡。

## 中文检索和本机标题索引

双语词法检索随新版启用。即使没有模型，也能从中文问句提取英文技术词。要复现[融合搜索](RELEVANCE.md)，需按[索引步骤](RELEVANCE_RUN.md)从当前站点的公开帖构建标题索引，启动 18452 上的本机进程，再以 `-TitleSearch` 启动应用。`-LocalModels` 启用对话和原有段落模型，两个开关可分别使用。

要启用[归档问答的正文补查和分组选段](RAG.md)，需要启用对话模式和 `-TitleSearch`。评测使用[远端 API](RAG_RUN.md)，复用既有标题索引和本机重排服务，无需重新导入帖子或新增正文向量。该功能只对满足条件的首轮归档问答生效。正文补查超时仍可使用首屏，重排不可用时允许依据专业知识回答，不会让模型虚构来源编号。

下列本机生成示例仅供离线使用，不作为实验入口。已建好索引的站点在同一终端沿用 `$index`、`$tp` 和 `$m`，先确认应用已停止，再按以下方式启动。示例中的 `$site` 对应 5 GiB 搜索实验站。更换数据库时也要更换标题目录。

```powershell
./scripts/tech-community/models.ps1 start @m -Size 4B -TitleIndex $index -TitlePython $tp
Invoke-RestMethod -NoProxy http://127.0.0.1:18452/health
./scripts/community.ps1 api @site -LocalModels -TitleSearch
```

已启动问答模型时，可以单独执行 `./scripts/tech-community/models.ps1 titles @m -TitleIndex $index -TitlePython $tp`。`stop-titles` 仅停止标题进程。`stop` 会停止这个模型目录对应的托管进程。标题索引快照保留公开标题和编号，应与该库一起保管。公开状态改变后，应在新目录更新快照并重新加载，不能把 18452 当成公开 API。

## 选择解答方式和访问权限

所有开关在进程启动时读取。修改后先停本项目应用再 `start`，不必清空数据库。`-LocalModels` 显式覆盖模型相关设置，选择本机对话模式、Qwen、BGE 与重排，清空外部密钥和授权来源。不带这个开关且环境未设变量时为关键词与原文摘录。

| 配置 | 默认值与语义 |
| --- | --- |
| `XNS_ANSWER_MODE` | `chat` 多轮问答并核验引用，`extract` 经核验的原句，`model` 模型在候选中选句，`off` 停用解答并继续列帖 |
| `XNS_RETRIEVAL` | `keyword`、`hybrid` 双路融合、`rerank` 融合后小规模重排。此开关控制原有解答检索。普通列表的可选标题重排另由 `XNS_TITLE_URL` 控制，联想仍走关键词 |
| `XNS_TITLE_URL` | 默认关闭。`-TitleSearch` 使用 `http://127.0.0.1:18452` 做中文和混合问句标题重排，并为归档摘录评分。排序建议超时则首屏使用词法 |
| `XNS_EMBED_URL` | 本地使用 `http://127.0.0.1:18451/embed`。worker 写入与 API 查询需相同模型。查询限 420 ms，无向量回到关键词 |
| `XNS_ANSWER_URL`、`XNS_MODEL` | 本地分别为 `http://127.0.0.1:18450/v1/chat/completions`、`qwen3.5-4b-thinking`，启动时按本机 `/v1/models` 识别模式 |
| `XNS_PROMPT_FILE` | 常规对话使用 [chat.txt](../../internal/answer/chat.txt)，实现与改写任务使用 [program.txt](../../internal/answer/program.txt)，选句使用 [prompt.txt](../../internal/answer/prompt.txt)。自定义文件非空且至多 8192 字节，不合格则禁用本次模型地址 |
| `XNS_API_KEY`、`XNS_AUTHORIZED_ORIGIN` | 只在服务端注入。外部服务另需明确获批的 HTTPS 来源，匹配协议、主机和端口，不附路径。不应把密钥写到命令行、配置样例、浏览器或报告 |
| `XNS_ANSWER_TIMEOUT_MS`、`XNS_MODEL_TIMEOUT_MS`、`XNS_RERANK_TIMEOUT_MS` | 多轮模式为 28000、25000、60 毫秒，其他模式为 8000、2200、60 毫秒 |
| `XNS_ANSWER_CONCURRENCY`、`XNS_ANSWER_RATE` | 单进程 8 路，每位登录用户或访客地址每秒 2 次，默认突发容量 6 |
| `XNS_TOKEN_BUDGET`、`XNS_DAILY_BUDGET` | 多轮模式单请求 10000，其他模式单请求 3500，每日 100 万。用保守上界预扣，仅在本机成功取得完整用量后按规则返还差额。关闭完整答案缓存 |
| `XNS_LOCAL_CODES` | 仅 `-LocalCodes` 开启且对端为回环时返回本机验证码。反向代理也可能来自回环，对外服务必须禁用 |
| `XNS_SMTP_ADDR`、`XNS_SMTP_FROM`、`XNS_SMTP_PASSWORD` | 非演示注册由发信端指定带端口地址、邮箱、授权密码，要求隐式 TLS。缺配置时返回服务不可用，不写验证码日志 |

外部邮件、外部生成服务和真实生产部署均**未验证**。若已具备相应授权，先在专用隔离进程注入相应环境变量，去掉 `-LocalCodes` 和 `-LocalModels` 后用下面的命令恢复。只向自己控制的测试邮箱发送一次，用无敏感信息的合成帖核对引用。未获授权时继续本机方式。不得让网关记录查询原文、认证头、请求体或上传签名。

```powershell
./scripts/community.ps1 stop -Project xnsfinal4 -Offline
./scripts/community.ps1 start -Project xnsfinal4 -Offline
./scripts/community.ps1 status -Project xnsfinal4 -Offline
```

管理员权限仅来自 `community_moderators`。注册、修改个人资料不会获得权限。受信运维在隔离库核对目标账号的数字 ID 后方可维护名单。审核接口校验身份和权限，要求原因并写入 `moderation_actions`。演练和浏览器自动化使用新建测试账号，结束撤销临时授权。未授予常驻演示管理员。

## 从旧版升级与安全回退

下列脚本**只接受隔离演练**。需要此前的本地镜像，包括独立 Redis。给未使用的 `xnsbaseline数字`，要求有指定提交的 Git 副本。旧版以归档导出，保护工作区。演练目录、卷或端口冲突时换编号或停下对应实验，勿强制接管。脚本使用 23306、26379、26380、28080、29000、29001、29092、29200。

```powershell
git clone https://github.com/deng-jiehui/folio.git tmp/folio-reference
git -C tmp/folio-reference rev-parse '65514f7430aaa875a9b333a84b261aedd06d1485^{commit}'
./scripts/tech-community/upgrade-lab.ps1 -Reference tmp/folio-reference -Project xnsbaseline51
Get-Content tmp/xnsbaseline51/rehearsal.jsonl
```

1. 用原 API 通过 HTTP 发双帖并查询 100 次，记录基线。停应用、停写，确认本次测试身份及旧索引。用事务快照导出 `before.sql`。`restore-lab.ps1` 先核对 SHA-256，再把这份备份只读挂载到断网的临时 MySQL 8.4.10（内存数据目录，无对外端口）。复核两篇原帖的编号、作者、标题、公开状态、修订号及不同的对象名，确认尚无新增列。校验未通过会在迁移前停止。只交付检查结果，不带备份。`restore-objects.ps1` 另按恢复库中的两个对象名从原版私有桶导出 Markdown，和两篇样例的 UTF-8 字节核对。再把两份备份只读挂入临时断网 MinIO，按原键写入新桶，回读并逐个核对 SHA-256。两个恢复实例用完即停，后续迁移仍在原隔离卷执行。仅覆盖这两份技术帖，不涉及图片全备份、桶策略与生产恢复。
2. 执行 [migrate-community.sql](../../deploy/mysql/migrate-community.sql) 两次，加入 `posts.hidden_at`、评论、举报、名单与审计。DDL 可隐式提交，实际升级前还需在独立副本验证能恢复主库、私有对象、配置、消息和索引。执行失败先确认已完成步骤，禁止直接对旧库重跑全量建库脚本。
3. 启动新版。缺升级列时启动检查应阻止服务。worker 在读别名尚未指向 v3 时创建并回填，刷新后切换 `folio_posts_read`，增加 `visible=true` 过滤，保留 v2。对历史记录逐篇核对公开版本、原文锚点与检索结果，再验证停消费期间新发、改版、私密、删除或下架后的结果。实际场景仅在检查完成后放行读写。
4. 停止新版，在完全隔离时执行 [rollback-community.sql](../../deploy/mysql/rollback-community.sql)。该脚本只将下架且公开的记录改为私密并递增 revision，保留新增表、列和审核历史。复核 `hidden_still_public=0`。演练逐一核验仅含两篇不变公开帖的 v2，原子切换别名，启用全新空 Redis。借助原版 API **仅做只读回查**，不启动原 worker，不向外开流量。旧服务本身没有这个只读保护，实际访问必须在入口限制。旧索引有任何疑问时保持停用。不可把包含旧正文的索引或原缓存原样接回。
5. 停原 API，切回带过滤的 v3，重新验证 6 篇可见、3 篇不可见、待发事件数为零。演练已在 v3 写过撤回标记，私密隔离会保留。恢复新版业务前应再同步所有受影响记录，逐条复核下架原因与作者选择，禁止自动改回公开。演练最后停容器保留卷。

[最新检查点](evidence/upgrade-verified/rehearsal.jsonl) · [原版 HTTP](evidence/upgrade-verified/baseline.json) · [备份恢复校验](evidence/upgrade-verified/restore.json) · [回填](evidence/upgrade-verified/backfill.json) · [制造积压](evidence/upgrade-verified/enqueue.json) · [恢复](evidence/upgrade-verified/recovered.json) · [隔离回退](evidence/upgrade-verified/legacy.json) · [再前切](evidence/upgrade-verified/forward.json)

**权限边界**。升级前停发老版本的正文下载地址，隔离旧存储入口直至原签名过期。新版本只给上传签名，用户打开原文或图片时经 API 读前、读后复核。已经送出的数据和授权期间已提交给模型的证据无法追回，数据库校验与网络写入也不能原子化。[撤回测试](evidence/checks/release-withdrawal.log)说明实测时点。

## 常见故障

| 现象 | 建议检查 |
| --- | --- |
| API 不能就绪 | 查对应 `tmp/<项目>/api-*.err`、`/readyz`、依赖端口所有权及升级字段。旧库要先备份迁移 |
| 长时间查不到新帖 | 核对 worker 进程、Kafka 三个主题、outbox 的 sent_at、ES 别名和发布修订。sent_at 表示已发，仍需检查消费与检索 |
| 旧文查不到向量 | 确认写入时有 BGE。v3 已挂读别名时单纯重启不会全量重建向量。程序保留关键词候选，对不完整向量可先用 keyword。正式比测使用全新库并逐篇核对 90 份向量 |
| 问答显示降级 | 检查 18450 与 18451 的 /health、超时、Redis 预算、模型来源及提示词。恢复后点击重试，普通列表独立可用 |
| 旧链接失效 | 检查是否改版或撤回。重新搜索并定位当前版，不能把旧锚点自动套到同名新段落 |
| 默认镜像拉取失败 | 保留已有镜像和卷，在可访问的环境准备上面的备用构建。`-Offline` 不会为缺失的镜像发起新拉取 |

[复现实测与自动化测试](EVALUATION.md) · [回到入口](README.md)
