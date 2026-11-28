# 第六阶段 Step 3C 交付报告：Cross-Encoder Rerank 重排序

- 任务编号：PHASE6-STEP3C
- 完成时间：2026-11-22
- 执行方式：在既有未提交工作区上增量开发（未 reset / 未 clean / 未覆盖已有工作）
- Git 基线：`ef7859d655683f63aad939193440bad2ac6e6aa4`（本阶段未产生任何 commit）
- 结论：模型可本地 CPU 运行；Rerank 算法、API、Go 集成、降级、四方案评测全部落地；
  Python 169 项、Go 四包测试全绿；22 条评测集上 Rerank 的 Top-1 / MRR / nDCG@5 均为 1.0，
  但**单次请求成本从约 33ms 上升到约 1.1s**，是否上线需按业务时延预算决定（见 §15）。

---

## 1. 开发环境与硬件环境

| 项目 | 实际值 |
| --- | --- |
| 操作系统 | Windows 11 家庭版 中文版，Build 26100 |
| CPU | 11th Gen Intel(R) Core(TM) i5-11400H @ 2.70GHz（6 物理核 / 12 逻辑核） |
| 内存 | 15.9 GB |
| Python | 3.12.10（`rag/.venv`，AMD64） |
| 推理后端 | onnxruntime 1.32.0（CPU ExecutionProvider） |
| 深度学习框架 | 无 PyTorch；模型加载与推理全部走 fastembed 0.9.1 的 ONNX Cross-Encoder |
| Go | 项目既有工具链（`go build` / `go vet` / `go test` 全部本机执行） |
| MySQL | 8.0.45 `127.0.0.1:3306`（仅用于 Go 测试与联调，Python 不连库） |
| 关键依赖版本 | fastapi 0.115.6、uvicorn 0.32.1、pydantic 2.10.4、httpx 0.28.1、numpy 2.5.5、faiss-cpu 1.16.0、fastembed 0.9.1、onnxruntime 1.32.0、tokenizers 0.23.3、jieba 0.42.1、pytest 8.3.4、ruff 0.8.4 |

说明：本机 Python 进程写 `%TEMP%` / `.tmp` 会被系统拒绝（WinError 5），因此 Go 构建统一使用
`GOTMPDIR/GOCACHE` 指向仓库内 `tmp_go_tmp/`、`tmp_go_cache/`（已加入 `.gitignore`）；
pip 安装与 pytest 临时目录同样重定向到仓库内 `tmp_pip_cache/`、`tmp_pip_tmp/`。

---

## 2. 模型选型、来源与许可证

| 项目 | 值 |
| --- | --- |
| 模型名称 | **BAAI/bge-reranker-base** |
| 类型 | Cross-Encoder（query 与文档联合编码后输出单个相关性 logit） |
| 许可证 | MIT |
| 上游来源 | https://huggingface.co/BAAI/bge-reranker-base |
| 实际下载源 | https://hf-mirror.com/BAAI/bge-reranker-base/resolve/main/（PowerShell `curl.exe` 下载） |
| 磁盘占用 | 约 1.04 GB（`onnx/model.onnx` 单文件 1,112,459,588 B） |
| 本地目录 | `rag/data/models/bge-reranker-base/`（已被 `rag/.gitignore` 的 `data/models/` 覆盖，不进 Git） |
| 运行设备 | CPU |

### 2.1 为什么不用云端 API

任务书要求默认不使用外部模型 API；本机 15.9GB 内存 + 6 核 CPU 足以跑 base 级 Cross-Encoder，
实测加载 2.7~3.8s、20 候选单次推理约 1.2s，满足「可运行、可评测」的要求，因此不引入付费服务，
也不引入任何第三方 LLM。

### 2.2 选型对比（实际评估过的备选）

任务书建议先评估 `BAAI/bge-reranker-base`。实测该模型在本机 CPU 上可加载、可推理、结果确定，
未再引入更轻量模型；若后续时延不可接受，可换 `bge-reranker-v2-m3` 的量化版本或更小的
`bge-reranker-base` int8 导出，但**本次未做量化，报告中的耗时即为 fp32 ONNX 的真实值**。

---

## 3. 模型加载方式与实际文件指纹

### 3.1 下载方式（必须注意的坑）

本机 Python 走 `huggingface_hub` 下载会因 `certificate verify failed: unable to get local issuer certificate`
失败（系统 TLS 用 Windows 证书库，Python 用 certifi），Step 3A 已经踩过同一个坑。
因此**不要**用 `TextCrossEncoder(model_name=...)` 触发自动下载，改用 PowerShell:

```powershell
curl.exe -L -o rag/data/models/bge-reranker-base/onnx/model.onnx ^
  https://hf-mirror.com/BAAI/bge-reranker-base/resolve/main/onnx/model.onnx
```

需要 5 个文件：`onnx/model.onnx`、`tokenizer.json`、`tokenizer_config.json`、
`special_tokens_map.json`、`config.json`。缺 `tokenizer.json` 或 `special_tokens_map.json` 会在加载阶段直接报错。

### 3.2 加载实现

`rag/app/rerank/model.py` 的 `FastEmbedCrossEncoder`：

```python
from fastembed.rerank.cross_encoder import TextCrossEncoder
model = TextCrossEncoder(
    model_name="BAAI/bge-reranker-base",
    specific_model_path=str(model_dir),   # 本地目录，禁止联网
    lazy_load=False,
    threads=threads,                      # 0 表示交给 onnxruntime 默认
)
scores = list(model.rerank(query, documents, batch_size=8))
```

- **进程级单例**：`RerankService._ensure_model()` 双检锁，整个进程只加载一次；
  模块级 `get_rerank_service(settings)` 再按（enabled, model, model_path, device, threads）缓存一个 service 单例。
