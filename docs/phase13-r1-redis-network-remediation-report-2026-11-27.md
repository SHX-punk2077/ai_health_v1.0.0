# PHASE 13-R1-REDIS-NETWORK-REMEDIATION 执行报告（只读核查、整改方案与执行结果）

## 0. 报告元数据

| 项 | 值 |
|---|---|
| 阶段 | PHASE 13-R1-REDIS-NETWORK-REMEDIATION |
| Canonical Prompt | 会话消息 m00245（2026-11-27） |
| 执行授权 | 用户 m00255："批准执行只读核查与方案"；用户经 ask_user_question（id r1-redis-fw-remediation-approval）批准两条规则 Enabled=False；并经 ask_user_question（id r1-redis-fw-elevation-channel）选择由本 Agent 触发 UAC 提权执行 |
| 执行日期/时区 | 2026-11-27，Asia/Shanghai |
| 只读核查执行时间 | 约 09:06–09:14 |
| 整改执行时间 | 2026-11-27T09:16:33+08:00 启动 UAC 提权，09:16:39+08:00 完成；09:17–09:18 复验 |
| 分支 / HEAD | main / ef7859d655683f63aad939193440bad2ac6e6aa4 |
| 报告版本 | v0.3（只读核查、整改方案、已授权整改执行与复验） |
| 最终结论 | **CONDITIONAL PASS**（2026-11-27 经 UAC 提权成功将两条 redis-server 入站 Allow 规则置 Enabled=False 并完成复验：回环 Redis 正常、WSL 非回环 6379 已关闭、3306 对照可达、DB 基线不变、规则保留未删除；外部物理设备与 IPv6 外部路径无第二设备实测 → NOT VERIFIED） |

本报告不包含 Redis key 名/值、密码、JWT Secret、API Key、DSN 或完整私有网络拓扑。

---

## 1. 执行摘要

- 按用户 m00255 的只读授权，完成 Redis 实际暴露面、Windows 防火墙规则、网络接口、Docker/WSL 状态、Redis 客户端依赖的只读核查，并给出最小影响整改方案。
- 用户批准与执行结果：用户经 ask_user_question（id r1-redis-fw-remediation-approval）明确选择"批准：两条规则均禁用（推荐）"，并选择（id r1-redis-fw-elevation-channel）由本 Agent 触发 UAC 提权执行。本 Agent 通过 Start-Process powershell.exe -Verb RunAs 提权，对两条指定规则成功执行 Set-NetFirewallRule -Enabled False（子进程 exit 0，2026-11-27T09:16:33–09:16:39 +08:00），规则定义保留；ActiveStore 与 PersistentStore 均为 Enabled=False（详见 §12）。
- 未执行其他修改：未调用其他防火墙写命令；没有修改 Redis 配置、监听地址、AUTH、bind、端口或进程；没有重启 Redis；没有创建/启动/停止容器；没有修改项目代码、配置文件、依赖或 Git。
- 关键发现 1：Redis 8.4.0 当前监听 0.0.0.0:6379 与 [::]:6379，无 AUTH；`protected-mode yes`、`bind "* -::*"`、`requirepass` 为空。
- 关键发现 2：唯一入站放行路径是两条 Windows 防火墙程序级 Allow 规则（DisplayName=`redis-server`，Profile=Public，Program=`D:\develop\redis8.4\redis-server.exe`，协议分别为 TCP/UDP，LocalPort/RemotePort/RemoteAddress 全为 Any）。不存在 LocalPort=6379 的端口级规则，也不存在 Program=* + LocalPort=Any 的宽放入站 Allow。
- 关键发现 3（整改前）：从 WSL 到宿主机 6379 的只读 TCP 连接当时成功；但 Redis 对非回环来源返回 `-DENIED Redis is running in protected mode...`。即整改前 TCP 可达、命令级访问被 protected-mode 拒绝。整改后 WSL→6379 已实测 timeout（见 §13）。
- 关键发现 4：未发现 Docker/WSL/Windows 进程的实际 Redis 客户端依赖。WSL 仅有基础系统服务，无 redis-cli/redis-server 工具；Docker 仅有 1 个已退出容器、无运行中容器；Windows 侧除 redis-server 自身外无 redis 相关进程；当前无到 6379 的 ESTABLISHED 连接。
- 关键发现 5：项目静态配置确实指向本机 Redis，但均为回环：`backend/configs/config.yaml:18` 为 `addr: "127.0.0.1:6379"`（默认 DB0）；集成测试固定 DB15 且先 FLUSHDB（本阶段严禁运行）；`deploy/docker-compose.yml` 使用容器内独立 Redis，与本机实例无关。
- 只读探测没有改变 DB0/DB1/DB15 数据：DBSIZE 前后均为 44 / 0 / 2；未读取任何 key 名或值，未执行写命令、DEL、FLUSHDB、FLUSHALL 或 SELECT 切换写库。仅 Redis INFO 连接计数器因本次只读探测增加。
- 首选方案 A：仅把两条 redis-server 入站 Allow 规则置为 Enabled=False（保留规则定义，不删除），不触碰 Redis 本身和其他网络配置。该方案对回环客户端无影响；非回环业务客户端本来就被 protected-mode 拒绝，因此不应存在可用的非回环依赖。精确对象、动作、回滚与复验清单见第 10–11 节；该方案已获批准、已执行并生效（见 §12–§13）。
- 当前结论为 CONDITIONAL PASS：授权、执行与主要复验均已完成，无安全边界缺陷；未完成的仅是外部物理设备与 IPv6 外部路径的直接实测（无第二设备），标记 NOT VERIFIED。

---

## 2. 授权与边界

### 2.1 已获授权

