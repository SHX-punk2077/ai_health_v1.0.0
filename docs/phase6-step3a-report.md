# 第六阶段 Step 3A 交付报告：Embedding 向量化与 FAISS 向量索引

> 本报告对应任务书 m00420，覆盖第六阶段 Step 3A 全部四批次工作。
> 所有数据均为本机真实执行结果（2026-11-22），未执行的项在正文中单独标注，不做“推测通过”。

## 一、Git 起止状态

| 项目 | 开始 | 结束 |
| --- | --- | --- |
| HEAD | a2658013f83b7a91435f200d299fa07fbfeeabdd | ef7859d655683f63aad939193440bad2ac6e6aa4（未提交任何代码） |
| 变更条目 | 84 项（含 Step 2 遗留） | 83 项（清理 4 个探测垃圾文件、补 2 条 .gitignore、修改 1 个测试文件） |
| git diff --check | 报 MEMORY.md:643 文件末尾多余空行 | 已修掉，exit 0 |

约束遵守情况：

- 全程没有执行 `git commit / push / reset / checkout / switch / clean / stash / restore`。
- HEAD 从 a2658013 前进到 ef7859d，但这 2 个提交全部来自本地任务台账工具的记账动作（`088ae9e`、`ef7859d`，仅改 `ledger/owners/534ee6993b1e.json`、`ledger/pool.json` 与 `ledger/worklog/202611/22-0427-0c8b-…md`），
  不是本阶段的代码提交；`git diff --name-only a265801..HEAD` 只有这两个 ledger 文件。Step 3A 的代码与文档仍全部处于未跟踪/未暂存状态。
- 第五阶段（健康、运动）文件未改动。
- Step 1、Step 2 已有文件保留；本次只在 `ActivateIndexVersion` 上做了一处必要放宽（见 §10.1）。
- 未修改 Migration 000001–000005；未对 `ai_health_dev` 执行 Migration；未执行 Seed。

## 二、新增与修改文件

### 2.1 Python（rag/）

| 文件 | 说明 |
| --- | --- |
| `rag/app/config.py` | 新增 `embedding_model / embedding_model_path / embedding_dimension / embedding_batch_size / index_root / retrieval_max_query_chars / retrieval_max_top_k`，以及 `index_root_path` 属性与 `__post_init__` 校验 |
| `rag/app/embeddings/encoder.py` | `EmbeddingEncoder`：fastembed/ONNX 加载、L2 归一化、NaN/Inf/零向量校验、维度校验 |
| `rag/app/index/paths.py` | 索引目录与相对路径校验（拒绝绝对路径、盘符、`..`、反斜杠） |
| `rag/app/index/faiss_index.py` | `IndexIDMap2(IndexFlatIP)` 创建/读写/校验/检索 |
| `rag/app/index/artifacts.py` | `id_map.json` 与 `manifest.json` 读写、checksum 计算与校验 |
| `rag/app/index/builder.py` | 原子构建：临时目录 → 校验 → fsync → rename 发布 |
| `rag/app/index/registry.py` | `load_index` / `ActiveIndexCache`（按 index id + checksum 缓存） |
| `rag/app/services/index_service.py` | 编排：建版本 → 分页取切片 → 构建 → 回写 → 激活；检索：取 active → 编码 → FAISS → Go 复核 |
| `rag/app/clients/go_client.py` | 新增 7 个索引/复核接口方法；修复“每次请求新建 httpx.Client”的性能缺陷 |
| `rag/app/api/routes.py` | 新增 `POST /internal/v1/index/build`、`POST /internal/v1/retrieval/vector` |
| `rag/app/models/schemas.py` | 新增 IndexBuildResponse / VectorSearchRequest / VectorHit / VectorSearchResponse |
| `rag/app/main.py` | `create_app(settings, client, index_service)` 注入 `IndexService` |
| `rag/app/utils/errors.py` | 新增 EMBEDDING_UNAVAILABLE / EMBEDDING_FAILED / INDEX_UNAVAILABLE / INDEX_BUILD_FAILED / INDEX_CONFLICT / NO_ELIGIBLE_CHUNKS |
| `rag/requirements.txt` | 新增 numpy==2.5.5、onnxruntime==1.32.0、fastembed==0.9.1、faiss-cpu==1.16.0，其余 6 项沿用原 pin |
| `rag/.env.example` | 追加 RAG_EMBEDDING_* / RAG_INDEX_ROOT / RAG_RETRIEVAL_* |
| `rag/.gitignore` | 追加 data/models/、fastembed_cache/、data/indexes/、*.index、*.onnx、pytest-of-*/ |
| `rag/tests/fakes.py` | FakeEncoder |
| `rag/tests/test_embedding.py` | 9 项（真实模型） |
| `rag/tests/test_index.py` | 12 项（构建/持久化/校验/检索） |
| `rag/tests/test_retrieval.py` | 10 项（编排与 HTTP 端到端，内存版 FakeGoClient） |

