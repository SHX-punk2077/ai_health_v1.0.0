# PHASE 16 — RAG 证据相关性门控报告

**状态：BLOCKED**

**日期：** 2026-11-27
**阶段：** PHASE 16（修订版任务书；m00852 明确批准执行）
**范围：** 只读核验评分体系、定位门控点、评估可行性；未实施代码。

## 0. 结论摘要

本阶段结论为 **BLOCKED**，原因是**评分依据不足**，不是项目代码构建失败，也不是测试失败或 RAG 服务不可用。

PHASE 15 的 P1-1 仍然成立：当前 `AIService` 只检查检索结果是否为空，不检查切片与问题的相关性。只要 TopK 非空，切片就会进入 Prompt 并调用模型；现有 22 条评测只能证明排序质量，不能给出“相关 / 不相关”的绝对判定边界。FAISS 余弦、BM25、RRF、Rerank logit 四种分数的量纲和语义不同，当前代码也没有任何相关性阈值配置。若强行写一个 0.5 或 0.6 之类的阈值，就是编造证据，违反 m00852 的明确要求，因此停止实施并报告 BLOCKED。

本阶段未修改任何源码、测试、配置或前端文件；未执行 Go 构建/测试、Docker、MySQL、Redis、DeepSeek、Python 服务、后端/前端启动或 Playwright。唯一新增文件是本报告；临时探针目录已删除。

## 1. Git 基线（执行前）

| 项目 | 实测值 |
| --- | --- |
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 目标报告是否存在 | 否（执行前复核） |
| `git status --short` | 209 行：208 行既有状态 + 1 行本阶段临时目录 `.p16probe/` |
| 既有状态拆分 | 54 modified + 154 untracked = 208 |
| `git status --short -uall` | 7,098 行：7,097 条状态 + 1 条权限警告 |
| `-uall` 既有状态拆分 | 54 modified + 7,036 untracked = 7,090；另有本阶段临时文件 7 个 |
| `git diff --check` | 54 条 LF/CRLF 警告，0 条 whitespace error |

`-uall` 的权限警告原文为：

```text
warning: could not open directory 'rag/tmpufo_nwon/': Permission denied
```

因此 `-uall` 对 `rag/tmpufo_nwon/` 的未跟踪文件计数不完整，报告中的 7,090 只能视为**可枚举部分**的下界，不能声称覆盖该目录。既有 54 个 modified 和 7,036 个 untracked 均非本阶段产生；本阶段没有恢复、清理或改写任何既有 dirty/untracked 内容。

## 2. 评分机制调查

### 2.1 检索与重排序链路

`KnowledgeRetrievalService.Retrieve`（`backend/internal/service/knowledge_retrieval_service.go:123-250`）的顺序是：校验入参 → `Hybrid` 混合检索 → 可选 Rerank → 回表校验 → 组装 `RetrievalResult`。

- 混合检索由 Python Sidecar 完成：FAISS 向量召回 + BM25 关键词召回，再用 RRF 融合（`rag/app/index/registry.py:84-123`）。
- Rerank 是独立的 Cross-Encoder 调用，只在 `rag.rerank_enabled` 为 true 时启用；当前 `backend/configs/config.yaml:60` 为 `rerank_enabled: false`，`backend/internal/config/config.go:316-333` 也把未配置默认值定为 false。
- Go 侧只保留 Sidecar 返回的原始分数，不重新计算相关性，也不做阈值过滤。

### 2.2 四种分数的实际语义