- 用户 m00255："批准执行只读核查与方案"。
- 仅覆盖：只读枚举、只读 Redis 命令、只读网络/进程/容器/WSL 状态检查、WSL 到宿主机端口的只读 TCP 连通性测试、写本报告。
- 用户经 ask_user_question（id `r1-redis-fw-remediation-approval`，2026-11-27）选择："批准：两条规则均禁用（推荐）"。批准范围仅限第 11.1 节两条规则的 `Enabled=False`；不含删除规则、修改其他防火墙规则、重启 Redis 或修改系统网络配置。

### 2.2 未获授权事项（本阶段均未执行）

- 除第 11.1 节两条规则 Enabled=False 之外的防火墙写操作（删除规则、修改 Profile/RemoteAddress/LocalPort、启用/禁用其他规则、修改 Profile 设置等）：未获授权，未执行。第 11.1 节动作已获批准并成功执行（见 §12）。
- 修改 Redis 全局配置、bind、port、protected-mode、AUTH/requirepass，或重启 Redis。
- FLUSHDB、FLUSHALL、删除或改名任何 Redis key、切换 DB 写入、读取 key 名或值。
- 创建、启动、停止或删除 Docker 容器/镜像/卷/网络；修改 Docker 配置。
- 修改 WSL 配置、网络接口、路由、DNS、Clash/Mihomo、系统代理、防火墙 Profile 或系统权限。
- 修改项目代码、配置、Migration、依赖、lockfile、Dockerfile、Compose、AGENTS.md、CODEX-AUTONOMOUS-DEVELOPMENT.md。
- Git 写操作（add/commit/reset/checkout/stash/clean 等）。
- 启动后端/前端/Docker/Playwright，执行 Migration/Seed/SQL，注册或登录用户，调用健康业务 API 或 DeepSeek。

PHASE 8E 继续处于 BLOCKED，本阶段不解除。

---

## 3. 执行方法（只读）

- Windows：Get-NetFirewallRule / Get-NetFirewallPortFilter / Get-NetFirewallAddressFilter / Get-NetFirewallApplicationFilter / Get-NetFirewallSecurityFilter / Get-NetFirewallProfile / Get-NetFirewallHyperVRule / Get-NetFirewallHyperVVMSetting / Get-NetConnectionProfile / Get-NetIPAddress / Get-NetAdapter / route/netstat / Get-CimInstance Win32_Process / Get-Process。
- Redis：`redis-cli PING`、`INFO stats`、`INFO keyspace`、`CLIENT LIST`、`CONFIG GET bind|protected-mode|port|databases|requirepass`、`DBSIZE`（DB0/DB1/DB15，使用 `-n` 指定，仅读命令）。
- WSL：`wsl.exe -d Ubuntu-24.04 -- bash -c ...`，使用硬编码地址做 `/dev/tcp` TCP 连接测试（只建立 TCP，不发送 Redis 写命令）；一次只读 PING 测试用于确认 protected-mode 行为。
- Docker：`docker version`、`docker ps -a`、`docker network ls`；只读，未创建/启动/停止任何容器。
- 整改执行（仅经用户明确批准与 UAC 提权）：Set-NetFirewallRule -Enabled False（两条规则）；未使用其他写命令。
- 未读取任何密码、JWT Secret、API Key、DSN；未读取 Redis key 名或值；未使用 root/管理员数据库账号执行 SQL。

---

## 4. 执行前 Git 基线

| 项 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| `git status --porcelain -uall` 行数 | 7080（54 tracked modified + 7026 untracked） |
| 折叠 porcelain 表示行数 | 198 |
| status SHA-256 | E5840B2D0E4031E76648407FC13D78E35884991436799848C937E165ADC278BE |

该基线与此前 precheck 报告完成后的状态一致。本报告写入前的所有操作均为只读。

---

## 5. Redis 运行态

| 项 | 观测值 |
|---|---|
| 进程 | PID 2100，`D:\Develop\Redis8.4\redis-server.exe` |
| 启动时间 | 2026-11-27 07:19:33 |
| 父进程 | explorer.exe（PID 2428），非 Windows 服务 |
| TCP 监听 | 0.0.0.0:6379 LISTENING（PID 2100）；[::]:6379 LISTENING（PID 2100） |
| UDP 6379 | 未监听 |
| 版本/模式 | Redis 8.4.0，standalone，CYGWIN_NT-10.0-26100 |
| config_file | 空（无配置文件；启动时使用内置默认/命令行参数） |
| run_id | a1472ae550c03ec9e2f5f8c196726c8ce5e7feec |
| bind | `* -::*`（所有 IPv4 接口 + 所有 IPv6 接口） |
| protected-mode | yes |
| port / databases | 6379 / 16 |
| requirepass | 未设置（空） |
| PING（127.0.0.1） | PONG（无 AUTH） |
| DB0 DBSIZE | 44 |
| DB1 DBSIZE | 0 |
| DB15 DBSIZE | 2 |
| INFO keyspace | db0: keys=44, expires=32, avg_ttl≈178,818,850；db15: keys=2, expires=0 |
| CLIENT LIST | 本次检查期间仅 127.0.0.1 的 redis-cli 客户端；检查后无 ESTABLISHED 连接（仅本机 TIME_WAIT） |
| INFO stats（只读探测前后） | total_connections_received 60→76、total_commands_processed 84→104、rejected_connections 0→3；均为只读检查/被 protected-mode 拒绝的非回环探测造成，无数据写入 |

说明：`Get-NetTCPConnection` 在该端口返回空，改用 `netstat -ano` 交叉确认监听（PID 2100 一致）。

---

## 6. Windows 防火墙证据

### 6.1 Profile 状态

| Profile | Enabled | DefaultInboundAction | DefaultOutboundAction | 日志 |
|---|---|---|---|---|
| Domain | True | NotConfigured | NotConfigured | LogAllowed=False, LogBlocked=False |
| Private | True | NotConfigured | NotConfigured | LogAllowed=False, LogBlocked=False |
| Public | True | NotConfigured | NotConfigured | LogAllowed=False, LogBlocked=False |

