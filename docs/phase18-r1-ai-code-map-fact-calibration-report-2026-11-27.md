# PHASE 18-R1 — AI-CODE-MAP 事实校准与证据时效修订报告

- 日期：2026-11-27（Asia/Shanghai）
- 执行者：DSH
- 任务来源：用户于 2026-11-27 下发的修订版 PHASE 18-R1 任务书（本会话）
- 阶段结论：**PASS**
- 性质：文档事实校准与证据时效修订；不是 RAG、Docker、Redis 或业务功能的运行时验收
- 授权依据：用户在本会话已明确批准 PHASE 18-R1，随后直接下发修订版任务书；本阶段只执行该任务书第 5 节允许的文档修改与报告新增

## A. 阶段结论

本阶段按修订版任务书完成四项事实核对，并只修改 `docs/AI-CODE-MAP.md` 中与四项事实直接相关的段落，新增本报告。四项结论如下：

| 项目 | 结论 | 证据状态 |
| --- | --- | --- |
| R1 RAG Python 端点数量 | 实际为 **10 个路由**（`/health` 1 个 + `/internal/v1/*` 9 个）；原“9 个”口径错误，旧版 R1 已修正，本修订复核并用逐路由表固定 | `VERIFIED_STATIC` |
| R2 RAG rerank 状态 | Python 默认启用且实现存在；Go 静态接线存在；仓库 `backend/configs/config.yaml:60` 显式 `rerank_enabled: false`；按该配置普通问答不触发 rerank；实际进程环境、模型可用性与运行结果未验证 | 配置/实现/接线 `VERIFIED_STATIC`；运行时 `NOT_VERIFIED` |
| R3 Docker Engine 证据时效 | 最近可核验证据仍为 `BLOCKED`（PHASE 13 U2，2026-11-27 18:05 起 named pipe 权限拒绝）；本阶段未执行 Docker 命令，当前会话状态 `UNKNOWN`；PHASE 8E 保持 `BLOCKED` | CLI/历史证据 `VERIFIED_STATIC`；当前状态 `UNKNOWN` |
| R4 Redis 版本口径 | Compose 计划版本为 `redis:7-alpine`；PHASE 13（2026-11-27）开发主机（非 Compose 容器）观测为 Redis 8.4.0；当前实际部署版本 `UNKNOWN` | 文件声明 `VERIFIED_STATIC`；历史观测为历史证据；当前部署 `UNKNOWN` |

**PASS 的含义**：四项事实已按可取得的原始证据核实，地图中的相关描述已消除歧义，静态、历史与运行时证据已分开标注。PASS 不等于 RAG Sidecar 已运行、rerank 模型已可用、Docker Engine 已恢复或 Redis 部署版本已确认。

## B. 四项核对结果

### B.1 R1：RAG Python API 端点数量

#### 原地图描述

- PHASE 18 初版地图按“9 个端点”统计；旧版 R1 报告已记录“由 9 个修正为 10 个”（`docs/phase18-r1-ai-code-map-correction-report-2026-11-27.md:16`）。
- 本修订开始时，地图第 8 节已写“10 个端点（含 `/health` 与 `GET /internal/v1/rerank/status`）”，但清单按组列出，未逐项给出 HTTP 方法、token 要求和处理函数；统计口径为“10 个路由装饰器”。

#### 实际证据

以 `rag/app/api/routes.py` 的实际装饰器与处理函数为准：

- 模块 docstring（`routes.py:3`）明确：除 `/health` 外全部要求 `X-Internal-Token`，使用常量时间比较，缺失令牌 fail-closed。
- `require_internal_token` 定义于 `routes.py:65-75`；即使未配置期望 token 也拒绝。
- 逐个路由如下：

| 方法 | 路径 | 需要 `X-Internal-Token` | 处理函数（定义行） |
| --- | --- | --- | --- |
| GET | `/health` | 否 | `health`（`routes.py:89`） |
| POST | `/internal/v1/documents/parse` | 是 | `parse_endpoint`（`routes.py:115`） |
| POST | `/internal/v1/documents/chunk` | 是 | `chunk_endpoint`（`routes.py:139`） |
| POST | `/internal/v1/documents/process` | 是 | `process_endpoint`（`routes.py:179`） |
| POST | `/internal/v1/index/build` | 是 | `build_index_endpoint`（`routes.py:221`） |
| POST | `/internal/v1/retrieval/vector` | 是 | `vector_search_endpoint`（`routes.py:233`） |
| POST | `/internal/v1/retrieval/hybrid` | 是 | `hybrid_search_endpoint`（`routes.py:248`） |
| POST | `/internal/v1/retrieval/bm25` | 是 | `bm25_search_endpoint`（`routes.py:266`） |
| POST | `/internal/v1/retrieval/rerank` | 是 | `rerank_endpoint`（`routes.py:281`） |
| GET | `/internal/v1/rerank/status` | 是 | `rerank_status_endpoint`（`routes.py:303`） |

