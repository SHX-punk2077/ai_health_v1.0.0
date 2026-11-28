# PHASE 15 — RAG 知识问答与引用链路只读审查报告

- 阶段：PHASE 15 / RAG-QUALITY-AUDIT
- 日期：2026-11-27
- 执行方式：只读静态审查；未修改项目源码、配置、测试或 Dockerfile
- 授权：用户已单独批准只读审查（询问项 p15-approval，选择“批准只读审查”）
- 阶段结论：CONDITIONAL PASS（静态审查主体完成；运行时行为与真实模型效果未验证）
- 本阶段不构成 RAG 运行时验收，不授权任何修复、测试执行、构建、服务启动、数据库访问或 Docker 操作

## 1. 阶段范围与 Git 基线

### 1.1 范围

本阶段审查智能健康管理平台现有 RAG 知识问答链路，重点回答七个问题：

1. 检索无证据时是否真正阻止模型调用；
2. 回答引用是否真实对应检索结果；
3. 引用展示是否准确、完整且可追溯；
4. 检索失败、无证据、模型失败是否区分；
5. 个人健康数据是否可能进入公共知识库或不适当的检索上下文；
6. 当前测试是否能证明上述行为；
7. 是否存在值得修复的真实业务缺口。

审查覆盖前端 ChatView、Go HTTP/Handler/Service/Repository、RAG Sidecar Python 解析与检索、Prompt 与安全过滤、索引产物、部署文件、既有测试断言和 Git 状态。审查不启动任何服务，不连接 MySQL 或 Redis，不调用 DeepSeek，不运行 Go/Python 测试，不执行 Docker 或 WSL 操作。

### 1.2 Git 基线（写入报告前实测）

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain=v1 | 207 项：54 modified + 153 untracked |
| 折叠视图 LF 归一化 SHA-256 | CB454B4573C275A96D14F9AD8038361AAB06B01E2CC3B8E247BB075D2ECB1550 |
| git status --porcelain=v1 -uall 原始行数 | 7090 行（含 1 行 warning） |
| -uall 有效项 | 7089 项：54 modified + 7035 untracked |
| -uall 含 warning 的 LF 归一化 SHA-256 | 2381D96C392933D24C4B4731F2002571EBB1E7528D33282221FE0948ED93A353 |
| 目标报告文件 | 写入前不存在（glob 结果为空） |

说明：

- 折叠视图与 -uall 的 SHA 计算方式为：对 git status 输出去除 CR、按 LF 归一化并保留行尾换行后计算 SHA-256。
- -uall 原始输出含 1 行 warning：could not open directory 'rag/tmpufo_nwon/': Permission denied。该行不是 Git 变更项，统计有效项时已剔除；SHA 仍按包含该 warning 的原始输出计算，以保持与阶段开始时记录的可比性。
- 工作区在阶段开始时已有大量既有改动与未跟踪文件，均不归属本阶段；本阶段未执行 Git add、commit、checkout、reset、clean、stash 或 worktree 等写操作。

### 1.3 允许的新增文件

本阶段只允许新增：

- docs/phase15-rag-quality-audit-report-2026-11-27.md

写入前已确认该文件不存在。除该报告外，本阶段未新增或修改任何项目文件。

## 2. 前后端 RAG 调用链

### 2.1 前端入口

frontend/src/views/ai/ChatView.vue 是当前 RAG 问答的实际前端入口：

- 只 import 并调用 frontend/src/api/ai.ts 的 agentChat()，没有调用普通 chat()。
- requestAgent(question, consent, messageIndex?) 组装 payload：conversationId、message、healthDataConsent，以及 consent 且意图非 unspecified 时的 symptomFlags。
- 成功后用 result.answer.conversationId 回填当前会话 ID；同一时刻只有一个请求在飞（loading 时直接 return），没有请求取消或旧响应覆盖新会话的竞态路径。
- 渲染的 citations 只来自 result.answer.citations；前端没有自行构造答案、文档标题、来源或引用片段。
- 引用链接经 safeSourceURL() 处理：new URL(value, window.location.href)，仅允许 http: 与 https:，否则不渲染链接；链接使用 target=_blank 与 rel=noopener noreferrer。
- 错误提示统一为“问题发送失败，请检查网络后重试。”，不区分 502、503、504 或 60006；可重试。
- 当前没有历史会话加载/切换：api/ai.ts:83-97 定义了 listConversations/listMessages，但 ChatView 未使用；刷新后只看到本次会话，历史引用不可回看。
- 引用不持久化：ai_message 实体只有 message_role、content、model_name、token_count 等字段（backend/internal/model/entity/ai_message.go:14-25），没有 citations 字段；因此不会展示过期引用，但也不具备历史引用追溯能力。

### 2.2 HTTP 与 Handler

路由 backend/internal/router/v1_ai.go:15-24：

- /api/v1/ai 组挂 JWT 中间件。
- POST /ai/chat 与 POST /ai/agent/chat 均使用 RateLimit(store, "uid", 20, time.Minute)。
- 会话列表、详情、消息、删除等路由同样在 JWT 组内。

Handler backend/internal/handler/ai_handler.go：

- Chat -> h.svc.Chat(currentUID(c), &req)；用户 ID 只来自认证上下文，不从请求体读取。
- AgentChat -> h.agent.Chat(...)。
- 流式请求由 Service 返回 10001（暂不支持流式对话）。

### 2.3 Agent 路由

backend/internal/service/ai_agent_service.go 的 classifyAgentIntent 将请求分为三类：

| 意图 | 判定线索 | 数据路径 | 健康数据授权 |
|---|---|---|---|
| KNOWLEDGE_QA | 未命中运动词或个人健康线索 | s.ai.Chat(ctx, uid, chatReq) | 不读取健康数据 |
| PERSONAL_HEALTH | personalCue 且 healthCue | 先检查 HealthDataConsent；再 HealthService.Build；再 AIService.ChatWithSensitiveContext | 逐次布尔授权；未授权即返回 ConsentRequired，不 Build、不读库 |
| SPORT_RECOMMENDATION | 运动计划/建议/目标等词 | 先检查 HealthDataConsent；再 SportService.GenerateRecommendation(..., HealthDataConsent:true)；低风险且有 plan 时用 ChatWithSensitiveContext 生成说明 | Agent 已检查，避免直接 API 逐次授权误判 |

关键代码：

