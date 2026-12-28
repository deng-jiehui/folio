# 仅通过 status 装载参数与纯函数，不启动、切换或终止任何模型。
$ErrorActionPreference = 'Stop'
$scriptPath = Join-Path $PSScriptRoot 'models.ps1'

function Read-LaunchSettings([hashtable]$Extra) {
    . $scriptPath status @Extra 6>$null
    [pscustomobject]@{
        Name = $modelName
        File = $generation[0]
        Flags = $thinking -join ' '
        Budget = $activeBudget
        Changed = Test-ReasoningChange @{reasoningBudget=768}
        NoChange = Test-ReasoningChange @{reasoningBudget=$activeBudget}
        Legacy = Test-ReasoningChange @{}
    }
}

$normal = Read-LaunchSettings @{}
$middle = Read-LaunchSettings @{Size='4B'; ReasoningBudget=384}
$quick = Read-LaunchSettings @{Size='3.5-4B'}
if ($normal.Name -ne 'qwen3.5-4b-thinking' -or $normal.Budget -ne 768 -or
    $normal.Changed -or $normal.Legacy -or $normal.Flags -notlike '*--reasoning-budget 768') {
    throw '默认推理设置或早期状态复用有误'
}
if ($middle.Name -ne $normal.Name -or $middle.File -ne $normal.File -or
    $middle.Budget -ne 384 -or !$middle.Changed -or !$middle.Legacy -or $middle.NoChange -or
    $middle.Flags -notlike '*--reasoning-budget 384') {
    throw '同型号调整预算时必须重载服务'
}
if ($quick.Name -ne 'qwen3.5-4b' -or $quick.File -ne $normal.File -or
    $quick.Budget -ne 0 -or $quick.Flags -ne '--reasoning off') {
    throw '快速模式配置有误'
}
foreach ($bad in @(@{ReasoningBudget=0}, @{ReasoningBudget=769}, @{Size='3.5-4B';ReasoningBudget=384})) {
    $failed = $false
    try { $null = Read-LaunchSettings $bad } catch { $failed = $true }
    if (!$failed) { throw '无效模式或预算未拒绝' }
}
Write-Host '4B 权重复用、预算边界及重载判定通过'
