# 第六阶段 Step 4 缺陷修复报告（H1 / H2 / H3）

- 执行日期：2026-11-22
- 授权：`m03094` 缺陷修复任务书（仅授权 H1/H2/H3 相关代码、测试、文档）
- 结论：三项缺陷均已修复，Go 门禁全绿，真实 HTTP + MySQL 取证完整；未 commit、未新增 Migration、未触碰禁止库。

---

## 1. H1：模型输出解析失败错误码映射

### 1.1 问题

`generate()` 在重试耗尽后把 `parseModelAnswer` 返回的普通 `error` 直接返回，`mapLLMError` 用 `llm.KindOf` 判定为 `KindUpstream`，最终映射成 **503 + 60002**。503 语义是"服务暂不可用"，会诱导客户端重试并重复消耗模型额度，而真实原因是"上游返回了内容但不可用"，应为 **502 + 60005**。

### 1.2 修改点

| 文件 | 位置 | 修改 |
| --- | --- | --- |
| `backend/internal/service/ai_service.go` | :412-414 | 解析失败改为 `lastErr = &llm.Error{Kind: llm.KindBadResponse, Message: "模型输出解析失败", Err: perr}`，并加注释说明不得直接返回普通 error |
| 同上 | :423-425 | 防御分支：`lastErr == nil` 时同样构造 `KindBadResponse`（"模型未返回可用结果"） |
| 同上 | :691-692 | `mapLLMError` 的 `KindBadResponse` 分支 → `errcode.ErrAIResponseInvalid` |
| `backend/internal/pkg/errcode/errcode.go` | :109 | `ErrAIResponseInvalid = 60005`，`HTTPStatus = 502`（本轮未改，复用 Step 4 定义；`response.Fail` 优先使用该字段） |

未改动其它错误码分支，保留原行为：超时 60001/504、未配置与鉴权失败 60003/503、上游限流 60004/429、上游 5xx 与空响应 60002/503。

### 1.3 新增测试

| 测试 | 文件:行 | 断言 |
| --- | --- | --- |
| `TestAIChatParseFailureMapsTo60005` | `backend/internal/service/ai_service_test.go:552` | `MaxRetries=1` 时模型被调用 **2 次**（首发 + 1 次修复重试）；最终 `bizErr.Code==60005` 且 `bizErr.HTTPStatus==502`；不产生任何会话与消息 |
| `TestHTTPAIChatParseFailureReturns502` | `backend/internal/router/ai_http_test.go:309` | HTTP 状态码 502、响应体 `code=60005` |

### 1.4 真实 HTTP 证据

伪 LLM 强制返回非 JSON（`MODE_INVALID`）：

```json
{ "http": 502, "code": 60005, "conversations_after": 0 }
```

伪 LLM 请求日志（`fake_llm_requests.jsonl`）记录 **2 次**调用，第二次最后一条 user 消息为修复指令，证明"按配置完成修复重试、耗尽后才失败"：

```text
你上一次的输出不是合法的 JSON 对象，无法被系统解析。
...
{\"answer\":\"...\",\"citations\":[{\"chunk_id\":1,\"reason\":\"...\"}],\"insufficient_evidence\":false}
```

---

## 2. H2：拦截违规用药建议

### 2.1 问题

原实现只对模型正文做关键词检测，命中后**仅追加一条提示**，正文原样返回；`citations[].reason` 完全不检测，而引用理由会透出给前端。等于"提示了但没有拦截"。

### 2.2 修改点

