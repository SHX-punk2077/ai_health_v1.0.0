# PHASE 10 — DOCUMENTATION FACTUAL ALIGNMENT REPORT

- 日期：2026-11-26（Asia/Shanghai）
- Canonical Prompt：用户提供的 `PHASE 10 — DOCUMENTATION FACTUAL ALIGNMENT` 附件；正式实施授权由用户随后明确批准。本报告不复述 Prompt 全文。
- 结论：**CONDITIONAL PASS**
- 范围：只改文档；未改代码、测试、Migration、数据库、Docker、运行配置或依赖。

## 状态摘要

| 工作包 | 状态 | 结果 |
|---|---|---|
| 数据库文档 | PASS | 对照 000001–000006 实际 up migration，计数为 19 张应用表；补列草稿表及迁移职责，区分 `schema_migrations` 元数据表。 |
| API 文档 | PASS | 移除虚构 SSE 行为；补 Agent 和内部知识路由/鉴权说明、当前响应字段与错误码缺口提示。 |
| AI/预算文档 | PASS（实现事实） | 统一 DeepSeek 单一真实供应商；记录调用次数预算、Epoch/Ledger/Anchor 角色及配额错误映射差异。R8/R-12 原件凭证仍待核验。 |
| 架构/索引 | PASS | 更新 AI 链路和当前验证状态；加入 PHASE 9/10 报告索引。 |
| 隐私治理 | PENDING USER GOVERNANCE DECISION | 未修改 `AGENTS.md`、`docs/health-privacy.md` 或既有隐私承诺；在 AI 文档标出代码数据流与隐私口径冲突。 |
| 交付/运行时 | NOT VERIFIED / BLOCKED | 不属于本阶段验证范围；PHASE 8E 保持 BLOCKED。 |

## 执行前基线与保护

- Branch：`main`
- HEAD：`ef7859d655683f63aad939193440bad2ac6e6aa4`
- 执行前工作区状态项：7062（既有 dirty/untracked 内容）。
- 下列文件已有未提交差异，逐份审阅后只做精确的文档事实修订，保留其余既有差异：`README.md`、`docs/README.md`、`docs/database.md`、`docs/api.md`、`docs/ai.md`。
- `docs/architecture.md` 执行前为干净跟踪文件，按 Prompt 修订。
- PHASE 9 报告存在且未修改；PHASE 10 报告目标起初不存在。
- `docs/health-privacy.md` 及 `AGENTS.md` 未修改。健康数据发送 DeepSeek 的治理冲突不是文字事实可代替的产品决策。

## 本阶段修改文件

| 文件 | 本阶段实际修订 |
|---|---|
| [README.md](../README.md) | 技术栈供应商改为 DeepSeek；模型表改为 19 张应用表并纳入 000001、000004–000006；将历史测试 PASS 标为以阶段报告为准，明确当前健康前端缺口及 PHASE 8E 阻塞；删除其他厂商切换指引。 |
| [docs/README.md](README.md) | 数据库条目改为 19 张应用表；更新 AI 文档摘要；新增 PHASE 9 和 PHASE 10 报告索引。既有历史索引保留。 |
| [docs/database.md](database.md) | Migration 计数拆分为 13+2+3+1=19；新增 `sport_recommendation_draft` 对应 entity；说明 000002/000003 不建表，`schema_migrations` 为独立元数据表；测试说明改为 19 张应用表。 |
| [docs/api.md](api.md) | 增补会话详情和 `/agent/chat`；更新问答响应示例；明确 `stream=true` 被拒绝且不支持 SSE；增加 Go 内部知识接口及 `X-Internal-Token` fail-closed 认证说明（非 JWT 用户 API）；记录配额错误码实现差异。 |
| [docs/ai.md](ai.md) | 更新供应商为 DeepSeek 单一真实供应商、mock 离线模式；把 Step 4 的旧范围标为历史快照；标明 Agent 及健康上下文已进入代码；新增当前状态、调用次数预算、P5、Epoch/Ledger/Anchor、部署缺口和未验证状态。隐私冲突保留待决。 |
| [docs/architecture.md](architecture.md) | 更新供应商冻结、AI/Agent/RAG/CallCounter 调用链、预算计量和当前运行时未验证状态。 |
| [本报告](phase10-documentation-factual-alignment-report-2026-11-26.md) | 新增 PHASE 10 独立交付报告；未覆盖历史报告。 |

## 核验依据

### Migration 表清单

按文件名顺序只读统计实际 `CREATE TABLE`：

| Migration | 创建表数 | 职责 |
|---|---:|---|
| `000001_init.up.sql` | 13 | 基础用户、权限、健康、运动、AI 会话数据表 |
| `000002_seed.up.sql` | 0 | 种子数据 |
| `000003_rbac_permissions.up.sql` | 0 | RBAC 权限数据迁移 |
| `000004_sport_recommendation.up.sql` | 2 | 运动配置与正式建议 |
| `000005_knowledge_base.up.sql` | 3 | 知识文档、切片、索引版本 |
| `000006_sport_recommendation_draft.up.sql` | 1 | 运动建议草稿 |
| **合计** | **19** | 应用表；迁移工具维护的元数据表另计 |

### 源码证据

