# PHASE 13-ENV-PREP-R3 报告 — MySQL 凭据恢复与只读准入复核

- 阶段：PHASE 13-ENV-PREP-R3
- 日期：2026-11-27
- 执行时间：2026-11-27 12:45–13:30（Asia/Shanghai）
- 前置报告：docs/phase13-env-prep-r2-report-2026-11-27.md
- 最终结论：PASS
- 结论范围：仅限 R3 原定的 MySQL 只读复核 G1、G2、G3、G4、G12；不包含 Migration、Seed、后端、前端、Playwright 或 PHASE 13
- 凭据处理：用户提供的仓库外临时凭据文件在 ACL 收紧后读取，使用后已删除；未输出口令、哈希或完整 DSN

## 1. 执行授权和实际范围

### 1.1 授权依据

用户在本会话中明确授权 PHASE 13-ENV-PREP-R3 执行，范围限于：

- 读取用户明确提供的仓库外临时凭据文件；
- 使用两个专用账号连接本机 MySQL；
- 执行 R3 Prompt 指定的只读 SQL；
- 验证 G1、G2、G3、G4、G12；
- 安全清理凭据文件并检查残留；
- 创建并更新本报告。

### 1.2 实际执行范围

本轮实际执行了：

- Git 状态只读采集；
- MySQL80 服务、3306 监听、Redis DB1、8080、5173、Docker 运行容器数量等只读基线检查；
- 用户指定目录 D:\GoLand_workspace\Projects\Temp 中 aihealth_p13_mysql_credentials.json 的存在性、大小、时间戳和 ACL 检查；
- ACL 收紧后读取凭据 JSON，使用 MYSQL_PWD 环境变量分别登录 aihealth_p13_migrate 与 aihealth_p13_app；
- 对两个账号执行 CURRENT_USER、DATABASE、VERSION、测试库表数、SHOW GRANTS；
- 对两个账号分别对 ai_health、ai_health_dev、ai_health_test 执行最小的 USE 拒绝探测；
- 删除凭据文件并检查残留；
- 更新本报告。

本轮没有执行 DDL、DML、Migration、Seed，没有启动或停止任何服务，没有创建容器，没有读写 Redis key，没有执行 Git 写操作。

### 1.3 禁止项遵守情况

- 未修改、重置或创建 MySQL 账号、数据库、表、数据或授权。
- 未使用 root 或其他管理员账号。
- 未访问、读取或枚举业务库表数据；业务库仅执行 USE 拒绝探测，且全部被拒绝。
- 未启动后端、前端、Docker 容器或 Playwright。
- 未执行 Go 构建、测试、下载或运行。
- 未执行 Redis 写命令。
- 未修改 Redis、防火墙、Clash、WSL、Docker 或系统配置。
- 未修改项目代码、配置、Migration 或依赖。
- 未执行 Git 写操作。
- 未清理任何既有 dirty/untracked 文件或目录。
- 未在输出、报告、日志或命令行参数中显示口令、JWT Secret、API Key 或完整 DSN。

## 2. 凭据准备与登录结果

### 2.1 凭据文件状态变化

凭据文件 aihealth_p13_mysql_credentials.json 位于 D:\GoLand_workspace\Projects\Temp：

- 2026-11-27T13:00:03：初次检查为 0 字节；
- 2026-11-27T13:05:32：351 字节，ACL 仍继承宽权限；按 R3 规则未读取；
- 13:10：用户收紧 ACL 后复核通过，读取旧文件；两个账号使用该文件登录均返回 ERROR 1045；旧文件于 13:12 删除；
- 2026-11-27T13:26:53：用户重新创建凭据文件，403 字节；
- 13:27：复核发现新文件仍继承宽 ACL，未读取；
- 13:28：用户再次收紧 ACL；复核通过，ACL 仅 LAPTOP-1NH84AIQ\32951 FullControl，INHERITED=False；
- 13:29：读取新文件并完成两个账号的只读验证；
- 13:29 左右：删除该 403 字节凭据文件，残留检查为 0。

### 2.2 登录与身份

- migrate 账号：CURRENT_USER() = aihealth_p13_migrate@127.0.0.1；DATABASE() = ai_health_p13_20261127_test；VERSION() = 8.0.45；退出码 0。
- app 账号：CURRENT_USER() = aihealth_p13_app@127.0.0.1；DATABASE() = ai_health_p13_20261127_test；VERSION() = 8.0.45；退出码 0。

两个账号均使用文件中的独立凭据成功登录，且实际账号、host、目标数据库与 R3 目标一致。先前旧凭据的 ERROR 1045 已不再复现；其历史记录保留在本报告和第 11 节的状态说明中，不用于当前 PASS 结论。

口令通过 MYSQL_PWD 环境变量传递，未使用 -p 命令行参数，未创建临时口令文件；执行后确认 MYSQL_PWD 未残留。

## 3. G1：数据库存在与身份

**状态：PASS**

证据：

