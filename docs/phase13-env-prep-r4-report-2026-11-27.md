# PHASE 13-ENV-PREP-R4 报告 — Schema 初始化通道与后端运行准入只读审查

- 阶段：PHASE 13-ENV-PREP-R4
- 执行日期：2026-11-27（Asia/Shanghai）
- 项目目录：D:\GoLand_workspace\Projects\ai_health
- 报告路径：docs/phase13-env-prep-r4-report-2026-11-27.md
- 阶段性质：只读审查；不执行 Migration/Seed/SQL，不启动后端、前端、容器，不进行 Git 写操作
- 总体结论：BLOCKED（R4 静态审查已完成；PHASE 13 环境准入仍不成立）

---

## 1. 阶段结论摘要

| 审查方向 | 结论 | 说明 |
|---|---|---|
| 六个 Migration 静态安全性 | PASS | 未发现 DROP/TRUNCATE/DELETE/UPDATE/跨库/触发器/视图/存储过程；仅 CREATE TABLE、ALTER TABLE 和 Seed INSERT |
| migrate 账号权限覆盖 | PASS（静态） | 现有测试库级权限覆盖六个 up Migration 的 DDL/DML 需求；无 DROP/全局权限需求 |
| Seed 数据范围 | PASS（静态） | 仅角色、菜单、role_menu 和运动基础数据；不插入用户、健康档案或健康记录 |
| Schema 初始化执行通道 | CONDITIONAL PASS | M1 不可用（migrate CLI 不存在）；M2 手工执行路径可行，但必须取得用户单独明确授权 |
| MySQL 测试库身份与隔离 | PASS（复用 R3） | R3 已实测库名、账号身份、业务库拒绝和 grants；本阶段按冻结基线不重复连接 |
| Redis DB1 隔离 | PASS（复用 R2/R3 + R4 只读抽查） | DB1 PING=PONG、DBSIZE=0；R4 未写 Redis |
| 后端当前源码构建/运行通道 | BLOCKED | 无当前源码二进制、无合法构建通道；PHASE 8E 仍 BLOCKED，旧二进制禁止使用 |
| 后端 healthz | NOT VERIFIED | 后端未启动；healthz 仅检查 Redis，不检查 MySQL |
| 前端 5173 与 /api 代理 | CONDITIONAL PASS（静态）/ NOT VERIFIED（运行时） | Vite 配置和路由存在；未启动前端，代理未实测 |
| Playwright 容器到宿主机 | NOT VERIFIED / BLOCKED | R1 已有容器与浏览器运行证据；但 5173/8080 宿主服务未运行，容器网络路径未验证 |
| PHASE 13 准入 | BLOCKED | 后端无合法当前源码运行通道，Schema 尚未初始化，前端/Playwright 运行时未验证 |

结论边界：本报告中的 PASS 仅表示静态证据充分或复用既有实测证据，不等于 Migration 已执行、后端已运行或 PHASE 13 已验收。所有运行时项均明确标注为 NOT VERIFIED 或 BLOCKED。

---

## 2. 授权、范围与边界

### 2.1 授权

用户在本阶段开始前通过会话问答明确批准执行 PHASE 13-ENV-PREP-R4 的只读审查。本报告只覆盖该批准范围内的工作。

### 2.2 允许

- 读取 Git 状态、项目配置、Migration、后端入口、前端配置和既有报告。
- 只读检查端口、Docker 资产和 Redis/MySQL 服务状态。
- 新增本报告文件。

### 2.3 未授权且未执行

- MySQL 连接及任何 SQL。
- Migration、Seed、DDL、DML。
- 数据库、表、账号、权限的任何修改。
- Redis 写操作。
- 后端、前端或 Playwright 启动。
- Go 下载依赖、编译、测试。
- Docker build、run、exec、Compose。
- DeepSeek 或其他真实 API 调用。
- 创建测试用户或健康数据。
- Git add/commit/checkout/reset/stash/clean/merge/rebase/worktree 等写操作。
- 修改项目源码、配置、Migration、文档、依赖或系统网络配置。

### 2.4 停止条件触发情况

本阶段发现并据实报告的停止条件：

- 后端运行必须绕过 PHASE 8E BLOCKED 限制：当前没有不绕过该限制的合法构建/运行通道，相关检查到此停止。
- Migration 执行需要额外工具：migrate CLI 不存在，M2 需要用户单独批准；本阶段不下载、不安装、不执行。
- 未发现 Migration 影响目标库以外、未发现未授权破坏性操作、未发现需要读取敏感凭据才能完成检查、未发现检查操作影响既有 dirty/untracked 文件。

---

## 3. 检查范围

