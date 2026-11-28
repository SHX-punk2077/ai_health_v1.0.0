# PHASE 14 — SPORT-DIRECT-CONSENT-GAP 验收报告

- 阶段：PHASE 14 — SPORT-DIRECT-CONSENT-GAP（运动推荐直接接口个人健康数据授权一致性修复）
- 执行日期：2026-11-27
- 仓库：D:\GoLand_workspace\Projects\ai_health
- 基线：main / ef7859d655683f63aad939193440bad2ac6e6aa4
- 结论：**CONDITIONAL PASS**（实现与静态/单元验证完成；MySQL/Redis 集成测试与前端生产构建因环境限制未验证）

> 本报告不包含任何密码、DSN、JWT Secret、API Key、证书或原始健康数据。测试只使用 fake/计数替身与隔离数据。

---

## 1. 实施前现状

### 1.1 直接运动推荐 API（修复前）

| 项 | 事实 |
|---|---|
| 路由 | backend/internal/router/v1_sport.go:20-21，POST /api/v1/sport/recommendations 与 POST /api/v1/sport/recommendation-drafts 均指向 SportHandler.GenerateRecommendation |
| Handler | backend/internal/handler/sport_handler.go:96-112：bindJSON → ProtectedField() 拒绝客户端自带归属字段 → h.svc.GenerateRecommendation(currentUID(c), req) |
| 请求 DTO | backend/internal/dto/request/sport.go:38-48，修复前只有 SymptomFlags *[]string 与 7 个 json.RawMessage 保护字段（ID/UserID/UserIDSnake/GeneratedAt/GeneratedSnake/RiskLevel/HealthSnapshot），**没有任何授权字段** |
| Service | backend/internal/service/sport_advice.go:55-117，修复前直接 normalizeAdviceSymptomFlags → s.risk.Analyze(ctx, uid, SportRiskInput{...})，**在读取健康数据之前没有授权判断** |
| 健康数据读取点 | backend/internal/service/sport_risk.go:168-305 Analyze：:176 sportRepo.GetUserConfig、:180 healthRepo.GetSportRiskProfile(ctx, uid)、:184 LatestMeasuredAt(ctx, uid)、:188 ListSportRiskRecords(ctx, uid, windowStart, windowEnd, 500)（90 天窗口） |
| 响应 DTO | backend/internal/dto/response/sport.go:73-94，修复前无 consent 相关字段 |
| 前端 | frontend/src/views/sport/SportAdviceView.vue:62-114 直接 createRecommendation(...)，无授权交互；frontend/src/api/sport.ts:44-46 直接 POST |

结论：**修复前直接 API 会无条件读取当前用户运动配置、健康档案与近 90 天健康记录，GAP 成立。**

### 1.2 Agent 运动推荐入口（修复前，作为对照基线）

backend/internal/service/ai_agent_service.go:142-159：

- :145 固定 DataCategories 文案；
- :146-149 if !req.HealthDataConsent { out.ConsentRequired = true; return ... } —— 先授权、后读取；
- :154 调用 s.sport.GenerateRecommendation(ctx, uid, request.SportRecommendationCreateReq{SymptomFlags: symptoms}) —— **未向 SportService 传递授权语义**，依赖 Agent 层已拦截。

即两条入口对"本次授权"的执行位置不一致：Agent 在 Service 之前拦截，直接 API 完全没有拦截。

---

## 2. Agent 与直接 API 授权链路对比