防火墙日志文件固定为 `%systemroot%\system32\LogFiles\Firewall\pfirewall.log`，但三个 Profile 的允许/阻止日志均关闭，无法用日志复核历史入站连接。

### 6.2 全部 redis-server 相关规则（执行前只读快照）

系统中与 redis-server 有关的规则只有 2 条，均为程序级入站 Allow：

| 属性 | TCP 规则 | UDP 规则 |
|---|---|---|
| Name（InstanceID） | `TCP Query User{4F552FDD-AE5B-4810-B4EA-30393E0AF754}D:\develop\redis8.4\redis-server.exe` | `UDP Query User{3E01BE4D-2A98-47C4-9AED-C6CC68A315AB}D:\develop\redis8.4\redis-server.exe` |
| DisplayName | redis-server | redis-server |
| Enabled | True | True |
| Direction / Action | Inbound / Allow | Inbound / Allow |
| Profile | Public | Public |
| Program | `D:\develop\redis8.4\redis-server.exe` | 同左 |
| Protocol | TCP | UDP |
| LocalPort / RemotePort | Any / Any | Any / Any |
| LocalAddress / RemoteAddress | Any / Any | Any / Any |
| InterfaceAlias / InterfaceType | Any / Any | Any / Any |
| Service | Any | Any |
| LocalUser / RemoteUser | Any / Any | Any / Any |
| Authentication / Encryption | NotRequired / NotRequired | NotRequired / NotRequired |
| EdgeTraversalPolicy | DeferToUser | DeferToUser |
| OverrideBlockRules | False | False |
| PolicyStoreSourceType | Local | Local |
| 存在存储 | Local + PersistentStore | Local + PersistentStore |

补充：规则内程序路径为 `D:\develop\redis8.4\redis-server.exe`（小写 develop），实际进程路径为 `D:\Develop\Redis8.4\redis-server.exe`。Windows 防火墙程序规则按程序路径匹配（大小写不敏感）。整改前经验证据：WSL 到宿主机 6379 的 TCP 连接当时成功，而系统中不存在其他可放行该路径的规则（见 6.3/6.4），说明这两条规则实际生效；整改后该连接已 timeout（见 §13），进一步证明规则状态变化生效。截至本版本，两条规则 Enabled=False（见 §12）。

### 6.3 端口级与宽放规则检查

- LocalPort 匹配 6379 的 Windows 防火墙规则数：0。
- Program=* 且 LocalPort=Any 的 enabled inbound Allow 规则数：0。
- 结论（整改前生效）：Redis 的唯一 Windows 防火墙入站放行路径就是 6.2 的两条程序级规则；不存在端口级或 Program=* 的宽放路径。该两条规则已于 2026-11-27 置 Enabled=False（见 §12）。

### 6.4 enabled inbound Block 规则与作用域（重要）

系统共有 3 条 enabled inbound Block 规则：

1. QQ TCP（Program=`D:\tencentqq\qq.exe`，Profile=Public，Remote/LocalPort=Any）。
2. QQ UDP（同上）。
3. `{BA7035A0-DA89-43F0-BFAB-3D14BF1178A1}`，DisplayName=`codex_sandbox_offline_block_inbound`，Description="Codex Sandbox Offline - Block Non-Loopback Inbound"，Inbound Block，Profile=Any，Program=Any，Protocol=Any，LocalPort/RemotePort=Any，RemoteAddress 覆盖除回环外的 IPv4/IPv6 范围，EdgeTraversalPolicy=Block。

关键点：第 3 条规则带安全过滤器 `LocalUser=O:LSD:(A;;CC;;;S-1-5-21-343758307-189992199-2121613001-1024)`。该 SID 对应当前机器本地用户 `LAPTOP-1NH84AIQ\CodexSandboxOffline`；当前登录用户为 `LAPTOP-1NH84AIQ\32951`（SID 后缀 -1008）。因此这条 block 规则**只作用于 CodexSandboxOffline 用户**，不能为以当前用户运行的 Redis 提供保护。另有 3 条 codex 出站 block 规则，同样只作用于该沙箱用户。

### 6.5 Hyper-V 防火墙规则

- `Get-NetFirewallHyperVVMSetting`：VM 设置 {40E0AC32-46A5-438A-A0B2-2B479E8F2E90} 的 Enabled/DefaultInboundAction/DefaultOutboundAction/LoopbackEnabled/AllowHostPolicyMerge 均为 NotConfigured。
- Hyper-V 防火墙规则总数 141 条；其中包含 `Port 3306`（{894E8F35-2C48-494F-B141-B77281EFDE8B}，Inbound Allow，Profiles=Any，LocalPorts=3306，RemoteAddresses=Any）与 `Port 33060`（{E9D9EE37-2A39-4EF0-9DB3-ED995C66E2FA}）。
- **没有 6379 相关的 Hyper-V 防火墙规则。**
- Hyper-V 防火墙中 enabled/inbound/allow 且 LocalPorts 与 RemoteAddresses 均为 Any 的宽放规则仅 2 条：CoreNet-IGMP-In、CoreNet-IPv6-In，均非通用 TCP 放行。
- 结论：Hyper-V 防火墙侧不存在 6379 的独立放行路径。

### 6.6 有效暴露路径结论

结合 6.2–6.5：Redis 的入站放行只能来自 6.2 两条 Windows 程序级规则；该规则 Profile=Public、RemoteAddress=Any、LocalPort=Any、InterfaceAlias/Type=Any，且当前活动 WLAN 网络为 Public 并具备 IPv6 RA 全局地址。因此逻辑上，规则覆盖的任何网络来源（同 WLAN、IPv4/IPv6）都可以到达 6379 的 TCP 层；实际是否能完成 Redis 命令由 protected-mode 决定。

