#Requires -Version 7.0
<#
.SYNOPSIS
  H4 隔离环境集成验收脚本（P2-10-H4 H4-F）：临时 named volume + helper 容器。

.DESCRIPTION
  在**完全隔离的临时命名卷**（名称必须以 -VolumePrefix 开头，默认 h4test-）上验证：
   1. 卷预置（provision）的空卷/权限/属主检查；
   2. helper 镜像可运行（构建与源码摘要一致性由 build-helper.ps1 负责）；
   3. Epoch 文件 0555 root、data 目录 0700 UID10001、预算文件 0600 UID10001；
   4. API UID 10001 可读 Epoch/运行数据、不可写 Epoch（只读挂载与可写挂载均拒绝）；
   5. 合成测试 Epoch 的 export/verify/advance 全链路（仅临时卷，非生产）；
   6. 候选验证退出码 2；正式验证 exit 0 + VERIFY_RESULT=PASS；
   7. preflight：ACTIVE 时 READY，空卷时 NOT_READY；
   8. 容器重建后数据保持；备份 dry-run/备份/恢复 dry-run 与期望值不匹配拒绝；
   9. 结束时只删除本次创建的 h4test-* 临时卷。

  安全边界：
   - 只接受 h4test-/test- 前缀卷名，拒绝任何生产卷名（aihealth-budget-*）；
   - 不停止/重启任何业务容器，不访问 MySQL/Redis/RAG，不调用外部模型；
   - 合成测试数据写在临时卷内，结束时临时卷被删除。

.NOTES
  这是测试脚本，不是首次真实初始化的授权；生产执行见 deploy/budget/README.md。
#>
[CmdletBinding()]
param(
    [string]$Image = 'aihealth-budgetctl:local',
    [string]$TarImage = 'alpine:3.20',
    [string]$VolumePrefix = 'h4test-',
    [string]$WorkDir = (Join-Path ([System.IO.Path]::GetTempPath()) 'aihealth-h4-integration'),
    [string]$DockerExe = 'docker'
)

$ErrorActionPreference = 'Stop'

if ($VolumePrefix -notmatch '^(h4test-|test-)') {
    throw "VolumePrefix 必须是测试前缀（h4test- 或 test-），拒绝在生产卷名上运行: $VolumePrefix"
}
$epochVol = "$($VolumePrefix)budget-epoch"
$dataVol = "$($VolumePrefix)budget-data"
$exportVol = "$($VolumePrefix)budget-export"
$emptyEpochVol = "$($VolumePrefix)empty-epoch"
$emptyDataVol = "$($VolumePrefix)empty-data"
$emptyExportVol = "$($VolumePrefix)empty-export"
$allTestVolumes = @($epochVol, $dataVol, $exportVol, $emptyEpochVol, $emptyDataVol, $emptyExportVol,
    "$($VolumePrefix)budget-epoch-restored", "$($VolumePrefix)budget-data-restored", "$($VolumePrefix)budget-export-restored")
foreach ($v in $allTestVolumes) {
    if ($v -notlike "$($VolumePrefix)*") { throw "内部错误：非测试卷名 $v" }
}

$script:failures = New-Object System.Collections.Generic.List[string]
function Check([string]$name, [bool]$ok, [string]$detail) {
    if ($ok) {
        Write-Output "CHECK_OK $name"
    } else {
        $script:failures.Add("$name ($detail)")
        Write-Output "CHECK_FAIL $name :: $detail"
    }
}
function Invoke-Docker {
    param([string[]]$Arguments)
    $output = & $DockerExe @Arguments 2>&1
    return @{ ExitCode = $LASTEXITCODE; Output = $output }
}
function Join-Output($values) { return ($values -join "`n") }

$imageInfo = & $DockerExe image inspect $Image 2>&1
if ($LASTEXITCODE -ne 0) {
    throw "helper 镜像不存在: $Image（先运行 deploy/budget/build-helper.ps1）"
}
if (Test-Path $WorkDir) { Remove-Item $WorkDir -Recurse -Force }
New-Item -ItemType Directory -Path $WorkDir -Force | Out-Null

function Cleanup-TestVolumes {
    foreach ($v in $allTestVolumes) {
        & $DockerExe volume rm -f $v 2>&1 | Out-Null
    }
}

