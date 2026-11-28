# PHASE 13-R1-REDIS-ISOLATION-PRECHECK — 执行报告

> 报告日期：2026-11-27（Asia/Shanghai）
> 执行窗口：2026-11-27 08:40 起至 2026-11-27 08:45:36 +08:00（本机时间；报告生成于最后一刻）
> 项目：D:\GoLand_workspace\Projects\ai_health
> Prompt：用户 m00179（Prompt 自身声明"不等于执行授权，必须由用户另行明确批准执行"）
> 执行授权：用户对 ask_user_question（id: r1-redis-precheck-approval）选择「批准执行（推荐）」
> 阶段性质：只读检查 + 静态配置审查 + 配置/保护方案；未启动后端/前端，未写 Redis，未执行 Migration，未改动仓库或系统配置
> **最终结论：BLOCKED** —— DB1 空库与"仓库外配置固定 DB1"均可行，但当前 Redis 存在程序级入站放行规则且活动网络为 Public、Redis 无 AUTH，网络边界不可信，不满足安全启动测试后端的前置条件。

## 0. 结论摘要

| 检查项 | 状态 | 证据 |
|---|---|---|
| Redis 实例与版本可确认 | PASS | §3 |
| DB1 当前为空库（DBSIZE=0） | PASS（空库证据，非独占证明） | §3.3 |
| DB0/DB15 未被本阶段操作 | PASS（只读计数 44/2 未变） | §3.3 |
| Redis 网络边界可信 | **FAIL**（Public 网络下 redis-server 入站 Allow、Remote=Any、无 AUTH） | §4 |
| 后端配置可固定 redis.db=1 | PASS（RedisConfig.DB + 仓库外配置文件） | §5 |
| 外部独立配置注入可行 | PASS（-config / AIH_CONFIG） | §5.3、§6 |
| 静默回退 DB0 防护 | PARTIAL（无代码级校验；漏写 db 缺省为 0） | §5.4 |
| PHASE 13 Redis 前置条件 | **NOT MET / BLOCKED** | §8 |

结论要点：

1. **可以**确认测试后端具备指向现有 Redis DB1 的配置能力，且不需要修改仓库默认配置（静态审查结论）。
2. **不能**确认该 Redis 的网络边界可信：当前活动网络为 Public，且存在 2 条启用中的入站 Allow 规则（程序 D:\develop\redis8.4\redis-server.exe，Remote=Any，LocalPort=Any，Profile=Public）；Redis 无 AUTH、bind 为通配地址。同网段可达主机可未认证访问 6379。
3. 依据本 Prompt §3.1、§5 停止条件 1、§7，判定 **BLOCKED**；不得启动测试后端，PHASE 13 运行验收不具备 Redis 前置条件。

## 1. 执行授权与范围

### 1.1 授权

- 用户 m00179 下发 PHASE 13-R1-REDIS-ISOLATION-PRECHECK Prompt，其中明确"本 Prompt 不等于执行授权。必须由用户另行明确批准执行。"
- 执行前通过 ask_user_question（id: r1-redis-precheck-approval）请求确认，用户选择「批准执行（推荐）」。
- 本报告只覆盖该 Prompt 允许的只读检查、静态配置审查、仓库外配置方案、DB1 启动保护设计与报告交付。

### 1.2 实际执行范围

- 只读命令：Git 只读；Redis PING / DBSIZE / INFO server / CONFIG GET（只读）；进程、监听、网络与防火墙只读查询；仓库文件只读审查。
- 唯一写动作：新增本报告文件 docs/phase13-r1-redis-isolation-precheck-report-2026-11-27.md。
- 未执行的操作见 §9 只读合规声明。

### 1.3 与阶段目标对应

- 目标 1（Redis 网络边界只读检查）：已完成，发现阻塞项（§4）。
- 目标 2（后端 Redis 配置静态检查）：已完成（§5）。
- 目标 3（仓库外测试配置方案）：已给出结构与注入方式（§6）。
- 目标 4（DB1 启动保护条件）：已给出条件、核对清单与缺口（§7）。
- 目标 5（是否满足 PHASE 13 Redis 前置条件）：结论 BLOCKED（§8）。