---

## 7. 网络接口、代理、Docker、WSL 概况

| 项 | 观测值 |
|---|---|
| 活动网络 Profile | 仅 WLAN：NetworkCategory=Public，IPv4Connectivity=Internet，IPv6Connectivity=Internet |
| WLAN | Intel Wi-Fi 6 AX201，ifIndex 7，Up；IPv4 私有地址（略），IPv6 含 linklocal + 2 个 RA 全局地址（略） |
| VMware VMnet8 | ifIndex 18，Up；IPv4 私有地址（略） |
| 以太网 Realtek | ifIndex 21，Disconnected |
| vEthernet (WSL (Hyper-V firewall)) | ifIndex 45，Up；IPv4 私有地址（略）；`Get-NetConnectionProfile` 未返回连接 Profile |
| 默认路由 | IPv4 经 WLAN metric 0/ifMetric 30；IPv6 经 WLAN metric 256/ifMetric 30 |
| Clash | 进程 clash-verge(3148)、verge-mihomo(19624)；未发现 Clash/Mihomo/TUN 适配器；系统代理 ProxyEnable=1，代理地址为本机回环（具体值不记录）；WSL 提示 localhost 代理未镜像 |
| Docker | Client/Server 29.3.1；仅 1 个容器且状态 Exited(0)（golang:1.27.4-bookworm，约 2 小时前退出，NetworkMode=bridge，RestartPolicy=no，ExtraHosts 空）；无运行中容器；网络 bridge/canal-network/host/none；com.docker.service Stopped/Manual，vmcompute Running/Manual |
| WSL | Ubuntu-24.04 Running（默认）v2；docker-desktop Running v2；Ubuntu 内仅 systemd/journald/logind/getty/dbus/polkit/rsyslog/cron/timesyncd/udev/unattended-upgrades 等基础服务；无 redis-cli/redis-server；ss 无 TCP 连接；WSL 默认网关为宿主机私有地址（略），宿主 Get-NetIPAddress 未匹配 host.docker.internal 的解析地址（私有地址略） |

---

## 8. Redis 客户端依赖核查

### 8.1 运行态依赖

- Windows 进程：除 redis-server 本身（PID 2100）外，未发现命令含 redis/6379 的其他 Windows 进程（仅本次只读检查的 DSH 子进程短暂匹配）。
- 连接：检查时 CLIENT LIST 仅本机 redis-cli；netstat 无到 6379 的 ESTABLISHED 连接。即当前不存在活跃的 Redis 业务客户端。
- Docker：无运行中容器；唯一容器已退出且为 golang 镜像的 bash，不构成 Redis 客户端。
- WSL：无 redis-cli/redis-server 工具；运行中服务均为 Ubuntu 基础系统服务；ss 无 TCP 连接；无应用依赖证据。

### 8.2 代码/配置静态依赖

- `backend/configs/config.yaml:18`：`addr: "127.0.0.1:6379"`，默认 DB0（回环连接，不受入站防火墙规则影响）。
- `backend/internal/bootstrap/redis.go:12-18`：后端 Redis 客户端使用 `cfg.Redis.Addr` / `Password` / `DB` / `PoolSize`；`backend/internal/config/config.go:41-46` 定义 RedisConfig；`config.go:416-417` 仅支持 `AIH_REDIS_ADDR`、`AIH_REDIS_PASSWORD` 环境变量覆盖（无 `AIH_REDIS_DB`）。
- `backend/internal/router/router.go:29-35`：`/healthz` 调用 `store.Ping`，Redis 不可用时返回 503 degraded；因此本阶段测试环境的后端 healthz 依赖 Redis 回环可用。
- Redis 用途：JWT 白名单会话（`auth_service.go:249`）、权限缓存、限流（`middleware/rate_limit.go`）、公共字典缓存等；Redis 故障时后端有降级逻辑（bootstrap 警告、中间件降级），但这不影响本次整改判断。
- 集成测试：`backend/internal/service/auth_service_test.go:28-91` 使用 `AIH_TEST_REDIS_ADDR` 并固定 DB15，且在测试开始时 FLUSHDB；`backend/internal/router/authz_test.go:101-108` 同样使用 DB15 并清空。**本阶段绝对没有运行这些测试**；PHASE 13 若需运行，必须先完成 Redis 测试隔离，避免清空 DB15 现有 2 个未知键。
- 部署：`deploy/docker-compose.yml:29-39` 定义独立 `redis:7-alpine`（aihealth-redis，appendonly yes，卷 redis-data，healthcheck redis-cli ping）；`:69-75` 后端在 compose 内使用 `redis:6379` 容器网络地址，与本机 `127.0.0.1:6379` 实例无关。

### 8.3 WSL 到宿主机的实测（只读，整改前后）

- 整改前：使用 WSL 内 `/dev/tcp` 对宿主机默认网关地址做硬编码 IPv4 TCP 连接：3306 与 6379 均连接成功；对 host.docker.internal 解析地址的 3306/6379 均失败（该地址在宿主 Get-NetIPAddress 中不存在，判断为不可用/非宿主路径，仅记录，不作依赖依据）。
- 整改前：对 6379 发送只读 `PING` 后收到 `-DENIED Redis is running in protected mode because protected mode is enabled and no password is set for the default user...`；对应 Redis `rejected_connections` 计数增加。说明：非回环来源 TCP 可达，但 Redis 命令被拒绝。
- 对 8080 的对照 TCP 连接失败（该端口当前无监听），说明 WSL→宿主测试方法本身有效。
- 整改后复测（2026-11-27 09:17–09:18）：WSL→宿主 6379 连接 timeout（exit 124），3306 exit 0 仍可达（对照），8080 timeout 124；证实防火墙入站路径已关闭且未误伤 3306。
- 结论（整改前）：WSL 对宿主机 6379 的 TCP 可达性依赖当时的入站放行；但没有任何 WSL 应用实际使用 Redis。protected-mode 已使非回环客户端无法执行命令，因此不能存在依赖非回环 Redis 访问的"可用业务客户端"。整改后该非回环路径已关闭（见下条）。

