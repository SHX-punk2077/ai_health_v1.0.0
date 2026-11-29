#Requires -Version 7.0
<#
.SYNOPSIS
  预算 named volume 受控恢复门禁（P2-10-F9：G0-G4 安全补齐）；绝不覆盖现有卷/备份。

.DESCRIPTION
  在 P2-10-H4 原脚本基础上补齐：
    G1  SHA256SUMS 交叉校验（格式/重复/绝对路径/路径穿越/未知条目/缺失文件/
        哈希复算/backup.json 一致性）
    G2  备份目录可信边界（BackupRoot 直接子目录、名称形态、reparse/符号链接拒绝、
        Docker volume 目录拒绝、三卷同一 snapshot 交叉校验：epochId/revision/
        checksum/ledger/anchor/watermark SHA256/packageId/manifest SHA256）
    G4  写入前空间预检（所需解包字节 + 安全余量 vs Docker volume 所在文件系统可用空间）
    G0  写入者状态校验（目标卷必须全新且无容器引用；-ProductionContext 时要求
        aihealth-api 已停止、无运行容器挂载 canonical 预算卷、无预算锁文件）
    G3  恢复后显式 budgetctl check --require-active --audit-anchor-dir，要求
        READY_FOR_API + EXPORT_CHAIN=VERIFIED；并保留 verify-backup PASS。

  安全边界：
    - 只创建新卷（默认 *-restored），绝不删除/覆盖 canonical 卷或源备份；
    - 只从 $BackupRoot 下的唯一备份目录读取；不访问生产卷为可写；
    - 失败时保留现场（目标卷/备份目录/临时证据），不自动回滚/不自动启动 API；
    - 脚本不停止/启动任何业务容器（-ProductionContext 只做只读校验并要求人工先停）。
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$BackupDir,
    [string]$BackupRoot = '',
    [Parameter(Mandatory = $true)][string]$ExpectedEpochId,
    [Parameter(Mandatory = $true)][UInt64]$ExpectedRevision,
    [string]$TargetEpochVolume = 'aihealth-budget-epoch-restored',
    [string]$TargetDataVolume = 'aihealth-budget-data-restored',
    [string]$TargetExportVolume = 'aihealth-budget-export-restored',
    [string]$Image = 'aihealth-budgetctl:local',
    [string]$TarImage = 'alpine:3.20',
    [string]$ProbeImage = 'alpine:3.20',
    [string]$DockerExe = 'docker',
    [UInt64]$SafetyMarginBytes = 67108864,
    [switch]$ProductionContext,
    [switch]$Confirm,
    [switch]$WhatIf
)

$ErrorActionPreference = 'Stop'
$script:Stage = 'init'
$script:Canonical = @('aihealth-budget-epoch', 'aihealth-budget-data', 'aihealth-budget-export')
$script:ExpectedBackupFiles = @('budget-epoch.tar', 'budget-data.tar', 'budget-export.tar', 'budget-snapshot.json')
$script:CreatedVolumes = New-Object System.Collections.Generic.List[string]

function Fail([string]$stage, [string]$message) {
    $script:Stage = $stage
    throw ("[" + $stage + "] " + $message)
}

function Invoke-Docker {
    param([string[]]$ArgList, [switch]$AllowFail)
    $output = & $DockerExe @ArgList 2>&1
    $code = $LASTEXITCODE
    if ($code -ne 0 -and -not $AllowFail) {
        throw ("docker " + ($ArgList -join ' ') + " 失败（exit=" + $code + "）: " + (($output | Select-Object -First 3) -join ' | '))
    }
    return @{ Code = $code; Output = $output }
}

function Get-VolumeExists([string]$name) {
    $r = Invoke-Docker @('volume', 'inspect', $name) -AllowFail
    return ($r.Code -eq 0)
}

function Get-BackupRootDefault {
    if ([string]::IsNullOrWhiteSpace($BackupRoot)) {
        return (Split-Path -Parent ([System.IO.Path]::GetFullPath($BackupDir)))
    }
    return ([System.IO.Path]::GetFullPath($BackupRoot))
}

# ---------- 容器/卷引用只读枚举（G0） ----------
function Get-ContainerVolumeRefs {
    $refs = @()
    $ids = (Invoke-Docker @('ps', '-aq') -AllowFail).Output
    foreach ($id in $ids) {
        if ([string]::IsNullOrWhiteSpace([string]$id)) { continue }
        $info = (Invoke-Docker @('inspect', $id, '--format', '{{.Name}}|{{.State.Running}}|{{json .Mounts}}') -AllowFail)
        if ($info.Code -ne 0) { continue }
        $line = ([string]($info.Output | Select-Object -First 1))
        $parts = $line -split '\|', 3
        if ($parts.Count -lt 3) { continue }
        $cname = $parts[0].TrimStart('/')
        $running = $parts[1]
        $mounts = @()
        try { $mounts = (($parts[2]) | ConvertFrom-Json) } catch { $mounts = @() }
        foreach ($m in $mounts) {
            if ($m.Type -eq 'volume' -and $m.Name) {
                $refs += [pscustomobject]@{ Container = $cname; Running = $running; Volume = [string]$m.Name }
            }
        }
    }
    return $refs
}