| 对比项 | Agent 入口（修复前） | 直接 API（修复前） | 修复后 |
|---|---|---|---|
| 授权字段 | AgentChatReq.HealthDataConsent | 无 | 新增 SportRecommendationCreateReq.HealthDataConsent |
| 授权检查位置 | ai_agent_service.go:146-149，读取前 | 无 | sport_advice.go:72-84，任何配置/档案/记录读取之前 |
| 授权未给出时 | 返回 consentRequired + 类别 | 照常读取并生成 | 返回 consentRequired + 固定类别，零仓储读取、零 Analyze |
| 向 SportService 传递授权 | 否（Service 不校验） | — | 是（HealthDataConsent: true） |
| 数据类别来源 | Agent 固定文案 | 无 | Service 固定常量 sportAdviceConsentCategories（3 类） |
| 复用上一次授权 | 不适用 | 不适用 | 不可能：授权是每请求 body 字段，服务端无会话级授权状态 |
| 身份来源 | JWT（uid 参数） | JWT（currentUID(c)） | 不变，仍只信任 JWT 上下文 |

问题归属：GAP 位于 **直接 API 的 Service 入口**，不是 Agent 入口。修复选择在 SportService.GenerateRecommendation 内做授权闸门，使两条入口共享同一安全语义，而 Agent 侧继续保留原有的"先说明再授权"交互。

---

## 3. 实际修改文件清单

共 11 个文件：10 个修改、1 个新增。注意：仓库工作区在本次阶段前已大面积 dirty/untracked（见 §9），其中 10 个既有文件里，3 个 tracked 文件编辑前已 modified、7 个编辑前已 untracked，仅新增测试文件使 untracked 计数 +1；因此 Git diff 无法隔离本阶段单文件行数；本阶段变更以本节描述为准。

| # | 文件 | 类型 | 变更 |
|---|---|---|---|
| 1 | backend/internal/dto/request/sport.go | 修改 | :41-43 新增 HealthDataConsent bool（json:"healthDataConsent"），注释说明缺失/false 时不读取运动配置、健康档案、健康记录 |
| 2 | backend/internal/dto/response/sport.go | 修改 | :88-96 新增 ConsentRequired bool（json:"consentRequired,omitempty"）与 DataCategories []string（json:"dataCategories,omitempty"）；gofmt 对齐与文件末尾换行随之调整 |
| 3 | backend/internal/service/sport_service.go | 修改 | :21-36 risk 字段类型改为新接口 sportRiskAnalyzer（:27-33，单方法 Analyze(context.Context, uint64, SportRiskInput) (*SportAnalysis, error)），构造函数参数同步；*SportRiskService 自动满足 |
| 4 | backend/internal/service/sport_advice.go | 修改 | :49-55 新增固定类别常量；:57-63 注释更新；:64-84 在 uid/risk 检查之后、症状归一化与 Analyze 之前加入授权闸门；未授权返回空计划/空告警/空症状、ConsentRequired=true、类别副本、Saved=false、UTC 时间戳 |
| 5 | backend/internal/service/ai_agent_service.go | 修改 | :156 Agent 调用补 HealthDataConsent: true（Agent 已在 :146-149 先行拦截未授权） |
| 6 | backend/internal/service/sport_advice_service_test.go | 修改 | 16 处 GenerateRecommendation 调用补 HealthDataConsent: true（含 uid=0 用例，uid 检查在前，语义不变） |
| 7 | backend/internal/router/sport_advice_http_test.go | 修改 | 9 处生成请求体补 "healthDataConsent": true（含症状、保护字段、非法症状用例）；未登录/坏 token 用例不变 |
| 8 | backend/internal/service/sport_advice_consent_test.go | **新增** | 196 行，8 个授权边界测试 + 计数替身 countingSportRisk / fakeAgentSport |
| 9 | backend/internal/service/ai_agent_service_test.go | 修改 | :59-62 给 fakeAgentAI 补 ChatWithContext 方法。**原因**：该 fake 原本缺少 agentAI 接口要求的方法，service 测试包在本次修改前就无法编译（既有缺陷，非本阶段引入）；不补则任何 service 测试都无法运行。属测试文件的最小修复 |
| 10 | frontend/src/types/sport.ts | 修改 | SportRecommendation 增加 consentRequired?: boolean、dataCategories?: string[]；SportRecommendationCreatePayload 增加 healthDataConsent?: boolean |
| 11 | frontend/src/views/sport/SportAdviceView.vue | 修改 | :45-48 新增授权状态；:62-126 两阶段请求与同意/拒绝；:255 提示；:259-274 授权卡片；样式补 .consent-list；页头说明改为"获得你本次明确授权后…" |

