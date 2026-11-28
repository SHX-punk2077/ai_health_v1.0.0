# 第六阶段 Step 5 S3-D-001：生产 AIService 接入前置审查报告

| 项目 | 内容 |
| --- | --- |
| 任务编号 | S3-D-001 |
| 阶段 | 第六阶段 Step 5 |
| 工作性质 | 只读审查、架构分析、风险识别、方案设计 |
| 审查日期 | 2026-11-23 |
| 审查对象 | 工作区当前源码状态（非仅 HEAD） |
| Git HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 分支 | `main` |
| 真实 API 调用 | 0 次 |
| 计数器 Reserve/Complete | 0 次 |
| 数据库/Redis/Migration/Seed 操作 | 0 次 |
| 源码/测试/配置修改 | 0 处 |
| 文档写操作 | 仅本报告（新增）与 `docs/README.md` 一行索引 |
| 最终结论 | **GO（仅限制定下一阶段 S3-D 开发任务书）**；生产真实 Provider 接入仍为 **NO-GO** |

> 本报告所有结论均给出源码路径、函数/结构体名称与行号。无法从源码确认的事项显式标记 **UNKNOWN**，不以文件名或经验推断代替证据。

---

## 0. 结论摘要

### 0.1 七个核心问题的直接回答

| # | 问题 | 结论 | 关键证据 |
| --- | --- | --- | --- |
| 1 | 生产 AIService 当前真实调用链是什么？ | 已完整追踪：`POST /api/v1/ai/chat` → JWTAuth → RateLimit → `AIHandler.Chat` → `AIService.Chat` → 检索（RAG Sidecar 内部 HTTP）→ `AIService.generate` → `llm.OpenAIOptions.Generate` → `POST {base_url}/chat/completions` → 解析/安全处理 → `AIRepo.AppendTurn` → 响应。生产链路只有一个 LLM 调用点。 | `backend/internal/router/v1_ai.go:14-24`、`backend/internal/service/ai_service.go:157-262`、`:371-425`、`backend/internal/ai/llm/openai.go:89-198`、`backend/internal/bootstrap/app.go:61-62` |
| 2 | DeepSeek 配置、模型选择及 Thinking 如何传递？ | Provider/Model/BaseURL 由 `ai.provider` + 预设 + 环境变量三层决定；生产默认 `mock`。Thinking 字段在 `llm.Request` 中存在且 `openai.go` 可序列化，但 **`AIService.generate` 未设置 Thinking**，因此生产请求体不含 `thinking` 字段，DeepSeek 将按官方默认启用 thinking。判定 **FAIL**。 | `backend/internal/config/config.go:114-121`、`backend/internal/ai/llm/llm.go:32-59`、`backend/internal/ai/llm/openai.go:127-131`、`backend/internal/service/ai_service.go:378-385` |
| 3 | 生产调用能否统一经过 CallCounter？是否存在绕过路径？ | **不能**。生产 `AIService` 没有计数器字段或依赖，`bootstrap` 未注入计数器，生产链路不存在任何 `Reserve`/`Complete` 调用。没有第二条绕过路径（唯一 `Generate` 调用点即该链路），但主链路本身完全未受计数器保护。判定 **未接入（P0）**。 | `backend/internal/service/ai_service.go:57-73`、`:387`、`backend/internal/bootstrap/app.go:61-62` |
| 4 | 预算、超时、失败、进程中断、计数器异常如何处理？ | 生产仅有：单请求 30s 超时、`max_tokens`、字符长度上限、单用户 20 次/分钟限流（Redis 故障时 fail-open）、应用层有限重试（默认最多 3 次上游请求）。**不存在** 调用次数上限、USD 预算闸门、输入 token 上界、Reserve 前置、Complete 落账、计数器异常 fail-closed。这些能力只存在于 `llmprobe`。 | `backend/internal/service/ai_service.go:373-405`、`:391-419`、`backend/internal/middleware/rate_limit.go:17-31`、`backend/internal/pkg/cache/cache.go:70-79`、`backend/cmd/llmprobe/run.go:195-233` |
| 5 | 用户健康上下文是否遵守最小必要原则？ | 当前 AI 上下文只含：固定 SystemPrompt、公共知识库片段、当前会话最近 10 条消息、本次问题。**不读取健康档案、体检记录、用户画像或 PII**，检索对象仅限 `visibility=public AND owner_user_id IS NULL` 的已审核知识文档。满足最小必要；用户问题本身与历史问答会发送给第三方，这是问答业务不可避免的输入。 | `backend/internal/service/ai_service.go:304-369`、`backend/internal/repository/knowledge_repo.go:93-114`、`backend/internal/service/knowledge_retrieval_service.go:123` |
| 6 | Mock Provider 与真实 Provider 是否具有可靠隔离？ | 选择逻辑单一：`provider=="mock"` 才使用 Mock，否则构造 OpenAI-compatible 客户端；无请求参数或测试参数可切换 Provider。生产/部署默认均为 `mock`；测试通过 Fake LLM/`httptest` 完全离线，不读取真实 Key。真实 Key 缺失时启动期 `Fatal`（`AIH_AI_ALLOW_NO_KEY=1` 仅豁免启动检查，不放行真实调用）。隔离 **PASS**，但需补启动期“生产禁止 mock / 禁止未授权模型”的显式护栏。 | `backend/internal/ai/llm/provider.go:11-26`、`backend/internal/ai/llm/mock.go:10-19`、`backend/internal/config/config.go:180-185`、`backend/cmd/api/main.go:51-56`、`deploy/docker-compose.yml:78-81` |
| 7 | 现有测试能否安全验证生产接入逻辑而不触碰真实库/API？ | 现有测试对真实 LLM 是安全的（Fake LLM / `httptest`，无真实 Key 读取）；对数据库有明确破坏性（`DROP` 18 表、`TRUNCATE`、重放 migrations），但仅在 `AIH_TEST_MYSQL_DSN` 指向以 `_test` 结尾的库时才执行，否则 `t.Skip`；Redis 测试固定 DB 15 并 `FLUSHDB`。**当前测试不能验证生产接入逻辑**：Thinking、CallCounter 接入、重试放大、预算闸门均无覆盖。 | `backend/internal/model/entity/testdb_test.go:54-181`、`backend/internal/service/ai_service_test.go:22-85`、`backend/internal/service/auth_service_test.go:74-91`、`backend/internal/ai/llm/thinking_test.go:12-93`、`backend/cmd/llmprobe/run_test.go:322` |

### 0.2 关键判定表

| 验收项 | 判定 | 说明 |
| --- | --- | --- |
| A1 生产调用链完整性 | PASS | 入口→Handler→Service→Client→HTTP→落库全部可定位，无未解释调用点 |
| A2 Thinking 参数 | **FAIL** | `AIService.generate` 未设置 `Thinking`，请求体不含 `thinking`，DeepSeek 默认 enabled |
| A3 Provider 配置优先级 | PASS（附条件） | 优先级可判定；默认模型 `deepseek-chat` 与已授权探针模型 `deepseek-flash` 不一致，列为 P0 |
| B1 CallCounter 接入/绕过 | **FAIL** | 无接入、无 Reserve、无 Complete；无第二绕过路径 |
| B2 Reserve/Complete 时序 | **FAIL** | 生产链路不存在该时序；探针时序不能替代 |
| B3 预算限制 | **FAIL** | 生产无次数/费用/token 上界；仅探针具备 |
| C1 健康上下文最小化 | PASS（附 INFO） | 无健康档案/PII 进入第三方；问题与历史消息本身会外发 |
| C2 用户隔离 | PASS（附 P1） | 身份链、会话归属、消息读取、检索均隔离；Redis 故障时鉴权/限流 fail-open |
| D1 Mock/真实隔离 | PASS（附条件） | 环境隔离表见 10 节；缺生产启动期护栏 |
| E1 测试安全性 | PASS（附条件） | 副作用明确且有 `_test` 库名护栏；仍依赖环境变量正确设置 |
| E2 后续测试设计 | PASS | 见 12 节，覆盖失败与异常 |
| F1 生产接入方案 | PASS | 见 13 节，可转化为任务书 |
| F2 风险分级 | PASS | 见 14 节，P0/P1/P2/INFO 齐备 |

### 0.3 P0 风险清单（详细分析见 14 节）

| 编号 | 风险 | 一句话结论 |
| --- | --- | --- |
| P0-1 | 生产真实调用完全绕过 CallCounter | 无 Reserve，额度/次数/预算约束无法落到真实调用前 |
| P0-2 | Thinking 未显式 disabled | 请求体无 `thinking` 字段，沿用上游默认 enabled |
| P0-3 | 生产应用层自动重试与降级重发 | 单次用户请求最多 3 次上游调用，计数与费用语义被放大 |
| P0-4 | 无生产预算闸门与输入 token 上界 | 现有配置单次最坏费用约 $0.0097，与 $0.50/200 次口径不兼容 |
| P0-5 | 生产切换真实 Provider 无模型/Provider 授权护栏 | 默认模型预设 `deepseek-chat`，与已授权 `deepseek-flash` 不一致，可误用未审模型 |

---

## 1. 审查目的与授权范围

### 1.1 目的

确认生产 AIService 在接入真实 LLM Provider 之前的实际代码现状、能力差距、安全边界与风险，并给出可转化为下一阶段任务书的接入方案。本任务**不实施**任何接入改动。

### 1.2 允许执行（已执行范围）

- 读取生产 AIService、Provider、配置与完整调用链源码；
- 读取 CallCounter 源码、接口定义与测试；
- 读取 llmprobe 与 S3-A/S3-B/S3-C 已归档报告作为已接受基线；
- 只读检查配置项与环境变量名称（未读取任何 Key 值）；
- 只读检查 Git HEAD、分支、工作区状态与 `git diff --check`；
- 分析单元/集成测试及其潜在数据库副作用（未运行 Go 测试）；
- 编写本报告，并在 `docs/README.md` 增加一行索引。

### 1.3 明确未执行（遵守禁止项）

| 禁止项 | 状态 |
| --- | --- |
| 修改 Go/Python/Vue 生产源码 | 未执行 |
| 修改测试源码/配置/Prompt/Provider 参数 | 未执行 |
| 修改 CallCounter 数据结构/算法/恢复机制 | 未执行 |
| 构建或替换生产可执行文件 | 未执行 |
| 真实 DeepSeek 或其他 LLM API 请求 | 未执行（0 次） |
| 执行 llmprobe / Reserve / Complete | 未执行（0 次） |
| 读取/输出/复制/保存/扫描 Key 值 | 未执行（只审查变量名与判断逻辑） |
| MySQL/Redis/Migration/Seed/清理 | 未执行（0 次） |
| Git add/commit/push/reset/checkout/stash/clean/merge/rebase | 未执行（0 次） |
| 删除/移动/覆盖现有文件 | 未执行 |
| 自动修复发现的问题 | 未执行 |
| 进入 S3-E 或后续阶段 | 未执行 |

### 1.4 证据口径

- 行号取自**工作区当前文件**，与 HEAD 可能存在差异（工作区有 46 个未提交修改，见 2 节）；
- 「源码证据」= 可直接定位的代码行；「推断」一律不写入结论，除非明确标记为推断；
- 涉及“默认行为”的结论需同时有代码证据与官方/已归档文档证据；
- 未执行任何运行时验证（无真实调用、无测试执行），因此所有“运行时行为”结论都基于静态代码路径。

### 1.5 敏感信息与 `AIH_CARRIER` 会话级残留声明

- 本审查**未读取任何 API Key 值**。对 Key 只审查：变量名、来源优先级、存在性判断、日志/错误路径是否可能输出值。
- 审查过程中确认为**存在**的会话级环境变量：`AIH_CARRIER`。仅通过 `Test-Path env:AIH_CARRIER` 与长度属性确认其存在（长度 35），**未读取、未输出、未复制、未保存、未转移其值**。
- 该残留属于会话级运维环境问题，记录在此供后续处置；本报告与任何交付文件都不包含其值。后续任务在处理该变量前必须取得单独授权，并禁止将其写入日志、报告、Git 或数据库。

---

## 2. Git 基线与工作区状态

### 2.1 基线

| 项目 | 值 |
| --- | --- |
| 工作目录 | `D:/GoLand_workspace/Projects/ai_health` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 分支 | `main` |
| `git status --porcelain` 行数 | 142 |
| 未暂存修改 | 46 |
| 未跟踪 | 96 |
| 已暂存 | 0 |
| `git diff --check` | CLEAN（无空白错误） |

### 2.2 审查基线说明

工作区**不是干净基线**。46 个未暂存修改中包含 AI 链路关键文件：

