# PowerShell 7，独立的 Windows x64 本机模型。fetch 只下载并校验公开模型和运行程序。
[CmdletBinding()]
param(
    [ValidateSet('fetch','check','start','switch','stop','status')]
    [string]$Action = 'status',
    [string]$Directory = (Join-Path $PSScriptRoot '../../tmp/models'),
    [string]$Python = 'python',
    [ValidateSet('3.5-4B','4B','1.7B')][string]$Size='4B'
)
$ErrorActionPreference = 'Stop'
$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$dir = [IO.Path]::GetFullPath($Directory)
$run = Join-Path $root 'tmp/models-run'
$repo = 'https://huggingface.co/Xenova/bge-small-zh-v1.5/resolve/75c43b069aac4d136ba6bc1122f995fedcfd2781'
$modelName='qwen3-4b-instruct-2507'
$generation=@('qwen3-4b-instruct-2507-q5.gguf','5bde5e9d883622acb02bf77fe7dcbc56a8b9a9ad4be78a72ca23a532658b4ecb','https://huggingface.co/unsloth/Qwen3-4B-Instruct-2507-GGUF/resolve/a06e946bb6b655725eafa393f4a9745d460374c9/Qwen3-4B-Instruct-2507-Q5_K_M.gguf')
$layout=@('-c','12288','-np','2','-fa','on','-ctk','q8_0','-ctv','q8_0')
if ($Size -eq '3.5-4B') {
    $modelName='qwen3.5-4b'
    $generation=@('qwen3.5-4b-q5.gguf','8814232b85594dcd46c50e5b8b29324a7efe9e746edbe8a3d1df3d3fce7aad39','https://huggingface.co/unsloth/Qwen3.5-4B-GGUF/resolve/e87f176479d0855a907a41277aca2f8ee7a09523/Qwen3.5-4B-Q5_K_M.gguf')
    $layout=@('-c','16384','-np','2','-fa','on','--jinja')
}
if ($Size -eq '1.7B') {
    $modelName='qwen3-1.7b'
    $generation=@('qwen.gguf','061b54daade076b5d3362dac252678d17da8c68f07560be70818cace6590cb1a','https://huggingface.co/Qwen/Qwen3-1.7B-GGUF/resolve/main/Qwen3-1.7B-Q8_0.gguf')
    $layout=@('-c','20480','-np','5')
}
$items = @(
    $generation,
    @('model.onnx', '69a0b846f4f116b5e6aabf9546ea6754d02264f3211a13a1bd69b31b8040749a', "$repo/onnx/model.onnx"),
    @('tokenizer.json', '48cea5d44424912a6fd1ea647bf4fe50b55ab8b1e5879c3275f80e339e8fae26', "$repo/tokenizer.json"),
    @('llama.zip', '77549767d85ad0fa04d8c5823394baad7b24ee032e2f444b065c65d51e125a07', 'https://github.com/ggml-org/llama.cpp/releases/download/b13368/llama-b13368-bin-win-vulkan-x64.zip')
)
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
    $llama = Join-Path $dir 'llama'
    $zip = Join-Path $dir 'llama.zip'
    if ($Action -eq 'fetch' -and !(Test-Path -LiteralPath $llama)) {
        Expand-Archive -LiteralPath $zip -DestinationPath $llama
    }
    # 比对已解压的可执行文件和动态库，避免沿用其他版本的后端。
    $bundle = [IO.Compression.ZipFile]::OpenRead($zip)
    try {
        $valid = @{}
        foreach ($member in $bundle.Entries) {
            if ($member.Name -notmatch '\.(exe|dll)$') { continue }
            $stream = $member.Open()
            try { $valid[$member.Name] = (Get-FileHash -InputStream $stream).Hash }
            finally { $stream.Dispose() }
        }
        $files = Get-ChildItem -LiteralPath $llama -File | Where-Object Extension -in '.exe','.dll'
        foreach ($bin in $files) {
            if ($valid[$bin.Name] -ne (Get-FileHash -LiteralPath $bin.FullName).Hash) { throw "运行库与压缩包不符 $($bin.Name)" }
        }
        if (!(Test-Path -LiteralPath (Join-Path $llama 'llama-server.exe'))) { throw '缺少 llama-server.exe' }
    } finally { $bundle.Dispose() }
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
        @{pid=$p.Id;path=[IO.Path]::GetFullPath($Exe);started=$p.StartTime.ToFileTimeUtc()} | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $run "$Name.json")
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
if ($Action -in 'start','switch') {
    [void](New-Item -ItemType Directory -Force -Path $run)
    $pythonExe = (Get-Command -Name $Python -CommandType Application | Select-Object -First 1).Source
    $server = Join-Path $dir 'llama/llama-server.exe'
    $embedding = Join-Path $PSScriptRoot 'embedding.py'
    Start-ModelProcess 'bge' 18451 $pythonExe @('-I',('"' + $embedding + '"'),'--dir',('"' + $dir + '"'))
    # 切换大小时仅重载此项目托管、绑定回环地址且与模型目录一致的生成服务，保留向量服务。
    if ($Action -eq 'switch') {
        $previous = Get-ModelProcess 'qwen'
        if ($previous) {
            $listener = Get-NetTCPConnection -LocalPort 18450 -State Listen
            if ($previous.Path -ne [IO.Path]::GetFullPath($server) -or $listener.Count -ne 1 -or
                $listener.LocalAddress -ne '127.0.0.1' -or $listener.OwningProcess -ne $previous.Id) {
                throw '模型目录或服务归属不一致，未做切换'
            }
            $loaded=(Invoke-RestMethod -NoProxy -TimeoutSec 5 'http://127.0.0.1:18450/v1/models').data[0].id
            if ($loaded -notin 'qwen3-1.7b','qwen3-4b-instruct-2507','qwen3.5-4b') { throw '未识别当前模型，未做切换' }
            if ($loaded -ne $modelName) {
                Stop-Process -InputObject $previous
                if (!$previous.WaitForExit(5000)) { throw '等待旧模型退出超时' }
            }
        }
    }
    $parameters=@('-m',$generation[0],'-a',$modelName,'--host','127.0.0.1','--port','18450','-ngl','99','--reasoning','off','--no-webui','-lv','2') + $layout
    Start-ModelProcess 'qwen' 18450 $server $parameters
    $actual=(Invoke-RestMethod -NoProxy -TimeoutSec 5 'http://127.0.0.1:18450/v1/models').data.id
    if ($actual -notcontains $modelName) { throw '当前已加载其他模型，请 stop 后重启' }
    $probe = @{model=$modelName;max_tokens=4;messages=@(@{role='user';content='1'})} | ConvertTo-Json -Depth 4
    $null = Invoke-RestMethod -NoProxy -Method Post -TimeoutSec 60 -ContentType 'application/json' -Body $probe -Uri 'http://127.0.0.1:18450/v1/chat/completions'
    Write-Host '已完成本机热身，应用启动时可带 -LocalModels'
}
if ($Action -in 'stop','status') {
    foreach ($name in 'qwen','bge') {
        $p = Get-ModelProcess $name
        if (!$p) { Write-Host "$name 当前未由本脚本托管"; continue }
        if ($Action -eq 'stop') {
            Stop-Process -InputObject $p
            [void]$p.WaitForExit(5000)
        } else { Write-Host "$name $($p.Id)" }
    }
}
