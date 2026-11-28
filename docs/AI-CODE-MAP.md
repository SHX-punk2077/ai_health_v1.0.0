# AI-CODE-MAP — 项目代码地图与 DSH 分层阅读规则

> 基线：2026-11-27，分支 `main`，HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`。
> 性质：只读静态盘点。除特别标注 `VERIFIED_RUNTIME` 外，本图所有调用链均为源码静态证据（`VERIFIED_STATIC`），不代表服务已经运行或验收通过。
> 本图是 DSH 后续任务的默认入口；历史阶段报告只作为证据，不作为当前状态。

## 0. 证据状态约定

| 标记 | 含义 |
| --- | --- |
| `VERIFIED_STATIC` | 已在源码、路由注册、配置或迁移文件中核实 |
| `VERIFIED_RUNTIME` | 有明确命令输出、测试结果或运行证据；本图除历史引用外不滥用 |
| `NOT_VERIFIED` | 代码存在，但本阶段未运行，或运行条件未满足 |
| `BLOCKED` | 因环境、权限或冻结状态无法验证 |
| `UNKNOWN` | 现有资料不足，不能下结论 |

硬性规则：静态调用关系不得写成运行时通过；历史 PASS 不得写成当前 PASS；未验收功能不得判为废弃。

---

## 1. 项目 30 秒总览

- **业务目标**：智能健康管理平台（毕业设计），覆盖账号与权限、健康档案/记录/趋势、运动资料与运动建议、AI 健康问答。
- **前端**：Vue 3 + TypeScript + Element Plus，位于 `frontend/`，开发时 Vite 将 `/api` 代理到 `127.0.0.1:8080`。
- **Go 后端**：Gin + GORM，位于 `backend/`，分层为 `router → handler → service → repository`。
- **Python RAG Sidecar**：FastAPI，位于 `rag/`，负责文档解析、切块、索引、FAISS/BM25/RRF 混合检索与 rerank。
- **数据设施**：MySQL 8（19 张应用表）、Redis（缓存、JWT 白名单、限流计数等）。Redis 版本分两种口径：`deploy/docker-compose.yml:30` 计划使用 `redis:7-alpine`；PHASE 13（2026-11-27）开发主机（非 Compose 容器）只读观测为 Redis 8.4.0。两者环境不同，不代表当前实际部署版本；当前部署版本 `UNKNOWN`。
- **AI 供应商**：仅 DeepSeek；真实调用需要 API Key，测试使用 fake/mock，不访问真实服务。
- **三个核心 AI 意图**：`KNOWLEDGE_QA`、`PERSONAL_HEALTH`、`SPORT_RECOMMENDATION`；代码另有 `CLARIFY` 仅用于澄清，不扩展为新意图。
- **Agent 形态**：固定关键词意图识别 + 现有 Service 直接调用；没有多 Agent、动态工具编排、长期记忆或复杂状态机。
- **主要环境**：Windows + GoLand + PowerShell + DSH 开发；最终目标为 Linux Docker 部署。
- **当前重要阻塞**：
  - `PHASE 16` RAG 证据相关性门控仍为 **BLOCKED**：没有可靠的相关性阈值，RRF 只是名次融合，不能当相关性证明。
  - `PHASE 8E` Linux Docker/Go 构建通道仍为 **BLOCKED**。
  - Docker Engine 最近可核验证据仍为 **BLOCKED**：PHASE 13 U2（2026-11-27 18:05 起）只读访问因 named pipe 权限拒绝；本阶段未执行任何 Docker 命令，当前会话状态 **UNKNOWN**（未重新验证）。
  - RAG 未接入 `deploy/docker-compose.yml`，生产/容器连通性 **NOT_VERIFIED**。

---

## 2. 总体架构图

### 2.1 普通业务请求链

```mermaid
flowchart TB
  UI["Vue 页面 / 组件"] --> FEAPI["frontend/src/api/*.ts"]
  FEAPI --> NG["nginx /api 反向代理"]
  NG --> MW["Gin 全局中间件<br/>request_id / logger / recovery / cors"]
  MW --> AUTH["认证与权限中间件<br/>auth / perm / rate_limit"]
  AUTH --> RT["backend/internal/router"]
  RT --> H["backend/internal/handler"]
  H --> S["backend/internal/service"]
  S --> REPO["backend/internal/repository"]
  REPO --> MYSQL[("MySQL 8")]
  S --> REDIS[("Redis<br/>Compose 7 / 开发机 8.4")]
```

开发环境没有 nginx 时，由 Vite 代理直接到 Go `127.0.0.1:8080`；生产 Compose 由 `deploy/nginx.conf` 转发到 `api:8080`。

### 2.2 AI / RAG 请求链

```mermaid
flowchart LR
  AIC["/api/v1/ai/chat<br/>/api/v1/ai/agent/chat"] --> AH["handler/ai_handler.go"]
  AH --> AS["service/ai_service.go"]
  AH --> AAS["service/ai_agent_service.go"]
  AAS --> AS
  AAS --> HC["service/health_context.go<br/>service/health_service.go"]
  AAS --> SA["service/sport_advice.go<br/>service/sport_service.go"]
  AS --> KRS["service/knowledge_retrieval_service.go"]
  KRS --> RAGC["internal/rag/client.go"]
  RAGC --> PY["Python RAG sidecar（FastAPI）"]
  AS --> GC["internal/ai/llm/guarded_client.go"]
  GC --> DS["DeepSeek API"]
  AS --> AR["repository/ai_repo.go"]
  HC --> HR["repository/health_repo.go"]
  SA --> SR["repository/sport_repo.go"]
```

**链路状态**：
- Go → Python RAG 的静态客户端与 HTTP 路径存在：`VERIFIED_STATIC`。
- Compose 未启动 RAG，Go 默认 `http://127.0.0.1:18082`，Python 注释默认 `127.0.0.1:18080`：部署链路 `NOT_VERIFIED`。
- DeepSeek 真实调用：`NOT_VERIFIED`，且需要单独授权。

---

## 3. 后端启动链

入口：`backend/cmd/api/main.go`。

