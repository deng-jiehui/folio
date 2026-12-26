# 仅构建本地实验镜像。压缩包目录应包含四份已经下载的指定版本文件。
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Packages, [switch]$SkipRedis)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$packagesPath = (Resolve-Path $Packages).Path
$context = Join-Path $root 'tmp/dependency-build'
[void](New-Item -ItemType Directory -Force $context)

function Copy-CheckedPackage([string]$Name, [string]$Expected) {
    $file = Join-Path $packagesPath $Name
    $algorithm = if ($Expected.Length -eq 128) { 'SHA512' } else { 'SHA256' }
    if ((Get-FileHash -LiteralPath $file -Algorithm $algorithm).Hash -ne $Expected) {
        throw "$Name 校验失败"
    }
    Copy-Item -LiteralPath $file -Destination $context -Force
}

Copy-CheckedPackage 'ik.zip' '7c7acff01916f3bfc4881c5bb1c9cd7136627b27a5109949758cfa0460f9ed01'
Copy-CheckedPackage 'es.tgz' '8608f80d03729631b1276ed2f0e7fe6a76bf8c603c6cd033fb531214ce4eeaac203114e4f03a232d606c248c4650aa71edebbc66fd3aa83b4aeffd503848ca34'
Copy-CheckedPackage 'kafka.tgz' 'c7d7b2318cb51aa0c61d3246a51c349210073c5c9b754947ef965a439f2f939e8600f204e134a75ac31faf3829c9370960ef7c6a9886c8a1dbf0339a21f4c54c'
$source = Join-Path $root 'deploy/tech-community'
$lineFeed = [IO.File]::ReadAllText((Join-Path $source 'start-kafka.sh')).Replace("`r`n", "`n")
[IO.File]::WriteAllText((Join-Path $context 'start-kafka.sh'), $lineFeed)
docker build --network none --pull=false -f (Join-Path $source 'Dockerfile') -t xns-local-tools:8.19.25-4.3.1 $context
if ($LASTEXITCODE) { throw '构建 Elasticsearch 与 Kafka 失败' }
if (!$SkipRedis) {
    Copy-CheckedPackage 'redis.tgz' '954943d4873f3add5e3b694832b52753e9f55b810a917d0148675f27480ac8c2'
    docker build --network none --pull=false -f (Join-Path $source 'Redisfile') -t xns-local-redis:8.2.4 $context
    if ($LASTEXITCODE) { throw '构建 Redis 失败' }
}