统计：**10 = 1 个无需 token 的 `/health` + 9 个 `/internal/v1/*`**。9 个内部端点全部带 `dependencies=[Depends(require_internal_token)]`。

#### 差异与修订

- “9 个端点”是把总数与内部端点数混用导致的错误；实际总数是 10。
- 当前地图的数量已正确，但清单不够可核验；本修订把分组清单替换为逐路由表，固定方法、路径、token 与处理函数行号，见 `docs/AI-CODE-MAP.md:339-354`。
- 同时修正 Go 客户端说明：`backend/internal/rag/client.go` 只实现 `Hybrid`（:172）、`Rerank`（:185）、`Status`（:200）；生产检索链使用 `Hybrid`，启用 rerank 时使用 `Rerank`；`Status` 仅见 `client_test.go:264`，未发现生产调用点；其余 Python 端点未接入 Go 客户端。该修订见 `docs/AI-CODE-MAP.md:360`。

#### 证据状态

| 子项 | 状态 | 依据 |
| --- | --- | --- |
| 路由总数 10 | `VERIFIED_STATIC` | `routes.py` 的 10 个装饰器 |
| `/health` 无需 token | `VERIFIED_STATIC` | `routes.py:88-89`；无 `Depends` |
| 9 个内部端点需要 token | `VERIFIED_STATIC` | `routes.py:110-303` 的 `dependencies` |
| 缺失 token fail-closed | `VERIFIED_STATIC` | `routes.py:65-75` |
| 10 个端点运行时可达 | `NOT_VERIFIED` | 本阶段未启动/请求 RAG Sidecar |

### B.2 R2：RAG rerank 配置、接线与运行状态

#### 原地图描述

本修订开始时，地图写道：

- “Go 未显式配置时默认关闭：`backend/internal/config/config.go:328-333,343-346`；`bootstrap/app.go:68-75` 注入；`knowledge_retrieval_service.go:179-189` 关闭时只走 hybrid+RRF，`:218` 开启才调 `/retrieval/rerank`，`:222-225` 失败降级回 RRF。”
- “当前状态：Python 配置默认启用、Go 未显式配置默认关闭、代码调用路径存在 = `VERIFIED_STATIC`；模型已下载且可加载、当前部署实际启用并成功执行 = `NOT_VERIFIED`；具体部署配置是否开启 = `UNKNOWN`（本阶段未读取 `configs/config.yaml`）。”

问题在于两点：一是只写了“未显式配置默认关闭”，没有记录仓库部署配置本身已显式关闭；二是“具体部署配置是否开启 = UNKNOWN”在本修订中已可通过定向读取该非敏感键消除。

#### 实际证据

1. Python 默认配置：
   - `rag/app/config.py:92`：`rerank_enabled=True`。
   - `rag/app/config.py:93`：模型 `BAAI/bge-reranker-base`。
   - `rag/app/config.py:104`：`rerank_preload=False`。
   - `rag/app/config.py:204`：环境变量 `RAG_RERANK_ENABLED` 默认 True。
   - `rag/app/config.py:216`：预加载环境变量默认 False。
2. Python 实现与懒加载：
   - `rag/app/main.py:51-54`：构造 `RerankService`；仅 `preload` 为 true 时预加载。
   - `rag/app/rerank/service.py:35-36`：状态常量 `READY` / `FAILED`；`:65` 初始状态；`:93-104` `preload_async`；`:115-140` 首次 `_ensure_model`，异常置 `failed` 并抛 503；`:144-198` `rerank`；`:294-303` 分数校验；`:310` `get_rerank_service`。
   - `rag/app/api/routes.py:276-303`：`POST /internal/v1/retrieval/rerank` 与 `GET /internal/v1/rerank/status` 均存在。