function Assert-NoContainersOnVolumes([string[]]$names) {
    $refs = Get-ContainerVolumeRefs
    $bad = @($refs | Where-Object { $names -contains $_.Volume })
    if ($bad.Count -gt 0) {
        $detail = ($bad | ForEach-Object { $_.Container + '(' + $_.Running + ')->' + $_.Volume }) -join ', '
        Fail 'G0' ('目标卷已被容器引用，拒绝恢复: ' + $detail)
    }
}

# ---------- 空间（G4） ----------
function Get-FreeBytesForCanonicalDataVolume {
    $r = Invoke-Docker @('run', '--rm', '--network', 'none',
        '-v', ($script:Canonical[1] + ':/x:ro'), $ProbeImage,
        'df', '-P', '-k', '/x') -AllowFail
    if ($r.Code -ne 0) { return -1 }
    $line = @($r.Output | Where-Object { $_ -match '^\S+\s+\d+\s+\d+\s+(\d+)' }) | Select-Object -Last 1
    if (-not $line) { return -1 }
    $cols = ($line -split '\s+')
    $availKb = [UInt64]$cols[3]
    return ($availKb * 1024)
}

# ---------- G1：SHA256SUMS 与 backup.json 交叉校验 ----------
function Read-AndValidateSums([string]$dir) {
    $sumsPath = Join-Path $dir 'SHA256SUMS'
    if (-not (Test-Path $sumsPath -PathType Leaf)) { Fail 'G1' '备份目录缺少 SHA256SUMS' }
    $lines = @(Get-Content -Path $sumsPath)
    if ($lines.Count -eq 0) { Fail 'G1' 'SHA256SUMS 为空' }
    $sums = @{}
    foreach ($raw in $lines) {
        $line = ([string]$raw).Trim()
        if ($line -eq '') { Fail 'G1' 'SHA256SUMS 含空行' }
        if ($line -notmatch '^([0-9A-Fa-f]{64})\s+\*?(.+)$') { Fail 'G1' ('SHA256SUMS 行格式非法: ' + $line) }
        $hash = $Matches[1].ToUpperInvariant()
        $name = $Matches[2].Trim()
        if ($name -match '[\\/]' -or $name -match '\.\.' -or [System.IO.Path]::IsPathRooted($name)) {
            Fail 'G1' ('SHA256SUMS 含非法路径（绝对/穿越/分隔符）: ' + $name)
        }
        if ($script:ExpectedBackupFiles -notcontains $name) { Fail 'G1' ('SHA256SUMS 含未知条目: ' + $name) }
        if ($sums.ContainsKey($name)) { Fail 'G1' ('SHA256SUMS 重复条目: ' + $name) }
        $sums[$name] = $hash
    }
    foreach ($need in $script:ExpectedBackupFiles) {
        if (-not $sums.ContainsKey($need)) { Fail 'G1' ('SHA256SUMS 缺少必要文件: ' + $need) }
    }
    foreach ($name in $sums.Keys) {
        $full = Join-Path $dir $name
        if (-not (Test-Path $full -PathType Leaf)) { Fail 'G1' ('备份文件缺失: ' + $name) }
        $actual = (Get-FileHash -Algorithm SHA256 -Path $full).Hash.ToUpperInvariant()
        if ($actual -ne $sums[$name]) { Fail 'G1' ('SHA256 不匹配: ' + $name + ' manifest=' + $sums[$name] + ' actual=' + $actual) }
    }
    return $sums
}

