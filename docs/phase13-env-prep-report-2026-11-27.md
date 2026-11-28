# PHASE 13-ENV-PREP — 环境准备与隔离验证报告

- 阶段：PHASE 13-ENV-PREP（环境准备与隔离验证，不是 PHASE 13 健康业务验收）
- 日期：2026-11-27（Asia/Shanghai）
- 执行目录：D:\GoLand_workspace\Projects\ai_health
- Canonical Prompt：用户消息 m01256（PHASE 13-ENV-PREP）；该 Prompt 明确写明“本身不是执行授权”
- 执行授权：用户消息 m01260，原文为“批准 PHASE 13-ENV-PREP 执行。D1–D12 全部按推荐值。”
- 报告路径：docs/phase13-env-prep-report-2026-11-27.md
- 最终结论：**BLOCKED**

> 本报告只记录环境准备与隔离验证。没有执行健康档案/健康记录业务写入，没有执行浏览器健康页面验收，没有调用真实 DeepSeek，没有开始 PHASE 13，也没有开始 PHASE 14。本报告不构成任何后续阶段授权。

---

## 1. 结论摘要

**最终结论：BLOCKED。**

阻断原因不是项目代码编译失败，而是环境准备的必要前提尚未成立：

1. **专用测试数据库不存在。** 目标数据目录 `C:\ProgramData\MySQL\MySQL Server 8.0\Data\ai_health_p13_20261127_test` 不存在，未发现名称包含 p13/phase13 的数据库目录。D3 要求的“用户在本机创建测试库和账号”尚未完成。
2. **没有可用的测试库账号和权限证据。** 未创建 `aihealth_p13_migrate`、`aihealth_p13_app`，未执行 `SHOW GRANTS`/`SHOW DATABASES`，无法证明测试库与 `ai_health`、`ai_health_dev`、`ai_health_test` 隔离。
3. **Redis DB15 不是空库。** DB15 `DBSIZE=2`，且没有过期键；无法证明这些键属于本阶段或可安全处置。D6 的“使用 DB15 且安全隔离”前提未满足，不能启动使用该 Redis DB 的后端。
4. **没有当前源码构建的后端在运行。** 8080 无监听，`/healthz` 不可用；只有 2026-11-22 的旧 `backend/.tmp` 二进制，按本阶段规则不得使用。
5. **前端未运行。** 5173 无监听，无法验证 `/login`、Vite 代理和容器到宿主机 HTTP。
6. **两个专用测试账号尚未创建/确认。** 用户此前说明“两个账号”，但没有测试库上下文、userId 记录或可弃置登录会话；不能用现有业务/开发账号替代。
7. **Playwright 容器到宿主机连接未验证。** 固定镜像已存在，但由于 5173/8080 均未提供服务，本阶段没有创建临时容器，gate 12 为 NOT VERIFIED。

因此本阶段没有进入任何数据写入步骤。已完成的只是只读基线、数据库存在性、Redis 只读检查、Migration 静态检查、服务/端口和 Docker 只读盘点，以及报告写入。

**风险等级结论：** 本阶段未发现新的 P0/P1 安全问题，也未创建新的数据或权限边界。此前 PHASE 9/PHASE 11 记录的项目级 P1 仍未被本阶段关闭，不能把本报告当作项目整体安全验收。

---

## 2. 授权、范围与边界

### 2.1 授权链

| 项 | 内容 | 状态 |
|---|---|---|
| 设计依据 | docs/phase13-environment-isolation-plan-report-2026-11-27.md，结论 CONDITIONAL DESIGN READY | 已存在 |
| 阶段 Prompt | 用户消息 m01256；明确“不等于自动授权执行” | 已收到 |
| 执行授权 | 用户消息 m01260，批准执行并确认 D1–D12 推荐值 | 已收到 |
| 本报告 | docs/phase13-env-prep-report-2026-11-27.md | 本阶段新增 |
| 后续 PHASE 13 | 需要单独授权 | 未授权 |

### 2.2 本阶段允许的操作（摘要）