| 信号 | 代码位置 | 语义 | 范围/方向 | 能否直接作绝对阈值 |
| --- | --- | --- | --- | --- |
| FAISS 向量分 | `rag/app/index/rrf.py:3`；`rag/app/index/registry.py:75-77` | 向量相似度原始值；RRF 注释明确写的是余弦相似度 | 取决于 embedding 与索引度量，未校准 | 不能；不同 query、不同 embedding 下不可比 |
| BM25 分 | `rag/app/index/bm25.py:103-126` | 关键词加权的原始 BM25 分；`:124` 累加 `idf * tf * (k1+1) / denominator` | 取决于语料、文档长度、query 词项；`:126` 只过滤 `score > 0` | 不能；没有跨语料/跨 query 的固定边界 |
| RRF 分 | `rag/app/index/rrf.py:1-12`、`:39-76` | 纯名次融合：`RRF(d) = Σ_i 1 / (k + rank_i(d))`，`k=60`，rank 从 1 开始 | 单通道第 1 名约 `1/61=0.016393`，双通道第 1 名约 `2/61=0.032787`；只反映名次 | 不能；与“是否相关”没有单调映射 |
| Rerank 分 | `rag/app/rerank/model.py:1-7`；`rag/app/rerank/service.py:1-7`、`:144-236` | Cross-Encoder 原始 logit；代码明确“不做 sigmoid 归一化、不解释为概率” | 可正可负；只用于本次候选内部排序 | 不能；未校准，且默认关闭 |

RRF 的关键证据是它只使用名次：`rag/app/index/rrf.py:56-71` 对每个 chunk 只加 `1/(k+rank)`，完全不读取内容相关性。一个完全无关但排在第 1 的切片，与一个高度相关且排在第 1 的切片，RRF 分完全相同。

Rerank 的关键证据是它只排序、不判定：`rag/app/rerank/service.py:203-206` 按 `-scores` 稳定排序；`:293-303` 的 `_validate_scores` 只拒绝数量不一致、非数字和非有限值，没有任何相关性阈值。

### 2.3 Go 侧没有阈值，也没有区分“缺失”和“0”

`backend/internal/rag/client.go:81-93` 的 `HybridHit` 中：

- `FaissScore`、`Bm25Score` 是 `*float64`，缺失时为 nil；
- `RRFScore` 是 `float64`，缺失时 JSON 零值就是 0，无法与真实 0 分区分。

`backend/internal/service/knowledge_retrieval_service.go:321-347` 的 `itemsFromHits` 用 `derefFloat(hit.FaissScore)`、`derefFloat(hit.Bm25Score)` 把 nil 变成 0；`:351-394` 的 `itemsFromRerank` 直接赋值 `RRFScore` 和 `RerankScore`，没有有限性校验。`backend/internal/rag/client.go:172-180` 的 `Hybrid` 只校验 hits 数量不超过 topK，不校验分数是否合法。

这意味着：即使未来写一个门控，现有的 `RetrievalItem` 也无法可靠表达“分数缺失”。如果直接拿 `RRFScore > threshold` 判断，缺失值会被当作 0 分，可能误判；如果拿 `FaissScore`/`Bm25Score` 判断，nil 也会被当作 0。必须先修数据表达或在校验层 fail-closed，不能在本阶段用一个不完整的数据模型硬做。

### 2.4 配置与代码中不存在相关性阈值

在 `backend/**/*.go` 搜索 `min_score|minScore|score_threshold|ScoreThreshold|relevance_threshold|RelevanceThreshold|min_relevance|MinRelevance` 无命中；搜索 `threshold` 只命中 `backend/internal/config/config.go:38` 的 `SlowThreshold`，那是数据库慢查询阈值，与 RAG 无关。Python 侧 `threshold` 只命中 `rag/app/cleaners/cleaner.py:92-93` 的重复行清洗阈值，也与检索相关性无关。

`backend/internal/config/config.go:73-111` 的 `AIConfig` 只有 `RetrievalTopK`、`MaxContextChars`、`MaxChunkChars` 等预算字段，没有相关性阈值；`RAGConfig`（`:312-323`）只有重排序开关、候选数、TopK 上限等字段，也没有阈值。

### 2.5 既有评测证据

`docs/phase6-step3c-report.md:521-536` 的评测是 22 条查询、5 篇文档、15 条切片，指标为 Top-1/Top-3/Top-5、MRR、Recall@5、nDCG@5；RRF 的 Top-1/MRR 为 0.9545/0.9773，Rerank 为 1.0/1.0。

该评测集 `rag/eval/retrieval_eval_set.json:33-42` 每条 query 只有 `expectedDocuments`，没有逐切片的相关性等级，也没有显式的“不相关切片”标签。它回答的是“相关文档有没有排进前 K”，不是“某条切片是否足够相关到可以进入模型”。