## 2. 环境与 Git 基线

### 2.1 固定环境

| 项 | 值 |
|---|---|
| 项目目录 | D:\GoLand_workspace\Projects\ai_health |
| MySQL 服务 | MySQL80，3306 监听（Running）；本阶段未连接、未执行 SQL |
| Redis | 6379，本机现有实例（只读检查，见 §3） |
| 后端 8080 / 前端 5173 | 无监听；本阶段未启动 |
| Docker / Playwright | 本阶段未使用 |
| PHASE 8E | 仍 BLOCKED，未构建、未使用 WSL/Windows Go 绕过 |

### 2.2 Git 前后状态

执行前（2026-11-27 08:41:59，只读采集）：

- 分支 / HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`
- `git status --porcelain -uall`：7079 行（54 tracked modified + 7025 untracked）
- 折叠 `git status --porcelain`：197 行
- 完整 status SHA-256：`4BD6C03EB0B2D6B5F95A34290D50CE31B3ED210DCFA2CE11EDD1C6A858213A79`

写入本报告后（同一方法重新采集）：

- 分支 / HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变化）
- `git status --porcelain -uall`：7080 行（54 tracked modified + 7026 untracked）
- 折叠 `git status --porcelain`：198 行
- 完整 status SHA-256：`E5840B2D0E4031E76648407FC13D78E35884991436799848C937E165ADC278BE`
- 与执行前对比：HEAD 未变；tracked modified 数量 54（前 54）；full 7080（前 7079）、untracked 7026（前 7025）、折叠 198（前 197），与“仅新增本报告 1 个文件”的预期一致。

说明：Git 全程只读，未执行 add / commit / reset / checkout / stash / clean 等写操作。SHA-256 计算方式与上一阶段一致：对 `git status --porcelain -uall` 文本以 LF 连接、UTF-8 编码后取 SHA-256。

### 2.3 环境只读复核

- MySQL80 服务：Running，3306 监听；未连接 MySQL，未执行任何 SQL。
- Redis：PING 返回 PONG（无 AUTH），详见 §3。
- 8080 / 5173：无监听，未启动后端或前端。
- 未读取 .env、密码、JWT Secret、DSN、API Key 或 Redis 键名/键值。

## 3. Redis 只读检查

### 3.1 进程与监听

| 项 | 值 |
|---|---|
| Redis 进程 | 1 个：PID 2100 |
| 可执行文件 | D:\Develop\Redis8.4\redis-server.exe |
| 启动时间 | 2026-11-27 07:19:33 |
| 监听地址 | :::6379 与 0.0.0.0:6379（均为 PID 2100） |
| 已建立连接 | 0（检查时无已连接客户端） |
| AUTH | 不需要（PING 直接成功；未读取 requirepass） |

### 3.2 版本与关键配置（INFO server / CONFIG GET，只读）

| 项 | 值 |
|---|---|
| redis_version | 8.4.0 |
| redis_mode | standalone |
| os | CYGWIN_NT-10.0-26100 3.6.5-1.x86_64 |
| arch_bits | 64 |
| tcp_port | 6379 |
| executable | /Redis8.4/redis-server |
| config_file | 空（未通过 redis.conf 启动） |
| connected_clients | 1（检查会话自身） |
| protected-mode | yes |
| bind | "* -::*"（显式通配绑定） |
| databases | 16 |

说明：

- `protected-mode=yes` 只表示 Redis 的"未显式 bind 且无密码"保护机制处于开启状态；当前实例已显式配置通配 bind，因此该机制的默认回环限制不构成访问控制。是否可从外部访问取决于 Windows 防火墙与网络边界（见 §4）。
- 未执行 `CONFIG SET`、未修改任何配置、未重载/重启。

### 3.3 DB 键数量（只读 DBSIZE，不读取键名或键值）

| 逻辑 DB | DBSIZE | 说明 |
|---|---:|---|
| DB0 | 44 | 既有业务/未知归属键；本阶段未触碰 |
| DB1 | 0 | 用户指定供 PHASE 13 测试后端使用；为空库 |
| DB15 | 2 | 上一阶段已知的 2 个无过期键；本阶段未触碰、未读取键名/值 |

- 未切换 DB 执行写操作，未执行 SET / DEL / EXPIRE / FLUSHDB / FLUSHALL。
- DB1 DBSIZE=0 只是"空库证据"，不等于"独占证据"；DB1 的独占性依据是用户明确确认（DB1 专供 PHASE 13 测试后端使用），且逻辑数据库本身不构成安全隔离边界（与 Prompt §3.4 一致）。

## 4. 网络边界判定（关键发现，BLOCKED 直接原因）

### 4.1 当前活动网络

| 项 | 值 |
|---|---|
| 接口 | WLAN |
| NetworkCategory | Public |
| IPv4 / IPv6 连接性 | Internet / Internet |
| SSID / IP 等网络标识 | 不在报告中记录 |

### 4.2 防火墙有效策略（只读查询）

- Get-NetFirewallProfile：Domain / Private / Public 三个 profile 均 Enabled=True，DefaultInboundAction=NotConfigured，DefaultOutboundAction=NotConfigured。
- netsh advfirewall show allprofiles：三个 profile 均为 State ON、Firewall Policy = BlockInbound,AllowOutbound。
- 即：系统级默认入站策略为阻止；但已存在的显式入站 Allow 规则会覆盖默认策略（见 §4.3）。

### 4.3 发现的 Redis 程序级入站放行规则（关键证据）

| 项 | TCP 规则 | UDP 规则 |
|---|---|---|
| 规则名 | TCP Query User{4F552FDD-AE5B-4810-B4EA-30393E0AF754}D:\develop\redis8.4\redis-server.exe | UDP Query User{3E01BE4D-2A98-47C4-9AED-C6CC68A315AB}D:\develop\redis8.4\redis-server.exe |
| DisplayName | redis-server | redis-server |
| Direction / Action | Inbound / Allow | Inbound / Allow |
| Enabled | True | True |
| Profile | Public | Public |
| Program | D:\develop\redis8.4\redis-server.exe | D:\develop\redis8.4\redis-server.exe |
| Protocol | TCP | UDP |
| LocalPort | Any | Any |
| RemoteAddress | Any | Any |
| Service / EdgeTraversal | Any / 空 | Any / 空 |

含义：当活动网络为 Public 时，允许**任意远端地址**访问该 Redis 进程的**任意本地端口**（Redis 实际监听 6379 TCP），且规则处于启用状态。当前活动网络恰为 Public。

两条规则按规则名（"TCP/UDP Query User{...}"）与描述判断，来源于 Windows 防火墙的"允许应用通过防火墙"用户放行提示；本阶段未查安全事件日志，未修改规则。

### 4.4 缓解因素排查（均未发现）

- 启用中的入站 Block 规则共 3 条；无一条匹配 redis 程序、6379 端口或 broad any-any（匹配数 0）。Block 规则若存在可覆盖 Allow，但此处不存在。
- Broad inbound Allow（Program=* 且 LocalPort=*）规则 0 条。
- 显式 LocalPort=6379 的端口规则 0 条——说明**只检查端口级规则会漏掉程序级规则**；上一阶段 R1 报告的防火墙证据（仅端口规则数为 0）因此不完整，本报告更正。
- 启用中的入站 Allow 规则共 206 条（其中 RemoteAddress=Any 的 153 条）；未逐条完整审计，但已发现的两条 redis-server 规则足以判定暴露。

### 4.5 判定与解释

- 事实组合：Redis 无 AUTH + bind "* -::*" 监听所有接口 + 活动网络 Profile=Public + 存在 redis-server 入站 Allow（Remote=Any、LocalPort=Any、TCP）。
- 结论：**Redis 网络边界不可信**。同一 WLAN 内可路由到本机的主机可未认证访问 6379；若上游网络存在端口转发/DMZ，暴露面可能更大（本阶段未评估上游网络）。
- 本阶段未做跨机实测：没有受控的第二台主机，且主动探测需要对端资源与明确授权；依据 Windows 防火墙规则语义与当前 profile 组合，已足以按 Prompt §3.1 判定"无法证明网络边界可信"，且属于 Prompt §5 停止条件 1 的"Redis 监听在不可信网络，且无法确认有效网络隔离"。
- 因此不按 CONDITIONAL PASS 处理，按 **BLOCKED** 处理（见 §8）。
- 风险等级：P1。除测试用途外，现有 DB0 的 44 个键（既有业务/未知归属）在同一边界下同样暴露；本阶段未读取、未修改、未清理任何键。
- 本阶段未修改防火墙、路由、网络配置、Redis bind、protected-mode 或端口；仅做只读查询。

## 5. 后端 Redis 配置静态审查

### 5.1 配置来源与优先级

| 优先级 | 来源 | 说明 |
|---:|---|---|
| 1 | 命令行 `-config` | `backend/cmd/api/main.go:28`：`cfgPath := flag.String("config", envOr("AIH_CONFIG", "configs/config.yaml"), "配置文件路径")`；显式 `-config` 覆盖默认值 |
| 2 | 环境变量 `AIH_CONFIG` | 仅在未传 `-config` 时作为 flag 默认值（main.go:28 的 envOr） |
| 3 | 仓库默认配置文件 | `backend/configs/config.yaml`：redis 段在 17–21 行，addr 127.0.0.1:6379、password 空、db 0、pool_size 20；mysql.dsn 与 jwt.secret 默认空，需 `AIH_MYSQL_DSN` / `AIH_JWT_SECRET` 注入 |
| 4 | AIH_* 环境变量显式覆盖 | `config.go:409-442` 在 Unmarshal 后按固定名单覆盖；其中 Redis 只有 `AIH_REDIS_ADDR`（:416）与 `AIH_REDIS_PASSWORD`（:417），**没有 AIH_REDIS_DB** |

### 5.2 配置结构是否支持 `redis.db: 1`

- `backend/internal/config/config.go:41-46`：`type RedisConfig struct { Addr string mapstructure:"addr"; Password string; DB int mapstructure:"db"; PoolSize int }`。
- 支持 YAML 写 `redis.db: 1`；启动时 `backend/internal/bootstrap/redis.go:13-28` 的 `NewRedis` 直接使用 `cfg.Redis.DB` 构造 `redis.Options`，无额外转换或覆盖。
- 其它 Redis 参数：Addr、Password、PoolSize 同源；Dial/Read/Write timeout 固定 3s（Redis 创建时）；本阶段未运行验证。

### 5.3 独立配置注入

- `main.go:28/31`：`config.Load(*cfgPath)` 使用 `viper.SetConfigFile(file)` 读取任意路径文件，不要求位于仓库。
- 因此可用仓库外临时 YAML + `-config`（或 `AIH_CONFIG`）启动，仓库内 `backend/configs/config.yaml` 保持不变。
- 本阶段未创建该文件、未启动后端。

### 5.4 静默回退 DB0 风险

- `config.go:454-478` 的 `Validate()` 只校验：jwt.secret 长度 >= 32（错误文案"config: jwt.secret 必须至少 32 字节（用 AIH_JWT_SECRET 注入）"）、mysql.dsn 非空（"config: mysql.dsn 不能为空"）、AI/RAG 默认值、server.addr 缺省 ":8080"；**不校验 redis.addr、不校验 redis.db**。
- 若外部配置漏写 `redis.db`：mapstructure 解出零值 DB=0，启动无提示、无警告，后端会静默连接 DB0。
- 结论：存在"静默回退 DB0"的配置缺口（见 §7、§10 的 D-R1-02）；项目当前没有代码级 DB==1 保护，只能靠"配置文件显式写 db: 1 + 启动前人工核对 + 运行后 DBSIZE 对比"缓解。
- 本判断为静态审查结论，未通过运行验证。

### 5.5 启动链路、降级与 /healthz

- `main.go:62`：`bootstrap.NewDB(cfg)` 失败时 Fatal（MySQL 不可用则启动失败）。
- `main.go:72-75`：`bootstrap.NewRedis(cfg)` 失败时仅 `lg.Warn("connect redis failed, cache will be degraded: " + err.Error())`，不退出。
- `bootstrap/redis.go:13-28`：`redis.NewClient(&redis.Options{Addr, Password, DB, PoolSize, DialTimeout/ReadTimeout/WriteTimeout: 3s})`；随后 `Ping` 3s，失败返回 error。
- `backend/internal/router/router.go:29-35`：`GET /healthz`，若 `store.Ping` 失败返回 503 `{"status":"degraded","redis":err.Error()}`；成功返回 200 `{"status":"ok"}`。
- `backend/internal/pkg/cache/cache.go:98-104`：`Store.Ping` 对 `rdb == nil` 返回 "redis client is nil" 错误（/healthz 返回 503，不会 panic）。
- 结论：Redis 连接失败不阻止进程启动，但 /healthz 会 503；R1 必须以 `/healthz` 返回 200 且 status=ok 作为"Redis 前置通过"的门。

### 5.6 环境变量覆盖冲突

- `AIH_REDIS_ADDR` / `AIH_REDIS_PASSWORD` 会覆盖外部配置文件的 addr/password；若环境中残留指向其他实例的值，实际连接目标可能与配置文件不一致。
- 无 `AIH_REDIS_DB`：DB 不能被环境变量覆盖（同样意味着不能用环境变量把 DB 修正为 1，必须写配置文件）。
- Viper `AutomaticEnv()` 对 `Unmarshal` 是否生效：按 viper 的已知行为，AutomaticEnv 主要影响 `Get`，`Unmarshal` 通常需要显式 `BindEnv`；项目因此在 Unmarshal 后使用固定 override 名单，而名单中没有 DB。该结论为静态判断，本阶段未运行验证。
- 启动前必须确认：`AIH_REDIS_ADDR` / `AIH_REDIS_PASSWORD` 为空或与预期完全一致；`AIH_CONFIG` 与 `-config` 不同时设置导致路径二义。
- 未读取 .env；静态审查中后端 `main.go` / `config.go` 未发现 dotenv 自动加载逻辑。

### 5.7 相关约束

- Redis key 前缀为 `aihealth:*`（`backend/internal/consts/consts.go:16-30`：auth access/refresh/uid_jti、perm、role、login:fail、cache:profile、cache:sport:types、cache:menu:tree、ai:ctx、ai:lock、rl）。
- 测试环境约定：`docs/health-privacy.md:127` 记录"测试库使用 ai_health_test，Redis 测试固定 DB 15"；集成测试硬编码 DB15 并执行 FLUSHDB：`backend/internal/router/authz_test.go:101`、`backend/internal/service/auth_service_test.go:84`（AIH_TEST_REDIS_ADDR）。
- 因此 DB15 不应被 PHASE 13 测试后端使用；本次用户设计 DB1 与既有测试 DB15 分离。DB15 现有 2 个键仍未处理（不属本阶段授权范围）。

## 6. 仓库外独立测试配置注入方案

### 6.1 原则

- 不修改仓库内 `backend/configs/config.yaml`、代码、依赖或 lockfile。
- 使用仓库外临时 YAML + `-config`（或 `AIH_CONFIG`）；真实 DSN、JWT Secret 由用户安全注入，不写入仓库、报告、日志或聊天。
- 本阶段只给出结构方案，不生成真实密码、不创建文件、不启动后端。

### 6.2 配置结构（占位符；不含真实值）

```yaml
server:
  addr: ":8080"