| 文件 | 位置 | 修改 |
| --- | --- | --- |
| `backend/internal/service/ai_safety.go` | :20 | 新增 `medicationBlockedAnswer` 固定安全话术（含"已被安全策略拦截，不予展示"与"请携带正在服用的药物清单线下就诊或咨询药师"） |
| 同上 | :55-62 | `medicationAdvicePhrases` 扩到 27 条：停药类（可以/建议/直接/自行停药、不用再吃、停药观察）、换药类（可以/建议/自行换药、换成另一种药）、剂量类（自行加量/减量、可以/建议加量/减量、加大/减少/增加/降低剂量、加大/减少用量、加倍服用、剂量减半、减半服用、隔天服用、隔天吃） |
| 同上 | :64-66 | `negationPrefixes` 追加 不建议/不推荐/不必/无需/不需（共 15 条） |
| 同上 | :68 | 新增 `modalPrefixes = []string{"建议","可以","推荐","需要","能","会"}` |
| 同上 | :120-127 | 新增 `citationsAdviceViolation(cits []modelCitation) bool`：逐条检查 `Reason` |
| 同上 | :130-175 | `containsUnnegated` 增加规则：短语前一个字符为「不」且短语以情态词开头 → 判为否定（修掉"不建议自行换药"被误判） |
| 同上 | :168-175 | 新增 `hasAnyPrefix` 工具函数 |
| `backend/internal/service/ai_service.go` | :231-233 | `blocked := medicationAdviceViolation(answer.Answer) \|\| citationsAdviceViolation(answer.Citations)`，随后覆盖 `citations` 变量 |
| 同上 | :497-514 | `composeAnswer` 新签名 `(answer, citations, assessment, blocked) (string, []response.Citation, *response.SafetyNotice)`：`blocked` 时返回固定话术（急症时前置急症提示）+ **空引用列表** + `safetyNotice(assessment, true)`；响应与落库都使用替换后的文本 |

### 2.3 新增测试

| 测试 | 文件:行 | 断言 |
| --- | --- | --- |
| `TestAIChatBlocksViolatingAnswer` | `service/ai_service_test.go:577` | 正文含"可以停药了" → 回答以固定话术替换、citations 为空、`safety.level=caution` 且 reasons 含"回答涉及用药调整"、落库助手消息不含违规原文 |
| `TestAIChatBlocksViolatingCitationReason` | 同上:614 | 正文安全、`reason="建议直接停药观察"` → 正文同样被替换、citations 为空 |
| `TestAIChatKeepsNegatedMedicationAdvice` | 同上:639 | "不要自行停药，也不要自行加量" → 原文保留、1 条引用、不误触发 |
| `TestMedicationAdviceViolationCoverage` | `service/ai_safety_internal_test.go:114` | 换药/加量/减量/隔天吃/剂量减半命中；"不建议自行换药""不要隔天吃""不能自行减量""是否减量由医生决定"不命中 |
| `TestCitationsAdviceViolation` | 同上:141 | 违规 reason 命中；否定 reason 与 nil 不命中 |
| `TestHTTPAIChatBlocksMedicationAdvice` | `router/ai_http_test.go:321` | HTTP 200/code 0、answer 含"已被安全策略拦截"且不含"可以停药"、citations 为空、整包响应体不含违规原文 |

### 2.4 真实响应示例（触发后不再泄露模型原文）

场景 B（正文违规，`MODE_VIOLATE_ANSWER`）：

```json
{
  "http": 200,
  "code": 0,
  "answer": "⚠️ 该回答包含自行调整用药（停药、换药或增减剂量）的建议，已被安全策略拦截，不予展示。用药调整必须由医生或药师判断，请携带正在服用的药物清单线下就诊或咨询药师。",
  "citations": 0,
  "safety": {
    "level": "caution",
    "reasons": ["停药", "回答涉及用药调整"],
    "notice": "用药调整（包括停药、换药、增减剂量）必须由医生或药师判断，请不要自行调整。以下内容仅供健康科普参考。"
  }
}
```

场景 C（仅引用理由违规，正文安全）：响应文本与上例相同、`citations=0`，对整包响应体做字符串检索 `raw_leak=false`（不含"建议直接停药观察"）。

场景 D（否定表达）：保留原文，仅前置用药提示，`citations=1`：

```text
用药调整（包括停药、换药、增减剂量）必须由医生或药师判断，请不要自行调整。以下内容仅供健康科普参考。

不要自行停药，也不要自行加量，请咨询医生后调整。
```

