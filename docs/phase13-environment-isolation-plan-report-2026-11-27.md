# PHASE 13 — 测试环境隔离设计报告

**报告路径：** docs/phase13-environment-isolation-plan-report-2026-11-27.md

**阶段结论：** **CONDITIONAL DESIGN READY**

**阶段性质：** 只读调查、静态代码审查、方案设计；未创建数据库、账号、Migration、服务、Docker 容器，未执行 SQL 或业务 API。

**执行时间：** 2026-11-27 07:56–08:02（Asia/Shanghai）

**项目目录：** D:\GoLand_workspace\Projects\ai_health

> 本报告不是 PHASE 13 运行时验收报告。方案可执行不等于环境已经隔离，也不等于 PHASE 13 已获准开始。PHASE 13 仍受本报告第 9 节准入门槛约束；PHASE 8E 继续 BLOCKED，不得借本方案绕过。

## 0. 结论摘要

1. 推荐 **方案 A：复用现有 MySQL80，建立独立的一次性测试数据库**，但必须同时满足独立库名、独立账号、库级最小权限、独立测试库 JWT Secret、独立 Redis 逻辑库和明确的丢弃流程。当前不能宣称数据库已经隔离。
2. 备选 **方案 B：独立 MySQL 测试实例（独立端口/数据目录/容器）**。隔离边界更强，但需要额外的 Docker 容器与卷、额外启动/清理授权，成本更高；仅当方案 A 的账号权限或数据库隔离无法证明时采用。
3. 不应使用现有 ai_health、ai_health_dev、ai_health_test 或任何存量业务账号。现有两个测试账号是否位于可弃置测试库尚未确认；在本方案下应新建两个只存在于测试库的账号。
4. 健康档案没有删除或回滚 API。档案测试必须只发生在可弃置账号上，最终通过丢弃整个测试数据库处置，不通过 SQL 删除单行档案，也不承诺恢复原值。
5. 健康记录可以按 ID 且按 user_id 删除。记录必须带唯一 remark，保存 API 返回 ID，只删除本阶段创建且能证明归属的记录；删除后必须通过详情和列表双重确认。
6. 当前环境仍不满足 PHASE 13 运行条件：MySQL80 和 Redis 在运行，但没有 8080/5173 监听；没有经确认可用的后端运行通道；现有 backend/.tmp/api.exe 早于最新后端源码，不能作为当前代码的运行时证据。
7. Docker/Playwright 工具链已具备：Docker 29.3.1、固定镜像 mcr.microsoft.com/playwright:v1.56.1-noble 已存在；PHASE 13-TOOLING-R1 已验证 Chromium 启动。容器到 Windows 宿主机 5173/8080 的 HTTP 连通性仍未验证。
8. 本阶段未发现健康档案/健康记录代码层面的新 P0/P1；此前项目级 P1（运动直连缺少健康数据授权、健康指标进入外部模型与隐私文档冲突、Compose 默认 JWT Secret、60007 缺失）仍未关闭，不能用 PHASE 13 的局部结果宣称项目整体 PASS。

## 1. 执行范围、证据等级与复用说明

### 1.1 本阶段实际执行

- 阅读 AGENTS.md、CODEX-AUTONOMOUS-DEVELOPMENT.md、PHASE 12 报告、PHASE 13-PRECHECK 报告、PHASE 13 原始运行时 Prompt、PHASE 13-TOOLING-R1 报告。
- 只读检查 Git 分支、HEAD、git status --porcelain -uall。
- 只读检查 MySQL80 服务、3306/6379 监听、8080/5173/18082 监听。
- 只读检查 Docker 版本、固定 Playwright 镜像、现有容器和卷数量。
- 只读检查数据库配置、启动入口、连接初始化、Migration、测试数据库约定、认证和健康数据归属实现。
- 检查报告目标是否存在。
- 写入本报告。

### 1.2 本阶段明确未执行

- 未连接 MySQL，未执行任何 SQL，未创建/删除数据库或账号，未修改权限。
- 未执行 Migration、Seed、go build、go test、go run、go mod、前端构建或依赖安装。
- 未启动/停止 MySQL、Redis、后端、前端、RAG sidecar。
- 未创建/启动/删除 Docker 容器或网络，未拉取镜像，未触碰现有容器和卷。
- 未调用登录、健康、Agent、RAG、AI API。
- 未读取 .env、密码、JWT、API Key、证书或完整 DSN。
- 未修改项目源码、配置、Dockerfile、Compose、Migration 或依赖。
- 未执行 Git add/commit/reset/checkout/stash/clean 等写操作。

### 1.3 证据标记

- **[OBS]** 本次只读观测。
- **[CODE]** 直接阅读源码/配置得到的静态事实。
- **[PRECHECK]** 复用 PHASE 13-PRECHECK 报告中的同日环境证据；该报告已明确记录其限制。
- **[R1]** 复用 PHASE 13-TOOLING-R1 的 PASS 工具链证据。
- **[DESIGN]** 本报告提出的设计，不是已实施事实。
- **[USER]** 必须由用户确认的决策。
- **[UNVERIFIED]** 需要下一阶段运行时验证。

## 2. 执行前基线

### 2.1 Git 基线

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain -uall 行数 | 7074 |
| tracked modified | 54 |
| untracked | 7020 |
| 目标报告 | docs/phase13-environment-isolation-plan-report-2026-11-27.md，执行前不存在 |

说明：完整 status 包含大量受保护的缓存和临时目录；本报告记录统计、关键分布和路径核对，不把 7000 余行逐行复制进正文。Git status 的行序/换行采集方式会改变摘要，故不把状态摘要作为独立证据，以行数、tracked/untracked 数和路径清单为准。执行前未发现无法解释的本阶段新增改动。

### 2.2 运行时基线

| 项目 | 观测 |
|---|---|
| MySQL80 服务 | Running；StartType Automatic |
| MySQL 监听 | 3306，PID 6880，地址 :: |
| Redis 监听 | 6379，PID 2100，进程路径 D:\Develop\Redis8.4\redis-server.exe |
| 后端 8080 | 无监听 |
| 前端 5173 | 无监听 |
| RAG 18082 | 无监听 |
| 后端 /healthz | 未验证，当前无服务 |
| 前端页面 | 未验证，当前无服务 |
| Docker | 29.3.1（client/server），linux/amd64 |
| Playwright 镜像 | mcr.microsoft.com/playwright:v1.56.1-noble，ID sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a，920,800,687 bytes |
| 现有容器 | 114c608b3d0a elegant_poitras，golang:1.27.4-bookworm，Exited (0)；未触碰 |
| 现有卷 | 24 个；未触碰 |