1. Git branch、HEAD、完整 git status --porcelain -uall 统计与开始/结束状态。
2. backend/migrations 六个 up Migration 的静态审查。
3. migrate/app 账号权限与六个 Migration 的覆盖矩阵。
4. Migration 执行顺序、失败停止策略和初始化后验证标准。
5. 后端源码、Go module、Dockerfile、Compose、配置加载、MySQL/Redis/JWT/AI Mock、healthz。
6. 前端 Vite、5173、/api 代理、登录路由和启动依赖。
7. Playwright 固定镜像、既有 R1 运行证据、仓库内测试入口和容器到宿主机网络路径。
8. MySQL、Redis、Docker、端口等只读环境状态。
9. 准入门槛矩阵、风险和下一阶段最小工作范围。

证据复用：MySQL 测试库身份、账号最小权限和业务库隔离引用 docs/phase13-env-prep-r3-report-2026-11-27.md（该报告结论 PASS）；Redis DB1 与启动顺序引用 docs/phase13-isolation-prep-report-2026-11-27.md，网络边界整改引用 docs/phase13-r1-redis-network-remediation-report-2026-11-27.md；Playwright 运行时引用 docs/phase13-tooling-r1-playwright-runtime-report-2026-11-27.md；Schema/后端静态事实引用 docs/phase13-env-prep-r2-report-2026-11-27.md。本阶段未重新连接 MySQL；仅对 Redis DB1 做 PING/DBSIZE 只读抽查。

---

## 4. Git 基线与结束状态

### 4.1 开始状态

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain -uall | 7083 行 |
| tracked modified | 54 |
| untracked | 7029 |
| 折叠 git status --porcelain | 201 行 |
| 完整 status SHA-256 | BE0DFB58DCC348733400A5F8D1BB8F7C819DA1008B5674AA7D9257317B54EBFE |
| 折叠 status SHA-256 | 05A152E97BC57748E4DE8DB6EA8FE9213B8E85A21B2E5C6E7D3C6D2F68376121 |
| 本报告写入前 | 不存在（REPORT_EXISTS=False） |

说明：开始状态已存在 54 个 tracked modified 和 7029 个 untracked；这些均早于本阶段，不属于本阶段改动。本阶段未清理、覆盖、移动或整理任何既有 dirty/untracked 文件。

统计方法：git status --porcelain -uall 的输出按 LF 规范化、去掉末尾换行后以 LF 连接，按 UTF-8 计算 SHA-256；折叠统计使用 git status --porcelain（默认折叠未跟踪目录）按同一方法计算。

### 4.2 结束状态

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain -uall | 7084 行 |
| tracked modified | 54 |
| untracked | 7030 |
| 折叠 git status --porcelain | 202 行 |
| 完整 status SHA-256 | 1B77AF0A435864C23127B2B6914CC8000679F52B9470BF251DBD3021DC4C1ACA |
| 折叠 status SHA-256 | 12E986426BF4E2AB166970C23C14C1940A3CF88BAEDD8C2F81BA4E678283C7CF |
| 本阶段新增文件 | 仅本报告 |

HEAD 与分支未变化；tracked modified 数量未变化；相对开始状态仅新增本报告一个 untracked 文件。未执行任何 Git 写操作。

---

## 5. 六个 Migration 逐文件审查

### 5.1 文件清单与完整性

目录：backend/migrations

| 序号 | 文件 | 大小（B） | 行数 | SHA-256 | LastWrite（Asia/Shanghai） |
|---:|---|---:|---:|---|---|
| 000001 | 000001_init.up.sql | 17,417 | 283 | 760E480A588F4287557A87AEAAAA15044CEF925FB7E083425FB13D8637467F90 | 2026-11-21T20:15:36 |
| 000002 | 000002_seed.up.sql | 5,973 | 73 | D7D253C1578CE90BD0B357182293AE492653C924F1A4310E3BD762685A854695 | 2026-11-21T20:15:36 |
| 000003 | 000003_rbac_permissions.up.sql | 1,230 | 20 | 8C14E438666ECB5B9F181E7FCE29967492542D17AFA7806AF04DC1A6986F90BD | 2026-11-21T22:04:23 |
| 000004 | 000004_sport_recommendation.up.sql | 3,533 | 49 | 95B762890C71CD8E6823F4D92030811504899874FB370A33DD28520CA4F42572 | 2026-11-22T08:53:19 |
| 000005 | 000005_knowledge_base.up.sql | 8,705 | 109 | 8F5652701B14FD4F8E0CA3F97FF4D0788C8EBA7E597BAB6189BFDC3F365896FF | 2026-11-22T11:54:42 |
| 000006 | 000006_sport_recommendation_draft.up.sql | 1,563 | 33 | 15B0BCD4953561E99EB52031451F82E8E7D5977258476953B6CE1D42C64B08E6 | 2026-11-24T23:17:48 |

六个 down Migration 同时存在，但本阶段不执行 down，也不修改任何 Migration。

### 5.2 锚定语句扫描结果

对六个 up 文件按行首/语句首锚定扫描，结果：

