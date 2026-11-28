# PHASE28 — Hybrid 索引兼容性审查与修复报告

- 报告日期：2026-11-27（Asia/Shanghai）
- 执行者：DSH（唯一执行通道）
- 任务书：PHASE28 Prompt（m00577，阶段内唯一权威任务书）
- 仓库：D:/GoLand_workspace/Projects/ai_health
- 基线 Git HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4（branch main）
- 最终结论：**PASS**
- 报告性质：静态审查 + 真实索引只读加载 + 定向修复 + 定向测试；不重建索引、不替换模型、不启动 Docker/服务、不连 MySQL/Redis/DeepSeek

## 1. 阶段目标与最终结论

### 1.1 目标

1. 以当前仓库真实实现建立 Hybrid 检索基线（调用链、Dense/Sparse 实现、融合参数、索引与元数据对应关系、模型与维度、依赖版本）。
2. 按 G1–G5 审查 FAISS、Embedding、Sparse、融合逻辑、配置与部署路径的兼容性。
3. 在不重建索引、不更换模型的前提下，修复可由代码解决的兼容性问题。
4. 用定向测试证明修复有效，且不改变既有混合索引的业务语义。
5. 输出可复核报告，明确 PHASE29 运行时验收的前置条件。

### 1.2 最终结论

**PASS**。理由：

1. 真实 Hybrid 实现已逐行查明：FAISS 稠密检索 + BM25 稀疏检索 + RRF 融合，非推测架构。
2. 12 个真实索引（默认根 4 个 legacy 纯向量 + 实验目录 8 个 hybrid）在只读条件下全部通过当前代码的加载校验；混合索引的真实查询结果与修复前一致（回归证据见 §10.3）。
3. Embedding 模型、维度、预处理、归一化与 8 个 hybrid manifest 的 fingerprint 逐字段一致；4 个 legacy 无 fingerprint，被当前代码接受为 legacy（风险见 §13.2）。
4. 唯一影响运行的关键问题（P1-1：legacy 纯向量 active 索引下 Hybrid 端点固定 503，阻塞 Go 生产检索链）已在授权范围内以代码修复：Hybrid 检索在无 BM25 通道时降级为向量单路 RRF，且不掩盖"声明 hybrid 但产物缺失/损坏"的真实完整性错误。
5. 定向测试：新增 2 个用例，全量 171 通过、0 失败；真实索引只读探针复验通过。
6. 正式索引与模型文件未被修改（哈希核验，§11）；Dockerfile、requirements、.dockerignore、compose 未被修改；Git HEAD 不变；未越权操作（§12）。
7. 报告完整覆盖任务书 §九 的 14 项要求。

### 1.3 状态矩阵

| 审查项 | 状态 | 证据位置 |
| --- | --- | --- |
| 真实 Hybrid 调用链 | PASS | §2、§2.3 |
| G1 FAISS 索引格式/加载/维度/ID 映射 | PASS | §3 |
| G2 Embedding 模型/维度/预处理/归一化 | PASS（legacy 无指纹属已知限制） | §4 |
| G3 Sparse 检索（BM25/分词/持久化/ID） | PASS | §5 |
| G4 Hybrid 融合/去重/单路场景/稳定性 | PASS | §6、§10.3 |
| G5 配置、路径、Docker 部署兼容性 | PASS（含部署层已知限制，未修改） | §7 |
| P1-1 legacy 索引导致 Hybrid 503 | **已修复（代码）** | §8、§9 |
| P1-2 legacy 场景无测试覆盖 | **已补测试** | §9.2、§10.2 |
| 正式索引/模型不变 | PASS | §11 |
| Git/工作区边界 | PASS | §12 |

### 1.4 关键结论摘要

- 生产 Go 侧只调用 POST /internal/v1/retrieval/hybrid（唯一检索路径），因此"legacy active 索引 → Hybrid 503"会直接表现为 Go 错误码 70008 / HTTP 503，知识问答链路不可用。
- 修复前：真实 legacy 索引在 LoadedIndex.search_hybrid 抛 INDEX_UNAVAILABLE（"当前 active 索引不含 BM25 产物，请先重建为混合索引"）；修复后：同一索引返回向量单路 RRF 候选，indexKind=vector，BM25 名次/分数为 null，且每索引仅告警一次。
- 修复不改变 hybrid 索引路径：8 个真实 hybrid 索引修复前后的候选顺序、RRF 分数、faissRank/bm25Rank 完全一致。
- 不重建索引、不换模型即可让当前默认索引在 Hybrid 端点可用（质量上等价于纯向量检索，关键词通道仍缺失）。
- PHASE16 的证据相关性 gate 仍是独立 BLOCKED 问题，与 BM25 缺失无关，本阶段未处理（§13.4）。

## 2. 当前 Hybrid 检索真实架构

### 2.1 生产调用链（静态核验）

Go 公开入口：

