# 第六阶段 Step 5 · S3 执行计划（修订版 v2 · 方案 A · 待授权）

> **状态：未授权。**
> 本文件是设计与计划，不是执行记录。当前：没有探针代码、没有配置或读取真实 Key、没有发出任何真实模型请求。
> 第七节「授权清单」未逐项确认前，S3 一律视为未授权。

- 修订日期：2026-11-22
- 依据：用户 m04108（S3 执行计划修订与授权前审查任务书）
- 方案：**A —— 零写库 LLM 探针**（已定，不再讨论 B/C）
- 模型：DeepSeek `deepseek-chat`（第一轮唯一模型）
- 本轮改动范围：仅本文档 + [授权前审查报告](./phase6-step5-s3-preflight-review.md)

## 1. 方案 A 的定义与功能边界

### 1.1 探针形态（未来实现，本轮不写代码）

独立命令行程序 `backend/cmd/llmprobe/main.go`，直接调用**现有** `internal/ai/llm` 的 `Client.Generate`：

```text
llmprobe ──> llm.FromConfig(provider=deepseek, model=deepseek-chat)
              └──> openai.go: POST {base_url}/chat/completions
                       └── HTTP 200 JSON ──> ParseResponse ──> 打印统计
```

**明确不经过**以下任何组件：

| 不经过 | 原因 |
| --- | --- |
| `POST /api/v1/ai/chat`、`ai_handler`、`AIService` | 会触发会话归属校验、限流、落库 |
| `ConversationRepository` / `MessageRepository` / `AppendTurn` | 会写 `ai_conversation` / `ai_message` |
| MySQL / Redis | 零写库的前置条件 |
| RAG 检索（`knowledge_retrieval_service`）与 Rerank | S3 不验证检索质量，也不允许改检索逻辑 |
| `prompt.BuildContext` 的片段注入 | 探针用固定短 prompt，不读知识库 |

### 1.2 探针只回答五个问题

1. DeepSeek API 是否连通（TCP/TLS/HTTP 层）。
2. API Key 是否有效（401 vs 200）。
3. 模型是否能返回有效内容（`choices[0].message.content` 非空）。
4. Go LLM Client 是否能解析真实响应（`Generate` 返回结构体且无 `Kind` 错误）。
5. 结构化 JSON 响应是否符合预期（`response_format=json_object` 下 content 可被 JSON 解析、含 `answer` 字段）。

### 1.3 不得外推的结论

**方案 A 的结果不等于完整 AI 问答端到端验收。** 报告措辞必须限定为「真实 LLM 通道连通性与响应结构验证」。

以下项目**不属于** S3-A 验收范围，留待后续单独授权的阶段：

- RAG 检索准确率、Recall@K、MRR。
- 真实回答的引用正确率、Citation Validity。
- 聊天记录持久化、会话归属与用户数据隔离。
- `/api/v1/ai/chat` 完整业务链路（限流、鉴权、错误码映射、降级）。
- 医学正确性与安全性结论。

## 2. 物理调用计数器（核心安全设施）

### 2.1 文件与记录格式

- 路径：`.tmp/step5_s3_calls.jsonl`（`.tmp/` 已被 `.gitignore` 忽略，不进版本库）
- 权限：`0600`（仅当前用户可读写）
- 格式：**append-only JSONL**，一行一条记录，永不修改历史行
- 两种记录：

```json
{"kind":"reserved","callId":"s3-20261122-001","seq":1,"ts":"2026-11-22T18:30:00+08:00","model":"deepseek-chat","provider":"deepseek","status":"reserved"}
{"kind":"result","callId":"s3-20261122-001","status":"success","httpStatus":200,"latencyMs":842,"promptTokens":37,"completionTokens":96,"usageVerified":true,"finishReason":"stop","parseOk":true,"errorKind":""}
```

结果记录只追加、不回写 reserved 行 —— 这样「已占额度」这件事永远不会因为进程崩溃而丢失。

### 2.2 三段式：预登记 → 调用 → 记录结果

| 步 | 动作 | 失败处理 |
| --- | --- | --- |
| ① 预登记 | 取互斥锁 → 读全文求 `max(seq)+1` → 追加 `reserved` 行 → `fsync` → 释放锁 | 写失败 / fsync 失败 → **禁止发送请求**，退出码非 0 |
| ② 调用 | 仅在①成功后调用 `Generate`，超时上限 30s | 超时/断连 → 仍算已占用，记 `unknown` |
| ③ 记录结果 | 追加 `result` 行（success / failed / unknown）+ HTTP 状态、耗时、usage | 结果行写失败 → 视为该次 `unknown`，并停止后续调用 |

### 2.3 额度占用规则

以下**全部占用一次额度**，无例外：