- migrate：CURRENT_USER() = aihealth_p13_migrate@127.0.0.1；DATABASE() = ai_health_p13_20261127_test；VERSION() = 8.0.45。
- app：CURRENT_USER() = aihealth_p13_app@127.0.0.1；DATABASE() = ai_health_p13_20261127_test；VERSION() = 8.0.45。
- 测试库 BASE TABLE 数量：migrate 查询结果为 0；app 查询结果为 0。
- 数据库存在、连接目标正确、当前库为专用测试库、表数量为 0，均获得实时证据。

查询使用：

- SELECT CURRENT_USER(), DATABASE(), VERSION();
- SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE';

## 4. G2：账号存在与登录

**状态：PASS**

证据：

- aihealth_p13_migrate@127.0.0.1 登录成功，退出码 0；
- aihealth_p13_app@127.0.0.1 登录成功，退出码 0；
- 两个账号的 CURRENT_USER() 均返回预期账号和预期 host；
- 两个账号均能连接到 ai_health_p13_20261127_test；
- 没有使用 root 或其他管理员账号替代验证；
- 没有尝试弱口令、默认口令或其他账号。

## 5. G3：业务库隔离

**状态：PASS**

对两个账号分别执行 USE ai_health、USE ai_health_dev、USE ai_health_test，六次探测均被拒绝，退出码均为 1，错误均为 ERROR 1044 (42000)：

- migrate → ai_health：ERROR 1044 (42000) at line 1: Access denied for user 'aihealth_p13_migrate'@'127.0.0.1' to database 'ai_health'
- migrate → ai_health_dev：ERROR 1044 (42000) at line 1: Access denied for user 'aihealth_p13_migrate'@'127.0.0.1' to database 'ai_health_dev'
- migrate → ai_health_test：ERROR 1044 (42000) at line 1: Access denied for user 'aihealth_p13_migrate'@'127.0.0.1' to database 'ai_health_test'
- app → ai_health：ERROR 1044 (42000) at line 1: Access denied for user 'aihealth_p13_app'@'127.0.0.1' to database 'ai_health'
- app → ai_health_dev：ERROR 1044 (42000) at line 1: Access denied for user 'aihealth_p13_app'@'127.0.0.1' to database 'ai_health_dev'
- app → ai_health_test：ERROR 1044 (42000) at line 1: Access denied for user 'aihealth_p13_app'@'127.0.0.1' to database 'ai_health_test'

业务库仅执行 USE 探测，未读取、未写入、未枚举任何业务表。

## 6. G4：最小权限

**状态：PASS**

### 6.1 migrate 账号

SHOW GRANTS 返回两行：

- GRANT USAGE ON *.* TO aihealth_p13_migrate@127.0.0.1
- GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, REFERENCES, INDEX, ALTER ON ai_health_p13_20261127_test.* TO aihealth_p13_migrate@127.0.0.1

判断：

- 仅对专用测试库授予 SELECT、INSERT、UPDATE、DELETE、CREATE、REFERENCES、INDEX、ALTER；
- 全局仅有 USAGE 登录占位，不是管理权限；
- 输出中未出现 GRANT OPTION、SUPER、PROCESS、RELOAD、SHUTDOWN、FILE；
- 未出现 DROP、CREATE USER、CREATE ROLE 或其他业务库权限。

### 6.2 app 账号

SHOW GRANTS 返回两行：

- GRANT USAGE ON *.* TO aihealth_p13_app@127.0.0.1
- GRANT SELECT, INSERT, UPDATE, DELETE ON ai_health_p13_20261127_test.* TO aihealth_p13_app@127.0.0.1

判断：

- 仅对专用测试库授予 SELECT、INSERT、UPDATE、DELETE；
- 未授予 CREATE、ALTER、INDEX、REFERENCES、DROP 或其他 DDL 权限；
- 全局仅有 USAGE 登录占位，不是管理权限；
- 输出中未出现 GRANT OPTION、SUPER、PROCESS、RELOAD、SHUTDOWN、FILE；
- 未出现其他业务库权限。

## 7. G12：隔离边界

**状态：PASS**

本轮可确认的边界事实：

- 两个账号实际登录身份均为 @127.0.0.1，目标库均为 ai_health_p13_20261127_test；
- 测试库 BASE TABLE 数量为 0，未发现测试用户、健康档案、健康记录或其他业务数据；
- 六个业务库 USE 探测全部 ERROR 1044，未访问任何业务表；
- 全程仅执行 SELECT、SHOW GRANTS、USE 拒绝探测；未执行 INSERT、UPDATE、DELETE、DDL、Migration 或 Seed；
- 未创建测试用户、健康档案或健康记录；
- Redis 仅对 DB1 执行 PING 和 DBSIZE，未读取 key 名/值，未写 Redis；
- 未启动后端、前端、Docker 容器或 Playwright；
- 8080、5173 无监听；
- Docker 运行中容器为 0；
- 凭据文件已删除；%TEMP% 与 D:\GoLand_workspace\Projects\Temp 均无 aihealth_p13* 残留；
- 未发现凭据泄露。

不能由 R3 证明、需留给后续阶段的事项：

- Schema 初始化（Migration）；
- 表结构、schema_migrations、关键表是否存在；
- 后端 healthz、前端 5173、API 代理、Playwright 连通性；
- 登录、健康档案/健康记录 CRUD 验收。

