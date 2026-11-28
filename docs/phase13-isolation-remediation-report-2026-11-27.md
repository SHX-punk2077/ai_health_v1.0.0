# PHASE 13-ISOLATION-REMEDIATION 执行报告

- 日期：2026-11-27（Asia/Shanghai）
- 阶段 Prompt：PHASE 13-ISOLATION-REMEDIATION（本会话用户消息 m00142，用户已明确批准）
- 执行者：DSH 主 Agent（lead）
- 结论：**PASS**
- 阶段边界：本报告只交付 D-1（额外 localhost 账号）与 R-2（测试账号统一弱口令）的整改证据。未执行 Migration/Seed、未删除或重建数据库、未修改 Redis、未创建测试用户、未启动后端/前端/Docker、未构建或测试 Go、未访问业务数据库内容、未读取 `.env`/JWT Secret、未修改项目代码配置、未执行 Git 写操作。PHASE 8E 仍为 BLOCKED；本阶段结束后不进入 R1。

---

## 1. 执行授权与范围

### 1.1 授权来源

用户消息 m00142（PHASE 13-ISOLATION-REMEDIATION）明确批准执行：

1. 删除两个未使用的额外账号：`aihealth_p13_migrate@localhost`、`aihealth_p13_app@localhost`。
2. 为 `aihealth_p13_migrate@127.0.0.1`、`aihealth_p13_app@127.0.0.1` 分别设置独立随机强口令。
3. 重新验证权限隔离，并输出本报告 `docs/phase13-isolation-remediation-report-2026-11-27.md`。

本阶段只整改 `docs/phase13-isolation-prep-report-2026-11-27.md` 中披露的 D-1 和 R-2；该历史报告保留为快照，未修改。

### 1.2 本阶段实际执行的操作

| 类别 | 操作 | 授权依据 |
|---|---|---|
| MySQL 账号 DDL | `DROP USER` × 2（仅 localhost 额外账号）、`ALTER USER` × 2（仅 127.0.0.1 主账号口令） | §1.1 |
| MySQL 只读验证 | `mysql.user`/`mysql.db`/`PROCESSLIST` 查询、两账号登录与 `SHOW GRANTS`、业务库访问拒绝探测、app 建表拒绝探测、测试库表数检查 | §1.1 |
| 报告 | 新增本报告文件 | §1.1 |
| Git | 只读状态检查 | §1.1 |

### 1.3 未执行（范围外/禁止项）

- 未执行 Migration、Seed、任何 DDL（除上述 DROP/ALTER USER）。
- 未删除或重建 `ai_health_p13_20261127_test`。
- 未修改 Redis（未连接、未读键、未 FLUSH）。
- 未访问或修改 `ai_health`、`ai_health_dev`、`ai_health_test` 的内容（仅做访问被拒探测）。
- 未创建测试用户、未写入任何健康数据、未启动后端/前端/Docker、未运行 Go 构建或测试。
- 未读取 `.env`、JWT Secret 或其他凭据；未修改项目代码、配置、依赖；未执行 Git 写操作。
- 未清理任何既有临时目录、缓存或 untracked 文件。

---

## 2. 执行方法与口令安全处理

### 2.1 管理连接

- 管理员操作使用本机 `root@localhost`（MySQL 8.0.45），仅会话内临时使用。
- 连接方式：在 `%TEMP%` 下创建一次性 `[client]` option 文件（`--defaults-extra-file`），口令不出现在命令行参数中；SQL 经 stdin 批量执行。
- 未使用 `-p` 参数，未把口令写入仓库文件、`.env`、项目配置、报告、聊天或日志。
- 每个一次性临时目录（`aihealth_p13_rem_<guid>`、`aihealth_p13_rem2_<guid>`）在脚本 `finally` 中递归删除，并复核 `Test-Path = False`。

### 2.2 随机强口令

