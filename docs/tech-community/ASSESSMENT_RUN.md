# 5 GiB 检索和性能复验

[质量指标](SEARCH_QUALITY.md) · [性能瓶颈](SEARCH_PERFORMANCE.md) · [API 逐题结果](RAG_CASES.md)

## 一、复算已保存的记录

```powershell
python scripts/assessment/check_results.py
python scripts/rag/rag_scores.py verify
```

## 二、重放查询

### 实验前提

1. 已有完整的 `xnsscale01` 独立卷以及原始采集工作目录。全新机器按[数据准备](SCALE.md)和[运行环境](DEPLOY.md)先恢复数据。5 GiB 指净正文，不含数据库、索引、模型和原始归档。已有卷无需再导入。不要让其他客户端、导入器或后台工作进程同时改动它。
2. 以下使用 Windows、Docker Desktop Linux 容器、Go 1.26.8、PowerShell 7，以及本机已准备的离线镜像。应用、MySQL、Redis、ES 对应回环端口 28080、23306、26379、29200。脚本固定检查 2,086,416 篇及相应索引。
3. 只测列表不需要生成模型。生成和引文的测试另用 [API 采集入口](RAG_RUN.md)。
4. 每次使用新的临时子目录，避免与历史文件混用。输出路径已经存在时采集器拒绝覆盖。文件名相同不代表题集相同，采集结果中保留了题集摘要。以下命令在同一个终端中依次使用。

```powershell
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$env:PYTHONUTF8 = '1'
$site = @{Project='xnsscale01'; Offset=20000; WebPort=5186; Offline=$true; SkipWeb=$true}
$run = Join-Path $PWD ('tmp/verify-' + (Get-Date -AsUTC -Format 'yyyyMMdd-HHmmss'))
New-Item -ItemType Directory -Path $run | Out-Null
./scripts/community.ps1 deps @site
./scripts/community.ps1 build @site
./scripts/scale/run.ps1 check
./scripts/community.ps1 api @site
```

实际数量应与[原始对账](evidence/assessment/inventory.json)一致。这里单独测排序，不启动生成服务。

### 查询复验

```powershell
python scripts/assessment/snapshot.py "$run/pages-after.json" --repeat
python scripts/assessment/dialog.py pool "$run/pool-after.json"
python scripts/assessment/known.py measure bench/assessment/manifest.json --out "$run/known-after.json"
python scripts/assessment/check_results.py --search "$run"
python scripts/assessment/language.py "$run/language.json"
```

`check_results.py --search` 只读新目录的三份结果，与基线 263 页、90 个问题和 3,000 个目标查询比较。新候选有变化时会报告相同项数并退出失败，需要为新候选追加标注。中文高亮统计依赖原候选前五不变。若要检查抽样过程，另用 `python scripts/assessment/known.py sample "$run/manifest.json"` 从 25 份清洗记录重新抽取，比较 `picks`。不要以新的时间戳覆盖冻结题集。

### 问答与引用

使用[API 实验记录](RAG.md)和[逐题评分](RAG_CASES.md)。各实验的题面、引用原文、程序摘要与判读按独立目录核对。

## 三、性能重测

### 准备普通和诊断构建

先完成第二节的独立卷校验、应用构建。只留该卷的五个依赖运行，停用实验站 API、后台工作进程和本机问答模型。`round.ps1` 只在 API 端口空闲时启动专用实验进程，运行后停止并恢复实验站原来的二进制。每组在 `tmp` 下用新名字，原始响应时间及未公开的长尾词也留在那里。实验过程可能占用数 GB 额外临时磁盘和较高 CPU。

`$monitor` 需能导入 psutil。本次计分使用 Python 3.12.14，监控用 Python 3.13.5 和 psutil 7.0.0。Docker 必须能读取 cgroup v2。`tmp/scale-01` 需要 `ready/001.jsonl` 到 `025.jsonl`、`unique.json`、`stress.json` 和 `endurance.json`，后两份由[长尾抽样器](../../scripts/scale/stress.py)生成。保持原始文件不变，若缺失则按[采集流程](SCALE.md)准备。历史对照只复原与本次改动对应的文件，后续版本继续改动其他服务文件时应重新核对基线。

```powershell
$monitor = 'python'
$round = './scripts/assessment/round.ps1'
foreach ($arm in 'baseline','current') {
    python scripts/assessment/instrument.py $arm "$run/vanilla-$arm"
}
foreach ($arm in 'baseline','current','totals','cache','both','nohighlight','transport','sqlidle','drain','ports','pool40') {
    python scripts/assessment/instrument.py $arm "$run/t-$arm" --trace
}
python scripts/assessment/blend.py --prepare "$run"
```

诊断 API 会把分段计时写到 `X-Lab-Us` 头，仅用于本机测试。普通构建没有此诊断头。早期探索时曾直接用当时尚未修改的源文件。当前复跑脚本统一使用 Git 内的旧文件、填空的新增文件和明确的历史空闲连接数，覆盖文件摘要可能和探索批次不同。正式 A/B 的两套构建单独固定，混合实验直接复用其 API 文件。