mysql:
  # 由用户安全注入：指向 ai_health_p13_20261127_test，使用 aihealth_p13_app@127.0.0.1
  dsn: "<R1 安全注入，本报告不记录>"
  max_open: 20
  max_idle: 10
  slow_threshold: "200ms"

redis:
  addr: "127.0.0.1:6379"
  password: ""
  db: 1              # 必须显式写 1，禁止省略
  pool_size: 20

jwt:
  # 独立随机 Secret，至少 32 字节；由用户安全注入，不写入仓库/报告
  secret: "<R1 安全注入，至少 32 字节>"
  issuer: "ai-health-p13"
  access_ttl: "2h"
  refresh_ttl: "168h"

ai:
  provider: "mock"   # 固定 mock，不调用真实 DeepSeek
  # 不配置 ai.api_key；不设置 AIH_AI_API_KEY

internal:
  token: "<按需注入或留空；R1 不调用内部接口>"

rag:
  rerank_enabled: false
```

说明：`access_ttl` / `refresh_ttl` / `slow_threshold` 等取值可沿用仓库配置或由 R1 决定；表中标注"安全注入"的字段在 R1 前由用户提供，不进入本报告。

AI 说明（静态审查）：

- `config.go:188-195` `CheckStartupKey`：provider=mock 时无需 API Key；
- `config.go:206-230` `CheckAuthorizedTarget`：provider=mock 豁免生产目标白名单；
- 因此 ai.provider=mock 且不设 AIH_AI_API_KEY 时，`main.go:53/57` 的启动检查可通过（静态判断，未运行验证）；R1 不调用任何 AI/Agent/RAG 接口。

### 6.3 注入方式与优先级

- 方式 A：`<后端二进制> -config "<仓库外路径>"`（推荐；flag 显式覆盖默认）。
- 方式 B：`set AIH_CONFIG=<仓库外路径>` 后启动（仅在未传 `-config` 时生效）。
- 两者不要同时设置不同路径。
- 优先级：命令行 `-config` > `AIH_CONFIG` > 默认 configs/config.yaml；读取文件后再应用 `AIH_*` 显式覆盖名单（不含 DB）。
- 配置文件路径必须在仓库外；R1 中临时文件的创建、权限与清理边界应在 R1 授权中明确。

### 6.4 启动前环境变量核对（只读）

- 必须为空或与预期一致：`AIH_REDIS_ADDR`（为空；或等于 127.0.0.1:6379）、`AIH_REDIS_PASSWORD`（为空）、`AIH_MYSQL_DSN`、`AIH_JWT_SECRET`、`AIH_AI_API_KEY`（不得设置真实 Key）。
- 禁止设置：任一 DeepSeek/真实 provider 的 API Key；`AIH_AI_PROVIDER` 不应覆盖为真实 provider。
- DB 无法由环境变量指定：必须确认外部 YAML 中显式存在 `redis.db: 1`。

### 6.5 生命周期与清理边界

- 临时配置含测试 DSN 与独立 JWT Secret，应存放在仓库外专用临时目录，权限最小化；R1 结束后按授权清理。
- 本阶段未创建该文件，因此不存在需清理的残留。

## 7. DB1 启动保护条件与缺口

### 7.1 设计条件（Prompt §3.4）与项目能力

| # | 条件 | 项目当前能力 | 状态 |
|---:|---|---|---|
| 1 | Redis 地址必须匹配预期测试实例 | 可配置（外部 YAML）+ 可人工核对（env、进程、端口、INFO server） | 可行，依赖人工 |
| 2 | Redis 端口必须匹配预期端口 | 同上 | 可行，依赖人工 |
| 3 | Redis DB 必须明确等于 1 | YAML 可显式写 db: 1；无 env DB；无代码校验 | 可行，依赖人工 |
| 4 | 不允许缺省 DB 后自动使用 DB0 | 无默认值保护；省略 redis.db 即 0 | **缺口** |
| 5 | 不允许 DB1 配置无法解析时静默降级 | YAML 类型错误会启动失败；字段省略不会 | 部分覆盖 |
| 6 | 不允许测试配置指向 DB0 或 DB15 | 只能靠配置核对 + 运行前后 DBSIZE 对比 | 依赖人工 |
| 7 | 不允许连接未经确认的 Redis 实例 | 靠 env 核对 + 进程路径/端口/INFO + 网络边界门 | 依赖人工；当前网络边界 FAIL |

### 7.2 启动前只读核对清单（R1 使用）

1. 确认 `-config` 指向仓库外文件，且文件内显式存在 `redis.db: 1`（禁止省略）。
2. 确认文件内 `redis.addr: 127.0.0.1:6379`、`redis.password: ""`。
3. 确认环境变量：`AIH_REDIS_ADDR` / `AIH_REDIS_PASSWORD` 为空或与预期一致；`AIH_CONFIG` 与 `-config` 不冲突。
4. 只读确认 Redis 实例：进程路径 D:\Develop\Redis8.4\redis-server.exe、PID、监听 6379；`redis-cli INFO server` 的版本/端口与预期一致。
5. 只读确认键数量基线：`redis-cli PING`；DB1 DBSIZE=0；DB0/DB15 DBSIZE 记录为基线（当前 44/2，运行后复核不变）。
6. **网络边界门（当前 FAIL）**：活动网络 Profile 不得为 Public，或不存在 redis-server 程序级入站 Allow（Remote=Any）规则；当前两条规则存在且 Profile=Public，故该门未通过，不得启动。
7. 启动后：`GET http://127.0.0.1:8080/healthz` 必须 200 且 `{"status":"ok"}`。
8. 启动后复核 DB0/DB15 DBSIZE 与基线一致；DB1 仅应出现后端自身测试键（R1 只读验收原则上不执行登录/业务写入；/healthz 本身不写键）。

