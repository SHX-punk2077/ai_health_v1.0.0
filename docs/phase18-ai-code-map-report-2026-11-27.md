# PHASE 18 — AI-CODE-MAP 执行报告

> 日期：2026-11-27  
> 执行者：DSH（Lead）  
> 工作目录：`D:\GoLand_workspace\Projects\ai_health`  
> 分支 / HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`  
> 阶段性质：只读调查 + 文档新增；不运行构建、测试、Docker、数据库或真实模型。

## 1. 阶段结论

**PASS（仅限代码地图与只读调查交付）。**

- 已建立 `docs/AI-CODE-MAP.md`：563 行、17 个二级章节，覆盖项目总览、架构、启动链、六个后端业务域、三个 AI 核心流程、前端、数据库、RAG、构建部署、测试、文档、T0–T4 阅读规则、任务阅读流程、状态矩阵与维护规则。
- 主要业务入口与调用链均有源码路径和行号依据，均标记为 `VERIFIED_STATIC`。
- 运行时结论明确区分：Docker Engine `BLOCKED`、RAG 容器联通 `NOT_VERIFIED`、数据库实际迁移状态 `NOT_VERIFIED`、前端构建 `NOT_VERIFIED`、真实 DeepSeek `NOT_VERIFIED`。
- 未修改任何 Go、Vue、TypeScript、Python、配置、Dockerfile、Compose、Migration、Seed 或测试代码。
- 未执行 Go build/test/vet、npm、Python 测试、Docker、WSL、MySQL、Redis、DeepSeek 或 Git 写操作。
- `PHASE 16` RAG relevance gate 仍为 **BLOCKED**；`PHASE 8E` 仍为 **BLOCKED**；本报告不把它们写成已解决。

本阶段的 PASS 只表示“代码地图交付完成”，不表示项目整体运行时验收通过，也不授权 PHASE 19 或任何清理/构建动作。

## 2. 执行环境与工作目录

- 执行通道：仅 DSH；未使用 Codex、Codex CLI 或 Codex 子代理。
- 操作系统：Windows；开发工具链：GoLand、PowerShell、DSH。
- 工作目录：`D:\GoLand_workspace\Projects\ai_health`。
- 目标操作系统：Linux Docker；本报告不把 Windows 构建结果当作 Linux 证据。
- 本阶段只做只读文件检查、Git 只读查询和文档写入。

### 2.1 实际读取/核对的核心文件范围

**仓库规则与文档**：`AGENTS.md`、`CODEX-AUTONOMOUS-DEVELOPMENT.md`、`README.md`、`docs/README.md`、`docs/api.md`、`docs/architecture.md`、`docs/database.md`、`docs/ai.md`、`docs/health-privacy.md`、`docs/seed.md`、`docs/phase13-env-unblock-u2-report-2026-11-27.md`、`docs/phase17-legacy-code-inventory-report-2026-11-27.md`。

**后端启动与路由**：`backend/cmd/api/main.go`、`backend/internal/bootstrap/app.go`、`backend/internal/bootstrap/db.go`、`backend/internal/router/router.go`、`v1_auth.go`、`v1_system.go`、`v1_health.go`、`v1_sport.go`、`v1_ai.go`、`v1_internal.go`。

**后端业务与 AI**：`backend/internal/handler/` 的 handler 聚合与 AI、Sport、Health、Knowledge 相关文件；`backend/internal/service/` 的 `auth_service.go`、`user_service.go`、`role_service.go`、`menu_service.go`、`health_service.go`、`health_rule.go`、`health_context.go`、`sport_service.go`、`sport_risk.go`、`sport_advice.go`、`knowledge_import_service.go`、`knowledge_index_service.go`、`knowledge_retrieval_service.go`、`ai_service.go`、`ai_agent_service.go`、`ai_safety.go`；`backend/internal/repository/` 的 7 个 repository；`backend/internal/ai/llm/`；`backend/internal/rag/client.go`；`backend/internal/config/config.go`。

**前端**：`frontend/src/router/index.ts`、`frontend/src/layouts/DefaultLayout.vue`、`frontend/src/views/` 的登录、Dashboard、Health、AI Chat、Sport 6 个页面；`frontend/src/api/` 的 auth/health/sport/ai；`frontend/src/types/`、`frontend/src/utils/`、`frontend/src/stores/user.ts`、`frontend/package.json`、`frontend/vite.config.ts`、`frontend/tsconfig*.json`。

**数据库与 RAG**：`backend/migrations/000001`–`000006`、`backend/internal/model/entity/`、`backend/cmd/migrate/main.go`、`backend/cmd/seed/main.go`；`rag/app/main.py`、`rag/app/config.py`、`rag/app/api/routes.py`、`rag/app/services/index_service.py`、`rag/app/index/registry.py`、`rag/tests/` 测试清单。

**构建与测试**：`backend/Dockerfile`、`frontend/Dockerfile`、`deploy/docker-compose.yml`、`deploy/nginx.conf`、`Makefile`；Go/Python 测试文件清单与 skip 条件；前端 scripts 与历史构建证据。

**未读取**：`.env`、`configs/config.yaml` 内容、密钥/证书、`backend/.tmp` 内文件正文、任何个人健康数据。`backend/.tmp` 的大小与文件数复用 PHASE 13 U2 的既有证据，本阶段未重新逐文件读取。

### 2.2 使用的方法

- 目录定位、精确符号搜索、路由注册追踪、调用链定向读取。
- Git 只读命令：`git rev-parse`、`git status --short`、`git status --short -uall`、`git diff -- docs/README.md`、`git ls-files`。
- 未为了写地图而运行任何测试或构建。

## 3. Git 分支、HEAD 和前后状态

| 项目 | 阶段开始 | 写入地图与索引后 | 写入本报告后 |
| --- | --- | --- | --- |
| 分支 | `main` | `main` | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` | 同左 | 同左 |
| `git status --short` | 210 项 = 54 modified + 156 untracked | 211 项 = 54 modified + 157 untracked | 212 项 = 54 modified + 158 untracked |
| `git status --short -uall` | 7,092 项 = 54 modified + 7,038 untracked | 7,093 项 = 54 modified + 7,039 untracked | 7,094 项 = 54 modified + 7,040 untracked |

