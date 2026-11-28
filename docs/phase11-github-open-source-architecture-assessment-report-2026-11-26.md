# PHASE 11 — GITHUB OPEN-SOURCE REFERENCE & ARCHITECTURE IMPROVEMENT ASSESSMENT REPORT

**项目：** 智能健康管理平台（ai_health）  
**阶段：** PHASE 11 — GitHub 开源参考与架构改善评估（只读）  
**报告日期：** 2026-11-26  
**基线分支 / HEAD：** main / ef7859d655683f63aad939193440bad2ac6e6aa4  
**报告路径：** docs/phase11-github-open-source-architecture-assessment-report-2026-11-26.md

**阶段结论：** CONDITIONAL PASS  
**项目架构结论：** 现有 router → handler → service → repository 分层、Go + Python RAG Sidecar、Vue 3 + Element Plus 前端和 19 张应用表的主体设计适合毕业设计范围；不建议引入新的 Agent 框架、RAG 框架、LLM Gateway、数据库、向量数据库、消息队列或前端框架。应以修复现有代码和补齐部署闭环为主。  
**运行时结论：** BLOCKED。PHASE 8E 的 Linux Docker Go 构建执行通道仍未解除；本阶段未执行 Go 编译/测试、前端构建、Docker 构建/Compose、数据库、Redis 或真实 DeepSeek 调用。

> 本报告中的“建议”均为评估结论，不代表已经实施。除本报告文件外，本阶段未修改任何项目文件。

---

## 0. 事实标记与证据口径

| 标记 | 含义 |
|---|---|
| 【源码事实】 | 本阶段直接阅读仓库源码、配置、Migration、测试或 Git 状态确认 |
| 【GitHub 事实】 | 通过 GitHub API / raw README / 仓库目录树核验，核验日期 2026-11-26 |
| 【评估推论】 | 基于事实作出的架构判断，未通过运行时验证 |
| 【UNVERIFIED】 | 本阶段无法核实，或需要单独执行授权才能验证 |

本阶段没有克隆任何 GitHub 仓库，没有下载依赖，没有运行构建或测试。GitHub 仓库的最近提交时间、star/fork、许可证、README 与目录结构已核验；Release 明细、Issue 讨论质量、生产使用规模和完整源码审计未全部核验，涉及处明确标注。

---

## 1. 执行摘要

### 1.1 本阶段做了什么

1. 重新核对当前 Git 基线、工作区状态和 PHASE 10 后的文档变化。
2. 只读复查当前项目的架构、业务缺口、部署文件和关键调用链。
3. 通过 GitHub API 和 raw README/目录树核验 8 个候选仓库，重点核验 3 个与当前项目最相关的项目。
4. 对每个已识别缺口比较 A/B/C/D 四种方案：修复现有实现、借鉴设计、引入小型库、引入完整项目。
5. 形成 P0/P1/P2/P3 改善清单、最小化路线、影响评估和验收标准。

### 1.2 核心结论

- 不需要引入新的 AI 基础设施。当前项目已有 Go 侧 Agent 编排（约 247 行）、RAG Sidecar、引用校验、调用预算、限流和健康数据上下文白名单。引入 Agent/RAG 框架、独立 LLM Gateway、向量数据库或消息队列，收益低于新增的依赖、部署和答辩解释成本。
- 最值得借鉴的是三个“设计参考”，不是三个“依赖”：
  1. AtlasRAG：权限感知检索（public/private、owner/tenant、fail-closed）与检索前授权边界。
  2. production-rag-assistant：逐句引用、引用核验、证据不足时拒答，以及“核验器故障时不得静默通过”。
  3. lumen-rag：检索/问答评估集、Recall@K/MRR/nDCG、拒答率和 CI 回归门槛。
- 最值得先做的不是“加框架”，而是补齐四个真实缺口：
  1. 直接运动建议接口缺少单独的健康数据授权（P1）。
  2. 配额耗尽未按冻结目标映射为 60007 / HTTP 429（P1）。
  3. 健康档案前端仍是占位页，且 TypeScript 类型与后端 DTO 不一致（P1）。
  4. Docker 交付闭环仍缺 RAG Sidecar、预算 Epoch/Ledger 持久化和安全 JWT 注入（P1，受 PHASE 8E 阻塞）。
- 隐私治理存在未决冲突（P1，治理问题，不是代码问题）：当前 Agent 在用户逐次授权后，会把白名单健康指标放入 LLM 上下文；仓库 AGENTS.md 和 docs/health-privacy.md 的现有表述仍要求健康数据不直接进入第三方 LLM 上下文。必须由用户明确选择“允许最小指标进入 DeepSeek 并更新文档”或“个人健康咨询不调用外部 LLM”。
- 没有发现 P0 级跨用户越权、SQL 注入或密钥泄露证据。唯一需要强调的是：若项目治理把“任何未单独授权的健康数据读取”一律视为 P0，则“直接运动建议”应升级为 P0；本报告按 PHASE 9 口径暂列 P1，并在风险表中说明升级条件。
- 不需要数据库 Migration。本报告建议的所有 P1/P2 改动均可复用现有 19 张表；数据库结构保持不变。

### 1.3 阶段边界

| 项目 | 结果 |
|---|---|
| 修改生产代码 | 未执行 |
| 修改测试代码 | 未执行 |
| 修改 Migration / 数据库 | 未执行 |
| 修改 Dockerfile / Compose / 配置 | 未执行 |
| 新增/升级依赖 | 未执行 |
| Go build / Go test | 未执行 |
| 前端 build / lint / test | 未执行 |
| Docker build / Compose / 容器操作 | 未执行 |
| MySQL / Redis 连接 | 未执行 |
| 真实 DeepSeek 调用 | 未执行 |
| Git 写操作 | 未执行 |
| 克隆 GitHub 仓库到项目目录 | 未执行 |
| 除本报告外的文件写入 | 未执行 |

---

## 2. 当前项目架构基线

### 2.1 仓库与技术栈

【源码事实】

| 层 | 技术 | 位置 |
|---|---|---|
| 后端 | Go 1.27.4、Gin、GORM、Viper、Zap、JWT、go-redis | backend/ |
| 前端 | Vue 3.5、TypeScript 5.6、Element Plus 2.8、Vite 5、Pinia、Axios | frontend/ |
| RAG Sidecar | Python 3.11/3.12、FastAPI、FAISS、BM25、RRF、可选 rerank | rag/ |
| 数据库 | MySQL 8.0，19 张应用表 | backend/migrations/ |
| 缓存 | Redis 7 | deploy/docker-compose.yml |
| 部署 | Docker Compose、Nginx | deploy/ |
| 文档 | 架构、API、数据库、AI、隐私、阶段报告 | docs/ |

### 2.2 后端分层与调用链

【源码事实】后端保持 router → handler → service → repository：

~~~text
Gin Router
  ├─ middleware: RequestID → Logger → Recovery → CORS → RateLimit → JWTAuth → RequirePerm
  ├─ handler: 参数绑定、UID 获取、响应封装
  ├─ service: 业务规则、授权、AI/RAG/运动编排
  ├─ repository: GORM 查询、用户范围过滤
  └─ model/entity + DTO
~~~

关键路由：

- 认证：backend/internal/router/v1_auth.go
- 健康：backend/internal/router/v1_health.go:11-27
- 运动：backend/internal/router/v1_sport.go:15-30
- AI：backend/internal/router/v1_ai.go:15-23
- 内部知识库：backend/internal/router/v1_internal.go:12-35
- 管理端用户/角色/菜单：backend/internal/router/v1_system.go:21-58

身份边界：【源码事实】handler/bind.go:42-49 从 consts.CtxUID 读取 UID；JWT 中间件写入上下文（middleware/auth.go:29-83）。未发现从请求体、query 或 URL 直接信任 UID 的生产路径。

### 2.3 AI / RAG / Agent 链路

