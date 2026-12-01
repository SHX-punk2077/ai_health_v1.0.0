#Requires -Version 7.0
<#
.SYNOPSIS
  静态验证普通 Compose 不注入远程模型配置，并保留所需的文件型 Secret。
.DESCRIPTION
  只执行 docker compose config，不启动、停止、重建或检查容器。
  使用空的合成 env-file 与临时路径，不读取项目 .env 或真实 Secret 文件。
#>
[CmdletBinding()]
param(
    [string]$MainCompose = (Join-Path $PSScriptRoot 'docker-compose.yml'),
    [string[]]$ExtraComposeFiles = @(),
    [string]$DockerExe = 'docker'
)

$ErrorActionPreference = 'Stop'
$script:checks = 0
$script:failures = [System.Collections.Generic.List[string]]::new()

function Check([string]$Name, [bool]$Ok) {
    $script:checks++
    if ($Ok) { Write-Output "CHECK_OK $Name" }
    else { $script:failures.Add($Name); Write-Output "CHECK_FAIL $Name" }
}

$envNames = @('AIH_SECRETS_DIR', 'COMPOSE_DISABLE_ENV_FILE', 'AIH_AI_PROVIDER', 'AIH_AI_MODEL', 'AIH_AI_BASE_URL', 'AIH_AI_API_KEY', 'AIH_AI_API_KEY_FILE', 'AIH_LLM_API_KEY')
$savedEnv = @{}
foreach ($name in $envNames) { $savedEnv[$name] = [Environment]::GetEnvironmentVariable($name, 'Process') }
$emptyEnvFile = [System.IO.Path]::GetTempFileName()

function Invoke-ComposeConfig([bool]$WithSecretsDir) {
    if ($WithSecretsDir) { $env:AIH_SECRETS_DIR = [System.IO.Path]::GetTempPath() }
    else { Remove-Item Env:AIH_SECRETS_DIR -ErrorAction SilentlyContinue }
    $env:COMPOSE_DISABLE_ENV_FILE = '1'

    $argsList = @('compose', '--env-file', $emptyEnvFile, '-p', 'aihealth-mock-gate', '-f', (Resolve-Path -LiteralPath $MainCompose).Path)
    foreach ($file in $ExtraComposeFiles) { $argsList += @('-f', (Resolve-Path -LiteralPath $file).Path) }
    $argsList += @('config', '--format', 'json')
    $output = & $DockerExe @argsList 2>$null
    $exitCode = $LASTEXITCODE
    if ($exitCode -ne 0) { return @{ Ok = $false; Config = $null } }
    try { return @{ Ok = $true; Config = (($output -join "`n") | ConvertFrom-Json) } }
    catch { return @{ Ok = $false; Config = $null } }
}

try {
    # Hostile legacy values are synthetic; Compose must not pass them into api.environment.
    $env:AIH_AI_PROVIDER = 'deepseek'
    $env:AIH_AI_MODEL = 'synthetic-model'
    $env:AIH_AI_BASE_URL = 'https://invalid.example'
    $env:AIH_AI_API_KEY = 'synthetic-placeholder'
    $env:AIH_AI_API_KEY_FILE = 'C:\missing\synthetic-key'
    $env:AIH_LLM_API_KEY = 'synthetic-legacy-placeholder'

    $withSecrets = Invoke-ComposeConfig $true
    Check 'compose_resolves_with_secret_directory' $withSecrets.Ok
    if ($withSecrets.Ok) {
        $apiEnv = $withSecrets.Config.services.api.environment
        foreach ($name in @('AIH_AI_PROVIDER', 'AIH_AI_MODEL', 'AIH_AI_BASE_URL', 'AIH_AI_API_KEY', 'AIH_AI_API_KEY_FILE', 'AIH_LLM_API_KEY')) {
            Check ("api_omits_" + $name) (-not ($apiEnv.PSObject.Properties.Name -contains $name))
        }
        foreach ($name in @('AIH_MYSQL_DSN_FILE', 'AIH_JWT_SECRET_FILE', 'AIH_INTERNAL_TOKEN_FILE', 'AIH_RAG_INTERNAL_TOKEN_FILE')) {
            Check ("api_keeps_" + $name) (($apiEnv.PSObject.Properties.Name -contains $name) -and -not [string]::IsNullOrWhiteSpace([string]$apiEnv.$name))
        }
    }

    $withoutSecrets = Invoke-ComposeConfig $false
    Check 'missing_secret_directory_fails_closed' (-not $withoutSecrets.Ok)
} catch {
    Write-Output ("MOCK_GATE_ERROR=" + $_.Exception.GetType().Name)
    $script:failures.Add('unexpected_error')
} finally {
    foreach ($name in $envNames) {
        $value = $savedEnv[$name]
        if ($null -eq $value) { Remove-Item -Path ("Env:" + $name) -ErrorAction SilentlyContinue }
        else { [Environment]::SetEnvironmentVariable($name, $value, 'Process') }
    }
    Remove-Item -LiteralPath $emptyEnvFile -Force -ErrorAction SilentlyContinue
}

if ($script:failures.Count -gt 0) {
    Write-Output ("MOCK_GATE_RESULT=FAIL checks=" + $script:checks + " failures=" + $script:failures.Count)
    exit 1
}
Write-Output ("MOCK_GATE_RESULT=PASS checks=" + $script:checks)