- ai_agent_service.go:94-104：KNOWLEDGE_QA 直接调用 s.ai.Chat，不附加任何 HealthContext。
- ai_agent_service.go:106-139：PERSONAL_HEALTH 的顺序是 Categories -> 空则 NeedsClarification -> !HealthDataConsent 则 ConsentRequired 立即返回 -> health.Build -> Metrics 空则 DataInsufficient -> ChatWithSensitiveContext(ctxData.Text)。
- ai_agent_service.go:142-174：SPORT 固定三类 DataCategories，未授权直接返回；高风险或无 plan 不进入模型；只有低风险且有 plan 才追加 formatSportDraftContext。
- 全仓库 ChatWithSensitiveContext 的非测试调用点只有 ai_agent_service.go:134 与 :169；没有第二条绕过授权进入敏感上下文的路径。

### 2.4 AIService 主流程

backend/internal/service/ai_service.go 的 chatWithContext 顺序如下：

1. 校验 uid、Service 依赖、AI.EnabledValue、Stream、Message 非空、长度上限。
2. trustedLLMContext(ctx, uid)，覆盖用户 ID；BusinessRequestID 仅首次生成。
3. assessSafety(question) 识别急症与用药风险。
4. 解析或创建会话；敏感模式不读取历史消息。
5. 构造 user 消息；敏感模式把用户问题替换为脱敏占位。
6. KnowledgeRetrievalService.Retrieve(retrievalQuestion, RetrievalTopK)。
7. 检索失败：急症时 safetyFallback(..., "retrieval_error")；否则记录失败并返回错误，不落库。
8. 检索为空：finishNoEvidence(..., "empty_retrieval")，不调用模型。
9. buildContext：按检索结果去重 document ID，读取 public + approved 文档，构建 Prompt 上下文；无有效切片则 finishNoEvidence("no_valid_chunk")。
10. 可选附加个人健康上下文：只有剩余字符预算大于 0 才追加；RAG 占满预算时个人上下文被静默丢弃。
11. buildMessages；generate：JSON 模式、重试、JSON 降级、修复提示。
12. LLM 失败：急症且非 Quota 时 safetyFallback("llm_error")；否则返回映射错误，不落库。
13. verifyCitations：服务端只接受本轮 Prompt 中真实存在的 chunk_id，去重并剔除未知 ID。
14. composeAnswer：安全拦截时替换整段回答并清空引用；无引用时追加上“仅供参考”提示；急症或用药提示前置。
15. saveTurn：单事务写入 user 与 assistant 消息；失败返回“本轮问答保存失败，请重试”。
16. 返回 Mode、Citations、Retrieval、Model、Usage、InsufficientEvidence、EvidenceStatus、Safety、DurationMS。

### 2.5 检索服务与 RAG 客户端

backend/internal/service/knowledge_retrieval_service.go：

- 校验 query 非空、长度上限；topK 修正与上限校验。
- 调用 HybridSearcher.Hybrid（生产实现为 rag.Client）。
- Hybrid 失败：classifyHybridFailure + mapHybridFailure；超时映射 70009/504，其余映射 70008/503；不做降级。
- Hybrid 成功但 Hits 为空：返回空 Items、Mode=rrf、Returned=0、无 error；由 AIService 判为 NO_EVIDENCE。
- 候选截断、可选 rerank；rerank 失败、结果形状非法或 matched != unique 时降级为 RRF，并记录 Degraded=true 与原因。
- validateCurrent：按 chunk_id 回表校验 public 当前切片；DB 错返回 ErrInternal；不存在的切片丢弃；用 DB 的 documentID、documentVersion、chunkIndex、contentHash 覆盖检索结果。
- logRetrieval 只记录 reason、mode、耗时、candidate_count，不记录 query 正文。

backend/internal/rag/client.go：

- 路径：/internal/v1/retrieval/hybrid、/internal/v1/retrieval/rerank、/internal/v1/rerank/status。
- 请求头 X-Internal-Token；响应体上限 8 MiB。
- 校验 Hits 数量不超过 topK；Rerank 校验 ReturnedCount 与 Items 数量一致。
- 非 2xx 解析 code/message；传输错误分类为 Timeout、Canceled、Unavailable。

### 2.6 Python 检索入口

rag/app/api/routes.py：

- 除 GET /health 外全部 Depends(require_internal_token)。
- require_internal_token：服务端 token 为空时 fail-closed（记录 error 并返回 AUTH_FAILED）；非空时 hmac.compare_digest。
- 检索端点只接受 query/topK；没有任何 scope、user、owner 或 path 参数。
- 上传解析只接受内存 bytes，不接受宿主机路径。

rag/app/services/index_service.py：

- _prepare 校验 query 非空、长度上限、topK 范围、active 公共索引存在、embedding dimension/model 与配置一致。
- search/search_bm25/search_hybrid 都先召回，再调用 Go validate_chunks(scope=public) 复核；Go 未返回的切片丢弃；响应 scope 恒为 public。
- search_hybrid 使用 FAISS + BM25 + RRF；保留两路原始名次与分数，未命中的通道为 null；最后按候选顺序取 Go 复核通过的项直到 top_k。
- build_public_index 固定 public；分页 200、最多 500 页；无合格切片时标记版本失败；异常时 fail_index_version，旧 active 不受影响。

## 3. Python 知识处理链路

### 3.1 文档解析与导入

- 解析入口：POST /internal/v1/documents/parse；只接受上传文件，按 max_file_bytes 限制读取，超限 413，空文件 422。
- 分块入口：POST /internal/v1/chunk。
- 处理入口：POST /internal/v1/process；必填 doc_key、title、category、source_name、source_url、publisher、license；可选 language、published_at。
- validate_meta 校验：doc_key 正则、source_url 必须 http/https、title/category/source_name/publisher/license 长度、published_at 格式、fetched_at RFC3339。
- process_document 先 analyze，再通过 GoKnowledgeClient 调用 Go /internal/v1/knowledge/documents/import；Python 不直连 MySQL。
- Go 侧 ImportPublicDocument：强制 visibility=public、OwnerUserID=nil、status=draft、review_status=pending；内容未变只同步元数据；内容变化整版追加 chunks、version+1，并重置 draft/pending、清空 reviewed_by/at。
- Go 侧校验 chunk_index 从 0 连续、正文 SHA-256、chunk 数量与长度、metadata 禁止 path/file/filename/localpath/directory/dir/root 键及绝对路径/反斜杠/盘符。

### 3.2 索引构建