1. backend/internal/router/v1_ai.go:22-23 注册 POST /api/v1/ai/chat 与 /api/v1/ai/agent/chat。
2. backend/internal/handler/ai_handler.go:98-110 Chat → h.svc.Chat；:113-128 AgentChat。
3. backend/internal/service/ai_service.go:249-267：retrievalStarted → s.retriever.Retrieve(ctx, retrievalQuestion, cfg.AI.RetrievalTopK)；失败时非急诊走 mapRetrievalError，急诊走 safetyFallback("retrieval_error")；空结果走 finishNoEvidence("empty_retrieval")。
4. backend/internal/service/knowledge_retrieval_service.go:123-170 Retrieve → s.searcher.Hybrid(:150)；失败 mapHybridFailure(:434-444)。
5. backend/internal/rag/client.go:172-181 Hybrid → POST /internal/v1/retrieval/hybrid（唯一检索方法；客户端没有 vector/bm25 方法）。

RAG 服务内部：

6. rag/app/api/routes.py:244-258 POST /internal/v1/retrieval/hybrid（require_internal_token，fail-closed）。
7. rag/app/services/index_service.py:325-376 search_hybrid：_prepare(:179-203) → _load(:205-215) → encoder.encode_query → loaded.search_hybrid(faiss_top_n=settings.hybrid_faiss_top_n, bm25_top_n=settings.hybrid_bm25_top_n, rrf_k, max_candidates) → Go validate_chunks 回表 → 截断 top_k。
8. rag/app/index/registry.py:254-279 ActiveIndexCache.get → load_index(:157-226) → verify_artifacts(:181-187) → check_fingerprint(:188) → read_faiss_index(:189) → validate_index(:190) → 仅 manifest.indexKind=="hybrid" 时 read_bm25(:195-212)。
9. rag/app/index/registry.py:88-141 LoadedIndex.search_hybrid：search(:79-81，仅 FAISS) + bm25_search(:83-86) → rrf.fuse(k=rrf_k, max_candidates) → entries 映射（缺失即 INDEX_UNAVAILABLE）。

### 2.2 实现性质

当前实现是传统 Dense + Sparse 双路融合，不是"向量单路"：

| 通道 | 实现 | 产物 | 关键参数 |
| --- | --- | --- | --- |
| Dense | FAISS IndexIDMap2(IndexFlatIP)，metric=cosine，L2 归一化向量 | faiss.index | dimension=512；indexType=IndexIDMap2(IndexFlatIP) |
| Sparse | BM25（jieba 分词，纯 JSON 持久化） | bm25.index | k1=1.5，b=0.75，format=bm25-json，formatVersion=1 |
| 融合 | RRF | 无独立产物 | k=60，faissTopN=40，bm25TopN=40，maxCandidates=100 |

### 2.3 关键文件/函数/行号

| 文件 | 关键位置 | 作用 |
| --- | --- | --- |
| rag/app/index/registry.py | LoadedIndex.search :79-81；bm25_search :83-86；search_hybrid :88-141；load_index :157-226；ActiveIndexCache.get :254-279 | 加载/缓存/双路检索/融合 |
| rag/app/index/artifacts.py | compute_checksum :70-79；read_id_map :105-125；read_manifest :132-162；verify_artifacts :205-246 | 产物自洽与 checksum |
| rag/app/index/faiss_index.py | read_faiss_index :52-61；validate_index :64-72；search_index :75-94 | FAISS 读取/校验/检索 |
| rag/app/index/bm25.py | read_bm25 :210-346；Bm25Index.search :103-126 | BM25 读取/检索 |
| rag/app/index/rrf.py | fuse | RRF 融合、去重、稳定排序 |
| rag/app/index/fingerprint.py | check_fingerprint :64-111 | 模型指纹校验/legacy 兼容 |
| rag/app/index/builder.py | build_index :86+ | 双路构建（本阶段未运行） |
| rag/app/services/index_service.py | _prepare :179-203；_load :205-215；search_hybrid :325-376 | 检索编排/Go 回表校验 |
| rag/app/config.py | RAG_ROOT :22；index_root_path :169-172；默认 index_root "data/indexes" :80；RAG_INDEX_ROOT 读取 :195 | 路径与参数配置 |
| deploy/docker-compose.yml | rag 服务 :94-122；索引只读挂载 :116-117；RAG_INDEX_ROOT :109 | 部署路径 |

### 2.4 索引文件与元数据对应关系

每个版本目录只允许 3 或 4 个文件，路径强制为 scope/versionId/文件名：

