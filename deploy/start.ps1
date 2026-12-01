#Requires -Version 7.0
<#
.SYNOPSIS
  智能健康管理平台本地一键启动（复用现有 docker-compose.yml，不创建演示变体）。

.DESCRIPTION
  日常启动只做只读预检 + docker compose up -d，不初始化、不重建、不写数据库。
  首次启动必须显式使用 -InitSecrets / -InitKnowledge。

  安全边界：
    - 不覆盖已有 secret/.env。
    - 不执行 down -v、prune、volume rm、image rm。
    - 不自动重灌已有知识库，不删除任何索引目录。
    - 不读取或输出 secret 内容（仅检查存在性与文件长度）。

.PARAMETER Status
  只读输出：Docker、Compose 服务、数据卷、健康状态、问安知识库状态。

.PARAMETER WhatIf
  只打印将执行的操作顺序，不执行任何 Docker/文件/数据库操作。

.PARAMETER Rebuild
  仅重建 api / rag / web 镜像（不重建 MySQL/Redis 数据卷，不删除旧镜像）。

.PARAMETER InitSecrets
  仅在 secret 目录不存在或为空时生成 6 个必要 secret；绝不覆盖已有文件。

.PARAMETER InitKnowledge
  仅在知识库为空且无 active 索引时执行：灌入现有语料 SQL + 宿主侧构建索引。

.EXAMPLE
  .\deploy\start.ps1

.EXAMPLE
  .\deploy\start.ps1 -Status

.EXAMPLE
  .\deploy\start.ps1 -InitSecrets -InitKnowledge
