# 直接复核 API 采集器的并发轨迹，不监视其他进程或读取网络地址。
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Trace)
$ErrorActionPreference='Stop'
$raw=Get-Content -LiteralPath $Trace -Raw -Encoding utf8 | ConvertFrom-Json
if (!$raw.observations -or $raw.limit -lt 1 -or $raw.limit -gt 40) { throw '并发轨迹缺失或限额不符' }
$events=foreach($item in $raw.observations) {
    if ($item.begin -ge $item.end) { throw '请求时间不合法' }
    [pscustomobject]@{Timestamp=[long]$item.begin;Delta=1}
    [pscustomobject]@{Timestamp=[long]$item.end;Delta=-1}
}
$active=0
$peak=0
foreach ($e in ($events|Sort-Object -Property Timestamp,Delta)) {
    $active+=$e.Delta
    $peak=[Math]::Max($peak,$active)
}
if ($active -ne 0 -or $peak -gt $raw.limit){throw '观测并发超过设置或请求未配对'}
[pscustomobject]@{Observations=$raw.observations.Count;Peak=$peak;Limit=$raw.limit}