- faiss.index：FAISS IndexIDMap2 二进制；类型必须为 IndexIDMap2(IndexFlatIP)，d 必须等于 manifest.dimension，ntotal 必须等于 id_map 条目数（registry.py:189-193；faiss_index.py:52-72）。
- id_map.json：version=1，count==entries 数，faissId==chunkId，chunk_id 唯一（artifacts.py:105-125）。
- manifest.json：必需字段 indexVersionId/scope/embeddingModel/dimension/metric/indexType/chunkCount/faissFile/idMapFile/checksum/builtAt；metric 必须 cosine、indexType 必须 IndexIDMap2(IndexFlatIP)；indexKind 缺省为 vector；声明 hybrid 时还必须有 bm25File=="bm25.index" 与 bm25 配置快照（artifacts.py:132-162）。
- bm25.index：仅 hybrid 版本存在；JSON 格式，内含 indexVersionId/scope/k1/b/tokenizer/preprocessVersion/lexiconVersion/count/documents/terms；读取时与 id_map 的 chunk 集合逐一比对（bm25.py:210-346）。
- checksum 公式：sha256("faiss:<sha256(faiss)>\nid_map:<sha256(id_map)>\n" [+ "bm25:<sha256(bm25)>\n"])，必须同时等于 manifest.checksum 与数据库 expected_checksum（artifacts.py:70-79、241-245）。
- fingerprint（仅新版本）：embeddingModel/dimension/maxLength/normalize/preprocessVersion/modelSha256/tokenizerSha256；无 fingerprint 的旧版本由 check_fingerprint 返回 "legacy" 并接受（fingerprint.py:64-70）。

## 3. G1 FAISS 索引格式及兼容性

### 3.1 真实索引清单（只读）

默认索引根 rag/data/indexes 共 12 文件、124,566 B；实验目录含 8 个 hybrid 版本。全部目录 checksum 复算与 manifest 一致。

| 家族 | 版本 | 声明 indexKind | chunkCount | faiss.index B | bm25.index B |
| --- | --- | --- | --- | --- | --- |
| indexes（默认根） | 1 | vector（缺省） | 12 | 24,762 | 无 |
| indexes（默认根） | 2 | vector（缺省） | 15 | 30,930 | 无 |
| indexes（默认根） | 3 | vector（缺省） | 15 | 30,930 | 无 |
| indexes（默认根） | 4 | vector（缺省） | 12 | 24,762 | 无 |
| indexes-step3b | 3 | hybrid | 12 | 24,762 | 7,319 |
| indexes-step3b | 4 | hybrid | 15 | 30,930 | 8,617 |
| indexes-step3b | 5 | hybrid | 15 | 30,930 | 8,975 |
| indexes-step3b | 6 | hybrid | 12 | 24,762 | 7,691 |
| indexes-step3c | 1 | hybrid | 15 | 30,930 | 8,617 |
| indexes-step3c | 2 | hybrid | 30 | 61,770 | 13,991 |
| indexes-step4 | 1 | hybrid | 15 | 30,930 | 8,617 |
| indexes-step4fix | 1 | hybrid | 15 | 30,930 | 8,617 |

### 3.2 加载与检索结果（真实代码 + 真实 Embedding 模型，只读）

对全部 12 个版本执行 load_index（dimension=512、embeddingModel=BAAI/bge-small-zh-v1.5、expected_checksum=manifest.checksum、真实模型指纹）：

- 12/12 加载成功；checksum 复算 12/12 一致；ntotal 与 id_map 条目数一致。
- 4 个 legacy：index_kind=vector、fingerprint_status=legacy、bm25_path=None、chunkCount=12/15/15/12。
- 8 个 hybrid：index_kind=hybrid、fingerprint_status=verified、bm25_path 为对应 public/<id>/bm25.index、chunkCount 与 manifest 一致。
- 真实查询编码后向量检索 12/12 成功；legacy 的 top3 为 chunkId 12（score 0.782141）、4（0.748820）、6（0.735136）等，hybrid 同查询向量 top3 相同（在相同文档集上）。
- 空索引：search_index 在 ntotal==0 时返回空列表（faiss_index.py:75-94）；缺失/损坏/类型不符：read_faiss_index 抛 INDEX_UNAVAILABLE（faiss_index.py:52-61）。
- 未发现 ID 映射缺失、重复或错位：read_id_map 已强制 faissId==chunkId 且唯一；加载后再次校验 ntotal==len(entry_map)。

### 3.3 结论

**PASS**。当前 FAISS 版本（1.16.0）读写的 12 个真实索引与当前加载/检索代码完全兼容；格式、维度、数量、ID 映射、checksum 均自洽。注：本阶段为进程内只读加载，不代表 Docker 容器内 RAG 服务已实际启动（§13.1）。

## 4. G2 Embedding 兼容性

### 4.1 当前模型指纹（真实文件计算）

- embeddingModel=BAAI/bge-small-zh-v1.5；dimension=512；maxLength=512；normalize=true；preprocessVersion=v1。
- modelFile=model_optimized.onnx，modelSha256=1294ea4b6331115a353d81f96b85e8c8d7fdcc284453d5b2fab5b016230aad38。
- tokenizerFile=tokenizer.json，tokenizerSha256=48cea5d44424912a6fd1ea647bf4fe50b55ab8b1e5879c3275f80e339e8fae26。