- **懒加载**：默认首次请求时加载；`RAG_RERANK_PRELOAD=true` 时由 daemon 线程后台预加载。
- **加载失败不影响启动**：状态置为 `failed` 并记录 `lastError`，Sidecar 仍能提供
  vector / bm25 / hybrid 检索与全部导入接口；重排序请求返回 503 `RERANK_UNAVAILABLE`。
- **推理模式**：ONNX Runtime 推理天然无梯度（没有 autograd），不存在 PyTorch 的 `no_grad` 开关；
  代码中不保留任何中间张量引用。
- **状态可观测**：`GET /internal/v1/rerank/status` 与 `GET /health` 的 `rerank` 字段
  （`enabled/ready/state`，state ∈ `disabled|unloaded|loading|ready|failed`）。

### 3.3 文件指纹（SHA-256，大写）

| 文件 | 字节数 | SHA-256 |
| --- | --- | --- |
| `onnx/model.onnx` | 1,112,459,588 | `15B9A8C3DA82EDDF263DF571281166E00E9308FE19D077084B642EBFCAF06D2B` |
| `tokenizer.json` | 17,098,107 | `9EB652AC4E40CC093272BBBE0F55D521CF67570060227109B5CDC20945A4489E` |
| `config.json` | 799 | （小文件，未计入指纹） |
| `tokenizer_config.json` | 443 | （同上） |
| `special_tokens_map.json` | 279 | （同上） |

`tokenizer_config.json` 中的 `model_max_length` 作为模型侧硬上限（512），
Python 侧另有字符级截断（默认 1024 字符）作为业务保护，两者叠加。

### 3.4 真实加载与推理实测

| 场景 | 实测值 |
| --- | --- |
| 模型加载（冷，单进程） | 3.752 s |
| 首次推理（3 条候选） | 0.072 s |
| 二次推理（3 条候选，同进程） | 0.066 s |
| 确定性 | 同 query 同候选重复调用，分数完全一致 |
| 语义正确性 | 「高血压患者日常运动需要注意什么」→ 3 条文档分数 `[6.5053, -6.6121, 1.4508]`，相关文档为正、无关文档为负 |
| 分数是否归一化 | **否**。直接使用模型原始 logit，不做 sigmoid，不解释为概率 |
| 是否随 batch 变化 | 否（batch 8 与单条结果一致，见 `tests/test_rerank_model.py`） |

---

## 4. 修改文件清单

### 4.1 Python（新增）

| 文件 | 字节 | 说明 |
| --- | --- | --- |
| `rag/app/rerank/__init__.py` | 508 | 常量 `DEFAULT_MODEL_NAME` / `DEFAULT_MODEL_DIR` 与导出 |
| `rag/app/rerank/model.py` | 2,353 | `CrossEncoder` Protocol + `FastEmbedCrossEncoder`（唯一接触 fastembed 的地方） |
| `rag/app/rerank/service.py` | 13,085 | `RerankService`：状态机、懒加载、参数校验、截断、超时、稳定排序、单例 |
| `rag/tests/test_rerank_model.py` | 2,931 | 7 项（真实模型，缺失自动 skip） |
| `rag/tests/test_rerank_service.py` | 10,646 | 28 项（FakeCrossEncoder） |
| `rag/tests/test_rerank_api.py` | 6,870 | 12 项（TestClient + 鉴权） |
| `rag/eval/bench_rerank.py` | 5,582 | 候选 5/10/20/30 分档基准与冷启动测量 |

### 4.2 Python（修改）

| 文件 | 修改内容 |
| --- | --- |
| `rag/app/config.py` | 新增 12 项 `rerank_*` 配置与 `_env_bool`；范围校验；`from_env` 读 `RAG_RERANK_*` |
| `rag/app/utils/errors.py` | 新增 `rerank_unavailable`(503)、`rerank_timeout`(504)、`rerank_failed`(500) |
| `rag/app/models/schemas.py` | 新增 `RerankCandidate/RerankRequest/RerankItem/RerankResponse/RerankStatusResponse/RerankHealth`；`HealthResponse.rerank` |
| `rag/app/api/routes.py` | 新增 `POST /internal/v1/retrieval/rerank`、`GET /internal/v1/rerank/status`；`/health` 填 rerank 状态 |
| `rag/app/main.py` | `create_app(..., rerank_service=None)`，装配 `app.state.rerank_service`，可选预加载 |
| `rag/tests/fakes.py` | 新增 `FakeCrossEncoder`（延迟、异常、指定输出、调用记录） |
| `rag/eval/run_retrieval_eval.py` | 支持 `--modes vector,bm25,hybrid,rerank`、`--candidate-top-k`、nDCG@5、Candidate Recall@20、rerank 分段耗时 |
| `rag/.env.example` | 补全 `RAG_HYBRID_*` 与 `RAG_RERANK_*` 共 17 项说明 |
| `rag/requirements.txt` | 无新增第三方依赖（fastembed / onnxruntime / numpy 在 Step 3A 已固定版本） |

### 4.3 Go（新增）

| 文件 | 字节 | 说明 |
| --- | --- | --- |
| `backend/internal/rag/client.go` | 9,843 | Sidecar HTTP 客户端：`Hybrid` / `Rerank` / `Status`，哨兵错误与 `APIError` |
| `backend/internal/rag/client_test.go` | 9,839 | 10 项（httptest） |
| `backend/internal/service/knowledge_retrieval_service.go` | 17,784 | 编排：入参校验 → hybrid → rerank → 二次回表校验 → 降级 |
| `backend/internal/service/knowledge_retrieval_service_test.go` | 21,442 | 23 项 |
| `backend/internal/handler/knowledge_retrieval_internal_handler.go` | 2,725 | `SearchRetrieval` |
| `backend/internal/dto/request/knowledge_retrieval_internal.go` | 287 | `KnowledgeRetrievalSearchReq{Query, TopK}` |
| `backend/internal/router/knowledge_retrieval_http_test.go` | 7,218 | 6 项路由/鉴权测试 |
| `backend/internal/config/rag_config_test.go` | 3,201 | 2 项配置默认值与回落测试 |