- 在用户完成 D3 后，创建/验证专用测试库和两个最小权限账号。
- 执行六个现有 up Migration，验证 schema。
- 验证 Redis、JWT、后端测试库隔离。
- 用当前源码运行后端；启动前端 5173 并验证 API 代理。
- 使用固定镜像 `mcr.microsoft.com/playwright:v1.56.1-noble` 创建一个临时、非特权 Playwright 容器，验证容器到宿主机 5173/8080 的 HTTP 连通性。
- 写本报告。

### 2.3 本阶段禁止的操作（摘要）

- 访问、修改或删除 `ai_health`、`ai_health_dev`、`ai_health_test` 及任何既有业务库。
- 复制业务数据到测试库；使用 root 或业务账号运行后端；授予全局权限。
- `FLUSHDB`/`FLUSHALL`，删除无法确认归属的 Redis 键，或回退到 DB0。
- 任何健康业务数据写入、健康 API 调用、浏览器健康页面验收。
- 通过 SQL 删除健康数据；用整库 DROP 代替业务 API 清理（DROP 本身也需 D10 单独授权）。
- 修改代码、测试、Migration、依赖、配置、Dockerfile、Compose、nginx 或 Git。
- 使用旧 `backend/.tmp` 二进制；使用 WSL/Windows Go/Docker 绕过 PHASE 8E 阻塞。
- 启动/停止 MySQL、Redis 或其它既有服务（除非在 D8 明确范围内）。
- 读取或输出 `.env`、API Key、密码、证书。

### 2.4 D1–D12 决策

用户在 m01260 明确“全部按推荐值”。推荐值及本阶段执行状态如下：

| # | 决策 | 推荐值 | 本阶段状态 |
|---:|---|---|---|
| D1 | 方案 A 还是 B | A（复用本机 MySQL80，条件是通过隔离验证） | 未进入验证，因 D3 未完成 |
| D2 | 测试库名称 | `ai_health_p13_20261127_test` | 库不存在 |
| D3 | 谁创建库/账号/授权 | 用户在本机 MySQL 执行 | **未完成** |
| D4 | 是否新建两个测试账号 | 是，不复用现有账号 | 未创建 |
| D5 | 测试凭据交接 | 运行期生成、仅 stdin/内存，或用户人工登录；不进聊天/仓库/日志 | 未生成、未读取 |
| D6 | Redis 是否使用 DB15 | 是，仓库外临时配置 | **未满足**：DB15 非空 |
| D7 | 后端运行通道 | 用户启动，或单独授权当前源码构建 | 未完成；旧二进制禁止使用 |
| D8 | 是否授权启动/停止前后端 | 单独授权，按设计报告第 8.7 节顺序 | 未实际启动；本阶段无服务可停 |
| D9 | 是否授权一次性 Playwright 容器 | 是，复用 R1 工具链 | 未创建（无 5173/8080 目标） |
| D10 | 是否授权整库/账号 DROP | 是，报告完成后 | 不适用：库/账号尚未创建 |
| D11 | 截图/证据位置与脱敏 | 仓库外临时目录，不含 token/HAR | 未产生截图/证据 |
| D12 | 是否允许合成医疗史/过敏史文本 | 可留空 | 未使用 |

> “全部按推荐值”是对决策选项的确认，不等于 D3 已由用户实际执行，也不等于 D8 的服务启停已经发生。实际环境仍以本报告证据为准。

---

## 3. 执行环境与 Git 基线

### 3.1 时间与工作目录

- 采样时间：2026-11-27 08:08:36 +08:00（报告写入前再次采样为 08:10:06 +08:00）
- 工作目录：D:\GoLand_workspace\Projects\ai_health
- Shell：PowerShell（Windows）
- Git 操作：只读；未执行 add/commit/push/reset/checkout/clean/stash/rebase/merge。

### 3.2 Git 基线（报告写入前）