未修改：Handler、Router、Repository、SportRiskService 本体、数据库 Schema、Migration、Dockerfile、.dockerignore、任何配置文件。

---

## 4. 授权行为变化

### 4.1 直接 API

POST /api/v1/sport/recommendations（以及同一 handler 的 /recommendation-drafts）：

1. 请求不带 healthDataConsent 或为 false → 立即返回：

    {
      "consentRequired": true,
      "dataCategories": ["运动配置（目标、经验、每周频率、单次时长）", "健康档案（身高、体重）", "近 90 天健康记录中的运动风险相关指标"],
      "saved": false,
      "plan": [],
      "warnings": [],
      "symptomFlags": [],
      "generatedAt": "..."
    }

   该分支不调用 normalizeAdviceSymptomFlags、不调用 risk.Analyze、不调用任何 Repository、不落库；甚至连症状白名单校验都不执行（授权闸门之后才校验）。

2. 请求带 "healthDataConsent": true → 走原逻辑：症状白名单 → Analyze（读取配置/档案/记录）→ 计划 → 仅 low 风险且无需就医时生成 Draft。

3. 每次请求独立判断，服务端不保存"已授权"状态；上一请求的 true 不影响下一请求。

4. uid == 0 仍在授权检查之前返回 401（errcode.ErrUnauthorized）。

### 4.2 Agent

- 未授权：Agent 层 :146-149 仍然先返回 consentRequired，不调用 SportService。
- 已授权：Agent 调用 SportService 时显式传 HealthDataConsent: true，使下层闸门放行；行为与修复前一致，但安全前提显式化，不再依赖"上层一定拦过"的隐含约定。

### 4.3 前端

- 首次点击"生成运动建议"先发不带授权的请求；
- 服务端返回 consentRequired → 展示 3 类数据与"仅本次有效"说明，主按钮"同意并生成"、次按钮"暂不授权"；
- 同意 → 带 healthDataConsent: true 与相同症状重发；
- 拒绝 → 仅本地提示"未授权，本次没有读取健康数据，也没有生成或保存建议"，不发第二次请求，不展示/保存结果。

---

## 5. 拒绝授权零读取证据

证明路径：SportService.GenerateRecommendation 是直接 API 读取个人健康数据的唯一入口；所有健康/运动数据读取都发生在 s.risk.Analyze 内部（sport_risk.go:176-188）。因此把 risk 抽象为单方法接口后，统计 Analyze 调用次数即可证明"零读取"。

backend/internal/service/sport_advice_consent_test.go：

| 测试 | 断言要点 | 结果 |
|---|---|---|
| TestDirectSportAPIWithoutConsentDoesNotAnalyzeHealthData | ConsentRequired=true、3 个类别、Saved=false、DraftID/ID=nil、无风险等级/无计划/无告警、risk.calls==0 | PASS |
| TestDirectSportAPIWithConsentAnalyzesOnlyCurrentUser | risk.calls==1、risk.lastUID==42、症状原样传入、高风险不建 Draft | PASS |
| TestDirectSportAPIConsentIsPerRequest | 第一次授权后 calls=1；第二次不带授权 → consentRequired 且 calls 仍为 1 | PASS |
| TestDirectSportAPIRejectsZeroUIDBeforeConsent | uid=0 返回 ErrUnauthorized，calls=0 | PASS |
| TestDirectSportAPIConsentCategoriesAreCopy | 篡改返回值不影响包级常量与后续响应 | PASS |
| TestDirectSportAPIConsentGatePrecedesAnalyzeError | Analyze 预置错误也未被调用（calls=0），证明闸门顺序 | PASS |
| TestAgentSportDoesNotCallServiceWithoutConsent | Agent 未授权时 sport.calls==0，返回 consentRequired+类别 | PASS |
| TestAgentPassesCurrentRequestConsentToSportService | Agent 授权时 sport.calls==1 且 req.HealthDataConsent==true | PASS |

