# 密钥文件注入（Compose secrets）运维手册

> 阶段：P2-10-R6-D｜日期：2026-11-28
> 适用范围：`deploy/docker-compose.yml` 的 api / rag / mysql / migrate 四个服务。
> **本文件不含任何真实密钥**；示例值一律是明显的假值。

## 1. 目标与边界

解决"敏感凭证以明文出现在 `docker environment` 与 `docker inspect`"的问题：

| 改造前 | 改造后 |
| --- | --- |
| `AIH_JWT_SECRET`、`AIH_MYSQL_DSN`、`AIH_INTERNAL_TOKEN`、`AIH_RAG_INTERNAL_TOKEN` 以明文进 environment | 只传 `*_FILE` 路径，值由只读文件提供 |
| `MYSQL_ROOT_PASSWORD`、`MYSQL_PASSWORD` 进 environment | 改用镜像原生支持的 `MYSQL_*_PASSWORD_FILE` |
| mysql healthcheck 使用 `-uroot -p<密码>`（inspect 可见） | 免密 `mysqladmin ping --protocol=TCP --silent` |
| migrate 命令行内嵌 root 密码（inspect 可见 `Cmd`） | 容器内 `$(cat /run/secrets/...)` 运行时拼装 |

**明确限制**：本地文件型 Compose secrets **不等同于**外部加密密钥管理系统（Vault/KMS/云 Secrets Manager）。
它把密钥从"环境变量/命令行"移到"宿主机上的明文只读文件"，降低了 `docker inspect` 与进程环境泄漏面，
但**不提供**加密、审计、集中轮换或访问控制。需要更强保障时必须另接外部密钥管理系统。

## 2. 宿主机密钥目录

Compose 通过 `AIH_SECRETS_DIR` 定位密钥目录，**必须显式设置**；未设置时 `docker compose` 直接 fail-closed
（避免"忘记准备密钥却用默认弱口令启动"）。

推荐位置（仓库之外，降低误提交风险）：

- Windows：`%LOCALAPPDATA%\aihealth\secrets`
- Linux：`/etc/aihealth/secrets`（`root:root`，`0700`）

目录内固定 6 个文件：

| 文件名 | 内容 | 使用者 |
| --- | --- | --- |
| `mysql_root_password` | MySQL root 口令（单行） | mysql（`MYSQL_ROOT_PASSWORD_FILE`）、migrate |
| `mysql_password` | 业务账号 `aihealth` 口令（单行） | mysql（`MYSQL_PASSWORD_FILE`） |
| `mysql_dsn` | 完整 Go DSN（含业务账号口令） | api（`AIH_MYSQL_DSN_FILE`） |
| `jwt_secret` | HS256 签名密钥（≥32 字节） | api（`AIH_JWT_SECRET_FILE`） |
| `rag_internal_token` | Go → RAG 内部令牌 | api（`AIH_RAG_INTERNAL_TOKEN_FILE`）、rag（`RAG_INTERNAL_TOKEN_FILE`） |
| `rag_go_internal_token` | RAG → Go 内部令牌 | api（`AIH_INTERNAL_TOKEN_FILE`）、rag（`RAG_GO_INTERNAL_TOKEN_FILE`） |

问安使用本地检索与模板回答；正常部署不需要 AI 模型 API Key。

## 3. 生成步骤（不写入 Git、不打印内容）

Windows PowerShell（演示用，务必按需替换路径）：

```powershell
$dir = Join-Path $env:LOCALAPPDATA 'aihealth\secrets'
New-Item -ItemType Directory -Path $dir -Force | Out-Null
# 逐个生成 32 字节随机十六进制（不打印）
function New-Secret { -join ((1..32) | ForEach-Object { '{0:x2}' -f (Get-Random -Max 256) }) }
'MYSQL_ROOT_PASSWORD','MYSQL_PASSWORD','JWT_SECRET','RAG_INTERNAL_TOKEN','RAG_GO_INTERNAL_TOKEN' |
  ForEach-Object { New-Secret | Set-Content -Path (Join-Path $dir ($_.ToLower())) -NoNewline -Encoding utf8 }
# mysql_dsn 需带业务账号口令（从 mysql_password 读取，避免手抄）
$pw = Get-Content (Join-Path $dir 'mysql_password') -Raw
"aihealth:$pw@tcp(mysql:3306)/ai_health?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s" |
  Set-Content -Path (Join-Path $dir 'mysql_dsn') -NoNewline -Encoding utf8
```

> 上面用 `Get-Random` 仅为可读示例；**生产请使用密码学安全随机源**
> （如 `[System.Security.Cryptography.RandomNumberGenerator]::Fill()`）。

Linux：

```bash
sudo install -d -m 700 -o root -g root /etc/aihealth/secrets
for f in mysql_root_password mysql_password jwt_secret rag_internal_token rag_go_internal_token; do
  sudo sh -c "head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n' > /etc/aihealth/secrets/$f"
done
sudo sh -c 'printf "aihealth:%s@tcp(mysql:3306)/ai_health?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s" \
  "$(cat /etc/aihealth/secrets/mysql_password)" > /etc/aihealth/secrets/mysql_dsn'
sudo chmod 600 /etc/aihealth/secrets/*
```

### 3.1 权限要求