### 诊断和连接池对照

```powershell
& $round "$run/t-baseline" "$run/diagnosis" $monitor
& $round "$run/t-baseline" "$run/trace-one" $monitor -Levels 1 -Cycles 12
foreach ($arm in 'nohighlight','totals','cache','both','repeat2','transport','drain','ports','sqlidle') {
    $src = if ($arm -eq 'repeat2') {'baseline'} else {$arm}
    & $round "$run/t-$src" "$run/trace-$arm" $monitor -Levels 40
}
& $round "$run/t-current" "$run/trace-final" $monitor
& $round "$run/t-current" "$run/trace-final-one" $monitor -Levels 1 -Cycles 12
foreach ($label in '1a','1b','2b','2a') {
    $src = if ($label.EndsWith('a')) {'current'} else {'pool40'}
    $levels = if ($label.StartsWith('1')) {@(40,60)} else {@(60,40)}
    & $round "$run/t-$src" "$run/pool-$label" $monitor -Levels $levels
}
```

本机旧版建连较多。若端口或依赖异常，保留失败目录与错误信息，先核实实验站归属和状态。不要通过复用上一次同名样本填补失败。各对照可分开执行，正式四轮需按同一顺序重新采集。采集期间不要同时启动其他压测或测量模型。

### 四轮 A/B、持续运行和交错长尾

```powershell
$sequence = @(@(20,40,60), @(60,40,20), @(40,20,60), @(60,20,40))
foreach ($i in 1..4) {
    $order = if ($i % 2) {@('a','b')} else {@('b','a')}
    foreach ($arm in $order) {
        $src = if ($arm -eq 'a') {'baseline'} else {'current'}
        $levels = $sequence[$i - 1]
        & $round "$run/vanilla-$src" "$run/ab-$i$arm" $monitor -Section $i -Levels $levels
    }
}
& $round "$run/vanilla-current" "$run/soak" $monitor -Soak
foreach ($label in '5a','5b','6b','6a') {
    $src = if ($label.EndsWith('a')) {'baseline'} else {'current'}
    $section = [int]$label.Substring(0,1)
    & $round "$run/t-$src" "$run/split-$label" $monitor -Section $section -Interleaved
}
python scripts/assessment/performance.py --runs "$run"
```

`performance.py --runs` 从新目录读取 61 批样本，写入同目录下的 `throughput.json`。新实验的 `soak/soak.json` 在采集结束时单独校验。与代码库中既有证据比较时应看同一批的相对变化，硬件状态、依赖缓存和 Windows 调度都可能改变绝对时间。

### 加入从未在本轮输入中使用过的短语

```powershell
foreach ($i in 1..4) {
    $levels = if ($i -in 1,4) {@(50,80)} else {@(80,50)}
    $order = if ($i % 2) {@('a','b')} else {@('b','a')}
    foreach ($pct in $levels) {
        foreach ($arm in $order) {
            $src = if ($arm -eq 'a') {'baseline'} else {'current'}
            & $round "$run/blendbin-$src" "$run/blend-$i$arm-$pct" $monitor -Section $i -HotPercent $pct
        }
    }
}
python scripts/assessment/blend.py --runs "$run"
./scripts/scale/run.ps1 check
./scripts/community.ps1 stop @site
docker compose -p xnsscale01 -f deploy/docker-compose.yaml -f deploy/tech-community/offline.yaml -f deploy/tech-community/scale.yaml stop
```

`blend.py --runs` 要在同一目录完成正式四轮后执行。它校对正式组与混合组的 API 摘要、各轮执行次序、输入序列和两类 P95，生成单独的 `blend.json`。这里用 `stop` 保留已有数据卷。

## 四、代码回归

应用单测采用 `go test -buildvcs=false -count=1 ./...`。真实依赖的集成测试会写测试用户、帖子和索引，使用独立的新 Compose 项目及默认测试端口，不能指向 `xnsscale01`。先确认 3306、6379、9092、9200、9000、9001 全部空闲，新项目下没有既有资源，再按[测试说明](EVALUATION.md)运行 `scripts/community.ps1 test`。该操作开启 `FOLIO_INTEGRATION` 和 Go 竞态检测，Windows 需要可用的 C 工具链。

[片段复用单测](../../internal/search/highlight_test.go)覆盖容量、失效、并发、版本变化及 ES 出错。[真实依赖用例](../../internal/search/highlight_integration_test.go)覆盖新增帖子、切换身份、主库先撤回、修订推进和索引刷新。它与大库只读回放分别提供状态变化和真实规模下的证据。

### 数据边界

本页留存列表性能、目录快照、来源核验和搜索对照。生成实验使用独立 API 配置，不使用早期的本机回答。