- 请求成功。
- HTTP 401 / 402 / 429 / 5xx。
- 网络超时、连接中断。
- 请求已发出但无法确定服务端是否收到（`unknown`）。

**禁止**：重试释放额度、异常恢复释放额度、删除记录释放额度、把 `reserved` 自动清零。

`reserved` 且没有对应 `result` 的记录 → 视为**已消费**（进程崩溃的正常残留）。

### 2.4 并发与原子性

| 要求 | 设计 |
| --- | --- |
| 防止两个探针抢同一序号 | 独占锁文件 `.tmp/step5_s3_calls.lock`，`O_CREATE\|O_EXCL` 创建；已存在则等待 ≤2s 后 fail-closed 退出（不自动删除他人锁） |
| 计数更新原子 | 单次 `Write` 写整行（含换行）+ `fsync`；不做事后编辑 |
| 写入失败 | 不发送请求 |
| 计数文件损坏 / 无法解析 / 序号重复 / 与 `reserved` 不闭合 | **fail-closed 停止**，不自动重建、不重置为 0 |
| 备份与恢复 | 恢复后的额度 = 所有已知副本中的 `max(seq)`；任何恢复动作都要用户确认，且不得让已消费额度被重复使用 |

**可靠性门槛**：如果无法证明上述机制在 Windows 上成立（锁、fsync、单行 append 的语义），**停止 S3**，不允许退化为「普通追加日志 + 事后统计」。

### 2.5 额度边界

- 首次 S3 授权：**≤5 次物理请求**（不是 200 次）。
- 200 次是第一轮**总体**上限，不是本轮自动额度；S4 或其他真实评测需重新分配并单独授权。
- 剩余额度 = 5 − 已 `reserved` 数；不足 1 时直接退出，不发出请求。

## 3. Token 与费用控制

### 3.1 输入 Token

- **目标**：单次输入 ≤300 Token。这是**目标值，不是已实现的硬限制**——当前没有本地 tokenizer 对任意文本做精确计数。
- 控制手段：探针 prompt 固定、极短、无个人健康数据；三次探针的 prompt 在计划中预先固定（见 §4），执行前人工目测字符数（中文按 1 字符≈1 token、英文按 4 字符≈1 token 粗估），并记录估算方法。
- 若某次实际 `usage.prompt_tokens` 明显超出 300（例如 >600），在报告中标注「估算偏差」，不追认为合规。

### 3.2 输出 Token

- 请求参数 `max_tokens=1200`（生效配置已为 1200）。
- 响应有 `usage.completion_tokens` → 记录实际值，并与 1200 比较。
- 响应**没有** usage → 标记 `usageVerified=false`、结论「无法核实」，**不得**计为「已确认符合上限」。
- 任一次 `completion_tokens > 1200` → 中止（见 §5）。

### 3.3 费用

- 单价来源：DeepSeek 官方定价页（执行前由用户确认当前单价与计费口径），写入授权记录。
- 估算公式：`cost = promptTokens × P_in + completionTokens × P_out`（按官方单位换算）。
- **Token 上限 ≠ 费用上限**：输入 token、缓存命中与否、计价档位都会影响费用，报告中两者分开写。
- 无法确认当前价格 → 标「待核实」并停止调用。
- **调用前预算检查**：按最坏情况（输入 300 + 输出 1200）估算单次上限，累计 5 次不超过用户批准预算；超出则不发请求。
- 预算由用户在授权时给出具体数值；未给数值视为未授权。

## 4. 三步探针流程（固定 prompt）

### S3-1 最短文本请求

- prompt：`请只回复两个字：可用`（固定，无个人数据）
- 目的：验证 API 地址、鉴权、模型名、真实响应、HTTP 状态与耗时。
- 通过判据：HTTP 200、`model` 字段为 `deepseek-chat`、content 非空。
- 不做：不评价回答质量。

### S3-2 结构化 JSON 请求

- prompt：`请只输出一个 JSON 对象，形如 {"answer":"ok","citations":[]}，不要输出任何其他文字。`
- 目的：验证 `response_format={"type":"json_object"}` 是否被接受、content 能否被 JSON 解析、Go Client 的解析路径是否正常。
- 通过判据：HTTP 200、content 可 `json.Unmarshal`、含 `answer` 字段。
- 已知风险：DeepSeek 在 JSON 模式下若输出非法 JSON 会把内容替换为空白，`content` 可能为空而 `finish_reason=stop` —— 出现即记 `failed`（`empty_response`），**不重试**（额度宝贵）。

### S3-3 通用健康问题

