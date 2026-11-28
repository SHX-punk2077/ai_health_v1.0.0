# PHASE 13-ISOLATION-PREP 执行报告

- 日期：2026-11-27（Asia/Shanghai）
- 阶段 Prompt：PHASE 13-ISOLATION-PREP（本会话用户消息 m00078）
- 执行者：DSH 主 Agent（lead）
- 结论：**PASS**（MySQL 隔离与最小权限、Redis 隔离方案与证据成立；附 2 项已披露偏差/风险，见 §9）
- 阶段边界：本报告只交付环境隔离准备证据；未执行 Migration/Seed、未启动后端/前端、未创建 Playwright 容器、未注册或登录用户、未写入任何健康数据、未执行 Git 写操作。PHASE 8E 仍为 BLOCKED。

---

## 1. 执行授权与范围

### 1.1 授权来源

1. 阶段 Prompt：本会话用户消息 m00078（PHASE 13-ISOLATION-PREP）。该 Prompt §3 默认要求“管理员操作由用户本机完成”，执行助手只做只读验证。
2. 用户补充指令（m00079，因含口令不原文引用）：MySQL 测试账号可使用用户指定的统一口令；Redis 不需要设置密码。
3. 执行前向用户确认后，用户明确选择（授权决定）：
   - **MySQL**：授权执行助手使用本机 root（口令由用户提供，仅会话内临时使用，不在本报告/仓库/日志中记录）创建专用测试库与两个测试账号，**仅授予测试库级最小权限**。该选择即 Prompt §3 所要求的“超出只读检查的环境操作”单独授权，覆盖“管理员操作必须由用户本机完成”的默认路径。
   - **Redis**：使用逻辑 **DB1**，且用户确认该 DB 没有其他应用使用。

### 1.2 本阶段实际执行的操作

| 类别 | 操作 | 授权依据 |
|---|---|---|
| MySQL DDL | CREATE DATABASE、CREATE USER、GRANT（仅测试库） | §1.1 第 3 条授权 |
| MySQL 只读验证 | `SELECT DATABASE()/CURRENT_USER()`、`SHOW GRANTS`、访问拒绝探测、残留表数检查 | 本阶段 Prompt §6 |
| Redis 只读验证 | PING、DBSIZE、INFO keyspace | 本阶段 Prompt §5.3/§6 |
| 报告 | 新增本报告文件 | 本阶段 Prompt §8 |
| Git | 只读状态检查 | 本阶段 Prompt §8 |

### 1.3 未执行（范围外/禁止项）

- 未执行 Migration、未执行 Seed。
- 未创建测试用户、未登录、未创建/修改/删除健康档案或健康记录、未调用任何健康业务 API。
- 未启动后端（8080）、未启动前端（5173）、未创建 Playwright 容器。
- 未构建 Go 后端、未下载或安装任何依赖、未调用 DeepSeek 或任何外部 API。
- 未修改业务代码、Migration、Dockerfile/Compose、项目配置、AGENTS.md、CODEX-AUTONOMOUS-DEVELOPMENT.md。
- 未执行任何 Git 写操作（add/commit/reset/checkout/stash/clean 等）。
- 未删除数据库、账号或 Redis 数据；未清理 DB15/DB0 任何键。
- PHASE 8E 保持 BLOCKED。

### 1.4 密码与凭据处理

- 报告、Git、命令输出、日志中**不包含**密码、完整 DSN、JWT Secret。
- root 与两个测试账号的连接均通过 `%TEMP%` 下临时 MySQL `[client]` option 文件或临时 SQL 文件完成（该目录在仓库外），**未使用命令行 `-p` 明文参数**；全部临时文件/目录在操作结束后删除（`tmp_cleaned=True`）。
- 测试账号口令按用户指定为统一测试口令，**不在本报告记录**；其强度风险见 §9 R-2。

---

## 2. 执行基线（只读快照）