报告本身也明确限制了外推：`docs/phase6-step3c-report.md:559-560` 写“样本量小……提升幅度不应外推”；`:644-645` 写“22 条样本、5 篇文档、二元标注，不足以支撑……结论”。

Rerank 的 distractor 例子（`docs/phase6-step3c-report.md:484-487`）更能说明问题：干扰文档被排到第 2，分数为 -4.70；正例排第 1，分数为 7.66 或 7.235431。它证明“排序有区分度”，但同时证明“分数可以是负数、不是概率”；仅凭这一个例子无法确定“-4.70 是否应被拒绝”，更无法确定一个通用阈值。

因此，现有证据只能支撑“相对排序”，不能支撑“绝对相关性判定”。

## 3. 判定依据：为什么不能编造阈值

任务要求“无关切片不得进入 DeepSeek”“有效证据必须来自本轮真实检索”“部分有效时只把有效切片送入模型”。这要求一个确定性的相关性判定，而不是让模型自己看。逐个方案评估如下：

1. **RRF 绝对阈值**：不可行。RRF 只编码名次；只要检索返回了 TopK，就一定有排名和正 RRF 分。无关切片也可以排第 1。设阈值只能做到“全部通过”或“全部拒绝”，无法区分内容。
2. **FAISS 余弦阈值**：不可行。余弦相似度没有跨 query、跨 embedding 的校准；同一个分数在不同问题下可能意味着不同相关性。现有代码和评测也没有给出阈值或负样本分布。
3. **BM25 阈值**：不可行。BM25 分量纲随语料、文档长度、query 词项变化；`:126` 只过滤了 `score > 0`，这不是相关性阈值。
4. **Rerank logit 阈值**：不可行。它是原始 logit，不是概率；默认关闭；现有 22 条评测只做排序指标，没有阈值曲线、没有精确率/召回率、没有标注的负样本。用一个 logit 边界会把“排序能力”误当成“判定能力”。
5. **只保留 Top-1**：不可行。它没有证据支持，而且会丢掉同一问题的多条有效切片；同时 Top-1 仍可能完全无关。
6. **关键词重合/规则启发式**：不可行。它会引入新的、未校准的判定逻辑；中文分词、同义词、否定句都会导致误杀或漏放，且没有评测支撑。
7. **让 DeepSeek 自己判断**：违反核心要求。无关切片已经进入 Prompt 和模型调用，再让模型说“资料不足”并不能满足“无关切片不得进入 DeepSeek”。
8. **只改 Prompt 让模型更保守**：同样不满足。它依赖模型行为，不能确定性阻止无关切片进入上下文，也没有可验证的调用次数/切片集合断言。
9. **固定阈值 0.5/0.6/某个经验值**：这是编造。m00852 明确要求评分依据不足时停止并报告 BLOCKED，不得编造阈值。
10. **相对分数差/分位数**：仍需要标注和校准来决定“差多少算无关”；没有证据时只是把拍脑袋藏得更深。

结论：在不引入新的标注数据、校准流程或外部模型的前提下，无法可靠实现“无关切片不得进入 DeepSeek”。按 m00852 的指令，本阶段选择 **BLOCKED**，并提出最小可行设计（§13），而不是写一个不可信的门控。

## 4. 门控位置与调用链（仅设计，未实施）

### 4.1 单点位置

所有生成式入口最终都进入 `AIService.chatWithContext`（`backend/internal/service/ai_service.go:199`）。当前关键顺序是：

```text
:255  retrieval, err := s.retriever.Retrieve(...)
:257  if err != nil { 急症 → safetyFallback；否则 mapRetrievalError }
:265  if retrieval == nil || len(retrieval.Items) == 0 { finishNoEvidence(empty_retrieval) }
:268  built, docs, err := s.buildContext(ctx, retrieval)
:273  if len(built.Chunks) == 0 { finishNoEvidence(no_valid_chunk) }
:283  messages := s.buildMessages(...)
:285  gen, answer, err := s.generate(...)
:294  citations := s.verifyCitations(...)
```

未来门控应插在 `:267` 之后、`:268` 之前：先过滤 `retrieval.Items`，再让 `buildContext` 只看到保留下来的切片。这样 `buildMessages`、`generate`、`verifyCitations` 都自然只接触有效证据。

