# 第六阶段 Step 2：公共医学科普知识库导入（Python RAG Sidecar + Go 内部导入接口）

> 文档性质：Step 2 实现说明与真实联调验收记录。
> 完成时间：2026-11-22
> 分支：main，HEAD a2658013f83b7a91435f200d299fa07fbfeeabdd（Step 1 台账提交，本轮未 commit）
> 联调库：一次性库 `ai_health_rag_step2_test`（正式 migration 到 version=5）
> 关联文档：[architecture.md](./architecture.md)、[database.md](./database.md)、[phase6-step0-rag-architecture-review.md](./phase6-step0-rag-architecture-review.md)、[rag/README.md](../rag/README.md)

## 0. 结论速览

Step 2 的「解析 → 清洗 → 规则分块 → Hash → Go 内部接口持久化」链路已经端到端跑通，并用真实 HTTP + MySQL 验证，不是 Mock：

| 验证面 | 结果 |
| --- | --- |
| Python 单元/接口测试 | 55 项全通过，`ruff check` 无问题 |
| Go 门禁 | `gofmt -l` 无输出、`go vet ./...` exit 0、`go test ./... -count=1 -p 1` 全绿 |
| 真实 HTTP + MySQL 联调 | 26/26 检查通过（首版 / 幂等 / 新版本 / 鉴权 / 格式 / 编码 / 空文件 / 元数据 / 切片上限 / 体积上限） |
| 数据库落地 | `knowledge_document` 1 行（version=2、chunk_count=3、review_status=pending、visibility=public）、`knowledge_chunk` 5 行（v1 2 行 + v2 3 行，旧版本切片保留） |
| 边界 | 未做 Embedding/FAISS/BM25/Rerank/OCR/爬虫/Word/Excel；`knowledge_index_version` 本轮保持 0 行（Step 3 才建索引） |

一句话：Sidecar 只做「文件 → 干净文本 → 切片 + Hash」，写库全部由 Go 在单事务内完成；Sidecar 不持有任何数据库凭据。

## 1. 范围与非目标

本轮实现：

1. 独立的 Python RAG Sidecar（FastAPI，单进程），只接受 `.txt` / `.md` / `.pdf`；
2. 解析、清洗、按 Unicode 字符数规则分块、内容 Hash；
3. Go 内部导入接口：按 `doc_key` 建公共文档、首版 version=1、内容不变不建新版本、内容变化 version+1、旧切片保留、审核态重置 `pending`、失败整体回滚；
4. 内部令牌鉴权（常量时间比较，未配置令牌 fail-closed）、请求体上限、稳定错误码；
5. pytest 与 Go 测试、真实联调与本报告。

明确不做（留给后续步骤或永久不做）：

- Embedding、FAISS、BM25、RRF、Rerank（Step 3 索引与检索）；
- 爬虫 / 批量下载 / 站点采集；
- OCR、扫描件识别；
- Word / Excel / HTML 等其它格式；
- 审核后台、检索接口、前端页面；
- Sidecar 直连 MySQL 或持有 DB 账号。

## 2. 架构与数据流

```
调用方（运维脚本 / 内部工具）
  │  multipart: file + 文档元数据，Header: X-Internal-Token
  ▼
Python RAG Sidecar（127.0.0.1:18082）
  │  parse（txt/md/pdf） → clean（NFC、零宽、NBSP、空白压缩、跨页页眉页脚）
  │  → chunk（按 heading_path/page_no 分组，700 字符 / 80 重叠）
  │  → sha256(clean_text)
  │  JSON: 元数据 + chunks[{chunkIndex, content, contentHash, tokenCount, headingPath, pageNo}]
  ▼
Go API（127.0.0.1:18081）  POST /internal/v1/knowledge/documents/import
  │  InternalAuth（crypto/subtle 常量时间比较） → BodyLimit(32MB) → 参数校验
  │  单事务：定位 doc_key → 比 content_hash → 建文档/升版本 → 写切片 → 重置审核态
  ▼
MySQL（knowledge_document / knowledge_chunk）
```

信任边界：

- 令牌只放在请求头，两边都不落日志、不回显、不写进异常文本；
- `visibility` / `owner_user_id` / `owner_scope` / 审核字段由 Go 强制，Sidecar 传不进来；
- Sidecar 只接收上传文件字节，不按路径读服务器文件，不执行文档里的脚本/宏；
- 响应里不返回服务器绝对路径。

## 3. 交付物

