# 只读入口测试。错误项目、缺文件和不符的校验值都必须在运行 Docker 之前停止。
$ErrorActionPreference='Stop'
$root=(Resolve-Path "$PSScriptRoot/../..").Path
$script="$PSScriptRoot/restore-lab.ps1"
$unexpected='xnsbaseline'+(Get-Random -Minimum 10000000 -Maximum 99999999)
function Assert-Rejected([string]$Name,[string]$Pattern){
    try{
        & $script -Project $Name -Sha256 ('a' * 64)
    } catch {
        if($_.Exception.Message -notmatch $Pattern){throw}
        return
    }
    throw '未拒绝异常输入'
}
$procVars=@('MYSQL_ROOT_PASSWORD','MYSQL_PASSWORD')
$before=@{}
foreach($key in $procVars){$before[$key]=[Environment]::GetEnvironmentVariable($key)}
$location=$PWD.Path
Assert-Rejected 'xnsfinal' 'Project'
Assert-Rejected $unexpected '缺少基线文件'
if((Test-Path "$root/tmp/$unexpected") -or $location -ne $PWD.Path){throw '改变了目录'}
$fixture=New-Item -ItemType Directory -Path "$root/tmp/$unexpected"
$null=New-Item -ItemType File -Path "$($fixture.FullName)/baseline.json"
('-- test' * 1024) | Set-Content -LiteralPath "$($fixture.FullName)/before.sql"
Assert-Rejected $unexpected '备份摘要不符'
foreach($key in $procVars){
    if($before[$key] -cne [Environment]::GetEnvironmentVariable($key)){throw '污染调用者环境'}
}
# 错配另一篇文章、伪造路径都必须在读取桶之前停止。
$demo=Get-Content -Raw -LiteralPath "$PSScriptRoot/demo.json"|ConvertFrom-Json
$posts=foreach($post in $demo.posts){@{id=[Guid]::NewGuid().ToString();key=$post.key;title=$post.title}}
@{posts=$posts}|ConvertTo-Json|Set-Content -LiteralPath "$($fixture.FullName)/baseline.json"
$pair=foreach($item in $posts){"posts/$($item.id)/abcdefghijklm234567.md"}
foreach($keys in @(@($pair[1],$pair[0]),@($pair[0],'posts/../bad.md'))){
    try{
        & "$PSScriptRoot/restore-objects.ps1" -Project $unexpected -Keys $keys
    }catch{
        if($_.Exception.Message -notmatch '对象归属'){throw}
        continue
    }
    throw '未拒绝不属于本帖的对象'
}
Write-Host '通过。错误项目、缺失备份、错误摘要、错配对象和非预期路径均在容器启动前终止。'