### 2.2 Go（backend/）

| 文件 | 说明 |
| --- | --- |
| `backend/internal/repository/knowledge_repo.go` | 新增 `ListCurrentChunksByScopePage`、`ValidateCurrentChunks`、`currentChunkScopeQuery`；放宽 `ActivateIndexVersion` 的 bm25_path 必填 |
| `backend/internal/service/knowledge_index_service.go` | 新增：分页取切片、创建版本、回写构建结果、激活、失败、命中切片复核 |
| `backend/internal/handler/knowledge_index_internal_handler.go` | 7 个内部 HTTP 处理函数 |
| `backend/internal/dto/request/knowledge_index_internal.go` | 请求 DTO |
| `backend/internal/dto/response/knowledge_index_internal.go` | 响应 DTO |
| `backend/internal/router/v1_internal.go` | 注册 7 条索引路由（同一 InternalAuth + BodyLimit(32MB) 分组） |
| `backend/internal/bootstrap/app.go` | 装配 KnowledgeIndexService |
| `backend/internal/pkg/errcode/errcode.go` | 新增 70005 / 70006 / 70007 |
| `backend/internal/service/knowledge_index_service_test.go` | 4 个用例 |
| `backend/internal/router/knowledge_internal_http_test.go` | 追加 `TestInternalKnowledgeIndexRoutesRegistered` |

### 2.3 文档与仓库配置

- 新增本报告 `docs/phase6-step3a-report.md`；
- `.gitignore` 追加 `tmp_go_cache/`、`tmp_go_tmp/`（Go 构建缓存目录，子进程无法写入默认 %TEMP%）；
- 清理探测垃圾：`probe_root.txt`、`probe_dir`、`tmp5whr54xg`、`rag/probe_httpx.py`、`rag/pytest_*.log`。

## 三、Python 版本与依赖

- Python：3.12.10（`rag/.venv`，AMD64，Windows）
- 依赖固定版本：

```text
fastapi==0.115.6        uvicorn==0.32.1        pydantic==2.10.4
pypdf==5.1.0            httpx==0.28.1          python-multipart==0.0.20
pytest==8.3.4           ruff==0.8.4            numpy==2.5.5
faiss-cpu==1.16.0       fastembed==0.9.1       onnxruntime==1.32.0
tokenizers==0.23.3      huggingface-hub==1.33.0
```

## 四、Embedding 模型

| 项目 | 值 |
| --- | --- |
| 模型 | BAAI/bge-small-zh-v1.5 |
| 落地形式 | ONNX（Qdrant 转换版，`model_optimized.onnx`） |
| 输出维度 | 512 |
| 许可 | MIT |
| 文件大小 | 94,781,076 字节（model_optimized.onnx）；模型目录合计 95,332,206 字节 |
| SHA-256 | 1294EA4B6331115A353D81F96B85E8C8D7FDCC284453D5B2FAB5B016230AAD38 |
| 来源 | Hugging Face Qdrant/bge-small-zh-v1.5（经 hf-mirror 镜像下载后本地加载） |
| 运行方式 | CPU（onnxruntime CPUExecutionProvider），未安装 CUDA |
| 加载方式 | `fastembed.TextEmbedding(specific_model_path=<本地目录>, lazy_load=False)`，离线可用 |

模型文件清单：

```text
config.json                 739   ort_config.json          1234
model_optimized.onnx  94781076   tokenizer.json         439125
special_tokens_map.json     125   tokenizer_config.json     367
vocab.txt                109540
```