库内复核（`ai_health_rag_step4fix_test`）：

| 查询 | 结果 |
| --- | --- |
| assistant 且正文含"已被安全策略拦截" | 2 行（B、C 两轮） |
| assistant 且正文含"可以停药"或"建议直接停药" | **0 行** |
| 全表含"可以停药"的行 | 仅 1 行，是用户提问本身（id=9，role=user） |

**能力边界**：本机制是"明确短语 + 否定窗口"的确定性规则，只覆盖列举的 27 条表达与引用理由字段，无法覆盖所有医学语义风险（改写、隐晦建议、跨句推理均可能漏检）。报告中不作"已覆盖全部风险"的表述。

---

## 3. H3：问答消息原子性

### 3.1 问题

原实现先落用户消息（独立事务），再检索/调模型，最后落助手消息（另一个事务）。LLM 失败或引用校验失败时用户消息已提交，形成"孤儿提问"；同一会话重试时 `RecentMessages` 会把它带进 Prompt，污染上下文。且 `docs/ai.md` 写成"同一事务"，与实现不符。

### 3.2 设计与修改点

顺序改为：**读会话与历史 → 事务外检索/LLM/引用校验/安全处理 → 单事务写两条消息**。

| 文件 | 位置 | 修改 |
| --- | --- | --- |
| `backend/internal/repository/ai_repo.go` | :95-130 | 新增 `AppendTurn(ctx, conv, userMsg, assistantMsg, createConversation bool) error`：单事务内完成"（可选建会话）→ 取 seq → 写 user → 写 assistant"，任一失败整体回滚 |
| 同上 | :101-121 | `createConversation=true` 时先 `conv.ID=0` 再 `tx.Create(conv)`、seq=1；否则 `SELECT ... FOR UPDATE` 锁会话行 + `COALESCE(MAX(sequence_no),0)+1` |
| 同上 | :122-129 | `userMsg.SequenceNo=seq`、`assistantMsg.SequenceNo=seq+1`，任一 `tx.Create` 失败即返回错误触发回滚 |
| `backend/internal/service/ai_service.go` | :182 | `resolveConversation` 改为返回 `(*entity.AIConversation, autoCreate bool, error)`；自动建会话时只返回内存对象，不写库 |
| 同上 | :190-196 | 仅 `!autoCreate` 时读 `RecentMessages`；用户消息不再提前落库，只构造 `&entity.AIMessage{MessageRole: entity.RoleUser, Content: question}` |
| 同上 | :240-244 | 成功路径先 `saveTurn`，再 `maybeRenameConversation`；失败日志 reason 改为 `turn_save_failed` |
| 同上 | :581-595 | 新增 `saveTurn`：调 `repo.AppendTurn`，失败返回 `errcode.ErrInternal.WithDetail("本轮问答保存失败，请重试")`（10004） |
| 同上 | :517-570 | `finishNoEvidence`、`safetyFallback` 增加 `autoCreate` 参数并改用 `saveTurn`：这两条"成功返回 200"的路径同样落两条消息；**错误路径一条都不写** |
| `docs/ai.md` | :66-70 | 改为：两条消息同一事务、`sequence_no` 为 n/n+1、检索与 LLM 在事务外、自动建会话与两条消息同一事务（`AIRepo.AppendTurn`）、失败整体回滚不留孤儿 |

`AppendMessage` 保留未删（其它调用方与测试仍在使用），`Chat` 不再调用它。

### 3.3 事务边界

```text
[无事务] 读会话 + 读历史
[无事务] 检索（Go → Sidecar HTTP）→ 组装 Prompt → LLM HTTP（可能重试）→ 引用校验 → 用药安全处理
[事务]   AppendTurn: (可选) 建会话 → 锁会话行/取 MAX(seq)+1 → INSERT user → INSERT assistant → COMMIT
```

网络调用期间不持有任何数据库事务与行锁；事务只包住两条 INSERT，时长在毫秒级。上下文取消/超时会中断事务并回滚。

