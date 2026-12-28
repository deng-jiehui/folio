# 实验与核验

先按场景选择基准。独立实验站不应与日常发帖数据混用。生成统一使用已授权的远端 API，密钥仅交给服务端进程。

- [博客扩容与 API 测量](BLOG_RUN.md)区分目标文章命中、相关内容、证据和回答的可见时间。[并发选取](BLOG_CAPACITY.md)比较不同请求节奏。[单批与补测](BLOG_SEARCH.md)保留冷热差异，[简答对照](BLOG_FOCUS.md)记录未启用的实验方案，[离线选句](BLOG_CITATIONS.md)单独核对引文。
- [5 GiB 导入与核验](SCALE.md)记录真实入库规模、正文回读和列表时间。
- [搜索质量](RELEVANCE.md)与[重跑步骤](RELEVANCE_RUN.md)使用同一题面和候选池。
- [性能复验](ASSESSMENT_RUN.md)比较高亮、连接池和缓存配置，保留请求失败及空结果。
- [RAG 复测](RAG.md)给出正文、资料覆盖和引文支持的不同分母。[逐题判读](RAG_CASES.md)保留退步和失败原因。
- [API 启动与程序隔离](RAG_RUN.md)包含所需命令、凭据边界和回归步骤。

## 离线复算

```powershell
python scripts/assessment/check_results.py
python scripts/relevance/language_search.py verify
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
python scripts/tech-community/release.py verify
```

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

### 仅检查摘录链路

不连接生成服务时，可在隔离站使用 `XNS_ANSWER_MODE=extract` 和 `XNS_RETRIEVAL=keyword`。先启动本机依赖和 API，运行 [双帖验证](../../scripts/tech-community/demo.mjs) 回查原句、标签过滤、追问和来源。含生成的实测统一使用授权 API。

[关闭模型后的三次请求](evidence/checks/extract-demo.json)包含双帖解答、数据库标签拒答和 Linux 追问。三次均没有向量和生成调用。[两个浏览器用例](evidence/checks/extract-browser.log)按行号单独运行，覆盖联想、引用往返、换词、停止和重试。这一段验证了未配置模型时仍能使用的功能。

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