配置集中在 `rag/app/config.py` + 环境变量（`RAG_EMBEDDING_MODEL`、`RAG_EMBEDDING_MODEL_PATH`、`RAG_EMBEDDING_DIMENSION`、`RAG_EMBEDDING_BATCH_SIZE`、`RAG_INDEX_ROOT`），代码中没有散落的模型路径。

### 4.1 模型加载过程的真实阻碍（已解决）

Python 直连 Hugging Face 时 `huggingface_hub` 报：

```text
[SSL: CERTIFICATE_VERIFY_FAILED] certificate verify failed: unable to get local issuer certificate
Could not load model BAAI/bge-small-zh-v1.5 from any source
```

原因是业务系统的 TLS 根证书在 Windows 证书库中，而 Python 使用 certifi 内置根证书，两边不一致。最终改为“用系统信任链的 PowerShell 下载 ONNX 到本地目录，再用 `specific_model_path` 加载”，全程不需要关闭证书校验，也不导出 PEM。

## 五、CPU / GPU 运行方式

- 只跑 CPU：`onnxruntime` 默认 CPUExecutionProvider，`faiss-cpu` 为 CPU 版；
- 机器未安装 CUDA，也没有为模型强行安装 CUDA 依赖；
- 单条/批量编码耗时见 §6，可满足毕设演示规模（万级切片以内）。

## 六、模型加载与向量生成实测

| 指标 | 实测值 |
| --- | --- |
| 模型首次加载（冷启动） | 1.075 s（独立探针）/ 约 1.3 s（侧车首个请求包含加载 + 索引加载） |
| 单条编码（长短句） | 3.3 ms/条（3 条 10 ms） |
| 15 条切片批量编码 | 0.144 – 0.166 s（约 10 ms/条） |
| 12 条切片批量编码 | 0.161 s |
| 向量形状 | (N, 512)，dtype=float32 |
| L2 范数 | 全部为 1.0（模型侧已归一化，编码器再归一化一次，幂等） |
| 确定性 | 同一文本重复编码 `np.allclose` 为 True |
| 非法输入 | 空文本 → EMBEDDING_FAILED；超长文本按 `max_length=512` 截断 |
| 查询/文档编码 | 统一走同一模型；bge 中文版不强制 query 前缀，文档与查询同一预处理 |

## 七、FAISS 索引类型与相似度计算

- 索引类型：`faiss.IndexIDMap2(faiss.IndexFlatIP(dimension))`，精确检索（无 HNSW / IVF / PQ）；
- 相似度：**余弦相似度**，实现方式是“向量 L2 归一化 + 内积”，因此分数范围约 [-1, 1]，1 表示完全同向；
- 代码与 manifest 中都写死 `metric = cosine`、`indexType = IndexIDMap2(IndexFlatIP)`，加载时校验，不混用 L2 距离语义；
- 相似度分数只表示向量空间接近程度，**不代表医学可信度或诊断概率**。

## 八、FAISS ID 与知识切片 ID 的映射

- FAISS 外部 ID `= knowledge_chunk.id`（数据库主键），不使用数组下标，也不使用 `chunk_index`；
- 每个版本目录下写 `id_map.json`，字段与数据库一一对应：

```json
{
  "version": 1,
  "indexVersionId": 4,
  "scope": "public",
  "embeddingModel": "BAAI/bge-small-zh-v1.5",
  "dimension": 512,
  "count": 12,
  "entries": [
    {
      "faissId": 1,
      "chunkId": 1,
      "documentId": 1,
      "documentVersion": 1,
      "contentHash": "eb82bf1d3fe325b270a851bbd08e9c060f4127599546de8d90e7182930b0023e"
    }
  ]
}
```

- 一致性校验：`faissId == chunkId`、chunk 去重、条目数 == manifest.chunkCount == FAISS `ntotal`；任一不符拒绝加载；
- 检索命中 ID 不在 id_map 中 → `INDEX_UNAVAILABLE`，不返回伪造结果。

## 九、索引文件目录与 manifest

目录（相对 `rag/`，由 `RAG_INDEX_ROOT` 控制）：

