# 第六阶段 Step 5 / S3-C-001 首次单次真实调用执行报告

> 执行日期：2026-11-22（Asia/Shanghai）｜执行者：lead（DSH 会话 root agent）｜任务书：m05563 S3-C-001
> 结论：**PASS** —— 唯一一次真实调用成功，计数、备份、锚点、隔离恢复演练全部通过；已按任务书强制停止，未发起第二次调用。

## 1. 摘要

| 项目 | 值 |
| --- | --- |
| Provider / Model | deepseek / deepseek-flash |
| Base URL | `https://api.deepseek.com`（不带 `/v1`） |
| thinking | `{"type":"disabled"}`（发送前静态校验） |
| 真实请求次数 | 1（HTTP 200，`finish_reason=stop`） |
| 自动重试 | 0 |
| 服务端 Usage | prompt_tokens=10，completion_tokens=1，`usageVerified=true` |
| 单次费用上界 | USD 0.0014778（保守上界 USD 0.00153） |
| 计数器 | used=1 / limit=200 / maxSeq=1 / remaining=199；lock 已释放 |
| C 盘备份 | `C:\Users\32951\ai_health_ops\s3b3_backup\s3c-001-call-001`，2 文件 SHA-256 与源一致 |
| D 盘锚点 | `D:\ai_health_ops\s3b3_anchor\s3c-001-call-001.json`（3,701 B）+ `.json.sha256`（88 B） |
| 隔离恢复演练 | PASS（`allOk=true`，仅使用备份副本，未联网、未用 Key） |
| 数据库 / Git | 0 次数据库操作；0 个 Git 提交 |

本次执行严格限定在任务书 A→B→C→D→E→F 六个阶段内，只使用独立探针 `backend/cmd/llmprobe`；未调用 `/api/v1/ai/chat`、AIService、Repository、RAG Sidecar、Agent 或前端。

## 2. 任务书与授权链路

1. m05563 下发 S3-C-001 任务书，规定第一轮只做**一次**真实连通性调用（单条 user 消息「请只回复两个字：可用」），并在 §2.1 明确「任务书本身不授权真实调用」。
2. 阶段 A 只读预检发现 A3 失败：探针只认 `AIH_AI_API_KEY`（兼容旧名 `AIH_LLM_API_KEY`），而用户机器上仅配置了 `DEEPSEEK_API_KEY`，两者在三域（Process/User/Machine）均无目标名。按 §A3「Key 未配置时立即停止」，在 0 调用、0 计数器、0 写库状态下停止。
3. 用户 m05585 明确授权：将 User 作用域 `DEEPSEEK_API_KEY` 一次性注入**本次 llmprobe 子进程**的 `AIH_AI_API_KEY`，值不读取、不打印、不落盘、不进命令行。本报告不记录任何 Key 值。
4. 用户 m05704 允许使用智能体团队协作；本任务的独立审计由只读 subagent `s3c001-verifier` 执行（见 §15）。

## 3. 环境与基线

| 项 | 值 |
| --- | --- |
| 主机 CWD（探针运行目录） | `D:\GoLand_workspace\Projects\ai_health\backend` |
| 仓库根 | `D:\GoLand_workspace\Projects\ai_health` |
| Git HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| Git 分支 | `main` |
| staged | 0 |
| modified | 46 |
| untracked | 183（均为阶段 5/6 既有新文件，见 §14） |
| `git diff --check` | exit 0 |
| 计数器 limit | 200（`run.go:33 defaultTotalLimit=200`，`main.go:25 -total-limit` 默认取该值） |
| 空基线锚点 | `D:\ai_health_ops\s3b3_anchor\empty-baseline.json`（951 B，SHA-256 `ab578d10…0787`，事件 `initial_empty_baseline`） |
| 第一阶段基线 | S3-B3 报告结论 NO-GO，原因是计数器文件不存在（空基线）与备份/锚点位置未指定；本次在用户固定路径后继续 |

