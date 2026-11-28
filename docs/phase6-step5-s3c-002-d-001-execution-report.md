# 第六阶段 Step 5 — S3-C-002-D-001 单次真实调用执行报告

- 任务编号：S3-C-002-D-001
- 所属阶段：第六阶段 / Step 5 / S3-C-002
- 任务类型：单次真实 LLM 调用与审计证据闭环
- 执行时间：2026-11-23 09:19:27–09:19:29（+08:00，Asia/Shanghai）
- 报告生成时间：2026-11-23（+08:00）
- 结论：**PASS**
- 真实请求数量：**1 次**（无第二次、无重试）

---

## 1. 授权依据

1. `S3-C-002-D-001` 任务书（m00287）：单次真实调用、证据闭环、禁止第二次调用。
2. 用户明确授权（m00303）：最多 1 次 DeepSeek 请求、Provider/Model/BaseURL/Thinking/max_retries/max_tokens/Prompt/输入上界/预算上限均按批准值；允许构建修复版 llmprobe、允许 PowerShell 父进程包装器、允许创建备份/锚点/证据/报告/README 索引。
3. 用户补充授权（m00421）：因 DSH 运行时会剔除名字含 KEY/TOKEN/SECRET/PASSWORD 的环境变量，授权使用一次性载体变量 `AIH_CARRIER`，由 PowerShell 包装器仅在 llmprobe 子进程环境中映射为 `AIH_AI_API_KEY`；其余 m00303 授权不变。
4. 本报告对应 m00303 中「证据留档授权」与「真实调用授权」，未扩大到任何第二次调用、批量评测、模型切换或 AIService 联调。

## 2. 执行时间

- llmprobe 子进程启动：2026-11-23T09:19:27+08:00
- llmprobe 子进程结束：2026-11-23T09:19:29+08:00
- 调用后备份、隔离恢复演练、调用后锚点均在请求结束后按任务书顺序完成。

## 3. HEAD 与工作区状态

- HEAD：`ef7859d655683f63aad939193440bad2ac6e6aa4`
- 分支：`main`
- 生产源码、测试、配置：本任务未修改，调用前后 SHA-256 一致（见 `20、`21）。
- 说明：工作区存在历史未提交修改与未跟踪文件，均非本任务产生；本任务只新增本报告与 README 一行索引。

## 4. 调用前计数器状态

生产计数器：`D:\GoLand_workspace\Projects\ai_health\backend\.tmp\step5_s3_calls.jsonl`

| 项目 | 调用前 |
|---|---|
| JSONL 字节数 | 442 |
| JSONL 行数 | 2（reserved + result 各 1 条） |
| JSONL SHA-256 | `fdba3eb53ddf3f0ce8eb4f41118ce47d54641962170211845f3f63590eaba908` |
| watermark 字节数 | 100 |
| watermark SHA-256 | `d4cde7c472396a19336e76d214a5bd88274e1b8cdf26dd1c6771a0d88a9c1ca8` |
| used / maxSeq / remaining / limit | 1 / 1 / 199 / 200 |
| lock | 不存在 |
| 未完成 reservation | 0 |
| 重复 seq / 重复 result | 无 |
| 尾部换行 | 完整 |

## 5. 调用前备份 SHA-256

- 备份目录：`C:\Users\32951\ai_health_ops\s3b3_backup\s3c-002-call-001-preflight`
- `step5_s3_calls.jsonl`：442 B，`fdba3eb5…a908`（与源文件一致）
- `step5_s3_calls.jsonl.watermark`：100 B，`d4cde7c4…1ca8`（与源文件一致）

## 6. 调用前锚点 SHA-256

- 锚点：`D:\ai_health_ops\s3b3_anchor\s3c-002-call-001-preflight.json`
- 字节数：2,882
- SHA-256：`8afb358a22013e3ea483e37728c9548e23bc7a608580c65dfa16dbdbd5821dba`
- sidecar：同名 `.sha256`，内容与文件 SHA-256 一致；锚点 JSON 内部不含自身哈希。

## 7. 模型、参数与 Prompt