### 4.2 设计草案（未落地）

```text
items := retrieval.Items
kept, stats := evidenceFilter.Filter(items)
if len(kept) == 0 {
    meta.ContextChunks = 0
    return s.finishNoEvidence(..., meta, ..., "no_relevant_evidence")
}
retrieval.Items = kept
```

约束：

- 过滤必须是确定性的、可解释的，不能调用第二个模型或外部服务；
- 过滤只能在检索成功之后进行；检索异常仍走 `RETRIEVAL_ERROR`，不能被改写成 `no_evidence`；
- 全被过滤时必须在 `s.generate` 之前返回，模型调用次数必须为 0；
- 部分保留时，`built.Chunks` 和 `verifyCitations` 只能看到保留切片，引用集合不能包含被过滤切片；
- 不改变 `ChatAnswer`/`AgentChatAnswer` 的 JSON 字段，不向前端暴露原始分数；
- 缺失/非法分数必须明确 fail-closed，不能把 nil 当作 0 分放行。

本阶段没有实现这段代码，也没有新增 `evidenceFilter` 类型。

## 5. 生成式入口覆盖（静态核验）

| 入口 | 代码位置 | 到门控的路径 | 是否覆盖 |
| --- | --- | --- | --- |
| HTTP 问答 | `backend/internal/handler/ai_handler.go:104` | `AIService.Chat` → `chatWithContext` | 是 |
| HTTP Agent | `backend/internal/handler/ai_handler.go:122` | `AIAgentService.Chat` | 是（见下） |
| AIService.Chat | `backend/internal/service/ai_service.go:184-186` | `chatWithContext(..., false)` | 是 |
| ChatWithContext | `backend/internal/service/ai_service.go:190-192` | `chatWithContext(..., false)` | 是 |
| ChatWithSensitiveContext | `backend/internal/service/ai_service.go:195-197` | `chatWithContext(..., true)` | 是 |
| Agent KNOWLEDGE_QA | `backend/internal/service/ai_agent_service.go:94-104` | `s.ai.Chat` → `chatWithContext` | 是 |
| Agent PERSONAL_HEALTH | `backend/internal/service/ai_agent_service.go:106-140` | 授权后 `ChatWithSensitiveContext` → `chatWithContext` | 是 |
| Agent SPORT_RECOMMENDATION | `backend/internal/service/ai_agent_service.go:142-174` | 低风险且非空后 `ChatWithSensitiveContext` → `chatWithContext` | 是 |
| 内部检索接口 | `backend/internal/handler/knowledge_retrieval_internal_handler.go:43-60`；路由 `backend/internal/router/v1_internal.go:31-33` | 只返回 `RetrievalResult`，不调用模型 | 不适用（不是生成入口） |

非测试代码中只有两处 `.Retrieve(`：`backend/internal/handler/knowledge_retrieval_internal_handler.go:55` 和 `backend/internal/service/ai_service.go:255`。内部检索接口受 `InternalAuth` 保护（`backend/internal/router/v1_internal.go:32`），不挂 JWT，也不进入 `/api/v1` 对外命名空间；它不会调用 DeepSeek。生成式入口只有 `AIService.chatWithContext` 一条主路径。

结论：只要门控放在 `chatWithContext`，静态上可以覆盖普通问答和三个 Agent 分支；但这是**设计覆盖**，不是已实现或已运行验证。

## 6. 当前无证据路径与模型调用

当前只有两种“没有证据”的确定性路径：

1. `retrieval == nil || len(retrieval.Items) == 0` → `finishNoEvidence(..., "empty_retrieval")`（`:265-267`）。
2. `buildContext` 之后 `len(built.Chunks) == 0` → `finishNoEvidence(..., "no_valid_chunk")`（`:273-275`）。

`finishNoEvidence`（`:617-648`）不调用 `s.generate`：返回的 `Citations` 为 `[]`、`Mode` 为 `no_evidence`、`InsufficientEvidence=true`、`EvidenceStatus=none`、`Model` 为空、`Usage=nil`，并先通过 `saveTurn` 保存本轮会话。