- `backend/internal/service/ai_service.go`
- `backend/internal/config/config.go`、`backend/internal/config/config_test.go`
- `backend/internal/router/v1_ai.go`、`backend/internal/router/router.go`
- `backend/internal/bootstrap/app.go`
- `backend/internal/handler/ai_handler.go`、`backend/internal/dto/request/ai.go`、`backend/internal/dto/response/ai.go`
- `backend/internal/repository/ai_repo.go`、`ai_repo_test.go`
- `backend/configs/config.yaml`
- `docs/README.md`（本任务修改前已为 M 状态：相对 HEAD 35 insertions / 1 deletion）

因此本报告的审查对象是**工作区当前状态**，而非 HEAD 提交内容。生产接入前必须先把工作区冻结为可追溯 commit，否则生产构建来源不可审计（风险 P1-6）。

### 2.3 工作区中与生产接入相关的既有未提交改动（只读观察）

本报告不评价这些改动的正确性，只记录它们影响审查口径：AI 服务、配置加载、AI 路由与 bootstrap 装配均在未提交状态，说明“当前生产代码”本身仍处于开发迭代中，不能视为已冻结的生产基线。

---

## 3. 生产 AIService 调用链

### 3.1 端到端链路（A1）

```text
HTTP POST /api/v1/ai/chat
  -> Gin 路由组（prefixAI + JWTAuth + RateLimit）      backend/internal/router/v1_ai.go:15-22
  -> middleware.JWTAuth                              backend/internal/middleware/auth.go:29-83
       Bearer 解析 -> tokens.Parse(raw,"access") :44
       Redis access-token 白名单校验 :52-61（Redis 故障仅告警降级 :54-56）
       c.Set(consts.CtxUID, claims.UID) :79
  -> middleware.RateLimit(store,"uid",20/min)        backend/internal/middleware/rate_limit.go:17-31
  -> AIHandler.Chat                                  backend/internal/handler/ai_handler.go:93-105
       bindJSON -> currentUID(c) -> svc.Chat(...)
  -> AIService.Chat                                  backend/internal/service/ai_service.go:157-262
       uid==0 拒绝 :159；enabled/长度/依赖校验 :162-180
       assessSafety(question) :181
       resolveConversation / requireConversation       ai_service.go:267-302（repo 层带 user_id :27-34）
       repo.RecentMessages(HistoryLimit)               ai_service.go:189-195；ai_repo.go:154
       KnowledgeRetrievalService.Retrieve              knowledge_retrieval_service.go:123（RAG Sidecar 内部 HTTP）
       buildContext -> ListPublicDocumentsByIDs        ai_service.go:304-351；knowledge_repo.go:93-114
       buildMessages（SystemPrompt + 历史 + 问题）     ai_service.go:353-369
  -> AIService.generate                              ai_service.go:371-425
       llm.Request{Model,Messages,Temperature,MaxTokens,Timeout,JSONMode} :378-385
       s.client.Generate(ctx, req) :387  <-- 生产唯一 LLM 调用点
  -> llm.OpenAIOptions.Generate                      backend/internal/ai/llm/openai.go:89-198
       payload 组装 :115-131（含 thinking 条件序列化 :127-131）
       context.WithTimeout（req.Timeout -> client.timeout -> 30s）:137-145
       POST {base_url}/chat/completions :147；Authorization: Bearer :154
  -> External LLM API
  -> 响应解析 classifyStatus / Usage 条件填充         openai.go:163-196
  -> parseModelAnswer                                ai_service.go:638-664
       JSON 解析失败 -> repair 消息重试              ai_service.go:408-419
  -> verifyCitations                                 ai_service.go:427-491
  -> assessSafety 违规判定 + composeAnswer 替换       ai_service.go:232-233；ai_safety.go:109-127
  -> AIRepo.AppendTurn 单事务落库（用户+助手消息）    ai_repo.go:97
  -> 响应返回前端
```

### 3.2 逐层证据

| 层 | 文件:行号 | 证据 |
| --- | --- | --- |
| 路由注册 | `backend/internal/router/v1_ai.go:14-24` | `g := v1.Group(prefixAI, auth)`；`:22 g.POST("/chat", middleware.RateLimit(store,"uid",20,time.Minute), h.Chat)` |
| 认证中间件 | `backend/internal/middleware/auth.go:29-83` | 解析 Bearer → `tokens.Parse(raw,"access")` (:44) → Redis 白名单 (:52-61) → `c.Set(consts.CtxUID, claims.UID)` (:79) |
| 用户 ID 上下文键 | `backend/internal/consts/consts.go:35` | `CtxUID = "uid"` |
| 用户 ID 提取 | `backend/internal/handler/bind.go:42-49` | `currentUID` 从 `c.Get(consts.CtxUID)` 取 `uint64`，缺失返回 0 |
| Handler | `backend/internal/handler/ai_handler.go:93-105` | `bindJSON` → `h.svc.Chat(c.Request.Context(), currentUID(c), &req)`；注释 `:14` 明确「请求体不接受 user_id」 |
| 请求 DTO | `backend/internal/dto/request/ai.go:15-23` | `ConversationID *uint64`、`Message`/`Content`（`max=8000`）、`Stream bool`；**无 user_id 字段**；`Question()` 见 `:52-60` |
| Service 入口 | `backend/internal/service/ai_service.go:157-180` | 签名 `Chat(ctx, uid, *request.ChatReq)`；`uid==0` → `ErrUnauthorized`；enabled/流式/空问题/长度校验 |
| 会话归属 | `ai_service.go:267-302`；`ai_repo.go:27-34` | `requireConversation` 校验 `uid`；repo `Where("id = ? AND user_id = ?")` |
| 历史读取 | `ai_service.go:189-195`；`ai_repo.go:154` | `RecentMessages(ctx, conv.ID, HistoryLimit)`，只按已校验归属的会话 ID |
| 检索 | `knowledge_retrieval_service.go:123` | `Retrieve(ctx, query, topK)` 无用户身份参数；混合检索由 RAG Sidecar 完成 |
| 检索回表校验 | `ai_service.go:211`、`:304-351`；`knowledge_repo.go:93-114` | `ListPublicDocumentsByIDs` 只返回 public/owner NULL/active/approved 的文档 |
| Prompt 组装 | `ai_service.go:353-369` | 系统提示 + 近 10 条历史（单条截 300 字符）+ 本次问题；无健康档案 |
| LLM 客户端 | `backend/internal/ai/llm/provider.go:11-26` | `FromConfig`：`mock` → `NewMock()`；否则 `NewOpenAICompatible` |
| HTTP 实现 | `backend/internal/ai/llm/openai.go:89-198` | payload、timeout、POST、Bearer、响应读取上限 1 MiB、状态分类、Usage 条件填充 |
| 解析 | `ai_service.go:638-664` | 允许代码块包裹，必须单 JSON 对象，`answer` 非空 |
| 引用校验 | `ai_service.go:427-491` | 仅保留本次上下文真实存在且文档仍公开有效的引用，最多 5 条 |
| 安全处理 | `ai_service.go:232-233`；`ai_safety.go:109-127` | 违规用药建议整段替换为固定话术，模型原文不返回 |
| 落库 | `ai_service.go:579-586`；`ai_repo.go:97` | `AppendTurn` 单事务写入本轮两条消息，失败整体回滚 |
| 装配 | `backend/internal/bootstrap/app.go:61-62` | `llmClient := llm.FromConfig(&cfg.AI)`；`NewAIService(...)` —— **未注入计数器** |

### 3.3 调用点穷举与“绕过路径”核查

在 `backend` 全仓（含测试）检索 `Generate` 调用，生产代码只有一处：

| 调用点 | 性质 |
| --- | --- |
| `backend/internal/service/ai_service.go:387` | 生产问答唯一调用点 |
| `backend/cmd/llmprobe/run.go:250-260` | 独立探针工具，非 HTTP 服务路径 |
| `backend/internal/ai/llm/*_test.go`、`backend/cmd/llmprobe/*_test.go` | 测试 |

结论：

1. **不存在绕过 AIService 直接调 Provider 的第二个生产调用路径**；`sport`/`health` 等 Service 不引用 `llm` 包。
2. 但这不等于“生产受计数器保护”：唯一的生产调用点本身**不经过** CallCounter。
3. 生产 HTTP 服务不会调用 `llmprobe`；探针是独立二进制，自带计数器与授权开关，不能作为生产保护证据。

### 3.4 HTTP Transport 与隐式重试

| 项目 | 现状 | 证据 |
| --- | --- | --- |
| Client 构造 | `HTTPClient` 为 nil 时使用 `&http.Client{}` | `backend/internal/ai/llm/openai.go:42-56`（`:46`） |
| Transport | 未自定义，使用 `http.DefaultTransport`（默认协商 HTTP/2；受环境代理变量影响） | `openai.go:46` |
| 应用层重试 | `generate` 的 attempt 循环 + jsonMode 降级 + repair 消息 | `ai_service.go:373-419` |
| 客户端内部重试 | `Generate` 只发起一次 `client.Do`，无显式循环重试 | `openai.go:147-168` |
| 传输层隐式重放 | HTTP/2 场景（GOAWAY/REFUSED_STREAM）Go 传输层可自动重放请求体，S3-B 前置审查已指出最多 7 次 | `docs/phase6-step5-s3b-preflight-review.md:32`（已接受基线） |

生产接入必须使用探针已验证的加固 Transport（禁 h2、禁环境代理、禁重定向、禁 keep-alive、四层超时），否则“禁止自动重试”无法成立（见 `backend/cmd/llmprobe/transport.go:12-58`，仅作为参考基线，不在本任务修改）。

### 3.5 响应解析、超时与持久化的实际语义

- **超时**：`Request.Timeout` 由 `s.cfg.AI.Timeout` 提供（`ai_service.go:383`），`openai.go:137-145` 用 `context.WithTimeout` 包裹单次请求；配置上限 120s（`config.go:207-212`）。HTTP Server 的 `WriteTimeout` 与 30s LLM 超时的叠加行为未在运行时验证，标记 **UNKNOWN**（不阻塞结论）。
- **Usage**：`openai.go:193-196` 仅当上游返回 `usage` 时填充；`AIService` 用 `Usage.TotalTokens` 写 `TokenCount`（`ai_service.go:234-239`），不伪造、不补 0。生产侧没有 `usageVerified` 概念，费用只能事后估算（风险 P1-4）。
- **持久化**：只有回答确定后才开启事务写本轮两条消息（`ai_service.go:156` 注释、`:240`）；检索/模型失败不落库（测试 `TestAIChatRetrievalFailureWritesNothing`、`TestAIChatLLMFailureWritesNothing`）。
- **日志**：`logChat`（`ai_service.go:751-767`）只记录 uid/convID/status/reason/耗时/计数/model，不记录问题、回答、token 或密钥。

### 3.6 调用链结论

- 生产调用链**可完整追踪**（A1 PASS），只有唯一 LLM 调用点，无未解释的第二入口。
- 调用链中**没有**任何额度/预算/计数器环节；`bootstrap` 装配也未提供。
- 生产链路与探针链路在“单次请求、无重试、预算闸门、加固 Transport、thinking disabled”上**完全不一致**，不能把探针证据外推到生产。

---

## 4. Thinking 参数审查（A2）

### 4.1 字段与序列化证据

| 位置 | 内容 | 证据 |
| --- | --- | --- |
| 类型定义 | `ThinkingEnabled` / `ThinkingDisabled` | `backend/internal/ai/llm/llm.go:32-39` |
| 配置结构 | `ThinkingConfig{ Type ThinkingType }` | `llm.go:41-45` |
| 请求字段 | `Request.Thinking *ThinkingConfig`（**可选**；`nil` 表示不发送） | `llm.go:57-59` |
| 合法性校验 | 非 nil 时只允许 enabled/disabled，否则发送前拒绝 | `backend/internal/ai/llm/openai.go:106-113` |
| JSON 序列化 | `if req.Thinking != nil { payload["thinking"] = map[string]string{"type": string(req.Thinking.Type)} }` | `openai.go:127-131` |
| 上游默认行为 | DeepSeek 官方：省略 `thinking` 字段时默认 **enabled** | 已归档证据 `docs/phase6-step5-s3b-budget-audit.md:30`、`:110` |

### 4.2 生产调用是否显式设置 disabled

`AIService.generate` 构造请求时只设置 6 个字段：

```go
req := &llm.Request{
    Model:       s.cfg.AI.Model,
    Messages:    messages,
    Temperature: s.cfg.AI.Temperature,
    MaxTokens:   s.cfg.AI.MaxTokens,
    Timeout:     s.cfg.AI.Timeout,
    JSONMode:    jsonMode,
}
```

证据：`backend/internal/service/ai_service.go:378-385`。**没有 `Thinking` 字段**。