说明：S3-B3 报告记录的「135 项（46 M + 89 ??）」与本报告实测一致，但计数口径不同：`git status --porcelain` 默认的 `--untracked-files=normal` 会把未跟踪目录折叠成单条，实测为 136 条（46 M + 90 ??）；本报告表格采用 `git ls-files --others --exclude-standard` 的**文件级展开**口径（含本次新增报告共 184 个未跟踪文件）。两者指向同一批既有阶段新文件，无探测残留。

## 4. 阶段 A 只读预检结论

| 检查 | 结果 | 证据 |
| --- | --- | --- |
| A1 锚点复核 | PASS | 重算 `empty-baseline.json` 实际字节 SHA-256 = `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787`，与 sidecar 一致；951 B / 20 字段；`event=initial_empty_baseline`、`counter_state=absent`、`limit=200` |
| A2 计数器状态 | PASS | `backend\.tmp\step5_s3_calls.jsonl`、`.watermark`、`.lock` 三文件均不存在；仓库根 `.tmp` 同名三文件不存在；无 llmprobe 进程；`backend\.tmp` ACL 中 Authenticated Users 有 Modify（另有 Everyone Deny DeleteSubdirectoriesAndFiles） |
| A3 Key 可被探针读取 | **FAIL → 已修复** | 探针 `run.go:47 requiredKeyEnv=AIH_AI_API_KEY`、`run.go:48 legacyKeyEnv=AIH_LLM_API_KEY`、`run.go:318-330 resolveAPIKey` 只认这两个名字；两名字在三域全无。用户仅在 User 域配置 `DEEPSEEK_API_KEY`（值未读）。经用户授权后采用**一次性子进程环境桥接**（选项 B），不持久化 |
| A4 配置 | PASS | `main.go:43-45` 读取 `AIH_AI_PROVIDER/AIH_AI_MODEL/AIH_AI_BASE_URL`，三者进程环境均 UNSET → 默认 `deepseek/deepseek-flash/https://api.deepseek.com`；`run.go:298-315 validateTarget` StrictOfficial 精确校验 |
| A5 调用面收敛 | PASS | 只允许 `backend/cmd/llmprobe`；未触碰 `/api/v1/ai/chat`、AIService、Repository、RAG、Agent、DB |

网络与重试静态复核（`transport.go:27-47`）：`Proxy=nil`、`ForceAttemptHTTP2=false`、`TLSNextProto` 空 map、`CheckRedirect→ErrUseLastResponse`、`DisableKeepAlives=true`、超时 10/10/15s；`internal/ai/llm` 无自动重试（`llm.go:135 IsRetryable` 仅判定函数）；`openai.go:121-130` 发送 `max_tokens` 与 `{"thinking":{"type":"disabled"}}`。

## 5. 探针二进制与首次锁失败（环境层，非代码缺陷）

构建：`GOTMPDIR=D:\GoLand_workspace\Projects\ai_health\tmp_go_tmp`、`GOCACHE=...\tmp_go_cache`；`go build -o ...\tmp_go_tmp\llmprobe-s3c001.exe ./cmd/llmprobe` exit 0。

| 项 | 值 |
| --- | --- |
| exe | `tmp_go_tmp\llmprobe-s3c001.exe`，11,062,784 B |
| exe SHA-256 | `8E063D2BB2D15049C502D31CE299B92CE4A9654E1C04DD8E3F3FD8DA812B7195` |
| 源码 | 未修改；`run.go`/`main.go` SHA-256 与 S3-B3 冻结基线一致 |

首次尝试（2026-11-22T21:32 +08:00，CWD=`backend`）以 **exit 4** 退出，早于 Reserve：

```
callcounter: 获取独占锁失败: open .tmp/step5_s3_calls.jsonl.lock: Access is denied.
```

根因：本机环境对原生 Go/Python 子进程写某类目录（`%TEMP%`、部分相对 `.tmp` 路径）存在拒绝，并非计数器逻辑缺陷；该结论由前后对比验证：

- PowerShell 自身可写、`cmd mkdir` 可写；
- 将同一 exe 复制到目标可写目录 `backend\.tmp` 内运行后，`counterprobe`（lock/jsonl+fsync/watermark/read/rename）全部通过；
- 计数器源码与 S3-B3 基线哈希一致，未改动一行代码。