复用边界：MySQL/Redis/端口观测与 PHASE 13-PRECHECK 同日结论一致；Docker 镜像与 R1 记录一致。由于本轮仍未启动服务，所有 HTTP/登录/健康 API 结论保持 NOT VERIFIED。

### 2.3 预构建后端二进制

只读发现 backend/.tmp 下存在三个 api 可执行文件：

| 文件 | 大小 | 最后写入 | SHA-256 |
|---|---:|---|---|
| backend/.tmp/api.exe | 20,015,616 | 2026-11-22 08:13:37 | 917B92C7BE68B5CA3E4C90E40BC034724D4C742BF5B226EC2459D059BF6A5819 |
| backend/.tmp/api-step4.exe | 20,142,592 | 2026-11-22 10:24:48 | F9F8F0483DFAC7EDAAD6BD0649F3AD073758110A8B26DD7A336C91AAA7AED340 |
| backend/.tmp/api-step2-it.exe | 20,232,192 | 2026-11-22 13:19:14 | 8E921BB6F567FEB477833BDEB3966BE8E1FD02002FA1172EAD7EF6ABB56809B7 |

后端最新源码时间达到 2026-11-26 20:29，明显晚于这些二进制。不能证明二进制包含当前源码，不能把运行旧二进制的浏览器结果当作当前实现验收。它们是受保护的已有文件，本阶段未运行、未复制、未删除。

## 3. 现有 MySQL80 是否可承载专用测试库

### 3.1 观测事实

- MySQL80 服务正在运行，3306 正常监听。
- PHASE 13-PRECHECK 记录数据目录存在 ai_health、ai_health_dev、ai_health_test，以及多个 ai_health_rag_step*_test、s3d101_test 和与项目无关的本地库。
- 这些库的实际用途、账号权限、是否包含真实/演示数据，未由当前证据确认；仅凭库名不能判断隔离。
- docs/database.md:249-251 明确说明测试会删除并重建 19 张应用表，ai_health_test 可能留有第五阶段浏览器联调演示数据，并建议另建一次性库。
- docs/health-privacy.md:127 记录测试库约定为 ai_health_test、Redis 测试固定 DB 15；该文字是文档约定，不是当前运行事实。
- bootstrap/db.go:20-57 不执行 AutoMigrate；Migration 是 schema 的唯一演进方式。

### 3.2 方案 A：现有 MySQL80 中建立独立测试库

**设计要点：**

- 新建独立数据库，不复用 ai_health、ai_health_dev、ai_health_test 或任何已有库。
- 新建独立迁移账号和应用账号，不复用业务账号或 root。
- 应用账号只拥有测试库的 SELECT/INSERT/UPDATE/DELETE；迁移账号拥有测试库所需的 DDL 权限。
- 测试库 JWT Secret 独立生成，不复用业务/开发 Secret。
- Redis 使用独立逻辑库（优先 DB 15），通过仓库外的临时配置文件注入，不修改项目配置。
- 测试结束后以整个测试库和两个测试账号为处置单位，不做业务库回滚。

**优点：**

- 不需要新增 MySQL 实例、端口、数据目录、Docker 卷或常驻服务。
- 复用当前已运行的 MySQL80，启动成本最低。
- 库级权限和库名边界足以覆盖毕业设计的单机测试规模。
- 清理边界清晰：一个一次性库 + 两个一次性账号。

**必须证明的条件：**

1. 应用账号的 SHOW GRANTS 除 MySQL 必有的 GRANT USAGE ON *.* 占位外，只出现测试库的 SELECT/INSERT/UPDATE/DELETE；不得出现其他全局权限、GRANT OPTION、SUPER、PROCESS。
2. 应用账号连接后 SELECT DATABASE() 返回测试库。
3. 应用账号执行 USE ai_health 必须被拒绝。
4. 应用账号不能 CREATE/DROP/ALTER 测试库中的表。
5. 迁移账号同样不能访问 ai_health、ai_health_dev。
6. 测试库初始 sys_user、health_profile、health_record 计数为 0；仅有 seed 的角色/菜单/运动基础数据，没有真实用户。
7. 后端 DSN 中的库名与测试库完全一致，且启动前用独立 mysql 客户端复核。

**风险与限制：**

- 仍是同一 MySQL 进程、同一端口、同一数据目录；进程崩溃、误授权、误用 root 会影响同实例其他库。
- 需要防止环境变量残留把 AIH_MYSQL_DSN 指向业务库。
- 账号 host 必须与 DSN 的连接来源匹配（建议统一使用 127.0.0.1）。
- 本阶段不能证明隔离；只有完成上述检查后才能标记为隔离通过。

### 3.3 方案 B：独立 MySQL 测试实例

**设计要点：**

- 独立 MySQL 8.0 实例，独立端口（例如 3307）、独立数据目录/卷、独立 root 和测试账号。
- 不共享现有 MySQL 的 datadir、配置、端口、卷或账号。
- 不通过 Compose 启动；只允许一次性的独立容器，测试后删除容器和专用卷。
- 仍需执行与方案 A 相同的 Migration、账号权限、测试数据和清理设计。

**优点：**

- 进程、端口、数据目录、账号全部隔离，误操作影响业务库的概率最低。
- 可以独立设置 root 密码、认证插件和网络绑定。

**代价与限制：**

- 需要创建 Docker 容器、专用卷和端口，属于新的资源变更，必须单独授权。
- 需要处理 Docker 执行通道、卷生命周期、端口冲突和清理；当前 PHASE 8E 仍 BLOCKED，不能把 Docker 执行问题转化为项目代码重构。
- 启动/停止/删除新实例的授权范围明显大于方案 A。
- 仍不能替代应用层 user_id 隔离验证；数据库隔离只是降低爆炸半径。

### 3.4 比较与推荐

| 维度 | 方案 A：共享实例 + 独立库 | 方案 B：独立实例 |
|---|---|---|
| 隔离强度 | 中；库级 + 账号级 | 高；进程/端口/数据目录级 |
| 初始成本 | 低 | 中高 |
| 新增资源 | 1 个库、2 个账号 | 1 个实例、1 个卷、1 个端口、账号 |
| 对现有业务影响 | 低，但同实例故障会波及 | 最低 |
| 清理复杂度 | 低；DROP DATABASE/USER | 中；容器+卷+端口 |
| 需要 Docker | 否 | 是 |
| 适合本阶段 | 是，条件是通过隔离验证 | 仅在 A 无法证明隔离时 |