Python（`rag/`，`.venv` 内 Python 3.12.10）：

| 文件 | 职责 |
| --- | --- |
| `app/main.py` | FastAPI 应用装配、Settings 与 Go 客户端注入 |
| `app/api/routes.py` | `/health`（无鉴权）、`/internal/v1/documents/{parse,chunk,process}` |
| `app/config.py` | 环境变量配置与取值区间校验（字符数/体积/切片数） |
| `app/parsers/{text,markdown,pdf}.py` | 三种格式解析，保留标题层级与 PDF 页码 |
| `app/cleaners/cleaner.py` | 清洗规则与跨页页眉页脚删除 |
| `app/chunkers/chunker.py` | 规则分块（句末标点优先 → 次级标点 → 硬切） |
| `app/services/pipeline.py` | 元数据校验、analyze、process 编排 |
| `app/clients/go_client.py` | 调用 Go 内部接口，错误映射为 `PERSIST_FAILED` |
| `app/utils/{errors,hashing}.py` | 稳定错误码与 SHA-256 |
| `tests/` | 55 个用例（解析/清洗/分块/流水线/HTTP/Go 客户端） |

Go（`backend/`，新增文件，未改既有业务语义）：

| 文件 | 职责 |
| --- | --- |
| `internal/router/v1_internal.go` | 注册 `/internal/v1/knowledge`，挂 InternalAuth + BodyLimit |
| `internal/handler/knowledge_internal_handler.go` | `ImportDocument`、`DocumentStatus` |
| `internal/service/knowledge_import_service.go` | 校验、事务、版本推进、错误归一 |
| `internal/repository/knowledge_repo.go` | Step 1 已有，本轮复用（未新增方法） |
| `internal/dto/{request,response}/knowledge_internal.go` | 内部接口出入参 |
| `internal/middleware/{internal_auth,body_limit}.go` | 令牌校验、请求体上限 |
| `internal/config/config.go` | `AIH_INTERNAL_TOKEN` → `internal.token` |
| `internal/bootstrap/app.go`、`internal/router/router.go` | 装配与路由挂载 |

## 4. 接口契约

Sidecar（除 `GET /health` 外都要 `X-Internal-Token`）：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 状态、版本、Python 版本 |
| POST | `/internal/v1/documents/parse` | 只解析+清洗，返回预览与原文 Hash |
| POST | `/internal/v1/documents/chunk` | 解析+清洗+分块，返回前 10 片预览 |
| POST | `/internal/v1/documents/process` | 完整流水线并调用 Go 持久化 |

`/process` 表单字段：`file`、`doc_key`、`title`、`category`、`source_name`、`source_url`、`publisher`、`license`、`language`（默认 `zh-CN`）、`published_at`（可选，`YYYY-MM-DD`）。