### 4.4 Go（修改）

| 文件 | 修改内容 |
| --- | --- |
| `backend/internal/config/config.go` | 新增 `RAGConfig`（base_url / timeout / rerank_* / max_query_chars / internal_token）、`AIH_RAG_*` 覆盖、`internal.token` 回落 |
| `backend/configs/config.yaml` | 新增 `rag:` 段 |
| `backend/internal/pkg/errcode/errcode.go` | `ErrRAGUnavailable=70008`(503)、`ErrRAGTimeout=70009`(504)、`Error.HTTPStatus` |
| `backend/internal/pkg/response/response.go` | `Fail` 优先使用错误自带 HTTP 状态码 |
| `backend/internal/handler/handlers.go` | 聚合结构新增 `KnowledgeRetrieval` 字段（`New` 签名不变） |
| `backend/internal/router/v1_internal.go` | 新增内部路由组 `POST /internal/v1/knowledge/retrieval/search`（独立 1MB BodyLimit） |
| `backend/internal/router/router.go` | 传入 `h.KnowledgeRetrieval` |
| `backend/internal/bootstrap/app.go` | 装配 rag 客户端与检索服务（令牌回落 `cfg.Internal.Token`） |

---

## 5. 新增 API 与请求响应结构

### 5.1 新增 1：重排序（Python Sidecar）

`http
POST /internal/v1/retrieval/rerank
X-Internal-Token: <internal-token>
Content-Type: application/json
`

请求：

`json
{
  "query": "高血压患者日常运动需要注意什么",
  "candidates": [
    {
      "chunkId": "12",
      "content": "运动强度与心率……",
      "rrfRank": 1,
      "rrfScore": 0.0328,
      "faissRank": 2,
      "faissScore": 0.820419,
      "bm25Rank": 1,
      "bm25Score": 6.41,
      "documentId": "4",
      "documentVersion": 1,
      "contentHash": "…"
    }
  ],
  "topK": 5
}
`

说明：
- `chunkId` 用字符串传递（与 Step 3B 一致，避免 JS 侧大整数精度问题），服务端归一化为十进制整数去重。
- `documentId/documentVersion/contentHash` 是可选字段，Python **原样回传、不做校验**；
  Go 必须以 `chunkId` 自己回表取权威值（见 §6）。
- 缺字段或字段为 null 表示该通道未命中，不伪造分数（与 RRF 一致）。

响应：

`json
{
  "items": [
    {
      "chunkId": "12", "documentId": "4", "documentVersion": 1, "contentHash": "…",
      "content": "运动强度与心率……",
      "faissRank": 2, "faissScore": 0.820419,
      "bm25Rank": 1, "bm25Score": 6.41,
      "rrfRank": 1, "rrfScore": 0.0328,
      "rerankRank": 1, "rerankScore": 7.235431
    }
  ],
  "model": "BAAI/bge-reranker-base",
  "candidateCount": 15,
  "returnedCount": 5,
  "rerankMs": 922.4,
  "truncatedCount": 0,
  "scoringMode": "cross-encoder"
}
`

字段语义：
- `rerankRank` 从 1 开始，按 `rerankScore` 降序；**同分时按原始 `rrfRank` 再按输入顺序**（稳定排序）。
- `rerankScore` 是模型原始 logit，可正可负（实测范围约 -12 ~ +8），**不是概率、不是医学可信度**，
  不同模型/不同版本之间不可比较。
- `truncatedCount` 统计被字符截断的候选数（截断只作用于送入模型的文本，返回的 `content` 仍是完整正文）。
- `candidateCount` 是输入候选数，`returnedCount` 是返回条数（= min(topK, candidateCount)）。

### 5.2 新增 2：模型状态

`http
GET /internal/v1/rerank/status
X-Internal-Token: <internal-token>
`

`json
{
  "enabled": true, "model": "BAAI/bge-reranker-base", "state": "ready", "ready": true,
  "loadSeconds": 3.752, "device": "cpu", "lastError": null,
  "candidateLimit": 30, "defaultTopK": 5, "maxTopK": 10,
  "maxQueryChars": 500, "maxDocumentChars": 1024, "timeoutSeconds": 10.0
}
`

### 5.3 新增 3：Go 内部检索入口（本步骤唯一的 Go 侧新接口）

`http
POST /internal/v1/knowledge/retrieval/search
X-Internal-Token: <internal-token>
Content-Type: application/json

{"query": "高血压患者日常运动需要注意什么", "topK": 5}
`

响应（成功）：

`json
{
  "code": 0,
  "message": "ok",
  "data": {
    "mode": "rerank",
    "degraded": false,
    "indexVersionId": "1",
    "candidateCount": 15,
    "returned": 5,
    "hybridMs": 54.6,
    "rerankMs": 922.4,
    "totalMs": 978.6,
    "items": [
      {
        "chunkId": 12, "documentId": 4, "documentVersion": 1, "chunkIndex": 2,
        "contentHash": "…", "content": "运动强度与心率……",
        "faissRank": 2, "faissScore": 0.820419,
        "bm25Rank": 1, "bm25Score": 6.41,
        "rrfScore": 0.0328,
        "rerankRank": 1, "rerankScore": 7.235431
      }
    ]
  }
}
`

降级时 `mode="rrf"`、`degraded=true`、`degradedReason` 为
`rerank_unavailable|rerank_timeout|rerank_failed|rerank_invalid` 之一，`rerankRank/rerankScore` 为 `null`。

错误码：

| 场景 | HTTP | code | message |
| --- | --- | --- | --- |
| 缺/错内部令牌 | 401 | 20001 | 内部接口认证失败 |
| query 为空 / 超 500 字符 / topK>10 / JSON 非法 | 400 | 10001 | 参数错误 |
| 混合检索不可用（Sidecar 停止） | 503 | 70008 | RAG 检索服务不可用 |
| 混合检索超时 | 504 | 70009 | RAG 检索服务超时 |