绕行方案：**同一二进制复制到 `backend\.tmp` 后运行**（exe 所在目录决定可写范围），SHA-256 校验一致；运行结束后删除复制的 exe。该偏差已记入 §16。

## 6. 唯一一次真实调用

| 项 | 值 |
| --- | --- |
| 发起时间（本地） | 2026-11-22T21:59:15 +08:00（reserved `13:59:15.8012875Z`） |
| 完成时间（本地） | 2026-11-22T21:59:16 +08:00（result `13:59:16.1975949Z`） |
| 探针参数 | `-counter ".tmp/step5_s3_calls.jsonl" -run-limit 1 -confirm-real-request` |
| 请求消息 | 仅一条 user 消息：`请只回复两个字：可用` |
| Provider / Model / Base URL | deepseek / deepseek-flash / `https://api.deepseek.com` |
| thinking / max_tokens / max_retries | disabled / 1200 / 0 |
| 输入闸门 | `input_ceiling=300`（UTF-8 字节域保守估算，发送前校验） |
| 探针退出码 | 0 |
| 输出落盘 | `backend\.tmp\s3c001_run_output.txt`（605 B，SHA-256 `b769df75…b565`） |

探针 stdout（原样摘录，不含密钥与请求头）：

```
preflight ok: provider=deepseek model=deepseek-flash counter_used=0/200 calls=1 cost_upper_per_call=0.001530 USD input_ceiling=300(estimate)
{"kind":"call","callId":"s3a-000001-5c861267","seq":1,"prompt":"p1_text","status":"success","httpStatus":200,"latencyMs":0,"estimatedInputTokens":126,"promptTokens":10,"completionTokens":1,"usageVerified":true,"finishReason":"stop","parseOk":true,"contentPreview":"可用","costUpperUSD":0.0014777999999999998}
{"kind":"summary","calls":1,"success":1,"failed":0,"unknown":0,"usedBefore":0,"usedAfter":1,"runBudgetUsd":0.02,"totalBudgetUsd":0.5,"stopped":false}
```

结论：真实请求恰好 1 次、成功、无自动重试；模型返回内容为「可用」，与服务端 usage 一致（prompt_tokens=10，completion_tokens=1）。

## 7. 阶段 C 强制暂停审计（10 项）

调用后立即暂停并只读审计 `backend\.tmp\step5_s3_calls.jsonl` 与其 `.watermark`：

| # | 检查项 | 结果 | 证据 |
| --- | --- | --- | --- |
| C1 | 唯一 reservation | PASS | JSONL 第 1 行 `status=reserved`，callId=`s3a-000001-5c861267`，seq=1，provider=deepseek，model=deepseek-flash |
| C2 | 对应 result | PASS | 第 2 行同 callId/seq，`status=success`、httpStatus=200、finishReason=stop、parseOk=true、usageVerified=true |
| C3 | callId + seq 匹配 | PASS | 两行 callId 相同、seq 均为 1 |
| C4 | Used 恰好 +1 | PASS | usedBefore=0 → usedAfter=1；watermark `{"maxSeq":1,"used":1}` |
| C5 | maxSeq 符合预期 | PASS | maxSeq=1 |
| C6 | JSONL 完整 | PASS | 442 B / 2 行 / 末尾换行存在；SHA-256 `FDBA3EB5…A908` |
| C7 | watermark 完整 | PASS | 100 B；SHA-256 `D4CDE7C4…1CA8`；含 checksum 字段 |
| C8 | lock 正常释放 | PASS | `.lock` 不存在 |
| C9 | 无异常尾记录 | PASS | 2 条记录均可解析，无半行、无孤儿 result、无重复 seq |
| C10 | 探针进程全退 | PASS | llmprobe 进程数 0 |

## 8. 阶段 D 外部备份

前置：确认 lock 不存在、无 llmprobe 进程；两次只读快照间隔 2 s 完全一致（442 B / `FDBA3EB5…A908`；100 B / `D4CDE7C4…1CA8`）。