`TestAIChatNoEvidenceWithoutLLMCall`（`backend/internal/service/ai_service_test.go:263-281`）对“空 Items 不调用模型”做了断言；`TestAIChatDropsChunksOfUnapprovedDocument`（`:283-299`）对“文档被剔除后不调用模型”做了断言。这些测试存在，但本阶段**未运行**。

关键缺口是：**非空检索结果没有相关性检查**。`buildContext`（`:378-424`）只按 `DocumentID` 查公开文档，文档不存在才剔除；`prompt.BuildContext`（`backend/internal/ai/prompt/prompt.go:59-109`）只按字符预算截断；`verifyCitations`（`:531-593`）只检查引用是否属于本轮 `built.Chunks`。三者都不判断内容是否相关。因此，只要 TopK 里有切片且文档存在，模型就会被调用，P1-1 未解决。

## 7. 引用与上下文边界

- `buildContext` 把 `RetrievalItem` 转成 `prompt.Chunk`，保留 `RRFScore`、`RerankScore`，但只用于 Prompt 渲染；`prompt.Chunk` 的分数不暴露给前端。
- `verifyCitations` 的允许集合是 `built.Chunks`，只接受本轮真正进入 Prompt 的 chunk_id；id 为 0、重复、未知、文档缺失都会被丢弃，最多 5 条。
- 引用的标题、来源名、来源 URL 来自数据库公开文档记录，模型只提供 chunk_id 和 reason，不能自造标题或链接。
- `response.RetrievalMeta`（`backend/internal/dto/response/ai.go:44-53`）明确不返回任何相关性分数，只返回 strategy/candidateCount/returnedCount/contextChunks/rerankUsed/degraded/indexVersionId。
- 引用不持久化：`backend/internal/model/entity/ai_message.go` 的助手消息只有 content/model/token 等字段，没有 citations；历史回看不会恢复引用。

如果未来门控只保留有效切片，`verifyCitations` 自然只能看到保留集合；但本阶段没有修改这些结构，也没有新增引用过滤逻辑。

## 8. 状态与急症语义

| 情况 | 当前行为 | 门控必须保持 |
| --- | --- | --- |
| 检索异常（普通） | `mapRetrievalError`；不落库 | 仍是 `RETRIEVAL_ERROR`，不能变成 `no_evidence` |
| 检索异常（急症） | `safetyFallback("retrieval_error")`，`mode=safety_fallback`、`citations=[]`、`insufficient_evidence=false` | 不变 |
| 检索为空 | `finishNoEvidence("empty_retrieval")`；不调模型 | 不变 |
| 有效文档为空 | `finishNoEvidence("no_valid_chunk")`；不调模型 | 不变 |
| 门控后全被过滤 | 当前不存在 | 应走 `finishNoEvidence`，不调模型，citations 空 |
| 模型失败（普通） | `mapLLMError`；不落库 | 仍是 `MODEL_ERROR`，不能变成 `no_evidence` |
| 模型失败（急症、非 quota） | `safetyFallback("llm_error")` | 不变 |
| 正常生成 | `mode=model`，引用经 `verifyCitations` | 引用只能来自保留切片 |

`finishNoEvidence` 的 `mode=no_evidence`、`insufficientEvidence=true`、`citations=[]` 语义（`:633-647`）与 `safetyFallback` 的 `mode=safety_fallback`、`insufficientEvidence=false`（`:664-678`）必须保持可区分。静态代码显示这一点已成立；本阶段未做运行时回归。

## 9. conversationId 与连续提问

- `agentChatRequest`（`backend/internal/service/ai_agent_service.go:177-188`）只把 `conversationId` 解析为 `*uint64`；空字符串表示新会话，非法/0 返回 400。
- `resolveConversation`（`backend/internal/service/ai_service.go:339-356`）对已有会话做用户归属和状态校验；`requireConversation`（`:359-374`）把“不存在”和“不属于当前用户”统一为同一个错误，避免探测。
- `finishNoEvidence` 仍调用 `saveTurn`，因此“门控后无证据”不会丢失 conversationId，也不会留下空会话；用户还能继续在同一会话提问。
- `finishNoEvidence` 还会调用 `maybeRenameConversation`，标题逻辑与正常路径一致。