限制：以上为进程内单元证据（fake 位于 Analyze 边界），**未**在真实 MySQL/Redis 下执行 HTTP 端到端验证（相关测试全部 SKIP，见 §8）。因此"HTTP 层拒绝授权零读取"标记为 PARTIAL / NOT VERIFIED；代码路径与单元计数证据成立。

---

## 6. UID 与数据隔离验证

- 身份仍来自 JWT 中间件生成的 currentUID(c)；Handler 未新增任何从 body/query/path 取 uid 的分支。
- 请求 DTO 的保护字段机制保留：ID/userId/user_id/generatedAt/generated_at/riskLevel/healthSnapshot/status 等由 ProtectedField() 拒绝；新增的 healthDataConsent 不是归属字段。
- TestDirectSportAPIWithConsentAnalyzesOnlyCurrentUser 断言传给 Analyze 的 uid 就是当前请求 uid（42），不是请求体可伪造值。
- TestSportRecommendationRequestRejectsClientOwnedFields（既有非 DB 测试）8 个子用例全部 PASS。
- HTTP 级"伪造 UID 不改变归属"验证依赖 sport_advice_http_test.go:419 保护字段用例，本次已补授权字段，但该测试因未配置 MySQL 而 SKIP —— 标记 NOT VERIFIED（HTTP 层）。

---

## 7. Draft 保存行为验证

保留原语义：生成建议 → Draft（仅 low 风险、无需就医）→ 用户确认 → 保存。

- 未授权分支在 persistSportRecommendationDraft 之前返回，DraftID=nil、ID=nil、Saved=false，不写库；已由 TestDirectSportAPIWithoutConsentDoesNotAnalyzeHealthData 与 TestDirectSportAPIConsentGatePrecedesAnalyzeError 覆盖。
- 已授权高风险：TestDirectSportAPIWithConsentAnalyzesOnlyCurrentUser 断言 Saved=false 且 DraftID=nil。
- 既有非 DB Draft 测试 PASS：TestNonLowSportRiskNeverBuildsConfirmablePlan、TestSportDraftTerminalStates、TestPersistSportRecommendationDraftRiskBranches（low/high/medium/unknown/medical_evaluation 5 子用例）、TestPersistSportRecommendationDraftReturnsRepositoryFailure、TestSportDraftLifecyclePassesAuthenticatedOwnerToRepository。
- DB 级 Draft 生命周期测试（confirm/discard/expire）全部 SKIP，标记 NOT VERIFIED；代码路径未改动。

---

## 8. 测试结果及环境限制

### 8.1 格式化

- gofmt -l 对 9 个改动 Go 文件输出为空、EXIT=0。
- 首次 gofmt -l -w 失败：open internal\dto\response\sport.go.1296243082432648798: Access is denied（EXIT=2，子进程写临时文件被沙箱拒绝）；改用 gofmt -d 人工核对后手工修正，未改系统配置。

### 8.2 后端编译

- 默认 GOCACHE=D:\GoLand_workspace\Projects\ai_health\.tmp\gocache（由 go env 配置，环境变量 GOCACHE/GOTMPDIR/GOFLAGS 均为空）：go build ./... **EXIT=1**，错误样例 cmd\api\main.go:14:2: open ...\.tmp\gocache\f0\...-d: Access is denied.。该目录 ACL 含 Everyone Deny DeleteSubdirectoriesAndFiles，属环境限制，非代码错误。
- Fallback（已记录，未改权限/系统配置）：进程内 set GOCACHE=%TEMP%\p14gocache 后 go build ./... **EXIT=0**（go1.27.4）。
- 因此"Linux/Windows 生产构建通过"**不成立**；仅证明本机回退缓存下可编译。