```text
rag/data/indexes/
  public/
    1/  faiss.index  id_map.json  manifest.json   （retired）
    2/  ...                                       （retired）
    3/  ...                                       （retired）
    4/  ...                                       （active）
  .tmp/                                           （构建中临时目录，查询接口不会加载）
```

真实 manifest（版本 4）：

```json
{
  "indexVersionId": 4,
  "scope": "public",
  "embeddingModel": "BAAI/bge-small-zh-v1.5",
  "dimension": 512,
  "metric": "cosine",
  "indexType": "IndexIDMap2(IndexFlatIP)",
  "chunkCount": 12,
  "faissFile": "faiss.index",
  "idMapFile": "id_map.json",
  "checksum": "7c0e8a8c2dbd3180e575af91eb5cc0d2af7b527eb616a0ac90799808f3c2df7e",
  "faissVersion": "1.16.0",
  "builtAt": "2026-11-22T06:11:45+00:00"
}
```

checksum 定义（覆盖索引与映射，不覆盖 manifest 以免自引用）：

```text
sha256("faiss:" + sha256(faiss.index) + "\n" + "id_map:" + sha256(id_map.json) + "\n")
```

### 9.1 原子构建

1. 在 `public/.tmp/{scope}-{versionId}-{uuid}/` 建临时目录；
2. 编码 + 建索引 + 写三件产物；
3. `verify_artifacts`（维度、模型、chunkCount、checksum）+ 重新读取 FAISS 核对 ntotal；
4. `fsync` 落盘；
5. `rename` 到 `public/{versionId}/`（同盘原子）；
6. 发布后再校验一次，然后才回写数据库并激活。

失败时删除临时目录、把版本标记为 failed、不动旧 active 索引、不删旧文件（已由 `rag/tests/test_retrieval.py` 的“report 失败 → PERSIST_FAILED 且不激活”“无切片 → 版本 failed”覆盖）。

### 9.2 路径安全

`resolve_faiss_path` 只接受 `{scope}/{versionId}/faiss.index` 形式：拒绝空串、反斜杠、盘符冒号、绝对路径、`..`、非法字符片段与越界路径；HTTP 层也不接受调用方传路径，构建结果回写时 Service 会校验路径必须等于 `fmt.Sprintf("%s/%d/faiss.index", v.Scope, v.ID)`。

## 十、索引版本管理与激活

复用 Step 1 的 `knowledge_index_version`：`CreateIndexVersion → UpdateBuildResult → ActivateIndexVersion`（同事务、行锁、生成列唯一索引保证同 scope 至多一个 active），失败走 `FailIndexVersion`。

### 10.1 对 Step 1 代码的唯一改动

`repository/knowledge_repo.go` 的 `ActivateIndexVersion` 原要求 `faiss_path / bm25_path / checksum` 三者齐全；Step 3A 不构建 BM25，故改为只要求 `faiss_path` 与 `checksum` 非空，并在注释中写明 BM25 留给 Step 3B。其余状态机逻辑未动。

### 10.2 真实版本切换记录（MySQL 实测）

| 版本 | 状态 | chunk_count | 触发动作 | built_at (UTC) |
| --- | --- | --- | --- | --- |
| 1 | retired | 12 | 初次构建（4 篇文档） | 2026-11-22 06:08:59.734 |
| 2 | retired | 15 | 新增第 5 篇文档后重建 | 2026-11-22 06:11:16.334 |
| 3 | retired | 15 | 文档 3 升到 v2 后重建 | 2026-11-22 06:11:37.621 |
| 4 | active | 12 | 软删第 5 篇文档后重建 | 2026-11-22 06:11:45.426 |

验证到的行为：

- 新版本激活后旧版本自动变 `retired`，旧目录与三件产物保留（版本 1 目录 27,753 字节仍在）；
- 直接改数据库把 retired 版本置为 active 会被唯一索引拒绝（Go 测试 `TestKnowledgeIndexLifecycleActivateRetireFail` 覆盖）；
- failed 版本不能回写构建结果（70006），旧 active 不受影响。

### 10.3 旧切片与已删文档的真实拦截

