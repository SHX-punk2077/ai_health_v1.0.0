#Requires -Version 7.0
<#
.SYNOPSIS
  构建 budgetctl helper 镜像并验证其二进制与当前源码一致（P2-10-H4 H4-B）。

.DESCRIPTION
  步骤：
   1. 用 cmd/budgetctl 自身算法（version --source-root --print-digest）重算当前源码摘要；
   2. docker build 传入 SOURCE_DIGEST（不传任何秘密、不使用 env-file）；
   3. 运行镜像内 budgetctl version，比对 SOURCE_DIGEST；
   4. 校验镜像 Config.Env 为空、文件系统只包含 helper 二进制（scratch）。

  不启动任何业务容器、不挂载预算卷、不读取任何秘密。
#>
[CmdletBinding()]
param(
    [string]$BackendDir,
    [string]$Image = 'aihealth-budgetctl:local',
    [string]$GoExe = 'go',
    [string]$DockerExe = 'docker',
    [switch]$SkipContentCheck
)

$ErrorActionPreference = 'Stop'

function Resolve-ScriptPath([string]$relative) {
    return (Resolve-Path (Join-Path $PSScriptRoot $relative)).Path
}

if (-not $BackendDir) {
    $BackendDir = Resolve-ScriptPath '..\..\backend'
}
if (-not (Test-Path (Join-Path $BackendDir 'go.mod'))) {
    throw "BackendDir 不是 Go module 根目录: $BackendDir"
}

Write-Host '==> 计算源码摘要（budgetctl 自身算法）'
Push-Location $BackendDir
try {
    $digestLines = & $GoExe run ./cmd/budgetctl version --source-root . --print-digest 2>&1
    $goExit = $LASTEXITCODE
} finally {
    Pop-Location
}
if ($goExit -ne 0) {
    throw "go run 计算源码摘要失败（exit=$goExit）: $digestLines"
}
$joined = $digestLines -join "`n"
$match = [regex]::Match($joined, 'SOURCE_DIGEST=([0-9A-F]{64})')
if (-not $match.Success) {
    throw "未解析到源码摘要: $digestLines"
}
$digest = $match.Groups[1].Value
Write-Host "SOURCE_DIGEST=$digest"

Write-Host '==> 构建 helper 镜像（只传源码摘要，不传秘密）'
& $DockerExe build --build-arg "SOURCE_DIGEST=$digest" -f (Join-Path $BackendDir 'Dockerfile.budgetctl') -t $Image $BackendDir
if ($LASTEXITCODE -ne 0) {
    throw "docker build 失败（exit=$LASTEXITCODE）"
}

Write-Host '==> 校验镜像二进制来源摘要'
$versionOut = & $DockerExe run --rm --network none $Image version 2>&1
$runExit = $LASTEXITCODE
if ($runExit -ne 0) {
    throw "镜像 budgetctl version 运行失败（exit=$runExit）: $versionOut"
}
$imageDigest = $null
foreach ($line in $versionOut) {
    if ($line -match '^SOURCE_DIGEST=([0-9A-F]{64})$') {
        $imageDigest = $Matches[1]
    }
}
if (-not $imageDigest) {
    throw "镜像输出缺少 SOURCE_DIGEST: $versionOut"
}
if ($imageDigest -ne $digest) {
    throw "镜像二进制与当前源码不一致: image=$imageDigest computed=$digest"
}
Write-Host "镜像与源码摘要一致: $digest"

Write-Host '==> 校验镜像不包含秘密（只允许 Docker 默认 PATH，禁止秘密类变量）'
$envJson = & $DockerExe image inspect --format '{{json .Config.Env}}' $Image
if ($LASTEXITCODE -ne 0) {
    throw 'docker image inspect 失败'
}
$envTrim = ($envJson -join '').Trim()
$envItems = @()
if ($envTrim -and $envTrim -ne 'null' -and $envTrim -ne '[]') {
    $envItems = @($envTrim | ConvertFrom-Json)
}
$secretPattern = '(?i)(token|secret|password|passwd|api[-_]?key|credential|dsn|jwt|private[-_]?key)'
foreach ($item in $envItems) {
    if ($item -match $secretPattern) {
        throw "helper 镜像出现疑似秘密环境变量，拒绝验收（不输出值）: $($item.Split('=')[0])"
    }
    if ($item -notmatch '^PATH=') {
        throw "helper 镜像出现非预期环境变量，拒绝验收: $($item.Split('=')[0])"
    }
}
$envNames = @($envItems | ForEach-Object { $_.Split('=')[0] })
Write-Host "IMAGE_CONFIG_ENV=only-default: $($envNames -join ',')"

if (-not $SkipContentCheck) {
    Write-Host '==> 校验镜像文件系统只包含 helper 二进制'
    $cid = (& $DockerExe create $Image).Trim()
    if ($LASTEXITCODE -ne 0 -or -not $cid) {
        throw 'docker create 失败'
    }
    try {
        $tar = Join-Path ([System.IO.Path]::GetTempPath()) ("budgetctl-image-" + [guid]::NewGuid().ToString('N') + '.tar')
        & $DockerExe export -o $tar $cid | Out-Null
        if ($LASTEXITCODE -ne 0) {
            throw 'docker export 失败'
        }
        $entries = & tar -tf $tar
        # docker export 会注入容器运行期文件；只允许这些已知运行期条目的静态文件集合。
        $runtimeAllow = @('.dockerenv', 'etc/hostname', 'etc/hosts', 'etc/mtab', 'etc/resolv.conf',
            'dev/console', 'dev/pts/', 'dev/shm/', 'dev/mqueue/', 'proc/', 'sys/')
        $staticFiles = @($entries | Where-Object {
                $_ -and -not $_.EndsWith('/') -and ($runtimeAllow -notcontains $_)
            })
        if ($staticFiles.Count -ne 1 -or $staticFiles[0] -ne 'usr/local/bin/budgetctl') {
            throw "helper 镜像静态内容不符合预期（仅允许 usr/local/bin/budgetctl）: $($staticFiles -join ', ')"
        }
        Write-Host "IMAGE_CONTENT_STATIC=$($staticFiles[0])"
        Remove-Item $tar -Force
    } finally {
        & $DockerExe rm -f $cid | Out-Null
    }
}

Write-Host "IMAGE_BUILD_RESULT=OK image=$Image sourceDigest=$digest"