| 检查项 | 000001 | 000002 | 000003 | 000004 | 000005 | 000006 | 合计 |
|---|---:|---:|---:|---:|---:|---:|---:|
| DELETE 语句 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| UPDATE 语句 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| DROP | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| TRUNCATE | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| USE | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| CREATE DATABASE | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| GRANT/REVOKE | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| CREATE TRIGGER | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| CREATE VIEW | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| PROCEDURE | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| FUNCTION | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| CREATE TABLE | 13 | 0 | 0 | 2 | 3 | 1 | 19 |
| ALTER TABLE | 0 | 0 | 0 | 0 | 0 | 1 | 1 |
| INSERT INTO | 0 | 8 | 3 | 0 | 0 | 0 | 11 |

此前宽泛正则命中的 delete/update 仅来自外键 ON DELETE/ON UPDATE 或列名，不是 DML 语句。六个 up 文件中没有跨库访问或非目标数据库操作。

### 5.3 逐文件分析

#### 000001_init.up.sql

- 语句：13 个 CREATE TABLE，无 DML、无 DROP/TRUNCATE、无触发器/视图/存储过程。
- 表：sys_user、sys_oauth_identity、sys_role、sys_menu、sys_user_role、sys_role_menu、health_profile、health_record、sport_type、sport_info、sport_disease_detail、ai_conversation、ai_message。
- 含 12 个外键、utf8mb4_0900_ai_ci、DATETIME(3)。
- 第 3 行注释明确执行时 DSN 需要 multiStatements=true（针对驱动路径；M2 使用 MySQL CLI 时按 CLI 多语句方式执行）。
- 风险：创建顺序和外键依赖必须按文件内顺序执行；无破坏性语句。

#### 000002_seed.up.sql

- 语句：8 个 INSERT INTO，仅 Seed 数据。
- 目标表：sys_role、sys_menu、sys_role_menu、sport_type、sport_info、sport_disease_detail。
- 静态可见内容：3 个角色（含 super_admin/admin/user 语义）、17 个基础菜单（id 1–17）及 role_menu、5 个 sport_type、5 条 sport_info、4 条 sport_disease_detail。
- 不插入 sys_user、health_profile、health_record，不含真实用户或健康数据。
- 风险：显式 id、非幂等；部分失败后重跑可能主键冲突。必须失败停止，不得清表重试。

#### 000003_rbac_permissions.up.sql

- 语句：3 个 INSERT INTO（sys_menu、sys_role_menu）。
- 内容：新增 6 个权限菜单（id 18–23，role/menu 的 create、update、delete），并绑定角色 1 和 2 的 role_menu。
- 依赖 000002 的 sys_menu 与 sys_role 基础数据。
- 风险：同 000002，非幂等；无破坏性语句。

#### 000004_sport_recommendation.up.sql

- 语句：2 个 CREATE TABLE：sport_user_config、sport_recommendation。
- 含 3 个外键，引用 sys_user 和 sport_user_config。
- 依赖 000001 的 sys_user；无 DML、无破坏性语句。

#### 000005_knowledge_base.up.sql

- 语句：3 个 CREATE TABLE：knowledge_document、knowledge_chunk、knowledge_index_version。
- 含 4 个外键、STORED 生成列、CHECK 约束、唯一索引。
- 版本要求：MySQL 8.0.16+（由 STORED 生成列/CHECK 约束特性决定）。R3 已实测目标库 MySQL 8.0.45。
- 无 DML、无破坏性语句。

#### 000006_sport_recommendation_draft.up.sql

- 语句：1 个 CREATE TABLE sport_recommendation_draft；1 个 ALTER TABLE sport_recommendation。
- ALTER 内容：新增 source_draft_id、唯一键 uk_sport_recommendation_source_draft、外键 fk_sport_recommendation_source_draft 引用 sport_recommendation_draft(id)，ON DELETE RESTRICT、ON UPDATE CASCADE。
- 非破坏性，但修改既有表；非幂等；必须保证 000004 已成功。

### 5.4 顺序、依赖与对象类型

- 顺序：000001 → 000002 → 000003 → 000004 → 000005 → 000006。
- 依赖：000002/000003 依赖 000001 基础表；000004 依赖 000001；000006 依赖 000004。
- 六个 up 合计创建 19 张应用表；000006 的 ALTER 不增加表数。
- 无触发器、视图、存储过程、事件、临时表或跨库对象。
- 与实体映射：19 个 entity 的 TableName 静态对应 19 张应用表；无额外 schema_migrations 实体。
- 结论：静态安全 PASS；不等于已在目标库执行成功。

---

## 6. 权限覆盖矩阵

### 6.1 冻结权限（来自 R3，本阶段未重新连接 MySQL）

| 账号 | 权限范围 | 权限 |
|---|---|---|
| aihealth_p13_migrate@127.0.0.1 | 仅 ai_health_p13_20261127_test.* | SELECT、INSERT、UPDATE、DELETE、CREATE、ALTER、INDEX、REFERENCES；全局仅 USAGE |
| aihealth_p13_app@127.0.0.1 | 仅同一测试库 | SELECT、INSERT、UPDATE、DELETE；全局仅 USAGE |