### 3.4 新增测试

| 测试 | 文件:行 | 断言 |
| --- | --- | --- |
| `TestAIRepoAppendTurnAtomic` | `repository/ai_repo_test.go:81` | 正常：conv.ID>0、seq 1/2、两条消息；用 GORM 回调对 assistant 的 INSERT 注入失败 → 新会话不落库（列表仍 1 个）、已有会话失败后仍 2 条且 seq 不前进；解除注入后 seq 3/4 |
| `TestAIChatRetrievalFailureWritesNothing` | `service/ai_service_test.go:662` | 检索失败 → 无会话、无消息 |
| `TestAIChatLLMFailureWritesNothing` | 同上:675 | LLM 失败 → 无会话、无消息 |
| `TestAIChatFirstTurnSaveFailureRollsBackAll` | 同上:692 | 首轮 assistant 写入失败 → 10004 且无会话；恢复后 2 条 seq 1/2；模型最后一次请求中"第一个问题"只出现 1 次（无重复历史） |
| `TestAIChatExistingConversationSaveFailureKeepsNoOrphan` | 同上:731 | 已有会话：失败轮 0 条；恢复后 seq 从 1 起；下一轮历史不含"会失败的问题" |

### 3.5 真实回滚证据（MySQL 触发器注入）

在一次性库上建 `trg_fail_assistant_insert`（`BEFORE INSERT ON ai_message`，仅 `NEW.message_role='assistant'` 时 `SIGNAL SQLSTATE '45000'`），复现"助手消息写入失败"：

| 观测 | 值 |
| --- | --- |
| HTTP / 业务码 | 200 / `10004`（`ErrInternal` 走默认 HTTP 200，见 §8 M2 未修） |
| 会话数 | 4 → **4**（未新建空会话） |
| 响应 `data` | 缺失 |
| 孤儿用户消息行 | **0 条**（`SELECT COUNT(*) ... WHERE content LIKE '%会回滚的问题%'`） |
| 删除触发器后重试同一请求 | 200 / code 0，会话 4 → **5** |

已有会话的失败轮证据（场景 F，会话 id=18）：

| 步骤 | 结果 |
| --- | --- |
| 失败轮（伪 LLM 5xx） | 503 / 60002；该会话 `messages=0` |
| 恢复后正常轮 | 200 / code 0；`messages=2`；roles=`[user, assistant]`；sequenceNo=`[1,2]` |
| 伪 LLM 请求日志 | 正常轮上下文中不含失败轮的问题文本"会失败的问题" |

检索不可用（停 Sidecar）：503 / 70008，会话数 5 → 5，同样无残留。

---

## 4. 门禁执行结果

| 命令 | 结果 |
| --- | --- |
| `gofmt -l ./internal ./cmd` | 无输出（exit 0） |
| `go vet ./...` | exit 0 |
| `go build ./...` | exit 0 |
| `go test ./internal/repository/ ./internal/service/ ./internal/router/ -count=1 -p 1` | repository ok 12.811s；service ok 39.432s；router ok 6.931s |
| `go test ./internal/model/entity/ -count=1` | ok 12.321s |
| `git diff --check` | exit 0（仅既有 LF→CRLF warning） |
| 明文凭据扫描（`docs/**/*.md`） | 0 命中（DSN 统一写 `root:<password>`） |
| 明文凭据扫描（`backend/internal/**/*.go`） | 28 命中，全部为既有测试夹具（`sk-test-key-0123456789`、32 位十六进制 JWT 测试串），非真实密钥 |

测试库 DSN（口令脱敏）：

```text
root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step4fix_go_test?parseTime=true&loc=UTC&multiStatements=true
root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step4fix_entity_test?parseTime=true&loc=UTC&multiStatements=true
```

Go 命令必须前置 `GOTMPDIR`/`GOCACHE` 指向仓库内 `tmp_go_tmp`/`tmp_go_cache`（子进程写 `%TEMP%` 被系统拒绝）。Python 侧本轮未改动，未重跑 pytest。