- 由脚本内 `System.Security.Cryptography.RandomNumberGenerator` 现场生成，不落盘为明文、不输出。
- 长度 32，字符集为大小写字母、数字与符号（剔除引号、反斜杠、空格、`#`、`;` 等 option 文件/命令行敏感字符），并校验至少包含大写、小写、数字、符号各一类。
- 两个主账号分别独立生成，互不相同，且均不等于原统一弱口令。
- 口令仅存在于本次执行进程内存与一次性 temp option 文件中；执行结束即删除，未保留副本（见 §6、§9）。

---

## 3. 额外账号删除结果

### 3.1 删除前确认

- `mysql.user` 查询（user IN 两个目标账号名）：共 4 条记录：`aihealth_p13_app@127.0.0.1`、`aihealth_p13_migrate@127.0.0.1`、`aihealth_p13_app@localhost`、`aihealth_p13_migrate@localhost`。
- `information_schema.PROCESSLIST` 查询（USER IN 两个目标账号名）：0 行 → 两个额外 localhost 账号当时没有任何活动连接。
- 执行删除所用的管理连接 `CURRENT_USER()` = `root@localhost`，与被删账号不同。
- 复核确认：`aihealth_p13_migrate@127.0.0.1`、`aihealth_p13_app@127.0.0.1` 两个主账号存在且未被删除。

### 3.2 删除执行

- `DROP USER 'aihealth_p13_migrate'@'localhost';`
- `DROP USER 'aihealth_p13_app'@'localhost';`
- 批量执行 exit code = 0。
- 删除后 `mysql.user` 查询结果仅剩 2 条：`aihealth_p13_app@127.0.0.1`、`aihealth_p13_migrate@127.0.0.1`。**D-1 关闭。**

---

## 4. 主账号口令更新结果

| 账号 | 操作 | 结果 | 旧统一弱口令是否仍可登录 |
|---|---|---|---|
| `aihealth_p13_migrate@127.0.0.1` | `ALTER USER ... IDENTIFIED BY`（一次性随机强口令） | 成功（exit 0） | 否，ERROR 1045 |
| `aihealth_p13_app@127.0.0.1` | `ALTER USER ... IDENTIFIED BY`（一次性随机强口令） | 成功（exit 0；因 §7.2 探测方法缺陷，复核轮重新生成并二次设置，最终值仍为未记录的独立随机口令） | 否，ERROR 1045 |

- 口令值未在本报告、聊天、Git、日志、命令行参数或命令历史中输出。
- 旧统一弱口令（用户此前指定值）对两个账号的登录均返回 `ERROR 1045 (28000) ... (using password: YES)`，证明口令已失效。**R-2 关闭。**
- `root` 账号口令未在本阶段修改（不在授权范围）。

---

## 5. 权限与隔离复验（使用新口令）

### 5.1 身份与目标库

| 账号 | `SELECT DATABASE()` | `SELECT CURRENT_USER()` | 结果 |
|---|---|---|---|
| `aihealth_p13_migrate@127.0.0.1` | `ai_health_p13_20261127_test` | `aihealth_p13_migrate@127.0.0.1` | PASS |
| `aihealth_p13_app@127.0.0.1` | `ai_health_p13_20261127_test` | `aihealth_p13_app@127.0.0.1` | PASS |

### 5.2 SHOW GRANTS（脱敏，不含任何口令）

迁移账号：

```sql
GRANT USAGE ON *.* TO `aihealth_p13_migrate`@`127.0.0.1`
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, REFERENCES, INDEX, ALTER ON `ai_health_p13_20261127_test`.* TO `aihealth_p13_migrate`@`127.0.0.1`
```

应用账号：

```sql
GRANT USAGE ON *.* TO `aihealth_p13_app`@`127.0.0.1`
GRANT SELECT, INSERT, UPDATE, DELETE ON `ai_health_p13_20261127_test`.* TO `aihealth_p13_app`@`127.0.0.1`
```

结论：两个账号均只有测试库级权限，无 `GRANT OPTION`、无全局管理权限，权限集合与整改前一致（本阶段未变更授权，仅变更口令/删除额外账号）。