| 顺序 | 动作 | 证据 |
| --- | --- | --- |
| 1 | 解析 `-config`；未传时读 `AIH_CONFIG`，默认 `configs/config.yaml` | `backend/cmd/api/main.go:28`、`:31` |
| 2 | 初始化日志 | `backend/cmd/api/main.go:36` |
| 3 | 旧密钥/配置内密钥告警（不打印值） | `backend/cmd/api/main.go:42-50` |
| 4 | AI 启动密钥检查、授权目标检查 | `backend/cmd/api/main.go:53`、`:57` |
| 5 | 初始化 MySQL | `backend/cmd/api/main.go:62` → `backend/internal/bootstrap/db.go` |
| 6 | 初始化 Redis；失败仅告警，缓存降级 | `backend/cmd/api/main.go:72` |
| 7 | 依赖装配 `bootstrap.New(cfg, db, cache.New(rdb))` | `backend/cmd/api/main.go:77` → `backend/internal/bootstrap/app.go:31` |
| 8 | 创建 `http.Server` 并监听 | `backend/cmd/api/main.go:82-94` |
| 9 | 信号优雅关闭 | `backend/cmd/api/main.go:96-105` |

装配细节（`backend/internal/bootstrap/app.go`）：
- `:44-50` 创建 User/Role/Menu/Health/Sport/AI/Knowledge 等 repository。
- `:52-60` 创建 Auth/User/Role/Menu/Health/SportRisk/Sport/KnowledgeImport/KnowledgeIndex service。
- `:68` 创建 RAG client；`:69` 创建 `KnowledgeRetrievalService`。
- `:80-86` 创建 LLM provider 与 `GuardedClient`；`:92-93` 创建 `AIService`、`AIAgentService`。
- `:95-105` 创建 handler；`:107` 注册 router。
- `:119-148` 调用计数装饰器：AI 关闭或 `provider=mock` 时返回 nil；`AIH_AI_CALLCOUNTER_LIMIT` 出现即 fail-closed；L3/L4 固定 200。

路由装配：`backend/internal/router/router.go:20`；全局 `RequestID/Logger/Recovery/CORS`，`/healthz`，全局限流 300/min/IP，`/api/v1`，业务路由，内部知识路由，`NoRoute` 返回 10002。

---

## 4. 后端业务调用地图

| 业务域 | Router | Handler | Service | Repository |
| --- | --- | --- | --- | --- |
| Auth | `backend/internal/router/v1_auth.go` | `backend/internal/handler/auth_handler.go` | `backend/internal/service/auth_service.go` | `backend/internal/repository/user_repo.go` |
| User/权限 | `backend/internal/router/v1_system.go` | `user_handler.go` / `role_handler.go` / `menu_handler.go` | `user_service.go` / `role_service.go` / `menu_service.go` | `user_repo.go` / `role_repo.go` / `menu_repo.go` |
| Health | `backend/internal/router/v1_health.go` | `backend/internal/handler/health_handler.go` | `health_service.go` / `health_rule.go` | `backend/internal/repository/health_repo.go` |
| Sport | `backend/internal/router/v1_sport.go` | `backend/internal/handler/sport_handler.go` | `sport_service.go` / `sport_risk.go` / `sport_advice.go` | `backend/internal/repository/sport_repo.go` |
| AI | `backend/internal/router/v1_ai.go` | `backend/internal/handler/ai_handler.go` | `ai_service.go` / `ai_agent_service.go` / `ai_safety.go` | `backend/internal/repository/ai_repo.go` |
| Knowledge/RAG | `backend/internal/router/v1_internal.go` | `knowledge_internal_handler.go` / `knowledge_index_internal_handler.go` / `knowledge_retrieval_internal_handler.go` | `knowledge_import_service.go` / `knowledge_index_service.go` / `knowledge_retrieval_service.go` | `backend/internal/repository/knowledge_repo.go` |

### 4.1 Auth

- 入口：`POST /api/v1/auth/register`、`/login`、`/refresh` 开放；`POST /logout`、`GET /me`、`GET /profile`（旧别名）、`PUT /password` 需要登录。
- 调用链：`v1_auth.go` → `auth_handler.go` → `auth_service.go` → `user_repo.go`；JWT 签发/校验由 auth 中间件使用。
- 关键 DTO：`backend/internal/dto/request/auth.go`、`backend/internal/dto/response/auth.go`。
- 关键 Entity：`sys_user`、`sys_oauth_identity`、`sys_user_role`。
- 主要测试：`backend/internal/service/auth_service_test.go`（数据库相关用例在未设置 `AIH_TEST_MYSQL_DSN` 时 skip）。

### 4.2 User / 权限

- 入口均挂在 `/api/v1`：`/users`、`/users/profile`、`/users/:id/roles`、`/roles`、`/menus` 等，详见 `docs/api.md`。
- 权限位：`user:list|create|update|delete|assign`、`role:list|create|update|delete|assign`、`menu:list|create|update|delete`；`GET /menus/my` 仅需登录。
- 调用链：`v1_system.go` → 对应 handler → 对应 service → `user_repo.go` / `role_repo.go` / `menu_repo.go`。
- 关键 Entity：`sys_role`、`sys_menu`、`sys_user_role`、`sys_role_menu`。
- 主要测试：`backend/internal/router/authz_test.go`（Redis 相关用例在未设置 `AIH_TEST_REDIS_ADDR` 时 skip）。
- 前端事实：没有用户/角色/菜单管理页面；API 存在不等于 UI 已完成。

### 4.3 Health

- 入口：`/api/v1/health/profile`（GET/POST/PUT）、`/health/records`（GET/POST）、`/health/records/:id`（GET/PUT/DELETE）、`/health/summary`、`/health/trends`，以及旧别名 `/health/trend`。
- 调用链：`v1_health.go` → `health_handler.go` → `health_service.go` / `health_rule.go` → `health_repo.go`。
- 用户隔离：uid 来自 JWT，所有查询/写入按当前用户范围。
- 关键 DTO：`backend/internal/dto/request/health.go`、`backend/internal/dto/response/health.go`。
- 关键 Entity：`health_profile`（一人一档）、`health_record`。
- 主要测试：`backend/internal/router/health_summary_http_test.go`；数据库路径需要测试 DSN。

### 4.4 Sport