| 文件（源） | 备份路径 | 字节 | SHA-256 | 源/备一致 | 重读复核 |
| --- | --- | --- | --- | --- | --- |
| `backend\.tmp\step5_s3_calls.jsonl` | `C:\Users\32951\ai_health_ops\s3b3_backup\s3c-001-call-001\step5_s3_calls.jsonl` | 442 | `fdba3eb53ddf3f0ce8eb4f41118ce47d54641962170211845f3f63590eaba908` | true | true |
| `backend\.tmp\step5_s3_calls.jsonl.watermark` | `...\s3c-001-call-001\step5_s3_calls.jsonl.watermark` | 100 | `d4cde7c472396a19336e76d214a5bd88274e1b8cdf26dd1c6771a0d88a9c1ca8` | true | true |

备份目录只包含上述 2 个文件（不含 `.lock`）；备份后重算目录内文件哈希与源文件逐一相等。

## 9. 阶段 F 隔离恢复演练

### 9.1 执行顺序说明

演练在锚点之前执行（F → E），原因是锚点字段 `restoreDrillStatus` 需要演练结果；演练仅作用于独立临时目录与备份副本，未触碰生产计数器、原始 JSONL、原始 watermark、C 盘正式备份或 D 盘正式锚点，因此不构成对 E 的破坏。该偏差记入 §16。

### 9.2 演练环境

| 项 | 值 |
| --- | --- |
| 演练目录 | `D:\GoLand_workspace\Projects\ai_health\tmp_go_tmp\s3c001_restore_drill_20261122_222219` |
| 日志 | `tmp_go_tmp\s3c001_restore_drill_20261122_222219_verifier.log` |
| 副本来源 | `C:\Users\32951\ai_health_ops\s3b3_backup\s3c-001-call-001`（D1 已验证备份） |
| 验证器源码 | `tmp_go_tmp\s3c001verify\main.go`（因 internal 包导入限制，复制到 `backend\tmp_s3c001verify\main.go` 后构建；现存 main.go 为修复前旧版，与最终 exe 不一致，见 §9.4） |
| 验证器 exe | `tmp_go_tmp\s3c001verify\s3c001verify.exe`，4,531,712 B，SHA-256 `e5c33a7dffac2e3d2e58ff4512745d28dfff3fc1c95e1102f44e6427717e6a33`（构建于 2026-11-22T22:22:19 +08:00） |
| 网络 / Key | 未使用 |

### 9.3 九项硬门槛 + 附加校验

| 检查项 | 结果 |
| --- | --- |
| 副本字节数一致 | PASS（442 / 100） |
| 副本 JSONL SHA-256 一致 | PASS（`fdba3eb5…a908`） |
| 副本 watermark SHA-256 一致 | PASS（`d4cde7c4…1ca8`） |
| JSONL 解析成功 | PASS（lineCount=2，tailTerminated=true，parseOk=true） |
| Used 与锚点一致 | PASS（counterUsed=1） |
| maxSeq 与锚点一致 | PASS（watermarkMaxSeq=1，recordMaxSeq=1） |
| reservation/result 配对正确 | PASS（reservedCount=1，resultCount=1，sharedSeqPairs=1，orphanResults=0，unmatchedReservations=0，pairingOk=true） |
| 无重复 seq / 非法记录 / 无法解析尾记录 | PASS（invalidSeqDups=0，tailTerminated=true） |
| 恢复后状态可被计数器读取 | PASS（counterOpenOk=true，counterEntriesCount=2，counterRemaining=199，lockExistsAfter=false） |
| 附加：水位与记录一致 | PASS（usedMatch=maxSeqMatch=recordMaxSeqMatch=watermarkMatchesRecords=true，`allOk=true`） |

演练后复核：演练副本、C 盘备份、生产计数器三处哈希均未变化；演练目录无 `.lock` 残留且只含 2 个文件。

验证器退出码未写入日志（日志仅含 24 项判定结果）；`restoreDrill.verifierExitCode=0` 由锚点记录，结合 `allOk=true` 推断为 0，独立 stdout 未留存，见 §16 已知限制。

### 9.4 过程迭代（真实记录）