| 参数 | 实际值 |
|---|---|
| Provider | `deepseek` |
| Model | `deepseek-flash` |
| Base URL | `https://api.deepseek.com` |
| Thinking | disabled |
| max_retries | 0 |
| max_tokens | 1200 |
| temperature | 0.3 |
| Prompt | `请只回复两个字：可用` |
| 请求数量 | 1（p1_text） |
| 输入上界 | 126 tokens（UTF-8 字节域保守上界）≤ 300 |
| 单次预算上限 | USD 0.02 |
| HTTP Transport | 禁 HTTP/2、禁代理、禁重定向跟随、禁 keep-alive，四层超时显式设置 |

## 8. 请求数量

真实请求总数：**1 次**。计数器新增记录只有 seq=2 的 1 对 reservation/result，无 seq≥3 记录，无第二次调用、无失败重试。

## 9. HTTP 状态

HTTP 200。

## 10. Usage

| 字段 | 值 |
|---|---|
| promptTokens | 10 |
| completionTokens | 1 |
| usageVerified | true |
| finish_reason | stop |
| parseOk | true |
| contentPreview | 可用 |

服务端 Usage 完整返回并已核实。

## 11. latencyMs

计数器 result：`latencyMs=1159`。
stdout call 记录：`"latencyMs":1159`。
两者来自同一次 `time.Since` 计算（run.go:249/261/267/281）。

## 12. stdout 与 counter latency 一致性

- stdout latencyMs：1159
- counter result latencyMs：1159
- 一致性：**PASS**（完全相同；不存在一处 0、一处非 0 的情况）

## 13. 实际父进程退出码

