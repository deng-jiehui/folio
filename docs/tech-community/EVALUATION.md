# 原文选句版的验收口径与复现

本页保留先前评测结果。多轮问答使用[独立的实测记录](CHAT.md)，不能把旧版命中率、逐字引用率或时延套用于生成正文。要按旧规则比较，模型脚本使用 `-Size 1.7B`，应用使用 `-LocalModels -QuoteOnly`。逐字复现实验须使用旧归档对应的代码和当时的模型。下方 `release.py verify` 校验的是当前应用清单，旧评测数据仍对应原清单。

[结果与差距](RESULTS.md) · [离线逐题核对](REVIEW.html) · [演示](README.md) · [部署和迁移](DEPLOY.md) · [原始记录](evidence/) · [应用文件摘要](evidence/version.json)

用户问题从搜索页提交，数据和接口来自本机真实应用。评测使用自建合成技术帖和独立测试账号。程序按明确的来源与原句评分，**未经独立人工逐条复核，全部质量数字均为初评**。提交次数是同一百题在不同条件下的重复测量，不代表有同样多的独立问题。

## 哪些结果可以放在一起比较

| 资料 | 使用方式 | 留档 |
| --- | --- | --- |
| [指定演示](../../scripts/tech-community/demo.json) | 两篇自建 Linux 帖，另有九篇首页示例。只用于演示和调试 | [三次问答](evidence/showcase14/demo.json) · [浏览器检查](evidence/showcase14/showcase.json) |
| [v1](../../bench/community/corpus-v1.json) | 首套合成问题。根据早期错例改进过程序，按固定集回归理解 | [首次 HTTP](evidence/evaluation/p01-keyword-http.jsonl) · [b01](evidence/evaluation/b01-report.json) · [b02](evidence/evaluation2/b02-report.json) · [b03](evidence/evaluation3/b03-report.json) |
| [v2](../../bench/community/corpus-v2.json) | 复用 v1 的帖子和标注，重写全部提问。首轮暴露跨命令补充、观测值误答等问题 | [h01](evidence/wording/h01-report.json) · [h02](evidence/wording2/h02-report.json) · [h03](evidence/wording3/h03-report.json) |
| [v3](../../bench/community/corpus-v3.json) | 在 3cff38ee9323 构建后重写帖子和问题。a01 首次测量后分析了失分，a02 和 a03 属于同集复测 | [冻结记录](evidence/checks/acceptance-before-run.json) · [a01](evidence/acceptance/a01-report.json) · [a02](evidence/acceptance2/a02-report.json) · [a03](evidence/acceptance3/a03-report.json) |
| [v4](../../bench/community/corpus-v4.json) | 在 48ae9bec237d 构建后另写 90 篇新帖和 100 道新题，u01 首次测量后修订了程序，u02 与 u03 是同集复测 | [冻结记录](evidence/checks/holdout-before-run.json) · [u01](evidence/holdout/u01-report.json) · [u02](evidence/holdout2/u02-report.json) · [u03](evidence/holdout3/u03-report.json) |
| [v5](../../bench/community/corpus-v5.json) | 在 a2ddf68c0412 构建后独立编写。运行前仅修复 3 个前端文件，检索、模型、问答和题集保持不变。新库、90 篇新帖和 100 道新题。x01 为首测，x02 在纠正连续操作漏答后用新库复跑 | [冻结记录](evidence/checks/fresh-before-run.json) · [前端变更](evidence/checks/fresh-web-before-run.json) · [首测代码](evidence/checks/fresh-x01-version.json) · [x01](evidence/fresh/x01-report.json) · [x02](evidence/fresh2/x02-report.json) |

第五套第一次采集完成浏览器全部 16 组后，[Go 的只读排名入口拒绝了 v5](evidence/checks/fresh-rank-before.log)。该入口仅用于实验，白名单仍停在 v4。只修复 [measurement_lab_test.go](../../internal/answer/measurement_lab_test.go) 的名单并增加正反例，在原项目和原应用上续跑 `rank`、`faults`、`report`。[续跑记录](evidence/checks/fresh-rank-recovery.log)中排名、超时、停用及初评均已完成，未替换此前的浏览器逐题行。首测与 [HTTP 预试版](evidence/checks/pilot5-version.json) 只有 `internal/answer/rank.go` 和 `internal/answer/relevance.go` 两个运行文件不同。[交付版](evidence/version.json) 后续仅调整了 `web/src/styles/base.css` 的短屏注册表单。第二批仍用相同标注与评分条件，成绩作为回归。