3. Go 配置：
   - `backend/internal/config/config.go:316-333`：`RerankEnabled` 使用指针区分“未配置”和“显式 false”；未配置时 `:328-333` 取 false。
   - `:343-346`：默认值同样为 false。
   - `:429-435`：环境变量 `AIH_RAG_RERANK_ENABLED` 可覆盖配置。
4. 仓库部署配置：
   - `backend/configs/config.yaml:60`：`rerank_enabled: false`。
   - `backend/cmd/api/main.go:28`：默认配置路径为 `configs/config.yaml`（可被 `-config` / `AIH_CONFIG` 覆盖）。
   - 取证方式：只对该文件执行 `rerank_enabled` 定向检索，只读取到第 60 行这一个非敏感键；未读取数据库、JWT、API Key 等其他配置。
5. Go 装配与调用：
   - `backend/internal/bootstrap/app.go:62-75`：同一个 `rag.Client` 作为 searcher 与 reranker 注入；`:70` 使用 `cfg.RAG.RerankEnabledValue()`。
   - `bootstrap/app.go:92-93`：`NewAIService` 与 `NewAIAgentService` 共用该检索服务。
   - `backend/internal/service/ai_service.go:255`：普通问答调用 `s.retriever.Retrieve`；`:264` 计算 `rerankUsed`；`:698-708` 只有在条目存在 `RerankScore` 时才返回 true。
   - `backend/internal/service/ai_agent_service.go:94-104`：`KNOWLEDGE_QA` 直接调用 `s.ai.Chat`，因此与普通问答共用同一检索路径。
   - `backend/internal/service/knowledge_retrieval_service.go:123` `Retrieve`；`:167-171` 空命中直接返回；`:179-189` `!Enabled` 时只走 hybrid+RRF；`:218` 才调用 `Rerank`；`:222-225` 失败降级并记录 `Degraded`。
6. 历史阶段证据：
   - PHASE 15 报告明确“运行时行为与真实模型效果未验证”（`docs/phase15-rag-quality-audit-report-2026-11-27.md:7`）。
   - PHASE 16 报告已记录 `config.yaml:60` 为 false、仅 true 时启用（`docs/phase16-rag-evidence-relevance-gate-report-2026-11-27.md:45`），并标记运行时 RAG/Sidecar 为 `NOT VERIFIED`（同报告 :309）。
   - PHASE 16 还证明 rerank 分数是原始 logit、非概率，不能直接作为相关性阈值；本阶段不重复其阈值调查。

#### 结论与边界

- **配置默认值**：Python 默认 true；Go 未配置默认 false；仓库部署配置显式 false。均为 `VERIFIED_STATIC`。
- **Python 实现存在**：`VERIFIED_STATIC`。
- **Go 客户端接线存在**：`VERIFIED_STATIC`（`Rerank` 方法、bootstrap 注入、检索服务条件调用）。
- **当前业务链实际调用**：按仓库可核验配置，普通问答与 Agent `KNOWLEDGE_QA` 共用 `AIService.Chat`，在 `rerank_enabled: false` 下 `knowledge_retrieval_service.go:179-189` 直接返回 hybrid+RRF，不进入 `:218`；这是源码静态判断。
- **运行时是否调用**：实际进程可能通过 `AIH_RAG_RERANK_ENABLED` 覆盖；本阶段未读取运行进程环境，未启动 Sidecar，未调用接口，故 `NOT_VERIFIED`。
- **模型是否下载/可加载**：`NOT_VERIFIED`；`rerank_enabled=True` 不等于模型已下载或加载成功。
- **rerank 质量**：`NOT_VERIFIED`；不得因配置启用或接口存在而判定质量已验证。

#### 修订

- 地图 `docs/AI-CODE-MAP.md:364` 改为“Go 配置默认关闭，且仓库部署配置显式关闭”，并加入 `config.yaml:60` 与默认配置路径。
- 地图 `:365` 改为区分“仓库配置静态关闭”与“运行时环境可能覆盖”，删除“具体部署配置是否开启 = UNKNOWN（未读取 config.yaml）”的旧表述。
- 地图 `:366` 新增业务链实际调用说明：普通问答与 Agent 共用 `AIService.Chat`，仓库配置 false 时不触发 rerank。

### B.3 R3：Docker Engine 证据时效

#### 原地图描述

- 概览：Docker Engine 最近一次已知探测为 `BLOCKED`，PHASE 13 U2 命名管道权限拒绝，PHASE 18-R1 未重新探测，当前实时可达性 `UNKNOWN`。
- 构建与部署节：U2 只读命令统一失败；既有容器 `114c608b3d0a` 未操作；PHASE 8E 仍 `BLOCKED`。
- 状态矩阵：Docker Engine 可达性为 `UNKNOWN`（最近证据 `BLOCKED`），R1 未重探。