| 项 | 值 |
|---|---|
| 分支 | main |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --porcelain -uall` 行数 | 7075 |
| tracked modified | 54 |
| untracked | 7021 |
| 折叠后的 `git status --porcelain` 行数 | 193 |
| 目标报告 | 不存在 |

说明：工作区在 PHASE 12/13 之前已有大量 dirty/untracked 文件；本阶段没有清理、覆盖或格式化任何既有文件。特别保护的 `go_newcache/`、`go_newtmp/`、`go_tmp_r1/`、`backend/.gobuild/`、`backend/.tmp/` 未触碰。

### 3.3 环境服务与端口

| 组件 | 观察 | 证据 |
|---|---|---|
| MySQL80 | 服务 Running/Automatic；3306 监听，PID 6880 | 只读服务/端口检查 |
| Redis | 6379 监听，PID 2100，`D:\Develop\Redis8.4\redis-server.exe` | 只读端口检查；`redis-cli PING` |
| 后端 API | 8080 无监听，`http://127.0.0.1:8080/healthz` 连接失败 | 只读端口/HTTP 检查 |
| 前端 | 5173 无监听 | 只读端口检查 |
| RAG sidecar | 18082 无监听 | 只读端口检查；本阶段健康验收不需要 RAG |
| Docker | Engine 29.3.1；1 个既有容器，0 运行；24 个既有卷 | 只读 docker inspect/ps |

### 3.4 Docker 既有资源

- 既有容器：`114c608b3d0a elegant_poitras`，镜像 `golang:1.27.4-bookworm`，状态 Exited (0)。未启动、未停止、未 exec、未删除。
- 既有卷：24 个（包含与本阶段无关的卷）。未创建、未删除、未挂载。
- 固定 Playwright 镜像：`mcr.microsoft.com/playwright:v1.56.1-noble`，镜像 ID `sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a`，大小 920,800,687 字节。该镜像在 PHASE 13-TOOLING/R1 中已存在；本阶段未重新拉取。
- 本阶段未创建任何临时容器。

---

## 4. 执行结果总览

| 步骤 | 结果 | 说明 |
|---|---|---|
| 读取 AGENTS.md / CODEX-AUTONOMOUS-DEVELOPMENT.md | PASS（只读） | 57 行 / 115 行；未发现与本阶段冲突的新授权 |
| Git 基线、目标报告存在性 | PASS（只读） | 7075 / 54 / 7021 / 193；报告不存在 |
| 专用测试库存在性 | **BLOCKED** | 目标数据目录不存在 |
| 测试库账号/授权/隔离验证 | **BLOCKED** | 无库、无账号；未连接、未执行 SQL |
| Redis 隔离检查 | **BLOCKED** | DB15 有 2 个键；不能证明安全 |
| 六个 Migration 静态检查 | PASS（仅静态） | 未执行；不能证明 schema 可建立 |
| 当前源码后端启动 | **BLOCKED** | 8080 无监听；旧二进制禁止使用 |
| 前端 5173 启动 | **BLOCKED** | 无监听；未执行 npm run dev |
| Playwright 容器连通性 | NOT VERIFIED | 无宿主机目标；未创建容器 |
| 健康业务 API/浏览器验收 | NOT EXECUTED | 明确不属于本阶段 |
| 写报告 | 本文件 | 仅新增本报告 |

**总体判定：BLOCKED。** 不是 FAIL；没有证据表明项目代码在环境准备层面失败，而是必要环境前提未成立。

---

## 5. 专用测试数据库

### 5.1 存在性

只读检查目标数据目录：

```text
C:\ProgramData\MySQL\MySQL Server 8.0\Data\ai_health_p13_20261127_test
exists = False
```

同时未发现名称包含 `p13` 或 `phase13` 的数据库目录。因此：

- 专用测试库未创建。
- 没有 `schema_migrations` 表。
- 没有本阶段表结构、索引、CHECK、生成列或外键的实际执行证据。
- 没有表数量、seed 计数或空表证据。

### 5.2 账号和权限

本阶段未创建以下账号：

- `aihealth_p13_migrate`（迁移账号，仅测试库 DDL/DML）
- `aihealth_p13_app`（应用账号，仅测试库 DML）

未执行 `SHOW GRANTS`、`SHOW DATABASES`、`SELECT CURRENT_USER()`、`USE ai_health` 拒绝测试。没有库级隔离证据。

### 5.3 未连接、未使用管理员凭据