### 4.2 与索引的一致性

- 8 个 hybrid manifest 的 fingerprint 与当前指纹逐字段 match=true（diffs 为空），加载时 fingerprint_status=verified。
- 4 个 legacy manifest 无 fingerprint，check_fingerprint 返回 legacy 并接受（fingerprint.py:64-70）。这意味着这 4 个版本的模型来源未被指纹强校验，属历史遗留限制；从文件与维度看与当前模型一致（model_optimized.onnx 同为 94,781,076 B、dimension=512）。
- 真实编码器只读加载：query shape [1,512]、dtype float32、L2 norm=1.0、有限值；encode_documents shape [2,512]；encoder.fingerprint() 与当前指纹一致。
- 查询与索引向量使用同一 Encoder 与同一归一化（encoder.py 强制 L2 归一化，空文本报 embedding_failed），查询/文档均 L2 归一化，满足 IndexFlatIP 的 cosine 语义。

### 4.3 结论

**PASS**（legacy 版本无指纹属已知风险，不阻塞当前使用；若要求更强 provenance，需重建索引，超出本阶段授权）。

## 5. G3 Sparse 检索兼容性

### 5.1 持久化与加载

- bm25.index 为纯 JSON（禁 pickle），format=bm25-json、formatVersion=1；写入使用临时文件 + fsync + os.replace 原子替换。
- read_bm25 校验：文件存在/可解析、format/formatVersion、indexVersionId、scope、k1/b（容差 1e-9）、tokenizer.version/preprocessVersion/lexiconVersion、count 与 documents 数、chunk_id>0 且唯一、terms 形状 [chunkId,tf] 且 tf>0 无重复、与 expected_chunk_ids 集合完全一致；任何不一致抛 INDEX_UNAVAILABLE（bm25.py:210-346）。
- 8 个 hybrid 索引 read_bm25 全部通过；manifest.bm25.tokenizerVersion="jieba-0.42.1"、preprocessVersion="v1"，与当前 tokenizer_info（lexiconVersion=5203c6f280ffb818）完全一致；k1=1.5、b=0.75 与当前 Settings 默认值一致。

### 5.2 分词与查询

- 构建与查询共用 rag/app/index/tokenization.py 的 tokenize（NFKC、lower、空白压缩、jieba 分词、去纯标点/停用词但保留否定词），分词器版本 jieba-0.42.1。
- Bm25Index.search：idf/tf 加权，按 (-score, chunk_id) 稳定排序，只返回正分（bm25.py:103-126）。
- 真实查询下 hybrid 结果包含非空 bm25Rank/bm25Score（例如 indexes-step3b/v3：chunk 12 faissRank1/bm25Rank2、chunk 2 faissRank4/bm25Rank1）；legacy 索引因无 BM25 通道，bm25 字段为 null（修复后行为，§10.3）。

### 5.3 结论

**PASS**。当前依赖版本（jieba 0.42.1）与持久化格式、元数据、chunk 集合、分词预处理完全兼容。

## 6. G4 Hybrid 融合兼容性

- 融合算法为 RRF：score=Σ 1/(k+rank)，k=60；faissTopN=40、bm25TopN=40、maxCandidates=100（config.py 默认值与真实索引构建时的参数一致）。
- 两路 chunk 标识同一空间（id_map 的 chunk_id）；融合前各自通道内去重（保留最好名次），并集后按 (-rrf_score, chunk_id) 排序，再按 max_candidates 截断；融合结果必须全部命中 id_map，否则 INDEX_UNAVAILABLE（registry.py:117-141）。
- 单路无结果：另一路仍可返回候选；未命中通道的名次/分数为 None 而不是 0（rrf.py 语义；index_service._hybrid_hit 原样输出）。
- 重复文档：同一 chunkId 在两路各出现一次时只保留一个融合候选并累加分数。
- 稳定性：同一查询连续调用两次，候选顺序与分数完全一致（探针实测 12/12 稳定）。
- 权重/Top-K 参数无异常：索引 manifest 的 bm25 参数快照与当前 Settings 一致；无额外权重配置被误改。
- 双路真实一致：8 个 hybrid 索引真实查询修复前后结果完全相同（见 §10.3 对比数值）。

结论：**PASS**。融合逻辑与既有业务语义一致，本阶段未修改融合算法、阈值或 Prompt。

## 7. G5 配置、路径与 Docker 部署兼容性

### 7.1 代码路径

- 索引根：Settings.index_root 默认 "data/indexes"；index_root_path（config.py:169-172）对相对路径以 RAG_ROOT（config.py:22 = rag/ 目录）为基准，可用环境变量 RAG_INDEX_ROOT 覆盖（config.py:195）。
- rag/app 下 grep 未发现任何 C:\ 或 D:\ 硬编码路径；代码不依赖 Windows 本机路径。容器内通过 RAG_INDEX_ROOT=/app/data/indexes 指定绝对路径。
- 模型路径：RAG_EMBEDDING_MODEL_PATH / RAG_RERANK_MODEL_PATH 环境变量覆盖；索引与模型均按只读目录设计，检索路径不写入索引目录。