Go 内部接口（前缀 `/internal/v1/knowledge`，不挂 JWT，不在 `/api/v1` 命名空间）：

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/documents/import` | 幂等导入；响应 `{code:0, data:{documentId, docKey, version, createdNewVersion, chunkCount, contentHash, ...}}` |
| GET | `/documents/status?doc_key=` | 查询当前版本、切片数、审核态、可见性 |

稳定错误码（Sidecar）：

| 码 | HTTP | 触发 |
| --- | --- | --- |
| `AUTH_FAILED` | 401 | 未带令牌 / 令牌错误 / 服务端未配置令牌 |
| `INVALID_PARAM` | 400 | 元数据非法、`doc_key` 不合规、`published_at` 非日期、切片数超上限 |
| `FILE_TOO_LARGE` | 413 | 超过 `RAG_MAX_FILE_BYTES`（默认 10MB） |
| `UNSUPPORTED_FORMAT` | 415 | 非 `.txt/.md/.pdf` |
| `EMPTY_FILE` / `INVALID_TEXT_ENCODING` / `PDF_PARSE_FAILED` / `PDF_NO_TEXT` / `NO_CONTENT` | 422 | 内容不可用 |
| `PERSIST_FAILED` | 502 | Go 不可达、令牌被拒、响应非 JSON、`code!=0` |
| `INTERNAL_ERROR` | 500 | 未预期异常 |

Go 侧沿用 `errcode` 体系：未鉴权 → 401（`ErrUnauthorized`），参数错误 → 400（`ErrInvalidParam`），写入失败 → 502（`ErrPersistence` 类语义）。

### 4.1 Go 导入接口请求体（真实字段）

`POST /internal/v1/knowledge/documents/import`，`Content-Type: application/json`，`X-Internal-Token: <内部令牌>`：

```json
{
  "docKey": "it-hypertension-2026",
  "title": "高血压防治科普知识",
  "category": "chronic_disease",
  "sourceType": "md",
  "sourceName": "示例来源",
  "sourceUrl": "https://example.org/doc",
  "publisher": "示例出版社",
  "publishedAt": "2026-01-01",
  "fetchedAt": "2026-11-22T05:00:00Z",
  "license": "CC-BY-4.0",
  "language": "zh-CN",
  "contentHash": "<清洗后正文 sha256 hex>",
  "chunks": [
    {
      "chunkIndex": 0,
      "content": "……",
      "contentHash": "<该片 sha256 hex>",
      "tokenCount": 612,
      "headingPath": "高血压防治科普 > 一、什么是高血压",
      "pageNo": null,
      "metadata": null
    }
  ]
}
```

- 必填（`binding:"required"`）：`docKey`、`title`、`category`、`sourceType`、`contentHash`、`chunks`；其余指针字段可缺省。
- 请求体**没有** `visibility` / `ownerUserId` / `status` / `reviewStatus` 字段——这是故意的：服务端写死 public + pending，私有文档与未审核内容不可能从这里进公共索引。
- 响应外层是 `{"code":0,"message":"ok","data":{…}}`，`data` 为 `knowledge_internal.go`（response）里的 `KnowledgeImportResult`：`documentId`（JSON 中为字符串）、`docKey`、`version`、`createdNewVersion`、`chunkCount`、`contentHash`、`status`、`reviewStatus`、`updatedAt`。
- `GET /documents/status?doc_key=` 返回 `documentId/docKey/title/version/chunkCount/contentHash/status/reviewStatus/visibility/updatedAt`。

直接打 Go 接口（绕过 Sidecar）：

```powershell
curl.exe -s -X POST http://127.0.0.1:18081/internal/v1/knowledge/documents/import `
  -H "Content-Type: application/json" -H "X-Internal-Token: <内部令牌>" `
  --data-binary "@payload.json"
```

## 5. 关键实现决策

1. **长度单位是 Unicode 字符数**，不是字节、不是 token：`max_chars=700`、`overlap=80`，`token_count` 写的就是字符数，响应显式标 `tokenCountMethod=chars-estimate`，避免把估算当精确 tokenizer 结果。
2. **分块不跨语义边界乱切**：按 `(heading_path, page_no)` 分组，先在句末标点切，再退到次级标点，最后才硬切；重叠只发生在同一分组内。
3. **Hash 语义分层**：`rawContentHash`（原始文本）用于排查，`cleanContentHash` / `documentContentHash`（清洗后文本）才决定是否新建版本——只改页眉页码不产生新版本。
4. **版本推进在 Go 单事务内**：定位 `doc_key`（`uk_knowledge_document_key_owner` 保证 public 命名空间唯一）→ 比对 `content_hash` → 相同则直接返回当前版本（`createdNewVersion=false`，不写切片）→ 不同则 `version+1`、写新版本切片、旧版本切片保留、`review_status` 重置 `pending`；任何一步失败整体回滚，不会出现「版本加了但切片没写」。
5. **Sidecar 不用事务、不碰库**：所有写库语义只有一处实现（Go），Python 只负责把「元数据 + 当前内容切片 + 清洗后 Hash」交出去，避免两边规则漂移。
6. **鉴权 fail-closed**：Sidecar 与 Go 在「令牌未配置」时都拒绝服务，而不是匿名放行；比较用 `hmac.compare_digest` / `crypto/subtle.ConstantTimeCompare`，不做长度外泄的短路比较。
7. **先判大小再解析**：`_read_upload` 只读 `limit+1` 字节就判超限，避免超大文件把进程内存打满；Go 侧再用 `BodyLimit(32MB)` 与 `MaxBytesReader` 兜第二层。
8. **公共库字段由 Go 强制**：`visibility=public`、`owner_user_id=NULL`、`status=draft`、`review_status=pending`，Sidecar 没有字段能覆盖它们。

### 5.1 版本事务执行路径（对应代码）

`ImportPublicDocument` 在 `backend/internal/service/knowledge_import_service.go:71-106`，整体包在一个 `s.repo.WithTx(...)` 里：

