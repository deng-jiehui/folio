# 博客扩容实验复验手册

[生成并发选取与歧义题复核](BLOG_CAPACITY.md) · [题集与统计约定](../../bench/blog/PROTOCOL.md) · [逐题来源和两个判分依据](../../bench/blog/recent.json) · [采集、建库与评分代码](../../scripts/blog/) · [首轮及共用证据](evidence/blog/) · [复测证据](evidence/blog-final/)

## 只复核现有结果

在仓库根目录使用 Python 3.12。无需密钥、数据库或本机生成模型。逐行核对搜索结果顺序、目标名次、同题配对、版本摘要、引用判读、问答用时和并发轨迹。未分发博客全文，因此不联网时不能重新读取原站或重放原文校验。

```powershell
python scripts/blog/report.py verify
python scripts/blog/focus_eval.py verify
python scripts/blog/service_levels.py verify
python scripts/blog/citation_eval.py verify
python scripts/relevance/prior.py verify --rank
python scripts/blog/by_question.py --root docs/tech-community/evidence/blog-focus --check
python scripts/blog/by_question.py --check
python scripts/blog/by_question.py --root docs/tech-community/evidence/blog --check
python scripts/relevance/prior.py verify --blog-stage
python scripts/relevance/prior.py verify --api
python scripts/rag/rag_scores.py verify
python scripts/tech-community/documents/verify.py
python scripts/tech-community/release.py verify
```

默认依次校验[首轮](BLOG_FIRST_CASES.md)和[复测](BLOG_CASES.md)。两轮均以扩容前的 API 版本为基线，分别配对测量，不能把首轮旧版的计时与复测新版的计时拼成一轮。复测沿用同一数据清单、标题索引和开发试验。问答、计时、候选池及指标则分目录保存。仅检查某轮可在 `report.py verify` 后加 `--root` 和该轮的证据目录。

## 数据边界