### 7.2 Docker 部署事实（只读检查，未启动）

- deploy/docker-compose.yml:116-117 将 ../rag/data/models 与 ../rag/data/indexes 只读挂载到 /app/data/models、/app/data/indexes；:109 设置 RAG_INDEX_ROOT=/app/data/indexes。
- 默认挂载根下只有 legacy 纯向量目录（public/1..4）；8 个 hybrid 实验目录（indexes-step3b/3c/step4/step4fix）不在挂载范围内。
- 因此当前 compose 配置下：无论数据库 active 指向何处，容器内都不可能加载到 hybrid 索引；修复后 legacy 版本会降级为向量单路（不再 503），但关键词通道缺失。
- 索引目录为只读挂载：POST /internal/v1/index/build 需要写 root/.tmp 并 rename 版本目录（builder.py:104、194-196），在 compose 容器内必然失败。重建索引必须在容器外或临时可写挂载中进行，属后续独立授权事项（本阶段未执行）。
- /health 只返回 status/service/version/python/rerank，不暴露 active 索引状态（routes.py:88-107）；运行时诊断需依赖检索响应字段（indexKind/fingerprintStatus）或日志。
- 未发现依赖 Windows 专有路径、反斜杠或大小写敏感的代码；paths.py 明确拒绝反斜杠与 ..（paths.py:80-95）。

### 7.3 结论

**PASS（检索代码路径兼容）**，同时记录部署层已知限制 L1（hybrid 产物不在挂载根）与 L2（构建端点需要可写索引根）。两者均属部署/运维配置问题，不在本阶段授权范围内修改。

## 8. 问题清单及严重程度

| ID | 级别 | 状态 | 问题 | 证据 |
| --- | --- | --- | --- | --- |
| P0 | P0 | 无 | 未发现索引损坏、数据丢失或加载路径不安全的问题 | §3–§7 全量加载成功，未写入任何索引 |
| P1-1 | P1 | **已修复** | legacy 纯向量 active 索引下 Hybrid 端点固定 503，Go 知识问答链路不可用；生产 Go 只调用 hybrid 端点，无降级路径 | registry.py 修复前 search_hybrid 在 _bm25 为 None 时抛 INDEX_UNAVAILABLE；Go mapHybridFailure 归 70008/503 |
| P1-2 | P1（测试缺口） | **已修复** | 既有测试只覆盖 hybrid 索引，未覆盖"legacy active + hybrid 检索"场景，导致 P1-1 长期未被发现 | 新增 test_index.py::test_legacy_vector_index_hybrid_search_degrades、test_retrieval.py::test_hybrid_search_degrades_for_legacy_vector_index |
| P2-1 | P2 | 保留（设计如此） | 显式 BM25 检索端点 /internal/v1/retrieval/bm25 对 legacy 索引仍返回 503 | registry.py:83-86；该端点仅用于评测与排障 |
| P2-2 | P2 | 记录未修 | 部署层：默认挂载根只有 legacy 索引，hybrid 产物不在挂载范围；容器内只能降级为向量检索 | deploy/docker-compose.yml:109、116-117；§7.2 |
| P2-3 | P2 | 记录未修 | 部署层：索引根只读挂载，容器内无法执行索引构建 | builder.py:104、194-196；§7.2 |
| P2-4 | P2 | 记录未修 | legacy 索引无 fingerprint，模型 provenance 未被强校验（仅 legacy 兼容分支接受） | fingerprint.py:64-70；§4.2 |
| P2-5 | P2 | 记录未修 | builder 拒绝覆盖已存在版本目录；若 DB 重置后新版本 id 撞上默认根 public/1..4，重建会 index_conflict | builder.py:101-103；PHASE23 已记录 |
| P3-1 | P3 | 已实现 | 降级告警每索引实例只记录一次，避免每请求刷日志 | registry.py:108-113 |

未发现需要"必须停止并报告"的事项：本阶段修复不需要重建索引、不换模型、不改数据格式、不改 DB/Migration、不改 Dockerfile/Compose、不改 Go/Web 接口契约、不引入新外部服务。

## 9. 实际修改文件与原因

### 9.1 生产代码（1 个文件）

| 文件 | 修改 | 原因 | 修复前 | 修复后 |
| --- | --- | --- | --- | --- |
| rag/app/index/registry.py | search_hybrid 在 _bm25 为 None（legacy 纯向量）时降级为单路 RRF；新增模块级 logger 与 LoadedIndex._degraded_warned；bm25_search 仍保持显式 503 | 让 Hybrid 端点对默认 legacy 索引可用，同时不掩盖"声明 hybrid 但 BM25 缺失/损坏"的完整性错误（后者仍在 load_index 拒绝） | 9,890 B，sha256=6bbb797c8df58a85700476f2060133e0727bd0a2d090b861134ff4fe7fe47490（261 行） | 10,788 B，sha256=105745f5d59d0a5ab8bce7ae45f6774d42273e11e13e72149f230135f63c3b42（279 行） |