### 8.4 依赖结论

- 未发现可证明的 Docker/WSL/Windows 非回环 Redis 客户端依赖。
- 存在依赖的只可能是回环客户端（如未来以 127.0.0.1 连接的后端进程），防火墙入站规则不影响回环。
- DB0 的 44 个键按用户说明属于既有业务用途，本阶段未读取 key 名/值；若其生产者通过 127.0.0.1 访问，则不受整改影响；若曾经通过非回环地址访问，则已被 protected-mode 拒绝（不可能正常工作），整改不会新增破坏。
- 整改后非回环 6379 已关闭；未发现其他设备/机器/外部应用依赖本机 Redis 6379 TCP 可达性的证据。若用户预期存在此类跨设备依赖，需另行评估（当前无证据）。

---

## 9. 原始风险分析

| ID | 风险 | 证据 | 等级 | 状态 |
|---|---|---|---|---|
| R-1 | 不可信网络可达 6379 的 TCP 层 | 两条程序级 Allow：Profile=Public、RemoteAddress=Any、LocalPort=Any；WLAN 为 Public 且具备 IPv6 RA 地址；WSL 实测 TCP 可达（整改前） | 中（暴露面） | 已整改（两规则 Enabled=False；WSL→6379 timeout） |
| R-2 | 无 AUTH 的 Redis 命令暴露 | 无 requirepass；但 protected-mode=yes，WSL PING 实测返回 DENIED | 低–中（仅 protected-mode 单层防护） | 部分缓解（入站路径关闭；无 AUTH 长期风险仍存） |
| R-3 | UDP 入站被无必要放行 | UDP 规则 LocalPort=Any、Remote=Any、Profile=Public；Redis 不监听 UDP 6379 | 低 | 已整改（UDP 规则 Enabled=False） |
| R-4 | 规则 EdgeTraversalPolicy=DeferToUser | 两条规则均 DeferToUser；当前无证据显示已启用边缘遍历，但规则未显式禁止 | 低 | 未整改（规则保留 DeferToUser；无证据已启用） |
| R-5 | 规则创建来源不明确 | PolicyStoreSourceType=Local，Local+PersistentStore 均存在；未记录创建者/时间 | 信息缺失 | 未整改 |
| R-6 | 防火墙日志关闭，无法审计入站连接 | 三个 Profile 的 LogAllowed/LogBlocked=False | 低（可观测性） | 未整改 |
| R-7 | DB0 44 键归属未确认 | 用户称业务使用；本阶段未读取 key | 信息缺失 | 未整改（需用户确认） |
| R-8 | 集成测试可能清空 DB15 未知键 | `auth_service_test.go:28-91`、`authz_test.go:101-108` 固定 DB15 并 FLUSHDB | 高（若误运行测试） | 已识别，本阶段未运行 |

风险修订说明：precheck 报告基于"无 AUTH + wildcard 监听 + 程序级 Allow"推断未认证可访问。本阶段实测确认 protected-mode 作为第二道防线会拒绝非回环命令，因此 R-2 的可用性风险下调。整改后 R-1（TCP 暴露）与 R-3（UDP 放行）的入站路径已关闭（WSL 实测 6379 timeout、3306 对照可达）；R-2 仍保留"无 AUTH"的长期配置风险，R-4 的 DeferToUser 属性未修改。

---

## 10. 整改方案与选择依据（已批准并执行）

### 10.1 方案 A（首选，已执行）：禁用两条不必要的 redis-server 入站 Allow 规则

动作：将 6.2 表中的两条规则设置为 Enabled=False；保留规则定义，不删除。

执行命令（已于 2026-11-27 经 UAC 提权执行，见 §12）：

- Set-NetFirewallRule -Name 'TCP Query User{4F552FDD-AE5B-4810-B4EA-30393E0AF754}D:\develop\redis8.4\redis-server.exe' -Enabled False
- Set-NetFirewallRule -Name 'UDP Query User{3E01BE4D-2A98-47C4-9AED-C6CC68A315AB}D:\develop\redis8.4\redis-server.exe' -Enabled False

理由：

1. Redis 是本机回环服务，项目所有本地配置均使用 127.0.0.1:6379；入站放行不是本地回环访问所必需。
2. 不存在其他 6379 入站放行来源；禁用这两条规则即关闭 Windows 防火墙的 Redis 入站路径。
3. 不修改 Redis 配置、bind、端口、protected-mode、AUTH，不重启 Redis，不改动其他规则与网络配置；回滚简单。
4. 非回环 Redis 客户端已被 protected-mode 拒绝，故该改动不应破坏任何实际可用的业务客户端。
5. 相比方案 B/C，影响范围最小、可逆性最好；相比方案 D，不引入新资源。

影响说明（已由整改后复验确认）：

- 回环访问（127.0.0.1/::1）不受 Windows 防火墙入站规则影响，实测仍可用（PING=PONG）。
- WSL/Docker 经宿主机非回环地址访问 6379 的 TCP 路径已关闭（WSL 实测 timeout）；这些路径当前命令层已被 protected-mode 拒绝，不属于可用依赖。
- 不影响 MySQL 3306/33060（WSL 到 3306 仍连通），不影响 Clash/代理、Docker、WSL、项目代码或 Git。

### 10.2 备选方案与不采用理由