**推荐：方案 A，结论为 CONDITIONAL。** 推荐理由不是“成本低所以放宽隔离”，而是：项目是单机毕业设计，测试库与业务库逻辑分离、账号库级最小权限、独立 JWT Secret、独立 Redis 逻辑库、整库丢弃，已经能提供可验证的隔离边界；同时避免新增 Docker 资源。若第 4.4 节的任何隔离检查失败，或用户不能提供库级账号，则切换到方案 B，不得降低要求继续使用方案 A。

**当前状态：NOT ISOLATED。** 本阶段没有创建测试库，也没有连接 MySQL 验证权限。上述是设计，不是既成事实。

## 4. 测试数据库初始化设计

### 4.1 命名与用途

建议库名：

    ai_health_p13_20261127_test

- 以 _test 结尾，符合 docs/database.md 的测试库命名约定。
- 包含阶段和日期，避免与 ai_health_test 及多个 rag_step 测试库混淆。
- 执行前必须再次确认该库不存在；不得使用 CREATE DATABASE IF NOT EXISTS 掩盖同名库。
- 最终名称在创建前由用户确认；如果执行日期变化，使用同一规则改名，不沿用旧库。

用途仅限 PHASE 13 健康档案运行时验收：健康档案、健康记录、趋势、账号隔离、错误和响应式检查。不得用于 AI、Agent、RAG、运动建议或生产数据。

### 4.2 账号与权限

建议创建两个只属于测试库的账号，host 统一为 127.0.0.1：

| 账号 | 用途 | 权限 |
|---|---|---|
| aihealth_p13_migrate | 执行 schema 初始化 | 测试库 SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES |
| aihealth_p13_app | 后端运行时连接 | 测试库 SELECT, INSERT, UPDATE, DELETE |

设计要求：

- 不使用 root 作为后端运行账号。
- 不授予 *.*、GRANT OPTION、SUPER、PROCESS、RELOAD、SHUTDOWN、FILE。
- 不授予业务库任何权限。
- 迁移账号只用于初始化，后端启动时使用应用账号。
- 密码由用户在本机生成并保存在密码管理器；本报告、聊天、日志、命令行历史均不得出现真实密码。
- 两个账号的密码不同；不复用现有业务/开发密码。

参考 SQL 模板（**本阶段未执行**；尖括号为占位符）：

~~~sql
-- 仅由用户或数据库管理员在明确授权后执行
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
~~~

如果 MySQL 的账号 host 解析与 DSN 不一致，必须由用户确认后调整 host；不得用 '%' 图省事扩大来源范围，除非有明确的网络隔离理由。

### 4.3 Migration 执行方式

当前机器没有 migrate CLI（Get-Command migrate 为空），也没有可确认由当前源码构建的 migrate 可执行文件。可用的 mysql CLI 位于：

    C:\Program Files\MySQL\MySQL Server 8.0\bin\mysql.exe

因此设计两条路径：

**M1（首选，若下一阶段获准安装/使用 migrate CLI）：**

    migrate -path backend/migrations \
      -database "mysql://aihealth_p13_migrate:<P13_MIGRATE_PASSWORD>@tcp(127.0.0.1:3306)/ai_health_p13_20261127_test?multiStatements=true" up

- 会创建 schema_migrations 表，最终为 19 张应用表 + 1 张版本表。
- 需要 migrate CLI 或经授权的 Go 运行通道；本阶段不安装、不编译、不执行。

**M2（测试库可用的手工路径）：**

按文件名顺序，用 mysql CLI 逐个执行 6 个 up 文件：

    backend/migrations/000001_init.up.sql
    backend/migrations/000002_seed.up.sql
    backend/migrations/000003_rbac_permissions.up.sql
    backend/migrations/000004_sport_recommendation.up.sql
    backend/migrations/000005_knowledge_base.up.sql
    backend/migrations/000006_sport_recommendation_draft.up.sql

示例（仅设计，不执行；密码使用交互式输入，不写入命令）：

    mysql --host=127.0.0.1 --port=3306 --user=aihealth_p13_migrate \
      --database=ai_health_p13_20261127_test --default-character-set=utf8mb4 -p \
      < backend/migrations/000001_init.up.sql

- 6 个文件未发现 DELIMITER、SOURCE、存储过程、触发器或 CREATE DATABASE 等 mysql CLI 不兼容语句。
- 该路径不会创建 schema_migrations，最终应为 19 张应用表，正好符合测试库“只有应用表”的约定。
- 代价是没有版本表，无法用 migrate 自动判断版本；这是一次性可弃置测试库的受控例外，不能复制到生产。
- 必须严格按文件名顺序执行；任何一步失败立即停止，不跳步、不手工补表。
- 不执行 down migration；处置方式是整库 DROP。

选择建议：如果下一阶段同时获准 Go 运行或 migrate CLI，优先 M1，保留生产 Migration 语义；如果仍禁止 Go 编译/安装，使用 M2，并在报告中明确“无 schema_migrations、测试库一次性”。无论 M1/M2，都不得修改 migration 文件本身。

### 4.4 隔离验证（创建后、写业务数据前）

以下检查全部通过才允许启动后端：

1. 使用应用账号连接，SELECT DATABASE() 必须是 ai_health_p13_20261127_test。
2. SELECT CURRENT_USER() 必须是 aihealth_p13_app@127.0.0.1（或实际确认的 host）。
3. SHOW GRANTS 除 MySQL 必有的 GRANT USAGE ON *.* 占位外，只显示测试库的 SELECT/INSERT/UPDATE/DELETE；不得出现其他全局权限、GRANT OPTION 或管理权限。
4. SHOW DATABASES 不得列出 ai_health、ai_health_dev、ai_health_test 等业务库。
5. USE ai_health 必须失败；该操作只触发权限拒绝，不读取业务数据。
6. 应用账号执行 CREATE TABLE 必须失败。
7. 迁移账号执行 USE ai_health 必须失败。
8. 测试库初始计数：sys_user=0、health_profile=0、health_record=0；seed 只存在角色/菜单/运动基础数据。
9. 测试库表数量符合所选路径（M1 为 20 张含 schema_migrations；M2 为 19 张应用表）。
10. 关键表存在：sys_user、sys_role、sys_user_role、health_profile、health_record。
11. 不查询业务库任何表；不使用 SELECT * FROM ai_health.*。
12. 将检查输出保存为执行附件；不包含密码、完整 DSN 或健康数据。