结论：从静态调用链看，在 `chatWithContext` 内做门控并复用 `finishNoEvidence` 不会破坏 conversationId 语义；但本阶段没有实现，也没有运行多轮 HTTP 测试，因此标记为 **NOT VERIFIED（运行时）**。

## 10. 测试结果

**本阶段没有运行任何测试。** 没有代码变更，因此也没有新增门控测试；在 BLOCKED 状态下写一套依赖未校准阈值的测试，本身就会把假设固化成“通过”。

已静态盘点的相关测试（均未执行）：

| 测试 | 位置 | 覆盖点 |
| --- | --- | --- |
| `TestAIChatNoEvidenceWithoutLLMCall` | `backend/internal/service/ai_service_test.go:263-281` | 空检索不调用模型、mode/no evidence |
| `TestAIChatDropsChunksOfUnapprovedDocument` | 同文件 `:283-299` | 文档剔除后不调用模型 |
| `TestAIChatSafetyFallbackOnRetrievalError` | 同文件 `:301` | 急症检索异常回退 |
| `TestAIChatMapsRetrievalError` | 同文件 `:324` | 普通检索异常映射 |
| `TestAIChatMapsLLMError` | 同文件 `:338` | 模型异常映射 |
| `TestAIChatHistoryIsNotDuplicated` | 同文件 `:418` | 多轮历史 |
| `TestAIChatFirstTurnSaveFailureRollsBackAll` | 同文件 `:691` | 首轮事务回滚 |
| `TestAIChatExistingConversationSaveFailureKeepsNoOrphan` | 同文件 `:730` | 既有会话失败不产生孤儿 |
| 检索服务测试 | `backend/internal/service/knowledge_retrieval_service_test.go` | hybrid/rerank/降级/回表等 |

这些测试的实际执行需要 MySQL（`openKBTestDB` 依赖 `AIH_TEST_MYSQL_DSN`）或其他环境；本阶段未启动 MySQL/Redis，也没有运行 `go test`。因此测试状态是 **NOT VERIFIED**，不是 PASS，也不是 FAIL。

## 11. 前端

静态审查 `frontend/src/views/ai/ChatView.vue`：

- `:248-264`：只要 `answer.mode === 'no_evidence'` 或 `evidenceStatus === 'none'` 或 `insufficientEvidence`，显示 warning“现有知识资料不足以支持完整回答，请谨慎参考。”；否则 `citations.length === 0` 显示 info“本次回答没有可展示的知识库引用。”
- `:274-290`：只有 `citations.length` 非 0 才渲染“知识来源”；空引用不会保留旧来源。
- `:156-164`：`safeSourceURL` 只允许 http/https。

因此，如果未来门控保持现有 `ChatAnswer` 语义（`mode=no_evidence`、`insufficientEvidence=true`、`citations=[]`），前端**不需要为门控单独改动**。但本阶段没有修改前端，也没有运行 `npm run type-check`、`npm run build` 或浏览器测试；前端构建/运行状态为 **NOT VERIFIED**。

## 12. 修改文件

| 类别 | 数量 | 说明 |
| --- | --- | --- |
| Go 源码 | 0 | 未修改 |
| Go 测试 | 0 | 未修改、未新增 |
| 配置/Dockerfile | 0 | 未修改 |
| 前端 | 0 | 未修改 |
| 新增报告 | 1 | `docs/phase16-rag-evidence-relevance-gate-report-2026-11-27.md` |
| 临时探针 | 1 个目录 | `.p16probe/`，仅用于 Git 只读采集；最终删除 |

本阶段没有修改 PHASE 14 的运动授权实现，没有触碰 PHASE 17 的 legacy 索引/Hybrid 兼容问题，也没有修改任何既有报告。

## 13. 最小可行设计与解锁条件

如果未来要真正修复 P1-1，最小可行路径如下；本阶段只提出设计，不构成执行授权。

### 13.1 先建立可校准的证据集

