# 第六阶段 Step 3B：BM25 关键词检索 + RRF 混合检索

> 状态：**已完成并经真实 HTTP + MySQL 联调验证**（2026-11-22）。
> 本阶段只做「BM25 + 两路融合 + 版本一致性」，**不含 Rerank、不含 LLM、不含 Agent**，未进入 Step 3C。

## 1. Git 起止状态

| 项 | 值 |
| --- | --- |
| 起始 HEAD | `a2658013f83b7a91435f200d299fa07fbfeeabdd`（Step 1 台账提交） |
| 结束时 HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 代码提交 | **0 个**。其间两个提交（`088ae9e`、`ef7859d`）全部来自任务台账工具，只改 `ledger/owners/534ee6993b1e.json`、`ledger/pool.json`、`ledger/worklog/202611/22-0427-0c8b-….md` |
| 工作区 | 35 项修改 + 50 项新增（未跟踪），共 85 项；未执行 `commit/push/reset/checkout/switch/clean/stash/restore` |
| 计数修订 | 交付时曾记为 91 项，其中混入了 jieba 安装残留的 `pip-*` 构建临时目录（非交付物）；收尾时已删除这些目录并加入 `.gitignore`，同时新增本阶段收尾报告。当前口径 85 项，详见 [phase6-step3b-closeout-report.md](phase6-step3b-closeout-report.md) |
| 历史 Migration | `000001`~`000005` 未改动；`ai_health_dev` 未跑 Migration |

## 2. 新增与修改文件

**Python（`rag/`）**

| 文件 | 说明 |
| --- | --- |
| `app/index/tokenization.py`（新） | jieba 分词、否定词/停用词/医学术语词表、分词器指纹 |
| `app/index/bm25.py`（新） | BM25 索引构建、JSON 持久化、加载校验、检索打分 |
| `app/index/rrf.py`（新） | RRF 融合（k=60，名次从 1 起，缺失通道不参与计分） |
| `app/index/fingerprint.py`（新） | Embedding/tokenizer/预处理指纹与兼容策略（verified / legacy / 拒绝） |
| `app/index/builder.py`（改） | 双路构建：FAISS + BM25 + 共用 id_map → 校验 → 原子发布 |
| `app/index/registry.py`（改） | `LoadedIndex` 支持 `search`/`bm25_search`/`search_hybrid`，加载时校验 BM25 路径、集合、指纹 |
| `app/index/artifacts.py`（改） | checksum 覆盖三件产物；manifest 增 `indexKind`/`bm25File`/`bm25`/`fingerprint` |
| `app/index/paths.py`（改） | `relative_bm25_path`、`resolve_bm25_path`（同套路径校验） |
| `app/services/index_service.py`（改） | `build_public_index` 双路、`search_bm25`、`search_hybrid`、候选上限与拒绝计数 |
| `app/api/routes.py`（改） | 新增 `/internal/v1/retrieval/hybrid`、`/internal/v1/retrieval/bm25` |
| `app/models/schemas.py`（改） | `HybridHit`/`HybridSearchResponse`/`Bm25Hit`/`Bm25SearchResponse` |
| `app/clients/go_client.py`（改） | `bm25_path` 回写、`bm25Path` 状态字段 |
| `app/config.py`（改） | `hybrid_faiss_top_n`(40)、`hybrid_bm25_top_n`(40)、`rrf_k`(60)、`hybrid_max_candidates`(100) |
| `eval/retrieval_eval_set.json`（新） | 22 条固定评测集（12 条 Step 3A 原始 + 10 条关键词/否定/术语型） |
| `eval/run_retrieval_eval.py`（新） | 三模式（vector/bm25/hybrid）批量评测，输出 markdown + JSON |
| `tests/test_bm25.py`（新） | 18 项 |
| `tests/test_rrf.py`（新） | 8 项 |
| `tests/test_retrieval.py`、`tests/test_index.py`（改） | 混合检索编排、双路产物、指纹与 checksum 用例 |

**Go（`backend/`）**

| 文件 | 说明 |
| --- | --- |
| `internal/dto/request/knowledge_index_internal.go` | `KnowledgeIndexBuildResultReq` 新增必填 `bm25Path` |
| `internal/service/knowledge_index_service.go` | 回写时校验 `bm25Path` 必须等于 `<scope>/<id>/bm25.index`，并与 FAISS 路径一同落库 |
| `internal/repository/knowledge_repo.go` | 激活条件收紧为 `faiss_path`+`bm25_path`+`checksum` 三非空（Step 3A 曾放宽为两件） |
| `internal/service/knowledge_index_service_test.go` | 新增 `TestKnowledgeIndexBuildResultRequiresDualArtifacts`（缺 BM25、非法路径、绕过 Service 直接激活均被拒） |
| `internal/router/knowledge_internal_http_test.go` | 7 条索引路由的 401 注册断言（Step 3B 未改动此文件；无 bm25Path/双路回写断言） |