topK ≤ 0 时按默认 5 处理（不报错，与既有接口一致）。

---

## 6. Go 调用流程与二次校验

### 6.1 分层与调用链

```
Handler  SearchRetrieval(KnowledgeRetrievalSearchReq)
  ↓
Service  KnowledgeRetrievalService.Retrieve(ctx, query, topK)
  ↓ ① 入参校验（trim、字符数、topK 边界）
  ↓ ② rag.Client.Hybrid(query, hybridTopK)            → Sidecar /internal/v1/retrieval/hybrid
  ↓ ③ 候选裁剪到 MaxCandidates，rrfRank = 下标+1
  ↓ ④ rag.Client.Rerank(query, candidates, topK)      → Sidecar /internal/v1/retrieval/rerank
  ↓ ⑤ itemsFromRerank 形状校验（重复/越界/未知 chunkId → 降级）
  ↓ ⑥ repo.ValidateCurrentChunks(public, nil, ids)    ← 唯一权威数据源（MySQL）
  ↓ ⑦ 回表结果必须与去重后条目数一致，否则降级
  ↓
Sidecar  FastAPI（只做打分，不连 MySQL、不查库）
```

### 6.2 二次校验规则（不接受 Sidecar 的任何"事实"）

1. **候选集合封闭**：`itemsFromRerank` 用 `hitsByID` 判断每个返回 `chunkId` 是否在本次
   hybrid 候选集合内；不在 → 整次结果判为不可信 → 降级。
2. **去重**：同一 `chunkId` 出现两次 → 降级（不允许返回重复切片）。
3. **数量**：`len(items) > topK` 或 `resp == nil` → 降级；客户端层
   `rag.Client.Rerank` 还要求 `returnedCount == len(items)` 且 `<= topK`。
4. **权威字段覆盖**：`documentId/documentVersion/chunkIndex/contentHash/content` 全部用
   `ValidateCurrentChunks` 返回的数据库值覆盖，不信任 Python 回传值。
5. **完整性**：`matched != unique`（有切片查不到或已失效）→ 降级，而不是「静默少几条继续返回」。
6. **可见性不越界**：`ValidateCurrentChunks` 固定 `scope=public, owner_user_id=nil`，
   SQL 条件为 `document.visibility='public' AND owner_user_id IS NULL AND status='active'
   AND review_status='approved' AND deleted_at IS NULL AND chunk.status='active'
   AND chunk.document_version=document.version`（复用 Step 3B 已验收实现）。
7. **原始信息保留**：`faissRank/faissScore/bm25Rank/bm25Score/rrfScore` 一律来自 hybrid
   （或降级前的候选），Rerank 只追加 `rerankRank/rerankScore`，不覆盖、不丢弃。

### 6.3 候选深度

候选数只由 `RetrievalConfig.MaxCandidates` 决定（默认 30），与 `MaxTopK`（默认 10）解耦；
且强制 `hybridTopK >= topK`，避免「请求 5 条却只召回 2 条候选」时重排序输入不足。
这两点是对子代理初版实现的修正（初版把候选数算成 `max(min(MaxCandidates,MaxTopK),DefaultTopK)`，
默认只给 10 条候选），已补测试
`TestKnowledgeRetrievalCandidateDepthIndependentOfMaxTopK`、
`TestKnowledgeRetrievalHybridTopKAtLeastRequested`。

---

## 7. 降级策略

原则：**重排序是增强项，不能成为基础检索的单点故障**；只要混合检索拿到了候选，就一定有结果返回。

| 情况 | Go 行为 | 响应特征 |
| --- | --- | --- |
| 配置关闭（`AIH_RAG_RERANK_ENABLED=false`） | 只调 hybrid，直接返回 RRF | `mode=rrf, degraded=false`，`rerankMs=0`，`candidateCount=topK` |
| 模型加载失败 / 模型不可用（Sidecar 503 RERANK_UNAVAILABLE） | 降级 | `mode=rrf, degraded=true, degradedReason=rerank_unavailable` |
| Sidecar 超时（`RERANK_TIMEOUT` 或传输层 deadline） | 降级 | `…=rerank_timeout` |
| Sidecar 500 / 其它 API 错误 / 传输错误 | 降级 | `…=rerank_failed` |
| 返回未知 chunkId / 重复 chunkId / 数量异常 / 回表校验不完整 | 降级 | `…=rerank_invalid` |
| 候选为 0（hybrid 无可召回切片） | 不降级，直接空结果 | `mode=rrf, degraded=false, returned=0` |
| 混合检索本身失败（Sidecar 停止/超时） | **不降级**，向上返回 503/504 | `code=70008/70009` |

实现要点：
- `degradeToRRF` 用 hybrid 原始 `hits` 顺序重建结果（`rrfRank 1..n`），**不因 rerank 失败而重排**。
- 降级路径同样执行一次回表校验，不返回失效切片。
- 日志（zap）记录 `mode/degradedReason/hybrid_ms/rerank_ms/candidate_count`；**不记录正文、不记录令牌**。
- 无重试：一次失败即降级，避免请求放大。
- ⚠️ 已知取舍：降级后若 RRF 结果被回表全部剔除，会返回 `returned=0`；这是"知识库确实没有有效切片"
  的真实状态，不是用空结果掩盖 rerank 失败（失败信息在 `degradedReason` 与日志里）。

---

## 8. Python 测试结果

执行：`rag/.venv/Scripts/python.exe -m pytest tests -q -p no:warnings` → **169 项全部通过（exit 0）**；
`python -m ruff check app tests eval` → **All checks passed!**。