说明：
- 阶段开始时 `README.md` 与 `docs/README.md` 已经是 modified 状态，属于本阶段之前的工作区内容，本阶段未回滚、未覆盖。
- `docs/AI-CODE-MAP.md` 与 `docs/phase18-ai-code-map-report-2026-11-27.md` 在写入前均不存在。
- PHASE 17 报告存在，记录的是其自身阶段基线（当时 `status` 209 项、`-uall` 7,091 项）；本阶段开始时的 210/7,092 是在此基础上增加 PHASE 17 报告后的可解释变化，不是工作区被破坏。
- 未使用 `git add`、`commit`、`reset`、`checkout`、`restore`、`clean`、`stash`、`worktree`。

## 4. 新增/修改文件列表

| 文件 | 操作 | 证据 |
| --- | --- | --- |
| `docs/AI-CODE-MAP.md` | 新增 | 38,422 字节；SHA-256 `47E8B0DAC5143C3D78345121962BC67110E5E6FAE042599083817D3A4BA0A181`；563 行 |
| `docs/README.md` | 修改（仅新增 1 行地图入口） | 修改前 12,268 字节 / SHA-256 `3877074E07246DF0F76D41B92AC8EB64A99588A9715DE59DB53E39A175333E0C`；修改后 12,409 字节 / SHA-256 `1F5E26120DCA25E1A97AB3AFAB084F91853655FAC669DDF616F4456579A7A3B8`；差值 +141 字节、+1 行 |
| `docs/phase18-ai-code-map-report-2026-11-27.md` | 新增 | 本报告 |

没有修改其他文件。`docs/README.md` 的既有 modified 内容（PHASE 9/10/6 索引等）保持原样；本阶段只在其索引表中加入：

`| [AI-CODE-MAP.md](./AI-CODE-MAP.md) | 项目代码地图、业务调用链与 DSH T0–T4 分层阅读规则（PHASE 18，静态基线） |`

该行位于 `health-privacy.md` 行之后、`phase9...` 行之前。

## 5. 代码地图覆盖范围

`docs/AI-CODE-MAP.md` 的二级章节：