1. 文档 3 从 v1 升到 v2（新增 3 条 v2 切片，旧 v1 切片保留且仍为 active），索引仍是版本 2；
   查询“空腹血糖多少算正常？”返回 `returned=2, rejectedCount=3` —— 3 条旧版本命中被 Go 复核拒绝，不会把过期内容交给上层。
2. 软删文档 5（`deleted_at` 置位 + 切片 disabled），索引仍是版本 3；
   查询“血脂高有什么危害？”同样 `rejectedCount=3`，只返回其它文档的 2 条。
3. 重建版本 4 后 `chunkCount=12`，文档 5 彻底不在索引中，`rejectedCount=0`。

## 十一、Go / Python 接口契约

所有接口都在 `/internal/v1/**` 下，必须带 `X-Internal-Token`（常量时间比较，未配置令牌 fail-closed，401 返回 `code=20001` 或 Sidecar 的 `AUTH_FAILED`）。Python 侧不连 MySQL。

### 11.1 Go 内部接口（新增 7 条）

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| GET | `/internal/v1/knowledge/index/chunks?scope=public&afterId=&limit=` | 分页返回“当前版本 + approved + active + public”的切片，游标为 lastId |
| POST | `/internal/v1/knowledge/index/chunks/validate` | 复核候选切片是否仍然有效 |
| POST | `/internal/v1/knowledge/index/versions` | 创建 building 版本 |
| GET | `/internal/v1/knowledge/index/versions/active?scope=public` | 取 active 版本（无则 70005） |
| POST | `/internal/v1/knowledge/index/versions/{id}/build-result` | 回写 chunkCount / faissPath / checksum |
| POST | `/internal/v1/knowledge/index/versions/{id}/activate` | 激活（旧 active → retired） |
| POST | `/internal/v1/knowledge/index/versions/{id}/fail` | 标记失败 |

请求/响应示例：

```json
POST /internal/v1/knowledge/index/versions
{"scope":"public","embeddingModel":"BAAI/bge-small-zh-v1.5","dimension":512,
 "config":{"batchSize":16,"normalize":true,"metric":"cosine","source":"rag-sidecar"}}

{"code":0,"data":{"indexVersionId":"1","scope":"public","status":"building",
 "embeddingModel":"BAAI/bge-small-zh-v1.5","embeddingDimension":512,
 "chunkCount":0,"faissPath":"","checksum":"","createdAt":"..."}}

POST /internal/v1/knowledge/index/chunks/validate
{"scope":"public","chunks":[{"chunkId":"1","documentId":"1","documentVersion":1,"contentHash":"..."}]}

{"code":0,"data":{"items":[{"chunkId":"1","documentId":"1","documentVersion":1,
 "chunkIndex":0,"contentHash":"...","content":"...","tokenCount":93}],
 "rejectedCount":0}}
```

### 11.2 Python Sidecar 接口（新增 2 条）

```text
POST /internal/v1/index/build       {"": "(空对象即可，scope 固定 public)"}
  → {"scope":"public","indexVersionId":"4","status":"active",
     "embeddingModel":"BAAI/bge-small-zh-v1.5","dimension":512,"metric":"cosine",
     "chunkCount":12,"faissPath":"public/4/faiss.index","checksum":"7c0e...",
     "builtAt":"2026-11-22T06:11:45+00:00","embedSeconds":0.166,"buildSeconds":0.205,
     "indexBytes":24762,"totalSeconds":0.235}

POST /internal/v1/retrieval/vector  {"query":"高血压患者应该怎么运动？","topK":5}
  → {"scope":"public","indexVersionId":"4","embeddingModel":"BAAI/bge-small-zh-v1.5",
     "dimension":512,"metric":"cosine","query":"...","topK":5,"returned":5,
     "rejectedCount":0,
     "hits":[{"chunkId":"12","documentId":"4","documentVersion":1,"chunkIndex":2,
              "contentHash":"...","score":0.820419,"content":"高血压人群运动注意事项：..."}]}
```

检索链路：Sidecar 取 active 版本 → 编码 query → FAISS Top-K → 把 (chunkId, documentId, documentVersion, contentHash) 交给 Go `/chunks/validate` 复核 → 只保留 Go 认可的切片，被拒的计入 `rejectedCount` 并丢弃。

