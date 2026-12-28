# 复核点点的 API 检索增强实验

[结论和限制](RAG.md) · [逐题结果](RAG_CASES.md) · [事先约定的比较方法](../../bench/rag/PROTOCOL.md) · [原题和标注](../../bench/assessment/) · [实验脚本](../../scripts/rag/)

## 只复算已保存的结果

在仓库根目录使用 PowerShell 7 和 Python 3.12。这份报告固定保留当时的程序与数据版本。后续源码变化由[增量差异](../../bench/blog/pre-blog.json)还原，复算不读取本机生成评测。这里的 `python` 指向 3.12。此组命令不启动模型或数据库，不编译或执行模型写的代码。核验的是已交付的数据、判断和复算过程。重新生成答案需要后面的本机搜索服务和获授权的外部生成 API。

```powershell
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$env:PYTHONUTF8 = '1'
$env:PYTHONDONTWRITEBYTECODE = '1'
python scripts/tech-community/release.py verify
python scripts/relevance/prior.py verify --api
python scripts/relevance/prior.py verify --relevance
python scripts/relevance/prior.py verify
python scripts/relevance/language_search.py verify
python scripts/rag/rag_ratings.py check
python scripts/rag/rag_scores.py verify
python scripts/rag/rag_counter.py verify
python scripts/rag/rag_cases.py --check
python -m unittest discover -s scripts/rag
```

- [两次构建的摘要](evidence/rag/build.json)分别对应[上版 196 份文件](evidence/relevance-version.json)和[本版 202 份文件](evidence/rag-version.json)。实验开始时的工作区包含上一轮在本机完成的升级。不能直接把 Git 分支的最后一次提交当作这次的对照组。
- [分组初版](evidence/rag-stage-version.json)是中间版本。它保留在 [phase1](evidence/rag/phase1/)，读者可通过[展示规则的反向差异](../../bench/rag/phase1/reverse.json)核验当时的代码。初版的列表检测另存于 [list-phase1](evidence/rag/list-phase1/)。最终版和初版使用的候选组逐题相同，在线接口的有序摘要均匹配。
- [应用反向差异](../../bench/rag/previous.json)只存还原上版所需的变化。源码差异先校验当前文件，再恢复旧内容并检查原始摘要。
- 复核程序按题号、实际输入和结束状态重建判读表。主测核查原来 185 个位置的题序、对话轮次、引用次数和段落。等义问法和补充题有各自的校验。所有参与本次估计的失败留在分母里。另有一组直接生成对照用来说明资料的影响，不与线上问答相加。
- 生成服务存在波动。新跑一轮时，先比较程序、模型和列表，再检查回答和评分。不同构建路径、工具链或硬件有可能改变文件摘要或生成结果。勿把新记录覆盖到这里作为复验。

## 从两份程序开始