#### 实际证据

| 阶段 | 日期/环境 | 实际操作 | 结果 | 证据边界 |
| --- | --- | --- | --- | --- |
| PHASE 8E | 2026-11-26 | 尝试创建专用容器，只读挂载 `backend`，新建隔离缓存卷，运行依赖命令 | 执行工具层拒绝：`exec_command failed: Rejected(...blocked by policy)`；无 daemon 错误、无容器 ID | 不能归因到挂载、卷或 Go 命令中的某一项 |
| PHASE 13 U1 | 2026-11-27 13:54 | `docker run --name aihealth-p13-u1-20261127 --pull=never --user pwuser mcr.microsoft.com/playwright:v1.56.1-noble sh -lc "printf 'P13_U1_EXECUTION_OK\n'"` | 退出码 0，输出 `P13_U1_EXECUTION_OK`；`docker rm -f` 退出码 0 | 仅无挂载最小容器；无项目挂载、无 Go 构建 |
| PHASE 13 U2 | 2026-11-27 18:05 起 | 只读 `docker version` / `context ls` / `info` / `images` / `ps -a` / `volume ls` / `network ls` / `image inspect` | 除客户端信息与 context 列表外，Engine 命令统一 RC=1：`permission denied while trying to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine` | 当前会话无法取得 Docker 清单；未切 context、未设 `DOCKER_HOST`、未重启服务、未提权 |
| PHASE 18-R1 | 2026-11-27 | 未执行任何 Docker 命令 | 无新证据 | 当前状态只能写 `UNKNOWN`，不能写成已恢复或永久不可用 |

补充：

- U2 确认客户端版本 29.3.1、context `desktop-linux` 指向 `npipe:////./pipe/dockerDesktopLinuxEngine`；命名管道存在（`Test-Path` 为 True）不等于可连接。证据见 `docs/phase13-env-unblock-u2-report-2026-11-27.md:62-70`。
- U2 明确：当前不存在可执行的项目源码 Linux 构建通道；PHASE 8E 保持 `BLOCKED`；U1 成功不能解释为源码挂载或 Go 构建获准（同报告 :440-445）。
- 本阶段没有运行 `docker version/info/ps/images` 等任何 Docker 命令，因此没有“当前 Engine 已恢复/仍拒绝”的新证据。

#### 差异与修订

- 原表述“当前实时可达性 `UNKNOWN`”容易被读成已经重新探测但结果不明；本修订统一为“最近可核验证据仍为 `BLOCKED`；当前会话状态 `UNKNOWN`（未重新验证）”。
- 增加 U1 的日期、命令范围与“无项目挂载、无 Go 构建”的限制，避免把 U1 的最小执行能力误读为可复用的构建能力。
- 地图修订位置：`:35`、`:400-403`、状态矩阵 `:544`。

#### 证据状态

| 子项 | 状态 | 依据 |
| --- | --- | --- |
| Docker CLI 可用性 | 历史证据为可用（PHASE 13 U2 客户端段） | U2 :62 |
| 最近一次 Engine 只读访问 | `BLOCKED` | U2 :62-70 的命名管道权限拒绝 |
| 当前会话 Engine 可达性 | `UNKNOWN` | 本阶段未执行 Docker 命令 |
| U1 能力当前可复用 | `BLOCKED` / `NOT_VERIFIED` | 当前 Engine 不可验证；U1 仅无挂载最小容器 |
| 项目源码只读挂载能力 | `NOT_VERIFIED` | 8E 被拒；U1 无挂载；本阶段未实测 |
| Linux Go 构建通道 | `BLOCKED` | PHASE 8E 保持 `BLOCKED` |
| 既有容器当前状态 | `NOT_VERIFIED` | Engine 不可达；未 inspect/未操作 |

### B.4 R4：Redis 版本口径

#### 原地图描述

- 概览：“`deploy/docker-compose.yml:30` 计划使用 `redis:7-alpine`；PHASE 13 开发主机只读观测为 Redis 8.4.0。两者环境不同，不代表当前实际部署版本；当前部署版本 `UNKNOWN`。”
- 架构图节点：“Redis Compose 7 / 开发机 8.4”。

#### 实际证据