| 位置 | 要求 |
| --- | --- |
| 宿主机目录 | `0700`，仅部署账号/root 可读 |
| 宿主机文件 | `0600` |
| 容器内挂载点 | `/run/secrets/<name>`，由 Compose 以**只读**方式挂载（容器内无法修改） |
| 容器内可见性 | 非 root 用户（api 为 uid 10001）可读；写入返回 `Read-only file system` |

## 4. 启动与验证

```powershell
$env:AIH_SECRETS_DIR = Join-Path $env:LOCALAPPDATA 'aihealth\secrets'
.\deploy\verify-mock-gate.ps1 -ExtraComposeFiles @('deploy/docker-compose.production-api.yml')

# 只读核对：environment 里应只剩 *_FILE 路径，没有明文口令
docker compose -p ai-health --env-file <env-file> \
  -f deploy/docker-compose.yml -f deploy/docker-compose.production-api.yml config --format json |
  Select-String -Pattern 'AIH_(JWT_SECRET|MYSQL_DSN|INTERNAL_TOKEN|RAG_INTERNAL_TOKEN)"'   # 期望无命中
```

容器起来后可用：

```powershell
docker exec aihealth-api sh -c 'ls -l /run/secrets'
```

## 5. 代码层读取规则（Go / Python）

敏感项支持两种来源：`NAME` 与 `NAME_FILE`。

| 情形 | 行为 |
| --- | --- |
| 只有 `NAME` | 使用环境变量（开发/既有部署兼容） |
| 只有 `NAME_FILE` | 读取文件；**文件缺失、为空、是目录、超过 64KB、不可读 → 启动失败（fail-closed）** |
| 两者同时设置 | **启动失败**（来源冲突，禁止静默选一个） |
| 两者都未设置 | 返回空；是否允许由各配置项的校验决定（如 JWT 必须 ≥32 字节） |

补充规则：

- 读取时只去掉**行尾** `\r\n`，不改写内容；
- 错误信息只含变量名与路径，**不含密钥内容**；
- API Provider 固定为本地 Mock，不读取 AI 模型 Key，也不支持通过环境变量启用远程模型。

对应实现：`backend/internal/config/secretfile.go`、`rag/app/config.py`。

## 6. AI 配置边界

普通部署固定使用本地 Mock Provider。`AIH_AI_PROVIDER`、模型名、远程地址和模型 Key 均不是受支持的部署配置；旧环境变量不会启用远程模型。问安离线问答由本地 RAG 检索和模板答案提供。

## 7. 换密钥（轮换）

1. 生成新值写入宿主机密钥文件（同一路径覆盖即可，勿留旧副本）；
2. 受影响服务需**重建容器**才能读到新值（进程内不做热加载）；
3. 轮换顺序参考 `docs/p2-10-r6a-credential-exposure-remediation-assessment-2026-11-28.md` §8：
   mysql → 内部 Token 对 1 → 内部 Token 对 2 → JWT；
4. 轮换后必须验证：`verify-mock-gate.ps1`、业务登录与检索链路。

## 8. 密钥文件丢失 / 损坏

| 情形 | 影响 | 处理 |
| --- | --- | --- |
| 文件缺失 | 容器**启动失败**（fail-closed），不会用弱默认值顶上 | 从备份的密钥材料恢复；无备份则视为凭证丢失，需按轮换流程重建全部相关凭证 |
| 文件为空 | 启动失败（`密钥文件内容为空`） | 同上 |
| `NAME` 与 `NAME_FILE` 同时存在 | 启动失败（来源冲突） | 二选一，生产只保留 `_FILE` |
| MySQL 口令文件与数据库实际口令不一致 | mysql 容器 healthcheck 仍可能通过（免密检查），但 **api 连接失败**、migrate 失败 | 用 root 会话 `ALTER USER` 对齐，或从备份恢复口令文件 |

**注意**：MySQL 官方镜像的 `MYSQL_*_PASSWORD_FILE` **只在数据卷首次初始化时生效**；已初始化的卷改文件不会改数据库口令，
必须用 `ALTER USER` 同步（见 R6-A 报告）。

## 9. Windows 与 Linux 差异

| 项 | Windows（Docker Desktop） | Linux |
| --- | --- | --- |
| 宿主路径 | `%LOCALAPPDATA%\aihealth\secrets`（反斜杠需在 compose 中写正斜杠或加引号） | `/etc/aihealth/secrets` |
| 文件权限 | NTFS ACL（建议移除继承、仅当前用户） | POSIX `0600`/`0700` |
| 挂载 | Compose 绑定挂载，容器内 `/run/secrets/*` 只读 | 同左 |
| 行尾 | 用 `-NoNewline` 避免 CRLF 进入密钥 | `tr -d '\n'` 或 `printf` |

两种环境的**代码行为一致**（同一套 `_FILE` 解析规则与 fail-closed 语义）。

## 10. 已知边界

- mysql healthcheck 的免密检查**只证明服务可达**，不证明账号口令正确；口令是否正确由 api 的真实连接与 migrate 证明。
- Compose 对"secret 文件不存在"在 `config` 阶段**不报错**，失败发生在容器启动；因此部署前必须自行确认文件齐全（见 §4）。
- 本方案未覆盖：Redis 口令轮换（当前 `redis` 无口令）、镜像内密钥、外部 KMS 集成。
