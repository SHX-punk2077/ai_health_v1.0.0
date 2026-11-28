# PHASE29 — RAG 独立运行时验收报告

| 项目 | 内容 |
|---|---|
| 阶段 | PHASE29（RAG 独立运行时验收） |
| 日期 | 2026-11-27 |
| 执行者 | DSH（唯一执行通道；未使用 Codex/Codex CLI/子代理） |
| 被验收镜像 | aihealth-rag:p26（ID sha256:b5dc39361e1465764d3780fc50ab6a0375dee7986b38204371ef99f66baea5f6） |
| 平台 | linux/amd64（Docker Desktop 4.67.0，Engine 29.3.1，overlayfs） |
| 阶段结论 | **CONDITIONAL PASS**（核心运行时与检索已验证；三项关键限制见 §1，均未伪造通过） |
| 阶段性质 | 仅验证 RAG 独立运行时能力；未做 Docker 全栈部署；未重建/修改正式索引、模型或生产代码 |

> 任务依据：用户在 2026-11-27 会话中提供的 PHASE29 Prompt（本仓库未保存该 Prompt 的独立文件；本报告引用会话任务书，不复制原文）。执行范围严格限制在该 Prompt 授权内。

## §1 阶段结论

### 1.1 结论

PHASE29 判定 **CONDITIONAL PASS**。RAG 独立容器在 aihealth-rag:p26 镜像上真实启动、健康检查通过、只读挂载有效、12 个索引版本全部在真实 RAG 进程中被实际加载过，Hybrid 检索（FAISS + BM25 + RRF）与纯向量检索均通过真实 HTTP 请求验证，鉴权与错误处理符合实现，正式索引与模型在阶段前后哈希完全一致。

但以下三项不满足 PASS 的字面要求，且不能通过伪造绕过，因此不判 PASS：

1. **Legacy 降级行为无法在 p26 上验证**：p26 镜像早于 PHASE28 修复，镜像内 rag/app/index/registry.py 与当前工作树不一致；镜像版 search_hybrid 在 BM25 缺失时直接抛 index_unavailable，所以 4 个 legacy 纯向量索引的 hybrid 端点实测返回 503（PHASE28 之前的旧行为）。PHASE28 的向量单路 RRF 降级只存在于工作树源码，未进入 p26 镜像，本阶段未获授权重建镜像，故 G5-Legacy NOT VERIFIED。
2. **生产内部 Token 无法读取**：deploy/.env 被 CC Safety Net 安全策略阻断（Rule=secret.basename.env），遵守策略未重试、未换路径绕过；本阶段改用运行时随机生成的 64 字符 hex Token，仅存放于仓库外临时 env 文件且从未输出。G4 验证的是鉴权逻辑本身（无/错 Token 401、正确 Token 通过），**生产 Token 配置未验证**。
3. **G6 真实 Go API 联调未执行**：backend/cmd/api/main.go:62-65 在 MySQL 连接失败时 lg.Fatal，本阶段禁止连接业务 MySQL，因此 Go API 无法安全启动；改用容器网络内的 Go 兼容桩驱动 RAG 真实的 Go 客户端，验证了 RAG 侧接口契约与错误处理，但不能替代真实 Go 端到端集成。

### 1.2 已验证 / 未验证清单

| 验收项 | 状态 | 核心证据 |
|---|---|---|
| G1 容器启动与健康 | PASS | 容器 running/healthy，RestartCount=0，UID 10001，端口 18082，健康检查 ExitCode=0 |
| G2 只读挂载与文件完整性 | PASS | bind mount RW=false/ro；容器内 touch 返回 Read-only file system；12 索引文件与 12 模型文件哈希前后一致 |
| G3 索引加载 | PASS（附 legacy 说明） | 12/12 版本在真实 RAG 进程加载：4 legacy 向量路径 200；8 hybrid 加载并 hybrid 200、fingerprint verified |
| G4 内部 Token 鉴权 | PARTIAL | 鉴权逻辑通过（401/401/200，/health 200）；生产 Token 因安全策略未读取，未验证 |
| G5 RAG 检索端点 Hybrid | PASS | 真实 HTTP 200：indexKind=hybrid、fingerprintStatus=verified、rrfK=60、双通道命中、元数据与 id_map 一致 |
| G5 RAG 检索端点 Legacy 降级 | NOT VERIFIED | p26 镜像含 PHASE28 前代码，legacy hybrid 实测 503；降级逻辑仅存在于工作树源码 |
| G6 Go API-RAG 集成 | NOT VERIFIED | Go API 强依赖 MySQL（main.go:62-65）；用 Go 兼容桩替代并记录；真实集成留 PHASE30 |
| G7 稳定性与数据保护 | PASS | RestartCount=0、无 ERROR/Traceback、CPU 0.15%、内存 250.5MiB、索引/模型哈希不变 |
| PHASE16 relevance gate | 独立 BLOCKED（未触碰） | 本阶段不设计阈值、不修改 Prompt、不改变 PHASE16 冻结状态 |

### 1.3 与历史阶段的边界

- 本阶段复用 PHASE26-R1 已验收镜像 aihealth-rag:p26（报告 SHA-256 33803A14E2945EA0E4B0ED2D607D0E6914B6A50F0AEAB2D0A0E2DF9A9516E8CB），未重新构建任何镜像。
- 本阶段复用 PHASE28 对 legacy 兼容性的修复结论（报告 SHA-256 8136E3C1EBCB68217D78FC2305FFEA695E21AD365C7740D75023A71F8B8EC6FE），但发现该修复未进入 p26 镜像，因此只做静态引用和运行时差异记录，不声称已完成运行时验证。
- PHASE16 relevance gate 与本次 BM25/Legacy 问题相互独立；本阶段未改变 PHASE16 状态。

## §2 p26 镜像身份与镜像信息

### 2.1 镜像身份核验

| 项 | 值 |
|---|---|
| 镜像标签 | aihealth-rag:p26 |
| Image ID | sha256:b5dc39361e1465764d3780fc50ab6a0375dee7986b38204371ef99f66baea5f6 |
| 大小 | 163,684,933 B（docker images 显示 657MB） |
| Created | 2026-11-27T15:14:37.390861009Z（本地 23:14:37 +08:00） |
| 平台 | linux/amd64 |
| 与 PHASE26-R1 报告一致性 | 一致；未重新构建、未使用其他标签冒充 |
| p25 保留 | aihealth-rag:p25，ID sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3，163,789,249 B，未被覆盖 |