修复后关键实现（registry.py:88-141）：

- 先执行 vector_hits = self.search(query_vector, top_k=faiss_top_n)；
- if self._bm25 is None：首次调用 logger.warning（"active 索引版本 %s 为纯向量（legacy）索引，hybrid 检索降级为向量单路 RRF；indexKind=vector"），keyword_hits=[]；
- 否则 keyword_hits = self.bm25_search(...)；
- 之后统一 fuse(...) 与 entries 映射，输出 HybridCandidate（bm25_rank/bm25_score 为 None）。
- index_kind 属性不变（loaded 后仍为 vector）；声明 hybrid 但 BM25 缺失/损坏仍在 artifacts.py:223-225 与 load_index:195-212 被拒绝。

未修改 rag/app/services/index_service.py（hash 与基线一致：15,601 B，sha256=a70bbfdb4652aa37abce7520941b4c3a34547a258ca08dfa81edfd579ca0cf31）：其响应已透出 indexKind/fingerprintStatus，告警放在加载层更准确，避免在业务编排层增加分支。

### 9.2 测试与测试辅助（3 个文件，均在既有 tests/ 范围内）

| 文件 | 修改 | 说明 |
| --- | --- | --- |
| rag/tests/fakes.py | 新增 build_legacy_vector_index 辅助函数 | 用真实 artifacts/faiss 写入路径构造 legacy 纯向量索引（只有 faiss.index/id_map.json/manifest.json，manifest 不写 indexKind/fingerprint，与真实 legacy 产出一致），供隔离临时目录测试使用；不触碰正式索引 |
| rag/tests/test_index.py | 新增 test_legacy_vector_index_hybrid_search_degrades | 断言 legacy 加载成功、index_kind=vector、fingerprint legacy、hybrid 检索降级候选顺序等于向量顺序、bm25 字段全 None、RRF 分数降序、告警仅 1 次、显式 bm25_search 仍 INDEX_UNAVAILABLE |
| rag/tests/test_retrieval.py | 新增 test_hybrid_search_degrades_for_legacy_vector_index | FakeGoClient + 临时 legacy 索引 + active 版本：service.search_hybrid 返回 indexKind=vector/BM25 null；HTTP POST /internal/v1/retrieval/hybrid 返回 200（修复前该场景 503） |

修改后哈希：

- rag/tests/fakes.py：6,225 B，sha256=fc7ed3280683a5c74b3be834b02e13a96168914af0724d8356724c980015b653（183 行）
- rag/tests/test_index.py：16,952 B，sha256=d257f45e5bd04dd6ff35c7c54d1bbdb2ff6865308ae412457d8dbb3406fdf35d（428 行）
- rag/tests/test_retrieval.py：18,975 B，sha256=dbb33905c8bceb6a4f5585981ba7e783474a826cc58eb47437c1c3dd2c35ba90（510 行）

## 10. 测试命令、测试数量与结果

### 10.1 环境

- Python：rag/.venv/Scripts/python.exe，Python 3.12.10；pytest 8.3.4；faiss 1.16.0；numpy 2.5.5；onnxruntime 1.32.0；jieba 0.42.1。
- 工作目录：rag/（pytest 的 tmp_path 落在既有 rag/pytest-of-32951 下，属既有临时目录）。

### 10.2 全量测试

命令（cwd=rag/）：

    .\.venv\Scripts\python.exe -m pytest tests -o addopts='' -p no:warnings

结果：**171 passed，0 failed，0 skipped，7.58 s**（2026-11-27 23:32 前后）。收集：171 tests collected（1.41 s）。

- 定向新测试（-v）：test_index.py::test_legacy_vector_index_hybrid_search_degrades PASSED；test_retrieval.py::test_hybrid_search_degrades_for_legacy_vector_index PASSED；2 passed，1.39 s。
- 未修改任何既有测试的预期值；新增用例只针对新行为。

### 10.3 真实索引只读探针（修复后）

探针脚本：C:\Users\32951\AppData\Local\Temp\p28probe\probe3.py（仓库外；运行时复制为仓库根临时脚本执行后删除），使用真实 EmbeddingEncoder + 真实 FAISS/BM25 只读加载全部 12 个真实索引：