1. **先校验再进事务**：`validateImport`（:248 起）校验 `doc_key` 正则、`title` 必填且 ≤255 字符、`published_at` 日期、切片与 `tokenCount` 合法性，失败直接返回 `ErrKnowledgeImportInvalid`（400），不占事务。
2. **行锁定位**：`tx.GetPublicDocumentByKeyForUpdate(ctx, v.req.DocKey)`（:78）按 `doc_key` + `visibility=public` + `owner_user_id IS NULL` 查询并 `FOR UPDATE`，同一 `doc_key` 的并发导入在此串行化。
3. **不存在 → 建首版**（`createPublicDocument`，:134-165）：`Version=1`、`ChunkCount=len(chunks)`、`Status=draft`、`ReviewStatus=pending`、`Visibility=public`、`OwnerUserID=nil`，先 `CreateDocument` 再 `CreateChunks`。
4. **存在且 `doc.ContentHash == req.ContentHash`**（:90-99）：只 `applyMetadata`（:219-232）同步标题/来源/发布方/许可等，**不动** version、chunk_count、切片与审核态，仅刷新 `UpdatedAt`，返回 `createdNewVersion=false`。
5. **存在且 Hash 不同 → 升版本**（`advanceDocumentVersion`，:167-198）：`newVersion = doc.Version + 1` → 先 `CreateChunks` 写新版本切片（旧版本切片一行不删）→ 再更新文档 `ContentHash`/`Version`/`ChunkCount`，并强制 `Status=draft`、`ReviewStatus=pending`、`ReviewedBy=nil`、`ReviewedAt=nil`（:188-191，防止旧审核状态被继承）→ 返回 `createdNewVersion=true`。
6. **失败语义**：`WithTx` 内任一步报错即整体回滚，文档行与切片行都不落库；外层 `normalizeImportError`（:103）把 repository sentinel（唯一键冲突等）归一成 400/502 稳定错误码，不把 GORM/SQL 原文回给 Sidecar。

顺序细节：新版本是**先插切片、后更新文档行**。如果反过来，事务内并发读者会看到「版本已加、切片还没到」的中间态；先插切片则任何时刻 `document.version` 指向的切片集都是完整的。

## 6. 真实 HTTP + MySQL 联调

环境：

- MySQL 8.0.45 @127.0.0.1:3306；Redis 6379（API 缓存用）。
- 一次性库 `ai_health_rag_step2_test`：`DROP` 后重建，再用 `cmd/migrate` 执行 `000001→000005`，结果 `version=5 dirty=false`。
- Go API：`127.0.0.1:18081`（`.tmp/it-go-config.yaml`，仅改 `server.addr`），`AIH_INTERNAL_TOKEN` 由环境注入。
- Sidecar：`127.0.0.1:18082`，`RAG_GO_BASE_URL=http://127.0.0.1:18081`，令牌与 Go 相同。
- 两个进程都只绑定回环地址；令牌只存在进程环境变量里，未写入仓库、未写入本报告。

### 6.1 联调实际使用的 DSN 与一次性凭据

三个用途、三个独立库（均以 `_test` 结尾，测试 helper 强制校验）：

| 用途 | DSN |
| --- | --- |
| 正式迁移（`cmd/migrate`） | `mysql://root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step2_test?multiStatements=true` |
| Go API 运行时（`AIH_MYSQL_DSN`） | `root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step2_test?charset=utf8mb4&parseTime=True&loc=UTC` |
| Go 测试（`AIH_TEST_MYSQL_DSN`） | `root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step2_go_test?charset=utf8mb4&parseTime=true` |

> 凭据脱敏（2026-11-22 收尾核查时修订）：原文本记录了联调用的 JWT 密钥、内部令牌与本地库口令，已全部替换为占位符；真实值只存在于本地 `.tmp/it-go-config.yaml` 与进程环境变量，联调结束即失效。生产部署必须换成独立随机令牌与独立口令。

踩坑：第一次把测试库起名为 `ai_health_rag_step2_gotest`，被 helper 直接拒绝（「测试库名必须以 _test 结尾」），改为 `ai_health_rag_step2_go_test` 才通过。

联调脚本（一次性，放在 gitignore 的 `.tmp/`）：`backend/.tmp` 外的 `.tmp/it_step2.py` 用 httpx 打真实 HTTP；`.tmp/verify.sql` 直接查库核对。

结果：**26/26 通过**。

