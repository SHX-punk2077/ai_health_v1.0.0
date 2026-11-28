# PHASE 17 遗留代码只读盘点报告

- 阶段：PHASE 17 — Legacy Code Inventory（只读）
- 日期：2026-11-27
- 工作目录：D:\GoLand_workspace\Projects\ai_health
- 执行方式：静态阅读、只读搜索、Git 只读检查；未构建、未运行、未清理、未修改源码
- 本报告唯一新增文件：docs/phase17-legacy-code-inventory-report-2026-11-27.md
- 结论：PASS（只读盘点完成；不代表任何删除/重构已获授权）

## 1. 阶段结论

本阶段按任务书完成全项目只读盘点，覆盖 backend/、frontend/、rag/、deploy/、docs/、根目录源码与配置文件，并对 Git tracked/untracked 边界、路由与依赖注入、前端路由与 API、RAG 端点、测试资产、部署配置和文档现状做了交叉核对。

结论摘要：

| 项目 | 结果 |
| --- | --- |
| 全项目只读盘点 | 完成（静态） |
| 主要入口与调用关系 | 有代码/路由/import 证据；运行时调用未验证 |
| 候选分类 | 3 个高/中置信 SAFE_DELETE；1 个路由重复；多个 LEGACY/INCOMPLETE/UNKNOWN |
| 冻结/未验收保护 | 已单列，未把未验收功能当废弃 |
| 源码/配置/测试改动 | 无 |
| Git 写操作 | 无 |
| 构建/测试/服务运行 | 未执行（NOT VERIFIED） |
| 清理执行 | 未执行，也不构成本阶段授权 |

最关键的静态判断：

1. 真正“全仓无任何引用”的 Go 函数很少。按 213 个 .go 文件的 1,023 个 func/type 声明做词边界引用统计，绝大多数声明至少有 1 处测试或生产引用。
2. 高置信可删除候选只有 3 个：`AIRepo.CreateMessage`、`HealthHandler.SaveProfile`、`AIRepo.NextSequence`。三者均无生产/测试调用，且均有一行的替代路径或已过时注释。
3. 运动字典写接口是明确的 INCOMPLETE，不是废弃：路由已注册，但 `CreateInfo`/`UpdateInfo` 恒返回 10003（接口实现中），对应 `SportInfoReq` 不能删。
4. `POST /sport/recommendations` 与 `POST /sport/recommendation-drafts` 是同一 handler 的兼容重复；前端当前只用前者，但外部调用方未知，不能直接删别名。
5. 文档过时是独立问题，主要集中在 README.md、docs/README.md、docs/ai.md、MEMORY.md 和 docs/business-function-inventory-2026-11-26.md；历史阶段报告应保留，不应按“过时”删除。
6. 工作区有大量 untracked 用户实现和文档，不能把“未 tracked”当废弃，也不能清理。

## 2. Git 基线与工作区保护

执行前（2026-11-27 19:17 左右）记录：

| 项 | 值 |
| --- | --- |
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| HEAD 时间 | 2026-11-22T14:14:45+08:00 |
| tracked 文件 | 180 |
| `git status --short` | 209 行 = 54 modified + 155 untracked |
| `git status --short -uall` | 7,091 行 = 54 modified + 7,037 untracked |
| add/delete/rename | 无 |
| `git diff --check` | 54 条 LF/CRLF warning，0 条 whitespace error |
| 目标报告 | 不存在（19:17 与写入前两次确认） |

说明：