- legacy 4 个（默认根）：修复后 search_hybrid 返回候选 12/15/15/12 条，bm25_rank/bm25_score 全为 None，index_kind=vector，fingerprintStatus=legacy；每个索引两次调用只产生 1 条降级 warning（总计 4 条）。
- hybrid 8 个：search_hybrid 候选数与 chunkCount 一致（12/15/15/12/15/30/15/15），bm25Rank 非空，index_kind=hybrid，fingerprintStatus=verified，无降级 warning。
- 真实查询 "高血压患者日常应该如何控制血压？"：legacy 修复后 hybrid 顶点为 chunk 12（faissRank1，rrf 0.016393）、4（faissRank2）、6（faissRank3），bm25Rank 全 None；hybrid 顶点如 indexes-step3b/v3 chunk 12（faissRank1，bm25Rank2，rrf 0.032522）。
- 修复前后 hybrid 结果完全一致：probe2（修复前）与 probe3（修复后）对 indexes-step3b/v3 给出相同的 chunk 12/2/4 顺序与 rrf 0.032522/0.032018/0.031514 及相同通道名次；其余 hybrid 索引同样一致（回归证据）。
- 加载方式为进程内只读 Python 调用，未启动 RAG 服务、未发送 HTTP 检索请求（HTTP 行为仅通过 FastAPI TestClient 单测覆盖）。

### 10.4 复现命令

    # 全量测试（cwd=rag/）
    .\.venv\Scripts\python.exe -m pytest tests -o addopts='' -p no:warnings
    # 真实索引只读探针（仓库外脚本，cwd=仓库根，执行后删除临时脚本）
    rag\.venv\Scripts\python.exe .p28probe3_run.py

## 11. 正式索引及模型文件是否保持不变

**保持不变**（只读操作；未写入、未重命名、未删除任何索引/模型文件）：

- rag/data/indexes 12 个文件（124,566 B）SHA-256 全部与修复前快照 MATCH：
  - public/1：faiss ddab2e3e5638613aef06b1df3599c52538beb18bc14c97da1e44e42aa34ac492、id_map 7ff3055abb3eeecb8459e4b38d390be0e513639b23288865e3d9ffa7a9840f1e、manifest 30d640d4b5d517a5f0bc9257b9338b11b2652c28a35e3bfd92a8b7142418c61b
  - public/2：faiss e33b00b10516961381fb149f92f7dbd759df9b41ac1b23390922f1566b4fd1bb、id_map ec2affc3fd096620bfa17014f1f60499dca8735583b48706f943d72d163ca1a7、manifest b0e979e53fe9810d4110f33d32584ab5b4438f245154f7c7872e982b663d18b2
  - public/3：faiss 6eff9394540cd7edd4324390ea53e9e6633787f80687fcd7342ebbe0d3944d11、id_map 269126b09da4577d46cb290e78896e274724814f5120d9457bb98cdae4be7c68、manifest af0995630395bfab5ed338401758870ee92ec17366c9e8caeb6fe33fd8171d73
  - public/4：faiss b497aec057d60fa07d8b8379327e1f138eabf30ca5042d3ff572d97051fc56a2、id_map d6401f1ce5aa94ae1ed590e0d703efc281137f67b5999eff411b5a4fb5d00892、manifest ba73c99536bf8c3af19f87a1d1728db0f5939b85f60ffb30aa620dbee68b4140
- rag/data/models 保持 12 个文件、1,224,891,422 B；关键哈希 MATCH：bge-small-zh-v1.5/model_optimized.onnx 1294ea4b...aad38、bge-small-zh-v1.5/tokenizer.json 48cea5d4...ae26、bge-reranker-base/onnx/model.onnx 15b9a8c3da82eddf263df571281166e00e9308fe19d077084b642ebfcaf06d2b。
- 8 个 hybrid 索引目录同样只有只读读取（load_index/read_bm25/search），无写入；未执行索引构建脚本（builder.build_index 未被调用）。
- Dockerfile、requirements.txt、.dockerignore、deploy/docker-compose.yml 哈希保持不变：rag/Dockerfile 76ea6fe12d3821f190b47e9497c43ba7d65ece2beb1232cdfef4b5b14d83824e；rag/requirements.txt 49f5477611d1406f5b36c729f8343cbd71bac6ee922a4f9024450c01e94c25fe；rag/.dockerignore a52926e692f2353f7fa4224e43139f1bee99ef7993c9d414057828684d08f52e（PHASE26 版）；deploy/docker-compose.yml 0981e03dbe74ff74776f922cf9258cf51960d896a190fe38fc395fb38af91b7d。
- 副产物处理：探针导入 jieba 会在 cwd 生成 jieba.cache（9,254,935 B）。已将其移出仓库到 C:\Users\32951\AppData\Local\Temp\p28probe\（jieba.cache.byproduct、jieba.cache.run2、jieba.cache.run3、jieba.cache.pytest），仓库内与 rag/ 下已不存在 jieba.cache；测试重跑刷新了既有 __pycache__（未跟踪目录，属测试副产物，未清理）。

## 12. Git HEAD 与工作区前后变化

