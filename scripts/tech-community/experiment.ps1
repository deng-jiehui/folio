param([string]$Package = "$env:TEMP/fd-find_8.6.0-3.deb", [string]$Image = 'debian:bookworm-slim')
$ErrorActionPreference = 'Stop'
if (!(Test-Path -LiteralPath $Package)) {
    Invoke-WebRequest 'https://deb.debian.org/debian/pool/main/r/rust-fd-find/fd-find_8.6.0-3_amd64.deb' -OutFile $Package
}
if ((Get-FileHash -LiteralPath $Package).Hash -ne '1C0AF4B1C6727EE8A8CC3A674CCE7919AEB070D7017620D8FDC528739CEFB333') { throw 'fd 压缩包校验失败' }
$scriptFile=Join-Path $PSScriptRoot find-contrast.sh
docker run --rm --network none --mount "type=bind,src=$scriptFile,dst=/experiment.sh,readonly" --mount "type=bind,src=$((Resolve-Path -LiteralPath $Package).Path),dst=/package.deb,readonly" $Image sh -c 'tr -d "\r" < /experiment.sh | sh'
if ($LASTEXITCODE) { throw '对照实验未通过' }
