# 第六阶段 Step 5 / S3-C-001 审计补充说明

> 任务编号：S3-C-001-ARCHIVE｜所属阶段：第六阶段 / Step 5 / S3-C｜关联任务：S3-C-001
> 创建日期：2026-11-22（Asia/Shanghai）｜性质：审计补充说明，不替代、不覆盖、不修改原始执行报告和原始锚点。
> 本文档只记录审计保留事项，不构成对 S3-C-002、第二次真实调用或任何后续工作的授权。

## 1. 文档基本信息

| 项 | 值 |
| --- | --- |
| 任务编号 | S3-C-001-ARCHIVE |
| 所属阶段 | 第六阶段 / Step 5 / S3-C |
| 关联任务 | S3-C-001（首次单次真实 DeepSeek 调用） |
| 补充文档创建日期 | 2026-11-22 |
| 原始执行报告 | `docs/phase6-step5-s3c-001-execution-report.md`（26,903 B，SHA-256 `f514188c76d90370422ca95ca9b01d31aff5dcd05acf8a05731757b347b1e322`） |
| 原始空基线锚点 | `D:\ai_health_ops\s3b3_anchor\empty-baseline.json`（951 B，SHA-256 `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787`） |
| 原始调用后锚点 | `D:\ai_health_ops\s3b3_anchor\s3c-001-call-001.json`（3,701 B，SHA-256 `8eaa2fb968c59d5e0787099d212e044a7eb8e4c6b77402f1a2aa516b8ce35f2b`） |
| 调用后锚点 sidecar | `D:\ai_health_ops\s3b3_anchor\s3c-001-call-001.json.sha256`（88 B，内容为上述哈希与文件名，匹配） |
| 本文档用途 | 补充记录 S3-C-001 的三项审计保留事项及其对原验收结论的影响 |
| 审计范围 | 仅限验证器源码留档、验证器退出码证据、探针 stdout `latencyMs` 输出字段三项；不含重新执行或重新判定真实调用 |

本文件是审计补充说明，不替代、不覆盖、不修改原始执行报告和原始锚点。原始执行报告、原始空基线锚点、调用后锚点及其 sidecar 的字节内容均未改变；本文档不重新执行 S3-C-001，也不产生新的真实 API 调用。

## 2. 审计结论

S3-C-001 的唯一一次真实 DeepSeek 调用成功，HTTP 200、`finish_reason=stop`，服务端 Usage 返回 prompt_tokens=10、completion_tokens=1 且 `usageVerified=true`；计数器 reservation/result 各 1 条、callId 与 seq 配对正确、used=1 / maxSeq=1 / remaining=199、lock 已释放；C 盘备份两个文件的 SHA-256 与生产计数器一致；D 盘调用后锚点 3,701 B / SHA-256 `8eaa2fb9…5f2b` 且 sidecar 匹配；隔离恢复演练 `allOk=true`，数据一致性检查通过。

最终结论保持：

**S3-C-001：PASS（有审计保留事项）。**

本补充说明不因新增记录而修改原始执行报告的验收结论，也不把保留事项表述为已解决。§3–§5 的三项保留事项必须保留在项目审计记录中。

## 3. 保留事项一：恢复验证器源码未完整留档

### 3.1 事实

- 最终有效恢复演练目录为 `s3c001_restore_drill_20261122_222219`（完整路径 `D:\GoLand_workspace\Projects\ai_health\tmp_go_tmp\s3c001_restore_drill_20261122_222219`）。
- 最终执行的验证器 EXE 为 `tmp_go_tmp\s3c001verify\s3c001verify.exe`，4,531,712 B，SHA-256 `e5c33a7dffac2e3d2e58ff4512745d28dfff3fc1c95e1102f44e6427717e6a33`，构建时间 2026-11-22T22:22:19 +08:00。
- 现存验证器源码为 `tmp_go_tmp\s3c001verify\main.go`，5,086 B，SHA-256 `24b1c2e91308a8e9e0fd7c660e498d9b0712bfe6a5c67156fc0151c2d010711d`，mtime 2026-11-22T22:20:16 +08:00，是**修复前版本**（字段为 `duplicateSeqs`）。
- 修复版源码未回写留档；其构建副本位于 `backend\tmp_s3c001verify`，已随该目录清理而丢失。
- 最终 EXE 的二进制字符串包含 `sharedSeqPairs`、`invalidSeqDups`、`sharedSeqList`，与现存源码的 `duplicateSeqs` 字段不同，说明 EXE 由修复后源码构建。
- 因此，现存源码不能完整复现最终 EXE 的 PASS 判定逻辑；尤其是「reserved 与 result 共用同一 seq」的正确配对判定，现存旧版仍会误判为重复 seq。
- 独立审计已对原始计数器、C 盘备份、D 盘锚点和恢复演练数据重新核对，报告中的数据层 12 项检查全部吻合。

