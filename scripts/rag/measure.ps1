# 只在保留的 5 GiB 独立站点做一次测量。开始前需显式准备模型和数据服务。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet('control','after')][string]$Arm,
    [Parameter(Mandatory)][ValidateSet('lists','repeat','remote','connections')][string]$Mode,
    [Parameter(Mandatory)][string]$Build,
    [Parameter(Mandatory)][string]$Work,
    [switch]$Extensions,
    [string]$Python='python'
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$root=[IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$buildRoot=(Get-Item -LiteralPath $Build).FullName
$ledger=Join-Path $buildRoot 'build.json'
$meta=Get-Content -LiteralPath $ledger -Raw | ConvertFrom-Json
$target=Join-Path $buildRoot "$Arm.exe"
$folder=[IO.Path]::GetFullPath($Work)
$site=@{Project='xnsscale01';Offset=20000;WebPort=5186;Offline=$true;SkipWeb=$true}
$api=Join-Path $root 'tmp/xnsscale01/api.exe'
if ((Get-FileHash -LiteralPath $target).Hash -ne $meta.executables.$Arm) { throw '待运行的程序和构建清单不符' }
foreach($entry in @(@('control','relevance-version.json'),@('after','rag-version.json'))){
    $path=Join-Path $root "docs/tech-community/evidence/$($entry[1])"
    $key=$entry[0]
    if ((Get-Content -LiteralPath $path -Raw|ConvertFrom-Json).sha256 -ne $meta.releases.$key) {
        throw "应用清单不符 $key"
    }
}
if (Test-Path -LiteralPath $folder) { throw '请指定全新的本轮工作目录' }
if ($Mode -eq 'remote' -and (!$env:XNS_API_KEY -or !$env:XNS_AUTHORIZED_ORIGIN -or $env:XNS_ANSWER_URL -ne "$($env:XNS_AUTHORIZED_ORIGIN)/v1/chat/completions" -or !$env:XNS_MODEL)) { throw '缺少临时 API 配置' }
if (Test-Path -LiteralPath $api) {
    $prior=(Get-FileHash -LiteralPath $api).Hash
    if ($prior -notin $meta.executables.control,$meta.executables.after) {
        throw '实验站使用了第三份 API 文件，请先将它另存'
    }
}
[void](New-Item -ItemType Directory -Path $folder)
$vars=@('XNS_API','XNS_DAILY_BUDGET','XNS_ANSWER_TIMEOUT_MS','XNS_MODEL_TIMEOUT_MS','XNS_PROMPT_FILE','XNS_TOKEN_BUDGET','XNS_ANSWER_RATE','XNS_ANSWER_CONCURRENCY','XNS_RERANK_TIMEOUT_MS','PYTHONUTF8')
$saved=@{}
foreach($k in $vars){ $saved[$k]=[Environment]::GetEnvironmentVariable($k,'Process') }
Push-Location -LiteralPath $root
try {
    foreach($k in $vars){ [Environment]::SetEnvironmentVariable($k,$null,'Process') }
    $env:XNS_API='http://127.0.0.1:28080'
    $env:XNS_DAILY_BUDGET=if ($Extensions -and $Mode -eq 'remote'){'6000000'}else{'5000000'}
    $env:PYTHONUTF8='1'
    ./scripts/community.ps1 pause-api @site *> "$folder/pause.log"
    if ($prior -ne $meta.executables.$Arm) { Copy-Item -LiteralPath $target -Destination $api -Force }
    if ((Get-FileHash -LiteralPath $api).Hash -ne $meta.executables.$Arm) { throw '试验程序摘要错误' }
    if ($Mode -eq 'remote') {
        $env:XNS_ANSWER_MODE='chat'
        $env:XNS_RETRIEVAL='rerank'
        $env:XNS_ANSWER_CONCURRENCY='6'
        $env:XNS_ANSWER_RATE='8'
        $env:XNS_EMBED_URL=''
    }
    ./scripts/community.ps1 api @site -TitleSearch *> "$folder/start.log"
    $meta.executables.$Arm | Out-File -Encoding utf8NoBOM -NoClobber -LiteralPath "$folder/version.txt"
    if ($Mode -eq 'remote') {
        Write-Host "$Arm 已启动隔离的在线问答接口"
        return
    }
    if ($Mode -eq 'connections') {
        & $Python scripts/rag/rag_connections.py "$folder/keepalive.json" *> "$folder/rank.log"
    } else {
        if ($Mode -eq 'lists') {
            & $Python scripts/relevance/compare.py transfer "$folder/transfer.json" *> "$folder/rank.log"
            & $Python scripts/relevance/language_search.py capture --pages "$folder/paired.json" *>> "$folder/rank.log"
        }
        $name=if($Mode -eq 'lists'){'known'}else{'repeat'}
        & $Python scripts/assessment/known.py measure bench/assessment/manifest.json --out "$folder/$name.json" *>> "$folder/rank.log"
    }
    if ((Get-FileHash -LiteralPath $api).Hash -ne $meta.executables.$Arm) {throw '采集中应用变更'}
    Write-Host "$Arm $Mode 已完成"
} finally {
    foreach($k in $vars){ [Environment]::SetEnvironmentVariable($k,$saved[$k],'Process') }
    Pop-Location
}
