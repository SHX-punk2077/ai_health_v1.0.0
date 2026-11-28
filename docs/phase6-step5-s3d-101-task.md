# S3-D-101 任务书：生产调用参数、Thinking 强制与模型白名单

## 0 文档信息

| 项目 | 内容 |
|---|---|
| 任务编号 | S3-D-101 |
| 任务名称 | 生产调用参数、Thinking 强制与模型白名单固化 |
| 阶段 | 第六阶段 Step 5（S3-D 系列第二份任务书） |
| 文档性质 | 任务书（规划与授权边界文档），不是实施报告，不是验收报告 |
| 制定依据 | `docs/phase6-step5-s3d-001-preflight-review.md` §13.3、§13.6、§14（P0-2、P0-5）；用户指令 m00221 |
| 前置结论 | S3-D-001 结论 GO，仅允许制定下一阶段任务书；生产切真实 Provider、真实调用、S3-E 均 NO-GO |
| 当前授权状态 | Gate 0（本任务书待人工评审）；Gate 1 / Gate 2 / Gate 3 均未授权 |
| 制定轮次 | 2026-11-23 |
| 交付物 | 本文件 + `docs/README.md` 一行索引 |
| 写操作声明 | 制定轮次只新增本文件、只修改 README 一行；未改任何源码、测试、配置 |

---

## 1 摘要

本任务书把 S3-D-001 已识别的两项 P0 风险，与「生产请求参数必须单一构造」这一前置条件，合并为一个最小、可实施、可离线验收的批次：

1. **P0-2：生产 AIService 发出的上游请求没有 Thinking 参数。**
   证据：`backend/internal/service/ai_service.go:378-385` 的请求字面量只含六个字段，无 `Thinking`；`backend/internal/ai/llm/openai.go:127-131` 仅在 `Thinking != nil` 时序列化 `thinking`。S3-D-001 §4.6 判定 FAIL。
2. **P0-5：生产默认模型落点不在已授权范围。**
   证据：`backend/internal/config/config.go:114-121` 的 deepseek 预设为 `model=deepseek-chat`；`ApplyDefaults`（`config.go:189-203`）在 model 为空时回落到该预设；而已接受的调用范围是 `deepseek-flash`（`backend/cmd/llmprobe/run.go:43-44`）。两者不一致。
3. **生产请求参数缺少单一构造点。**
   当前 `ai_service.go:378-385` 在 `generate` 内联构造请求，任何未来修改都可能再次漏掉 Thinking 或引入非白名单模型，且没有可独立测试的构造层。

目标状态（本任务书要求实现后达到）：

- 生产 AIService 每次上游对话请求都经**唯一纯函数构造器**产出；
- 构造器**无条件**设置 `Thinking = {Type: disabled}`，无配置开关、无环境变量开关；
- 生产真实 Provider 只允许 **`provider=deepseek`、`model=deepseek-flash`、`base_url=https://api.deepseek.com`（不带 `/v1`）** 三元组；非白名单配置在**启动期 fail-closed**；（Q-7 修订：Gate 1 v2 定稿无 /v1）
- 上述行为有**完全离线**的 L1 测试覆盖，不触碰真实 API、真实 MySQL、真实 Redis、真实 Key、真实计数器。

本任务**不解决**：CallCounter 接入、预算闸门、应用层重试移除、HTTP Transport 加固、生产模式全量断言、真实调用试运行。这些仍属后续任务，编号与拆分不在本任务书中固定。

Gate 摘要：Gate 0 任务书评审 → Gate 1 只读复核 + 设计文档（唯一允许写 `docs/phase6-step5-s3d-101-design.md`）→ Gate 2 代码实施（需用户明确授权语句）→ Gate 3 离线验证 + 实施报告 + 停止。真实调用不在本任务（S3-D-001 §13.6 中列为 S3-D-107，需单独任务书与单独授权）。

---

## 2 背景与依据

### 2.1 已接受基线（不得回退）

| 基线 | 结论 | 与本任务的关系 |
|---|---|---|
| S3-A CallCounter 实现与恢复机制 | 已接受 | 本任务不接入计数器；不得修改其数据结构与算法 |
| S3-B llmprobe 探针与前置验证 | 已接受 | 探针固定 `ThinkingDisabled`（`run.go:259`），是「客户端可正确序列化 thinking」的既有证据，但不证明生产 AIService 已使用 |
| S3-C-001 / S3-C-002 / S3-C-002-D-001 | 已接受（结论 PASS，附保留项） | 已接受的真实调用模型名为 `deepseek-flash`；累计额度已用 2 / 200，本任务不得消耗 |
| S3-D-001 生产 AIService 接入前置审查 | 结论 GO（仅限制定下一阶段任务书） | 本任务书直接承接其 §13.3、§13.6、§14 |

### 2.2 为什么现在做这三项

S3-D-001 §13.3（报告 :866-879）已给出配置层建议，其中三项属于「切换到真实 Provider 之前必须由代码保证、不能依赖部署人员记忆」的硬约束：

- Thinking 必须在代码内强制 `disabled`，不提供配置开关；
- 模型必须是已授权名称并进入白名单；
- Base URL 只能是预设值，禁止任意覆盖。

S3-D-001 §14 将 P0-2（Thinking 未 disabled）与 P0-5（模型白名单缺失）列为 P0；在二者闭合前，即便计数器接入完成，也不具备切换真实 Provider 的条件。本任务书先做这两项加「单一构造点」，因为它们**互相耦合**：没有单一构造点，Thinking 强制与白名单都只能靠分散的代码审查维持；没有白名单，构造器可以用任意模型名；没有 Thinking 强制，构造器的收益有限。

### 2.3 与 S3-D-001 §13.6 的任务重排说明

S3-D-001 §13.6（报告 :897-907）原拆分与本任务书的关系如下。**本任务书按用户指令重排，必须在此显式记录，避免后续误认为原拆分被静默丢弃。**

| 原编号（§13.6） | 原内容 | 在本任务书中的处理 | 理由 |
|---|---|---|---|
| S3-D-101 | GuardedClient + 计数器接入 + 唯一 Generate 调用点 | **拆出**：本任务只做「唯一生产请求构造器」，GuardedClient 与 CallCounter 接入留给后续任务 | 用户指令优先解决生产调用参数、Thinking、模型白名单；计数器接入涉及账本语义与新失败面，需独立任务书 |
| S3-D-102 | Thinking 强制 disabled + Transport 加固 + 移除应用层重试 | **部分前置**：Thinking 强制并入本任务；Transport 加固与移除重试仍留后续 | 三项耦合度高，但 Transport/重试移除会改变失败时序与计数器语义，应与计数器接入同批评估 |
| S3-D-103 | 配置护栏（生产模式断言、模型白名单、Key 仅 env、计数器路径） | **部分前置**：模型白名单与本任务合并；生产模式全量断言、Key 仅 env 强制、计数器路径仍留后续 | 白名单是 P0-5 直接闭合项；生产模式断言范围更大，需单独设计 |
| S3-D-104 | 预算 / 输入 token 上界 | 不在本任务 | 依赖构造器与计数器，先有稳定构造点再定预算闸门位置 |
| S3-D-105 | L1 全量测试 | **部分前置**：本任务自带 L1 测试（构造器、service.generate、白名单） | 本任务改动的行为必须有对应测试，不能把测试留到后续 |
| S3-D-106 | L2 一次性库集成 | 不在本任务 | 本任务不触碰 DB，无需 L2 |
| S3-D-107 | 真实试运行 | 不在本任务 | 需单独授权与预算重标定 |

原 §13.6 的编号**不再作为承诺**：后续任务的正式编号由用户批准的下一份任务书确定，本任务书只在 §14 给出「必须排在后续」的清单，不绑定编号。

### 2.4 编号与术语约定

- `L1`：完全离线单元/组件测试，不连 MySQL、Redis、真实 LLM、真实 Key、真实计数器文件。
- `L2`：需要一次性 `_test` 后缀 MySQL 库的集成测试（本任务不使用）。
- `L3`：真实外部 API 调用（本任务严禁）。
- 「生产真实 Provider」：`provider != mock` 的任意 Provider。
- 「白名单三元组」：`(provider, model, base_url) = (deepseek, deepseek-flash, https://api.deepseek.com)`（无 /v1；Q-7 修订）。
- 「fail-closed」：条件不满足时拒绝启动/拒绝请求，而不是降级放行。
- 报告行号均指 `docs/phase6-step5-s3d-001-preflight-review.md` 的当前版本（88731 字节，1129 行，SHA-256 5FD922229682263276898E0EC433A56EC618C4289AD723A583E57245E98A027F）。

