# PowerShell 7，独立的 Windows x64 本机模型。fetch 只下载并校验公开模型和运行程序。
[CmdletBinding()]
param(
    [ValidateSet('fetch','check','start','switch','stop','status','titles','stop-titles')]
    [string]$Action = 'status',
    [string]$Directory = (Join-Path $PSScriptRoot '../../tmp/models'),
    [string]$Python = 'python',
    [ValidateSet('Vulkan','CUDA')][string]$Backend='Vulkan',
    # 与本机问答服务预留的推理上限一致。快速模式请用不含 Think 的型号。
    [ValidateRange(1,768)][int]$ReasoningBudget=768,
    [string]$TitleIndex,
    [string]$TitlePython,
    [string]$E5Directory=(Join-Path $PSScriptRoot '../../tmp/multilingual-e5'),
    [string]$CrossDirectory=(Join-Path $PSScriptRoot '../../tmp/multilingual-reranker'),
    [ValidateSet('3.5-4B','3.5-4B-Think','3.5-9B','3.5-9B-Think','4B','3-4B-2507','1.7B')][string]$Size='4B'
)
$ErrorActionPreference = 'Stop'
$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$dir = [IO.Path]::GetFullPath($Directory)
$run = Join-Path $root 'tmp/models-run'
$repo = 'https://huggingface.co/Xenova/bge-small-zh-v1.5/resolve/75c43b069aac4d136ba6bc1122f995fedcfd2781'
# 常用 4B 别名和省略参数都选择新一代权重。历史复验需指明旧版本。
if ($Size -eq '4B') { $Size='3.5-4B-Think' }
$activeBudget=0
$thinking=@('--reasoning','off')
if ($Size -notlike '*-Think' -and $PSBoundParameters.ContainsKey('ReasoningBudget')) {
    throw '仅开启推理时可以指定 -ReasoningBudget，4B 默认开启推理'
}
$gpuLayers='99'
if ($Size -in '3.5-4B','3.5-4B-Think') {
    $modelName='qwen3.5-4b'
    $generation=@('qwen3.5-4b-q5.gguf','8814232b85594dcd46c50e5b8b29324a7efe9e746edbe8a3d1df3d3fce7aad39','https://huggingface.co/unsloth/Qwen3.5-4B-GGUF/resolve/e87f176479d0855a907a41277aca2f8ee7a09523/Qwen3.5-4B-Q5_K_M.gguf')
    $layout=@('-c','16384','-np','2','-fa','on','--jinja')
}
elseif ($Size -eq '3-4B-2507') {
    $modelName='qwen3-4b-instruct-2507'
    $generation=@('qwen3-4b-instruct-2507-q5.gguf','5bde5e9d883622acb02bf77fe7dcbc56a8b9a9ad4be78a72ca23a532658b4ecb','https://huggingface.co/unsloth/Qwen3-4B-Instruct-2507-GGUF/resolve/a06e946bb6b655725eafa393f4a9745d460374c9/Qwen3-4B-Instruct-2507-Q5_K_M.gguf')
    $layout=@('-c','12288','-np','2','-fa','on','-ctk','q8_0','-ctv','q8_0')
}
elseif ($Size -in '3.5-9B','3.5-9B-Think') {
    $modelName='qwen3.5-9b'
    $generation=@('qwen3.5-9b-q4.gguf','03b74727a860a56338e042c4420bb3f04b2fec5734175f4cb9fa853daf52b7e8','https://huggingface.co/unsloth/Qwen3.5-9B-GGUF/resolve/3885219b6810b007914f3a7950a8d1b469d598a5/Qwen3.5-9B-Q4_K_M.gguf')
    # 8 GiB 显卡上只开一个生成槽，按可用显存自动分层。
    $layout=@('-c','8192','-np','1','-fa','on','--jinja','-ctk','q8_0','-ctv','q8_0','-b','512','-ub','256','--fit-target','384')
    $gpuLayers='auto'
}
if ($Size -like '*-Think') {
    $modelName+='-thinking'
    $activeBudget=$ReasoningBudget
    $thinking=@('--reasoning','on','--reasoning-format','deepseek','--reasoning-budget',"$activeBudget")
}
if ($Size -eq '1.7B') {
    $modelName='qwen3-1.7b'
    $generation=@('qwen.gguf','061b54daade076b5d3362dac252678d17da8c68f07560be70818cace6590cb1a','https://huggingface.co/Qwen/Qwen3-1.7B-GGUF/resolve/main/Qwen3-1.7B-Q8_0.gguf')
    $layout=@('-c','20480','-np','5')
}
$items = @(
    $generation,
    @('model.onnx', '69a0b846f4f116b5e6aabf9546ea6754d02264f3211a13a1bd69b31b8040749a', "$repo/onnx/model.onnx"),
    @('tokenizer.json', '48cea5d44424912a6fd1ea647bf4fe50b55ab8b1e5879c3275f80e339e8fae26', "$repo/tokenizer.json")
)
$runtime='llama'
$binaryRoot='https://github.com/ggml-org/llama.cpp/releases/download/b13368'
if ($Backend -eq 'CUDA') {
    $runtime='llama-cuda'
    $binaries=@(
        @('llama-b13368-bin-win-cuda-13.5-x64.zip', '587ec596e095bfdfa796197e47a8cd7116e580bf654d853f46fa5dd6e4efe70e', "$binaryRoot/llama-b13368-bin-win-cuda-13.5-x64.zip"),
        @('cudart-llama-bin-win-cuda-13.5-x64.zip', 'c2bf4cc202bfbaaa7a0b75f5082457c3811326947bb216059b72839d844e9cba', "$binaryRoot/cudart-llama-bin-win-cuda-13.5-x64.zip")
    )
} else {
    $binaries=,@('llama.zip', '77549767d85ad0fa04d8c5823394baad7b24ee032e2f444b065c65d51e125a07', "$binaryRoot/llama-b13368-bin-win-vulkan-x64.zip")
}
$items+=$binaries
$llama=Join-Path $dir $runtime
function Confirm-LocalWeights {
    foreach ($entry in $items) {
        $file = Join-Path $dir $entry[0]
        if (!(Test-Path -LiteralPath $file) -and $Action -eq 'fetch') {
            $tmp = "$file.part"
            & curl.exe -fSL -C - --proto '=https' --proto-redir '=https' --retry 4 --retry-all-errors -o $tmp $entry[2]
            if ($LASTEXITCODE) { throw "下载未完成，保留 $tmp" }
            if ((Get-FileHash -LiteralPath $tmp).Hash -ne $entry[1]) { throw "文件摘要不符 $tmp" }
            Move-Item -LiteralPath $tmp -Destination $file
        }
        if ((Get-FileHash -LiteralPath $file).Hash -ne $entry[1]) { throw "文件摘要不符 $file" }
        Write-Host "SHA256 通过 $($entry[0])"
    }
    # 两个后端使用独立目录。仅从已验证的发行包导出缺失文件，不覆盖用户已有文件。
    if ($Action -eq 'fetch') {
        [void](New-Item -ItemType Directory -Path $llama -Force)
    }
    $valid = @{}
    foreach ($archive in $binaries) {
        $bundle = [IO.Compression.ZipFile]::OpenRead((Join-Path $dir $archive[0]))
        try {
            foreach ($member in $bundle.Entries) {
                if ($member.Name -notmatch '\.(exe|dll)$') { continue }
                $stream = $member.Open()
                try { $hash = (Get-FileHash -InputStream $stream).Hash }
                finally { $stream.Dispose() }
                if ($valid.ContainsKey($member.Name) -and $valid[$member.Name] -ne $hash) {
                    throw "重复而不相同的运行库 $($member.Name)"
                }
                $valid[$member.Name]=$hash
                $target=Join-Path $llama $member.Name
                if ($Action -eq 'fetch' -and !(Test-Path -LiteralPath $target)) {
                    [IO.Compression.ZipFileExtensions]::ExtractToFile($member,$target)
                }
            }
        } finally { $bundle.Dispose() }
    }
    $files = Get-ChildItem -LiteralPath $llama -File | Where-Object Extension -in '.exe','.dll'
    foreach ($bin in $files) {
        if ($valid[$bin.Name] -ne (Get-FileHash -LiteralPath $bin.FullName).Hash) { throw "运行库与压缩包不符 $($bin.Name)" }
    }
    if (!(Test-Path -LiteralPath (Join-Path $llama 'llama-server.exe'))) { throw '缺少 llama-server.exe' }
    foreach ($lib in $valid.Keys) {
        if ($lib.EndsWith('.dll') -and !(Test-Path -LiteralPath (Join-Path $llama $lib))) {
            throw "缺少 $lib，请以同一 Backend 重新执行 fetch"
        }
    }
}