1. 在现有公开语料上建立带标注的 query-切片对，至少包含：相关、部分相关、不相关、同主题干扰、完全域外五类；标注必须独立于调参，先冻结再评测。
2. 对每条 query 记录所有候选切片的判定，而不只是 `expectedDocuments`；这样才能计算某个阈值下的误放率（无关切片进入模型）和误杀率（有效切片被丢弃）。
3. 保留现有 22 条评测集作为排序回归，不把它冒充相关性校准集。

### 13.2 选定一种分数量纲并校准

1. 优先使用 Rerank 分数：它比 RRF 更接近内容相关性；但必须先启用、固定模型版本，并确认其 logit 在标注集上的分布。
2. 若 Rerank 不可用，则单独校准 FAISS 余弦或 BM25，不得把不同算法的原始分放进同一个阈值。
3. 在开发集上画 ROC/PR 或至少阈值-误放率/误杀率曲线，选择一个有明确操作点的阈值；报告必须给出该操作点的样本量、置信区间和失败案例。
4. 阈值作为显式配置冻结，记录单位、模型版本、索引版本和适用语料；索引/模型变化时重新校准，不得静默沿用。

### 13.3 实现与回归

1. 在 `chatWithContext` 的 `:267` 与 `:268` 之间加入纯函数门控；过滤后为空走 `finishNoEvidence`，部分保留只把保留切片交给 `buildContext`。
2. 缺失/非法分数 fail-closed；不能把 nil 当 0 分放行。
3. 不改变 `ChatAnswer`/`AgentChatAnswer` API；不暴露分数；不新增模型调用；不修改 Python 服务（若阈值必须依赖 Python 侧新产物，则停止并另行授权）。
4. 至少覆盖以下 15 类测试：空检索不调模型；全部无效不调模型；部分有效只传有效切片；无效切片不进模型上下文；无证据 citations 空；无证据不生成引用；`RETRIEVAL_ERROR` 与 `NO_EVIDENCE` 区分；模型失败仍 `MODEL_ERROR`；急症回退不回归；不同分数方向不误判；缺失/非法分数不误判；普通 QA 不读 HealthContext；Agent 复用 RAG 同样过门控；conversationId 连续提问不回归；前端正确展示无证据且不保留旧引用。测试必须断言模型调用次数、传入切片集合、返回 citations 集合和 HealthContext 读取次数，不能只断言 `no_evidence` 字符串。
5. 运行 Go 测试、前端类型检查/构建和必要的离线评测；MySQL/Redis/真实 DeepSeek 若未授权，标记 NOT VERIFIED，不得用 mock 结果冒充集成通过。

### 13.4 解锁条件

只有同时满足以下条件，才应另立执行 Prompt 并请求单独授权：

- 有冻结的标注集和可复核的校准报告；
- 阈值有明确单位、适用模型/索引版本和失败边界；
- 单点门控覆盖所有生成式入口；
- 15 类测试和回归通过；
- 不改变现有 API、授权、急症和 conversationId 语义；
- 不引入第二模型、额外 DeepSeek 调用或外部服务。

在这些条件满足前，继续实施只会把“拍脑袋阈值”写进生产链路，因此本阶段停止。

## 14. 证据矩阵