| 测试文件 | 用例数 | 覆盖点 |
| --- | --- | --- |
| test_rerank_model.py | 7 | 真实模型：常量、未 load 调用报错、相关>无关（正>0>负）、确定性与 batch 无关、query 配对影响分数、超长文档不报错 |
| test_rerank_service.py | 28 | 排序保留 RRF 字段、top_k 截断、正文截断只作用于模型输入、同分按 rrfRank 稳定排序、空候选不加载模型、11 组非法参数、输出数量不一致、NaN/±Inf、模型异常、超时(504)且状态仍 ready、禁用(503)、模型目录缺失、单例只 load 一次、preload 失败不抛、配置复用、status 字段 |
| test_rerank_api.py | 12 | 无/错令牌 401（响应不含令牌）、正常请求字段完整、空候选 200、超候选上限 400、topK 越界 400、缺 query 422、模型缺失 503、禁用 503、status 鉴权、health 的 rerank 字段 |

全量分布（169）：test_api 11、test_bm25 18、test_chunker 8、test_cleaner 4、test_config 4、
test_embedding 9、test_go_client 5、test_index 18、test_parsers 13、test_pipeline 10、
test_rerank_api 12、test_rerank_model 7、test_rerank_service 28、test_retrieval 14、test_rrf 8。

模型相关用例在模型目录缺失时自动 skip（本机模型存在，7 项全部实际执行，不是 skip）。

### 8.1 实现过程中修掉的两个缺陷

1. 注入 FakeCrossEncoder 时响应 `model` 错误地返回 `settings.rerank_model` → 改为返回 `model.name`。
2. 注入模型且 `rerank_enabled=False` 时状态被强制成 `ready` → 改为 `disabled`。
3. （防御）`chunkId` 归一化为 `str(int(...))`，避免 "012" 与 "12" 被判为不同候选绕过去重。

---

## 9. Go 测试结果

执行环境：`AIH_TEST_MYSQL_DSN` 指向一次性库，`-p 1` 串行，`loc=UTC`。

| 包 / 文件 | 用例数 | 结果 | 耗时 |
| --- | --- | --- | --- |
| backend/internal/rag（client_test.go） | 10 | ok | 1.928s |
| backend/internal/config（rag_config_test.go） | 2 | ok | 0.590s |
| backend/internal/model/entity | 全部 | ok | 12.208s |
| backend/internal/repository | 全部 | ok | 11.680s |
| backend/internal/service（含 knowledge_retrieval_service_test.go 23 项） | 全部 | ok | 33.474s |
| backend/internal/router（含 knowledge_retrieval_http_test.go 6 项） | 全部 | ok | 5.063s |

静态门禁：`gofmt -l ./internal ./cmd` 无输出；`go vet ./...` exit 0。

### 9.1 Go 用例覆盖

- **Client**：请求成功、路径/令牌头正确、超时、500、不可用、非 JSON、`code!=0`、
  `returnedCount` 与 items 不一致、hits 数超过 topK。
- **Service**（23 项）：rerank 成功、关闭时直返 RRF、超时降级、503 降级、500 降级、
  未知 chunkId 降级、重复 chunkId 降级、数量超 topK 降级、失效切片剔除、回表不完整降级、
  空候选、query 空白/超长、topK 边界、候选深度、hybridTopK 下限、降级顺序保持 RRF、
  错误码映射 70008/70009。
- **Router**：无令牌 401、正常 200、非法 JSON 400、topK 越界 400、路径注册、BodyLimit。

---

## 10. 集成测试结果（真实 HTTP + MySQL）

### 10.1 环境

| 组件 | 值 |
| --- | --- |
| 数据库（联调） | `ai_health_rag_step3c_test`（新建，`migrate version=5 dirty=false`，19 表 = 18 业务表 + schema_migrations） |
| 数据库（Go 测试） | `ai_health_rag_step3c_go_test`（新建，19 表） |
| 数据库（entity 测试） | `ai_health_rag_step3c_entity_test`（新建，AutoMigrate 后 18 表） |
| DSN | `root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step3c_test?charset=utf8mb4&parseTime=True&loc=UTC` |
| Go API | `127.0.0.1:18081`，`api-step3c.exe -config .tmp/it-go-config.yaml` |
| Sidecar | `127.0.0.1:18082`，`RAG_INDEX_ROOT=data/indexes-step3c`（与 3A/3B 的索引目录隔离） |
| 内部令牌 | 通过 `AIH_INTERNAL_TOKEN` / `RAG_INTERNAL_TOKEN` / `RAG_GO_INTERNAL_TOKEN` 注入（本报告不记录取值） |
| 语料 | 5 篇 public+approved+active 文档 × 3 切片 = 15 条；扩语料后 10 篇 / 30 条 |

### 10.2 索引构建（双路同版本）

| 版本 | 状态 | chunk_count | checksum（前缀） | 目录 |
| --- | --- | --- | --- | --- |
| 1 | retired | 15 | `ec3ddce5ba5b…` | public/1/{faiss.index,bm25.index,id_map.json,manifest.json} |
| 2 | active | 30 | `b63ed3161b30…` | public/2/{…} |

v1 构建：`embedSeconds 0.853 / bm25Seconds 0.023 / buildSeconds 1.044 / totalSeconds 1.764`，
`indexBytes 30,930 / bm25Bytes 8,617`；v2 构建：`embed 0.271 / bm25 0.015 / total 0.391`，
`indexBytes 61,770 / bm25Bytes 13,991`。索引目录体积：public/1 4 文件 43,829B、public/2 4 文件 83,061B。

### 10.3 成功路径

「高血压患者日常运动需要注意什么」（topK=5，v1 15 切片）：

```
code=0 mode=rerank degraded=false indexVersionId=1 candidateCount=15 returned=5
hybridMs=54.6 rerankMs=922.4 totalMs=978.6
首位 chunkId=12 documentId=4 rerankRank=1 rerankScore=7.235431（faissRank=2, bm25Rank=1, rrfScore=0.0328）
```