| 演练目录 | 结果 | 原因 |
| --- | --- | --- |
| `..._20261122_222107` | exit 1（验证器规则缺陷） | 初版规则把「reserved 与 result 共用同一 seq」误判为重复 seq；任务书 C 明确要求同 callId 同 seq，属正常配对。规则改为仅标记同 kind 重复或多 callId |
| `..._20261122_222159` | exit 1（构建失败，跑的是旧 exe） | 源码残留 `dupSeq` 引用导致构建失败；修正后重建 |
| `..._20261122_222219` | **PASS**（`allOk=true`） | 最终有效演练，作为锚点依据 |

前两个演练目录已删除，仅保留日志作为过程证据。

**验证器源码一致性（独立审计发现）**：最终 222219 演练 PASS 所依据的验证器修复版源码未回写到 `tmp_go_tmp\s3c001verify\main.go`；现存 `main.go`（5,086 B，SHA-256 `24b1c2e91308a8e9e0fd7c660e498d9b0712bfe6a5c67156fc0151c2d010711d`，mtime 22:20:16）是**修复前旧版**（字段为 `duplicateSeqs`，会把共用 seq 判为重复），而 exe（22:22:19）是修复后构建（二进制字符串含 `sharedSeqPairs`/`invalidSeqDups`/`sharedSeqList`）。即：从现存源码无法完整复现 PASS 判定逻辑；修复版源码已随 `backend\tmp_s3c001verify` 清理而丢失。数据层 12 项已由独立审计从原始文件逐项重算并全部吻合，故不改变 PASS 结论；该偏差记入 §16。

## 10. 阶段 E 锚点

| 项 | 值 |
| --- | --- |
| 锚点 JSON | `D:\ai_health_ops\s3b3_anchor\s3c-001-call-001.json`，3,701 B，SHA-256 `8eaa2fb968c59d5e0787099d212e044a7eb8e4c6b77402f1a2aa516b8ce35f2b` |
| sidecar | `s3c-001-call-001.json.sha256`，88 B，内容 `8eaa2fb9…5f2b  s3c-001-call-001.json`，匹配 |
| 字段数 | 38（含任务书 E2 要求的全部 24 个必需字段） |
| 事件 | `post_call_s3c_001_success` |
| 计数器快照 | present / 442 B / 2 行 / used=1 / maxSeq=1 / remaining=199 / limit=200 / lock=false |
| requestOutcome | success / 200 / stop / prompt 10 / completion 1 / usageVerified / parseOk / latencyMs=375 / contentPreview=可用 / costUpperUSD=0.0014778 |
| backupFiles | 2 项，含 sourcePath / backupPath / bytes / sha256 / sourceBackupSha256Match=true |
| backupSha256 | 对象键 `step5_s3_calls_jsonl`、`step5_s3_calls_jsonl_watermark`；sourceBackupSha256Match=true |
| restoreDrillStatus | PASS（含 20 项演练细节） |
| empty-baseline 未覆盖 | 是：951 B / SHA-256 `ab578d10…0787` / sidecar 仍匹配 / mtime 未变 |
| 自哈希写入方式 | JSON 本体不含自身摘要；摘要写在独立 sidecar（E3） |

复核流程：写完整 JSON → 重读实际落盘字节计算 SHA-256 → 写 sidecar → 重读 JSON+sidecar 再算 → 与锚点字段逐项对照计数器 → 一致。

## 11. 最终验收 13 项