因此：`req.Thinking == nil` → `openai.go:127` 条件不成立 → 请求 JSON 中**不含** `thinking` → DeepSeek 按默认启用 thinking。

### 4.3 nil / enabled / disabled 三态处理

| 状态 | 客户端行为 | 上游效果 | 生产是否使用 |
| --- | --- | --- | --- |
| `nil` | 不写 `thinking` 字段 | DeepSeek 默认 enabled | **是（当前生产行为）** |
| `disabled` | `{"thinking":{"type":"disabled"}}` | 关闭推理 | 否（仅 llmprobe 使用） |
| `enabled` | `{"thinking":{"type":"enabled"}}` | 启用推理 | 否 |

### 4.4 不同 Provider 的兼容性

- `llm.ThinkingConfig` 是通用 OpenAI-compatible 扩展，`openai.go` 对所有非 mock Provider 一视同仁地序列化该字段（`openai.go:127-131`）；qwen/glm/moonshot/openai 是否接受该字段未在本任务验证，标记 **UNKNOWN**（不阻塞 DeepSeek 接入结论）。
- `mock` Provider 不读取该字段（`backend/internal/ai/llm/mock.go:10-19`），因此 Mock 环境无法暴露 thinking 相关缺陷。

### 4.5 现有测试覆盖

| 测试 | 覆盖内容 | 是否覆盖生产 AIService |
| --- | --- | --- |
| `backend/internal/ai/llm/thinking_test.go:12` `TestGenerateThinkingPayload` | disabled/enabled/nil 三态请求体 | 否，只测 client 层 |
| `backend/internal/ai/llm/thinking_test.go:93` `TestGenerateRejectsUnknownThinkingType` | 非法值拒绝 | 否 |
| `backend/cmd/llmprobe/run_test.go:322` `TestProbeSendsThinkingDisabled` | 探针固定 disabled | 否，探针专用 |

**没有任何测试断言 `AIService` 发出的请求含 `thinking=disabled`**，这正是 12 节的第一个必测项。

### 4.6 判定

**FAIL。** 生产 DeepSeek 调用未显式传递 `{"thinking":{"type":"disabled"}}`：`AIService.generate` 不设置 `Thinking`，字段为 nil，请求体不含该键，上游默认启用 thinking。

影响：推理 token 消耗未被 `max_tokens` 预算覆盖、可能与 JSON 输出争抢预算导致空内容/解析失败、费用与延迟模型失真。

---

## 5. Provider 配置审查（A3）

### 5.1 配置项与来源

| 配置项 | 配置文件 | 环境变量 | 默认/预设 | 证据 |
| --- | --- | --- | --- | --- |
| Provider | `ai.provider` | `AIH_AI_PROVIDER` | 空 → `deepseek`（`ApplyDefaults`）；非法值启动失败 | `config.go:114-121`、`:189-197`、`config.yaml:38` |
| Base URL | `ai.base_url` | `AIH_AI_BASE_URL` | 空 → 按 provider 预设 | `config.go:198-200`、`:114-121` |
| Model | `ai.model` | `AIH_AI_MODEL` | 空 → 按 provider 预设（deepseek → `deepseek-chat`） | `config.go:201-203`、`:115` |
| API Key 变量名 | `ai.api_key_env` | — | 空 → `AIH_AI_API_KEY` | `config.go:59`、`:204-206` |
| API Key 值 | `ai.api_key`（当前为空） | `AIH_AI_API_KEY`（旧名 `AIH_LLM_API_KEY` 兼容回退） | 无 | `config.go:131-154`、`:57-61` |
| Timeout | `ai.timeout` | — | 30s；>120s 启动失败 | `config.go:207-212`、`config.yaml:43` |
| Max Tokens | `ai.max_tokens` | — | 1200；范围 64~8000 | `config.go:213-218`、`config.yaml:44` |
| Temperature | `ai.temperature` | — | viper 默认 0.3；范围 0~2 | `config.go:219-223`、`config.go:350-351`、`config.yaml:45` |
| History Limit | `ai.history_limit` | — | 10 | `config.go:224-229`、`config.yaml:46` |
| Max Message Chars | `ai.max_message_chars` | — | 1000；上限 8000 | `config.go:230-235`、`config.yaml:47` |
| Retrieval TopK | `ai.retrieval_top_k` | — | 5；上限 10 | `config.go:236-241`、`config.yaml:48` |
| Max Chunk Chars | `ai.max_chunk_chars` | — | 800 | `config.go:242-244`、`config.yaml:50` |
| Max Context Chars | `ai.max_context_chars` | — | 4000 | `config.go:245-247`、`config.yaml:49` |
| Max Retries | `ai.max_retries` | — | 默认 1（viper）；范围 0~2 | `config.go:252-257`、`config.go:350-351`、`config.yaml:51` |

### 5.2 优先级（实际生效顺序）

| 优先级 | 来源 | 证据 |
| --- | --- | --- |
| 1（最高） | 环境变量 `AIH_AI_*`（viper `SetEnvPrefix("AIH")` + `AutomaticEnv`，`Load` 中显式回填） | `config.go:341-407`（`:375-381`、`:392-398`） |
| 2 | `config.yaml` 的 `ai.*` | `config.go:341-363` |
| 3 | 内置预设（provider→base_url/model） | `config.go:114-121`、`:189-203` |

API Key 的特殊优先级（与其它项不同）：

```text
环境变量 AIH_AI_API_KEY（viper 覆盖 + 显式回填）
  > config.yaml ai.api_key（非空时保留，来源标记 config，启动告警）
  > ai.api_key_env 指定的变量（默认 AIH_AI_API_KEY）
  > 旧变量 AIH_LLM_API_KEY（兼容回退 + 弃用告警）
```

证据：`config.go:131-154`、`:341-407`；告警路径 `backend/cmd/api/main.go:42-50`。

风险说明：`config.yaml` 中的 `api_key` 若被填入真实值，会**优先于环境变量注入**生效（当环境变量未设置时），且该文件可能被提交到 Git；启动期只告警不阻断（`main.go:46-50`）。这是配置设计上的 P1 风险，当前该值为空（见 5.3）。

### 5.3 当前实际配置状态（工作区）

`backend/configs/config.yaml`（工作区当前）：

| 行号 | 配置 | 值 |
| --- | --- | --- |
| 29 | `ai:` | — |
| 31 | `enabled` | `true` |
| 38 | `provider` | `"mock"` |
| 39 | `base_url` | `""` |
| 40 | `api_key` | `""`（空字符串字面量，两个双引号字符） |
| 41 | `api_key_env` | `"AIH_AI_API_KEY"` |
| 42 | `model` | `""` |
| 43-51 | timeout/max_tokens/temperature/history_limit/max_message_chars/retrieval_top_k/max_context_chars/max_chunk_chars/max_retries | `30s / 1200 / 0.3 / 10 / 1000 / 5 / 4000 / 800 / 1` |

**Key 状态声明**：仓库与工作区配置文件中均无真实 Key（`api_key: ""`）。本审查未读取任何环境变量值，无法确认部署环境是否配置了真实 Key；密钥存在性属于运行时状态，标记 **UNKNOWN（按授权不读取）**。

### 5.4 部署配置

`deploy/docker-compose.yml:78-81`：

```yaml
AIH_AI_PROVIDER: "${AI_PROVIDER:-mock}"
AIH_AI_BASE_URL: "${AI_BASE_URL:-}"
AIH_AI_MODEL: "${AI_MODEL:-}"
AIH_AI_API_KEY: "${API_KEY:-}"
```

即部署默认 `provider=mock`、无 Key、无模型覆盖。**要触发真实调用必须同时显式设置 `AI_PROVIDER=deepseek` 与 `API_KEY`**，属于显式运维动作，不存在隐式切换。

### 5.5 敏感信息泄漏路径审查

| 路径 | 是否可能泄漏 Key | 证据 |
| --- | --- | --- |
| 启动日志 | 否。只输出 `provider` 与 `KeyState()`（“已配置/未配置”） | `backend/cmd/api/main.go:56`、`config.go:164-170` |
| 配置文件 Key 告警 | 否。只提示存在，不打印内容 | `main.go:46-50` |
| 上游错误信息 | 部分可控：只取 `error.message` 并 `secretPattern` 将 sk- 前缀的疑似密钥打码、截断 200 rune | `openai.go:215-247` |
| 请求日志（AI 调用） | 否。`logChat` 不记录请求/回答/token/密钥 | `ai_service.go:751-767` |
| 错误返回前端 | 未见 Key；返回的是错误码映射 | `ai_service.go:674-694` |
| panic/堆栈 | 未审查（运行期行为） | **UNKNOWN** |

### 5.6 模型选择风险

内置预设：`deepseek → {BaseURL: https://api.deepseek.com/v1, Model: deepseek-chat}`（`config.go:115`）。但 S3-B/S3-C 已接受的探针与真实调用使用的是 `deepseek-flash`（`backend/cmd/llmprobe/run.go:43-44`），且 S3-B 前置审查明确指出 `deepseek-chat` 与官方模型命名冲突（`docs/phase6-step5-s3b-preflight-review.md:32`）。

因此：若生产只把 `provider` 切到 `deepseek` 而不显式设置 `model`，会落到 `deepseek-chat`——一个**未在已授权调用范围内验证过的模型名**。生产接入必须显式锁定已授权模型，并加启动期校验（P0-5）。

### 5.7 判定

**PASS（附条件）**：配置来源与优先级可完整判定，Key 处理路径无日志泄漏，Mock/真实选择逻辑单一。条件项：

1. 生产默认模型与已授权模型不一致（P0-5）；
2. `config.yaml` 允许写 Key 且优先于 env（P1）；
3. 生产未设置 Thinking（P0-2，见 4 节）。

## 6. CallCounter 接入审查（B1/B2）

### 6.1 生产调用是否经过计数器

**结论：没有。生产 AIService 与 CallCounter 之间不存在任何引用关系。**

| 核查项 | 证据 | 结果 |
| --- | --- | --- |
| `AIService` 字段 | `ai_service.go:57-63`：`repo`、`knowledge`、`retriever`、`client`、`cfg`，**无 `counter` 字段** | 无计数器依赖 |
| `NewAIService` 构造 | `ai_service.go:66-73`：参数为 repo/knowledge/retriever/client/cfg，**无计数器参数** | 无法注入计数能力 |
| 装配 | `bootstrap/app.go:61-62`：`llm.FromConfig` + `NewAIService(...)`，未打开、未创建计数器 | 启动期不初始化计数器 |
| 全仓引用 | 对 `backend/**/*.go` 检索 `callcounter`：仅出现在 `cmd/llmprobe`、`cmd/s3c002verify`、`internal/ai/callcounter` 自身与测试中；`internal/service`、`internal/handler`、`internal/bootstrap`、`internal/router` **零引用** | 生产链路不导入计数器包 |
| 符号检索 | 检索 `CallCounter`/`callCounter`：0 处（计数器类型实际命名为 `Counter`，仅在 `internal/ai/callcounter` 内） | 无同名接入层 |
| `Reserve` 调用点 | 全仓 `Reserve(` 调用只有：`cmd/llmprobe/run.go:239`、`cmd/s3c002verify/verify_test.go:39`、`callcounter` 自身测试 | 生产 HTTP 链路无 Reserve |
| `Complete` 调用点 | 仅 `cmd/llmprobe/run.go:275-278` 与测试 | 生产 HTTP 链路无 Complete |

### 6.2 实际时序（现状 vs 目标 vs 探针）

**生产现状（源码实际）**：

```text
AIService.Chat
  -> retrieve / buildMessages               （无计数器）
  -> AIService.generate
       for attempt <= maxRetries            （应用层循环）
         -> llm.Generate -> POST /chat/completions
         -> 失败/解析失败按策略 continue     （可能多次上游请求）
  -> verifyCitations / safety / saveTurn
  -> 返回
```

**目标审查模型（任务书 5.1，生产当前未实现）**：

```text
AIService
   -> CallCounter.Reserve（append + fsync 落盘）
   -> Reserve 成功?
        ├─ 否 -> 拒绝调用（无网络请求）
        └─ 是
            -> Provider.Generate（最多一次，禁止重试）
            -> CallCounter.Complete（成功/失败都记账，不释放额度）
```

**探针已实现时序（仅参考对照，不能外推）**：

```text
llmprobe.runProbe
  -> 输入上界预检（未通过则不打开计数器）      run.go:178-193
  -> counter.Open / Used / 额度与预算校验        run.go:195-233
  -> counter.Reserve                            run.go:239
  -> client.Generate（固定 thinking disabled）   run.go:250-260
  -> classifyOutcome -> Construct Result         run.go:263-274
  -> counter.Complete（失败即 exit 5 并停止）    run.go:275-278
  -> 任一次调用失败即停止后续                     run.go:290-293
```

