# RAG Sidecar（Python / FastAPI）

> **历史运行/测试快照（PHASE 28，2026-11-28）**：当时记录的运行镜像为 `ai-health-rag:p16final-20261128`、active 索引 version 9（5 篇公共文档 / 18 切片），pytest 187 项通过。该数据不是本次最终交付的当前运行或测试证据；当前 Python/RAG 运行状态见 `../docs/final-delivery-final-2026-11-30.md`（本阶段未验证）。RAG 只负责本地检索与索引，不调用外部生成模型。下方 Step 2/3A/3B/3C/4 说明保留为历史实现细节。

独立 Python 服务，负责公共医学科普文档的 **解析 → 清洗 → 规则分块 → Hash → 调用 Go 内部接口持久化**（Step 2），
**Embedding 向量化 → FAISS 索引构建 / 版本管理 → 向量检索**（Step 3A），
**BM25 关键词检索 + RRF 混合检索**（Step 3B），以及 **Cross-Encoder 重排序**（Step 3C）。
Step 4 由 Go 侧 `AIService` 调用本服务的 `/retrieval/hybrid`（默认，Rerank 关闭）或
`/retrieval/hybrid`+`/retrieval/rerank`（开启时）完成 RAG 问答编排，见
[phase6-step4-report.md](../docs/phase6-step4-report.md)。
本服务仍不做 LLM 生成、Agent 工具调用与前端 AI 对话，也不做爬虫与批量下载。

## 边界

- Sidecar **不直连 MySQL**、不持有数据库账号；所有写库动作由 Go 在事务内完成。
- 只接受 `.txt` / `.md` / `.pdf` 上传；不按路径读取服务器文件，不执行文档脚本/宏。
- 不返回服务器绝对路径；日志与响应不输出令牌。
- 除 `GET /health` 外，所有接口都必须带 `X-Internal-Token`（常量时间比较；未配置令牌时 fail-closed）。
- 公共知识库只接收公开医学资料；`visibility` / `owner_user_id` / 审核字段由 Go 控制，Sidecar 无法传入。

## 环境与启动

要求 Python 3.11/3.12（本项目在 3.12.10 上验证）。

```powershell
cd rag
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r requirements-dev.txt
Copy-Item .env.example .env   # 修改令牌后再启动
$env:RAG_INTERNAL_TOKEN = "与 Go 的 AIH_INTERNAL_TOKEN 相同的值"
.\.venv\Scripts\python.exe -m uvicorn app.main:app --host 127.0.0.1 --port 18082
```

Go 侧需要设置同样的内部令牌并启动 API；Sidecar 通过
`RAG_GO_BASE_URL` 调用 `POST /internal/v1/knowledge/documents/import`。

生产/Compose 推荐使用只读文件注入：`RAG_INTERNAL_TOKEN_FILE`、
`RAG_GO_INTERNAL_TOKEN_FILE`，不要使用命令行明文令牌。当前 Compose 为
`ai-health-rag:p16final-20261128`，索引/模型只读挂载，`RAG_RERANK_ENABLED=false`。

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 服务状态、版本、Python 版本（无鉴权） |
| POST | `/internal/v1/documents/parse` | 只解析+清洗，返回预览与原始文本 Hash |
| POST | `/internal/v1/documents/chunk` | 解析+清洗+分块，返回前 10 片预览 |
| POST | `/internal/v1/documents/process` | 完整流水线并调用 Go 持久化 |
| POST | `/internal/v1/index/build` | 构建 public 混合索引（FAISS + BM25）并激活新版本 |
| POST | `/internal/v1/retrieval/vector` | 向量相似度检索，命中结果经 Go 复核后返回（Step 3A） |
| POST | `/internal/v1/retrieval/bm25` | BM25 关键词检索（评测/调试通道，Step 3B） |
| POST | `/internal/v1/retrieval/hybrid` | RRF 融合向量与 BM25 的混合检索（Step 3B） |
| POST | `/internal/v1/retrieval/rerank` | 对传入候选做 Cross-Encoder 重排序，不扩大召回（Step 3C） |
| GET | `/internal/v1/rerank/status` | 重排序模型状态（enabled/state/ready/加载耗时/上限，Step 3C） |

`/process` 的 multipart 表单字段：`file`、`doc_key`、`title`、`category`、`source_name`、
`source_url`、`publisher`、`license`、`language`（默认 `zh-CN`）、`published_at`（可选，YYYY-MM-DD）。

## 解析与清洗