### 7.3 缺口

- 无代码级校验（没有 DB==1、addr 白名单、实例指纹校验）；启动日志也不打印实际 Redis DB。
- 因此"后端实际连到 DB1"只能由：外部配置静态核对 + 启动后行为观察（DB0/DB15 计数不变、DB1 变化）+ R1 运行验收共同证明。
- 在 R1 前，以上缺口由人工清单缓解；是否可接受由用户决定。

## 8. 是否满足 PHASE 13 Redis 前置条件

| 条件 | 本阶段结果 |
|---|---|
| Redis 实例确认（版本 8.4.0、端口 6379、进程 PID 2100、路径） | PASS |
| DB1 目标库可用且为空（DBSIZE=0） | PASS（空库证据）；独占性依据用户确认，CONDITIONAL |
| 网络边界满足"仅可信本机/内部网络访问" | **FAIL**（Public 网络 + redis-server 入站 Allow Remote=Any + 无 AUTH） |
| 后端可固定 DB1 且不修改默认业务配置 | PASS（静态审查） |
| 不存在静默回退 DB0 的未解决风险 | **PARTIAL**（存在配置缺口，需人工核对缓解） |
| 所有检查只读 | PASS（§9） |
| **综合结论** | **BLOCKED**（依据 Prompt §7：无法确认 Redis 网络边界） |