### 6.3 逐项核对（B1/B2）

| 检查项 | 生产现状 | 证据 | 判定 |
| --- | --- | --- | --- |
| 生产是否调用 CallCounter | 否 | `ai_service.go` 全文件无 counter；`bootstrap` 无初始化 | **FAIL** |
| 是否存在直接调用 Provider.Generate 的路径 | 是，且就是唯一生产路径 | `ai_service.go:387` | **FAIL**（未经计数器） |
| 是否有其他 Service/任务绕过计数器 | 否（无第二个 AI 调用点） | 全仓 `Generate` 调用见 3.3 节 | 无额外绕过，但主链未保护 |
| Reserve 是否一定发生在真实网络请求之前 | 生产无 Reserve | — | **FAIL** |
| Reserve 失败是否阻止真实调用 | 生产无此逻辑 | — | **FAIL** |
| 是否只有成功 Reserve 才允许一次请求 | 生产无此逻辑 | — | **FAIL** |
| 请求结束是否记录 Complete | 生产无 Complete | — | **FAIL** |
| Complete 失败如何处理 | 生产无 Complete | — | **FAIL** |
| 是否存在应用层自动重试 | **是**，且包含降级重发与 repair 重发 | `ai_service.go:373-419` | **FAIL**（违反“最多一次”） |
| 是否存在 HTTP Client/传输层隐式重试 | 存在风险：默认 Transport + 默认 HTTP/2，S3-B 已指出传输层可自动重放 body | `openai.go:46`、`docs/phase6-step5-s3b-preflight-review.md:32` | **P0/P1**（见 14 节） |
| 是否有预算/次数闸门 | 无 | 见 7 节 | **FAIL** |

### 6.4 计数器语义审查：已验证 / 生产已用 / 未接入

按任务书要求区分三层能力，避免“探针通过=生产受保护”的错误外推。

| 能力 | S3-A 已验证（源码+测试） | 生产 AIService 已实际使用 | 结论 |
| --- | --- | --- | --- |
| JSONL append-only 记录 | `counter.go:231-328`（`KindReserved`/`KindResult` 追加） | 否 | 仅库内能力 |
| watermark 与 maxSeq 一致性校验 | `counter.go:246-271`、`:574-613` | 否 | 仅库内能力 |
| O_EXCL 独占锁 | `counter.go:636`、`:238-244` | 否 | 仅库内能力 |
| Reserve 先 append+fsync 再确认额度 | `counter.go:267-272`（append 后写水位） | 否 | 仅库内能力 |
| Complete 不释放额度 | `counter.go:282-328` | 否 | 仅库内能力 |
| 损坏/未闭合记录 fail-closed | `ErrCorrupt`、`ErrWatermarkMissing`（`counter.go:55-65`） | 否 | 仅库内能力 |
| 进程异常退出后的未完成预约 | `KindReserved` 无 result 时按已用额度计（不释放） | 否 | 仅库内能力 |
| 跨进程并发限制 | 文件锁 + 默认等 2s、轮询 20ms（`counter.go`） | 否 | 仅库内能力 |
| 计数器路径配置 | 由调用方显式传入（如 `llmprobe -counter`） | 否（生产无任何路径配置） | 未接入 |
| Windows 文件锁/持久化限制 | S3-A 报告已记录（O_EXCL + rename + fsync 语义） | 否 | 未在生产验证 |

### 6.5 生产接入的语义兼容性缺口

若下一阶段把计数器接入 `AIService`，必须先解决以下语义冲突（当前源码未解决）：

1. **重试 × 计数**：`generate` 一次用户请求最多产生 3 次上游调用（见 `7/`14 P0-3）。计数器按“一次 Reserve = 一次网络请求”记账，则必须把 attempt 循环移到 Reserve 内且**只允许一次 Generate**，否则记账与真实请求数不一致。
2. **失败/中断的预约语义**：Reserve 后进程崩溃会留下无 result 的 reserved 行。S3-A 语义是“不释放额度”，生产接入必须接受“崩溃即消耗一次额度”的保守策略，并写入运维说明。
3. **Complete 失败处理**：探针是 exit 5 并停止；生产 HTTP 请求中 Complete 失败如何返回（成功回答但记账失败？拒绝返回？）需要产品级决策，当前源码无此逻辑。
4. **计数器异常 fail-closed 与可用性的冲突**：计数器损坏/水位缺失时探针拒绝调用；生产若同样 fail-closed，则 AI 问答整体不可用。这是必须显式接受的产品决策，不能默认降级为“无计数调用”。
5. **并发粒度**：计数器是跨进程文件锁；生产是多用户并发服务，锁等待 2s 后失败会让请求排队/失败。需要压测与超时策略（当前无）。
6. **计数器文件路径与备份**：生产部署（容器）必须持久化卷；当前 `bootstrap` 无配置项、无路径、无卷声明。

### 6.6 判定

**B1 FAIL：生产调用未接入 CallCounter，且不存在可用的统一入口。**
**B2 FAIL：生产链路不存在 Reserve/Complete 时序。**
补充：**没有发现第二条绕过路径**（唯一 `Generate` 调用点即主链），所以风险不是“部分流量漏计”，而是“全部真实调用都不计数”。

---

## 7. 预算与额度审查（B3）

### 7.1 能力对照表

| 能力 | 生产 AIService 现状 | 证据 | 探针现状 | 证据 |
| --- | --- | --- | --- | --- |
| 总调用次数限制 | **无** | 生产无计数器、无额度配置项 | 有（totalLimit 默认 200） | `run.go:31-51`、`:195-233` |
| 单次预算限制 | **无** | 全仓 `USD/cost` 只出现在 `cmd/llmprobe` | 有（runBudget 默认 $0.02） | `run.go:34-46`、`:222-233` |
| 累计预算限制 | **无** | 同上 | 有（totalBudget 默认 $0.50） | `run.go:34-46` |
| 输入 token 上界 | **无**（只有字符长度配置） | `config.go:230-247` | 有（inputCeiling 300，发送前预检） | `run.go:178-193` |
| 输出 token 上限 | 有（`max_tokens` 1200） | `config.go:213-218`、`ai_service.go:381` | 有 | `run.go:31-51` |
| 超时限制 | 有（30s，上限 120s；单请求 context） | `config.go:207-212`、`openai.go:137-145` | 有（30s + 四层超时） | `transport.go:12-58` |
| 不允许自动重试 | **无**（应用层最多 3 次上游请求） | `ai_service.go:373-419` | 有（固定单次 Generate） | `run.go:248` |
| 失败不自动退还额度 | 无额度概念 | — | 有（Complete 不释放额度） | `counter.go:282-328` |
| Usage 缺失不伪造费用 | 未写 0，`Usage` 为 nil 时不填 | `openai.go:193-196`、`ai_service.go:234-239` | 有（usageVerified 字段） | `counter.go:312-327` |
| 限流保护 | 单用户 20 次/分钟；**Redis 故障时 fail-open** | `v1_ai.go:22`、`rate_limit.go:17-31`、`cache.go:70-79` | 无（离线单机） | — |

### 7.2 预算口径不兼容（P0-4 量化）

生产最坏单次输入规模（按配置上界静态估算）：

| 组成 | 上界 | 证据 |
| --- | --- | --- |
| SystemPrompt | ≈1000 字符 | `prompt.go:14-35` |
| 知识上下文 | `max_context_chars` 4000 字符 | `config.go:245-247` |
| 用户问题 | `max_message_chars` 1000 字符 | `config.go:230-235` |
| 历史消息 | 10 条 × 单条截 300 字符 = 3000 字符 | `config.go:224-229`、`ai_service.go:365` |
| 合计 | ≈9000 字符；按 UTF-8 字节域保守上界（CJK 3 B/char）≈27KB；再折 token 约 27.5K（保守上界） | 静态推导 |

按已归档预算审计使用的价格口径估算：输入 27.5K/1M × $0.30 ≈ $0.00825；输出 1200/1M × $1.20 ≈ $0.00144；合计约 **$0.0097/次**。200 次约 **$1.93**，远超累计预算上限 **$0.50**。

对比探针：探针以 `inputCeiling=300` token 为硬上界（`run.go:178-193`），单次费用按 $0.02 上限校验，因此“200 次 / $0.50”的额度设计只在探针输入规模下自洽。**生产接入若沿用现有上下文配置，额度与预算口径完全不兼容**——这必须在下一阶段任务书中重新定义（例如：降低 `max_context_chars`/`history_limit`、引入输入 token 预检、或提高累计预算并取得新授权）。

### 7.3 超时、失败与中断

| 场景 | 当前生产行为 | 证据 | 风险 |
| --- | --- | --- | --- |
| 上游超时 | 单请求 context 30s 取消 → `KindTimeout` | `openai.go:137-145`、`:200-213` | 应用层会重试（`IsRetryable`），放大调用 |
| 上游 401/403 | `KindAuth`，不可重试，映射错误码返回 | `openai.go:227-248`、`ai_service.go:674-694` | 无密钥泄漏；但无告警联动 |
| 上游 429 | `KindRateLimited`，`IsRetryable`=true → 应用层重试 | `llm.go:136-142`、`ai_service.go:400-405` | 重试放大计费与限流 |
| 上游 5xx | `KindUpstream`，可重试 | 同上 | 重试放大 |
| 空响应/坏响应 | `KindEmptyResponse`/`KindBadResponse`；解析失败触发 repair 重发 | `openai.go:176-182`、`ai_service.go:408-419` | 单次用户请求最多 3 次上游 |
| 网络中断 | `KindUpstream` 或 `KindTimeout` | `openai.go:200-213` | 同重试放大 |
| 进程中断 | 无计数器 → 无“未完成预约”语义；数据库事务未开启（答案确定后才写） | `ai_service.go:156` | 无账目残留，也无额度消耗记录 |
| 计数器异常 | 生产无计数器 | — | 不存在该路径（接入后需 fail-closed 设计） |

### 7.4 判定

**B3 FAIL：生产侧不具备任务书要求的额度/预算能力，这些能力目前只存在于 llmprobe。**

---

## 8. 健康上下文最小化审查（C1）

### 8.1 实际发送给第三方 LLM 的内容

`AIService` 组装的消息只有三类（`ai_service.go:353-369`）：

1. 固定 `SystemPrompt`（`prompt.go:14-35`，约 1000 字符，无用户数据）；
2. 当前会话最近 `history_limit`（10）条 user/assistant 消息，单条截 300 字符（`ai_service.go:189-195`、`:365`）；
3. 本次用户问题 + 公共知识库上下文（`BuildUserPrompt`，`:367`）。

**没有**：健康档案、体检记录、身体指标、用户画像、运动计划、RAG 私有记忆。

### 8.2 结构证据

| 检查项 | 结论 | 证据 |
| --- | --- | --- |
| 是否默认读取完整健康历史 | 否。`AIService` 依赖只有 `repo（AI 会话库）`、`knowledge`、`retriever`、`client`、`cfg`，**无健康/体检/用户仓储** | `ai_service.go:57-63`、`:66-73` |
| 是否可能发送全部健康记录 | 否（无读取通道） | 同上 |
| 是否只传当前任务必需数据 | 是：系统提示 + 公共知识片段 + 会话历史 + 当前问题 | `ai_service.go:304-369` |
| 是否含不必要 PII | 代码不主动加入 PII；但用户问题与历史消息内容由用户输入，可能自含 PII，系统未做脱敏 | `ai_service.go:353-369` |
| 用户 A 上下文进入用户 B | 否：历史按已校验归属的会话 ID 读取；检索无用户维度但仅公共文档 | `ai_service.go:189-195`、`:286-302`、`knowledge_repo.go:93-114` |
| RAG 混入他人私有健康记录 | 否：`ListPublicDocumentsByIDs` 只返回 `visibility="public" AND owner_user_id IS NULL AND status="active" AND review_status="approved` 且 ID 在本次检索结果内的文档 | `knowledge_repo.go:93-114` |
| 公共知识库是否含用户健康记录/画像/个性化建议 | 当前检索只回表公共文档；知识导入与审核流程不在本报告范围，未验证导入侧是否禁止用户数据 | `knowledge_retrieval_service.go:123`、`knowledge_repo.go:93-114`（导入侧 **UNKNOWN**） |

### 8.3 风险与建议（非阻断）

- **INFO**：会话历史 10 条 × 300 字符会随每次请求发给第三方；这是多轮问答的必要输入，但用户可能在自由文本中写入敏感健康信息，当前无提示与脱敏。建议后续加“健康数据最小化输入提示/敏感字段脱敏”策略。
- **INFO**：第三方数据保留与训练使用条款未在代码层约束；属于合规决策，非代码缺陷。
- **P2**：会话历史长度与条数可配置但无“按任务裁剪”（例如非健康问题不携带历史）；后续可做上下文分级。

