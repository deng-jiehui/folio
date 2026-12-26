#requires -Version 7.4
# 仅备份演练双帖。命令行重定向需保留原始字节，目标桶为本次新建的断网实例。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidatePattern('^xnsbaseline[0-9]{1,8}$')][string]$Project,
    [Parameter(Mandatory)][ValidateCount(2,2)][string[]]$Keys
)
$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
$run=Join-Path $root "tmp/$Project"
$proof=Join-Path $run 'baseline.json'
$backup=Join-Path $run 'objects'
foreach($path in @((Join-Path $root 'tmp'),$run,$proof)){
    if((Get-Item -LiteralPath $path -Force).Attributes -band [IO.FileAttributes]::ReparsePoint){throw '拒绝重解析点'}
}
$posts=(Get-Content -Raw -LiteralPath $proof|ConvertFrom-Json).posts
$demo=(Get-Content -Raw -LiteralPath "$PSScriptRoot/demo.json"|ConvertFrom-Json).posts
if($posts.Count -ne 2 -or $demo.Count -ne 2 -or $posts[0].id -eq $posts[1].id){throw '仅接受原版演练双帖'}
$expected=foreach($i in 0,1){
    $uuid=[Guid]::Parse($posts[$i].id).ToString()
    if($Keys[$i] -cnotmatch "^posts/$uuid/[a-z2-7]{16,48}\.md$"){throw '对象归属不符'}
    if($posts[$i].key -cne $demo[$i].key -or $posts[$i].title -cne $demo[$i].title){throw '基线内容不符'}
    $bytes=[Text.Encoding]::UTF8.GetBytes([string]$demo[$i].body)
    [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($bytes))
}
$source="$Project-minio-1"
$owner=docker inspect -f '{{ index .Config.Labels "com.docker.compose.project" }}' $source
if($LASTEXITCODE -or $owner -cne $Project){throw '演练桶所属项目不符'}
$addr=docker port $source 9000
if($LASTEXITCODE -or $addr -ne '127.0.0.1:29000'){throw '仅接受本机原版演练存储'}
if(Test-Path -LiteralPath $backup){throw '保留已有正文备份'}
$null=New-Item -ItemType Directory -Path $backup
$options=@('run','--rm','-d','--network','none','--pull','never','--name',"$Project-objects",
    '--tmpfs','/data:size=512m','-e','MINIO_ROOT_USER=xnslab','-e','MINIO_ROOT_PASSWORD')
foreach($i in 0,1){
    $file=Join-Path $backup "$i.md"
    docker exec $source sh -ec 'mc cat "folio/folio/$1" 2>/dev/null' sh $Keys[$i] > $file
    if($LASTEXITCODE -or (Get-FileHash -LiteralPath $file).Hash -cne $expected[$i]){throw '备份正文与发布样例内容不符'}
    $options+=@('--mount',"type=bind,source=$file,target=/backup/$i.md,readonly")
}
$options+=@('docker.m.daocloud.io/milvusdb/minio:RELEASE.2024-12-18T13-15-44Z','server','/data')
$old=[Environment]::GetEnvironmentVariable('MINIO_ROOT_PASSWORD')
$id=$null
try{
    try{
        $env:MINIO_ROOT_PASSWORD=[Guid]::NewGuid().ToString('N')
        $start=docker @options
        if($LASTEXITCODE -or $start -notmatch '^[a-f0-9]{64}$'){throw '临时存储未启动'}
        $id=$start
    }finally{
        if($null -eq $old){[Environment]::SetEnvironmentVariable('MINIO_ROOT_PASSWORD',[NullString]::Value)}
        else{$env:MINIO_ROOT_PASSWORD=$old}
    }
    $mode=docker inspect -f '{{.HostConfig.NetworkMode}}' $id
    if($LASTEXITCODE -or $mode -ne 'none'){throw '临时存储未断网'}
    $client='export MC_HOST_lab="http://$MINIO_ROOT_USER:$MINIO_ROOT_PASSWORD@127.0.0.1:9000"; '
    $ready=$false
    for($n=0;$n -lt 40;$n++){
        $null=docker exec $id sh -ec ($client+'mc mb --ignore-existing lab/folio >/dev/null 2>&1')
        if(!$LASTEXITCODE){$ready=$true; break}
        Start-Sleep -Milliseconds 500
    }
    if(!$ready){throw '隔离存储未就绪'}
    foreach($i in 0,1){
        $copy=$client+'mc cp "/backup/$1.md" "lab/folio/$2" >/dev/null 2>&1; mc cat "lab/folio/$2" 2>/dev/null | sha256sum'
        $hash=docker exec $id sh -ec $copy sh $i $Keys[$i]
        if($LASTEXITCODE -or !$hash -or ($hash -split '\s+')[0] -ne $expected[$i]){throw '恢复正文与原文摘要不符'}
    }
    Write-Host '从原版双帖备份恢复到临时私有桶，按恢复库的正文对象名回读，2 份逐字节核对通过'
    [ordered]@{network=$mode;backedUp=2;restored=2;matchedBytes=2;check='SHA-256'}
}finally{
    if($id){
        $null=docker stop $id
        if($LASTEXITCODE){throw "请检查临时容器 $Project-objects"}
    }
}