- AI 路由：`backend/internal/router/v1_ai.go` 注册 conversation list/create/detail/messages/delete、`POST /chat`、`POST /agent/chat`；两条聊天路由各有 uid 限流。
- 健康路由：`backend/internal/router/v1_health.go` 注册 profile、records、summary、trends 和旧 `/trend` 别名，全部使用 auth 中间件。
- 运动路由：`backend/internal/router/v1_sport.go` 注册草稿 create/detail/confirm/discard；资料 `POST/PUT /infos` 仍有权限门控并由当前 handler 返回 `ErrNotImpl`。
- 内部知识路由：`backend/internal/router/v1_internal.go` 使用 `InternalAuth(token)`，包括 import/status、index chunks/versions/build-result/activate/fail/validate、retrieval/search；不使用 JWT。
- 请求/响应 DTO：`backend/internal/dto/request/ai.go` 中 ChatReq 的 `stream=true` 注释注明不支持并由服务端拒绝；Agent 请求包括 message、conversationId、healthDataConsent、symptomFlags。`backend/internal/dto/response/ai.go` 定义引用、usage、retrieval、安全信息和 Agent 结果字段；`response/sport.go` 的建议 DTO 含 draftId/status/expiresAt/saved。
- Agent：`backend/internal/service/ai_agent_service.go` 定义四意图，使用硬编码关键词分类；个人健康意图无 consent 时直接返回 consentRequired，不构建上下文；同意后调用敏感上下文路径。运动建议会生成草稿，正式确认由独立接口完成。
- 预算：`backend/internal/bootstrap/app.go` 生产初始化要求 `OpenBudget` 成功；`backend/internal/ai/callcounter/epoch.go` 固定 Epoch 路径 `/app/budget/epoch.json`；bootstrap 允许通过 `AIH_AI_CALLCOUNTER_PATH` 指定 Ledger 路径；Anchor 由 Ledger 路径加 `.anchor` 后缀派生。
- 配额错误：`backend/internal/service/ai_service.go` 的 `mapLLMError` 对 quota 错误仍返回 LLM 错误；`backend/internal/pkg/errcode/errcode.go` 未定义 60007。实现差异记录为 **IMPLEMENTATION GAP — NOT FIXED**。
- 前端/RAG/Docker/运行时状态引用 PHASE 9 静态盘点报告；本阶段未升级静态结论为运行时 PASS。

## 保留与未解决事项

1. **隐私治理：** 代码在 `healthDataConsent` 为 true 时可构造白名单健康指标上下文并走敏感上下文调用；`docs/health-privacy.md` 保留“未向外部模型发送健康数据”等既有承诺。未改政策或数据流，标记 `PENDING USER GOVERNANCE DECISION`。其他文件只增添冲突提示。
2. **配额映射：** 冻结目标为 60007 / HTTP 429 / 不可重试；当前代码映射不符合，未修复，状态 `IMPLEMENTATION GAP — NOT FIXED`。
3. **R8/R-12 来源凭证：** `AGENTS.md` 说明指定 R8 原件及哈希尚未核验。PHASE 10 提及的 R-12 来源凭证也未在本阶段取得并验证；不把相关数值或错误码说成原始规格已核验。已在 AI 文档明确列出 provenance 限制。
4. **部署差距：** RAG sidecar 缺 Dockerfile/Compose 服务；Go 与 sidecar 默认端口不一致；内部 token 必须配置且空值 fail-closed；预算 Epoch/Ledger 持久化未完成；Compose 默认 JWT 密钥不安全；真实 DeepSeek 需显式授权目标及安全密钥注入；前端依赖可复现性问题；PHASE 8E 执行通道 BLOCKED。仅记录，不改部署文件或宣称可运行。
5. **未解决实现缺口：** 健康档案前端占位、AI 会话历史前端接入不完整、Dashboard 静态、运动资料写接口为桩、真实 DeepSeek/RAG/Go/前端运行时未验证。
6. **潜在冲突内容：** README 等文件含原有的大范围未提交改动。本阶段仅修改列于上表的明确事实段落；文档中的阶段历史、此前测试记录和其他既有差异均未重写。无法从源码/现有证据确认的逐项 API 行为不作扩写，保留原状并以本报告记录核验边界。

## 验证与 Git 对照

- 验证：Migration 文件名和 `CREATE TABLE` 数量静态核对；路由、DTO、Service、配置与预算代码只读核对；`git diff --check` 退出码 0（Git 给出 LF 将转为 CRLF 的提示）。
- 未执行 Go/前端构建、Go/pytest/前端测试、数据库/Redis、Docker、真实 DeepSeek 或任何外部 API。
- Git 写操作：无；HEAD 未变；分支仍为 `main`。
- 执行前状态项：7062；执行后状态项：7064，较执行前计数增加 2。新增报告应增加 1 项；另一项差值无法仅凭本轮记录的总数定位到具体路径，故 Git 状态计数变化说明为 `PARTIALLY ATTRIBUTED`。未做清理或恢复。
- 其余原有 dirty/untracked 状态保留。由于工作区包含大量既有未跟踪文件，本报告不把它们归属给本阶段。

## 下一阶段建议

先由用户决策健康数据进入 DeepSeek 上下文的隐私治理口径，并核实 R8/R-12 来源凭证；随后为配额错误映射单独授权代码修复。健康前端与 AI 会话历史可另行授权实现。部署/RAG/预算持久化和运行时验证须分别确认拓扑设计与外部执行通道。PHASE 8E 继续 BLOCKED；本报告不授权 PHASE 11，也不启动后续阶段。