## 3. BM25 中文分词策略

- 分词器：**jieba 0.42.1**（固定版本，写在 `requirements.txt`），`jieba.cut(cut_all=False)` 精确模式。
- 预处理：NFKC 归一 → 小写 → 空白压缩 → 去纯标点 token（`^[\W_]+$`）。
- **否定词优先保留**：`不/不能/不是/不会/不要/不建议/不宜/不可以/避免/没有/无/未/别/禁止/非/否/否认/禁忌/禁用` 共 20 个，命中即保留，不受停用词表影响。
- **停用词极简**：仅 25 个高频虚词（的/了/是/在/和/与/或/也/就/都/而/及/等/着/之/其/这/那/吗/呢/吧/啊/呀/么/过）。**不过度删词**，避免把「不」「无」这类语义关键项删掉。
- **医学术语保护**：约 55 个术语通过 `jieba.add_word` 注册进词典，按 `(len, term)` 升序注册以保证长词优先，包括 `高血压/低血压/收缩压/舒张压/空腹血糖/餐后血糖/糖化血红蛋白/低血糖/高血糖/低密度脂蛋白/高密度脂蛋白/动脉粥样硬化/运动强度/剧烈运动/中等强度/最大心率/低盐饮食/隐形盐/DASH/HbA1c/BMI` 等。
- **中英数字混合**：`HbA1c 7.0%` → `[hba1c, 7.0%]`；`5克`、`150分钟` 正常切分。
- **查询与文档同一套规则**：`tokenize()` 是唯一入口，建索引与查询都走它，不存在「索引用 A、查询用 B」的偏差。
- 实测样例：`不建议剧烈运动` → `[不建议, 剧烈运动]`；`每天吃盐不超过5克` → `[每天, 吃盐, 不, 超过, 5, 克]`。
- **分词器指纹**：`tokenizer_info()` 返回 `{name:"jieba", version:"jieba-0.42.1", preprocessVersion:"v1", lexiconVersion:<sha256 前 16 位>}`，写入 manifest 与 BM25 文件头，加载时逐项比对。

## 4. BM25 参数与打分

| 参数 | 值 | 位置 |
| --- | --- | --- |
| `k1` | 1.5 | `rag/app/index/bm25.py: DEFAULT_K1` |
| `b` | 0.75 | `rag/app/index/bm25.py: DEFAULT_B` |
| 平均文档长度 | 由索引构建时统计（本次 15 切片版本 `avgDocLength≈45.8`） | 文件头 `avgDocLength` |

公式（标准 Okapi BM25）：

```
idf(t)   = ln(1 + (N - df(t) + 0.5) / (df(t) + 0.5))
score(d) = Σ_t idf(t) * tf(t,d)*(k1+1) / (tf(t,d) + k1*(1 - b + b*|d|/avgdl))
```

- 查询词先去重（`dict.fromkeys`），同一词不重复计分；
- 只返回 `score > 0` 的切片；同分按 `chunk_id` 升序，保证可复现；
- `k1`/`b` 集中配置，读取时与文件头做 1e-9 容差比对，不一致直接拒绝加载。
- **BM25 分数不是医学可信度、不是诊断概率**，只用于同一索引版本内的相对排序；跨版本不可比。

## 5. BM25 索引格式与加载校验

文件 `bm25.index`，**纯 JSON，禁止 pickle**，`sort_keys=True` 保证字节稳定：

```json
{
  "format": "bm25-json", "formatVersion": 1,
  "indexVersionId": 6, "scope": "public",
  "k1": 1.5, "b": 0.75,
  "tokenizer": {"name":"jieba","version":"jieba-0.42.1","preprocessVersion":"v1","lexiconVersion":"5203c6f280ffb818"},
  "count": 12, "avgDocLength": 45.833333,
  "documents": [{"chunkId": 1, "length": 54}, ...],
  "terms": {"高血压": [[1,3],[2,2],[4,1]]},
  "builtAt": "2026-11-22T06:40:36.117054+00:00"
}
```

`read_bm25()` 加载时逐项校验，任何不一致抛 `INDEX_UNAVAILABLE`（503），**不会「能读就算兼容」**：