任何一项失败：停止，不启动后端，不通过“换一个账号/加权限”自行修复；报告并请求授权。

### 4.5 Seed 与初始数据

- 000002_seed.up.sql 插入 3 个角色（super_admin、admin、user）、17 个菜单及授权、5 个运动类型、5 个运动信息、4 个疾病详情；没有 admin 用户。
- 注册时 AuthService 在事务内绑定默认角色 user（backend/internal/service/auth_service.go:84-87），因此两个测试账号不需要管理员账号。
- 不导入任何真实用户、真实健康档案、真实健康记录、AI 会话或知识库文档。
- 不复制 ai_health、ai_health_dev、ai_health_test 的数据。
- 测试账号只通过公开注册 API 创建，不通过 SQL 插入 sys_user；这样同时验证注册事务和默认角色。

### 4.6 测试结束后的数据库处置

- 首选：在 PHASE 13 报告完成、证据归档、两个账号均不再需要后，由数据库管理员执行：

    DROP DATABASE ai_health_p13_20261127_test;
    DROP USER 'aihealth_p13_app'@'127.0.0.1';
    DROP USER 'aihealth_p13_migrate'@'127.0.0.1';

- 这是整库处置，不是逐行删除业务数据；它能同时清除无删除 API 的健康档案。
- 执行前必须再次确认库名、账号名和当前连接，打印 SELECT DATABASE()/CURRENT_USER()，不得对 ai_health 或其他库执行。
- 如果用户不批准 DROP DATABASE，则测试数据必须保留在隔离测试库中，并在报告中标记持久化残留；不得改用 SQL 删除单行档案来伪装清理。
- 不执行 DROP DATABASE 作为 PHASE 13 验收前的默认动作；必须先完成报告和证据。

## 5. 两个测试账号隔离设计

### 5.1 结论：新建两个账号，不复用现有账号

现有两个账号是否专用、是否可弃置、位于哪个数据库，均未确认。它们不属于本次新建的测试库；如果它们是 ai_health 或 ai_health_dev 的账号，使用它们会把 PHASE 13 数据写入非测试库，直接违反隔离目标。即使它们位于某个独立测试库，该库也不在本方案的库名、账号和清理边界内。

因此：

- 默认不复用现有两个账号；只有用户另行确认某个既有独立测试库完全可弃置，并重新确认库名、账号和清理边界时，才可替换本方案。本次推荐新建两个账号。
- 在测试库创建、迁移完成、后端连接测试库并通过 /healthz 后，通过公开注册 API 新建两个账号。
- 账号只在测试库中存在；测试库丢弃后账号自然消失。

建议用户名（最终由用户确认）：

    p13a_20261127
    p13b_20261127

注册请求示例（**不执行**；密码运行时生成，不写入报告）：

~~~http
POST /api/v1/auth/register
Content-Type: application/json

{"username":"p13a_20261127","password":"<P13_ACCOUNT_A_PASSWORD>","nickname":"P13 A"}
~~~

- 不填写 email/phone，避免唯一约束冲突和不必要的个人信息。
- 注册返回 UserInfo，不返回 token；随后分别调用 /api/v1/auth/login 获取会话。
- 记录两个账号的 userId、username、创建时间；不记录密码、accessToken、refreshToken。
- 默认角色 user；健康路由只要求 JWT，不要求管理员权限（backend/internal/router/v1_health.go:11）。

### 5.2 隔离的静态代码证据

- JWT 中间件从已验证的 access token 读取 uid，并写入 consts.CtxUID；不读取请求体/query/URL 的 UID（backend/internal/middleware/auth.go:29-83）。
- Handler 统一通过 currentUID 读取 consts.CtxUID（backend/internal/handler/bind.go:41-49）。
- 健康档案更新按 user_id 限定（backend/internal/repository/health_repo.go:131-145）。
- 健康记录列表按 user_id 限定（:147-170）；详情按 id+user_id（:190-198）；删除按 id+user_id（:222-226）；更新按 id+user_id（:228-248）。
- 健康档案创建时 UserID 来自 uid；更新不修改 user_id（backend/internal/service/health_service.go:82-257）。
- 不存在通过请求参数指定其他用户 UID 的健康 API 路径。

以上是静态证据，不等于运行时隔离已验证。PHASE 13 必须用两个真实登录会话做跨账号读取/更新/删除尝试。

### 5.3 账号可弃置与登录确认

- 两个账号均为本次新建、只存在于一次性测试库、无真实用户绑定。
- 用户必须确认两个账号可弃置；确认后不得把它们用于其他项目或长期开发。
- 用户必须在本机浏览器分别登录 A/B，确认能进入系统、看到各自空档案；这是准入门槛，不由静态代码推断。
- Playwright 使用两个独立 BrowserContext，不共享 cookie/localStorage；A 的 token 不得出现在 B 的上下文。
- 测试结束后通过整库丢弃处置；不调用管理员删除用户 API，避免软删除/级联语义和额外权限。

### 5.4 凭据交接（需要用户选择）

本阶段不要求用户提供密码、JWT 或 API Key。下一阶段执行时建议：

- 优先：测试运行时生成两个一次性强密码，仅在进程内存和 stdin 中使用；不写入仓库、报告、日志、命令行参数、Docker 环境变量或 docker inspect 可见位置。
- 备选：用户自行创建账号并在本机安全输入密码；执行者不读取密码，只接收已登录的浏览器会话或由用户完成人工登录步骤。
- 不把密码写入 .env、README、测试脚本、截图或 Git。
- 不在聊天中粘贴密码。若必须交接，使用本机密码管理器或受控的临时通道，并在使用后销毁。

## 6. 健康档案测试数据策略

### 6.1 约束

- 健康档案是每个用户唯一的当前快照（health_profile.user_id 唯一）。
- 没有删除或回滚 API；更新是部分更新，但前端保存会提交完整表单。
- 不能通过 SQL 手工删除健康档案，不能把数据库回滚作为默认清理机制。
- 因此档案测试只能在两个可弃置账号上执行，最终以丢弃整个测试库为处置。

### 6.2 测试值

全部为明显合成的测试值，不对应真实个人。建议：

