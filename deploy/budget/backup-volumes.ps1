#Requires -Version 7.0
<#
.SYNOPSIS
  预算 named volume 安全备份（P2-10-H4 E5）；只读，不停止/重启任何服务。

.DESCRIPTION
  1. 校验三个卷存在且用途标签匹配；
  2. 以 helper 容器只读挂载预算卷执行 budgetctl snapshot：
     备份前一致性校验（账本/水位/anchor 自洽，API 锁文件存在则拒绝）；
  3. 以 alpine tar --numeric-owner 分别打包 epoch/data/export 三个卷（保留权限/属主）；
  4. 生成 SHA256SUMS 与 backup.json（卷名、标签、大小、哈希、快照文件）。

  前置：必须先由运维停止 API（本脚本不会停止业务服务）。API 运行中会因锁文件/水位
  前进导致 snapshot 拒绝，这是 fail-closed 设计。

  不删除、不改写任何卷；不读取秘密；不调用模型。
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$BackupDir,
    [string]$EpochVolume = 'aihealth-budget-epoch',
    [string]$DataVolume = 'aihealth-budget-data',
    [string]$ExportVolume = 'aihealth-budget-export',
    [string]$Image = 'aihealth-budgetctl:local',
    [string]$TarImage = 'alpine:3.20',
    [string]$DockerExe = 'docker',
    [switch]$WhatIf
)

$ErrorActionPreference = 'Stop'

function Invoke-Docker([string[]]$Arguments) {
    $output = & $DockerExe @Arguments 2>&1
    $code = $LASTEXITCODE
    if ($code -ne 0) {
        throw "docker $($Arguments -join ' ') 失败（exit=$code）: $output"
    }
    return $output
}

function Get-VolumeState([string]$name, [string]$role) {
    $raw = Invoke-Docker @('volume', 'inspect', $name)
    $info = (($raw -join '') | ConvertFrom-Json)[0]
    $labels = @{}
    if ($info.Labels) {
        foreach ($prop in $info.Labels.PSObject.Properties) { $labels[$prop.Name] = $prop.Value }
    }
    if (-not $labels['aihealth.role']) {
        throw "卷 $name 缺少用途标签，拒绝备份（身份未知）"
    }
    if ($labels['aihealth.role'] -ne $role) {
        throw "卷 $name 用途标签 $($labels['aihealth.role']) 与期望 $role 不符，拒绝备份"
    }
    return @{ Info = $info; Labels = $labels }
}

$volumes = @(
    @{ Role = 'budget-epoch'; Name = $EpochVolume },
    @{ Role = 'budget-data'; Name = $DataVolume },
    @{ Role = 'budget-export'; Name = $ExportVolume }
)
foreach ($v in $volumes) {
    $v.State = Get-VolumeState $v.Name $v.Role
}

$stamp = (Get-Date).ToUniversalTime().ToString('yyyyMMddTHHmmssZ')
$backupRoot = Join-Path $BackupDir "budget-$stamp"
if (Test-Path $backupRoot) {
    throw "备份目录已存在，拒绝覆盖: $backupRoot"
}

if ($WhatIf) {
    Write-Host "WOULD_BACKUP volumes=$($volumes.Name -join ',') target=$backupRoot"
    Write-Host 'BACKUP_RESULT=DRYRUN'
    exit 0
}

New-Item -ItemType Directory -Path $backupRoot -Force | Out-Null
Write-Host "==> 备份目录: $backupRoot"

Write-Host '==> 一致性快照（备份前门禁）'
$snapshotArgs = @(
    'run', '--rm', '--network', 'none',
    '-v', "$($EpochVolume):/app/budget:ro",
    '-v', "$($DataVolume):/app/data:ro",
    '-v', "$($ExportVolume):/app/export:ro",
    '-v', "$($backupRoot):/backup",
    $Image,
    'snapshot',
    '--epoch', '/app/budget/epoch.json',
    '--data-dir', '/app/data',
    '--anchor-dir', '/app/export/anchors',
    '--out', '/backup/budget-snapshot.json'
)
Invoke-Docker $snapshotArgs | ForEach-Object { Write-Host $_ }

Write-Host '==> 打包三个命名卷（保留权限/属主）'
$fileEntries = @()
foreach ($v in $volumes) {
    $tarName = "$($v.Role).tar"
    $tarArgs = @(
        'run', '--rm', '--network', 'none',
        '-v', "$($v.Name):/src:ro",
        '-v', "$($backupRoot):/backup",
        $TarImage,
        'tar', '--numeric-owner', '-cpf', "/backup/$tarName", '-C', '/src', '.'
    )
    Invoke-Docker $tarArgs | Out-Null
    $full = Join-Path $backupRoot $tarName
    $hash = (Get-FileHash -Algorithm SHA256 -Path $full).Hash
    $size = (Get-Item $full).Length
    $fileEntries += @{ File = $tarName; SHA256 = $hash; Size = $size }
    Write-Host "BACKUP_VOLUME=$($v.Role) file=$tarName size=$size sha256=$hash"
}

$snapshotPath = Join-Path $backupRoot 'budget-snapshot.json'
if (-not (Test-Path $snapshotPath)) {
    throw '缺少 budget-snapshot.json，备份失败'
}
$snapshotHash = (Get-FileHash -Algorithm SHA256 -Path $snapshotPath).Hash
$snapshotSize = (Get-Item $snapshotPath).Length
$fileEntries += @{ File = 'budget-snapshot.json'; SHA256 = $snapshotHash; Size = $snapshotSize }

$sums = $fileEntries | ForEach-Object { "$($_.SHA256)  $($_.File)" }
$sums | Set-Content -Path (Join-Path $backupRoot 'SHA256SUMS') -Encoding utf8

$manifest = [ordered]@{
    schemaVersion = 1
    tool          = 'deploy/budget/backup-volumes.ps1'
    createdAt     = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
    helperImage   = $Image
    tarImage      = $TarImage
    volumes       = @($volumes | ForEach-Object { [ordered]@{ role = $_.Role; name = $_.Name; labels = $_.State.Labels } })
    files         = $fileEntries
    snapshotFile  = 'budget-snapshot.json'
}
$manifest | ConvertTo-Json -Depth 6 | Set-Content -Path (Join-Path $backupRoot 'backup.json') -Encoding utf8

Write-Host "BACKUP_RESULT=OK dir=$backupRoot"