1. `format` / `formatVersion` 必须匹配当前实现；
2. `indexVersionId` / `scope` 必须与目录、请求一致；
3. `k1` / `b` 与运行配置在 1e-9 容差内相等；
4. `tokenizer.version` / `preprocessVersion` / `lexiconVersion` 三级指纹一致；
5. `count == len(documents)`，`chunkId` 为正、去重、`length >= 0`；
6. `terms` 每个条目为 `[chunkId, tf]`，`chunkId` 必须出现在 `documents`，`tf > 0`，同一 term 内不重复；
7. 传入 `expected_chunk_ids` 时集合必须完全相等，缺失/多余都会报错（detail 给出 missing/extra）。

## 6. FAISS / BM25 同一版本一致性机制

一个 `knowledge_index_version` 目录同时包含四件产物，**缺一不可**：

```
rag/data/indexes/public/<indexVersionId>/
├─ faiss.index     向量通道
├─ bm25.index      关键词通道
├─ id_map.json     两路共用 chunk_id → {documentId, documentVersion, contentHash}
└─ manifest.json   版本、模型指纹、BM25 参数、checksum
```

四道一致性闸门：

1. **同一 chunk 集合**：两路都用 Go 分页返回的同一批 `chunks`，构建期 `_require_same_chunk_set()` 比对集合与长度，不等即失败；
2. **共用 id_map**：`faiss_id == chunk_id == knowledge_chunk.id`，BM25 的 `documents[].chunkId` 亦取同一值；
3. **checksum 覆盖三件产物**：
   ```
   checksum = sha256("faiss:<sha256(faiss.index)>\nid_map:<sha256(id_map.json)>\nbm25:<sha256(bm25.index)>\n")
   ```
   （Step 3A 遗留版本只有前两行，仍可读，属于明确兼容策略，不是静默降级）
4. **发布前后各校验一次**：临时目录先 `verify_artifacts` + `_verify_channels`，`rename` 到正式目录后再复核一次，防止半成品上线。

**Go 侧双重保险**：

- `UpdateIndexVersionBuildResult` 要求 `faissPath == "<scope>/<id>/faiss.index"` 且 `bm25Path == "<scope>/<id>/bm25.index"`，否则 70001；
- `ActivateIndexVersion` 要求 `faiss_path`、`bm25_path`、`checksum` 三非空，否则 70007 `ErrKnowledgeIndexNotReady`——**Step 3A 那种「只写 FAISS 也能激活」的宽松路径已被收回**；3A 遗留的 building 版本会被拒，需 `Fail` 后重建。

**指纹兼容策略（Step 3A → 3B）**：

- manifest 带 `fingerprint` → 逐项严格比对（模型名、维度、`maxLength`、`normalize`、`preprocessVersion`、`modelSha256`、`tokenizerSha256`），不一致 → `INDEX_UNAVAILABLE`；
- manifest 无 `fingerprint`（Step 3A 产物）→ 按 legacy 处理，只按模型名/维度校验，结果里标 `fingerprintStatus:"legacy"`；
- 指纹 `version` 不认识 → 直接拒绝加载（宁可重建，不可误用）。

本次 v6 manifest 实测：`modelSha256=1294ea4b…aad38`、`tokenizerSha256=48cea5d4…fae26`、`maxLength=512`、`normalize=true`；混合检索返回 `fingerprintStatus:"verified"`。

## 7. 索引构建流程与失败语义

`POST /internal/v1/index/build` 顺序执行：

1. Go `CreateIndexVersion` → `knowledge_index_version` 行（`status=building`，含 model/dimension/config）；
2. Python 分页 `GET /index/chunks?scope=public&afterId=…&limit=200` 拉全量当前切片（超过 `max_chunks` 报错）；
3. 向量通道：`encode_documents` → `IndexIDMap2(IndexFlatIP)`；
4. 关键词通道：同一批 `BuildChunk` → `build_bm25(k1=1.5, b=0.75)`；
5. 集合一致性校验；
6. 写共用 `id_map.json`；
7. 计算三件产物 checksum，写 `manifest.json`（含 fingerprint 与 bm25 参数快照）；
8. 临时目录 `<root>/.tmp/public-<id>-<uuid>/` 内 `verify_artifacts` + 双路重载复核；
9. `fsync` 后 `rename` 原子发布；
10. 发布后再校验一次；
11. Go `build-result` 回写 `chunkCount` / `faissPath` / `bm25Path` / `checksum`；
12. Go `activate` → 新版本 `active`，旧 `active` 转 `retired`。