- 退出码：0
- 来源：`parent.Process.ExitCode`（PowerShell 包装器通过 `Start-Process -PassThru` 读取实际子进程对象，非推断）
- timedOut：false
- stdout：605 B，SHA-256 `7ded2ab13ec326e072587e6cc5b62f994c1823d2f67c1ce7abee2bcbcbe15191`
- stderr：0 B，SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`
- 退出码证据文件：`llmprobe.exitcode.json`（1,535 B，`e5910858…f0fba`）

## 14. 调用后计数器状态

| 项目 | 调用后 |
|---|---|
| JSONL 字节数 | 885 |
| JSONL 行数 | 4 |
| JSONL SHA-256 | `626f9ef4c9fd55a636c8b1ddfaa49d874a88a1ca3997a32a57513ec7231c1ca7` |
| watermark 字节数 | 100 |
| watermark SHA-256 | `27d5ddcf474220539ef6882add9978301080daaa87bd993e0143b5cbcb958be1` |
| used / maxSeq / remaining / limit | 2 / 2 / 198 / 200 |
| 新增 seq | 仅 2 |
| 新 callId | `s3a-000002-daa9f409`（唯一） |
| reservation/result 配对 | 正确（同 callId、同 seq） |
| 未完成 reservation | 0 |
| 重复 seq | 无 |
| lock | 不存在 |

## 15. 调用后备份 SHA-256

- 备份目录：`C:\Users\32951\ai_health_ops\s3b3_backup\s3c-002-call-001`
- `step5_s3_calls.jsonl`：885 B，`626f9ef4c9fd55a636c8b1ddfaa49d874a88a1ca3997a32a57513ec7231c1ca7`（与生产文件一致）
- `step5_s3_calls.jsonl.watermark`：100 B，`27d5ddcf474220539ef6882add9978301080daaa87bd993e0143b5cbcb958be1`（与生产文件一致）

## 16. 调用后锚点 SHA-256

- 锚点：`D:\ai_health_ops\s3b3_anchor\s3c-002-call-001.json`
- 字节数：7,411
- SHA-256：`9411209629fb067ed18301fa5ec05c8f07dad55c608f17e2362d411cbc95e96f`
- sidecar：同名 `.sha256`，内容与文件 SHA-256 一致；锚点 JSON 内部不含自身哈希。
- 锚点包含：计数器状态、lastSeq/lastCallId/lastStatus、HTTP 状态、Usage、latency、成本上界、备份与 stdout/stderr/exitCode、验证器源码与 EXE 哈希、恢复演练状态。

## 17. 恢复演练结果

- 演练目录：`D:\ai_health_ops\s3b3_anchor\tmp_go_tmp\s3c002_restore_drill_20261123092031`
- 运行器证据目录：`…_runner_evidence`
- 输入：仅调用后 C 盘备份复制的 `step5_s3_calls.jsonl` 与 `.watermark`（不读生产文件、不联网、不读 Key）
- 恢复副本哈希：`626f…1ca7` / `27d5…8be1`，与备份一致
- 验证器：`s3c002verify/1`，二进制 `c4a5e705…2f84`，源码哈希 `fb762bdf…b732`，构建于 `2026-11-22T23:43:03Z`（go1.27.4）
- 运行器退出码：0；验证器实际退出码：0（来源 `parent.ProcessState.ExitCode`）；timedOut=false；allOk=true；运行器 16 项检查全部 ok
- 演练前后恢复文件 SHA-256 不变
- **恢复演练：PASS**

## 18. 实际费用上界

- 输入上界：126 tokens；输出上限：1,200 tokens
- 峰时 cache miss 价格：输入 USD 0.30 / 1M、输出 USD 1.20 / 1M
- 最坏费用：126×0.30/1,000,000 + 1,200×1.20/1,000,000 = USD **0.0014778**
- 单次预算上限 USD 0.02：满足。
- 说明：该值为保守上界，不是服务端精确 tokenizer 计费值；本次实际 Usage 为 10 + 1 tokens。

## 19. 异常与偏差

1. **Key 传递方式偏差（已授权）**：DSH 子进程层会剔除名字匹配 `/KEY|PASSWORD|SECRET|TOKEN/i` 的环境变量（`@deepseek-ai/dsh-subprocess` `lib/index.js:102`、`:120-125`），因此原方案「父终端设置 AIH_AI_API_KEY 让工具子进程继承」结构上不可行。经 m00421 授权，改用一次性载体变量 `AIH_CARRIER`：包装器进程内映射为 `AIH_AI_API_KEY`，仅 llmprobe 子进程可见；值从未打印、未写入文件/日志/报告/命令行，子进程结束后清除。
2. 除上述机制偏差外，无其他偏差：无重试、无第二次请求、无模型/参数/Prompt 改变、无计数器人工修复。
3. stderr 为空；stdout 为预期的人类可读报告 + 机器可读 call/summary JSON。

## 20. 数据库、Git、Key 安全检查

- 数据库 / Redis：未连接、未操作。
- Migration / Seed：未执行。
- Git 写操作：0 次（无 add/commit/push/reset/checkout/stash/clean）。
- API Key：未打印、未输出、未写入任何文件、日志、报告或命令行参数；未读取值或长度；包装器仅做变量名映射，子进程结束后清除。
- 证据文件与本报告已做敏感信息扫描：无 Key 明文、无 Authorization Header。
- 其他 llmprobe 进程：0；计数器 lock：不存在。

## 21. 最终结论

**S3-C-002-D-001：PASS**

| # | 验收项 | 结果 |
|---|---|---|
| 1 | HTTP 200 | PASS |
| 2 | Usage 字段完整且已核实 | PASS |
| 3 | Thinking disabled | PASS |
| 4 | finish_reason 合理（stop） | PASS |
| 5 | parseOk=true | PASS |
| 6 | reservation/result 配对正确 | PASS |
| 7 | stdout latencyMs 与 counter latencyMs 一致（1159） | PASS |
| 8 | 父进程实际退出码已独立保存（0） | PASS |
| 9 | stdout/stderr 已独立保存 | PASS |
| 10 | 调用前后备份哈希一致 | PASS |
| 11 | 调用前后锚点 sidecar 均匹配 | PASS |
| 12 | 独立恢复演练 PASS（验证器实际退出码 0） | PASS |
| 13 | 无 Key 泄漏；无 DB/Redis；无 Git 写 | PASS |
| 14 | 真实请求总数恰好 1 次 | PASS |

**结论边界**：本次成功只证明本次请求链路可用、latencyMs 修复在真实调用中得到验证、本证据链完整性达到要求；不构成对 RAG 检索质量、LLM 回答质量、健康建议安全性、Agent 完成或 Step 5 全部完成的结论。执行完成后立即停止，未授权任何第二次真实调用。