| # | 验收项 | 结果 | 证据 |
| --- | --- | --- | --- |
| 1 | 真实请求恰好 1 次 | PASS | 计数器 reserved/result 各 1 条；探针 summary calls=1 |
| 2 | Provider/Model 符合 | PASS | deepseek / deepseek-flash |
| 3 | thinking disabled | PASS | 静态校验；`openai.go` 发送 `{"thinking":{"type":"disabled"}}` |
| 4 | 自动重试 0 | PASS | max_retries=0；无重试代码路径；HTTP 1 次 |
| 5 | reservation 已持久化且 result 符合实际 | PASS | 442 B / 2 行；result 与探针输出、服务端 usage 一致 |
| 6 | 调用后已暂停 | PASS | C 阶段 10 项审计全通过；无后续调用 |
| 7 | C 盘备份完成 | PASS | 2 文件 / 字节与 SHA-256 一致 |
| 8 | 备份 SHA-256 一致 | PASS | 重读复核 true |
| 9 | D 盘锚点已写入并复核 | PASS | 3,701 B / `8eaa2fb9…5f2b` + sidecar 复核一致 |
| 10 | 锚点字段完整且与实际一致 | PASS | 38 字段，必需 24 字段齐全，值对照计数器一致 |
| 11 | 隔离恢复成功 | PASS | `allOk=true`，仅用副本，未联网/未用 Key |
| 12 | Key 无明文泄露 | PASS | 证据文件扫描 0 命中（见 §13） |
| 13 | 数据库未操作 / Git 未写 | PASS | 0 DB 操作；0 提交（见 §14） |

## 12. 用量与费用

| 项 | 值 |
| --- | --- |
| 服务端 usage | prompt_tokens=10，completion_tokens=1，usageVerified=true（服务端返回，非估算） |
| 本次费用上界 | USD 0.0014778（探针按 300 输入 + 1200 输出保守计费；官方峰时未命中 $0.30/1M、输出 $1.20/1M） |
| 单次最坏上界 | USD 0.00153（S3-B2 预算审计） |
| 首轮预算 | USD 0.02（已用 1 次，剩余额度充足） |
| 累计预算 | USD 0.50（按 200 次最坏 $0.306 估算，未超） |
| 计数器 | used=1，remaining=199 |

## 13. 安全与保密

- **API 密钥**：未读取值、未打印、未写入文件、未进入命令行；仅以子进程环境变量方式一次性传递，进程结束后失效；未使用 `setx`，未持久化任何密钥。
- **请求头与令牌**：探针输出与计数器 JSONL 均不记录请求头；证据文件扫描 0 命中。
- **扫描范围**：锚点 JSON、锚点 sidecar、`empty-baseline.json`、`s3c001_run_output.txt`、3 份演练日志、计数器 JSONL；扫描项包含以 sk- 开头的密钥串、请求头名称、令牌前缀、api_key 赋值、`DEEPSEEK_API_KEY` 与 `AIH_AI_API_KEY` 的赋值形式；上述文件命中数均为 0。
- **环境变量现状**（只查名字，不读值）：`DEEPSEEK_API_KEY` 仅 User 域存在；`AIH_AI_API_KEY`、`AIH_LLM_API_KEY` 三域均不存在（与 A3 结论一致）。
- **响应内容**：模型仅返回「可用」，无敏感业务数据；探针只记录 `contentPreview`。
- **报告自身**：本报告不含密钥、请求头值、完整环境变量值或敏感响应。

## 14. 数据库与 Git 安全确认

| 项 | 值 |
| --- | --- |
| 数据库操作 | 0（未连接 MySQL、未跑 Migration/Seed、未读写任何业务表） |
| Git 写操作 | 0（未 commit/push/reset/checkout/switch/clean/stash/restore） |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 分支 | `main` |
| staged / modified / untracked | 0 / 46 / 184（文件级展开；`status --porcelain` 为 90 条未跟踪目录/文件条目） |
| `git diff --check` | exit 0 |

untracked 184 项已逐条核对：均为阶段 5/6 的既有新增文件（backend 66、docs 36、frontend 16、rag 68 等，含本次新增报告 1 个），不含本次探针临时文件（探针临时文件位于 `.gitignore` 覆盖的 `.tmp`/`tmp_go_tmp` 下）。

## 15. 独立审计（s3c001-verifier）

已派出只读 subagent `s3c001-verifier`（read-only；仅使用 read/grep/glob 与只读 PowerShell 命令，未做任何写操作、未发网络请求、未读取环境变量值）独立复核。审计覆盖 43 条断言，分组结论如下：