### 2.2 镜像内容与当前工作树的差异（关键发现）

对镜像 /app/app 下 40 个 .py 文件逐一计算 SHA-256，与工作树 rag/app 对比：

| 结果 | 数量 | 说明 |
|---|---|---|
| 文件数 | 40（镜像） vs 40（工作树） | 文件名集合一致 |
| 哈希一致 | 39 | 其余模块与工作树一致 |
| 哈希不一致 | 1 | rag/app/index/registry.py |

| 文件 | 镜像内 SHA-256 | 工作树 SHA-256 | 含义 |
|---|---|---|---|
| rag/app/index/registry.py | 6BBB797C8DF58A85700476F2060133E0727BD0A2D090B861134FF4FE7FE47490（9890 B） | 105745F5D59D0A5AB8BCE7AE45F6774D42273E11E13E72149F230135F63C3B42（10788 B） | 镜像为 PHASE28 修复前版本；PHASE28 修复仅在工作树 |

证据：对镜像内 LoadedIndex.search_hybrid 做 inspect.getsource，得到的是 PHASE28 前实现（_bm25 is None 时 raise index_unavailable）；工作树 rag/app/index/registry.py:88-114 已改为 legacy 单路向量 RRF 降级。因此本阶段所有关于 legacy 降级的运行时结论只能针对 p26 旧行为，不能把 p26 实测结果写成 PHASE28 行为已验证。

### 2.3 未重建镜像的合规说明

PHASE29 Prompt §5 固定镜像为 aihealth-rag:p26；§3 规定镜像缺失或 ID 不匹配即停止。本阶段未执行任何 docker build、未产生新镜像标签，镜像列表在阶段结束时与阶段开始时一致（仅既有 aihealth-rag:p26、p25、web/api 镜像）。

## §3 Docker 启动参数与挂载关系（不含 Token）

### 3.1 运行形态

- 未使用 docker compose（避免全量拉起 MySQL/Redis/Go API/Web）；未修改任何 Compose 或项目配置。
- 创建一个仅本阶段使用的 bridge 网络 p29net（网络 ID abf5102ad85ca4c1543026091c9cbc7cb2e056cb3483e4e63b11dc281c2cb917，2 个容器），阶段结束后已删除。
- 启动一个仅本阶段使用的 Go 兼容桩容器 p29stub（python:3.12-slim，仓库外脚本 p29_stub.py），用于在禁止连接真实 Go API 的前提下驱动 RAG 的 Go 客户端接口；桩容器不属于项目交付物，阶段结束后已删除。
- RAG 容器统一命名为 p29rag-a，按索引家族滚动重建（容器内不写正式数据）；宿主机发布端口 127.0.0.1:18082，与项目默认 RAG 端口一致。

### 3.2 启动参数（Token 以占位符表示，实际值从未写入本报告）

~~~
docker run -d --name p29rag-a --network p29net \
  -p 127.0.0.1:18082:18082 \
  --env-file <仓库外临时目录>/p29_rag_env \
  -v D:\GoLand_workspace\Projects\ai_health\rag\data\models:/app/data/models:ro \
  -v D:\GoLand_workspace\Projects\ai_health\rag\data\<索引家族目录>:/app/data/indexes:ro \
  aihealth-rag:p26
~~~

环境变量（值不记录）：RAG_INTERNAL_TOKEN、RAG_GO_INTERNAL_TOKEN、RAG_GO_BASE_URL、RAG_INDEX_ROOT、RAG_EMBEDDING_MODEL_PATH、RAG_RERANK_MODEL_PATH、RAG_RERANK_ENABLED、RAG_RERANK_PRELOAD。其中 RAG_INTERNAL_TOKEN/RAG_GO_INTERNAL_TOKEN 为本阶段随机生成值；RAG_GO_BASE_URL 指向桩容器；RAG_INDEX_ROOT=/app/data/indexes；RAG_EMBEDDING_MODEL_PATH=/app/data/models/bge-small-zh-v1.5；RAG_RERANK_ENABLED=false（与 deploy/docker-compose.yml:113 一致）；RAG_RERANK_PRELOAD=false。

### 3.3 挂载关系

| 宿主机源（绝对路径） | 容器目标 | 模式 | 用途 |
|---|---|---|---|
| D:\GoLand_workspace\Projects\ai_health\rag\data\models | /app/data/models | ro（RW=false） | Embedding 与 Reranker 模型只读挂载 |
| D:\GoLand_workspace\Projects\ai_health\rag\data\indexes | /app/data/indexes | ro（RW=false） | legacy 纯向量家族（第一轮与末轮） |
| D:\GoLand_workspace\Projects\ai_health\rag\data\indexes-step3b | /app/data/indexes | ro（RW=false） | hybrid 家族 B |
| D:\GoLand_workspace\Projects\ai_health\rag\data\indexes-step3c | /app/data/indexes | ro（RW=false） | hybrid 家族 C |
| D:\GoLand_workspace\Projects\ai_health\rag\data\indexes-step4 | /app/data/indexes | ro（RW=false） | hybrid 家族 D |
| D:\GoLand_workspace\Projects\ai_health\rag\data\indexes-step4fix | /app/data/indexes | ro（RW=false） | hybrid 家族 E |

说明：每个索引家族是独立目录树，均含 public/<版本>/ 结构；RAG 进程按 RAG_INDEX_ROOT=/app/data/indexes 读取当前挂载家族。切换家族通过重建容器完成，不修改仓库内索引目录，也不把不同家族混在同一根目录下。

## §4 容器、运行用户、健康检查与日志

### 4.1 容器身份与运行状态

共启动 6 次 RAG 容器（家族 A 首轮、B、C、D、E、家族 A 复核轮），全部 healthy。可完整引用的容器 ID：

| 轮次 | 容器名 | 容器 ID | 镜像 ID | 状态 |
|---|---|---|---|---|
| 家族 A 首轮 | p29rag-a | 22ea8d527afcd1f745c05ff6ed0a2e19d0a796f6963082a2515cb2a3dc2f5719 | sha256:b5dc3936...aea5f6 | running/healthy，RestartCount=0 |
| 家族 E（末轮，清理前） | p29rag-a | ad0b5bc555fdab6484a120b5546f66954a0e75b19a08ebd2163ce0daf45294e1 | sha256:b5dc3936...aea5f6 | running/healthy，RestartCount=0 |