- TXT：UTF-8 / UTF-8 BOM；按空行切段；拒绝 NUL 与非法编码。
- Markdown：识别 ATX 标题（`#`~`######`），保留标题层级到 `heading_path`；标题行并入该节首段。
- PDF：`pypdf` 逐页提取，保留 1 起始页码；加密且无空密码、扫描件无文本都明确报错，不伪造成功。
- 清洗：NFC、删除零宽字符、NBSP/全角空格归一、行尾与连续空白压缩、空块丢弃；
  仅删除 PDF 分页边界上跨页重复的短页眉/页脚和页码行。**不删除标点、数值、单位、否定词与警示语**。
- 未做 OCR；本阶段不支持 Word/Excel/爬虫。

稳定错误码：`AUTH_FAILED`(401)、`INVALID_PARAM`(400)、`FILE_TOO_LARGE`(413)、
`UNSUPPORTED_FORMAT`(415)、`EMPTY_FILE`/`INVALID_TEXT_ENCODING`/`PDF_PARSE_FAILED`/
`PDF_NO_TEXT`/`NO_CONTENT`(422)、`PERSIST_FAILED`(502)、`INTERNAL_ERROR`(500)。

## 分块

- 规则分块，不依赖 Embedding；按 `(heading_path, page_no)` 分组，优先句末标点，其次次级标点，最后硬切。
- 长度单位是 **Unicode 字符数**，默认最大 700、重叠 80（可配置）；`token_count` 是字符数估算，
  响应中标记 `tokenCountMethod=chars-estimate`，**不是**准确 tokenizer 计数。
- 每个切片保留 `chunk_index`、`heading_path`、PDF `page_no`、内容 SHA-256 与来源解析元数据；
  空切片不入库，重复段落不会被错误去重。

## 版本与持久化

Go 负责：按 `doc_key` 定位公共文档、首版 version=1、内容 Hash 不变则不建新版本、
内容变化则 version+1 并写入新版本切片（旧切片保留）、审核状态重置为 `pending`、
失败整体回滚。Python 只提交「文档元数据 + 当前内容切片 + 清洗后 Hash」。

## 测试

```powershell
cd rag
.\.venv\Scripts\python.exe -m pytest tests -q
.\.venv\Scripts\python.exe -m ruff check app tests
```

- 187 个 pytest 用例（解析/清洗/分块/流水线/HTTP/Go 客户端/Embedding/FAISS 索引/BM25/RRF/检索编排/重排序/评测工具），全部使用真实代码路径；
- 真实模型用例（`tests/test_embedding.py`）在模型文件缺失时自动 skip，其余用例用 FakeEncoder / FakeGoClient；
- Go 客户端测试用 `httpx.MockTransport`，不连接真实后端；
- 真实 HTTP + MySQL 联调见 `docs/phase6-step2-report.md`、`docs/phase6-step3a-report.md`、`docs/phase6-step3b-report.md` 与 `docs/phase6-step3c-report.md`。
- 检索评测：`python eval/run_retrieval_eval.py --base-url http://127.0.0.1:18082 --token-file /run/secrets/rag_internal_token --modes vector,bm25,hybrid --out result.json`，评测集固定在 `eval/retrieval_eval_set.json`（22 条，docKey 身份；rerank 默认关闭）。Go 生产路径评测用 `eval/run_go_retrieval_eval.py`。
- 重排序基准：`python eval/bench_rerank.py --base-url http://127.0.0.1:18082 --token <token> --out bench.json`（候选 5/10/20/30 各档的 warm-up、P50、P95 与冷启动）。

## Embedding 与向量索引（Step 3A）

- 模型：BAAI/bge-small-zh-v1.5（ONNX，512 维，MIT，CPU / onnxruntime），本地目录 `data/models/bge-small-zh-v1.5`，不进 Git；
- 相似度：**余弦**，实现为 L2 归一化 + `faiss.IndexIDMap2(faiss.IndexFlatIP)` 内积；
- FAISS 外部 ID **等于 `knowledge_chunk.id`**，同目录写 `id_map.json`（chunk/document/version/contentHash）与 `manifest.json`（模型、维度、metric、checksum）；
- 索引版本目录：`data/indexes/public/<indexVersionId>/`，构建先写 `.tmp` 再原子 rename；checksum 覆盖 faiss.index、id_map.json 与 bm25.index（Step 3B 起）；
- 版本状态（building / active / retired / failed）与“同 scope 至多一个 active”由 Go 的 `knowledge_index_version` 保证，Sidecar 只通过内部接口驱动；
- 检索结果只保留 Go 复核通过的切片，过期版本或已软删文档的命中会被丢弃并计入 `rejectedCount`。