准备 Go 和 Docker Desktop，按[部署手册](DEPLOY.md)配置本机服务。在原库复跑须保留 [5 GiB 数据](SCALE.md)、2,086,416 篇可见帖子和[同一标题索引](RELEVANCE_RUN.md#用原库建标题索引)。索引对应当前数据库的帖子编号及版本，不能混用另一个站点的文件。正文向量数量为零。对照期间不启动写入任务，不发布、编辑或下架帖子。

以下目录均为示例。第一次运行时让 `$work` 指向全新的工作目录。将标题索引和 Python 解释器路径换成本机已配置的位置。模型文件不随源码交付。已有模型无需再次下载。

```powershell
$work = Join-Path $PWD 'tmp/rag-retest'
$build = Join-Path $work 'build'
$site = @{Project='xnsscale01';Offset=20000;WebPort=5186;Offline=$true;SkipWeb=$true}
$model = @{Directory=(Join-Path $env:TEMP 'xns-models-01a2');Python='python'}
$t = @{TitleIndex=(Join-Path $PWD 'tmp/relevance-01/titles');TitlePython=(Join-Path $PWD 'tmp/xns-titles-env/Scripts/python.exe')}
$py = (Get-Command python -CommandType Application | Select-Object -First 1).Source
python scripts/rag/rag_build.py $build
./scripts/community.ps1 deps @site
./scripts/tech-community/models.ps1 titles @model @t
```

[构建脚本](../../scripts/rag/rag_build.py)在新目录写出 `control.exe` 和 `after.exe`。旧版通过 Go 构建时的文件映射读取改动前的 6 份文件，编译时忽略本次新增的 6 份文件。源文件和用户的 Git 暂存区保持不变。在实测机器的原有路径上，重建的旧程序与上轮运行的二进制摘要完全相同。本轮两版均在切换和采集时核对可执行文件摘要。`control-build.json` 含本机路径，不放入公开记录。

[采集入口](../../scripts/rag/measure.ps1)只切换独立实验站 `tmp/xnsscale01/api.exe`，核对源程序、目标文件和运行时摘要。首次使用时，若该站使用了其他版本，先用项目命令暂停该站 API 并单独保管原来的可执行文件。切换前检查 28080 端口的归属。勿对正式站点操作。

## 搜索列表和问答

先测列表，每轮有 25 条迁移查询、120 条对齐问法、3,000 条指定帖子查询。`repeat` 单独完整复查 3,000 条。初次结果和重测各记一份。`connections` 再使用四个长连接分组复查，不自动重试。排序一致要求每个位置的结果页编号及次序相同。指定帖子查询按原脚本对完整编号序列取摘要，还要核对返回条数与名次。

```powershell
$common = @{Build=$build;Python=$py}
foreach ($arm in 'control','after') {
    ./scripts/rag/measure.ps1 @common -Mode lists -Arm $arm -Work "$work/list-$arm"
}
foreach ($arm in 'control','after') {
    ./scripts/rag/measure.ps1 @common -Mode repeat -Arm $arm -Work "$work/repeat-$arm"
}
foreach ($arm in 'control','after') {
    ./scripts/rag/measure.ps1 @common -Mode connections -Arm $arm -Work "$work/connections-$arm"
}
```

两个版本依次访问 28080 的正式问答接口。启动本地标题服务即可，不启动本机的文本生成和 BGE 服务。标题索引和交叉编码器在 18452 执行召回与重排。全文向量数为零，未引入新的向量路径。每道首轮题的列表和问答并发发起，使用同一请求号。追问传回服务生成的凭据，不写入实验资料。

在获准使用的 API 上选择同一个模型。以下基址需要填到 `/v1` 为止，只用 HTTPS，密钥由终端无回显读取。调用会产生远端用量，发送的是基准题、必要对话历史和摘录，不能用私有帖子替换这份公开实验库。程序只向指定端点发送请求，不跟随重定向。不要把密钥写进命令行、仓库、截图或报告。

```powershell
$base = Read-Host '已授权的 API 基址'
foreach ($arm in 'control','after') {
    & $py scripts/rag/rag_remote.py --base $base --build $build --work "$work/$arm" --index $t.TitleIndex --arm $arm
}
```

[采集程序](../../scripts/rag/rag_remote.py)先核对应用构建、标题索引、生成端和模型名。固定 `gpt-6.1-terra`、温度 0、top_p 0.85，使用流式 Chat Completions 接口。远端使用接口的默认推理设置。保留应用按问题类型分配的输出上限、25 秒模型等待、28 秒总时限和单次生成。仅在本次隔离进程内将日累计上限设为 5,000,000，避免其他测试消耗影响采集。

一次完整运行包括 90 条首屏核对、185 个原位置、60 个等义问法和 18 个补充问题，每版共 263 个问答位置。会话间最多并行 6 个，单个会话内依次追问。相邻问答启动至少错开 1.05 秒，给本机重排留出时间。按题组保存原始顺序。连续两次生成异常即暂停采集。采集器现也在首次额度拒绝后停止发起新请求。保留现场且不按题挑选结果。

本次最终版的前 185 个位置已全部完成，原始追加 78 题遇到日预扣上限。[首次记录](evidence/rag/after/)有独立的[全量判读](../../bench/rag/after/first-extra.json)。在不清空 Redis 计数的情况下，针对同一版程序，以全新目录独立重跑完整 78 题。下面的命令只用于这种情况，不能替换主测 185 条数据。`--extensions` 在该实验进程内把上限设为 6,000,000。原文件保留，新一批单独计分。

```powershell
& $py scripts/rag/rag_remote.py --base $base --build $build --work "$work/after-extra" --index $t.TitleIndex --arm after --extensions
```

`activity.json` 保存每个问答位置的起止单调时钟读数。峰值按请求区间重叠计算，包括首屏查询和引文核对。一次问答至多调用一次生成服务。采集器和应用的并发上限都设为 6，不能把这个峰值当作供应方的内部并发或整机负载。

## 核对模型收到的资料

以下命令用于还原同一排序下的候选，依赖本机 29200 和 18452。两个测试仅在 `lab` 构建标签和指定输出路径同时具备时运行。输出包含中间候选，留在临时目录。命令使用原有 90 条首屏编号，若此次首屏与原判读池不同，需要先重新检查排序与候选池。

```powershell
$env:XNS_BODY_DEBUG = "$work/body.jsonl"
go test -tags lab -count=1 -timeout 7m -run '^TestBodyReplay$' ./internal/search
$env:XNS_RAG_BODY = $env:XNS_BODY_DEBUG
$env:XNS_RAG_DEBUG = "$work/full.jsonl"
go test -tags lab -count=1 -timeout 7m -run '^TestRAGReplay$' ./internal/answer
Remove-Item -LiteralPath Env:XNS_RAG_BODY
$env:XNS_RAG_DEBUG = "$work/primary.jsonl"
go test -tags lab -count=1 -timeout 7m -run '^TestRAGReplay$' ./internal/answer
Remove-Item -LiteralPath Env:XNS_BODY_DEBUG
Remove-Item -LiteralPath Env:XNS_RAG_DEBUG
python scripts/rag/rag_trace.py "$work/after" "$work/full.jsonl" --primary "$work/primary.jsonl"
python scripts/rag/rag_ratings.py blind --root $work --output "$work/blind.json"
```

[回放核验](../../scripts/rag/rag_trace.py)按实际补查状态选取路径。每个位置必须与接口给出的组号、话题、帖子、版次、锚点、分节和短句构成的有序摘要完全一致。回放不能凭相似度补齐丢失的证据。展示的组还要与问答来源逐项匹配，只允许在同组内跳过不充分的段落，不能重复、换序或跨组。离线检查索引可见性与正文归属，在线应用另查主库和原始对象。发布文件只保留经核验的入选短句和相应署名。原始帖子和全文候选不打包。

## 标注和程序题

在新工作目录为新测量准备独立的判读目录。`blind.json` 将需新增判读的正文和带引文的回答分开，并隐藏运行版本、顺序和用时。按题号查看[原始两项标准](../../bench/assessment/topics.json)。逐项判读，不允许从是否命中关键词或模型调用成功推算回答正确。

| 表 | 记录内容 |
| --- | --- |
| [新增正文](../../bench/rag/answers.json) | 同题面和相同可见结果的摘要作键。`+` 为满足，`-` 为漏答，`x` 为答错。另记错误类型和理由。 |
| [新增引文](../../bench/rag/citations.json) | 正文与有序引用的联合摘要作键。每段按不支持、相关但不足、直接支持各记 0、1、2。 |
| [证据要点](../../bench/rag/segments.json) | 同一意图、帖子、版本、锚点、分节和原句只判一次。两位 0 或 1 表示对两项要点的支持，按位置取并集。 |
| 每组的 `judgments.json` 与 `extra.json` | 由已复核的正文和引用合成。前者包含主要问答及多轮，后者包含对齐问法和补充题。 |

生成程序不能直接在宿主机执行。人工审阅后，按 Python 提取函数或 Go 代码块原文的 SHA-256 建立 `reviewed.json`，只纳入已核对的程序。沿用[原始的程序检查](../../scripts/assessment/sandbox.py)和[示例检查](../../scripts/relevance/examples.py)。若第一道语法白名单拒绝了安全函数，可再按[独立复查规则](../../scripts/relevance/function_review.py)写 `function-review.json`，分开记录补测结果。规则未经放宽，主成绩保留原判。

```powershell
$book = Join-Path $work 'marks'
python scripts/rag/rag_ratings.py assemble --root $work --book $book
foreach ($arm in 'control','after') {
    $dir = "$work/$arm"
    $review = "$book/$arm/reviewed.json"
    python scripts/assessment/sandbox.py "$dir/code.json" "$dir/execution.json" --review $review
    python scripts/relevance/examples.py $dir $review
    python -c "import sys,pathlib;sys.path.insert(0,'scripts/rag');import rag_trace, function_review;function_review.inspect_batch('$arm',execute=True,proof_root=pathlib.Path(sys.argv[1]),book_root=pathlib.Path(sys.argv[2]))" $work $book
}
```

C1 的两份程序都使用了 `dict.fromkeys`，未进入原始和补充语法白名单。再次人工逐字检查后，只针对完全相同的这一个短函数隔离执行。该结果仅在旁证内展示，主成绩不变。详见[额外执行记录](evidence/rag/checks/)。

## 固定指令的中文对照

这一组不经过应用的流式后处理，使用相同远端模型和固定的直连提示，比较上轮实测的旧版中文简问摘录与选定的新版本回放摘录。30 个意图各生成两次，全部在切换 API 后重新采集。不加话题提示或人工参考答案。每题只替换资料栏，即使两边都未选到资料也实际发起两次请求。

```powershell
python -c "import sys;sys.path.insert(0,'scripts/rag');from rag_trace import Path,candidates,save;save(Path(sys.argv[2]),{k:v for k,v in candidates(Path(sys.argv[1])).items() if k.endswith('-zh.1')})" "$work/full.jsonl" "$work/context-input.json"
python scripts/rag/rag_ablate.py "$work/context" "$work/context-input.json" --base $base
python scripts/rag/rag_counter.py blind --input "$work/context-input.json" --answers "$work/context/answers.json" --out "$work/blind-context.json"
```

直接生成设置温度 0、top_p 0.85、最大 1,664 个输出 token，等待 60 秒。同时最多 6 条。只保存完成状态、使用量和可见正文。按 20261227 打散资料出现先后，15 题先用旧资料、15 题先用新资料，每题两次请求依次执行。使用与正式问答相同的判准，时间与正文指标分开报告。

## 软件回归检查

本轮在原工作树和独立的源码复验树分别执行首节核分以及上一轮评测核验，两次输出逐字节一致。原仓库的 RAG、历史检索和评测工具测试分别为 28、93、69 个，全部通过。无 `.git` 的独立副本跳过 4 个依赖历史提交的评测测试，这 4 个在原仓库已运行。Go 普通测试有 23 个包运行通过，另验证了四个涉及变更的包的竞态检查、正常与 `lab` 构建的静态分析。未启动会写入数据的整站集成测试。`golangci-lint` 全量检查仍有 35 条基线告警，按所在文件、规则和消息核对没有新增。

```powershell
go test -buildvcs=false -count=1 ./...
go vet -buildvcs=false ./...
go vet -buildvcs=false -tags lab ./internal/answer ./internal/search
go test -buildvcs=false -race -count=1 ./internal/intent ./internal/search ./internal/semantic ./internal/answer
python -m unittest discover -s scripts/rag
python -m unittest discover -s scripts/relevance
python -m unittest discover -s scripts/assessment
```

两版第三轮 Go 代码的超时分支另用临时副本复验。先按照 `reviewed.json` 验证原始程序，在唯一向通道发送的语句前插入一行 `time.Sleep(2 * time.Second)`。人工核对变体及摘要后，按[已有隔离执行方法](RELEVANCE_RUN.md#给第三轮-go-示例制造一次超时)运行，两版均打印 `等待超时`。[原文件与临时副本摘要](evidence/rag/checks/timeout.json)

## 收尾

重新采集用自己的目录保存。核验本次发布的结果请执行首节命令。复制到独立复验树做其他实验时，保留原始版本和判读，勿以同名文件混用不同批次。关闭本次专用的 API 和模型服务，停止实验站容器，保留命名卷。

```powershell
./scripts/community.ps1 pause-api @site
./scripts/tech-community/models.ps1 stop @model
docker compose -p xnsscale01 -f deploy/docker-compose.yaml -f deploy/tech-community/offline.yaml -f deploy/tech-community/scale.yaml stop
```
