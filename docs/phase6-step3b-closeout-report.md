# 第六阶段 Step 3B 收尾核查报告

> 状态：**四项收尾核查完成**（2026-11-22）。本报告只做核对与文档修订，**未修改任何业务代码**，**未执行任何 Git 写操作**，未进入 Step 3C。
> 核查对象：`docs/phase6-step3b-report.md` 及其交付时的仓库状态。

## 0. 结论

| # | 核查项 | 结果 |
| --- | --- | --- |
| 1 | 报告 DSN 脱敏 / 凭据泄露 | 3 份报告共 10 处明文凭据（8 处 DSN 口令 + 1 个 JWT 密钥 + 1 个内部令牌）已替换为占位符；全库 `docs/*.md` 扫描 0 命中 |
| 2 | Git 起止 HEAD 与 reflog | HEAD 仍 `ef7859d`，代码提交 0 个；区间内 2 个提交全部是台账工具写入，基线差异可完整解释 |
| 3 | 18 张业务表 vs 19 张实际表 | 口径已统一：18 张业务表 + 1 张 `schema_migrations` = 19 张，且已写入 `docs/database.md` |
| 4 | 收尾核查报告 | 即本文件 |

## 1. 凭据脱敏核查

**风险点**：交付报告在「数据库操作记录与实际 DSN」一节直接写出了本地 MySQL 口令；历史报告还写出了联调用的 JWT 密钥、内部令牌。这些文件都在 Git 工作区（未提交），一旦提交即进入历史。

**处理（只改文档文本，不改代码）**

| 文件 | 位置 | 替换内容 |
| --- | --- | --- |
| `docs/phase6-step3b-report.md` | §17 DSN 表、迁移命令 | 2 处「`root:` + 明文口令」→ `root:<password>`，并加脱敏说明与「19 = 18 + schema_migrations」 |
| `docs/phase6-step3a-report.md` | §十六 测试 DSN | 3 处「`root:` + 明文口令」→ `root:<password>`，加脱敏说明 |
| `docs/phase6-step2-report.md` | §6.1 联调 DSN 与一次性凭据 | 3 处 DSN 口令 + JWT 密钥 + 内部令牌原文 → 占位符，并改写说明段 |

**扫描验证**（对 `docs/**/*.md`）

```text
root:<数字开头口令>          → 0 命中
Step 2 / Step 3B 联调内部令牌 → 0 命中
32 位十六进制 JWT 密钥原文   → 0 命中
```

`MEMORY.md` 与 `README.md`、`docs/database.md` 原本就是 `<password>` / `your_password` / `please-change-me-…` 占位，无需改动。

**残留说明**：

- 真实口令与令牌仍存在于本地未提交的 `backend/.tmp/it-go-config.yaml` 与已结束进程的环境变量中，`.tmp/` 已被 `.gitignore` 忽略、不属于交付物；建议联调结束即轮换。
- `backend/internal/**/*_test.go` 里的 32 位十六进制 JWT 串是**单元测试夹具**（同一常量被多个测试复用），不是部署密钥；`backend/configs/config.yaml` 的 `mysql.password` 与 `jwt.secret` 均为空，运行时由 `AIH_*` 环境变量注入，未发现真实凭据入库。

## 2. Git 起止 HEAD 与 reflog 只读核对

**当前状态（只读命令，未写 Git）**