【源码事实】

~~~text
POST /api/v1/ai/agent/chat
  → AIAgentService.Chat
      ├─ classifyAgentIntent（关键词规则）
      ├─ CLARIFY：直接返回澄清问题
      ├─ KNOWLEDGE_QA → AIService.Chat → RAG 检索 → LLM → 引用校验
      ├─ PERSONAL_HEALTH
      │    ├─ 先判断 HealthDataConsent
      │    ├─ 未授权：ConsentRequired=true，直接返回，不读取健康数据
      │    ├─ 已授权：HealthContextBuilder（90 天、7 项指标白名单）
      │    └─ ChatWithSensitiveContext（历史脱敏、检索问题泛化）
      └─ SPORT_RECOMMENDATION
           ├─ 先判断 HealthDataConsent
           ├─ 已授权：SportService.GenerateRecommendation
           └─ 生成草稿，用户确认后才持久化正式建议
~~~

RAG Sidecar 边界：

- Go 后端通过 backend/internal/rag/client.go 调用内部 HTTP API。
- Python 侧 rag/app/ 负责解析、切片、Embedding、FAISS/BM25、RRF、可选 rerank。
- Python 不连接 MySQL；文档/权限/引用真实性最终由 Go 侧数据库校验。

### 2.4 数据库与 Migration

【源码事实】backend/migrations/ 共 6 组：

| Migration | 内容 |
|---|---|
| 000001_init | 13 张基础表（用户、角色、菜单、健康档案/记录、运动字典、AI 会话/消息等） |
| 000002_seed | 初始数据 |
| 000003_rbac_permissions | RBAC 权限 |
| 000004_sport_recommendation | 运动用户配置、正式运动建议 |
| 000005_knowledge_base | 知识文档、切片、索引版本（向量在 FAISS，不在 MySQL） |
| 000006_sport_recommendation_draft | 运动建议草稿 + source_draft_id 唯一约束 |

静态统计为 19 张应用表。本阶段未执行 Migration，未连接 MySQL。

### 2.5 前端页面现状

【源码事实】

