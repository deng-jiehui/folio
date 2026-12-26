# 只查询指定的临时容器、公开基础镜像与仓库的声明文件。无挂载、无网络、无公开端口。
$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
$image='debian:bookworm-20261123-slim'
$label=[Guid]::NewGuid().ToString('N')
$version=docker version --format '{{.Server.Version}}'
if($LASTEXITCODE -or !$version){throw '未连接本机引擎'}
Write-Host 'Docker 服务端' $version
$images=docker compose -p xnsexample -f "$root/deploy/docker-compose.yaml" -f "$root/deploy/tech-community/offline.yaml" config --images
if($LASTEXITCODE -or !($images -match 'mysql:') -or !($images -match 'minio:')){throw '离线配置的镜像不全'}
Write-Host '通过 compose config --images'
$hist=docker history --no-trunc --format '{{.ID}}' $image
if($LASTEXITCODE -or !($hist -match '^sha256:[0-9a-f]{64}$')){throw '镜像历史核对失败'}
Write-Host '通过 history --no-trunc'
$id=docker run --pull never --rm -d --network none --label "xns-example=$label" $image sh -c 'echo xns-ok; sleep 6; exit 7'
if($LASTEXITCODE -or $id -notmatch '^[a-f0-9]{64}$'){throw '未能启动临时容器'}
try{
    $found=docker ps --filter "label=xns-example=$label" --no-trunc --format '{{.ID}}'
    if($LASTEXITCODE -or $found -cne $id){throw '查询未准确命中演示实例'}
    Write-Host '通过 ps --filter label'
    $top=docker top $id
    if($LASTEXITCODE -or !($top -match 'sleep')){throw '未看到演示进程'}
    Write-Host '通过 top'
    $lines=docker logs --timestamps $id
    if($LASTEXITCODE -or $lines -notmatch '^\d{4}-\d+-\d+T\S+ xns-ok$'){throw '时间戳不符'}
    Write-Host '通过 logs --timestamps'
    $termination=docker wait $id
    if($LASTEXITCODE -or $termination -ne '7'){throw '等待结束的返回值不符'}
    Write-Host '通过 wait，退出码为 7'
}finally{
    $remains=docker ps --filter "id=$id" --format '{{.ID}}'
    if($remains){$null=docker stop $id}
}

Write-Host '第五套样例'
$services=docker compose -p xnsexample -f "$root/deploy/docker-compose.yaml" -f "$root/deploy/tech-community/offline.yaml" config --services
if($LASTEXITCODE -or 'elasticsearch' -notin $services -or 'redis' -notin $services){throw '无法取得服务名称'}
Write-Host '通过 compose config --services'
$listing=docker image ls --digests --format '{{.Digest}}' $image
if($LASTEXITCODE -or !$listing){throw '不能读取镜像摘要列'}
Write-Host '通过 image ls --digests'
$placed=docker run --pull never --network none --rm -d --read-only --init --tmpfs /tmp:size=4m $image sleep 60
if($LASTEXITCODE -or $placed -notmatch '^[a-f0-9]{64}$'){throw '临时只读容器创建失败'}
try {
    $state=docker inspect --type container --format '{{.HostConfig.ReadonlyRootfs}}:{{.HostConfig.Init}}:{{.HostConfig.NetworkMode}}' $placed
    if($LASTEXITCODE -or $state -cne 'true:true:none'){throw '未使用只读、初始化进程和隔离网络'}
    Write-Host '通过 inspect --type container 与 --read-only、--init'
    $value=docker exec $placed sh -ec 'printf xns-test >/tmp/example; cat /tmp/example'
    if($LASTEXITCODE -or $value -cne 'xns-test'){throw '临时挂载读写失败'}
    Write-Host '通过独立 tmpfs 读写'
    $short=docker ps -q --filter "id=$placed"
    if($LASTEXITCODE -or $short -cne $placed.Substring(0,12)){throw '短编号不符'}
    Write-Host '通过 ps -q'
    $full=docker ps -q --no-trunc --filter "ancestor=$image" --filter "id=$placed"
    if($LASTEXITCODE -or $full -cne $placed){throw '镜像筛选或完整编号不符'}
    Write-Host '通过 ps -q --no-trunc 和 ancestor'
    $ports=docker port $placed
    if($LASTEXITCODE -or $ports){throw '断网实例不应发布端口'}
    Write-Host '通过 port 空映射检查'
}finally{
    $null=docker stop --time 2 $placed
    if($LASTEXITCODE){throw '临时实例未能停止'}
}