| 项目 | 阶段开始时 | 本报告写入前 | 本报告写入后（实测） |
| --- | --- | --- | --- |
| 分支 | main | main | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 | 同左（未变） | 同左（未变） |
| git status --porcelain | 233（60 modified + 173 untracked） | 233（60 + 173） | 234（60 + 174，唯一新增本报告） |
| git status --porcelain -uall | 7,117（60 + 7,057） | 7,117（60 + 7,057） | 7,118（60 + 7,058，唯一新增本报告） |

说明：

- 本阶段修改的 4 个文件全部位于既有未跟踪目录 rag/ 内（rag/ 整体为 untracked），因此 porcelain 顶层计数不变，仅新增报告 1 个文件。
- 未执行任何 Git 写操作（无 add/commit/checkout/reset/clean/stash 等）；未清理既有 dirty/untracked 内容（工作区此前已高度 dirty）。
- 未修改 backend/、frontend/、deploy/、docs/ 既有文件；未修改数据库、Migration、Dockerfile、Compose、索引、模型。

## 13. 未验证事项、遗留风险与后续建议

### 13.1 未验证事项（NOT VERIFIED）

| 项目 | 原因 |
| --- | --- |
| 数据库当前 active 索引版本 | 本阶段不连 MySQL；数据库 active 指向哪个版本、checksum/bm25_path 是否与磁盘一致无法核验 |
| Docker 容器内 RAG 服务实际启动与检索 | 本阶段禁止 docker run/compose；仅静态检查 compose 与进程内只读加载 |
| Go API ↔ RAG 真实运行时集成 | 未启动 Go API/RAG；仅静态确认生产路径只调用 hybrid 端点及错误映射 |
| 真实 HTTP 检索请求 | 未向 RAG 服务发请求；HTTP 行为仅由 TestClient 单测覆盖 |
| 容器内路径映射（/app/data/indexes 与挂载实际内容） | 未启动容器；compose 配置为只读推演 |
| Reranker 真实推理 | 本阶段不涉及（RAG 默认 rerank_enabled=true，Go 侧默认关闭；未运行推理） |

### 13.2 遗留风险

1. 默认索引根只有 legacy 纯向量版本：修复后 Hybrid 端点可用但等价于纯向量检索（关键词通道缺失），检索召回质量低于真正的 hybrid 索引。
2. hybrid 实验目录不在 compose 挂载根内：即使 DB active 指向 hybrid 版本，当前部署也加载不到其 bm25.index，需要部署配置或索引布局调整（本阶段未改）。
3. legacy 无 fingerprint：模型 provenance 未被强校验；若未来更换模型文件，legacy 版本不会因指纹不一致被拒绝（但维度/模型名仍会校验）。
4. 索引根只读挂载导致容器内无法重建索引；重建需容器外/可写挂载，属于后续授权事项。
5. 版本目录不可覆盖（builder index_conflict）：DB 重置后新版本 id 可能撞上默认根 public/1..4，需要新版本 id/新索引根，属后续授权事项。
6. 部署层 /health 不暴露索引状态，运行时排障需依赖检索响应字段或日志。

### 13.3 PHASE29 运行时验收前置条件

1. 确认数据库 active 索引版本及其 checksum/bm25_path 与磁盘目录一致（需单独授权连 MySQL 只读查询）。
2. 启动 RAG 容器（需授权 docker run/compose），挂载模型与索引（只读），配置 RAG_INTERNAL_TOKEN/RAG_GO_INTERNAL_TOKEN/RAG_INDEX_ROOT。
3. 确认 RAG 容器内 active 索引可加载：/health 不返回索引状态，需通过带内部 token 的 /internal/v1/retrieval/hybrid 冒烟（或观察日志）。
4. Go API 与 RAG 联调：真实 POST /api/v1/ai/chat 知识问答路径，确认不再出现 70008/503。
5. 若要求真实 hybrid（关键词通道），需先决定索引迁移/重建方案（改挂载根或 DB 重建），这属于新的独立授权阶段。

### 13.4 PHASE16 relevance gate 独立状态

- PHASE16 的 evidence relevance gate 仍然 **BLOCKED**，本阶段未解决、未改变其冻结状态。
- PHASE16 问题是缺少经过标注与校准的证据相关性判断机制；BM25 缺失/兼容是索引产物与加载逻辑问题，两者不可互相替代。
- 本阶段未设计相关性阈值、未把 BM25 分数当作 relevance threshold、未修改 Prompt/阈值/引用机制。
## 14. 报告定稿记录

- 正文（第 1 行至 §13 末行，不含本节）字节数：32531 B；行数：363；SHA-256（对正文 UTF-8 字节计算）：ee0b186611dabf4342432169c1af849777309b228d95006e9a3f94d954d41075。
- 全文件（含本节）：33041 B、369 行。
- 计算口径：SHA-256 取从文件首行到 §13 段落最后一行（含结尾换行）的全部 UTF-8 字节；可用删除本 §14 后复核。
- 报告路径：docs/phase28-hybrid-index-compatibility-report-2026-11-27.md。