- 未读取管理员/root 密码。
- 未使用 mysql CLI 连接任何数据库。
- 未执行 `CREATE DATABASE`、`CREATE USER`、`GRANT`、`DROP`、`TRUNCATE`、`DELETE`。
- 未执行 Migration 或 Seed。

### 5.4 用户侧创建模板

以下 SQL 仅作为参考，**本阶段未执行**；尖括号为占位符。真实密码必须由用户在本机生成并保存在密码管理器，不得粘贴到聊天、仓库、日志或命令历史。

```sql
-- 仅由用户或数据库管理员在明确授权后执行
-- 执行前必须确认该库不存在；不得使用 IF NOT EXISTS 掩盖同名库
CREATE DATABASE ai_health_p13_20261127_test
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_0900_ai_ci;

CREATE USER 'aihealth_p13_migrate'@'127.0.0.1'
  IDENTIFIED BY '<P13_MIGRATE_PASSWORD>';
CREATE USER 'aihealth_p13_app'@'127.0.0.1'
  IDENTIFIED BY '<P13_APP_PASSWORD>';

GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES
  ON ai_health_p13_20261127_test.*
  TO 'aihealth_p13_migrate'@'127.0.0.1';

GRANT SELECT, INSERT, UPDATE, DELETE
  ON ai_health_p13_20261127_test.*
  TO 'aihealth_p13_app'@'127.0.0.1';
```

要求：

- 不使用 root 运行后端。
- 不授予 `*.*`、GRANT OPTION、SUPER、PROCESS、RELOAD、SHUTDOWN、FILE。
- 不授予 `ai_health`、`ai_health_dev`、`ai_health_test` 任何权限。
- 两个账号密码不同，且不复用现有业务/开发密码。
- 如果 MySQL host 解析与 DSN 不一致，由用户确认后调整；不得为了省事使用 `%`。

### 5.5 为什么没有继续

D3 明确要求“用户在本机执行”数据库/账号创建。当前没有库，继续执行 Migration 会失败；即使手工创建库，也会超出本阶段授权和 D3 的分工。因此停止在数据库步骤，并报告 BLOCKED。

---

## 6. Redis 隔离检查

### 6.1 只读命令与结果

使用 `D:\Develop\Redis8.4\redis-cli.exe` 执行只读检查：

| 检查 | 结果 |
|---|---|
| `PING` | `PONG` |
| `DBSIZE`（DB15） | 2 |
| `INFO keyspace` | `db0: keys=44, expires=32`；`db15: keys=2, expires=0` |
| `DBSIZE`（DB0） | 44 |

没有读取键名、键值或任何用户数据；没有执行写命令；没有执行 `FLUSHDB`/`FLUSHALL`；没有删除任何键。

### 6.2 结论

Redis DB15 不是空库，且有 2 个无过期时间的键。无法证明：

- 这两个键属于本阶段；
- 这两个键可以被覆盖或删除；
- 使用 DB15 不会与既有会话/开发状态混用；
- 失败重试不会影响其他项目。

因此 D6 的“DB15 安全隔离”前提未满足。**后端不得在未解决此问题前启动。** 不得回退到 DB0，也不得用 `FLUSHDB` 清库。

### 6.3 用户可选处置

由用户选择并在报告中记录：

1. 确认 DB15 的 2 个键可以丢弃，并授权一次明确范围的清理；或
2. 指定另一个空 Redis DB（需证明 `DBSIZE=0` 且无其它项目使用）；或
3. 为 PHASE 13 使用独立的临时 Redis 实例（需要单独环境授权，不属于本阶段）。

在任何选项落实前，gate 6 保持 NOT MET。

---

## 7. Migration 静态检查

### 7.1 文件

现有六个 up 文件：

- `backend/migrations/000001_init.up.sql`
- `backend/migrations/000002_seed.up.sql`
- `backend/migrations/000003_rbac_permissions.up.sql`
- `backend/migrations/000004_sport_recommendation.up.sql`
- `backend/migrations/000005_knowledge_base.up.sql`
- `backend/migrations/000006_sport_recommendation_draft.up.sql`