家族 B/C/D 容器由同一容器名滚动替换，运行期间记录到状态 running|healthy 与日志；未逐一保留完整容器 ID（容器已按阶段要求删除）。该缺口不影响健康与检索结论，因为同一镜像、同一启动参数、同一健康检查逻辑在每个家族上都通过，且每个家族都有独立的检索成功证据（§6）。

### 4.2 运行用户、端口、健康检查

| 项 | 实测值 |
|---|---|
| 运行用户 | appuser（docker exec id：uid=10001(appuser) gid=10001(appuser) groups=10001(appuser)） |
| 工作目录 | /app |
| 端口映射 | 18082/tcp -> 127.0.0.1:18082（容器内 uvicorn 监听 0.0.0.0:18082） |
| Docker Healthcheck | 状态 healthy；最后一次记录 Start=2026-11-27T15:43:55.87Z，End=2026-11-27T15:43:56.12Z，ExitCode=0 |
| 宿主机健康端点 | GET http://127.0.0.1:18082/health -> HTTP 200，body：status=ok、service=ai-health-rag-sidecar、version=0.1.0、python=3.12.16、rerank.enabled=false、rerank.state=disabled |
| RestartCount | 0（所有轮次均为 0） |
| 端口占用冲突 | 启动前确认宿主机 18082 空闲；阶段结束容器删除后端口释放 |

### 4.3 日志证据（节选，Token 已过滤）

~~~
INFO:     Started server process [1]
INFO:     Waiting for application startup.
INFO:     Application startup complete.
INFO:     Uvicorn running on http://0.0.0.0:18082 (Press CTRL+C to quit)
Building prefix dict from the default dictionary ...
Loading model cost 0.601 seconds.
Prefix dict has been built successfully.
2026-11-27 15:41:20,115 INFO app.embeddings.encoder embedding model loaded name=BAAI/bge-small-zh-v1.5 dimension=512 dir=bge-small-zh-v1.5
2026-11-27 15:41:18,727 INFO httpx HTTP Request: GET http://p29stub:9000/internal/v1/knowledge/index/versions/active?scope=public "HTTP/1.1 200 OK"
~~~

对容器日志执行 ERROR/Traceback/FATAL/CRITICAL 扫描：无命中；末轮容器日志行数 19。未观察到持续崩溃、重启或致命异常。

## §5 索引版本、checksum 与实际加载结果

### 5.1 加载判定方法

RAG 进程不直接读取数据库：每次检索先通过 Go 客户端 GET /internal/v1/knowledge/index/versions/active?scope=public 获取 active 版本元数据，再按 faissPath/bm25Path 从 RAG_INDEX_ROOT 加载产物，并用 active.checksum 与实际产物复算 checksum 比对。本阶段禁止连接业务 MySQL，因此使用容器网络内 Go 兼容桩返回真实 manifest 元数据（版本号、chunkCount、checksum、faissPath、bm25Path、embeddingModel、embeddingDimension），由 RAG 真实进程完成加载、校验、编码与检索。

本报告中的加载结果来自真实 RAG 进程的真实加载与真实检索，不是静态文件存在性判断。

### 5.2 12 个索引版本的加载结果

| 家族 | 版本 | 类型 | chunkCount | manifest checksum | 实际加载路径 | indexKind / 指纹 | 结果 |
|---|---|---|---|---|---|---|---|
| indexes（legacy） | 1 | vector（无 BM25） | 12 | 59843e975e3594f1080cee915edb30717f398db5fe3363eea2f13de8b0223020 | POST /internal/v1/retrieval/vector | vector；无 fingerprint（legacy） | 向量 200，返回 5 条；hybrid 503（p26 旧代码） |
| indexes（legacy） | 2 | vector（无 BM25） | 15 | 21944a5e6fc989c8ff216ad68f5f30178241fa7e79648322bfc86cdfa6503a6f | POST /internal/v1/retrieval/vector | vector；无 fingerprint（legacy） | 向量 200，返回 5 条；hybrid 503（p26 旧代码） |
| indexes（legacy） | 3 | vector（无 BM25） | 15 | bb69ddbd9b29a3b52c9b772c29b6980e818514bedc84de12d535510e53a96610 | POST /internal/v1/retrieval/vector | vector；无 fingerprint（legacy） | 向量 200，返回 5 条；hybrid 503（p26 旧代码） |
| indexes（legacy） | 4 | vector（无 BM25） | 12 | 7c0e8a8c2dbd3180e575af91eb5cc0d2af7b527eb616a0ac90799808f3c2df7e | POST /internal/v1/retrieval/vector | vector；无 fingerprint（legacy） | 向量 200，返回 5 条；hybrid 503（p26 旧代码） |
| indexes-step3b | 3 | hybrid | 12 | 4840eff1dd1b961908193bcca1bd7e7779cfbda1392055d8ad5347001af546e4 | POST /internal/v1/retrieval/hybrid | hybrid / verified | hybrid 200，candidateCount=12，returned=5，rejectedCount=0 |
| indexes-step3b | 4 | hybrid | 15 | e150d506f24f6d021492c88c0969c2f231b7d708fc12d4c667170c0ccb7805d9 | POST /internal/v1/retrieval/hybrid | hybrid / verified | hybrid 200，candidateCount=15，returned=5，rejectedCount=0 |
| indexes-step3b | 5 | hybrid | 15 | 44fa92fe2a9f10767fc225594701cf2bbced88de6ab8a62c4abcbb6ca94d9325 | POST /internal/v1/retrieval/hybrid | hybrid / verified | hybrid 200，candidateCount=15，returned=5，rejectedCount=0 |
| indexes-step3b | 6 | hybrid | 12 | f4da1abef77e4e6201a684e9193579475676e45f730350358f7f3d7eac3abf99 | POST /internal/v1/retrieval/hybrid | hybrid / verified | hybrid 200，candidateCount=12，returned=5，rejectedCount=0 |
| indexes-step3c | 1 | hybrid | 15 | ec3ddce5ba5bd70ffe0070b877e382dfd7aaeef89575c2c7df5a85c93964b284 | POST /internal/v1/retrieval/hybrid | hybrid / verified | hybrid 200，candidateCount=15，returned=5，rejectedCount=0 |
| indexes-step3c | 2 | hybrid | 30 | b63ed3161b308df709bb2968b0249baf9eb020e2dd9270badaf2edb994bb799f | POST /internal/v1/retrieval/hybrid | hybrid / verified | hybrid 200，candidateCount=30，returned=5，rejectedCount=0 |
| indexes-step4 | 1 | hybrid | 15 | 53634b614993b4de8f051dad7f297e9d894ea495eb68306b896316505e84eedf | POST /internal/v1/retrieval/hybrid | hybrid / verified | hybrid 200，candidateCount=15，returned=5，rejectedCount=0 |
| indexes-step4fix | 1 | hybrid | 15 | 4f751774f9988ae0981f5d6432454192a5c1a5ef18eef06457ce9e1a9515ea42 | POST /internal/v1/retrieval/hybrid | hybrid / verified | hybrid 200，candidateCount=15，returned=5，rejectedCount=0 |