| # | 场景 | 期望 | 实测 |
| --- | --- | --- | --- |
| 1 | `GET /health` | 200，`python=3.12.10` | 通过 |
| 2 | `/process` 无令牌 | 401 `AUTH_FAILED` | 通过 |
| 3 | `/process` 错误令牌 | 401 `AUTH_FAILED` | 通过 |
| 4 | `.docx` 上传 | 415 `UNSUPPORTED_FORMAT` | 通过（`detail: extension='.docx'`） |
| 5 | 空文件 | 422 `EMPTY_FILE` | 通过 |
| 6 | GBK 字节 | 422 `INVALID_TEXT_ENCODING` | 通过（`utf8 decode failed at byte 0`） |
| 7 | 非法 `doc_key` | 400 `INVALID_PARAM` | 通过 |
| 8 | 非法 `published_at` | 400 `INVALID_PARAM` | 通过 |
| 9 | 首版导入 Markdown | 200，`version=1`、`createdNewVersion=true`、2 片 | 通过，`documentHash=e3b6333a…` |
| 10 | 相同内容再次导入 | `version=1`、`createdNewVersion=false`、切片数不变、Hash 相同 | 通过 |
| 11 | 内容变化后导入 | `version=2`、`createdNewVersion=true`、3 片 | 通过，`documentHash=13bae3b2…` |
| 12 | Go `/documents/status` | 200 `code=0`，version=2、chunkCount=3 与 Sidecar 一致 | 通过 |
| 13 | Go 状态字段 | `reviewStatus=pending`、`visibility=public`、`status=draft` | 通过 |
| 14 | Go 状态无令牌 | 401 | 通过 |
| 15 | 切片数超上限（2598 > 2000） | 400 `INVALID_PARAM` | 通过 |
| 16 | 文件超限（10485761 > 10485760） | 413 `FILE_TOO_LARGE` | 通过 |

数据库核对（`--table` 输出摘录）：

```
knowledge_document: id=1, doc_key=it-hypertension-2026, version=2, chunk_count=3,
                    review_status=pending, visibility=public, status=draft,
                    source_type=md, content_hash=13bae3b23190…

knowledge_chunk:
  v1 idx0  612 字符  heading=高血压防治科普 > 一、什么是高血压
  v1 idx1   42 字符  heading=高血压防治科普 > 二、生活方式干预
  v2 idx0  612 字符  heading=高血压防治科普 > 一、什么是高血压
  v2 idx1   42 字符  heading=高血压防治科普 > 二、生活方式干预
  v2 idx2   71 字符  heading=高血压防治科普 > 四、随访复查
knowledge_index_version: 0 行
```

可以看出：`token_count` 与字符数完全一致（chars 估算语义）；v1 切片在 v2 之后仍然保留；相同内容在两版本里 Hash 相同（`1db987b9…`、`f533aa2c…`），说明重复段落没有被错误去重、也没有被重新切碎。

## 7. 测试与门禁

Python（`rag/`，venv `rag/.venv`）：

```powershell
cd rag
.\.venv\Scripts\python.exe -m pytest tests -q      # 55 passed, exit 0
.\.venv\Scripts\python.exe -m ruff check app tests  # All checks passed!
```

Go（`backend/`，一次性库 `ai_health_rag_step2_go_test`）：

```powershell
cd backend
$env:GOROOT='C:\Users\32951\go-toolchain\go'; $env:PATH="$env:GOROOT\bin;"+$env:PATH
$env:AIH_TEST_MYSQL_DSN='root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step2_go_test?charset=utf8mb4&parseTime=true'
gofmt -l ./internal ./cmd     # 无输出
go vet ./...                  # exit 0
go test ./... -count=1 -p 1   # 全绿
```

`go test` 结果（节选）：bootstrap 1.003s、config 0.716s、middleware 1.122s、entity 12.766s、optional 0.575s、response 0.888s、repository 12.242s、router 5.099s、seed 5.293s、service 33.015s，其余包无测试文件。

补充：`internal/model/entity/knowledge_migration_test.go` 验证 000005 的 down/up 往返；`internal/router/knowledge_internal_http_test.go` 覆盖内部接口 401/参数错误/请求体上限/成功路径；`internal/service/knowledge_import_service_test.go` 覆盖版本推进与回滚。

## 8. 已知限制