相关环境变量：`RAG_EMBEDDING_MODEL`、`RAG_EMBEDDING_MODEL_PATH`、`RAG_EMBEDDING_DIMENSION`、
`RAG_EMBEDDING_BATCH_SIZE`、`RAG_INDEX_ROOT`、`RAG_RETRIEVAL_MAX_QUERY_CHARS`、`RAG_RETRIEVAL_MAX_TOP_K`。

新增错误码：`EMBEDDING_UNAVAILABLE`(503)、`EMBEDDING_FAILED`(500)、`INDEX_UNAVAILABLE`(503)、
`INDEX_BUILD_FAILED`(500)、`INDEX_CONFLICT`(409)、`NO_ELIGIBLE_CHUNKS`(422)。

## BM25 与混合检索（Step 3B）

- 分词：**jieba 0.42.1** 固定版本；NFKC + 小写 + 去纯标点；保留否定词（不/不能/不建议/避免…共 20 个），停用词只删 25 个高频虚词；约 55 个医学术语用 `jieba.add_word` 长词优先注册；查询与文档同一套 `tokenize()`。
- 打分：标准 Okapi BM25，`k1=1.5`、`b=0.75`（集中配置，加载时与文件头做 1e-9 容差比对）。BM25 分数只是相对排序，**不是医学可信度**。
- 持久化：`bm25.index` 为纯 JSON（禁用 pickle），含 format/formatVersion/indexVersionId/scope/k1/b/tokenizer 指纹/count/documents/terms；加载时校验格式、版本、参数、分词器三级指纹、count、chunkId 唯一性、tf 合法性与 chunk 集合一致性，任何不一致 → `INDEX_UNAVAILABLE`。
- 同版本一致性：一个索引版本目录同时包含 `faiss.index` / `bm25.index` / `id_map.json` / `manifest.json`，两路使用完全相同的 chunk 集合与 `knowledge_chunk.id`；checksum 覆盖三件产物；发布前后各校验一次；Go 侧要求回写 `faissPath`+`bm25Path`+`checksum` 齐全才允许激活。
- 融合：`RRF(d)=Σ 1/(k+rank_i(d))`，`k=60`、rank 从 1；按 chunk_id 去重；未命中通道不参与计分（返回 null，不伪造）；同分按 chunk_id 升序。RRF 分数不代表诊断概率。
- 检索仍是「Python 召回 + 融合 → Go 二次校验」：过期版本切片、软删文档、未审核文档的命中会被丢弃并计入 `rejectedCount`；Python 不连 MySQL。
- 新增环境变量：`RAG_HYBRID_FAISS_TOP_N`(40)、`RAG_HYBRID_BM25_TOP_N`(40)、`RAG_RRF_K`(60)、`RAG_HYBRID_MAX_CANDIDATES`(100)。

## Cross-Encoder 重排序（Step 3C）

- 模型：**BAAI/bge-reranker-base**（ONNX，MIT，CPU / onnxruntime），本地目录 `data/models/bge-reranker-base`（`onnx/model.onnx` 约 1.04GB），不进 Git；`RAG_RERANK_MODEL_PATH` 可指向其他兼容目录。
- 加载：进程级单例 + 懒加载（`RAG_RERANK_PRELOAD=true` 可后台预加载），加载失败只把状态置为 `failed`，不影响 Sidecar 启动；状态见 `GET /internal/v1/rerank/status` 与 `GET /health` 的 `rerank` 字段。
- 打分：只用 Cross-Encoder 原始 logit 排序，**不做 sigmoid、不解释为概率或医学可信度**；同分时保持原始 RRF 顺序（稳定排序）；正文按 `RAG_RERANK_MAX_DOCUMENT_CHARS` 截断（默认 1024 字符），另由 tokenizer 的 `max_length` 兜底。
- 候选与超时：`RAG_RERANK_MAX_CANDIDATES`(30)、`RAG_RERANK_MAX_TOP_K`(10)、`RAG_RERANK_TIMEOUT_SECONDS`(10s)；超时返回 `RERANK_TIMEOUT`，模型不可用返回 `RERANK_UNAVAILABLE`，其余失败 `RERANK_FAILED`。
- 降级：**由 Go 层统一负责**——重排序任何失败都退回 RRF 顺序并在响应里标 `mode=rrf`、`degraded=true`、`degradedReason`；Python 只如实报错，不伪造排序成功。
- 接口 `POST /internal/v1/retrieval/rerank` 只对传入候选打分，不查库、不扩大召回、不切索引版本；响应保留 `faissRank/bm25Rank/rrfRank` 等原始信息用于对比与引用。