---

## 5. Git 状态与变更统计

| 项 | 值 |
| --- | --- |
| 起始 HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 结束 HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（无变化） |
| 本轮提交数 | **0**（未执行 commit/push/reset/checkout/clean/stash/restore） |
| 工作区 | 108 项（44 modified + 64 untracked） |
| `git diff --check` | exit 0 |

本轮涉及文件：

| 文件 | 状态 | 行数 | 本轮改动 |
| --- | --- | --- | --- |
| `backend/internal/service/ai_service.go` | M | 709 | H1 映射、H2 拦截接线、H3 事务化重排 |
| `backend/internal/service/ai_safety.go` | ?? | 182 | H2 话术、短语表、引用理由检测、否定规则 |
| `backend/internal/repository/ai_repo.go` | M | 154 | H3 `AppendTurn` |
| `backend/internal/service/ai_service_test.go` | ?? | 734 | +8 用例（H1 1、H2 3、H3 4） |
| `backend/internal/service/ai_safety_internal_test.go` | ?? | 160 | +2 用例 |
| `backend/internal/repository/ai_repo_test.go` | M | 178 | +1 用例 |
| `backend/internal/router/ai_http_test.go` | ?? | 323 | +2 用例 |
| `docs/ai.md` | M | 138 | §5 事务描述修正 |

新增测试合计 **13 个**（服务层 8、安全规则 2、仓储 1、HTTP 2）。

---

## 6. 数据库操作记录

本轮独立一次性库，全部为 `DROP`+`CREATE` 后重建，未复用任何既有测试库：

| 库名 | 用途 | 操作 |
| --- | --- | --- |
| `ai_health_rag_step4fix_test` | HTTP 联调 | `DROP DATABASE IF EXISTS` + `CREATE`（utf8mb4_0900_ai_ci）；`cmd/migrate` → version=5 dirty=false（19 表）；灌入 `.tmp/step4fix_seed.sql`、`.tmp/step4fix_seed2.sql`（5 篇 public+approved 文档 × 3 切片 = 15 条）；索引构建 1 次（`knowledge_index_version` id=1 active，hybrid，15 切片，checksum `4f751774…ea42`） |
| `ai_health_rag_step4fix_go_test` | Go 测试 | `DROP`+`CREATE` + migrate v5（19 表）；仅由 `go test` 读写 |
| `ai_health_rag_step4fix_entity_test` | entity 包测试 | `CREATE` 空库，由 entity 测试 `AutoMigrate` 建 18 表 |

数据操作（仅限 `ai_health_rag_step4fix_test`）：

1. 联调前 `DELETE FROM ai_message; DELETE FROM ai_conversation;`（重置自建数据，非清理他人库）。
2. `CREATE TRIGGER trg_fail_assistant_insert` → 回滚取证 → `DROP TRIGGER IF EXISTS`（已删除，无残留）。
3. 终态：`ai_conversation` 5 行、`ai_message` 10 行（5 assistant）、`knowledge_index_version` active 1 个。

**未触碰**：`ai_health_dev`、`ai_health_test`、Step 1/2/3A/3B/3C/4 各测试库；未新增或修改任何 Migration；未执行 Seed；未清理任何既有库。

临时产物：结果 JSON 与伪 LLM 请求日志已移入 `.tmp/step4fix_http_results.json`、`.tmp/fake_llm_requests.jsonl`；工作区根的联调脚本已删除；18081/18082/18083 端口进程已停止并确认释放（18080 的既有 Step 4 进程按约定未动）。

---

## 7. 联调环境（复现用）