- 入口：`/api/v1/sport` 下 `types`、`infos`、`diseases`、`config`（GET/PUT）、`recommendations`（POST/GET/GET:id）、`recommendation-drafts`（POST、GET:id、confirm、discard）。
- 注意：`POST /sport/recommendations` 与 `POST /sport/recommendation-drafts` 当前注册到同一 `GenerateRecommendation` handler（`backend/internal/router/v1_sport.go:20-21`）。
- 调用链：`v1_sport.go` → `sport_handler.go` → `sport_service.go` / `sport_risk.go` / `sport_advice.go` → `sport_repo.go`；字典缓存使用 Redis store。
- 关键 DTO：`backend/internal/dto/request/sport.go`、`backend/internal/dto/response/sport.go`。
- 关键 Entity：`sport_type`、`sport_info`、`sport_disease_detail`、`sport_user_config`、`sport_recommendation`、`sport_recommendation_draft`。
- 主要测试：`backend/internal/service/sport_advice_service_test.go`、`backend/internal/service/sport_advice_consent_test.go`、`backend/internal/router/sport_advice_http_test.go`。

### 4.5 AI

- 入口：`/api/v1/ai/conversations`（list/create/detail/messages/delete）、`POST /api/v1/ai/chat`、`POST /api/v1/ai/agent/chat`；两个 chat 均按 uid 20/min 限流。
- `/ai/chat`：`ai_handler.go:98-110` → `AIService.Chat` → `chatWithContext`。
- `/ai/agent/chat`：`ai_handler.go:113-128` → `AIAgentService.Chat` → 固定意图识别 → 对应 service。
- 关键 DTO：`backend/internal/dto/request/ai.go`、`backend/internal/dto/response/ai.go`。
- 关键 Entity：`ai_conversation`、`ai_message`。
- LLM：`backend/internal/ai/llm/`；生产仅允许 DeepSeek，`GuardedClient` 包裹 provider。
- 主要测试：`backend/internal/service/ai_service_test.go`、`backend/internal/service/ai_agent_service_test.go`、`backend/internal/router/ai_http_test.go`。

### 4.6 Knowledge / RAG

- 入口：内部路由 `/internal/v1/knowledge/...`，由 `InternalAuth` 校验 `X-Internal-Token`，不挂 JWT；导入/索引组 BodyLimit 32MB，检索组 1MB。
- 文档导入：`documents/import|status`；索引：`index/chunks`、`chunks/validate`、`versions`、`versions/active`、`versions/:id/build-result|activate|fail`；检索：`retrieval/search`。
- 调用链：`v1_internal.go` → knowledge handlers → `knowledge_import_service.go` / `knowledge_index_service.go` / `knowledge_retrieval_service.go` → `knowledge_repo.go`；索引构建经由 RAG client 调 Python。
- 关键 Entity：`knowledge_document`、`knowledge_chunk`、`knowledge_index_version`。
- 数据边界：知识导入强制 public/draft；只有审核通过的 public 文档进入检索与引用候选。

---

## 5. 三个核心 AI 流程

### 5.1 KNOWLEDGE_QA

**入口**
- 前端：`frontend/src/views/ai/ChatView.vue` → `frontend/src/api/ai.ts` 的 `agentChat`。
- API：`POST /api/v1/ai/agent/chat`；意图识别命中 `KNOWLEDGE_QA` 后调用 `AIService.Chat`。
- 普通问答也可直接走 `POST /api/v1/ai/chat`，不经过 Agent 意图分发。

**静态调用链**
`ai_handler.go` → `ai_agent_service.go:94-103`（KNOWLEDGE_QA） → `ai_service.go:184 Chat` → `:199 chatWithContext` → `knowledge_retrieval_service.go:123 Retrieve` → `internal/rag/client.go Hybrid` → Python `/internal/v1/retrieval/hybrid`。

**证据与引用**
- 检索结果先回表校验：`ai_service.go:268 buildContext` 通过 `ListPublicDocumentsByIDs` 补充文档，过滤已删除/未审核/非 public 文档。
- 无检索命中：`ai_service.go:265-266` → `finishNoEvidence("empty_retrieval")`。
- 命中但无有效切片：`ai_service.go:273-274` → `finishNoEvidence("no_valid_chunk")`。
- 无证据行为：`ai_service.go:617-648 finishNoEvidence` 不调用 LLM，返回 `mode="no_evidence"`、`insufficientEvidence=true`、`citations=[]`、`model=""`、`usage=null`，并保存本轮对话。
- 正常生成后：`ai_service.go:531-592 verifyCitations` 只接受本轮进入 Prompt 的 chunkID；`id=0`、重复、未知、文档缺失全部丢弃；最多 5 条；标题/来源/URL 来自数据库，不让模型自造。
- 模型失败：`ai_service.go:287-292`，非急症返回 `MODEL_ERROR`；检索异常：`:257-263`，非急症返回 `RETRIEVAL_ERROR`。两者都不落库为正常回答。

**PHASE 16 相关性门控 — BLOCKED**
- 当前只在“检索为空/无有效切片”时进入 `no_evidence`；没有相关性阈值。
- Python 混合检索使用 RRF 名次融合（`rrf_k=60`，单通道第 1 名约 `1/61`，双通道约 `2/61`），FAISS 余弦分与 BM25 原始分未校准，不能直接作为统一相关性阈值。
- **不得**把 RRF 分数当作相关性证明，**不得**把 PHASE 16 写成已解决；PHASE 16 报告结论为 BLOCKED，未改代码。

**相关测试**
- `backend/internal/service/ai_service_test.go`：成功、无证据不调模型、无效引用去重、无引用提示、pending 剔除、急症回退、错误映射、用户隔离、历史、用药拦截、失败不落库、回滚等。
- `backend/internal/service/ai_agent_service_test.go`：Agent 意图与授权。
- `backend/internal/router/ai_http_test.go`：HTTP 层。

### 5.2 PERSONAL_HEALTH

**入口**
- 前端：`ChatView.vue` 发起 `agentChat`，首次 `healthDataConsent=false`。
- API：`POST /api/v1/ai/agent/chat`；意图 `PERSONAL_HEALTH`。
- 该流程只在 Agent 入口提供；普通 `/ai/chat` 不读取个人健康上下文。