对 PHASE 13 的影响：

- 即使 MySQL/Schema/后端/前端/Playwright 其它条件后续补齐，**Redis 网络边界未修复前不得启动后端**，PHASE 13 不具备开始条件。
- 同时提示：MySQL 两个测试账号（aihealth_p13_migrate / aihealth_p13_app @127.0.0.1）在上一阶段整改后新口令未保留，当前无人知晓；R1 前需用户在本机重置或提供安全注入。该事项独立于本阶段的 Redis 检查，仍未关闭。

## 9. 只读合规声明

本阶段未执行以下操作：

- Redis 写：SET / DEL / EXPIRE / FLUSHDB / FLUSHALL / CONFIG SET / AUTH 修改；未切换 DB 执行写；未读取任何键名或键值（包括 DB15 两个未知键）。
- Redis 服务变更：未重启、未停止、未重载；未修改 bind、protected-mode、端口、密码。
- 防火墙/网络/系统：未修改防火墙规则或配置、路由、网络 profile、系统权限；仅做只读查询。
- 服务与业务：未启动后端、前端、Docker、Playwright；未执行 Migration / Seed；未创建测试用户或健康数据；未调用健康业务 API；未调用真实 DeepSeek。
- MySQL：未连接、未执行 SQL、未修改数据库/账号/权限。
- 仓库：未修改代码、配置、依赖、lockfile、Migration；未执行 Go 构建/测试；未执行 Git 写操作；未清理任何文件或缓存。
- 凭据：未读取 `.env`、密码、JWT Secret、完整 DSN、API Key；未读取 `requirepass`。
- 唯一写入：本报告文件 `docs/phase13-r1-redis-isolation-precheck-report-2026-11-27.md`。