- prompt：`高血压患者每天吃盐多少合适？请用两句话回答。`（固定，通用科普，不含个人健康信息）
- 目的：验证普通健康科普问题的文本生成通道。
- 通过判据：HTTP 200、content 非空、`completion_tokens ≤ 1200`。
- 明确不评价：不要求诊断、剂量、个性化建议；不据此宣称医学安全；不进入引用校验。

**执行纪律**：每步结束先看结果再决定是否继续；任一步触发中止条件 → 立即停止，不为了凑满 3 次而继续。总物理调用 ≤5 次（含失败与补救）。

## 5. 强制中止条件（12 条）

1. HTTP 401 鉴权失败。
2. HTTP 402 余额/支付问题。
3. HTTP 429 限流。
4. 连续两次 HTTP 5xx。
5. 输出 token > 1200。
6. 响应缺少关键字段（`choices` / `message.content` / `model`），无法完成必要验证。
7. 发现 Key 或 `Authorization` 头出现在日志、终端回显、文件或报告中。
8. 计数器无法登记或更新（写失败、解析失败、序号冲突、不闭合）。
9. 费用无法核算或超出批准预算。
10. 模型名 / provider / base_url 与授权不一致。
11. 发现必须修改 Prompt、检索、Rerank 或业务代码才能继续。
12. 发现意外数据库连接或写入路径。

中止后：保留全部计数记录、输出失败报告、等待用户决定；**不得**自行换模型、切 Provider、加重试或"再试一次看看"。

## 6. 未来探针的安全要求（开发时强制）

- Key 只从本地环境变量读取；禁止命令行参数传入；禁止写入 YAML。
- 不打印 Key、Key 长度、前缀、`Authorization` 头。
- 不打印完整配置、完整请求体、完整响应。
- 日志字段仅限：调用序号、模型、HTTP 状态、耗时、token usage、结果状态、错误类别。
- 不访问用户健康档案；不连 MySQL / Redis；不执行 Migration / Seed。
- 不修改现有业务代码与 Prompt（探针是新增文件，只 import 现有包）。

## 7. 前置条件与授权清单

前置条件（全部满足才可开发/执行）：

- [ ] 用户明确回复「授权 S3 探针开发」。
- [ ] 用户在**自己的本地终端**设置 `AIH_AI_API_KEY`（本会话只查「已配置/未配置」，不读值）。
- [ ] `ai.provider=deepseek`、`ai.model=deepseek-chat`、`ai.max_tokens=1200`、`ai.max_retries=0`（S3 期间关闭重试，计数确定）。
- [ ] 用户给出本轮**费用预算**（具体金额）与确认的**单价**。
- [ ] `.tmp/step5_s3_calls.jsonl` 不存在或为空；`.tmp/step5_s3_calls.lock` 不存在。
- [ ] 已记录执行前 Git 状态，用于执行后对比。
- [ ] 已确认端口 18081/18082 无残留服务进程（虽然方案 A 不需要起服务）。

授权清单（逐项勾选，缺一即未授权）：

- [ ] 授权开发 `backend/cmd/llmprobe/main.go`（新增，约 120 行，不改现有文件）
- [ ] 授权在 S3 期间把 `ai.max_retries` 临时设为 0（结束后恢复 1）
- [ ] 授权首次物理调用额度：5 次
- [ ] 确认费用预算与单价
- [ ] 确认执行窗口（人工在场，逐步确认）

## 8. 执行步骤与验收

1. 开发探针 → 代码评审 → `gofmt`/`go vet`/`go build` 通过。
2. 干跑（不联网）：计数器预登记/结果/损坏检测/并发锁四个自测，全部通过才允许联网。
3. S3-1 → 检查 → S3-2 → 检查 → S3-3（每步前读额度，每步后追加结果）。
4. 汇总：每个调用的状态、HTTP、耗时、prompt/completion tokens、usageVerified、parseOk。
5. 泄漏检查：确认日志/终端/报告无 Key；`docs` 与 `.tmp` 扫描。
6. 写 `docs/phase6-step5-s3-report.md`（真实数字 + 未做项 + 是否满足 S4 前提）。
7. 恢复临时配置、清理探针进程（若有）、**停止**，等待 S4 授权。

验收标准（S3 自身）：

| # | 标准 |
| --- | --- |
| 1 | 至少 2 次调用 HTTP 200，返回 `deepseek-chat` |
| 2 | 结构化探针输出可被 JSON 解析且含 `answer` |
| 3 | 每次 `completion_tokens ≤ 1200`（无 usage 的记为无法核实） |
| 4 | 物理调用 ≤5 次，计数器无缺口、无 `reserved` 漂移 |
| 5 | 全部日志与文档无 Key |
| 6 | 未新增/修改 Prompt、检索、Rerank、DB、Migration |
| 7 | 报告只声明「通道与响应结构可用」，不外推端到端或医学安全 |
