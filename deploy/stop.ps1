#Requires -Version 7.0
<#
.SYNOPSIS
  智能健康管理平台安全停止入口。默认 docker compose stop，保留容器、网络与数据卷。

.DESCRIPTION
  - 默认：docker compose stop（容器保留，下次 start 很快恢复）。
  - -Down：docker compose down（删除容器与网络，保留所有 named volumes），需要输入 DOWN 二次确认。
  - -Status：只读展示状态，不做任何变更。
  - 支持 -WhatIf：只打印将执行的操作。

  明确禁止：down -v、volume rm/prune、image rm/prune、system prune、FLUSHDB/FLUSHALL。

.EXAMPLE
  .\deploy\stop.ps1

.EXAMPLE
  .\deploy\stop.ps1 -Status

.EXAMPLE
  .\deploy\stop.ps1 -Down
#>
[CmdletBinding(SupportsShouldProcess = $true, ConfirmImpact = 'Medium')]
param(
    [switch]$Status,
    [switch]$Down,
    [ValidateRange(10, 600)]
    [int]$TimeoutSeconds = 60
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$script:ComposeFile = Join-Path $PSScriptRoot 'docker-compose.yml'
$script:ProjectName = 'ai-health'
$script:ExitPreflight = 2

function Write-Step([string]$Message) {
    Write-Host ''
    Write-Host "==> $Message" -ForegroundColor Cyan
}

function Write-Ok([string]$Message) {
    Write-Host "  OK   $Message" -ForegroundColor Green
}

function Write-Warn([string]$Message) {
    Write-Host "  WARN $Message" -ForegroundColor Yellow
}

function Write-Info([string]$Message) {
    Write-Host "  ..   $Message" -ForegroundColor DarkGray
}

function Fail([string]$Code, [string]$Message, [string]$Hint = '') {
    Write-Host ''
    Write-Host "STOP_FAILED $Code" -ForegroundColor Red
    Write-Host "  原因：$Message" -ForegroundColor Red
    if ($Hint) { Write-Host "  下一步：$Hint" -ForegroundColor Yellow }
    exit $script:ExitPreflight
}

function Remove-SensitiveLines([string]$Text) {
    if ([string]::IsNullOrWhiteSpace($Text)) { return '' }
    $kept = New-Object System.Collections.Generic.List[string]
    foreach ($line in ($Text -split "\r?\n")) {
        if ($line -match '(?i)(password|passwd|secret|token|api[_-]?key|dsn)\s*[:=]') { continue }
        $kept.Add($line)
    }
    return ($kept -join [Environment]::NewLine)
}

function Invoke-Capture {
    param(
        [Parameter(Mandatory)][string]$FilePath,
        [string[]]$Arguments = @()
    )
    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $FilePath
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    foreach ($a in $Arguments) { $psi.ArgumentList.Add($a) }
    try {
        $proc = [System.Diagnostics.Process]::Start($psi)
    } catch {
        return [pscustomobject]@{ ExitCode = 127; StdOut = ''; StdErr = $_.Exception.Message }
    }
    $stdout = $proc.StandardOutput.ReadToEnd()
    $stderr = $proc.StandardError.ReadToEnd()
    $proc.WaitForExit()
    return [pscustomobject]@{ ExitCode = $proc.ExitCode; StdOut = $stdout; StdErr = $stderr }
}

function Invoke-Compose {
    param([string[]]$Arguments = @())
    $all = @('compose', '-p', $script:ProjectName, '-f', $script:ComposeFile) + $Arguments
    return Invoke-Capture -FilePath 'docker' -Arguments $all
}

function Get-ComposePs {
    $r = Invoke-Compose -Arguments @('ps', '--format', 'json')
    if ($r.ExitCode -ne 0 -or [string]::IsNullOrWhiteSpace($r.StdOut)) { return @() }
    $text = $r.StdOut.Trim()
    try {
        if ($text.StartsWith('[')) { return @($text | ConvertFrom-Json) }
        return @($text -split "\r?\n" | Where-Object { $_.Trim() } | ForEach-Object { $_ | ConvertFrom-Json })
    } catch {
        return @()
    }
}

function Test-PortListening {
    param([Parameter(Mandatory)][int]$Port)
    $client = [System.Net.Sockets.TcpClient]::new()
    try {
        $task = $client.ConnectAsync('127.0.0.1', $Port)
        return $task.Wait(400) -and $client.Connected
    } catch {
        return $false
    } finally {
        $client.Dispose()
    }
}

function Test-HttpOk {
    param([Parameter(Mandatory)][string]$Url, [int]$TimeoutSec = 3)
    try {
        $resp = Invoke-WebRequest -Uri $Url -TimeoutSec $TimeoutSec -SkipHttpErrorCheck
        return ($resp.StatusCode -ge 200 -and $resp.StatusCode -lt 400)
    } catch {
        return $false
    }
}

function Test-VolumeExists {
    param([Parameter(Mandatory)][string]$Name)
    $r = Invoke-Capture -FilePath 'docker' -Arguments @('volume', 'inspect', $Name)
    return ($r.ExitCode -eq 0)
}

function Test-ComposeConfig {
    $r = Invoke-Compose -Arguments @('config', '--quiet')
    if ($r.ExitCode -ne 0) {
        $detail = (Remove-SensitiveLines (($r.StdOut + $r.StdErr))).Trim()
        Fail 'E_COMPOSE' "Compose 配置无法解析：$detail" '检查 deploy/.env 的 AIH_SECRETS_DIR 是否已设置；不要删除 .env 或 secret。'
    }
}

function Test-DockerReady {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        Fail 'E_DOCKER' '未找到 docker CLI。' '安装并启动 Docker Desktop。'
    }
    $info = Invoke-Capture -FilePath 'docker' -Arguments @('info', '--format', '{{.ServerVersion}}')
    if ($info.ExitCode -ne 0) {
        Fail 'E_DOCKER' 'Docker Engine 不可用。' '启动 Docker Desktop 后重试。'
    }
    $ver = Invoke-Capture -FilePath 'docker' -Arguments @('compose', 'version', '--short')
    if ($ver.ExitCode -ne 0) {
        Fail 'E_COMPOSE' 'docker compose v2 不可用。' '升级 Docker Desktop / Compose 插件。'
    }
}