0. 证据状态约定
1. 项目 30 秒总览
2. 总体架构图（普通请求链 + AI/RAG 链）
3. 后端启动链
4. 后端业务调用地图（Auth / User权限 / Health / Sport / AI / Knowledge-RAG）
5. 三个核心 AI 流程（KNOWLEDGE_QA / PERSONAL_HEALTH / SPORT_RECOMMENDATION）
6. 前端地图
7. 数据库地图
8. RAG 地图
9. 构建与部署地图
10. 测试地图
11. 文档地图
12. DSH 分层阅读规则（T0–T4）
13. DSH 任务阅读流程
14. 当前状态矩阵
15. 维护规则
16. 快速定位索引

地图以导航和调用链为粒度，没有复制完整源码；对未运行、受限和未知项分别使用 `NOT_VERIFIED`、`BLOCKED`、`UNKNOWN`。

## 6. 三个 AI 核心流程的映射结果

| 意图 | 前端/API | 核心链路 | 关键约束 | 状态 |
| --- | --- | --- | --- | --- |
| `KNOWLEDGE_QA` | `ChatView.vue` → `POST /api/v1/ai/agent/chat` 或直接 `/ai/chat` | `ai_agent_service.go` → `ai_service.go` → `knowledge_retrieval_service.go` → RAG client → Python | 引用只来自本轮真实 chunk；无检索/无有效切片不调模型；PHASE 16 相关性门控未解决 | `VERIFIED_STATIC`；相关性门控 `BLOCKED` |
| `PERSONAL_HEALTH` | `ChatView.vue` → `POST /api/v1/ai/agent/chat` | `ai_agent_service.go:106-139` → `health_context.go Build` → health repo → `ChatWithSensitiveContext` | uid 来自 JWT；逐次授权；拒绝不读取；仅 7 项指标；双血压同一 RecordID | `VERIFIED_STATIC` |
| `SPORT_RECOMMENDATION` | `SportAdviceView.vue` / ChatView → 直接运动 API 或 Agent | `sport_advice.go GenerateRecommendation` → risk.Analyze → pending draft → confirm | 逐次授权；未授权在任何读取前返回；仅 low 且无红旗建草稿；确认前不持久化正式建议 | `VERIFIED_STATIC` |

### 6.1 KNOWLEDGE_QA 的边界

- 引用校验：`ai_service.go:531-592`，允许集合仅为本轮进入 Prompt 的 chunkID；最多 5 条；标题/来源/URL 来自数据库。
- 无证据：`ai_service.go:617-648`，不调用 LLM，`mode=no_evidence`、`insufficientEvidence=true`、`citations=[]`、`model=""`、`usage=null`。
- 检索异常与模型异常分别映射为 `RETRIEVAL_ERROR` / `MODEL_ERROR`，急症走安全回退。
- PHASE 16：RRF 是名次融合，FAISS 余弦与 BM25 原始分未校准；没有可靠相关性阈值，因此仍为 BLOCKED。地图没有把 RRF 分数写成相关性证明。

### 6.2 PERSONAL_HEALTH 的授权边界

- `ai_agent_service.go:117`：未授权直接返回 `ConsentRequired` 与类别，**不调用 health.Build**。
- 授权后 `health_context.go:89-130`：90 天窗口、7 项白名单、双血压同 RecordID。
- 无指标返回 `DataInsufficient`；有数据才 `ChatWithSensitiveContext`，并启用历史脱敏。
- 普通 `/ai/chat` 不读取个人健康上下文。

### 6.3 SPORT_RECOMMENDATION 的授权与草稿边界

- 直接 API 与 Agent 都先经过 `HealthDataConsent` 检查；`sport_advice.go:74` 在任何读取前拦截。
- 风险分析后，只有 low 且无 `seekMedicalAttention` 才创建 pending 草稿；草稿 24 小时过期。
- 响应 `Saved=false` 且带 `DraftID/Status/ExpiresAt`；`confirm` 后才写正式 `sport_recommendation`。
- 必须区分“草稿持久化”和“正式建议持久化”：用户确认前不持久化正式建议，但草稿本身会写库。

## 7. 后端业务调用链映射结果