两账号均无 GRANT OPTION、SUPER、PROCESS、RELOAD、SHUTDOWN、FILE；无 DROP；app 无 CREATE/ALTER/INDEX/REFERENCES。

### 6.2 Migration 操作覆盖

| Migration 实际需要 | 所需权限 | migrate 是否具备 | app 是否具备 | 说明 |
|---|---|---|---|---|
| 创建 19 张表（含主键/索引/外键） | CREATE、REFERENCES | 是 | 否 | 表级 DDL 由 migrate 执行 |
| 000006 ALTER TABLE 加列/唯一键/外键 | ALTER、REFERENCES（INDEX 可选） | 是 | 否 | 既有表修改 |
| Seed INSERT（000002、000003） | INSERT | 是 | 是 | 实际执行者应为 migrate |
| M1 创建/读写 schema_migrations | CREATE、SELECT、INSERT、UPDATE、DELETE | 是 | 否 | 仅 M1 需要 |
| 删除表/清空表 | DROP/TRUNCATE | 否（也不需要） | 否（不需要） | 六个 up 均不包含 |
| 触发器/视图/存储过程/事件 | TRIGGER/CREATE VIEW/CREATE ROUTINE/EVENT | 否（也不需要） | 否（不需要） | 六个 up 均不包含 |
| 全局管理操作 | 全局权限 | 否（也不需要） | 否（不需要） | 仅 USAGE |

### 6.3 结论

- 六个 up Migration 的权限需求在 migrate 账号现有权限范围内，无权限缺口。
- app 账号仅 DML，不能执行 DDL；符合运行账号最小权限的分工。
- M1 迁移工具自身可能使用连接锁等行为，本阶段无法验证工具运行细节；由于 migrate CLI 不存在，M1 整体为 BLOCKED/NOT VERIFIED。
- 本阶段未扩大、修改或重新授予任何权限。

---

## 7. Migration 执行方案（书面方案，未执行）

### 7.1 允许范围

1. 仅目标数据库 ai_health_p13_20261127_test。
2. 仅按顺序执行六个 up Migration：000001、000002、000003、000004、000005、000006。
3. 不执行任何 down Migration。
4. 不执行任何业务数据库 Migration。
5. 不执行额外手工 DDL（除 M1 工具自建 schema_migrations 外）。
6. 不扩大账号权限。
7. 任何文件失败立即停止；不跳过、不补表、不执行 down、不自动重试。
8. 不通过删除数据库、清空表或重建账号解决失败。
9. 初始化前后核对数据库身份、表数量、Migration 版本和预期结构。
10. Seed 数据必须单独识别并明确批准；不能因为“Migration 文件包含 Seed”就默认可以无差别写入。

### 7.2 两条候选通道

| 通道 | 状态 | 本阶段结论 |
|---|---|---|
| M1：golang-migrate CLI | migrate CLI 不存在；无 migrate/migrate 镜像 | BLOCKED；不自动下载、不自动安装、不创建容器 |
| M2：MySQL CLI 按文件顺序执行六个 up | 工具路径存在（R3 使用过的 MySQL CLI），但必须用户单独批准 | CONDITIONAL PASS；仅形成方案，未执行 |

### 7.3 M2 执行前置条件

1. 用户对 M2 的单独明确批准，批准范围包含六个 up 文件和 Seed。
2. 安全凭据注入：migrate 账号口令不得进入命令行参数、日志、报告或 Git；优先使用 ACL 仅当前用户可读的仓库外凭据文件或进程环境变量。
3. 目标库身份复核：SELECT DATABASE()、SELECT CURRENT_USER()、SHOW GRANTS；确认库名为 ai_health_p13_20261127_test。
4. 目标库当前应用表数量为 0（R3 已为 0；执行时再次确认）。
5. 确认没有连接其他业务库，不使用 root，不使用业务账号。
6. 确认 MySQL 版本 >= 8.0.16（R3 为 8.0.45）。
7. 记录执行前表数量、字符集/排序规则、SQL mode。
8. 逐文件执行，任何一个文件失败立即停止并保留现场；不得自动清理或重跑。

### 7.4 M2 执行顺序与检查点

| 步骤 | 文件 | 执行后检查 |
|---:|---|---|
| 1 | 000001_init.up.sql | 13 张表存在；外键创建成功；无跨库对象 |
| 2 | 000002_seed.up.sql | 角色/菜单/运动基础数据数量符合静态预期；无用户/健康数据 |
| 3 | 000003_rbac_permissions.up.sql | 新增 6 个权限菜单及 role_menu |
| 4 | 000004_sport_recommendation.up.sql | 2 张表存在；外键正确 |
| 5 | 000005_knowledge_base.up.sql | 3 张表存在；生成列/CHECK/索引创建成功 |
| 6 | 000006_sport_recommendation_draft.up.sql | 1 张表存在；sport_recommendation 新列/唯一键/外键存在 |