function Show-Status {
    Write-Step 'Docker'
    $info = Invoke-Capture -FilePath 'docker' -Arguments @('info', '--format', '{{.ServerVersion}}')
    if ($info.ExitCode -ne 0) {
        Write-Warn 'Docker Engine 不可用'
    } else {
        Write-Ok "Engine $($info.StdOut.Trim())"
        $ver = Invoke-Capture -FilePath 'docker' -Arguments @('compose', 'version', '--short')
        if ($ver.ExitCode -eq 0) { Write-Ok "Compose $($ver.StdOut.Trim())" } else { Write-Warn 'Compose v2 不可用' }
    }

    Write-Step 'Compose 服务'
    $cfg = Invoke-Compose -Arguments @('config', '--quiet')
    if ($cfg.ExitCode -ne 0) {
        Write-Warn 'Compose 配置无法解析（可能缺少 .env 或 AIH_SECRETS_DIR），容器状态不可用'
    }
    $rows = Get-ComposePs
    if ($rows.Count -eq 0) {
        Write-Info '没有本项目容器（已停止或未启动）'
    } else {
        foreach ($row in $rows) {
            $name = $row.PSObject.Properties['Name']
            $svc = $row.PSObject.Properties['Service']
            $state = $row.PSObject.Properties['State']
            $health = $row.PSObject.Properties['Health']
            $label = if ($null -ne $name) { $name.Value } else { '?' }
            $svcName = if ($null -ne $svc) { $svc.Value } else { '?' }
            $stateText = if ($null -ne $state) { $state.Value } else { '?' }
            $healthText = if ($null -ne $health -and $health.Value) { " ($($health.Value))" } else { '' }
            Write-Host ("  {0,-22} {1,-12} {2}{3}" -f $label, $svcName, $stateText, $healthText)
        }
    }

    Write-Step '数据卷'
    foreach ($vol in @('ai-health_mysql-data', 'ai-health_redis-data')) {
        if (Test-VolumeExists -Name $vol) { Write-Ok "$vol 存在" } else { Write-Warn "$vol 不存在" }
    }

    Write-Step '健康状态'
    if (Test-PortListening -Port 8080) { Write-Ok 'API 端口 8080 在监听' } else { Write-Info 'API 端口 8080 未监听' }
    if (Test-HttpOk -Url 'http://127.0.0.1:8080/healthz') { Write-Ok 'API /healthz 正常' } else { Write-Warn 'API /healthz 无响应' }
    if (Test-PortListening -Port 8000) { Write-Info 'Web 端口 8000 在监听' }
}