| 方案 | 内容 | 不采用/保留原因 |
|---|---|---|
| B | 将规则限制为可信 Profile/RemoteAddress/必要端口 | 当前活动 WLAN 为 Public；规则仅 Public 已是最小 Profile 但仍覆盖所有远端；若改 Profile/Remote 会引入对网络类别或动态地址的依赖，且仍保留 UDP 多余放行；不如直接禁用干净。 |
| C | 修改 Redis bind/监听为 127.0.0.1 | 需要修改 Redis 启动方式或配置并重启，超出本次防火墙整改边界；还可能影响 WSL/Docker 现有测试方法；需另行授权与评估。 |
| D | 新建独立回环 Redis 实例 | 引入额外进程/端口/配置/数据目录与清理负担；当前无业务需要；且现有 Redis 仍暴露。 |

---

## 11. 整改对象、批准记录与回滚

### 11.1 修改对象（仅两条，已执行）

| # | 规则 Name | 关键属性 | 已执行动作 | 回滚动作 |
|---|---|---|---|---|
| 1 | TCP Query User{4F552FDD-AE5B-4810-B4EA-30393E0AF754}D:\develop\redis8.4\redis-server.exe | Inbound, Allow, Profile=Public, Program=D:\develop\redis8.4\redis-server.exe, TCP, LocalPort/RemotePort/RemoteAddress=Any | Set-NetFirewallRule -Name '<上述名称>' -Enabled False（已执行，规则保留） | Set-NetFirewallRule -Name '<上述名称>' -Enabled True |
| 2 | UDP Query User{3E01BE4D-2A98-47C4-9AED-C6CC68A315AB}D:\develop\redis8.4\redis-server.exe | Inbound, Allow, Profile=Public, Program=D:\develop\redis8.4\redis-server.exe, UDP, LocalPort/RemotePort/RemoteAddress=Any | Set-NetFirewallRule -Name '<上述名称>' -Enabled False（已执行，规则保留） | Set-NetFirewallRule -Name '<上述名称>' -Enabled True |

执行后两条规则 Enabled=False；其他属性与执行前一致。

### 11.2 批准记录

用户已于 2026-11-27 明确批准：对上述 **两条规则** 执行 **Enabled=False**，并知悉：

- 不删除规则；仅禁用。
- 不修改 Redis 配置、不重启 Redis、不修改其他防火墙规则/Profile/网络配置。
- WSL/Docker 经非回环地址访问 6379 的 TCP 路径将关闭；当前无实际可用依赖。
- 若复验发现异常，按 11.5 回滚并停止。

用户随后经 ask_user_question（id r1-redis-fw-elevation-channel）选择"我触发 UAC 提权并自动执行（推荐）"，本 Agent 据此通过 UAC 提权执行。

### 11.3 执行后复验清单

1. 规则状态：两条规则 Enabled=False；其他规则数量/状态与执行前一致（610 条总数、inbound enabled allow 206→204 预期）。
2. Redis 进程仍在（PID 2100），监听不变，127.0.0.1:6379 PING=PONG。
3. 回环 CLI 可正常执行只读命令（INFO/DBSIZE）。
4. WSL 到宿主机 6379 的 TCP 连接预期失败（独立证据）；WSL 到 3306 应仍成功（对照）。
5. DB0/DB1/DB15 DBSIZE 与 keyspace 与执行前一致（44/0/2）；不读取 key。
6. 无 Docker/WSL/Windows 进程出现异常连接或错误日志；未启动任何服务。
7. 采集执行后 Git 状态并更新本报告。

实际结果见 §12.2。

### 11.4 不能直接验证的部分

- 无第二台设备，无法从物理 WLAN 外部直接验证"不可信网络无法访问"。以规则匹配语义（Profile=Public、RemoteAddress=Any、LocalPort=Any）叠加 WSL 非回环路径关闭作为替代证据；外部物理路径标记 NOT VERIFIED。
- 外部 IPv6 可达性同样无法直接验证；规则对 IPv6 的放行随 Enabled=False 一并关闭，但外部实测缺失。

### 11.5 停止/回滚条件

- 找不到规则、规则属性与 6.2 不一致、或执行时发现规则数量/内容异常：停止，不修改，报告。
- 执行后回环 PING 失败或 Redis 进程退出：立即回滚两条规则并报告。
- 执行后 WSL→宿主 6379 仍可 TCP 连接：说明存在其他放行机制；立即回滚，停止并重新分析。
- 任何业务进程报 Redis 连接错误：按 11.1 回滚，记录错误，停止。
- DB0/DB1/DB15 数据或 keyspace 发生变化：立即停止，报告证据，等待用户指示。

---

## 12. 实际修改

### 12.1 执行过程

用户批准后（2026-11-27），按第 11.1 节执行最小整改：

| 项 | 结果 |
|---|---|
| 前置复核 | 两条规则存在且属性与 §6.2 一致（Enabled=True、Inbound、Allow、Profile=Public、Program=D:\develop\redis8.4\redis-server.exe、TCP/UDP、LocalPort/RemotePort/RemoteAddress=Any）→ PASS |
| 普通进程尝试 | 非提权 pwsh 执行 Set-NetFirewallRule 返回 [拒绝访问]（exit code 1），规则未修改；未发生系统变更。账户 LAPTOP-1NH84AIQ\32951 实际在本地 Administrators 组内，但进程令牌未提权；Windows sudo 未启用；net session 返回 System error 5 |
| 提权通道 | 用户选择由本 Agent 触发 UAC 提权执行；使用 Start-Process powershell.exe -Verb RunAs -Wait -EncodedCommand 触发 UAC 确认 |
| 执行结果 | 提权子进程 exit code 0；started 2026-11-27T09:16:33+08:00，completed 2026-11-27T09:16:39+08:00；两条规则 Enabled 由 True → False |
| 结果回传 | 子进程将执行结果写入 %TEMP% 下一次性结果文件，由父进程读取后删除；本报告不包含 UAC 或凭据信息 |
| 规则状态 | ActiveStore 与 PersistentStore 均 Enabled=False；规则未删除；其他属性不变（Inbound Allow、Profile=Public、Program=D:\develop\redis8.4\redis-server.exe、TCP/UDP、LocalPort/RemotePort/RemoteAddress=Any） |
| 系统影响 | 仅两条规则 Enabled 变化；未改 Redis 配置、未重启 Redis、未改其他防火墙规则/Profile/网络配置、未改项目文件 |