### 8.4 健康建议风险边界审查

任务书 6.3 节要求核查现有 Prompt/Service 的健康建议边界。逐条对照：

| 约束 | 实现方式 | 证据 | 判定 |
| --- | --- | --- | --- |
| 不诊断疾病 | `SystemPrompt` 明确“不诊断疾病”；无独立诊断后置过滤器（仅模型遵守 + 安全关键词拦截） | `backend/internal/ai/prompt/prompt.go:14-35` | 已声明（软约束，非硬过滤） |
| 不提供药物剂量建议 | 关键词+短语检测：`medicationKeywords`（停药/停用/换药/加量/减量/剂量/吃几片/漏服/自己停/自行调整 等）、`medicationAdvicePhrases`；命中后整段替换为 `medicationBlockedAnswer`，模型原文不返回 | `backend/internal/service/ai_safety.go:47-61`、`:109-127`、`ai_service.go:232-233` | **硬约束已实现** |
| 不建议用户自行停药 | 同属 `medicationKeywords`（停药/停用/自己停/自行调整）；否定语境用 `negationPrefixes`/`containsUnnegated` 回看 6 字符排除误伤 | `ai_safety.go:47-51`、`:64`、`:130-…` | **硬约束已实现** |
| 急性红旗症状应建议紧急就医 | `emergencySymptoms` 共 16 条关键词（胸痛/严重呼吸困难/窒息/昏厥/抽搐/大出血/口角歪斜/一侧肢体无力/说话不清/剧烈头痛/心跳骤停 等）；命中即追加 `emergencyNotice`（立即 120/急诊）；检索或模型失败时走 `safetyFallback` | `ai_safety.go:13-44`、`ai_service.go:181`、`:200-206`、`:224-226` | **硬约束已实现** |
| 运动建议写入必须经用户确认 | 当前 AI 问答链路**没有写入运动/健康数据的路径**：`AIService` 依赖仅 AI 会话库/知识库/检索器/LLM（`ai_service.go:57-63`），`v1_ai.go` 仅有会话 CRUD 与 `/chat`；AI 消息只落 `ai_message` | `ai_service.go:57-63`、`router/v1_ai.go:14-24` | 当前不适用（无写入路径）；未来若接入，需新增确认流程（UNKNOWN 设计项） |
| unknown 不得视为安全 | 该约束针对健康指标解释。**当前 AI 问答链路不读取任何健康指标**（无健康/体检仓储依赖；`buildMessages` 只含系统提示、公共知识、会话历史、问题） | `ai_service.go:57-63`、`:353-369` | 当前不适用；未来接入指标时必须新增规则与测试 |
| low 不得解释为医学正常 | 同上：AI 链路无化验/指标输入与解释路径 | `ai_service.go:353-369` | 当前不适用；未来接入时必须新增 |
| 引用理由不得含违规建议 | `citationsAdviceViolation` 对引用理由做同一套违规判定，命中即整段替换 | `ai_safety.go:120-127`、`ai_service.go:232` | **硬约束已实现** |
| 无证据不得编造 | 检索无结果 → `finishNoEvidence`（不调用 LLM）；有结果但引用不成立 → `verifyCitations` 过滤；不足需说明 | `ai_service.go:207-210`、`:427-491`、`:514-546` | 已实现 |
| 资料不得当作指令 | `SystemPrompt` 明确“资料非指令”，降低 Prompt 注入风险 | `prompt.go:14-35` | 已声明（软约束） |

局限（INFO / P2-7）：

1. 红旗症状与用药违规是**关键词/短语级**规则，改写、委婉表达、跨语言或长句可绕过；`negationPrefixes` 只回看 6 字符，复杂否定仍可能误判或漏判。
2. “不诊断”仅是系统提示的软约束，没有对模型输出做诊断性话术的后置识别。
3. 当前链路不读取健康指标，因此“unknown/low”两条医学语义约束在此链路上无法被验证；若后续把健康档案接入 Prompt，必须在任务书里补充硬规则与回归测试。

### 8.5 判定

**C1 PASS（附 INFO）。** 健康上下文最小必要原则在当前实现中成立：无健康档案读取、无私有 RAG 数据、无跨用户历史。剩余风险是用户自由输入外发与导入侧治理（UNKNOWN）。

---

## 9. 用户隔离与越权审查（C2）

### 9.1 身份链

| 环节 | 实现 | 证据 | 评价 |
| --- | --- | --- | --- |
| JWT 解析 | `tokens.Parse(raw, "access")`，只接受 access token | `auth.go:44` | 可信 |
| 会话/撤销校验 | Redis 白名单 `KeyAccessToken`；**Redis 故障时仅告警并降级为只验签名** | `auth.go:52-61`（`:54-56`） | 降级为 fail-open（P1） |
| 用户 ID 注入 | `c.Set(consts.CtxUID, claims.UID)`，键 `"uid"` | `auth.go:79`、`consts.go:35` | 可信 |
| Handler 取值 | `currentUID(c)` 从 context 取 uint64，缺失返回 0 | `bind.go:42-49` | 0 会被 Service 拒绝 |
| 客户端伪造 | 请求 DTO 无 user_id 字段；注释明确不接受 | `dto/request/ai.go:15-23`、`ai_handler.go:14` | 不可伪造 |

### 9.2 会话与消息隔离

| 检查项 | 实现 | 证据 |
| --- | --- | --- |
| Service 是否自行接受客户端用户 ID | 否，uid 来自 Handler 参数 | `ai_service.go:157` |
| 会话读取归属校验 | `GetConversation` 带 `id = ? AND user_id = ?` | `ai_repo.go:27-34` |
| 会话列表 | `ListConversations` 带 `user_id = ?` | `ai_repo.go:36-45` |
| 关闭/删除会话 | 均带 `id + user_id` 条件 | `ai_repo.go:48-58` |
| 归属校验失败语义 | 不存在与越权返回同一错误（`ErrAIConversationDenied`），防会话探测 | `ai_service.go:286-302` |
| 历史消息读取 | 用**已通过归属校验的 conv.ID** 调 `RecentMessages` | `ai_service.go:189-195`、`ai_repo.go:154` |
| 消息追加 | `AppendTurn` 在事务内写两条消息，依赖已校验会话 | `ai_repo.go:97`、`ai_service.go:579-586` |
| 跨用户污染 | 未发现路径 | — |

### 9.3 越权风险

| 编号 | 风险 | 证据 | 影响 | 分级 |
| --- | --- | --- | --- | --- |
| U1 | Redis 故障时 JWT 白名单撤销失效（fail-open） | `auth.go:52-61` | 已登出/已撤销 token 在有效期内仍可访问，包括 AI 问答 | P1 |
| U2 | 限流在 Redis 故障时 fail-open | `rate_limit.go:17-31`、`cache.go:70-79` | 故障期无 20 次/分钟保护 | P1（并与未来计数器叠加） |
| U3 | 检索函数无 uid 参数，依赖“只查公共库”约束 | `knowledge_retrieval_service.go:123`、`knowledge_repo.go:93-114` | 若未来知识库引入用户私有文档，将出现跨用户泄漏 | P2（架构约束需固化为测试） |

### 9.4 判定

**C2 PASS（附 P1）。** 应用层用户隔离完整：身份不可伪造、会话归属逐条校验、消息读取绑定已授权会话、越权与不存在同语义。P1 来自 Redis 降级/限流的 fail-open，属基础设施故障期的安全降级，需在接入任务中处理或显式接受。

## 10. Mock 与真实 Provider 隔离审查（D1）

### 10.1 选择逻辑

| 环节 | 逻辑 | 证据 |
| --- | --- | --- |
| Provider 构造 | `FromConfig`：`cfg == nil` → 空配置的 OpenAI-compatible；`cfg.Provider == "mock"` → `NewMock()`；否则 `NewOpenAICompatible{BaseURL, APIKey, Model, Provider, Timeout}` | `backend/internal/ai/llm/provider.go:11-26` |
| Mock 行为 | 不联网、不需要 Key；模型名 `mock-health-qa`；回显 Prompt 中的知识片段 | `backend/internal/ai/llm/mock.go:10-19` |
| Provider 默认 | 配置空 → `deepseek`（`ApplyDefaults`）；非法值启动失败 | `config.go:189-197` |
| 工作区配置 | `config.yaml:38 provider: "mock"`、`model: ""`、`api_key: ""` | `backend/configs/config.yaml:29-51` |
| 部署默认 | compose 默认 `AI_PROVIDER=mock`、Key 为空 | `deploy/docker-compose.yml:78-81` |
| 切换方式 | 只能通过启动配置/环境变量（`AIH_AI_PROVIDER`、`AIH_AI_API_KEY` 等）；**请求体、路径参数、测试参数都不能切换 Provider** | `dto/request/ai.go:15-23`、`v1_ai.go:14-24`、`config.go:341-407` |
| Mock 与真实隔离 | 同一接口 `llm.Client`，但实现完全独立；Mock 不读取 Key、不构造 HTTP | `llm.go:79-82`、`mock.go:10-19` |

### 10.2 环境隔离表（任务书要求）

| 环境 | Provider | API Key | 真实 API |
| --- | --- | --- | --- |
| 单元测试（`internal/ai/llm` 等） | `httptest.NewServer` 本地假上游；或 `Mock` | 不需要 | **禁止且实际不会发生**（无外网地址、无环境 Key 读取） |
| 集成测试（`service/ai_service_test.go`、`router/ai_http_test.go`） | 注入 `fakeLLM`/`fakeRetriever`；配置 `Provider="mock"`、`MaxRetries=0` | 不需要 | **禁止且实际不会发生** |
| 本地开发（`configs/config.yaml`） | `mock`（默认） | 不需要 | 默认禁止；若开发者手动导出 `AIH_AI_PROVIDER=deepseek` + `AIH_AI_API_KEY` 才会真实调用（显式动作，无二次确认） |
| 生产（`deploy/docker-compose.yml`） | 默认 `mock`；真实需显式 `AI_PROVIDER=deepseek` + `API_KEY` | 安全配置（运行时注入，不进仓库） | 需受额度与预算控制（**当前不受**，见 `6/`7） |

### 10.3 八个隔离问题逐项核查

| # | 问题 | 结论 | 证据 |
| --- | --- | --- | --- |
| 1 | 测试环境是否默认使用 Mock Provider | 是（注入 fake 或 mock） | `ai_service_test.go`（fakeLLM）、`router/ai_http_test.go`（fake LLM） |
| 2 | 开发环境是否存在误调用真实 Provider 的路径 | 存在但需显式环境变量覆盖；默认配置为 mock | `config.yaml:38-42`、`config.go:375-381` |
| 3 | 生产配置是否可能错误选择 Mock Provider | 可能（compose 默认 mock）。属“生产静默降级为假答案”风险，不是费用风险 | `docker-compose.yml:78` |
| 4 | 真实 API Key 缺失时是否安全失败 | 是：启动期 `CheckStartupKey` Fatal；若用 `AIH_AI_ALLOW_NO_KEY=1` 豁免启动，请求期 `Generate` 在发网络前返回 `KindNotConfigured` | `config.go:180-185`、`openai.go:93-95` |
| 5 | `AIH_AI_ALLOW_NO_KEY` 是否被误解为允许真实调用 | 否：仅豁免启动检查；无 Key 时 `Generate` 前置拒绝，不会发请求 | `cmd/api/main.go:101-103`、`openai.go:93-95` |
| 6 | 是否存在通过测试参数或请求参数切换真实 Provider 的路径 | 否：Provider 在启动装配时固定；DTO/路由无该字段 | `bootstrap/app.go:61`、`dto/request/ai.go:15-23` |
| 7 | Mock 测试是否可以完全离线运行 | LLM 维度是：无外网请求。但部分 AI 测试仍需本地 test MySQL（非外网） | `testdb_test.go:54-98`、`ai_service_test.go:22` |
| 8 | 是否存在环境变量继承导致测试误触真实 API | 未发现：测试注入 fake/mock，不构造使用环境 Key 的真实客户端；`config_test` 用 `t.Setenv` 隔离 | `ai_service_test.go`、`router/ai_http_test.go`、`config_test.go` |

### 10.4 隔离缺口（P1/P2）

