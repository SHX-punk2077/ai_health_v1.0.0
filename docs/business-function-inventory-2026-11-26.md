# 健康管理业务功能盘点（只读）

- 日期：2026-11-26（Asia/Shanghai）
- 范围：后端 Go/Gin/GORM、Vue 3 前端、RAG sidecar、API 与数据库模型的静态盘点；复用仓库已有阶段报告，不重跑测试或连接外部服务。
- Git 基线：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`。工作区有大量既有 dirty/untracked 内容；本报告为新增交付文件。
- 判定口径：**已实现且验证**指有可引用的测试/验收证据，且明确列出证据边界；**已实现未验证**指发现实现但没有适用于当前基线的验证证据；**未实现**指本次静态检查未发现该业务闭环或已有文档明确标记未实现。此盘点不等于生产验收。

## 状态摘要

| 业务域 | 状态 | 已有实现/证据 | 实际缺口或验证限制 |
|---|---|---|---|
| 注册、登录、认证与权限 | 已实现且验证（限定） | `backend/internal/service/auth_service.go`、`handler/auth_handler.go`、`middleware/auth.go`、`router/v1_auth.go`；`auth_service_test.go`、`router/authz_test.go`。JWT 身份写入可信上下文，健康/运动/AI 路由受认证保护。 | 本轮未重新运行测试；完整角色管理后台、OAuth 登录流程与生产 Redis/权限验收未证实。 |
| 健康档案 | 已实现且验证（限定） | `health_profile.go`、`health_service.go`、`health_handler.go`、`v1_health.go`；前端 `ProfileView.vue`、`api/health.ts`；健康 HTTP/校验/更新测试。 | 仅档案维护路径；本轮未执行验证，生产数据库联调未验证。 |
| 健康记录与查询 | 已实现且验证（限定） | `health_record.go`、`health_repo.go`/`health_service.go`；分页/查询/创建/更新接口与 HTTP、事务测试。 | 数据范围以当前接口实现为准；本轮未重跑；跨时间范围完整体验收及生产数据隔离未验证。 |
| 健康数据汇总与分析 | 已实现且验证（限定） | `health_summary_service.go`、`health_summary_http_test.go`；已有健康汇总测试证据。 | 规则型汇总并非临床诊断；未发现完整趋势可视化/医学风险模型验证；未重跑测试。 |
| 运动目标、习惯与建议 | 已实现且部分验证 | 用户配置/目标与运动建议后端：`sport_service.go`、`sport_advice.go`、`sport_risk.go`、对应 repository/handler/router；实体 `sport_user_config.go`、`sport_recommendation*.go`；前端 `views/sport/*`、`api/sport.ts`。`docs/phase5-final-acceptance.md` 记录有条件通过；存在运动 HTTP/service 测试。 | 文档指出 `medium` 风险规则不足、迁移未在演示库落地、缺少 Vitest/Playwright；本轮没有 DB/前端端到端复验。建议由用户确认该既有模块与新阶段 C（第五阶段）运动建议范围如何衔接。 |
| AI 健康咨询 | 已实现且离线验证（限定） | `ai_service.go`、LLM Provider/Mock、`ChatView.vue` 与 `api/ai.ts`；`docs/phase6-step4-archive-report.md` 记录 Step 4 RAG+LLM 闭环和修复验收。 | 真实 LLM 尚未完成验证（`docs/ai.md` 明确）；无健康档案/记录上下文构建（明确未实现）；当前工作区启用 mock 形态，生产外部调用未授权/未验证。 |
| RAG 健康知识库 | 已实现且验证（限定） | Python sidecar 解析切块；Go 导入、索引、混合检索、重排、问答链路；知识实体/服务/路由；Step 2/3A/3B/3C/4 报告记录单元、离线及既有联调证据。 | 内容管理/审核是否有面向用户的管理 UI 未发现；前端没有知识问答/依据展示页面或知识 API；历史报告验证不自动代表当前工作区重新通过；真实 LLM评测有边界。 |
| AI 智能体 | 未实现（业务闭环） | 现有 AI 会话/消息能力在 `ai_conversation.go`、`ai_message.go` 与 Chat Service。 | 未发现 agent session/planner/tool registry/业务工具调用/跨业务连续对话实现；现有聊天不能据此标记为可调用健康、RAG 和运动业务的管理智能体。 |
| Vue 页面、API 与数据库模型 | 部分已实现；集成验证不完整 | 页面：登录、Dashboard、健康档案、运动首页/配置/建议/历史/详情/运动库、AI Chat。前端 API 有 auth/health/sport/ai；后端 DTO、Handler、Router 与 Entity/Migration 可对应健康、运动、RAG、AI 聊天。 | Vue 未发现健康记录、汇总、RAG 问答/依据展示或智能体页面；前端未发现 RAG/agent API 模块。缺少本次运行的前后端整体联调和 Docker 验收；迁移在目标演示数据库上的状态未验证。 |

## 功能清单与证据索引

### 已实现且有验证证据（适用范围受限）

- 认证与权限：`backend/internal/service/auth_service_test.go`、`backend/internal/router/authz_test.go`；仅支持现有注册/登录/JWT 与路由鉴权范围。
- 健康档案/记录/汇总：`backend/internal/router/health_http_test.go`、`health_update_http_test.go`、`health_validation_http_test.go`、`health_summary_http_test.go`、`backend/internal/repository/health_tx_test.go`。
- 运动：`backend/internal/router/sport_http_test.go`、`sport_advice_http_test.go`、服务层 sport/advice/risk 测试；历史阶段验收见 `docs/phase5-final-acceptance.md`。
- RAG：`docs/phase6-step2-report.md`、`phase6-step3a-report.md`、`phase6-step3b-report.md`、`phase6-step3c-report.md`、`phase6-step4-report.md` 与 `phase6-step4-archive-report.md`。这些文档记载了各自时点的测试与联调结果；本盘点未重新执行。

### 已实现但当前未验证/未完整验证

- 真实模型商用端点与真实健康咨询效果；已有文档明确 Step 4 使用 mock/本地伪兼容服务。
- 当前工作区完整前后端流程、所有迁移在演示库落地、数据库/Redis 运行状态、生产 Docker 部署。
- 运动前端浏览器端端到端；既有验收记录明确缺少 Vitest/Playwright。
- C3 Linux Docker 实际运行 UID/GID、权限和持久化，详见 [S3-F-002 主报告](S3-F-002-autonomous-acceptance-report.md)。

### 未发现实现或文档明确标记未实现

- 面向终端用户的 RAG 健康问答和依据展示 Vue 页面/API。
- 整合健康数据、RAG 问答与运动建议、支持连续多轮并可调用已有业务能力的健康管理 Agent。
- AI 健康上下文构建器：档案、健康记录、运动约束注入现有 AI 对话（`docs/ai.md` 明确未实现）。
- 全面的运动习惯追踪（每日打卡/连续性等）业务闭环：现有运动配置与建议能力存在，但静态范围内未发现完整习惯追踪 UI/API。

## 阶段门槛

- A→B：满足。主报告已同步到 2026-11-26 最新 R-11 Linux Docker 复验，C2/C3 状态已更新，整体仍为 `CONDITIONAL PASS`。
- **B→C：待用户确认缺口清单。** 仓库已有运动目标/配置/建议/历史/详情实现，下一阶段应先确定新增“运动目标和习惯管理”相对现有 `sport_user_config`、建议草稿/确认/历史功能具体补哪些缺口；本盘点不授权修改代码、Migration 或数据库。

## 执行边界

本阶段为只读代码/文档盘点，仅新增本文件作为清单交付；未运行测试、未访问数据库/Redis、未运行 Docker、未调用 LLM/API、未执行 Migration/Seed/Git 写操作。结论基于 2026-11-26 工作区静态内容与引用的历史证据，未验证项不代表失败。