| 项目 | 观测值 | 来源/时间 |
|---|---|---|
| 工作目录 | `D:\GoLand_workspace\Projects\ai_health` | 本次会话 |
| Git 分支/HEAD | `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4` | 本阶段开始前 |
| Git status（`--porcelain -uall`） | 7077 行 = 54 tracked modified + 7023 untracked | 本阶段开始前 |
| Git status（折叠 porcelain） | 195 行 | 本阶段开始前 |
| Git status SHA-256 | `175A217387B7CF9079AD190356DE544DFFF01763B8815252E839E9F7348415A8` | 本阶段开始前 |
| MySQL | 8.0.45；服务 MySQL80 Running/Automatic；3306 LISTEN（PID 6880） | 本阶段只读复核 |
| Redis | 8.4.0；PID 2100（`D:\Develop\Redis8.4\redis-server`）；6379；无 AUTH | 本阶段只读复核 |
| Redis keyspace | db0: keys=44, expires=32；db15: keys=2, expires=0；db1：空（未出现在 keyspace） | 本阶段只读复核 |
| 后端 8080 | 无监听 | 本阶段只读复核 |
| 前端 5173 | 无监听 | 本阶段只读复核 |
| Docker | Engine 29.3.1；既有容器 1 个；卷 24 个；固定 Playwright 镜像存在 | 复用 R1 报告 §5 证据（本阶段未操作 Docker） |
| migrate CLI | 不存在（`Get-Command migrate` 为空） | 复用 R1 报告证据 |

> 证据复用说明：Docker/Playwright 镜像与 migrate CLI 证据沿用 `docs/phase13-env-prep-r1-report-2026-11-27.md`（2026-11-27），本阶段未触及 Docker 与 CI 工具链，来源/基线/环境未发生影响结论的变化；MySQL、Redis、端口、Git 均已在本阶段重新实际观测。

---

## 3. MySQL 专用测试数据库

### 3.1 创建结果

- 数据库名：`ai_health_p13_20261127_test`
- 创建方式：用户授权下由执行助手以本机 root 执行 `CREATE DATABASE`（执行前已用只读查询确认不存在）。
- 字符集/排序规则（`information_schema.SCHEMATA` 实查）：

| SCHEMA_NAME | DEFAULT_CHARACTER_SET_NAME | DEFAULT_COLLATION_NAME |
|---|---|---|
| ai_health_p13_20261127_test | utf8mb4 | utf8mb4_0900_ai_ci |

### 3.2 身份确认

- root 连接身份：`root@localhost`（MySQL 8.0.45，端口 3306，`skip_name_resolve=0`，服务器默认 `utf8mb4 / utf8mb4_0900_ai_ci`）。
- 目标库创建后存在性复核：PASS。
- 目标库内表数量：0（本阶段不初始化 Schema；见 §6）。

### 3.3 业务库边界

- 本阶段未连接/未查询业务库内容；对 `ai_health`、`ai_health_dev`、`ai_health_test` 仅以测试账号做“访问是否被拒绝”探测（见 §4.3）。
- 未执行任何业务库 SQL、未复制业务数据、未读取业务数据。

---

## 4. MySQL 账号与最小权限验证

### 4.1 账号创建

按 Prompt §4.2 指定 host 创建：

| 用户名 | Host | 用途 | 状态 |
|---|---|---|---|
| aihealth_p13_migrate | 127.0.0.1 | Migration/建表（R1 使用） | 已创建并验证 |
| aihealth_p13_app | 127.0.0.1 | 后端应用连接（R1 使用） | 已创建并验证 |
| aihealth_p13_migrate | localhost | 预备 fallback 条目（**未使用**，见 §9 D-1） | 已创建，未匹配使用 |
| aihealth_p13_app | localhost | 预备 fallback 条目（**未使用**，见 §9 D-1） | 已创建，未匹配使用 |

> 说明：创建前预期 `skip_name_resolve=0` 可能导致 127.0.0.1 被反解为 localhost，因此预置了 `localhost` host 条目作为 fallback。实测以 TCP 127.0.0.1 登录时匹配的是 `@'127.0.0.1'` 条目（`CURRENT_USER()` 证据见 §4.2），`localhost` 条目未被使用。按“不删除账号”约束保留，处置建议见 §9 D-1。

### 4.2 登录与身份证据（实查）

| 测试账号 | `SELECT DATABASE()` | `SELECT CURRENT_USER()` | MySQL 版本 |
|---|---|---|---|
| aihealth_p13_app | ai_health_p13_20261127_test | aihealth_p13_app@127.0.0.1 | 8.0.45 |
| aihealth_p13_migrate | ai_health_p13_20261127_test | aihealth_p13_migrate@127.0.0.1 | 8.0.45 |

### 4.3 权限证据（脱敏 `SHOW GRANTS`，不含密码）