**逐次授权**
- `ai_agent_service.go:110` 解析用户请求的指标类别。
- `:117` 未授权：直接返回 `ConsentRequired` 与 `DataCategories`，**不调用 health.Build，不读取个人健康数据**。
- 前端展示授权卡片；用户同意后，以同一问题、`healthDataConsent=true` 重发（`ChatView.vue:104-107`）。
- 用户拒绝：仅本地提示，不发起读取（`ChatView.vue:109-114`）。

**授权通过后的读取链**
`ai_agent_service.go:121` → `backend/internal/service/health_context.go:89-130 Build` → `health_service.go` / `health_repo.go` 的 `LatestAgentMetrics`（90 天窗口）。
- 指标白名单仅 7 项：`heightCm`、`weightKg`、`bloodSugarMmol`、`systolicPressure`、`diastolicPressure`、`heartRate`、`sleepDurationHours`。
- 双血压必须来自同一 `RecordID`，否则丢弃，避免拼接。
- 无可用指标：`:125` 返回 `DataInsufficient`，不调用模型。
- 有数据：`:134` `ChatWithSensitiveContext(ctx, uid, chatReq, ctxData.Text)`，`redactHistory=true`；历史正文用占位符，RAG query 改为通用主题（`ai_service.go:195`、`:227-254`）。

**UID 与隔离**
- uid 只来自 JWT 认证上下文，不从请求体/query/URL 取。
- 健康查询按 uid 隔离；上下文只包含白名单指标，不传完整健康档案/记录。

**相关测试**
- `backend/internal/service/ai_agent_service_test.go`：授权通过/拒绝、不读取。
- `backend/internal/service/ai_service_test.go`：敏感上下文、历史脱敏、不读健康数据等。
- `backend/internal/router/ai_http_test.go`：HTTP 层。

### 5.3 SPORT_RECOMMENDATION

**两个入口**
1. **直接 API**：`POST /api/v1/sport/recommendations` 或 `/sport/recommendation-drafts` → `sport_handler.go` → `SportService.GenerateRecommendation`。
2. **Agent**：`POST /api/v1/ai/agent/chat` 命中 `SPORT_RECOMMENDATION` → `ai_agent_service.go:142-174` → 同样调用 `GenerateRecommendation(..., HealthDataConsent:true)`。

**逐次授权（PHASE 14 已实施，不得回退）**
- 直接 API 的 `HealthDataConsent` 默认 false。
- `sport_advice.go:74` 在任何健康数据读取之前检查；未授权返回 `ConsentRequired` + `DataCategories`、空计划、`Saved=false`。
- 前端 `SportAdviceView.vue` 两阶段授权：先取类别 → 展示卡片 → 同意后带 `healthDataConsent=true` 重发；拒绝只本地提示。
- Agent 入口在 `:146` 先拦截，未授权不读取；授权后才调用 `GenerateRecommendation`。

**风险分析与计划**
- `sport_advice.go:86-93`：症状白名单 + `SportRiskService.Analyze`。
- `sport_advice.go:326-375`：high/medium/unknown 均不生成运动计划；只有 low 且无 `seekMedicalAttention` 才 `buildSportPlan`。
- 计划频率/时长/强度有上限（`:379-436`）。

**草稿与确认**
- 只有 low 风险且无红旗症状才创建 `pending` 草稿，24 小时过期（`:146-182`）。
- 响应初始 `Saved=false`，带 `DraftID/Status/ExpiresAt`；`confirm` 后才写入正式 `sport_recommendation`（`:198-213`）。
- `discard` 标记丢弃（`:215-230`）。
- 准确表述：**用户确认前不持久化正式建议**；草稿本身会持久化。

**相关测试**
- `backend/internal/service/sport_advice_service_test.go`
- `backend/internal/service/sport_advice_consent_test.go`
- `backend/internal/router/sport_advice_http_test.go`

---

## 6. 前端地图

路由：`frontend/src/router/index.ts`。守卫只检查 `localStorage` token，无角色/权限路由。

| 路由 | View | 主要 API | 当前真实状态 |
| --- | --- | --- | --- |
| `/login` | `views/login/LoginView.vue` | `api/auth.ts login` | 登录页已接线；无注册 UI，页面提示先调 register；运行时未验证 |
| `/dashboard` | `views/dashboard/DashboardView.vue` | `stores/user.ts fetchProfile` | 四张静态入口卡，无聚合数据请求 |
| `/health/profile` | `views/health/ProfileView.vue` | `api/health.ts` 全套 | 档案/记录/详情/趋势页面完整；运行时未验收 |
| `/sport` | `views/sport/SportHomeView.vue` | `api/sport.ts` | 运动首页 |
| `/sport/config` | `SportConfigView.vue` | config/types | 运动配置 |
| `/sport/advice` | `SportAdviceView.vue` | recommendations/drafts | 两阶段健康数据授权 + 草稿确认/丢弃 |
| `/sport/history` | `SportHistoryView.vue` | recommendations list | 历史列表 |
| `/sport/history/:id` | `SportAdviceDetailView.vue` | recommendation detail | 详情 |
| `/sport/library` | `SportLibraryView.vue` | infos/diseases/types | 运动资料 |
| `/ai/chat` | `views/ai/ChatView.vue` | `api/ai.ts agentChat` | 问答/授权/引用/草稿确认；无历史会话 UI |
| `/:pathMatch(.*)*` | `views/error/NotFound.vue` | — | 404 |

**组件**
- `frontend/src/components/sport/RiskBadge.vue`、`RiskNotice.vue`、`SymptomPicker.vue`、`RecommendationView.vue`。
- 根 `DefaultLayout.vue` 菜单只有概览/健康档案/运动建议/AI 问答。

**API 与类型**
- `frontend/src/api/`：`auth.ts`、`health.ts`、`sport.ts`、`ai.ts`。
- `frontend/src/types/`：`api.ts`、`sport.ts`。
- `frontend/src/utils/`：`request.ts`、`auth.ts`、`format.ts`、`request-error.ts`、`health.ts`、`sport.ts`。
- `frontend/src/stores/user.ts`：user/login/fetchProfile/logout；`hasPerm` 未被页面使用。