1. **没有索引**：`knowledge_index_version` 仍然 0 行，检索能力要等 Step 3（Embedding/FAISS/BM25/RRF）。
2. **PDF 只在单元测试里验证**（`pypdf` 生成的真实 PDF、加密、无文本页面），HTTP 联调用的是 Markdown；没有做 OCR。
3. **`token_count` 是字符数估算**，不能当 tokenizer 计数用于成本核算。
4. **单文件单请求**：没有批量导入、没有断点续传、没有并发控制；同一 `doc_key` 并发导入靠数据库唯一索引兜底，后到的会因版本冲突失败而非合并。
5. **文件整块读入内存**（上限 10MB），这是当前规模的取舍；再大应改为流式解析。
6. **没有审核流**：导入即 `review_status=pending`、`status=draft`，进入检索需要后续审核动作与索引构建。
7. **未做限流**：Sidecar 只有令牌鉴权与体积上限，内网部署前提；外网暴露前必须加限流与来源限制。

## 9. 复现步骤

```powershell
# 1) 一次性库 + 正式迁移
$env:PATH += ';C:\Program Files\MySQL\MySQL Server 8.0\bin'
mysql -h 127.0.0.1 -P 3306 -u root -p -e "DROP DATABASE IF EXISTS ai_health_rag_step2_test; CREATE DATABASE ai_health_rag_step2_test CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;"
cd D:\GoLand_workspace\Projects\ai_health\backend
go run ./cmd/migrate -path ./migrations -database "mysql://root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step2_test?multiStatements=true"
# 期望：migrate done, version=5 dirty=false

# 2) Go API（终端 A）
$env:AIH_MYSQL_DSN='root:<password>@tcp(127.0.0.1:3306)/ai_health_rag_step2_test?charset=utf8mb4&parseTime=True&loc=UTC'
$env:AIH_JWT_SECRET='<32 字节以上随机串>'
$env:AIH_INTERNAL_TOKEN='<内部令牌>'
go run ./cmd/api -config .tmp/it-go-config.yaml     # server.addr=127.0.0.1:18081

# 3) Sidecar（终端 B）
cd ..\rag
$env:RAG_INTERNAL_TOKEN='<同一内部令牌>'
$env:RAG_GO_BASE_URL='http://127.0.0.1:18081'
.\.venv\Scripts\python.exe -m uvicorn app.main:app --host 127.0.0.1 --port 18082

# 4) 联调（终端 C）
curl.exe -s http://127.0.0.1:18082/health
curl.exe -s -X POST http://127.0.0.1:18082/internal/v1/documents/process \
  -H "X-Internal-Token: <内部令牌>" \
  -F "file=@sample.md" -F "doc_key=it-hypertension-2026" -F "title=高血压防治科普知识" \
  -F "category=chronic_disease" -F "source_name=示例来源" -F "source_url=https://example.org/doc" \
  -F "publisher=示例出版社" -F "license=CC-BY-4.0" -F "language=zh-CN"
```

## 10. 验证边界

- **未 commit**：工作区保持 Step 1 台账提交后的状态，本轮的 Python 与 Go 新文件均为未跟踪/已修改，等人工确认后再提交。
- **未触碰生产与既有测试库**：没有连接或写入 `ai_health`、`ai_health_dev`、`ai_health_test`、`ai_health_kb_step1_test`；只用了两个一次性库 `ai_health_rag_step2_test`（联调）与 `ai_health_rag_step2_go_test`（Go 测试）。
- **未 Seed**、未改 `ai_health_dev` 的表结构、未执行 Step 3 的任何工作。
- 联调产物（脚本、SQL、二进制、临时配置）都在 `.gitignore` 忽略的 `.tmp/` 下，不进仓库。

## 附录 A：代码定位速查

| 关注点 | 位置 |
| --- | --- |
| 导入入口与事务边界 | `backend/internal/service/knowledge_import_service.go:71-106` |
| 首版创建 | `backend/internal/service/knowledge_import_service.go:134-165` |
| 版本推进 | `backend/internal/service/knowledge_import_service.go:167-198` |
| 元数据同步（幂等路径） | `backend/internal/service/knowledge_import_service.go:219-232` |
| 请求/响应 DTO | `backend/internal/dto/request/knowledge_internal.go`、`backend/internal/dto/response/knowledge_internal.go` |
| 路由与中间件挂载 | `backend/internal/router/v1_internal.go:12-20`（`prefixInternalKnowledge` 见 `router.go:68`） |
| 令牌校验 | `backend/internal/middleware/internal_auth.go` |
| 请求体上限 | `backend/internal/middleware/body_limit.go` |
| Sidecar 路由与鉴权 | `rag/app/api/routes.py`（`require_internal_token`） |
| Sidecar 配置与校验 | `rag/app/config.py`（`Settings`） |
| 分块实现 | `rag/app/chunkers/chunker.py` |