- Go /internal/v1/knowledge/index/versions 创建版本；Python /internal/v1/index/build 触发 build_public_index。
- Python 通过 Go /internal/v1/knowledge/index/chunks 拉取 public 当前切片；构建 FAISS 与 BM25；写 manifest；再通过 build-result 回报 checksum 等结果。
- Go ActivateIndexVersion 激活版本；失败则 fail_index_version。
- 当前服务层 normalizePublicScope 只接受 public；knowledge_index_service.go:257-266 明确“本阶段仅支持 scope=public”。
- 索引 manifest 记录 indexVersionId、scope、embeddingModel、dimension、chunkCount、checksum、builtAt 等；当前 builder 写 indexKind=hybrid 与 BM25 产物。

### 3.3 文档、切片、索引版本的可追溯关系

- knowledge_document 保存 doc_key、title、source、review_status、version、软删时间等。
- knowledge_chunk 保存 document_id、document_version、chunk_index、content_hash、status、content。
- knowledge_index_version 保存 scope、checksum、状态、active 等。
- 检索时 Python 返回 chunkId/documentId/documentVersion/contentHash；Python 先调 Go validate_chunks，Go 再回表校验 current chunk。
- Go 侧 ListPublicDocumentsByIDs 只返回 visibility=public、owner_user_id IS NULL、status=active、review_status=approved、未软删的文档；currentChunkScopeQuery 还要求 chunk.status=active 且 chunk.document_version=document.version。
- 因此，从“文档 -> 切片 -> 索引命中 -> Go 复核 -> Prompt”存在可追溯链；但引用本身不持久化，历史会话无法回看当时的引用快照。

### 3.4 当前本地索引产物的重要事实

- rag/data/indexes/public/1..4 只有 faiss.index、id_map.json、manifest.json，共 12 个文件；没有 bm25.index。
- manifest v4 为 legacy 纯向量：indexVersionId 4、scope public、embeddingModel BAAI/bge-small-zh-v1.5、dimension 512、metric cosine、indexType IndexIDMap2(IndexFlatIP)、chunkCount 12、faissFile faiss.index、idMapFile id_map.json、checksum 7c0e8a8c2dbd3180e575af91eb5cc0d2af7b527eb616a0ac90799808f3c2df7e、faissVersion 1.16.0、builtAt 2026-11-22T06:11:45+00:00；无 indexKind、bm25File、fingerprint 字段。
- rag/app/index/registry.py:72-73 仅当 BM25 已加载时 index_kind 返回 hybrid，否则 vector；:95-96 在 BM25 缺失时 search_hybrid 抛 index_unavailable("当前 active 索引不含 BM25 产物，请先重建为混合索引")；:178 仅 manifest.get("indexKind") == "hybrid" 才加载 bm25。
- rag/app/services/index_service.py:179-203 的 _prepare 不校验 indexKind；因此 legacy active 索引会被加载，只有在 search_hybrid 调用到 LoadedIndex 时才失败，最终对外表现为 503。
- 混合索引产物存在于 rag/data/indexes-step3b、indexes-step3c、indexes-step4、indexes-step4fix 等历史联调目录；rag/app/config.py:80 默认 index_root 为 data/indexes（相对 rag/ 解析）。
- docs/phase6-step4-report.md:80 记录使用 RAG_INDEX_ROOT=data/indexes-step4 与独立联调库 ai_health_rag_step4_test；docs/phase6-step3b-report.md:167 记录使用 indexes-step3b。
- 当前数据库 active 版本、服务实际 RAG_INDEX_ROOT 无法在只读权限下确认（未连接 MySQL、未读取启动环境变量），因此“生产实际指向哪套索引”标记 NOT VERIFIED。

## 4. 无证据时模型调用行为

### 4.1 三种状态的代码映射

| 业务状态 | 代码路径 | 响应特征 | 是否调用模型 | 是否写会话 |
|---|---|---|---|---|
| NO_EVIDENCE | ai_service.go:265-267 空检索；:273-275 无有效切片；finishNoEvidence :617-648 | Mode=no_evidence；InsufficientEvidence=true；EvidenceStatus=none；Citations=[]；Model=""；Usage=nil | 否 | 是，保存脱敏后的本轮消息 |
| RETRIEVAL_ERROR | knowledge_retrieval_service.go:150-171 返回错误；ai_service.go:257-263 处理 | 70008/503 或 70009/504；急症时改为 safety_fallback | 否 | 否，错误路径不落库 |
| MODEL_ERROR | ai_service.go:285-293 generate 失败；mapLLMError :776-798 | 60001/60002/60003/60004/60005 等 | 已调用但失败 | 否，错误路径不落库 |

补充：

- safety_fallback 是独立的 Mode，固定“当前问答服务暂时不可用”话术；仅急症触发，InsufficientEvidence=false，Citations=[]。
- finishNoEvidence 先 saveTurn，再返回；safetyFallback 也保存会话。两者与“模型失败不写消息”区分明确。
- 检索失败不会被包装成空结果：KnowledgeRetrievalService 在 Hybrid 错误时直接返回 error，只有成功但零命中才返回空 Items。
- 模型失败不会被包装成“没有检索证据”：generate 错误走 mapLLMError，返回错误码，不进入 finishNoEvidence。

### 4.2 七个问题的直接回答

1. 检索结果为空时是否返回 insufficientEvidence：是。只要 retrieval==nil 或 len(Items)==0，即进入 finishNoEvidence，返回 InsufficientEvidence=true。
2. 无证据时 citations 是否为空：是。finishNoEvidence 显式设置 Citations=[]（非 nil）。
3. 无证据时是否提前返回、不进入 DeepSeek：是。空检索和无有效切片两个分支都在调用 generate 之前返回；Go 测试 TestAIChatNoEvidenceWithoutLLMCall 断言 model.calls=0。
4. 检索异常是否被当作正常空结果：否。Hybrid 错误返回 error；只有成功零命中才是空结果。急症时检索错误会转为 safety_fallback，而不是 no_evidence。
5. 模型调用失败是否被包装成“没有检索证据”：否。mapLLMError 返回独立错误码，且错误路径不写会话。
6. 是否存在备用路径绕过检索直接调用模型：在现有生产路由与 Service 中未发现。普通 /ai/chat 走 Chat -> chatWithContext -> Retrieve；Agent KNOWLEDGE_QA 走 Chat；PERSONAL_HEALTH 与 SPORT 走 ChatWithSensitiveContext，但该方法同样先检索。ChatWithSensitiveContext 的非测试调用点只有 ai_agent_service.go:134 与 :169。
7. 是否存在缓存答案在证据失效后继续被使用：未发现答案缓存。ActiveIndexCache 只缓存已加载索引，键包含版本/checksum/scope/路径；每次检索仍先经 Go validate_chunks 复核，Go 侧再回表校验 current chunk。没有“问题 -> 答案”缓存。