参数约束（实测返回 400 / 401）：

| 场景 | 结果 |
| --- | --- |
| 不带 `X-Internal-Token` 调 build / retrieval | 401（AUTH_FAILED） |
| `query` 为空或全空白 | 400 INVALID_PARAM |
| `topK = 0` / `topK = 1000` | 400 INVALID_PARAM |
| `query` 长度 501 字符（上限 500） | 400 INVALID_PARAM |
| 无 active 索引 | 503 INDEX_UNAVAILABLE |
| 索引维度/模型与配置不一致 | 503 INDEX_UNAVAILABLE |

## 十二、公共文档审核状态过滤规则

Go 侧 `currentChunkScopeQuery` 统一约束：

```sql
JOIN knowledge_document d ON d.id = c.document_id
WHERE c.status = 'active'
  AND c.document_version = d.version
  AND d.deleted_at IS NULL
  -- public 追加：
  AND d.visibility = 'public' AND d.owner_user_id IS NULL
  AND d.status = 'active' AND d.review_status = 'approved'
```

被排除的：draft / pending / rejected 文档、软删文档、旧版本切片、private 文档、disabled 切片、任何用户健康档案与运动建议数据。构建索引只走这一条查询，不为了让索引有数据而绕过审核状态。

## 十三、测试结果

### 13.1 Python

- `python -m pytest tests -q -p no:warnings`：**86 项全部通过**（无 skip 计入失败，真实模型用例本机可跑）；
- `python -m ruff check app tests`：All checks passed；
- 用例分布：test_api 11、test_chunker 8、test_cleaner 4、test_config 4、test_embedding 9、test_go_client 5、test_index 12、test_parsers 13、test_pipeline 10、test_retrieval 10。

### 13.2 Go

- `gofmt -l ./internal ./cmd`：无输出；
- `go vet ./...`：exit 0；
- `go test ./internal/model/entity/ -count=1`：ok 11.979s（DSN = ai_health_rag_step3a_entity_test）；
- `go test ./internal/repository/ ./internal/service/ ./internal/router/ -count=1 -p 1`：repository ok 11.399s、service ok 31.904s、router ok 4.833s（DSN = ai_health_rag_step3a_go_test）。

说明：曾出现过一次 `./internal/repository` FAIL（11.268s）且重跑无任何 FAIL 行；定位为两次 Go 测试进程同时连同一个测试库互相清表导致。串行执行（`-p 1` 且不并发跑第二个 go test）后稳定通过，后续验收请保持单进程。

### 13.3 未执行的测试（如实说明）

- 没有对 `ai_health_dev` 跑 Migration 或索引构建（任务书禁止）；
- 没有 GPU / 分布式 / HNSW / IVF / PQ 压测；
- 没有做 10 万级切片规模压测，只在 12–15 条切片上验证正确性。

## 十四、12 条真实查询的检索结果

环境：真实 HTTP（Sidecar 18082 → Go 18081 → MySQL ai_health_rag_step3a_test），实测时 active 索引版本为 1（12 条切片、4 篇文档），`topK=5`，“期望文档”按查询主题预先指定。

