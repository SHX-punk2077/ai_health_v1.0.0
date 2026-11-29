#Requires -Version 7.0
<#
.SYNOPSIS
  API 启动前置检查（P2-10-H4 H4-D 第 8 步门禁；只读，不启动 API）。

.DESCRIPTION
  以 helper 容器只读挂载三个预算卷，执行：
    budgetctl check --require-active --audit-anchor-dir
  要求：Epoch 合法 ACTIVE + 账本/水位/anchor 自洽 + 导出包/包外锚点/anchors.jsonl 正式验证通过。

  退出码：0 = READY；非 0 = NOT_READY。不得在未通过时启动 API（推荐叠加
  deploy/docker-compose.budget-guard.yml 让 Compose 自动门禁）。
#>
[CmdletBinding()]
param(
    [string]$EpochVolume = 'aihealth-budget-epoch',
    [string]$DataVolume = 'aihealth-budget-data',
    [string]$ExportVolume = 'aihealth-budget-export',
    [string]$Image = 'aihealth-budgetctl:local',
    [string]$DockerExe = 'docker'
)

$ErrorActionPreference = 'Stop'

$argsList = @(
    'run', '--rm', '--network', 'none',
    '-v', "$($EpochVolume):/app/budget:ro",
    '-v', "$($DataVolume):/app/data:ro",
    '-v', "$($ExportVolume):/app/export:ro",
    $Image,
    'check',
    '--epoch', '/app/budget/epoch.json',
    '--data-dir', '/app/data',
    '--anchor-dir', '/app/export/anchors',
    '--package-root', '/app/export/packages',
    '--require-active',
    '--audit-anchor-dir'
)
$output = & $DockerExe @argsList 2>&1
$code = $LASTEXITCODE
$output | ForEach-Object { Write-Host $_ }
if ($code -eq 0) {
    Write-Host 'PREFLIGHT_RESULT=READY（允许正式使用预算卷启动 API）'
    exit 0
}
Write-Host 'PREFLIGHT_RESULT=NOT_READY（禁止启动 API；保持 fail-closed）'
exit 1