### 7.5 初始化后验证标准

- 表数量：M1 为 19 张应用表 + schema_migrations；M2 为 19 张应用表且无 schema_migrations。
- 关键表存在：sys_user、sys_role、sys_user_role、health_profile、health_record。
- sys_user 记录数 = 0。
- health_profile 记录数 = 0。
- health_record 记录数 = 0。
- Seed 仅包含预期角色、菜单和基础业务数据；不得出现真实用户或真实健康数据。
- 不创建测试用户、不写入健康数据。

### 7.6 失败停止策略与风险

- 000002/000003 显式 id、非幂等：中途失败后重跑可能主键冲突；必须停止并请求恢复方案，不得清表或删库。
- 000006 修改既有表：失败可能留下新列/唯一键/外键中的部分对象；必须保留现场，由用户批准恢复方式。
- M2 无 schema_migrations 版本表：后续迁移需要人工登记版本，存在版本漂移风险；必须在报告中记录已执行文件列表。
- 不执行 down；不自动修复；不在失败后扩大权限。
- 本阶段未连接 MySQL、未执行任何 SQL、未执行 Migration/Seed。

---

## 8. 后端构建与运行通道审查

### 8.1 源码与版本证据

- 入口：backend/cmd/api/main.go:28，使用 -config 参数，默认 envOr("AIH_CONFIG","configs/config.yaml")。
- 当前工作树相对 HEAD ef7859d655683f63aad939193440bad2ac6e6aa4 有 54 个 tracked modified，其中 backend 37 个文件（git diff --stat -- backend：37 files changed、3085 insertions、110 deletions），包含 main.go、config.go、router.go、app.go、ai_service.go 等。
- 最新后端源码 mtime：2026-11-26T20:29:09+08:00（如 backend/internal/dto/response/ai.go 等）。
- 当前源码没有已构建的当前版本二进制。
- 旧二进制均禁止使用：backend/.tmp/api.exe（2026-11-22T08:13:37，20,015,616 B）、api-step4.exe（2026-11-22T10:24:48，20,142,592 B）、api-step2-it.exe（2026-11-22T13:19:14，20,232,192 B）；三者均早于最新源码。
- 因此：仅凭 Git HEAD 无法证明当前脏工作树的运行版本；旧二进制也不能作为当前源码证据。

### 8.2 构建通道

| 通道 | 状态 | 结论 |
|---|---|---|
| 现有当前源码二进制 | 不存在 | 不可用 |
| Windows Go（D:\go\bin\go.exe，go1.27.4 windows/amd64） | 存在，但 PHASE 8E/R4 明确限制 | 不作为合法运行证据；不得用于绕过 8E |
| Docker build（Linux） | PHASE 8E 仍 BLOCKED；Docker build/run 未授权 | BLOCKED；不重试被拒绝的创建操作 |
| Docker Compose | deploy/docker-compose.yml 面向既有业务库/部署（root、ai_health、业务账号） | 不适用于测试库方案；未执行 |
| migrate CLI | 不存在 | M1 不可用 |
| 旧二进制 | 存在但禁止 | 不可用 |

backend/Dockerfile 为 Linux 多阶段构建：build 阶段 golang:1.27-alpine，run 阶段 alpine:3.20，非 root app UID 10001，ENTRYPOINT /app/api -config /app/configs/config.yaml。backend/go.mod：module ai_health，go 1.27.4。

结论：当前授权范围内不存在合法的当前源码构建/运行通道；后端运行通道 BLOCKED。如用户未来单独授权构建，必须另行明确构建通道、证据和限制；不得由本报告推定 Windows Go 或 Docker 构建可用。

### 8.3 启动配置审查

| 配置 | 机制 | 结论 |
|---|---|---|
| 配置文件 | -config 参数或 AIH_CONFIG | 可用仓库外 YAML；不得修改仓库配置 |
| MySQL DSN | mysql.dsn 或 AIH_MYSQL_DSN | 必须指向测试库；由 app 账号连接；不得记录完整 DSN |
| Redis 地址 | redis.addr 或 AIH_REDIS_ADDR | 可用环境变量 |
| Redis DB | 仅 redis.db YAML 字段 | 没有 AIH_REDIS_DB 环境覆盖；必须用仓库外 YAML 设置为 1 |
| JWT | jwt.secret 或 AIH_JWT_SECRET | 至少 32 字节；不得记录 Secret |
| AI Provider | ai.provider 或 AIH_AI_PROVIDER | 必须为 mock |
| AI API Key | ai.api_key / AIH_AI_API_KEY | 不配置真实 Key |
| AI 启用开关 | AIH_AI_ENABLED | mock 下无需真实外部调用 |