这些均不属于 R3 的 G1、G2、G3、G4、G12 范围，当前不标记为 PASS。

## 8. 凭据清理

- 13:12 删除旧凭据文件 351 字节；EXISTS_AFTER=False；
- 13:29 删除新凭据文件 403 字节；EXISTS_AFTER=False；
- D:\GoLand_workspace\Projects\Temp 下 aihealth_p13* 残留：0；
- %TEMP% 下 aihealth_p13* 残留：0；
- 未创建仓库内临时凭据文件；
- 未复制口令或完整 DSN 到其他位置；
- MYSQL_PWD 在每次命令后清除，执行后检查为未设置；
- 未删除任何其他文件。

## 9. 只读环境基线

- MySQL80 服务：Running；
- 3306 端口监听：1 个监听项；
- Redis DB1：PING=PONG，DBSIZE=0；
- 8080、5173 监听：均为 0；
- Docker 运行中容器：0；
- 凭据文件：已删除；
- %TEMP% 下 aihealth_p13* 残留：0。

## 10. Git 前后基线

### 10.1 执行前

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- git status --porcelain -uall：7082 行
- tracked modified：54
- untracked：7028
- 完整状态 SHA-256：DA93E8F8573F1D48F0829DDAEF5BFC9448B6F04CFE82FB86D09CF7C522AA685B
- 折叠状态 git status --porcelain：200 行
- 折叠状态中 tracked modified：54
- 折叠状态中 untracked：146
- 折叠状态 SHA-256：5CB6D4250D6560E90CB909270A64C11D5BA710DE78B93C5ACBCDF2CCA305A9C4

### 10.2 本报告写入后

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4（未变化）
- git status --porcelain -uall：7083 行
- tracked modified：54
- untracked：7029
- 完整状态 SHA-256：BE0DFB58DCC348733400A5F8D1BB8F7C819DA1008B5674AA7D9257317B54EBFE（沿用本阶段 13:06 报告写入后值）
- 折叠状态 git status --porcelain：201 行
- 折叠状态中 tracked modified：54
- 折叠状态中 untracked：147
- 折叠状态 SHA-256：05A152E97BC57748E4DE8DB6EA8FE9213B8E85A21B2E5C6E7D3C6D2F68376121（沿用本阶段 13:06 报告写入后值）

13:29 复核时仍为 7083 行（54 tracked modified + 7029 untracked），HEAD 未变化。除本报告外，未修改任何项目文件；既有 dirty/untracked 文件均保留。

## 11. 未执行或超出 R3 范围的事项

- 未执行 Migration 或 Seed（不在 R3 范围）。
- 未创建测试用户、健康档案或健康记录。
- 未启动后端、前端、Docker 容器或 Playwright。
- 未验证 healthz、5173、/api 代理或 Playwright 容器网络。
- 未执行 Go 构建、测试或依赖安装。
- 未执行 Redis 写操作。
- 未修改项目代码、配置、Migration、依赖、防火墙、Docker、WSL 或系统设置。
- 未执行 Git 写操作。
- 未解除 PHASE 8E 的 BLOCKED 状态。

这些事项必须由后续阶段单独授权，不能因本报告 PASS 而自动视为完成。

## 12. 最终准入表

| 门槛 | 状态 | 说明 |
|---|---|---|
| G1 MySQL 测试库 | PASS | 两个账号均连接到 ai_health_p13_20261127_test，测试库 BASE TABLE 数为 0 |
| G2 MySQL 账号 | PASS | 两个 @127.0.0.1 账号均成功登录，CURRENT_USER 与预期一致 |
| G3 数据库隔离 | PASS | 两个账号对 ai_health、ai_health_dev、ai_health_test 的 6 次 USE 探测全部 ERROR 1044 |
| G4 最小权限 | PASS | 两个账号仅具测试库级预期权限，全局仅 USAGE，无 GRANT OPTION 或管理权限 |
| G12 隔离边界 | PASS | 仅只读 SQL，无业务库访问、无写入、无测试数据、凭据已清理 |

最终结论：**PASS**

说明：本 PASS 仅针对 PHASE 13-ENV-PREP-R3 的 MySQL 凭据恢复与只读复核范围。它不表示 Schema 已初始化、后端可启动、前端可访问、Playwright 可连通或 PHASE 13 已具备开始条件；这些事项仍须按后续阶段单独授权和验证。

## 13. 阶段结论

PHASE 13-ENV-PREP-R3 原定的 G1、G2、G3、G4、G12 已全部取得实时证据并判定 PASS：

- 两个专用账号均成功登录；
- 当前数据库为 ai_health_p13_20261127_test；
- 测试库 BASE TABLE 数为 0；
- 三个业务库对两个账号均返回 ERROR 1044；
- SHOW GRANTS 符合最小权限设计；
- 未发生业务数据访问、写入、DDL、Migration、Seed、Redis 写或 Git 写；
- 凭据文件已删除，无残留。

本阶段到此停止，不自动进入 Migration、后端启动、前端启动、Playwright 或 PHASE 13。PHASE 8E 继续保持 BLOCKED。
