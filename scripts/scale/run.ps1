# 仅供本机独立的 xnsscale* 实验环境使用。原始数据、运行日志和二进制都放在 tmp 下。
[CmdletBinding()]
param(
    [Parameter(Position=0,Mandatory)]
    [ValidateSet('collect','load','measure','audit','check','browser','sample','stress','endurance')]
    [string]$Action,
    [ValidatePattern('^xnsscale[a-z0-9-]{1,18}$')][string]$Project = 'xnsscale01',
    [ValidateRange(1,4)][int]$Jobs = 2,
    [ValidateRange(0,10000000)][int]$Limit = 0,
    [ValidateRange(0,256)][int]$End = 0,
    [ValidateRange(1,100)][int]$Cycles = 10,
    [ValidateRange(1024,65535)][int]$WebPort = 5186,
    [string]$Workload = '',
    [string]$Python = 'python'
)
$ErrorActionPreference = 'Stop'
$root = Split-Path (Split-Path $PSScriptRoot)
$dir = Join-Path $root "tmp/$Project"
$raw = Join-Path $root 'tmp/scale-01'
$py = Join-Path $raw 'env/Scripts/python.exe'
$manifest = Join-Path $PSScriptRoot 'sources.jsonl'
$files = @(Get-Content -LiteralPath $manifest -Encoding utf8).Count
if ($End -eq 0) { $End = $files }
if ($End -lt 4 -or $End -gt $files) { throw "请选择 4 到 $files 个分片" }
if (($Limit % 250) -ne 0) { throw '阶段篇数必须是 250 的倍数' }

function Invoke-ScaleCommand {
    param([string]$Program, [Parameter(ValueFromRemainingArguments)][string[]]$Parameters)
    & $Program @Parameters
    if ($LASTEXITCODE) { throw "$Program 执行失败，退出码 $LASTEXITCODE" }
}

function Initialize-ScalePython {
    if (!(Test-Path -LiteralPath $py)) {
        Invoke-ScaleCommand $Python '-m' 'venv' "$raw/env"
    }
    Invoke-ScaleCommand $py '-m' 'pip' 'install' '-r' 'scripts/scale/requirements.txt'
}

Push-Location -LiteralPath $root
$oldPythonUtf8 = $env:PYTHONUTF8
$oldWeb = $env:XNS_WEB
try {
    $env:PYTHONUTF8 = '1'
    if ($Action -eq 'collect') {
        Initialize-ScalePython
        foreach ($step in 'fetch','prepare') {
            $arguments = @("scripts/scale/$step.py",'--end',"$End",'--jobs',"$Jobs")
            if ($step -eq 'fetch') { $arguments += @('--attempts','48') }
            Invoke-ScaleCommand $py @arguments
        }
        return
    }
    $config = Join-Path $dir 'local.yaml'
    if (!(Test-Path -LiteralPath $config)) { throw '请先用 scripts/community.ps1 启动独立实验站' }
    $address = [regex]::Match((Get-Content -Raw -LiteralPath $config), '(?m)^api:\s+addr: "127\.0\.0\.1:(\d+)"')
    if (!$address.Success) { throw '未找到回环 API 地址' }
    $port = $address.Groups[1].Value
    $label = Get-Date -AsUTC -Format 'yyyyMMdd-HHmmss-fff'
    $out = Join-Path $dir "runs/$label"
    [void](New-Item -ItemType Directory -Path $out)
    Write-Host "本次结果目录 $out"
    if ($Action -eq 'browser') {
        $env:XNS_WEB = "http://127.0.0.1:$WebPort"
        $arguments = @('web/bench/scale.mjs', "$out/browser")
        if ($Workload) { $arguments += (Resolve-Path -LiteralPath $Workload).Path }
        Invoke-ScaleCommand 'node' @arguments
        return
    }
    $loader = Join-Path $dir 'loader.exe'
    Invoke-ScaleCommand 'go' 'build' '-buildvcs=false' '-o' $loader './scripts/scale/loader'
    $common = @('-project',$Project)
    if ($Action -eq 'load') {
        Invoke-ScaleCommand $loader @common '-end' "$End" '-limit' "$Limit" '-jobs' "$Jobs" |
            Tee-Object -FilePath "$out/load.json"
        return
    }
    if ($Action -eq 'sample') {
        Invoke-ScaleCommand $loader @common '-sample' '400' | Tee-Object -FilePath "$out/spread.json"
        return
    }
    if ($Action -eq 'audit') {
        Invoke-ScaleCommand $loader @common '-audit' | Tee-Object -FilePath "$out/audit.json"
        return
    }
    Invoke-ScaleCommand $loader @common '-check' | Tee-Object -FilePath "$out/checkpoint.json"
    if ($Action -eq 'check') { return }
    if (!(Test-Path -LiteralPath $py)) { throw '请先采集数据，准备校验用的原题' }
    $bench = Join-Path $dir 'bench.exe'
    Invoke-ScaleCommand 'go' 'build' '-buildvcs=false' '-o' $bench './scripts/scale/bench'
    if ($Action -eq 'endurance') {
        Invoke-ScaleCommand $py 'scripts/scale/stress.py' '--endurance'
        Invoke-ScaleCommand $bench '-port' $port '-mode' 'unique' '-levels' '20' '-cycles' '1' '-input' "$raw/endurance.json" '-out' "$out/endurance-unique.json"
        return
    }
    if ($Action -eq 'stress') {
        Invoke-ScaleCommand $py 'scripts/scale/stress.py'
        Invoke-ScaleCommand $bench '-port' $port '-mode' 'keyword' '-levels' '20,40,60' '-cycles' '100' '-out' "$out/steady-keyword.json"
        Invoke-ScaleCommand $bench '-port' $port '-mode' 'unique' '-levels' '20' '-cycles' '1' '-input' "$raw/stress.json" '-out' "$out/steady-unique.json"
        return
    }
    foreach ($mode in 'keyword','filter','suggest','probe','unique','zh','mixed') {
        $arguments = @('-port',$port,'-mode',$mode,'-out',"$out/$mode.json")
        if ($mode -eq 'unique') {
            Invoke-ScaleCommand $py 'scripts/scale/check.py' '--port' $port '--out' "$out/recall.json"
            $arguments += @('-cycles','1','-input',"$raw/unique.json")
        } elseif ($mode -eq 'probe') {
            $arguments += @('-cycles','1','-levels','1')
        } else {
            $arguments += @('-cycles',"$Cycles")
        }
        Invoke-ScaleCommand $bench @arguments
    }
} finally {
    Pop-Location
    $env:PYTHONUTF8 = $oldPythonUtf8
    $env:XNS_WEB = $oldWeb
}