### 3.2 证据

| 证据 | 位置 / 值 |
| --- | --- |
| 原始报告的过程迭代与源码一致性说明 | `docs/phase6-step5-s3c-001-execution-report.md` §9.4 |
| 原始报告的偏差与已知限制第 8 项 | 同上 §16 第 8 项 |
| 最终验证器 EXE | `tmp_go_tmp\s3c001verify\s3c001verify.exe`（4,531,712 B / `e5c33a7d…6a33`） |
| 现存验证器源码（修复前旧版） | `tmp_go_tmp\s3c001verify\main.go`（5,086 B / `24b1c2e9…711d`） |
| 最终演练目录 | `tmp_go_tmp\s3c001_restore_drill_20261122_222219`，仅含计数器副本 2 文件 |
| 演练日志 | `tmp_go_tmp\s3c001_restore_drill_20261122_222219_verifier.log`（810 B，含 `allOk=true`） |
| 独立审计数据层重算 | 原始报告 §15 第 1–4 组，43 条断言全部通过 |

### 3.3 审计判断

数据层一致性有独立证据支持：计数器、备份、锚点与演练副本的字节数与 SHA-256 均可从原始文件逐项重算并吻合。但最终验证器的判定过程缺少完整源码可复现性，无法仅凭现存 `main.go` 重建 `e5c33a7d…6a33` 对应的 PASS 判定逻辑。

不得将本项表述为「验证器源码已修复」或「验证器源码已完整归档」。该项作为审计保留事项记录，不推翻数据层 PASS 结论。

## 4. 保留事项二：验证器退出码证据不完整

### 4.1 事实

- 调用后锚点 `D:\ai_health_ops\s3b3_anchor\s3c-001-call-001.json` 中记录 `restoreDrill.verifierExitCode=0`。
- 演练日志记录 `allOk=true`，但日志仅含 24 项判定结果，不含验证器进程退出码。
- 独立 stdout 文件或父进程退出码文件没有留存。
- 退出码 0 是根据锚点记录并结合 `allOk=true` 推断得到，不是独立捕获的进程退出码。

### 4.2 证据

| 证据 | 位置 / 值 |
| --- | --- |
| 锚点退出码字段 | `s3c-001-call-001.json` 的 `restoreDrill.verifierExitCode=0` |
| 演练日志末项 | `tmp_go_tmp\s3c001_restore_drill_20261122_222219_verifier.log`，`allOk=true` |
| 原始报告说明 | `docs/phase6-step5-s3c-001-execution-report.md` §9.3 末段、§16 第 9 项 |
| 父进程 stdout / 退出码文件 | 未留存（不存在可引用的独立证据文件） |

建议统一标记：

`exit_code_evidence = inferred_not_independently_recorded`

### 4.3 审计判断

恢复演练的数据检查结果有日志记录，且数据层可由独立审计重算；但验证器进程退出码没有独立证据，只有锚点中的记录值与 `allOk=true` 的推断。

不得将推断值描述为已经独立验证的退出码。该项不改变数据层一致性结论，但限制了对「验证器进程以 0 退出」这一事实的独立举证能力。

## 5. 保留事项三：探针 stdout latencyMs 输出缺陷

### 5.1 事实

- 探针 stdout 的 call 记录显示 `latencyMs=0`。
- 计数器 result 记录显示 `latencyMs=375`。
- 调用后锚点 `requestOutcome.latencyMs=375`。
- 原始报告指出 `writeCallReport` 未赋值 `LatencyMS`，而计数器记录路径正确赋值（`run.go:440-457` 与 `run.go:267`）。
- 本次真实请求的延迟记录以计数器 result 和调用后锚点为准。