- 启动链：`main.go` → `config.Load` → `bootstrap.NewDB` → `bootstrap.NewRedis` → `bootstrap.New` → `router.New` → `http.Server`。
- 六个业务域均已建立 Router → Handler → Service → Repository 路径，详见地图第 4 节。
- 路由事实：Auth 公开注册/登录/刷新；System 使用权限位；Health 全部登录且 uid 隔离；Sport 的 `/recommendations` 与 `/recommendation-drafts` 共用一个 POST handler；AI 两个 chat 均按 uid 20/min 限流；Internal Knowledge 不挂 JWT，使用 `X-Internal-Token` 与 BodyLimit。
- Agent 不是多 Agent 架构：`ai_agent_service.go:47-65` 是纯关键词固定分类，随后直接调用 `AIService` / `HealthService` / `SportService`。
- 数据库：19 张应用表、6 个 migration；Entity 与表一一对应；生产禁止 AutoMigrate。

## 8. 前端页面/API 映射结果

- 路由文件 `frontend/src/router/index.ts`；登录页、Dashboard、健康档案、AI Chat、6 个运动页面、404。
- API 文件：`auth.ts`、`health.ts`、`sport.ts`、`ai.ts`；类型 `api.ts`、`sport.ts`；工具 `request.ts` 等。
- 已接线：登录、健康档案/记录/趋势、运动配置/建议/历史/详情/资料、AI Agent Chat。
- 未接线/缺口：注册与 refresh token 无页面调用；会话列表/创建/消息 API 无 UI；无用户/角色/菜单管理页面；ChatView 无历史会话 UI；Dashboard 是静态入口卡。
- 前端守卫只检查 token，不做角色/权限路由。
- 前端运行与构建本阶段均未验证；PHASE 14 的历史 type-check 通过、`npm run build` 曾因 esbuild spawn EPERM 失败，只作为历史环境证据，不作为本阶段 PASS。

## 9. 数据库、RAG、部署和测试地图结果

### 9.1 数据库

- `000001_init` 13 表 + `000004` 2 表 + `000005` 3 表 + `000006` 1 表 = 19 张应用表；`000002_seed` 与 `000003_rbac_permissions` 是数据迁移，不建表。
- 19 个 Entity 均有手写 `TableName()`；`schema_consistency_test.go` 校验 DDL/Entity。
- 迁移入口 `backend/cmd/migrate/main.go`；Seed 入口 `backend/cmd/seed/main.go`；生产禁用 AutoMigrate。
- 实际数据库是否已迁移到最新版本：`NOT_VERIFIED`。

### 9.2 RAG

- Python 9 个端点：`/health`、documents parse/chunk/process、index/build、retrieval vector/hybrid/bm25/rerank、rerank/status；除 `/health` 外都要内部 token。
- Go 生产只调用 hybrid/rerank/status；其余端点用于导入、建索引、评测/排障，不是死代码。
- Go 默认 RAG `127.0.0.1:18082`，Python 注释默认 `127.0.0.1:18080`；Compose 没有 rag 服务，也没有注入 RAG 地址/token；RAG 无 Dockerfile。
- 默认 `rag/data/indexes/public/1..4` 是历史纯向量索引，无 BM25；若 active 指向这些目录，Hybrid 会失败。DB active 指向何处为 `UNKNOWN`。
- 代码存在、静态调用存在、服务实际运行是三件事；本阶段只确认前两者，第三项为 `NOT_VERIFIED`。

### 9.3 构建与部署

- 后端 Dockerfile：`golang:1.27-alpine` 构建、`CGO_ENABLED=0 GOOS=linux`、`COPY . .`、`alpine:3.20` 运行、非 root uid 10001。
- 前端 Dockerfile：`node:22-alpine` 构建、`nginx:1.27-alpine` 运行。
- Compose 服务：mysql、redis、migrate、api、web；无 rag。
- 构建上下文风险：`backend/` 无 `.dockerignore`；`COPY . .` 会把约 478 MB 的 `backend/.tmp` 带入 build stage；源码约 1.5 MB；旧 `api*.exe`、本地凭据文件、历史报告/探针脚本不应进入构建上下文。最终运行镜像只复制二进制与 `configs`，不会带旧文件，但 build stage/缓存仍受影响。
- 当前 Docker Engine 为 `BLOCKED`：PHASE 13 U2 只读探测显示 named pipe 权限拒绝；本阶段未重跑 Docker。
- PHASE 8E 仍为 `BLOCKED`；U1 无挂载最小容器成功不构成源码挂载或 Go 构建授权。

### 9.4 测试

