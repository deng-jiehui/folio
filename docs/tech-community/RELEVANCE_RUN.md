# 中文检索和标题服务的复验方法

[搜索数据](RELEVANCE.md) · [复核 API 问答](RAG_RUN.md)

## 只核分

在仓库根目录用 Python 3.12 运行以下命令。标题检索独立复算，不必启动生成服务。

```powershell
python scripts/assessment/check_results.py
python scripts/relevance/prior.py verify --api
python scripts/relevance/language_search.py verify
python scripts/rag/rag_scores.py verify
```

## 用原库建标题索引

测试站使用 [5 GiB 实验卷](SCALE.md)。若卷已就绪，直接复用，停用导入器和写入工作进程。此处命令固定本机回环地址、实验站偏移 20000 和原库计数。独立部署时按[部署说明](DEPLOY.md)配置库和模型，不要把实验站卷名或文章数套到其他库上。

```powershell
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$env:PYTHONUTF8 = '1'
$site = @{Project='xnsscale01'; Offset=20000; WebPort=5186; Offline=$true; SkipWeb=$true}
$run = Join-Path $PWD ('tmp/recheck-' + (Get-Date -AsUTC -Format 'yyyyMMdd-HHmmss'))
New-Item -ItemType Directory -Path $run | Out-Null
$index = Join-Path $run 'titles'
$sc = 'scripts/tech-community'
$env:OMP_NUM_THREADS = '4'
$env:OPENBLAS_NUM_THREADS = '1'
$env:MKL_NUM_THREADS = '4'
$env:RAYON_NUM_THREADS = '3'

./scripts/community.ps1 deps @site
./scripts/community.ps1 build @site
./scripts/scale/run.ps1 check
uv venv --python 3.10 "$run/env"
$tp = Join-Path $run 'env/Scripts/python.exe'
uv pip install --python $tp -r "$sc/requirements-retrieval.txt"
& $tp "$sc/retrieval_models.py" fetch
& $tp "$sc/retrieval_models.py" check
& $tp "$sc/build_titles.py" export --index $index --container xnsscale01-mysql-1 --expected 2086416
& $tp "$sc/build_titles.py" encode --index $index --model tmp/multilingual-e5 --threads 7 --batch 64
& $tp "$sc/title_index.py" --index $index --threads 4
& $tp scripts/relevance/ann.py --index $index --model tmp/multilingual-e5 --threads 4 --out "$run/ann.json"
```

按运行环境分开测试。`$env:XNS_BGE_DIR` 指向准备好的本地 BGE 权重和词表所在目录，如果目录不是默认位置，请使用实际路径。只做离线核分时可跳过这一组。

```powershell
$env:XNS_BGE_DIR = Join-Path $PWD 'tmp/models'
python -m unittest discover -s scripts/assessment
python -m unittest discover -s scripts/relevance
python -I -m unittest discover -s $sc -p test_release.py
python -I -m unittest discover -s $sc -p test_log_audit.py
& $tp -I -m unittest discover -s $sc -p test_embedding.py
& $tp -I -m unittest discover -s $sc -p test_multilingual.py
& $tp -I -m unittest discover -s scripts/relevance -p test_ann.py
```

1. 先核对[数据库清单](evidence/assessment/inventory.json)。新环境需下载已固定版本的公开模型。已有权重可只做 `check`。模型默认在 `tmp/multilingual-e5` 和 `tmp/multilingual-reranker`。标题数据、向量、模型和数据库不会随源码分发。
2. 导出只读公开帖的编号、修订号和标题。全量编码较慢，分块进度保存在索引目录。若编码中断，用相同快照和参数继续 `encode`。不可将另一个库的索引混入本库。建完用 `ready.json` 对照[本次记录](evidence/relevance/title-index.json)，和机器、线程、数值库有关的浮点结果及耗时可能有差异。
3. `ann.py` 逐题点积扫描全量原向量，与压缩索引召回的向量编号求交集。它只回答近似算法保留了多少原始近邻。帖子是否解题由另一次内容判读决定。评测结束后不用在每次启动时重新编码。
4. 索引为离线快照。帖子被隐藏、删除、改写后，旧条目不能绕过检索可见性和版本校验。新帖在更新快照前依靠词法检索。需要更新时在新目录重建，先停旧标题服务，再指向新目录。保留旧快照用于复验。