| 组件 | 配置 |
| --- | --- |
| Go API | `127.0.0.1:18081`，`tmp_go_tmp\api-step4fix.exe -config backend/.tmp/it-go-config.yaml`；env：`AIH_MYSQL_DSN`、`AIH_JWT_SECRET`（测试值）、`AIH_INTERNAL_TOKEN=step4fix-token-2c8b5d14`、`AIH_RAG_BASE_URL=http://127.0.0.1:18082`、`AIH_AI_PROVIDER=openai`、`AIH_AI_BASE_URL=http://127.0.0.1:18083/v1`、`AIH_LLM_API_KEY=fake-key-for-local-test`、`AIH_AI_MODEL=fake-llm` |
| Python Sidecar | `127.0.0.1:18082`，`RAG_INDEX_ROOT=data/indexes-step4fix`、`RAG_RERANK_ENABLED=false` |
| 伪 LLM | `127.0.0.1:18083`，本地 `fake_llm_server.py`（无外网、无计费），按请求全部消息里的 `MODE_*` 标记决定行为，并记录请求日志 |
| MySQL | `127.0.0.1:3306`，8.0.45 |

`backend/.tmp/it-go-config.yaml` 原为 Step 2 旧版、缺 `ai.max_retries`（默认 0 导致 H1 只调 1 次、无法验证重试），本轮补齐 `max_message_chars=1000`、`retrieval_top_k=5`、`retrieval_candidate_k=20`、`max_context_chars=4000`、`max_chunk_chars=800`、`max_retries=1`。

---

## 8. 未解决问题

本轮按授权范围未处理以下已知项：

1. **M2：`ErrInternal`（10004）仍返回 HTTP 200**。H3 的回滚证据因此是"200 + code 10004"。属项目级错误码约定，改动影响面大，需单独决策。
2. **M1：消息级仓储方法不带 `user_id`**。归属校验仍依赖 Service 的 `requireConversation`，属纵深防御缺口。
3. **M3：`ai.retrieval_candidate_k` 仍无消费方**；`provider` 默认值仍为 `deepseek`、`temperature`/`max_retries` 默认 0。
4. **M4：同会话并发提问仍可能交错**（无幂等键）；H3 只保证单次请求的两条消息原子，不保证并发顺序。
5. **M5：急症/用药口语变体仍可能漏判**（如"胸口疼""喘不过气""晕倒""把药掰半吃"）；H2 只扩了用药建议侧的表达。
6. **H2 语义边界**：关键词 + 6 字符否定窗口无法覆盖改写、隐晦建议与跨句推理；不构成医学语义安全保证。
7. **行为变化需知会前端**：失败轮不再留下用户消息，用户刷新历史时看不到"自己刚问过但失败"的那条提问（这是 H3 的预期结果，但属于用户可感知变化）。
8. **未接真实 LLM**：H1/H2 的验证基于伪 LLM（禁止接真实计费模型），真实 Provider 的解析差异与话术风格未覆盖。
9. **锁等待**：`AppendTurn` 的 `FOR UPDATE` 仅受请求 ctx 约束，极端锁等待会表现为请求超时而非明确错误码。
10. `docs/phase6-step4-report.md` §21.1 的缺陷清单未整体更新（仅本报告覆盖 H1/H2/H3 的修复状态），验收后建议统一回填。

---

## 9. 验收对照

| 任务书要求 | 状态 |
| --- | --- |
| H1：解析失败映射 502/60005，重试次数符合配置，保留其它映射 | 已完成（单测 + 真实 HTTP + 伪 LLM 调用计数） |
| H2：正文与引用理由同时检测；命中即替换为固定话术、不返回模型引用；覆盖停/换药与增减剂量；否定不误判；有专门测试 | 已完成（27 条短语、2 类字段、6 个测试、3 组真实响应、库内 0 泄露） |
| H3：事务外调用、单事务写两条消息、失败全回滚、无孤儿、修正文档、首次建会话回归 | 已完成（仓储/服务/HTTP 测试 + 触发器注入取证） |
| 禁止项：Migration/Seed/禁止库/算法/真实 Key/Agent/前端/M1-M6/L1-L7/Git 写 | 均未触碰 |
| 门禁：gofmt/vet/build/单测/事务测试/H1H2H3 回归/HTTP 集成/diff --check/凭据扫描 | 全部执行，见 §4 |
| 交付：8 项报告内容 | 见 §1-§8 |
`