仓库默认 backend/configs/config.yaml 实测（不输出敏感值）：

- mysql.dsn 为空（长度 0）。
- jwt.secret 为空（长度 0）。
- redis.addr = 127.0.0.1:6379，redis.password 为空，redis.db = 0。
- ai.provider = mock，ai.api_key 为空。
- server.addr = :8080。
- cors.allow_origins 仅 http://localhost:5173。

因此仓库默认配置不能直接启动：config.Validate 会因 JWT 长度 <32 和 DSN 为空而失败。必须使用仓库外临时配置或安全注入，且不能修改仓库配置。

### 8.4 启动行为与 healthz

- config.Load 失败：Fatal。
- bootstrap.NewDB 失败：Fatal（MySQL 连接/Ping 失败直接阻止启动）。
- bootstrap.NewRedis 失败：仅 Warn，但 healthz 会因 Redis 客户端为 nil 而返回 503。
- bootstrap.New 失败：Fatal。
- backend/internal/bootstrap/db.go:20 明确不在启动时执行 AutoMigrate；normalizeDSN 强制 ParseTime=true、Loc=UTC、time_zone='+00:00'、5 秒超时。
- backend/internal/router/router.go:29-35：GET /healthz 只 Ping Redis；成功 200 {"status":"ok"}，失败 503 {"status":"degraded","redis":...}。healthz 不检查 MySQL。
- 因此即使 healthz 200，也必须在同一后端进程上单独证明 MySQL 连接和目标库身份（如日志/只读查询/连接状态），不能只用 healthz 证明数据库正确。
- bootstrap/app.go:119-128：AI 关闭或 provider=mock 时 openCallCounter 返回 nil，不启用调用计数、不写账本；非 mock 才 fail-closed。
- middleware/internal_auth.go:15-27：InternalAuth 对空 token fail-closed，内部知识路由不会匿名开放；空 internal token 不会产生匿名写风险。

### 8.5 运行通道结论

- 当前源码可静态阅读，不能静态证明可构建、可启动或 healthz 200。
- 当前授权下没有合法通道：旧二进制禁用、Windows Go 不得作为证据、Docker 8E 未解除、无 migrate CLI、Compose 不适用。
- 后端运行通道：BLOCKED；healthz：NOT VERIFIED。

---

## 9. 前端与 Playwright 审查

### 9.1 前端静态配置

- frontend/package.json scripts：dev=vite、build=vue-tsc --noEmit && vite build、preview=vite preview；依赖 Vue 3、Vite 5、axios、Element Plus、Pinia；无 Playwright 依赖。
- frontend/vite.config.ts:14-24：server.port=5173、host=true、proxy['/api'] 的 target 为 env.VITE_PROXY_TARGET || http://127.0.0.1:8080，changeOrigin=true；无 strictPort。
- frontend/src/utils/request.ts:12：baseURL=import.meta.env.VITE_API_BASE || '/api/v1'；Authorization Bearer 注入。
- frontend/src/router/index.ts:6-8：存在 /login 路由，组件 LoginView.vue；createWebHistory()。
- frontend/node_modules 已存在，node_modules/.bin/vite.cmd 存在，package-lock.json 存在，Vite 5.4.21；宿主 Node v24.14.1、npm 11.11.0。
- 静态结论：具备 npm run dev 的依赖条件，且无需安装新依赖；但本阶段未运行，运行时 NOT VERIFIED。
- 风险：host=true 绑定所有接口；无 strictPort，5173 被占用时 Vite 可能自动改用其他端口，验收必须确认实际端口为 5173，否则停止，不得擅自换端口。
- 风险：后端若仅绑定 127.0.0.1，前端 Vite 进程在宿主机内代理仍可工作；但 Playwright 容器直接访问 8080 可能不可达，见 §9.3。

### 9.2 Playwright 既有证据

- docs/phase13-tooling-r1-playwright-runtime-report-2026-11-27.md 结论 PASS：一次性容器 aihealth-p13-r1-20261127，用户 pwuser、非 privileged、默认 bridge、--shm-size=1g、无项目挂载、无 Docker socket、无端口映射、无持久卷；Node v22.20.0、npm 10.9.3；PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1 安装 playwright@1.56.1 成功；Chromium 141.0.7390.37 启动 about:blank 成功；容器已删除、镜像保留。
- 该报告也明确：未验证容器到宿主 5173/8080，未验证后端/前端。
- 固定镜像存在：mcr.microsoft.com/playwright:v1.56.1-noble，ID sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a。
- 仓库内无 Playwright 配置/测试入口：**/playwright*.{ts,js,mjs,cjs,json} = 0，*.spec.* = 0，e2e = 0；不得把 Playwright 加入项目依赖；后续如执行，应复用一次性容器 + /tmp 临时脚本，不使用 npx 或 @playwright/test。
- Docker 当前只有 1 个既有容器 114c608b3d0a（golang:1.27.4-bookworm，Exited (0)）；本阶段未创建容器。

