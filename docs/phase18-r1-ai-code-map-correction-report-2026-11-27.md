# PHASE 18-R1 报告 — AI-CODE-MAP 最终事实校准与归档

- 执行者：DSH（lead）
- 执行时间：2026-11-27 19:42–19:45（Asia/Shanghai）
- 基线分支 / HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`
- Canonical Prompt：用户提供的 `PHASE 18-R1 — AI-CODE-MAP 最终事实校准与归档`
- 授权状态：用户已通过交互确认批准执行；本阶段仅修改地图并新增本报告。
- **阶段结论：PASS**

## 1. 阶段结论

PHASE 18-R1 的 R1–R4 四项修正均已完成，且每项均有源码行号或历史报告行号支持：

| 项 | 修正内容 | 结论 |
|---|---|---|
| R1 | RAG 端点数量由“9 个”修正为“10 个”，明确含 `/health` 与 `GET /internal/v1/rerank/status` | PASS |
| R2 | 将 Rerank 的“配置默认启用 / Go 调用路径 / 模型加载 / 当前部署执行”分层表述，不再暗示已运行 | PASS |
| R3 | Docker Engine 改为“最近一次已知证据为 BLOCKED；本阶段未重探，当前实时可达性 UNKNOWN” | PASS |
| R4 | 区分 Compose 计划使用的 Redis 7 与 PHASE 13 开发主机观测的 Redis 8.4.0 | PASS |

本阶段只改文档，不构成源码验收、构建验收或运行时验收。PHASE 18 的代码地图主体结论保持不变；PHASE 16 relevance gate、PHASE 8E 构建通道仍为 BLOCKED，未因本阶段恢复。

## 2. 执行时间与方式

- 开始事实核验：2026-11-27 19:42（Asia/Shanghai）。
- 先读地图与定向证据，再做 8 处文本替换，最后写本报告并复核 Git。
- 未运行任何服务、测试、构建或 Docker/Redis/RAG 命令；仅使用只读文件读取、grep、Git 只读查询。

## 3. 修改文件及修改摘要

| 文件 | 性质 | 修改摘要 |
|---|---|---|
| `docs/AI-CODE-MAP.md` | 修改既有 untracked 文档 | 8 处替换，覆盖 R1–R4；563 行 / 38,422 字节 → 568 行 / 40,282 字节；SHA-256 `47E8B0DAC5143C3D78345121962BC67110E5E6FAE042599083817D3A4BA0A181` → `84D5F4D1C453E57763771C752C581562BCD2830E4B32C092CCE6A0F35F64E29B` |
| `docs/phase18-r1-ai-code-map-correction-report-2026-11-27.md` | 新增 | 本报告 |

执行前已用 glob 确认本报告目标路径不存在，故为新建，不存在覆盖未知内容；地图为既有 untracked 文件，仅做定点替换。

未修改：源代码、测试、Dockerfile、Docker Compose、Redis/MySQL 配置、Migration/Seed、其他业务文档、历史阶段报告、`AGENTS.md`、`docs/README.md`。地图仍为 untracked，Git 只显示 `??`；其内容变化以字节数、行数和 SHA-256 记录。

## 4. R1–R4 逐项核验

### 4.1 R1：RAG 端点数量

`rag/app/api/routes.py` 实际有 10 个路由装饰器，逐项如下：

| # | 方法与路径 | 行号 |
|---|---|---|
| 1 | `GET /health` | 88 |
| 2 | `POST /internal/v1/documents/parse` | 110 |
| 3 | `POST /internal/v1/documents/chunk` | 134 |
| 4 | `POST /internal/v1/documents/process` | 174 |
| 5 | `POST /internal/v1/index/build` | 216 |
| 6 | `POST /internal/v1/retrieval/vector` | 228 |
| 7 | `POST /internal/v1/retrieval/hybrid` | 243 |
| 8 | `POST /internal/v1/retrieval/bm25` | 261 |
| 9 | `POST /internal/v1/retrieval/rerank` | 276 |
| 10 | `GET /internal/v1/rerank/status` | 298 |

统计口径：10 个 = `/health` 1 个 + `/internal/v1/*` 9 个；9 个内部端点中包含 `GET /internal/v1/rerank/status`。地图第 8 节标题已改为“10 个端点（含 `/health` 与 `GET /internal/v1/rerank/status`）”，并在清单后补了统计口径；状态矩阵同步改为“Python 10 端点（含 health 与 rerank/status）”。

状态：`VERIFIED_STATIC`。

### 4.2 R2：Rerank 配置与运行状态

核验结果必须分层：

| 层次 | 证据 | 状态 |
|---|---|---|
| Python 配置默认启用 | `rag/app/config.py:92` `rerank_enabled: bool = True`；`:204` 环境默认值 `True`；`:104` `rerank_preload: bool = False` | `VERIFIED_STATIC` |
| Python 懒加载/失败降级路径存在 | `rag/app/main.py:51-54`；`rag/app/rerank/service.py:65,115-140`；首次调用才加载，失败置 `failed` 并返回 503；`:144-198` 为推理与校验 | `VERIFIED_STATIC` |
| Go 调用路径存在 | `backend/internal/rag/client.go:185-197` 调用 `POST /internal/v1/retrieval/rerank` | `VERIFIED_STATIC` |
| Go 未显式配置时默认关闭 | `backend/internal/config/config.go:328-333` 未配置返回 false；`:343-346` 默认 false；`bootstrap/app.go:70` 注入 | `VERIFIED_STATIC` |
| 检索服务按开关分支 | `knowledge_retrieval_service.go:179-189` 关闭时只走 hybrid+RRF；`:218` 开启才调用 Rerank；`:222-225` 失败降级回 RRF | `VERIFIED_STATIC` |
| 模型已下载且可加载 | 未启动 RAG、未下载模型、未运行 Python 测试 | `NOT_VERIFIED` |
| 当前部署实际启用并成功执行 | Compose 无 RAG 服务；未读取 `configs/config.yaml`；无运行证据 | `UNKNOWN` |

地图第 8 节配置条目已注明：`rerank_enabled=True` 仅是 Python 配置默认值，不等于模型已加载或已运行；并新增“Rerank 状态口径（PHASE 18-R1）”三条，明确不得标 `VERIFIED_RUNTIME`。

### 4.3 R3：Docker Engine 证据时效

历史证据来自 `docs/phase13-env-unblock-u2-report-2026-11-27.md`：

- `:3` 执行日期为 2026-11-27。
- `:33` 记录该次探测从 18:05 起，命令为只读 `docker version/context ls/info/images/ps -a/volume ls/network ls/image inspect`。
- `:64` 错误原文：`permission denied while trying to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine`，RC=1。
- `:70` 结论：CLI 可用，但 Engine 无法连接；`:73` 明确未切换 context、未设置 `DOCKER_HOST`、未重启或提权。

地图第 1 节、构建部署节和状态矩阵均已改为：最近一次已知证据为 `BLOCKED`（PHASE 13 U2，2026-11-27 18:05 起），PHASE 18-R1 未重新探测，当前实时可达性 `UNKNOWN`。没有把历史错误改写成当前已重验状态，也没有连接 Docker Engine 刷新状态。

状态：历史探测 `BLOCKED`；当前实时可达性 `UNKNOWN`；本阶段未重探 `NOT_VERIFIED`。

### 4.4 R4：Redis 版本口径

| 口径 | 证据 | 结论 |
|---|---|---|
| Compose 计划部署版本 | `deploy/docker-compose.yml:29-30`：`redis:` / `image: redis:7-alpine` | 计划使用 Redis 7 |
| PHASE 13 开发主机观测版本 | `docs/phase13-env-prep-r2-report-2026-11-27.md:241`：“版本 | Redis 8.4.0”；`docs/phase13-isolation-prep-report-2026-11-27.md:60` 同记 8.4.0 | 历史只读观测为 Redis 8.4.0 |
| 当前实际部署版本 | 未连接 Redis；无当前运行证据 | `UNKNOWN` |

地图项目总览已写明两种口径及其环境差异，并注明“不代表当前实际部署版本；当前部署版本 `UNKNOWN`”；Mermaid 标签同步改为“Redis / Compose 7 / 开发机 8.4”。

状态：Compose 定义 `VERIFIED_STATIC`；开发主机历史观测 `VERIFIED_STATIC`（历史证据）；当前实际版本 `UNKNOWN`。

## 5. 每项证据路径与状态汇总

| 项 | 主要证据 | 状态 |
|---|---|---|
| R1 | `rag/app/api/routes.py:88,110,134,174,216,228,243,261,276,298` | `VERIFIED_STATIC` |
| R2 | `rag/app/config.py:92,104,204`；`rag/app/main.py:51-54`；`rag/app/rerank/service.py:65,115-140,144-198`；`backend/internal/config/config.go:328-333,343-346`；`backend/internal/bootstrap/app.go:70`；`backend/internal/service/knowledge_retrieval_service.go:179-189,218,222-225`；`backend/internal/rag/client.go:185-197` | 静态 `VERIFIED_STATIC`；运行时 `NOT_VERIFIED`/`UNKNOWN` |
| R3 | `docs/phase13-env-unblock-u2-report-2026-11-27.md:3,33,64,70,73` | 历史 `BLOCKED`；当前 `UNKNOWN` |
| R4 | `deploy/docker-compose.yml:29-30`；`docs/phase13-env-prep-r2-report-2026-11-27.md:241`；`docs/phase13-isolation-prep-report-2026-11-27.md:60` | Compose/历史观测 `VERIFIED_STATIC`；当前 `UNKNOWN` |

## 6. 读取文件范围及扩展原因

只读范围：

- T0：会话注入的 `AGENTS.md` 规则；`docs/AI-CODE-MAP.md`。
- R1：`rag/app/api/routes.py`。
- R2：`rag/app/config.py`、`rag/app/main.py`、`rag/app/rerank/service.py`、`rag/app/rerank/model.py`；Go 侧 `backend/internal/config/config.go`、`backend/internal/bootstrap/app.go`、`backend/internal/service/knowledge_retrieval_service.go`、`backend/internal/rag/client.go`。
- R3：`docs/phase13-env-unblock-u2-report-2026-11-27.md`。
- R4：`deploy/docker-compose.yml`、`docs/phase13-env-prep-r2-report-2026-11-27.md`、`docs/phase13-isolation-prep-report-2026-11-27.md`。

扩展原因：R2 需要确认 Go 默认值、注入点和检索分支，故沿调用链读取 config → bootstrap → service → client；R4 需要核对历史观测，故读取 PHASE 13 两份报告。未读取 T4 目录、`.env`、密钥、证书、健康数据或无关业务数据。未读取 `configs/config.yaml`，因此该部署配置是否开启 Rerank 标为 `UNKNOWN`。

## 7. 未验证事项

- Docker Engine 当前是否可达、当前镜像/容器/卷清单：未重探，`UNKNOWN`。
- Redis 当前实际运行版本、端口、认证状态：未连接，`UNKNOWN`。
- RAG Sidecar 是否启动、10 个端点是否可达：未启动，`NOT_VERIFIED`。
- `bge-reranker-base` 是否已下载、能否加载、加载后状态是否 `ready`：`NOT_VERIFIED`。
- Go 部署配置是否显式启用 Rerank：未读 `configs/config.yaml`，`UNKNOWN`。
- 任何 Python/Go 测试、真实检索、真实 DeepSeek 调用：未执行，`NOT_VERIFIED`。
- 本阶段没有取得任何 `VERIFIED_RUNTIME` 证据。

## 8. Git HEAD 前后对比

| 项 | 执行前 | 执行后 |
|---|---|---|
| 分支 | `main` | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` | `ef7859d655683f63aad939193440bad2ac6e6aa4` |

HEAD 未改变；未执行 `git add/commit/reset/restore/clean/stash/rebase/checkout` 等写操作。

## 9. 工作区状态前后对比

| 视图 | 执行前 | 执行后 |
|---|---|---|
| `git status --short` | 212 项 = 54 modified + 158 untracked | 213 项 = 54 modified + 159 untracked |
| `git status --short -uall` | 7,094 项 = 54 modified + 7,040 untracked | 7,095 项 = 54 modified + 7,041 untracked |

变化仅两项：

- `?? docs/AI-CODE-MAP.md`（原有 untracked，本阶段内容更新）
- `?? docs/phase18-r1-ai-code-map-correction-report-2026-11-27.md`（本报告新增）

原有 54 项 modified 与其余 158 项 untracked 均保留；`docs/README.md` 与 `docs/phase18-ai-code-map-report-2026-11-27.md` 未被本阶段修改。

## 10. 未执行的测试、构建、服务和环境操作

本阶段未执行：

- 任何 Go/Node/Python 测试或构建；
- `go build`、`go test`、`npm run build`、Python 测试；
- 任何 Docker 命令（含 version/info/images/ps/run/create/exec/pull/build/compose）；
- WSL 操作；
- 启动或连接 MySQL、Redis、RAG Sidecar、DeepSeek；
- 网络请求、模型下载；
- Migration、Seed、SQL；
- 源码、测试、配置、Dockerfile、Compose、Migration 修改；
- 删除、清理、移动任何缓存、临时目录、旧二进制或 untracked 文件；
- Git 写操作；
- PHASE 19。

## 11. PHASE 18 最终状态与剩余限制

- PHASE 18 代码地图已建立，PHASE 18-R1 已完成 R1–R4 事实校准；地图可作为后续默认阅读入口。
- 本次校准只修正事实与表述，不改变任何业务代码、配置或冻结决策。
- 剩余限制：PHASE 16 relevance gate 仍 `BLOCKED`；PHASE 8E Linux 构建通道仍 `BLOCKED`；Docker Engine 当前可达性 `UNKNOWN`；RAG 部署/容器联通与 Rerank 运行时 `NOT_VERIFIED`；Redis 当前实际部署版本 `UNKNOWN`。
- 本阶段到此停止，不进入 PHASE 19。
