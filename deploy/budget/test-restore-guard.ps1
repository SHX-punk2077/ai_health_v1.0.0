#Requires -Version 7.0
<#
.SYNOPSIS
  P2-10-F9 restore-volumes.ps1 G0-G4 正/负向测试（只使用隔离卷与备份副本）。
.DESCRIPTION
  - 正向：用 F7 备份恢复三个全新 f9test-* 卷，校验 verify-backup/check/哈希/权限；
  - 负向：SHA256 不一致、文件缺失、路径穿越、snapshot 篡改、Epoch 不匹配、
    目标卷存在、canonical 卷名、空间不足、ProductionContext 下 API 未停、
    BackupDir 越界/未知文件/helper 镜像不一致、恢复后权限篡改；
  - 生产备份只读；生产卷只读核对前后哈希；不停止/重建任何业务容器；
  - 结束时仅删除本测试明确创建且带 f9test- 前缀/恢复标签的隔离卷。
#>
[CmdletBinding()]
param(
    [string]$SourceBackupDir = 'D:\aihealth-budget-backups\budget-20261128T042333Z',
    [string]$SourceBackupRoot = 'D:\aihealth-budget-backups',
    [string]$Image = 'sha256:7eaebe170adf5add9a3d048b84c10118953d4ec958ccc67725591f50e8f7cacd',
    [string]$TarImage = 'alpine:3.20',
    [string]$ProbeImage = 'alpine:3.20',
    [string]$WorkDir = (Join-Path (Get-Location) 'tmp_go_tmp\f9-restore-tests'),
    [switch]$KeepOnFailure
)
$ErrorActionPreference = 'Stop'
$script:Failures = New-Object System.Collections.Generic.List[string]
$script:Checks = 0
$script:DockerExe = 'docker'
$script:RestoreScript = Join-Path $PSScriptRoot 'restore-volumes.ps1'
$expectedEpochId = 'f5db2df6-4411-4524-9e76-9c58f361c784'
$expectedRevision = 1
$volumePrefix = 'f9test-guard-'
$createdVolumes = New-Object System.Collections.Generic.List[string]