**未接线/未完成（UI 事实）**
- `api/auth.ts` 的 `register`、`refreshToken` 无页面调用。
- `api/ai.ts` 的 `listConversations`、`createConversation`、`listMessages` 无 UI 调用；ChatView 只用 `agentChat`，清空仅清前端状态。
- 无用户/角色/菜单管理页面；无注册页。
- 这些不等于后端 API 缺失，也不等于功能已验收。

---

## 7. 数据库地图

迁移目录：`backend/migrations/`；迁移入口：`backend/cmd/migrate/main.go`；Seed 入口：`backend/cmd/seed/main.go`。

| 迁移 | 内容 | 是否建表 |
| --- | --- | --- |
| `000001_init` | 基础账号/权限/健康/运动字典/AI 会话共 13 表 | 是 |
| `000002_seed` | 角色、菜单、运动类型/建议/禁忌演示数据 | 否 |
| `000003_rbac_permissions` | 6 个 `role:*`/`menu:*` 权限位 | 否 |
| `000004_sport_recommendation` | `sport_user_config`、`sport_recommendation` | 是 |
| `000005_knowledge_base` | `knowledge_document`、`knowledge_chunk`、`knowledge_index_version` | 是 |
| `000006_sport_recommendation_draft` | `sport_recommendation_draft` | 是 |

**19 张应用表**
- 账号权限（6）：`sys_user`、`sys_oauth_identity`、`sys_role`、`sys_menu`、`sys_user_role`、`sys_role_menu`。
- 健康（2）：`health_profile`、`health_record`。
- 运动（6）：`sport_type`、`sport_info`、`sport_disease_detail`、`sport_user_config`、`sport_recommendation`、`sport_recommendation_draft`。
- AI（2）：`ai_conversation`、`ai_message`。
- 知识库（3）：`knowledge_document`、`knowledge_chunk`、`knowledge_index_version`。

**映射约定**
- Entity 目录：`backend/internal/model/entity/`；19 个 entity 均手写 `TableName()`，每列显式 `column/type`，索引/外键照抄 migration。
- 公共约定：`backend/internal/model/entity/entity.go`；一致性测试：`backend/internal/model/entity/schema_consistency_test.go`。
- 软删除仅 `sys_user` 与 `ai_conversation`；`health_profile` 一人一档；`sport_user_config` 每人唯一；`sport_recommendation` 保存配置快照。
- 生产环境禁止 AutoMigrate（`docs/database.md:7`、`docs/architecture.md:23`）。
- 实际数据库是否已迁移到最新版本：`NOT_VERIFIED`（本阶段未连接 MySQL）。

---

## 8. RAG 地图

**Python 入口**：`rag/app/main.py` → FastAPI `create_app`；路由在 `rag/app/api/routes.py`。

**10 个路由（含 `/health` 与 `GET /internal/v1/rerank/status`；以 `rag/app/api/routes.py` 为准）**

| 方法 | 路径 | `X-Internal-Token` | 处理函数（定义行） |
| --- | --- | --- | --- |
| GET | `/health` | 不需要 | `health`（:89） |
| POST | `/internal/v1/documents/parse` | 需要 | `parse_endpoint`（:115） |
| POST | `/internal/v1/documents/chunk` | 需要 | `chunk_endpoint`（:139） |
| POST | `/internal/v1/documents/process` | 需要 | `process_endpoint`（:179） |
| POST | `/internal/v1/index/build` | 需要 | `build_index_endpoint`（:221） |
| POST | `/internal/v1/retrieval/vector` | 需要 | `vector_search_endpoint`（:233） |
| POST | `/internal/v1/retrieval/hybrid` | 需要 | `hybrid_search_endpoint`（:248） |
| POST | `/internal/v1/retrieval/bm25` | 需要 | `bm25_search_endpoint`（:266） |
| POST | `/internal/v1/retrieval/rerank` | 需要 | `rerank_endpoint`（:281） |
| GET | `/internal/v1/rerank/status` | 需要 | `rerank_status_endpoint`（:303） |

统计口径：10 = 1 个无需 token 的 `/health` + 9 个 `/internal/v1/*`；除 `/health` 外均由 `require_internal_token`（`routes.py:65-75`）保护，缺失或错误 token 均 fail-closed。

**模块**
- 解析/清洗/切块：`rag/app/` 下 parser/cleaner/chunker 相关模块。
- 索引与检索：`index_service.py`、`registry.py`、FAISS 与 BM25；RRF 融合；可选 Cross-Encoder rerank。
- 配置（Python Sidecar）：`rag/app/config.py:61-104`，默认 `index_root=data/indexes`、`bge-small-zh-v1.5`（512 维）、`rrf_k=60`、FAISS/BM25 top_n=40、`rerank_enabled=True`（`config.py:92,204`）、`bge-reranker-base`。该默认值只说明 Python 配置启用，不等于模型已下载、已加载或当前部署已执行。
- Go 侧客户端：`backend/internal/rag/client.go` 只实现 `Hybrid`（:172）、`Rerank`（:185）、`Status`（:200）三个方法；生产检索链实际使用 `Hybrid`，启用 rerank 时使用 `Rerank`；`Status` 仅见 `client_test.go:264`，本阶段未发现生产调用点。其余 Python 端点未接入 Go 客户端，本阶段不据此判定死代码。

**Rerank 状态口径（PHASE 18-R1）**
- Python 默认启用且具备调用路径：`RerankService` 懒加载（`rag/app/main.py:51-54`、`rag/app/rerank/service.py:65,115-140`），首次调用时才加载 `bge-reranker-base`；加载失败置 `failed` 并返回 503，`rerank_preload` 默认 False。
- Go 配置默认关闭，且仓库部署配置显式关闭：`backend/internal/config/config.go:328-333,343-346` 在未配置时默认 false；`backend/configs/config.yaml:60` 为 `rerank_enabled: false`（`cmd/api/main.go:28` 默认加载该文件）；`bootstrap/app.go:68-75` 注入；`knowledge_retrieval_service.go:179-189` 关闭时只走 hybrid+RRF，`:218` 开启才调 `/retrieval/rerank`，`:222-225` 失败降级回 RRF。
- 当前状态：Python 配置默认启用、Go 代码未配置时默认 false、仓库 `configs/config.yaml:60` 显式 false、静态调用路径存在 = `VERIFIED_STATIC`；按仓库配置，普通问答不会触发 rerank；若实际进程以 `AIH_RAG_RERANK_ENABLED=true` 覆盖则可能启用，当前运行时环境、模型是否下载/可加载、是否实际调用并成功 = `NOT_VERIFIED`。不得把配置启用写成模型已运行，也不得把仓库配置 false 写成所有部署一定关闭。
- 业务链实际调用：普通问答与 Agent `KNOWLEDGE_QA` 共用 `AIService.Chat` 的检索入口（`ai_service.go:255`；Agent 直达见 `ai_agent_service.go:94-104`）；在仓库配置 `rerank_enabled: false` 下，`knowledge_retrieval_service.go:179-189` 直接返回 hybrid+RRF，不进入 `:218` 的 rerank 调用。

