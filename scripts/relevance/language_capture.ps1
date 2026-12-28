# 直连实验只将访问凭据传给指定的 HTTPS API，不将密钥和主机名写入记录。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Work,
    [string]$Python='python',
    [switch]$CheckOnly,
    [switch]$Repeat,
    [switch]$Automatic
)
$ErrorActionPreference='Stop'
if ($Repeat -and $Automatic) { throw '每次只选一种追加实验' }
if (!$env:XNS_API_KEY -or $env:XNS_AUTHORIZED_ORIGIN -notmatch '^https://[a-z0-9.-]+(:[0-9]+)?$' -or $env:XNS_ANSWER_URL -ne "$($env:XNS_AUTHORIZED_ORIGIN)/v1/chat/completions") {
    throw '请在服务端配置已授权的 API，不能把密钥传到命令行'
}
$server=[uri]$env:XNS_ANSWER_URL
$hostDigest=[Convert]::ToHexString([Security.Cryptography.SHA256]::HashData([Text.Encoding]::UTF8.GetBytes($server.Authority))).ToLowerInvariant()
$profile=[ordered]@{model='gpt-6.1-terra';server=$hostDigest}
if ($CheckOnly) { $profile | ConvertTo-Json -Compress; return }
$folder = [IO.Path]::GetFullPath($Work)
[void][IO.Directory]::CreateDirectory($folder)
$record = Join-Path $folder 'model.json'
$data = $profile | ConvertTo-Json -Compress
if (!(Test-Path -LiteralPath $record)) {
    $data | Out-File -Encoding utf8NoBOM -NoClobber -LiteralPath $record
}
if ((Get-Content -Raw -LiteralPath $record).Trim() -ne $data) { throw '续跑使用的模型发生改变' }
$scriptName = if ($Repeat) {
    'language_repeat.py'
} elseif ($Automatic) {
    'language_auto.py'
} else {
    'language_pairs.py'
}
& $Python -X utf8 (Join-Path $PSScriptRoot $scriptName) capture --profile $record --work "$folder/answers" --root "$folder/run"
if ($LASTEXITCODE) { throw '语言对照未完成' }