失败语义（均有真实或单测覆盖）：

- 任一路失败 → 临时目录删除、版本 `fail`（`failed`），旧 `active` 不受影响；
- 目标目录已存在 → `409 INDEX_CONFLICT`（本次联调前两次就踩到这个：Step 3A 目录复用导致版本号撞名，已通过 `RAG_INDEX_ROOT=data/indexes-step3b` 隔离解决）；
- 不允许激活单通道索引（Go 70007）；
- 不删除旧版本目录（`public/3..6` 全部保留，便于回滚与取证）。

## 8. RRF 融合公式与实现

```
RRF(d) = Σ_i 1 / (k + rank_i(d)),   k = 60, rank 从 1 开始
```

实现要点（`rag/app/index/rrf.py`）：

- `fuse(faiss_hits, bm25_hits, k=60, max_candidates=100)`；`k < 1` 报错；
- **按 `chunk_id` 去重**，同一通道内重复出现只取最好名次；
- **未命中的通道不参与计分**（不是 rank 0、不是 0 分），返回字段为 `null`，不伪造数值；
- **同分按 `chunk_id` 升序**，跨进程/跨次运行结果稳定；
- 候选数上限 `hybrid_max_candidates=100`，两路各取 `topN=40`；
- 输出保留 `faissRank/faissScore/bm25Rank/bm25Score/rrfScore`；
- **RRF 分数不是诊断概率，也不是医学可信度**，仅用于排序。

实测（`query=高血压 低盐饮食`, topK=3, 版本 v3）：

| chunk | 文档 | faissRank | faissScore | bm25Rank | bm25Score | rrfScore |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| 4 | 2 饮食与生活方式 | 1 | 0.822067 | 1 | 3.103051 | 0.03278689 |
| 2 | 1 高血压基础 | 5 | 0.622315 | 2 | 1.262162 | 0.03151365 |
| 12 | 4 运动与心率 | 3 | 0.641711 | 5 | 0.883949 | 0.03125763 |

单看向量通道时 chunk 2 只排第 5，BM25 把它提到第 2，融合后升到第 2——这正是融合想解决的「语义相近但关键词命中更强」的情况。

## 9. 新增 HTTP 接口

