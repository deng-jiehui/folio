# 从指定提交的独立副本重放升级。只接受新的隔离项目，结束时保留卷和原始快照。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Reference,
    [ValidatePattern('^xnsbaseline[0-9]{1,8}$')][string]$Project='xnsbaseline2'
)
$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
$repo=(Resolve-Path -LiteralPath $Reference).Path
$commit='65514f7430aaa875a9b333a84b261aedd06d1485'
$run=Join-Path $root "tmp/$Project"
$old=Join-Path $run 'original'
$proof=Join-Path $run 'baseline.json'
$pkg=Join-Path $run 'original.zip'
$previous=@{}
foreach($key in @('XNS_API','XNS_BASE_PROJECT','XNS_ANSWER_MODE','XNS_RETRIEVAL','XNS_EMBED_URL','XNS_BASE_PASS')){
    $previous[$key]=[Environment]::GetEnvironmentVariable($key)
}
Push-Location -LiteralPath $root
try {
    $env:XNS_API='http://127.0.0.1:28080'
    $env:XNS_BASE_PROJECT=$Project
    $env:XNS_ANSWER_MODE='extract'
    $env:XNS_RETRIEVAL='keyword'
    $env:XNS_EMBED_URL=''
    if(Test-Path -LiteralPath $run){throw '演练目录已存在，请使用另一编号'}
    if((git -C $repo rev-parse "$commit^{commit}") -ne $commit){throw '原版提交未找到'}
    $volumes=docker volume ls --filter "label=com.docker.compose.project=$Project" -q
    if($LASTEXITCODE -or $volumes){throw '项目已有卷或 Docker 不可用'}
    $ports=@(23306,26379,26380,28080,29000,29001,29092,29200)
    if(Get-NetTCPConnection -State Listen -LocalPort $ports -ErrorAction SilentlyContinue){throw '本机演练端口正被使用'}
    [void](New-Item -ItemType Directory -Path $run)
    git -C $repo archive --format zip -o $pkg $commit
    if($LASTEXITCODE){throw '导出原版失败'}
    Expand-Archive -LiteralPath $pkg -DestinationPath $old
    [void](New-Item -ItemType Directory -Force -Path "$old/scripts")
    Copy-Item -LiteralPath scripts/community.ps1 -Destination "$old/scripts/"
    Copy-Item -LiteralPath deploy/tech-community -Destination "$old/deploy/" -Recurse

    function Invoke-LabStack([string]$Tree,[string]$Step) {
        Push-Location $Tree
        try{
            $codes=$Tree -eq $root
            & ./scripts/community.ps1 $Step -Project $Project -Offline -Offset 20000 -SkipWeb -LocalCodes:$codes
        }finally{Pop-Location}
    }
    function Wait-LabAPI {
        for($i=0;$i -lt 75;$i++){
            try {
                $null=Invoke-RestMethod -NoProxy -TimeoutSec 3 "$env:XNS_API/healthz"
                return
            }catch{Start-Sleep -Milliseconds 500}
        }
        throw '本机演练 API 未就绪'
    }
    function Invoke-Stage([string]$Stage){
        node scripts/tech-community/drill.mjs $Stage $proof
        if($LASTEXITCODE){throw "阶段失败 $Stage"}
    }
    function Invoke-CheckPoint([string]$Stage){
        & ./scripts/tech-community/rehearsal.ps1 $Stage -Project $Project -Proof $proof
    }

    Invoke-LabStack $old 'deps'
    try {
        Invoke-LabStack $old 'build'
        Invoke-LabStack $old 'start'
        Wait-LabAPI
        $mysql="$Project-mysql-1"
        if ((docker port $mysql 3306) -ne '127.0.0.1:23306'){throw '原版 MySQL 地址不符'}
        $env:XNS_BASE_PASS=[Guid]::NewGuid().ToString('N')
        $hash=go run -buildvcs=false ./scripts/tech-community/basehash.go
        if($LASTEXITCODE -or $hash.Length -ne 60){throw '初始化临时基线账号失败'}
        "INSERT INTO users(email,password_hash,nickname) VALUES ('baseline@example.test','$hash','基线记录')" | docker exec -i $mysql sh -c 'MYSQL_PWD=$MYSQL_PASSWORD mysql -ufolio --default-character-set=utf8mb4 folio'
        if($LASTEXITCODE){throw '未能建立原版专用账号'}
        node scripts/tech-community/baseline.mjs $proof
        if($LASTEXITCODE){throw '原版实测失败'}
        $env:XNS_BASE_PASS=''
        Invoke-LabStack $old 'stop'
        Invoke-CheckPoint 'migrate'
        Invoke-LabStack $root 'build'
        Invoke-LabStack $root 'start'
        Wait-LabAPI
        Invoke-Stage 'backfill'
        Invoke-LabStack $root 'pause-worker'
        Invoke-Stage 'enqueue'
        Invoke-LabStack $root 'worker'
        Invoke-Stage 'recovered'
        Invoke-LabStack $root 'stop'
        Invoke-CheckPoint 'rollback'

        # 旧服务绝不复用新版缓存。空 Redis 只绑定单个回环端口，旧 API 仅做可见性回查。
        $cache=docker run -d --rm --pull never --name "$Project-rollback" -p 127.0.0.1:26380:6379 xns-local-redis:8.2.4 redis-server --protected-mode no
        if($LASTEXITCODE -or $cache -notmatch '^[a-f0-9]{64}$'){throw '未能创建独立缓存'}
        $legacy=$null
        try {
            $text=[IO.File]::ReadAllText("$run/local.yaml").Replace('127.0.0.1:26379','127.0.0.1:26380')
            [IO.File]::WriteAllText("$run/legacy.yaml",$text)
            $legacy=Start-Process -WindowStyle Hidden -PassThru -FilePath "$old/tmp/$Project/api.exe" -WorkingDirectory $root -ArgumentList @('-config',"tmp/$Project/legacy.yaml") -RedirectStandardOutput "$run/legacy.log" -RedirectStandardError "$run/legacy.err"
            Wait-LabAPI
            Invoke-Stage 'legacy'
        }finally{
            if($legacy -and !$legacy.HasExited){Stop-Process -InputObject $legacy;[void]$legacy.WaitForExit(5000)}
            $null=docker stop $cache
        }
        Invoke-CheckPoint 'forward'
        Invoke-LabStack $root 'api'
        Wait-LabAPI
        Invoke-Stage 'forward'
        Invoke-CheckPoint 'inspect'
        Write-Host "演练通过。证据和备份分开保存在 $run，请勿打包完整目录"
    }finally{
        $env:XNS_BASE_PASS=''
        Invoke-LabStack $old 'stop'
        Invoke-LabStack $root 'stop'
        Invoke-LabStack $old 'down'
    }
}finally{
    Pop-Location
    foreach($key in $previous.Keys){
        if($null -eq $previous[$key]){ [Environment]::SetEnvironmentVariable($key,[NullString]::Value) }
        else { [Environment]::SetEnvironmentVariable($key,$previous[$key]) }
    }
}