## 10. 配置缺陷清单

| 编号 | 级别 | 缺陷 | 影响 | 建议（需授权后执行） |
|---|---|---|---|---|
| D-R1-01 | P1（环境/安全） | Redis 无 AUTH、bind 通配；活动网络 Public；存在 redis-server 程序级入站 Allow（Remote=Any、LocalPort=Any） | 同网段主机可未认证访问 6379；DB0 现有 44 键同处边界 | 删除/限制该入站规则，或 bind 127.0.0.1，或使用仅回环的独立 Redis；均需单独授权 |
| D-R1-02 | P2（配置） | 无 AIH_REDIS_DB；Validate 不校验 redis.db；省略 redis.db 静默为 0 | 外部配置漏写即连 DB0，无告警 | R1 通过外部配置显式 db: 1 + 启动前人工核对 + 运行后 DBSIZE 对比；代码级校验需另立变更授权 |
| D-R1-03 | P3（既有行为） | Redis 连接失败仅告警降级，不阻止启动 | 测试后端可能在 Redis 降级状态下运行 | R1 以 /healthz 200 且 status=ok 作为门 |
| D-R1-04 | P3（证据方法） | 上一阶段 R1 报告仅检查端口级防火墙规则（LocalPort=6379），未检查程序级规则 | 当时的网络边界结论不完整 | 本报告已更正；后续边界检查应同时覆盖程序级与端口级规则 |