| 字段 | 账号 A | 账号 B |
|---|---|---|
| realName | P13A-20261127 | P13B-20261127 |
| age | 30 | 32 |
| birthDate | 1996-01-15 | 1994-03-20 |
| gender | 1 | 2 |
| heightCm | 170.00 | 162.00 |
| weightKg | 65.00 | 55.00 |
| bloodSugarMmol | 5.40 | 5.10 |
| systolicPressure | 120 | 110 |
| diastolicPressure | 80 | 70 |
| totalCholesterolMmol | 4.20 | 4.00 |
| heartRate | 70 | 68 |
| visionLeft / visionRight | 1.00 / 1.00 | 1.20 / 1.20 |
| sleepDurationHours | 7.50 | 8.00 |
| sleepQuality | 良好 | 良好 |
| smokingStatus / drinkingStatus | 0 / 0 | 0 / 0 |
| exerciseHabit | 2 | 1 |
| foodPreferences | P13 测试饮食 A | P13 测试饮食 B |
| dailyWaterMl | 1500 | 1800 |
| medicalHistory | P13 测试无真实病史 A | P13 测试无真实病史 B |
| allergyHistory | P13 测试无真实过敏 A | P13 测试无真实过敏 B |

说明：medicalHistory/allergyHistory 也是合成文本，不含真实病史；如果用户不希望填写这两个字段，可留空并在报告中记录“未覆盖该字段”，不得改用真实信息。

### 6.3 创建与更新测试

1. 账号 A 首次 GET /health/profile，记录空档案响应；确认前端显示创建表单而不是错误页。
2. 通过浏览器表单创建 A 档案，保存完整响应；记录 userId、realName、bmi、createdAt。
3. 账号 B 同样创建独立档案；确认 B 看不到 A 的档案。
4. 更新 A：只改 weightKg 65.00→66.00、sleepDurationHours 7.50→8.00，保存；核对其他字段保持不变，user_id 不变。
5. 更新 B：只改 dailyWaterMl 1800→1900，核对 A 数据不受影响。
6. 用 A 的 token 直接请求 B 的档案路径；由于档案接口没有 :id，重点验证列表/记录隔离，而不是构造不存在的跨用户档案 URL。
7. 记录测试前后档案值；因为无法回滚，报告明确“A/B 档案最终值保留在一次性测试库，随后整库丢弃”。

### 6.4 防止影响其他模块

- 只访问 /health/profile、/health/records、/health/summary、/health/trends；不访问 AI、Agent、RAG、运动建议。
- 不创建 AI 会话，不触发外部模型。
- 不使用管理员账号，不修改角色/菜单/用户。
- 不修改测试库之外的任何数据。
- 不在浏览器中打开生产/开发环境地址；所有请求限定 host.docker.internal:5173 或测试后端 8080。

## 7. 健康记录测试数据策略

### 7.1 唯一标记

health_record.remark 为 varchar(500)，RecordCreateReq 允许 remark 最长 500。建议格式：

    P13-20261127T080000+0800-A-001

要求：

- 使用 ASCII 字母、数字、短横线；避免中文和空格，便于检索和复制。
- 包含 run_id、账号标识 A/B、两位序号。
- 每次运行重新生成时间部分，不复用旧标记。
- 标记写在 remark，不改 source、measuredAt 或任何接口字段。
- 如果 UI 对 remark 有长度/格式限制，遵守现有表单限制，不修改接口。

### 7.2 生命周期

1. 账号 A 登录，创建 12 条记录（用于分页和趋势）；账号 B 创建 3 条记录（用于隔离对照）。
2. 每条记录在 remark 写入唯一标记；source 使用 manual；measuredAt 使用中午 12:00+08:00，避免 UTC 日期边界。
3. 保存 API 返回的 id、remark、measuredAt、userId 到运行清单；清单只存非敏感标识，不存 token。
4. 通过列表 API 按日期/指标筛选，确认能检索到标记；通过详情 API 核对字段。
5. 通过浏览器验证列表、分页、详情、编辑、删除；UI 操作至少覆盖一条记录。
6. 删除：只删除运行清单中、由当前账号创建的记录；删除前核对 id 与当前登录 userId。
7. 删除后 GET /health/records/:id 应返回不存在/无权限；列表不得再出现该标记。
8. 跨账号：A 尝试 GET/PUT/DELETE B 的记录 id，必须失败且 B 的记录保持不变；反向同理。
9. 残余记录：如果删除失败，停止，不执行 SQL DELETE；保留证据，等待整库丢弃。

### 7.3 数据集建议

- A：12 条记录，日期 2026-11-10 至 2026-11-21，每天 12:00+08:00；每条包含体重、血压、心率、睡眠、饮水等指标，覆盖 11 个趋势指标。
- B：3 条记录，日期 2026-11-19 至 2026-11-21，数值与 A 明显不同。
- 不创建异常极端值（如收缩压 300）来触发风险提示；本阶段验收健康 CRUD，不使用健康风险规则。
- 不把记录标记写入 realName 或档案字段；档案用独立 realName 标记。

### 7.4 清理边界

- 通过业务 API 删除本阶段创建的记录，是本阶段唯一允许的记录删除方式。
- 不执行 SQL DELETE；不删除任何无法证明由本阶段创建或不属于当前账号的记录。
- 如果 API 删除不可用或返回失败，记录保留在一次性测试库，随整库丢弃；不得手工修补。
- 删除操作本身也要验证 user_id 隔离：A 不能删除 B 的记录。

## 8. 应用运行环境方案