#>
[CmdletBinding()]
param(
    [switch]$Status,
    [switch]$WhatIf,
    [switch]$Rebuild,
    [switch]$InitSecrets,
    [switch]$InitKnowledge,
    [ValidateRange(10, 1800)]
    [int]$TimeoutSeconds = 180
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$script:RepoRoot    = Split-Path -Parent $PSScriptRoot
$script:ComposeFile = Join-Path $PSScriptRoot 'docker-compose.yml'
$script:EnvFile     = Join-Path $PSScriptRoot '.env'
$script:ProjectName = 'ai-health'
$script:SecretNames = @(
    'mysql_root_password',
    'mysql_password',
    'mysql_dsn',
    'jwt_secret',
    'rag_internal_token',
    'rag_go_internal_token'
)
$script:ExitPreflight = 2
$script:ExitTimeout   = 3
$script:ExitReadiness = 4

# ---------------------------------------------------------------- 输出工具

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
    Write-Host "STARTUP_FAILED $Code" -ForegroundColor Red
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

# ---------------------------------------------------------------- 进程调用

function Invoke-Capture {
    param(
        [Parameter(Mandatory)][string]$FilePath,
        [string[]]$Arguments = @(),
        [string]$StandardInput = ''
    )
    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $FilePath
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    foreach ($a in $Arguments) { $psi.ArgumentList.Add($a) }
    if ($StandardInput) {
        $psi.RedirectStandardInput = $true
    }
    try {
        $proc = [System.Diagnostics.Process]::Start($psi)
    } catch {
        return [pscustomobject]@{ ExitCode = 127; StdOut = ''; StdErr = $_.Exception.Message }
    }
    if ($StandardInput) {
        $proc.StandardInput.Write($StandardInput)
        $proc.StandardInput.Close()
    }
    $stdout = $proc.StandardOutput.ReadToEnd()
    $stderr = $proc.StandardError.ReadToEnd()
    $proc.WaitForExit()
    return [pscustomobject]@{ ExitCode = $proc.ExitCode; StdOut = $stdout; StdErr = $stderr }
}

function Invoke-Docker {
    param([string[]]$Arguments = @())
    return Invoke-Capture -FilePath 'docker' -Arguments $Arguments
}

function Get-ComposeArguments {
    return @('compose', '-p', $script:ProjectName, '-f', $script:ComposeFile)
}

function Invoke-Compose {
    param([string[]]$Arguments = @(), [string]$StandardInput = '')
    return Invoke-Capture -FilePath 'docker' -Arguments ((Get-ComposeArguments) + $Arguments) -StandardInput $StandardInput
}

# ---------------------------------------------------------------- 只读探测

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

function Get-ComposeConfigResult {
    $r = Invoke-Compose -Arguments @('config', '--format', 'json')
    if ($r.ExitCode -ne 0) {
        $detail = (Remove-SensitiveLines $r.StdErr).Trim()
        if (-not $detail) { $detail = (Remove-SensitiveLines $r.StdOut).Trim() }
        return [pscustomobject]@{ Ok = $false; Config = $null; Detail = $detail }
    }
    try {
        return [pscustomobject]@{ Ok = $true; Config = ($r.StdOut | ConvertFrom-Json -AsHashtable); Detail = '' }
    } catch {
        return [pscustomobject]@{ Ok = $false; Config = $null; Detail = 'Compose 输出不是合法 JSON（需要 Compose v2）' }
    }
}

function Get-PublishedPorts {
    param([Parameter(Mandatory)]$Config)
    $map = @{}
    if (-not $Config.ContainsKey('services')) { return $map }
    foreach ($svc in @('mysql', 'redis', 'api', 'web')) {
        if (-not $Config['services'].ContainsKey($svc)) { continue }
        $entry = $Config['services'][$svc]
        if (-not $entry.ContainsKey('ports')) { continue }
        foreach ($p in @($entry['ports'])) {
            if ($null -eq $p) { continue }
            $published = $p['published']
            if ($null -ne $published -and "$published" -ne '') {
                $map[$svc] = [int]$published
                break
            }
        }
    }
    return $map
}

function Get-SecretFileMap {
    param([Parameter(Mandatory)]$Config)
    $map = @{}
    if (-not $Config.ContainsKey('secrets') -or $null -eq $Config['secrets']) { return $map }
    foreach ($name in $Config['secrets'].Keys) {
        $entry = $Config['secrets'][$name]
        $path = [string]$entry['file']
        if ([string]::IsNullOrWhiteSpace($path)) { continue }
        if (-not [System.IO.Path]::IsPathRooted($path)) {
            $path = Join-Path $PSScriptRoot $path
        }
        $map[$name] = [System.IO.Path]::GetFullPath($path)
    }
    return $map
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

function Get-OwnedPorts {
    param([object[]]$Rows)
    $ports = New-Object System.Collections.Generic.List[int]
    foreach ($row in $Rows) {
        if ($null -eq $row) { continue }
        $pubs = $row.PSObject.Properties['Publishers']
        if ($null -eq $pubs) { continue }
        foreach ($pub in @($pubs.Value)) {
            if ($null -eq $pub) { continue }
            $published = $pub.PSObject.Properties['PublishedPort']
            if ($null -ne $published -and [int]$published.Value -gt 0) {
                $ports.Add([int]$published.Value)
            }
        }
    }
    return $ports
}

function Invoke-Script {
    param([Parameter(Mandatory)][string]$Path, [string[]]$ScriptArguments = @())
    $pwsh = Join-Path $PSHOME 'pwsh.exe'
    if (-not [System.IO.File]::Exists($pwsh)) { $pwsh = 'pwsh' }
    $all = @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', $Path) + $ScriptArguments
    return Invoke-Capture -FilePath $pwsh -Arguments $all
}

function Test-ImageExists {
    param([Parameter(Mandatory)][string]$Name)
    $r = Invoke-Docker -Arguments @('image', 'inspect', $Name)
    return ($r.ExitCode -eq 0)
}

function Test-VolumeExists {
    param([Parameter(Mandatory)][string]$Name)
    $r = Invoke-Docker -Arguments @('volume', 'inspect', $Name)
    return ($r.ExitCode -eq 0)
}

function Get-ContainerHealth {
    param([Parameter(Mandatory)][string]$Name)
    $r = Invoke-Docker -Arguments @('inspect', '--format', '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}', $Name)
    if ($r.ExitCode -ne 0) { return 'missing' }
    return $r.StdOut.Trim()
}

function Wait-Until {
    param(
        [Parameter(Mandatory)][scriptblock]$Condition,
        [Parameter(Mandatory)][string]$Label,
        [int]$Seconds = 90
    )
    $deadline = (Get-Date).AddSeconds($Seconds)
    while ((Get-Date) -lt $deadline) {
        try {
            if (& $Condition) { Write-Ok $Label; return $true }
        } catch {
            # 条件探测失败按未就绪处理
        }
        Start-Sleep -Seconds 2
    }
    return $false
}

function Show-Diagnostics {
    Write-Step '启动失败诊断（仅展示状态与最近日志，已过滤疑似密钥行）'
    $ps = Invoke-Compose -Arguments @('ps')
    if ($ps.StdOut) { Write-Host $ps.StdOut.Trim() }
    foreach ($svc in @('migrate', 'api', 'rag')) {
        $logs = Invoke-Compose -Arguments @('logs', '--no-color', '--tail', '40', $svc)
        $text = (Remove-SensitiveLines ($logs.StdOut + $logs.StdErr)).Trim()
        if ($text) {
            Write-Host "--- $svc (last 40) ---"
            Write-Host $text
        }
    }
}

# ---------------------------------------------------------------- 计划模式

function Write-Plan {
    param([string[]]$ExtraLines = @())
    Write-Host 'DRY-RUN：以下为将执行的操作顺序，不会执行任何 Docker/文件/数据库操作。' -ForegroundColor Cyan
    $index = 0
    $lines = New-Object System.Collections.Generic.List[string]
    $lines.Add('检查 docker CLI 与 Compose v2 可用性')
    $lines.Add('执行 docker compose config --format json，确认配置可解析（不读取 .env 内容）')
    $lines.Add('检查 secret 文件存在且非空（仅检查文件长度，不输出内容）')
    $lines.Add('检查宿主端口占用（属于本项目容器则视为正常）')
    $lines.Add('检查 aihealth-* 同名容器是否属于本项目')
    $lines.Add('检查 ai-health-api / ai-health-rag / ai-health-web 镜像是否存在')
    if ($InitSecrets) { $lines.Add('【-InitSecrets】仅在 secret 目录不存在或为空时生成 6 个 secret（不覆盖）') }
    if ($InitKnowledge) { $lines.Add('【-InitKnowledge】校验知识库为空 -> 执行语料 SQL -> 宿主侧 uvicorn 构建并激活索引') }
    if ($Rebuild) { $lines.Add('【-Rebuild】docker compose build api rag web（不重建数据卷、不删除旧镜像）') }
    $lines.Add('docker compose up -d（不带 --build）')
    $lines.Add('等待 mysql/redis healthy、migrate 退出 0、api /healthz、rag /health、web HTTP')
    $lines.Add('输出访问地址与就绪状态')
    foreach ($line in $ExtraLines) { $lines.Add($line) }
    foreach ($line in $lines) {
        $index++
        Write-Host ("  {0,2}. {1}" -f $index, $line)
    }
    Write-Host ''
    Write-Host '提示：-WhatIf 不校验真实状态；去掉 -WhatIf 才会执行只读预检。' -ForegroundColor DarkGray
}

# ---------------------------------------------------------------- 参数校验

if ($Status -and ($Rebuild -or $InitSecrets -or $InitKnowledge)) {
    Fail 'E_ARGS' '-Status 是只读状态查询，不能与 -Rebuild / -InitSecrets / -InitKnowledge 同时使用。'
}
if ($Status -and $WhatIf) {
    Fail 'E_ARGS' '-Status 与 -WhatIf 语义冲突。' '直接运行 .\deploy\start.ps1 -Status 查看真实状态。'
}

# ---------------------------------------------------------------- WhatIf

if ($WhatIf) {
    Write-Plan
    exit 0
}

# ---------------------------------------------------------------- Docker 基线

Write-Step '检查 Docker 与 Compose'

if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
    Fail 'E_DOCKER' '未找到 docker CLI。' '安装并启动 Docker Desktop 后重试。'
}

$dockerInfo = Invoke-Docker -Arguments @('info', '--format', '{{.ServerVersion}}')
if ($dockerInfo.ExitCode -ne 0) {
    Fail 'E_DOCKER' 'Docker Engine 不可用（docker info 失败）。' '启动 Docker Desktop，待引擎就绪后重试。'
}
Write-Ok "Docker Engine $($dockerInfo.StdOut.Trim())"

$composeVersion = Invoke-Docker -Arguments @('compose', 'version', '--short')
if ($composeVersion.ExitCode -ne 0) {
    Fail 'E_COMPOSE' 'docker compose v2 不可用。' '升级 Docker Desktop / Compose 插件后重试。'
}
Write-Ok "Compose $($composeVersion.StdOut.Trim())"

$configResult = Get-ComposeConfigResult
if (-not $configResult.Ok) {
    if (-not $InitSecrets) {
        Fail 'E_COMPOSE' "Compose 配置无法解析：$($configResult.Detail)" '检查 deploy/.env 中的 AIH_SECRETS_DIR 是否已设置、docker compose 是否为 v2；首次可先运行 -InitSecrets。'
    }
    Write-Info '配置暂不可解析（通常是缺少 AIH_SECRETS_DIR）；-InitSecrets 完成后会重试解析'
    $config = $null
} else {
    $config = $configResult.Config
}
$ports = if ($null -ne $config) { Get-PublishedPorts -Config $config } else { @{} }
$secretFiles = if ($null -ne $config) { Get-SecretFileMap -Config $config } else { @{} }
$psRows = if ($null -ne $config) { Get-ComposePs } else { @() }
$ownedPorts = Get-OwnedPorts -Rows $psRows

$apiPort = if ($ports.ContainsKey('api')) { $ports['api'] } else { 8080 }
$webPort = if ($ports.ContainsKey('web')) { $ports['web'] } else { 80 }
$ragPort = 18082

if ($null -ne $config) {
    Write-Ok "Compose 配置解析通过（project=$($script:ProjectName), api=$apiPort, web=$webPort）"
}

# ---------------------------------------------------------------- 预检

function Assert-Secrets {
    Write-Step '检查 secret 文件'
    if ($secretFiles.Count -eq 0) {
        Fail 'E_SECRETS' 'Compose 配置中没有解析到任何 secret 文件路径。' '检查 deploy/.env 的 AIH_SECRETS_DIR，参考 deploy/SECRETS.md。'
    }
    $missing = New-Object System.Collections.Generic.List[string]
    $empty = New-Object System.Collections.Generic.List[string]
    $tooShort = New-Object System.Collections.Generic.List[string]
    foreach ($name in $script:SecretNames) {
        if (-not $secretFiles.ContainsKey($name)) {
            $missing.Add($name)
            continue
        }
        $path = $secretFiles[$name]
        if (-not [System.IO.File]::Exists($path)) {
            $missing.Add($name)
            continue
        }
        $length = ([System.IO.FileInfo]::new($path)).Length
        if ($length -le 0) {
            $empty.Add($name)
            continue
        }
        if ($name -eq 'jwt_secret' -and $length -lt 32) {
            $tooShort.Add($name)
        }
    }
    if ($missing.Count -gt 0) {
        Fail 'E_SECRETS' ("缺少 secret 文件：" + ($missing -join ', ')) '运行 .\deploy\start.ps1 -InitSecrets（仅首次），或按 deploy/SECRETS.md 手工生成。'
    }
    if ($empty.Count -gt 0) {
        Fail 'E_SECRETS' ("secret 文件为空：" + ($empty -join ', ')) '删除空文件后重新执行 -InitSecrets；不要手工输入弱口令。'
    }
    if ($tooShort.Count -gt 0) {
        Fail 'E_SECRETS' 'jwt_secret 少于 32 字节。' '按 deploy/SECRETS.md 重新生成 32 字节随机值（不要输出或复用旧值）。'
    }
    Write-Ok "6 个 secret 文件存在且非空（仅检查长度）"
}

function Assert-Ports {
    Write-Step '检查宿主端口'
    $check = [ordered]@{ mysql = 3306; redis = 6379; api = $apiPort; web = $webPort }
    $conflicts = New-Object System.Collections.Generic.List[string]
    foreach ($key in $check.Keys) {
        $portValue = if ($ports.ContainsKey($key)) { $ports[$key] } else { $check[$key] }
        if ($ownedPorts.Contains([int]$portValue)) {
            Write-Info "$key 端口 $portValue 已由本项目容器占用（重复启动正常）"
            continue
        }
        if (Test-PortListening -Port ([int]$portValue)) {
            $conflicts.Add("$key=$portValue")
        }
    }
    if ($conflicts.Count -gt 0) {
        Fail 'E_PORT' ("端口被其他进程占用：" + ($conflicts -join ', ')) '修改 deploy/.env 中对应端口（MYSQL_PORT/REDIS_PORT/API_PORT/WEB_PORT）后重试；不要停止未知进程。'
    }
    Write-Ok '所需端口可用（或被本项目占用）'
}

function Assert-Containers {
    Write-Step '检查同名容器'
    $r = Invoke-Docker -Arguments @('ps', '-a', '--filter', 'name=aihealth-', '--format', '{{.Names}}|{{.Label "com.docker.compose.project"}}')
    if ($r.ExitCode -ne 0) {
        Fail 'E_DOCKER' '无法查询容器列表。' '确认 Docker Engine 正常后重试。'
    }
    $foreign = New-Object System.Collections.Generic.List[string]
    foreach ($line in ($r.StdOut -split "\r?\n")) {
        if ([string]::IsNullOrWhiteSpace($line)) { continue }
        $parts = $line.Split('|')
        $name = $parts[0]
        $project = if ($parts.Count -gt 1) { $parts[1] } else { '' }
        if ($project -ne $script:ProjectName) { $foreign.Add("$name(project=$project)") }
    }
    if ($foreign.Count -gt 0) {
        Fail 'E_CONFLICT' ("发现同名但不属于本项目的容器：" + ($foreign -join ', ')) '人工确认这些容器用途后再处理；脚本不会停止或删除未知容器。'
    }
    Write-Ok '无同名容器冲突'
}

function Assert-Images {
    Write-Step '检查镜像'
    $required = @('ai-health-api', 'ai-health-rag', 'ai-health-web')
    $missing = New-Object System.Collections.Generic.List[string]
    foreach ($name in $required) {
        if (-not (Test-ImageExists -Name $name)) { $missing.Add($name) }
    }
    if ($missing.Count -gt 0) {
        if ($Rebuild) {
            Write-Info ("镜像不存在，将由 -Rebuild 构建：" + ($missing -join ', '))
            return
        }
        Fail 'E_IMAGE' ("镜像不存在：" + ($missing -join ', ')) '首次启动或源码变更后请运行 .\deploy\start.ps1 -Rebuild。'
    }
    Write-Ok '所需镜像存在'
}

# ---------------------------------------------------------------- 初始化动作

function Get-SecretsDirectory {
    if ($env:AIH_SECRETS_DIR) { return [System.IO.Path]::GetFullPath($env:AIH_SECRETS_DIR) }
    if ($secretFiles.ContainsKey('jwt_secret')) { return (Split-Path -Parent $secretFiles['jwt_secret']) }
    return (Join-Path $env:LOCALAPPDATA 'aihealth\secrets')
}

function New-RandomHex {
    $bytes = [byte[]]::new(32)
    [System.Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    return ([Convert]::ToHexString($bytes)).ToLowerInvariant()
}

function Invoke-InitSecrets {
    Write-Step '初始化 secret（仅首次）'

    $dir = Get-SecretsDirectory
    $dirExists = [System.IO.Directory]::Exists($dir)
    $existing = @()
    if ($dirExists) {
        $existing = @([System.IO.Directory]::GetFiles($dir) | ForEach-Object { [System.IO.Path]::GetFileName($_) })
    }
    $present = @($script:SecretNames | Where-Object { $existing -contains $_ })

    if ($present.Count -eq $script:SecretNames.Count) {
        Write-Ok '6 个 secret 已存在，跳过生成（不覆盖）'
        return
    }
    if ($present.Count -gt 0) {
        $missing = @($script:SecretNames | Where-Object { $present -notcontains $_ })
        Fail 'E_SECRETS' ("secret 目录存在但不完整，缺少：" + ($missing -join ', ')) '为避免 secret 与现有 MySQL 数据不匹配，脚本不会补写；请人工确认后按 deploy/SECRETS.md 处理。'
    }
    if (Test-VolumeExists -Name 'ai-health_mysql-data') {
        Fail 'E_SECRETS' '已存在 MySQL 数据卷，但 secret 目录为空。' '新 secret 会与既有数据库密码不一致；请恢复原 secret 或人工处理，脚本不会生成新密钥。'
    }

    [System.IO.Directory]::CreateDirectory($dir) | Out-Null
    $values = @{
        mysql_root_password   = (New-RandomHex)
        mysql_password        = (New-RandomHex)
        jwt_secret            = (New-RandomHex)
        rag_internal_token    = (New-RandomHex)
        rag_go_internal_token = (New-RandomHex)
    }
    $values['mysql_dsn'] = "aihealth:$($values['mysql_password'])@tcp(mysql:3306)/ai_health?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s"

    foreach ($name in $script:SecretNames) {
        $path = Join-Path $dir $name
        [System.IO.File]::WriteAllText($path, $values[$name], [System.Text.UTF8Encoding]::new($false))
        try {
            & icacls $path /inheritance:r /grant:r "$($env:USERNAME):(R,W)" | Out-Null
        } catch {
            Write-Warn "无法收紧 $name 的文件 ACL，请手工检查权限"
        }
    }

    if (-not [System.IO.File]::Exists($script:EnvFile)) {
        $envText = @(
            "# 由 deploy/start.ps1 -InitSecrets 生成（仅首次，不覆盖已有文件）",
            "AIH_SECRETS_DIR=$($dir -replace '\\', '/')",
            "MYSQL_PORT=3306",
            "REDIS_PORT=6379",
            "API_PORT=8080",
            "WEB_PORT=8000"
        ) -join [Environment]::NewLine
        [System.IO.File]::WriteAllText($script:EnvFile, $envText + [Environment]::NewLine, [System.Text.UTF8Encoding]::new($false))
        Write-Ok "已创建 deploy/.env（AIH_SECRETS_DIR 指向新目录，WEB_PORT=8000）"
    } else {
        Write-Info "deploy/.env 已存在，未修改；请确认其中 AIH_SECRETS_DIR=$dir"
    }
    Write-Ok "已生成 6 个 secret（目录：$dir，内容不显示）"
}

function Invoke-MySqlScalar {
    param([Parameter(Mandatory)][string]$Sql)
    $remote = 'MYSQL_PWD=$(cat /run/secrets/mysql_root_password) mysql -uroot -N -B ai_health -e "' + $Sql + '"'
    $r = Invoke-Compose -Arguments @('exec', '-T', 'mysql', 'sh', '-c', $remote)
    if ($r.ExitCode -ne 0) {
        Fail 'E_DATABASE' ("只读查询失败：" + (Remove-SensitiveLines $r.StdErr).Trim()) '确认 MySQL 容器运行且秘密文件存在。'
    }
    return $r.StdOut.Trim()
}

function Invoke-InitKnowledge {
    Write-Step '初始化知识库（仅首次）'

    if (-not (Test-HttpOk -Url "http://127.0.0.1:$apiPort/healthz")) {
        Fail 'E_NOT_RUNNING' 'API 未就绪，无法初始化知识库。' '先执行 .\deploy\start.ps1 启动基础服务，再单独执行 -InitKnowledge。'
    }

    $docCount = [int](Invoke-MySqlScalar -Sql 'SELECT COUNT(*) FROM knowledge_document;')
    $activeCount = [int](Invoke-MySqlScalar -Sql "SELECT COUNT(*) FROM knowledge_index_version WHERE status='active' AND scope='public';")
    if ($docCount -gt 0) {
        Fail 'E_KNOWLEDGE' "知识库已有 $docCount 篇文档，按约定不自动重灌。" '如需重建，请人工评估后按报告流程处理。'
    }
    if ($activeCount -gt 0) {
        Fail 'E_KNOWLEDGE' "存在 $activeCount 个 active 公共索引，但文档为空（疑似引用旧数据）。" '请人工确认索引状态；脚本不会删除索引或重灌。'
    }

    $sqlPath = Join-Path $PSScriptRoot 'knowledge\real-corpus-seed.sql'
    if (-not (Test-Path -LiteralPath $sqlPath)) {
        Fail 'E_KNOWLEDGE' '找不到 deploy/knowledge/real-corpus-seed.sql。' '检查仓库完整性后重试。'
    }
    $sqlText = [System.IO.File]::ReadAllText($sqlPath)
    $hasDeleteChunk = $sqlText -match '(?im)^\s*DELETE\s+FROM\s+knowledge_chunk\s*;'
    $hasDeleteDoc = $sqlText -match '(?im)^\s*DELETE\s+FROM\s+knowledge_document\s*;'
    if (-not ($hasDeleteChunk -and $hasDeleteDoc)) {
        Fail 'E_KNOWLEDGE' '语料 SQL 的删除语句与预期不一致，拒绝执行。' '人工核对 SQL 内容后再决定。'
    }
    Write-Info '已确认知识库为空，执行语料 SQL（该 SQL 会删除并重建知识文档/切片）'
    $remote = 'MYSQL_PWD=$(cat /run/secrets/mysql_root_password) mysql -uroot ai_health'
    $sqlRun = Invoke-Compose -Arguments @('exec', '-T', 'mysql', 'sh', '-c', $remote) -StandardInput $sqlText
    if ($sqlRun.ExitCode -ne 0) {
        Write-Host (Remove-SensitiveLines (($sqlRun.StdOut + $sqlRun.StdErr)))
        Fail 'E_KNOWLEDGE' '语料 SQL 执行失败。' '事务未提交则数据不变；人工核查后再重试。'
    }
    Write-Ok '语料已写入'

    $ragPython = Join-Path $script:RepoRoot 'rag\.venv\Scripts\python.exe'
    if (-not [System.IO.File]::Exists($ragPython)) {
        Fail 'E_KNOWLEDGE' '找不到 rag/.venv 的 Python。' '先按 rag/README.md 创建虚拟环境并安装依赖。'
    }
    if (-not $secretFiles.ContainsKey('rag_internal_token') -or -not $secretFiles.ContainsKey('rag_go_internal_token')) {
        Fail 'E_SECRETS' 'Compose 未解析到 RAG 双向令牌文件。' '检查 deploy/.env 与 secret 目录。'
    }
    $internalToken = [System.IO.File]::ReadAllText($secretFiles['rag_internal_token']).Trim()
    $goToken = [System.IO.File]::ReadAllText($secretFiles['rag_go_internal_token']).Trim()
    if (-not $internalToken -or -not $goToken) {
        Fail 'E_SECRETS' 'RAG 令牌文件为空。' '按 deploy/SECRETS.md 重新生成。'
    }

    $builderPort = 0
    for ($p = 18089; $p -le 18099; $p++) {
        if (-not (Test-PortListening -Port $p)) { $builderPort = $p; break }
    }
    if ($builderPort -eq 0) {
        Fail 'E_KNOWLEDGE' '找不到可用的宿主端口用于构建索引。' '释放 18089-18099 之一后重试。'
    }

    $psi = [System.Diagnostics.ProcessStartInfo]::new()
    $psi.FileName = $ragPython
    $psi.WorkingDirectory = (Join-Path $script:RepoRoot 'rag')
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    foreach ($a in @('-m', 'uvicorn', 'app.main:app', '--host', '127.0.0.1', '--port', "$builderPort")) {
        $psi.ArgumentList.Add($a)
    }
    $psi.Environment['RAG_INDEX_ROOT'] = (Join-Path $script:RepoRoot 'rag\data\indexes')
    $psi.Environment['RAG_EMBEDDING_MODEL_PATH'] = (Join-Path $script:RepoRoot 'rag\data\models\bge-small-zh-v1.5')
    $psi.Environment['RAG_GO_BASE_URL'] = "http://127.0.0.1:$apiPort"
    $psi.Environment['RAG_INTERNAL_TOKEN'] = $internalToken
    $psi.Environment['RAG_GO_INTERNAL_TOKEN'] = $goToken
    $psi.Environment['RAG_RERANK_ENABLED'] = 'false'
    $psi.Environment['RAG_RERANK_PRELOAD'] = 'false'

    $builder = $null
    try {
        Write-Info "启动宿主侧临时 RAG（127.0.0.1:$builderPort）用于构建索引"
        $builder = [System.Diagnostics.Process]::Start($psi)
        $healthUrl = "http://127.0.0.1:$builderPort/health"
        if (-not (Wait-Until -Condition { Test-HttpOk -Url $healthUrl -TimeoutSec 2 } -Label '临时 RAG 健康检查通过' -Seconds 60)) {
            Fail 'E_KNOWLEDGE' '临时 RAG 未在 60 秒内就绪。' '检查 rag/.venv 依赖与模型目录是否存在。'
        }
        $buildResponse = Invoke-WebRequest -Method Post -Uri "http://127.0.0.1:$builderPort/internal/v1/index/build" -Headers @{ 'X-Internal-Token' = $internalToken } -TimeoutSec 600 -SkipHttpErrorCheck
        if ($buildResponse.StatusCode -ne 200) {
            Fail 'E_KNOWLEDGE' "索引构建返回 HTTP $($buildResponse.StatusCode)。" '查看临时 RAG 输出；不要删除已有索引目录。'
        }
        $payload = $buildResponse.Content | ConvertFrom-Json
        Write-Ok "索引已构建并激活（indexVersionId=$($payload.indexVersionId)）"
    } finally {
        if ($null -ne $builder -and -not $builder.HasExited) {
            try { $builder.Kill($true) } catch { }
        }
    }
}

# ---------------------------------------------------------------- 状态模式

function Get-KnowledgeState {
    $probe = @'
import json, pathlib, urllib.request, urllib.error
token = pathlib.Path("/run/secrets/rag_internal_token").read_text().strip()
data = json.dumps({"query": "高血压", "topK": 1}).encode()
req = urllib.request.Request("http://127.0.0.1:18082/internal/v1/retrieval/hybrid", data=data, headers={"Content-Type": "application/json", "X-Internal-Token": token})
try:
    urllib.request.urlopen(req, timeout=5).read()
    print("KNOWLEDGE_READY")
except urllib.error.HTTPError as exc:
    print("KNOWLEDGE_NOT_READY", exc.code)
except Exception as exc:
    print("KNOWLEDGE_UNKNOWN", type(exc).__name__)
'@
    $result = Invoke-Compose -Arguments @('exec', '-T', 'rag', 'python', '-c', $probe)
    if ($result.StdOut -match 'KNOWLEDGE_READY') { return 'READY' }
    if ($result.StdOut -match 'KNOWLEDGE_NOT_READY') { return 'NOT_READY' }
    return 'UNKNOWN'
}

function Show-Status {
    Write-Step 'Docker'
    $info = Invoke-Docker -Arguments @('info', '--format', '{{.ServerVersion}}')
    if ($info.ExitCode -ne 0) {
        Write-Warn 'Docker Engine 不可用'
    } else {
        Write-Ok "Engine $($info.StdOut.Trim())"
        $ver = Invoke-Docker -Arguments @('compose', 'version', '--short')
        if ($ver.ExitCode -eq 0) { Write-Ok "Compose $($ver.StdOut.Trim())" } else { Write-Warn 'Compose v2 不可用' }
    }

    Write-Step 'Compose 服务'
    $rows = Get-ComposePs
    if ($rows.Count -eq 0) {
        Write-Info '没有本项目容器（未启动）'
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
    if (Test-HttpOk -Url "http://127.0.0.1:$apiPort/healthz") { Write-Ok "API http://127.0.0.1:$apiPort/healthz" } else { Write-Warn 'API 未响应' }
    if (Test-HttpOk -Url "http://127.0.0.1:$webPort/") { Write-Ok "Web http://127.0.0.1:$webPort/" } else { Write-Warn 'Web 未响应' }
    $ragHealth = Get-ContainerHealth -Name 'aihealth-rag'
    if ($ragHealth -eq 'healthy') { Write-Ok "RAG 容器 healthy（内部 $ragPort，不对外暴露）" } else { Write-Warn "RAG 容器状态：$ragHealth" }

    Write-Step '问安知识库'
    if ($ragHealth -eq 'healthy') {
        $state = Get-KnowledgeState
        if ($state -eq 'READY') { Write-Ok '索引已加载，问安可用' }
        elseif ($state -eq 'NOT_READY') { Write-Warn '索引未就绪（首次需 -InitKnowledge）' }
        else { Write-Warn '知识库状态 UNKNOWN' }
    } else {
        Write-Info 'RAG 未运行，无法探测知识库'
    }
}

if ($Status) {
    Show-Status
    exit 0
}

# ---------------------------------------------------------------- 初始化编排

if ($InitSecrets) { Invoke-InitSecrets }

if ($InitSecrets) {
    $recheck = Get-ComposeConfigResult
    if (-not $recheck.Ok) {
        Fail 'E_COMPOSE' "初始化后 Compose 配置仍无法解析：$($recheck.Detail)" '检查 deploy/.env 的 AIH_SECRETS_DIR 与 secret 文件是否齐全。'
    }
    $config = $recheck.Config
    $ports = Get-PublishedPorts -Config $config
    $secretFiles = Get-SecretFileMap -Config $config
    $apiPort = if ($ports.ContainsKey('api')) { $ports['api'] } else { 8080 }
    $webPort = if ($ports.ContainsKey('web')) { $ports['web'] } else { 80 }
}

# ---------------------------------------------------------------- 启动

Assert-Secrets
Assert-Ports
Assert-Containers
Assert-Images

if ($Rebuild) {
    Write-Step '重建 api / rag / web 镜像'
    $build = Invoke-Compose -Arguments @('build', 'api', 'rag', 'web')
    if ($build.ExitCode -ne 0) {
        Write-Host (Remove-SensitiveLines (($build.StdOut + $build.StdErr)))
        Fail 'E_BUILD' '镜像构建失败。' '检查网络与构建日志；不要删除旧镜像。'
    }
    Write-Ok '镜像构建完成'
}

Write-Step '启动服务（docker compose up -d）'
$up = Invoke-Compose -Arguments @('up', '-d')
if ($up.ExitCode -ne 0) {
    Write-Host (Remove-SensitiveLines (($up.StdOut + $up.StdErr)))
    Show-Diagnostics
    Fail 'E_UP' 'docker compose up 失败。' '根据上方日志修复前置条件；脚本不会自动重建或删除资源。'
}

Write-Step '等待服务就绪'
$deadline = (Get-Date).AddSeconds($TimeoutSeconds)

if (-not (Wait-Until -Condition { (Get-ContainerHealth -Name 'aihealth-mysql') -eq 'healthy' } -Label 'MySQL healthy' -Seconds $TimeoutSeconds)) {
    Show-Diagnostics
    exit $script:ExitTimeout
}
if (-not (Wait-Until -Condition { (Get-ContainerHealth -Name 'aihealth-redis') -eq 'healthy' } -Label 'Redis healthy' -Seconds 60)) {
    Show-Diagnostics
    exit $script:ExitTimeout
}

$migrateOk = Wait-Until -Condition {
    $r = Invoke-Docker -Arguments @('inspect', '--format', '{{.State.Status}} {{.State.ExitCode}}', 'aihealth-migrate')
    if ($r.ExitCode -ne 0) { return $false }
    $parts = $r.StdOut.Trim().Split(' ')
    return ($parts.Count -eq 2 -and $parts[0] -eq 'exited' -and $parts[1] -eq '0')
} -Label 'migrate 退出 0' -Seconds $TimeoutSeconds
if (-not $migrateOk) {
    Show-Diagnostics
    Fail 'E_MIGRATE' 'migrate 未在超时内成功退出。' '查看 migrate 日志；不要手工改库或跳过迁移。'
}

if (-not (Wait-Until -Condition { Test-HttpOk -Url "http://127.0.0.1:$apiPort/healthz" } -Label 'API /healthz 200' -Seconds $TimeoutSeconds)) {
    Show-Diagnostics
    Fail 'E_API' 'API 未在超时内响应 /healthz。' '查看 api 日志与容器状态。'
}

if (-not (Wait-Until -Condition { (Get-ContainerHealth -Name 'aihealth-rag') -eq 'healthy' } -Label 'RAG healthy' -Seconds $TimeoutSeconds)) {
    Show-Diagnostics
    exit $script:ExitTimeout
}

if (-not (Wait-Until -Condition { Test-HttpOk -Url "http://127.0.0.1:$webPort/" } -Label 'Web HTTP 200' -Seconds 60)) {
    Show-Diagnostics
    Fail 'E_WEB' 'Web 未在超时内响应。' '查看 web 日志与 nginx 配置。'
}

if ($InitKnowledge) {
    Invoke-InitKnowledge
}

# ---------------------------------------------------------------- 就绪汇总

Write-Step '启动完成'

$knowledge = Get-KnowledgeState

Write-Host ''
Write-Host ('  访问地址   http://127.0.0.1:' + $webPort) -ForegroundColor Green
Write-Host ('  API 健康   http://127.0.0.1:' + $apiPort + '/healthz') -ForegroundColor Green
if ($knowledge -eq 'READY') {
    Write-Host '  问安知识库 READY' -ForegroundColor Green
} else {
    Write-Host '  问安知识库 NOT_READY（首次需 -InitKnowledge；其余功能不受影响）' -ForegroundColor Yellow
}
Write-Host ''
Write-Host '停止：.\deploy\stop.ps1    （保留容器与数据）'
Write-Host '状态：.\deploy\start.ps1 -Status'
exit 0