- `deploy/docker-compose.yml:29-30`：服务 `redis` 使用镜像 `redis:7-alpine`；这是 Compose 文件声明的计划版本，不代表镜像已拉取或容器正在运行。
- `docs/phase13-env-prep-r2-report-2026-11-27.md:241`：PHASE 13 开发主机只读观测 Redis 8.4.0。
- `docs/phase13-isolation-prep-report-2026-11-27.md:60`：同一环境的观测为 Redis 8.4.0，PID 2100、端口 6379、无 AUTH；该环境是开发主机，不是 Compose 的 `redis:7-alpine` 容器。
- 本阶段未连接 Redis、未读取 key、未启动/停止任何服务；当前实际部署版本没有新证据。

#### 差异与修订

- 原地图已区分两种口径，但“PHASE 13 开发主机”缺少日期与“非 Compose 容器”的明确限定，容易被读成同一条部署链。
- 修订为“PHASE 13（2026-11-27）开发主机（非 Compose 容器）只读观测为 Redis 8.4.0”，见 `docs/AI-CODE-MAP.md:27`。
- 架构图节点保留“Compose 7 / 开发机 8.4”，因为它只是简写；正文已给出环境限定。

#### 证据状态

| 子项 | 状态 | 依据 |
| --- | --- | --- |
| Compose 计划版本 `redis:7-alpine` | `VERIFIED_STATIC` | `deploy/docker-compose.yml:29-30` |
| 开发主机历史观测 8.4.0 | 历史运行观测（PHASE 13，2026-11-27） | `phase13-env-prep-r2-report:241`、`phase13-isolation-prep-report:60` |
| 当前实际部署版本 | `UNKNOWN` | 无当前部署证据；本阶段未连 Redis |
| 镜像已拉取/容器正在运行 | `UNKNOWN` / 不得由 Compose 推断 | 未执行 Docker/Redis |

## C. 未能确认的事项

| 事项 | 状态 | 原因 |
| --- | --- | --- |
| 当前 Docker Engine 是否可达 | `UNKNOWN` | 本阶段按任务书禁止执行 Docker 命令；最近证据为 U2 的 `BLOCKED` |
| 当前 Docker 镜像/容器/卷/网络清单 | `UNKNOWN` | Engine 未重新验证；仅有 PHASE 13 U1 13:53 历史快照 |
| 当前是否可创建带源码只读挂载的容器 | `NOT_VERIFIED` | 8E 历史被拒；U1 无挂载；本阶段未实测 |
| U1 最小容器能力当前是否可复用 | `NOT_VERIFIED` / `BLOCKED` | 依赖 Engine 可达性；不能由历史成功反推当前 |
| 当前 rerank 是否实际被调用 | `NOT_VERIFIED` | 仓库配置为 false，但运行进程可能被 `AIH_RAG_RERANK_ENABLED` 覆盖；未读取进程环境 |
| rerank 模型是否已下载/可加载 | `NOT_VERIFIED` | 未启动 Sidecar、未加载模型 |
| rerank 质量是否已验证 | `NOT_VERIFIED` | 本阶段不运行模型；历史报告只做静态审查 |
| RAG 10 个端点运行时是否可达 | `NOT_VERIFIED` | 未启动/请求 Sidecar |
| 当前实际 Redis 部署版本 | `UNKNOWN` | 未连接 Redis，也无当前部署证据 |
| PHASE 8E 是否恢复 | `BLOCKED` | 任务书明确保持 `BLOCKED`；本阶段未重试 |
| PHASE 16 relevance gate 是否修复 | `BLOCKED` | 本阶段不处理；地图保留 `BLOCKED` |

本报告不把上述 `UNKNOWN` / `NOT_VERIFIED` / `BLOCKED` 推断为“已恢复”“永久不可用”或“构建失败”。

## D. 文件变化

### D.1 修改文件

| 文件 | 修改前 | 修改后 | 修改内容 |
| --- | --- | --- | --- |
| `docs/AI-CODE-MAP.md` | 568 行 / 40,282 字节 / SHA-256 `84D5F4D1C453E57763771C752C581562BCD2830E4B32C092CCE6A0F35F64E29B` | 578 行 / 42,055 字节 / SHA-256 `25441C7682E50661976F27D7A2B96EFC742988E5F0E30FB59C6C160DE936D2B1` | R1 逐路由表；R2 显式配置与业务链说明；R3 证据时效措辞与 U1 范围；R4 日期与环境限定；Go 客户端 Status 调用说明修正 |