汇总：4 个 legacy 版本全部通过纯向量路径真实加载（FAISS 索引文件 + id_map + manifest + checksum 校验 + 模型编码 + Go 二次校验全部执行）；8 个 hybrid 版本全部完整加载（额外读取 BM25 文件并通过 fingerprint 校验、BM25 检索与 RRF 融合）。12/12 版本均在 RAG 进程中实际加载，无静默跳过、无伪造结果。

### 5.3 checksum 与 fingerprint 证据

- 正向：8 个 hybrid 的响应均返回 fingerprintStatus=verified，说明 manifest fingerprint（modelSha256/tokenizerSha256/maxLength/preprocessVersion 等）与当前挂载模型一致；所有版本加载时都复算了 checksum 并与桩提供的真实 manifest checksum 相等。
- 负向：把 family A 版本 1 的期望 checksum 改为 64 个 0 后，vector 与 hybrid 均返回 HTTP 503 INDEX_UNAVAILABLE，message=索引 checksum 与数据库记录不一致；证明 checksum 比对确实生效，而不是被忽略。
- 负向：把 active 版本的 indexVersionId 改为 99、faissPath=public/99/faiss.index 后，vector 返回 HTTP 503 INDEX_UNAVAILABLE，message=索引产物缺失，detail=file=faiss.index；证明加载不是只看数据库元数据。
- 负向：无 active 时 vector/hybrid 均 HTTP 503，message=当前没有 active 的公共索引。

### 5.4 未能核验的 DB 信息

真实 MySQL 中 knowledge_index_version 的 active 行、scope、checksum、bm25_path 未能读取（阶段禁止连接业务 MySQL）。本阶段的“active 版本”由桩按真实磁盘 manifest 生成，因此证明的是“给定 active 元数据时 RAG 能正确加载/校验/检索”，而不是“当前生产库 active 行一定指向这些目录”。后者必须在 PHASE30 或单独授权后用真实数据库读操作核验。

## §6 Hybrid 与 Legacy 两类检索结果

### 6.1 Hybrid 完整链路（真实 hybrid 索引 + 真实 RAG 进程）

以 rag/data/indexes-step4fix/public/1 为 active 版本（query=高血压 健康管理，topK=5）的真实响应：

| 字段 | 值 |
|---|---|
| HTTP | 200 |
| indexVersionId | 1 |
| indexKind | hybrid |
| fingerprintStatus | verified |
| rrfK | 60 |
| faissTopN / bm25TopN | 40 / 40 |
| candidateCount | 15（等于 chunkCount） |
| returned / rejectedCount | 5 / 0 |

5 条结果全部为双通道命中（faissRank 与 bm25Rank 均非空，bm25Score > 0，首条 bm25Score=1.537251）：

| chunkId | faissRank | bm25Rank | rrfScore | documentId(id_map) | contentHash 与 id_map 一致 |
|---|---|---|---|---|---|
| 2 | 3 | 2 | 0.03200205 | 1 | 是 |
| 3 | 2 | 3 | 0.03200205 | 1 | 是 |
| 12 | 1 | 6 | 0.03154496 | 4 | 是 |
| 1 | 4 | 4 | 0.03125 | 1 | 是 |
| 8 | 10 | 1 | 0.03067916 | 3 | 是 |

元数据比对来源：rag/data/indexes-step4fix/public/1/id_map.json（15 条）。上表 5 条命中项的 documentId、documentVersion、contentHash 与 id_map 对应条目逐字段一致（5/5）。documentVersion 均为 1；contentHash 长度 64 位 hex，例如 chunk2=16d05d340444dee37609b62dfc659ba2b129f6ba1900866e0f3f0ce70abeb8c2。

content 字段内容为桩返回的合成文本（[stub-go] synthetic chunk <id> ...），不是真实知识正文。因此本阶段证明的是 RAG 检索链路的索引加载、编码、FAISS/BM25 检索、RRF 融合、Go 二次校验与元数据回传，不覆盖真实正文质量、答案引用和 PHASE16 证据相关性。

### 6.2 8 个 hybrid 版本与单路缺失契约

对 indexes-step3b v3/v4/v5/v6、indexes-step3c v1/v2、indexes-step4 v1、indexes-step4fix v1 共 8 个版本，逐个切换只读索引家族挂载并执行 hybrid 与 bm25 请求：全部 HTTP 200；hybrid 响应均 indexKind=hybrid、fingerprintStatus=verified、rrfK=60、faissTopN=40、bm25TopN=40、rejectedCount=0、returned=5；candidateCount 分别等于对应 chunkCount（12/15/15/12/15/30/15/15）。bm25 端点均 200 且返回纯 BM25 名次（bm25Rank 从 1 开始），未伪造 faiss 字段。

单路无命中契约：对 hybrid 索引查询 qwertyuiop123456 zzz（与知识库中文内容无词元重合）仍 HTTP 200，5 条 hits 全部 faissOnly（faissRank 非空，bm25Rank=null，bm25Score=null），说明 BM25 通道无命中时返回 null 而不是伪造分数；向量通道仍按相似度返回近邻。

RRF 融合值验证：rrfScore 随名次单调递减，数值量级与 rrf_k=60 相符（例如同分 0.03200205、0.03154496、0.03125、0.03067916）。

### 6.3 Legacy 纯向量索引（p26 旧行为）

4 个 legacy 版本均无 bm25.index、manifest 未声明 indexKind=hybrid。p26 镜像中的实测行为：