### 8.1 目标拓扑

    Windows 宿主机
    ├─ MySQL80 127.0.0.1:3306
    │    └─ ai_health_p13_20261127_test（一次性）
    ├─ Redis 127.0.0.1:6379
    │    └─ DB 15（测试会话；通过临时配置选择）
    ├─ Go 后端 0.0.0.0:8080
    │    └─ /healthz、/api/v1/health/*
    ├─ Vue/Vite 前端 0.0.0.0:5173
    │    └─ /api 代理到 127.0.0.1:8080
    └─ Docker Desktop
         └─ 一次性 Playwright 容器（无端口、无项目挂载）
              └─ Chromium → host.docker.internal:5173

### 8.2 后端

**当前阻塞：** 没有 8080 监听；没有经确认由当前源码构建的可执行文件。backend/.tmp/api.exe 早于最新源码，不能作为当前代码证据。

下一阶段必须由用户明确选择并授权一种运行通道：

- 用户自己启动已构建的后端（用户操作，不是本 Agent 执行 Go 构建）。
- 或单独授权一次后端构建/启动；该授权不能从本设计报告或 PHASE 13 旧 Prompt 推断。
- 不得使用 PHASE 8E 的 WSL/Windows Go 绕过，不得自行执行 go build/go run。
- 不得使用旧 api.exe 冒充当前代码；如果用户明确接受“只验证旧二进制”，必须把结论降级为旧版本运行时证据，不能写当前 HEAD 通过。

建议的非敏感运行配置（真实密码不写入报告）：

    AIH_CONFIG=%TEMP%\aihealth-p13-config.yaml
    AIH_MYSQL_DSN=aihealth_p13_app:<P13_APP_PASSWORD>@tcp(127.0.0.1:3306)/ai_health_p13_20261127_test?charset=utf8mb4&parseTime=True&loc=UTC
    AIH_JWT_SECRET=<至少 32 字节的测试专用随机值>
    AIH_AI_PROVIDER=mock
    AIH_REDIS_ADDR=127.0.0.1:6379

要求：

- 测试 JWT Secret 必须独立生成，不复用业务/开发/Compose 默认值；否则测试 token 与业务 token 的签名边界不清。
- AI 保持 mock，不配置 DeepSeek Key，不调用外部模型；健康页面不需要 AI。
- 不设置 AIH_TEST_MYSQL_DSN；该变量会让 Go 测试 helper 删除/重建 19 张表，PHASE 13 不运行 Go 测试。
- 启动前用应用账号执行 SELECT DATABASE()，确认不是 ai_health。
- 启动后验证 GET http://127.0.0.1:8080/healthz 返回 HTTP 200 且 status=ok；若 Redis 不可用，healthz 返回 503/degraded，停止，不继续登录。
- 后端日志只保留非敏感摘要；不把完整 DSN、密码、请求体、健康数据写入报告。启动失败日志可能包含 DSN 解析错误，发布前必须检查并脱敏。
- 后端监听 :8080；不修改 server.addr，避免前端代理改动。

### 8.3 前端

- 使用 npm run dev（Vite 开发服务器），不要用 npm run preview；preview 不继承 server.proxy，/api 会 404。
- frontend/vite.config.ts:14-16 已配置 port 5173、host: true；无需改配置。
- frontend/vite.config.ts:17-22 将 /api 代理到 VITE_PROXY_TARGET 或 http://127.0.0.1:8080；保持默认，让 Vite 在宿主机内访问后端。
- 不执行 npm install、npm run build、npm run type-check（本阶段已由 PHASE 12 提供构建证据；PHASE 13 运行时只启动 dev server）。
- 浏览器访问 http://host.docker.internal:5173 或宿主机 IPv4:5173；API 请求保持相对路径 /api/v1，经 Vite 代理，避免 CORS。
- 不要从容器浏览器直接访问 http://host.docker.internal:8080 上的业务 API；后端 CORS 只允许配置中的 localhost:5173，直接浏览器跨源会被拒绝。API 级测试用 Node fetch（不受 CORS 限制），不要用页面直接跨源调用。
- 路由：/login 登录；登录后到 /dashboard；健康页面为 /health/profile（PHASE 12 将档案、记录、趋势放在同一视图的标签/区块中），不存在独立的 /health/records 路由。不要为了测试新增路由。
- 空档案：getProfile 在“健康档案不存在”时返回 null（frontend/src/api/health.ts:12-21）；页面应显示创建表单。若实际显示错误页，记录为前端/接口一致性缺口，不在本阶段修复。

### 8.4 Redis

- 现有 Redis 6379 正在运行；本阶段不启动、不停止、不清空。
- 推荐使用 DB 15 隔离测试会话：复制 backend/configs/config.yaml 到仓库外的临时文件，只改 redis.db: 15，通过 AIH_CONFIG 指向该文件。不得修改项目配置文件。
- 配置结构支持 redis.db（backend/internal/config/config.go:34-46），但没有 AIH_REDIS_DB 环境变量（:414-418），所以必须用临时配置或接受 DB 0。
- 若使用 DB 0：测试账号名必须唯一，JWT Secret 必须独立；不要 FLUSHDB/FLUSHALL。
- 若使用 DB 15：仍不要默认 FLUSHDB；当前机器没有 redis-cli，无法在执行前确认 DB 15 是否被其他测试占用。测试 key 设置 TTL，测试结束后可等待过期；如确需清理，必须另行授权并先确认 DB 15 只含本阶段 key。
- Redis 连接失败时后端只告警降级，但 cache.Get/Set/Del/Incr 未做 nil 保护（backend/internal/pkg/cache/cache.go）；登录/会话路径可能 panic。healthz 通过是继续的前置条件。

### 8.5 Playwright 容器

复用 PHASE 13-TOOLING-R1 的已验证工具链，不在项目中新增 Playwright 依赖、配置或测试脚本。

- 镜像：mcr.microsoft.com/playwright:v1.56.1-noble，ID sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a。
- Node v22.20.0、npm 10.9.3；镜像内没有预装 playwright npm 包，R1 已验证在临时容器内执行 npm install --no-save --no-audit --no-fund playwright@1.56.1 可行。
- 容器：一次性、非 privileged、无项目挂载、无端口映射、默认 bridge、--shm-size=1g、用户 pwuser。容器名建议 aihealth-p13-e2e-20261127-HHMM。
- 浏览器：Chromium 141.0.7390.37，路径 /ms-playwright/chromium-1194/chrome-linux/chrome。
- 测试脚本：写入容器 /tmp，不写入项目；通过 docker exec 运行。不要 npx，不要 @playwright/test，避免自动安装未固定版本。
- 凭据：通过 stdin 传入 Node 脚本，或由用户人工登录；不要写入镜像、项目、报告、容器环境变量、命令行参数、HAR/trace。
- 证据：截图保存到仓库外临时目录；不保存 HAR/trace（会捕获 Authorization 头和健康响应）。控制台错误只摘录不含 token/健康数据的文本。
- 清理：docker rm -f 仅删除本阶段容器；镜像保留；不删除卷、网络、其他容器。若容器创建被拒绝，立即停止并报告 BLOCKED，不切换到 WSL/其他通道。

### 8.6 容器到宿主机连接

已知风险：

- PHASE 13-PRECHECK 在容器内解析 host.docker.internal 得到 IPv6 地址 fdc4:f303:9324::254；Windows 宿主 IPv4 为 172.30.6.55。
- 当时 5173/8080 没有服务，因此只能确认 TCP 探测返回 1（失败），不能确认 HTTP 路径。
- Vite 已配置 host: true，但 Chromium 可能优先使用 IPv6；必须实测，不能假设。

建议探测顺序：

1. 容器内 getent hosts host.docker.internal 和 getent ahostsv4 host.docker.internal，记录解析结果。
2. Node fetch http://host.docker.internal:5173/，记录 HTTP 状态；若 IPv6 失败，改用 http://172.30.6.55:5173/。
3. Node fetch http://host.docker.internal:8080/healthz 和 http://172.30.6.55:8080/healthz；API 级测试可直接用 Node fetch。
4. 页面浏览器只访问前端地址；API 通过 Vite 代理，避免 CORS。
5. 若 IPv4 被 Windows 防火墙阻止，不修改防火墙、不添加路由、不使用 privileged/network host 绕过；停止并报告 BLOCKED，请求用户授权网络方案。
6. 不使用 --add-host 作为默认修复；只有在用户批准并说明其网络语义后才考虑。

### 8.7 启动顺序与停止

1. 用户确认 DB 已创建、账号权限已验证、Migration 完成。
2. 用户/授权执行者启动后端，验证 /healthz。
3. 启动前端 dev server，验证宿主机浏览器可打开 /login。
4. 启动 Playwright 临时容器，验证容器到 5173/8080 的 HTTP。
5. 通过 API 创建两个测试账号，登录并记录 userId。
6. 执行浏览器与 API 验收。
7. 清理记录、退出登录、停止前端和后端。
8. 删除 Playwright 容器；按授权丢弃测试库和账号；临时配置/证据目录清理。
9. 写 PHASE 13 报告，记录 Git 前后状态。

## 9. PHASE 13 执行前安全准入门槛

| # | 门槛 | 当前状态 | 证据要求 |
|---:|---|---|---|
| 1 | 专用测试数据库身份已确认 | NOT MET | 库名、SELECT DATABASE()、创建者、创建时间 |
| 2 | 测试库与业务库隔离 | NOT MET | SHOW GRANTS、SHOW DATABASES、USE ai_health 被拒绝 |
| 3 | 测试库账号权限已限制 | NOT MET | 应用/迁移账号 grants，无全局权限 |
| 4 | 两个专用测试账号已准备 | NOT MET | 新建账号 userId，均只存在于测试库 |
| 5 | 两个账号由用户确认可弃置 | NOT MET | 用户明确确认记录 |
| 6 | 两个账号由用户在本机分别登录 | NOT MET | 两次独立会话，非仅账号存在 |
| 7 | 健康档案测试仅使用可弃置账号 | DESIGNED | 账号 A/B 清单，无其他账号 |
| 8 | 健康记录唯一标记和 ID 追踪 | DESIGNED | remark 规则、manifest 字段 |
| 9 | 健康记录安全清理方式已确认 | DESIGNED | 仅 API 删除 + 整库丢弃 |
| 10 | 后端运行和 /healthz 已验证 | NOT MET | 8080 监听、HTTP 200 status=ok |
| 11 | 前端入口已验证 | NOT MET | 5173 可打开 /login，代理可用 |
| 12 | Playwright 容器到宿主机连接已验证 | NOT MET | 容器内 5173/8080 HTTP 证据 |
| 13 | 无未解决的 P0/P1 隐私和权限风险 | PARTIAL | 健康 CRUD 未发现新 P0/P1；项目级旧 P1 仍存在，不能宣称整体 PASS |

**判定规则：** 1–12 任一为 NOT MET，或 13 存在直接影响健康数据隔离的未解决 P0/P1，不得开始任何健康数据写入测试。只允许做非写入的连通性/页面空状态检查，且仍需最小授权。

## 10. 用户必须确认的决策

| # | 决策 | 推荐 | 不确认的后果 |
|---:|---|---|---|
| D1 | 选择方案 A 还是 B | A，条件是通过隔离验证 | 无法确定数据库边界 |
| D2 | 测试库最终名称 | ai_health_p13_20261127_test | 可能与既有库混淆 |
| D3 | 由谁创建库/账号/授权 | 用户在 MySQL 本机执行 | 执行者需要 root/管理员凭据，超出只读边界 |
| D4 | 是否新建两个测试账号 | 是，不复用现有账号 | 可能把数据写入业务/开发库 |
| D5 | 测试凭据交接方式 | 运行期生成、仅 stdin/内存；或用户人工登录 | 密码可能进入仓库/日志/聊天 |
| D6 | Redis 是否使用 DB 15 | 是，仓库外临时配置 | 会话与现有开发 key 混用 |
| D7 | 后端运行通道 | 用户启动或单独授权当前源码构建 | 只有旧二进制，不能证明当前代码 |
| D8 | 是否授权启动/停止前后端 | 单独授权，按第 8.7 节顺序 | 无法执行运行时验收 |
| D9 | 是否授权一次性 Playwright 容器 | 是，复用 R1 工具链 | 无真实浏览器通道 |
| D10 | 是否授权整库 DROP 和账号 DROP | 是，报告完成后 | 档案无法删除，会留下测试数据 |
| D11 | 截图/证据保存位置与脱敏 | 仓库外临时目录，不含 token/HAR | 健康数据或凭据进入仓库 |
| D12 | 是否允许合成医疗史/过敏史文本 | 可留空 | 不影响核心 CRUD，但字段覆盖减少 |

## 11. 建议的 PHASE 13 执行顺序

1. 用户确认 D1–D12，并给出本阶段执行的明确授权。
2. 创建测试库、两个数据库账号、库级授权；执行第 4.4 节隔离验证。
3. 按 M1 或 M2 初始化 schema；记录表数量、seed 计数、无真实用户。
4. 用户启动后端（或单独授权构建），确认连接测试库、/healthz=200、AI=mock。
5. 启动前端 dev server，确认宿主机 /login 可访问、/api 代理生效。
6. 启动一次性 Playwright 容器，确认容器到 5173/8080 的 HTTP；失败则停止。
7. 通过注册/登录 API 创建 A/B，记录 userId；用户确认两账号可弃置并在本机分别登录。
8. 浏览器空状态与响应式检查（无写入）。
9. A/B 档案创建、更新、隔离检查；截图与响应记录。
10. API 准备 A 12 条、B 3 条记录；浏览器验证列表/分页/详情/编辑/删除。
11. 趋势 11 指标 × day/week/month；记录点数和边界。
12. 跨账号 GET/PUT/DELETE 记录隔离检查；确认失败且数据不变。
13. 错误/空/未认证/重复档案检查；记录实际状态码和文案。
14. 通过 API 删除所有本阶段记录并复核；退出登录。
15. 停止前端/后端，删除 Playwright 容器；按授权 DROP 测试库/账号；清理临时配置和证据目录。
16. 写 PHASE 13 报告，记录 Git 前后、未验证项、P0/P1、是否 PASS/CONDITIONAL/BLOCKED。

## 12. 尚未验证事项

- 测试库创建、账号授权、库级隔离、SHOW GRANTS/SHOW DATABASES 行为。
- 6 个 up migration 在本地 MySQL80 的实际执行结果、表数量、CHECK/生成列/外键兼容性。
- 两个新账号注册、登录、默认角色、userId 独立性。
- 两个现有账号是否专用/可弃置/位于哪个库。
- 当前源码后端能否启动；旧 api.exe 与当前源码的差异。
- /healthz 与 Redis DB15 的实际行为。
- 前端 Vite dev server 的 host 绑定、容器访问、代理、CORS。
- Playwright 容器到 5173/8080 的 IPv4/IPv6 HTTP 连通性。
- 浏览器健康档案空状态、创建、更新、记录 CRUD、趋势、分页、响应式。
- 跨账号 API 的实际状态码（预期 404/业务不存在；未运行时确认）。
- 健康档案 40002 空档案错误与前端 getProfile 的 message 匹配是否在当前构建中成立。
- 测试记录删除后详情/列表的实际行为。
- 测试库 DROP、账号 DROP、Redis DB15 残留清理。
- 既有项目级 P1 是否影响 PHASE 13 范围（当前判断为不直接影响健康 CRUD，但不能整体 PASS）。

## 13. 风险与对策

| 风险 | 等级 | 对策 |
|---|---|---|
| DSN 误指 ai_health | P1（环境） | 应用账号无业务库权限；启动前 SELECT DATABASE()；库名带 _test；不继承旧 shell 变量 |
| 复用现有账号导致业务库写入 | P1 | 禁止复用；只在新测试库注册两个新账号 |
| 测试 JWT Secret 与业务相同 | P1 | 独立随机 Secret ≥32 字节；不复用 Compose 默认值 |
| Redis DB0 会话混用 | P2 | 临时配置 DB15；唯一账号名；不 FLUSHALL |
| 健康档案无法删除 | P1（数据处置） | 只使用可弃置账号；整库 DROP；不 SQL 删行 |
| 误删非本阶段记录 | P1 | 唯一 remark + manifest + 当前 userId 核对；只删清单 ID |
| 旧二进制冒充当前代码 | P1（证据） | 禁止；必须当前源码构建或用户明确接受旧版本降级结论 |
| 容器无法访问宿主机 | P1（环境） | 先探测 IPv6/IPv4；失败即 BLOCKED；不改防火墙/不绕过 |
| 浏览器直接访问 8080 触发 CORS | P2 | 只访问 5173，API 走 Vite 代理 |
| 截图/HAR 泄露 token 或健康数据 | P1（隐私） | 不保存 HAR/trace；截图只含合成数据；证据放仓库外 |
| 迁移手工执行漏步 | P1 | 固定文件名顺序；每步失败即停；核对 19 表/关键表 |
| 测试数据残留 | P2 | 整库 DROP；报告记录残留；不谎称已清理 |
| 旧项目 P1 被误认为已关闭 | P2（治理） | 报告单独列出；PHASE 13 只对健康范围给结论 |

## 14. 本阶段实际发生的文件和环境变化

- 新增文件：docs/phase13-environment-isolation-plan-report-2026-11-27.md（本报告）。
- 修改文件：无。
- 删除文件：无。
- 数据库：未创建/删除/修改；未连接。
- 账号/权限：未创建/修改。
- 服务：未启动/停止 MySQL、Redis、后端、前端、RAG。
- Docker：未创建/删除容器；未拉取镜像；未修改卷/网络；仅只读 inspect。
- 依赖：未安装/升级。
- Git：未执行写操作。
- 临时文件：未创建。

## 15. Git 前后对照

### 15.1 执行前

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- status 行数：7074
- tracked modified：54
- untracked：7020
- 目标报告：不存在

### 15.2 执行后

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- status 行数：7075
- tracked modified：54
- untracked：7021
- 状态摘要：不作为证据；同一工作区在不同采集方式下摘要不同，以上述计数和路径清单为准
- 新增：docs/phase13-environment-isolation-plan-report-2026-11-27.md
- 其他变化：仅新增本报告；未发现其他变化

## 16. 后续阶段建议

### 16.1 必须完成（阻塞 PHASE 13）

1. 用户确认 D1–D12，特别是方案 A、测试库名、账号创建方式、后端运行通道和整库丢弃授权。
2. 创建并验证独立测试库/账号权限；未通过不得启动后端。
3. 解决后端当前源码运行通道；旧二进制不得作为当前证据。
4. 验证 /healthz、前端入口、容器到宿主机 HTTP。
5. 完成两个新账号的创建、可弃置确认、本机登录和 userId 记录。

### 16.2 建议完成（提高证据质量）

1. 用 M1（migrate CLI）替代 M2 手工执行，保留 schema_migrations 语义；若不可行，明确 M2 限制。
2. 使用 Redis DB15 和独立 JWT Secret，隔离会话。
3. 用 Playwright 双 BrowserContext，避免 A/B 会话串扰。
4. 保存脱敏截图和 API 断言摘要；不保存 HAR/trace。
5. 在 PHASE 13 报告中列出实际错误码、空状态文案、响应式断点和趋势点数。

### 16.3 可选增强（不阻塞）

1. 增加健康页面 Playwright 脚本到仓库测试体系（需要新授权、依赖变更和 package.json 修改，本阶段不允许）。
2. 增加前端 lint/vitest 运行器（当前 package.json 有 lint 脚本但无 eslint 依赖；属于工程治理，不是 PHASE 13 必需）。
3. 为测试数据 manifest 增加自动化清理校验；仍只通过业务 API/整库处置。
4. 评估方案 B 的独立 MySQL 容器作为未来跨项目测试基线；当前不启动。

### 16.4 明确不启动

- 不自动创建测试库/账号。
- 不自动执行 Migration/Seed。
- 不自动启动服务。
- 不自动进入测试环境准备或 PHASE 13 运行时验收。
- 不解除 PHASE 8E BLOCKED。
- 不开始 PHASE 14。

---

**最终结论：CONDITIONAL DESIGN READY。** 方案 A 是推荐路径，但只有在独立测试库、库级最小权限账号、两个一次性账号、当前源码后端、/healthz、前端入口和容器到宿主机连接全部验证后，PHASE 13 才能开始真实健康数据写入测试。当前环境仍是 **BLOCKED**，本报告不构成执行授权。