**索引与数据**
- 默认索引目录 `rag/data/indexes/public/1..4` 为历史纯向量索引，无 BM25 产物；若 active 指向这些目录，`search_hybrid` 会抛 `index_unavailable`（PHASE 15 P1-2，PHASE 16 明确未处理）。
- 混合索引产物在 `rag/data/indexes-step3b/3c/step4/step4fix`；DB 中 active 版本指向何处：`UNKNOWN`（未连库）。
- 知识导入强制 public/draft；审核通过后才可检索。

**部署与验收**
- `deploy/docker-compose.yml` 没有 RAG 服务，也没有给 API 注入 `AIH_RAG_BASE_URL/AIH_RAG_TOKEN`；Go 默认 `127.0.0.1:18082`，Python 注释默认 `127.0.0.1:18080`；RAG 无 Dockerfile。
- 因此“代码存在”“静态调用关系存在”均已核实；**“服务实际运行并联通”为 NOT_VERIFIED**。
- `PHASE 15` RAG 质量审计：CONDITIONAL PASS（P1-1 无相关性阈值；P1-2 legacy 索引缺 BM25）。
- `PHASE 16` 证据相关性门控：BLOCKED，未修复。

---

## 9. 构建与部署地图

| 文件 | 作用 | 关键事实 |
| --- | --- | --- |
| `backend/Dockerfile` | 后端 Linux 镜像 | `golang:1.27-alpine` 构建；`CGO_ENABLED=0 GOOS=linux`；`COPY . .`；运行阶段 `alpine:3.20`，非 root uid 10001 |
| `frontend/Dockerfile` | 前端构建 + nginx | `node:22-alpine` 下 `npm install`、`npm run build`；`nginx:1.27-alpine` 提供 dist |
| `deploy/docker-compose.yml` | 本地全栈编排 | mysql 8.0、redis 7-alpine、migrate（`migrate/migrate:v4.17.1`，只读挂 migrations）、api、web；**无 rag** |
| `deploy/nginx.conf` | Web 入口 | history fallback；`/api/` → `api:8080`，SSE buffering off；`/healthz` |
| `backend/cmd/migrate` | 迁移入口 | 生产禁用 AutoMigrate，使用 golang-migrate |
| `backend/cmd/seed` | 演示数据入口 | 默认 dry-run；仅允许 `_dev/_demo` 库、回环主机；`-yes` 才写 |
| `Makefile` | 开发命令 | api/web/tidy/build/fmt/vet/test/seed/swag/migrate-*/up/down/logs/ps；`build` 输出 Windows `backend/bin/ai_health.exe` |

**构建上下文风险（PHASE 13 U2 证据）**
- `backend/` 无 `.dockerignore`，根目录也无；`frontend/.dockerignore` 存在。
- `backend/Dockerfile` 的 `COPY . .` 会把 `backend/.tmp`（约 478 MB、3,278 文件）等带入 build stage；源码本身约 1.5 MB（排除缓存），上下文总计约 479.6 MB。
- `backend/.tmp` 含旧 `api*.exe`、本地凭据文件、历史报告/探针脚本；这些不应进入构建上下文，更不能作为 Linux 构建/运行证据。
- 最终运行镜像只 `COPY` 二进制与 `configs`，旧文件不会进最终镜像；但会进入 build stage、构建缓存与传输上下文。
- 结论：若未来授权构建，应先建立最小构建上下文白名单或新增 `.dockerignore`（需单独授权，本阶段未改）。

**当前 Docker 状态**
- `PHASE 13 U2`（2026-11-27 18:05 起）：Docker CLI 可用，但 Engine 只读命令均返回 `permission denied while trying to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine`（RC=1），故该次探测为 `BLOCKED`。这是最近可核验证据；本阶段未执行 Docker 命令，当前会话状态 `UNKNOWN`（未重新验证）。
- 既有容器 `114c608b3d0a`（`elegant_poitras`，`golang:1.27.4-bookworm`，`Exited(0)`）属于外部资源，未做 start/stop/restart/rm/exec/logs/inspect。
- `PHASE 8E` 源码挂载/Go 构建仍 `BLOCKED`；`PHASE 13 U1`（2026-11-27 13:54）仅以 `--pull=never` 在既有 playwright 镜像中执行 `printf`，无项目挂载、无 Go 构建，不构成挂载或构建授权。
- Windows Go 构建结果不得作为 Linux Docker 构建/运行证据。

---

## 10. 测试地图

| 类型 | 位置/命令 | 依赖 | 当前状态 |
| --- | --- | --- | --- |
| Go 单元测试 | `backend/internal/**/*_test.go`（约 83 个，排除 `backend/.tmp`） | 纯单元用例无外部服务；部分按 DSN/Redis 环境变量 skip | 本阶段未运行；历史结果只作参考 |
| Go DB 集成 | `repository/repo_test.go`、`model/entity/schema_consistency_test.go`、部分 service/router 测试 | `AIH_TEST_MYSQL_DSN`；未设置时 skip | 未运行；数据库未连接 |
| Go Redis 集成 | `router/authz_test.go`、部分 auth/service 测试 | `AIH_TEST_REDIS_ADDR`；未设置时 skip | 未运行 |
| Go HTTP | `backend/internal/router/*_http_test.go` | 部分需 DB/Redis | 未运行 |
| Python RAG | `rag/tests/test_*.py`（18 文件） | Python 依赖、模型/索引；部分用 fake | 未运行 |
| 前端类型检查 | `npm run type-check`（`vue-tsc --noEmit`） | Node 22 | 本阶段未运行；PHASE 14 历史通过 |
| 前端构建 | `npm run build`（`vue-tsc --noEmit && vite build`） | Node 22；PHASE 14 曾因 esbuild spawn EPERM 失败 | `NOT_VERIFIED` |
| 前端单元测试 | 无框架/脚本 | — | 不存在 |
| 真实 DeepSeek | 无自动测试 | API Key、网络、授权 | 禁止/未运行 |