- 本轮用独立 Compose 项目 `xnsscaleblog`。原 5 GiB 站 `xnsscale01` 保留，两个站使用相同端口偏移，不能同时占用端口。建库、加载索引与测量分开执行。所有端点均绑定本机回环。复跑使用新目录，不复用旧输出路径。
- 来源限 [DEV 公开订阅](https://dev.to/feed)、[博客园主站站点地图](https://www.cnblogs.com/sitemap.xml) 和 [开源中国写作域名](https://my.oschina.net/llms.txt)。每个源先读本域访问规则，见 [DEV](https://dev.to/robots.txt)、[博客园](https://www.cnblogs.com/robots.txt)、[开源中国](https://my.oschina.net/robots.txt)。按站限速，不带登录状态，不跟随跳转。遇到访问禁止即停，限流则等待后再试。博客园订阅跳转的目标域名不参与采集。
- DEV 从 [Forem 公开文章列表](https://developers.forem.com/api/v0) 和[公开站点地图](https://dev.to/sitemap-index.xml)发现作者，再从作者订阅取正文。文章列表按近 90 天、30 天各最多 30 页发现作者。后续又加入近 7 天 5 页和 180 天 30 页，每页最多 1,000 条元数据，另外从 30 个开发主题各取最多两页，再为移动开发、系统语言、测试和数据工程等 24 个细分主题各取一页发现作者。按已抓到的至少 9,500 字节且含代码的 DEV 文章标签，补充 32 个主题的首个公开列表。从公开地图索引列出的 251 份文章地图中发现同一作者的多篇不同技术文章时，优先处理对应订阅。该批先处理其中的 20 份，再加入 80 份，最后补充剩余 151 份。地图日期只作发现线索。阅读时长、发表密度和技术特征不计入净字节。开源中国按站点公布的 Markdown 入口读取，记录标准文章地址。正文中的脚本不执行，外链不跟随，过滤个人联系信息、疑似凭据、推广、提示注入、无效时间和非技术内容。抽样发现软文之后新增了筛选。没有至少 24 个字符的代码段时，需要标题含具体工程术语且正文至少命中两次，或正文至少出现四次且涉及至少两种工程术语。普通的「AI」或「开发」不能单独满足条件。规则仍可能漏过广告或误排短文。
- 发表时间按 UTC 统一，只接收 2026-07-01 00:00 至 2026-12-27 09:00 的记录。先去重 URL 与忽略大小写、空白的正文。跨源按新到旧过滤同标题、同正文和段落高度重合的镜像。长段落取排序后的前 12 个指纹，至少 6 段且 80% 命中同一篇已选文章即跳过。该规则不能识别所有改写或翻译。
- 净字节只加总 UTF-8 段落和代码，扣除标记与署名。额外记录脱敏占位符的字节数。采集缓存、原始 JSONL、MySQL、ES、对象包、可执行程序与模型索引仅在本机，不提交语料库，也不用于训练。外部生成服务只收到题面和应用筛选、脱敏、核验过的有限片段。版权以原站为准。
- 重新抓取会遇到作者修订、下架、订阅翻页或排序变化。要复现相同数据，使用保留的 `blogs.jsonl`、元数据、原 25 份问答分片和对应的标题索引。重新抓取属于新实验，应先检查题源是否仍存在。

## 可选的重新采集

在 Windows PowerShell 7 中设置工作目录。示例中的 Python 3.12 环境用于采集和评分，标题索引使用单独的 Python 3.10 环境。原问答分片的准备步骤见[大库手册](SCALE.md#本机复现)。

```powershell
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$env:PYTHONUTF8 = '1'
$env:NO_PROXY = 'localhost,127.0.0.1,::1'
$env:GOMAXPROCS = '4'
$env:OMP_NUM_THREADS = '4'
$env:MKL_NUM_THREADS = '4'
$env:OPENBLAS_NUM_THREADS = '1'
$env:RAYON_NUM_THREADS = '3'
$run = Join-Path $PWD ('tmp/blog-' + (Get-Date -AsUTC -Format 'yyyyMMdd-HHmmss'))
New-Item -ItemType Directory -Path $run | Out-Null
$site = @{Project='xnsscaleblog'; Offset=20000; WebPort=5187; Offline=$true; SkipWeb=$true}
$sc = 'scripts/tech-community'
$idx = Join-Path $run 'titles'
$source = Join-Path $run 'blogs.jsonl'
$store = Join-Path $run 'store'
uv venv --python 3.12 "$run/py"
$py = Join-Path $run 'py/Scripts/python.exe'
uv pip install --python $py -r scripts/blog/requirements.txt
& $py -m unittest discover -s scripts/blog
```

三个来源各用独立 SQLite 文件，支持并行。以下是每路上限。实际运行时根据合并净量提前结束，不需要把每路上限都跑完。向相应目录写入 `dev.stop`、`cn.stop` 或 `osc.stop` 时，采集器会在当前请求批次结束后停止。续抓时移走相应停止标记即可继续，避免同时运行同源的两个进程。开源中国一路在连续一组 50 次请求没有新增合格文章后主动结束，保留此前的 3,920 篇待合并过滤。第一次探索额外读了几份公开作者列表和站点地图，本地副本可用 `--import-list` 和 `--map-file` 提供。正式去重时只统计文章，列表和地图不计入净字节。

```powershell
& $py scripts/blog/collect_blogs.py dev $store --workers 3 --interval 1.22 --target 1110000000 --tech-sections
& $py scripts/blog/collect_blogs.py cn $store --workers 1 --interval 1.08 --target 490000000
& $py scripts/blog/collect_blogs.py osc $store --workers 1 --interval 1.28 --target 345000000
& $py scripts/blog/freeze.py $store --target 1087000000
& $py scripts/blog/freeze.py $store --target 1087000000 --out $source
$meta = Get-Content -Raw "$source.meta.json" | ConvertFrom-Json
if ($meta.without_placeholders -lt 1GB) { throw '剔除占位符后净量不足' }
```

## 导入与逐包核验

以下从新实验卷开始。已有这次完整导入的卷时，只需启动依赖并核对 `-check`，不要对其他数据卷执行导入。整库导入器检查项目名、容器端口、已完成批次和已提交摘要。博客写入前先读完冻结文件验摘要、时间顺序、来源地址和重复项，再分包追加。中断后使用同一份文件续跑。问答保持原来的版权注记，博客独立标注原作者、发表日与来源。

```powershell
./scripts/community.ps1 up @site
./scripts/community.ps1 pause-worker @site
./scripts/community.ps1 pause-api @site
go build -buildvcs=false -p 2 -o "$run/loader.exe" ./scripts/scale/loader
& "$run/loader.exe" -project $site.Project -end 25 -jobs 2 > "$run/base-load.json"
& "$run/loader.exe" -project $site.Project -blogs $source > "$run/load.json"
& "$run/loader.exe" -project $site.Project -check > "$run/check.json"
& "$run/loader.exe" -project $site.Project -audit > "$run/audit.json"
```

## 标题索引和近似误差

原快照中的 2,086,416 份 ID、修订、标题、标签必须和新快照的前缀完全一致才复用向量。旧文件字节长度、编码参数、版本表与原向量摘要不匹配时，使用空的新目录完整编码。不能靠文件名或条数猜测行号。下列 `$old` 路径直接对应本次机器上的 5 GiB 索引。具有同一原快照的机器可以调整路径，首次建库也可以跳过复用。续算脚本的日志使用累计行数计算进度，不能当作本轮每秒编码的新增条数。新增速度用 120,776 除以新进度文件里的实际编码秒数。

```powershell
uv venv --python 3.10 "$run/tp"
$tp = Join-Path $run 'tp/Scripts/python.exe'
uv pip install --python $tp -r "$sc/requirements-retrieval.txt"
& $tp "$sc/retrieval_models.py" check
$count = 2086416 + $meta.posts
& $tp "$sc/build_titles.py" export --index $idx --container xnsscaleblog-mysql-1 --expected $count
$old = 'tmp/relevance-01/titles'
if (Test-Path "$old/vectors.f32") {
    & $py scripts/blog/extend_titles.py --old $old --new $idx --vector-sha d8c7974f9df81a9bd805f57aef72f19fbbb97e832d9b9d16de334f2e736410cf
}
& $tp "$sc/build_titles.py" encode --index $idx --model tmp/multilingual-e5 --threads 7 --batch 64
& $tp "$sc/title_index.py" --index $idx --threads 4
& $tp scripts/relevance/ann.py --index $idx --model tmp/multilingual-e5 --threads 4 --blogs bench/blog/recent.json --out "$run/ann.json"
& $tp scripts/blog/probe_width.py --index $idx --model tmp/multilingual-e5 --ann "$run/ann.json" --out "$run/widths.json"
```

标题服务只做 E5 编码、近邻搜索和 mMARCO 重排。若未部署两套检索权重，可先按[标题索引手册](RELEVANCE_RUN.md#用原库建标题索引)下载并验证。ANN 比较相同原始问句向量的全量精确前 20 与索引的前 20、前 64，衡量向量近似的损失，不能作为用户问题命中率。

## 两版应用与在线评测

比较程序从上轮应用清单和[反向差异](../../bench/blog/pre-blog.json)构建旧版，用 Go 构建映射隔离新增文件，不切 Git 分支。构建程序会检查当前应用清单。两个进程只在 `127.0.0.1:28080` 和 `127.0.0.1:28081` 监听，运行结束或异常退出时释放。数据和标题服务在两轮之间保持一致。首轮应用可以另外运行 `python scripts/relevance/prior.py restore tmp/blog-first-src --blog-stage` 在空目录还原。[首次差异](../../bench/blog/first-run.json)只含源码，逐文件对照[首轮版本](evidence/blog-stage-version.json)。下列构建命令默认构建基线与当前版。最后的[引文选择调整](BLOG_CITATIONS.md)发生在生成之后。要核对在线复测时的原始引用，使用 `python scripts/relevance/prior.py restore tmp/blog-ranked-src --rank` 还原当时的应用。简答对照构建程序会自动还原这一版。

```powershell
& $py scripts/blog/blog_build.py "$run/build"
./scripts/tech-community/models.ps1 titles -TitlePython $tp -TitleIndex $idx
try {
    $base = Read-Host '填写已授权的 HTTPS API 基址，结尾为 /v1'
    # 仅在确认连接的是本次实验的独占 ES 时重置其请求缓存。
    $port = docker compose -p $site.Project -f deploy/docker-compose.yaml -f deploy/tech-community/offline.yaml -f deploy/tech-community/scale.yaml port elasticsearch 9200
    if ($port.Trim() -ne '127.0.0.1:29200') { throw '检查专用实验项目和端口' }
    Invoke-RestMethod -NoProxy -Method Post -Uri 'http://127.0.0.1:29200/folio_posts_read/_cache/clear?request=true'
    & $py scripts/blog/rank_experiment.py --build "$run/build" --index $idx --source $source --out "$run/search" --tls-base $base
    & $py scripts/blog/pool_eval.py capture --pages "$run/search/paired.json" --folder "$run/pool"
    & $py scripts/blog/answers.py --build "$run/build" --index $idx --meta "$source.meta.json" --base $base --workers 20 --gap 0.50 --out "$run/rag"
    & $py scripts/blog/rate.py blind "$run/rag" --out "$run/anonymous.json"
    # 补充压力实验只访问本机，必须等在线问答结束并释放端口。
    & $py scripts/blog/repeat.py run --main "$run/search" --build "$run/build" --index $idx --source $source --out "$run/repeat"
} finally {
    ./scripts/tech-community/models.ps1 stop-titles
    ./scripts/community.ps1 down @site
}
```

API 的基址必须和上次授权域名摘要一致，密钥单独在终端无回显输入。不要把凭据写入配置文件、命令行、截图或采集结果。接口必须支持流式 Chat Completions。根据后续的[并发增补试验](../../bench/blog/CONCURRENCY.md)，正式两版合计最多 20 路，每 0.50 秒最多启动一题。生成并发上限和进程实际活跃数分开统计，常规应用的默认值不受此脚本影响。发生网络中断时先重试原站 TLS 握手，已经发出的问答不做无提示重发。若连续生成错误触发停机，保留已有记录，新一轮用新目录。生成题目每次运行上限为 292 个位置，实际请求量以 `model_calls` 总和为准。压测并发是搜索客户端数，不能解读为模型并发。每档计时窗口外取两次 [Elasticsearch 索引统计](https://www.elastic.co/docs/api/doc/elasticsearch/operation/operation-indices-stats)，利用增量核对分片缓存命中、未命中、查询与取回耗时。分片累计时间可以重叠，不等于请求端延迟。

可选参数 `--tls-base` 用于排查高并发时的外网连接。每档工作负载启动后仅对已授权的原站做一次证书校验和 TLS 握手，记录握手开始时活跃的本机请求数。此检查没有发送 HTTP 请求、模型输入或认证信息。删除该参数可只运行本地搜索。它能发现抽样时的连接异常，不能证明所有网络路径或更高并发都可靠。

## 复查 22 个选段样例与 8 对并发批次

下列命令只读最终归档，不产生 API 调用或新记录。

```powershell
$baseDir = 'docs/tech-community/evidence/blog-final'
python scripts/blog/blog_replay.py verify --out "$baseDir/replay.json"
python scripts/blog/repeat.py verify --main "$baseDir/search" --out "$baseDir/repeat"
```

[选段回放](evidence/blog-final/replay.json)记录片段的帖子、修订、锚点与原句摘要，正文只在本机留存。使用同一份冻结库和标题服务时，可在停止它们之前从项目根目录运行以下命令，用当前代码重新选段。Go 测试单独使用 `lab` 构建标签。文件路径需为绝对路径。语料和行号有变化时不能直接套用旧判读。

```powershell
$env:XNS_BLOG_REPLAY = Join-Path $run 'inspect-rank.json'
$env:XNS_BODY_DEBUG = Join-Path $run 'inspect-body.jsonl'
$env:XNS_RAG_DEBUG = Join-Path $run 'inspect-final.jsonl'
try {
    & $py scripts/blog/blog_replay.py input --out $env:XNS_BLOG_REPLAY
    go test -tags lab ./internal/search -run '^TestBodyReplay$' -count=1
    $env:XNS_RAG_BODY = $env:XNS_BODY_DEBUG
    go test -tags lab ./internal/answer -run '^TestRAGReplay$' -count=1
} finally {
    $env:XNS_BLOG_REPLAY = $env:XNS_BODY_DEBUG = $env:XNS_RAG_DEBUG = $env:XNS_RAG_BODY = $null
}
```

[八对补测约定](../../bench/blog/REPEAT.md)单独报告，不替换首轮结果。`repeat.py` 复用主实验相同的抽样程序，先核对原先 800 道压测题的顺序，再取随后的 1,280 题。每个版本每个标题只测一次。

## 独立复测简答要求

[判准](../../bench/blog/FOCUS.md)· [两版简答语句](../../bench/blog/advice.json) · [逐题得失](BLOG_FOCUS_CASES.md) · [结果](BLOG_FOCUS.md)。需要重跑时，在启动同一专用站之后、关闭标题服务之前，等其他版本都已退出再做以下测量。这段会产生新的 API 用量。只想验算已有记录时使用文首离线命令。

```powershell
& $py scripts/blog/focus_build.py "$run/focus-build"
go test -tags focus -overlay "$run/focus-build/advice-only.json" ./internal/answer -count=1
& $py scripts/blog/answers.py --build "$run/focus-build" --index $idx --meta "$source.meta.json" --base $base --workers 20 --gap 0.50 --out "$run/focus"
& $py scripts/blog/rate.py blind "$run/focus" --out "$run/focus-blind.json"
```

简答对照只改 `internal/answer/generate.go` 内三处提示文字。`focus_build.py` 使用 Go 的构建映射切换两个版本，不会修改项目文件。校验应用清单、两侧文件摘要、变更范围及旧二进制与上一轮的一致性。复测计时只和同一批的对照版比较。

## 离线回放最后的引文修订

`citation_eval.py verify` 检查的是随工程提供的引文摘要、分组、按题要点、两次选择结果和计时。要实际重放选择器，还需要原采集文件或已保存的 `recent-blocks.jsonl`。下例中的 `$source` 使用首次冻结的博客 JSONL，`$run` 为新的绝对路径目录，`$py` 是 Python 3.12。只操作本地文件，不需要启动生成、ES 或数据库。

```powershell
$selection = @{}
Get-Content -Raw -Encoding utf8 bench/blog/recent.json | ConvertFrom-Json | ForEach-Object { $selection[$_.post] = $true }
$env:XNS_BLOG_LAB_INPUT = $source
$env:XNS_BLOG_LAB_SELECTION = Join-Path $run 'selected-posts.json'
$env:XNS_BLOG_LAB_OUT = Join-Path $run 'recent-blocks.jsonl'
$env:XNS_ARTICLE_REPLAY = Join-Path $run 'article-replay.json'
$env:XNS_ARTICLE_RESULTS = Join-Path $run 'article-batches.json'
$env:XNS_ARTICLE_BATCH = '1'
try {
    $selection | ConvertTo-Json -Compress | Set-Content -Encoding utf8NoBOM $env:XNS_BLOG_LAB_SELECTION
    go test -tags lab ./scripts/scale/loader -run '^TestFrozenBlogFile$' -count=1 -timeout 20m
    & $py scripts/blog/citation_eval.py prepare --blocks $env:XNS_BLOG_LAB_OUT --out $env:XNS_ARTICLE_REPLAY
    go test -tags lab ./internal/answer -run '^TestArticleAttributionReplay$' -count=1
} finally {
    $env:XNS_BLOG_LAB_INPUT = $env:XNS_BLOG_LAB_SELECTION = $env:XNS_BLOG_LAB_OUT = $null
    $env:XNS_ARTICLE_REPLAY = $env:XNS_ARTICLE_RESULTS = $env:XNS_ARTICLE_BATCH = $null
}
```

输出的 `rows[].refs` 按旧、新选择器排列。用记录中的 `run` 和 `key` 与[原回放](evidence/blog-citations/batches.json)核对。不同机器计时会不同，不要求纳秒结果复现。原始片段和带正文的临时回放输入不得提交。

## 判读与归档

找帖补充判断见[合并候选池协议](../../bench/blog/POOL.md)。`pool/blind.json` 只保存在本机，用其中的匿名 ID 和整数等级 0、1、2 形成 `pool/decisions.json`，与模型答卷分开判读。已知目标名次的主要指标不依赖补充判断。

问答盲评表按题号、正文、模式和终止状态生成摘要，隐藏耗时和程序版本。引用另用意图和原句的 SHA-256 分组。将两个事实按题面次序记作 `00`、`01`、`10` 或 `11`，单项对照题用一位，另有实质错误时附 `!`。明确缺证且没有猜测时记录 `abstain`。系统拒答和服务故障按事件判断。错题、部分回答与主动弃答写出理由。原句判读只记录实际支持的要点。导出时只公开生成正文、引用定位与哈希、判读和计时，不复制博客原文。

```powershell
& $py scripts/blog/pool_eval.py publish --pages "$run/search/paired.json" --folder "$run/pool" --out "$run/pool.json"
& $py scripts/blog/rate.py publish "$run/rag" --ratings "$run/ratings.json" --out "$run/published-rag"
./scripts/relevance/clients.ps1 -Trace "$run/rag/activity.json"
```

同一题的回答内容、模式及终止状态完全相同时沿用原判断。同一意图同一原文片段也只判一次。新运行需要判读所有新增内容，不能把旧题号直接映射成新答案的分数。使用同一软件版本时，可将新运行的 `search`、`published-rag`（归档名 `rag`）与数据、索引、试验清单按[证据目录](evidence/blog/)结构另存，运行 `scripts/blog/report.py compute --root <新目录>`。日常复核使用 `verify` 即可。