# ---------------------------------------------------------------- 参数与计划

if ($Status -and $Down) {
    Fail 'E_ARGS' '-Status 与 -Down 不能同时使用。' '先看状态，再单独执行 -Down。'
}

if ($Down) {
    Write-Host ''
    Write-Host '警告：-Down 会删除本项目容器与网络，但保留所有 named volumes（MySQL/Redis 数据）。' -ForegroundColor Yellow
    Write-Host '不会执行 down -v，不会删除任何卷或镜像。' -ForegroundColor Yellow
    if (-not $PSCmdlet.ShouldProcess('项目 ai-health 的容器与网络（保留数据卷）', 'docker compose down')) {
        Write-Host '已取消（-WhatIf 或用户选择 No）。'
        exit 0
    }
    $answer = Read-Host '请输入 DOWN 确认（其它输入取消）'
    if ($answer -ne 'DOWN') {
        Write-Host '已取消：未执行任何操作。'
        exit 0
    }
} else {
    if (-not $PSCmdlet.ShouldProcess('项目 ai-health 的运行中容器', 'docker compose stop')) {
        Write-Host '已取消（-WhatIf 或用户选择 No）。'
        exit 0
    }
}

if ($Status) {
    Show-Status
    exit 0
}

# ---------------------------------------------------------------- 执行

Test-DockerReady
Test-ComposeConfig

$rows = Get-ComposePs
if ($rows.Count -eq 0) {
    Write-Info '没有本项目容器，无需停止。'
    exit 0
}

if ($Down) {
    $downArgs = @('down')
    if ($downArgs -contains '-v' -or $downArgs -contains '--volumes') {
        Fail 'E_INTERNAL' '内部错误：down 参数包含 -v。' '这是脚本缺陷，请停止使用并报告。'
    }
    Write-Step 'docker compose down（保留数据卷，不带 -v）'
    $result = Invoke-Compose -Arguments $downArgs
    if ($result.ExitCode -ne 0) {
        Write-Host (Remove-SensitiveLines (($result.StdOut + $result.StdErr)))
        Fail 'E_DOWN' 'docker compose down 失败。' '查看上方日志；不要使用 -v 或手工删除卷。'
    }
    Write-Ok '容器与网络已删除，数据卷保留'
    exit 0
}

Write-Step 'docker compose stop（保留容器、网络与数据卷）'
$result = Invoke-Compose -Arguments @('stop')
if ($result.ExitCode -ne 0) {
    Write-Host (Remove-SensitiveLines (($result.StdOut + $result.StdErr)))
    Fail 'E_STOP' 'docker compose stop 失败。' '查看上方日志；不要使用 down -v 或 prune。'
}
Write-Ok '服务已停止（容器保留，可用 start.ps1 快速恢复）'
exit 0