- 本次环境为 danger-full-access，`git status -uall` 没有出现 PHASE 16 时的 `rag/tmpufo_nwon` 权限 warning；因此本阶段使用 7,091/7,037 作为基线，不沿用 7,092。
- 54 个 modified 是既有用户改动；155 个 untracked 中包含前端 sport 模块、frontend/src/types/sport.ts、frontend/src/utils/{health,request-error,sport}.ts、frontend/src/views/sport/*、docs/phase16 报告、go_newcache/、rag/ 等。未逐项判断归属，全部按“用户未提交工作”保护。
- 本阶段未执行 git add、commit、reset、checkout、restore、clean、stash、worktree 等任何写操作；未修改 .gitignore。
- 未清理 go_newcache/、go_newtmp/、go_tmp_r1/、tmp_go_cache/、tmp_go_tmp/、tmp_pip_cache/、tmp_pip_tmp/、backend/.gobuild/、backend/.tmp/ 等目录。

工作区保护结论：VERIFIED（命令输出）；但各 untracked 文件的具体归属为 UNKNOWN，按规则不得清理。

## 3. 目录与代码规模

以下统计排除 .tmp、.gobuild、node_modules、dist、__pycache__、.venv、pip-*、pytest-of 等构建/缓存目录；只统计源码和文档。

| 区域 | 文件数 | 行数 | 字节数 | 说明 |
| --- | ---: | ---: | ---: | --- |
| backend（源码/配置） | 231 | — | 1,572,425 | 不含 .tmp/.gobuild |
| backend Go 全部 | 213 | 43,198 | — | 生产 131 文件 / 20,460 行；测试 82 文件 / 22,738 行 |
| frontend/src TS | 15 | 1,481 | 44,403 | 不含 Vue |
| frontend/src Vue | 17 | 4,084 | 143,790 | 11 views + 4 components + layout 等 |
| frontend 全部 | 62 | — | 286,865 | 含配置/测试脚本 |
| rag/app | 40 py | 4,804 | 172,945 | 生产 Python |
| rag/tests | 18 py | 2,891 | — | 153 个 `def test_` |
| rag/eval | 3 py | 699 | — | 评测脚本 |
| deploy | 4 | 172 | 5,269 | compose/nginx/env example/README |
| docs | 84 md | 29,714 | 1,943,594 | 73 个 phase* + 11 个非 phase |
| ledger | 4 | — | 6,783 | 账本/锚点资料 |
| scripts/ | 0 | 0 | 0 | 不存在顶层 scripts/ |

其他事实：

- backend/cmd 共 11 个生产 Go 文件 / 2,108 行；其中 api、migrate、seed 为构建/运维入口，llmprobe 与三个 verify 工具为独立程序。
- backend/internal 生产层分布见第 4 节；测试 82 个 _test.go、504 个 `func Test`。
- rag 全目录 776 文件 / 70,356,625 B，但包含 .venv、data/indexes、pip 构建缓存、pytest cache、jieba.cache 等，不能把该总量当源码规模。
- backend/.tmp 为禁止使用/清理的历史临时目录，内含旧 api.exe 等二进制；本阶段只记录名称/大小，未执行、未使用。

## 4. 各业务模块实现分布

生产 Go 按目录（131 文件 / 20,460 行）：

| 目录 | 文件 | 行数 | 职责 |
| --- | ---: | ---: | --- |
| cmd | 11 | 2,108 | api、migrate、seed、llmprobe、verify 工具 |
| internal/ai | 14 | 2,812 | LLM Provider、Mock、Guard、callcounter、预算/账本 |
| internal/bootstrap | 3 | 288 | repo → service → handler → router 装配 |
| internal/config | 1 | 478 | 配置读取、环境变量覆盖、校验 |
| internal/consts | 1 | 38 | 常量 |
| internal/dto | 18 | 1,177 | request/response DTO |
| internal/handler | 12 | 1,549 | HTTP handler |
| internal/middleware | 9 | 325 | JWT、权限、限流、CORS、RequestID 等 |
| internal/model | 21 | 686 | entity/表映射 |
| internal/pkg | 7 | 502 | errcode、response、cache、jwt 等 |
| internal/rag | 1 | 281 | Go → Python RAG 客户端 |
| internal/repository | 7 | 2,100 | GORM 仓储 |
| internal/router | 7 | 270 | 路由注册 |
| internal/seed | 2 | 806 | 演示数据 |
| internal/service | 17 | 7,040 | 业务服务 |

业务域分布（静态阅读）：

- 认证/系统：auth、user、role、menu；JWT 身份、权限位、菜单树、用户/角色管理；前端登录页与 DefaultLayout。
- 健康：档案、记录、汇总、趋势；11 个健康指标；前端 ProfileView 与 health API。
- 运动：类型/资料/疾病字典、用户配置、风险分析、建议生成、草稿确认/丢弃、历史/详情；前端 6 个 sport view。
- AI：普通问答、Agent 三核心意图 + CLARIFY 澄清、个人健康逐次授权、运动建议草稿、RAG 检索/引用/无证据、预算计数；前端 ChatView。
- RAG：Python 解析/切块/索引/向量/BM25/混合/重排；Go 导入、索引版本、检索校验；deploy 尚无 RAG 服务。
- 基础设施：config、bootstrap、middleware、repository、migrations、Dockerfile、compose、nginx。

## 5. SAFE_DELETE_CANDIDATE 清单

仅列高/中置信、且当前有直接证据的项。删除本身未获授权，以下只是建议。

### 5.1 `AIRepo.CreateMessage`

| 项 | 内容 |
| --- | --- |
| 位置 | backend/internal/repository/ai_repo.go:70-72 |
| 符号 | `func (r *AIRepo) CreateMessage(ctx context.Context, m *entity.AIMessage) error` |
| 用途 | 直接 `r.db.WithContext(ctx).Create(m)` 写入一条 AI 消息 |
| 调用证据 | 全仓词边界引用仅 1 次（声明本身）；生产与测试均无调用 |
| 隐式依赖 | 无；未被接口、反射、JSON、迁移或脚本引用 |
| 删除影响 | 无业务行为变化；需删除该方法并重新编译 |
| 分类依据 | 已被同文件 `AppendMessage`（:76-92）与 `AppendTurn`（:97-130）的事务写入替代；后者有生产调用（backend/internal/service/ai_service.go:684） |
| 置信度 | 高 |

### 5.2 `HealthHandler.SaveProfile`

| 项 | 内容 |
| --- | --- |
| 位置 | backend/internal/handler/health_handler.go:85-86 |
| 符号 | `func (h *HealthHandler) SaveProfile(c *gin.Context) { h.UpdateProfile(c) }` |
| 用途 | 兼容旧方法名，转调 `UpdateProfile` |
| 调用证据 | 全仓引用仅 2 次（注释 + 声明）；路由表无 `SaveProfile`，无其他调用 |
| 隐式依赖 | Gin 路由使用方法值注册；未发现反射/动态查找；当前路由只注册 `UpdateProfile` |
| 删除影响 | 无当前 API 变化；若外部代码直接调用该方法会编译失败（该包为 internal，外部不可导入） |
| 分类依据 | 注释自述“兼容旧方法名”，但没有任何路由或调用方使用；`PUT /health/profile` 已由 `UpdateProfile` 承担 |
| 置信度 | 高 |

### 5.3 `AIRepo.NextSequence`

| 项 | 内容 |
| --- | --- |
| 位置 | backend/internal/repository/ai_repo.go:60-68 |
| 符号 | `func (r *AIRepo) NextSequence(ctx context.Context, cid uint64) (uint32, error)` |
| 用途 | 只读预估下一条消息序号（MAX+1） |
| 调用证据 | 全仓引用仅 2 次（注释 + 声明）；无生产/测试调用 |
| 隐式依赖 | 无；未被接口或脚本引用 |
| 删除影响 | 无当前行为变化；需确认没有后续管理端/诊断工具计划使用 |
| 分类依据 | 无调用；注释 :60-61 称“写入请使用 AppendMessage”，但生产实际使用 `AppendTurn`（ai_service.go:684），注释已过时；保留它会继续误导读者 |
| 置信度 | 中高 |

不列入 SAFE_DELETE 的近邻项：

- `AIRepo.AppendMessage`（:76-92）虽无生产调用，但被两个测试文件引用，且是并发/事务测试的受测 API；不能仅凭“生产无调用”删除。见第 6 节。
- `SportInfoReq`、`DiseaseDetail` 虽无引用，但分别对应未实现的字典写接口和疾病详情能力；见第 8 节。
- `fmtNumber`、`diseaseRiskLabel` 无引用，但只是小型展示工具，删除收益低、未来 UI 可能使用；见第 7 节。

## 6. DUPLICATE_CANDIDATE 清单

### 6.1 运动建议两个 POST 路由指向同一 handler

| 项 | 内容 |
| --- | --- |
| 位置 | backend/internal/router/v1_sport.go:20-21 |
| 证据 | `g.POST("/recommendations", h.GenerateRecommendation)` 与 `g.POST("/recommendation-drafts", h.GenerateRecommendation)` 完全相同 |
| 当前前端 | frontend/src/api/sport.ts:44-45 只调用 `POST /sport/recommendations`；frontend/src/views/sport/SportAdviceView.vue:84 使用 `createRecommendation` |
| 草稿路径 | 前端只用 `GET /sport/recommendation-drafts/:id`、`/confirm`、`/discard`（frontend/src/api/sport.ts:48-67），没有 POST 创建草稿的调用 |
| 历史结论 | docs/phase9-project-business-gaps-and-graduation-delivery-audit-report-2026-11-26.md:250 已记录“两个路由指向同一 handler，属于兼容性重复暴露，建议后续只保留一个语义入口” |
| 删除影响 | 外部调用方未知；删 `/recommendation-drafts` 可能破坏旧客户端；删 `/recommendations` 会破坏当前前端 |
| 分类 | DUPLICATE_CANDIDATE（兼容重复，暂不删） |
| 建议 | 先标记 deprecated、记录调用方、迁移后再合并；本阶段不修改路由 |

### 6.2 `AppendMessage` 与 `AppendTurn` 的事务写入重复

| 项 | 内容 |
| --- | --- |
| 位置 | backend/internal/repository/ai_repo.go:76-92（AppendMessage）与 :97-130（AppendTurn） |
| 证据 | 两者都执行“锁会话行 → MAX(sequence_no)+1 → 插入”；`AppendTurn` 还负责一轮 user+assistant 的原子写入 |
| 调用 | 生产只用 `AppendTurn`（backend/internal/service/ai_service.go:684）；`AppendMessage` 仅被 backend/internal/repository/ai_repo_test.go:178 与 backend/internal/model/entity/message_concurrency_test.go:34 引用 |
| 删除影响 | 直接删除会使两个测试无法编译，也会移除单条消息写入的测试夹具 |
| 分类 | DUPLICATE_CANDIDATE（低优先级，测试专用） |
| 建议 | 若后续统一事务写入，先迁移测试到 `AppendTurn` 或专用测试 helper，再删除；本阶段不动 |

## 7. LEGACY_REVIEW 清单

以下均为“有历史/兼容/测试/未来用途，当前不能证明可删”的项。

| 项 | 位置 | 用途/保留理由 | 调用证据 | 结论 |
| --- | --- | --- | --- | --- |
| `GET /auth/profile` | backend/internal/router/v1_auth.go:20 | 旧前端兼容别名，等价 `/auth/me`；前端仍在使用 | frontend/src/api/auth.ts:29-30 调 `/auth/profile` | 保留；不能删 |
| `GET /health/trend` | backend/internal/router/v1_health.go:25-26 | 旧路径别名，避免已接入调用方 404 | 路由注册；当前前端使用 `/health/trends` 为主 | 保留；外部调用未知 |
| `AIH_LLM_API_KEY` 回退 | backend/internal/config/config.go:58-59；configs/config.yaml:41 | 旧密钥变量兼容，读取时告警 | 配置读取链；docs/ai.md 有说明 | 保留至弃用窗口结束 |
| `ChatReq.Content` | backend/internal/dto/request/ai.go:20 | 兼容旧调用方字段；`Message` 为任务书约定名（:16 注释） | DTO 定义；测试/旧客户端可能使用 | 保留 |
| `AIRepo.CloseConversation` | backend/internal/repository/ai_repo.go:47-52 | 关闭/恢复会话，带 user_id 防越权 | 仅测试调用（ai_repo_test.go:41/:47） | 保留；可能是未来会话管理 |
| `AIRepo.AppendMessage` | backend/internal/repository/ai_repo.go:76-92 | 单条消息事务写入/并发测试夹具 | 仅测试引用 | 保留；见 6.2 |
| `HealthMetricNames` | backend/internal/repository/health_repo.go:55-62 | 返回受支持指标名，注释称供服务层校验/文档 | 生产无调用，仅声明 | 保留；注释与调用现状有差异 |
| `WithClock`、`Entries`、`AcceptRestore` | backend/internal/ai/callcounter/counter.go:188-189、263-264、446-448 | 计数器测试时钟、账本读取、人工恢复入口 | 生产无调用；测试/运维语义 | 保留；属预算治理工具 |
| `IsCode` | backend/internal/rag/client.go:52-53 | RAG 错误码判断 helper | 生产无调用；测试使用 | 保留 |
| `GetDocumentByID`、`ListDocuments`、`SoftDeleteDocument`、`GetChunksByDocumentVersion`、`GetChunk`、`ListCurrentChunksByScope`、`ListIndexVersions` | backend/internal/repository/knowledge_repo.go:84、149、192、234、244、259、392 | 知识文档/切片/索引版本查询、软删、诊断；部分有同文件内部调用 | 生产入口未直接调用；测试或内部 helper 使用 | 保留；不得按“无路由”删除 |
| `ListByRoleIDs`、`SetEnabled` | backend/internal/repository/menu_repo.go:43、153 | 角色菜单查询、菜单启用状态 | 生产无调用；声明/测试 | 保留；权限管理后续可能使用 |
| `GetInfo` | backend/internal/repository/sport_repo.go:71 | 单条运动资料查询 | 生产无调用 | 保留；字典详情能力未完成 |
| `fmtNumber` | frontend/src/utils/format.ts:11-14 | 数字+单位展示工具 | 全前端无引用 | 低置信保留；可后续清理 |
| `diseaseRiskLabel` | frontend/src/utils/sport.ts:200-202 | 疾病风险标签包装 | 全前端无引用 | 低置信保留；可能用于疾病详情 |

说明：`WithClock`、`Entries`、`AcceptRestore` 位于 AI 预算/账本模块，属于 FROZEN_AI_NON_CORE 的保护范围；即使生产无调用，也不在本阶段提删除。

## 8. ACTIVE / INCOMPLETE 保护清单

### 8.1 ACTIVE（当前实现/入口存在，禁止当废弃）

| 模块 | 关键证据 | 状态 |
| --- | --- | --- |
| 认证/权限 | backend/internal/router/v1_auth.go:10-22；middleware JWT/权限；前端 LoginView/DefaultLayout | ACTIVE |
| 健康档案/记录/汇总/趋势 | backend/internal/router/v1_health.go:10-27；health handler/service/repo；ProfileView | ACTIVE（运行时未验证） |
| 运动配置/风险/建议/草稿 | backend/internal/router/v1_sport.go:12-29；sport handler/service/repo；6 个前端 view | ACTIVE（运行时未验证） |
| AI 问答/Agent | backend/internal/router/v1_ai.go；service/ai_service.go；service/ai_agent_service.go；ChatView | ACTIVE（真实 LLM 未验证） |
| RAG 检索/引用/无证据 | backend/internal/service/knowledge_retrieval_service.go；internal/rag/client.go；Python rag/app | ACTIVE（Python 未启动） |
| 预算/账本 | backend/internal/ai/callcounter/*；bootstrap.New 中 GuardedClient | ACTIVE（真实调用未验证） |
| Docker/Compose | backend/Dockerfile；deploy/docker-compose.yml；frontend/Dockerfile | ACTIVE（未构建） |

### 8.2 INCOMPLETE（未完成/未接线，不得删除）

| 项 | 位置 | 证据 | 影响/处理 |
| --- | --- | --- | --- |
| 运动字典写接口 | backend/internal/router/v1_sport.go:27-28 | `CreateInfo`/`UpdateInfo` 在 backend/internal/handler/sport_handler.go:182-189 恒返回 `ErrNotImpl`（10003）；handler 注释 :15 明确“管理端字典写接口仍未实现” | 路由存在但功能未实现；保留 `SportInfoReq`（backend/internal/dto/request/sport.go:5-16） |
| 疾病详情 DTO | backend/internal/dto/response/sport.go:14-17 | `DiseaseDetail` 无构造/返回；当前只有列表接口 | 可能是疾病详情能力预留；分类 INCOMPLETE/UNKNOWN，不删 |
| AI 会话历史前端 | frontend/src/api/ai.ts:83-97 | `listConversations/createConversation/listMessages` 均无调用；ChatView 只用 `agentChat`（ChatView.vue:62） | 后端有会话接口，前端无历史 UI；属未完成功能，不删 |
| RAG 部署 | deploy/docker-compose.yml:60-88；backend/configs/config.yaml:56 | compose 只有 mysql/redis/migrate/api/web，无 rag；backend 默认 `rag.base_url=http://127.0.0.1:18082` | RAG 运行依赖宿主/外部 sidecar；部署缺口，不是死代码 |
| Swagger | Makefile:44-45；docs/README.md:60 | `swag` 目标存在；backend/internal/router 无 `/swagger` 路由 | 文档与实现未接线；保留生成目标 |
| SSE 预留 | deploy/nginx.conf:25-28 | 注释“SSE（AI 流式回答）”并关闭 buffering；后端未发现 SSE 路由 | 预留配置；不要当死配置删除 |
| 前端构建可复现性 | frontend/Dockerfile:3-4 | 只 `COPY package.json`，未复制 package-lock.json；锁文件存在（70,650 B） | 构建一致性风险，不是废弃代码 |
| 会话关闭/恢复 | backend/internal/repository/ai_repo.go:47-52 | `CloseConversation` 仅测试调用；无对应 HTTP 入口 | 未完成管理能力；保留 |

## 9. FROZEN_AI_NON_CORE 清单

以下为非核心 AI 支撑/验收工具，按任务书冻结，不得列为可删除、不得变相解冻：

| 项 | 位置/证据 | 冻结理由 |
| --- | --- | --- |
| llmprobe | backend/cmd/llmprobe（main.go、run.go、transport.go、run_test.go） | 真实 LLM 调用安全探针；docs/phase6* 多处引用；untracked，但属于验证资产 |
| S3-C-002 验证器 | backend/cmd/s3c002verify、backend/cmd/s3c002verifyrun | 预算/账本/调用计数离线与执行验证工具 |
| S3-F-002 验证器 | backend/cmd/s3f002verify | 预算冻结约束验证工具 |
| 历史 AI 测试 harness | backend/.tmp/before_run.go、before_run_test.go | 历史 AI 验收脚本；位于禁止使用/清理的 .tmp |
| AI 预算/账本模块 | backend/internal/ai/callcounter/* | 属核心预算治理，不是“非核心”；仅其测试/恢复入口按冻结保护 |
| 历史 AI 报告 | docs/phase6-*、docs/phase15-*、docs/phase16-* | 证据快照，保留；不作为当前实现说明 |

边界：上述工具均为 untracked 或位于临时目录，本阶段没有读取其敏感内容、没有执行、没有清理；未来若需删除/迁移，必须单独授权并先核对 docs 引用与验收证据。

## 10. UNKNOWN 清单

| 项 | 未知点 | 当前处理 |
| --- | --- | --- |
| 路由别名的外部调用方 | `/sport/recommendation-drafts`、`/auth/profile`、`/health/trend` 是否有仓库外客户端 | 不删；标 LEGACY/DUPLICATE |
| `DiseaseDetail` / `SportInfoReq` 的后续计划 | 是否为未完成功能预留，还是历史残留 | 保留；标 INCOMPLETE/UNKNOWN |
| 会话历史 API | 是否计划接前端，还是仅保留后端能力 | 保留；标 INCOMPLETE |
| 测试专用仓储方法 | `CloseConversation`、`AppendMessage`、`HealthMetricNames` 等是否有未来管理/诊断用途 | 保留；标 LEGACY_REVIEW |
| 前端未用工具 | `fmtNumber`、`diseaseRiskLabel` 是否计划在后续 UI 使用 | 保留；低置信 |
| untracked 文件归属 | 155 个 untracked 中哪些是用户未提交工作、哪些是历史产物 | 全部保护；不清理 |
| 运行时行为 | 路由、构建、测试、RAG、Docker、前端是否实际通过 | NOT VERIFIED；本阶段未运行 |
| docs 的使用方式 | 后续 Agent 是否会默认读取 phase* 历史报告 | 建议用 AI-CODE-MAP 约束；当前无强制机制 |

## 11. 动态调用 / 隐式依赖检查

已检查的隐式入口：

1. 路由注册：backend/internal/router/router.go:20-56 手工调用 `registerAuth/registerSystem/registerHealth/registerSport/registerAI`，没有反射、插件或动态扫描。
2. 依赖注入：backend/internal/bootstrap/app.go:44-107 手工构造 repo → service → handler → router；`h.KnowledgeRetrieval` 在 `handler.New` 之后单独赋值（:105），生产路径非 nil。
3. 接口实现：handler 的 `retrievalService`（backend/internal/handler/knowledge_retrieval_internal_handler.go:18-20）、service 的 risk/LLM 接口等通过构造函数注入；没有运行期注册表。
4. 前端路由：frontend/src/router/index.ts:4-78 为静态数组 + 懒加载 import；11 个 view 全部注册；未发现动态组件解析。
5. JSON 序列化：DTO 使用 struct tag；未发现反射式字段映射（应用代码 reflect 仅出现在测试：backend/internal/seed/seed_test.go、backend/internal/model/entity/model_contract_test.go）。
6. 构建/部署引用：Makefile 只引用 cmd/api、cmd/seed、cmd/migrate；Dockerfile 只构建 cmd/api；llmprobe/verify 不被镜像构建引用，但被 docs 引用。
7. 迁移/Seed：backend/migrations/*.sql、backend/cmd/migrate、backend/cmd/seed；不在 api 运行期自动执行（生产禁 AutoMigrate）。
8. 嵌入/插件/init：扫描 backend 的 `//go:embed`、`plugin.`、`func init(`、`template.Parse`、`embed.FS` 均无命中；没有隐式初始化入口。

结论：VERIFIED（静态）；运行期实际调用仍为 NOT VERIFIED。

## 12. Codex/AI 阅读成本分析

当前默认阅读面过大：

- docs 84 个 md / 29,714 行 / 1,943,594 B；其中 73 个 phase* 历史报告，当前事实文档约 7 份。
- Go 43,198 行；前端 5,565 行（TS+Vue）；RAG 生产 4,804 行。
- 若让 Agent 默认读全部 docs，会把大量历史快照、已过时结论和重复验收记录带入上下文，既浪费 token，也容易把历史 PASS 当当前 PASS。
- 本报告不把行数换算成 token（未实测）；只按文件/行数量级说明阅读成本。

建议分层：

| 层级 | 内容 | 适用 |
| --- | --- | --- |
| T0 必读 | AGENTS.md、README.md、docs/architecture.md、当前阶段 Prompt | 所有任务 |
| T1 任务必读 | 对应业务的 router/handler/service/repository；前端对应 view/api；deploy 相关文件 | 按任务选 5-15 个文件 |
| T2 参考 | docs/api.md、docs/database.md、docs/ai.md、docs/health-privacy.md、docs/seed.md | 接口/数据/AI/隐私任务 |
| T3 历史 | docs/phase*.md、docs/business-function-inventory-2026-11-26.md | 只在追溯决策/证据时读 |
| T4 禁止默认 | backend/.tmp、go_*、rag/data、.venv、node_modules、dist、旧二进制 | 不读、不清理 |

关键提示：README.md:170-172、docs/ai.md:254、docs/README.md:11 仍有过时事实；在修订前，Agent 不应把这几处当当前状态。

## 13. AI-CODE-MAP 建议结构

本阶段不创建 docs/AI-CODE-MAP.md；建议未来单独授权后新增，结构如下：

1. 30 秒总览：项目是什么、三核心 AI 意图、冻结约束、当前阶段状态。
2. 启动链：backend/cmd/api/main.go → config.Load → bootstrap.NewDB/NewRedis → bootstrap.New → router.New。
3. 请求地图：按 auth/system/health/sport/AI/RAG 分别列 router 文件 → handler → service → repository。
4. 数据地图：migrations 000001–000006、19 张应用表、entity 对应、禁止 AutoMigrate。
5. AI/RAG 地图：普通问答/Agent、个人健康授权、RAG 检索/引用/无证据、预算 GuardedClient。
6. 前端地图：frontend/src/router/index.ts → 11 个 view → api/*.ts → 后端路径。
7. 构建/部署地图：backend/Dockerfile、frontend/Dockerfile、deploy/docker-compose.yml、deploy/nginx.conf。
8. 测试地图：Go _test.go、rag/tests、frontend/scripts 三个 TS 脚本；标明哪些需要 DB/Redis/真实 LLM。
9. 文档地图：当前事实文档 vs 历史 phase 报告；旧结论只作证据。
10. 禁改/冻结区：PHASE 14 授权语义、PHASE 8E、.tmp、go_*、缓存、未提交工作。
11. 常用检索：按符号/路由/表名定位文件的 grep 示例。

维护原则：地图只做索引，不复制大段代码；所有路径写相对仓库根目录；每季度或阶段结束后校准一次。

## 14. 建议清理顺序与风险

本阶段不执行任何清理。建议顺序（每一步都需单独授权）：

| 顺序 | 动作 | 前置条件 | 风险 |
| --- | --- | --- | --- |
| P0 | 保持现状，先修订文档事实 | 文档修订授权 | 低；不碰代码 |
| P1 | 删除 3 个高置信死方法 | Go 构建/测试授权；确认无外部引用 | 低；需重新编译 |
| P2 | 处理 `AppendMessage` 测试专用重复 | 迁移两个测试；确认无未来用途 | 中；测试需改 |
| P3 | 合并运动建议重复路由 | 外部调用方调查；deprecation 窗口 | 中高；可能破坏旧客户端 |
| P4 | 完成/接线 INCOMPLETE 功能 | 产品确认；独立阶段 | 不是清理，不能混入 |
| P5 | 建 AI-CODE-MAP、整理 docs 索引 | 文档授权 | 低；不改历史报告 |

风险说明：

- 任何删除都必须先区分 tracked/untracked；untracked 用户实现不能当垃圾。
- 路由别名删除的兼容风险最高；当前没有外部调用方证据。
- 仓储方法删除可能影响测试夹具或未来管理端；测试引用不是“死代码”。
- 文档“过时”不等于可删；历史报告是阶段证据，应保留并标注快照日期。
- 本阶段未运行构建/测试，因此“删除后仍可编译”是 NOT VERIFIED，不能写在报告里当已证事实。

## 15. 不应删除的关键文件/功能

至少包括：

- backend/migrations/000001–000006、cmd/migrate、cmd/seed；生产 schema 与演示数据。
- 认证/权限：JWT、middleware、auth/user/role/menu、登录页与布局。
- 健康：profile、records、summary、trends、11 指标、ProfileView。
- 运动：类型/资料/疾病字典、配置、风险分析、建议生成、草稿确认/丢弃、历史/详情、6 个前端 view。
- AI：三核心意图 + CLARIFY、DeepSeek Provider/Mock、个人健康逐次授权、运动建议确认后保存、RAG 引用/无证据、预算 GuardedClient。
- RAG：Go 客户端、Python sidecar、索引版本、检索校验；虽然未部署，但不是废弃。
- 部署：backend/Dockerfile、frontend/Dockerfile、deploy/docker-compose.yml、deploy/nginx.conf、deploy/.env.example（不读取内容）。
- 工具：backend/cmd/llmprobe、s3c002verify、s3c002verifyrun、s3f002verify（冻结）。
- 文档：docs/phase* 历史证据、docs/api.md、docs/database.md、docs/ai.md、docs/health-privacy.md、docs/seed.md、docs/architecture.md。
- 工作区：54 个 modified、155 个 untracked（含用户 sport 前端/文档）；不得 reset/clean/stash。
- 缓存/临时：go_newcache/、go_newtmp/、go_tmp_r1/、tmp_go_*、backend/.gobuild/、backend/.tmp/；不得清理。

## 16. Git 前后对比

### 16.1 执行前

| 项 | 值 |
| --- | --- |
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| `git status --short` | 209 行（54 modified + 155 untracked） |
| `git status --short -uall` | 7,091 行（54 modified + 7,037 untracked） |
| 目标报告 | 不存在 |

### 16.2 执行后

| 项 | 值 |
| --- | --- |
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| `git status --short` | 210 行（54 modified + 156 untracked） |
| `git status --short -uall` | 7,092 行（54 modified + 7,038 untracked） |
| 新增文件 | docs/phase17-legacy-code-inventory-report-2026-11-27.md（仅此一个） |
| 源码/配置/测试改动 | 无 |
| Git 写操作 | 无 |

实测差异仅为报告文件带来的 1 个 untracked 项；不改变 HEAD，不影响既有 54 个 modified 和 155 个 untracked。-uall 中报告文件命中 1 次。

## 17. 执行边界与未验证事项

### 17.1 已执行（只读）

- 读取项目源码、配置、Dockerfile、compose、nginx、Makefile、docs、rag 源码与测试文件。
- 使用 Glob/Grep/Read 做声明、路由、import、调用关系与文档事实核对。
- 使用 `git rev-parse`、`git status --short`、`git status --short -uall`、`git diff --check` 做只读基线。
- 仅新增本报告。

### 17.2 未执行

- 未运行 `go build`、`go test`、`go vet`、`go version`、`go mod download/verify`。
- 未运行 Docker build/run/create/exec/pull/compose；未启动/停止任何容器；未改动 Docker/WSL/Windows/网络/安全策略。
- 未启动 MySQL/Redis/DeepSeek/RAG/后端/前端/Playwright；未执行 SQL/Migration/DDL/DML/Seed。
- 未执行前端 `npm run build`、type-check 或测试脚本。
- 未执行 Git add/commit/reset/checkout/restore/clean/stash/worktree。
- 未读取 .env、密码、JWT Secret、API Key、证书私钥等敏感内容；未输出敏感配置。
- 未删除/移动/覆盖任何既有文件；未清理缓存、镜像、卷、容器或临时目录。

### 17.3 未验证（NOT VERIFIED）

- 删除 3 个候选后能否编译/测试通过（未运行 Go）。
- 路由别名是否有仓库外调用方（无外部调用数据）。
- 前端构建、路由运行、组件交互（未运行）。
- RAG sidecar、索引、检索、引用展示（未启动 Python/未连 DB）。
- Docker/Compose 部署、镜像构建、容器健康检查（未运行）。
- 文档全部 84 份的逐行准确性（只抽样核对关键事实）。
- 运行时性能、并发、数据隔离（本阶段不做运行时验收）。

### 17.4 与历史阶段边界

- PHASE 8E 仍为 BLOCKED；本阶段未重试、未恢复。
- PHASE 13 Docker 运行时结论不因本阶段改变。
- PHASE 14 运动授权实现、PHASE 15/16 RAG 结论均未修改。
- 本阶段 PASS 仅表示只读盘点完成，不表示可以清理、重构、构建或部署。
- 后续清理必须另行批准具体文件/范围，并按 P0–P5 顺序执行。