### 5.3 全局管理权限（mysql.user 权限位）

| 账号 | Super | Grant | Process | Reload | Shutdown | File | Create_user |
|---|---|---|---|---|---|---|---|
| `aihealth_p13_app@127.0.0.1` | N | N | N | N | N | N | N |
| `aihealth_p13_migrate@127.0.0.1` | N | N | N | N | N | N | N |

### 5.4 测试库级权限位（mysql.db）

| 账号 | Select | Insert | Update | Delete | Create | Alter | Index | References | Drop |
|---|---|---|---|---|---|---|---|---|---|
| `aihealth_p13_app@127.0.0.1` | Y | Y | Y | Y | N | N | N | N | N |
| `aihealth_p13_migrate@127.0.0.1` | Y | Y | Y | Y | Y | Y | Y | Y | N |

### 5.5 业务库访问拒绝

| 账号 | `ai_health` | `ai_health_dev` | `ai_health_test` |
|---|---|---|---|
| migrate | ERROR 1044 | ERROR 1044 | ERROR 1044 |
| app | ERROR 1044 | ERROR 1044 | ERROR 1044 |

错误样例（migrate）：`ERROR 1044 (42000): Access denied for user 'aihealth_p13_migrate'@'127.0.0.1' to database 'ai_health'`。

### 5.6 mysql.user 访问拒绝

| 账号 | 结果 | 错误样例 |
|---|---|---|
| migrate | 拒绝 | `ERROR 1142 (42000): SELECT command denied to user 'aihealth_p13_migrate'@'localhost' for table 'user'` |
| app | 拒绝 | `ERROR 1142 (42000): SELECT command denied to user 'aihealth_p13_app'@'localhost' for table 'user'` |

说明：错误消息中出现的 `@'localhost'` 为服务器在错误文本中按解析主机名显示的形式；实际匹配账号以 `CURRENT_USER()` 返回的 `@127.0.0.1` 为准（见 §5.1）。

### 5.7 应用账号建表拒绝

在已选中测试库（`--database=ai_health_p13_20261127_test`）与库名限定两种方式下，使用唯一探测表名执行 `CREATE TABLE`：

- `ERROR 1142 (42000): CREATE command denied to user 'aihealth_p13_app'@'localhost' for table 'p13_rem_probe_a04e102ba0'`
- `ERROR 1142 (42000): CREATE command denied to user 'aihealth_p13_app'@'localhost' for table 'p13_rem_probe_a04e102ba0_b'`

### 5.8 测试库表数量

`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='ai_health_p13_20261127_test'` = **0**（建表探测未留下任何表）。

---

## 6. 临时凭据清理

| 轮次 | 临时目录 | 结果 |
|---|---|---|
| 首轮（中止于 precheck，未变更任何账号） | `%TEMP%\aihealth_p13_rem_<guid>` | 已删除，`tmp_cleaned=True` |
| 整改主轮（删除额外账号 + 两账号改密 + 复验） | `%TEMP%\aihealth_p13_rem_<guid>` | 已删除，`tmp_cleaned=True` |
| 复核轮（app 建表探测复验） | `%TEMP%\aihealth_p13_rem2_<guid>` | 已删除，`tmp_cleaned=True` |

- 每轮临时目录内仅含一次性 `[client]` option 文件；删除后复核目录不存在。
- 仓库内未新增任何凭据文件；未写入 `.env` 或项目配置；报告与日志中无口令。
- 首轮未变更账号即中止，口令未生成（未发生回退到弱口令的情况）。

---

## 7. 执行过程中的偏差与失败记录

### 7.1 首轮脚本中止（未产生变更）

首轮执行脚本在 precheck 阶段因空查询结果的输出捕获缺陷（`[string]::Join` 收到 null）而中止。中止发生在任何账号变更之前，未执行 DROP/ALTER；临时目录已清理。修正输出捕获后重跑。