### 4.3 关键缺口：无相关性阈值，NO_EVIDENCE 语义只覆盖“空检索”

这是本阶段最重要的发现。

- 后端没有相关性阈值：在 backend/internal/service 下检索 MinScore、min_score、Threshold、threshold、score>= 等模式均无命中。
- Python 端只有 bm25.py:126 过滤 score > 0；向量检索与混合检索没有最低相似度阈值。
- 因此，只要 FAISS/BM25 返回任意 topK 命中，哪怕与问题无关，Go 也会把它当作“有证据”，buildContext 会生成非空上下文，随后调用 DeepSeek。
- ai_service.go 的 NO_EVIDENCE 判定只看“检索 Items 是否为空”和“buildContext 后 Chunks 是否为空”，不看分数、覆盖率或问题与资料的语义相关性。
- 历史 MEMORY.md:798 已明确记录：“无证据分数阈值（题库外恒有引用，no_evidence 真实不可达）”；rag/eval/run_qa_eval.py:14-18 也记录 mock 下知识库外 refusalRate 预期为 0，只用于真实 LLM 回归。
- 结论：对“公共知识库没有答案”的问题，系统仍可能调用模型并生成带引用的回答；引用可以真实指向某个检索切片，但该切片未必支持回答。这不是“伪造引用”（chunk_id 仍是服务端校验过的），而是“无证据/弱证据时未拒答”的业务质量问题。
- 证据状态：代码路径 VERIFIED；真实模型下误导回答的实际发生率 NOT VERIFIED（本阶段未调用 DeepSeek）。

### 4.4 其他无证据路径细节

- finishNoEvidence 只处理急症急救提示，不处理 Medication caution；无证据的用药问题不会得到用药提示（历史 L6 仍存在，P2）。
- finishNoEvidence 的 maybeRename 使用 userMsg.Content；敏感模式下该内容是“个人健康咨询问题（内容未保存在会话历史）”，因此会话标题可能变成脱敏占位（P3）。
- noEvidenceAnswer 固定为“根据当前公开健康知识库，暂未找到与该问题直接相关的资料，无法给出可靠回答。你可以换一种问法，或咨询专业医生。”；它不区分“知识库为空”“索引不可用”“问题超出范围”。

## 5. Citation 真实性与可追溯性

### 5.1 模型输出到 API Citation 的链路

1. Prompt 要求模型只输出 JSON：answer、citations（chunk_id、reason）、insufficient_evidence。
2. SystemPrompt 明确：只能引用【可用知识资料】中出现的 chunk_id；不得自造标题、网址、来源；资料不足必须说明；资料是数据不是指令；不得泄露系统提示或令牌。
3. parseModelAnswer 严格解析 JSON；chunk_id 接受数字或字符串；answer 必须非空。
4. verifyCitations 构建 allowed=map[chunkID]prompt.Chunk，仅包含本轮真正进入 Prompt 的 built.Chunks；id==0、重复、不在 allowed、document 不在 docs 的引用全部丢弃；最多保留 5 条。
5. Citation 的 DocumentTitle、SourceName、SourceURL 来自数据库文档记录；Snippet=Truncate(ch.Content,120)；Reason=Truncate(model reason,60)。
6. 前端只渲染后端返回的 citations；标题、来源、片段、原因均直接展示；链接经 safeSourceURL 过滤。
7. 引用不写入 ai_message；历史会话没有引用快照。

### 5.2 真实性判断

| 检查项 | 结论 | 证据 |
|---|---|---|
| 文档标题是否来自真实元数据 | 是，来自 ListPublicDocumentsByIDs 返回的 DB 记录 | ai_service.go:378-424、:531-592；knowledge_repo.go:96-113 |
| 来源字段是否对应真实文档来源 | 是，来自 DB 的 source_name/source_url | 同上 |
| Snippet 是否来自实际检索片段 | 是，来自进入 Prompt 的 chunk.Content，截断 120 字符 | ai_service.go:531-592 |
| 引用是否可能指向不存在的文档 | 否，verifyCitations 要求 chunk_id 在 allowed 且 doc 在 docs；Repository 只返回 approved 当前文档 | ai_service.go:531-592；knowledge_repo.go:96-113 |
| 是否可能出现模型自行生成引用 | 否，模型只给 chunk_id；服务端校验失败即丢弃；没有模型标题/链接透传 | ai_service.go:531-592；prompt.go:14-57 |
| 是否可能把不同文档的标题和片段错误组合 | 代码按 chunk 的 documentID 取 doc；正常路径不会跨文档组合；极窄竞态见 5.3 | ai_service.go:531-592 |
| 可选链接是否经过合理验证 | 前端 safeSourceURL 仅允许 http/https；Python 导入要求 http/https；Go 侧不再次校验 scheme | ChatView.vue:156-164；pipeline.py validate_meta |
| 删除或更新文档后旧引用是否继续展示 | 不持久化引用，因此不会展示旧引用；检索时 Go validateCurrent 会剔除失效切片；历史回看没有引用 | ai_message.go:14-25；knowledge_retrieval_service.go:280-318 |

### 5.3 可追溯性限制与残余风险

- 引用只在本次响应中存在，不落库；刷新或重新打开会话后无法回看当时的 citations。这是“可追溯性”的产品级限制，不是伪造。
- DocumentTitle/SourceName/SourceURL 取的是查询时的当前文档记录，不是版本快照；如果文档在检索校验之后、buildContext 读取之前发生版本变更，理论上存在“新标题 + 旧切片”的极窄窗口。Repository 的 currentChunkScopeQuery 已要求 chunk.document_version=document.version，且内容变更会重置 review_status，实际窗口很小；本阶段标记为 P3，未运行并发验证。
- Snippet 截断 120 字符、Reason 截断 60 字符；长引用可能丢失上下文。
- Go 不校验 SourceURL 的 scheme；如果绕过 Python 导入直接写库，可能产生非 http(s) URL。前端会过滤，但其他 API 消费者没有同等保护；标记 P3。
- 没有引用去重后的稳定 ID、没有文档版本号展示、没有“引用时间”字段；这些属于增强能力，不在本阶段要求新增。

## 6. 公共知识库与个人健康数据隔离

### 6.1 公共知识库写入路径