### 9.3 容器到宿主机网络路径

- 前端 Vite host=true，候选地址 http://host.docker.internal:5173。
- 后端若 server.addr = :8080（监听所有接口），候选地址 http://host.docker.internal:8080/healthz；若仅 127.0.0.1:8080，容器经 host.docker.internal 很可能不可达，需运行时实测，不能假设。
- 本阶段未启动前端/后端/容器，不能确认 DNS 解析、IPv4/IPv6 结果、HTTP 状态码或实际连接地址；NOT VERIFIED。
- 如网络失败，后续不得修改防火墙、路由、Docker 网络，不得使用 privileged 或 host network，不得增加未经批准的容器网络配置，应停止并报告。
- Playwright 直接访问 8080 是 R1 验收要求；在解决后端绑定与宿主防火墙授权前，该项 BLOCKED。

---

## 10. 环境准入矩阵

| # | 条件 | 状态 | 证据/说明 |
|---:|---|---|---|
| 1 | 专用测试数据库身份 | PASS（复用 R3） | R3 实测 CURRENT_USER/DATABASE 正确、库存在；本阶段不重复连接 |
| 2 | 数据库隔离 | PASS（复用 R3） | 三业务库 USE 均 ERROR 1044 |
| 3 | 账号最小权限 | PASS（复用 R3） | migrate/app grants 符合要求；无全局管理权限 |
| 4 | Migration 静态安全 | PASS | 六文件无破坏性语句/跨库/触发器/视图/存储过程 |
| 5 | Migration 权限覆盖 | PASS（静态） | migrate 权限覆盖 CREATE/ALTER/REFERENCES/INSERT |
| 6 | Migration 执行通道 | BLOCKED | M1 migrate CLI 不存在；M2 未获单独批准 |
| 7 | Schema 已初始化 | NOT VERIFIED | 未执行 Migration；测试库表数仍为 0 |
| 8 | Seed 数据范围 | PASS（静态）/ NOT VERIFIED（执行） | 不插入用户/健康数据；实际未执行 |
| 9 | Redis DB1 隔离 | PASS（复用+只读抽查） | PING=PONG、DBSIZE=0；未写 Redis |
| 10 | JWT/AI Mock 配置 | CONDITIONAL PASS（静态） | 机制支持 >=32 字节 Secret 和 mock；无实际配置/启动 |
| 11 | 后端当前源码可运行 | BLOCKED | 无当前二进制、无合法构建通道；8E 仍 BLOCKED |
| 12 | healthz 200 | NOT VERIFIED | 后端未启动；healthz 仅检查 Redis |
| 13 | 前端 5173 | CONDITIONAL PASS（静态）/ NOT VERIFIED（运行时） | Vite 配置存在；未启动 |
| 14 | /api 代理到当前后端 | NOT VERIFIED | 需后端与前端同时运行 |
| 15 | Playwright 容器访问 5173/8080 | NOT VERIFIED / BLOCKED | 容器与浏览器已有 R1 证据；宿主网络路径未验证 |
| 16 | 隐私风险 | NOT VERIFIED | 静态未发现新增 P0/P1 安全问题；运行时隔离未验证，不能标记 PASS |

### 10.1 总体准入判断

- Migration 静态审查与权限覆盖：具备执行前条件。
- Schema 初始化：尚不具备执行条件，因为需要用户对 M2 的单独明确批准和安全凭据注入；M1 不可用。
- 后端运行：不具备条件，当前授权下没有合法通道。
- 前端/代理/Playwright：不具备运行时验收条件，依赖后端和网络路径。
- PHASE 13 正式运行验收：BLOCKED。

---

## 11. 风险、待决事项与需要用户决策的节点

