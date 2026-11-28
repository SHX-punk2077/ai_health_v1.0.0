# 第六阶段 Step 5 · S0 决策与基线冻结报告

> 授权依据：用户 m03808「Step 5 前置审查任务书 v2.1 已正式接受。现在仅授权开始 S0『决策与基线冻结』」。
> 本报告只记录只读核对结果与待决策事项，**不代替任何人工决策**，也未修改任何代码、配置、数据库、索引或 Git 状态。
> 配套文档：`docs/phase6-step5-preflight-review.md`（v2.1 最终版，本报告不改动它）。

## 0. 执行摘要

| 项 | 结果 |
| --- | --- |
| 执行时间 | 2026-11-22 17:27–17:31（Asia/Shanghai） |
| 执行范围 | 只读核对 Git + 工作区 + 环境变量；整理 §9 六项待决策；输出本报告 |
| 代码 / 配置 / 数据库 / 索引 | **零改动** |
| Migration / Seed | **未执行** |
| API Key | **未读取、未设置、未输出**（只判断变量名是否存在） |
| 真实 LLM 调用 | **零次** |
| Git 写操作 | **零次**（HEAD 未变，无 add/commit/push/reset/checkout） |
| 结论 | S0 四项验收标准全部满足；六项决策**仍全部待人工处理**（表内已确认 0 / 待决策 4 / 暂缓 2） |

## 1. 只读核对结果

### 1.1 Git 基线