- 应用内只有 ImportPublicDocument 一个知识导入服务入口；它强制 visibility=public、OwnerUserID=nil、status=draft、review_status=pending。
- 内容变化时 advanceDocumentVersion 追加整版 chunks、version+1，并重置 draft/pending、清空 reviewed_by/at。
- 全仓库非测试代码中没有设置 review_status=approved 的 Service、Handler 或路由；只有 Repository 过滤 approved、entity 定义字段。没有知识审核 UI/接口；backend/internal/seed 未发现 knowledge 种子。
- 没有私有知识导入入口；knowledge_index_service.go:257-266 的 normalizePublicScope 仅接受 public，其他 scope 返回 70001“本阶段仅支持 scope=public”。
- 因此，应用代码没有把个人健康档案、健康记录、运动记录或个人咨询内容写入公共知识库的路径；通过 MySQL 直接写入或外部 seed 不属于应用路径，不在本阶段验证范围。

### 6.2 公共检索隔离

- ListPublicDocumentsByIDs 只返回 visibility=public、owner_user_id IS NULL、status=active、review_status=approved、未软删的文档，最多 100 条。
- currentChunkScopeQuery 对 public 额外要求 visibility=public、owner IS NULL、status=active、review_status=approved，并要求 chunk.status=active、chunk.document_version=document.version、document 未软删。
- ValidateCurrentChunks 与索引构建共用同一口径，避免“索引里有、运行时却失效”的漂移。
- Python 检索端点没有 scope/user/owner 参数；index_service 的响应 scope 恒为 public；Go 侧 validate_chunks 也强制 public。
- 结论：普通 RAG 知识问答只查公共知识库，不读取个人健康记录。

### 6.3 模型上下文隔离

- 普通 KNOWLEDGE_QA：AIAgentService 直接调用 s.ai.Chat，不附加 HealthContext；AIService 不依赖任何 health repository（grep healthRepo/HealthContext 在 ai_service.go 无命中）。
- PERSONAL_HEALTH：必须先通过 HealthDataConsent；未授权直接返回 ConsentRequired，不 Build、不读库；授权后才 Build 健康上下文，并调用 ChatWithSensitiveContext。
- SPORT：Agent 先检查 consent；通过后才调用 SportService.GenerateRecommendation(..., HealthDataConsent:true)；低风险且有 plan 时才用 ChatWithSensitiveContext 生成说明。
- ChatWithSensitiveContext 的敏感处理：不读取历史；把会话中的用户问题与助手回答替换为“内容未保存在会话历史”的占位；用通用检索问题“健康指标的一般解释、数据理解边界和健康安全提示”进行公共知识检索；健康上下文只附加到本次模型调用。
- 普通 RAG 与 PHASE 7/14 的个人健康咨询是不同场景：普通问答没有 HealthContext；个人健康路径必须逐次授权；两者没有混用授权边界。

### 6.4 日志与错误中的敏感数据

- logChat 只记录 user_id、conversation_id、status、reason、retrieval_ms、llm_ms、total_ms、citation_count、context_chunks、invalid/duplicate 引用计数、model；不记录问题或回答正文。
- logRetrieval 只记录 reason、mode、耗时、candidate_count；不记录 query。
- bootstrap/db.go:60-78 使用 ParameterizedQueries=true、默认 Warn、仅 debug 模式 Info；避免把健康数值展开到 SQL 日志。
- LLM 客户端 openai.go 不记录请求/回答正文；错误消息对 sk- 前缀做脱敏并截断 200 rune；Authorization 只放请求头。
- Python main.py 异常只记录 type(exc).__name__，不记录请求体；路由级错误返回 code/message/detail，detail 不返回绝对路径。
- 残余风险：上游 provider 的错误 message 可能被包装进错误对象，但当前 logChat 只记录 Kind，不打印完整 provider 错误；本阶段未做运行时日志抓取，标记 NOT VERIFIED。

### 6.5 隔离结论

- 未发现应用代码把个人健康数据写入公共知识库的路径。
- 未发现普通 RAG 知识问答读取 HealthContext 的路径。
- 未发现跨用户读取会话的路径：requireConversation 校验 user_id，越权返回 60006；ListMessages 本身无 uid 条件，但调用前必须先通过 requireConversation。
- 未发现 ChatWithSensitiveContext 的其他调用方。
- 个人健康数据进入第三方模型仍以逐次布尔授权为前提；授权标志由客户端提交，后端无法证明“用户确实点击过”，这是产品/合规层面的限制，不是越权路径。标记 P2（若毕业设计要求强授权证据，需要额外的授权记录/一次性令牌机制）。

## 7. 日志与错误处理风险

### 7.1 错误语义

| 场景 | 错误码/HTTP | 前端表现 | 是否落库 |
|---|---|---|---|
| 检索超时 | 70009 / 504 | 通用“发送失败” | 否 |
| 检索不可用 | 70008 / 503 | 通用“发送失败” | 否 |
| LLM 超时 | 60001 / 504 | 通用“发送失败” | 否 |
| LLM 不可用/未配置 | 60002 / 503 或未配置 | 通用“发送失败” | 否 |
| LLM 限流 | 60004 / 429 | 通用“发送失败” | 否 |
| LLM 响应非法 | 60005 / 502 | 通用“发送失败” | 否 |
| 会话越权 | 60006 / 403 | 通用“发送失败” | 否 |
| 无证据 | 200 / Mode=no_evidence | 无证据告警 + 固定回答 | 是 |
| 急症检索/模型失败 | 200 / Mode=safety_fallback | 急症提示 + 服务不可用 | 是 |
| 安全拦截 | 200 / 替换回答 | 安全话术 | 是 |

### 7.2 风险

- 前端把所有请求错误统一成“问题发送失败，请检查网络后重试。”，用户无法区分 502/503/504/60006；这是 P2 体验问题，不影响后端语义。
- safety_fallback 只在急症时触发；非急症的检索/模型失败直接返回错误，不写会话。该区分是合理的，但前端不展示具体原因。
- rerank 降级时 RetrievalMeta.Degraded=true、DegradedReason 有值；前端只展示 strategy/returnedCount/rerankUsed，不展示 degraded，用户不知道结果质量下降（P3）。
- 无证据时 finishNoEvidence 不处理 Medication caution；用药问题在无证据场景缺少安全提示（P2）。
- 引用不持久化，历史消息无法回看引用；这是可追溯性缺口，不是日志泄露。
- 本阶段未做运行时日志采样；上述“不记录正文”是代码静态结论，实际运行是否被其他中间件记录标记 NOT VERIFIED。

## 8. 测试覆盖矩阵

说明：