## 11. 未验证事项及原因

| 项 | 原因 / 边界 |
|---|---|
| 跨机实际可达性 | 无受控第二台主机，主动探测需要额外授权；依据规则语义与 profile 组合判定风险，不再实测 |
| 公网可达性 | 上游路由器/NAT/端口转发不在本机控制与授权范围，未评估 |
| DB1 独占性 | 仅有用户确认与 DBSIZE=0；无其他应用使用证明；逻辑 DB 非安全边界 |
| Viper AutomaticEnv 对 Unmarshal 的 DB 行为 | 静态判断（AutomaticEnv 主要影响 Get；项目用显式 override 名单且无 DB），未运行验证 |
| ai.provider=mock 无 Key 启动 | 静态审查（CheckStartupKey / CheckAuthorizedTarget 对 mock 豁免），未启动验证 |
| 后端实际连接 DB1、healthz 200 | 本阶段禁止启动后端；留待 R1 运行验证 |
| 两条防火墙规则的来源 | 按规则名/描述推断为用户放行提示产生；未查安全事件日志，未验证 |
| 完整防火墙规则集逐条审计 | 仅针对 redis 程序、6379 端口、broad any-any 检查；206 条启用入站 Allow 未逐条审计 |
| DB15 两个未知键的归属 | 本阶段明确不读取键名/键值、不清库；归属仍未知 |