function Test-ReasoningChange($State) {
    # 同一模型名可能对应不同预算。旧脚本启动的推理服务固定为 768。
    if ($activeBudget -eq 0) { return $false }
    $lastBudget = $State.reasoningBudget ?? 768
    return [int]$lastBudget -ne $activeBudget
}

function Get-ModelProcess([string]$Name) {
    $state = Join-Path $run "$Name.json"
    if (!(Test-Path -LiteralPath $state)) { return }
    $info = Get-Content -LiteralPath $state -Raw | ConvertFrom-Json
    $p = Get-Process -Id $info.pid -ErrorAction SilentlyContinue
    if ($p -and $p.Path -eq $info.path -and $p.StartTime.ToFileTimeUtc() -eq $info.started) { return $p }
}

function Start-ModelProcess([string]$Name,[int]$Port,[string]$Exe,[string[]]$Arguments) {
    $p = Get-ModelProcess $Name
    if (!$p) {
        if (Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue) {
            throw "端口 $Port 已被占用，未接管其他进程"
        }
        $log = Join-Path $run "$Name-$(Get-Date -Format 'yyyyMMddHHmmssfff')"
        $p = Start-Process -FilePath $Exe -ArgumentList $Arguments -WindowStyle Hidden -PassThru -WorkingDirectory $dir -RedirectStandardOutput "$log.out" -RedirectStandardError "$log.err"
        if ($p.HasExited) { throw "启动失败 $Name，请检查 $log.err" }
        $info=@{pid=$p.Id;path=[IO.Path]::GetFullPath($Exe);started=$p.StartTime.ToFileTimeUtc()}
        if ($Name -eq 'qwen') { $info.reasoningBudget=$activeBudget }
        $info | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $run "$Name.json")
    }
    for ($i=0;$i -lt 100;$i++) {
        if ($p.HasExited) { throw "本机模型服务退出 $Name，请检查 $run" }
        try {
            $null = Invoke-RestMethod -NoProxy -TimeoutSec 2 -Uri "http://127.0.0.1:$Port/health"
            Write-Host "$Name 127.0.0.1:$Port 已就绪"
            return
        } catch { Start-Sleep -Milliseconds 400 }
    }
    throw "$Name 服务就绪超时"
}