v2（30 切片）复核「血脂检查前要空腹多久」：`mode=rerank indexVersion=2 candidateCount=30 returned=5
hybridMs=45.0 rerankMs=1923.7 totalMs=1970.4`，首位 `chunkId=14/documentId=5 rerankScore=7.66`。
该语料混入了 5 篇主题相近的 distractor，重排序把 1 篇干扰文档排到第 2（score -4.70），
正例仍在第 1 —— 说明打分有序但非"完美判别"。

### 10.4 参数与鉴权

| 请求 | HTTP | 响应 |
| --- | --- | --- |
| 无令牌 / 错令牌 | 401 | `{"code":20001,"message":"内部接口认证失败"}` |
| query 全空白 | 400 | `{"code":10001,"message":"参数错误"}` |
| topK=11（超过 MaxTopK=10） | 400 | 参数错误 |
| 非法 JSON | 400 | 参数错误 |
| topK=0 | 200 | 按默认 5 处理 |

### 10.5 降级实测（4 种真实故障注入）

| 注入方式 | 实际响应 | 结果 |
| --- | --- | --- |
| Sidecar `RAG_RERANK_ENABLED=false` 重启 | `mode=rrf degraded=true reason=rerank_unavailable returned=5 rerankMs=4.5 totalMs=1456.7` | 顺序回到 RRF（12,4,2,1,3）✔ |
| Sidecar `RAG_RERANK_TIMEOUT_SECONDS=0.005` 重启 | `mode=rrf degraded=true reason=rerank_timeout rerankMs=2265.1 totalMs=3699.1` | 超时被捕获并降级，未返回 5xx ✔ |
| Go `AIH_RAG_RERANK_ENABLED=false` | `mode=rrf degraded=false candidateCount=5 rerankMs=0` | 关闭等价于"不启用"，不算降级 ✔ |
| 停掉整个 Sidecar | HTTP 503 `{"code":70008,"message":"RAG 检索服务不可用"}` | 无候选可降级，如实报错 ✔ |
| 正常冷启动（首请求） | `mode=rerank rerankMs=3204.6 totalMs=4634.7` | 含模型加载 ✔ |
| 正常热请求 | `mode=rerank rerankMs=933.6 totalMs=985.7` | 稳态 ✔ |

说明：「模型输出数量不一致 / 未知 chunkId / 重复 chunkId / 失效 chunk」四类归为
`rerank_invalid`，已由 Go 单测覆盖（无法在不改 Sidecar 代码的前提下从外部注入），
未在真实 HTTP 层伪造。

### 10.6 数据库与索引终态

`ai_health_rag_step3c_test`：`schema_migrations version=5 dirty=0`；`knowledge_document 10 行`、
`knowledge_chunk 30 行`、`knowledge_index_version 2 行`（1 retired / 1 active，见 §10.2）。

---

## 11. 四种检索方案对比（22 条固定评测集）

评测集：`rag/eval/retrieval_eval_set.json`（22 条，q01–q12 为 Step 3B 原始 12 条，q13–q22 为 3B 新增的
关键词型/语义型/否定型/医学术语型；**本步骤未增删、未改标注**）。
知识库：与 Step 3B 相同的 5 篇文档 / 15 条切片；active 索引 v1；topK=5；rerank 候选 20。
脚本：`python eval/run_retrieval_eval.py --modes vector,bm25,hybrid,rerank --candidate-top-k 20`，
原始结果 `.tmp/step3c_eval_results.json`。

| 指标 | A 向量(FAISS) | B 关键词(BM25) | C 混合(RRF) | D 混合+Rerank |
| --- | --- | --- | --- | --- |
| Top-1 命中率 | 0.9091 | 0.9091 | 0.9545 | **1.0** |
| Top-3 命中率 | 1.0 | 0.9545 | 1.0 | 1.0 |
| Top-5 命中率 | 1.0 | 0.9545 | 1.0 | 1.0 |
| MRR | 0.9545 | 0.9242 | 0.9773 | **1.0** |
| Recall@5 | 1.0 | 0.9545 | 1.0 | 1.0 |
| nDCG@5 | 0.9664 | 0.9318 | 0.9832 | **1.0** |

### 11.1 指标口径（重要）

- **Candidate Recall@20 = 1.0**（D 方案）：RRF 的 20 条候选已经把全部相关文档召回。
  ⇒ 本评测集上 Rerank **不可能提升召回**，它唯一的收益是"把已召回的相关项排到更前"。
- **Final Recall@5 = 1.0**：重排序后前 5 条覆盖全部标注相关文档。
- **nDCG@5 使用二元相关性**（相关=1、不相关=0，无人工分级），同一文档的多个切片
  在前 K 内只计一次增益；理想 DCG 按同一文档数计算，因此 nDCG ≤ 1。
  该口径在 Step 3B 未计算 nDCG，本步骤为新增指标，**没有 3B 基线可对比**（§14 会说明）。
- **RRF 候选召回率与最终 Recall 不能混用**：D 方案 Recall@5=1.0 并不代表 Rerank 扩大了召回，
  候选池本来就是 20 条且已含全部相关项。

### 11.2 逐题差异（只列方案间不一致的题）

| 查询 | A 向量 | B BM25 | C RRF | D Rerank | 说明 |
| --- | --- | --- | --- | --- | --- |
| q02 每天吃盐多少合适？ | 1 | **未命中前 5** | 1 | 1 | BM25 词面不匹配（正文用「食盐摄入量」），向量与 RRF 正常 |
| q03 运动对血压管理有什么帮助？ | 1 | 3 | 2 | **1** | Rerank 把已被 RRF 排到第 2 的相关项提回第 1 |
| q11 高血压患者日常生活需要注意什么？ | 2 | 1 | 1 | **1** | 向量 Top-1 偏移（期望文档 2，命中排在 2） |
| q12 高血压与饮食有什么关系？ | 2 | 1 | 1 | **1** | 同上 |
| 其余 18 题 | 1 | 1 | 1 | 1 | 四方案一致 |