function Check([string]$name, [bool]$ok, [string]$detail) {
    $script:Checks++
    if ($ok) { Write-Output ('CHECK_OK ' + $name) }
    else { $script:Failures.Add($name + ' (' + $detail + ')'); Write-Output ('CHECK_FAIL ' + $name + ' :: ' + $detail) }
}
function Invoke-Docker {
    param([string[]]$ArgList, [switch]$AllowFail)
    $output = & $script:DockerExe @ArgList 2>&1
    $code = $LASTEXITCODE
    if ($code -ne 0 -and -not $AllowFail) { throw ('docker 失败 exit=' + $code + ': ' + (($output | Select-Object -First 3) -join ' | ')) }
    return @{ Code = $code; Output = $output }
}
function Run-Guard {
    param($Params)
    # 使用 splatting 传命名参数；$true 可正确绑定 switch（Confirm/WhatIf/ProductionContext）。
    $out = & $script:RestoreScript @Params *>&1
    $code = $LASTEXITCODE
    return @{ Code = $code; Text = (($out | ForEach-Object { [string]$_ }) -join [Environment]::NewLine) }
}
function New-CaseRoot([string]$name) {
    $root = Join-Path $WorkDir ('root-' + $name + '-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
    New-Item -ItemType Directory -Path $root -Force | Out-Null
    return $root
}
function Copy-BackupAsCase([string]$root) {
    $dest = Join-Path $root 'budget-20261128T000000Z'
    Copy-Item -LiteralPath $SourceBackupDir -Destination $dest -Recurse -Force
    return $dest
}
function Get-Sha([string]$path) { return (Get-FileHash -Algorithm SHA256 -Path $path).Hash.ToUpperInvariant() }
function Set-BackupFileHash([string]$dir, [string]$name) {
    $sumsPath = Join-Path $dir 'SHA256SUMS'
    $lines = @(Get-Content $sumsPath)
    $actual = Get-Sha (Join-Path $dir $name)
    $updated = @()
    foreach ($line in $lines) {
        if ($line -match '^([0-9A-Fa-f]{64})\s+\*?(.+)$' -and $Matches[2].Trim() -eq $name) {
            $updated += ($actual + '  ' + $name)
        } else { $updated += $line }
    }
    Set-Content -Path $sumsPath -Value ($updated -join [Environment]::NewLine) -Encoding utf8
    $manifestPath = Join-Path $dir 'backup.json'
    $m = Get-Content $manifestPath -Raw | ConvertFrom-Json
    foreach ($f in @($m.files)) {
        if ([string]$f.File -eq $name) {
            $f.SHA256 = $actual
            $f.Size = (Get-Item (Join-Path $dir $name)).Length
        }
    }
    $m | ConvertTo-Json -Depth 8 | Set-Content -Path $manifestPath -Encoding utf8
}
function Get-DirFingerprint([string]$dir) {
    $files = Get-ChildItem -LiteralPath $dir -File | Sort-Object Name
    $parts = @()
    foreach ($f in $files) { $parts += ($f.Name + ':' + (Get-Sha $f.FullName)) }
    return ($parts -join '|')
}
function Assert-GuardFails {
    param([string]$case, [hashtable]$Params, [string]$expectPattern)
    $r = Run-Guard $Params
    $ok = ($r.Code -ne 0) -and ($r.Text -match 'RESTORE_RESULT=FAILED') -and ($r.Text -match $expectPattern)
    Check ($case + '.rejected') $ok ('exit=' + $r.Code + ' matched=' + ($r.Text -match $expectPattern) + ' tail=' + (($r.Text -split [Environment]::NewLine | Select-Object -Last 2) -join ' | '))
}

if (-not (Test-Path $script:RestoreScript)) { throw ('restore script not found: ' + $script:RestoreScript) }
if (-not (Test-Path $SourceBackupDir)) { throw ('source backup not found: ' + $SourceBackupDir) }
if (Test-Path $WorkDir) { [System.IO.Directory]::Delete($WorkDir, $true) }
New-Item -ItemType Directory -Path $WorkDir -Force | Out-Null

$sourceFingerprintBefore = Get-DirFingerprint $SourceBackupDir
$prodBefore = (Invoke-Docker @('run', '--rm', '--network', 'none', '-v', 'aihealth-budget-epoch:/app/budget:ro', '-v', 'aihealth-budget-data:/app/data:ro', $ProbeImage, 'sh', '-c', 'sha256sum /app/budget/epoch.json /app/data/*')).Output -join '|'
$apiBefore = (Invoke-Docker @('inspect', 'aihealth-api', '--format', '{{.Id}}|{{.State.StartedAt}}|{{.State.Health.Status}}')).Output -join '|'

# ---------- 正向恢复 ----------
Write-Output '=== CASE: positive isolated restore ==='
$pEpoch = $volumePrefix + 'pos-epoch'
$pData = $volumePrefix + 'pos-data'
$pExport = $volumePrefix + 'pos-export'
foreach ($v in @($pEpoch, $pData, $pExport)) { $createdVolumes.Add([string]$v) }
$pos = Run-Guard ([ordered]@{
        BackupDir = $SourceBackupDir; BackupRoot = $SourceBackupRoot; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision
        TargetEpochVolume = $pEpoch; TargetDataVolume = $pData; TargetExportVolume = $pExport; Image = $Image; TarImage = $TarImage; ProbeImage = $ProbeImage; Confirm = $true
    })
Check 'positive.restore_exit0' ($pos.Code -eq 0) ('exit=' + $pos.Code)
Check 'positive.pending_swap' ($pos.Text -match 'RESTORE_RESULT=PENDING_MANUAL_SWAP') 'missing PENDING_MANUAL_SWAP'
Check 'positive.verify_backup_pass' ($pos.Text -match 'VERIFY_BACKUP_RESULT=PASS') 'verify-backup not PASS'
Check 'positive.check_ready' ($pos.Text -match 'CHECK_RESULT=READY_FOR_API' -and $pos.Text -match 'EXPORT_CHAIN=VERIFIED') 'check not READY/VERIFIED'
$snap = Get-Content (Join-Path $SourceBackupDir 'budget-snapshot.json') -Raw | ConvertFrom-Json
$restored = (Invoke-Docker @('run', '--rm', '--network', 'none', '-v', ($pEpoch + ':/app/budget:ro'), '-v', ($pData + ':/app/data:ro'), '-v', ($pExport + ':/app/export:ro'), $ProbeImage, 'sh', '-c', 'sha256sum /app/budget/epoch.json /app/data/* /app/export/packages/*/manifest.json')).Output -join '|'
Check 'positive.epoch_hash' ($restored -match ([string]$snap.epoch.file.sha256).ToLowerInvariant()) 'epoch hash mismatch'
Check 'positive.ledger_hash' ($restored -match ([string]$snap.ledger.sha256).ToLowerInvariant()) 'ledger hash mismatch'
Check 'positive.anchor_hash' ($restored -match ([string]$snap.anchor.sha256).ToLowerInvariant()) 'anchor hash mismatch'
Check 'positive.watermark_hash' ($restored -match ([string]$snap.watermark.sha256).ToLowerInvariant()) 'watermark hash mismatch'
Check 'positive.manifest_hash' ($restored -match 'c65cec69cc44cae114b0fd7f3cfac09f634388305aede7211daba02b9701f2e4') 'manifest hash mismatch'
$perm = (Invoke-Docker @('run', '--rm', '--network', 'none', '-v', ($pEpoch + ':/app/budget:ro'), '-v', ($pData + ':/app/data:ro'), $ProbeImage, 'sh', '-c', 'stat -c "%n:%a:%u:%g" /app/budget/epoch.json /app/data/llm-callcounter.jsonl /app/data/llm-callcounter.jsonl.anchor.json /app/data/llm-callcounter.jsonl.watermark')).Output -join '|'
Check 'positive.epoch_perm' ($perm -match '/app/budget/epoch.json:555:0:0') 'epoch perm mismatch'
Check 'positive.ledger_perm' ($perm -match '/app/data/llm-callcounter.jsonl:600:10001:10001') 'ledger perm mismatch'

# ---------- 负向：G1 ----------
Write-Output '=== CASE: G1 tampered/missing/path traversal/unknown file ==='
$root = New-CaseRoot 'g1-hash'; $caseDir = Copy-BackupAsCase $root
[System.IO.File]::AppendAllText((Join-Path $caseDir 'budget-data.tar'), 'tamper')
Assert-GuardFails 'g1.hash_mismatch' ([ordered]@{ BackupDir = $caseDir; BackupRoot = $root; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; Image = $Image; WhatIf = $true }) 'G1'

$root = New-CaseRoot 'g1-missing'; $caseDir = Copy-BackupAsCase $root
Remove-Item -LiteralPath (Join-Path $caseDir 'budget-data.tar') -Force
Assert-GuardFails 'g1.missing_file' ([ordered]@{ BackupDir = $caseDir; BackupRoot = $root; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; Image = $Image; WhatIf = $true }) 'G1'

$root = New-CaseRoot 'g1-traversal'; $caseDir = Copy-BackupAsCase $root
$sumsPath = Join-Path $caseDir 'SHA256SUMS'
Add-Content -Path $sumsPath -Value ('0000000000000000000000000000000000000000000000000000000000000000  ../evil') -Encoding utf8
Assert-GuardFails 'g1.path_traversal' ([ordered]@{ BackupDir = $caseDir; BackupRoot = $root; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; Image = $Image; WhatIf = $true }) 'G1'

$root = New-CaseRoot 'g2-unknown'; $caseDir = Copy-BackupAsCase $root
Set-Content -Path (Join-Path $caseDir 'evil.txt') -Value 'x' -Encoding utf8
Assert-GuardFails 'g2.unknown_file' ([ordered]@{ BackupDir = $caseDir; BackupRoot = $root; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; Image = $Image; WhatIf = $true }) 'G2'

# ---------- 负向：G2 snapshot/identity ----------
Write-Output '=== CASE: G2 snapshot mismatch / epoch mismatch / backup root / helper image ==='
$root = New-CaseRoot 'g2-snap'; $caseDir = Copy-BackupAsCase $root
$snapPath = Join-Path $caseDir 'budget-snapshot.json'
$s = Get-Content $snapPath -Raw | ConvertFrom-Json
$s.packageId = 'pkg-20260101T000000Z-00000000'
$s | ConvertTo-Json -Depth 12 | Set-Content -Path $snapPath -Encoding utf8
Set-BackupFileHash $caseDir 'budget-snapshot.json'
Assert-GuardFails 'g2.snapshot_package_mismatch' ([ordered]@{ BackupDir = $caseDir; BackupRoot = $root; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; Image = $Image; WhatIf = $true }) 'G2'

Assert-GuardFails 'g2.epoch_expected_mismatch' ([ordered]@{ BackupDir = $SourceBackupDir; BackupRoot = $SourceBackupRoot; ExpectedEpochId = '00000000-0000-4000-8000-000000000000'; ExpectedRevision = $expectedRevision; Image = $Image; WhatIf = $true }) 'G2'
Assert-GuardFails 'g2.backup_outside_root' ([ordered]@{ BackupDir = $SourceBackupDir; BackupRoot = $WorkDir; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; Image = $Image; WhatIf = $true }) 'G2'
Assert-GuardFails 'g2.helper_image_mismatch' ([ordered]@{ BackupDir = $SourceBackupDir; BackupRoot = $SourceBackupRoot; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; Image = 'alpine:3.20'; WhatIf = $true }) 'G2'

# ---------- 负向：G4 空间 ----------
Write-Output '=== CASE: G4 insufficient space (margin override) ==='
Assert-GuardFails 'g4.space_insufficient' ([ordered]@{ BackupDir = $SourceBackupDir; BackupRoot = $SourceBackupRoot; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; Image = $Image; SafetyMarginBytes = '10995116277760'; WhatIf = $true }) 'G4'

# ---------- 负向：G0 目标/写入者 ----------
Write-Output '=== CASE: G0 target/canonical/production context ==='
$existing = $volumePrefix + 'exists-epoch'
Invoke-Docker @('volume', 'create', '--label', 'aihealth.role=budget-epoch', '--label', 'aihealth.schema=1', $existing) | Out-Null
$createdVolumes.Add($existing)
Assert-GuardFails 'g0.target_exists' ([ordered]@{ BackupDir = $SourceBackupDir; BackupRoot = $SourceBackupRoot; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; TargetEpochVolume = $existing; Image = $Image; WhatIf = $true }) 'G0'
Assert-GuardFails 'g0.canonical_target' ([ordered]@{ BackupDir = $SourceBackupDir; BackupRoot = $SourceBackupRoot; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; TargetEpochVolume = 'aihealth-budget-epoch'; Image = $Image; WhatIf = $true }) 'G0'
Assert-GuardFails 'g0.production_api_running' ([ordered]@{ BackupDir = $SourceBackupDir; BackupRoot = $SourceBackupRoot; ExpectedEpochId = $expectedEpochId; ExpectedRevision = $expectedRevision; TargetEpochVolume = ($volumePrefix + 'prod-epoch-restored'); TargetDataVolume = ($volumePrefix + 'prod-data-restored'); TargetExportVolume = ($volumePrefix + 'prod-export-restored'); Image = $Image; ProductionContext = $true; WhatIf = $true }) 'G0'

# ---------- 负向：恢复后权限篡改（G3/verify-backup 检测） ----------
Write-Output '=== CASE: G3 tampered permissions detected by verifier ==='
Invoke-Docker @('run', '--rm', '--network', 'none', '-v', ($pData + ':/app/data'), $ProbeImage, 'sh', '-c', 'chmod 644 /app/data/llm-callcounter.jsonl.anchor.json') | Out-Null
$verifyArgs = @('run', '--rm', '--network', 'none',
    '-v', ($pEpoch + ':/app/budget:ro'), '-v', ($pData + ':/app/data:ro'), '-v', ($pExport + ':/app/export:ro'),
    '-v', ($SourceBackupDir + ':/backup:ro'), $Image, 'verify-backup',
    '--snapshot', '/backup/budget-snapshot.json', '--epoch', '/app/budget/epoch.json', '--data-dir', '/app/data',
    '--anchor-dir', '/app/export/anchors', '--package-root', '/app/export/packages')
$verifyTampered = Invoke-Docker $verifyArgs -AllowFail
Check 'g3.perm_tamper_detected' ($verifyTampered.Code -ne 0) ('exit=' + $verifyTampered.Code)

# ---------- 环境未变/清理 ----------
Write-Output '=== POST: source backup / production / containers unchanged ==='
$sourceFingerprintAfter = Get-DirFingerprint $SourceBackupDir
Check 'source_backup_unchanged' ($sourceFingerprintBefore -eq $sourceFingerprintAfter) 'source backup changed'
$prodAfter = (Invoke-Docker @('run', '--rm', '--network', 'none', '-v', 'aihealth-budget-epoch:/app/budget:ro', '-v', 'aihealth-budget-data:/app/data:ro', $ProbeImage, 'sh', '-c', 'sha256sum /app/budget/epoch.json /app/data/*')).Output -join '|'
Check 'production_unchanged' ($prodBefore -eq $prodAfter) 'production budget changed'
$apiAfter = (Invoke-Docker @('inspect', 'aihealth-api', '--format', '{{.Id}}|{{.State.StartedAt}}|{{.State.Health.Status}}')).Output -join '|'
Check 'api_container_unchanged' ($apiBefore -eq $apiAfter) 'api container changed'

Write-Output '=== CLEANUP: explicit isolated test volumes only ==='
foreach ($v in @($createdVolumes)) {
    if (-not ($v -like ($volumePrefix + '*'))) { Write-Output ('SKIP_UNEXPECTED_VOLUME=' + $v); continue }
    $refs = (Invoke-Docker @('ps', '-aq', '--filter', ('volume=' + $v)) -AllowFail)
    if ($refs.Code -eq 0 -and @($refs.Output).Count -gt 0) { Write-Output ('SKIP_IN_USE=' + $v); continue }
    $rm = Invoke-Docker @('volume', 'rm', $v) -AllowFail
    Write-Output ('CLEANED_VOLUME=' + $v + ' exit=' + $rm.Code)
}
$left = @((Invoke-Docker @('volume', 'ls', '--format', '{{.Name}}')).Output | Where-Object { $_ -like ($volumePrefix + '*') })
Check 'test_volumes_cleaned' ($left.Count -eq 0) ('left=' + ($left -join ','))

if ($script:Failures.Count -gt 0) {
    Write-Output ('RESTORE_GUARD_TEST_RESULT=FAIL checks=' + $script:Checks + ' failures=' + $script:Failures.Count)
    $script:Failures | ForEach-Object { Write-Output ('  - ' + $_) }
    Write-Output ('WORKDIR_KEPT=' + $WorkDir)
    exit 1
}
[System.IO.Directory]::Delete($WorkDir, $true)
Write-Output ('RESTORE_GUARD_TEST_RESULT=PASS checks=' + $script:Checks)
exit 0