| 端点 | 4 个版本的结果 |
|---|---|
| POST /internal/v1/retrieval/vector | 全部 HTTP 200；indexVersionId 正确；dimension=512；embeddingModel=BAAI/bge-small-zh-v1.5；metric=cosine；returned=5；rejectedCount=0 |
| POST /internal/v1/retrieval/hybrid | 全部 HTTP 503；code=INDEX_UNAVAILABLE；message=当前 active 索引不含 BM25 产物，请先重建为混合索引 |
| POST /internal/v1/retrieval/bm25 | 全部 HTTP 503；code=INDEX_UNAVAILABLE；message=当前 active 索引不含 BM25 产物，无法做关键词检索 |

legacy 向量检索命中示例（indexes/public/1，query=高血压 健康管理，topK=5）：

| chunkId | score | documentId(id_map) | contentHash 与 id_map 一致 |
|---|---|---|---|
| 12 | 0.64373 | 4 | 是 |
| 3 | 0.618006 | 1 | 是 |
| 2 | 0.614387 | 1 | 是 |
| 1 | 0.574001 | 1 | 是 |
| 5 | 0.55886 | 2 | 是 |

id_map 来源：rag/data/indexes/public/1/id_map.json（12 条），5/5 命中项元数据一致。4 个 legacy 版本的向量请求均返回相同结构的 5 条结果。

**结论**：p26 对 legacy active 索引不具备 BM25 关键词检索能力，hybrid 端点直接 503；不能宣称其具备混合检索能力。该 503 是 p26 镜像内 PHASE28 前代码的行为（见 §2.2），不是索引文件损坏；PHASE28 工作树中的 legacy 单路向量 RRF 降级在本阶段 NOT VERIFIED。

### 6.4 错误与边界用例

| 用例 | 端点 | 结果 |
|---|---|---|
| 无 active | vector/hybrid | 503 INDEX_UNAVAILABLE，message=当前没有 active 的公共索引 |
| checksum 不匹配（期望值改为 64 个 0） | vector/hybrid | 503 INDEX_UNAVAILABLE，message=索引 checksum 与数据库记录不一致 |
| 产物缺失（indexVersionId=99、faissPath=public/99/faiss.index） | vector | 503 INDEX_UNAVAILABLE，message=索引产物缺失，detail=file=faiss.index |
| 空 query | vector/hybrid | 400 INVALID_PARAM，message=query 不能为空 |
| topK=0 | vector/hybrid | 400 INVALID_PARAM，message=topK 必须在 1~50 之间，detail=topK=0 |
| 无词元重合 query | hybrid | 200；bm25Rank/bm25Score 为 null（单路命中） |
| 无结果（returned=0） | vector/hybrid | NOT OBSERVED：本阶段索引只有 12~30 条切片且 FAISS 总返回近邻；未构造出真实无结果用例 |

## §7 内部 Token 鉴权结果

### 7.1 鉴权行为

| 用例 | 请求 | 结果 |
|---|---|---|
| 无 Token | GET /internal/v1/rerank/status | 401；body：code=AUTH_FAILED，message=内部接口认证失败 |
| 错误 Token | GET /internal/v1/rerank/status（X-Internal-Token 为随机错误值） | 401；body 同上 |
| 有效 Token | GET /internal/v1/rerank/status | 200；返回 rerank 状态 JSON（enabled=false、model=BAAI/bge-reranker-base、state=disabled、candidateLimit=30、defaultTopK=5、maxTopK=10、maxQueryChars=500、maxDocumentChars=1024、timeoutSeconds=10） |
| 无 Token 健康检查 | GET /health | 200（设计上 /health 不需要内部 Token） |
| 失败响应敏感性 | 401 响应 | 不包含 Token 值、内部地址、模型路径或配置快照 |

### 7.2 生产 Token 未验证的说明

deploy/.env 的读取被 CC Safety Net 安全策略拒绝（Rule=secret.basename.env）；未绕过、未换路径重试、未从环境变量或容器配置反推 Token。本阶段每次容器启动前使用 Node crypto.randomBytes(32).toString(hex) 生成 64 字符 Token，仅写入仓库外临时 env 文件（权限默认），容器以 --env-file 注入；Token 从未打印到命令输出、日志、报告或 Git。

因此：G4 验证的是 RAG 内部鉴权逻辑（fail-closed、无/错 Token 401、正确 Token 通过），**生产部署使用的内部 Token 值及其与 Go API/Compose 的匹配关系未验证**。PHASE30 必须在安全注入通道（不读取仓库 .env、不输出明文、可审计）下补验。

## §8 Go API 联调结果（未执行）与替代验证

### 8.1 未执行原因

PHASE29 Prompt 允许“仅在能隔离启动且不连接业务 MySQL/Redis/DeepSeek 时”进行 Go API 联调。实际检查：

- backend/cmd/api/main.go:62-65 在 bootstrap.NewDB 失败时调用 lg.Fatal，Go API 没有 MySQL 就无法启动；
- 本阶段禁止连接业务 MySQL/Redis，也禁止修改 Go 代码或配置来绕过；
- 因此真实 Go API 无法安全启动，G6 判定 NOT VERIFIED，留给 PHASE30。

### 8.2 替代验证：Go 兼容桩驱动 RAG 真实 Go 客户端

为保证 RAG 侧接口契约得到真实 HTTP 验证，本阶段在容器网络内启动 Go 兼容桩（p29stub，python:3.12-slim，仓库外脚本），实现 RAG 的 Go 客户端实际调用的端点：

| 端点 | 桩行为 |
|---|---|
| GET /internal/v1/knowledge/index/versions/active?scope=public | 返回 {code:0,data:{...真实 manifest 元数据...}}；无 active 时返回 {code:70005} |
| POST /internal/v1/knowledge/index/chunks/validate | 按请求 refs 返回合成的 items（content、chunkIndex、contentHash/documentId/documentVersion 回显）与 rejectedCount=0 |
| 鉴权 | 校验 X-Internal-Token，与 RAG 注入值一致 |

该验证覆盖了 RAG 的 Go 客户端（rag/app/clients/go_client.py）的真实 HTTP 调用、错误码解包、70005 归一为 None、chunks validate 二次校验与结果回传；不覆盖 Go 服务端的检索结果映射、鉴权中间件和业务错误码。