结论：D 方案在 22 条上把 3 个"非第 1"cases 全部修正为第 1，没有引入新的错位；
但样本量小、且 C 方案本身已达 0.9545/0.9773，**提升幅度（+4.55pp Top-1、+0.0227 MRR）不应外推**。

---

## 12. 性能：冷启动、Warm-up、P50/P95

### 12.1 冷启动与首次推理（真实冷启动，来自 bench）

| 阶段 | 耗时 |
| --- | --- |
| 模型加载 + 首次推理（5 候选，进程刚启动） | **2,768.5 ms** |
| 单独模型加载（Python 探针，无推理） | 3,752 ms |
| 首次推理 3 候选（模型已加载） | 72 ms |
| Go 端到端冷请求（含 hybrid） | rerankMs 3,204.6 / totalMs 4,634.7 |

⚠️ 评测脚本里的 `coldStartMs=106.35` **不是冷启动**：22 条评测开始前 Sidecar 已经被预热过。
真实冷启动以本表 bench 值为准，报告中不使用 106.35 作为冷启动结论。

### 12.2 Warm-up 后单次推理（bench_rerank.py，3 条固定 query）

| 候选数 | 均值 ms | 中位 ms | P95 ms | 说明 |
| --- | --- | --- | --- | --- |
| 5 | 314.37 | 299.41 | 436.65 | 含固定开销，单候选边际成本偏高 |
| 10 | 604.39 | 596.07 | 703.84 | ≈ 60ms/候选 |
| 20 | 1,213.14 | 1,224.21 | 1,329.16 | 本步骤线上默认候选数 |
| 30 | 1,773.19 | 1,784.26 | 1,911.96 | MaxCandidates 上限 |

每档 warm-up 1 次 + 采样 15 次（3 query × 5），均值/中位/P95 由同一批样本计算。

### 12.3 端到端耗时拆分（22 条评测，稳态）

| 方案 | 均值 ms | 中位 ms | P95 ms | 首次 ms |
| --- | --- | --- | --- | --- |
| A 向量 | 41.77 | 38.81 | 76.32 | 72.62 |
| B BM25 | 31.66 | 35.36 | 50.82 | 18.85 |
| C RRF | 32.00 | 26.45 | 58.80 | 63.51 |
| D RRF+Rerank | 1,091.69 | 1,077.94 | 1,249.82 | 1,046.36 |

D 方案拆分：hybrid 段均值 **112.59 ms**，rerank 段均值 **976.91 ms**（rerank 段 P95 1,123.96 ms），
其余为 Go 回表校验与序列化。**慢请求没有被平均值掩盖**：P95 1,249.82 ms，最高单条 1,275.70 ms（q18「隐形盐藏在哪些食物里」，20 候选），
其中 rerank 段 1,116.79 ms、hybrid 段 151.63 ms。

---

## 13. CPU、内存与候选数量的影响

测量方式：固定 query，hybrid 取 20 候选，连续 10 次 `/retrieval/rerank`；
采样 Sidecar 进程 CPU 时间与内存（`.tmp/cpu_probe.ps1` / `.tmp/mem_sampler.ps1`，132 个样本 / 2s）。

| 指标 | 实测值 |
| --- | --- |
| 客户端单次墙钟（20 候选，10 次均值） | 1,247.3 ms |
| 服务端自报 rerankMs（同批） | 1,194.8 ms |
| 进程 CPU 占用 | **633%**（约 6.3 / 12 逻辑核，≈ 52.7% 整机） |
| Working Set 峰值 | **1,663.9 MB** |
| Private Bytes 峰值 | **3,409.4 MB** |
| 线程数 | 59 |

解读与风险：
- onnxruntime 默认按物理核开线程，CPU 会被单请求吃满约 6 核；**并发两个 rerank 请求会互相排队**
  （Python 侧 ThreadPoolExecutor(max_workers=1) 串行化推理，Go 侧也没有并发限流）。
- Private Bytes 3.4GB 明显高于 Working Set，主要是 onnxruntime 的预分配/内存池口径；
  在 16GB 机器上同时跑 MySQL + Go + Sidecar 时内存余量偏紧。
- 候选数与耗时近似线性：5→30 候选，均值 314 → 1,773 ms（约 60ms/候选）。
  生产上若要控时延，首选把 `MaxCandidates` 降到 10–15，或换量化模型。

---

## 14. 与 Step 3B 的结果对比

| 指标 | Step 3B（基线，报告 phase6-step3b-report.md） | Step 3C 复跑（A/B/C） | Step 3C 新增（D） |
| --- | --- | --- | --- |
| 向量 Top-1 / MRR | 0.9091 / 0.9545 | 0.9091 / 0.9545 | — |
| BM25 Top-1 / MRR | 0.9091 / 0.9242 | 0.9091 / 0.9242 | — |
| RRF Top-1 / MRR | **0.9545 / 0.9773** | **0.9545 / 0.9773** | — |
| 混合+重排序 Top-1 / MRR | 未实现 | — | **1.0 / 1.0** |
| RRF nDCG@5 | 未计算 | 0.9832 | **1.0** |
| 耗时（RRF / +Rerank） | 29.92 ms（均值，Step 3B 报告口径） | 32.00 ms | 1,091.69 ms |

结论：
1. A/B/C 三条基线**完全复现** Step 3B 的数值（Top-1、MRR 与 3B 报告逐项一致），
   证明评测集、语料与索引版本没有被改动，对比是同一把尺子。
2. D 方案相对 C 提升 Top-1 +4.55pp、MRR +0.0227、nDCG@5 +0.0168，代价是**时延 ×34**。
3. Step 3B 未计算 nDCG，因此 nDCG 无法与 3B 直接对比，只能作为本步骤新增指标记录。
4. 22 条样本、5 篇文档、二元标注，**不足以支撑"Rerank 普遍提升健康问答准确率"的结论**；
   本报告只主张"在这 22 条上没有变差且修正了 3 个错位"。

---

## 15. 已知问题与未完成事项