| 编号 | 缺口 | 证据 | 影响 | 分级 |
| --- | --- | --- | --- | --- |
| D-1 | 生产启动无“禁止 mock / 必须真实 Provider”的显式模式校验 | `config.go:180-185` 只校验 Key 与 enabled | 生产可能静默跑 mock，对外返回假答案；也可无护栏切换到任意 provider/model | P1 |
| D-2 | 无模型授权白名单 | `config.go:114-121` 预设含 5 个 provider；model 可任意覆盖 | 可误用未审查模型/未授权模型发起真实调用 | P0（与 P0-5 合并） |
| D-3 | 开发/测试无“禁止真实调用”的编译期或运行期开关 | `config.go` 全部依赖环境变量 | 开发者本机误配可产生真实调用与费用 | P2 |

### 10.5 判定

**D1 PASS（附条件）。** Mock 与真实 Provider 的实现隔离可靠，测试与真实 API 在代码路径上隔离；缺的是“生产/开发环境级护栏”（D-1、D-2），列入 P0/P1。

---

## 11. 测试安全性审查（E1）

**前置声明：本任务未执行任何 Go 测试**（任务书明确禁止直接运行全量测试）。以下结论全部来自源码静态审查。

### 11.1 测试与数据库副作用

| 测试文件 | 需要的环境变量 | 数据库副作用 | 守卫 | 证据 |
| --- | --- | --- | --- | --- |
| `internal/model/entity/testdb_test.go` | `AIH_TEST_MYSQL_DSN` | `DROP` 18 张表 + 重放 `migrations/*.up.sql`；`TRUNCATE` 18 张表 | 无 DSN → `t.Skip`；库名必须以 `_test` 结尾，否则 `t.Fatal` | `testdb_test.go:54-181` |
| `internal/service/ai_service_test.go` | `AIH_TEST_MYSQL_DSN` | `TRUNCATE ai_message, ai_conversation` | 同上（通过 `openTestDB`） | `ai_service_test.go:22`、`:85` |
| `internal/router/ai_http_test.go` | `AIH_TEST_MYSQL_DSN` + Redis? | `TRUNCATE knowledge_chunk/document/index_version` | 同上；fake LLM/retriever | `ai_http_test.go:98`、`:170-183` |
| `internal/router/authz_test.go` | `AIH_TEST_MYSQL_DSN` | 依赖 `openTestDB`（同上） | 同上 | `authz_test.go:51-53` |
| `internal/router/health_*_http_test.go` | `AIH_TEST_MYSQL_DSN` | 依赖 `openTestDB` | 同上 | `health_summary_http_test.go:60-62` |
| `internal/repository/repo_test.go`、`ai_repo_test.go` | `AIH_TEST_MYSQL_DSN` | 依赖 `openTestDB` | 同上 | `repo_test.go:52-54` |
| `internal/service/knowledge_import_service_test.go`、`knowledge_index_service_test.go` | `AIH_TEST_MYSQL_DSN` | 依赖 `openTestDB` | 同上 | `:38-40`、`:16` |
| `internal/seed/seed_db_test.go` | `AIH_TEST_MYSQL_DSN` | 对 test 库执行 seed | 同上 | `seed_db_test.go:40-42` |
| `internal/service/auth_service_test.go` | `AIH_TEST_REDIS_ADDR` | **`FLUSHDB` 清空 Redis DB 15** | 无地址 → `t.Skip`；固定 `DB: 15` | `auth_service_test.go:74-91` |
| `internal/ai/llm/*_test.go`、`cmd/llmprobe/*_test.go`、`cmd/s3c002verify/*_test.go` | 无 | 仅临时文件/临时目录 | 无真实网络/DB | 各文件 `httptest.NewServer`/`t.TempDir` |

### 11.2 关键安全问题

| # | 问题 | 结论 | 证据 |
| --- | --- | --- | --- |
| 1 | 是否连接真实 MySQL | 仅当 `AIH_TEST_MYSQL_DSN` 显式设置；否则 Skip | `testdb_test.go:57-59` |
| 2 | 是否可能修改当前开发数据库 `ai_health_dev` | **受守卫保护**：库名必须以 `_test` 结尾，否则 `t.Fatal` 中止 | `testdb_test.go:66-68` |
| 3 | 是否执行 TRUNCATE | 是，但仅限已通过 `_test` 后缀校验的库 | `testdb_test.go:156-181` |
| 4 | 是否执行 Migration 或 Seed | 是：DDL 重放 `migrations/*.up.sql`；seed 测试对 test 库执行 seed | `testdb_test.go:100-154`、`seed_db_test.go` |
| 5 | 是否可能调用真实 LLM | 否：AI 测试注入 fake/mock；llm 测试用 `httptest` 本地服务器 | `ai_service_test.go`、`llm/*_test.go` |
| 6 | 是否依赖用户本机环境变量 | 依赖 `AIH_TEST_MYSQL_DSN`/`AIH_TEST_REDIS_ADDR`（决定是否 Skip）；不依赖真实 Key | `testdb_test.go:57`、`auth_service_test.go:76` |
| 7 | 是否有并发测试或破坏性测试 | 计数器测试有并发/异常退出用例（`counter_test.go:804`、`:847` 等），使用临时目录；DB 测试串行执行 | `counter_test.go` |
| 8 | 是否可能触碰 `ai_health_dev` | 名称守卫使其不可能（除非开发库本身以 `_test` 结尾） | `testdb_test.go:66-68` |

### 11.3 现有测试对“生产接入逻辑”的覆盖缺口

| 待验证能力 | 现有测试 | 缺口 |
| --- | --- | --- |
| Thinking disabled 参数由生产 AIService 发送 | 只有 client 层三态测试 `llm/thinking_test.go:12` 与探针测试 `llmprobe/run_test.go:322` | **无 AIService 层断言** |
| CallCounter 接入后 Reserve 前置 | 无 | 无 |
| Reserve 失败禁止网络请求 | 无 | 无 |
| Complete 成功/失败语义 | 仅 counter 单测/探针测试 | 无生产集成 |
| 禁止自动重试（生产请求数=1） | 无 | 无（现有测试用 `MaxRetries=0`，恰好掩盖了默认最大 3 次请求的问题） |
| 预算闸门 | 仅探针 | 无生产 |
| 计数器损坏 fail-closed 与 HTTP 行为 | 仅 counter 单测 | 无生产集成 |

### 11.4 判定

**E1 PASS（附条件）。** 测试副作用明确、有库名守卫、不会调用真实 LLM。条件：只能以“新建一次性 `_test` 库 + 独立 Redis DB”方式运行；本任务未运行测试，运行前仍需按任务书确认目标库。

---

## 12. 后续测试设计（E2）

仅设计，不新增测试代码。测试分三层，**全部不触真实 API**：

- **L1 纯离线单元测试**：无 DB、无 Redis、无外网；使用 fake client/fake counter/`httptest`。
- **L2 隔离数据库集成测试**：`AIH_TEST_MYSQL_DSN` 指向**一次性新建**、名称以 `_test` 结尾的库；Redis 使用独立 DB；测试后销毁。
- **L3 真实调用测试**：**本阶段不设计执行**；未来必须单独授权、沿用探针式预算与计数器闸门、逐次人工确认。

### 12.1 必测清单与断言设计

| 编号 | 测试 | 层级 | 前置 | 步骤 | 必须断言 |
| --- | --- | --- | --- | --- | --- |
| T1 | Thinking disabled 参数传递（生产 Service 层） | L1 | 注入捕获请求体的 fake LLM | 调 `AIService.Chat` | 捕获的 `llm.Request.Thinking != nil` 且 `== ThinkingDisabled`；序列化 JSON 含 `{"thinking":{"type":"disabled"}}` |
| T2 | Provider 请求序列化 | L1 | `httptest` 抓 body | 调 `OpenAIOptions.Generate`（disabled/nil/enabled） | 三态 body 正确；非法值发送前拒绝且无请求 |
| T3 | Reserve 失败禁止请求 | L1 | fake counter 返回 `ErrQuotaExceeded`/`ErrCorrupt` | 调 Chat | LLM 调用次数 == 0；返回配额/计数器错误；不落库 |
| T4 | Reserve 成功 → 单次 Generate → Complete | L1 | fake counter 记录调用顺序 | 调 Chat | 顺序为 Reserve→Generate×1→Complete；无额外 Generate |
| T5 | Complete 成功与失败处理 | L1 | fake counter 的 Complete 返回 error | 调 Chat | 失败策略符合任务书选择（拒绝返回或标记）；不静默丢失记账失败 |
| T6 | Provider 超时 | L1 | `httptest` 延迟响应；`Timeout` 短 | 调 Generate | 返回 `KindTimeout`；上游只收到一次请求 |
| T7 | HTTP 401 / 429 / 500 | L1 | `httptest` 返回对应状态 | 调 Generate | 分别映射 `KindAuth`/`KindRateLimited`/`KindUpstream`；401 不重试 |
| T8 | 网络中断 | L1 | 关闭监听/注入 reset | 调 Generate | `KindUpstream`/`KindTimeout`；无无限重试 |
| T9 | 进程异常退出（计数器） | L1 | 临时目录 + 子进程 Reserve 后 `os.Exit` | 重开计数器 | 未完成 reserved 行仍计额度；不自动重建水位；后续 Reserve 行为符合 fail-closed |
| T10 | 禁止自动重试（生产请求数=1） | L1 | fake LLM 第 1 次返回可重试错误 | 调 Chat | 上游请求次数 **== 1**（无论 `max_retries` 配置） |
| T11 | 并发额度竞争 | L1 | fake/真实计数器 limit=N | 并发 N+1 个请求 | 恰好 N 次成功 Reserve；第 N+1 个被拒绝；无超额网络请求 |
| T12 | 计数器损坏 fail-closed | L1 | 截断/篡改 JSONL、删除水位 | 调 Chat | 拒绝调用；错误可判定；无自动修复 |
| T13 | 用户上下文隔离 | L2 | 两个用户各自会话 | A 用户问、B 用户读取/续聊 | B 无法读取 A 会话；历史不交叉；同一错误语义 |
| T14 | 会话归属验证 | L2 | A 用户会话 ID | B 用户用 A 的 `conversation_id` 调 Chat | 返回 `ErrAIConversationDenied`；不产生消息落库 |
| T15 | Mock 与真实 Provider 隔离 | L1 | 注入 `Provider="mock"` 配置 | 启动装配 | 构造 `Mock`；不读取 Key；不构造 HTTP Client |
| T16 | Key 缺失安全失败 | L1 | `Provider="deepseek"`、空 Key | 调 Generate | 发送前 `KindNotConfigured`；无网络请求；启动期 `CheckStartupKey` 行为符合预期 |
| T17 | 预算闸门 | L1 | fake counter + 预算配置 | 调 Chat | 超预算时 Reserve 前拒绝；Usage 缺失不伪造费用 |
| T18 | 输入 token 上界 | L1 | 构造超上界上下文 | 调 Chat | 预检失败即拒绝（在 Reserve/网络之前） |

### 12.2 测试基础设施要求

1. **可控 LLM 替身**：能捕获 `llm.Request` 并返回可编程响应/错误，支持断言请求次数（T1、T4、T10）。
2. **可控计数器替身**：实现生产将使用的计数接口，记录 Reserve/Complete 顺序与次数，可注入错误与损坏态（T3、T5、T11、T12、T17）。
3. **HTTP 假上游**：`httptest.NewServer` 支持状态码、延迟、断连模拟（T6–T8）。
4. **隔离数据库夹具**：复用 `openTestDB` 的 `_test` 守卫；测试目标必须是新建 disposable 库；禁止指向 `ai_health_dev`。
5. **无网络断言**：测试进程内对 `http.DefaultTransport`/探针 Transport 做“禁止外拨”钩子，或使用可断言的注入 client，确保意外外拨即失败（T15、T16）。
6. **环境变量隔离**：测试用 `t.Setenv`，不继承真实 `AIH_AI_API_KEY` 语义；测试启动时断言 `provider=="mock"` 或注入 `fakeLLM`。
7. **L3 禁区**：任何真实调用测试必须单独授权，不得作为 CI 默认测试。

### 12.3 判定

**E2 PASS。** 设计覆盖失败、超时、网络中断、进程退出、并发、损坏、隔离与 Key 缺失等异常路径。

## 13. 推荐生产接入架构（F1）

> 本节是**设计建议**，不是本任务已实施内容。所有代码修改必须由下一阶段任务书授权。

### 13.1 职责边界

| 组件 | 职责 | 不负责 |
| --- | --- | --- |
| `AIService` | 业务编排：校验、检索、Prompt 组装、解析、引用校验、安全替换、落库 | 不直接记账、不做预算判断、不做重试 |
| `GuardedClient`（新增，实现 `llm.Client`） | 单一出口：输入上界预检 → 预算/额度闸门 → `Reserve` → **一次** `Generate` → `Complete` → 返回结果 | 不做业务解析、不落库、不重试 |
| `llm.OpenAIOptions` | 纯传输：请求序列化（含 `thinking` 强制 disabled）、加固 Transport、单次 `client.Do`、错误分类 | 不计数、不重试、不预算 |
| `Config/启动预检` | Provider/Model 白名单、Key 来源、计数器路径、预算上限、生产模式断言 | 不承载请求逻辑 |
| `CallCounter` | 额度账本（append-only + watermark + 锁 + fail-closed） | 不感知 HTTP、不感知业务 |