---

## 3 范围

### 3.1 本任务要解决的问题（IN SCOPE）

1. **生产请求参数单一构造**：新增一个纯函数构造器，生产 AIService 只能经它构造 `llm.Request`；构造结果与现状等价，唯一新增 `Thinking`。
2. **Thinking 强制 disabled**：生产请求必须显式携带 `{"thinking":{"type":"disabled"}}`，无配置/环境变量/请求参数开关。
3. **模型白名单与授权 Base URL**：生产真实 Provider 仅允许白名单三元组；启动期 fail-closed；mock 与 AI 关闭场景有明确豁免边界。
4. **配套离线测试**：构造器层、序列化层、AIService.generate 层、配置护栏层四组 L1 测试。
5. **配套文档**：`docs/ai.md` 增补授权三元组、Thinking 强制、默认模型陷阱、扩展流程；Gate 3 在 `docs/README.md` 登记设计与实施报告索引。

### 3.2 明确不做（OUT OF SCOPE，禁止顺手做）

以下每一项都必须由后续任务书单独授权；本任务书**不授权**，实施时也不得顺手修改：

- CallCounter 接入、GuardedClient、Reserve/Complete 任何调用或测试；
- 预算闸门、USD 计费、输入 token 上界、累计额度重标定；
- 应用层重试移除、`max_retries` 语义变更、JSONMode 降级与 repair 逻辑修改；
- HTTP Transport 加固、HTTP/2 隐式重放消除、HTTP Client 超时策略修改；
- 生产模式全量断言、Key 仅 env 强制（配置文件 Key 改为硬错误）、计数器路径校验；
- 修改 `backend/internal/ai/llm/openai.go`、`provider.go`、`llm.go`；修改 `callcounter/**`、`cmd/llmprobe/**`、`cmd/s3c002verify/**`；
- 修改任何现有测试文件、`config.yaml` 的值、`deploy/**`、`frontend/**`、migrations、Prompt、安全规则；
- 真实 LLM 调用、Reserve/Complete、llmprobe 执行、DB/Redis/Migration/Seed；
- 生产二进制构建或替换、Git 写操作（add/commit/push/reset/checkout/stash/clean/merge/rebase）；
- 进入 S3-E 或任何后续阶段。

### 3.3 边界原则

- **最小变更**：生产代码改动总量预算见 §9.4；超出即停止并回报，不得自行扩围。
- **单源校验**：白名单只在 `config` 包实现一次，只在 `cmd/api` 启动接线一次；不在 Provider、Service、Handler 重复。
- **fail-closed**：白名单不匹配就启动失败；不得「告警后继续」。
- **可离线验证**：本任务新增的每一条行为都必须有不依赖外部服务的测试。
- **不改变既有行为**：除新增 `Thinking` 与启动期白名单校验外，AIService 的检索、Prompt、重试、降级、解析、持久化、错误映射、日志字段一律不变。

---

## 4 只读源码基线（审查证据）

> 行号以 2026-11-23 只读核对的工作区为准。Gate 1 必须重新核对行号；若漂移，以实际源码为准并在设计文档中更新引用。

### 4.1 Git 与工作区基线

| 项目 | 实测值 |
|---|---|
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 分支 | `main` |
| `git status --porcelain` | 143 行 = 46 个未暂存 `M` + 97 个 `??`；staged=0 |
| `git diff --check` | 退出码 0（仅有 LF/CRLF 提示） |
| 环境变量 `AIH_CARRIER` | 存在，长度 35；本任务只登记存在性，不读取、不输出、不转移其值 |

说明：工作区在本任务书制定前已是脏状态（S3-A/S3-B/S3-C/S3-D-001 的历史产物），因此「新增文件数 +1、README 修改 1 行」必须在最终核验时以**改动集合**而非「工作区干净」来判断，见 AC-14。

### 4.2 生产调用链与唯一生产请求构造点

调用链（源码证据）：

`HTTP POST /api/v1/ai/chat` → `handler.AIHandler.Chat` → `service.AIService.Chat` → `llm.Client.Generate` → `OpenAICompatible.Generate` → 外部 API。

| 环节 | 源码证据 |
|---|---|
| 路由与鉴权中间件 | `backend/internal/router/v1_ai.go:14-24`：`:22 g.POST("/chat", middleware.RateLimit(store, "uid", 20, time.Minute), h.Chat)` |
| Handler 入口 | `backend/internal/handler/ai_handler.go:93-105`：`h.svc.Chat(c.Request.Context(), currentUID(c), &req)` |
| 用户身份来源 | `backend/internal/middleware/auth.go:29-83`（`:79 c.Set(consts.CtxUID, claims.UID)`）；`backend/internal/handler/bind.go:42-49` `currentUID` |
| Service 编排 | `backend/internal/service/ai_service.go:154-262` `Chat` |
| 请求组装 | `ai_service.go:353-369` `buildMessages`；`ai_service.go:371-425` `generate` |
| 生产唯一 Generate 调用 | `ai_service.go:387` `s.client.Generate(ctx, req)` |
| 请求字面量 | `ai_service.go:378-385` 六字段：`Model/Messages/Temperature/MaxTokens/Timeout/JSONMode`，**无 `Thinking`** |
| Client 抽象 | `backend/internal/ai/llm/llm.go:78-82` `Client interface { Generate; Name }` |
| Provider 选择 | `backend/internal/ai/llm/provider.go:11-26` `FromConfig`：`provider == "mock"` → `NewMock`，否则 `NewOpenAICompatible` |
| HTTP 发送与序列化 | `backend/internal/ai/llm/openai.go:89-198`：`:106-113` 校验 Thinking，`:127-131` 条件序列化，`:147` POST `/chat/completions` |
| 组装入口 | `backend/internal/bootstrap/app.go:60-62`：`llm.FromConfig(&cfg.AI)` → `NewAIService(...)` |

关键事实：

- 全仓生产代码中 `llm.Request` 字面量只有两处：`ai_service.go:378`（生产）与 `backend/cmd/llmprobe/run.go:250`（探针）。探针不是生产路径。
- `sport` / `health` 等其他 Service 不引用 `llm` 包，没有第二个生产 AI 调用入口。
- AIService 结构（`ai_service.go:57-63`）只有 `repo`、`knowledge`、`retriever`、`client`、`cfg` 五个字段，无计数器、无 GuardedClient。

### 4.3 Thinking 现状（P0-2 证据）

| 检查项 | 现状 | 证据 |
|---|---|---|
| 请求类型是否支持 Thinking | 支持，可选指针 | `llm.go:47-60`；`:41-45 ThinkingConfig` |
| nil 语义 | nil = 不发送字段，沿用 Provider 默认 | `llm.go:57-59` |
| 序列化条件 | 仅非 nil 时写入 `thinking` | `openai.go:127-131` |
| 非法值处理 | 发送前拒绝 | `openai.go:106-113` |
| 生产是否设置 Thinking | **否** | `ai_service.go:378-385` 无 Thinking |
| 探针是否设置 disabled | 是 | `backend/cmd/llmprobe/run.go:259` |
| 生产是否有 enabled 路径 | 无（全仓 `ThinkingEnabled` 仅出现在定义、客户端合法性判断、测试） | grep 实测 |
| 现有测试是否覆盖生产层 | **否** | `backend/internal/ai/llm/thinking_test.go:12/:93` 只测客户端；`backend/cmd/llmprobe/run_test.go:322` 只测探针 |

结论：S3-D-001 §4.6 判定 **FAIL**（生产 DeepSeek 调用未明确 disabled），本任务书要求闭合为 PASS。

### 4.4 Provider / 模型 / 配置现状（P0-5 证据）