修改段落：

- `docs/AI-CODE-MAP.md:27`：Redis 版本口径加日期与“非 Compose 容器”。
- `docs/AI-CODE-MAP.md:35`：Docker 当前状态改为“最近可核验证据仍为 BLOCKED；当前会话状态 UNKNOWN（未重新验证）”。
- `docs/AI-CODE-MAP.md:339-354`：10 个路由逐项表。
- `docs/AI-CODE-MAP.md:360`：Go 客户端方法与非生产调用说明。
- `docs/AI-CODE-MAP.md:364-366`：rerank 配置、运行时边界与业务链实际调用。
- `docs/AI-CODE-MAP.md:400-403`：U2 证据时效、U1 范围与 8E 冻结。
- `docs/AI-CODE-MAP.md:544`：状态矩阵中的 Docker Engine 当前状态。

### D.2 新增文件

- `docs/phase18-r1-ai-code-map-fact-calibration-report-2026-11-27.md`（本报告）。

### D.3 未修改文件

- `docs/phase18-r1-ai-code-map-correction-report-2026-11-27.md`：旧版 R1 报告保留，未修改、未覆盖。核对时其元数据为 179 行 / 11,679 字节 / SHA-256 `756D6D84D72BB0D55E6497F2BA8C0F50002192A991F1F139C9EF6F1E53132565`。
- `docs/phase18-ai-code-map-report-2026-11-27.md`、`docs/README.md`、历史阶段报告：未修改。
- 业务源码、测试、配置、Migration、Dockerfile、Compose、nginx 配置：未修改。
- 缓存、临时目录、二进制：未删除、未清理、未移动。

### D.4 Git 前后状态

| 项目 | 修改前 | 修改后 |
| --- | --- | --- |
| 分支 | `main` | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --short` 总数 | 213（54 modified + 159 untracked） | 214（54 modified + 160 untracked） |
| `git status --short -uall` 总数 | 7,095（54 modified + 7,041 untracked） | 7,096（54 modified + 7,042 untracked） |
| 阶段新增 | — | 本报告 1 个文件 |

说明：`docs/AI-CODE-MAP.md` 在本阶段前已是未跟踪文件（`??`），修改其内容不改变 `git status` 计数；新增本报告使短状态与 `-uall` 各增加 1 项。HEAD 未变，说明本阶段没有 Git 写操作。

## E. 安全与范围声明

本阶段确认：

- 未修改任何业务源码、测试代码、应用配置、Migration、Dockerfile、Compose 或 nginx 配置。
- 未运行 Go、Node、Python 的测试、构建、格式化或依赖命令；未执行 `go version`。
- 未启动、停止、重启、创建或删除任何 Docker 容器；未执行 `docker build/run/create/exec/pull/compose`；未执行任何 Docker 只读探测。
- 未启动 WSL；未访问 MySQL、Redis、DeepSeek 或其他外部服务；未执行 SQL、Migration、DDL、DML、Seed。
- 未读取 `.env`、密码、JWT Secret、API Key、DSN、证书私钥或用户健康数据；R2 只对 `backend/configs/config.yaml` 的 `rerank_enabled` 键做定向检索，未读取其他键。
- 未执行 Git 写操作（无 add/commit/reset/restore/checkout/clean/stash/worktree）。
- 未删除、覆盖、移动或清理任何项目文件、缓存、临时目录、镜像、容器或卷；旧版 R1 报告与 PHASE 18 报告均保留。
- 未扩大授权范围，未进入 PHASE 19，未处理 PHASE 16 relevance gate，未修复 Docker/RAG/Redis 工程问题。
- Git 状态采集的输出临时文件位于系统临时目录，不属于项目工作区；未写入项目源码或配置。

## F. 后续建议

仅作为候选建议，不构成本阶段执行授权：

1. 若需要确认 rerank 运行时行为，应由后续独立阶段授权启动 RAG Sidecar，并在不输出敏感配置的前提下核对实际进程环境；本阶段不得以仓库配置 false 推断所有部署一定关闭。
2. 若需要更新 Docker Engine 当前状态，应由后续独立只读阶段明确授权 Docker 命令；在此之前继续保留“最近证据 BLOCKED、当前 UNKNOWN”。
3. 若需要确认 Redis 实际部署版本，应由后续独立阶段在明确授权下只读核对部署环境；不得从 Compose 文件推断镜像已拉取或容器正在运行。