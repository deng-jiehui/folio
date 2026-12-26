# 仅检查只读入口，验证工具不会改变用户终端的模型配置与下次实验的端口。
[CmdletBinding()]
param([ValidatePattern('^xns[a-z0-9-]{2,24}$')][string]$Project='xnsdemo')
$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
$before=Get-Location
$vars=@('FOLIO_MYSQL_PORT','FOLIO_ES_PORT','XNS_API_KEY','XNS_API','XNS_BASE_PROJECT','XNS_BASE_PASS','XNS_RETRIEVAL','XNS_ANSWER_MODE','XNS_MODEL','XNS_EMBED_URL','XNS_ANSWER_URL','XNS_AUTHORIZED_ORIGIN')
$values=@{}
foreach($key in $vars){ $values[$key]=[Environment]::GetEnvironmentVariable($key) }
try {
    Set-Location $PSScriptRoot
    & "$root/scripts/community.ps1" status -Project $Project -Offline -LocalModels *> $null
    # 演练必须在检查现有目录时退出，不占用端口或更改宿主会话。
    $sample='xnsbaseline'+(Get-Random -Minimum 10000000 -Maximum 99999999)
    $marker=Join-Path $root "tmp/$sample"
    [void](New-Item -ItemType Directory -Path $marker)
    try {
        try {
            & "$root/scripts/tech-community/upgrade-lab.ps1" -Reference $root -Project $sample
            throw '未保护已存在的演练目录'
        }catch{
            if($_.Exception.Message -notlike '演练目录已存在*'){throw}
        }
    }finally{
        if(!(Get-ChildItem -LiteralPath $marker -Force)){Remove-Item -LiteralPath $marker}
    }
    foreach($key in $vars){
        if([Environment]::GetEnvironmentVariable($key) -cne $values[$key]){throw "启动工具污染环境变量 $key"}
    }
    if($PWD.Path -ne $PSScriptRoot){throw '启动工具改变当前目录'}
    if(!(Get-Command "$PSScriptRoot/assess.ps1").Parameters.ContainsKey('Project')){throw '评测工具尚不支持独立项目'}
    Write-Host '环境变量和工作目录保持不变，支持独立评测项目'
} finally {
    foreach($key in $vars){
        if ($null -eq $values[$key]) { [Environment]::SetEnvironmentVariable($key,[NullString]::Value) }
        else { [Environment]::SetEnvironmentVariable($key,$values[$key]) }
    }
    Set-Location -LiteralPath $before
}