| 检查项 | 现状 | 证据 |
|---|---|---|
| Provider 预设 | deepseek / qwen / glm / moonshot / openai / mock；deepseek 预设 `https://api.deepseek.com/v1` + `deepseek-chat` | `config.go:114-121` |
| provider 默认值 | 空 → `deepseek` | `config.go:189-193` |
| model 默认值 | 空 → 按 provider 预设；deepseek 即 `deepseek-chat` | `config.go:189-203`（`:198-203`） |
| 已接受的真实调用模型 | `deepseek-flash` | `backend/cmd/llmprobe/run.go:43-44` |
| API Key 来源优先级 | `config.yaml ai.api_key` 非空 > `AIH_AI_API_KEY` > 旧名 `AIH_LLM_API_KEY` | `config.go:131-154`；`:56-62` |
| 环境变量覆盖 | `AIH_AI_PROVIDER / AIH_AI_BASE_URL / AIH_AI_MODEL / AIH_AI_API_KEY` 覆盖 YAML | `config.go:375-381` |
| 启动密钥检查 | 非 mock 且启用且无 Key → 失败；`AIH_AI_ALLOW_NO_KEY=1` 可豁免 | `config.go:180-185`；`main.go:101-108` |
| 当前工作区 YAML | `provider: "mock"`，`base_url/model/api_key` 空 | `backend/configs/config.yaml:29-51`（`:38 provider`、`:40 api_key ""`） |
| 部署默认值 | `AI_PROVIDER:-mock`，Key 默认空 | `deploy/docker-compose.yml:78-81` |
| 白名单 | **不存在** | grep 全仓无 AI provider/model 白名单代码 |

风险落点：一旦把 `provider` 切到 `deepseek` 而 `model` 留空，`ApplyDefaults` 会填入 `deepseek-chat`——既不是已授权名称，也没有任何代码阻止启动。这正是 P0-5 的具体形态。

### 4.5 白名单缺失证据

- 全仓 grep「白名单」的命中项均为运动、鉴权、CORS、仓库过滤等无关注释，无 AI 授权目标校验。
- 没有任何 `AIConfig` 方法对 `provider/model/base_url` 做唯一性比较。
- `CheckStartupKey` 只检查「有没有 Key」，不检查「目标是否被授权」。
- 因此「白名单缺失」不是「校验太宽松」，而是**完全没有该校验**。

### 4.6 既有测试现状（与设计相关的事实）

| 事实 | 证据 |
|---|---|
| client 层 Thinking 三态测试已存在 | `backend/internal/ai/llm/thinking_test.go:12` `TestGenerateThinkingPayload`、`:93 TestGenerateRejectsUnknownThinkingType` |
| 探针 disabled 测试已存在 | `backend/cmd/llmprobe/run_test.go:322` `TestProbeSendsThinkingDisabled` |
| 生产 Service 层 Thinking 断言不存在 | 无对应测试 |
| Service 测试依赖真实 MySQL | `backend/internal/service/ai_service_test.go:22` 注释；`:85` TRUNCATE `ai_message/ai_conversation` |
| Service 测试使用 fakeLLM/fakeRetriever | `ai_service_test.go:45-53` `fakeLLM`（`Generate` 记录请求并返回预设响应）、`fakeRetriever` |
| 测试库保护机制 | `backend/internal/model/entity/testdb_test.go:54-181`：未设 `AIH_TEST_MYSQL_DSN` 则 Skip；库名必须以 `_test` 结尾否则 Fatal；`resetSchema` DROP 18 表并重放 migrations；`truncateAll` TRUNCATE 18 表 |
| Redis 测试保护 | `backend/internal/service/auth_service_test.go:74-91`：需 `AIH_TEST_REDIS_ADDR`，DB 15，`FlushDB` |
| 测试不读真实 Key | llm 测试使用 `httptest.NewServer`；测试环境只读 `AIH_TEST_MYSQL_DSN` / `AIH_TEST_REDIS_ADDR` |
| 禁止全量测试 | `go test ./...` 会触发 testdb 的 DROP/TRUNCATE 与 Redis FLUSHDB，必须禁止 |

### 4.7 文档现状

- `docs/ai.md`：§1 位置与分层（`:3`）、§2 厂商预置（`:18`）、§3 配置项（`:38`，YAML 示例 `:40-57`，默认值说明 `:59-62`，环境变量 `:64-66`，Key 规则 `:68-74`，启动校验 `:76-79`）、§4 Prompt（`:81`）、§5 会话与落库（`:100`）、§6 限流与错误（`:112`）、§7 本地验证（`:124`）、§8 知识库（`:143`）、§9 RAG（`:162`）。
- `docs/README.md`：当前 58 个逻辑行；索引表第 3-4 行为表头，第 5-45 行为文档索引，最后一行（`:45`）为 `phase6-step5-s3d-001-preflight-review.md`；第 46 行空行；第 47 行 `## 环境`。新任务书索引行插入在 `:45` 之后。
- 既有命名约定：`docs/phase6-step5-s3d-NNN-<kind>.md`（如 `-preflight-review`、`-task`、`-design`、`-report`）。本文件命名为 `docs/phase6-step5-s3d-101-task.md` 符合约定。

---

## 5 需求规格（FR）

以下为**规范性要求**。实施时编号必须逐条对账；任何一条无法满足都必须停止并回报，不得「近似实现」。

| 编号 | 要求 | 优先级 |
|---|---|---|
| FR-01 | 生产请求唯一构造器 | MUST |
| FR-02 | 构造器无条件 Thinking disabled | MUST |
| FR-03 | 构造器输出与现状字段等价 | MUST |
| FR-04 | 白名单三元组唯一授权目标 | MUST |
| FR-05 | 启动期 fail-closed 白名单校验 | MUST |
| FR-06 | mock / AI 关闭的豁免边界 | MUST |
| FR-07 | 白名单单源实现与单点接线 | MUST |
| FR-08 | 启动日志与文档更新 | MUST |
| FR-09 | 不改变既有行为与依赖 | MUST |
| FR-10 | 新增行为全部离线可测 | MUST |

### FR-01 生产请求唯一构造器

- 必须提供一个**纯函数**构造器，输入为请求所需的全部字段，输出 `*llm.Request`。
- 生产代码中，除探针与验证工具外，构造 `llm.Request` 的位置必须唯一：`AIService.generate` 内联字面量必须替换为构造器调用。
- 构造器不得访问 DB、Redis、环境变量、网络、时间以外全局状态；不得读取 API Key。
- 构造器不得返回 error（输入已由 service 层校验）；不得自行重试或发送请求。
- 构造器必须可被同包/跨包离线测试直接调用，不依赖 `AIService` 的 DB 依赖。

### FR-02 构造器无条件 Thinking disabled

- 构造器返回的请求必须含非 nil 的 `&llm.ThinkingConfig{Type: llm.ThinkingDisabled}`。
- 不得新增任何配置项、环境变量、HTTP 请求参数、数据库开关来启用 `enabled`。
- 生产代码中不得出现将 `Thinking` 设为 `enabled` 的赋值（探针历史行为除外，且探针不在本任务修改范围）。
- mock Provider 不解析 `thinking`，但构造器对 mock 路径同样返回 disabled；不得为 mock 增加分支。

### FR-03 构造器输出与现状字段等价

构造器输出必须与当前 `ai_service.go:378-385` 的六个字段语义一一对应：

| 字段 | 来源 | 要求 |
|---|---|---|
| `Model` | `s.cfg.AI.Model` | 原样传入，不改写、不 trim、不回落 |
| `Messages` | `generate` 入参 | 原样传入，不复制不改写 |
| `Temperature` | `s.cfg.AI.Temperature` | `float32` 原样 |
| `MaxTokens` | `s.cfg.AI.MaxTokens` | 原样 |
| `Timeout` | `s.cfg.AI.Timeout` | `time.Duration` 原样 |
| `JSONMode` | 当前次尝试的 `jsonMode` 变量 | 原样 |
| `Thinking` | 常量 | 新增，唯一差异 |

重试计数、JSONMode 400 降级、repair 追加、解析、错误映射、事务写入、日志字段一律不变。

### FR-04 白名单三元组

生产真实 Provider（`provider != mock` 且 AI 启用）只允许：

- `provider = deepseek`
- `model = deepseek-flash`
- `base_url = https://api.deepseek.com`（不带 `/v1`；Q-7 修订：Gate 1 v2 依据已接受真实调用证据与探针拒绝 /v1 的校验定稿，未验证的 /v1 不再作为授权值）

比较规则：

- `provider`：先 `TrimSpace`，再按小写比较（`ApplyDefaults` 已小写化，防御性再处理）。
- `model`：`TrimSpace` 后精确比较（区分大小写）。
- `base_url`：`TrimSpace`，去除**尾部**斜杠后精确比较；不得接受 http、不得接受子路径、不得接受查询串或空白。
- 三元组必须全部匹配；任一不匹配即失败。