### 8.3 后端测试（go1.27.4，GOCACHE 回退）

命令：go test ./internal/service -run "Sport|Agent|Consent" -count=1 -v

- **18 PASS / 0 FAIL / 31 SKIP**
- 新增 8 个授权测试全部 PASS；既有 SportRisk/SportDraft/SportAdvice 非 DB 测试全部 PASS。
- 31 项 SKIP 均为 DB 集成测试，日志：未设置 AIH_TEST_MYSQL_DSN，跳过 service 集成测试。
- router 包编译并 PASS，5 个 HTTP 集成测试 SKIP（authz_test.go:170、sport_advice_http_test.go:177/349/438、sport_http_test.go:42，同样因未设置 AIH_TEST_MYSQL_DSN）。

### 8.4 前端

- npm run type-check（vue-tsc --noEmit）**EXIT=0**。
- npm run build（vue-tsc --noEmit && vite build）**EXIT=1**，failed to load config from frontend/vite.config.ts / Error: spawn EPERM（esbuild ensureServiceIsRunning）。属沙箱禁止 esbuild 子进程 spawn 的环境限制，非代码/类型错误；frontend/dist 已存在但本次未重建。
- 因此生产 bundle **NOT VERIFIED / ENV BLOCKED**；不得声称前端构建通过。

### 8.5 环境限制汇总

| 限制 | 影响 | 处理 |
|---|---|---|
| 未配置 AIH_TEST_MYSQL_DSN / AIH_TEST_REDIS_ADDR | 31 个 service DB 测试 + 5 个 router HTTP 测试 SKIP | 不连接数据库（本阶段禁止），如实标记 NOT VERIFIED |
| 默认 GOCACHE ACL 不可写 | go build ./... / go test 默认失败 | 进程内切到 %TEMP% 缓存后通过，未改系统权限 |
| 沙箱禁止 esbuild spawn | vite build EPERM | 不绕过，标记 ENV BLOCKED |
| 既有 fakeAgentAI 缺 ChatWithContext | service 测试包原本无法编译 | 测试文件最小补方法，报告记录 |

---

## 9. Git 前后状态及差异

### 9.1 实施前（编辑代码前实测）

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- git status --short：205 项 = 54 modified + 151 untracked
- git status --short -uall：原始 7,088 行，含 1 行 warning: could not open directory 'rag/tmpufo_nwon/': Permission denied，剔除后 54 modified + 7,033 untracked = 7,087 项
- LF 归一化状态哈希（含末尾换行；uall 含上述 warning 行）：
  - 折叠：6DE1554A3B2815BB92495E9F5E79AA6363B0644D424D0C12D33DAC2033BCBD66
  - uall：BFE06FBE96F733BB0CA14996EBE91F1C40490FD98B5FD6D756B0E11BAE9CD957

### 9.2 完成后（写入本报告后实测）

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- git status --short：207 项 = 54 modified + 153 untracked
- git status --short -uall：原始 7,090 行（含 1 行 warning），剔除后 54 modified + 7,035 untracked = 7,089 项
- LF 归一化状态哈希：
  - 折叠：CB454B4573C275A96D14F9AD8038361AAB06B01E2CC3B8E247BB075D2ECB1550
  - uall：2381D96C392933D24C4B4731F2002571EBB1E7528D33282221FE0948ED93A353

### 9.3 差异说明