### 5.2 证据

| 证据 | 位置 / 值 |
| --- | --- |
| 探针 stdout call 行 | `latencyMs=0`（原始报告 §6 原样摘录） |
| 计数器 result 行 | `latencyMs=375`（生产计数器 JSONL 第 2 行） |
| 调用后锚点 | `requestOutcome.latencyMs=375` |
| 代码路径说明 | `docs/phase6-step5-s3c-001-execution-report.md` §15 审计保留意见、§16 第 2 项 |

### 5.3 审计判断

stdout 字段存在输出缺陷，不影响本次 HTTP 200、服务端 Usage、reservation/result 配对和计数器一致性结论。该缺陷仅记录为待后续修复的探针缺陷；本任务不修改 `run.go` 或任何 Go 代码，也不以修复为由重新发起真实调用。

## 6. 对 S3-C-001 原验收结论的影响

| 项目 | 补充审计结论 |
| --- | --- |
| 唯一一次真实请求 | PASS |
| 服务端 Usage | PASS |
| 计数器一致性 | PASS |
| 备份 SHA-256 一致性 | PASS |
| 锚点 SHA-256 一致性 | PASS |
| 恢复演练数据一致性 | PASS |
| 验证器源码可复现性 | 有保留 |
| 验证器退出码独立证据 | 不完整 |
| stdout latencyMs | 已知缺陷，待后续修复 |

最终结论：

**三个保留事项均不推翻本次真实请求和计数器数据一致性结果，但必须保留在项目审计记录中。**

## 7. 后续改进建议

以下仅为建议，不在本任务实施；每项均需另行制定任务书和取得明确授权。

1. 后续恢复演练应同时保存最终验证器源码、EXE、SHA-256、构建命令和退出码证据，确保源码与 EXE 一一对应、可从留档源码复现判定逻辑。
2. 后续恢复演练应将父进程 stdout、stderr 和退出码分别独立落盘，避免以锚点字段或 `allOk` 推断退出码。
3. 修复探针 stdout `LatencyMS` 字段后，增加单元测试，确保 stdout 与计数器记录使用同一延迟值。

## 8. 后续授权边界

本补充说明不构成以下工作的授权：

- S3-C-002；
- 第二次真实 DeepSeek 调用；
- 批量调用和批量评测；
- AIService 切换真实 DeepSeek；
- `/api/v1/ai/chat` 联调；
- RAG、Agent 和前端 AI 对话接入；
- 数据库 Migration/Seed；
- Git 提交或推送。

## 9. 取证方式与只读复核

本文档创建时仅执行只读核对，未修改任何原始证据：

- 复核原始执行报告 26,903 B / SHA-256 `f514188c…e322`，与原始报告记录一致。
- 复核空基线锚点 951 B / `ab578d10…0787`、调用后锚点 3,701 B / `8eaa2fb9…5f2b`，二者 sidecar 均匹配。
- 复核 C 盘备份 `C:\Users\32951\ai_health_ops\s3b3_backup\s3c-001-call-001` 仅 2 文件：JSONL 442 B / `fdba3eb5…a908`、watermark 100 B / `d4cde7c4…1ca8`。
- 复核生产计数器 `backend\.tmp\step5_s3_calls.jsonl` 442 B / `fdba3eb5…a908` 与 `step5_s3_calls.jsonl.watermark` 100 B / `d4cde7c4…1ca8`，与 C 盘备份一致；`.lock` 不存在。
- 复核最终验证器 EXE 4,531,712 B / `e5c33a7d…6a33` 与现存源码 5,086 B / `24b1c2e9…711d`，与原始报告 §9.4 记录一致。
- 复核演练目录仅含 2 个副本文件（442 B / 100 B，哈希与生产一致），日志 810 B / SHA-256 `cb836b832fdb4af78f9634784b7cc9d461e3f4361e1db80e59949d237d596293`，末项 `allOk=true`。
- 未读取任何 API Key 明文，未发起网络请求，未连接数据库或 Redis，未执行 Git 写操作。

本补充说明不改变原始执行报告的正文、原始锚点 JSON、锚点 sidecar 或任何演练证据。