白名单必须实现为**代码常量**，不得由 `config.yaml`、环境变量或数据库数据拓宽。扩展白名单只能通过改代码并经过新的安全审查与授权。

### FR-05 启动期 fail-closed 校验

- 校验必须在 `config.Load` 完成（含 `ApplyDefaults` / 环境变量覆盖）之后、HTTP 服务开始监听之前执行。
- 校验失败必须导致进程以非 0 退出（`logger.Fatal` 或等效），不得仅打印告警。
- 校验必须在 `CheckStartupKey` 同一启动阶段执行；`AIH_AI_ALLOW_NO_KEY=1` 不得绕过白名单校验。
- 错误文案必须包含：实际 `provider`、`model`、`base_url`（去空白后的值）、允许的唯一三元组；不得包含 API Key 值、不得包含 Key 环境变量的值。
- 校验函数必须是 `AIConfig` 的纯方法（只读字段），不得依赖 logger、DB、网络，以便离线表驱动测试。

### FR-06 豁免边界

仅以下两种情况跳过白名单校验：

1. `provider == mock`（单元测试/集成测试/本地开发/当前工作区 YAML 的默认形态）；
2. AI 显式关闭（`enabled: false`，即 `!EnabledValue()`）。

其他任何组合都必须失败，包括：

- `provider=deepseek` + `model` 空（`ApplyDefaults` 后为 `deepseek-chat`，应被拒绝）；
- `provider=deepseek` + 自定义 `base_url`；
- `provider=qwen/glm/moonshot/openai` 的任意配置（即使 Key 齐全）；
- 通过环境变量把 `provider/model/base_url` 覆盖为非白名单值。

### FR-07 白名单单源实现与单点接线

- 白名单常量与校验函数只在 `backend/internal/config` 包实现一次。
- 不得在 `llm/provider.go`、`service`、`handler` 中重复实现或二次拦截。
- 不得在 `config.Load` / `config.Validate` 内调用该校验（避免影响 `llmprobe`、`cmd/s3c002verify` 与既有测试的配置加载行为）。
- 接线点唯一：`backend/cmd/api/main.go` 启动流程内一次调用。
- 白名单校验与 `llm.FromConfig` 的 Provider 构造相互独立：即使绕过启动接线，构造器层仍需保证 Thinking；白名单是启动级防线，不替代构造器级保证。

### FR-08 启动日志与文档更新

- 启动成功日志必须在现有 `provider` / KeyState 基础上增加 `model` 与 `base_url`（不含任何密钥）。
- `docs/ai.md` §3 必须增补：
  - 生产真实 Provider 的唯一授权三元组；
  - Thinking 由代码强制 `disabled`，无配置开关；
  - 默认模型陷阱（`model` 留空在 deepseek 下回落到 `deepseek-chat`，将被白名单拒绝）；
  - 启动失败示例（不含 Key）；
  - 未来扩展白名单的唯一流程（改代码 + 新安全审查 + 新授权）。
- Gate 3 必须在 `docs/README.md` 登记 `phase6-step5-s3d-101-design.md` 与 `phase6-step5-s3d-101-implementation-report.md` 两行索引（若 Gate 1 设计文档与 Gate 3 实施报告实际生成；未生成则不登记）。

### FR-09 不改变既有行为与依赖

- 不新增第三方依赖；不改变 `go.mod`。
- 不修改 CallCounter 数据结构、算法、恢复机制。
- 不改变 AIService 的重试次数（`max_retries` 语义）、降级次数、repair 行为。
- 不改变 Prompt 内容、安全规则、检索逻辑、会话归属校验、事务写入、错误码映射、日志字段。
- 不改变 `llm` 包的 HTTP 行为、超时策略、错误分类、密钥打码。
- 不改变 mock 路径行为。

### FR-10 新增行为全部离线可测

- 新增行为必须有 L1 测试，且测试运行时不需要：真实 MySQL、真实 Redis、`AIH_TEST_MYSQL_DSN`、`AIH_TEST_REDIS_ADDR`、真实 API Key、真实 LLM 网络、计数器文件。
- HTTP 行为断言只能使用 `httptest.NewServer` 的 loopback 服务。
- 测试不得调用 `llmprobe`、不得写计数器、不得执行 Migration/Seed。
- 测试环境变量必须使用 `t.Setenv` 并依赖测试框架自动恢复，不得污染真实 shell。

---

## 6 设计决策（D）

以下为建议实现形态。**要求以 §5 FR 为准；函数名、文件位置、常量名可在 Gate 1 设计文档中定稿，但不得改变语义与边界。**

### D1 构造器位置与签名

建议新增 `backend/internal/ai/llm/request.go`（与 `llm.go` 同包，避免 service 依赖新包）：

```go
package llm

// BuildChatRequest 构造生产对话请求。
// 这是生产代码构造 llm.Request 的唯一入口；Thinking 无条件 disabled。
func BuildChatRequest(
    model string,
    messages []Message,
    temperature float32,
    maxTokens int,
    timeout time.Duration,
    jsonMode bool,
) *Request {
    return &Request{
        Model:       model,
        Messages:    messages,
        Temperature: temperature,
        MaxTokens:   maxTokens,
        Timeout:     timeout,
        JSONMode:    jsonMode,
        Thinking:    &ThinkingConfig{Type: ThinkingDisabled},
    }
}
```

约束：

- 签名中的字段顺序与类型必须与 `llm.Request` 字段一致，避免隐式转换；
- 不在构造器内做任何校验或默认值填充（默认值已在 `config` 层完成，构造器只做装配）；
- 不提供 `BuildChatRequestWithThinking` 之类的旁路 API；
- 若 Gate 1 认为更合适的位置是 service 包，必须论证不引入循环依赖，且仍需保证「生产唯一构造点 + 无条件 disabled」两条可由静态检查验收。

### D2 AIService.generate 接线

唯一允许的修改点：`ai_service.go:378-385` 的请求字面量替换为：

```go
req := llm.BuildChatRequest(
    s.cfg.AI.Model,
    messages,
    s.cfg.AI.Temperature,
    s.cfg.AI.MaxTokens,
    s.cfg.AI.Timeout,
    jsonMode,
)
```

- 替换后 `req` 仍以 `*llm.Request` 传给 `s.client.Generate`；
- `:391-398` 的 JSONMode 降级、`:400-405` 的重试判断、`:408-419` 的解析与 repair 一律不动；
- 不新增变量、不调整循环结构；8 行字面量块替换为 7 行调用，净变化约 -1 行（Thinking 新字段由构造器内部提供），Gate 2 需给出精确 diff。

### D3 白名单常量与校验函数（config 包）

建议新增到 `backend/internal/config`（具体文件 Gate 1 定；可追加到 `config.go` 或新建 `production_guard.go`——若新建，须同步加入 §9.1 允许新增清单）：

```go
const (
    AuthorizedAIProvider = "deepseek"
    AuthorizedAIModel    = "deepseek-flash"
    AuthorizedAIBaseURL  = "https://api.deepseek.com"
)

// CheckAuthorizedTarget 校验生产真实 Provider 是否落在唯一授权三元组内。
// mock 与 AI 关闭场景豁免；错误信息不含任何密钥。
func (a *AIConfig) CheckAuthorizedTarget() error {
    if a == nil || !a.EnabledValue() {
        return nil
    }
    if strings.EqualFold(strings.TrimSpace(a.Provider), "mock") {
        return nil
    }
    provider := strings.ToLower(strings.TrimSpace(a.Provider))
    model := strings.TrimSpace(a.Model)
    baseURL := strings.TrimRight(strings.TrimSpace(a.BaseURL), "/")
    if provider == AuthorizedAIProvider &&
        model == AuthorizedAIModel &&
        baseURL == AuthorizedAIBaseURL {
        return nil
    }
    return fmt.Errorf(
        "config: AI 生产目标未授权：provider=%q model=%q base_url=%q；只允许 provider=%s model=%s base_url=%s（扩展须改代码并通过新的安全审查）",
        provider, model, baseURL,
        AuthorizedAIProvider, AuthorizedAIModel, AuthorizedAIBaseURL,
    )
}
```

说明：

- `EnabledValue` 为 `AIConfig` 现有方法（`config.go` 内），实现时复用，不新增语义；
- 错误文案只使用已解析的 provider/model/base_url 与常量，不拼接 `APIKey` / `APIKeyEnv`；
- 不建议在错误文案中输出 Key 是否配置；Key 状态由启动日志的 KeyState 负责；
- 表驱动测试覆盖 §10 ST-5 至 ST-12。