### 8.3 Go 不可达时的行为

停止桩容器后执行 hybrid 请求，RAG 返回 HTTP 502，body：code=PERSIST_FAILED、message=无法连接 Go 后端、detail=ConnectError。说明：

- RAG 检索强依赖 Go 的活动索引版本与 chunk 校验接口，Go 不可用时不会静默返回伪造结果；
- 该 502 是 RAG 侧的 PERSIST_FAILED，不是 Go 的 70008/503；Go 对 RAG INDEX_UNAVAILABLE 的映射（knowledge_retrieval_service.go:434-444 → errcode.ErrRAGUnavailable=70008，HTTP 503）仍为静态证据，未在本阶段运行时验证。

## §9 索引与模型哈希前后对比

### 9.1 12 个索引文件（启动前 vs 阶段结束清理后）

| 文件（相对仓库根） | 字节数 | SHA-256（前后一致） |
|---|---|---|
| rag/data/indexes/public/1/faiss.index | 24762 | DDAB2E3E5638613AEF06B1DF3599C52538BEB18BC14C97DA1E44E42AA34AC492 |
| rag/data/indexes/public/1/id_map.json | 2567 | 7FF3055ABB3EEECB8459E4B38D390BE0E513639B23288865E3D9FFA7A9840F1E |
| rag/data/indexes/public/1/manifest.json | 424 | 30D640D4B5D517A5F0BC9257B9338B11B2652C28A35E3BFD92A8B7142418C61B |
| rag/data/indexes/public/2/faiss.index | 30930 | E33B00B10516961381FB149F92F7DBD759DF9B41AC1B23390922F1566B4FD1BB |
| rag/data/indexes/public/2/id_map.json | 3170 | EC2AFFC3FD096620BFA17014F1F60499DCA8735583B48706F943D72D163CA1A7 |
| rag/data/indexes/public/2/manifest.json | 424 | B0E979E53FE9810D4110F33D32584AB5B4438F245154F7C7872E982B663D18B2 |
| rag/data/indexes/public/3/faiss.index | 30930 | 6EFF9394540CD7EDD4324390EA53E9E6633787F80687FCD7342EBBE0D3944D11 |
| rag/data/indexes/public/3/id_map.json | 3176 | 269126B09DA4577D46CB290E78896E274724814F5120D9457BB98CDAE4BE7C68 |
| rag/data/indexes/public/3/manifest.json | 424 | AF0995630395BFAB5ED338401758870EE92EC17366C9E8CAEB6FE33FD8171D73 |
| rag/data/indexes/public/4/faiss.index | 24762 | B497AEC057D60FA07D8B8379327E1F138EABF30CA5042D3FF572D97051FC56A2 |
| rag/data/indexes/public/4/id_map.json | 2573 | D6401F1CE5AA94AE1ED590E0D703EFC281137F67B5999EFF411B5A4FB5D00892 |
| rag/data/indexes/public/4/manifest.json | 424 | BA73C99536BF8C3AF19F87A1D1728DB0F5939B85F60FFB30AA620DBEE68B4140 |

阶段结束清理容器与网络后复核：12/12 索引文件 SHA-256 与基线一致（indexMatches=12，indexBad=[]）。

### 9.2 12 个模型文件

| 项 | 基线（阶段前） | 阶段结束 | 结论 |
|---|---|---|---|
| 模型文件数 | 12 | 12 | 不变 |
| 总字节 | 1,224,891,422 | 1,224,891,422 | 不变 |
| bge-small-zh-v1.5/model_optimized.onnx | 1294EA4B6331115A353D81F96B85E8C8D7FDCC284453D5B2FAB5B016230AAD38 | 相同 | 匹配 |
| bge-small-zh-v1.5/tokenizer.json | 48CEA5D44424912A6FD1EA647BF4FE50B55AB8B1E5879C3275F80E339E8FAE26 | 相同 | 匹配 |
| bge-reranker-base/onnx/model.onnx | 15B9A8C3DA82EDDF263DF571281166E00E9308FE19D077084B642EBFCAF06D2B | 相同 | 匹配 |

### 9.3 只读挂载与容器写入面证据

- docker inspect：两个 bind mount 均 RW=false、Mode=ro；
- 容器内写测试：touch /app/data/indexes/public/1/__p29_write_test 与 touch /app/data/models/__p29_write_test 均返回 touch: cannot touch ... Read-only file system；
- docker diff p29rag-a 的可写层变化仅：/home/appuser/.cache（onnxruntime deviceid/onnxruntime.db 等运行时缓存）、/tmp/fastembed_cache、/tmp/jieba.cache；/app/data 下的 A /app/data/indexes 与 A /app/data/models 是 bind mount 占位项，不是文件内容写入（宿主哈希证明）；
- 未对任何索引/模型文件执行写、删除、重命名或重建。

## §10 容器资源与稳定性

| 项 | 实测值 |
|---|---|
| 容器状态 | running / healthy；RestartCount=0 |
| CPU | 0.15% |
| 内存 | 250.5 MiB / 7.681 GiB |
| 网络 I/O | 25.1 kB / 18.4 kB（累计） |
| PIDs | 42 |
| 日志异常扫描 | ERROR/Traceback/FATAL/CRITICAL 无命中；末轮日志 19 行 |
| 重启/崩溃 | 无 |
| 长时间压测 | 未执行（任务书明确不做压测） |

稳定性结论：独立 RAG 容器在单次会话、单查询请求模式下健康稳定；该结论不代表并发、长稳或生产负载下的可用性。

## §11 Git 与工作区前后变化

### 11.1 基线（写入报告前实测）

| 项 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain | 234 项（60 modified + 174 untracked） |
| git status --porcelain -uall | 7,118 项 |
| docs/phase29-...report...md | 不存在（本阶段唯一新增文件） |

说明：工作区在本阶段开始前已是高度 dirty 状态（60 个既有 modified、174 个既有 untracked），这些内容不属于本阶段，未清理、未修改、未暂存。

### 11.2 本阶段修改的文件

| 文件 | 操作 | 说明 |
|---|---|---|
| docs/phase29-rag-runtime-acceptance-report-2026-11-27.md | 新增 | 本报告；除此之外未修改任何既有文件 |

### 11.3 关键输入文件哈希（阶段前后一致）

