# 只读挂载本轮合成数据备份。恢复库使用独立容器和内存文件系统，不发布端口。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidatePattern('^xnsbaseline[0-9]{1,8}$')][string]$Project,
    [Parameter(Mandatory)][ValidatePattern('^[A-Fa-f0-9]{64}$')][string]$Sha256,
    [switch]$IncludeObjects
)
$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
$run=Join-Path $root "tmp/$Project"
$proof=Join-Path $run 'baseline.json'
$dump=Join-Path $run 'before.sql'
$result=Join-Path $run 'restore.json'
foreach($file in @($proof,$dump)){
    if(!(Test-Path -LiteralPath $file -PathType Leaf)){throw '缺少基线文件'}
}
foreach($path in @((Join-Path $root 'tmp'),$run,$proof,$dump)){
    if((Get-Item -LiteralPath $path -Force).Attributes -band [IO.FileAttributes]::ReparsePoint){throw '拒绝链接或重解析点'}
}
if((Get-FileHash -LiteralPath $dump).Hash -ne $Sha256){throw '备份摘要不符'}
if(Test-Path -LiteralPath $result){throw '已有恢复检查记录，请保留原件'}
$before=Get-Content -Raw -LiteralPath $proof | ConvertFrom-Json
if($before.posts.Count -ne 2){throw '仅核对演练的两篇原版帖子'}
$filters=foreach($post in $before.posts){
    $uuid=([Guid]::Parse($post.id)).ToString()
    $hex=[Convert]::ToHexString([Text.Encoding]::UTF8.GetBytes([string]$post.title))
    if(!$hex){throw '基线缺少标题'}
    "(p.id=UUID_TO_BIN('$uuid') AND HEX(p.title)='$hex')"
}
$values=@{}
foreach($key in @('MYSQL_ROOT_PASSWORD','MYSQL_PASSWORD')){
    $values[$key]=[Environment]::GetEnvironmentVariable($key)
}
$id=$null
try{
    try{
        $env:MYSQL_ROOT_PASSWORD=[Guid]::NewGuid().ToString('N')
        $env:MYSQL_PASSWORD=[Guid]::NewGuid().ToString('N')
        $options=@('run','--rm','-d','--network','none','--pull','never',
            '--name',"$Project-restore",'--tmpfs','/var/lib/mysql:size=768m',
            '--mount',"type=bind,source=$dump,target=/backup.sql,readonly",
            '-e','MYSQL_ROOT_PASSWORD','-e','MYSQL_PASSWORD',
            '-e','MYSQL_USER=folio','-e','MYSQL_DATABASE=folio',
            'docker.m.daocloud.io/library/mysql:8.4.10','--skip-log-bin')
        $start=docker @options
        if($LASTEXITCODE -or $start -notmatch '^[a-f0-9]{64}$'){throw '恢复容器未能启动'}
        $id=$start
    }finally{
        foreach($key in $values.Keys){
            if($null -eq $values[$key]){[Environment]::SetEnvironmentVariable($key,[NullString]::Value)}
            else{[Environment]::SetEnvironmentVariable($key,$values[$key])}
        }
    }
    $mode=docker inspect -f '{{.HostConfig.NetworkMode}}' $id
    if($LASTEXITCODE -or $mode -ne 'none'){throw '恢复容器未禁用网络'}
    # 对正式启动后的回环连接做可读性检查，避开镜像初始化的临时 MySQL 实例。
    $client='MYSQL_PWD=$MYSQL_PASSWORD mysql -h127.0.0.1 -N -B -ufolio --default-character-set=utf8mb4 folio'
    $ready=$false
    for($n=0;$n -lt 100;$n++){
        $ok=docker exec $id sh -c ($client+' -e "SELECT 1" 2>/dev/null')
        if(!$LASTEXITCODE -and $ok -eq '1'){$ready=$true;break}
        Start-Sleep -Milliseconds 600
    }
    if(!$ready){throw '隔离恢复库未能就绪'}
    $null=docker exec $id sh -c ($client+' < /backup.sql 2>/dev/null')
    if($LASTEXITCODE){throw '隔离 MySQL 无法导入备份'}
    $query=@"
SELECT COUNT(*) FROM posts;
SELECT COUNT(*) FROM posts p JOIN users u ON p.author_id=u.id
WHERE u.email='baseline@example.test' AND p.revision=1 AND p.visibility='public'
 AND p.deleted_at IS NULL AND p.content_key<>'' AND ($($filters -join ' OR '));
SELECT COUNT(DISTINCT content_key) FROM posts;
SELECT COUNT(*) FROM information_schema.columns
 WHERE table_schema=DATABASE() AND table_name='posts' AND column_name='hidden_at';
"@
    $rows=$query | docker exec -i $id sh -c $client
    if($LASTEXITCODE -or ($rows -join '/') -ne '2/2/2/0'){throw '原版双帖及版本记录不一致'}
    if((Get-FileHash -LiteralPath $dump).Hash -ne $Sha256){throw '恢复前后摘要不符'}
    $check=[ordered]@{
        timestamp=[DateTime]::UtcNow.ToString('o')
        database='MySQL 8.4.10'
        network=$mode
        backupUnchanged=$true
        posts=[int]$rows[0]
        consistentIDsAuthorsTitlesAndRevisions=[int]$rows[1]
        distinctObjectKeys=[int]$rows[2]
        upgradedColumns=[int]$rows[3]
    }
    if($IncludeObjects){
        # 对象名取自刚恢复的数据库，和原版 API 发布请求分别核对。
        $keys=foreach($post in $before.posts){
            $uuid=[Guid]::Parse($post.id).ToString()
            $key="SELECT content_key FROM posts WHERE id=UUID_TO_BIN('$uuid');" | docker exec -i $id sh -c $client
            if($LASTEXITCODE -or !$key){throw '无法定位已恢复的正文对象'}
            $key
        }
        $check.objects=& "$PSScriptRoot/restore-objects.ps1" -Project $Project -Keys $keys
    }
    $check|ConvertTo-Json -Depth 4|Out-File -LiteralPath $result -NoClobber -Encoding utf8NoBOM
    Write-Host '原版备份在独立断网 MySQL 中恢复通过，双帖、作者、标题、修订及对象名检查通过'
}finally{
    if($id){
        $null=docker stop $id
        if($LASTEXITCODE){throw "请检查本轮临时容器 $Project-restore 的状态"}
    }
}