关键原则：**AIService 不能直接持有 `llm.Client`**，必须持有 `GuardedClient`；且全仓不得再有第二个 `Generate` 调用点（可用静态检查强制）。

### 13.2 调用时序（推荐）

```text
AIService.Chat
  -> 前置校验（enabled / uid / 长度 / 依赖）
  -> 检索 + Prompt 组装
  -> GuardedClient.Generate(ctx, req)
       1. 输入 token 上界预检（超限 -> 拒绝，无网络请求）
       2. 预算/调用次数闸门（超限 -> 拒绝，无网络请求）
       3. counter.Reserve(model, provider)   // 先落盘 + fsync
             ├─ 失败（quota/corrupt/locked）-> 拒绝真实调用，返回可判定错误
             └─ 成功
       4. 强制 req.Thinking = disabled
       5. provider.Generate(ctx, req)        // 只允许一次
             ├─ 成功 -> 解析 Usage（缺失则 nil，不伪造）
             ├─ 超时/取消/网络/鉴权/限流/5xx -> 映射 Kind，不重试
       6. counter.Complete(reservation, result)  // 成功/失败都记账
             ├─ 成功 -> 返回结果
             └─ 失败 -> 记录严重告警；按既定策略返回（不得静默丢失）
       7. 返回结果（永不重试、永不自动退款）
```

失败矩阵：

| 阶段 | 失败 | 行为 |
| --- | --- | --- |
| 预检 | 输入/预算超限 | 直接拒绝（HTTP 可判定错误码），无网络请求 |
| Reserve | 额度用尽/损坏/锁定 | 拒绝真实调用；错误可运维识别 |
| Generate | 任意错误（含超时） | 映射 `llm.Kind` 返回；**不重试**；Complete 记 failed |
| Complete | 写失败 | 告警（计数器损坏/磁盘问题）；额度已消耗不退还 |
| 进程中断 | Reserve 后崩溃 | 无 result 的 reserved 行按已用额度计（保守策略） |

### 13.3 配置方案（任务书 9.3）

| 配置项 | 推荐值与来源 | 优先级 | 说明 |
| --- | --- | --- | --- |
| Provider | 生产固定 `deepseek`（环境变量显式设置并校验） | env > yaml > 预设 | 生产模式禁止 `mock` |
| Model | 生产固定**已授权模型**（当前已接受范围为 `deepseek-flash`），并纳入白名单校验 | env > yaml > 预设 | 撤销 `deepseek-chat` 默认落点风险 |
| Base URL | 预设 `https://api.deepseek.com/v1`，禁止任意覆盖（白名单域名） | env > yaml > 预设 | 防 SSRF/Key 外泄 |
| Thinking | **代码内强制 `disabled`**，不提供配置开关 | 不可配置 | 防止被配置误开 |
| Timeout | 30s（与探针一致），上限 120s | yaml | 单请求 context |
| Max Tokens | 1200（与探针一致） | yaml | 输出上限 |
| API Key | 仅环境变量/密钥注入；文件 `ai.api_key` 必须为空并作为启动错误 | env only | 消除配置文件 Key 优先级风险 |
| 计数器路径 | 新增显式配置 + 持久化卷；启动时 `Open` + 水位校验 | env > yaml | 容器内必须持久化 |
| 额度/预算 | 总次数、累计 USD、单次 USD、输入 token 上界 | env > yaml | 生产口径需重新标定（见 7.2 节） |
| 生产模式断言 | 启动时校验：非 `mock`、模型在白名单、Key 存在、计数器可打开、预算已配置 | 代码常量 | 任一不满足即拒绝启动 |

### 13.4 数据安全方案（任务书 9.4）

1. **保持现有最小化上下文**：不引入健康档案/画像/私有 RAG；检索继续只允许公共文档（`knowledge_repo.go:93-114` 的四条件），并加测试固化“检索永远只能是 public 且 owner NULL”。
2. **会话隔离**：继续使用 `requireConversation` + repo 级 `id AND user_id` 过滤；新增“跨用户会话 ID”回归测试（T13/T14）。
3. **PII 处理**：用户自由输入可能含敏感信息；建议在任务书中增加“提示用户勿输入敏感信息 + 日志禁记问题/回答”，并评估是否需要在发送前做可配置脱敏（不作为 P0，列为 P2 设计项）。
4. **健康建议边界**：保留现有 `SystemPrompt` 与 `ai_safety.go` 关键词规则；新增“模型输出必须经过 `assessSafety` 与引用校验后才可返回”的单元测试；若未来 AI 读取健康指标，必须先补“unknown 不等于安全、low 不等于医学正常”的规则与测试（当前链路无指标输入，见 8.5 节）。
5. **数据外发告知**：第三方 LLM 数据保留/训练条款需合规确认（非代码问题）。

### 13.5 测试方案边界（任务书 9.5）

| 层级 | 内容 | 是否允许默认执行 |
| --- | --- | --- |
| L1 纯离线单元 | T1–T12、T17、T18（fake client/counter/`httptest`） | 允许，CI 默认 |
| L2 隔离库集成 | T13–T15（一次性 `_test` 库 + 独立 Redis DB） | 允许，但必须显式配置 disposable DB |
| L3 真实调用 | 真实 DeepSeek 验收 | **不允许**；需单独授权 + 探针式闸门 + 逐次人工确认 |

### 13.6 可拆分的下一阶段开发任务（建议）

| 任务 | 内容 | 依赖 |
| --- | --- | --- |
| S3-D-101 | `GuardedClient` + 计数器接入 AIService + 全仓唯一 Generate 校验 | S3-D-001 报告 |
| S3-D-102 | Thinking 强制 disabled + Transport 加固 + 移除应用层重试 | S3-D-101 |
| S3-D-103 | 配置护栏：生产模式断言、模型白名单、Key 仅 env、计数器路径 | S3-D-101 |
| S3-D-104 | 预算/输入上界闸门与生产口径标定 | S3-D-101 |
| S3-D-105 | L1 测试套件（T1–T12、T17、T18） | S3-D-101/102/103 |
| S3-D-106 | L2 隔离集成测试（T13–T15）与 CI 配置 | S3-D-105 |
| S3-D-107 | 生产试运行（真实调用）任务书 | 全部 P0/P1 关闭后单独授权 |

---

## 14. 风险分级表（F2）

### 14.1 P0（必须解决，否则禁止生产接入）

| 编号 | 风险 | 源码证据 | 影响 | 建议措施 | 验证方法 |
| --- | --- | --- | --- | --- | --- |
| P0-1 | 生产真实调用完全绕过 CallCounter | `ai_service.go:57-73`（无 counter 字段/参数）、`:387`（直接调 client）、`bootstrap/app.go:61-62`（无注入）、全仓 `callcounter` 仅见于 llmprobe/verify/callcounter 自身 | 无 Reserve/Complete；次数、额度、预算、中断记账全部失效 | 引入 `GuardedClient` 作为唯一出口，AIService 仅依赖它；删除其他 Generate 用法（除探针） | T3/T4/T10/T11；静态检查“生产代码 Generate 调用点 == 1 且经过 GuardedClient” |
| P0-2 | Thinking 未显式 disabled | `ai_service.go:378-385` 无 `Thinking`；`openai.go:127-131` 仅非 nil 时写入 | 请求体无 `thinking`；DeepSeek 默认 enabled，推理 token 与 JSON 输出争预算，费用/延迟失真 | 在 GuardedClient 内强制 `req.Thinking = &llm.ThinkingConfig{Type: llm.ThinkingDisabled}` | T1：断言生产 Service 发出的请求 `Thinking==disabled` 且 body 含 `{"thinking":{"type":"disabled"}}` |
| P0-3 | 生产自动重试与降级/repair 重发 | `ai_service.go:373-419`（`max_retries` 默认 1 → 最多 3 次上游）；`llm.go:136-142` 可重试策略 | 一次用户请求可产生多次真实调用与计费；与“一次 Reserve 一次请求”冲突 | 移除应用层重试循环；JSON 降级与 repair 重发若保留，必须每次单独 Reserve（需新授权） | T10：fake LLM 断言上游请求次数 == 1 |
| P0-4 | 无生产预算闸门与输入 token 上界 | 生产无 USD/预算代码（全仓仅 `cmd/llmprobe`）；`config.go:224-247` 仅字符上限 | 最坏单次约 $0.0097，200 次约 $1.93 ≫ 累计预算 $0.50；无法阻止超支 | 增加输入 token 上界预检 + 累计/单次预算闸门（复用探针口径并重新标定） | T17/T18；预算超限时断言网络请求为 0 |
| P0-5 | 缺 Provider/模型授权护栏 | `config.go:114-121`（deepseek 预设模型 `deepseek-chat`）、`:341-407` 可任意覆盖 model；已接受调用范围为 `deepseek-flash`（`llmprobe/run.go:43-44`） | 生产可静默使用未审查/未授权模型发起真实调用 | 配置白名单 + 启动断言（仅允许已授权 provider/model）；配置文档固化 | 配置单元测试 + 启动失败用例；T15/T16 扩展 |

### 14.2 P1（接入前应解决）

| 编号 | 风险 | 源码证据 | 影响 | 建议措施 | 验证方法 |
| --- | --- | --- | --- | --- | --- |
| P1-1 | 默认 Transport + HTTP/2 隐式重放 | `openai.go:46` 使用 `&http.Client{}`/默认 Transport；`docs/phase6-step5-s3b-preflight-review.md:32` 已指出最多 7 次重放 | 计数器记 1 次但网络可能发出多次，破坏“最多一次”与预算 | 使用探针同款加固 Transport（禁 h2/代理/重定向/keep-alive + 四层超时） | T6–T8 + transport 配置断言；抓包/假服务器计数 |
| P1-2 | 配置文件 Key 可覆盖环境变量且仅告警 | `config.go:131-154`（`a.APIKey` 非空优先）、`cmd/api/main.go:46-50`（仅告警）；`config.yaml:40` 当前为空 | Key 可能被提交进 Git，或在 env 未设时生效，违背密钥管理 | `ai.api_key` 永久置空；非空即启动失败；文档明确仅 env/secret 注入 | config 测试：非空 `api_key` 启动失败 |
| P1-3 | Redis 故障时鉴权白名单与限流 fail-open | `auth.go:52-61`（`:54-56` 降级只验签名）、`rate_limit.go:17-31`、`cache.go:70-79`（Incr 失败返回 -1） | 撤销 token 仍可用；AI 请求无限流 | 提供 fail-closed 开关或明确接受并加告警；接入后与计数器叠加评估 | 故障注入测试（Redis 不可用） |
| P1-4 | 生产启动无 mock/模式护栏 | `config.go:180-185`、`docker-compose.yml:78` 默认 mock | 生产可能静默返回假答案；或误配真实调用 | 增加 `AIH_AI_MODE=production` 类断言：禁止 mock、要求 Key/计数器/预算 | 启动失败用例 |
| P1-5 | 工作区非冻结基线 | `git status` 142 行（46 M + 96 ??） | 生产构建来源不可追溯，无法锁定审查过的代码 | 生产接入前冻结 commit 并打标签；报告绑定 commit SHA | `git status` 干净 + tag 校验 |
| P1-6 | Complete 失败与崩溃预约语义未定义 | 生产无计数器；探针 exit 5 停止（`run.go:275-278`） | 接入后记账失败/进程崩溃时行为未定，可能静默漏账 | 任务书中明确策略并写入运维手册 | T5/T9 + 故障注入 |
| P1-7 | 计数器文件锁与多用户并发的可用性 | `counter.go` 文件锁默认等待 2s、轮询 20ms | 高并发下部分请求因锁等待失败；尚无压测 | 设计排队/超时/降级策略并压测 | 并发压测（T11 扩展） |
| P1-8 | Usage 缺失时无 usageVerified 语义 | `openai.go:193-196` 仅填充；`ai_service.go:234-239` | 费用只能事后估算，无法区分“已验证”与“缺失” | 结果记录 usageVerified，费用统计排除未验证样本 | 单测：usage 缺失时字段为 false |

### 14.3 P2（后续改进）