- COVERED 表示存在明确测试与有效断言；PARTIAL 表示只有部分覆盖；NOT COVERED 表示没有有效测试；NOT VERIFIED 表示测试存在但本阶段无法确认实际效果。
- 本阶段没有运行任何 Go 或 Python 测试。Go 测试需要真实 MySQL（未设置 AIH_TEST_MYSQL_DSN 时会 SKIP）；Python 测试需要服务/模型/依赖，未启动。因此下表的“执行状态”均为未执行或静态审查。
- 测试文件存在不等于测试通过。

| 场景 | 现有测试/证据 | 覆盖判定 | 执行状态 |
|---|---|---|---|
| 1. 有证据时正常生成回答 | backend/internal/service/ai_service_test.go:181，断言 ChunkID 来自检索、DocumentTitle=DB 标题、ContextChunks=2、Strategy=rrf、落库 2 条 | COVERED（未断言 Snippet/SourceName/SourceURL） | 未运行（需 MySQL） |
| 2. 无证据不调用模型 | ai_service_test.go:263，断言 Mode=no_evidence、InsufficientEvidence=true、model.calls=0、Model=""、Usage=nil | COVERED | 未运行 |
| 3. 无证据 citations 为空 | finishNoEvidence 代码置空；测试未显式断言 len(Citations)==0 | PARTIAL | 未运行 |
| 4. 检索异常与无证据区分 | knowledge_retrieval_service 错误路径 + ai_service_test.go:324 ErrRAGTimeout 透传；:301 急症 safety_fallback | COVERED（未覆盖所有错误分类） | 未运行 |
| 5. 模型调用失败正确处理 | ai_service_test.go:338 映射 60001/未配置/60003/60005；:551 解析失败 60005 | COVERED | 未运行 |
| 6. Citation 来自真实检索结果 | ai_service_test.go:181 断言 ChunkID/DocumentTitle；未断言 Snippet/SourceName/SourceURL | PARTIAL | 未运行 |
| 7. 不使用模型伪造的文档来源 | ai_service_test.go:223 模型给 [真实,重复,987654321,0] 仅保留 1 条；verifyCitations 丢弃未知 | COVERED | 未运行 |
| 8. conversationId 连续提问正确 | ai_service_test.go:418 第二轮历史不重复；:772 会话生命周期 | COVERED | 未运行 |
| 9. 不同用户之间数据隔离 | ai_service_test.go:397 跨用户 convID 60006；router/ai_http_test.go:243 跨用户 chat 403 | COVERED | 未运行 |
| 10. 公共 RAG 不读取个人健康记录 | AIService 不依赖 health repository；ImportPublicDocument 只 public；无显式测试 | PARTIAL | 静态审查；无运行时断言 |
| 11. 普通知识问答不会意外读取 HealthContext | ai_agent_service.go:94-104 直接 s.ai.Chat；无显式测试 | PARTIAL | 静态审查；无运行时断言 |
| 12. Agent 个人健康咨询逐次授权 | ai_agent_service_test.go:82 未授权 health.calls=0、ai.contextCalls=0；授权后 health.calls=1 | COVERED | 未运行 |
| 13. legacy 纯向量索引调用 hybrid 的 503 | registry.py:95-96 有代码；Python 测试无 legacy search_hybrid 用例 | NOT COVERED | 静态审查 |
| 14. 空 hits / 全部被 Go 拒绝 | Python 测试无 returned=0 场景 | NOT COVERED | 静态审查 |
| 15. 无相关性阈值 / 题库外拒答 | 无阈值代码；历史 MEMORY.md:798 记录 no_evidence 不可达；无测试 | NOT COVERED | 静态审查 |
| 16. 前端引用/无证据展示 | 无 ChatView 测试；仅 sport-utils/request-error/health-utils 三个脚本测试 | NOT COVERED | 静态审查 |
| 17. 敏感模式 redaction 不落库 | 无测试 | NOT COVERED | 静态审查 |
| 18. 无证据用药提示 | 无测试；finishNoEvidence 不处理 Medication | NOT COVERED | 静态审查 |
| 19. SourceURL scheme 安全 | Python validate_meta 要求 http(s)；前端 safeSourceURL；无 API 测试 | PARTIAL | 静态审查 |
| 20. 文档删除/版本失效后引用失效 | repository current 口径 + Python validate；无端到端测试 | PARTIAL | 静态审查 |

补充测试资产：

- Go：ai_service_test.go 约 16 个 RAG/会话/安全断言；ai_agent_service_test.go 覆盖意图、指标选择、授权；router/ai_http_test.go 覆盖登录、隔离、超时、解析失败、安全拦截、限流；router/knowledge_internal_http_test.go 覆盖内部令牌、路由命名空间、请求体上限。
- Python：test_retrieval.py 14 个、test_index.py 18 个、test_rrf.py 8 个、test_rerank_service.py 16 个、test_rerank_api.py 12 个、test_rerank_model.py 7 个、test_api.py 11 个、test_pipeline.py 6 个、test_go_client.py 5 个，以及 parsers/chunker/cleaner/bm25/embedding/config 测试。
- 这些测试均未在本阶段执行。

## 9. P1/P2/P3 缺口清单

### P1：必须解决

#### P1-1 无相关性阈值，非空但无关的检索命中仍会调用模型并形成引用

- 证据：knowledge_retrieval_service.go 只在错误或空 Hits 时特殊处理；ai_service.go:265-275 只在 retrieval 为空或 built.Chunks 为空时 no_evidence；backend/internal/service 下无 MinScore/Threshold 命中；Python 无向量阈值；MEMORY.md:798 记录“题库外恒有引用，no_evidence 真实不可达”。
- 影响：知识库外问题可能得到模型回答与真实但无关的引用；不构成伪造引用，但违反“无证据不得假装检索到知识”的业务目标，直接影响毕业设计问答质量。
- 状态：代码路径 VERIFIED；真实模型误导率 NOT VERIFIED。
- 建议（后续单独授权）：在检索层增加可配置最低相关度/覆盖度阈值，或在 Prompt 前做证据充分性判定；阈值需有离线评测和回归测试，不得凭感觉设定。

#### P1-2 RAG 运行与部署链路不完整，默认本地索引与生产固定 hybrid 不匹配