### 7.2 静态结果

- `000001_init.up.sql` 以 `CREATE TABLE sys_user` 开始，不包含 `CREATE DATABASE` 或 `USE`；测试库必须预先存在。
- 对 `*.up.sql` 检索 `DROP`、`TRUNCATE`、`DELETE`、`CREATE DATABASE`、`USE`，匹配项仅为外键的 `ON DELETE` 子句（20 处），没有发现独立的破坏性语句或全局库切换语句。
- 未发现 `DELIMITER`、`SOURCE`、存储过程、触发器或 `CREATE DATABASE` 等 mysql CLI 不兼容语句（沿用设计报告静态检查结论；本阶段未重新逐文件全文复核）。
- 未执行任何 Migration；`schema_migrations` 不存在。

### 7.3 限制

静态检查只能说明文件中未发现明显的破坏性/全局语句，不能证明：

- 六个 Migration 能在本机 MySQL80 上按顺序成功执行；
- 19 张表的最终数量、CHECK/生成列/外键兼容性；
- Seed 数据与测试库隔离；
- 失败回滚行为。

这些必须在专用测试库创建后由获准执行步骤验证。**不得把本节的静态 PASS 写成 Migration 运行时 PASS。**

---

## 8. 后端、前端与 RAG

### 8.1 后端

- 8080 无监听；`/healthz` 不可达。
- 没有发现当前源码构建的后端进程。
- 旧二进制存在但禁止使用：
  - `backend/.tmp/api.exe`，2026-11-22 08:13:37，SHA-256 `917B92C7BE68B5CA3E4C90E40BC034724D4C742BF5B226EC2459D059BF6A5819`
  - `backend/.tmp/api-step4.exe`，2026-11-22 10:24:48
  - `backend/.tmp/api-step2-it.exe`，2026-11-22 13:19:14
- 最新后端源码时间为 2026-11-26 20:29，旧二进制明显早于当前源码，不能作为当前代码证据。
- 本阶段未执行 `go build`、`go test`、`go run`，未生成 JWT secret，未创建后端临时配置，未读取 `.env`。

### 8.2 前端

- 5173 无监听。
- 未执行 `npm run dev`，未执行前端构建。
- 无法验证 `/login` 可访问、Vite 代理 `/api` 指向测试后端、CORS 行为、页面空状态。
- 前端依赖和既有 `dist` 未修改。

### 8.3 RAG

- 18082 无监听；本阶段健康档案验收不依赖 RAG。
- 未启动 RAG，未读取模型，未调用检索。
- 不把 RAG 的缺失计为健康模块阻塞；它属于项目级 AI 运行前提，另行处理。

### 8.4 JWT/配置

- 未生成测试 JWT Secret，未读取任何现有 Secret。
- 未创建后端环境变量文件；未把密码写入命令行历史。
- 后续必须使用独立于业务/Compose 默认值的随机 Secret（≥32 字节），且不进入仓库或日志。

---

## 9. Playwright 容器与网络

### 9.1 已具备

- 固定镜像存在，ID 与 R1 证据一致。
- R1 已证明该镜像内 Node v22.20.0、npm 10.9.3、Playwright 1.56.1、Chromium 141.0.7390.37 可启动 `about:blank`。
- 本阶段未重新安装依赖，未使用 `npx`，未把 Playwright 写入项目 `package.json`。

### 9.2 本阶段未执行

- 未创建临时容器。
- 未测试容器到宿主机 5173/8080 的 HTTP。
- 未执行任何浏览器健康页面操作。

原因：5173 和 8080 均无服务。即使创建容器，也没有可验证的业务目标；gate 12 只能标记 NOT VERIFIED，不能伪造通过。D9 的“允许一个临时容器”不等于“必须无目标创建”。

### 9.3 后续要求

在 5173/8080 启动后，才创建一个临时、非特权、无项目挂载、无 Docker socket 的容器，验证：

- `http://host.docker.internal:5173/login` 可访问；
- `http://host.docker.internal:8080/healthz` 返回预期状态；
- IPv4/IPv6 解析路径明确；
- 容器删除后无残留。