### 12.2 执行后复验（2026-11-27 09:17–09:18）

| 检查项 | 结果 |
|---|---|
| 防火墙规则总数 | 活动 610 条；PersistentStore 610 条（与执行前一致） |
| inbound enabled allow | 206 → **204**（-2，恰为两条规则） |
| inbound enabled block | 3（不变） |
| LocalPort 含 6379 的端口级规则 | 0（不变） |
| 两条规则属性 | 除 Enabled=False 外与 §6.2 一致；保留未删除 |
| Redis 进程/监听 | PID 2100 存活；仍监听 0.0.0.0:6379 与 [::]:6379 |
| 回环访问 | 127.0.0.1:6379 PING=PONG；CONFIG GET protected-mode=yes、bind="* -::*"、requirepass 为空 |
| DB0/DB1/DB15 | DBSIZE=44/0/2，与执行前一致；未读取 key 名/值，无写命令 |
| keyspace | db0 keys=44 expires=32 avg_ttl=178401340；db15 keys=2 expires=0 |
| INFO stats | total_connections_received=88、total_commands_processed=120、rejected_connections=3、expired_keys=0（连接计数因只读探测增加，数据未变） |
| 临时资源 | %TEMP% 下 aihealth_p13_fw* 残留 0；未创建容器/卷/网络 |

### 12.3 结论

整改已按批准范围完成并生效。用户授权、执行通道、规则状态与回环/数据库复验均通过；唯一未直接验证的是外部物理设备与 IPv6 外部路径（无第二设备）。

---

## 13. IPv4/IPv6 复验状态

- 整改后 WSL（gateway 172.20.224.1）到宿主机只读 TCP 连接测试：
  - 6379：连接 timeout（exit 124）；整改前为 connect 成功但 PING 被 protected-mode 拒绝。→ Windows 防火墙入站路径已关闭。
  - 3306：exit 0 仍可连接（对照，证明整改未误伤 MySQL 入站规则）。
  - 8080：timeout 124（整改前后均无监听，符合预期）。
- IPv4：规则语义（Profile=Public、RemoteAddress=Any、LocalPort=Any）随 Enabled=False 一并关闭；WSL 非回环 IPv4 实测关闭，作为替代证据。
- IPv6：规则对 TCP/UDP 的 IPv6 放行随 Enabled=False 一并关闭；无第二设备从外部 IPv6 实测 → **NOT VERIFIED**。
- 外部物理网络（WLAN）可达性：无法从本机自测 → **NOT VERIFIED**。

---

## 14. DB0/DB1/DB15 基线与执行前后

| 指标 | 执行前 | 只读核查后 | 整改后 | 变化 |
|---|---|---|---|---|
| DB0 DBSIZE | 44 | 44 | 44 | 无 |
| DB1 DBSIZE | 0 | 0 | 0 | 无 |
| DB15 DBSIZE | 2 | 2 | 2 | 无 |
| DB0 keyspace | keys=44, expires=32 | 同左 | 同左（avg_ttl=178401340） | 无 |
| DB15 keyspace | keys=2, expires=0 | 同左 | 同左 | 无 |
| INFO stats（连接数） | total_connections_received=60 | 76 | 88 | +28（只读探测与 WSL 测试） |
| INFO stats（rejected_connections） | 0 | 3 | 3 | +3（非回环只读探测被 protected-mode 拒绝） |

说明：未读取任何 key 名或值；未执行 FLUSHDB/FLUSHALL/DEL/SET/写命令；未切换 DB 进行写入；DB 数据基线始终未变。

---

## 15. Git 状态（本报告写入后）

| 项 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4（未变） |
| git status --porcelain -uall 行数 | 7081（54 tracked modified + 7027 untracked） |
| 折叠 porcelain 表示行数 | 199 |
| status SHA-256 | B1798E296936F8A402F8429FA6EB45B7C435F5AA18C429486301F2745383AC53 |
| 本阶段新增文件 | 仅本报告 docs/phase13-r1-redis-network-remediation-report-2026-11-27.md；无其他改动 |

> v0.3 的修改只涉及本报告文件内容，不新增 Git 条目；整改执行前后 HEAD 与 tracked 文件均未变化，故上述统计与 v0.1 写入后一致。

---

## 16. 未验证事项与遗留风险

1. **外部物理网络可达性未验证**：无第二台设备，无法从 WLAN 外部实际测试 6379；当前结论基于规则语义与 WSL 非回环实测。
2. **IPv6 外部路径未直接验证**：规则已随 Enabled=False 关闭 IPv4/IPv6 放行，但无外部设备实测 IPv6 外部可达性 → NOT VERIFIED。
3. **Redis 无 AUTH 的长期风险**：用户已决定不设密码；protected-mode 是当前唯一命令级防线；建议未来阶段评估 AUTH 或严格 loopback bind（需另授权）。
4. **Windows 防火墙日志关闭**：无法审计历史/未来入站连接；未修改（属系统配置变更，未获授权）。
5. **DB0 44 键归属未知**：用户称业务使用；未读取 key；不能排除其他设备/应用曾尝试非回环访问（但会已受 protected-mode 拒绝）。
6. **规则来源不明**：两条规则的创建者/创建时间未知；仅确认其当前属性与存在性。
7. **WSL vEthernet 无连接 Profile**：Windows 防火墙如何把规则应用到 WSL 接口尚未完全形式化；WSL→host 6379 整改前可达（PING 被 protected-mode 拒绝）、整改后实测 timeout（exit 124），3306 对照仍可达，已证明规则生效。
8. **Hyper-V 防火墙 AllowHostPolicyMerge=NotConfigured**：未变更；其默认行为未展开验证，仅记录。
9. **PHASE 8E 仍 BLOCKED**；本轮未解除，也未使用被拒绝的 Docker/Go 通道。
10. **外部物理设备验证缺失（非阻塞）**：无第二台设备从 WLAN 外部实测；以规则语义叠加 WSL 非回环实测关闭作为替代证据，标记 NOT VERIFIED。

