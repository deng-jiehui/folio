# 只在专用 xnseval 评测库中运行。控制 API 用于创建读者，测量服务由脚本逐组创建并停止。
[CmdletBinding()]
param(
    [ValidateSet('seed','browser','rank','report','faults','run')]
    [string]$Action='run',
    [ValidatePattern('^[A-Za-z0-9_-]+$')][string]$Batch='local01',
    [string]$Evidence='tmp/evaluation-results',
    [ValidatePattern('^xnseval[0-9]{0,8}$')][string]$Project='xnseval',
    [ValidateSet('v1','v2','v3','v4','v5')][string]$Corpus='v1',
    [string]$Browser='chrome'
)
$ErrorActionPreference='Stop'
$root=Split-Path (Split-Path $PSScriptRoot)
# 配置仅供本轮子进程继承，调用者原有变量和目录在异常路径同样恢复。
$previous=@{}
foreach($key in @('XNS_API','XNS_WEB','XNS_BROWSER','XNS_EVAL_PROJECT','XNS_CORPUS','XNS_EVIDENCE','XNS_EMBED_URL','XNS_RANK_LAB','XNS_REQUIRE_VECTORS','XNS_RANK_OUT','XNS_RANK_IDS')){
    $previous[$key]=[Environment]::GetEnvironmentVariable($key)
}
Push-Location -LiteralPath $root
try {
    $env:XNS_API='http://127.0.0.1:23080'
    $env:XNS_WEB='http://127.0.0.1:5176'
    $env:XNS_BROWSER=$Browser
    $env:XNS_EVAL_PROJECT=$Project
    $env:XNS_CORPUS=$Corpus.ToLowerInvariant()
    $env:XNS_EVIDENCE=[IO.Path]::GetFullPath($Evidence,$root)
    $env:XNS_EMBED_URL='http://127.0.0.1:18451/embed'
    $env:XNS_RANK_LAB='1'
    $env:XNS_RANK_IDS=''
    $env:XNS_REQUIRE_VECTORS='1'
    $env:XNS_RANK_OUT=Join-Path $env:XNS_EVIDENCE "$Batch-rank.jsonl"
    function Invoke-LocalCheck([string]$Program,[string[]]$Params) {
        & $Program @Params
        if($LASTEXITCODE){throw "评测步骤失败 $($Params[0])，退出码 $LASTEXITCODE"}
    }
    if($Action -ne 'report'){
        $ports=@{mysql='3306:18306';redis='6379:21379';elasticsearch='9200:24200';kafka='9092:24092';minio='9000:24000'}
        foreach($svc in $ports.Keys){
            $inside,$outside=$ports[$svc].Split(':')
            $container="$Project-$svc-1"
            if((docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' $container) -ne $Project){throw "不是评测容器 $svc"}
            if((docker port $container $inside) -ne "127.0.0.1:$outside"){throw "地址不属于隔离库 $svc"}
        }
        $null=Invoke-RestMethod -NoProxy -TimeoutSec 4 "$env:XNS_API/healthz"
        if ($Action -in 'run','browser','faults') {
            if (!$env:XNS_API_KEY -or $env:XNS_AUTHORIZED_ORIGIN -notmatch '^https://[a-z0-9.-]+(:[0-9]+)?$' -or $env:XNS_ANSWER_URL -ne "$($env:XNS_AUTHORIZED_ORIGIN)/v1/chat/completions") {
                throw '实验需要配置获授权的远端生成 API'
            }
        }
        $null=Invoke-RestMethod -NoProxy -TimeoutSec 4 'http://127.0.0.1:18451/health'
    }
    if ($Action -in 'run','seed'){
        Invoke-LocalCheck 'node' @('scripts/tech-community/seed.mjs')
    }
    if ($Action -in 'run','browser','faults'){
        Invoke-LocalCheck 'go' @('build','-buildvcs=false','-o',"tmp/$Project/measure-api.exe",'./cmd/api')
        Invoke-LocalCheck 'npm.cmd' @('--prefix','web','run','build')
    }
    if ($Action -in 'run','browser'){
        Invoke-LocalCheck 'node' @('web/bench/measure.mjs',$Batch)
    }
    if ($Action -in 'run','rank'){
        Invoke-LocalCheck 'go' @('test','-buildvcs=false','-tags','lab','-count=1','-run','^TestReadOnlyRank$','./internal/answer','-v')
    }
    if ($Action -in 'run','faults'){
        Invoke-LocalCheck 'node' @('web/bench/failure.mjs',"$Batch-failures")
    }
    if ($Action -in 'run','report'){
        Invoke-LocalCheck 'node' @('scripts/tech-community/report.mjs',$Batch)
    }
} finally {
    Pop-Location
    foreach($key in $previous.Keys){
        if ($null -eq $previous[$key]) { [Environment]::SetEnvironmentVariable($key,[NullString]::Value) }
        else { [Environment]::SetEnvironmentVariable($key,$previous[$key]) }
    }
}