**原则**：不得为了编写/更新地图运行测试；不得把 skip 当作 PASS；不得把 Windows 构建结果当 Linux 证据。

---

## 11. 文档地图

### 11.1 当前事实文档
- `README.md`：项目总览、启动、19 表、AI 供应商、部署约束。**注意 `:170-172` 关于“健康管理前端仍为占位”的描述已过时**，其余总览可用。
- `docs/architecture.md`：分层、依赖方向、关键决策、中间件顺序，基本与源码一致。
- `docs/database.md`：19 表、关联、连接/事务、知识库表，准确。
- `docs/api.md`：接口清单与鉴权；大部分准确，但 `:1025-1028` 明确记录 60007 映射差异 `IMPLEMENTATION GAP — NOT FIXED`。
- `docs/ai.md`：DeepSeek、预算、Agent/RAG 设计；`:254` 关于“健康档案前端仍为占位/运动资料仍为桩”部分过时。
- `docs/health-privacy.md`：隐私检查清单；`:81` 与 `:94` 关于“AI 模块仍为 stub/第三方模型未接入”已过时（PHASE 14 已有受控上下文与逐次授权；外部模型治理仍 PENDING）。
- `docs/seed.md`：Seed 安全限制与演示数据，准确。

### 11.2 架构与业务设计
- `docs/architecture.md`、`docs/ai.md`、`docs/database.md`、`docs/api.md`、`docs/health-privacy.md`、`docs/seed.md`。

### 11.3 安全与隐私约束
- `AGENTS.md`（常驻规则）、`docs/health-privacy.md`、`docs/seed.md`、`docs/api.md` 的鉴权/内部 token 章节。

### 11.4 历史阶段报告
- `docs/phase*.md` 共 74 个；属于项目证据，**保留原样，不批量修改**。
- 引用时必须标注阶段与日期，例如“PHASE 16（2026-11-27）结论 BLOCKED”。

### 11.5 临时/待更新
- `docs/README.md`：索引停留在 phase9/phase10，缺 PHASE 11–18 入口；`:60-61` Swagger 说明与实现不符（项目未注册 swagger 路由）。
- `docs/phase17-legacy-code-inventory-report-2026-11-27.md`：代码清理候选证据，属于 T3，不是执行授权。
- 本图与 `docs/phase18-ai-code-map-report-2026-11-27.md`：PHASE 18 交付。

---

## 12. DSH 分层阅读规则

### T0：所有任务必读

1. `AGENTS.md`
2. `README.md` 中当前有效的项目总览（忽略已标注过时段落）
3. `docs/AI-CODE-MAP.md`（本文件）
4. 当前阶段 Prompt
5. 当前阶段直接涉及的冻结决策（S3-F-002、PHASE 14 逐次授权、PHASE 16 门控 BLOCKED、PHASE 8E BLOCKED）

**不要**默认读取全部 `docs/`。

### T1：当前任务必读（首轮 5–15 个核心文件）

| 任务类型 | 首轮文件 |
| --- | --- |
| 健康档案/记录 | `v1_health.go`、`health_handler.go`、`health_service.go`、`health_rule.go`、`health_repo.go`、health DTO、`ProfileView.vue`、`api/health.ts`、相关测试 |
| 运动 | `v1_sport.go`、`sport_handler.go`、`sport_service.go`、`sport_risk.go`、`sport_advice.go`、`sport_repo.go`、sport DTO、相关 sport view/API、`sport_advice*_test.go` |
| RAG/知识问答 | `ai_handler.go`、`ai_service.go`、`knowledge_retrieval_service.go`、`internal/rag/client.go`、`rag/app/api/routes.py`、`rag/app/services/index_service.py`、`rag/app/config.py`、`ai_service_test.go`、`rag/tests/test_retrieval.py` |
| Agent/AI 授权 | `ai_agent_service.go`、`ai_service.go`、`ai_safety.go`、`health_context.go`、`sport_advice.go`、`internal/ai/llm/*`、对应测试 |
| Docker/部署 | `backend/Dockerfile`、`frontend/Dockerfile`、`deploy/docker-compose.yml`、`deploy/nginx.conf`、`config.go` 相关段、`cmd/migrate`、`cmd/seed`、`docs/seed.md` |
| 权限/认证 | `v1_auth.go`、`v1_system.go`、`middleware/auth.go`、`middleware/perm.go`、`auth_handler.go`、`user/role/menu handler`、`auth_service.go`、`user/role/menu service`、对应 repo、`authz_test.go` |
| 数据库/Entity | 最新 migration、`backend/internal/model/entity/`、`docs/database.md`、对应 repo、`schema_consistency_test.go` |
| 前端页面 | `frontend/src/router/index.ts`、目标 view、对应 `api/*.ts`、`types/*`、`utils/request.ts`、`stores/user.ts` |
| 知识导入/索引 | `v1_internal.go`、knowledge 三个 handler、`knowledge_import_service.go`、`knowledge_index_service.go`、`knowledge_repo.go`、`rag/app/api/routes.py`、`index_service.py`、对应测试 |

若首轮证据不足，再有针对性扩展；不得为了满足数量限制而漏掉安全、隐私、数据隔离检查。

### T2：按需参考

- `docs/api.md`、`docs/database.md`、`docs/ai.md`、`docs/health-privacy.md`、`docs/seed.md`。
- 对应业务的历史设计/决策章节。
- 只在任务涉及该主题时读取。

### T3：历史证据

- `docs/phase*.md`、历史验收报告、故障分析、环境调查。
- 只在需要恢复历史决策、当前任务依赖历史验收证据、确认限制是否仍有效、用户明确要求追溯时读取。
- 引用时必须标注阶段和日期；不得把历史 PASS 当当前 PASS。

### T4：禁止默认读取