| 页面 | 状态 |
|---|---|
| LoginView.vue | 真实登录；无注册表单 |
| DashboardView.vue | 4 个静态卡片；仅获取用户信息；健康记录卡片指向占位页 |
| health/ProfileView.vue | 占位页：注释“后端 HealthService 尚未实现（返回 10003）”，无表单/API |
| ai/ChatView.vue | 真实问答、引用、授权面板、运动草稿确认；无会话列表/历史恢复 |
| sport/* | 运动首页、配置、建议、历史、详情、资料库基本完整 |
| DefaultLayout.vue | 4 个侧边栏入口：概览、健康档案、运动建议、AI 问答 |
| 管理端用户/角色/菜单 | 后端有接口，前端无页面 |

### 2.6 部署结构

【源码事实】deploy/docker-compose.yml 当前 5 个服务：

~~~text
mysql (8.0) → redis (7-alpine) → migrate (migrate/migrate) → api (Go) → web (Nginx)
~~~

当前缺口：

- 没有 rag Sidecar 服务，也没有 rag/Dockerfile。
- 没有 /app/budget 挂载或 Ledger 持久化卷；真实 AI 的严格预算初始化会 fail-closed。
- AIH_JWT_SECRET 有公开默认值 please-change-me-to-a-32-bytes-secret（deploy/docker-compose.yml:76）。
- AIH_AI_PROVIDER 默认 mock（:78）；真实 DeepSeek 的 model/base_url 白名单要求 deepseek-flash + https://api.deepseek.com，与示例默认值不一致。
- 固定 container_name 和宿主端口，重复启动/共存时容易冲突。

### 2.7 Git 基线

【源码事实】执行前：

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- git status --porcelain：183 行（51 个已跟踪修改 + 132 个未跟踪条目）
- 本阶段目标报告此前不存在。

未跟踪条目包含 rag/、frontend/src/views/sport/、知识库相关后端文件、阶段报告、缓存/临时目录等。PHASE 10 对 README.md 与 docs/*.md 的修改属于已有工作区变化，本阶段未修改。

---

## 3. 当前代码实际缺口

### 3.1 缺口清单

| ID | 缺口 | 证据 | 严重度 | 状态 |
|---|---|---|---|---|
| G1 | 直接运动建议接口无单独健康数据授权 | backend/internal/dto/request/sport.go:38-48 仅有 symptomFlags；backend/internal/service/sport_advice.go:55-67 直接调用 risk.Analyze；backend/internal/router/v1_sport.go:20-21 暴露两个生成入口 | P1 | 【源码事实】 |
| G2 | 配额耗尽未映射为冻结的 60007 / 429 | backend/internal/pkg/errcode/errcode.go AI 段到 60006；backend/internal/service/ai_service.go:776-798 返回原始 llm.Error；backend/internal/pkg/response/response.go:41-58 只映射 *errcode.Error | P1 | 【源码事实】 |
| G3 | 健康档案前端占位、类型不一致 | frontend/src/views/health/ProfileView.vue:2-3,14-20；frontend/src/types/api.ts:41-56 与 backend/internal/dto/response/health.go:14-42、:185-191 不一致 | P1 | 【源码事实】 |
| G4 | RAG Sidecar 未容器化，端口/令牌/模型不一致 | deploy/docker-compose.yml 无 rag；rag/app/main.py:1 写 18080；backend/configs/config.yaml 用 18082；无 rag/Dockerfile；compose 未注入 AIH_INTERNAL_TOKEN | P1 | 【源码事实】 |
| G5 | 预算 Epoch/Ledger 未持久化，真实 AI 无法按当前 compose 启动 | backend/internal/ai/callcounter/epoch.go:16 固定 /app/budget/epoch.json；compose 无该挂载；bootstrap/app.go:125-148 严格模式 fail-closed | P1 | 【源码事实】 |
| G6 | JWT 默认密钥可被直接部署 | deploy/docker-compose.yml:76 | P1 | 【源码事实】 |
| G7 | 健康数据进入 LLM 与现有隐私文档冲突 | service/ai_agent_service.go:134 使用 ChatWithSensitiveContext；service/ai_service.go:276-282 将上下文追加到 LLM 请求；AGENTS.md 与 docs/health-privacy.md 仍禁止健康数据直接进入第三方 LLM | P1 | 【源码事实】+ 治理未决 |
| G8 | AI 会话历史前端缺失 | 后端 v1_ai.go:19,21 有详情/删除；前端 api/ai.ts 只包装列表/创建/消息，ChatView.vue 不恢复历史 | P2 | 【源码事实】 |
| G9 | Dashboard 无真实健康数据 | DashboardView.vue:14-19 4 个静态卡片；无 summary/trends 调用 | P2 | 【源码事实】 |
| G10 | 运动资料 POST/PUT 为未实现接口 | backend/internal/handler/sport_handler.go:181-189 返回 ErrNotImpl；前端资料库只读 | P2 | 【源码事实】 |
| G11 | RAG 评估无回归门槛/CI | rag/eval/run_retrieval_eval.py、run_qa_eval.py 存在；无 CI；无阈值校验 | P2 | 【源码事实】 |
| G12 | Agent 意图仅关键词规则，缺边界测试 | ai_agent_service.go:47-65；测试只覆盖部分 PERSONAL 授权 | P2 | 【源码事实】 |
| G13 | 前端 lint/test 脚本不可执行 | frontend/package.json:6-12 有 lint，但 devDependencies 无 eslint；无 test/vitest 脚本 | P2 | 【源码事实】 |
| G14 | 引用只到 chunk 级，非逐句/逐引文核验 | ai_service.go:531-587 校验 chunk 在当前上下文且文档公开；模型只输出 chunk_id + reason | P3 | 【源码事实】 |
| G15 | 无 CI、无容器化集成测试、无调用追踪 | 仓库无 .github/workflows；无 testcontainers；无 OTel | P3 | 【源码事实】 |

### 3.2 关键缺口的准确描述

#### G1：直接运动建议缺少“本次授权”

POST /api/v1/sport/recommendations 与 POST /api/v1/sport/recommendation-drafts 都调用同一个 GenerateRecommendation。请求 DTO 只有 symptomFlags 和保护字段，没有 healthDataConsent。服务层在生成风险分析和健康快照前，没有检查任何授权标志。

对比：Agent 路径在 ai_agent_service.go:146-149 明确先检查 req.HealthDataConsent，未授权直接返回 ConsentRequired=true，之后才调用 GenerateRecommendation。

结论：这不是跨用户越权（UID 来自 JWT），也不是把健康数据发给第三方（直接运动路径不调用 LLM），但确实违反了“每次个人咨询单独授权”的产品约束。用户点击“生成建议”是否可被视为授权，当前没有明确记录或 UI 提示，因此应补齐显式授权，而不是依赖默认行为。

#### G2：60007 映射缺口

冻结约束要求额度超限返回 60007 / HTTP 429 且不可重试。当前：

- errcode.go AI 错误码到 60006，没有 60007。
- mapLLMError 对 KindQuota 返回原始 *llm.Error。
- response.Fail 只识别 *errcode.Error，其他错误落到 HTTP 500 + body code 500。

因此预算耗尽会表现为“服务器内部错误”，而不是可解释的“额度已用尽”。这是接口契约缺口，不是预算算法错误；本阶段不建议改动额度、计量或重试语义。

#### G3：健康前端与类型

后端健康模块已实现档案、记录、摘要、趋势等接口；前端 ProfileView.vue 仍显示“后端 HealthService 待实现”。同时：

- 后端 DECIMAL 字段以两位小数字符串返回（health.go:185-191），前端类型声明为 number。
- 前端缺少 birthDate、visionLeft/Right、sleepQuality、smoking、drinking、exercise、foodPreferences、dailyWaterMl、medicalHistory、allergyHistory 等字段。
- HealthRecord.recordType 在后端不存在。

这不是“后端没做”，而是“前端没接、契约没对齐”。修复不需要数据库变更。

#### G4/G5/G6：交付闭环问题

这三项都属于部署/配置层，不应被转化为后端重构任务：

- RAG Sidecar 是已有组件，缺的是容器化和网络/令牌/模型路径编排。
- Epoch/Ledger 是已有严格预算实现，缺的是持久化挂载。
- JWT 默认密钥是 Compose 默认值问题，缺的是强制注入和启动校验。

PHASE 8E 未解除前，不能构建或启动这些服务；因此本阶段只能给出静态修复方案，不能声称“已可部署”。

---

## 4. GitHub 仓库核验结果

### 4.1 核验方法与限制

【GitHub 事实】通过 api.github.com 元数据、raw README、仓库目录树和关键源码文件核验；核验日期 2026-11-26。未克隆仓库，未执行其测试。

限制：

- star/fork 数只反映关注度，不代表生产质量。
- 部分仓库创建时间很短（2026 年），维护历史有限。
- 未逐一审计全部源码、依赖漏洞、Issue 讨论和 Release 说明。
- 未验证任何仓库在 Windows + 当前 Go/Python 版本下的可构建性。

### 4.2 核验结果表

| 仓库 | 地址 | 许可证 | 技术栈 | Stars / Forks | 最近 push | 核验内容 | 结论 |
|---|---|---|---|---|---|---|---|
| AtlasRAG | https://github.com/tandixit95/AtlasRAG | MIT | Python | 0 / 0 | 2026-09-05 | 权限感知检索、public/private、RRF、fail-closed 策略、reviewer demo 测试 | 借鉴设计（B） |
| production-rag-assistant | https://github.com/aieng-abdullah/production-rag-assistant | MIT | Python | 55 / 9 | 2026-10-24 | 逐句引用、引用核验器、证据不足拒答、核验器故障降级 | 借鉴设计（B） |
| lumen-rag | https://github.com/WickTech/lumen-rag | MIT | Python | 0 / 0 | 2026-11-12 | 检索/问答评估、Recall@K/MRR/nDCG、拒答率、CI 回归门槛 | 借鉴设计（B） |
| testcontainers-go | https://github.com/testcontainers/testcontainers-go | MIT | Go | 5038 / — | 2026-11-26 | 以容器提供 MySQL/Redis 等集成测试依赖 | 条件性引入（C），待 Docker 解阻 |
| opentelemetry-go | https://github.com/open-telemetry/opentelemetry-go | Apache-2.0 | Go | 6619 / — | 2026-11-26 | traces/metrics/logs 稳定 API | 暂不引入（P3） |
| llm-guard | https://github.com/protectai/llm-guard | MIT | Python | 3223 / — | 2026-07-08 | 输入清洗、PII、提示注入检测 | 不引入（已归档、独立服务） |
| masterfabric-go | https://github.com/masterfabric/masterfabric-go | GitHub 标注 NOASSERTION；README 称 AGPL-3.0 | Go | 6 / — | — | DDD/clean architecture、Chi、PostgreSQL、Redis、Kafka、goose、OTel | 不适用（AGPL、Kafka、范围过大） |
| consent-service | https://github.com/HealthInnovators/consent-service | 无许可证 | TypeScript/Hono | 0 / — | 2025-10-24 | 同意创建/校验/撤销/历史；内存仓库；ABDM mock | 不采用代码；仅概念参考 |

说明：

- testcontainers-go 和 opentelemetry-go 的 fork 数未在本阶段单独记录，标为“—”。
- masterfabric-go 的最近 push 时间未在本次元数据摘要中保留，标为“—”；这不影响“不适用”的结论。
- consent-service 的 GitHub API 许可证为 null；无许可证意味着不能合法复制其代码，只能阅读设计思路。
- llm-guard 已归档（README 明确提示），不应作为新依赖。

### 4.3 三个重点仓库的具体核验

#### 4.3.1 AtlasRAG

【GitHub 事实】

- MIT，Python，创建于 2026-07-30，最近 push 2026-09-05，约 0 star；版本标签 v0.2.0（API 元数据）。
- README 将其定位为“permission-aware retrieval lab”，不是生产级安全审计或规模化基准。
- src/atlasrag/retrieval/access.py 的 PermissionPolicy 同时检查 tenant_id 与 allowed_groups；空策略表示 public；租户不匹配或组不相交时拒绝；from_metadata 对空/格式错误的受保护策略 fail-closed。
- tests/test_reviewer_demo.py 的预期：匿名用户只能看 public；tenant_a_ops 可看 public + tenant-a；tenant_a_wrong_group 只能看 public。

【评估推论】它与当前项目“公开知识库 + 私有文档 + owner_scope”的问题高度同构。只借鉴“检索前先做权限过滤、策略解析失败即拒绝、BM25 统计只基于调用方可见语料”的设计；不引入 Python 代码，也不把其 0 star 项目当作生产依赖。

当前项目已具备部分同类约束：backend/internal/repository/knowledge_repo.go:96-110,259-275,314-327 对 public 查询强制 visibility=public AND owner_user_id IS NULL AND status=active AND review_status=approved，私有查询要求显式 owner（:538-549,554-563）。因此 AtlasRAG 的价值主要是验证现有边界是否覆盖所有检索路径，而不是新增一套权限模型。

#### 4.3.2 production-rag-assistant（GroundedAI）

【GitHub 事实】

- MIT，Python，55 stars / 9 forks / 16 open issues，创建于 2026-04-16，最近 push 2026-10-24。
- 定位为法律/学术等强引用场景的 RAG：每个事实句要求 page-level [SOURCE N]。
- 文档切块较小（README 描述 256 字符级），BM25 + 向量 + RRF + cross-encoder。
- src/generation/verifier.py：独立 Config.VERIFY_MODEL 做 claim-level entailment，判定 SUPPORTED/PARTIAL/UNSUPPORTED；JUDGE_BATCH_SIZE=8；对不可信文本做 sanitize_untrusted 与分隔块；核验器故障时降级为 UNSUPPORTED（显示未验证徽标，绝不静默通过）。
- tests/test_verifier.py mock 核验器，断言批量调用与缺失条目 fail loud。

【评估推论】最值得借鉴的是“引用必须可核验、核验失败不得静默通过、证据不足要拒答”的产品原则，以及把核验器故障与模型失败区分开。不建议照搬第二个 LLM 作为裁判：项目已冻结 DeepSeek 单一供应商，第二次调用会增加成本、延迟和健康数据暴露面；当前 Go 侧 verifyCitations 已能完成 chunk 级真实性校验，足以作为第一层。

#### 4.3.3 lumen-rag

【GitHub 事实】

- MIT，Python，0 star，创建于 2026-06-03，最近 push 2026-11-12。
- README 描述：多格式加载、句级切块、dense/BM25/hybrid RRF、可选 cross-encoder、带引用的回答、拒答门、评估脚本；eval v2 为 120 文档 / 216 问题 / 63 个不可回答问题；离线 hashing embedder 用于 CI，ONNX 不依赖 torch；.github/workflows/eval-report.yml 存在。
- 评估指标包含 Recall@K、MRR、nDCG。

【评估推论】当前项目已有 rag/eval/run_retrieval_eval.py（22 查询，Recall@5/MRR/nDCG@5）和 rag/eval/run_qa_eval.py（12 个范围内 + 3 个范围外问题，引用命中/关键词覆盖/拒答率），缺的不是脚本，而是基线、阈值和回归门禁。借鉴 lumen 的“把评估纳入 CI 并设门槛”，比引入其 Python 引擎更合适。

#### 4.3.4 其他仓库

- testcontainers-go：成熟的 Go 集成测试方案，可用容器启动 MySQL/Redis，适合替换当前“无 DSN 就 skip”的测试模式；但当前 PHASE 8E 禁止 Docker 创建，且引入它会增加测试启动时间和 Docker 依赖。列为条件性 C 方案，待执行通道解除后再评估。
- opentelemetry-go：能力完整，但对当前毕业设计过重；现有 Zap 日志 + 请求耗时已足够。列为 P3。
- llm-guard：已归档；作为独立 Python 服务会引入新运行单元；当前日志已避免输出请求体/健康数据，提示注入也不是当前最大缺口。不引入。
- masterfabric-go：AGPL-3.0 与商业/毕业设计分发存在许可证不确定性；Kafka/PostgreSQL 与当前 MySQL/Redis 栈不匹配；范围远超需求。不引入。
- consent-service：无许可证，不能复用代码；实现为内存仓库 + mock ABDM，不具备生产持久化；其 create/validate/revoke/history 生命周期可作概念参考，但当前项目只需要“本次咨询布尔授权 + 明确文案”，不需要独立同意服务。

---

## 5. 候选项目对照表

| 候选 | 与当前缺口的重合度 | 可直接复用代码 | 建议采用方式 | 主要风险 |
|---|---|---|---|---|
| AtlasRAG | 高：知识库权限、public/private、fail-closed | 否（Python） | B：借鉴权限过滤顺序与失败策略 | 0 star、年轻；权限模型比当前需求复杂 |
| production-rag-assistant | 高：引用核验、拒答、核验失败处理 | 否（Python/第二 LLM） | B：借鉴逐句引用与“不静默通过”原则 | 第二 LLM 与单供应商/隐私冲突 |
| lumen-rag | 中高：评估指标、CI 回归、拒答率 | 否（Python 引擎） | B：借鉴评估门槛与不可回答问题集 | 0 star；评估集领域不同 |
| testcontainers-go | 中：集成测试依赖 | 是（Go 库） | C：Docker 解阻后评估 | 需要 Docker；测试变慢 |
| opentelemetry-go | 低：可观测性 | 是（Go 库） | C/P3：暂不引入 | 过度建设、exporter 运维 |
| llm-guard | 低：输入安全 | 否（Python 服务） | 不采用 | 已归档、独立服务 |
| masterfabric-go | 低：通用架构模板 | 否 | 不采用 | AGPL、Kafka、范围过大 |
| consent-service | 中：同意生命周期 | 否（无许可证） | 仅概念参考 | 无许可证、内存实现、mock |

---

## 6. 每项问题的 A/B/C/D 方案比较

### 6.1 方案定义

- A：保留现有实现，仅修复缺口。
- B：借鉴 GitHub 项目的设计，用现有代码实现。
- C：引入成熟的第三方库或小型组件。
- D：引入完整开源项目或较大模块。

默认优先级 A > B > C > D。只有现有实现确实不适合维护，且替代方案收益明显时，才考虑 D。

### 6.2 对照表

| 问题 | A：修复现有 | B：借鉴设计 | C：小型库/组件 | D：完整项目 | 结论 |
|---|---|---|---|---|---|
| G1 直接运动授权 | 在现有 DTO/Service 加 healthDataConsent 门禁，前端加确认；复用 Agent 语义 | 借鉴 AtlasRAG “访问前先判策略、失败即拒绝” | 不需要授权库 | 不引入同意服务 | A + B（设计） |
| G2 60007 映射 | 在 mapLLMError/Handler 映射 KindQuota，补错误码与测试 | 借鉴成熟网关的“配额错误不可重试、单独状态码”分类 | 不需要新库 | 不引入 LLM Gateway | A |
| G3 健康前端 | 用现有 Vue/Element Plus 补档案、记录、摘要、趋势；对齐类型 | 借鉴成熟健康应用的表单/空态/错误态，不引入框架 | 不需要新 UI 库 | 不引入新前端框架 | A |
| G4 RAG 容器化 | 增加 rag/Dockerfile 与 Compose 服务，统一 18082、令牌、模型卷 | 借鉴 lumen 的“服务健康检查 + 评估”思路 | 不需要新库 | 不引入新 RAG 框架 | A |
| G5 预算持久化 | 增加 /app/budget 卷和 Ledger 路径；沿用现有 fail-closed | 无 | 不需要新库 | 不引入预算平台 | A |
| G6 JWT 默认密钥 | 去掉默认值，启动时强制校验/文档要求注入 | 无 | 可用 Docker secret（可选） | 不引入密钥管理平台 | A |
| G7 健康数据进 LLM | 由用户决策：允许最小指标并更新文档，或改为不调用外部 LLM | 借鉴“数据最小化 + 明示同意 + 可撤回” | 不需要新库 | 不引入独立同意服务 | 治理决策优先 |
| G8 会话历史 | 使用现有 /ai/conversations 接口补列表、恢复、删除 | 借鉴成熟 Chat UI 的会话切换/分页 | 不需要新状态库 | 不引入新前端框架 | A |
| G9 Dashboard | 调用现有 summary/trends/sport 接口 | 借鉴健康仪表盘的“指标卡 + 趋势”布局 | 不引入图表库（先用表格/CSS） | 不引入 BI 平台 | A |
| G10 运动资料写接口 | 实现 Service/Repository，或明确废弃并隐藏入口 | 无 | 不需要新库 | 不引入 CMS | A（实现或废弃二选一） |
| G11 RAG 评估 | 给现有脚本加阈值/退出码，补 Makefile 目标 | 借鉴 lumen 的 Recall@K/MRR/nDCG + 拒答率门禁 | pytest 已存在 | 不引入 RAG 框架 | A + B |
| G12 Agent 意图 | 规则表 + 澄清策略 + 表驱动测试 | 借鉴“低置信度先澄清”的编排原则 | 不需要 Agent 框架 | 不引入 LangChain/LangGraph 类框架 | A |
| G13 前端测试 | 补 vitest 或删除不可执行的 lint 脚本；先用 vue-tsc | 无 | vitest（小依赖） | 不引入 E2E 平台 | C（可选）/A（清理脚本） |
| G14 逐句引用 | 在现有 verifyCitations 上增加引文子串/句子映射 | 借鉴 production-rag 的 claim-level 核验 | 不需要新库 | 不引入其完整项目 | B（P3） |
| G15 可观测性 | 现有 Zap 日志足够；补请求耗时统计 | 借鉴 OTel 语义约定 | OTel SDK（P3） | 不引入 APM 平台 | C/P3 |

### 6.3 为什么默认不选 D

- 当前项目不是“缺少框架”，而是“已有业务链路存在几个明确缺口”。
- D 方案会引入新的运行时、配置、许可证和答辩解释成本，且不会自动修复 G1–G3。
- 三个重点仓库都是 Python 实现，与 Go 后端分层不一致；直接引入会造成第二套业务逻辑。
- 唯一有明确代码复用价值的是 testcontainers-go，但它依赖当前被阻塞的 Docker 执行通道。

---

## 7. P0/P1/P2/P3 改善清单

### 7.1 P0

本阶段未确认 P0。静态检查未发现跨用户数据访问、SQL 注入、密钥硬编码到源码、日志输出健康数据等证据。

需要说明：G1 是“未单独授权的健康数据读取”。如果项目治理将任何此类读取定义为 P0，则 G1 应升级为 P0 并先于所有功能工作处理；本报告沿用 PHASE 9 的 P1 口径，原因是：UID 来自 JWT、数据属于当前用户、直接运动路径不调用第三方 LLM、且用户主动发起生成请求。最终定级应由用户在治理决策中确认。

### 7.2 P1

| ID | 工作 | 目标 | 证据 | 方案 | 涉及模块 | DB/API/Docker/依赖 | 工作量 | 前置条件 | 验收标准 |
|---|---|---|---|---|---|---|---|---|---|
| P1-01 | 直接运动建议授权门禁 | 未授权不读取健康数据、不生成草稿 | G1 | A+B | dto/request/sport.go、service/sport_advice.go、router/v1_sport.go、前端运动页 | API 增加字段/响应；无 DB；无新依赖 | 小 | 用户确认“点击生成”是否等同授权；需要改代码授权 | 无 consent 请求不返回健康快照/不落草稿；有 consent 正常；单测覆盖 |
| P1-02 | 配额错误映射 | 额度耗尽返回 60007/429，不可重试 | G2 | A | pkg/errcode、service/ai_service.go、handler/ai_handler.go、pkg/response | 错误码/HTTP 契约；无 DB | 小 | R8 来源与改动授权确认（AGENTS.md 要求先核对） | 模拟 KindQuota 返回 60007/429；测试不改变预算语义 |
| P1-03 | 健康档案前端闭环 | 档案、记录、摘要、趋势可用 | G3 | A | views/health/*、api/health.ts、types/api.ts | 无 DB；前端页面/类型；无新依赖 | 中-大 | 前端构建授权；后端接口保持 | 表单读写、记录 CRUD、摘要/趋势展示；空/错/加载态；类型检查 |
| P1-04 | RAG Sidecar 容器化 | Compose 内可启动 RAG 并供 Go 调用 | G4 | A | deploy/docker-compose.yml、rag/Dockerfile、deploy/nginx.conf、README | 新服务（已有组件）；无 DB；无新依赖 | 中 | PHASE 8E/Docker 授权；模型分发方案 | 容器健康、内部令牌有效、端口 18082、问答端到端 |
| P1-05 | 预算持久化与 JWT 注入 | 真实 AI 可启动且重启不丢预算；无默认密钥 | G5/G6 | A | Compose、configs、启动文档 | 无代码或少量校验；无 DB | 小-中 | PHASE 8E/Docker 授权；密钥管理方式 | 挂载 /app/budget；重启后 epoch/ledger 保留；未设置 JWT 时拒绝启动 |
| P1-06 | 隐私治理决策 | 明确健康数据是否可进入 DeepSeek | G7 | 治理 | AGENTS.md、docs/health-privacy.md、授权文案 | 可能改文档/文案；无 DB | 小（决策）/中（如改实现） | 用户明确决策 | 文档、代码、UI 三者一致；拒绝授权路径完全不读取 |

> P1-06 不是“开源项目能解决的问题”。它需要产品/隐私决策，不能用引入库替代。

### 7.3 P2

| ID | 工作 | 目标 | 方案 | 影响 | 工作量 | 验收 |
|---|---|---|---|---|---|---|
| P2-01 | AI 会话历史 UI | 列表、切换、恢复、删除 | A | 前端；现有 API | 中 | 刷新后恢复历史；删除需确认；空/错态 |
| P2-02 | Dashboard 真实数据 | 最近指标、趋势、运动/问答入口状态 | A | 前端；现有 summary/trends | 中 | 数据来自 API；无数据有空态 |
| P2-03 | RAG 评估回归门禁 | 基线 + 阈值 + 退出码 | A+B | rag/eval、Makefile/CI | 小-中 | 固定评估集；低于阈值失败；记录基线 |
| P2-04 | Agent 意图与授权测试 | 覆盖 CLARIFY/PERSONAL/SPORT/KNOWLEDGE 和拒绝授权 | A | 后端测试 | 小 | 表驱动测试；无 MySQL 也可跑单元测试 |
| P2-05 | 运动资料写接口决策 | 实现或明确废弃 | A | Handler/Service/前端 | 小-中 | 不再返回“未实现”而无说明；文档一致 |
| P2-06 | 前端 lint/test 脚本修正 | 删除不可执行脚本或补依赖 | A/C | package.json | 小 | lint/test 命令真实可执行；CI 可调用 |

### 7.4 P3

| ID | 工作 | 说明 | 方案 |
|---|---|---|---|
| P3-01 | 逐句引用核验 | 在现有 chunk 校验上增加引文子串/句子映射，不引入第二 LLM | B |
| P3-02 | OpenTelemetry | 仅在需要展示调用耗时/错误率时引入 | C |
| P3-03 | testcontainers-go | Docker 解阻后替换 skip 型集成测试 | C |
| P3-04 | 运动资料管理端 | 若答辩需要维护资料，再实现 CRUD；否则保持只读 | A |
| P3-05 | 跨平台 Makefile | 当前 build 产出 bin/ai_health.exe，与 Linux 部署目标不一致 | A |
| P3-06 | 会话分页/搜索 | 会话多时再增加，不影响当前闭环 | A |

---

## 8. 最值得借鉴的三个 GitHub 项目及理由

### 8.1 第一位：AtlasRAG

理由：

1. 当前项目已经有 public/private 知识库和 owner_scope，但权限过滤分散在 repository 查询中；AtlasRAG 把“先解析策略、再检索、失败即拒绝”做成明确边界，适合用来审查 knowledge_repo.go 的每条检索路径。
2. 它的 fail-closed 策略与当前项目“内部令牌为空即拒绝”“预算失败即拒绝”的安全风格一致。
3. MIT，代码量小，适合只读设计参考；不需要引入 Python 运行时。

不建议直接引入：0 star、项目年轻、权限模型（tenant + groups）比当前“public/private + owner”更复杂；直接复用会造成模型不匹配。

### 8.2 第二位：production-rag-assistant

理由：

1. 健康问答最怕“有引用但引用不支持结论”；该项目把“每个事实句必须有来源、核验失败不得静默通过”作为硬约束，正好补当前“chunk 在上下文内”校验的不足。
2. 它的核验器故障降级逻辑（UNSUPPORTED + 未验证标识）可以借鉴到 Go 侧：核验失败时宁可显示“未验证/证据不足”，不要当作通过。
3. 测试对“批量核验、缺失条目 fail loud”的覆盖，适合作为当前 verifyCitations 测试的补充思路。

不建议直接引入：第二个 LLM judge 与“DeepSeek 单一供应商、按调用次数预算、健康数据最小化”冲突；其领域是法律/学术，不是医疗。

### 8.3 第三位：lumen-rag

理由：

1. 当前项目已有评估脚本，但没有“评估不过就阻止合并/发布”的门槛；lumen 的 CI 评估报告和 Recall@K/MRR/nDCG/拒答率组合，能直接转化为 rag/eval 的退出码与 Makefile 目标。
2. 它的“不可回答问题集”思路适合健康问答：必须测“不知道时是否拒答”，不能只测“能答对多少”。
3. 评估使用离线/确定性 embedding 以适配 CI，这个工程取舍值得借鉴。

不建议直接引入：0 star、Python 引擎与现有 Sidecar 重复；只需借鉴指标和门禁，不需要替换现有 FAISS/BM25/RRF。

### 8.4 条件性候选（不计入前三项重点推荐）：testcontainers-go

如果 PHASE 8E 解除、且团队希望把当前“无 MySQL/Redis 就 skip”的集成测试变成可重复执行，testcontainers-go 是合适的 C 方案。它不解决业务缺口，只提升测试可信度；在 Docker 通道阻塞期间不应引入。

---

## 9. 不建议引入的框架和组件及理由

| 技术 | 结论 | 理由 |
|---|---|---|
| 新 Agent 框架（LangChain/LangGraph 类） | 不引入 | 当前 Agent 是 247 行确定性编排，意图、授权、草稿确认都清晰；框架会增加依赖、隐藏 prompt、调试和答辩解释成本，且不会自动修复 G1/G2 |
| 新 RAG 框架（LlamaIndex 等） | 不引入 | 已有 Go + Python Sidecar、FAISS/BM25/RRF、引用校验；替换会重建已验证链路 |
| 独立 LLM Gateway | 不引入 | 单一 DeepSeek 供应商；现有 guarded_client + CallCounter 已覆盖预算/重试/错误分类；新增服务只增加故障点 |
| 新数据库 / 向量数据库 | 不引入 | 19 张表 + FAISS 已满足；引入会违反“不擅自增加 Migration/基础设施” |
| 消息队列 | 不引入 | 当前无异步任务需求；RAG 索引是同步/内部 API 编排 |
| 新前端框架 / UI 库 | 不引入 | Vue 3 + Element Plus 已覆盖页面；缺的是页面，不是组件库 |
| llm-guard | 不引入 | 已归档；独立 Python 服务；当前日志脱敏已覆盖主要风险 |
| consent-service | 不引入代码 | 无许可证；内存仓库/mock；当前只需单次布尔授权，不需要独立服务 |
| masterfabric-go | 不引入 | AGPL、Kafka/PostgreSQL、范围过大 |
| OpenTelemetry | 暂不引入 | 对毕业设计过重；P3 可选 |
| testcontainers-go | 条件性 | 依赖 Docker 通道；当前 BLOCKED |

---

## 10. 推荐的最小化架构改善方案

### 10.1 原则

1. 保持现有分层和业务服务，不重写。
2. 先修真实缺口，再谈架构美化。
3. 不新增数据库表、不新增 AI 供应商、不新增消息队列/向量库。
4. 部署问题留在部署层解决，不转化为后端重构。
5. 每个改动都可单独验收、可回退；不把多个 P1 混成一次大改。

### 10.2 目标结构（保持不变，仅补两个运行要素）

~~~text
Browser (Vue 3 + Element Plus)
   │  /api/v1
   ▼
Nginx (web)
   ▼
Go API (router → handler → service → repository)
   ├─ MySQL 8.0
   ├─ Redis 7
   ├─ DeepSeek (OpenAI-compatible; only provider)
   └─ RAG Sidecar (FastAPI; internal token; 18082)   ← 补容器
        └─ FAISS/BM25 indexes + models (volume)      ← 补模型分发

Budget: /app/budget/epoch.json + ledger (volume)       ← 补持久化
~~~

这不是新架构，只是把已有组件放进 Compose；不增加业务服务数量（RAG 是已有组件），不增加数据库。

### 10.3 分阶段路线

#### 阶段 0：治理与授权（不写代码）

- 用户决定 G7：健康数据在逐次授权后是否允许进入 DeepSeek；若不批准，改为本地模板/规则回答或明确“不使用外部 LLM”。
- 用户确认 R8 来源/60007 约束是否可按冻结目标修改。
- 用户决定是否授权 PHASE 8E 的 Docker 执行通道修复；在此之前不尝试构建/启动。
- 验收：书面决策记录；文档与代码方向一致。

#### 阶段 1：P1 代码修复（小）

- P1-01 直接运动授权门禁。
- P1-02 60007/429 映射。
- 补对应单元/HTTP 测试（不依赖 MySQL 的部分优先）。
- 验收：无授权不读健康数据；配额错误可解释；不改变预算算法。

#### 阶段 2：健康前端闭环（中-大）

- P1-03：档案表单、记录列表/新增/编辑/详情/删除、摘要、趋势；类型对齐。
- 复用 Element Plus 现有组件；不引入图表库，先用表格/简单条形展示趋势。
- 验收：vue-tsc/构建（需授权）；浏览器走通“录入 → 查询 → 摘要/趋势”；错误/空/加载态完整。

#### 阶段 3：部署闭环（中，BLOCKED）

- P1-04：RAG Dockerfile + Compose 服务 + 内部令牌 + 18082 + 模型卷。
- P1-05：/app/budget 卷、Ledger 路径、JWT 强制注入。
- 验收：docker compose up 后 RAG 健康、API 健康、AI 问答端到端；重启后预算与数据保留。当前不能执行，标记 BLOCKED。

#### 阶段 4：P2 体验与质量

- P2-01 会话历史；P2-02 Dashboard；P2-03 评估门禁；P2-04 Agent 测试；P2-05 运动资料决策；P2-06 前端脚本修正。
- 验收：每项独立测试/页面验收；不引入新框架。

#### 阶段 5：P3 可选

- 逐句引用、OTel、testcontainers、运动资料管理端、跨平台 Makefile。
- 仅在核心闭环完成后考虑。

---

## 11. 数据库、API、Docker、依赖影响评估

### 11.1 数据库

| 项目 | 结论 |
|---|---|
| 是否需要新表 | 否 |
| 是否需要 Migration | 否 |
| 是否需要修改现有表 | 否 |
| 是否需要数据回填 | 否 |
| 风险 | 低；所有建议复用现有 19 张表 |

说明：P1-01 的授权状态如果未来要“审计每次授权”，才可能需要新表；当前冻结约束只要求“本次授权”语义，不需要持久化授权记录即可满足。若用户要求审计留痕，应单独设计并授权 Migration，不在本阶段建议范围内。

### 11.2 API

| 改动 | 类型 | 兼容性 |
|---|---|---|
| 运动生成请求增加 healthDataConsent | 新增可选字段；缺省视为未授权 | 对旧客户端是行为收紧，需要前端同步 |
| 运动生成响应增加 consentRequired（建议） | 新增字段 | 向后兼容 |
| 60007 错误码/HTTP 429 | 错误契约修正 | 旧客户端若把 500 当通用错误，会看到更准确的错误；需前端映射 |
| 健康前端 | 不新增后端 API，复用现有 | 无后端破坏 |
| 会话历史 | 复用现有 API | 无后端破坏 |
| RAG 评估 | 不涉及 API | 无 |

### 11.3 Docker / 部署

| 改动 | 是否新增服务 | 说明 |
|---|---|---|
| RAG Sidecar 容器 | 是（已有组件的容器化） | 需要 Dockerfile、内部网络、token、模型卷；不新增技术栈 |
| 预算卷 | 否 | 挂载 /app/budget 与 Ledger 目录 |
| JWT 强制注入 | 否 | 去掉默认值；未设置则 fail-closed |
| Nginx | 否 | 现有 /api/ 代理可复用；RAG 不对外暴露 |
| 端口 | 否 | 统一 18082；RAG 仅内网 |

PHASE 8E 阻塞：上述 Docker 改动不能在当前阶段构建/启动验证；报告只给出方案，不声称已部署。

### 11.4 依赖

| 依赖 | 是否必须 | 说明 |
|---|---|---|
| 新 Agent/RAG 框架 | 否 | 不引入 |
| 新 UI 库 | 否 | 现有 Element Plus 足够 |
| 图表库 | 否 | 先用表格/CSS；如后续需要再单独评估 |
| vitest | 可选 | 仅在前端逻辑测试需要时引入；需单独授权 |
| testcontainers-go | 可选 | Docker 解阻后评估 |
| OTel SDK | 可选 | P3 |
| 新数据库驱动/ORM | 否 | 现有 GORM 足够 |

---

## 12. 隐私和安全风险

### 12.1 风险表

| ID | 风险 | 等级 | 现状 | 建议 | 是否可代码修复 |
|---|---|---|---|---|---|
| S1 | 直接运动建议未单独授权即读取健康数据 | P1 | 静态确认 | 加 healthDataConsent 门禁与 UI 文案 | 是（需授权） |
| S2 | 健康指标进入 DeepSeek 上下文与文档冲突 | P1 | 静态确认；治理未决 | 用户决策；更新文档/同意文案，或禁止外部 LLM | 需决策 |
| S3 | Compose 默认 JWT 密钥 | P1 | 静态确认 | 去掉默认值，强制注入；启动校验 | 是（配置） |
| S4 | 60007 缺失导致额度错误不可解释 | P1 | 静态确认 | 映射 60007/429 | 是 |
| S5 | RAG 内部令牌未在 Compose 注入 | P2 | 静态确认 | 注入 AIH_INTERNAL_TOKEN；空值拒绝 | 是（配置） |
| S6 | RAG 端口 18080/18082 不一致 | P2 | 静态确认 | 统一 18082；文档/启动命令一致 | 是（配置/文档） |
| S7 | 前端会话历史仅内存，刷新丢失 | P2 | 静态确认 | 使用现有会话 API | 是 |
| S8 | 运动资料接口返回未实现 | P2 | 静态确认 | 实现或明确废弃 | 是 |
| S9 | 引用只到 chunk 级 | P3 | 静态确认 | 增加引文子串校验 | 是（可选） |
| S10 | 无运行时验证 | BLOCKED | 未执行构建/测试 | 解阻后按阶段验证 | 否（环境） |

### 12.2 已确认的安全正面项

【源码事实】

- UID 来自 JWT 上下文，未发现信任请求体/query UID 的生产路径。
- 健康数据查询按 user_id 过滤；知识库 public 查询强制 visibility=public AND owner_user_id IS NULL AND status=active AND review_status=approved。
- 日志中间件只记录 requestId/method/path/status/cost/ip/uid，不输出请求体、prompt 或健康记录。
- 运动建议正式保存前需要草稿确认；确认使用事务 + 行锁 + 唯一约束，重复确认幂等。
- Agent 的个人健康路径在读取健康数据前检查授权；拒绝授权不读取。
- 内部知识 API 使用 X-Internal-Token 恒定时间比较，token 为空时 fail-closed。

### 12.3 未能验证的安全项

- 真实 DeepSeek 调用时，健康上下文是否只包含白名单字段、是否会被上游日志记录。
- RAG Sidecar 运行时的内部网络隔离、文件权限和模型加载安全。
- MySQL/Redis 实际网络暴露面（Compose 映射了宿主端口）。
- 前端 XSS/来源链接安全性（现有 safeSourceURL 仅允许 http/https，静态看合理）。
- 运行时越权测试（需要 MySQL/Redis/Docker）。

---

## 13. 现阶段无法解决的问题

| 项目 | 状态 | 原因 | 需要什么 |
|---|---|---|---|
| PHASE 8E Linux Docker Go 构建 | BLOCKED | 执行工具拒绝容器创建；不得绕过 | 用户/环境解除执行限制 |
| Go 编译、Go 测试 | NOT VERIFIED | 本阶段禁止执行；PHASE 8E 未通过 | 授权与可用执行通道 |
| 前端构建/类型检查 | NOT VERIFIED | 本阶段禁止执行 | 单独授权 |
| RAG Sidecar 运行时 | BLOCKED | 未容器化；本阶段不能启动 | Docker 授权 + 模型分发方案 |
| 真实 DeepSeek 调用 | NOT VERIFIED | 需要 API Key 与单独授权；本阶段禁止 | 用户授权、密钥注入 |
| 健康数据隐私治理 | 未决 | 文档与实现冲突 | 用户明确决策 |
| R8 / R-12 来源 | 未决 | 原件缺失/未核验 | 新原始证据；不得自行假定 |
| RAG 质量基线 | NOT VERIFIED | 评估脚本存在但本阶段未运行 | 授权运行 eval |
| GitHub 仓库生产质量 | 部分 UNVERIFIED | 未克隆/未审计全部代码 | 只读深入审计或运行其测试 |

---

## 14. 推荐实施顺序、工作量与验收标准

### 14.1 顺序

1. 治理决策（0）：G7 隐私、G2 R8/60007、PHASE 8E 授权。
2. P1 代码（1）：G1 授权门禁、G2 错误映射。
3. 健康前端（2）：G3 档案/记录/摘要/趋势 + 类型对齐。
4. 部署闭环（3，BLOCKED）：G4 RAG 容器、G5 预算卷、G6 JWT。
5. P2 体验/质量（4）：会话历史、Dashboard、评估门禁、Agent 测试、运动资料决策、前端脚本。
6. P3 可选（5）：逐句引用、OTel、testcontainers、资料管理、跨平台构建。

### 14.2 工作量

| 阶段 | 工作量 | 说明 |
|---|---|---|
| 治理决策 | 小 | 会议/书面确认；可能影响文档与同意文案 |
| P1 代码 | 小 | 两个后端点 + 测试；无 DB |
| 健康前端 | 中-大 | 3–5 个页面/组件 + 类型/接口；无新依赖 |
| 部署闭环 | 中 | Dockerfile/Compose/卷/密钥；受环境阻塞 |
| P2 | 中 | 每项独立；可并行但不超过 2 个 subagent |
| P3 | 小-中 | 可选，不影响毕业设计核心 |

> 工作量是相对估计，不是排期承诺；实际以单独阶段授权后的评估为准。

### 14.3 验收标准（摘要）

- P1-01：无 healthDataConsent 的请求返回 consentRequired，不读取健康数据、不生成草稿；有授权正常；单元/HTTP 测试覆盖。
- P1-02：模拟 KindQuota 返回 60007 + HTTP 429；非配额错误映射不变；预算算法/额度不变。
- P1-03：档案读写、记录 CRUD、摘要、趋势均可操作；类型检查通过；空/错/加载态完整。
- P1-04/05：Compose 启动 RAG/API/MySQL/Redis；RAG 健康；AI 问答端到端；重启预算/数据保留；JWT 未设置时拒绝启动。当前 BLOCKED，不能作为本阶段验收。
- P2-03：固定评估集 + 基线 + 阈值；低于阈值命令失败；记录指标。
- P2-01：刷新后会话恢复；删除确认；空/错态。
- P2-02：Dashboard 数据来自 API；无数据有空态。

---

## 15. 必须回答的 12 个问题

### 15.1 最值得借鉴的三个 GitHub 项目是什么？为什么？

AtlasRAG、production-rag-assistant、lumen-rag。理由见第 8 节：分别对应权限感知检索、逐句引用/拒答、评估回归门禁，都是当前项目的真实缺口，且均可只借鉴设计、不引入运行时。三者均为 MIT，但 AtlasRAG/lumen 关注度很低（0 star），只能作为设计参考，不能作为生产依赖。

### 15.2 哪些问题应该直接修复现有代码，而不是引入开源项目？

G1 授权门禁、G2 60007 映射、G3 健康前端、G4 RAG 容器化、G5 预算卷、G6 JWT 注入、G8 会话历史、G9 Dashboard、G10 运动资料接口、G12 Agent 意图测试。它们都是现有模块内的缺口，引入项目不会自动修复。

### 15.3 哪些开源项目只适合参考设计，不适合直接引入？

AtlasRAG（Python、0 star、权限模型更复杂）、production-rag-assistant（第二 LLM 与单供应商/隐私冲突）、lumen-rag（Python 引擎与现有 Sidecar 重复）、consent-service（无许可证、内存实现）、llm-guard（已归档）。testcontainers-go 和 OTel 是“可引入但非现在”的 C 方案。

### 15.4 哪些问题根本无法通过开源项目解决？

- PHASE 8E 的 Docker 执行通道限制。
- 健康数据是否允许进入 DeepSeek 的隐私治理决策。
- R8/R-12 的来源凭证问题。
- 真实 DeepSeek 账号/密钥/预算授权。
- 产品上“点击生成是否等于授权”的语义决策。
- 毕业设计答辩所需的业务取舍和文档责任。

### 15.5 是否有必要引入新的 Agent 框架？为什么？

没有必要。当前 AIAgentService 的意图只有四类，编排是确定性的：澄清、知识问答、个人健康（先授权）、运动建议（先授权、草稿确认）。框架会引入额外依赖、prompt 抽象和不可控行为，且不能替代 G1 的授权门禁。当前真正需要的是规则表、边界测试和更清晰的澄清策略。

### 15.6 是否有必要引入新的 RAG 框架？为什么？

没有必要。现有 Go + Python Sidecar 已覆盖解析、切片、Embedding、FAISS、BM25、RRF、可选 rerank、引用校验和两套评估脚本。缺的是评估门槛和部署容器化，不是检索框架。替换会重建已验证链路，并增加部署体积。

### 15.7 是否有必要引入独立 LLM Gateway？为什么？

没有必要。只有 DeepSeek 一个供应商；现有 guarded_client 已做预算预留、错误分类、超时、重试限制和 fail-closed；CallCounter 已做 L2/L3/L4。独立 Gateway 会增加一个服务、网络跳数和故障点，且不会修复 60007 映射。

### 15.8 是否有必要引入新的数据库、向量数据库或消息队列？为什么？

没有必要。19 张表已覆盖用户、健康、运动、AI 会话、知识库和草稿；FAISS/BM25 在 Sidecar 内已满足检索；当前没有异步任务/削峰需求。引入会违反“不擅自增加 Migration/基础设施”的冻结约束，并增加答辩解释成本。

### 15.9 是否有必要引入新的前端框架或 UI 组件库？为什么？

没有必要。Vue 3 + Element Plus 已覆盖表单、表格、弹窗、分页、提示；缺的是健康档案页面、会话历史和 Dashboard 数据，不是组件能力。新增 UI 库会增加包体积和风格分裂。

### 15.10 如何在不改变当前数据库设计的前提下完成大部分改善？

本报告所有 P1/P2 都不需要新表或 Migration：授权用请求字段 + 服务门禁；错误映射用错误码；健康前端复用现有 API；会话历史复用现有表/接口；Dashboard 复用 summary/trends；RAG 评估是脚本；部署是 Compose/卷。唯一可能需要新表的是“持久化每次授权审计”，但当前冻结约束只要求本次授权语义，不建议为此新增表。

### 15.11 哪些改善能显著提高毕业设计质量？

优先级最高的四项：健康档案前端闭环（让核心业务真正可用）、直接运动授权门禁（体现隐私设计）、RAG 评估门禁（体现可验证的 AI 质量）、Docker 交付闭环（体现可部署性）。其次是会话历史、Dashboard 真实数据、60007 契约修正、Agent 边界测试。

### 15.12 如何避免改善过程中破坏现有功能和历史数据？

1. 只做增量改动，不重写现有 Service/Repository。
2. 不新增 Migration；不改用户删除语义；不改预算额度/算法。
3. 每个 P1 单独分支/单独授权/单独验收；先测后改。
4. 复用现有 API 和 DTO，新增字段保持向后兼容；行为收紧处同步前端。
5. 保留现有测试；新增测试覆盖拒绝授权、配额错误、空/错态。
6. 部署改动先在静态配置层审查，PHASE 8E 解阻后再构建；不在本阶段执行。
7. 改动前记录 Git 基线；改动后检查 diff 和未跟踪文件，防止覆盖已有工作区内容。

---

## 16. 只读执行记录与 Git 状态

### 16.1 执行前

【源码事实】

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- git status --porcelain：183 行
- 已跟踪修改：51
- 未跟踪条目：132
- 目标报告：不存在

主要未跟踪分布：rag/、frontend/src/views/sport/、frontend/src/components/sport/、frontend/src/api/sport.ts、frontend/src/types/sport.ts、backend/internal/ai/、backend/internal/service/ai_agent_service.go 等、知识库 handler/service/repository、阶段报告、缓存/临时目录（go_newcache/、go_newtmp/、go_tmp_r1/ 等）。

### 16.2 本阶段实际执行的操作

- 读取 AGENTS.md、CODEX-AUTONOMOUS-DEVELOPMENT.md 及现有 PHASE 9/10 报告。
- 读取后端路由、Handler、Service、Repository、DTO、Migration、配置、测试和部署文件。
- 读取前端路由、页面、API、类型、工具和构建配置。
- 读取 RAG README、评估脚本、Sidecar 入口和配置。
- 使用 GitHub API/raw 页面核验仓库元数据、README 和目录树。
- 只读 Git 状态检查。
- 写入本报告（唯一文件写入）。

### 16.3 本阶段未执行的操作

Go build/test、前端 build/lint/test、Docker build/Compose/容器操作、MySQL/Redis 连接、真实 DeepSeek 调用、Migration、依赖安装/升级、Git 写操作、克隆仓库、清理缓存/临时文件、修改任何配置或密钥文件。

### 16.4 执行后

- HEAD 保持 ef7859d655683f63aad939193440bad2ac6e6aa4。
- 除本报告外，未产生新的代码/配置改动。
- Git 状态实际为 184 行（51 个已跟踪修改 + 133 个未跟踪条目）；新增的 1 个未跟踪文件即本报告。
- 原有 dirty/untracked 文件未被覆盖、移动或清理。

---

## 17. 最终结论

阶段结论：CONDITIONAL PASS。

- 主要评估已完成：当前架构、业务缺口、8 个 GitHub 仓库、A/B/C/D 方案、P0–P3 清单、影响评估和路线图均已形成。
- 结论可靠性的限制：未执行任何构建/测试/Docker/数据库/真实 LLM 验证；部分 GitHub 仓库未做完整源码审计；健康数据隐私治理和 R8 来源仍待用户决策。这些限制已明确记录，不影响“不引入新框架、优先修现有缺口”的总体判断。
- 项目整体交付仍是 CONDITIONAL PASS，Docker/运行时为 BLOCKED。本报告不能替代 PHASE 9 的业务验收，也不能替代 PHASE 8E 的部署验收。

建议的下一步（需用户单独批准）：

1. 先做治理决策：健康数据是否可在逐次授权后进入 DeepSeek；R8/60007 是否可按冻结目标修改；是否解除 PHASE 8E 执行限制。
2. 批准后先做 P1-01/P1-02（小、无 DB、可测试），再做 P1-03（健康前端）。
3. 部署闭环（P1-04/P1-05）在 Docker 通道解除后单独执行，不与代码修复混合。
4. 本阶段结束，不自动进入 PHASE 12，不自动实施任何代码修改。

---

*报告结束。本报告为只读评估产物，所有建议均未实施。*