应用账号 `aihealth_p13_app`（127.0.0.1）：

```text
GRANT USAGE ON *.* TO `aihealth_p13_app`@`127.0.0.1`
GRANT SELECT, INSERT, UPDATE, DELETE ON `ai_health_p13_20261127_test`.* TO `aihealth_p13_app`@`127.0.0.1`
```

迁移账号 `aihealth_p13_migrate`（127.0.0.1）：

```text
GRANT USAGE ON *.* TO `aihealth_p13_migrate`@`127.0.0.1`
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, REFERENCES, INDEX, ALTER ON `ai_health_p13_20261127_test`.* TO `aihealth_p13_migrate`@`127.0.0.1`
```

> `GRANT USAGE ON *.*` 只是“可登录”占位，不授予任何实际全局权限；`localhost` 预备条目 grants 结构相同（仅作用域为测试库）。

### 4.4 最小权限复核

| 检查项 | 应用账号 | 迁移账号 |
|---|---|---|
| 全局权限（mysql.user 的 Super/Grant/Process/Reload/Shutdown/File 标志） | 全部 N | 全部 N |
| `WITH GRANT OPTION` | 无 | 无 |
| 库级权限行（mysql.db） | 仅测试库 1 行；SELECT/INSERT/UPDATE/DELETE=Y，CREATE/ALTER/INDEX/REFERENCES/DROP=N | 仅测试库 1 行；SELECT/INSERT/UPDATE/DELETE/CREATE/ALTER/INDEX/REFERENCES=Y，DROP=N |
| 涉及的数据库范围 | 仅 `ai_health_p13_20261127_test` | 仅 `ai_health_p13_20261127_test` |
| 预期权限 | SELECT/INSERT/UPDATE/DELETE | SELECT/INSERT/UPDATE/DELETE/CREATE/ALTER/INDEX/REFERENCES |

### 4.5 业务库访问拒绝证据（两个账号分别实测）

| 测试账号 | 目标业务库 | 结果 | 错误（脱敏） |
|---|---|---|---|
| aihealth_p13_app | ai_health | 拒绝 | `ERROR 1044 (42000): Access denied for user 'aihealth_p13_app'@'127.0.0.1' to database 'ai_health'` |
| aihealth_p13_app | ai_health_dev | 拒绝 | `ERROR 1044 (42000): Access denied ... to database 'ai_health_dev'` |
| aihealth_p13_app | ai_health_test | 拒绝 | `ERROR 1044 (42000): Access denied ... to database 'ai_health_test'` |
| aihealth_p13_migrate | ai_health | 拒绝 | `ERROR 1044 (42000): Access denied for user 'aihealth_p13_migrate'@'127.0.0.1' to database 'ai_health'` |
| aihealth_p13_migrate | ai_health_dev | 拒绝 | `ERROR 1044 (42000): Access denied ... to database 'ai_health_dev'` |
| aihealth_p13_migrate | ai_health_test | 拒绝 | `ERROR 1044 (42000): Access denied ... to database 'ai_health_test'` |

附加探测：两账号访问 `mysql.user` 均被拒绝（`ERROR 1142 (42000): SELECT command denied ... for table 'user'`），证明无全局管理/系统表读取权限。

### 4.6 应用账号禁止建表证据

- 以 `aihealth_p13_app` 在测试库执行 `CREATE TABLE p13_iso_probe_app_forbidden (id INT PRIMARY KEY) ENGINE=InnoDB;`
  - 结果：`ERROR 1142 (42000): CREATE command denied to user 'aihealth_p13_app'@'localhost' for table 'p13_iso_probe_app_forbidden'`（exit code 1）
  - 未创建任何表。
- 事后以 root 复核测试库表数：**0**（无残留探测对象）。

> 迁移账号本阶段只验证授权范围（`SHOW GRANTS`/mysql.db），未执行任何 DDL/Migration（Prompt §4.4：迁移账号不执行 Migration）。

---

## 5. Redis 隔离方案与证据

### 5.1 方案

- 复用现有本机 Redis 实例（`127.0.0.1:6379`，Redis 8.4.0），使用**逻辑 DB1** 作为测试专用 DB。
- 无 AUTH（用户明确“redis 不需要设置密码”；实测 `PING` 返回 `PONG`，未发送 AUTH）。
- 不使用 DB0（业务库），不使用 DB15（归属未知的既有 2 个键）。