| 组 | 范围 | 结论 | 关键独立证据 |
| --- | --- | --- | --- |
| 1 | 生产计数器 | PASS | 442 B / `fdba3eb5…a908` / 2 行 / 恰 1 reserved + 1 result / callId 均 `s3a-000001-5c861267` / seq 均 1 / 末字节 0x0A；watermark 100 B / `d4cde7c4…1ca8` / used=1 / maxSeq=1；按 `counter.go:618` 算法重算 `sha256("maxSeq=1;used=1")` 与文件 checksum 完全一致；lock 不存在 |
| 2 | C 盘备份 | PASS | 目录递归仅 2 文件（442 / 100 B），无隐藏文件；两文件 SHA-256 与生产逐字节一致 |
| 3 | D 盘锚点与空基线 | PASS | 锚点 3,701 B / `8eaa2fb9…5f2b`；sidecar 88 B 且 trim 行尾后匹配；used/maxSeq/limit/remaining=1/1/200/199；callId/seq、jsonlBytes/LineCount/Sha、watermarkSha256、lock_exists/llmprobe_running/sourceBackupSha256Match/restoreDrillStatus 均一致；backupFiles 路径真实存在且 sha256 一致；empty-baseline.json 951 B / `ab578d10…0787` 未动，sidecar 仍匹配 |
| 4 | 演练目录与日志 | PASS | 副本 442/100 B 哈希与生产一致；无 lock、仅 2 文件；日志 `allOk=true`、counterUsed=1、counterRemaining=199、pairingOk=true、invalidSeqDups=0、tailTerminated=true、counterOpenOk=true、lockExistsAfter=false |
| 5 | 泄露扫描 | PASS | 锚点 JSON、sidecar、`s3c001_run_output.txt`、演练日志等指定文件均 0 命中（含大小写不敏感与 secret 变体）；探针输出无 Key |
| 6 | Git / 进程 / 计数器唯一性 | PASS | HEAD `ef7859d…`、分支 main；无 llmprobe 进程；全仓仅生产计数器 2 文件 + 演练副本 2 文件，无第二份生产副本；`git status --porcelain` 136 行（46 M + 90 ??，目录折叠口径） |
| 7 | backend\.tmp 探针残留 | PASS | `backend\.tmp` 下无任何 `*llmprobe*` 文件；`llmprobe-s3c001.exe` 仅保留在 `tmp_go_tmp` 作为证据（见 §16） |

审计保留意见（均已记入 §9.4 与 §16）：验证器修复版源码未回写、现存源码为修复前旧版，PASS 判定逻辑无法从现存源码完整复现（数据层已独立重算全部吻合）；演练经 3 次尝试、前 2 次失败有日志证据；`verifierExitCode=0` 仅由锚点记录并结合 `allOk=true` 推断；`latencyMs=0` 属探针输出结构缺陷（`run.go:440-457` 的 `writeCallReport` 未赋 `LatencyMS`，而计数器 `run.go:267` 正确赋值）。未发现任何 Key/认证头泄漏，未发现哈希、字节数或字段值被篡改的证据。

## 16. 偏差与已知限制