| 编号 | 风险/待决项 | 影响 | 建议处理 |
|---|---|---|---|
| D-R4-01 | migrate CLI 不存在，无 migrate 镜像 | M1 无法执行 | 用户单独批准 M2；不自动下载/安装/拉镜像 |
| D-R4-02 | 后端无合法构建/运行通道；8E 仍 BLOCKED | healthz/前端/代理/Playwright 无法开始 | 用户提供当前源码构建产物（含版本证据）或另行授权合法构建通道；不得用旧二进制/Windows Go 绕过 |
| D-R4-03 | 仓库默认配置 JWT/DSN 为空；无 AIH_REDIS_DB | 默认配置无法启动；Redis DB 易误用 DB0 | 使用仓库外 YAML，显式 redis.db: 1、测试库 DSN、>=32 字节独立 JWT Secret、AI=mock |
| D-R4-04 | healthz 只检查 Redis，不检查 MySQL | healthz 200 不能证明 MySQL 正确 | 启动后单独验证 MySQL 连接和目标库身份；不能只看 healthz |
| D-R4-05 | 后端绑定地址与 Playwright 容器直连 8080 的冲突 | 容器测试可能失败；放宽绑定/防火墙有暴露风险 | R1 前用实际网络证据确定；任何防火墙/绑定调整需单独授权，不得自行放开 |
| D-R4-06 | Seed 非幂等，M2 无版本表 | 失败重跑可能主键冲突；后续版本漂移 | 逐文件执行、失败停止、保留现场；记录已执行文件；恢复方案另行批准 |
| D-R4-07 | 000005 依赖 MySQL >=8.0.16 | 旧版本会失败 | R3 已确认 8.0.45；执行时复核版本 |
| D-R4-08 | 当前工作树 dirty，37 个 backend tracked 修改 | HEAD 不能代表运行源码 | 启动前记录源码 HEAD/构建来源/二进制 SHA-256（如有）；或由用户提供明确版本证据 |
| D-R4-09 | 前端 host=true、无 strictPort | 可能监听所有接口/端口漂移 | 运行时确认 5173；冲突即停止，不擅自改端口 |
| D-R4-10 | Playwright 直接 8080 需后端非 loopback 绑定 | 可能触发防火墙/暴露面决策 | 由用户单独决定并授权；本阶段不修改网络配置 |
| D-R4-11 | M2 执行凭据安全注入 | 口令可能进入 argv/日志/报告 | 使用 ACL 保护的仓库外文件或安全环境变量；不在聊天/报告/Git 输出 |
| D-R4-12 | 运行时隔离尚未验证 | 不能把静态 PASS 当成 PHASE 13 通过 | 所有运行时项保持 NOT VERIFIED，待 R1 实测 |

---

## 12. 明确未执行的操作

本阶段未执行：

- MySQL 连接、任何 SQL、任何 DDL/DML。
- Migration、Seed、down Migration。
- 数据库、表、账号、权限修改。
- Redis 写操作、FLUSHDB/FLUSHALL、键名/键值读取。
- 后端、前端、Playwright 启动。
- Go 下载依赖、编译、测试。
- Docker build、run、exec、Compose。
- DeepSeek 或其他真实 API 调用。
- 创建测试用户、健康档案或健康记录。
- Git add/commit/checkout/reset/stash/clean/merge/rebase/worktree。
- 项目源码、配置、Migration、文档、依赖修改。
- 系统、Docker、WSL、网络或安全策略修改。
- 读取 .env、密码、API Key、证书或其他敏感凭据。

本阶段只进行了只读文件读取、Git 只读查询、Docker 只读查询、端口/进程只读检查和 Redis 只读 PING/DBSIZE 抽查。

---

## 13. 下一阶段最小工作范围建议

按依赖顺序，建议拆成以下最小步骤，每一步都需要用户明确授权：

1. Schema 初始化（M2）：用户明确批准 M2；提供 ACL 保护的 migrate 账号安全注入；按 §7 顺序执行六个 up；失败即停；执行后按 §7.5 验证。不得自动进入后端启动。
2. 后端当前源码运行：用户提供当前源码构建/运行通道，或单独授权合法构建；记录源码 HEAD、构建来源、二进制 SHA-256、目标库、Redis DB、AI mock 状态；使用仓库外配置；启动后验证 healthz 200 和 MySQL 实际连接。若只能通过 PHASE 8E 被拒通道，则保持 BLOCKED。
3. 前端 5173：后端 healthz 通过后，用现有依赖启动 npm run dev；确认实际端口 5173；验证 /login 和静态资源；验证 /api 到当前后端的代理；不登录、不写健康数据。
4. Playwright 连通性：前后端正常后，按 R1 方法创建一次性容器，验证 host.docker.internal:5173/login、/、8080/healthz；记录 DNS/IPv4/IPv6/状态码/实际地址；失败不改防火墙、不用 host network；清理本阶段容器。
5. 准入门槛复核：完成上述运行时证据后，重新计算 PHASE 13 准入门槛；本 R4 报告不能替代该复核。
6. 不自动进入 PHASE 13：即使上述步骤全部通过，仍需用户另行明确授权正式业务验收；测试用户注册、登录、健康档案/记录 CRUD 留待 PHASE 13。

当前最小阻塞点排序：① 后端当前源码运行通道（决定 healthz/前端/代理/Playwright 能否开始）；② M2 授权与安全凭据注入（决定 Schema 能否初始化）；③ Playwright 容器到 8080 的绑定/防火墙决策（决定容器连通性能否 PASS）。

---

## 14. 最终结论

- R4 只读审查已完成，六个 Migration 的静态安全性和 migrate 权限覆盖具备执行前条件。
- 但 Schema 尚未初始化、后端无合法当前源码运行通道、前端/代理/Playwright 运行时未验证。
- 因此 PHASE 13 环境准入结论为 BLOCKED，不是 PASS；本报告不构成 Migration、后端启动或 PHASE 13 的执行授权。
- PHASE 8E 保持 BLOCKED；本阶段未解除、未绕过、未尝试修复。