| 文件 | 字节数 | SHA-256 | 阶段前后 |
|---|---|---|---|
| rag/Dockerfile | 1229 | 76EA6FE12D3821F190B47E9497C43BA7D65ECE2BEB1232CDFEF4B5B14D83824E | 一致 |
| rag/.dockerignore | 557 | A52926E692F2353F7FA4224E43139F1BEE99EF7993C9D414057828684D08F52E | 一致 |
| rag/requirements.txt | 328 | 49F5477611D1406F5B36C729F8343CBD71BAC6EE922A4F9024450C01E94C25FE | 一致 |
| deploy/docker-compose.yml | 4517 | 0981E03DBE74FF74776F922CF9258CF51960D896A190FE38FC395FB38AF91B7D | 一致 |
| rag/app/index/registry.py（工作树） | 10788 | 105745F5D59D0A5AB8BCE7AE45F6774D42273E11E13E72149F230135F63C3B42 | 一致 |
| rag/app/services/index_service.py | 15601 | A70BBFDB4652AA37ABCE7520941B4C3A34547A258CA08DFA81EDFD579CA0CF31 | 一致 |
| rag/app/index/artifacts.py | 10381 | 51849A85B492954AD9E54B94CBCB3BF6C3985A3FD2650B2E6FD04F5600E03B19 | 一致 |
| rag/app/index/bm25.py | 14175 | 4FA68424A862311C21F3CA51C01EE9FE17D6C03EEAAA1ED11796616654B3C915 | 一致 |
| rag/app/clients/go_client.py | 6953 | 038A9538254029551A2A7E8633810CD79C8E1B10275010F59950DFBEBDF2AD89 | 一致 |
| backend/internal/rag/client.go | 9843 | 568B4C162D3CAC89C1D8745C1625EA594FC70DC6BCD9135DAA7532606E564A7E | 一致 |
| backend/internal/service/knowledge_retrieval_service.go | 17784 | 4BE533367C41C856C407A179B23AB0EEAA851A97EF8D3F76A3CA0E5451CB657C | 一致 |

### 11.4 Git 写操作

本阶段未执行 git add、commit、push、reset、restore、checkout、clean、stash、rebase、merge、worktree 等任何 Git 写操作；HEAD 未变化；未清理任何 dirty/untracked 文件。

### 11.5 阶段结束后复核（报告写入后实测）

| 项 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain | 235 项（60 modified + 175 untracked） |
| git status --porcelain -uall | 7119 项 |
| 本阶段新增 | docs/phase29-rag-runtime-acceptance-report-2026-11-27.md（唯一新增） |
| 既有文件变动 | 无（60 个 modified 均为阶段开始前既有，未触碰） |

与写入报告前基线（234 项 = 60 modified + 174 untracked；-uall 7,118）相比，唯一变化是本报告文件本身（untracked +1）。HEAD 未变化。
## §12 未验证事项与剩余风险

| 编号 | 未验证/风险 | 影响 | 后续处理 |
|---|---|---|---|
| U1 | p26 镜像内 rag/app/index/registry.py 为 PHASE28 修复前版本；legacy 纯向量索引的 hybrid 端点在 p26 实测 503，PHASE28 的向量单路 RRF 降级未运行时验证 | 若直接部署 p26 并让 active 指向 legacy 索引，Hybrid 检索仍 503；源码中的降级修复未被镜像承载 | 重建镜像（PHASE30）后重跑 legacy 降级验收 |
| U2 | 生产内部 Token 未读取、未验证（deploy/.env 被 CC Safety Net 阻止） | 无法证明生产部署中 Go API 与 RAG 的内部 Token 一致 | PHASE30 在安全注入通道下验证 |
| U3 | 真实 Go API-RAG 集成未执行（Go API 强依赖 MySQL） | Go 侧 70008/503 映射、公开 AI chat 入口与 RAG 的端到端行为未运行时验证 | PHASE30 隔离环境补验 |
| U4 | 真实 MySQL 的 active 索引版本、checksum、bm25_path、scope 未读取 | 无法确认生产 active 行指向哪个索引目录/版本 | PHASE30 单独授权后只读核验 |
| U5 | 部署 compose 仅挂载默认 rag/data/indexes（当前仅有 4 个 legacy 版本），hybrid 索引家族位于 indexes-step3b/3c/step4/step4fix，不在默认挂载下 | 使用当前 compose 且 DB active 指向 hybrid 时，容器看不到 bm25.index，可能 503；生产混合检索的索引根/挂载策略未确定 | PHASE30 决策并授权索引根/挂载或重建 hybrid 索引 |
| U6 | 检索结果 content 为桩合成文本，非真实知识正文 | 答案引用、引用文本回显、无证据保护等业务行为未验证 | PHASE30 用真实 DB 内容验证；PHASE16 relevance gate 仍独立 BLOCKED |
| U7 | RAG_RERANK_ENABLED=false（与 compose 默认一致），rerank 路径未进入 | rerank 服务、降级、耗时未验证 | 若启用 rerank，单独授权验收 |
| U8 | 无结果（returned=0）场景 NOT OBSERVED | 空结果业务分支没有运行时证据 | 需构造真正无近邻/全部校验拒绝的用例 |
| U9 | 未做并发、长稳、压力测试 | 该运行结论只覆盖单查询、短时运行 | 生产验收前补做（需单独授权） |
| U10 | /health 不反映索引加载状态：legacy 容器可 /health 200 同时 hybrid 503 | 运行监控可能误报健康 | 监控/健康检查策略在 PHASE30 评估 |

### 12.1 与 PHASE16 的独立性

PHASE16 的问题是缺乏经过标注和校准的证据相关性判断机制。本阶段验证的是 RAG 运行时能否加载索引、能否执行 hybrid/vector 检索、鉴权与错误契约是否成立；本阶段没有任何检索相关性阈值、没有修改 Prompt、没有评估答案质量。补充 BM25/重建索引/修复 legacy 降级都不能解决 PHASE16；PHASE16 状态仍为 BLOCKED，本阶段未改变。

## §13 PHASE30 前置条件

以下条件全部满足后才能进入 RAG 与 Go API 的完整联调验收；PHASE30 必须由用户单独授权，本阶段不自动开始。