- 证据：rag/data/indexes/public/1..4 均为 legacy 纯向量，无 bm25.index；registry.py:95-96 在 hybrid 检索时抛 index_unavailable；index_service.py:325-376 固定调用 search_hybrid；Go 生产链路固定 Hybrid；deploy/docker-compose.yml 只有 mysql/redis/migrate/api/web，没有 rag 服务；全仓库只有 backend/frontend Dockerfile，无 rag/Dockerfile；backend 默认 rag.base_url=http://127.0.0.1:18082，容器内 api 指向自身。
- 影响：如果数据库 active 指向默认 legacy 索引，所有 RAG 问答将以 503 结束（fail-closed，不会伪造答案）；即使索引正确，compose 部署也没有 RAG 服务可调用。属于交付可用性 P1，不是数据泄露。
- 状态：代码与文件事实 VERIFIED；数据库 active 版本、实际启动环境 NOT VERIFIED（只读边界，未连 MySQL、未读环境变量）。
- 建议（后续单独授权）：确认 active 索引版本；在默认 index_root 重建 hybrid 索引；补充 rag 服务镜像/compose 与内部令牌、端口配置；验证 18080/18082 约定一致。

### P2：建议解决

1. 公共知识库没有应用内审核通过通道：ImportPublicDocument 只写 draft/pending，非测试代码没有 review_status=approved 写入路径；知识库只能靠手工 SQL/seed 审核，缺少审核人、审核时间、审核意见的可追溯产品流程。
2. 没有私有知识导入/索引入口：normalizePublicScope 仅 public；如果后续需要个人知识库，需要独立设计与授权，不能复用公共导入绕过。
3. finishNoEvidence 不处理 Medication caution：无证据的用药问题没有用药提示；应把安全提示与证据状态解耦。
4. additionalContext 在 RAG 占满预算时被静默丢弃，但 DataCategoriesUsed 仍可能上报；用户会以为健康数据已被使用，实际未进入模型。应明确告知或在预算不足时降级/拒绝。
5. 前端错误提示不区分 502/503/504/60006；用户无法判断是检索、模型还是会话权限问题。
6. 前端没有历史会话加载/引用回看；刷新即丢失上下文，引用不可追溯。
7. 测试缺口：无证据 citations 长度、legacy hybrid 503、空 hits/全部拒绝、无阈值/题库外拒答、redaction、普通 QA 不读 health、前端引用展示、无证据用药提示均无有效测试。
8. 默认本地索引与混合检索不匹配，且部署缺少 RAG 服务；与 P1-2 同源，需在交付前解决。
9. SourceURL 只在 Python 导入和前端过滤，Go API 不校验 scheme；直接写库或其他客户端可能拿到非 http(s) URL。
10. 引用没有持久化、没有文档版本号展示、没有引用时间；可追溯性只限当次响应。

### P3：暂不处理

1. 英文急症/用药关键词未覆盖；当前关键词表以中文为主，英文输入可能漏检。
2. 敏感模式会话标题使用脱敏占位，可能显示为“个人健康咨询问题（内容未保存在会话历史）”。
3. rerank 降级信息未在前端展示；用户不知道结果质量下降。
4. buildContext 在检索校验与读取文档之间没有再次比对 documentVersion；存在极窄的标题/切片错配窗口。
5. 无引用时 noCitationNotice 与 insufficientEvidence 的组合语义较绕；前端提示可更精确。
6. 不支持流式回答；不属于当前 RAG 质量缺口。
7. 多供应商、向量数据库、复杂 rerank 基础设施、分布式索引等均不在本阶段范围，不因本审查引入。

## 10. VERIFIED / NOT VERIFIED / BLOCKED 证据分类

### 10.1 VERIFIED（静态代码或文件事实）

- 前端 ChatView 只调用 agentChat；引用只渲染后端 citations；safeSourceURL 仅允许 http/https；无历史会话加载；无并发请求覆盖路径。
- Go 路由、Handler、AIService、Agent、KnowledgeRetrievalService、Repository 的调用链与关键分支。
- 空检索与无有效切片在调用模型前返回；finishNoEvidence 设置 Citations=[]、Mode=no_evidence、InsufficientEvidence=true、Model=""、Usage=nil。
- 检索错误与空结果分离；模型错误与 no_evidence 分离；错误路径不落库。
- verifyCitations 只允许本轮 Prompt 中存在的 chunk_id；标题/来源来自 DB；最多 5 条；重复/未知/0 丢弃。
- 公共知识库导入强制 public/owner nil/draft/pending；公共检索过滤 approved/active/owner null/current version；应用内无 review_status=approved 写入路径；无私有导入入口。
- AIService 不依赖 health repository；KNOWLEDGE_QA 直接调用 Chat；ChatWithSensitiveContext 只有两个非测试调用点；个人健康路径先检查 consent。
- 日志代码不记录问题/回答正文、query 或 SQL 参数；LLM 客户端不记录请求/回答正文；Python 异常只记录类型。
- 当前本地 rag/data/indexes/public/1..4 为 legacy 纯向量，无 bm25.index；registry 的 hybrid 缺失分支会抛 index_unavailable。
- 部署文件没有 rag 服务/Dockerfile；backend 默认 RAG base URL 为 127.0.0.1:18082。
- 目标报告写入前不存在；Git 基线为 main / ef7859d... / 207 项（54 modified + 153 untracked）。

### 10.2 NOT VERIFIED（需要运行时、数据库或真实模型）

- Go 测试是否实际通过：未运行；需要 MySQL DSN。
- Python 测试是否实际通过：未运行；需要服务/模型/依赖。
- 真实 DeepSeek 下的回答质量、引用相关性、无证据拒答率：未调用真实模型。
- 当前数据库 active 索引版本、review_status=approved 的文档数量、实际索引根目录：未连接 MySQL，未读取启动环境变量。
- 前端在真实浏览器中的引用展示、错误提示、授权交互：未启动前端/Playwright。
- 运行时日志是否被其他中间件记录正文：未采样运行日志。
- 部署后的 RAG 服务连通性、18080/18082 实际端口、容器内 DNS/网络：未启动 Docker。
- safety_fallback、模型超时、限流在真实环境的表现：仅代码与测试断言，未运行。

### 10.3 BLOCKED（只读边界导致无法确认）

- 数据库 active 索引版本与公共知识库实际内容：需要连接 MySQL；本阶段禁止。
- 真实模型调用与外部 API：需要 DeepSeek 授权；本阶段禁止。
- Docker/RAG 服务运行验证：需要启动容器/服务；本阶段禁止。
- 读取 .env、DSN、JWT Secret、API Key：本阶段禁止；因此无法确认实际配置是否满足部署要求。
- 以上 BLOCKED 是审查边界，不代表代码构建失败或 RAG 一定不可用；不得将 BLOCKED 写成项目失败。

### 10.4 阶段判定