### 7.2 app 建表探测首测方法缺陷（非权限缺陷）

整改主轮中，app 账号的 `CREATE TABLE` 探测未选中数据库、也未使用库名限定，返回 `ERROR 1046 (3D000): No database selected`（非 1142 拒绝）。这是探测方法缺陷，不是权限缺陷。随后重新生成 app 账号随机口令（第二次 `ALTER USER`）并使用 `--database` 与库名限定两种方式复验，均返回 `ERROR 1142` 拒绝，测试库表数仍为 0；复核轮同时重验了 app 身份、`SHOW GRANTS`、`mysql.user` 拒绝、三个业务库 1044 拒绝与旧弱口令 1045 拒绝，全部 PASS（见 §4、§5）。
影响说明：app 账号口令因此经历两次随机设置，最终值为第二次生成的未记录随机口令；两次均为独立随机强口令，未回退弱口令。migrate 账号只经过一次设置。首轮探测产生的随机口令已失效且未记录。

---

## 8. Git 前后状态

### 8.1 执行前（本阶段写报告前）

- 分支 / HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`
- `git status --porcelain -uall`：7078 行（54 tracked modified + 7024 untracked）
- 折叠 `git status --porcelain`：196 行
- 完整 status SHA-256：`B9D4F4D1E6714EE56320E6CFF52EC17AF81DB57DAB58278AA592BBC8136E392E`
- 本报告文件写前不存在。

### 8.2 执行后（本阶段写报告后）

- 分支 / HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变化）
- `git status --porcelain -uall`：7079 行（54 tracked modified + 7025 untracked）
- 折叠 `git status --porcelain`：197 行
- 完整 status SHA-256：`4BD6C03EB0B2D6B5F95A34290D50CE31B3ED210DCFA2CE11EDD1C6A858213A79`
- 本阶段唯一新增条目：`?? docs/phase13-isolation-remediation-report-2026-11-27.md`
- tracked modified 数量未变（54），HEAD 未变，无其他文件修改/新增/删除。

### 8.3 差异说明

- 本阶段唯一工作区变更为新增本报告；数据库侧变更为 §3（删除 2 个额外账号）、§4（两个主账号改口令）。
- 未对 Redis、Docker、系统配置、项目代码/配置/依赖做任何修改。

---

## 9. 未完成项与遗留风险

| # | 事项 | 状态 | 说明 |
|---|---|---|---|
| 1 | 新口令未保留/未交付 | 按要求 | 随机口令仅在执行期临时使用并已随临时文件清理，未记录；R1 前如需使用测试账号，需用户在本机重新设置或提供安全注入方式（用户持有 root 可自行重置）。 |
| 2 | R-1（Redis DB1 独占性） | 仍开放 | 本阶段不涉及 Redis；DB1 独占性仍依赖用户确认，且 Redis 无 AUTH。 |
| 3 | 历史报告快照 | 保留 | `docs/phase13-isolation-prep-report-2026-11-27.md` 未修改，其 D-1/R-2 仍以历史文本存在；关闭结论以本报告为准。 |
| 4 | root 账号口令 | 未变更 | 不在本阶段授权范围。 |
| 5 | R1 / PHASE 13 | 未进入 | 本阶段结束后停止；未启动后端、前端、Playwright；PHASE 8E 仍 BLOCKED。 |

---

## 10. 结论

- D-1：**CLOSED**（两个额外 localhost 账号已删除，删除前确认无活动连接；仅保留两个 127.0.0.1 主账号）。
- R-2：**CLOSED**（两个主账号均已改为独立随机强口令，旧统一弱口令登录被拒，口令未记录）。
- 权限与隔离复验：身份、目标库、最小权限、全局权限位、业务库拒绝、`mysql.user` 拒绝、app 建表拒绝、测试库表数 = 0，全部 PASS。
- 临时凭据清理：PASS。
- 本阶段结论：**PASS**。按阶段边界停止，不自动进入 PHASE 13-ENV-PREP-R1。
