# 仅用于 scripts/tech-community/baseline.mjs 建立的独立原版双帖测试环境。
[CmdletBinding()]
param(
    [ValidateSet('migrate','inspect','rollback','forward')][string]$Action='inspect',
    [string]$Proof='',
    [ValidatePattern('^xnsbaseline[0-9]{1,8}$')][string]$Project='xnsbaseline2'
)
$ErrorActionPreference='Stop'
Push-Location (Resolve-Path "$PSScriptRoot/../..")
try {
if(!$Proof){$Proof="tmp/$Project/baseline.json"}
$before=Get-Content -Raw -LiteralPath $Proof | ConvertFrom-Json
$run=Join-Path $PWD "tmp/$Project"
[void](New-Item -ItemType Directory -Force $run)
$hostName='http://127.0.0.1:29200'
foreach($name in @('mysql','elasticsearch','redis','kafka','minio')){
    $owner=docker inspect -f '{{ index .Config.Labels "com.docker.compose.project" }}' "$Project-$name-1"
    if($LASTEXITCODE -or $owner -ne $Project){throw "缺少 xnsbaseline 隔离容器 $name"}
}
if ((docker port "$Project-elasticsearch-1" 9200) -ne '127.0.0.1:29200'){throw '测试 ES 端口不符'}
function Invoke-DrillSQL([string]$Sql) {
    $output=$Sql | docker exec -i "$Project-mysql-1" sh -c 'MYSQL_PWD=$MYSQL_PASSWORD mysql -N -B -ufolio --default-character-set=utf8mb4 folio'
    if($LASTEXITCODE){throw '隔离数据库查询失败'}
    return $output
}
if($before.posts.Count -ne 2){throw '需要原版双帖基线'}
foreach($post in $before.posts){
    $uuid=[Guid]::Parse($post.id).ToString()
    if((Invoke-DrillSQL "SELECT COUNT(*) FROM posts JOIN users ON posts.author_id=users.id WHERE posts.id=UUID_TO_BIN('$uuid') AND email='baseline@example.test'") -ne '1'){throw '隔离数据身份不符'}
}
$check=Invoke-DrillSQL "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='posts' AND column_name='hidden_at'"
$aliasName='folio_posts_read'
function Read-DrillState([string]$stage) {
    $indexes=Invoke-RestMethod "$hostName/_cat/indices/folio_posts_v*?format=json"
    $aliases=Invoke-RestMethod "$hostName/_cat/aliases/folio_posts_read?format=json"
    $result=[ordered]@{
        stage=$stage
        timestamp=[DateTime]::UtcNow.ToString('o')
        current=@($aliases.index)
        indices=@($indexes | Select-Object index,'docs.count')
        posts=[int](Invoke-DrillSQL 'SELECT COUNT(*) FROM posts')
        unsent=[int](Invoke-DrillSQL 'SELECT COUNT(*) FROM outbox WHERE sent_at IS NULL')
    }
    if((Invoke-DrillSQL "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='posts' AND column_name='hidden_at'") -eq '1'){
        $result.hidden=[int](Invoke-DrillSQL 'SELECT COUNT(*) FROM posts WHERE hidden_at IS NOT NULL')
        $result.hiddenStillPublic=[int](Invoke-DrillSQL "SELECT COUNT(*) FROM posts WHERE hidden_at IS NOT NULL AND visibility='public'")
        $result.audit=[int](Invoke-DrillSQL 'SELECT COUNT(*) FROM moderation_actions')
    }
    $line=($result|ConvertTo-Json -Compress -Depth 6)
    $line | Add-Content -Encoding utf8NoBOM -LiteralPath "$run/rehearsal.jsonl"
    Write-Output $line
}
function Switch-DrillAlias([string]$dest){
    $old = if($dest -eq 'folio_posts_v3'){'folio_posts_v2'}else{'folio_posts_v3'}
    $add=@{index=$dest;alias=$aliasName}
    if($dest -eq 'folio_posts_v3'){$add.filter=@{term=@{visible=$true}}}
    $body=@{actions=@(@{remove=@{index=$old;alias=$aliasName;must_exist=$true}},@{add=$add})}|ConvertTo-Json -Depth 7
    $response=Invoke-RestMethod -Uri "$hostName/_aliases" -Method Post -Body $body -ContentType 'application/json'
    if(!$response.acknowledged){throw '别名切换未获确认'}
}
if($Action -eq 'migrate'){
    if ($check -ne '0' -or (Invoke-DrillSQL 'SELECT COUNT(*) FROM posts') -ne '2'){throw '仅允许首次升级原版测试库'}
    Read-DrillState 'before'
    $dump=Join-Path $run 'before.sql'
    if(Test-Path -LiteralPath $dump){throw '已有备份，停止以保护原件'}
    docker exec "$Project-mysql-1" sh -c 'MYSQL_PWD=$MYSQL_PASSWORD mysqldump --hex-blob --single-transaction --no-tablespaces --skip-comments -ufolio folio' > $dump
    if($LASTEXITCODE -or (Get-Item $dump).Length -lt 4096){throw '未取得完整快照'}
    & "$PSScriptRoot/restore-lab.ps1" -Project $Project -IncludeObjects -Sha256 (Get-FileHash -LiteralPath $dump).Hash
    foreach($n in 1,2){
        $null=Invoke-DrillSQL (Get-Content deploy/mysql/migrate-community.sql -Raw)
        Read-DrillState "migration-$n"
    }
} elseif($Action -eq 'rollback'){
    if(!(Test-Path -LiteralPath "$run/before.sql") -or $check -ne '1'){throw '缺少本轮备份或新结构'}
    # 旧索引必须只包含两篇仍公开且版本未变的测试文章，绝不能把含失效正文的索引接回去。
    if((Invoke-RestMethod "$hostName/folio_posts_v2/_count").count -ne 2){throw '旧索引超出基线范围'}
    foreach($item in $before.posts){
        $uuid=[Guid]::Parse($item.id).ToString()
        if((Invoke-DrillSQL "SELECT COUNT(*) FROM posts WHERE id=UUID_TO_BIN('$uuid') AND revision=1 AND visibility='public' AND deleted_at IS NULL AND hidden_at IS NULL") -ne '1'){throw '基线发布版已变更'}
        if(!(Invoke-RestMethod "$hostName/folio_posts_v2/_doc/$uuid`?_source=false").found){throw '未找到原文'}
    }
    Read-DrillState 'before-rollback'
    $null=Invoke-DrillSQL (Get-Content deploy/mysql/rollback-community.sql -Raw)
    if((Invoke-DrillSQL "SELECT COUNT(*) FROM posts WHERE hidden_at IS NOT NULL AND visibility='public'") -ne '0'){throw '下架隔离失败'}
    Switch-DrillAlias 'folio_posts_v2'
    Read-DrillState 'rollback'
} elseif($Action -eq 'forward'){
    Switch-DrillAlias 'folio_posts_v3'
    Read-DrillState 'forward'
} else {
    Read-DrillState 'check'
}
}finally{Pop-Location}