- `backend/.tmp/`、`backend/.gobuild/`
- `go_newcache/`、`go_newtmp/`、`go_tmp_r1/`、`tmp_go_*`、`tmp_pip_*`
- `rag/.venv/`、`rag/data/`
- `node_modules/`、`dist/`、`__pycache__/`
- 旧二进制、未知临时目录、用户未提交的大型 untracked 区域

只有任务明确需要、用户已授权且读取边界清楚时，才做针对性检查；**禁止为了减少阅读量删除这些文件/目录**。

---

## 13. DSH 任务阅读流程

1. 阅读 T0。
2. 根据任务类型选择 T1，首轮控制在 5–15 个核心文件。
3. 需要接口/表/隐私/部署事实时读 T2。
4. 只有确有历史依据需求时才读 T3。
5. 不默认读 T4。
6. 在执行报告中列出实际读取的核心文件范围。
7. 超出初始范围时说明原因（例如发现新调用链、需要核对隐式依赖）。
8. 发现新调用关系时更新本图，但必须遵守当阶段授权；不得借更新地图修改源码。

优先使用目录定位、精确符号搜索、路由定位、调用链追踪、定向读取；避免重复全文扫描。

---

## 14. 当前状态矩阵

| 项目 | 状态 | 证据/说明 |
| --- | --- | --- |
| 后端启动链 | `VERIFIED_STATIC` | `cmd/api/main.go`、`bootstrap/app.go`、`router/router.go` |
| Auth 路由与调用链 | `VERIFIED_STATIC` | `v1_auth.go`、auth handler/service |
| 权限中间件/权限位 | `VERIFIED_STATIC` | `v1_system.go`、`middleware/perm.go` |
| Health 路由与 uid 隔离 | `VERIFIED_STATIC` | `v1_health.go`、`health_service.go`、`health_repo.go` |
| Sport 直接 API 授权 | `VERIFIED_STATIC` | `sport_advice.go:74`、PHASE 14 报告 |
| Sport 草稿确认模型 | `VERIFIED_STATIC` | `sport_advice.go:146-230` |
| 三 AI 意图与固定分发 | `VERIFIED_STATIC` | `ai_agent_service.go:15-65` |
| KNOWLEDGE_QA 引用校验 | `VERIFIED_STATIC` | `ai_service.go:531-592` |
| 无证据不调模型 | `VERIFIED_STATIC`（代码）/ `NOT_VERIFIED`（运行） | `finishNoEvidence`；测试未在本阶段运行 |
| PERSONAL_HEALTH 逐次授权 | `VERIFIED_STATIC` | `ai_agent_service.go:106-139`、`health_context.go` |
| RAG 相关性门控 | `BLOCKED` | PHASE 16 报告；无可靠阈值，RRF 非相关性 |
| RAG 代码与静态调用 | `VERIFIED_STATIC` | Go client、Python 10 端点（含 health 与 rerank/status） |
| RAG 容器部署/联通 | `NOT_VERIFIED` | Compose 无 rag；端口/地址不一致；未运行 |
| 19 表与 Entity 映射 | `VERIFIED_STATIC` | migrations、entity、`docs/database.md`、一致性测试 |
| 数据库实际迁移状态 | `NOT_VERIFIED` | 本阶段未连接 MySQL |
| 前端页面/路由 | `VERIFIED_STATIC` | `router/index.ts`、views |
| 前端类型检查/构建 | `NOT_VERIFIED` | 本阶段未运行；PHASE 14 历史 type-check 通过、build 曾 EPERM |
| 前端历史会话 UI | `NOT_VERIFIED` / 缺口 | API 存在，ChatView 未接线 |
| 管理端用户/角色/菜单 UI | 缺口 | 前端无对应页面；API 存在 |
| Docker Engine 可达性 | `UNKNOWN`（最近证据 `BLOCKED`） | PHASE 13 U2（2026-11-27 18:05 起）named pipe 权限拒绝；本阶段未重探，当前会话状态未重新验证 |
| Linux Go 构建通道 | `BLOCKED` | PHASE 8E；U1 仅无挂载最小容器 |
| 历史阶段状态 | 见报告 | PHASE 14 CONDITIONAL PASS、15 CONDITIONAL PASS、16 BLOCKED、17 PASS（盘点） |

---

## 15. 维护规则

1. **何时更新**：路由、handler、service、repository、AI 调用链、Docker/Compose、migration、测试入口发生变化时，在对应阶段同步更新本图；不要求每个小改动都更新。
2. **证据要求**：每条新增/修改的调用链必须给出真实文件路径与行号（可用 `:行号`），不能凭预期架构补全。
3. **状态要求**：未运行就写 `NOT_VERIFIED`；无法访问就写 `BLOCKED`；不能确认就写 `UNKNOWN`。不得把静态关系写成运行时通过。
4. **冻结状态**：PHASE 16 relevance gate、PHASE 8E、RAG 部署缺口等未解决项，除非有新阶段证据，否则不得删除或改成已解决。
5. **历史报告**：只新增引用，不批量改写；过时事实在“文档地图”标注，不直接改历史报告。
6. **轻量原则**：本图保持导航与调用链级别，不复制完整源码；单节膨胀时优先链接具体文件。
7. **变更记录**：每次更新在文件顶部更新基线与日期；必要时在本节追加一行“YYYY-MM-DD：变更摘要”。

---

## 16. 快速定位索引

- 后端入口：`backend/cmd/api/main.go`
- 路由总装：`backend/internal/router/router.go`
- 依赖装配：`backend/internal/bootstrap/app.go`
- 统一响应/错误：`backend/internal/pkg/`（响应封装与错误码）
- 前端入口：`frontend/src/main.ts`、`frontend/src/App.vue`
- 前端路由：`frontend/src/router/index.ts`
- 前端请求封装：`frontend/src/utils/request.ts`
- 数据库迁移：`backend/migrations/`
- Seed：`backend/cmd/seed/main.go`
- RAG 入口：`rag/app/main.py`
- 部署：`deploy/docker-compose.yml`、`deploy/nginx.conf`

---

*本文件由 PHASE 18 建立。所有 `VERIFIED_STATIC` 结论均基于 2026-11-27 工作区源码；运行时结论必须另有证据。*