### D4 main.go 接线与启动日志

建议在 `backend/cmd/api/main.go` 启动流程中、`logger.Init` 之后、`cfg.AI.CheckStartupKey` 同一阶段调用：

```go
if err := cfg.AI.CheckAuthorizedTarget(); err != nil {
    lg.Fatal("AI 生产目标未授权", zap.Error(err))
}
```

并在现有启动 Info 日志中增加 `model` 与 `base_url` 字段。

约束：

- 只在 `cmd/api` 的启动路径调用；不得进入 `bootstrap.NewApp` 或路由注册；
- 不改变 `CheckStartupKey` 的既有语义与顺序关系；两者谁先执行由 Gate 1 定稿，但都必须发生在监听端口之前；
- `AIH_AI_ALLOW_NO_KEY` 不参与白名单判断。

### D5 文档更新

- `docs/ai.md` §3 配置项：增加「生产授权目标」小节，写明三元组、Thinking 强制、默认模型陷阱、启动失败示例、扩展流程；
- 不重写 §1/§2/§4-§9 的既有内容；不修改 Prompt 文档；
- 若 `docs/ai.md` 当前已处于未提交修改状态（M），实施时按「最小增量追加」处理，Gate 2 需给出 before/after diff。

### D6 迁移影响

| 环境 | 现状 | 实施后行为 |
|---|---|---|
| 单元测试 | `provider=mock`（fakeLLM 或 `FromConfig` mock） | 不受影响（白名单豁免 + mock 不解析 thinking） |
| 集成测试 | fakeLLM/fakeRetriever + mock 配置 | 不受影响；测试不连接真实 API |
| 本地开发默认 | `config.yaml provider=mock` | 不受影响；启动成功 |
| 本地开发切真实 Provider | 若 `model` 空或非 `deepseek-flash`，或 base_url 非授权值 | **启动失败**（预期 fail-closed）；必须显式配置 `AIH_AI_MODEL=deepseek-flash` 且 base_url 为授权值 `https://api.deepseek.com`（留空会回落到预置 /v1 而被拒绝） |
| 生产/部署 | compose 默认 `AI_PROVIDER=mock` | 不受影响；切真实 Provider 前必须显式设置三元组，否则启动失败 |
| llmprobe / s3c002verify | 独立命令行，不经 `cmd/api` 启动接线 | 不受影响（但探测真实调用仍受其自身参数与授权约束，本任务不改变） |

明确记录：升级后「`provider=deepseek` + `model` 空」从「静默使用 deepseek-chat」变为「启动失败」是**有意的破坏性收紧**，必须在 `docs/ai.md` 与实施报告中写明迁移动作。

### D7 不修改 openai.go

`openai.go` 当前已正确支持 `Thinking != nil` 的序列化与非法值拒绝（`:106-113`、`:127-131`），本任务不需要修改；新增测试只通过公开 `Generate` 接口以 `httptest` 捕获请求体验证。若 Gate 1 发现序列化缺陷（例如字段名、嵌套结构错误），必须停止本任务并升级为单独授权的修复任务，不得在本任务中顺手修改 `openai.go`。

---

## 7 Gate 授权门槛

| Gate | 名称 | 允许动作 | 允许写文件 | 启动条件 | 退出条件 |
|---|---|---|---|---|---|
| Gate 0 | 任务书评审 | 只读复核源码与报告；评审本任务书 | 无 | 本文件交付 | 用户确认 Q-1..Q-6 并明确批准 Gate 1 |
| Gate 1 | 只读复核 + 设计定稿 | 重新核对行号、函数签名、配置结构；设计测试矩阵；确认 diff 预算 | **仅** `docs/phase6-step5-s3d-101-design.md` | 用户语句「批准 S3-D-101 Gate 1」 | 设计文档交付，用户批准 Gate 2 |
| Gate 2 | 代码实施 | 新增/修改 §9 允许清单内的文件 | §9.1 + §9.2 清单 | 用户语句「批准 S3-D-101 Gate 2」 | 代码与 L1 测试完成，离线测试通过 |
| Gate 3 | 离线验证 + 报告 | 运行 §10 允许命令；写实施报告；登记 README 索引 | 实施报告 + `docs/README.md` | 用户语句「批准 S3-D-101 Gate 3」 | 报告交付、SHA/Git 核验完成、停止 |
| Gate 4 | 真实调用/生产切换 | **不在本任务** | 无 | 需 S3-D-107 任务书与单独授权 | — |

硬性规则：

- Gate 之间不得自动跨越；Gate 1/2/3 均需用户显式语句，不得以「任务书已批准」推定后续 Gate 已批准。
- Gate 2 若需修改 §9 清单外文件，必须先停止并申请任务书变更，不得先改后报。
- 任何 Gate 内发现 P0 级新风险（例如白名单可被配置绕过、构造器可被旁路），必须停止并升级，不得降级为 P2 继续。

---

## 8 实施分解（T）

| 编号 | 任务 | 产出 | 依赖 | 对应验收 |
|---|---|---|---|---|
| T-1 | Gate 1 只读复核与设计定稿 | `docs/phase6-step5-s3d-101-design.md`：行号复核、构造器签名、常量/函数位置、测试矩阵、精确 diff 预算、回滚方案 | Gate 1 批准 | AC-1..AC-3、AC-16 |
| T-2 | 新增构造器 | `backend/internal/ai/llm/request.go` + `request_test.go`（ST-1、ST-2） | T-1 | AC-2、AC-4、AC-5 |
| T-3 | AIService.generate 接线 | `ai_service.go` 单 hunk 替换；新增 `ai_service_generate_test.go`（ST-3、ST-4） | T-2 | AC-4、AC-6、AC-7 |
| T-4 | 白名单常量与校验函数 | `config` 包新增常量与方法 + `production_guard_test.go`（ST-5..ST-13） | T-1 | AC-8、AC-9、AC-10、AC-11 |
| T-5 | 启动接线与日志 | `cmd/api/main.go` 单 hunk + 日志字段 | T-4 | AC-12 |
| T-6 | 文档更新 | `docs/ai.md` §3 增量小节 | T-2..T-5 | AC-13 |
| T-7 | 离线验证与实施报告 | 运行 §10 命令集合；生成 `docs/phase6-step5-s3d-101-implementation-report.md`；README 索引两行 | T-2..T-6 | AC-13..AC-20 |

执行顺序要求：T-2 → T-3 与 T-4 可并行但必须由同一执行者顺序落盘（避免并发改写 `ai_service.go` 与 `config.go` 冲突）；T-5 必须在 T-4 之后；T-6/T-7 最后。若使用多代理协作，写范围必须互斥，且 `ai_service.go` / `config.go` / `main.go` 各自单一所有者。

---

## 9 文件写范围

### 9.1 Gate 2/3 允许新增文件

| 文件 | 用途 | 规模上限 |
|---|---|---|
| `backend/internal/ai/llm/request.go` | 生产请求构造器 | 40 行 |
| `backend/internal/ai/llm/request_test.go` | ST-1、ST-2 | 180 行 |
| `backend/internal/service/ai_service_generate_test.go` | ST-3、ST-4（同包，复用 fakeLLM，不连 DB） | 180 行 |
| `backend/internal/config/production_guard_test.go` | ST-5..ST-13 | 240 行 |
| `docs/phase6-step5-s3d-101-design.md` | Gate 1 设计文档 | 不限（文档） |
| `docs/phase6-step5-s3d-101-implementation-report.md` | Gate 3 实施报告 | 不限（文档） |

若 Gate 1 决定白名单放独立文件（例如 `backend/internal/config/production_guard.go`），必须在 Gate 1 设计文档中提议并由用户批准后加入本表；**未列入本表的文件一律不得新增**。

### 9.2 Gate 2 允许修改文件

| 文件 | 允许改动 | hunk 预算 | 禁止事项 |
|---|---|---|---|
| `backend/internal/service/ai_service.go` | 仅 `generate` 中请求字面量替换为构造器调用 | 1 hunk，净变化 ≤ 15 行 | 不得改重试/降级/repair/解析/持久化/其他函数 |
| `backend/internal/config/config.go`（或经批准的 guard 新文件） | 仅新增白名单常量与 `CheckAuthorizedTarget` | 1 处追加，≤ 40 行 | 不得改 `ApplyDefaults`/`Load`/`Validate`/`resolveAPIKey` 逻辑 |
| `backend/cmd/api/main.go` | 仅新增白名单校验调用与启动日志字段 | 1 hunk，≤ 10 行 | 不得改既有启动顺序语义、不得改 Key 检查 |
| `docs/ai.md` | 仅 §3 追加生产授权小节 | ≤ 60 行 | 不得改写其他章节 |
| `docs/README.md` | Gate 3 仅追加 2 行索引 | 2 行 | 不得改其他行 |