---

## 17. 最终结论与阶段门槛

### 17.1 结论

**CONDITIONAL PASS。** 只读核查、整改方案、用户授权与最小整改均已完成：两条不必要的 redis-server 入站 Allow 规则已置 Enabled=False（规则保留），回环 Redis 正常，WSL 非回环 6379 已实测关闭，3306 对照仍可达，DB0/DB1/DB15 基线未变。未发现业务库被修改、真实用户数据被访问或凭据泄露；无额外系统/配置/依赖变更。条件：外部物理设备与 IPv6 外部路径无第二设备实测，标记 NOT VERIFIED，不能写成已实测 PASS。

### 17.2 整改后的验收标准与实测对照

| # | 条件 | 达成标准 | 实测对照 |
|---:|---|---|---|
| 1 | 两条 redis-server 入站 Allow 已禁用 | Get-NetFirewallRule 显示 Enabled=False，规则定义保留 | PASS（Active/Persistent 均 False，规则保留） |
| 2 | 无其他 6379 入站放行路径 | 端口级=0、宽放=0、Hyper-V 6379 规则=0、WSL 非回环 TCP 测试失败 | PASS（端口级 0、宽放 0、Hyper-V 6379=0、WSL→6379 timeout） |
| 3 | 本机回环访问未受影响 | 127.0.0.1 PING=PONG；Redis 进程/监听不变 | PASS |
| 4 | DB0/DB1/DB15 基线不变 | DBSIZE 44/0/2，keyspace 不变，无 key 读写 | PASS |
| 5 | IPv4/IPv6 边界关闭 | 规则语义覆盖 + WSL IPv4 实测关闭；IPv6 外部测试受限于无第二设备 | CONDITIONAL（IPv4 实测关闭；IPv6 外部 NOT VERIFIED） |
| 6 | 无额外系统/配置/依赖变更 | 仅两条规则 Enabled 变化；Redis 配置/进程/项目文件不变 | PASS |
| 7 | 业务连接无异常 | 无活跃 Redis 业务客户端；回环客户端正常 | PASS（未发现业务客户端；回环 PING=PONG） |

### 17.3 下一步

1. 本阶段整改与复验已完成，无需再次修改防火墙；如未来需回滚，按 §11.1 将两条规则 Enabled=True（需另行授权）。
2. 可选：若有第二台设备，可在同一 WLAN 下只读验证 6379 不可达（IPv4/IPv6），补全 §13 的外部实测证据。
3. 本轮不自动进入 PHASE 13；PHASE 13 仍需用户另行授权。
4. 不注册测试用户、不登录、不写健康数据、不启动后端/前端/Playwright。
5. PHASE 8E 保持 BLOCKED。

---

## 18. 引用与证据文件

- Prompt：会话消息 m00245（本阶段 canonical prompt）；用户 m00255 只读授权。
- 前置报告：`docs/phase13-r1-redis-isolation-precheck-report-2026-11-27.md`（结论 BLOCKED；本报告修订其风险表述：protected-mode 已实测拦截非回环命令）。
- 项目证据：
  - `backend/configs/config.yaml:18`
  - `backend/internal/config/config.go:41-46`、`:405-418`
  - `backend/internal/bootstrap/redis.go:12-18`
  - `backend/internal/router/router.go:29-35`
  - `backend/internal/service/auth_service_test.go:28-91`
  - `backend/internal/router/authz_test.go:101-108`
  - `deploy/docker-compose.yml:29-39`、`:69-75`
- 报告未包含：Redis key 名/值、密码、JWT Secret、API Key、DSN、Token、真实健康数据或含凭据的日志。

---

## 19. 证据可复核命令（只读）

- 防火墙规则：`Get-NetFirewallRule -Name '<规则 Name>' | Format-List Name,DisplayName,Enabled,Direction,Action,Profile,EdgeTraversalPolicy,PolicyStoreSourceType`，并配合 `Get-NetFirewallPortFilter`/`Get-NetFirewallAddressFilter`/`Get-NetFirewallApplicationFilter`/`Get-NetFirewallSecurityFilter`。
- 端口级 6379 规则（普通 token 可用）：Get-NetFirewallRule | Get-NetFirewallPortFilter | Where-Object { ($_.LocalPort -join ',') -match '6379' }；Get-NetFirewallPortFilter -All 需管理员权限，普通 token 返回“拒绝访问”。
- Redis：`redis-cli PING`、`redis-cli INFO stats`、`redis-cli INFO keyspace`、`redis-cli CLIENT LIST`、`redis-cli CONFIG GET bind`、`redis-cli CONFIG GET protected-mode`、`redis-cli -n 0 DBSIZE`、`-n 1 DBSIZE`、`-n 15 DBSIZE`。
- WSL TCP：`wsl.exe -d Ubuntu-24.04 -- bash -c "timeout 2 bash -c 'echo > /dev/tcp/<宿主网关>/6379' ..."`（只连接，不发送写命令）；PING 测试使用 `/dev/tcp` 发送只读 PING 并读取首行响应。
- Git：`git status --porcelain -uall`；折叠统计与 SHA-256 使用与此前报告一致的 PowerShell 方法。

---

报告结束。