- Go 测试约 83 个文件（排除 `backend/.tmp`）；纯单元用例不依赖外部服务，DB/Redis 用例在未设置 `AIH_TEST_MYSQL_DSN` / `AIH_TEST_REDIS_ADDR` 时 skip。
- Python 测试 18 个文件；依赖 Python 环境、模型/索引，本阶段未运行。
- 前端无单元测试框架，只有 `type-check`、`build`、`lint` 脚本。
- 真实 DeepSeek 无自动测试，且需要单独授权；本阶段未发起任何真实调用。

## 10. T0–T4 阅读规则

| 层级 | 内容 | 规则 |
| --- | --- | --- |
| T0 | `AGENTS.md`、README 当前有效总览、本代码地图、当前阶段 Prompt、直接相关冻结决策 | 所有任务必读；不默认读全部 docs |
| T1 | 按任务类型的 5–15 个核心文件 | 健康/运动/RAG/Agent/Docker/权限/数据库/前端/知识导入分别给出首轮文件清单 |
| T2 | API、数据库、AI、健康隐私、Seed、业务设计 | 任务涉及对应主题时读取 |
| T3 | `docs/phase*.md`、历史验收/故障/环境报告 | 只在恢复历史决策、依赖历史证据、确认限制、用户要求追溯时读取；引用标注阶段与日期 |
| T4 | `.tmp`、缓存、旧二进制、`rag/data`、`node_modules`、`dist`、未知临时目录 | 禁止默认读取；需要时须任务明确、用户授权、边界清楚；禁止为了省阅读量删除 |

T0 特别说明：README 的 `:170-172` 是已知过时段落；阅读 T0 时以本地图的状态矩阵和对应章节为准，不把“前端仍为占位”当当前事实。

## 11. DSH 任务阅读流程

1. 阅读 T0。
2. 按任务类型选择 T1，首轮 5–15 个核心文件。
3. 需要接口/表/隐私/部署事实时读 T2。
4. 只有确有历史依据需求时读 T3。
5. 不默认读 T4。
6. 在执行报告中列出实际读取的核心文件范围。
7. 超出初始范围时说明原因（新调用链、隐式依赖、安全/隐私核对）。
8. 发现新调用关系时更新地图，但不得借更新地图修改源码。

优先使用目录定位、精确符号搜索、路由定位、调用链追踪、定向读取，避免重复全文扫描。

## 12. 已知过时文档标记

| 文件/位置 | 过时或不一致内容 | 处理 |
| --- | --- | --- |
| `README.md:170-172` | 称“健康管理前端仍为占位”；健康前端已由 PHASE 12 完成，AI 已有 PHASE 14 授权链路 | 地图中标注；本阶段不改 README |
| `docs/README.md:11` | 仍把 PHASE 9 当作当前状态入口，缺 PHASE 11–18 索引 | 只新增 AI-CODE-MAP 入口，不批量重写索引 |
| `docs/README.md:60-61` | 称 Swagger 由 `swag init` 生成并在 `cmd/api/main.go` 注册；实际无 `docs/docs.go`、无 swagger 路由 | 地图中标注为未实现 |
| `docs/ai.md:254` | 称健康档案前端仍为占位、运动资料 POST/PUT 仍为桩；健康前端已完成，运动资料桩状态需按 PHASE 17 复核 | 地图中标注部分过时 |
| `docs/health-privacy.md:81` | 称“没有把健康数据发送给任何外部模型；AI 模块仍为 stub”；PHASE 14 已有逐次授权受控上下文 | 地图中标注；外部模型治理仍 PENDING，不写成未接入 |
| `docs/health-privacy.md:94` | 表格称“第三方模型 当前未接入” | 同上，标注过时 |
| `docs/api.md:1004` | Agent 个人健康数据流与隐私承诺存在治理冲突，PENDING USER GOVERNANCE DECISION | 保留原结论，不擅自关闭 |
| `docs/api.md:1025-1028` | 60007 生产白名单/映射差异 `IMPLEMENTATION GAP — NOT FIXED` | 地图标为未解决 |

历史阶段报告（`docs/phase*.md` 共 74 个）保留原样，不批量修改。

## 13. 未验证和 UNKNOWN 项目