| 项 | 实测值 | 命令 / 证据 |
| --- | --- | --- |
| 分支 | `main` | `git rev-parse --abbrev-ref HEAD` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` | `git rev-parse HEAD` |
| HEAD 提交时间 | 2026-11-22 14:14:45 +0800 | `git log -1 --date=iso` |
| HEAD 提交说明 | `认领 20261122-0427-0c8b-第六阶段-step-1-知识库数据模型：第六阶段 Step 1 知识库数据模型` | `git log -1` |
| 代码基线 | 自 Step 1 起为 `a2658013` 的内容；`088ae9e`、`ef7859d` 两个提交只改 `ledger/`（任务台账自动记账） | `git show --name-status`（Step 3B 收尾时已核） |
| stash | 0 条 | `git stash list` |
| 工作区 | **111 项 = 44 修改 + 67 未跟踪** | `git status --porcelain` |
| 暂存区 | 0 项（无 staged 变更） | 同上 |
| 已修改文件规模 | 44 files changed, 3403 insertions(+), 169 deletions(-) | `git diff --stat` |
| 空白错误 | 无（exit 0） | `git diff --check` |
| 阶段内提交数 | 0（Step 5 审查与 S0 期间未产生任何提交） | 与 `ef7859d` 对照 |

与 §1 基线（111 = 44 + 67）一致。本报告本身是**新增未跟踪文件**，落盘后工作区变 112（44 + 68），该增量即本报告，不涉及任何既有文件修改。

### 1.2 工作区构成（只读摘要）

- **44 项已修改**：Step 3A–3C、Step 4 及其缺陷修复产生的代码、配置、文档改动（含 `backend/internal/service/ai_service.go`、`backend/internal/repository/ai_repo.go`、`backend/internal/ai/llm/*`、`backend/configs/config.yaml`、`docs/*.md`、`MEMORY.md` 等）。
- **67 项未跟踪**：Step 2–4 新增的 Go/Python 源码、测试、migrations（`000004`/`000005`）、`rag/` 侧 Sidecar 与评测脚本，以及 Step 5 前置审查报告 `docs/phase6-step5-preflight-review.md`。
- 本阶段**未清理、未新增、未删除**任何工作区条目。

### 1.3 环境变量存在性（只读，仅布尔，不读取值）

检查方法：进程级用 `[Environment]::GetEnvironmentVariables('Process').Keys` 取**变量名集合**；User / Machine 级用注册表 `HKCU:\Environment` 与 `HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment` 的 `GetValueNames()` 取**名称列表**。全程只做名称匹配，**未调用任何读取值的 API，未打印、未落盘任何值**。

| 变量 | process | user | machine | 结论 |
| --- | --- | --- | --- | --- |
| `AIH_AI_API_KEY` | False | False | False | 未配置（文档推荐名） |
| `AIH_LLM_API_KEY` | False | False | False | 未配置（config 默认名） |
| `DEEPSEEK_API_KEY` | False | False | False | 未配置 |
| `OPENAI_API_KEY` | False | False | False | 未配置 |
| `AIH_AI_PROVIDER` | False | False | False | 未覆盖，沿用 yaml 的 `mock` |
| `AIH_AI_MODEL` | False | False | False | 未覆盖 |
| `AIH_AI_BASE_URL` | False | False | False | 未覆盖 |
| `AIH_AI_ENABLED` | False | False | False | 未覆盖 |
| `AIH_RAG_BASE_URL` | False | False | False | 未覆盖 |
| `AIH_INTERNAL_TOKEN` | False | False | False | 未配置（Sidecar 内部令牌需另设） |

补充：进程级 `AIH_*` 变量名 0 个、`AI_*` 变量名 0 个；User 作用域共 8 个变量名、Machine 作用域共 20 个变量名，均不含上表任何一项。

**结论**：当前无法从环境读到任何 API Key；即使重新拉起 Go 进程，仍会以 `mock` provider 运行。这与「尚未进行真实调用」一致，也与 §2.3 的前置审查结论一致。

### 1.4 生效配置快照（只读）

| 段 | 键 | 当前值 |
| --- | --- | --- |
| ai | enabled | true |
| ai | provider | `mock` |
| ai | base_url | 空（留空按 provider 预置） |
| ai | api_key | 空（只从环境变量注入） |
| ai | api_key_env | `AIH_LLM_API_KEY` |
| ai | model | 空（留空按 provider 预置） |
| ai | timeout | 30s |
| ai | max_tokens | 1200 |
| ai | temperature | 0.3 |
| ai | history_limit | 10 |
| ai | max_message_chars | 1000 |
| ai | retrieval_top_k | 5 |
| ai | retrieval_candidate_k | 20（rerank 关闭时不生效） |
| ai | max_context_chars | 4000 |
| ai | max_chunk_chars | 800 |
| ai | max_retries | 1 |
| rag | base_url | `http://127.0.0.1:18082` |
| rag | internal_token | 空（由 `AIH_RAG_INTERNAL_TOKEN` 注入） |
| rag | timeout | 10s |
| rag | rerank_enabled | false |
| rag | rerank_max_candidates | 20 |
| rag | rerank_top_k | 5 |
| rag | rerank_max_top_k | 10 |
| rag | max_query_chars | 500 |

说明：`temperature=0.3`、`max_retries=1` 是 S1 的基准值（与 yaml 一致）；代码兜底值当前为 0／0，属 S1 待修差异，本报告不处理。

### 1.5 工具链基线

| 工具 | 版本 |
| --- | --- |
| Go | `go1.27.4 windows/amd64` |
| Python（`rag/.venv`） | 3.12.10 |

## 2. 已确认决策（沿用，不重议）

| # | 决策 | 状态 | 来源 |
| --- | --- | --- | --- |
| A | **DeepSeek 为第一轮唯一真实模型**（`ai.provider=deepseek` + `deepseek-chat`；Qwen/GLM/Moonshot 只保留配置能力，不接入、不测试） | 已确认 | §2.5、§5 P0、§9 清单外 |
| B | **API Key 由人工在本地终端/进程环境配置**，不写入 `config.yaml`、不提交密钥文件、不进报告与聊天记录 | 已确认 | §5 P0、§9 清单外 |

两项均不计入 §9 六项统计（六项表内已确认 0 项）。

## 3. 六项待人工决策（本报告不作决定）

> 状态分布与 §9 一致：**本表内已确认 0 ／ 待人工决策 4 ／ 暂缓 2**。以下「建议」仅为我方意见，**未经你确认不生效**；需要你逐项回复（可只回编号 + 选择）。

### 决策 1｜密钥变量名统一（待人工决策，阻塞 S1）

- **现状**：代码同时认 `AIH_AI_API_KEY`（Load 覆盖，config.go:305-308）与 `api_key_env` 默认的 `AIH_LLM_API_KEY`（config.go:332-336）；README/compose 用前者，yaml 用后者，存在双名。
- **选项**：
  - A（建议）：统一为 `AIH_AI_API_KEY`，`AIH_LLM_API_KEY` 保留为兼容回退并打印 deprecation；
  - B：统一为 `AIH_LLM_API_KEY`（改 README/compose）；
  - C：定义第三名（需同时改代码、yaml、README、compose）。
- **影响**：S1 全部工作以此为前提；变量名定稿前 S1 冻结。
- **请你回复**：选 A / B / C，或给出你自己的命名。

### 决策 2｜真实调用总量与费用上限（待人工决策，阻塞 S3）

- **现状**：无任何配额约束；S3–S6 计划包含连通性（3~5 次）、端到端、安全、异常注入与评测。
- **建议基线**：总调用 **≤200 次**、单次输出 **≤1200 token**（与 `max_tokens` 一致）、超出即停并报告。
- **影响**：决定 S3 起每次授权可覆盖的调用规模与费用；也决定评测集能跑几轮。
- **请你回复**：总次数上限、单次输出上限，是否允许在 S5 评测中突破 200 次（若允许，上限多少）。

### 决策 3｜Citation Validity 是否精确化（待人工决策，影响 S4 指标口径）

- **现状**：`verifyCitations` 在输出满 5 条时 `break`，第 6 条起的合法引用既不返回也不计入 invalid/duplicate；日志只有 `citation_count`/`invalid_citations`/`duplicate_citations`，没有 raw 总数与无效原因。
- **后果**：Validity 只能「近似」且**系统性偏高**（Raw 为下界）。
- **选项**：
  - A（建议）：首轮不改 API，按 §7.3.4 协议用日志三计数对账，报告标注「近似」；
  - B：加 `rawCitationCount`/`invalidCitationReasons`/`messageId`（需改代码与响应契约，属 S4 范围扩张，需单独授权）；
  - C：加字段但只进日志、不进响应。
- **请你回复**：选 A / B / C。

### 决策 4｜是否做 Answer Quality 人工评分（待人工决策，影响 S5 结论强度）

- **现状**：全自动指标（Coverage/Validity/Doc Hit/OOS Refusal/Latency）可脚本化；答案质量与医学表述需要人工判断。
- **建议**：抽 10 题、双人独立评分（0–2 分：正确性/完整性/安全性），无人力则在 S5 报告明确写「未做人工评分」。
- **影响**：决定 S5 结论能否写「答案质量已评估」。
- **请你回复**：做 / 不做；若做，谁评分、是否双评。

### 决策 5｜M1（消息级 repo 缺 user_id）（暂缓，默认不修）

- **现状**：`ai_repo` 的 6 个消息级方法只按 `conversation_id` 过滤，归属校验在 Service 的 `requireConversation`；属纵深防御缺口，非可利用漏洞。
- **默认处理**：登记为已知限制，不在 Step 5 修；要修需单独授权（会改 repo 签名与测试）。
- **请你回复**：维持暂缓 / 改为修（若修，授权范围）。

### 决策 6｜库外问题拒答的证据阈值（暂缓，默认不加）

- **现状**：无相关性阈值，`insufficient_evidence` 依赖模型自觉；mock 下库外拒答率为 0。
- **默认处理**：S5 只统计真实拒答率并报数，不加阈值（加阈值会改变 Step 4 已验收行为）。
- **请你回复**：维持暂缓 / 允许在 S5 试验性加阈值（需说明阈值与回滚方案）。

### 决策与阶段的对应关系

| 决策 | 阻塞的阶段 | 不决策的后果 |
| --- | --- | --- |
| 1 变量名 | **S1** | S1 无法开工 |
| 2 调用规模 | **S3**（首次真实调用） | 无法给出授权边界 |
| 3 Validity 口径 | S4 / S5 报告 | 指标只能写「近似」 |
| 4 人工评分 | S5 结论 | 结论强度受限，需标注「未做」 |
| 5 / 6 | 不阻塞（暂缓） | 保持 Step 4 已验收行为 |

## 4. 基线冻结声明

自本报告起，以下基线在 Step 5 期间视为**冻结**，任何变更都必须在本阶段报告中留痕：

1. **代码基线**：`ef7859d655683f63aad939193440bad2ac6e6aa4`，代码内容等价于 `a2658013`；阶段内不产生提交（Step 5 全程不做 Git 写操作）。
2. **工作区口径**：111 项（44 修改 + 67 未跟踪），S0 报告落盘后 112（+1 未跟踪）；后续每阶段报告都以此累计口径对账。
3. **生效配置**：§1.4 快照（provider=mock、rerank 关闭、temperature=0.3、max_retries=1、top_k=5、candidate_k=20）。
4. **环境变量**：上表 10 项在三个作用域均为未设置；S3 前由人工在本地终端注入 Key，注入动作本身不在基线内。
5. **未修缺陷**：Step 4 报告 §21.1 的 M1–M6 / L1–L7 全部保持未修；S0 不修、不删、不改。

## 5. 未做与未触碰（合规声明）

- 未修改任何代码、配置、数据库、索引；未执行 Migration 或 Seed；未连接数据库。
- 未读取、未设置、未输出任何 API Key（环境变量检查只比对名称）。
- 未调用 DeepSeek 或任何真实 LLM API；未启动 Go API 或 Python Sidecar。
- 未执行 `git add/commit/push/reset/checkout/switch/clean/stash/restore`；HEAD 与工作区内容未因本阶段改变（除新增本报告）。
- 未修改 `docs/phase6-step5-preflight-review.md`；未改 `docs/README.md` 索引（S0 限定「涉及文件：无」，索引登记留待你确认后处理）。

## 6. S0 验收对照（§6.0 / §6 S0）

| 验收标准 | 落实情况 | 结论 |
| --- | --- | --- |
| ① §9 六项全部有明确状态（表内已确认 0 / 待决策 4 / 暂缓 2；清单外 2 项已确认），不得留空、不得代决 | §3 逐项列出状态、选项、影响与「请你回复」，未代替决策 | 满足 |
| ② §2.5 DeepSeek 唯一真实模型、Key 本地配置按已确认处理 | §2 两项标为已确认并注明来源，未重新讨论 | 满足 |
| ③ 基线数字与 §1 一致（111 = 44 + 67） | §1.1 实测 111 = 44 + 67，暂存 0，stash 0，diff --check 0 | 满足 |
| ④ §6.0.1 授权门槛被确认（S0 本身也需人工授权才开始） | 本报告仅在 m03808 明确授权 S0 后执行；§7 说明 S1 起需逐阶段单独授权 | 满足 |

S0 目标中「真实调用规模、指标采集口径、未修缺陷如何处理」三项已整理为决策 2/3/4 与 §4 第 5 条，**等待你裁定**；S0 不自行拍板。

## 7. 下一步（等待审核，不自动推进）

- **当前状态**：S0 交付，等待人工审核；**S1、S2 及后续全部未授权**，本报告不触发任何后续动作。
- **S1 开工前置**：① 你单独授权 S1；② 决策 1（变量名）定稿。
- **S2 开工前置**：单独授权（与 S1 可并行，但必须先于 S3）。
- **S3 开工前置**：S1、S2 验收通过 + 决策 2 定稿 + 你在本地终端注入 Key + 单独授权。
- 若你要调整本报告的表述或补充第 5、6 项决策的新选项，直接指出条目编号即可，我据此修订，不擅自扩大范围。