### 15.1 已知问题

1. **时延**：20 候选约 1.2s，30 候选约 1.8s；对交互式问答偏慢。未做量化/蒸馏，
   未做跨请求 batch，未做结果缓存（同一 query 重复请求仍会重新推理）。
2. **CPU 抢占**：单请求 633% CPU；并发场景需要限流或降线程（`RAG_RERANK_THREADS`），本次未压测并发。
3. **内存**：Private Bytes 峰值 3.4GB；16GB 机器上与 MySQL/Go 共存时需要预留。
4. **评测规模**：22 条查询、5 篇文档、二元相关性；Candidate Recall@20 已达 1.0，
   没有"深召回 → 重排收益"的空间，因此无法证明 Rerank 的召回价值。
5. **分数解释**：`rerankScore` 是原始 logit，不可当概率；不同模型间不可比。文档与接口注释已写明，
   但下游若误用仍需在 Step 4 编排时约束。
6. **失效切片与 rerank_invalid 的真实注入**：仅单测覆盖，未在真实 HTTP 层伪造（需改 Sidecar 代码）。
7. **评测脚本 coldStartMs 字段**：语义不严谨（进程已预热时无意义），已在报告注明；
   脚本本身未改字段名，避免破坏 3B 的对比脚本。
8. **模型下载依赖镜像 + curl**：Python 直连 HF 在本机 TLS 失败；换机器需重复该步骤。
9. **首查体验**：未开 `RAG_RERANK_PRELOAD` 时，首个请求会额外等待 2.7–4.6s。
10. **无公开业务 API**：本步骤只加内部接口 `/internal/v1/knowledge/retrieval/search`，
    未接入 AI 聊天编排（按任务书要求不做）。

### 15.2 未完成 / 明确未做

- 未做 LLM 调用、Prompt、AI 对话生成接口、Agent、HealthContextBuilder、前端 AI 页面。
- 未做私有知识库/权限体系扩展。
- 未新增或修改 Migration（000001–000005 保持原样），未 Seed，未触碰 `ai_health_dev` 与既有测试库。
- 未做 Rerank 结果的缓存与限流（属 Step 4 编排范畴）。
- 未执行任何 Git 写操作。

---

## 16. Git 状态与数据库操作记录

### 16.1 Git

| 项目 | 值 |
| --- | --- |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（与任务书基线一致，本阶段未 commit） |
| 分支 | main |
| 工作区 | 94 项（37 项修改 + 57 项新增/未跟踪），均为 Step 2–3C 累计未提交变更 |
| `git diff --check` | exit 0（无空白错误） |
| 历史改写 | 无（未 reset / rebase / checkout / clean / stash） |

### 16.2 数据库操作记录（全部在一次性库内）

| 操作 | 对象 | 说明 |
| --- | --- | --- |
| CREATE DATABASE | `ai_health_rag_step3c_test` | utf8mb4_0900_ai_ci，全新空库 |
| migrate | 同上 | `go run ./cmd/migrate` → version=5 dirty=false，19 表 |
| INSERT（seed） | 同上 | 5 篇 public+approved+active 文档 × 3 切片 = 15 条 |
| INSERT（bench seed） | 同上 | 追加 5 篇 distractor × 3 切片 → 10 文档 / 30 切片 |
| INSERT（索引版本） | 同上 | 通过 `POST /internal/v1/index/build` 建 v1（15 切片）、v2（30 切片），v1 自动 retired |
| CREATE DATABASE | `ai_health_rag_step3c_go_test` | Go 测试专用，migrate 到 v5 |
| CREATE DATABASE | `ai_health_rag_step3c_entity_test` | entity 包专用（AutoMigrate 结构，18 表） |
| 未执行 | `ai_health_dev`、`ai_health_test`、Step 1/2/3A/3B 测试库 | 未 DROP、未 migrate、未写入 |

DSN（脱敏）：

```
root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step3c_test?charset=utf8mb4&parseTime=True&loc=UTC
root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step3c_go_test?charset=utf8mb4&parseTime=True&loc=UTC
```

说明：本机 MySQL 为本地开发实例，口令未写入仓库任何受版本控制的文件；报告与文档统一用
`<password>` 占位。`backend/.tmp/it-go-config.yaml` 为本机临时配置（`.tmp/` 已被 gitignore）。

### 16.3 索引产物

`rag/data/indexes-step3c/public/1/`（4 文件 43,829B）、`public/2/`（4 文件 83,061B）；
模型目录 `rag/data/models/bge-reranker-base/`。以上均被 `rag/.gitignore` 覆盖，不进 Git。

---

## 附录 A：复现步骤

```powershell
# 1) 模型（一次性，约 1GB）
cd rag
curl.exe -L -o data/models/bge-reranker-base/onnx/model.onnx https://hf-mirror.com/BAAI/bge-reranker-base/resolve/main/onnx/model.onnx
# tokenizer.json / tokenizer_config.json / special_tokens_map.json / config.json 同样方式下载

# 2) Sidecar
$env:RAG_INTERNAL_TOKEN='<internal-token>'
$env:RAG_GO_BASE_URL='http://127.0.0.1:18081'
$env:RAG_GO_INTERNAL_TOKEN='<internal-token>'
$env:RAG_INDEX_ROOT='data/indexes-step3c'
$env:RAG_RERANK_ENABLED='true'
..venvScriptspython.exe -m uvicorn app.main:app --host 127.0.0.1 --port 18082

# 3) 测试
..venvScriptspython.exe -m pytest tests -q
..venvScriptspython.exe -m ruff check app tests eval

# 4) 四方案评测 + 重排序基准
..venvScriptspython.exe eval/run_retrieval_eval.py --base-url http://127.0.0.1:18082 --token <internal-token> --modes vector,bm25,hybrid,rerank --out result.json
..venvScriptspython.exe eval/bench_rerank.py --base-url http://127.0.0.1:18082 --token <internal-token> --out bench.json
```