### 9.3 禁止修改（Gate 2/3 全程）

- `backend/internal/ai/llm/openai.go`、`provider.go`、`llm.go`、`mock.go`；
- `backend/internal/ai/callcounter/**`、`backend/cmd/llmprobe/**`、`backend/cmd/s3c002verify/**`；
- `backend/configs/config.yaml` 的值（允许在部署侧由运维另行修改，但本任务代码仓库内不得改）；
- `deploy/**`、`frontend/**`、`backend/migrations/**`、`backend/internal/ai/prompt/**`、`backend/internal/service/ai_safety.go`；
- 任何现有测试文件（包括 `ai_service_test.go`、`thinking_test.go`、`config_test.go`）；
- `go.mod` / `go.sum`。

### 9.4 变更规模预算

| 类别 | 预算 | 超出处理 |
|---|---|---|
| 生产代码（非测试） | ≤ 80 行净增（含 `config` 常量与函数、`request.go`、两个接线 hunk） | 停止并回报，重新评审是否需要拆分 |
| 测试代码 | ≤ 600 行新增 | 停止并说明原因，不得把测试留到后续任务 |
| 文档 | `docs/ai.md` ≤ 60 行；README 2 行 | 停止并说明 |
| 依赖 | 0 新增 | 禁止 |

### 9.5 回滚要求

- Gate 2 开始前，必须记录每个允许修改文件的 before SHA-256 与绝对路径备份（备份放在仓库外临时目录，不得新增仓库内文件）。
- 若实施失败或验收不通过，回滚必须通过「用备份内容覆盖回原文件」完成；**不得使用 Git 写操作**（reset/checkout/stash 均禁止）。
- 回滚后必须重新计算 SHA-256 并证明与被修改前一致；新增文件直接删除前需确认路径与文件名完全匹配 §9.1。
- 回滚本身属于 Gate 2 授权范围的一部分；若用户要求「只审查不回滚」，则停止并等待指示。

---

## 10 测试设计（ST，全部 L1 离线）

### 10.1 测试总表

| 编号 | 层级 | 前置 | 步骤 | 断言 | 联网/DB |
|---|---|---|---|---|---|
| ST-1 | 构造器 | 无 | 调用 `BuildChatRequest` 传入已知参数 | 返回非 nil；六字段逐一相等；`Thinking != nil` 且 `Type == ThinkingDisabled` | 否 |
| ST-2 | 序列化 | `httptest` 服务 | 用构造器请求 + `NewOpenAICompatible` 指向 httptest，读取捕获 JSON | `thinking.type == "disabled"`；`stream == false`；`model/messages/temperature/max_tokens` 正确；请求次数 == 1 | loopback |
| ST-3 | Service | 无 DB | 同包测试构造 `AIService{client: fake, cfg: cfg}`，调 `generate(ctx, messages)`；fake 返回合法 JSON | fake 捕获的 `req.Thinking` 为 disabled；成功路径 `Generate` 调用次数 == 1；解析结果正确 | 否 |
| ST-4 | Service 降级 | 无 DB | fake 第一次返回 `llm.Error{StatusCode: 400, Kind: KindBadResponse}`，第二次成功 | 两次捕获请求的 `Thinking` 均为 disabled；`JSONMode` 第二次为 false；共 2 次调用 | 否 |
| ST-5 | 白名单通过 | 无 | `AIConfig{Enabled: true, Provider: "deepseek", Model: "deepseek-flash", BaseURL: "https://api.deepseek.com"}`（无 /v1；Q-7 修订） | `CheckAuthorizedTarget()` 返回 nil | 否 |
| ST-6 | 白名单拒绝 Provider | 无 | provider 分别为 qwen/glm/moonshot/openai（model/base_url 即使合法） | 均返回非 nil；错误含实际 provider 与允许值 | 否 |
| ST-7 | 默认模型陷阱 | 无 | `provider=deepseek`、`model=""`、base_url 合法；或 `model="deepseek-chat"` | 返回非 nil（拒绝） | 否 |
| ST-8 | 自定义 BaseURL | 无 | base_url 为 `https://api.deepseek.com/v1`、`http://api.deepseek.com`、`https://evil.example/v1`、`https://api.deepseek.com/evil`（Q-7 修订：授权值为无 /v1，故 /v1 属拒绝集合） | 均拒绝 | 否 |
| ST-9 | mock 豁免 | 无 | `provider=mock`，model/base_url 任意 | 返回 nil | 否 |
| ST-10 | AI 关闭豁免 | 无 | `Enabled=false`（指针），provider=deepseek、model 空 | 返回 nil | 否 |
| ST-11 | allowNoKey 不绕过 | 无 | `t.Setenv("AIH_AI_ALLOW_NO_KEY", "1")` 且 provider=deepseek、model=deepseek-chat | 仍返回非 nil（校验不读该变量） | 否 |
| ST-12 | 错误不含 Key | 无 | `t.Setenv("AIH_AI_API_KEY", "sk-sentinel-DO-NOT-LEAK")`；触发拒绝 | `err.Error()` 不含 sentinel；不含 `APIKeyEnv` 变量的值 | 否 |
| ST-13 | 归一化 | 无 | 合法三元组加首尾空白、base_url 带尾部斜杠、provider 大写 | 返回 nil（按 FR-04 归一化规则） | 否 |
| ST-14 | 回归 | 无 | 运行 §10.3 的既有包测试（llm、config） | 全绿；无新增失败 | 否 |

### 10.2 关键测试实现约束

- ST-3/ST-4 必须放在 `package service`（不是 `service_test`），以便构造未导出字段并调用 `generate`；复用 `ai_service_test.go:45-53` 的 `fakeLLM` 类型（同包可见），不得复制接口定义。
- ST-3/ST-4 的 `AIService` 只填 `client` 与 `cfg`；不得调用 `Chat`，不得触碰 `repo` / `knowledge` / `retriever`。
- ST-3 的 fake 返回内容必须是 `parseModelAnswer` 可解析的单 JSON 对象（例如 `{"answer":"ok","citations":[]}`），否则会进入 repair 分支污染调用次数断言。
- ST-2 的 httptest 服务必须校验路径为 `/chat/completions`，并返回最小合法响应；不得访问外网。
- ST-5..ST-13 必须表驱动，错误文案断言使用「包含实际值/允许值」而非整串相等，避免文案微调导致脆弱。
- 所有测试不得读取真实 `AIH_AI_API_KEY`；需要 Key 相关断言时只用 sentinel 字符串。
- 不得新增 `TestMain` 改变包级环境；不得使用 `os.Setenv`（统一 `t.Setenv`）。

### 10.3 允许运行的验证命令（Gate 3）

在 `backend` 目录下，只允许：

- `gofmt -l internal/ai/llm internal/config internal/service cmd/api`（期望输出为空）
- `go vet ./internal/ai/llm ./internal/config ./internal/service ./cmd/api`
- `go test ./internal/ai/llm -run "TestBuildChatRequest|TestGenerateThinkingPayload" -count=1`
- `go test ./internal/config -run "TestCheckAuthorizedTarget" -count=1`
- `go test ./internal/service -run "TestAIServiceGenerate" -count=1`
- 既有回归：`go test ./internal/ai/llm ./internal/config -count=1`（这两个包无 DB 依赖，允许整包运行）
- 说明：`go test ./internal/service` **整包禁止**（包含需真实 MySQL 的用例）；只允许 `-run` 过滤到新增测试函数。

**禁止命令**：`go test ./...`、任何 `AIH_TEST_MYSQL_DSN` / `AIH_TEST_REDIS_ADDR` 相关运行、`llmprobe`、`s3c002verify`、任何真实 LLM 调用、任何计数器 Reserve/Complete、`go build` 产出并替换生产二进制（如需编译检查，用 `go vet` 与测试构建；不得输出 `api.exe` 到仓库）。

### 10.4 测试与真实环境的隔离