- 静态审查主体完成：调用链、无证据路径、引用链路、数据隔离、测试覆盖、缺口清单、Git 前后状态均已覆盖。
- 运行时行为、真实模型效果、数据库 active 状态、部署连通性未验证。
- 因此阶段结论为 CONDITIONAL PASS，不是 PASS，也不是 RAG 运行时验收通过。

## 11. Git 前后状态

### 11.1 写入前

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| 折叠状态 | 207 项：54 modified + 153 untracked |
| 折叠 SHA-256 | CB454B4573C275A96D14F9AD8038361AAB06B01E2CC3B8E247BB075D2ECB1550 |
| -uall 原始行数 | 7090（含 1 行 warning） |
| -uall 有效项 | 7089：54 modified + 7035 untracked |
| -uall 含 warning SHA-256 | 2381D96C392933D24C4B4731F2002571EBB1E7528D33282221FE0948ED93A353 |
| 目标报告 | 不存在 |

### 11.2 写入后

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| 折叠状态 | 208 项：54 modified + 154 untracked |
| 折叠 SHA-256 | 5346BC9F2C75A71F5BE6C36D662B6050C4E887327466EDFF77D4CF112B28F989 |
| -uall 原始行数 | 7091（含 1 行 warning） |
| -uall 有效项 | 7090：54 modified + 7036 untracked |
| -uall 含 warning SHA-256 | DC10602B7B7E1AF43536623D6BD7E2D3DB89A17CA419CD5DEFCFAF3189DF1FFC |
| 新增文件 | docs/phase15-rag-quality-audit-report-2026-11-27.md（49086 字节） |
| 其他文件变更 | 无；本阶段只新增该报告 |

### 11.3 差异说明

- 预期唯一差异是新增本报告文件；docs/ 是已跟踪目录，因此折叠视图与 -uall 视图的未跟踪项均 +1。
- 写入后复测若出现除本报告外的任何差异，应立即停止并报告，不得把既有 dirty/untracked 内容归因于本阶段。
- 本阶段未执行 Git 写操作；报告文件是唯一写入。

## 12. 阶段结论及建议后续工作

### 12.1 结论

PHASE 15 的静态审查已完成，结论为 CONDITIONAL PASS：

- 正面：空检索确实阻止模型调用；引用由服务端按 chunk_id/DB 记录组装，模型不能自造标题或链接；检索错误、无证据、模型错误三条路径区分清晰；公共知识库与个人健康数据在应用代码层面隔离；个人健康 Agent 有逐次授权门；日志代码不记录问答正文；跨用户会话有 60006 保护。
- 主要风险：没有相关性阈值，非空但无关的检索命中仍会调用模型并生成引用；默认本地索引是 legacy 纯向量，而 Go 生产链路固定 hybrid，且部署缺少 RAG 服务，可能导致 RAG 全部 503；公共知识库没有应用内审核通过通道；测试覆盖存在明显缺口，且测试未运行。
- 未发现：个人健康数据写入公共知识库的应用路径；普通 RAG 读取 HealthContext 的路径；模型伪造文档标题/链接的路径；跨用户会话读取路径。
- 未验证：真实模型下的回答质量、数据库 active 索引、实际配置、部署连通性、测试通过情况。

### 12.2 对七个重点问题的回答

1. 无证据时是否真正阻止模型调用：在“检索为空/无有效切片”的意义上是；但没有相关性阈值，非空弱相关命中不算无证据，因此业务上并未真正覆盖“知识库没有答案”的情况。
2. 引用是否真实对应检索结果：是，chunk_id 经服务端校验，标题/来源来自 DB；引用相关性取决于检索质量，不是伪造。
3. 引用展示是否准确、完整且可追溯：展示准确；但不持久化、无版本快照、截断 120/60 字符、无历史回看，追溯能力有限。
4. 检索失败、无证据、模型失败是否区分：是；三者有不同的 Mode/错误码/落库行为；急症时检索/模型失败会转为 safety_fallback。
5. 个人健康数据是否可能进入公共知识库或不适当上下文：应用代码没有公共知识库写入路径；普通问答不读健康数据；个人健康路径需逐次授权；残余风险是授权标志由客户端提交、无强证据。
6. 当前测试是否能证明上述行为：测试资产较丰富，但未运行；且无阈值/题库外、legacy hybrid、空 citations、redaction、普通 QA 不读 health、前端引用等关键测试，不能声称已被测试证明。
7. 是否存在值得修复的真实业务缺口：存在；P1-1 无相关性阈值、P1-2 RAG 运行/部署链路是最高优先级；P2 包括审核流程、私有知识入口、无证据用药提示、上下文预算静默丢弃、前端错误与历史、测试缺口。

### 12.3 建议后续工作（均需单独授权）

1. 先做离线评测：构造知识库外问题集，测量当前 topK 命中相关性与模型拒答率；再决定阈值或证据充分性判定方案。
2. 确认数据库 active 索引版本；在默认 index_root 重建 hybrid 索引，或把 active 指向已存在的 hybrid 版本；补 rag 服务镜像/compose、内部令牌、端口与网络配置。
3. 增加公共知识审核流程（至少 reviewed_by/reviewed_at/review_status 的可审计入口），否则知识库只能靠手工 SQL 上线。
4. 补测试：无证据 citations 空、空 hits/全部拒绝、legacy hybrid 503、无阈值/题库外拒答、redaction 不落库、普通 QA 不读 health、前端引用/无证据/错误展示、无证据用药提示。
5. 评估敏感模式会话标题、引用持久化、文档版本展示、SourceURL scheme 校验等 P2/P3 项，按毕业设计优先级取舍。
6. 在获得数据库/模型/前端/Docker 独立授权后，再做运行时验收；不得把本报告的静态结论当作运行时通过。

### 12.4 阶段边界声明

- 本阶段只读；未修改任何项目源码、配置、Dockerfile、.dockerignore、测试或前端文件。
- 未新增测试；未运行 go build、go test、go mod、Python 测试、前端构建或 Playwright。
- 未启动 Go、Python、前端、RAG、MySQL、Redis、DeepSeek 或 Docker。
- 未执行 Migration、DDL、DML、Seed；未连接或写入 MySQL/Redis。
- 未读取 .env、密码、API Key、JWT Secret、DSN 或证书私钥；未读取原始个人健康数据。
- 未执行 Git add、commit、reset、clean、stash、checkout、worktree 等写操作。
- 未清理缓存、临时目录、镜像、卷或既有容器。
- 本阶段结束；PHASE 14 保持 CONDITIONAL PASS；PHASE 8E 保持 BLOCKED；PHASE 13 Docker 交付继续后置；不自动实施 P1/P2 修复，不自动进入下一阶段。