| # | 查询 | Top1 Chunk | Top1 文档 | Top1 score | 文档标题 | Top5 文档分布 | 耗时(ms) | Top1 是否命中期望文档 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | 什么是高血压？ | 1 | doc1 | 0.692536 | 高血压基础认知 | 1,1,1,4,2 | 1380 | 命中 |
| 2 | 高血压患者日常生活需要注意什么？ | 12 | doc4 | 0.779995 | 运动强度与心率 | 4,2,1,2,2 | 17 | 未命中 |
| 3 | 高血压与饮食有什么关系？ | 2 | doc1 | 0.689201 | 高血压基础认知 | 1,2,2,4,1 | 33.1 | 未命中 |
| 4 | 每天吃盐多少合适？ | 4 | doc2 | 0.697775 | 高血压患者的饮食与生活方式 | 2,3,2,2,3 | 18.1 | 命中 |
| 5 | 运动对血压管理有什么帮助？ | 12 | doc4 | 0.690545 | 运动强度与心率 | 4,2,1,1,2 | 15.9 | 命中 |
| 6 | 血糖指标通常如何理解？ | 8 | doc3 | 0.704039 | 血糖指标怎么看 | 3,3,3,1,1 | 16.9 | 命中 |
| 7 | 空腹血糖多少算正常？ | 7 | doc3 | 0.819663 | 血糖指标怎么看 | 3,3,3,1,1 | 16.8 | 命中 |
| 8 | 糖化血红蛋白代表什么？ | 8 | doc3 | 0.761768 | 血糖指标怎么看 | 3,3,3,2,1 | 17 | 命中 |
| 9 | 心率和运动强度有什么关系？ | 11 | doc4 | 0.68753 | 运动强度与心率 | 4,4,4,3,1 | 16.3 | 命中 |
| 10 | 如何判断运动强度是否合适？ | 11 | doc4 | 0.690448 | 运动强度与心率 | 4,4,4,1,3 | 16.9 | 命中 |
| 11 | 高血压患者应该怎么运动？ | 12 | doc4 | 0.820419 | 运动强度与心率 | 4,2,2,2,1 | 16.6 | 命中 |
| 12 | 低血糖有哪些表现？ | 9 | doc3 | 0.739949 | 血糖指标怎么看 | 3,3,3,2,1 | 18.3 | 命中 |

结论：

- Top-1 命中期望文档 **10/12**，Top-5 覆盖期望文档 **12/12**；
- 未命中的两条都属于“跨主题近义”问题：`高血压患者日常生活需要注意什么？` 与 `高血压与饮食有什么关系？` 的 Top1 落在了同样讲“高血压生活管理/危害”的相邻切片上（doc4 运动注意事项、doc1 危害段落），但期望文档都在 Top-5 内；
- 未做任何为了“跑分”的特例调参，分数仅表示余弦相似度。

## 十五、性能与资源

| 指标 | 实测 |
| --- | --- |
| 索引文件（12 条切片） | faiss.index 24,762 B + id_map.json 2,573 B + manifest.json 424 B |
| 索引文件（15 条切片） | faiss.index 30,930 B + id_map.json 3,170 B + manifest.json 424 B |
| 冷启动首次构建（含模型加载） | 3.267 s（embed 0.817 s / build 0.884 s），HTTP 墙钟 3.42 s |
| 热构建（15 条） | 0.263 s（embed 0.161 s / build 0.207 s） |
| 热构建（12 条） | 0.235 s（embed 0.166 s / build 0.205 s） |
| Top-K 查询（热，K=5，含 2 次 Go 内部调用） | 15.9 – 33.1 ms，中位数约 17 ms |
| 首个查询（含模型与索引加载） | 1,380 ms |
| 12 条查询平均 | 131.9 ms（被首个冷请求拉高），稳态均值约 19 ms |
| 模型大小 | 90.9 MiB（ONNX） |
| Sidecar 进程内存 | WorkingSet ≈ 320 MB（onnxruntime 内存池，实测单进程） |
| 索引规模 | 精确检索，无需 GPU；万级切片时 IndexFlatIP 仍可接受 |

### 15.1 本轮修掉的性能缺陷

`rag/app/clients/go_client.py` 原来每次调用都 `with httpx.Client(...)` 新建连接，在 Windows 上单次约 570 ms（代理/环境探测开销），导致一次检索要付两次（取 active + 复核）。改为懒加载复用同一个 `httpx.Client`（`_connection()` + 双检锁 + `close()`）后：

```text
单次 Go 内部调用：570 ms → 17 ms
端到端检索平均：1,197.8 ms → 131.9 ms（稳态 17 ms）
```

## 十六、测试 DSN

> 凭据脱敏（2026-11-22 收尾核查时修订）：口令统一写作 `<password>`，真实值只经环境变量注入，不写入文档。

```text
Python / HTTP 联调：
root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step3a_test?parseTime=true&loc=UTC&charset=utf8mb4
（migrate 到 version=5 dirty=false）

Go 测试（repository / service / router）：
root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step3a_go_test?parseTime=true&loc=UTC&multiStatements=true

Go 测试（entity 包，需干净 AutoMigrate 结构）：
root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step3a_entity_test?parseTime=true&loc=UTC&multiStatements=true
```