- 新增测试不使用 `backend/internal/model/entity/testdb_test.go` 的 openTestDB，不触发 DROP/TRUNCATE。
- 不引入 `redis` 客户端依赖；白名单函数不读 Redis。
- 测试运行不得依赖本机 shell 的 `AIH_AI_*` 真实值；所有相关变量用 `t.Setenv` 显式覆盖。
- 测试代码不得使用 `skip` 掩盖失败（除既有包内已有的 Skip 逻辑，本任务不新增 Skip）。

---

## 11 验收标准（AC）

| 编号 | 验收内容 | 证据类型 | 通过条件 |
|---|---|---|---|
| AC-1 | 生产请求构造点唯一 | 静态 grep | 生产代码中 `llm.Request{` 字面量仅剩构造器内部一处；`ai_service.go` 不再有内联字面量 |
| AC-2 | 构造器无条件 disabled | 源码 + ST-1 | 构造器内 `Thinking: &ThinkingConfig{Type: ThinkingDisabled}`；无分支 |
| AC-3 | 无启用开关 | 静态 grep + 评审 | 生产代码无新增配置项/env/参数控制 thinking；无 `ThinkingEnabled` 赋值 |
| AC-4 | 请求字段等价 | diff + ST-3 | 六字段与替换前一一对应；JSONMode/重试逻辑 diff 为空 |
| AC-5 | 序列化真实携带 disabled | ST-2 捕获的 JSON | 请求体含 `thinking.type=disabled`，且仅一次请求 |
| AC-6 | 生产层请求携带 disabled | ST-3 捕获的 `req` | `req.Thinking.Type == disabled` |
| AC-7 | 降级与重试未被破坏 | ST-4 + 既有测试 | 降级路径两次请求均 disabled；`kind` 判定不变 |
| AC-8 | 白名单常量唯一 | 源码 | 三元组常量只定义一次，值与修订后的 FR-04 完全一致（Q-7 已改为无 /v1） |
| AC-9 | 白名单拒绝非授权目标 | ST-6/ST-7/ST-8 | 全部返回非 nil；错误含实际值与允许值 |
| AC-10 | mock / AI 关闭豁免 | ST-9/ST-10 | 返回 nil；不误伤测试环境 |
| AC-11 | allowNoKey 不绕过 | ST-11 | 仍拒绝 |
| AC-12 | 启动接线 fail-closed | 源码 + 评审 | `main.go` 监听前调用；失败 `Fatal`；无告警放行路径 |
| AC-13 | 文档更新 | diff | `docs/ai.md` §3 含三元组、Thinking、默认模型陷阱、失败示例、扩展流程；README 2 行索引（Gate 3） |
| AC-14 | 改动集合受控 | `git status --porcelain` 增量 | 相对 Gate 2 前基线，只新增 §9.1 文件、只修改 §9.2 文件；无其他变更 |
| AC-15 | 无真实外部调用 | 证据核查 | 无真实 API 请求日志、无计数器文件变化、无 DB/Redis 连接 |
| AC-16 | 离线测试通过 | 命令输出 | §10.3 全部命令通过；`gofmt` 空输出；`go vet` 无告警 |
| AC-17 | 既有行为回归 | 既有测试 | `go test ./internal/ai/llm ./internal/config` 全绿 |
| AC-18 | SHA 可核验 | 哈希表 | 每个交付文件记录 size/行数/SHA-256；修改文件记录前后 SHA |
| AC-19 | Git 边界 | 只读命令 | HEAD 与分支不变；staged=0；`git diff --check` 退出码 0；无 Git 写操作 |
| AC-20 | 未解决问题登记 | 报告 | 实施报告含残留限制、未覆盖场景、后续依赖（计数器/预算/Transport/真实调用） |

补充判定规则：

- 任何一条 AC 无法给出**可复核证据**（命令输出、diff、哈希、源码行），该项不得记 PASS，只能记 BLOCKED/UNKNOWN。
- 不得以「代码看起来正确」代替测试或 diff 证据。
- 不得以本任务书存在代替 Gate 2 授权。

---

## 12 风险与回滚

| 编号 | 风险 | 等级 | 影响 | 缓解 | 验证 |
|---|---|---|---|---|---|
| R-1 | 白名单过严阻断错误配置（含当前「deepseek + model 空」形态） | P1（预期行为） | 升级后启动失败，需人工修正配置 | 在文档与实施报告写迁移动作；错误文案给出允许值；mock 环境不受影响 | ST-7、文档评审、启动失败示例 |
| R-2 | 构造器重构引入字段/顺序回归 | P1 | 请求参数变化，影响模型输出或错误率 | FR-03 逐字段对账；ST-3 断言六字段；最小 hunk；Gate 1 精确 diff 预算 | ST-3、diff 评审、AC-4 |
| R-3 | 白名单被 env/config 绕过（校验点读取的是覆盖前值） | P0（若发生） | 授权形同虚设 | 校验在 `Load` 完成后调用；表驱动覆盖 env 覆盖后的 `AIConfig`；ST-13/ST-11 | ST-5..ST-13、启动路径评审 |
| R-4 | 测试误触真实 API 或真实 DB | P0（若发生） | 消耗额度、破坏开发库 | 全部 L1；httptest；禁用 `go test ./...`；测试命令白名单；不读真实 Key | §10.3、AC-15、命令记录 |
| R-5 | `deepseek-flash` 名称授权口径漂移（官方模型清单变化） | P1 | 白名单错误接受/拒绝 | 冻结已接受调用名；真实可用性核验留给 S3-D-107；本任务不访问官方 API 校验 | 报告/任务书评审；S3-D-001、S3-C 记录 |
| R-6 | 范围膨胀（顺手修 openai.go / 重试 / 计数器） | P0（若发生） | 破坏已接受基线，无法追溯 | §9.3 禁止清单；Gate 2 文件白名单；每个 hunk 需评审 | AC-14、diff 评审 |
| R-7 | S3-D-001 行号在实施时漂移 | INFO | 引用失准 | Gate 1 逐条重新核对并在设计文档更新行号 | T-1 复核记录 |
| R-8 | 构造器被旁路（其他生产代码直接写 `llm.Request{`） | P1 | Thinking/白名单保证失效 | AC-1 静态 grep；构造器集中；评审 diff | AC-1、grep 输出 |
| R-9 | 回滚依赖 Git 写操作 | P1 | 违反授权边界 | 备份 + 覆盖式回滚；禁止 reset/checkout | 回滚演练记录、AC-19 |
| R-10 | 错误文案泄漏 Key 或 Key 环境变量名 | P1 | 安全信息泄漏 | 文案只拼接已解析三元组与常量；ST-12 sentinel 断言 | ST-12、代码评审 |

回滚触发条件：任一 MUST 级 FR 无法满足；任一 P0 风险被发现无法在范围内闭合；实施改动超出 §9.4 预算；测试无法离线通过；发现需要修改 §9.3 禁止文件。

回滚步骤：停手 → 用 Gate 2 前备份覆盖被修改文件 → 删除新增文件（路径逐一核对）→ 重新计算 SHA-256 与修改前一致 → 汇报并等待指示。全程禁止 Git 写操作。

---

## 13 待确认问题（Q）

| 编号 | 问题 | 建议默认 | 影响 |
|---|---|---|---|
| Q-1 | 白名单三元组是否确认为 `deepseek` / `deepseek-flash` / `https://api.deepseek.com`（无 /v1；Q-7 修订） | 已确认（用户 m00512：Gate 1 v2 定稿无 /v1） | 决定 FR-04 常量；值已冻结，扩展须新安全审查 |
| Q-2 | AI 显式关闭（`enabled: false`）时是否跳过白名单校验 | 跳过 | 若要求关闭时也校验，会让「关闭 AI 但配置残留」无法启动，收益低 |
| Q-3 | 白名单校验是否只接线在 `cmd/api` 启动路径 | 是 | 若要求进入 `bootstrap`，会影响测试装配与 llmprobe 共享代码，扩大范围 |
| Q-4 | mock Provider 是否豁免白名单 | 豁免 | 不豁免会直接破坏单元/集成测试与当前工作区默认配置 |
| Q-5 | Gate 2 授权语句格式是否采用「批准 S3-D-101 Gate 2」 | 是 | 用于避免「任务书批准 = 实施授权」的误判 |
| Q-6 | `deepseek-flash` 是否作为本阶段唯一授权模型名（不再讨论 `deepseek-v4-pro` 等） | 冻结为本阶段唯一 | 若需变更，属白名单值变更，必须新授权 |