失败则停止，不改防火墙、不改 Docker 网络、不绕过。

---

## 10. 13 项安全准入门槛

| # | 门槛 | 当前状态 | 证据/说明 |
|---:|---|---|---|
| 1 | 专用测试数据库身份已确认 | **NOT MET** | 数据目录不存在；无库名/创建者/时间 |
| 2 | 测试库与业务库隔离 | **NOT MET** | 未执行 SHOW GRANTS/SHOW DATABASES/USE 拒绝测试 |
| 3 | 测试库账号权限已限制 | **NOT MET** | 账号未创建；无 grants |
| 4 | 两个专用测试账号已准备 | **NOT MET** | 无新账号、无 userId |
| 5 | 两个账号由用户确认可弃置 | **NOT MET** | 用户只说“两个账号”，未给出可弃置确认 |
| 6 | 两个账号由用户在本机分别登录 | **NOT MET** | 无两次独立会话证据 |
| 7 | 健康档案测试仅使用可弃置账号 | DESIGNED | 设计已定义 A/B 清单；未执行 |
| 8 | 健康记录唯一标记和 ID 追踪 | DESIGNED | 设计已定义 remark/manifest；未执行 |
| 9 | 健康记录安全清理方式已确认 | DESIGNED | 设计为 API 删除 + 整库丢弃；未执行 |
| 10 | 后端运行和 /healthz 已验证 | **NOT MET** | 8080 无监听 |
| 11 | 前端入口已验证 | **NOT MET** | 5173 无监听 |
| 12 | Playwright 容器到宿主机连接已验证 | **NOT VERIFIED** | 未创建容器；无 HTTP 证据 |
| 13 | 无未解决的 P0/P1 隐私和权限风险 | PARTIAL | 本阶段未发现新 P0/P1；项目级旧 P1 仍在，不能整体 PASS |

**判定规则：** 1–12 任一为 NOT MET/NOT VERIFIED，不得开始任何健康数据写入测试。当前 1–6、10–11 均未满足，12 未验证，因此 PHASE 13 不得开始。

---

## 11. 安全、隐私与风险

### 11.1 本阶段实际数据接触

- 未读取任何健康档案、健康记录或用户资料。
- 未登录任何账号，未调用健康 API。
- 未读取 `.env`、API Key、密码、证书。
- 未输出完整请求体、完整健康记录或密钥。
- 未把任何数据发送给 DeepSeek 或外部服务。

### 11.2 新风险

本阶段未发现新的 P0/P1。未创建数据库、账号、容器、卷或网络，因此没有新增数据暴露面。

### 11.3 既有项目级 P1（未在本阶段关闭）

以下来自 PHASE 9/PHASE 11 的既有记录，本阶段没有重新审计，也没有修复授权：

- 运动建议直连路由缺少 `healthDataConsent` 的授权范围问题。
- 个人健康指标进入外部模型上下文与隐私文档治理口径的冲突。
- Compose 默认 JWT Secret 为公开默认值。
- 预算额度超限缺少 60007/HTTP 429 映射。

这些问题不改变本阶段“环境未就绪”的结论，也不能被本报告宣称为已关闭。

### 11.4 环境风险与对策

| 风险 | 等级 | 对策 |
|---|---|---|
| DSN 误指 `ai_health` | P1（环境） | 应用账号无业务库权限；启动前 `SELECT DATABASE()`；库名以 `_test` 结尾 |
| Redis DB15 与既有键混用 | P1（环境） | 先确认/清空或改用空 DB；禁止 FLUSHDB 和回退 DB0 |
| 旧二进制冒充当前代码 | P1（证据） | 禁止；必须当前源码构建或用户明确接受降级 |
| 测试 JWT Secret 复用业务值 | P1 | 独立随机 Secret；不写入仓库/日志 |
| 测试数据残留（档案无删除 API） | P1（数据处置） | 只使用可弃置账号；整库 DROP（D10 单独授权） |
| 截图/HAR 泄露 token/健康数据 | P1（隐私） | 不保存 HAR/trace；截图仅合成数据；证据放仓库外 |
| 容器无法访问宿主机 | P1（环境） | 先探测 IPv4/IPv6；失败即 BLOCKED，不改网络 |

