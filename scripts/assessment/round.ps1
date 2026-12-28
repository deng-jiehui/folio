# 只对停机的独立 5 GiB 实验站换用实验程序，前后校验并恢复原二进制。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$BinaryDir,
    [Parameter(Mandatory)][string]$OutputDir,
    [string]$Python = 'python',
    [int[]]$Levels = @(20,40,60),
    [ValidateRange(1,100)][int]$Cycles = 100,
    [ValidateRange(0,6)][int]$Section = 0,
    [ValidateRange(1,64)][int]$UniqueLevel = 20,
    [switch]$Soak,
    [switch]$Interleaved,
    [ValidateSet(0,50,80)][int]$HotPercent = 0
)
$ErrorActionPreference = 'Stop'
$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$tmp = [IO.Path]::GetFullPath((Join-Path $root 'tmp')) + [IO.Path]::DirectorySeparatorChar
$bin = [IO.Path]::GetFullPath($BinaryDir)
$out = [IO.Path]::GetFullPath($OutputDir)
foreach ($path in $bin,$out) {
    if (!$path.StartsWith($tmp, [StringComparison]::OrdinalIgnoreCase)) { throw '仅允许 tmp 下的实验目录' }
}
if (Test-Path -LiteralPath $out) { throw '输出已存在，请指定新目录' }
if (Get-NetTCPConnection -State Listen -LocalPort 28080 -ErrorAction SilentlyContinue) {
    throw '请先暂停独立实验站 API，端口已占用'
}
$site = @{Project='xnsscale01';Offset=20000;WebPort=5186;Offline=$true;SkipWeb=$true}
$entry = Join-Path $root 'scripts/community.ps1'
$exe = Join-Path $root 'tmp/xnsscale01/api.exe'
$backup = Join-Path $out 'original.exe'
$observe = Join-Path $PSScriptRoot 'observe.py'
$version = Get-Content -Raw -LiteralPath (Join-Path $bin 'version.json') | ConvertFrom-Json
$variant = Join-Path $bin 'api.exe'
if ((Get-FileHash -LiteralPath $variant).Hash -ne $version.binaries.api) { throw '构建摘要不符' }
[void](New-Item -ItemType Directory -Path $out)
Copy-Item -LiteralPath $exe -Destination $backup
try {
    Copy-Item -LiteralPath $variant -Destination $exe -Force
    & $entry api @site
    if ($HotPercent) {
        if ($Section -notin (1..4) -or $Soak -or $Interleaved) { throw '混合负载分组错误' }
        & $Python $observe $bin (Join-Path $out 'mix.json') 40 --cycles 1 --part $Section --hot-percent $HotPercent
        if ($LASTEXITCODE) { throw '混合负载测试失败' }
        return
    }
    if ($Soak) {
        & $Python (Join-Path $PSScriptRoot 'soak.py') $bin (Join-Path $out 'soak.json')
        if ($LASTEXITCODE) { throw '持续运行实验失败' }
        return
    }
    if ($Interleaved) {
        if ($Section -notin 5,6) { throw '额外长尾组只允许 5 或 6' }
        & $Python $observe $bin (Join-Path $out 'unique.json') 20 --cycles 1 --part $Section --interleaved
        if ($LASTEXITCODE) { throw '额外长尾测试失败' }
        return
    }
    foreach ($n in $Levels) {
        if ($n -notin (1..64)) { throw '并发越界' }
        & $Python $observe $bin (Join-Path $out "hot-$n.json") $n --cycles $Cycles
        if ($LASTEXITCODE) { throw "常用词测试失败 $n" }
    }
    if ($Section) {
        & $Python $observe $bin (Join-Path $out 'unique.json') $UniqueLevel --cycles 1 --part $Section
        if ($LASTEXITCODE) { throw '长尾测试失败' }
    }
} finally {
    & $entry pause-api @site
    Copy-Item -LiteralPath $backup -Destination $exe -Force
    if ((Get-FileHash -LiteralPath $exe).Hash -ne (Get-FileHash -LiteralPath $backup).Hash) {
        throw '恢复实验站 API 失败'
    }
}