Sidecar（`rag`，除 `/health` 外全部要求 `X-Internal-Token`，常量时间比较，未配置令牌 fail-closed）：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/internal/v1/index/build` | 构建并激活混合索引（Step 3A 起，本阶段扩展为双路） |
| POST | `/internal/v1/retrieval/vector` | 纯向量检索（保留，Step 3A 契约不变） |
| POST | `/internal/v1/retrieval/bm25` | **新增**：纯关键词检索（评测/调试通道） |
| POST | `/internal/v1/retrieval/hybrid` | **新增**：RRF 混合检索 |

请求体统一 `{"query": "…", "topK": 5}`，`query` 上限 500 字符、`topK` 1~50。

`hybrid` 响应示例（真实返回，已截断正文）：

```json
{
  "scope": "public", "indexVersionId": "3", "embeddingModel": "BAAI/bge-small-zh-v1.5",
  "dimension": 512, "indexKind": "hybrid", "fingerprintStatus": "verified",
  "query": "高血压 低盐饮食", "topK": 3, "rrfK": 60, "faissTopN": 40, "bm25TopN": 40,
  "candidateCount": 12, "returned": 3, "rejectedCount": 0,
  "hits": [
    {"chunkId":"4","documentId":"2","documentVersion":1,"chunkIndex":0,
     "contentHash":"3407d63a…","faissRank":1,"faissScore":0.822067,
     "bm25Rank":1,"bm25Score":3.103051,"rrfScore":0.03278689,"content":"限制钠盐摄入：…"},
    {"chunkId":"2", "faissRank":5, "bm25Rank":2, "rrfScore":0.03151365, "content":"…"},
    {"chunkId":"12","faissRank":3, "bm25Rank":5, "rrfScore":0.03125763, "content":"…"}
  ]
}
```

负向实测：

| 场景 | 实际返回 |
| --- | --- |
| 无 `X-Internal-Token` | `401` `{"code":"AUTH_FAILED","message":"内部接口认证失败"}` |
| `query` 空白 | `400` `INVALID_PARAM` / `query 不能为空` |
| `query` 501 字符 | `400` `INVALID_PARAM` / `query 超过长度上限（500 字符）` |
| `topK=0` 或 `51` | `400` `INVALID_PARAM` / `topK 必须在 1~50 之间` |
| 无 active 索引 | `503` `INDEX_UNAVAILABLE`（Go 侧 70005） |
| BM25 文件被篡改（`k1` 1.5→2.5） | `503` `INDEX_UNAVAILABLE` |

调用方**不能**指定索引目录、索引文件路径或数据库；路径只由 Go 记录的 `faiss_path`/`bm25_path` 推导。

## 10. Go 二次校验与数据隔离

Python 只负责「算相似度/算 BM25/融合」，**是否可见、是否过期由 Go 判定**：

1. Python 把两路候选（融合后，最多 100 条）的 `{chunkId, documentId, documentVersion, contentHash}` 提交 `POST /index/chunks/validate`；
2. Go 用固定过滤条件回表，返回通过项的当前正文：

```sql
chunk.status='active' AND chunk.document_version = document.version
AND document.deleted_at IS NULL AND document.status='active'
AND document.visibility='public' AND document.owner_user_id IS NULL
AND document.review_status='approved'
```

3. Python 按融合顺序只保留 Go 认可的切片（内容以 Go 返回的为准），被拒数量写入 `rejectedCount`；
4. `private` 文档、健康档案/健康记录/运动建议数据不进入公共索引；普通用户无法访问 `/internal/v1/*`（内部令牌）。

## 11. 单元测试结果

**Python（`rag/tests`，122 项全绿）**

| 文件 | 用例数 | 覆盖点 |
| --- | ---: | --- |
| `test_bm25.py` | 18 | 10 个点名医学术语、否定词保留、中英数字混合、停用词与术语保护、空/纯标点查询、集合覆盖、精确词命中、词频排序、无匹配、top_k 与同分稳定、非法输入、roundtrip、缺文件/坏 JSON、10 组元数据篡改、集合不一致 |
| `test_rrf.py` | 8 | 公式、名次从 1、原始名次/分数保留、缺失通道 None、同通道去重、同分 chunk_id 升序、候选上限、非法 k |
| `test_index.py` | 18 | 双路产物、manifest 指纹/BM25 字段、checksum（含 BM25）、篡改拒绝、维度/模型不符、路径逃逸、空/重复 chunk、发布失败无残留、目录冲突、缓存失效 |
| `test_retrieval.py` | 14 | 构建激活、无切片失败、回写失败不激活、三模式检索、Go 拒绝切片丢弃、两路名次保留、维度不符、参数错误、id_map 篡改、HTTP 端到端 |
| 其余（api/chunker/cleaner/config/embedding/go_client/parsers/pipeline） | 64 | Step 2/3A 既有能力 |

命令与结果：

```powershell
cd rag
.\.venv\Scripts\python.exe -m pytest tests -q      # 122 passed
.\.venv\Scripts\python.exe -m ruff check app tests eval   # All checks passed!
```

**Go（`AIH_TEST_MYSQL_DSN` 指向一次性库，串行 `-p 1`）**

| 包 | 结果 |
| --- | --- |
| `internal/model/entity` | ok（`ai_health_rag_step3b_entity_test`） |
| `internal/repository` | ok（`ai_health_rag_step3b_go_test`） |
| `internal/service` | ok，含 `TestKnowledgeIndexBuildResultRequiresDualArtifacts`（缺 bm25Path / 4 组非法路径 / 绕过 Service 直接激活 → 70007） |
| `internal/router` | ok，含 7 条索引路由与 2 条 Step 2 路由（documents/import、documents/status）的 401 注册断言 |

`gofmt -l ./internal ./cmd` 无输出；`go vet ./...` exit 0。

## 12. 索引生命周期测试（真实环境）

在 `ai_health_rag_step3b_test` + 真实 HTTP 上按顺序执行，全部符合预期：

| 步骤 | 操作 | 结果 |
| --- | --- | --- |
| 1 | 4 篇文档 12 切片，首次构建 | v3 `active`，12 切片，checksum `4840eff1…`，faiss 24,762B + bm25 7,319B |
| 2 | 加第 5 篇（血脂） | v4 `active`，15 切片，checksum `e150d506…`，v3 → `retired` |
| 3 | 文档 3 升到 version=2（新增 3 条 v2 切片，旧 v1 切片保留 active），**不重建** | 查「空腹血糖多少算正常？」于 v4：`returned=5, rejectedCount=3`，旧 v1 切片被 Go 拒，命中列表里无 doc3 |
| 4 | 重建 | v5 `active` 15 切片；同一查询 `rejectedCount=0`，首位命中 chunk 16（doc3 v2），另两条 v2 切片（17/18）也进入前 5 |
| 5 | 软删文档 5（`deleted_at`、`status=archived`、切片 `disabled`），**不重建** | 查「血脂检查前要空腹多久」于 v5：`rejectedCount=3`，文档 5 的切片全部被拒 |
| 6 | 重建 | v6 `active` 12 切片，checksum `f4da1abe…`；同一查询 `rejectedCount=0`，文档 5 不再出现 |
| 7 | 篡改 v6 的 `bm25.index`（`k1` 1.5→2.5）并重启 Sidecar | hybrid 检索 `503 INDEX_UNAVAILABLE`（访问日志 `POST /internal/v1/retrieval/hybrid 503`） |
| 8 | 还原文件并重启 | 检索恢复 200，`indexVersionId=6, rejectedCount=0` |

版本表终态：

| id | status | chunk_count | faiss | bm25 | checksum 前缀 | built_at (UTC) |
| ---: | --- | ---: | --- | --- | --- | --- |
| 1 | failed | 0 | — | — | — | — |
| 2 | failed | 0 | — | — | — | — |
| 3 | retired | 12 | public/3/faiss.index | public/3/bm25.index | 4840eff1 | 06:39:22 |
| 4 | retired | 15 | public/4/faiss.index | public/4/bm25.index | e150d506 | 06:39:34 |
| 5 | retired | 15 | public/5/faiss.index | public/5/bm25.index | 44fa92fe | 06:40:30 |
| 6 | **active** | 12 | public/6/faiss.index | public/6/bm25.index | f4da1abe | 06:40:36 |

v1/v2 的失败是**真实失败案例**：`RAG_INDEX_ROOT` 误用默认 `data/indexes`（Step 3A 已占用 `public/1..4`），目标目录已存在 → `409 INDEX_CONFLICT` → 版本被标记 failed，旧 active 未受影响。这同时验证了「失败不破坏线上版本」。

## 13. 22 条查询三模式对比

评测集：`rag/eval/retrieval_eval_set.json`（22 条，active 版本 v4：5 篇文档 / 15 切片，topK=5）。
每条查询的期望文档在建集时先标注，**未根据结果回头调整**。q01–q12 为 Step 3A 原始 12 条，q13–q22 为新增（关键词型、否定型、术语型）。

| # | 查询 | 类型 | 期望文档 | vector 名次 | bm25 名次 | hybrid 名次 |
| ---: | --- | --- | ---: | ---: | ---: | ---: |
| q01 | 什么是高血压？ | semantic | 1 | 1 | 1 | 1 |
| q02 | 每天吃盐多少合适？ | keyword | 2 | 1 | **未命中** | 1 |
| q03 | 运动对血压管理有什么帮助？ | semantic | 4 | 1 | 3 | 2 |
| q04 | 血糖指标通常如何理解？ | semantic | 3 | 1 | 1 | 1 |
| q05 | 空腹血糖多少算正常？ | keyword | 3 | 1 | 1 | 1 |
| q06 | 糖化血红蛋白代表什么？ | terminology | 3 | 1 | 1 | 1 |
| q07 | 心率和运动强度有什么关系？ | semantic | 4 | 1 | 1 | 1 |
| q08 | 如何判断运动强度是否合适？ | semantic | 4 | 1 | 1 | 1 |
| q09 | 高血压患者应该怎么运动？ | semantic | 4 | 1 | 1 | 1 |
| q10 | 低血糖有哪些表现？ | keyword | 3 | 1 | 1 | 1 |
| q11 | 高血压患者日常生活需要注意什么？ | semantic | 2 | 2 | 1 | 1 |
| q12 | 高血压与饮食有什么关系？ | semantic | 2 | 2 | 1 | 1 |
| q13 | 收缩压140算高血压吗 | keyword | 1 | 1 | 1 | 1 |
| q14 | 降压药可以自己停吗 | negation | 2 | 1 | 1 | 1 |
| q15 | 糖化血红蛋白控制目标是多少 | terminology | 3 | 1 | 1 | 1 |
| q16 | 低密度脂蛋白胆固醇有什么危害 | terminology | 5 | 1 | 1 | 1 |
| q17 | 运动时能说话但不能唱歌算什么强度 | negation | 4 | 1 | 1 | 1 |
| q18 | 隐形盐藏在哪些食物里 | keyword | 2 | 1 | 1 | 1 |
| q19 | 餐后两小时血糖多少算正常 | keyword | 3 | 1 | 1 | 1 |
| q20 | DASH饮食是什么 | terminology | 2 | 1 | 1 | 1 |
| q21 | 血脂检查前要空腹多久 | keyword | 5 | 1 | 1 | 1 |
| q22 | 高血压患者不建议做高强度运动吗 | negation | 4 | 1 | 1 | 1 |

要点：

- **BM25 唯一失败**是 q02「每天吃盐多少合适？」——文档正文写的是「食盐摄入量不超过5克」，没有出现「吃盐」这个词，关键词通道无法召回；向量通道靠语义命中第 1。融合后 hybrid 仍是第 1，说明混合能吸收单路失败。
- **hybrid 修正了向量的两处 top-1 偏差**：q11、q12 向量排第 2（命中了同为高血压主题的另一篇），BM25 靠关键词命中第 1，融合后回到第 1。
- **hybrid 唯一非第 1** 是 q03「运动对血压管理有什么帮助？」→ 第 2（期望文档 4 仍在 top-5）；向量单独时该题是第 1，说明融合并非每题都更优。
- 否定型（q14/q17/q22）三模式均第 1：分词保留否定词与「不建议」短语，未出现「把否定问句匹配到肯定表述」的典型错误。

## 14. 指标汇总：Top-K / Recall@K / MRR

22 条查询，topK=5，期望文档单一：

| 指标 | vector | bm25 | hybrid |
| --- | ---: | ---: | ---: |
| Top-1 命中率 | 0.9091 (20/22) | 0.9091 (20/22) | **0.9545 (21/22)** |
| Top-3 命中率 | 1.0 | 0.9545 | **1.0** |
| Top-5 命中率 | 1.0 | 0.9545 | **1.0** |
| Recall@5 | 1.0 | 0.9545 | **1.0** |
| MRR | 0.9545 | 0.9242 | **0.9773** |

解读：

- 混合在 Top-1（+4.5pt）与 MRR（+2.3pt）上优于任一单路，Top-3/Top-5/Recall@5 达到满分；
- BM25 单独时 MRR 最低（0.9242），因为 q02 完全未召回，且多题名次靠后；
- 收益来自「语义召回 + 关键词精确命中」互补，代价是每次检索多跑一路（见下节耗时）。

## 15. 耗时与资源占用

同一环境（i7 桌面机，CPU-only onnxruntime，索引 v4 15 切片/5 文档，topK=5，先预热一次）：

| 通道 | 首查 | 稳态均值 | 中位 | P95 |
| --- | ---: | ---: | ---: | ---: |
| vector | 19.70 ms | 24.91 ms | 23.31 ms | 34.28 ms |
| bm25 | 48.89 ms | 26.89 ms | 25.99 ms | 43.07 ms |
| hybrid | 76.98 ms | 29.92 ms | 29.71 ms | 40.93 ms |

- 构建耗时（v4，15 切片）：embed 0.166s、BM25 0.012s、总 0.256s（墙钟 496ms）；冷启动首次构建（v3，含模型加载）总 1.95s；
- 产物体积：12 切片版本 faiss 24,762B + bm25 7,691B；15 切片版本 faiss 30,930B + bm25 8,975B；
- 进程内存：Go API 工作集约 67.5 MB；Sidecar（含 onnxruntime）工作集约 320 MB；
- 端到端延迟里 **Go 二次校验**（`/index/chunks/validate`）与两次内部 HTTP 调用占主要部分，BM25 自身打分在毫秒级以下；
- Step 3B 顺手修掉一个性能缺陷：Go 客户端原先每次请求新建 `httpx.Client`（Windows 上约 570ms/次），改为单例复用后单次降至约 17ms。

## 16. 未完成事项与已知限制

1. **未做 Rerank**（Step 3C 范围），当前排序只到 RRF 融合；
2. BM25 词典是静态词表 + jieba 通用词典，**未做领域同义词扩展**（如「盐」↔「钠」、「血糖高」↔「高血糖」），q02 的漏召回即属此类；
3. BM25 索引为 JSON + Python 内存结构，15 切片场景毫秒级；**十万级切片的加载与内存未压测**；
4. 索引版本**不支持热回滚 API**（只能通过再次 activate 旧版本，旧目录仍在），未做自动回滚；
5. `hybrid`/`bm25` 是评测与调试通道，**未接入 AI 聊天编排**（citations/tool_calls 未动）；
6. 只支持 `scope=public`，私有索引未实现（Step 3B 明确排除）；
7. 单进程内存缓存（`ActiveIndexCache`）按 `(versionId, checksum, bm25Path)` 命中；文件被外部篡改后，**需重启 Sidecar 才会被发现**（本次篡改测试即通过重启验证）；
8. 指纹校验覆盖模型文件与 tokenizer 文件，**未覆盖 onnxruntime/faiss 版本差异**（已在 manifest 记录 `faissVersion`，但不作为拒绝条件）；
9. 评测集 22 条、每问单一期望文档，规模小，指标置信区间宽，**不能当作线上效果承诺**。

## 17. 数据库操作记录与实际 DSN

> 凭据脱敏：本文所有 DSN 的用户口令一律写作 `<password>`，真实值只经环境变量（`AIH_MYSQL_DSN` / `AIH_TEST_MYSQL_DSN`）或本地未提交的配置文件注入，不写入文档、不进入 Git。

**测试库（全新一次性，与 dev/演示/Step 3A 库隔离）**

| 库 | 用途 | DSN（口令占位） |
| --- | --- | --- |
| `ai_health_rag_step3b_test` | Python + 真实 HTTP 联调 | `root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step3b_test?parseTime=true&loc=UTC&charset=utf8mb4` |
| `ai_health_rag_step3b_go_test` | Go repository/service/router 测试 | 同上，库名替换 |
| `ai_health_rag_step3b_entity_test` | `internal/model/entity` 测试（该包会重建 schema） | 同上，库名替换 |

操作记录：

1. `CREATE DATABASE ... utf8mb4_0900_ai_ci`（新库，未对任何既有库执行 DROP）；
2. `go run ./cmd/migrate -path ./migrations -database "mysql://root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step3b_test?multiStatements=true"` → `version=5 dirty=false`（19 张表 = 18 张业务表 + `schema_migrations`）；
3. 种子：`.tmp/step3b_seed.sql`（4 篇文档 × 3 切片）、`.tmp/step3b_seed2.sql`（第 5 篇血脂）；
4. 生命周期演练：文档 3 升 v2 并插入 3 条 v2 切片（`.tmp/step3b_doc3_v2.sql`）；文档 5 软删 + 切片 disabled；
5. 索引版本变化全部经 Sidecar → Go 内部接口，**未手工改 `knowledge_index_version`**；
6. 结束时库内：`knowledge_document` 5 行（4 有效 + 1 软删）、`knowledge_chunk` 18 行（15 active + 3 disabled）、`knowledge_index_version` 6 行（2 failed + 3 retired + 1 active）；
7. 未动 `ai_health_dev`、`ai_health_test`、Step 1/2/3A 测试库；未执行 Seed 命令（种子只进一次性库）。

**服务端口**：Go API `127.0.0.1:18081`、Sidecar `127.0.0.1:18082`（18080 是 Step 4 遗留进程，全程未动）。

## 18. 是否满足进入 Step 3C 的条件

| 验收项 | 结论 |
| --- | --- |
| BM25 中文检索正常 | ✅ 22 条中 21 条命中 top-5，术语/否定/中英混合均可用 |
| BM25 可持久化与加载 | ✅ JSON 格式、重启后可用、7 类元数据校验 |
| 双路 chunk_id 集合一致 | ✅ 构建期强校验 + 加载期集合比对 |
| 同一索引版本 | ✅ 四件产物同目录、checksum 覆盖三件、Go 双路径校验 |
| RRF 正确 | ✅ 公式/名次/缺失通道/同分稳定均有单测与真实数据 |
| 新版本必须完整双路才能激活 | ✅ Go 70007，绕过 Service 也会被 repo 拒 |
| 失败不破坏旧 active | ✅ v1/v2 真实失败案例 + 单测 |
| Go 二次校验有效 | ✅ 旧版本切片、软删文档均被拒并计入 rejectedCount |
| 公共审核过滤未被绕过 | ✅ 过滤条件集中在 `currentChunkScopeQuery`，Python 不接触 DB |
| Python/Go 测试通过 | ✅ 122 pytest + ruff + 四包 Go 测试全绿 |
| 评测报告真实完整 | ✅ 22 条固化评测集 + 三模式指标 + 逐题名次 |
| Git 工作区未破坏 | ✅ 无 commit/reset/checkout/clean/stash |
| 未动开发库与演示库 | ✅ 仅三个一次性库 |

**结论：满足进入 Step 3C（Rerank 重排序与评测优化）的前置条件。** 进入 3C 时建议优先补齐：BM25 同义词扩展、（可选）`knowledge_chunk` 级缓存、以及把 `rejectedCount` 纳入线上告警指标。