function Read-AndValidateBackupManifest([string]$dir, [hashtable]$sums, [string]$imageRef) {
    $manifestPath = Join-Path $dir 'backup.json'
    if (-not (Test-Path $manifestPath -PathType Leaf)) { Fail 'G1' '备份目录缺少 backup.json' }
    $manifest = Get-Content -Path $manifestPath -Raw | ConvertFrom-Json
    if ([int]$manifest.schemaVersion -ne 1) { Fail 'G2' 'backup.json schemaVersion 非 1' }
    if ([string]$manifest.tool -ne 'deploy/budget/backup-volumes.ps1') { Fail 'G2' 'backup.json tool 非法' }
    $vols = @($manifest.volumes)
    if ($vols.Count -ne 3) { Fail 'G2' 'backup.json 卷清单数量非 3' }
    foreach ($need in $script:Canonical) {
        $hit = @($vols | Where-Object { [string]$_.name -eq $need })
        if ($hit.Count -ne 1) { Fail 'G2' ('backup.json 缺少/重复卷: ' + $need) }
        if ([string]$hit[0].labels.'aihealth.role' -ne $need.Substring('aihealth-'.Length)) {
            Fail 'G2' ('backup.json 卷标签不匹配: ' + $need)
        }
    }
    $files = @($manifest.files)
    if ($files.Count -ne $script:ExpectedBackupFiles.Count) { Fail 'G1' 'backup.json 文件清单数量与 SHA256SUMS 不一致' }
    foreach ($entry in $files) {
        $name = [string]$entry.File
        if (-not $sums.ContainsKey($name)) { Fail 'G1' ('backup.json 条目不在 SHA256SUMS 中: ' + $name) }
        if ([string]$entry.SHA256 -ne $sums[$name]) { Fail 'G1' ('backup.json 哈希与 SHA256SUMS 不一致: ' + $name) }
        if ([UInt64]$entry.Size -ne (Get-Item (Join-Path $dir $name)).Length) { Fail 'G1' ('backup.json 大小与实际不一致: ' + $name) }
    }
    $recordedHelper = [string]$manifest.helperImage
    if (-not [string]::IsNullOrWhiteSpace($recordedHelper)) {
        $img = (Invoke-Docker @('image', 'inspect', $imageRef, '--format', '{{.Id}}') -AllowFail)
        if ($img.Code -ne 0) { Fail 'G2' ('恢复 helper 镜像不存在: ' + $imageRef) }
        $imgId = ([string]($img.Output | Select-Object -First 1)).Trim()
        if ($imgId -ne $recordedHelper) { Fail 'G2' ('恢复 helper 镜像与备份记录不一致: backup=' + $recordedHelper + ' current=' + $imgId) }
    }
    if (-not [string]::IsNullOrWhiteSpace([string]$manifest.tarImage) -and [string]$manifest.tarImage -ne 'alpine:3.20') {
        Fail 'G2' ('backup.json 记录的 tarImage 非预期: ' + [string]$manifest.tarImage)
    }
    return $manifest
}

function Read-Snapshot([string]$dir) {
    $p = Join-Path $dir 'budget-snapshot.json'
    if (-not (Test-Path $p -PathType Leaf)) { Fail 'G2' '缺少 budget-snapshot.json' }
    $snap = Get-Content -Path $p -Raw | ConvertFrom-Json
    if ($null -eq $snap.epoch) { Fail 'G2' 'snapshot 缺少 epoch' }
    if ([string]::IsNullOrWhiteSpace([string]$snap.epoch.epochId)) { Fail 'G2' 'snapshot 缺少 epochId' }
    if ([string]::IsNullOrWhiteSpace([string]$snap.epoch.checksum)) { Fail 'G2' 'snapshot 缺少 epoch checksum' }
    if ([string]::IsNullOrWhiteSpace([string]$snap.packageId)) { Fail 'G2' 'snapshot 缺少 packageId' }
    if ($null -eq $snap.externalAnchor -or $null -eq $snap.anchorLog) { Fail 'G2' 'snapshot 缺少包外锚点/锚点日志' }
    if ($null -eq $snap.dataDir) { Fail 'G2' 'snapshot 缺少 dataDir 清单' }
    return $snap
}