| 项目 | 状态 | 原因 |
| --- | --- | --- |
| Docker Engine 当前可达性/资源清单 | `BLOCKED` | PHASE 13 U2 只读命令 named pipe 权限拒绝；本阶段未重跑 |
| 既有容器 `114c608b3d0a` 的运行状态细节 | 仅复用历史快照 | 属外部资源；未做 start/stop/restart/rm/exec/logs/inspect |
| RAG 服务实际运行与 Go 联通 | `NOT_VERIFIED` | Compose 无 rag；端口/地址不一致；未启动服务 |
| DB 当前 active 索引版本 | `UNKNOWN` | 未连接 MySQL |
| 数据库实际迁移版本 | `NOT_VERIFIED` | 未连接 MySQL |
| 前端类型检查/构建 | `NOT_VERIFIED` | 本阶段未运行；历史 build 曾 EPERM |
| 前端真实浏览器交互 | `NOT_VERIFIED` | 未启动前端/Playwright |
| 真实 DeepSeek 调用 | `NOT_VERIFIED` | 未授权、未配置、未发起 |
| 历史阶段 PASS 的当前有效性 | 不作为当前 PASS | 只作为历史证据；状态矩阵单独标注 |
| `backend/.tmp` 文件正文 | 未读取 | 按 T4/隐私边界；只复用 PHASE 13 U2 的名称/大小证据 |

## 14. 是否存在范围偏离

**没有超出授权范围的修改。**

- 新增仅 `docs/AI-CODE-MAP.md` 与本报告；修改仅 `docs/README.md` 的 1 行索引入口。
- 未删除、重命名、清理任何文件或目录；未触碰 `go_newcache/`、`go_newtmp/`、`go_tmp_r1/`、`backend/.tmp`、`backend/.gobuild`、`rag/data`。
- 未修改源码、测试、配置、Dockerfile、Compose、Migration、Seed、历史报告、`AGENTS.md`、`CODEX-AUTONOMOUS-DEVELOPMENT.md`。
- 未读取 `.env`、密钥、证书、DSN、JWT Secret、API Key 或健康数据正文。
- 未执行 Go/npm/Python 构建或测试，未启动 Docker/WSL/MySQL/Redis/后端/前端/RAG/Playwright，未调用 DeepSeek。
- 未执行任何 Git 写操作。

## 15. Git 工作区保护结果

- HEAD 保持 `ef7859d655683f63aad939193440bad2ac6e6aa4`。
- 原有 54 个 modified 文件保持 modified；本阶段没有回滚或覆盖它们。
- 原有 156 个 untracked 文件保持存在；本阶段只新增 `docs/AI-CODE-MAP.md` 与本报告。
- `docs/README.md` 在本阶段前已是 modified；本阶段只新增 1 行，未覆盖既有索引内容。修改前/后字节数与 SHA-256 见第 4 节。
- 写入本报告后复核：`git status --short` 为 212 项 = 54 modified + 158 untracked；`git status --short -uall` 为 7,094 项 = 54 modified + 7,040 untracked。该结果与“两个新增文档 + 一个 1 行索引修改”一致。
- 未使用 Git 写操作；未改变分支，未产生 commit。

## 16. 最终验收结论

| 验收项 | 结果 | 证据 |
| --- | --- | --- |
| 代码地图已建立 | PASS | `docs/AI-CODE-MAP.md`，563 行 |
| 主要业务入口/调用链有源码依据 | PASS | 地图第 3–5 节，含文件与行号 |
| 三个核心 AI 意图分别有地图 | PASS | 地图第 5 节 |
| 前后端/数据库/RAG/部署/测试均有定位 | PASS | 地图第 6–10 节 |
| T0–T4 规则明确可执行 | PASS | 地图第 12 节 |
| DSH 阅读流程明确 | PASS | 地图第 13 节 |
| 静态/运行时证据区分 | PASS | 状态矩阵；BLOCKED/NOT_VERIFIED/UNKNOWN 分列 |
| 未修改授权范围外文件 | PASS | 第 4、14 节 |
| Git 原有工作区未破坏 | PASS | 第 3、15 节；HEAD 不变，54 modified 保留 |
| 源码/配置/测试改动 | 无 | 本阶段仅文档 |

**最终结论：PASS（代码地图与只读调查交付）；项目整体运行时状态仍为未验收，PHASE 16 与 PHASE 8E 仍 BLOCKED。**

本阶段在此停止。未启动 PHASE 19，未删除 PHASE 17 候选方法，未修改过时文档，未解除 AI 非核心冻结，未开始 Docker/RAG 运行时验收。