Q 未确认前，本任务书不进入 Gate 1；已确认项由用户回复为准，未回复项按「建议默认」记录但**不视为授权**。

---

## 14 后续边界与停止条件

### 14.1 本任务完成后的边界

- 本任务完成后，仅代表「生产请求参数单一构造 + Thinking 强制 disabled + 白名单启动校验」三项闭合。
- 仍**未**具备生产切真实 Provider 的条件，因为以下 P0/P1 未闭合：CallCounter 接入（P0-1）、重试放大（P0-3）、预算与输入上界（P0-4）、Transport 加固（P1-1）、生产模式全量断言（P1-4）。
- 真实调用仍 NO-GO；额度仍为已用 2 / 200，本任务不得消耗。

### 14.2 必须排在后续的任务（不绑定编号）

1. GuardedClient + CallCounter 接入（含 Reserve 前置于请求、Complete 语义、禁止重试）。
2. 应用层重试移除 / 单次请求保证 + HTTP Transport 加固。
3. 预算闸门、输入 token 上界、额度重标定。
4. 生产模式全量断言、Key 仅 env 强制、计数器路径校验。
5. L2 一次性库集成测试。
6. 真实调用试运行（需单独任务书 + 单独授权 + 预算确认）。
7. S3-E 及之后阶段。

### 14.3 停止条件

满足以下全部条件后必须停止，等待人工审查：

- Gate 3 实施报告交付；
- 所有交付文件 size/行数/SHA-256 已记录；
- 只读复核 Git HEAD、分支、staged、modified、untracked；
- `git diff --check` 退出码 0；
- 确认无真实 API 调用、无计数器 Reserve/Complete、无 DB/Redis/Migration/Seed；
- 确认无 §9.3 禁止文件改动；
- 未获新授权前不进入任何后续任务。

---

## 15 交付清单

| Gate | 交付物 | 说明 |
|---|---|---|
| Gate 0 | `docs/phase6-step5-s3d-101-task.md`（本文件） | 任务书；README 索引 1 行 |
| Gate 1 | `docs/phase6-step5-s3d-101-design.md` | 行号复核、精确 diff 预算、测试矩阵、回滚方案 |
| Gate 2 | 代码与测试（§9.1/§9.2） | 每个文件记录 before/after SHA-256 |
| Gate 3 | `docs/phase6-step5-s3d-101-implementation-report.md` | §10.3 命令输出、ST 结果、AC 对账、残留限制、未解决问题；README 索引追加 2 行 |
| 每轮 | 哈希与 Git 核验记录 | 文件 size/行数/SHA-256；HEAD/分支/status/diff --check |

---

## 16 授权边界与停止声明

1. 制定本任务书本身只读审查源码与已接受报告，未修改任何 Go/Python/Vue 源码、测试、配置、Prompt、Provider 参数、CallCounter。
2. 制定轮次唯一的写操作是：新增本文件；在 `docs/README.md` 索引表末尾追加一行指向本文件。除此之外无写操作。
3. 制定轮次未执行：真实 LLM 调用、`llmprobe`、`Reserve` / `Complete`、MySQL/Redis/Migration/Seed、构建或替换生产可执行文件、任何 Git 写操作。
4. `AIH_CARRIER` 会话级残留仅登记「存在、长度 35」，未读取、未输出、未复制、未转移其值；本任务不处理该残留。
5. 本任务书**不构成**代码实施授权、真实 API 调用授权、生产切换授权、S3-E 进入授权。Gate 1/2/3 均需用户显式语句。
6. 若用户未明确批准 Gate 1，本任务书状态保持 Gate 0，不得自行进入设计与实施。
7. 本任务书不改变 S3-D-001 的 GO/NO-GO 结论：S3-D-001 的 GO 仍只允许制定任务书；本任务书是其中一份，生产切换仍 NO-GO。

---

## 17 附录 A：证据索引

| 编号 | 结论 | 证据位置 |
|---|---|---|
| E-01 | AI 对话 HTTP 入口与限流 | `backend/internal/router/v1_ai.go:14-24` |
| E-02 | Handler 使用认证后 uid | `backend/internal/handler/ai_handler.go:93-105`；`backend/internal/handler/bind.go:42-49` |
| E-03 | JWT 中间件写入 `CtxUID` | `backend/internal/middleware/auth.go:29-83`（`:79`）；`backend/internal/consts/consts.go:35` |
| E-04 | Service 编排入口 | `backend/internal/service/ai_service.go:154-262` |
| E-05 | 生产唯一 Generate 调用点 | `backend/internal/service/ai_service.go:387` |
| E-06 | 生产请求字面量无 Thinking | `backend/internal/service/ai_service.go:378-385` |
| E-07 | 请求类型与 Thinking 语义 | `backend/internal/ai/llm/llm.go:41-60` |
| E-08 | thinking 条件序列化 | `backend/internal/ai/llm/openai.go:127-131` |
| E-09 | thinking 非法值拒绝 | `backend/internal/ai/llm/openai.go:106-113` |
| E-10 | Provider 选择 | `backend/internal/ai/llm/provider.go:11-26` |
| E-11 | 厂商预设（含 deepseek-chat） | `backend/internal/config/config.go:114-121` |
| E-12 | 默认值回落（model 空→预设） | `backend/internal/config/config.go:189-203` |
| E-13 | Key 优先级 | `backend/internal/config/config.go:56-62`、`:131-154` |
| E-14 | 启动密钥检查与 allowNoKey | `backend/internal/config/config.go:180-185`；`backend/cmd/api/main.go:101-108` |
| E-15 | 启动接线位置 | `backend/cmd/api/main.go:27-56` |
| E-16 | AIService 装配 | `backend/internal/bootstrap/app.go:60-62` |
| E-17 | 当前 YAML 配置 | `backend/configs/config.yaml:29-51` |
| E-18 | 部署默认值 | `deploy/docker-compose.yml:78-81` |
| E-19 | 配置文档章节 | `docs/ai.md:38-79` |
| E-20 | README 索引约定 | `docs/README.md:18-45` |
| E-21 | 报告 §13.3 配置建议 | `docs/phase6-step5-s3d-001-preflight-review.md:866-879` |
| E-22 | 报告 §13.6 任务拆分 | `docs/phase6-step5-s3d-001-preflight-review.md:897-907` |
| E-23 | 报告 P0-2 | `docs/phase6-step5-s3d-001-preflight-review.md:918` |
| E-24 | 报告 P0-5 | `docs/phase6-step5-s3d-001-preflight-review.md:921` |
| E-25 | 客户端 Thinking 三态测试 | `backend/internal/ai/llm/thinking_test.go:12`、`:93` |
| E-26 | 探针 disabled 测试 | `backend/cmd/llmprobe/run_test.go:322` |
| E-27 | Service 测试依赖真实 MySQL | `backend/internal/service/ai_service_test.go:22`、`:85` |
| E-28 | 测试库保护（DROP/TRUNCATE） | `backend/internal/model/entity/testdb_test.go:54-181` |
| E-29 | Redis 测试保护（DB15 FLUSHDB） | `backend/internal/service/auth_service_test.go:74-91` |
| E-30 | 已接受真实调用模型名 | `backend/cmd/llmprobe/run.go:43-44` |

---

## 18 附录 B：判定口径

| 判定 | 含义 |
|---|---|
| PASS | 有源码/测试/命令输出等可复核证据，且满足 FR 与 AC 全部条件 |
| FAIL | 有证据表明未满足要求，或存在绕过路径 |
| BLOCKED | 实施/验收因未授权或外部条件无法进行，需用户决策 |
| UNKNOWN | 缺少证据，无法判定；不得用推测替代 |
| L1 PASS | 离线测试通过且无外部依赖，但不等价于 L2/L3 通过 |
| fail-closed | 配置不满足即拒绝启动/拒绝请求，无降级放行 |

Gate 3 的最终结论只能是：PASS（三项闭合，可制定后续任务书）/ PARTIAL（部分闭合，列出未闭合项）/ FAIL（发现 P0 或越界）。不得把 PARTIAL 表述为生产可切换。

---

## 19 结束声明

本任务书是计划文档，不是实施记录。所有源码行号与结论均来自 2026-11-23 的只读核对；实施前必须由 Gate 1 重新核对。任何与本任务书冲突的用户指令，以用户最新明确指令为准，但必须先更新本任务书或说明偏离原因，不得静默偏离。

GATE 0 状态：等待人工评审与 Q-1..Q-6 确认。