### 5.2 证据

| 检查项 | 结果 |
|---|---|
| 用户明确指定 DB 编号 | DB1（用户授权记录，见 §1.1） |
| 用户确认无其他应用使用 | 是（同上） |
| `redis-cli -n 1 DBSIZE` | `0` |
| `redis-cli PING` | `PONG`（无密码要求） |
| `INFO keyspace`（仅键计数） | db0: keys=44, expires=32；db15: keys=2, expires=0；DB1 为空 |
| 是否读取键名/键值 | 否（仅键计数） |
| 是否执行 FLUSHDB/FLUSHALL | 否 |
| 是否删除/清理任何键 | 否 |
| DB15 状态 | 保持原状（2 个键，未触碰） |
| DB0 状态 | 保持原状（44 个键，未触碰） |
| 服务器状态 | `loading:0`，`aof_enabled:0`，`tcp_port:6379`，`redis_version:8.4.0` |

### 5.3 项目配置现状与 R1 注意事项

- 仓库默认配置：`backend/configs/config.yaml:17-21` 的 redis 段为 `addr: "127.0.0.1:6379"`、`password: ""`、`db: 0`、`pool_size: 20`。
- 配置结构：`backend/internal/config/config.go:41-46` `RedisConfig{Addr, Password, DB, PoolSize}`；`backend/internal/bootstrap/redis.go:13-18` 直接使用 `cfg.Redis.DB` 建连。
- 环境变量覆盖仅 `AIH_REDIS_ADDR`、`AIH_REDIS_PASSWORD`（`backend/internal/config/config.go:416-417`），**没有 AIH_REDIS_DB 之类 DB 覆盖**。
- 配置文件路径可通过 `backend/cmd/api/main.go:28` 的 `-config` 参数或 `AIH_CONFIG` 环境变量指定。
- 因此 R1 启动后端时，**必须使用仓库外临时配置文件把 `redis.db` 覆盖为 1**（不得修改仓库内 `configs/config.yaml`，也不得依赖不存在的 DB 环境变量）。

### 5.4 隔离局限（风险 R-1）

- `DBSIZE=0` 只能证明 DB1 当前为空，不能单独证明独占；独占依据为用户明确指定和确认（Prompt §5.2 允许的证据形式）。
- 本机 Redis 无 AUTH，同机任意进程理论上可访问任意逻辑 DB；隔离依赖“仅测试后端使用 DB1”的约定与 R1 执行时的配置控制，不存在强技术隔离边界。进入 R1 后应确保不启动其他会写 DB1 的进程。

---

## 6. 未执行事项与本阶段范围外内容

- Migration（6 个 up 文件）未执行；测试库表数 0；无 `schema_migrations`。
- Seed 未执行；无测试用户、无健康档案/健康记录。
- 后端未启动、未验证 `/healthz`；前端未启动、未验证 5173 与 `/api` 代理；未创建 Playwright 容器验证宿主机连通性。
- JWT Secret 未配置/未验证（R1 范围）。
- 以上均**不得**视为已验证或 PASS。

---

## 7. Git 前后状态

### 7.1 执行前（写本报告前）