try {
    Write-Output '=== STEP 0: reset disposable test volumes ==='
    Cleanup-TestVolumes
    Write-Output '=== STEP 1: create isolated test volumes ==='
    foreach ($pair in @(
            @{ n = $epochVol; r = 'budget-epoch' }, @{ n = $dataVol; r = 'budget-data' }, @{ n = $exportVol; r = 'budget-export' },
            @{ n = $emptyEpochVol; r = 'budget-epoch' }, @{ n = $emptyDataVol; r = 'budget-data' }, @{ n = $emptyExportVol; r = 'budget-export' })) {
        & $DockerExe volume create --label "aihealth.role=$($pair.r)" --label 'aihealth.schema=1' $pair.n | Out-Null
    }
    Write-Output '=== STEP 2: provision-volumes.ps1 on test volumes ==='
    $prov = & (Join-Path $PSScriptRoot 'provision-volumes.ps1') -EpochVolume $epochVol -DataVolume $dataVol -ExportVolume $exportVol -Image $Image -DockerExe $DockerExe *>&1
    $prov | ForEach-Object { Write-Output $_ }
    $provText = Join-Output $prov
    Check 'provision_script' ($LASTEXITCODE -eq 0) "exit=$LASTEXITCODE"
    Check 'provision_marker' ($provText -match 'PROVISION_RESULT=OK') $provText

    Write-Output '=== STEP 3: provisioned perms/owner ==='
    $perm = Invoke-Docker @('run', '--rm', '--network', 'none',
        '-v', "$($epochVol):/app/budget", '-v', "$($dataVol):/app/data", '-v', "$($exportVol):/app/export",
        $TarImage, 'sh', '-c',
        "stat -c 'EPOCH_DIR=%a:%u:%g' /app/budget; stat -c 'DATA_DIR=%a:%u:%g' /app/data; stat -c 'EXPORT_DIR=%a:%u:%g' /app/export")
    $permText = Join-Output $perm.Output
    Check 'epoch_dir_0755_root' ($permText -match 'EPOCH_DIR=755:0:0') $permText
    Check 'data_dir_0700_10001' ($permText -match 'DATA_DIR=700:10001:10001') $permText
    Check 'export_dir_0700_root' ($permText -match 'EXPORT_DIR=700:0:0') $permText

    Write-Output '=== STEP 4: provision refuses unknown file in epoch volume ==='
    Invoke-Docker @('run', '--rm', '--network', 'none', '-v', "$($emptyEpochVol):/app/budget", $TarImage, 'sh', '-c', 'echo x > /app/budget/unknown.bin') | Out-Null
    $refuse = Invoke-Docker @('run', '--rm', '--network', 'none',
        '-v', "$($emptyEpochVol):/app/budget", '-v', "$($emptyDataVol):/app/data",
        $Image, 'provision', '--epoch-dir', '/app/budget', '--data-dir', '/app/data', '--data-owner', '10001:10001')
    Check 'provision_refuses_unknown_file' ($refuse.ExitCode -ne 0) "exit=$($refuse.ExitCode)"

    Write-Output '=== STEP 5: synthetic TEST-ONLY init ==='
    $init = Invoke-Docker @('run', '--rm', '--network', 'none',
        '-v', "$($epochVol):/app/budget", '-v', "$($dataVol):/app/data",
        $Image, 'init', '--epoch', '/app/budget/epoch.json', '--data-dir', '/app/data',
        '--operator', 'h4-synthetic-test', '--data-owner', '10001:10001')
    $init.Output | ForEach-Object { Write-Output $_ }
    $initText = Join-Output $init.Output
    Check 'init' ($init.ExitCode -eq 0 -and $initText -match 'state=LOCAL_COMMITTED') "exit=$($init.ExitCode)"

    Write-Output '=== STEP 6: epoch/anchor perms after init ==='
    $perm2 = Invoke-Docker @('run', '--rm', '--network', 'none',
        '-v', "$($epochVol):/app/budget", '-v', "$($dataVol):/app/data", $TarImage, 'sh', '-c',
        "stat -c 'EPOCH_FILE=%a:%u:%g' /app/budget/epoch.json; stat -c 'ANCHOR=%a:%u:%g' /app/data/llm-callcounter.jsonl.anchor.json")
    $perm2Text = Join-Output $perm2.Output
    Check 'epoch_file_0555_root' ($perm2Text -match 'EPOCH_FILE=555:0:0') $perm2Text
    Check 'anchor_0600_10001' ($perm2Text -match 'ANCHOR=600:10001:10001') $perm2Text

    Write-Output '=== STEP 7: API UID 10001 read-only access ==='
    $apiCheck = Invoke-Docker @('run', '--rm', '--network', 'none', '--user', '10001:10001',
        '-v', "$($epochVol):/app/budget:ro", '-v', "$($dataVol):/app/data",
        $Image, 'check', '--epoch', '/app/budget/epoch.json', '--data-dir', '/app/data')
    Check 'api_uid_reads_budget' ($apiCheck.ExitCode -eq 0 -and (Join-Output $apiCheck.Output) -match 'CHECK_RESULT=SELF_CONSISTENT') "exit=$($apiCheck.ExitCode)"
    $apiWrite = Invoke-Docker @('run', '--rm', '--network', 'none', '--user', '10001:10001',
        '-v', "$($epochVol):/app/budget", $TarImage, 'sh', '-c',
        '(echo evil > /app/budget/evil.txt) 2>/dev/null || echo API_WRITE_EPOCH_DENIED')
    Check 'api_uid_cannot_write_epoch' ((Join-Output $apiWrite.Output) -match 'API_WRITE_EPOCH_DENIED') (Join-Output $apiWrite.Output)
    $apiData = Invoke-Docker @('run', '--rm', '--network', 'none', '--user', '10001:10001',
        '-v', "$($dataVol):/app/data", $TarImage, 'sh', '-c',
        'echo probe > /app/data/probe.bin && echo API_WRITE_DATA_OK && rm -f /app/data/probe.bin')
    Check 'api_uid_readwrite_data' ((Join-Output $apiData.Output) -match 'API_WRITE_DATA_OK') (Join-Output $apiData.Output)

    Write-Output '=== STEP 8: synthetic TEST-ONLY export / verify / advance ==='
    $export = Invoke-Docker @('run', '--rm', '--network', 'none',
        '-v', "$($epochVol):/app/budget", '-v', "$($dataVol):/app/data", '-v', "$($exportVol):/app/export",
        $Image, 'export', '--epoch', '/app/budget/epoch.json', '--data-dir', '/app/data',
        '--package-root', '/app/export/packages', '--anchor-dir', '/app/export/anchors', '--operator', 'h4-synthetic-test')
    $export.Output | ForEach-Object { Write-Output $_ }
    Check 'export_anchored' ($export.ExitCode -eq 0 -and (Join-Output $export.Output) -match 'EXPORT_RESULT=ANCHORED') "exit=$($export.ExitCode)"
    $pkgName = (& $DockerExe run --rm --network none -v "$($exportVol):/app/export:ro" $TarImage ls /app/export/packages | Select-Object -First 1).Trim()
    if (-not $pkgName) { throw '未能读取合成导出包 packageId' }
    $verifyFormal = Invoke-Docker @('run', '--rm', '--network', 'none', '-v', "$($exportVol):/app/export:ro",
        $Image, 'verify', '--package', "/app/export/packages/$pkgName", '--anchor-dir', '/app/export/anchors')
    Check 'verify_formal_pass' ($verifyFormal.ExitCode -eq 0 -and (Join-Output $verifyFormal.Output) -match 'VERIFY_RESULT=PASS') "exit=$($verifyFormal.ExitCode)"
    $verifyCandidate = Invoke-Docker @('run', '--rm', '--network', 'none', '-v', "$($exportVol):/app/export:ro",
        $Image, 'verify', '--package', "/app/export/packages/$pkgName", '--candidate-only')
    Check 'candidate_exit_code_2' ($verifyCandidate.ExitCode -eq 2) "exit=$($verifyCandidate.ExitCode)"
    $advance = Invoke-Docker @('run', '--rm', '--network', 'none',
        '-v', "$($epochVol):/app/budget", '-v', "$($dataVol):/app/data", '-v', "$($exportVol):/app/export",
        $Image, 'advance', '--epoch', '/app/budget/epoch.json', '--data-dir', '/app/data',
        '--package', "/app/export/packages/$pkgName", '--anchor-dir', '/app/export/anchors',
        '--to', 'active', '--confirm', '--data-owner', '10001:10001')
    Check 'advance_active' ($advance.ExitCode -eq 0 -and (Join-Output $advance.Output) -match 'ADVANCE_RESULT=PASS') "exit=$($advance.ExitCode)"

    Write-Output '=== STEP 9: API UID reads ACTIVE state ==='
    $apiActive = Invoke-Docker @('run', '--rm', '--network', 'none', '--user', '10001:10001',
        '-v', "$($epochVol):/app/budget:ro", '-v', "$($dataVol):/app/data", $Image,
        'check', '--epoch', '/app/budget/epoch.json', '--data-dir', '/app/data')
    Check 'api_uid_reads_active' ($apiActive.ExitCode -eq 0 -and (Join-Output $apiActive.Output) -match 'state=ACTIVE') "exit=$($apiActive.ExitCode)"

    Write-Output '=== STEP 10: preflight gate ==='
    $pf = & (Join-Path $PSScriptRoot 'preflight.ps1') -EpochVolume $epochVol -DataVolume $dataVol -ExportVolume $exportVol -Image $Image -DockerExe $DockerExe 2>&1
    $pf | ForEach-Object { Write-Output $_ }
    Check 'preflight_ready' ($LASTEXITCODE -eq 0) "exit=$LASTEXITCODE"
    $null = & (Join-Path $PSScriptRoot 'preflight.ps1') -EpochVolume $emptyEpochVol -DataVolume $emptyDataVol -ExportVolume $emptyExportVol -Image $Image -DockerExe $DockerExe 2>&1
    Check 'preflight_not_ready_on_empty' ($LASTEXITCODE -ne 0) "exit=$LASTEXITCODE"

    Write-Output '=== STEP 11: container recreation persistence ==='
    $sha1 = (& $DockerExe run --rm --network none -v "$($epochVol):/app/budget:ro" $TarImage sha256sum /app/budget/epoch.json).Trim()
    $sha2 = (& $DockerExe run --rm --network none -v "$($epochVol):/app/budget:ro" $TarImage sha256sum /app/budget/epoch.json).Trim()
    Check 'volume_persistence' ($sha1 -eq $sha2) "$sha1 vs $sha2"

    Write-Output '=== STEP 12: backup dry-run / backup / restore dry-run ==='
    $backupRoot = Join-Path $WorkDir 'backups'
    New-Item -ItemType Directory -Path $backupRoot -Force | Out-Null
    & (Join-Path $PSScriptRoot 'backup-volumes.ps1') -BackupDir $backupRoot -EpochVolume $epochVol -DataVolume $dataVol -ExportVolume $exportVol -Image $Image -TarImage $TarImage -DockerExe $DockerExe -WhatIf 2>&1 | ForEach-Object { Write-Output $_ }
    Check 'backup_dryrun' ($LASTEXITCODE -eq 0) "exit=$LASTEXITCODE"
    & (Join-Path $PSScriptRoot 'backup-volumes.ps1') -BackupDir $backupRoot -EpochVolume $epochVol -DataVolume $dataVol -ExportVolume $exportVol -Image $Image -TarImage $TarImage -DockerExe $DockerExe 2>&1 | ForEach-Object { Write-Output $_ }
    Check 'backup_real_test_volumes' ($LASTEXITCODE -eq 0) "exit=$LASTEXITCODE"
    $bk = Get-ChildItem $backupRoot -Directory | Select-Object -First 1
    $snapObj = Get-Content (Join-Path $bk.FullName 'budget-snapshot.json') -Raw | ConvertFrom-Json
    & (Join-Path $PSScriptRoot 'restore-volumes.ps1') -BackupDir $bk.FullName -ExpectedEpochId $snapObj.epoch.epochId -ExpectedRevision ([UInt64]$snapObj.epoch.revision) -WhatIf -Image $Image -TarImage $TarImage -DockerExe $DockerExe -TargetEpochVolume "$($VolumePrefix)restored-epoch" -TargetDataVolume "$($VolumePrefix)restored-data" -TargetExportVolume "$($VolumePrefix)restored-export" 2>&1 | ForEach-Object { Write-Output $_ }
    Check 'restore_dryrun' ($LASTEXITCODE -eq 0) "exit=$LASTEXITCODE"
    $mismatchRejected = $false
    try {
        & (Join-Path $PSScriptRoot 'restore-volumes.ps1') -BackupDir $bk.FullName -ExpectedEpochId $snapObj.epoch.epochId -ExpectedRevision ([UInt64]($snapObj.epoch.revision + 1)) -WhatIf -Image $Image -TarImage $TarImage -DockerExe $DockerExe -TargetEpochVolume "$($VolumePrefix)restored-epoch" -TargetDataVolume "$($VolumePrefix)restored-data" -TargetExportVolume "$($VolumePrefix)restored-export" 2>&1 | Out-Null
    } catch {
        $mismatchRejected = $true
    }
    Check 'restore_rejects_identity_mismatch' $mismatchRejected 'expected rejection'
} finally {
    Write-Output '=== CLEANUP: remove disposable test volumes only ==='
    Cleanup-TestVolumes
    $remaining = & $DockerExe volume ls --format '{{.Name}}' | Where-Object { $_ -like "$($VolumePrefix)*" }
    Write-Output "REMAINING_TEST_VOLUMES=$($remaining -join ',')"
}

if ($script:failures.Count -gt 0) {
    Write-Output "H4_INTEGRATION_RESULT=FAIL count=$($script:failures.Count)"
    $script:failures | ForEach-Object { Write-Output "  - $_" }
    exit 1
}
Write-Output 'H4_INTEGRATION_RESULT=PASS'
exit 0