---

## 12. 本阶段实际执行与未执行操作

### 12.1 实际执行（全部只读，除写本报告）

- 读取 `AGENTS.md`（57 行）与 `CODEX-AUTONOMOUS-DEVELOPMENT.md`（115 行）。
- 记录分支、HEAD、`git status --porcelain -uall`、折叠状态和目标报告存在性。
- 检查 MySQL80 服务状态、3306 监听、目标数据目录存在性。
- 检查 Redis 6379、执行 `PING`、`DBSIZE`（DB0/DB15）、`INFO keyspace`。
- 检查 8080/5173/18082 等端口和后端 `/healthz`。
- 检查 Docker Engine、容器/卷清单和固定镜像存在性。
- 静态检查六个 up Migration 文件。
- 写入本报告。

### 12.2 未执行

- 未创建/删除数据库、表、账号、权限。
- 未连接 MySQL，未执行 SQL/Migration/Seed。
- 未启动/停止 MySQL、Redis、后端、前端、RAG。
- 未执行 Go build/test/run，未生成当前源码二进制。
- 未执行前端 npm install/dev/build。
- 未创建/删除 Docker 容器、卷、网络；未拉取镜像。
- 未调用健康 API，未登录，未执行浏览器测试。
- 未调用真实 DeepSeek。
- 未读取 `.env` 或任何秘密。
- 未执行 Git 写操作。
- 未清理任何缓存、临时文件或既有 Docker 资源。

---

## 13. Git 前后对照

### 13.1 执行前

| 项 | 值 |
|---|---|
| 分支 | main |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| status 行数（-uall） | 7075 |
| tracked modified | 54 |
| untracked | 7021 |
| 折叠行数 | 193 |
| 目标报告 | 不存在 |

### 13.2 执行后（含本报告）

| 项 | 值 |
|---|---|
| 分支 | main |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| status 行数（-uall） | 7076（写入后复核） |
| tracked modified | 54 |
| untracked | 7022 |
| 折叠行数 | 194 |
| 新增 | `docs/phase13-env-prep-report-2026-11-27.md` |
| 其他变化 | 无；未发现代码/配置/数据库/Docker 变化 |

> 最终实际计数以报告写入后再次执行的 `git status --porcelain -uall` 为准；如与预期不一致，将在最终回复中说明，不修改 Git 历史。

---

## 14. 后续必须完成的用户动作

以下动作均需用户执行或单独授权；本报告不自动执行任何一项。

### 14.1 创建专用测试库和账号（D3）

1. 确认 `ai_health_p13_20261127_test` 不存在。
2. 使用第 5.4 节模板创建库、两个账号和库级授权。
3. 不在聊天、仓库、日志或命令历史中暴露密码。
4. 记录创建者、时间、库名、账号名（不含密码）。

**验收证据：** `SHOW DATABASES` 包含目标库；两个账号只能看到/访问目标库；`aihealth_p13_app` 的 `SHOW GRANTS` 无全局权限；`USE ai_health` 被拒绝。

### 14.2 解决 Redis DB15（D6）

1. 确认 DB15 的 2 个键的归属；不要直接删除。
2. 选择：确认可清理并授权；或改用另一个空 DB；或使用独立 Redis 实例。
3. 提供 `DBSIZE` 证据和选择结果。

**验收证据：** 目标 Redis DB `DBSIZE=0`，或用户明确确认键可清理且清理已获授权；不执行 `FLUSHALL`。

### 14.3 启动当前源码后端（D7/D8）

1. 由用户启动，或单独授权当前源码构建。
2. 使用测试库 DSN、独立 JWT Secret、已确认的 Redis DB。
3. 启动前确认 `SELECT DATABASE()` 为目标库；AI 保持 mock，避免真实 DeepSeek 调用。
4. 只输出脱敏日志，不输出请求体/健康记录/密钥。

**验收证据：** 8080 监听；`/healthz` 200 且 `status=ok`；启动日志显示目标库；无业务库连接。

### 14.4 启动前端（D8/D11）