## 12. 附录：只读证据与命令

- Git：`git rev-parse --abbrev-ref HEAD`、`git rev-parse HEAD`、`git status --porcelain -uall`、`git status --porcelain`；SHA-256 对 porcelain 文本（LF 连接、UTF-8）计算。
- Redis（只读）：`redis-cli PING`、`redis-cli -n <db> DBSIZE`、`redis-cli INFO server`、`redis-cli CONFIG GET protected-mode / bind / port / databases`。
- 进程与网络：`Get-Process redis-server`、`Get-NetTCPConnection -LocalPort 6379`、`Get-NetConnectionProfile`。
- 防火墙（只读）：`Get-NetFirewallProfile`、`netsh advfirewall show allprofiles`、`Get-NetFirewallRule` + `Get-NetFirewallApplicationFilter` / `Get-NetFirewallPortFilter` / `Get-NetFirewallAddressFilter`。
- 仓库只读审查：`backend/configs/config.yaml`、`backend/internal/config/config.go`、`backend/cmd/api/main.go`、`backend/internal/bootstrap/redis.go`、`backend/internal/router/router.go`、`backend/internal/pkg/cache/cache.go`、`backend/internal/consts/consts.go`、`docs/health-privacy.md`、历史阶段报告。
- 报告生成时间：2026-11-27 08:45:36 +08:00（Asia/Shanghai）。

## 13. 阶段结束声明

本报告完成后阶段立即停止：

- 不启动后端、前端、Docker 或 Playwright。
- 不执行 Migration、Seed、测试账号或健康数据操作。
- 不进入 PHASE 13 运行验收；不解除 PHASE 8E BLOCKED。
- 下一步由用户审阅本报告并决定是否授权修复 Redis 网络边界及重新检查。