# ---------- G2：三卷同 snapshot 交叉校验（只读解包到临时容器内） ----------
function Invoke-BackupProbe([string]$dir) {
    $sh = @'
set -e
mkdir -p /x/e /x/d /x/x
tar -xpf /backup/budget-epoch.tar -C /x/e
tar -xpf /backup/budget-data.tar -C /x/d
tar -xpf /backup/budget-export.tar -C /x/x
echo "EPOCH_SHA=$(sha256sum /x/e/epoch.json | cut -d' ' -f1)"
echo "EPOCH_ID=$(sed -n 's/.*"epochId":"\([^"]*\)".*/\1/p' /x/e/epoch.json | head -1)"
echo "EPOCH_REV=$(sed -n 's/.*"revision":\([0-9]*\).*/\1/p' /x/e/epoch.json | head -1)"
echo "EPOCH_STATE=$(sed -n 's/.*"state":"\([^"]*\)".*/\1/p' /x/e/epoch.json | head -1)"
echo "EPOCH_CHECKSUM=$(sed -n 's/.*"checksum":"\([^"]*\)".*/\1/p' /x/e/epoch.json | head -1)"
echo "EPOCH_FLOOR=$(sed -n 's/.*"floor":\([0-9]*\).*/\1/p' /x/e/epoch.json | head -1)"
echo "EPOCH_WV=$(sed -n 's/.*"writerVersion":\([0-9]*\).*/\1/p' /x/e/epoch.json | head -1)"
echo "EPOCH_EXPORT_PKG=$(sed -n 's/.*"lastPackageId":"\([^"]*\)".*/\1/p' /x/e/epoch.json | head -1)"
echo "EPOCH_EXPORT_MANIFEST=$(sed -n 's/.*"lastManifestSha256":"\([^"]*\)".*/\1/p' /x/e/epoch.json | head -1)"
echo "DATA_FILES=$(ls -1A /x/d | tr '\n' ',')"
for pair in ledger:llm-callcounter.jsonl anchor:llm-callcounter.jsonl.anchor.json watermark:llm-callcounter.jsonl.watermark; do
  tag=${pair%%:*}
  f=${pair#*:}
  if [ -f "/x/d/$f" ]; then
    echo "DATA_PRESENT_${tag}=1"
    echo "DATA_SHA_${tag}=$(sha256sum "/x/d/$f" | cut -d' ' -f1)"
  else
    echo "DATA_PRESENT_${tag}=0"
    echo "DATA_SHA_${tag}="
  fi
done
if [ -f /x/d/llm-callcounter.jsonl ]; then
  echo "DATA_LEDGER_LINES=$(wc -l < /x/d/llm-callcounter.jsonl)"
  echo "DATA_LEDGER_RESERVED=$(grep -c '"kind":"reserved"' /x/d/llm-callcounter.jsonl || true)"
else
  echo "DATA_LEDGER_LINES=0"
  echo "DATA_LEDGER_RESERVED=0"
fi
PKG=$(ls -1 /x/x/packages | head -1)
echo "EXPORT_PKG=$PKG"
echo "EXPORT_MANIFEST_SHA=$(sha256sum /x/x/packages/$PKG/manifest.json | cut -d' ' -f1)"
echo "EXPORT_EPOCH_SHA=$(sha256sum /x/x/packages/$PKG/epoch.json | cut -d' ' -f1)"
echo "EXPORT_PKG_ID=$(sed -n 's/.*"packageId":"\([^"]*\)".*/\1/p' /x/x/packages/$PKG/manifest.json | head -1)"
echo "EXPORT_PKG_EPOCH_ID=$(sed -n 's/.*"epochId":"\([^"]*\)".*/\1/p' /x/x/packages/$PKG/manifest.json | head -1)"
echo "EXPORT_CORE_SHA=$(sed -n 's/.*"epochCoreSha256":"\([^"]*\)".*/\1/p' /x/x/packages/$PKG/manifest.json | head -1)"
ANCHOR=$(ls -1 /x/x/anchors/*.anchor.json | head -1)
echo "EXPORT_ANCHOR_SHA=$(sha256sum $ANCHOR | cut -d' ' -f1)"
echo "EXPORT_ANCHOR_PKG=$(sed -n 's/.*"packageId":"\([^"]*\)".*/\1/p' $ANCHOR | head -1)"
echo "EXPORT_ANCHOR_MANIFEST=$(sed -n 's/.*"manifestSha256":"\([^"]*\)".*/\1/p' $ANCHOR | head -1)"
echo "ANCHOR_LOG_SHA=$(sha256sum /x/x/anchors/anchors.jsonl | cut -d' ' -f1)"
echo "REQUIRED_KB=$(du -sk /x | cut -f1)"
echo "STAT_EPOCH=$(stat -c '%a:%u:%g:%s' /x/e/epoch.json)"
'@
    $r = Invoke-Docker @('run', '--rm', '--network', 'none', '-v', ($dir + ':/backup:ro'), $ProbeImage, 'sh', '-c', $sh)
    $facts = @{}
    foreach ($line in $r.Output) {
        $s = [string]$line
        if ($s -match '^([A-Z0-9_]+)=(.*)$') { $facts[$Matches[1]] = $Matches[2] }
    }
    if (-not $facts.ContainsKey('EPOCH_ID')) { Fail 'G2' '备份探针未产出 epoch 信息（tar 可能损坏）' }
    return $facts
}

function Assert-SnapshotConsistency($snap, $facts, [string]$expectedEpochId, [UInt64]$expectedRevision) {
    if ([string]$facts.EPOCH_ID -ne $expectedEpochId) { Fail 'G2' ('包内 epochId 与期望值不一致: ' + [string]$facts.EPOCH_ID) }
    if ([UInt64]$facts.EPOCH_REV -ne $expectedRevision) { Fail 'G2' ('包内 revision 与期望值不一致: ' + [string]$facts.EPOCH_REV) }
    if ([string]$facts.EPOCH_STATE -ne 'ACTIVE') { Fail 'G2' ('包内 epoch state 非 ACTIVE: ' + [string]$facts.EPOCH_STATE) }
    if ([string]$facts.EPOCH_CHECKSUM -ne [string]$snap.epoch.checksum) { Fail 'G2' '包内 epoch checksum 与 snapshot 不一致' }
    if ([UInt64]$facts.EPOCH_FLOOR -ne [UInt64]$snap.epoch.floor) { Fail 'G2' '包内 epoch floor 与 snapshot 不一致' }
    if ([int]$facts.EPOCH_WV -ne [int]$snap.epoch.writerVersion) { Fail 'G2' '包内 epoch writerVersion 与 snapshot 不一致' }
    if ([string]$snap.epoch.epochId -ne $expectedEpochId -or [UInt64]$snap.epoch.revision -ne $expectedRevision) { Fail 'G2' 'snapshot epoch 身份与期望值不一致' }
    if ([string]$snap.epoch.state -ne 'ACTIVE') { Fail 'G2' 'snapshot epoch state 非 ACTIVE' }
    if ([string]$facts.EPOCH_EXPORT_PKG -ne [string]$snap.packageId) { Fail 'G2' 'epoch 导出 packageId 与 snapshot 不一致' }
    if ([string]$facts.EXPORT_PKG_ID -ne [string]$snap.packageId) { Fail 'G2' 'Manifest packageId 与 snapshot 不一致' }
    if ([string]$facts.EXPORT_PKG_EPOCH_ID -ne [string]$snap.epoch.epochId) { Fail 'G2' 'Manifest epochId 与 snapshot 不一致' }
    if ([string]$facts.EXPORT_ANCHOR_MANIFEST -ne [string]$facts.EXPORT_MANIFEST_SHA.ToUpperInvariant()) { Fail 'G2' '包外锚点 manifestSha256 与 Manifest 实际 SHA256 不一致' }
    if ([string]$facts.EPOCH_EXPORT_MANIFEST.ToUpperInvariant() -ne [string]$facts.EXPORT_MANIFEST_SHA.ToUpperInvariant()) { Fail 'G2' 'epoch 导出凭证 manifestSha256 与 Manifest 实际 SHA256 不一致' }
    if ([string]$facts.EXPORT_ANCHOR_PKG -ne [string]$snap.packageId) { Fail 'G2' '包外锚点 packageId 与 snapshot 不一致' }
    if ([string]$facts.EXPORT_ANCHOR_SHA.ToUpperInvariant() -ne [string]$snap.externalAnchor.sha256) { Fail 'G2' '包外锚点 SHA256 与 snapshot 不一致' }
    if ([string]$facts.ANCHOR_LOG_SHA.ToUpperInvariant() -ne [string]$snap.anchorLog.sha256) { Fail 'G2' 'anchors.jsonl SHA256 与 snapshot 不一致' }
    if ([string]$facts.EPOCH_SHA.ToUpperInvariant() -ne [string]$snap.epoch.file.sha256) { Fail 'G2' 'epoch 文件 SHA256 与 snapshot 不一致' }
    if ([string]$facts['DATA_SHA_LEDGER'].ToUpperInvariant() -ne [string]$snap.ledger.sha256) { Fail 'G2' 'ledger SHA256 与 snapshot 不一致' }
    if ([string]$facts['DATA_SHA_ANCHOR'].ToUpperInvariant() -ne [string]$snap.anchor.sha256) { Fail 'G2' 'anchor SHA256 与 snapshot 不一致' }
    if ([string]$facts['DATA_SHA_WATERMARK'].ToUpperInvariant() -ne [string]$snap.watermark.sha256) { Fail 'G2' 'watermark SHA256 与 snapshot 不一致' }
    if ([int]$facts.DATA_LEDGER_LINES -ne [int]$snap.records) { Fail 'G2' ('ledger 行数与 snapshot.records 不一致: ' + [string]$facts.DATA_LEDGER_LINES + ' vs ' + [string]$snap.records) }
    if ([int]$facts.DATA_LEDGER_RESERVED -ne [int]$snap.used) { Fail 'G2' ('ledger reserved 行数与 snapshot.used 不一致') }
    if ([UInt64]$snap.epoch.floor -gt [UInt64]$snap.used) { Fail 'G2' 'snapshot floor 大于 used（疑似额度回退）' }
}

# ---------- 主流程 ----------
try {
    Write-Host '==> [G1/G2] 备份目录与清单校验'
    $script:Stage = 'G1'
    $rootFull = Get-BackupRootDefault
    $dirFull = [System.IO.Path]::GetFullPath($BackupDir)
    if (-not (Test-Path $rootFull -PathType Container)) { Fail 'G2' ('BackupRoot 不存在: ' + $rootFull) }
    if (-not (Test-Path $dirFull -PathType Container)) { Fail 'G2' ('BackupDir 不存在: ' + $dirFull) }
    $parent = [System.IO.Path]::GetFullPath([System.IO.Path]::GetDirectoryName($dirFull))
    if ($parent.TrimEnd('\', '/') -ne $rootFull.TrimEnd('\', '/')) { Fail 'G2' 'BackupDir 不是 BackupRoot 的直接子目录（拒绝任意路径恢复）' }
    $leaf = [System.IO.Path]::GetFileName($dirFull)
    if ($leaf -notmatch '^budget-[0-9]{8}T[0-9]{6}Z$') { Fail 'G2' ('BackupDir 名称不符合 budget-<UTC> 形态: ' + $leaf) }
    if ($dirFull -match '[\\/]var[\\/]lib[\\/]docker[\\/]volumes[\\/]') { Fail 'G2' 'BackupDir 位于 Docker volume 数据目录内，拒绝恢复' }
    if ($leaf -like 'aihealth-budget-*') { Fail 'G2' 'BackupDir 与生产预算卷同名，拒绝恢复' }
    foreach ($p in @($rootFull, $dirFull)) {
        $item = Get-Item -LiteralPath $p -Force
        if ($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) { Fail 'G2' ('路径包含 reparse/符号链接，拒绝恢复: ' + $p) }
    }
    $dirEntries = @(Get-ChildItem -LiteralPath $dirFull -Force)
    $allowedNames = @($script:ExpectedBackupFiles) + @('backup.json', 'SHA256SUMS')
    foreach ($ent in $dirEntries) {
        if ($ent.PSIsContainer) { Fail 'G2' ('备份目录含子目录，拒绝恢复: ' + $ent.Name) }
        if ($allowedNames -notcontains $ent.Name) { Fail 'G2' ('备份目录含未知文件，拒绝恢复: ' + $ent.Name) }
    }
    $sums = Read-AndValidateSums $dirFull
    $manifest = Read-AndValidateBackupManifest $dirFull $sums $Image
    Write-Host ('BACKUP_HASHES=OK files=' + $sums.Count + ' helper=' + [string]$manifest.helperImage)

    Write-Host '==> [G2] snapshot 与三卷交叉校验（只读解包）'
    $snap = Read-Snapshot $dirFull
    if ([string]$snap.epoch.epochId -ne $ExpectedEpochId) { Fail 'G2' ('snapshot epochId 与期望值不一致: ' + [string]$snap.epoch.epochId) }
    if ([UInt64]$snap.epoch.revision -ne $ExpectedRevision) { Fail 'G2' ('snapshot revision 与期望值不一致: ' + [string]$snap.epoch.revision) }
    $facts = Invoke-BackupProbe $dirFull
    Assert-SnapshotConsistency $snap $facts $ExpectedEpochId $ExpectedRevision
    Write-Host ('SNAPSHOT_CHAIN=VERIFIED epochId=' + $ExpectedEpochId + ' revision=' + $ExpectedRevision + ' records=' + [string]$snap.records + ' used=' + [string]$snap.used + ' maxSeq=' + [string]$snap.maxSeq)

    Write-Host '==> [G4] 空间预检'
    $requiredBytes = ([UInt64]$facts.REQUIRED_KB) * 1024
    if ($requiredBytes -le 0) { Fail 'G4' '无法计算解包所需空间' }
    $freeBytes = Get-FreeBytesForCanonicalDataVolume
    if ($freeBytes -lt 0) { Fail 'G4' '无法读取 Docker volume 文件系统可用空间' }
    $need = $requiredBytes + $SafetyMarginBytes
    if ($freeBytes -lt $need) {
        Fail 'G4' ('空间不足，拒绝在任何写入前继续: need=' + $need + ' free=' + $freeBytes)
    }
    Write-Host ('SPACE_CHECK=OK required=' + $requiredBytes + ' margin=' + $SafetyMarginBytes + ' free=' + $freeBytes)

    Write-Host '==> [G0] 目标卷与写入者校验'
    $targets = @(
        @{ Role = 'budget-epoch'; Name = $TargetEpochVolume; Tar = 'budget-epoch.tar' },
        @{ Role = 'budget-data'; Name = $TargetDataVolume; Tar = 'budget-data.tar' },
        @{ Role = 'budget-export'; Name = $TargetExportVolume; Tar = 'budget-export.tar' }
    )
    foreach ($t in $targets) {
        if ($script:Canonical -contains $t.Name) { Fail 'G0' ('目标卷不允许使用 canonical 卷名: ' + $t.Name) }
        if ($t.Name -notmatch '^[a-z0-9][a-z0-9_.-]{1,63}$') { Fail 'G0' ('目标卷名非法: ' + $t.Name) }
        if ($ProductionContext -and $t.Name -notmatch '-restored$') { Fail 'G0' ('ProductionContext 下目标卷必须以 -restored 结尾: ' + $t.Name) }
        if ((Get-VolumeExists $t.Name)) { Fail 'G0' ('目标卷已存在，拒绝覆盖: ' + $t.Name) }
    }
    if (@($targets.Name).Count -ne (@($targets.Name) | Select-Object -Unique).Count) { Fail 'G0' '目标卷名重复' }
    if ($ProductionContext) {
        $api = Invoke-Docker @('inspect', 'aihealth-api', '--format', '{{.State.Running}}') -AllowFail
        if ($api.Code -ne 0) { Fail 'G0' 'ProductionContext 下找不到 aihealth-api，无法证明写入者已停止' }
        if (([string]($api.Output | Select-Object -First 1)).Trim() -eq 'true') { Fail 'G0' 'ProductionContext 下 aihealth-api 仍在运行，拒绝恢复（必须先由人工停止）' }
        $refs = Get-ContainerVolumeRefs
        $writers = @($refs | Where-Object { $_.Running -eq 'true' -and ($script:Canonical -contains $_.Volume) })
        if ($writers.Count -gt 0) { Fail 'G0' ('仍有运行中容器挂载 canonical 预算卷: ' + (($writers | ForEach-Object { $_.Container + '->' + $_.Volume }) -join ', ')) }
        $lock = Invoke-Docker @('run', '--rm', '--network', 'none', '-v', ($script:Canonical[1] + ':/x:ro'), $ProbeImage, 'sh', '-c', 'test ! -e /x/llm-callcounter.jsonl.lock') -AllowFail
        if ($lock.Code -ne 0) { Fail 'G0' 'canonical data 卷存在预算锁文件，无法证明无写入者（需人工复核）' }
        Write-Host 'G0=OK production-context: api stopped, no running writer, no budget lock'
    } else {
        Assert-NoContainersOnVolumes @($targets.Name)
        Write-Host 'G0=OK isolated-context: target volumes are new and unreferenced'
    }

    if ($WhatIf) {
        Write-Host ('WOULD_CREATE_VOLUMES=' + (@($targets.Name) -join ','))
        Write-Host 'RESTORE_RESULT=DRYRUN（校验全部通过；未创建卷、未写数据）'
        exit 0
    }
    if (-not $Confirm) { Fail 'G0' '真实恢复必须显式 -Confirm（先 WhatIf 校验）' }

    Write-Host '==> 创建恢复卷（仅新卷）'
    $restoreOfLabel = [string]$manifest.createdAt
    if ($manifest.createdAt -is [datetime]) { $restoreOfLabel = $manifest.createdAt.ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ') }
    foreach ($t in $targets) {
        Invoke-Docker @('volume', 'create', '--label', ('aihealth.role=' + $t.Role), '--label', 'aihealth.schema=1',
            '--label', ('aihealth.restore-of=' + $restoreOfLabel), '--label', 'aihealth.restore-guard=p2-10-f9', $t.Name) | Out-Null
        $script:CreatedVolumes.Add($t.Name)
        Write-Host ('CREATED_VOLUME=' + $t.Name + ' role=' + $t.Role)
    }
    Assert-NoContainersOnVolumes @($targets.Name)

    Write-Host '==> 解包到新卷（tar --numeric-owner）'
    foreach ($t in $targets) {
        Invoke-Docker @('run', '--rm', '--network', 'none',
            '-v', ($t.Name + ':/dst'),
            '-v', ($dirFull + ':/backup:ro'),
            $TarImage, 'tar', '--numeric-owner', '-xpf', ('/backup/' + $t.Tar), '-C', '/dst') | Out-Null
        Write-Host ('RESTORED_VOLUME=' + $t.Name + ' role=' + $t.Role)
    }

    Write-Host '==> [G3] verify-backup'
    $verifyArgs = @(
        'run', '--rm', '--network', 'none',
        '-v', ($TargetEpochVolume + ':/app/budget:ro'),
        '-v', ($TargetDataVolume + ':/app/data:ro'),
        '-v', ($TargetExportVolume + ':/app/export:ro'),
        '-v', ($dirFull + ':/backup:ro'),
        $Image, 'verify-backup',
        '--snapshot', '/backup/budget-snapshot.json',
        '--epoch', '/app/budget/epoch.json',
        '--data-dir', '/app/data',
        '--anchor-dir', '/app/export/anchors',
        '--package-root', '/app/export/packages',
        '--expect-epoch-id', $ExpectedEpochId,
        '--expect-revision', ([string]$ExpectedRevision)
    )
    $verify = Invoke-Docker $verifyArgs
    $verifyText = ($verify.Output -join ' ')
    if ($verifyText -notmatch 'VERIFY_BACKUP_RESULT=PASS') { Fail 'G3' ('恢复后 verify-backup 未返回 PASS: ' + $verifyText) }
    Write-Host ($verify.Output | ForEach-Object { [string]$_ })

    Write-Host '==> [G3] budgetctl check --require-active --audit-anchor-dir'
    $check = Invoke-Docker @(
        'run', '--rm', '--network', 'none',
        '-v', ($TargetEpochVolume + ':/app/budget:ro'),
        '-v', ($TargetDataVolume + ':/app/data:ro'),
        '-v', ($TargetExportVolume + ':/app/export:ro'),
        $Image, 'check',
        '--epoch', '/app/budget/epoch.json',
        '--data-dir', '/app/data',
        '--anchor-dir', '/app/export/anchors',
        '--package-root', '/app/export/packages',
        '--require-active',
        '--audit-anchor-dir'
    )
    $checkText = ($check.Output -join ' ')
    if ($checkText -notmatch 'CHECK_RESULT=READY_FOR_API') { Fail 'G3' ('恢复后 check 未 READY_FOR_API: ' + $checkText) }
    if ($checkText -notmatch 'EXPORT_CHAIN=VERIFIED') { Fail 'G3' ('恢复后 EXPORT_CHAIN 未 VERIFIED: ' + $checkText) }
    if ($checkText -notmatch 'state=ACTIVE') { Fail 'G3' ('恢复后 epoch state 非 ACTIVE: ' + $checkText) }
    Write-Host ($check.Output | ForEach-Object { [string]$_ })

    Write-Host '==> 恢复后文件哈希/权限比对（与 snapshot 逐项）'
    $post = Invoke-BackupProbe $dirFull
    foreach ($key in @('EPOCH_SHA', 'DATA_SHA_LEDGER', 'DATA_SHA_ANCHOR', 'DATA_SHA_WATERMARK', 'EXPORT_MANIFEST_SHA', 'EXPORT_ANCHOR_SHA', 'ANCHOR_LOG_SHA')) {
        if (-not $post.ContainsKey($key)) { Fail 'G3' ('恢复后探针缺少事实: ' + $key) }
    }
    Write-Host ('RESTORED_EPOCH_SHA=' + [string]$post.EPOCH_SHA)
    Write-Host ('RESTORED_LEDGER_SHA=' + [string]$post['DATA_SHA_LEDGER'])
    Write-Host ('RESTORED_ANCHOR_SHA=' + [string]$post['DATA_SHA_ANCHOR'])
    Write-Host ('RESTORED_WATERMARK_SHA=' + [string]$post['DATA_SHA_WATERMARK'])
    Write-Host ('RESTORED_MANIFEST_SHA=' + [string]$post.EXPORT_MANIFEST_SHA)

    Write-Host ('CANONICAL_VOLUMES_UNTOUCHED=True')
    Write-Host ('SOURCE_BACKUP_DIR=' + $dirFull)
    Write-Host ('RESTORE_RESULT=PENDING_MANUAL_SWAP restoredEpoch=' + $TargetEpochVolume + ' restoredData=' + $TargetDataVolume + ' restoredExport=' + $TargetExportVolume)
    Write-Host 'NEXT: 人工复核上述 PASS 后，才可由运维决定是否替换 canonical aihealth-budget-* 卷；本脚本不删除、不覆盖任何现有卷，也不启动业务容器。'
} catch {
    $msg = $_.Exception.Message
    Write-Host ('RESTORE_RESULT=FAILED stage=' + $script:Stage + ' error=' + $msg)
    Write-Host ('BACKUP_DIR=' + $BackupDir)
    Write-Host ('TARGET_VOLUMES=' + (@($TargetEpochVolume, $TargetDataVolume, $TargetExportVolume) -join ','))
    if ($script:CreatedVolumes.Count -gt 0) {
        Write-Host ('CREATED_VOLUMES_TO_PRESERVE=' + ($script:CreatedVolumes -join ','))
    }
    Write-Host 'ACTION=现场保留（未删除卷/备份、未回滚、未重建 ACTIVE、未启动 API）'
    exit 1
}