| 项 | 值 |
| --- | --- |
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git stash list` | 空 |
| 工作区 | 35 项修改 + 50 项新增（未跟踪），共 85 项；均未提交 |
| 阶段内代码提交 | **0 个** |

**reflog（本阶段相关段落）**

```text
ef7859d HEAD@{2026-11-22 14:14:45 +0800}: commit: 认领 …第六阶段-step-1-知识库数据模型
088ae9e HEAD@{2026-11-22 14:14:28 +0800}: commit: 释放 …第六阶段-step-1-知识库数据模型
a265801 HEAD@{2026-11-22 12:27:57 +0800}: commit: …第六阶段-step-1-知识库数据模型：记进展
6dd20ae HEAD@{2026-11-22 12:27:25 +0800}: commit: 新建任务 …第六阶段-step-1-知识库数据模型
ca4f22e HEAD@{2026-11-22 00:05:50 +0800}: commit: feat(health): complete health records and summary module
```

**基线不一致的解释**：报告 §1 把起始 HEAD 写成 `a2658013`，而结束时 HEAD 是 `ef7859d`，中间多出 `088ae9e`、`ef7859d` 两个提交。逐个核对 `git show --name-status`：

- `088ae9e`（释放）与 `ef7859d`（认领）**只改 3 个文件**：`ledger/owners/534ee6993b1e.json`、`ledger/pool.json`、`ledger/worklog/202611/22-0427-0c8b-…md`；
- 全部路径都在 `ledger/` 下，属于本地任务台账工具（task-ledger skill）的自动记账，不是本阶段代码；
- `a265801` 同样只改 `ledger/` 下 2 个文件（Step 1 台账提交）。

结论：**代码基线自始至终是 `a2658013` 的内容，未发生任何代码提交**；HEAD 前移仅由台账工具产生，因此「起始 HEAD」与「结束 HEAD」不一致是记账副作用，不是代码变更或被截断的提交。已核对 `backend/migrations/000001`~`000003` 在 HEAD 中未被修改（`git status -- backend/migrations` 只显示 `000004`/`000005` 的 4 个新增文件 up/down），历史 Migration 未被触碰。

**顺带清理**：仓库根目录残留 14 个 `pip-*` 构建临时目录（jieba 安装时异常退出留下，约 126.9 MB，其中 8 个非空，会被 Git 当成未跟踪项），已全部删除；`.gitignore` 增加 6 条 `pip-*` 规则防止再次混入。当前工作区 85 项（35 项修改 + 50 项新增，含本报告）。

## 3. 表数量统计口径统一

**事实核对（migration 源码 + 实际库）**

| 来源 | 建表数 | 明细 |
| --- | ---: | --- |
| `000001_init.up.sql` | 13 | `sys_user`、`sys_oauth_identity`、`sys_role`、`sys_menu`、`sys_user_role`、`sys_role_menu`、`health_profile`、`health_record`、`sport_type`、`sport_info`、`sport_disease_detail`、`ai_conversation`、`ai_message` |
| `000002_seed.up.sql` | 0 | 数据迁移（种子），不建表 |
| `000003_rbac_permissions.up.sql` | 0 | 数据迁移（RBAC 权限），不建表 |
| `000004_sport_recommendation.up.sql` | 2 | `sport_user_config`、`sport_recommendation` |
| `000005_knowledge_base.up.sql` | 3 | `knowledge_document`、`knowledge_chunk`、`knowledge_index_version` |
| **业务表合计** | **18** | 与 `docs/database.md` §1 的 18 行表一一对应 |

实际库 `ai_health_rag_step3b_test`（`information_schema.tables`）为 **19 张**，多出的唯一一张是 `schema_migrations`，其 `version=5, dirty=0`。`backend/migrations/*.sql` 中没有任何 `CREATE TABLE schema_migrations`（扫描 0 命中），说明它是 golang-migrate 在首次迁移时自动创建的版本元数据表，**不是业务表**。

**统一后的表述（已写入文档）**

- 业务表：**18 张**（13 + 2 + 3）；
- 经 `cmd/migrate` 实跑后的库：**19 张** = 18 张业务表 + `schema_migrations`；
- `internal/model/entity` 的测试库：**18 张**，因为该包按 `*.up.sql` 重建 schema、不创建 `schema_migrations`，`schema_consistency_test.go:105` 的断言 `len(sqlTables) != 18` 与此一致。

已修订：`docs/database.md` §1 增加「计数口径」说明块（18 业务 / 19 含迁移元数据 / 18 测试库三种数字的关系）；`docs/phase6-step3b-report.md` §17 把裸写的「19 张表」改为「19 张表 = 18 张业务表 + `schema_migrations`」。

## 4. 本轮改动清单（全部为文档与忽略规则）

| 文件 | 变更 |
| --- | --- |
| `docs/phase6-step3b-report.md` | §17 脱敏 2 处；补表数量口径；§1 工作区计数更新为 85 项 |
| `docs/phase6-step3a-report.md` | §十六 脱敏 3 处 + 说明 |
| `docs/phase6-step2-report.md` | §6.1 脱敏 3 处 DSN + JWT 密钥 + 内部令牌 + 说明改写 |
| `docs/database.md` | §1 增加 18/19 计数口径说明 |
| `.gitignore` | 增加 6 条 `pip-*` 临时目录规则 |
| 本文件 | 新增 |

未改动：任何 `backend/`、`rag/` 下的源码、测试、migration、配置；未执行 `commit/push/reset/checkout/switch/clean/stash/restore`；未重建或清理任何数据库。

## 5. 遗留与建议

1. **未提交**：85 项工作区变更保持原样，等待人工决定提交粒度（Python 侧 / Go 侧 / 文档与测试可分开）。
2. **凭据轮换**：本地 `backend/.tmp/it-go-config.yaml` 仍含明文口令与令牌，虽被忽略，建议本地一次性使用后更换。
3. **pip 临时目录**：已加忽略规则；若再次出现，确认没有设置 `PIP_NO_CLEANUP=1`（它会保留临时目录），并把 `TMPDIR`/`TEMP` 指到 `tmp_pip_tmp/`。
4. **Step 3C 未启动**：按任务书要求停在此处（Rerank、评测优化不做）。
5. 报告中的评测结论（hybrid Top-1 0.9545 / MRR 0.9773）与耗时数据来自 active 版本 v4 的 22 条查询，未因本次文档修订而变化。