1. 启动 Vite dev server，监听 5173。
2. 验证 `/login` 可打开、静态资源加载、`/api` 代理到测试后端。
3. 不保存含 token 的 HAR/trace；截图放仓库外临时目录。

**验收证据：** 宿主机 `http://127.0.0.1:5173/login` 可访问；代理请求到达 8080。

### 14.5 创建两个一次性账号（D4/D5）

1. 通过注册/登录 API 创建 A/B，不使用现有账号。
2. 记录两个 userId，确认只存在于测试库。
3. 用户确认两个账号可弃置，并在本机分别登录一次。

**验收证据：** 两次独立会话；userId 不同；无业务库账号混用。

### 14.6 Playwright 容器连通性（D9）

1. 仅在 5173/8080 就绪后创建一个临时非特权容器。
2. 验证容器到 `host.docker.internal` 的 5173/8080 HTTP。
3. 删除临时容器；保留固定镜像。

**验收证据：** 容器内 HTTP 状态和响应摘要；容器删除后无残留。

### 14.7 最终清理（D10）

- 健康记录只通过业务 API 删除；档案通过整库 DROP 处置（档案无删除 API）。
- 整库/账号 DROP 需在 PHASE 13 报告完成后单独授权。
- 不得用 SQL 直接删除健康记录来替代 API 清理。

---

## 15. 未验证事项

- 专用测试库是否可创建、字符集/排序规则是否正确。
- 六个 Migration 在本机 MySQL80 的实际执行、表数量（设计预期 19 表）、CHECK/生成列/外键兼容性。
- 两个账号的 host 匹配、库级 grants、跨库拒绝行为。
- 当前源码后端能否启动、配置校验是否通过、`/healthz` 是否 200。
- Redis DB15 清理后是否真正为空，会话 key 是否隔离。
- 前端 Vite 代理、CORS、`/login` 和健康页面在真实浏览器中的行为。
- Playwright 容器到宿主机的 IPv4/IPv6 HTTP 路径。
- 两个账号的注册、登录、默认角色、userId 独立性和可弃置性。
- 任何健康 CRUD、趋势、错误状态、响应式和跨账号隔离。
- 测试库/账号/Redis 的最终清理结果。

---

## 16. 最终判定与建议

### 16.1 最终判定

**BLOCKED。** 阻塞点是环境前置条件，不是本阶段代码改动失败：

- 专用测试库/账号不存在（D3 未完成）。
- Redis DB15 非空，无法证明安全（D6 未满足）。
- 当前源码后端未运行，旧二进制禁止使用（D7 未完成）。
- 前端未运行，Playwright 宿主机连通性未验证（gate 11/12）。
- 两个专用账号未创建/确认（gate 4/5/6）。

因此没有执行 Migration、没有启动后端、没有写任何健康数据、没有执行浏览器验收。没有发现新的 P0/P1。

### 16.2 建议顺序

1. 用户完成 14.1（测试库/账号）并给出脱敏证据。
2. 用户完成 14.2（Redis DB 安全选择）。
3. 用户完成 14.3（当前源码后端）和 14.4（前端），确认 `/healthz` 与代理。
4. 重新授权 PHASE 13-ENV-PREP 继续（或按新授权）执行 Migration、账号创建、隔离验证和 Playwright 连通性检查。
5. 全部 gate 1–12 满足后，才单独授权 PHASE 13 健康业务验收。
6. PHASE 13 完成后，才按 D10 单独授权清理/DROP。

**本阶段到此停止。不自动启动 PHASE 13，不自动启动 PHASE 14，不解除 PHASE 8E BLOCKED。**

---

## 17. 报告声明

- 本报告只记录本阶段实际执行的只读检查、环境观察和报告写入。
- 未把静态检查写成运行时验证，未把“代码存在”写成“功能通过”。
- 未输出任何密码、Token、API Key、证书或完整健康数据。
- 未修改任何生产代码、测试、Migration、Dockerfile、Compose、配置或依赖。
- 未执行 Git 写操作。
- 本报告不构成 PHASE 13 执行授权，也不构成项目整体 PASS。