- 分支/HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`
- `git status --porcelain -uall`：7077 行（54 tracked modified + 7023 untracked）
- 折叠 `git status --porcelain`：195 行
- 完整 status SHA-256：`175A217387B7CF9079AD190356DE544DFFF01763B8815252E839E9F7348415A8`
- 本报告文件写前不存在。

### 7.2 执行后（写本报告后）

- 分支/HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变化）
- `git status --porcelain -uall`：7078 行（54 tracked modified + 7024 untracked；较执行前 +1，即新增本报告）
- 折叠 `git status --porcelain`：196 行（+1）
- 完整 status SHA-256：`B9D4F4D1E6714EE56320E6CFF52EC17AF81DB57DAB58278AA592BBC8136E392E`
- 新增条目：`?? docs/phase13-isolation-prep-report-2026-11-27.md`（未跟踪）
- tracked modified 数量未变（54），无其他修改或新增条目；HEAD 未变。

### 7.3 差异说明

- 本阶段唯一新增文件为本报告 `docs/phase13-isolation-prep-report-2026-11-27.md`。
- 除 MySQL 数据库/账号（§3、§4）与 Redis 只读检查（§5）外，未对项目工作区、Docker、系统配置做任何修改。

---

## 8. 尚未解决事项与进入 R1 的前置清单

| # | 事项 | 状态 | 说明 |
|---|---|---|---|
| P1 | 当前源码后端运行通道 | **BLOCKED（R1 前置）** | 8080 无监听；旧二进制 `backend/.tmp/api.exe` 等禁止使用；PHASE 8E 仍 BLOCKED。需用户启动当前源码或单独授权构建（不得走被拒绝的 Docker/Go 通道）。 |
| P2 | 后端仓库外配置 | 待 R1 | DSN 指向 `ai_health_p13_20261127_test`、账号 `aihealth_p13_app`；JWT 独立 Secret ≥32 字节；AI Provider=mock；Redis DB=1；不得设置 `AIH_TEST_MYSQL_DSN`。 |
| P3 | Schema 初始化方式 | 待 R1 | migrate CLI 不存在；可执行 `backend/cmd/migrate` 属 Go 构建（需单独授权，且 PHASE 8E 限制）；手工 M2 需用户单独明确批准。本阶段未执行。 |
| P4 | 前端 5173 与 `/api` 代理 | 待 R1 | 依赖 P1 的 healthz 通过后执行。 |
| P5 | Playwright 容器连通性 | 待 R1 | 固定镜像与运行参数已由 R1/TOOLING 证据确认；容器创建需按原授权并受 PHASE 8E 约束。 |
| P6 | R1 执行授权 | **未授予** | R1 Prompt 明示“本身不构成执行授权”；必须由用户另行明确批准。 |

附加说明：

- 两个测试账号**尚未**注册任何应用用户；用户登录与健康业务验收留待 PHASE 13。
- 测试账号使用用户指定的统一弱口令（风险 R-2）。进入 R1 前需用户确认该风险可接受，或另行授权更换为强密码后再启动后端。

---

## 9. 结论、偏差与风险披露

### 9.1 阶段判定

**PASS**：MySQL 专用测试库身份、两个测试账号最小权限、业务库访问拒绝、应用账号禁止建表、Redis 隔离方案与证据均成立；未发现业务库被修改、真实数据被访问、凭据泄露或未授权的项目文件变更。

### 9.2 披露项

- **D-1（偏差，需用户确认处置）**：为规避 `skip_name_resolve` 反解风险，额外创建了 `aihealth_p13_migrate@localhost`、`aihealth_p13_app@localhost` 两个预备 host 条目；实测登录匹配的是 `@127.0.0.1` 条目，`localhost` 条目未被使用。其权限与对应账号完全相同的库级最小权限。按“不删除账号”约束未删除。建议用户确认：保留（无安全边界缺陷）或另行授权删除后复核。
- **R-1（风险，非阻断）**：Redis DB1 的独占性依据为用户明确指定+确认及 `DBSIZE=0`，且本机 Redis 无 AUTH，不存在强技术隔离边界；R1 须严格控制只让测试后端使用 DB1。
- **R-2（风险，非阻断）**：测试账号口令为用户指定的统一弱口令（不在报告中记录）；作用域仅测试库、权限最小、仅本机回环。建议 R1 期间不要将该口令用于任何其他环境或账号。

### 9.3 是否具备进入 PHASE 13-ENV-PREP-R1 的条件

- **隔离前提：已具备**。PHASE 13-ENV-PREP-R1 报告 §17 中“本机创建测试库+两个账号并提供安全连接方式”与“确定 Redis 隔离”两项阻塞已关闭（MySQL 服务器 root 连接方式由本次授权提供，测试账号连接方式为 127.0.0.1 + 用户指定口令；R1 可继续以只读验证方式复核）。
- **R1 本身：尚不可开始**。仍需：① 用户对 R1 的明确执行授权；② 当前源码后端运行通道（P1）；③ 仓库外配置与 JWT（P2）；④ Migration 执行方式审批（P3）；⑤ 前端与 Playwright 验证（P4/P5）。

---

## 10. 阶段边界声明

- 本阶段不自动执行 R1、不自动执行 Migration/Seed、不启动后端/前端、不创建容器、不注册测试用户、不写入健康数据、不删除数据库或账号。
- PHASE 8E 保持 BLOCKED，未解除。
- R1 及后续 PHASE 13 必须由用户审阅本报告并另行明确授权。
