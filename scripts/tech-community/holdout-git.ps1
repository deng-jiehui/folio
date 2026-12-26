# 只在系统临时目录中新建合成仓库，未配置远端。禁止将调用者工作树或索引带入实验。
$ErrorActionPreference='Stop'
foreach($variable in 'GIT_DIR','GIT_WORK_TREE','GIT_INDEX_FILE','GIT_COMMON_DIR','GIT_OBJECT_DIRECTORY','GIT_ALTERNATE_OBJECT_DIRECTORIES'){
    if([Environment]::GetEnvironmentVariable($variable)){throw '当前存在自定义 Git 工作路径，请在独立会话验证'}
}
$repo=Join-Path ([IO.Path]::GetTempPath()) ('xns-example-'+[Guid]::NewGuid().ToString('N'))
$null=New-Item -ItemType Directory -Path $repo
$empty=New-Item -ItemType Directory -Path (Join-Path $repo 'empty-hooks')
$options=@('-C',$repo,'-c',"core.hooksPath=$($empty.FullName)",'-c','user.name=Demo','-c','user.email=demo@example.test',
    '-c','commit.gpgSign=false','-c','tag.gpgSign=false','-c','core.fsmonitor=false','-c','maintenance.auto=false','-c','color.ui=false')
function Invoke-SampleGit([string[]]$GitArgs){
    $result=git @options @GitArgs
    if($LASTEXITCODE){throw "合成仓库命令失败 $($GitArgs[0])"}
    $result
}
function Confirm-GitOutput([string[]]$GitArgs,[string]$Test){
    $result=(Invoke-SampleGit $GitArgs) -join '|'
    if($result -cnotmatch $Test){throw "未通过 $($GitArgs[0]) 的输出检查"}
    Write-Host "通过 $($GitArgs -join ' ')"
}
git --version
$null=Invoke-SampleGit @('init','--quiet','--initial-branch=main',"--template=$($empty.FullName)")
if(!(Test-Path -LiteralPath "$repo/.git/HEAD")){throw '未能建立独立仓库'}
$null=Invoke-SampleGit @('config','--local','core.autocrlf','false')
[IO.File]::WriteAllText("$repo/.gitattributes","*.txt text eol=lf`n")
[IO.File]::WriteAllText("$repo/notes.txt","first`n")
$null=Invoke-SampleGit @('add','--','.gitattributes','notes.txt')
$null=Invoke-SampleGit @('commit','--quiet','-m','base')
$null=Invoke-SampleGit @('switch','--quiet','-c','topic')
[IO.File]::WriteAllText("$repo/topic.txt","second`n")
$null=Invoke-SampleGit @('add','--','topic.txt')
$null=Invoke-SampleGit @('commit','--quiet','-m','change')
$null=Invoke-SampleGit @('switch','--quiet','main')
Confirm-GitOutput @('cherry','main','topic') '^\+ '
$null=Invoke-SampleGit @('merge','--quiet','--no-ff','topic','-m','merge')
$null=Invoke-SampleGit @('tag','sample-tag')
Confirm-GitOutput @('describe','--tags','--exact-match','HEAD') '^sample-tag$'
Confirm-GitOutput @('shortlog','-sn','HEAD') '^\s*3\s+'
Confirm-GitOutput @('log','--merges','--format=%s') '^merge$'
Confirm-GitOutput @('log','--first-parent','--format=%s') '^merge\|base$'
Confirm-GitOutput @('config','--show-origin','--get','core.autocrlf') 'file:.*false'
Confirm-GitOutput @('config','--local','--show-scope','--get','core.autocrlf') '^local\s+false'
Confirm-GitOutput @('check-attr','eol','--','notes.txt') '^notes.txt: eol: lf$'
Confirm-GitOutput @('ls-files','--eol','--','notes.txt') 'i/lf\s+w/lf'
Confirm-GitOutput @('grep','--cached','first') 'notes.txt:first'
Confirm-GitOutput @('range-diff','HEAD^1..topic','HEAD^1..topic') '= .*change'
Confirm-GitOutput @('rev-list','--count','HEAD') '^3$'
Confirm-GitOutput @('rev-list','--count','--merges','HEAD') '^1$'
Confirm-GitOutput @('branch','--contains','HEAD') '^\* main$'
Confirm-GitOutput @('diff','--stat','HEAD^1','HEAD') 'topic.txt'
Confirm-GitOutput @('diff','--numstat','HEAD^1','HEAD') '^1\s+0\s+topic.txt$'
Confirm-GitOutput @('show-ref','--verify','refs/heads/main') ' refs/heads/main$'
Confirm-GitOutput @('rev-parse','--is-inside-work-tree') '^true$'
$bare=Join-Path $repo 'empty.git'
$null=Invoke-SampleGit @('init','--quiet','--bare',"--template=$($empty.FullName)",$bare)
Confirm-GitOutput @('-C','empty.git','rev-parse','--is-inside-work-tree') '^false$'

Write-Host '第五套样例'
Confirm-GitOutput @('cat-file','-t','HEAD') '^commit$'
Confirm-GitOutput @('cat-file','-s','HEAD:notes.txt') '^6$'
Confirm-GitOutput @('symbolic-ref','-q','HEAD') '^refs/heads/main$'
Confirm-GitOutput @('log','--no-merges','--topo-order','--format=%s') '^change\|base$'
Confirm-GitOutput @('ls-tree','-r','--name-only','HEAD') 'notes\.txt\|topic\.txt'
Confirm-GitOutput @('tag','--points-at','HEAD') '^sample-tag$'
Confirm-GitOutput @('check-ref-format','--branch','work/log') '^work/log$'
Confirm-GitOutput @('merge-base','--is-ancestor','topic','main') '^$'
Confirm-GitOutput @('branch','--merged','main') 'topic'
Confirm-GitOutput @('show','-s','--format=%s','HEAD') '^merge$'
Confirm-GitOutput @('diff','--quiet') '^$'
Confirm-GitOutput @('rev-parse','--show-toplevel') 'xns-example-[0-9a-f]+$'
Confirm-GitOutput @('rev-parse','--is-shallow-repository') '^false$'
Confirm-GitOutput @('for-each-ref','--sort=refname','--format=%(refname:short)','refs/heads/') '^main\|topic$'
Confirm-GitOutput @('diff','--name-only','HEAD^1','HEAD') '^topic.txt$'
Confirm-GitOutput @('diff','--name-status','HEAD^1','HEAD') '^A\s+topic.txt$'
$null=Invoke-SampleGit @('tag','v2')
$null=Invoke-SampleGit @('tag','v10')
Confirm-GitOutput @('tag','--sort=-version:refname','--list','v*') '^v10\|v2$'
function Confirm-GitNonzero([string[]]$GitArgs,[int]$Expected){
    $result=git @options @GitArgs 2>$null
    if($LASTEXITCODE -ne $Expected -or $result){throw "退出状态异常 $($GitArgs[0])"}
    Write-Host "通过 $($GitArgs -join ' ')，预期退出码 $Expected"
}
Confirm-GitNonzero @('check-ref-format','--branch','work..log') 128
Confirm-GitNonzero @('merge-base','--is-ancestor','main','topic') 1
Confirm-GitNonzero @('diff','--quiet','HEAD^1','HEAD') 1
Confirm-GitNonzero @('config','--local','--get','xns.missing') 1
$null=Invoke-SampleGit @('switch','--quiet','--detach','HEAD')
Confirm-GitNonzero @('symbolic-ref','-q','HEAD') 1
$null=Invoke-SampleGit @('switch','--quiet','main')