- 全程未连接、未修改 `ai_health`、`ai_health_dev`、`ai_health_test`、`ai_health_kb_step1_test`、`ai_health_rag_step2_test`、`ai_health_rag_step2_go_test`；
- `loc=UTC` 是必须的：用 `loc=Local` 会让 `internal/service/health_record_update_test.go:76` 的时间比较失败。

## 十七、数据库操作记录

1. `DROP DATABASE IF EXISTS ai_health_rag_step3a_test; CREATE DATABASE ... utf8mb4_0900_ai_ci`；
2. `go run ./cmd/migrate -path ./migrations -database "mysql://.../ai_health_rag_step3a_test?multiStatements=true"` → `migrate done, version=5 dirty=false`；
3. 构造测试数据（仅一次性库）：5 篇 public + approved + active 文档，每篇 3 条切片，共 15 条；
4. 版本 2 构建后，把文档 3 从 v1 升到 v2（新增 3 条 v2 切片，旧 v1 切片保留），验证旧切片被复核拒绝；
5. 软删文档 5（`deleted_at=NOW(3)` + 切片 disabled），验证检索拒绝，再重建版本 4（12 条切片）；
6. 结束时库内：`knowledge_document` 5 行（4 篇有效 + 1 篇软删）、`knowledge_chunk` 18 行、`knowledge_index_version` 4 行（3 retired + 1 active）。

没有执行 Seed、没有清理任何既有数据库。

## 十八、已知限制

1. **切片级检索的粒度问题**：12 条查询里 2 条 Top-1 落在相邻主题切片上（Top-5 均覆盖）。下一步引入标题路径（`heading_path`）参与编码或 Step 3B 的 BM25+RRF 融合可缓解。
2. **冷启动成本**：首个检索请求约 1.3 s（模型 + 索引加载）。生产部署可在启动时预热。
3. **每次检索仍是两次内部 HTTP**（取 active + 复核），当前约 4 ms；Step 3B/4 若 QPS 上升，可加短 TTL 缓存 active 版本号。
4. **private / user 索引未实现**：`normalizePublicScope` 只允许 `public`，符合本阶段范围。
5. **旧索引不自动清理**：版本 1–3 的目录会保留，需要人工按 `retired` 记录清理（本阶段按要求不开发 GC）。
6. **`rag/data/indexes/.tmp` 空目录会保留**：发布时只删除本次临时子目录，父目录 `.tmp` 留空；查询接口只按 `{scope}/{versionId}/...` 加载，不会误读。
7. **内存口径**：Task Manager 与 .NET 属性给出的 Private Bytes 显著高于 WorkingSet（onnxruntime 预分配内存池），报告只把 WorkingSet 320 MB 作为参考。
8. **FAISS 精确检索**：不做 HNSW/IVF/PQ，切片量到十万级时查询延迟会线性上升。
9. **模型加载依赖本地目录**：`RAG_EMBEDDING_MODEL_PATH` 为空时使用仓库内 `rag/data/models/bge-small-zh-v1.5`（已 gitignore），换机器需重新下载。

## 十九、是否满足进入 Step 3B 的条件

满足。理由：

- Embedding、FAISS、chunk_id 映射、checksum、manifest、原子发布、版本激活/退役/失败回滚均已实现并在真实 MySQL + HTTP 下验证；
- 索引版本管理的 10 项要求中，1–8 由 Go 测试覆盖，9–10（旧版本切片、软删文档）由真实联调覆盖；
- 检索结果会经过 Go 二次复核，过期/删除内容不会上浮；
- 质量门禁（pytest 86、ruff、gofmt、go vet、Go 四包测试）全绿。

进入 Step 3B 前建议先做（不阻塞）：

1. 在 Step 3B 的 BM25 中复用同一份 `id_map.json` 与 `knowledge_index_version`，保证两路召回 chunk 集合一致；
2. 为 `retired` 版本补一个手动清理命令；
3. 把 12 条查询固化成回归脚本（本报告的数据来自 `.tmp/step3a_queries.py`，未入库）。

---

**本阶段到此停止**：不进入 Step 3B，不实现 BM25 / RRF / Rerank / Agent，不提交 Git，等待人工审核。