各套均覆盖 Linux、Git、Go、容器和数据库，每个领域 16 道可答题和 4 道缺证据题，全套有 10 道双帖题。标注的 `post`、`anchor`、`answer`、`must` 和拒答理由只给校验器。来源链接存于题集供交叉核对，服务只收到问题、请求编号和可选的标签、追问。样例版本号区分环境记录，不代表命令只支持某个版本。

独立 Chromium 上下文中的页面通过同一份真实 SSE 的副本核对返回，未伪造回答。每一组记录试验用 API 文件、构建后的首页、浏览器版本、视口和题集摘要。构建目录不同会影响 Go 可执行文件的摘要。源码以 [release.py](../../scripts/tech-community/release.py) 的 148 项运行文件清单为准，不把整个压缩包的摘要当作应用版本。

## 如何判定

- 每批 16 组。关闭、关键词、混合和重排分别在并发 1 和 5 下执行。服务、模型和依赖常驻。冷组是每题在新页面第一次提交，热组在同页换请求编号再次提问。相同读者各次提交起点至少相隔 550 毫秒，间隔不计入请求耗时。关闭组只比较列表，模型调用为零。
- 以页面提交标记为零点。在浏览器动画帧检查可见元素，列表取第一篇标题，首段要求可见结论和可点击的 [1]，完成取结果状态。请求编号、回包、列表前五、渲染文案和首个链接都要相符。短答上限为 300 个字符，包含引用和风险提示。拒答、空列表、故障、超时、候选共享及模型回退单列。
- 分位数按升序的第 `ceil(n × p)` 项计算。列表、首段、完成的 P95 目标分别是 500、3000、10000 毫秒。只有正常答案参与后两项，故障不能靠缺失计时绕过验收。比较各组各自的分位数，不能相加或取平均当总体分位数。
- 前五命中按 80 道可答题计算，帖子列表前五至少出现一篇标注帖即命中。另有每种方案 100 条只读候选记录，给出首篇、前五齐全、平均倒数排名和进入选段的标注帖。它们不参与浏览器延迟计时。
- 完整正确要求所有必要判断齐全、没有额外或重复判断、请求结束正常。分母含所有可答题，包括误拒答。引用支持按已输出的关键判断逐条校验编号、正文版本、链接、行号、原句和必需文字。正确拒答要求明确告知证据不足、无段落也无来源，故障不计拒答。四项下限依次为 90%、85%、95%、95%。
- 逐题行中的 `timings` 给出检索选句、重排、权限与原文核验、模型和服务总时长。重排包含在检索计时内。`transportMS` 是资源计时减服务总时长，还包含排队、调度、代理和计时误差。完整答案缓存关闭，`shared_candidates` 只表示共享当次列表的关键词候选。
- `timeouts` 包含请求超时或模型超时。`rankingFallbacks` 为向量不可用或重排超时后的关键词回退次数，不能与失败数相加。例如[第一套 C20](REVIEW.html#b03/C20/14)的重排实际用时 67.892 ms，超过 60 ms 时限，随后按证据不足结束，未调用模型。没有可见结论和引用，不将这次拒答计入首段耗时。[原始行](evidence/evaluation3/b03-rerank-5-cold.jsonl)可按题号查找。
- 访问控制另验。ES 与 Redis 同时保留过期记录时，在检索完成、受控模型调用中、发出来源后、发出第一段后四个时点撤回。检查随后发送的段落与引用、追问和模型新增输入。已经交付的字节及授权有效时发往模型的材料无法追回，验证与网络写入之间也存在时间间隙。

[可见帧测量](../../web/bench/measure.mjs) · [判分代码](../../scripts/tech-community/judge.mjs) · [门槛计算](../../scripts/tech-community/statistics.mjs) · [真实超时和关闭](../../web/bench/failure.mjs) · [撤回探针](../../internal/answer/withdrawal_integration_test.go)

## 离线复算

在解压后的根目录用 PowerShell 7.4 以上版本运行。本节的 `python` 需要 3.12 或更新版本，另需 Node 24。原电脑的默认 Python 3.13.5 可以直接核验指纹，无须安装 Python 启动器。复算读取交付的原始行、真实绑定、题集和汇总，按字节检查两份 CSV 和 JSON。另检查 90 个帖子编号、标题、修订和索引与向量计数。首次发布的 b01 在早期调试库测得，向量计数记录晚于开始时点。其余各批先核对再发起浏览器测试。真实模型超时及停用还单独检查，发布版本另核对返回后是否保留提示且没有重复生成。历史失败仍标记未达标。可在命令后附批次名，只核对指定批次。无需启动数据库或模型。

```powershell
python -X utf8 scripts/tech-community/release.py verify
node scripts/tech-community/verify-runs.mjs
node scripts/tech-community/summary.mjs
node scripts/tech-community/verify-runs.mjs u01 u02 u03 x01 x02
node --test scripts/tech-community/*.test.mjs
```

[汇总脚本](../../scripts/tech-community/summary.mjs)还会逐组比对[复验树应用、API 与页面摘要](evidence/checks/delivery-builds.json)，检查五套回归的采样条件是否齐全，再从 14 份实测报告重新计算并逐字核对 [RESULTS.md](RESULTS.md)。只在没有该文件的新副本中使用 `node scripts/tech-community/summary.mjs --write` 创建汇总。该命令不会覆盖现存文件。

[方案对比](REVIEW.html#x02/compare/5-cold/p95) 按批次对照 4 种方案，支持切换并发数、冷热状态与 P50、P95。点击「看失分」跳转到该组第一个未通过的样本，返回键可回到原对照图。前五、完整、引用和拒答列显示实际分子与分母。候选排名另行实测。

[离线复核页](REVIEW.html) 可以点击不同批次和问题，选冷、热、并发和排序方案，比较标注与实际输出。点击“核对”可在本页展开这次引用的完整合成帖，检查高亮行和上下文。点击“查看本次请求的耗时与调用次数”可检查检索、核验、模型和传输差额。第五套 x01、x02 每题的标注下面另有[复核要点](evidence/checks/fresh-reading.json)，根据 100 道题的原文和拒答理由逐项整理，提醒检查版本、条件与必要判断。提示只绑定该题集的 SHA-256，既不输入搜索和模型，也不改变分数或代表人工签核。可以打开 [RT16 的来源争议](REVIEW.html#x01/RT16/8)对照复测。

可从 [旧版漏答的排错题](REVIEW.html#a01/LX05/4) 进入「同题对照」，直接比较相同并发和冷热条件的两次结果。浏览器地址片段会记录批次、题号、组序号，刷新和返回后仍可定位。用下列命令在全新目录生成一份复核副本并用已安装的 Chrome 做断网交互检查。再次生成需要新的输出路径。

```powershell
npm.cmd --prefix web ci --no-audit --no-fund
$env:XNS_BROWSER = 'chrome'
$folder = New-Item -Type Directory -Path ("tmp/review-" + [guid]::NewGuid().ToString('N'))
node scripts/tech-community/review.mjs "$folder/review.html"
$env:XNS_REVIEW_SHOTS = "$folder/screens"
node web/bench/review.mjs "$folder/review.html"
```

## 重新采集

依赖和模型按[部署手册](DEPLOY.md)准备。以下按已备好本机镜像的环境编写。确认实模已预热、评测端口空闲。每一套使用不同的空库、项目编号和结果目录。使用新的 PowerShell 会话，勿带演示项目的配置。等待单批命令返回再启动下一批，正常退出时仍保留命名卷。

```powershell
npm.cmd --prefix web ci --no-audit --no-fund
$run = @{Project='xnseval55'; Offset=15000; WebPort=5175; Offline=$true
         SkipWeb=$true; LocalCodes=$true; LocalModels=$true; QuoteOnly=$true}
$measure = @{Project=$run.Project; Batch='run55'; Corpus='v5'
             Evidence='tmp/bench55'; Browser='chrome'}
./scripts/community.ps1 up @run
try {
    ./scripts/tech-community/assess.ps1 run @measure
} finally {
    ./scripts/community.ps1 down @run
}
```

复跑 v1、v2、v3、v4 时分别替换编号 55 为 51、52、53、54，题集名也相应替换。真实采集会在 23080 发布帖子、逐段回查、核对索引及向量，23081 测量接口配合 5176 的页面工作。`seed`、`browser`、`rank`、`faults`、`report` 可单独运行。已有逐题文件时请换批次名。若汇总没有达标，`report.mjs` 仍会留存结果并返回 2。不要把超时或未完成采集当成达标。

## Go、前端与权限测试

以下命令用三个不同的本机环境。先在解压目录运行普通检查。前端测试依赖 npm 安装完成。集成与 Kafka 实验只能在 **全新、专用、零偏移的测试库** 上执行，原项目测试使用固定端口。先确认本机没有其他实例占用，不要连接业务数据库。

```powershell
go vet ./...
go test -tags lab -count=1 -run '^TestRankCorpus$' ./internal/answer -v
go test -race -p 1 -count=1 ./...
npm.cmd --prefix web test
npm.cmd --prefix web run build
./scripts/tech-community/restore-lab.test.ps1
./scripts/tech-community/launcher.test.ps1 -Project xnscheck51
```

```powershell
$check = @{Project='xnscheck51'; Offset=0; Offline=$true; SkipWeb=$true}
./scripts/community.ps1 deps @check
try {
    $flags=$env:GOFLAGS
    try {
        $env:GOFLAGS='-buildvcs=false -json'
        $report="tmp/$($check.Project)/go-integration.json"
        ./scripts/community.ps1 test @check | node scripts/tech-community/go-report.mjs $report
        if ($LASTEXITCODE) { throw '集成清单未通过' }
    } finally {
        $env:GOFLAGS=$flags
    }
    $env:FOLIO_INTEGRATION='1'
    $env:GIN_MODE='release'
    $rev='^(TestVersionedBodyReads|TestPrivateObjects|TestPublishedImageReferences|TestDetailCache|TestEditHTTP|TestCommunitySchemaBeforeStartup|TestWithdrawWithBothStoresDelayed|TestBudgetRateAndConcurrency|TestAccountingOnDedicatedRedisKey|TestOnlyCurrentPublicTags|TestWaiterInvalidatedBeforeDetailSigning|TestFusionWithIncompleteVectors|TestStaleIndexCannotRestoreWithdrawnBody)$'
    go test -race -count=1 -v -p 1 ./internal/answer ./internal/search ./internal/post ./internal/infra -run $rev
    $env:FOLIO_LAB='1'
    $dlq='^(TestLabDLQ|TestLabReplay|TestLabReplayCleanup|TestProcessRetriesTransientFailures|TestPublisherPreservesContractAndResendsUnconfirmed|TestPublisherSkipsLockedMessagesAndReclaimsExpiredBatch)$'
    go test -tags lab -race -count=1 -v -p 1 ./internal/messaging ./cmd/dlq -run $dlq
} finally {
    $env:FOLIO_LAB=$null
    $env:FOLIO_INTEGRATION=$null
    $env:GIN_MODE=$null
    ./scripts/community.ps1 down @check
}
```

[用例清单](evidence/checks/go-integration.json)只保留 Go 包名、顶层用例、耗时和状态，子用例只计数。`blank` 表示没有测试文件的包，和实际用例跳过分开统计。脚本检测到跳过、失败、关键集成用例缺失或数据截断时会退出并报错。只查看原始测试输出时可以直接运行 `./scripts/community.ps1 test @check`。再次生成清单请使用新项目和新路径。

[完整集成与竞争检测](evidence/checks/release-integration.log) · [版本与撤回](evidence/checks/release-withdrawal.log) · [投递和重放](evidence/checks/release-replay.log) · [构建](evidence/checks/delivery-web-build.log) · [辅助测试](evidence/checks/archive-tools.log)

在一个新的 PowerShell 会话运行下列脚本，确认 xnsdemo51 未使用。浏览器另用 5177 和 19080。启用管理员测试时，[测试文件](../../web/e2e/privacy.spec.ts)核对 Compose 项目和 MySQL 端口，仅对当次新注册账号添加临时权限，用完撤销。结束后保留卷。用例含强制错序、冲突及受控撤回，性能批次另有真实服务的超时和翻页检查。

```powershell
$ui = @{Project='xnsdemo51'; Offset=11000; WebPort=5177; Offline=$true
        LocalCodes=$true; LocalModels=$true}
./scripts/community.ps1 up @ui
try {
    $env:XNS_PROJECT=$ui.Project
    $env:XNS_API='http://127.0.0.1:19080'
    $env:XNS_WEB='http://127.0.0.1:5177'
    $env:XNS_BROWSER='chrome'
    $env:XNS_EVIDENCE='tmp/xnsdemo51/with-model'
    $env:XNS_MODERATION_TEST='1'
    $env:XNS_SHOTS=(Resolve-Path .).Path+'/tmp/xnsdemo51/screens'
    node scripts/tech-community/demo.mjs
    if ($LASTEXITCODE) { throw '模型双帖核对失败' }
    npm.cmd --prefix web run e2e
    if ($LASTEXITCODE) { throw '浏览器用例失败' }

    # 在上述隔离库保留帖子和页面，只重启 API。
    ./scripts/community.ps1 pause-api @ui
    $ui.LocalModels=$false
    $env:XNS_ANSWER_MODE='extract'
    $env:XNS_RETRIEVAL='keyword'
    $env:XNS_EMBED_URL=''
    $env:XNS_ANSWER_URL=''
    ./scripts/community.ps1 api @ui
    $env:XNS_EVIDENCE='tmp/xnsdemo51/extract'
    $env:XNS_SHOTS=(Resolve-Path .).Path+'/tmp/xnsdemo51/extract/screens'
    node scripts/tech-community/demo.mjs
    if ($LASTEXITCODE) { throw '摘录双帖核对失败' }
    $data=Get-Content -Raw "$env:XNS_EVIDENCE/demo.json" | ConvertFrom-Json
    foreach ($item in @($data.result,$data.empty,$data.follow)) {
        $last=$item.events[-1]
        if ($last.mode -ne 'extract' -or $last.timings.model_calls -ne 0 -or $last.timings.vector) {
            throw '预期纯关键词摘录'
        }
    }
    Push-Location web
    try {
        .\node_modules\.bin\playwright.cmd test e2e/community.spec.ts:10 e2e/community.spec.ts:62
        if ($LASTEXITCODE) { throw '摘录浏览器用例失败' }
    } finally {
        Pop-Location
    }
    python -X utf8 scripts/tech-community/log_audit.py xnsdemo51
} finally {
    $env:XNS_MODERATION_TEST=$null
    ./scripts/community.ps1 down @ui
}
```

[关闭模型后的三次请求](evidence/checks/extract-demo.json)包含双帖解答、数据库标签拒答和 Linux 追问。三次均没有向量和生成调用。[两个浏览器用例](evidence/checks/extract-browser.log)按行号单独运行，覆盖联想、引用往返、换词、停止和重试。这一段验证了未配置模型时仍能使用的功能。故障演练另行测试已配置模型运行中突然超时或停用。结束后关闭本次 PowerShell 会话，不沿用它的环境变量。

### 键盘与触屏

桌面端在 1366 × 768 下按 `/`、提交空白字符串、用下方向键选择联想再按 Esc 退出，最后重新选择并按回车。页面总计发出两次联想、一次列表和一次解答。演示库需包含双帖，运行脚本不改写请求。[标题联想截图](evidence/keyboard/suggest.png) · [键盘和请求记录](evidence/keyboard/keyboard.json)

在[本机演示](README.md)的双帖和首页样例就绪后，运行以下只读检查。脚本为截屏创建新目录，用 Chrome 仿真触摸设备。每个视口打开注册弹窗但不提交资料，检查按钮可见比例以及验证码按钮宽高，接着验收标签浏览、收放解答、第二处引用、返回不重问、追问及数据库标签下的拒答。原文在对应帖子第 3 行。

```powershell
$env:XNS_WEB='http://127.0.0.1:5173'
$env:XNS_BROWSER='chrome'
$env:XNS_KEYBOARD_SHOTS='tmp/keyboard-' + [guid]::NewGuid().ToString('N')
node web/bench/keyboard.mjs
$env:XNS_TOUCH_SHOTS='tmp/touch-' + [guid]::NewGuid().ToString('N')
node web/bench/touch.mjs
```

短屏 320 × 568 的注册按钮在修订前[只显示约 7.6%](evidence/touch/before.log)。[原截图](evidence/touch/320-before.png)与[修订后](evidence/touch/320-account.png)的视口相同。测试要求原始可见比例至少 99%，验证码按钮至少 88 × 40 像素。320 × 568、390 × 844 和 768 × 1024 的仿真均通过，详见[逐屏记录](evidence/touch/touch.json)和[测试脚本](../../web/bench/touch.mjs)。未接入实体手机、系统软键盘或移动网络。

[浏览器实测](evidence/checks/release-browser.log) · [运行日志检查](evidence/checks/audit-release.json) · [原版升级与回退](DEPLOY.md)

## 样例交叉检查

下列脚本运行单独写出的固定样例（第四、五套题的部分行为），绝不把用户文章、评测题或模型内容交给命令解释器。只验证各自列出的行为，不等于对全部问题完成独立人工复核。Git 在系统临时目录建合成仓库。数据库采用系统 sqlite3 和已有的 postgres:16-alpine、MySQL 8.4.10 镜像。容器测试使用本机已有的 Debian 镜像，无需连接社区库。

```powershell
./scripts/tech-community/experiment.ps1 -Image debian:bookworm-20261123-slim
$src=(Resolve-Path scripts/tech-community/holdout-linux.sh).Path
docker run --rm --network none --pull never --mount "type=bind,source=$src,target=/lab.sh,readonly" debian:bookworm-20261123-slim bash /lab.sh
./scripts/tech-community/holdout-git.ps1
go test -v -count=1 -run '^Test(GoExamples|FreshGoExamples)$' ./scripts/tech-community
./scripts/tech-community/holdout-container.ps1
./scripts/tech-community/holdout-sql.ps1
```

[文件查找实验](evidence/find-contrast.txt) · [Linux](evidence/checks/fresh-linux.log) · [Git](evidence/checks/fresh-git.log) · [Go 第四套](evidence/checks/holdout-go.log) · [Go 第五套](evidence/checks/fresh-go.log) · [容器](evidence/checks/fresh-docker.log) · [数据库](evidence/checks/fresh-sql.log)

## 核验 Markdown 手册与交付包

[六册手册](README.md#系列手册)位于 `docs/tech-community/manuals`。解压时保留相对目录，图片、源代码和原始记录即可随文打开。第三册和第六册在文首提供章节导航。

在仓库根目录使用 Python 3.12 核对标题、应用指纹、章节链接、截图和打包清单。下列检查只读取现有手册。

```powershell
$env:PYTHONUTF8 = '1'
python scripts/tech-community/documents/verify.py
python scripts/tech-community/release.py verify
python -m unittest discover -s scripts/tech-community -p test_release.py
python -m unittest discover -s scripts/tech-community -p test_log_audit.py
```

修改前五册的[生成脚本](../../scripts/tech-community/documents/)或原始记录后，可在副本中执行下列命令重新生成 Markdown。命令会更新前五册并核验全部六册。[第六册](manuals/06-大规模搜索实测.md)直接在 Markdown 中维护，合并后复测的原始记录位于 [postmerge](evidence/scale/postmerge/)。

```powershell
python scripts/tech-community/documents/generate.py
```

如需重新绘制第二册的两张时序图，按本页的离线复算步骤准备浏览器依赖，再运行 `node web/bench/diagrams.mjs`。打包时使用新文件名，以免与已有交付包或校验文件冲突。

```powershell
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss-fff'
python scripts/tech-community/release.py zip "delivery/小年书-Markdown版-$stamp.zip"
```

向量进程使用另外的 Python 3.10 环境，按部署手册安装。将 `XNS_BGE_DIR` 指向包含 ONNX、分词器的已核验权重目录，用该环境执行 `python scripts/tech-community/test_embedding.py -v`。未配置时会跳过这两项，不能据此声称验证过真实模型。