## 运行三条检索路径

下列步骤只启动检索服务。需要已构建的本机标题索引及多语种重排模型。

```powershell
$m = @{Directory=(Join-Path $PWD 'tmp/models'); Python=$tp}
$t = @{TitleIndex=$index; TitlePython=$tp}
./scripts/tech-community/models.ps1 titles @m @t

python scripts/relevance/prior.py restore "$run/old"
Push-Location "$run/old"
try {
    go build -buildvcs=false -o "$run/old.exe" ./cmd/api
} finally { Pop-Location }
$api = Join-Path $PWD 'tmp/xnsscale01/api.exe'
Copy-Item -LiteralPath $api -Destination "$run/new.exe"
```

下面函数只更换实验站的 API 程序，先保留 `new.exe` 副本，结束后仍使用新版。默认先跑旧版，再跑仅词法和融合版。每次启动新 API 后先测时，之后再跑完整首屏。旧版也可在这时按下一节重放问答。本轮测时与早先的内容判读是独立采集。

```powershell
function Start-RelevanceCase([string]$Name) {
    $binary = if ($Name -eq 'before') { "$run/old.exe" } else { "$run/new.exe" }
    Copy-Item -LiteralPath $binary -Destination $api -Force
    $fusion = ($Name -eq 'after')
    ./scripts/community.ps1 api @site -TitleSearch:$fusion
    python scripts/relevance/latency.py "$run/latency-$Name.json"
    python scripts/assessment/dialog.py pool "$run/pool-$Name.json"
    python scripts/relevance/compare.py transfer "$run/transfer-$Name.json"
}
Start-RelevanceCase before
./scripts/community.ps1 pause-api @site
Start-RelevanceCase lexical
./scripts/community.ps1 pause-api @site
Start-RelevanceCase after
python scripts/assessment/known.py measure bench/assessment/manifest.json --out "$run/known-after.json"
python scripts/assessment/snapshot.py "$run/pages-after.json" --repeat
```

`latency.py` 按固定乱序测试，每题紧接着重复一次，计时从发起 HTTP 请求到读取和解析完整结果，另存两次首屏编号指纹。进程刚启动不等于操作系统、数据库和 ES 缓存都清空。原始排序文件分别为[旧版](evidence/relevance/pool-fresh.json)、[词法](evidence/relevance/pool-terms.json)和[融合](evidence/relevance/pool-hybrid.json)。查询内容变化时必须重查相关性，不能强行套用旧名次或把未判读的帖子计为零分。

### 附加的并发复验

在融合程序已运行、标题服务保持不变时执行。每档重启 API，让题集排序缓存从空开始，然后对同一批 60 个含中文的问句连续跑三轮。轮内每个问句只出现一次。启动探针使用其他问句，操作系统与 ES 保持热态。各轮之间不中断或清理服务。

```powershell
foreach ($n in 1,4,12) {
    ./scripts/community.ps1 pause-api @site
    ./scripts/community.ps1 api @site -TitleSearch
    python scripts/relevance/load_quality.py $n "$run/load-$n.json"
}
```

按首屏完整编号顺序分别核对纯词法和融合参考页。不同于两条参考路径的结果单独计数，前五如果出现未判读文档，统计会提示补判。记录中的错误仍占分母。吞吐按成功请求数除以整轮墙钟时间。仅为观察质量是否受并发影响，短批次不能替代持续压测。

## 运行回答组

生成端使用 [API 控制实验](RAG_RUN.md)，不在本机加载生成权重。旧的模型输出和判读表不再作为依赖。只测检索可在此结束。

## 停止本次服务

```powershell
./scripts/community.ps1 stop @site
./scripts/tech-community/models.ps1 stop-titles @m
docker compose -p xnsscale01 -f deploy/docker-compose.yaml -f deploy/tech-community/offline.yaml -f deploy/tech-community/scale.yaml stop --timeout 35
```

只停自己启动的实验站和模型。保留独立卷、快照和测量目录，后续可直接复测。
