#Requires -Version 7.0
<#
.SYNOPSIS
  受控预置预算 named volume（P2-10-H4 H4-D 第 1-7 步；不执行首次真实初始化）。

.DESCRIPTION
  对 epoch / data / export 三个固定命名卷：
   1. 检查是否已存在；不存在则创建并写入用途标签；
   2. 存在时校验身份标签，标签不符立即停止（不删除、不改写任何卷）；
   3. 以 helper 容器（root，无网络）执行 budgetctl provision：
      - epoch 卷必须为空，目录 root:root 0755；
      - data 卷必须为空，目录 UID/GID 10001 0700；
      - export 卷建立 packages/anchors 受控子目录；
   4. 复核实际权限/属主；不创建 Epoch、不写账本、不启动 API、不删除任何卷。

  该命令不会执行 budgetctl init/export/advance；首次真实初始化必须另行授权。
#>
[CmdletBinding()]
param(
    [string]$EpochVolume = 'aihealth-budget-epoch',
    [string]$DataVolume = 'aihealth-budget-data',
    [string]$ExportVolume = 'aihealth-budget-export',
    [string]$Image = 'aihealth-budgetctl:local',
    [string]$DataOwner = '10001:10001',
    [string]$DockerExe = 'docker',
    [switch]$WhatIf
)

$ErrorActionPreference = 'Stop'

function Invoke-Docker([string[]]$Arguments, [switch]$AllowFail) {
    $output = & $DockerExe @Arguments 2>&1
    $code = $LASTEXITCODE
    if ($code -ne 0 -and -not $AllowFail) {
        throw "docker $($Arguments -join ' ') 失败（exit=$code）: $output"
    }
    return @{ ExitCode = $code; Output = $output }
}

function Get-VolumeState([string]$name) {
    $result = Invoke-Docker @('volume', 'inspect', $name) -AllowFail
    if ($result.ExitCode -ne 0) {
        return @{ Exists = $false }
    }
    $info = ($result.Output -join '') | ConvertFrom-Json
    $state = $info[0]
    $labels = @{}
    if ($state.Labels) {
        foreach ($prop in $state.Labels.PSObject.Properties) {
            $labels[$prop.Name] = $prop.Value
        }
    }
    return @{ Exists = $true; Info = $state; Labels = $labels }
}

$roles = @(
    @{ Name = $EpochVolume; Role = 'budget-epoch' },
    @{ Name = $DataVolume; Role = 'budget-data' },
    @{ Name = $ExportVolume; Role = 'budget-export' }
)

Write-Host '==> 第 1-2 步：检查 named volume 存在性与用途标签'
foreach ($item in $roles) {
    $state = Get-VolumeState $item.Name
    if (-not $state.Exists) {
        if ($WhatIf) {
            Write-Host "WOULD_CREATE_VOLUME=$($item.Name) role=$($item.Role)"
            continue
        }
        Write-Host "创建命名卷 $($item.Name)（role=$($item.Role)）"
        Invoke-Docker @('volume', 'create', '--label', "aihealth.role=$($item.Role)", '--label', 'aihealth.schema=1', $item.Name) | Out-Null
        continue
    }
    $role = $state.Labels['aihealth.role']
    if (-not $role) {
        throw "卷 $($item.Name) 已存在但没有用途标签（身份未知），停止预置；不得删除或覆盖已有卷"
    }
    if ($role -ne $item.Role) {
        throw "卷 $($item.Name) 用途标签为 $role，期望 $($item.Role)，身份不符，停止预置"
    }
    Write-Host "VOLUME_EXISTS=$($item.Name) role=$role"
}

if ($WhatIf) {
    Write-Host 'PROVISION_VOLUMES_RESULT=DRYRUN（未创建卷、未改权限）'
    exit 0
}

Write-Host '==> 第 3-7 步：helper 受控预置（空卷校验 + 目录/权限/属主）'
$runArgs = @(
    'run', '--rm', '--network', 'none',
    '-v', "$($EpochVolume):/app/budget",
    '-v', "$($DataVolume):/app/data",
    '-v', "$($ExportVolume):/app/export",
    $Image,
    'provision',
    '--epoch-dir', '/app/budget',
    '--data-dir', '/app/data',
    '--export-dir', '/app/export',
    '--data-owner', $DataOwner
)
$result = Invoke-Docker $runArgs
$result.Output | ForEach-Object { Write-Host $_ }

Write-Host '==> 复核卷身份标签'
foreach ($item in $roles) {
    $state = Get-VolumeState $item.Name
    if (-not $state.Exists -or $state.Labels['aihealth.role'] -ne $item.Role) {
        throw "卷 $($item.Name) 预置后身份复核失败"
    }
    Write-Host "VOLUME_READY=$($item.Name) role=$($item.Role) mountpoint=$($state.Info.Mountpoint)"
}

Write-Host 'PROVISION_VOLUMES_RESULT=OK（未创建 Epoch、未启动 API）'