if ($Action -eq 'fetch') { [void](New-Item -ItemType Directory -Force -Path $dir) }
if ($Action -in 'fetch','check','start','switch') { Confirm-LocalWeights }
if ($Action -eq 'titles' -or ($Action -in 'start','switch' -and $TitleIndex)) {
    if (!$TitleIndex) { throw '请指定 -TitleIndex 本机已生成的索引目录' }
    [void](New-Item -ItemType Directory -Force -Path $run)
    if (!$TitlePython) { $TitlePython=$Python }
    $interpreter=(Get-Command -Name $TitlePython -CommandType Application | Select-Object -First 1).Source
    $expected=Get-Content -LiteralPath (Join-Path $TitleIndex 'ready.json') -Raw | ConvertFrom-Json
    $argsTitle=@('-I',('"' + (Join-Path $PSScriptRoot 'title_server.py') + '"'))
    foreach($item in @(@('--index',$TitleIndex),@('--e5',$E5Directory),@('--cross',$CrossDirectory))){
        $path=(Resolve-Path -LiteralPath $item[1]).Path
        $argsTitle+=@($item[0],('"' + $path + '"'))
    }
    Start-ModelProcess 'titles' 18452 $interpreter $argsTitle
    $live=Invoke-RestMethod -NoProxy -TimeoutSec 3 'http://127.0.0.1:18452/health'
    if ($live.version -ne $expected.index_sha -or $live.count -ne $expected.count) {
        throw '当前载入的标题索引不同，需要先 stop-titles 再启动'
    }
}
if ($Action -in 'start','switch') {
    [void](New-Item -ItemType Directory -Force -Path $run)
    $pythonExe = (Get-Command -Name $Python -CommandType Application | Select-Object -First 1).Source
    $server = Join-Path $llama 'llama-server.exe'
    $embedding = Join-Path $PSScriptRoot 'embedding.py'
    Start-ModelProcess 'bge' 18451 $pythonExe @('-I',('"' + $embedding + '"'),'--dir',('"' + $dir + '"'))
    # 切换大小时仅重载此项目托管、绑定回环地址且与模型目录一致的生成服务，保留向量服务。
    $previous = Get-ModelProcess 'qwen'
    # 后端切换只允许同一模型目录中两种已知的服务端路径。
    $allowedServers=@((Join-Path $dir 'llama/llama-server.exe'),(Join-Path $dir 'llama-cuda/llama-server.exe'))
    if ($previous -and $previous.Path -notin $allowedServers) {
        throw '模型目录已改变，请先 stop 后启动目标后端'
    }
    $differentRuntime=$previous -and $previous.Path -ne [IO.Path]::GetFullPath($server)
    $differentBudget=$false
    if ($previous) {
        $state=Get-Content -LiteralPath (Join-Path $run 'qwen.json') -Raw | ConvertFrom-Json
        $differentBudget=Test-ReasoningChange $state
    }
    if (($differentRuntime -or $differentBudget) -and $Action -ne 'switch') {
        throw '后端或推理预算已改变，请执行 switch 切换'
    }
    if ($Action -eq 'switch') {
        if ($previous) {
            $listener = Get-NetTCPConnection -LocalPort 18450 -State Listen
            if ($listener.Count -ne 1 -or
                $listener.LocalAddress -ne '127.0.0.1' -or $listener.OwningProcess -ne $previous.Id) {
                throw '模型目录或服务归属不一致，未做切换'
            }
            $loaded=(Invoke-RestMethod -NoProxy -TimeoutSec 5 'http://127.0.0.1:18450/v1/models').data[0].id
            if ($loaded -notin 'qwen3-1.7b','qwen3-4b-instruct-2507','qwen3.5-4b','qwen3.5-4b-thinking','qwen3.5-9b','qwen3.5-9b-thinking') { throw '未识别当前模型，未做切换' }
            if ($differentRuntime -or $differentBudget -or $loaded -ne $modelName) {
                Stop-Process -InputObject $previous
                if (!$previous.WaitForExit(5000)) { throw '等待旧模型退出超时' }
            }
        }
    }
    $parameters=@('-m',$generation[0],'-a',$modelName,'--host','127.0.0.1','--port','18450','-ngl',$gpuLayers,'--no-webui','-lv','2') + $layout + $thinking
    Start-ModelProcess 'qwen' 18450 $server $parameters
    $actual=(Invoke-RestMethod -NoProxy -TimeoutSec 5 'http://127.0.0.1:18450/v1/models').data.id
    if ($actual -notcontains $modelName) { throw '当前已加载其他模型，请用 switch 切换' }
    $probe = @{model=$modelName;max_tokens=4;messages=@(@{role='user';content='1'})} | ConvertTo-Json -Depth 4
    $null = Invoke-RestMethod -NoProxy -Method Post -TimeoutSec 60 -ContentType 'application/json' -Body $probe -Uri 'http://127.0.0.1:18450/v1/chat/completions'
    Write-Host '已完成本机热身，应用启动时可带 -LocalModels'
}
if ($Action -in 'stop','status','stop-titles') {
    $names=if ($Action -eq 'stop-titles') { @('titles') } else { @('qwen','bge','titles') }
    foreach ($name in $names) {
        $p = Get-ModelProcess $name
        if (!$p) { Write-Host "$name 当前未由本脚本托管"; continue }
        if ($Action -in 'stop','stop-titles') {
            Stop-Process -InputObject $p
            [void]$p.WaitForExit(5000)
        } else { Write-Host "$name $($p.Id)" }
    }
}