| 项目 | 状态 | 证据/说明 |
| --- | --- | --- |
| RRF 只使用名次、不是相关性概率 | VERIFIED（静态） | `rag/app/index/rrf.py:1-12`、`:56-71` |
| Rerank 是原始 logit、非概率 | VERIFIED（静态） | `rag/app/rerank/model.py:5`、`rag/app/rerank/service.py:5` |
| 不同算法分数不可直接比较 | VERIFIED（静态） | `rrf.py:3-11`、`client.go:144`、`prompt.go:28` |
| 代码/配置无相关性阈值 | VERIFIED（静态） | Go/Python 搜索；唯一 `threshold` 是 `SlowThreshold`/清洗阈值 |
| 单点门控位置存在 | VERIFIED（静态） | `ai_service.go:199`、`:255-285` |
| 所有生成式入口共用 `chatWithContext` | VERIFIED（静态） | `ai_handler.go:104`、`:122`；Agent `:98`、`:134`、`:169` |
| 空检索不调模型 | VERIFIED（静态） | `ai_service.go:265-267`、`:617-648`；测试 `:263` |
| 非空但无关的切片当前会进入模型 | VERIFIED（静态） | `buildContext :378-424` 只过滤文档存在性；`BuildContext` 只截断长度 |
| 前端已处理 `no_evidence` | VERIFIED（静态） | `ChatView.vue:248-264`、`:274-290` |
| 可靠相关性阈值 | **BLOCKED** | 无标注集/校准曲线；RRF 不可判别，其他分数未校准 |
| 运行时 RAG/Sidecar 当前可用性 | NOT VERIFIED | 未启动/未请求 Sidecar |
| MySQL/Redis | NOT VERIFIED | 未连接、未启动 |
| 真实 DeepSeek | NOT VERIFIED | 未调用 |
| Go 测试/构建 | NOT VERIFIED | 未执行 |
| 前端类型检查/构建 | NOT VERIFIED | 未执行 |
| Agent/多轮运行时行为 | NOT VERIFIED | 未启动 HTTP 服务 |
| PHASE 8E | BLOCKED（既有） | 本阶段未重试、未改变；不得把本报告当作 8E 恢复 |
| PHASE 17 legacy 索引兼容 | 不在本阶段范围 | 未处理 P1-2 |

## 15. Git 前后、执行边界与最终结论

### 15.1 Git 后状态

| 项目 | 实测值 |
| --- | --- |
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --short` | 209 行：54 modified + 155 untracked（含本报告） |
| `git status --short -uall` | 7,092 行：7,091 条状态 + 1 条权限警告 |
| `-uall` 拆分 | 54 modified + 7,037 untracked（含本报告） |
| 目标报告 | 存在（本报告自身）。为避免自引用，不嵌入报告自身的字节数与 SHA-256 |
| 本阶段删除的临时目录 | `.p16probe/`（自建，仅含 Git 只读采集文件） |

与执行前相比，HEAD 和分支未变；唯一新增的项目文件是本报告；既有 54 modified/7,036 untracked 未被本阶段改写。`-uall` 的 `rag/tmpufo_nwon/` 权限警告仍在，不能把该目录的未跟踪文件计入精确值。

### 15.2 执行边界与未执行操作

本阶段实际执行的只有只读操作：`git rev-parse`、`git status --short`、`git status --short -uall`、`git diff --check`，以及源码/报告的读取与搜索。为绕开 PowerShell 捕获原生 stdout 的沙箱限制，Git 命令通过批处理重定向到文件；这只改变输出采集方式，不改变 Git 只读语义。

**未执行：**

- 任何 `go` 命令（包括 `go version`、`go build`、`go test`、`go mod download/verify`）；
- 任何 Docker 命令（build/run/create/exec/pull/compose/inspect/logs）；
- WSL、MySQL、Redis、DeepSeek、Python RAG 服务、后端、前端、Playwright；
- 任何 SQL、Migration、DDL、DML、Seed；
- 任何 Git 写操作（add/commit/checkout/reset/clean/stash/worktree）；
- 任何 `.env`、密码、API Key、JWT Secret、DSN、证书私钥的读取；
- 任何 Docker/Windows/WSL/网络/安全策略修改；
- 任何既有容器、镜像、卷、缓存、项目临时目录的清理。

**未修改：** `backend/`、`frontend/`、`rag/`、`deploy/`、配置、Dockerfile、`.dockerignore`、测试文件、既有报告。

### 15.3 最终结论

PHASE 16 目标（为 RAG 增加可靠的证据相关性门控）**未实现**，状态 **BLOCKED**。

阻塞点是评分依据不足：现有四种分数都不能在不编造阈值的前提下可靠区分“相关”和“无关”；现有 22 条评测只有排序指标和期望文档，没有逐切片相关性标注，也没有阈值校准数据。继续实现会违反 m00852 的“评分依据不足时停止并报告 BLOCKED，不得编造阈值”。

最小可行设计已给出（§13）：先建立标注集，再单独校准一种分数量纲并冻结阈值，之后在 `chatWithContext` 单点门控，补齐 15 类测试，最后另行申请执行授权。PHASE 15 P1-1 仍未修复；PHASE 8E 仍 BLOCKED；本报告不构成任何后续执行授权。