| 编号 | 前置条件 | 说明 |
|---|---|---|
| C1 | 授权构建新镜像（例如 aihealth-rag:p30），源为包含 PHASE28 registry.py 修复的当前工作树 | 构建参数、镜像 ID、源码哈希需记录；保留 p26 作为历史证据，不覆盖、不清理 |
| C2 | 安全注入内部 Token | 不读取仓库 .env、不在日志/报告/命令回显中输出；保证 Go 侧 AIH_RAG_INTERNAL_TOKEN 与 RAG 侧 RAG_INTERNAL_TOKEN 一致 |
| C3 | 隔离测试环境提供 MySQL 与 Redis（单独授权） | Go API 需要 MySQL 才能启动（main.go:62-65）；Redis 用于缓存/限流；禁止连接生产数据 |
| C4 | 确认索引根与 active 版本对齐策略 | 决策：a) 将 hybrid 家族迁移/挂载到 RAG_INDEX_ROOT；b) 在授权范围内重建 hybrid 索引并更新 DB active；不得在未授权时修改正式索引或 DB |
| C5 | 真实知识库内容可用 | 用于验证引用文本、无证据保护等业务行为；不得把真实健康数据写入公共知识库 |
| C6 | 明确是否启用 rerank | RAG_RERANK_ENABLED=true/false 需与验收目标一致；启用时记录模型加载与超时行为 |
| C7 | 验收用例与停止条件 | 包括：hybrid 成功不再固定 70008/503、legacy 降级行为、无结果、空 query、错误映射、Token 错误、RAG 不可用时的 Go 错误码；失败即停止并保留现场 |

依赖关系：C1 是 U1/U5 的前提；C2+C3 是 U3/U4 的前提；C4/C5 是 U6 的前提。任一前置条件缺失时，PHASE30 应保持 BLOCKED 或 CONDITIONAL PASS，不得以本阶段结果替代。

## 附录 A 临时证据文件清单（均已删除）

| 文件/目录（仓库外） | 用途 | 处置 |
|---|---|---|
| %TEMP%\p29\p29_token.txt | 本阶段随机生成的内部 Token（未打印、未进报告） | 阶段结束删除 |
| %TEMP%\p29\p29_stub_env / p29_rag_env | 桩与 RAG 容器的临时环境变量（含临时 Token） | 阶段结束删除 |
| %TEMP%\p29\p29_stub.py | Go 兼容桩脚本（活动版本/chunks validate） | 阶段结束删除 |
| %TEMP%\p29\p29_versions.json | 12 个索引版本的真实 manifest 元数据快照 | 阶段结束删除（数据已写入本报告） |
| %TEMP%\p29\p29_baseline.json | 阶段前 12 索引文件与 12 模型文件哈希基线 | 阶段结束删除（数据已写入本报告） |
| %TEMP%\p29\p29_familyA.json / p29_familyHybrid.json | 各家族真实检索响应与负向用例结果 | 阶段结束删除（数据已写入本报告） |
| %TEMP%\p29\p29_meta.json / p29_integrity.json / p29_cleanup.json | 镜像差异、元数据比对、完整性、资源、清理复核证据 | 阶段结束删除（数据已写入本报告） |
| %TEMP%\p29\p29_static.json | 输入文件与报告的静态哈希快照 | 阶段结束删除（数据已写入本报告） |

仓库内未新增任何临时文件；以上临时目录全部位于 %TEMP%（仓库外），阶段结束已递归删除。Token 文件删除前确认报告与日志中均无其明文。

## 附录 B 命令与操作清单

### B.1 实际执行的操作类型

| 类别 | 操作 |
|---|---|
| 只读检查 | git status/rev-parse；文件读取与 SHA-256 计算；docker version/info/inspect/images/ps/diff/logs/stats；curl GET/POST 本地 RAG 端点；docker exec id 与只读 touch 测试 |
| 运行时（授权范围内） | docker network create p29net；docker run 临时桩与 RAG 容器（只读挂载、临时 env-file、端口仅绑定 127.0.0.1:18082）；docker rm -f 本阶段容器；docker network rm p29net |
| 写入 | 仅新增 docs/phase29-rag-runtime-acceptance-report-2026-11-27.md；写入仓库外临时证据与 Token/环境文件 |

### B.2 明确未执行的操作

- 未执行 docker build、docker compose（任何子命令）、docker system prune/image prune/builder prune、docker volume 删除；
- 未启动 MySQL、Redis、Go API、Web 前端；未连接任何业务数据库；
- 未调用 DeepSeek 或其他外部 AI API；未下载模型；
- 未重建、迁移、删除、覆盖任何 FAISS/BM25 索引或模型；未运行索引构建；
- 未修改 Dockerfile、.dockerignore、docker-compose.yml、RAG/Go/Web 源码、数据库 Schema 或 Migration；
- 未修改既有业务容器、数据卷、网络；既有已退出容器 elegant_poitras 未被触碰；
- 未执行任何 Git 写操作；未清理工作区 dirty/untracked 文件；
- 未处理 PHASE16、PHASE27、PHASE30 工作；未自动进入下一阶段。

### B.3 清理复核

- 清理命令：docker rm -f p29rag-a、docker rm -f p29stub、docker network rm p29net；
- 清理后 docker ps -a 仅剩本阶段前已存在的 elegant_poitras（Exited (0)，非本阶段创建）；
- 清理后 docker images 仍为 12 个既有镜像（含 aihealth-rag:p26 b5dc39361e14 657MB、p25 dd6ba397116f 658MB、web/api p20/p21）；无新增镜像；
- 清理后网络仅 bridge、canal-network、host、none；
- 清理后复核 12 个索引文件 SHA-256 全匹配、模型 12 文件字节数与关键哈希不变。

## §14 报告大小、行数与 SHA-256

| 项 | 值 |
|---|---|
| 报告路径 | docs/phase29-rag-runtime-acceptance-report-2026-11-27.md |
| 正文范围（不含 §14 自身） | §1–§13 + 附录 A–B |
| 正文字节数 | 41194 B |
| 正文行数 | 500 行 |
| 正文 SHA-256 | 7A9B7E5BEA6181A7B55E8429DF133812279AB8F1D34BB9686C27E0082B7D3E6C |
| 含 §14 的定稿全文件字节数/行数/SHA-256 | 报告文件写入后复核；本 §14 无法包含自身文件哈希，定稿值记录于执行回执与最终答复 |

说明：本报告为新增文件，未修改任何既有文件；报告正文的数字与执行回执一致。