- 本阶段新增未跟踪文件 2 个：backend/internal/service/sport_advice_consent_test.go 与 docs/phase14-sport-direct-consent-gap-report-2026-11-27.md。
- 本阶段编辑的其余 10 个文件在编辑前已处于工作区既有状态（7 个 untracked、3 个 modified），因此 status 计数不因它们增加；它们的修改内容见 §3。（注：sport_handler.go 虽显示 modified，但本阶段未修改它。）
- Git 写操作：无（未 add/commit/checkout/reset/clean/stash/worktree）。
- 未跟踪/已修改文件均为既有工作区内容，未删除、未覆盖、未清理。

---

## 10. 未解决问题与风险

1. **MySQL/Redis 集成测试未执行**：直接 API 的 HTTP 层"未授权零读取"、JWT 归属、Draft 生命周期均未在真实 DB 下验证（SKIP，非 FAIL）。需要在获授权并配置测试库后补跑。
2. **前端生产构建未通过（环境）**：esbuild spawn EPERM，dist 未重建；Bundle 级验证缺失。
3. **授权由客户端布尔字段声明**：服务端只能校验"本次请求声明已授权"，无法证明用户界面确实展示过类别（Agent 入口同样模型）。这是现有架构约束，不是本阶段引入；如未来需要更强的授权凭证（一次性 token/服务端会话），需单独设计与授权。
4. **既有测试缺陷**：fakeAgentAI 缺 ChatWithContext 说明仓库中 service 测试包此前不可编译；本阶段只做最小补全，未审查该缺陷来源与其他包是否存在类似问题。
5. **默认 GOCACHE 不可写**：属于既有环境问题，未修复（禁止改权限）；CI/其他机器需确认缓存目录可写。
6. **未做运行态验证**：未启动后端、前端、Playwright；未调用真实 DeepSeek；未连接 MySQL/Redis。
7. 前端未新增自动化测试（项目无前端单测基础设施），仅类型检查；交互逻辑未做浏览器级验证。

---

## 11. 阶段结论

**CONDITIONAL PASS。**

- 已核实并修复直接运动推荐 API 的个人健康数据授权缺口：SportRecommendationCreateReq.HealthDataConsent 缺省/false 时，SportService.GenerateRecommendation 在读取任何运动配置、健康档案、健康记录之前返回固定数据类别与 consentRequired，零仓储读取、零 Draft 写入。
- Agent 入口原有逐次授权保留，并显式把本次授权传递给 SportService，两条入口语义一致。
- UID 仍只来自 JWT 上下文；请求体保护字段机制未被削弱。
- Draft/确认/丢弃流程未改动；未授权与高风险路径不会产生可确认 Draft。
- 8 个新增授权测试与全部匹配的非 DB 测试通过，0 失败；但 31 项 DB 集成测试与 5 项 HTTP 集成测试因未配置测试库 SKIP，前端生产构建因 esbuild EPERM 未完成。
- 未执行任何数据库、Redis、DeepSeek、Docker、Git 写操作；未修改 Schema/Migration/配置/Dockerfile。

因此：**代码层修复与单元证据成立，HTTP/DB 集成与生产前端构建仍为 NOT VERIFIED**，需在获得单独授权的后续阶段补验；本阶段不构成生产就绪结论，也不自动恢复 PHASE 8E 或 PHASE 13 Docker 验收。

---

## 附录 A：本阶段执行边界与未执行操作声明

已执行：只读代码调查；编辑 §3 列出的 11 个文件；gofmt -l / gofmt -d；go build ./...（默认缓存失败、%TEMP% 缓存回退成功）；go test（service 定向 + router 包，未连 DB）；npm run type-check；npm run build（EPERM 失败）；Git 只读 status/log/diff；写本报告。

未执行：任何 SQL/DDL/DML/Seed；连接 MySQL/Redis；真实 DeepSeek 调用；Docker 命令（build/run/create/exec/pull/compose）；启动 WSL；启动后端/前端/Playwright；修改 Schema/Migration/配置/密钥；读取 .env 或证书内容；修改系统权限/安全策略；清理缓存/临时目录/容器；Git 写操作；覆盖既有报告或用户文件。