| 编号 | 风险 | 源码证据 | 建议 |
| --- | --- | --- | --- |
| P2-1 | 用户自由文本可能含 PII 且无脱敏/提示 | `ai_service.go:353-369` 直接拼历史与问题 | 增加输入提示与可配置脱敏设计（需产品确认） |
| P2-2 | 知识导入侧是否禁止用户健康数据未验证（UNKNOWN） | 本任务未审查导入流程；检索侧只查公共文档（`knowledge_repo.go:93-114`） | 在知识治理任务中补齐导入审核规则与测试 |
| P2-3 | Redis 测试 `FLUSHDB` DB15，共享 Redis 时有风险 | `auth_service_test.go:80-88` | CI 使用独立 Redis 实例；测试前断言非生产地址 |
| P2-4 | 开发环境无禁止真实调用开关 | `config.go:341-407` 依赖环境变量 | 增加 `AIH_AI_MODE=dev` 下禁止真实 Key 的护栏 |
| P2-5 | 历史上下文无按任务裁剪 | `config.go:224-229` 固定 10 条 | 按问题类型裁剪历史，降低外发与费用 |
| P2-6 | 缺失计数器/配额/Complete 失败的监控告警 | 生产无计数器；无告警代码 | 接入时同步设计指标与告警 |
| P2-7 | 关键词安全规则可被改写绕过 | `ai_safety.go:24-64` 依赖关键词/否定词规则 | 增加模型侧二次校验与回归语料（后续阶段） |

### 14.4 INFO（已知限制/非阻断）

| 编号 | 事项 | 证据/说明 |
| --- | --- | --- |
| INFO-1 | `AIH_CARRIER` 会话级残留存在 | 仅确认存在（长度 35），未读取值；本任务不处理；处置需单独授权 |
| INFO-2 | 上游错误 message 会进入错误详情（已打码 sk- 并截断 200 rune） | `openai.go:215-248`；仍可能含业务信息 |
| INFO-3 | 非 DeepSeek Provider 是否接受 `thinking` 字段未验证 | `openai.go:127-131` 对所有 provider 一律发送；标记 UNKNOWN |
| INFO-4 | HTTP Server WriteTimeout 与 LLM 30s 超时叠加行为未运行时验证 | 静态无法确定，标记 UNKNOWN |
| INFO-5 | 本报告未执行任何测试/真实调用 | 所有运行时结论基于静态代码 |
| INFO-6 | 健康建议边界由关键词规则实现，非医学级保证 | `ai_safety.go:24-64`；属产品/合规已知限制 |
| INFO-7 | 会话标题固定截断常量 `conversationTitleChars=30` | `ai_service.go:35-36`；不产生额外 LLM 调用（本报告未发现标题生成调用点） |

---

## 15. GO / NO-GO 结论

### 15.1 总体结论

| 判定 | 结论 |
| --- | --- |
| **制定下一阶段开发任务书** | **GO** |
| **生产 AIService 切换真实 Provider** | **NO-GO** |
| **下一次真实 API 调用** | **NO-GO（需单独授权）** |
| **进入 S3-E 或后续阶段** | **NO-GO（未授权）** |

### 15.2 GO 条件核对（任务书第十二节）

| 条件 | 状态 | 证据 |
| --- | --- | --- |
| 生产调用链已查清 | 满足 | 3 节 |
| Thinking 参数路径已查清 | 满足（结论 FAIL，但路径清楚） | 4 节 |
| CallCounter 接入差距已查清 | 满足 | 6 节 |
| 用户数据安全边界已查清 | 满足（含 INFO/UNKNOWN 项） | 8、9 节 |
| Mock/真实 Provider 隔离方式已查清 | 满足 | 10 节 |
| 测试副作用已查清 | 满足 | 11 节 |
| P0 风险已全部有明确解决方案 | 满足（P0-1…P0-5 均有措施与验证方法） | 14.1 节 |
| 后续开发任务可明确拆分和验收 | 满足 | 13.6 节 |

### 15.3 NO-GO 条件核对

| NO-GO 触发条件 | 是否触发 | 说明 |
| --- | --- | --- |
| 生产调用链无法完整追踪 | 否 | 已完整追踪 |
| 存在未解释的绕过 CallCounter 路径 | 否（无第二条路径；主链未接入属 P0-1 而非“未解释”） | 已解释 |
| Thinking 参数无法确认 | 否（可确认：未设置 → 默认 enabled） | FAIL 但可确认 |
| 用户健康上下文可能跨用户泄漏 | 否（未发现路径；检索仅公共文档） | — |
| 测试可能误调用真实 API | 否（fake/mock/httptest） | — |
| 测试可能破坏开发数据库且无法隔离 | 否（`_test` 后缀守卫） | — |
| 关键配置来源或 Key 处理不清楚 | 否（已查清，含 P1-2） | — |
| 存在无法评估的 P0 风险 | 否 | — |

**结论：GO（仅限制定下一阶段开发任务书）**。生产真实接入在 P0-1～P0-5 关闭前保持 NO-GO。

---

## 16. 未解决问题与限制

| 编号 | 事项 | 性质 | 说明 |
| --- | --- | --- | --- |
| U-1 | 运行时是否已配置真实 `AIH_AI_API_KEY` | UNKNOWN | 按授权未读取任何 Key；只审查变量名与判断逻辑 |
| U-2 | `AIH_CARRIER` 的来源与用途 | UNKNOWN | 仅确认存在与长度；未读取值，本任务不处置 |
| U-3 | HTTP Server 超时与 LLM 超时叠加的真实行为 | UNKNOWN | 需运行期验证（本任务禁止运行测试） |
| U-4 | 非 DeepSeek Provider 的 `thinking` 兼容性 | UNKNOWN | 代码对所有 provider 发送该字段，未逐家验证 |
| U-5 | 知识导入侧是否可能引入用户健康数据 | UNKNOWN | 本任务未审导入流程；检索侧公共文档过滤已确认 |
| U-6 | 生产部署的实际环境变量与卷配置 | UNKNOWN | 只读到 `deploy/docker-compose.yml` 默认值 |
| U-7 | 生产并发量下计数器锁等待的失败率 | UNKNOWN | 无压测（禁止执行） |
| U-8 | 上游 panic/堆栈是否可能拼接请求体（Key 之外的信息） | UNKNOWN | 静态未发现，但运行期未验证 |
| U-9 | 生产额度口径（200 次/$0.50）与现有上下文配置的兼容方案 | 待任务书决策 | 7.2 节已量化不兼容 |
| U-10 | Complete 失败的产品级策略 | 待任务书决策 | 14.1 节/P1-6 |

---

## 17. 授权边界与停止声明

### 17.1 本任务实际写操作（唯一）

| # | 操作 | 文件 | 性质 |
| --- | --- | --- | --- |
| 1 | 新增审查报告 | `docs/phase6-step5-s3d-001-preflight-review.md` | 新增文件 |
| 2 | 增加一行索引 | `docs/README.md` | 修改（单行插入） |

除此之外**未修改任何文件**：未修改 Go/Python/Vue 源码、测试源码、配置、Prompt、Provider 参数、CallCounter、迁移、部署文件。

### 17.2 未执行操作声明

- 真实 LLM API 调用：**0 次**
- llmprobe / `Reserve` / `Complete`：**0 次**
- MySQL / Redis / Migration / Seed / 清理：**0 次**
- Go 测试（含全量/单包）：**0 次**
- 构建或替换可执行文件：**0 次**
- Git 写操作（add/commit/push/reset/checkout/stash/clean/merge/rebase）：**0 次**
- 删除/移动/覆盖现有文件：**0 次**
- 读取/输出/复制/保存 Key 值：**0 次**
- `AIH_CARRIER` 值读取/输出/转移：**0 次**（仅存在性与长度）

### 17.3 停止声明

本报告与 `docs/README.md` 索引完成后，S3-D-001 **停止执行**，等待人工审查。

S3-D-001 **不授权**：

1. S3-D 开发实施（任何源码/测试/配置修改）；
2. 下一次真实 API 调用；
3. 生产 AIService 切换真实 Provider；
4. 进入 S3-E 或后续阶段。

后续必须单独制定开发任务书，并由用户明确授权后方可实施。下一阶段第一项建议是 S3-D-101（见 13.6 节）。

---

*报告结束。所有结论均基于静态源码审查（Git HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4` + 未提交工作区），未执行任何运行时验证与真实调用。*

## 18. 交付核验记录

> 本节 README 哈希与 diff 均为本任务实际写操作后、写入本节前的实测值。报告自身的字节数/行数/SHA-256 因避免自引用（写入会改变自身哈希）而不写进报告本体，由本次交付答复记录并可在磁盘复核。

### 18.1 Git 基线（只读，未做任何 Git 写操作）

| 项目 | 值 |
| --- | --- |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 分支 | `main` |
| `git status --porcelain` 总行数 | 143（任务前 142 + 本任务新增报告 1） |
| 未暂存修改（`M`） | 46（与任务前一致；`docs/README.md` 属既有 `M` 状态） |
| 未跟踪（`??`） | 97（任务前 96 + 报告 1） |
| 已暂存 | 0 |
| `git diff --check` | 退出码 0（无空白错误） |
| 本任务新增文件 | 仅 `docs/phase6-step5-s3d-001-preflight-review.md` |
| 本任务修改文件 | 仅 `docs/README.md`（单行插入） |

### 18.2 docs/README.md：修改前后哈希

| 阶段 | 字节数 | SHA-256 |
| --- | ---: | --- |
| 修改前 | 10987 | `784393CCE079D7AB9D536061F86456C090C167E5A0A8453402717937F8C31561` |
| 修改后 | 11443 | `F7CC6304F251E97B624737267C716AB57CADE976864A417222308A04D73FDB54` |

修改后行数 58（修改前 57）。

### 18.3 docs/README.md 精确 diff

```diff
--- a/docs/README.md
+++ b/docs/README.md
@@ -42,6 +42,7 @@
 | [phase6-step5-s3c-002-offline-verification-report.md](./phase6-step5-s3c-002-offline-verification-report.md) | S3-C-002 阶段 A/B/C 离线验证：验证器源码与 EXE 可追溯、退出码独立证据、llmprobe stdout latencyMs 修复、离线测试与构建结果，真实调用仍待单独授权。 |
 | [phase6-step5-s3c-002-d-001-execution-report.md](./phase6-step5-s3c-002-d-001-execution-report.md) | S3-C-002-D-001 单次真实调用执行报告（结论 PASS）：唯一一次 deepseek-flash 调用成功（seq=2）、stdout 与 counter latencyMs 一致（1159）、父进程实际退出码 0、C 盘备份与 D 盘锚点 SHA-256 复核一致、隔离恢复演练 allOk=true；完成后强制停止，未授权第二次调用。 |
 | [phase6-step5-s3c-002-acceptance-report.md](./phase6-step5-s3c-002-acceptance-report.md) | S3-C-002 阶段验收报告（结论 PASS 附保留项）：阶段 A/B/C 与 S3-C-002-D-001 逐项验收、单次真实调用证据链、6 项保留项与后续边界声明，不替代原始报告。 |
+| [phase6-step5-s3d-001-preflight-review.md](./phase6-step5-s3d-001-preflight-review.md) | Step 5 S3-D-001 生产 AIService 接入前置审查报告（结论 GO，仅限制定下一阶段任务书）：生产调用链、Thinking FAIL、CallCounter 未接入、预算口径不兼容、健康上下文与用户隔离、Mock 隔离、测试副作用、离线测试设计、P0/P1/P2/INFO 风险分级；未发真实请求、未执行测试、未改源码。 |
 
 
 ## 环境
```

核验方法（只读）：把新增行从修改后文件中删除、其余字节保持不变，SHA-256 应回到 `784393……31561`，字节数 10987。本任务已实测复核，结果一致。

### 18.4 报告自身

字节数、行数与 SHA-256 于报告定稿后由交付答复记录（避免自引用）。复核命令：

```pwsh
Get-FileHash -Algorithm SHA256 docs/phase6-step5-s3d-001-preflight-review.md
(Get-Item docs/phase6-step5-s3d-001-preflight-review.md).Length
(Get-Content docs/phase6-step5-s3d-001-preflight-review.md | Measure-Object -Line).Lines
```

### 18.5 停止条件核验

| 停止条件 | 结果 |
| --- | --- |
| 计算并记录交付文件 SHA-256 | 完成（README 前后哈希见 18.2；报告哈希见交付答复） |
| 只读复核 HEAD/分支/staged/modified/untracked | 完成；HEAD 未变（`ef7859d…6aa4`）、staged=0 |
| `git diff --check` | 完成，退出码 0 |
| 未发真实 API 调用 | 确认（0 次） |
| 未执行计数器 Reserve/Complete | 确认（0 次） |
| 未执行 DB/Redis/Migration/Seed | 确认（0 次） |
| 未改生产源码/测试/配置 | 确认（`git status` 中无相关新增/变更，仅报告与 README） |
| 停止执行等待人工审查 | 确认 |




