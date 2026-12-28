# PowerShell 7。仅操作独立的 xns* Compose 项目。停机保留数据卷。
[CmdletBinding()]
param(
    [ValidateSet('up','deps','build','start','api','worker','web','status','stop','down','test','topics','pause-worker','pause-api')]
    [string]$Action = 'status',
    [ValidatePattern('^xns[a-z0-9-]{2,24}$')][string]$Project = 'xnsdemo',
    [ValidateRange(0,45000)][int]$Offset = 10000,
    [switch]$Offline,
    [switch]$LocalCodes,
    [switch]$LocalModels,
    [switch]$TitleSearch,
    [switch]$QuoteOnly,
    [switch]$SkipWeb,
    [ValidateRange(1,65535)][int]$WebPort = 5173
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$run = Join-Path $root "tmp/$Project"
[void](New-Item -ItemType Directory -Force $run)
$cfg = Join-Path $run 'local.yaml'
$apiPort = 8080 + $Offset
$ports = @{ MYSQL=3306; REDIS=6379; KAFKA=9092; ES=9200; MINIO=9000; MINIO_CONSOLE=9001 }
$compose = @('compose','-p',$Project,'-f','deploy/docker-compose.yaml')
if ($Offline) { $compose += @('-f','deploy/tech-community/offline.yaml') }
if ($Project -like 'xnsscale*') { $compose += @('-f','deploy/tech-community/scale.yaml') }

function Invoke-Stack {
    & docker @compose @args
    if ($LASTEXITCODE) { throw "Compose 操作失败 $($args[0])" }
}

function Initialize-Topics {
    foreach ($topic in @('folio.events','folio.cleanup','folio.events.dlq')) {
        $config = if ($topic -eq 'folio.events.dlq') { @('--partitions','1','--config','max.message.bytes=2097152') } else { @('--partitions','6') }
        Invoke-Stack exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:29092 --create --if-not-exists --topic $topic @config
    }
}
function Start-Dependencies {
    if ($Offline) {
        Invoke-Stack up -d --no-build --pull never --wait
    } else {
        Invoke-Stack up -d --build --wait
    }
    Initialize-Topics
    Get-Content deploy/minio/lifecycle.json -Raw | & docker @compose exec -T minio sh -ec 'mc alias set folio http://127.0.0.1:9000 "$MINIO_ROOT_USER" "$MINIO_ROOT_PASSWORD" >/dev/null; mc mb --ignore-existing folio/folio; mc anonymous set none folio/folio; mc ilm rule import folio/folio'
    if ($LASTEXITCODE) { throw '初始化私有桶失败' }
}
function Initialize-Settings {
    $text = Get-Content configs/folio.yaml -Encoding utf8 -Raw
    $text = $text.Replace('addr: ":8080"', "addr: `"127.0.0.1:$apiPort`"").Replace('127.0.0.1:8080',"127.0.0.1:$apiPort")
    foreach ($port in $ports.Values) {
        $text = $text.Replace("127.0.0.1:$port", "127.0.0.1:$($port + $Offset)")
    }
    $text = $text.Replace('deploy/keys/',"tmp/$Project/")
    [IO.File]::WriteAllText($cfg, $text)
    $key = Join-Path $run 'private.pem'
    $pub = Join-Path $run 'public.pem'
    if (!(Test-Path $key)) {
        if (Test-Path $pub) { throw '仅找到公钥，请确认本项目密钥是否齐全' }
        & openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out $key 2>$null
        if ($LASTEXITCODE) { throw '生成本机密钥失败' }
    }
    if (!(Test-Path $pub)) {
        & openssl rsa -in $key -pubout -out $pub
        if ($LASTEXITCODE) { throw '提取公钥失败' }
    }
}
function Build-Services {
    Initialize-Settings
    & go build -buildvcs=false -o "$run/" ./cmd/api ./cmd/worker ./cmd/dlq
    if ($LASTEXITCODE) { throw 'Go 构建失败' }
    if (!$SkipWeb) {
        & npm.cmd --prefix web ci --no-audit --no-fund
        if ($LASTEXITCODE) { throw 'Web 依赖安装失败' }
        & npm.cmd --prefix web run build
        if ($LASTEXITCODE) { throw 'Web 构建失败' }
    }
}
function Get-OwnedProcess([string]$Name) {
    $state = Join-Path $run "$Name.json"
    if (!(Test-Path $state)) { return }
    $record = Get-Content $state -Raw | ConvertFrom-Json
    $proc = Get-Process -Id $record.pid -ErrorAction SilentlyContinue
    if (!$proc -or $proc.StartTime.ToFileTimeUtc() -ne $record.start) { return }
    $expected = if ($Name -eq 'web') { (Get-Command node.exe).Source } else { Join-Path $run "$Name.exe" }
    # 旧版状态文件的 path 可能尚未初始化。同时匹配进程开始时间、实际路径和当前项目路径。
    if ($proc.Path -eq $expected -and (!$record.path -or $record.path -eq $expected)) {
        return $proc
    }
}
function Confirm-LocalStack {
    $ids = @(& docker @compose ps --status running -q)
    if ($LASTEXITCODE -or $ids.Count -ne 5) { throw '请先启动当前项目的全部 5 个依赖' }
    foreach ($name in @('mysql','redis','kafka','elasticsearch','minio')) {
        $key = if ($name -eq 'elasticsearch') {'ES'} else {$name.ToUpperInvariant()}
        $port = $ports[$key]
        $bound = & docker @compose port $name $port
        if ($LASTEXITCODE -or $bound -ne "127.0.0.1:$($port + $Offset)") { throw "端口不属于本项目 $($port + $Offset)" }
    }
}
function Wait-LocalService([string]$Name,[Diagnostics.Process]$Process,[string]$Log) {
    $url = if ($Name -eq 'api') { "http://127.0.0.1:$apiPort/readyz" } else { "http://127.0.0.1:$WebPort/" }
    for ($i=0; $i -lt 90; $i++) {
        if ($Process.HasExited) { throw "$Name 未能运行，请检查 $Log.log 和 $Log.err" }
        if ($Name -eq 'worker') {
            # 仅确认初始化后进程仍然存在。历史索引回填进度由搜索实查单独验证。
            if ($i -ge 5) { return }
        } else {
            try {
                $res=Invoke-WebRequest -NoProxy -Uri $url -TimeoutSec 2 -MaximumRedirection 0
                if ($res.StatusCode -eq 200 -and !$Process.HasExited) { return }
            } catch { }
        }
        Start-Sleep -Milliseconds 250
    }
    throw "$Name 等待就绪超时，请检查 $Log.log 和 $Log.err"
}
function Start-LocalService([string]$Name) {
    if (Get-OwnedProcess $Name) { Write-Host "$Name 已在运行，变更配置请先 stop 再 start"; return }
    if ($Name -ne 'worker') {
        $port = if ($Name -eq 'api') { $apiPort } else { $WebPort }
        if (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue) {
            throw "端口 $port 已被占用，未接管现有进程"
        }
    }
    Initialize-Settings
    $exe = Join-Path $run "$Name.exe"
    $params = @('-config',"`"$cfg`"")
    if ($Name -eq 'web') {
        $exe = (Get-Command node.exe).Source
        $env:XNS_API = "http://127.0.0.1:$apiPort"
        $params = @('web/node_modules/vite/bin/vite.js','preview','web','--host','127.0.0.1','--port',$WebPort,'--strictPort')
    }
    if ($Name -eq 'api') {
        $env:XNS_LOCAL_CODES = if ($LocalCodes) { '1' } else { '0' }
    }
    $log = Join-Path $run "$Name-$(Get-Date -Format 'yyyyMMdd-HHmmssfff')"
    $proc = Start-Process -WindowStyle Hidden -WorkingDirectory $root -PassThru -FilePath $exe -ArgumentList $params -RedirectStandardOutput "$log.log" -RedirectStandardError "$log.err"
    if ($proc.HasExited) { throw "进程启动失败，请检查 $log.err" }
    @{pid=$proc.Id;path=[IO.Path]::GetFullPath($exe);start=$proc.StartTime.ToFileTimeUtc()} | ConvertTo-Json | Set-Content (Join-Path $run "$Name.json")
    Wait-LocalService $Name $proc $log
    Write-Host "已启动 $Name，进程 $($proc.Id)，日志 $log.log"
}
function Stop-LocalService([string]$Name) {
    $proc = Get-OwnedProcess $Name
    if ($proc) {
        Stop-Process -InputObject $proc
        $proc.WaitForExit(5000) | Out-Null
    }
}
function Show-Status {
    Invoke-Stack ps
    foreach ($name in @('api','worker','web')) {
        $proc = Get-OwnedProcess $name
        if ($proc) { Write-Host "$name $($proc.Id)" }
    }
    if (Get-OwnedProcess 'api') { Invoke-RestMethod -NoProxy -TimeoutSec 4 "http://127.0.0.1:$apiPort/healthz" | ConvertTo-Json }
    if (Get-OwnedProcess 'web') { Write-Host "小年书 http://127.0.0.1:$WebPort" }
}
# 配置仅供本轮子进程继承，调用者原有变量和目录在异常路径同样恢复。
$previous=@{}
foreach($key in @('XNS_API','XNS_LOCAL_CODES','FOLIO_INTEGRATION','GIN_MODE','XNS_ANSWER_MODE','XNS_RETRIEVAL','XNS_TITLE_URL','XNS_EMBED_URL','XNS_ANSWER_URL','XNS_MODEL','XNS_API_KEY','XNS_AUTHORIZED_ORIGIN','FOLIO_MYSQL_PORT','FOLIO_REDIS_PORT','FOLIO_KAFKA_PORT','FOLIO_ES_PORT','FOLIO_MINIO_PORT','FOLIO_MINIO_CONSOLE_PORT')){
    $previous[$key]=[Environment]::GetEnvironmentVariable($key)
}
Push-Location -LiteralPath $root
try {
    if ($TitleSearch) {
        # 显式开启，服务临时不可用时 Go 自动沿用双语词法查询。
        $env:XNS_TITLE_URL='http://127.0.0.1:18452'
    }
    if ($LocalModels) {
        $env:XNS_ANSWER_MODE=if($QuoteOnly){'model'}else{'chat'}
        $env:XNS_RETRIEVAL='rerank'
        $env:XNS_EMBED_URL='http://127.0.0.1:18451/embed'
        $env:XNS_ANSWER_URL='http://127.0.0.1:18450/v1/chat/completions'
        $env:XNS_MODEL='qwen3.5-4b-thinking'
        if($Action -in 'up','start','api'){
            try{
                $localModel=(Invoke-RestMethod -NoProxy -TimeoutSec 3 'http://127.0.0.1:18450/v1/models').data[0].id
                if($localModel -in 'qwen3-1.7b','qwen3-4b-instruct-2507','qwen3.5-4b','qwen3.5-4b-thinking','qwen3.5-9b','qwen3.5-9b-thinking'){$env:XNS_MODEL=$localModel}
            }catch{
                Write-Host '本机模型尚未就绪，暂时只展示可核验的帖子摘录。'
            }
        }
        $env:XNS_API_KEY=''
        $env:XNS_AUTHORIZED_ORIGIN=''
    }
    foreach ($entry in $ports.GetEnumerator()) {
        Set-Item -Path "Env:FOLIO_$($entry.Key)_PORT" -Value ($entry.Value + $Offset)
    }
    if ($Action -in 'up','deps') { Start-Dependencies }
    if ($Action -in 'up','build') { Build-Services }
    if ($Action -in 'up','start','api','worker','test','web') { Confirm-LocalStack }
    if ($Action -in 'up','start','api') { Start-LocalService 'api' }
    if ($Action -in 'up','start','worker') { Start-LocalService 'worker' }
    if (($Action -in 'up','start','web') -and !$SkipWeb) { Start-LocalService 'web' }
    if ($Action -eq 'topics') { Initialize-Topics }
    if ($Action -eq 'status') { Show-Status }
    if ($Action -eq 'pause-worker') { Stop-LocalService 'worker' }
    if ($Action -eq 'pause-api') { Stop-LocalService 'api' }
    if ($Action -in 'stop','down') {
        foreach ($name in @('web','api','worker')) { Stop-LocalService $name }
        if ($Action -eq 'down') { Invoke-Stack down }
    }
    if ($Action -eq 'test') {
        if ($Offset -ne 0 -or $Project -notmatch '^xns(check|test)') { throw '原项目集成测试地址固定，请使用独立 xnschecks 项目和 -Offset 0' }
        $env:FOLIO_INTEGRATION='1'
        $env:GIN_MODE='release'
        & go test -buildvcs=false -race -p 1 -count=1 ./...
        if ($LASTEXITCODE) { throw '集成测试失败' }
    }
} finally {
    Pop-Location
    foreach($key in $previous.Keys){
        if ($null -eq $previous[$key]) { [Environment]::SetEnvironmentVariable($key,[NullString]::Value) }
        else { [Environment]::SetEnvironmentVariable($key,$previous[$key]) }
    }
}