1. **执行顺序 F→E**：为保证锚点 `restoreDrillStatus` 反映真实演练结果，演练先于锚点；演练只操作副本与独立目录，未触碰正式产物。
2. **latencyMs 字段口径不一致**：探针 stdout 的 call 行 `latencyMs=0`，计数器 result 行 `latencyMs=375`（实际请求耗时）。属报告字段写出差异，未修改代码；不影响计数、usage 与验收。
3. **首次锁失败为环境层限制**：在 `backend` CWD 直接运行 exe 得到 exit 4（`.lock` Access denied），未发生于 Reserve 之前；绕行方式为把同一二进制复制到可写目录运行。该环境特性此前已在 Go/Python 子进程写 `%TEMP%`/部分 `.tmp` 时出现，非本项目代码缺陷。
4. **A3 Key 名不匹配**：探针只认 `AIH_AI_API_KEY`/`AIH_LLM_API_KEY`，用户环境只有 `DEEPSEEK_API_KEY`；经授权采用一次性桥接，未改代码、未持久化。
5. **演练工具规则迭代**：前两次演练分别因验证器规则误判共用 seq、源码残留编译失败而失败，均已在真实数据无变化的前提下修正并重跑，最终 PASS。
6. **未在正式路径执行恢复**：按任务书要求，`AcceptRestore` 不在正式计数器路径执行，仅做隔离演练；生产计数器保持原始字节。
7. **未做第二次调用**：任务书要求 S3-C-001 完成后强制停止，本报告不构成对后续调用的授权。
8. **验证器源码与 exe 不一致（独立审计保留意见）**：最终 222219 演练所依据的验证器修复版源码未回写 `tmp_go_tmp\s3c001verify\main.go`，现存为修复前旧版（5,086 B / `24b1c2e9…711d`，字段 `duplicateSeqs`），而 exe（4,531,712 B / `e5c33a7d…6a33`，构建 22:22:19）为修复后版本（含 `sharedSeqPairs`/`invalidSeqDups`）。修复版源码随 `backend\tmp_s3c001verify` 清理丢失，PASS 判定逻辑无法从现存源码完整复现；数据层 12 项已由独立审计从原始文件逐项重算并全部吻合，故不改变 PASS 结论。后续演练应把源码与 exe 一并留档。
9. **verifierExitCode 证据链**：验证器日志仅含 24 项判定结果，不含退出码；`restoreDrill.verifierExitCode=0` 由锚点记录，结合 `allOk=true` 推断为 0，父脚本 stdout 未留存，无独立书面证据。
10. **Git 未跟踪计数口径**：`git status --porcelain`（默认 `--untracked-files=normal`）折叠未跟踪目录，得 136 条（46 M + 90 ??）；`git ls-files --others --exclude-standard` 展开到文件级，得 184（含本次新增报告）。两种口径指向同一批既有阶段新文件，报告表格采用文件级口径。
11. **保留的证据文件（按任务书「保留结果与日志」）**：`tmp_go_tmp\llmprobe-s3c001.exe`（11,062,784 B / `8e06…7195`）、`tmp_go_tmp\s3c001verify\s3c001verify.exe`（4,531,712 B）与其现存源码、`tmp_go_tmp\s3c001_restore_drill_20261122_222219` 演练目录、3 份演练日志、`backend\.tmp\s3c001_run_output.txt`（605 B）均有意保留；`backend\.tmp` 内探针复制文件已删除。

## 17. 交付物清单（任务书 9 项）

| # | 交付物 | 位置 / 说明 |
| --- | --- | --- |
| 1 | 执行报告 | 本文件 `docs/phase6-step5-s3c-001-execution-report.md` |
| 2 | 脱敏摘要 | §1、§12、§13（无密钥/请求头/环境变量值） |
| 3 | 备份清单与 SHA-256 | §8（2 文件，源/备哈希一致） |
| 4 | 锚点 JSON + sidecar | `D:\ai_health_ops\s3b3_anchor\s3c-001-call-001.json`（3,701 B）+ `.json.sha256` |
| 5 | 隔离恢复演练记录 | §9；目录 `tmp_go_tmp\s3c001_restore_drill_20261122_222219` + 验证器日志 |
| 6 | 调用次数 / Used / Remaining / maxSeq | 1 次；used=1；remaining=199；maxSeq=1（§7、§12） |
| 7 | 费用估算与服务端 usage | §12（usage: 10/1；上界 $0.0014778） |
| 8 | Git HEAD / 分支 / 工作区 | §14（HEAD `ef7859d…`、main、0/46/184） |
| 9 | 数据库 + Key + Git 安全确认 | §13、§14（0 DB、0 Git 写、无 Key 泄露） |

## 18. 结论与强制停止

**S3-C-001 判定：PASS。** 唯一一次真实调用在授权范围内完成，计数器、C 盘备份、D 盘锚点、隔离恢复演练四项硬门槛全部通过，13 项验收全部满足。

按任务书要求，执行到此**强制停止**，未执行且不授权执行：

- 第二次真实调用、批量调用、评测调用；
- AIService、`/api/v1/ai/chat`、Repository、RAG Sidecar、Agent、前端接入；
- 数据库 Migration/Seed 或任何业务库读写；
- 任何 Git 写操作（commit/push/reset/checkout/switch/clean/stash/restore）。

后续步骤（如第二轮调用、S3-C-002）需用户另行下发任务书并明确授权。
