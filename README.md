# AI 健康管理系统（ai_health）

> 面向个人健康管理的毕业设计项目：健康档案、健康记录、运动建议与问安 AI 健康助手。
> 本项目不是医疗器械，不提供诊断或治疗意见；健康建议不能替代医生诊断。

## 文档导航

| 文档 | 内容 |
| --- | --- |
| [docs/architecture.md](docs/architecture.md) | 系统架构、模块边界与请求链路 |
| [docs/api.md](docs/api.md) | 后端接口清单与请求/响应说明 |
| [docs/database.md](docs/database.md) | 数据表、字段映射与事务说明 |
| [docs/ai.md](docs/ai.md) | AI 意图、检索增强、引用与安全约束 |
| [docs/health-privacy.md](docs/health-privacy.md) | 健康数据隐私、日志、越权与 AI 数据流风险 |
| [docs/seed.md](docs/seed.md) | 本地演示数据生成说明 |
| [rag/README.md](rag/README.md) | RAG 检索服务启动、接口与索引构建 |
| [deploy/docker-compose.yml](deploy/docker-compose.yml) | 六服务容器编排 |
| [docs/graduation-delivery-handbook-2026-11-28.md](docs/graduation-delivery-handbook-2026-11-28.md) | 毕业设计交付手册：功能、架构、流程、部署、测试、演示与限制 |
| [docs/final-delivery-acceptance-2026-11-28.md](docs/final-delivery-acceptance-2026-11-28.md) | FINAL-DELIVERY 最终验收报告 |
| [docs/phase-31-graduation-defense-preparation-2026-11-28.md](docs/phase-31-graduation-defense-preparation-2026-11-28.md) | PHASE 31：答辩 PPT、讲稿、Q&A、演示手册、系统说明与真实性核查 |
| [docs/final-delivery-final-2026-11-30.md](docs/final-delivery-final-2026-11-30.md) | 当前最终交付状态、功能/架构/测试/文档一致性与未验证边界 |
| [docs/phase-35-deepseek-removal-report-2026-11-30.md](docs/phase-35-deepseek-removal-report-2026-11-30.md) | PHASE35-FINAL 历史清理报告：远程模型接入移除、离线问答保留 |
| [docs/defense/README.md](docs/defense/README.md) | 毕业设计答辩材料入口（PPT/PDF/讲稿/演示/系统说明） |
| [docs/phase-30-offline-first-and-online-quota-implementation-2026-11-28.md](docs/phase-30-offline-first-and-online-quota-implementation-2026-11-28.md) | PHASE 30 历史快照：在线额度已由后续阶段移除，文档仅作历史记录 |
| [docs/phase-29-final-gap-closure-2026-11-28.md](docs/phase-29-final-gap-closure-2026-11-28.md) | PHASE 29 最终缺口收口：DeepSeek 前置核查（BLOCKED）、Rerank 决策、注册页/历史会话、Docker 回归 |
| [docs/phase-28-final-delivery-closure-2026-11-28.md](docs/phase-28-final-delivery-closure-2026-11-28.md) | PHASE 28 最终验收：Web 源码同步、清理、DeepSeek 前置检查、全栈回归 |
| [docs/phase-28-project-cleanup-2026-11-28.md](docs/phase-28-project-cleanup-2026-11-28.md) | PHASE 28 项目清理报告：文件/镜像/配置变更与保留对象 |

---

## 1. 项目名称与简介

项目名称：**AI 健康管理系统**（仓库名 `ai_health`）。

本项目是一个前后端分离的个人健康管理平台，围绕「记录健康数据 → 理解健康状态 → 获得有依据的建议」这一条主线，提供：

- **健康档案**：身高、体重、血压、血糖、心率、睡眠、生活方式等基础信息的当前快照。
- **健康记录**：按测量时间保存的历史指标，支持新增、编辑、删除、筛选和查看详情。
- **健康趋势**：按日/周/月聚合指标，用真实记录生成趋势图；数据不足时明确提示，不补造数据。
- **运动健康**：运动目标与约束配置、服务端运动风险规则、待确认的运动建议草案、已确认建议历史与只读详情。
- **问安**：基于本地健康知识资料检索，以规则/模板组织离线回答、展示引用并在无可靠依据时拒答；个人健康咨询和运动建议通过现有独立授权/确认流程完成，不提供在线模型咨询。
- **个人设置**：个人资料、登录密码，以及平台当前实际采用的数据使用说明。

系统由 Vue 3 单页应用、Go HTTP 服务、独立 Python RAG 检索服务和 MySQL/Redis 组成，可用 Docker Compose 以六个服务整体部署。

### 三条核心产品边界

1. **个人健康数据逐次授权**：个人健康咨询和运动建议在读取个人数据前，必须由用户针对当前请求单独授权；未授权时后端不读取数据，前端也不能绕过。个人健康咨询保留读取授权与独立处理授权两道逐次确认；当前业务路径不向第三方模型发送个人健康数据，历史授权字段不代表在线模型服务仍可用。
2. **知识问答有依据**：知识问答走知识库检索，回答附带引用来源；检索不到资料时明确提示「资料不足」，不伪造引用。
3. **运动建议需确认**：服务端生成的运动建议只作为待确认草案，用户确认后才写入正式历史；不同意则丢弃。

---

## 2. 项目背景与建设意义

本项目的建设动机来自个人健康管理场景中的四类现实问题：

1. **健康数据分散**：体检报告、家用设备测量值、手写记录分散在不同载体，难以形成连续的个人健康视图。
2. **运动建议缺少个体约束**：通用运动计划很少考虑个人目标、运动经验、每周可投入时间和身体限制，容易给出不适配甚至不安全的建议。
3. **健康知识问答缺少来源**：通用聊天式回答难以判断依据，用户无法核对回答来自哪些资料。
4. **个人数据授权缺少边界**：健康数据属于敏感个人信息，AI 咨询不应默认读取全部历史，更不能由前端自行决定是否读取。

本项目建设意义在于：把健康档案、健康记录、趋势分析、运动配置、风险规则、建议确认和 AI 问答整合为一个可运行、可验证、可解释的系统；通过逐次授权、引用来源、风险门控和草案确认等机制，展示「AI 能力 + 健康数据 + 安全边界」如何在工程上同时落地。

本文档不引用未做过的用户调研数据，也不把设想中的功能写成已实现功能。

---

## 3. 业务需求、用户角色与使用场景

### 3.1 业务需求

| 编号 | 业务需求 | 说明 |
| --- | --- | --- |
| B01 | 建立个人健康档案 | 用户维护基础健康信息，作为运动风险分析等场景的输入 |
| B02 | 连续记录健康指标 | 每次测量独立保存，不覆盖档案，支持历史查询 |
| B03 | 查看健康数据变化 | 按时间聚合展示趋势，明确数据来源与统计口径 |
| B04 | 配置运动目标与限制 | 目标、经验、每周频率、单次时长、偏好类型和身体限制 |
| B05 | 获得有风险提示的运动建议 | 服务端规则评估风险，低风险且配置完整时才生成可保存草案 |
| B06 | 确认后才保存运动建议 | 用户确认草案后进入历史；拒绝或过期不保存 |
| B07 | AI 健康知识问答 | 基于知识库回答，展示引用来源；资料不足时明确说明 |
| B08 | 个人健康咨询 | 仅按用户本次授权读取相关指标，拒绝则完全不读取 |
| B09 | AI 运动建议 | 结合授权数据与运动配置生成建议草案，由用户决定是否确认 |
| B10 | 个人资料与账号安全 | 修改昵称、邮箱、电话；修改密码后旧登录立即失效 |
| B11 | 健康数据隔离 | 每个用户只能访问自己的档案、记录和建议 |

### 3.2 用户角色

角色由后端 RBAC 权限体系控制。数据库 seed 迁移预置三个角色，前端没有管理员后台。

| 角色编码 | 名称 | 能力范围 |
| --- | --- | --- |
| `super_admin` | 超级管理员 | 拥有全部权限位（`*`），可通过后端管理接口维护用户、角色、菜单等 |
| `admin` | 管理员 | 按菜单/按钮权限访问后端管理接口，能力由权限分配决定 |
| `user` | 普通用户 | 使用健康档案、健康记录、运动建议、AI 助手和个人设置 |

说明：

- 注册接口创建的用户默认绑定 `user` 角色；前端提供自助注册页 `/register`（PHASE 29 补齐），账号也可由管理员开通或开发环境 seed 生成。
- 后端存在用户、角色、菜单管理接口，但**没有配套管理员前端**；这些接口只应通过受控客户端调用。
- 前端路由守卫只检查是否存在登录令牌，不按角色做页面级分流；真正的数据权限由后端 JWT 身份和用户范围隔离保证。

### 3.3 典型使用场景

| 场景 | 用户操作 | 系统行为 |
| --- | --- | --- |
| 登录并查看总览 | 输入账号密码登录 | 后端签发 JWT 并写入 Redis 白名单；首页聚合展示最近指标、趋势、记录与运动概览 |
| 维护健康档案 | 编辑档案并保存 | 只更新提交的字段；空值表示未记录，不补 0 |
| 新增健康记录 | 选择测量时间并填写指标 | 至少填写一项指标；保存后进入历史列表和趋势统计 |
| 查看记录详情 | 点击历史记录行 | 抽屉展示该次记录的全部指标和备注，可进入编辑 |
| 配置运动并生成建议 | 保存配置，选择症状状态并生成 | 未授权先展示数据授权面板；拒绝则不读取数据；同意后执行服务端风险规则 |
| 确认运动建议 | 查看草案并点击确认并保存 | 草案在 24 小时内有效；确认后写入正式建议历史，详情为只读快照 |
| 健康知识问答 | 输入健康常识问题 | 检索知识库并生成带引用的回答；资料不足时提示未找到依据 |
| 个人健康咨询 | 询问与自己指标相关的问题 | 先询问是否授权读取相关数据；拒绝则不读取，同意后仅读取最近 90 天相关指标 |
| 修改个人设置 | 修改资料或密码 | 资料保存后即时更新；密码修改成功后所有旧令牌失效并要求重新登录 |

---

## 4. 功能需求（R01–R16）

| 编号 | 功能 | 业务目的 | 核心实现位置 | 当前状态 |
| --- | --- | --- | --- | --- |
| R01 | 登录与会话 | 只允许已认证用户访问个人健康数据 | `frontend/src/views/login/LoginView.vue`、`RegisterView.vue`、`backend/internal/service/auth_service.go`、`frontend/src/utils/request.ts` | 已实现；注册页已补齐（PHASE 29，浏览器实测 PASS） |
| R02 | 健康档案 | 维护个人基础健康信息 | `frontend/src/components/health/ProfilePanel.vue`、`backend/internal/service/health_service.go` | 已实现 |
| R03 | 健康记录增删改查 | 连续记录、编辑和删除历史测量 | `frontend/src/components/health/RecordsPanel.vue`、`RecordEditDialog.vue`、`RecordDetailDrawer.vue` | 已实现 |
| R04 | 健康摘要与趋势 | 汇总最近指标并按时间聚合 | `frontend/src/views/dashboard/DashboardView.vue`、`frontend/src/components/ui/TrendChart.vue`、`backend/internal/service/health_service.go` | 已实现 |
| R05 | 运动配置 | 约束运动建议的目标、经验、频率和限制 | `frontend/src/views/sport/SportConfigView.vue`、`backend/internal/service/sport_service.go` | 已实现 |
| R06 | 运动建议生成与风险门控 | 服务端规则评估风险，避免高风险建议 | `frontend/src/views/sport/SportAdviceView.vue`、`backend/internal/service/sport_risk.go`、`sport_advice.go` | 已实现；草案确认保存已通过 API 冒烟与 Go DB 测试 |
| R07 | 建议确认与历史 | 用户确认后才持久化，历史只读 | `frontend/src/views/sport/SportHistoryView.vue`、`SportAdviceDetailView.vue`、`backend/internal/repository/sport_repo.go` | 已实现；确认保存已通过 API 冒烟与 Go DB 测试 |
| R08 | 运动知识库 | 浏览运动类型、运动要点与疾病注意事项 | `frontend/src/views/sport/SportLibraryView.vue` | 已实现 |
| R09 | 问安知识问答 | 本地离线问答、展示来源与无证据拒答 | `frontend/src/views/ai/ChatView.vue`、`backend/internal/service/offline_answer.go` | 离线链路保留；Provider 固定 Mock，不调用远程模型 |
| R10 | 个人健康咨询与逐次授权 | 每次咨询单独授权，未授权不读取数据 | `ChatView.vue`、`backend/internal/service/health_context.go`、`ai_service.go` | 已实现；双重逐次授权/拒绝/不读取已通过 Go 测试 |
| R11 | AI 运动建议 | 结合运动配置与授权数据生成建议草案 | `ChatView.vue`、`backend/internal/service/sport_advice.go` | 已实现；授权、草案、确认保存已通过 API 冒烟与 Go DB 测试 |
| R12 | 引用来源与无依据提示 | 回答可核对，资料不足不编造 | `SourceCitation.vue`、`backend/internal/service/ai_service.go` | 已实现 |
| R13 | 个人资料与密码 | 管理账号信息与登录安全 | `frontend/src/views/settings/SettingsView.vue`、`backend/internal/service/user_service.go`、`auth_service.go` | 已实现 |
| R14 | 认证、权限与用户隔离 | 身份来自 JWT，数据按用户隔离 | `backend/internal/middleware/auth.go`、`backend/internal/handler/*`、`backend/internal/repository/*` | 已实现（后端）；管理员前端未实现 |
| R15 | 中文界面与响应式 | 面向中文用户，桌面/平板/手机可用 | `frontend/src/styles/*.css`、`frontend/src/layouts/DefaultLayout.vue`、各页面组件 | 已实现；PHASE27 三视口 71 张截图验证 |
| R16 | 部署、迁移与运行检查 | 可重复部署并观察服务状态 | `deploy/docker-compose.yml`、`backend/migrations`、`backend/cmd/migrate`、`/healthz` | 已实现；部分生产验证项 NOT VERIFIED |

---

## 5. 非功能需求

| 类别 | 要求 | 当前实现与说明 |
| --- | --- | --- |
| 安全 | 身份必须来自可信认证上下文，禁止用请求体 UID 决定数据归属 | JWT 中间件解析 `uid` 并写入请求上下文；所有个人数据查询按该 UID 过滤 |
| 隔离 | 档案、记录、运动建议、AI 会话按用户隔离 | 服务层与仓储层均带用户范围条件；跨用户访问返回无权限/不存在 |
| 隐私 | 个人健康数据不进入公共知识库；AI 个人咨询需读取与第三方处理双重逐次授权 | 任一项未授权时不读取、不发送；会话历史对个人问题正文与结果做脱敏 |
| 可维护 | 后端分层清晰，DTO 与实体分离，迁移可追踪 | `router → handler → service → repository`；`model/entity` 只做表映射；schema 只由 migrations 演进 |
| 可部署 | 支持 Docker Compose 六服务部署与本地分离开发 | MySQL、Redis、migrate、api、rag、web 六个服务；RAG 不对外暴露端口 |
| 可靠性 | 关键依赖失败时行为明确，不静默吞错 | `/healthz` 检查 Redis；RAG 检索失败返回明确错误；前端各区块有加载、失败重试和空状态 |
| 性能 | 列表分页、趋势按时间聚合、检索限制候选与上下文长度 | 记录分页默认 10 条/页；趋势最多 366 天；检索 top_k、上下文字符预算和消息长度均有上限 |
| 可用性 | 中文优先、错误信息可理解、重要操作需确认 | 全站简体中文；删除记录、退出登录、丢弃草案等操作有二次确认；错误码与内部技术细节不暴露给用户 |
| 可测试 | 单元测试覆盖纯逻辑与契约，提供本地验证命令 | 后端 Go 测试、前端 Node 直跑逻辑测试、RAG pytest；数据库集成测试使用独立测试库 |
| 兼容性 | 桌面、平板、手机的基本可用性 | PHASE27 以 1440×900、768×1024、390×844 三个视口做真实浏览器检查；移动端记录表在卡片内横向滚动 |

---

## 6. 需求与实现追踪

下表把需求编号对应到主要实现文件和已验证程度。阶段验收的完整口径见第 18 章。

| 需求 | 前端入口 | 后端/数据实现 | 验证状态 |
| --- | --- | --- | --- |
| R01 | `/login` | `auth_service`、JWT + Redis 白名单 | 已实现并验证登录、失效跳转与退出 |
| R02 | `/health/profile?tab=profile` | `health_profile`、`health_service` | 已实现并通过浏览器检查 |
| R03 | `/health/profile?tab=records` | `health_record`、`health_service` | 已实现并验证新增、删除确认、详情 |
| R04 | `/dashboard` | `/health/summary`、`/health/trends` | 已实现；趋势数据不足时显示空状态 |
| R05 | `/sport/config` | `sport_user_config` | 已实现并验证整体替换与校验 |
| R06 | `/sport/advice` | `sport-risk-v1`、`sport-plan-v1` | 已实现；两阶段授权与数据不足场景已验证 |
| R07 | `/sport/history`、`/sport/history/:id` | `sport_recommendation`、草案生命周期 | 历史、详情、草案确认保存已通过 API 冒烟与 Go DB 集成测试 |
| R08 | `/sport/library` | 运动字典表 | 已实现并在桌面/移动端检查 |
| R09 | `/ai/chat` | `/ai/offline/chat` + 本地 RAG、模板答案、引用与拒答 | 本阶段 Go 全量测试通过；真实 RAG 服务运行未验证 |
| R10 | `/ai/chat` 授权面板 | `health_context`、`ai_agent_service` | 授权/拒绝/不读取交互与双重逐次授权已通过 Go 测试 |
| R11 | `/ai/chat` 运动建议卡 | `sport_advice`、草案确认接口 | 授权、草案、确认保存链路已通过 API 冒烟与 Go DB 测试 |
| R12 | `/ai/chat` 引用卡片 | `SourceCitation.vue`、引用校验 | 组件与无依据提示已实现 |
| R13 | `/settings` | `/auth/password`、`/users/profile` | 已实现并验证表单校验与改密后重新登录 |
| R14 | 无管理员前端 | JWT、RBAC、用户范围过滤 | 后端实现；管理员接口无前端 |
| R15 | 全局布局与样式 | `tokens.css`、`base.css`、`element.css` | PHASE27 三视口截图与控制台检查 |
| R16 | Compose、迁移、健康检查 | `deploy`、`cmd/migrate`、`/healthz` | 六服务真实启动验证；部分生产项 NOT VERIFIED |

---

## 7. 建设目标与非目标

### 7.1 建设目标

1. 形成覆盖档案、记录、趋势、运动、AI 问答和个人设置的完整个人健康管理闭环。
2. 用统一的视觉体系和中文文案，提供清晰、专业、可用于毕业答辩演示的产品界面。
3. 在工程上落实个人健康数据的最小必要读取和逐次授权。
4. 用知识库检索、引用校验和无依据提示，降低 AI 回答不可核对的问题。
5. 用服务端风险规则、症状三态选择和草案确认机制，约束运动建议的安全边界。
6. 提供可重复的本地开发、迁移、测试和 Docker Compose 部署路径。

### 7.2 非目标

- 不提供医疗诊断、处方或治疗建议。
- 不做自动读取全部健康历史的「全知型」AI 助手。
- 不接入第三方 AI 供应商，不提供远程模型切换或自带 Key（BYOK）。
- 本期不提供管理员前端、原生移动 App 或可穿戴设备直连；注册页已提供。
- 不承诺知识问答的医学准确性；相关性门控已在当前 5 文档/18 切片语料上实测校准（PHASE16-FINAL/FINAL-DELIVERY），但语料或模型变化后需重新校准。
- 不把历史阶段的局部 PASS 扩展为整个项目的最终验收 PASS。

---

## 8. 系统功能模块与页面

前端共 12 条路由、13 个可访问页面（健康档案与健康记录共用一组路由，通过查询参数切换标签）。

| 页面 | 路由 | 主要功能 | 登录要求 |
| --- | --- | --- | --- |
| 登录 | `/login` | 账号密码登录、登录后跳转、注册入口 | 否 |
| 注册 | `/register` | 自助注册（默认 user 角色），成功后返回登录 | 否 |
| 健康总览 | `/dashboard` | 最近指标、趋势、运动概览、最近记录、AI 助手入口 | 是 |
| 健康档案 | `/health/profile?tab=profile` | 最近指标、档案信息、编辑档案、指标趋势 | 是 |
| 健康记录 | `/health/profile?tab=records` | 记录筛选、分页、新增、编辑、删除、详情抽屉 | 是 |
| 运动概览 | `/sport` | 当前运动配置、已保存建议数、最近一次建议、知识库入口 | 是 |
| 运动配置 | `/sport/config` | 目标、经验、每周频率、单次时长、偏好类型、限制说明 | 是 |
| 生成运动建议 | `/sport/advice` | 症状三态选择、数据授权、生成草案、确认与丢弃 | 是 |
| 建议历史 | `/sport/history` | 已确认建议列表与分页 | 是 |
| 建议详情 | `/sport/history/:id` | 只读历史快照：风险、配置、健康快照、规则版本与安全提示 | 是 |
| 运动知识库 | `/sport/library` | 运动类型、运动知识、疾病注意事项三个标签页 | 是 |
| 问安 | `/ai/chat` | 本地离线知识问答、个人健康意图与运动建议兼容入口、引用来源、授权面板、历史会话；Provider 固定 Mock，不调用远程模型 | 是 |
| 个人设置 | `/settings` | 个人资料、修改密码、账号信息、数据授权与隐私说明 | 是 |
| 404 | `/:pathMatch(.*)*` | 未匹配路由提示与返回入口 | 否 |

说明：

- 前端没有「管理员后台」页面（后端 API 存在）；「注册」页面已由 PHASE 29 补齐。
- 个人健康咨询与运动建议的授权面板都在当前对话/当前生成流程内生效，不做长期授权。

---

## 9. 系统整体架构

```text
[浏览器]
   │  HTTP（仓库默认未配置 TLS；生产应由反向代理/网关提供 HTTPS）
   ▼
[web: nginx] ── 静态资源 ──> [Vue 3 SPA]
   │ /api 反向代理
   ▼
[api: Go + Gin :8080]
   ├──> [MySQL 8.0]：用户、健康、运动、AI 会话与知识库元数据
   ├──> [Redis 7]：登录失败限流、JWT 白名单、通用限流
   ├──> [rag: FastAPI :18082]：知识库解析/分块/索引/检索（不对外暴露）
   │        └── 内部回调 /internal/v1/knowledge/* ──> api
   └──> LLM Provider 工厂固定为本地 Mock；问安离线问答走本地 RAG 与模板，不调用外部模型
```

### 9.1 部署依赖关系

```text
mysql ──healthy──> migrate ──completed──> api ──healthy──> rag
                                     ▲
redis ──healthy───────────────────────┘
web ──depends_on──────────────────────> api
```

说明：

- RAG 服务依赖 api 健康启动（需要回调 Go 的内部接口写入解析/索引结果），但 api 运行不要求 RAG 已启动；知识问答在 RAG 不可用时返回明确失败，不伪造回答。
- MySQL 与 Redis 是后端硬依赖；Redis 不可用时 `/healthz` 返回 503，登录与限流能力受影响。
- 默认 Compose 配置不对外暴露 RAG 的 18082 端口，RAG 只在容器网络内被 api 调用。

### 9.2 架构原则

1. 后端严格分层：`router → handler → service → repository`，禁止反向依赖和跨层访问。
2. 实体只做表映射，HTTP 入参与出参使用 DTO；生产 schema 只由 migrations 演进。
3. 数据归属只认 JWT 中的用户身份，不认请求体、query 或 URL 自带的 UID。
4. 健康数据按最小必要原则读取；AI 个人咨询必须经过后端逐次授权判断。
5. 前端只负责展示与交互，不能通过界面绕过后端授权、风险规则或数据隔离。

## 10. 核心技术方案

### 10.1 前后端分离

- 前端是 Vue 3 + TypeScript 单页应用，构建产物由 nginx 托管，`/api` 反向代理到 Go 服务。
- 前端请求统一封装在 `frontend/src/utils/request.ts`：`baseURL=/api/v1`，自动携带 Bearer Token；业务码非 0 时按错误类型提示，登录失效（HTTP 401 或业务码 20001/20002/20003）清理令牌并跳转登录页。
- 页面通过 Pinia 保存当前用户信息；路由守卫只判断登录令牌是否存在，真正的功能权限由后端校验。
- 全局样式由 `tokens.css`（设计令牌）、`base.css`（基础排版与布局）、`element.css`（Element Plus 主题映射）组成；组件统一使用设计令牌，不在页面内散落硬编码颜色。

### 10.2 Go 后端

- 技术栈：Go 1.27.4、Gin、GORM、MySQL 8。
- 分层：`router → handler → service → repository`；`model/entity` 只负责表映射，HTTP 入参/出参使用 `internal/dto`。
- 统一响应体为 `{code,message,data,requestId}`；错误码集中在 `internal/pkg/errcode`。
- 认证：登录成功后签发 JWT（HS256，issuer `ai-health`），Access Token 有效期 2 小时、Refresh Token 有效期 168 小时；令牌 JTI 写入 Redis 白名单：`aihealth:auth:access:<uid>:<jti>`、`aihealth:auth:refresh:<uid>:<jti>`。登出、修改密码、账号被禁用时撤销白名单，旧令牌立即失效。
- Redis 不可用时，鉴权中间件降级为只校验 JWT 签名并记录告警；这不代表生产可接受无 Redis 运行，`/healthz` 会返回 503 表示依赖异常。
- 权限：基于角色、菜单和按钮权限的 RBAC；管理接口按 `user:*`、`role:*`、`menu:*`、`sport:create/update` 等权限位校验。用户范围由 JWT 中的 `uid` 决定，不接受请求参数指定数据归属。
- 限流：全局限流 300 次/分钟/IP；AI 对话接口按用户 20 次/分钟；登录失败按 IP 累计，15 分钟内失败次数过多将暂时拒绝登录。
- 健康检查：`GET /healthz` 检查 Redis，正常返回 200；依赖异常返回 503。
- 数据库结构只由 `backend/migrations` 的版本迁移演进，生产禁止 AutoMigrate。

### 10.3 Python RAG 检索服务

- 独立 Python 服务，FastAPI 监听 18082；不直接连接 MySQL，不对外暴露端口。
- 除 `GET /health` 外，所有接口必须携带 `X-Internal-Token`，未配置令牌时拒绝服务（fail-closed）。
- 能力：文档解析、分块、向量/BM25 索引构建、向量检索、BM25 检索、混合检索与可选重排。
- 分块参数：最大 700 字符、重叠 80 字符；中文分词使用固定版本 jieba，保留否定词；BM25 参数 k1=1.5、b=0.75；RRF 融合参数 k=60。
- 向量模型：`BAAI/bge-small-zh-v1.5`（ONNX，512 维，余弦相似度按 L2 归一化 + IndexFlatIP 实现）；可选重排模型 `bge-reranker-base`（ONNX）。
- 索引目录：`rag/data/indexes/public/<indexVersionId>/{faiss.index,bm25.index,id_map.json,manifest.json}`；manifest 的 checksum 覆盖索引产物，同一 scope 最多一个 active 版本。
- 知识库元数据（文档、分块、索引版本）由 Go 后端通过内部接口持久化；RAG 只负责加工和检索。
- Rerank 默认关闭；Go 端在 Rerank 失败时回退到 RRF，并标记 `degraded=true`。PHASE 29 受控对比后决定保持关闭（Top-1 0.8636→1.0，但延迟 22.6ms→2125ms、冷启动 7.75s）。
- 模型与索引文件不打包进镜像，部署时以只读方式挂载宿主机目录。

#### RAG 内部令牌方向

两个方向使用两个不同的共享密钥，不能混用：

| 方向 | 发送方变量 | 接收方变量 | 说明 |
| --- | --- | --- | --- |
| Go → RAG（Go 调用检索/解析） | `AIH_RAG_INTERNAL_TOKEN` | `RAG_INTERNAL_TOKEN` | RAG 校验 Go 请求的 `X-Internal-Token` |
| RAG → Go（RAG 回调内部接口） | `RAG_GO_INTERNAL_TOKEN` | `AIH_INTERNAL_TOKEN` | Go 的 `InternalAuth` 校验 RAG 回调的 `X-Internal-Token` |

Docker Compose 已按上表映射：`api.AIH_INTERNAL_TOKEN=${RAG_GO_INTERNAL_TOKEN}`、`api.AIH_RAG_INTERNAL_TOKEN=${RAG_INTERNAL_TOKEN}`、`rag.RAG_INTERNAL_TOKEN=${RAG_INTERNAL_TOKEN}`、`rag.RAG_GO_INTERNAL_TOKEN=${RAG_GO_INTERNAL_TOKEN}`。本地单机启动时可以分别配置两对相同值，但仍应按方向成对设置，而不是让两端复用同一个值。

### 10.4 问安离线实现与保留的内部治理结构

- 问安知识问答调用本地 RAG 检索，再由规则/模板组织答案；没有可达的外部大模型调用入口，也不读取模型 API Key。
- Provider 工厂固定返回本地 Mock。该实现不代表存在面向用户的“在线咨询”服务。
- Migration 7、`sys_user.online_deepseek_used` 历史字段及内部调用计数治理结构予以保留；它们不是当前在线额度功能，也不参与问安离线问答。历史结构未在本阶段修改。
- Compose 静态 Mock 门禁说明见 [MOCK-DEPLOYMENT.md](deploy/MOCK-DEPLOYMENT.md)；该门禁验证配置边界，不等于部署运行验收。

### 10.5 混合检索与引用

知识问答链路：

1. 意图分类为 `KNOWLEDGE_QA`。
2. 调用 RAG 混合检索（FAISS 向量 + BM25，RRF 融合；可选 Rerank）。
3. 对检索证据执行相关性门控并由 Go 回表校验文档、切片和来源。
4. 使用规则/模板组织证据要点、引用和安全提示；引用只来自本轮检索并通过校验的片段。
5. 返回回答、引用、拒答状态及必要的检索信息，不调用生成模型。

意图分类另有兜底取值 `CLARIFY`，它不属于独立业务能力：问题为空或只是泛化请求（如「帮我看看」「怎么办」）时，后端直接返回 `needsClarification=true` 和固定提示语，不调用模型，也不产生模型调用计量；个人健康咨询在无法判定所需指标类别时同样返回 `needsClarification`，但提示语不同。

失败与降级行为：

- RAG 不可用或检索报错时，知识问答返回明确失败，不编造回答或引用；急症安全兜底路径除外。
- 检索为空时返回「资料不足/未找到依据」的回答模式（`no_evidence`），不生成无依据内容。
- 本地检索或证据校验失败时明确返回失败，不以模型补答，也不伪造引用。
- 检索相关性门控已在 PHASE16-FINAL/FINAL-DELIVERY 实施并在当时 5 文档/18 切片上实测校准；语料或模型变化后必须重新校准，不能把当时阈值外推为通用结论。当前实现固定 Mock，不调用远程模型。

### 10.6 个人健康数据逐次授权

个人健康咨询（`PERSONAL_HEALTH`）与运动建议（`SPORT_RECOMMENDATION`）都遵循「每次请求单独授权」，不做会话级长期授权。

个人健康咨询流程：

1. 后端根据问题判断需要哪些数据类别，并返回 `dataCategories`（只是类别名，不含数值）。
2. 本次咨询需要**两项独立授权**：`healthDataConsent`（读取）与 `healthThirdPartyConsent`（接口保留的第三方处理授权字段）。任一项不为 `true` 时，后端返回 `consentRequired=true` 和 `consentMissing`，**既不读取**健康档案/健康记录，**也不发送**任何个人健康数据。当前 Provider 固定为本地 Mock，不调用第三方模型。
3. 用户拒绝时，前端只展示拒绝结果，不再发起读取请求；两项都同意后，前端带两个授权字段重发同一问题。
4. 后端只读取最近 90 天内、当前问题涉及的必要指标（身高、体重、血糖、收缩压、舒张压、心率、睡眠时长中的子集）；病史与过敏史不在范围内；没有有效记录时返回 `dataInsufficient`。
5. 授权后的本地业务处理只读取这些必要指标；当前不把个人健康数据发送至外部模型。
6. 读取成功后，个人问题正文与回答结果在普通会话历史中脱敏；RAG 检索只使用通用健康主题，不把个人指标拼进知识库检索。
7. 授权仅对本次请求有效：不落库、不跨请求复用，也不会因为上一轮同意而默认下一次同意。
8. 撤回边界：用户可以停止后续授权读取与处理。当前实现没有 DeepSeek 或其他远程模型调用路径。

运动建议流程使用同样的两阶段授权（本地规则处理只使用必要配置与风险数据）：未授权时只返回固定的三类数据类别，不读取运动配置、健康档案或健康记录；同意后才执行风险分析。前端授权面板不能替代后端校验，直接调用接口时不带授权参数仍不会读取数据。

### 10.7 运动风险规则与草案确认

- 症状由用户明确选择，前端提供三态：`unspecified`（未填写）、`none`（明确无症状）、`present`（有症状并选择具体项）。系统不从健康记录、运动限制或自由文本中推断症状。
- 服务端风险等级：`unknown`（数据不足）、`low`（未发现已识别风险）、`medium`（需谨慎）、`high`（高风险提示）。
- 规则版本：`sport-risk-v1`、`sport-plan-v1`，组合版本为 `sport-risk-v1+sport-plan-v1`；分析窗口为最近 90 天。
- 只有同时满足「风险为 low」「用户未勾选需要就医」「运动配置存在」「计划非空」时，才生成待确认草案（`PENDING`，24 小时内有效）。
- `medium`/`high`/`unknown` 不生成可保存计划；没有运动配置时只返回内存分析结果（`saved=false`、无草案 ID），不落库。
- 用户点击「确认并保存」后草案转为 `CONFIRMED` 并写入正式建议历史；点击丢弃转为 `DISCARDED`；超过 24 小时未确认转为 `EXPIRED`。
- 已保存建议详情是生成时的只读快照（配置、健康数据、风险与规则版本），不会随之后的档案或记录变化而重新计算。
- 运动建议不是医学诊断；任何风险等级都不代表已经确认用户适合运动。出现胸痛、胸闷、呼吸困难、晕厥、严重头晕或心悸时，应停止运动并及时就医。

---

## 11. 技术栈

| 层次 | 技术 | 版本/说明 |
| --- | --- | --- |
| 前端框架 | Vue | 3.5 |
| 前端语言 | TypeScript | 5.6 |
| UI 组件 | Element Plus | 2.8 |
| 状态管理 | Pinia | 2.2 |
| 路由 | Vue Router | 4.4 |
| 构建 | Vite | 5.4 |
| HTTP 客户端 | Axios | 1.7 |
| 后端语言 | Go | 1.27.4 |
| Web 框架 | Gin | 1.10.0 |
| ORM | GORM | 1.25.12（MySQL 驱动 1.5.7） |
| 认证 | golang-jwt/jwt | v5 5.2.1 |
| 缓存/限流 | go-redis | v9 9.7.0 |
| 配置 | Viper | 1.19.0 |
| 日志 | Zap | 1.27.0 |
| 数据库 | MySQL | 8.0 |
| 缓存 | Redis | 7 |
| RAG 运行时 | Python / FastAPI | Python 3.11/3.12（项目在 3.12.10 验证）；FastAPI 0.115.6 |
| 向量检索 | FAISS / BM25 | faiss-cpu 1.16.0；BM25 参数 k1=1.5、b=0.75 |
| 中文分词 | jieba | 0.42.1 |
| 向量模型 | BAAI/bge-small-zh-v1.5 | ONNX，512 维 |
| 可选重排 | BAAI/bge-reranker-base | ONNX，约 1.04GB，默认关闭 |
| 迁移 | golang-migrate | Go 库 v4.18.1；Compose 迁移镜像 `migrate/migrate:v4.17.1` |
| 容器 | Docker / Compose | Docker 24+、Compose v2 |
| 网关 | nginx | 1.27-alpine |

后端源码中保留了 Swagger 注解，但仓库未提交生成后的 Swagger 文档产物，Swagger 不是当前运行依赖，也未作为已交付功能。

---

## 12. 数据库与核心数据设计

### 12.1 迁移文件与 19 张应用表

迁移文件位于 `backend/migrations`：

| 迁移 | 内容 |
| --- | --- |
| `000001_init` | 13 张基础表：用户、角色、菜单、健康档案/记录、运动字典、AI 会话/消息 |
| `000002_seed` | 角色、菜单与授权、运动字典的初始数据（DML） |
| `000003_rbac_permissions` | 六个菜单按钮权限（DML） |
| `000004_sport_recommendation` | `sport_user_config`、`sport_recommendation` |
| `000005_knowledge_base` | `knowledge_document`、`knowledge_chunk`、`knowledge_index_version` |
| `000006_sport_recommendation_draft` | `sport_recommendation_draft` |

合计 19 张应用表：

| 表 | 用途 |
| --- | --- |
| `sys_user` | 用户账号 |
| `sys_oauth_identity` | 第三方登录身份（预留） |
| `sys_role` | 角色 |
| `sys_menu` | 菜单与按钮权限 |
| `sys_user_role` | 用户与角色关联 |
| `sys_role_menu` | 角色与菜单关联 |
| `health_profile` | 个人健康档案，一名用户一条 |
| `health_record` | 健康记录，一名用户多条 |
| `sport_type` | 运动类型字典 |
| `sport_info` | 运动知识/要点 |
| `sport_disease_detail` | 疾病注意事项与风险等级 |
| `ai_conversation` | AI 会话 |
| `ai_message` | AI 消息，按会话分配顺序号 |
| `sport_user_config` | 运动配置，一名用户一条 |
| `sport_recommendation` | 已确认运动建议，保存生成时快照 |
| `knowledge_document` | 知识文档 |
| `knowledge_chunk` | 文档分块 |
| `knowledge_index_version` | 索引版本与 active 状态 |
| `sport_recommendation_draft` | 待确认运动建议草案，24 小时过期 |

### 12.2 核心设计

- 健康档案与健康记录分离：`health_profile` 一对一保存当前快照；`health_record` 一对多保存历史测量，新增记录不会自动覆盖档案。
- 运动配置每人唯一；运动建议一人多条，并保存生成时的配置、健康数据快照和规则版本。
- 草案与正式建议分表：只有用户确认后的草案才写入 `sport_recommendation`，草案本身有 `PENDING`/`CONFIRMED`/`DISCARDED`/`EXPIRED` 生命周期。
- 知识库分为文档、分块、索引版本三张表；同一 scope 最多一个 active 索引版本。
- 软删除只用于三张表：`sys_user`、`ai_conversation`、`knowledge_document`；其余业务表不加 `deleted_at`。
- 主键使用 `BIGINT UNSIGNED`，Go 侧按字符串输出 ID，避免 JavaScript 数值精度丢失；金额/健康数值使用 `decimal.Decimal`，禁止 float。
- 时间统一按 UTC 存储。

### 12.3 演示数据

`backend/cmd/seed` 可以生成三个确定性的演示用户（数据正常、数据不完整、无档案），用于本地联调。默认 dry-run，必须显式加 `-yes` 才写库；公开命令只允许数据库名以 `_dev` 或 `_demo` 结尾，库名包含 `test` 或 `prod` 会被直接拒绝（`_test` 库仅供内部测试调用，不对 CLI 开放）。演示账号与口令仅用于本地开发，具体说明见 [docs/seed.md](docs/seed.md)，README 不展示任何口令。

注意：现有部分测试库未应用 `000006_sport_recommendation_draft` 迁移，运动草案确认保存链路在这些库上无法完成端到端验证；部署或验收前应先执行全部迁移。

---

## 13. 项目目录结构

```text
ai_health/
├── backend/                       # Go 服务端（独立 module: ai_health）
│   ├── cmd/
│   │   ├── api/                   # HTTP 服务入口
│   │   ├── migrate/               # 迁移入口
│   │   └── seed/                  # 本地演示数据
│   ├── configs/config.yaml        # 默认配置（密钥字段留空）
│   ├── internal/
│   │   ├── config/                # 配置加载与生产目标校验
│   │   ├── bootstrap/             # 依赖装配
│   │   ├── router/                # 路由注册
│   │   ├── handler/               # HTTP 处理器
│   │   ├── service/               # 业务逻辑
│   │   ├── repository/            # 数据访问
│   │   ├── model/entity/          # 表映射
│   │   ├── dto/                   # 请求/响应 DTO
│   │   ├── middleware/            # 认证、内部令牌、限流等
│   │   ├── ai/                    # LLM 客户端
│   │   ├── rag/                   # RAG 客户端
│   │   └── pkg/                   # 通用工具与错误码
│   ├── migrations/                # golang-migrate 版本脚本
│   ├── go.mod
│   └── Dockerfile
├── frontend/                      # Vue 3 + TypeScript 前端
│   ├── src/
│   │   ├── api/                   # 接口封装
│   │   ├── components/            # 公共组件与业务组件
│   │   ├── layouts/               # 应用布局
│   │   ├── router/                # 路由
│   │   ├── stores/                # Pinia 状态
│   │   ├── styles/                # 设计令牌与 Element Plus 主题
│   │   ├── types/                 # 类型定义
│   │   ├── utils/                 # 请求、格式化、校验
│   │   └── views/                 # 页面
│   ├── package.json
│   ├── vite.config.ts
│   ├── nginx.conf
│   └── Dockerfile
├── rag/                           # Python RAG 检索服务
│   ├── app/                       # FastAPI 应用
│   ├── tests/                     # pytest
│   ├── data/models/               # 本地模型（不随镜像发布）
│   ├── data/indexes/              # 本地索引（不随镜像发布）
│   ├── requirements.txt
│   ├── requirements-dev.txt
│   └── Dockerfile
├── deploy/
│   ├── docker-compose.yml         # 六服务编排
│   ├── nginx.conf                 # Web 容器 nginx 配置
│   └── .env.example               # 部署环境变量模板（不含真实密钥）
├── docs/                          # 架构、接口、数据库、AI、隐私与阶段报告
├── Makefile                       # 常用开发命令
└── README.md
```

---

## 14. 开发环境要求

| 组件 | 要求 | 说明 |
| --- | --- | --- |
| Go | 1.27.4（≥1.27） | `backend/go.mod` 声明 `go 1.27.4` |
| Node.js | 22.x LTS（最低 20） | 前端构建与本地开发服务器 |
| npm | 10+ | 使用仓库 `package-lock.json` |
| Docker | 24+ | 容器化部署 |
| Docker Compose | v2 | 六服务编排 |
| MySQL | 8.0 | 本地已安装实例也可复用 |
| Redis | 7 | 登录限流、令牌白名单与通用限流必需 |
| Python | 3.11 或 3.12 | 仅在本地运行 RAG 服务时需要；项目在 3.12.10 验证 |
| 磁盘 | 视是否本地运行 RAG 而定 | 向量与重排模型合计约数 GB；不运行 RAG 时不需要 |

开发环境可以是 Windows + GoLand，也可以是 Linux/macOS；容器部署镜像统一基于 Linux。

---

## 15. Docker 六服务部署架构

| 服务 | 镜像/构建 | 端口 | 依赖 | 数据卷/挂载 | 作用 |
| --- | --- | --- | --- | --- | --- |
| `mysql` | `mysql:8.0` | 3306（`MYSQL_PORT`） | 无 | `mysql-data` | 业务数据库 |
| `redis` | `redis:7-alpine` | 6379（`REDIS_PORT`） | 无 | `redis-data` | 限流与令牌白名单 |
| `migrate` | `migrate/migrate:v4.17.1` | 无 | mysql healthy | `backend/migrations` 只读 | 一次性执行迁移 |
| `api` | 构建 `backend/` | 8080（`API_PORT`） | migrate 完成、redis healthy | 无 | Go HTTP 服务 |
| `rag` | 构建 `rag/` | 18082（仅容器网络） | api healthy | `rag/data/models`、`rag/data/indexes` 只读 | RAG 检索 |
| `web` | 构建 `frontend/` | 宿主 `${WEB_PORT:-80}` → 容器 8080 | api | `deploy/nginx.conf` 只读 | 静态资源与 `/api` 反向代理 |

启动依赖顺序：`mysql → migrate → api → rag`，同时 `redis → api`，`web → api`。注意是 rag 依赖 api，而不是 api 依赖 rag。

部署要点：

- `deploy/docker-compose.yml` 中两个 RAG 内部令牌使用 `${VAR:?}` 写法；未在 `deploy/.env` 中设置时 Compose 直接报错退出，属于有意的 fail-closed。
- 模型和索引不打包进镜像。首次部署前需要在宿主机准备 `rag/data/models` 与 `rag/data/indexes`；缺少嵌入模型时检索无法工作。
- 全新部署如果没有 active 索引，知识问答不可用；需要先导入知识文档并构建、激活索引。
- MySQL 与 Redis 的密码、JWT 密钥、RAG 内部令牌必须在部署前通过 `.env` 覆盖模板值；不要提交真实的 `deploy/.env`。
- 仓库默认没有配置 HTTPS、负载均衡、备份和高可用；生产化需要额外的网关与运维配置。

---

## 16. 配置说明

### 16.1 后端环境变量

配置文件为 `backend/configs/config.yaml`，敏感字段默认留空，由环境变量注入。

| 变量 | 说明 | 默认/要求 |
| --- | --- | --- |
| `AIH_SERVER_MODE` | Gin 运行模式 | `debug`/`release` |
| `AIH_MYSQL_DSN` | MySQL DSN | 必须提供 |
| `AIH_REDIS_ADDR` | Redis 地址 | 默认 `127.0.0.1:6379` |
| `AIH_REDIS_PASSWORD` | Redis 密码 | 默认空 |
| `AIH_JWT_SECRET` | JWT 签名密钥 | 生产必须提供，长度至少 32 字节 |
| `AIH_AI_ENABLED` | 是否启用 AI | 默认启用 |
| `AIH_INTERNAL_TOKEN` | Go 校验 RAG 回调的内部令牌 | 与 RAG 的 `RAG_GO_INTERNAL_TOKEN` 相同 |
| `AIH_RAG_BASE_URL` | RAG 服务地址 | 默认 `http://127.0.0.1:18082` |
| `AIH_RAG_INTERNAL_TOKEN` | Go 调用 RAG 的内部令牌 | 与 RAG 的 `RAG_INTERNAL_TOKEN` 相同 |
| `AIH_RAG_RERANK_ENABLED` | 是否启用 Rerank | 默认关闭 |

`AIH_AI_CALLCOUNTER_LIMIT` 已停用；设置该变量会导致启动失败，请勿使用。

### 16.2 前端环境变量

| 变量 | 说明 |
| --- | --- |
| `VITE_PROXY_TARGET` | 本地 Vite 开发代理目标，默认 `http://127.0.0.1:8080` |

生产构建的接口路径由 nginx 反向代理，不需要把后端地址写死到前端代码。

### 16.3 Redis 约定

- 默认不配置 Redis AUTH，只在受信网络内使用；生产环境应按部署要求增加访问控制。
- DB 0 用于业务限流、登录失败计数与 JWT 白名单。
- DB 15 保留不使用、不清理。
- 测试隔离可使用 DB 1，但需要外部 YAML 指定；该运行时路径当前未验证。
- 禁止执行 `FLUSHDB`、`FLUSHALL` 等会清空共享缓存的命令。

### 16.4 RAG 环境变量

| 变量 | 说明 |
| --- | --- |
| `RAG_INTERNAL_TOKEN` | RAG 校验 Go 请求的入站令牌 |
| `RAG_GO_INTERNAL_TOKEN` | RAG 回调 Go 时发送的出站令牌 |
| `RAG_GO_BASE_URL` | RAG 回调 Go 的地址（Compose 内为 `http://api:8080`） |
| `RAG_INDEX_ROOT` | 索引根目录（Compose 内为 `/app/data/indexes`） |
| `RAG_EMBEDDING_MODEL_PATH` | 嵌入模型路径 |
| `RAG_RERANK_MODEL_PATH` | 重排模型路径 |
| `RAG_RERANK_ENABLED` | 是否启用重排 |
| `RAG_RERANK_PRELOAD` | 是否在启动时预加载重排模型 |

### 16.5 密钥与配置安全

- 仓库中的 `backend/configs/config.yaml` 和 `deploy/.env.example` 只保留空值或占位值，不包含真实密钥。
- JWT Secret、数据库凭证、RAG 内部令牌只放在本机 Secret 文件或部署环境中；问安不使用模型 API Key。
- 不要把 `.env`、密钥、证书或健康数据写进报告、日志、截图或 README。

---

## 17. 本地启动、RAG 启动及 Docker 运行说明

### 17.1 本地最小启动（不使用 Docker 运行后端与前端）

前置：本机已有 MySQL 8 与 Redis 7，并已创建空数据库。

```bash
# 1. 执行数据库迁移（mysql:// DSN 与 GORM DSN 写法不同）
cd backend
go run ./cmd/migrate -path migrations -database "mysql://root:your_password@tcp(127.0.0.1:3306)/ai_health?multiStatements=true"

# 2. 启动后端（离线模式使用 mock，不调用真实 AI）
#    AIH_JWT_SECRET 至少 32 字节，AIH_MYSQL_DSN 使用 GORM DSN
export AIH_MYSQL_DSN="root:your_password@tcp(127.0.0.1:3306)/ai_health?charset=utf8mb4&parseTime=True&loc=UTC"
export AIH_JWT_SECRET="replace-with-at-least-32-bytes"
export AIH_REDIS_ADDR="127.0.0.1:6379"
go run ./cmd/api

# 3. 启动前端（另开终端；默认 5173，/api 代理到 8080）
cd frontend
npm install
npm run dev
```

Windows PowerShell 将 `export` 换成 `$env:NAME="..."` 即可。

登录账号：前端提供注册页 `/register`（PHASE 29）。开发环境也可以：

- 使用 `backend/cmd/seed` 生成演示用户（库名需以 `_dev` 或 `_demo` 结尾）；或
- 调用 `POST /api/v1/auth/register` 注册（后端默认绑定 `user` 角色），注册后即可登录。

生产环境不预置管理员账号，账号开通与角色分配应由管理员受控完成。

### 17.2 本地启动 RAG 服务

前置：Python 3.11 或 3.12，并已准备嵌入模型与索引数据。

```bash
cd rag
python -m venv .venv
# Windows: .venv\Scripts\activate
# Linux/macOS: source .venv/bin/activate
pip install -r requirements-dev.txt

export RAG_INTERNAL_TOKEN="go-to-rag-token"
export RAG_GO_INTERNAL_TOKEN="rag-to-go-token"
export RAG_GO_BASE_URL="http://127.0.0.1:8080"
export RAG_INDEX_ROOT="data/indexes"
export RAG_EMBEDDING_MODEL_PATH="data/models/bge-small-zh-v1.5"
# 可选：export RAG_RERANK_MODEL_PATH="data/models/bge-reranker-base"
# 可选：export RAG_RERANK_ENABLED=true
uvicorn app.main:app --host 127.0.0.1 --port 18082
```

同时给 Go 后端配置：

```bash
export AIH_INTERNAL_TOKEN="rag-to-go-token"
export AIH_RAG_INTERNAL_TOKEN="go-to-rag-token"
export AIH_RAG_BASE_URL="http://127.0.0.1:18082"
```

两对令牌必须按方向配对；本地可分别取相同值，但不要混用方向。RAG 未启动时后端仍可运行，只是知识问答会返回明确的检索失败。

三个容易踩的点：

- **端口必须是 18082**。`backend/configs/config.yaml` 的 `rag.base_url` 固定指向 `http://127.0.0.1:18082`；写成 1808 之类的其他端口时，后端连不上，问安返回 503（业务码 70008/60002），而 RAG 自己的日志里看不到任何请求。
- **PowerShell 的 `$env:` 只对当前窗口有效**。新开终端要重新设置 `RAG_INTERNAL_TOKEN`；两对令牌必须与后端一一对应（`RAG_INTERNAL_TOKEN` ↔ `AIH_RAG_INTERNAL_TOKEN`，`RAG_GO_INTERNAL_TOKEN` ↔ `AIH_INTERNAL_TOKEN`）。
- **RAG → Go 的内部回调不走系统代理**。`rag/app/clients/go_client.py` 用 `httpx.Client(trust_env=False)` 显式关闭代理继承；本机开着全局代理（例如 `127.0.0.1:7897`）时，这一行是必需的，改成默认值会让回调被代理拦截成 502。

### 17.3 知识库入库与索引构建（问安可用性的前置条件）

问安只回答「已审核 + 进入 active 索引」的公共知识；没有索引时任何问题都会走"资料不足"拒答。

```bash
# 1. 导入公共语料（示例：基础语料 + 2026-12-01 扩展语料，均在同一张库上执行）
mysql -uroot -p ai_health_dev < deploy/knowledge/real-corpus-seed.sql
mysql -uroot -p ai_health_dev < deploy/knowledge/corpus-expansion-2026-12-01.sql

# 2. 重建并激活索引：RAG 调 Go 创建版本 → 拉合格切片 → 建 FAISS+BM25 → 回写 → 激活
curl -X POST http://127.0.0.1:18082/internal/v1/index/build \
  -H "X-Internal-Token: $env:RAG_INTERNAL_TOKEN"

# 3. 校验当前 active 版本
curl "http://127.0.0.1:8080/internal/v1/knowledge/index/versions/active?scope=public" \
  -H "X-Internal-Token: $env:AIH_INTERNAL_TOKEN"
```

- 进索引的切片必须同时满足：`chunk.status=active`、`chunk.document_version=document.version`、文档 `status=active`、`review_status=approved`、`visibility=public`、`owner_user_id IS NULL`。
- 每次构建都会生成新版本号并自动激活，旧版本转 `retired`；索引目录 `rag/data/indexes/public/<版本号>/` 保留不删。
- 只有 FAISS、没有 `bm25.index` 的旧版本（Step 3B 之前）仍可用，但会降级为纯向量检索，相关性门控的灰区 `[0.55,0.58)` 不再放行，稍微换个问法就容易落到"资料不足"。
- Docker 部署时索引目录以读写方式挂载，容器内可直接执行第 2 步；若坚持只读挂载，必须在宿主机先建好索引再启动容器。

### 17.4 Docker Compose 全栈启动

```bash
# 1. 准备部署环境变量（不要提交 deploy/.env）
cp deploy/.env.example deploy/.env
# 至少设置：MySQL 密码、JWT_SECRET（>=32 字节）、
# RAG_INTERNAL_TOKEN、RAG_GO_INTERNAL_TOKEN（两个不同的随机值），
# Compose API 固定使用本地 Mock Provider，不需要模型 Key。

# 2. 准备 RAG 模型（rag/data/models）；索引可在容器启动后按 17.3 重建
#    （rag/data/indexes 以读写方式挂载，容器内可直接构建）

# 3. 构建并启动六个服务
docker compose -f deploy/docker-compose.yml up -d --build

# 4. 查看服务状态与日志
docker compose -f deploy/docker-compose.yml ps
docker compose -f deploy/docker-compose.yml logs -f api
```

访问入口：`http://localhost:${WEB_PORT}`（默认 WEB_PORT=80）；后端健康检查 `http://localhost:8080/healthz`（8080 为 `API_PORT` 默认值，自定义端口时以实际映射为准）。迁移由 `migrate` 服务自动执行。

首次部署注意：

- 没有 active 知识库索引时，知识问答不可用；需要先准备文档并构建、激活索引。
- 缺少任一 RAG 内部令牌时 Compose 会直接失败，这是预期行为。
- 问安使用本地 RAG 与模板回答；当前部署不会访问外部模型。

### 17.5 常见问题

| 现象 | 排查方向 |
| --- | --- |
| 后端启动失败，提示 JWT 密钥不足 | `AIH_JWT_SECRET` 至少 32 字节 |
| `/healthz` 返回 503 | Redis 未启动或不可连接 |
| 登录返回「尝试次数过多」 | 登录失败计数按客户端 IP 记在 Redis（`aihealth:login:fail:<ip>`）；清掉本次开发产生的计数键，或静默等待 15 分钟 |
| 问安返回 503 / 业务码 70008 | RAG 未启动、端口不是 18082、内部令牌不匹配；先看 RAG 日志里有没有收到 `POST /internal/v1/retrieval/hybrid` |
| 问安总是回答「资料不足」 | 没有 active 索引，或问题超出知识库主题；按 17.3 入库并重建索引 |
| 知识库有文档但检索不到 | 文档或切片不满足 17.3 的过滤条件，或 active 版本仍指向旧索引 |
| 知识问答失败 | RAG 服务未启动、内部令牌不匹配、索引未激活或索引校验和异常 |
| 运动建议提示数据不足 | 没有运动配置或没有最近 90 天相关健康数据；按页面提示先完善配置/记录 |
| 草案确认保存失败 | 数据库未应用 `000006_sport_recommendation_draft` 迁移 |
| 前端接口 404 | Vite 代理目标或 nginx `/api` 反向代理配置不正确 |

---

## 18. 测试、阶段验收及 NOT VERIFIED 清单

### 18.1 本地验证命令

```bash
# 后端：编译 + 静态检查 + 单元测试
# 数据库集成测试必须使用独立 _test 库，并串行执行；测试可能重建表。
cd backend
go build ./...
go vet ./...
AIH_TEST_MYSQL_DSN="root:your_password@tcp(127.0.0.1:3306)/ai_health_test?charset=utf8mb4&parseTime=True&loc=UTC" \
  go test ./... -count=1 -p 1

# 前端：类型检查 + 生产构建
cd frontend
npm install
npm run type-check
npm run build

# RAG：Python 测试
cd rag
python -m pytest
```

前端另有 `scripts/*.test.ts` 纯逻辑测试，可由当前 Node 版本直接运行，不依赖浏览器。

### 18.2 阶段验收状态

以下状态来自各阶段报告原文，不代表整个项目已经最终验收通过：

| 阶段 | 结论 | 范围与说明 |
| --- | --- | --- |
| FINAL-DELIVERY-FINAL（2026-11-30） | **CONDITIONAL PASS** | 源码/迁移/文档口径统一；答辩 PPTX/PDF 已按离线口径重制为 16 页并核验文本与页面；Go 与前端自动化通过。浏览器交互、活动 RAG、Python 测试、数据库/容器运行态仍为 NOT VERIFIED |
| UX-03（2026-11-30） | CONDITIONAL PASS | Go/前端自动化通过；页面交互、活动 RAG 未验证，详见 UX-03 报告 |
| CLEANUP-01/02（2026-11-30） | CONDITIONAL PASS | 在线额度运行链路移除；历史 Migration/字段与旧镜像保留 |
| PHASE16 | **BLOCKED**（历史） | 检索评分依据不足、缺少经验证的相关性阈值；已被 PHASE16-R1/FINAL-DELIVERY 的实测门控取代 |
| PHASE16-FINAL | CONDITIONAL PASS | 5 文档/18 切片、血脂文档、双通道门控、docKey 与引用测试；RAG 镜像待后续同步 |
| FINAL-DELIVERY | CONDITIONAL PASS | RAG p16final、19 表 GORM 测试修复、六服务与核心业务验收；Web 旧镜像、真实 DeepSeek/Rerank 未验证 |
| PHASE25-R1 | CONDITIONAL PASS | `aihealth-rag:p25` 构建成功；G1 镜像缓存卫生发现问题（`__pycache__` 未排除），G2 `.env` 类文件扫描 NOT VERIFIED |
| PHASE26 | PASS（范围自限） | G1 静态修复与 G2 路径级扫描完成；未重建镜像，结论仅限该范围 |
| PHASE26-R1 | CONDITIONAL PASS | `p26` 构建成功、`/app` 缓存清理通过；全镜像字面零缓存未满足 |
| PHASE27 | CONDITIONAL PASS | 13 个页面、三视口 71 张截图、控制台 0 error；AI 成功回答与引用 NOT VERIFIED；运动草案确认保存 NOT VERIFIED；移动端记录表卡片内横滚 |
| PHASE28（历史 RAG 索引阶段） | PASS | FAISS + BM25 + RRF、12 个真实索引只读加载、legacy 降级修复、171 项测试通过 |
| PHASE 28（FINAL-DELIVERY closure） | CONDITIONAL PASS | Web p28 源码同步与 Playwright 六页面通过；临时缓存/2 个无引用项目镜像清理；DeepSeek 前置检查完成但未执行真实调用；详见 `docs/phase-28-final-delivery-closure-2026-11-28.md` |
| PHASE 29（FINAL GAP CLOSURE） | CONDITIONAL PASS | 真实 DeepSeek 前置核查 BLOCKED（0 次调用）；Rerank 实测后 KEEP_DISABLED；注册页与 AI 历史会话 UI 补齐；4 篇知识文档来源 UNVERIFIED；Go/Python/前端/Mock Gate/Docker 全栈回归通过；详见 `docs/phase-29-final-gap-closure-2026-11-28.md` |
| PHASE29（历史 RAG 启动编号） | CONDITIONAL PASS | `aihealth-rag:p26` 真实启动、12 索引加载、Hybrid/vector 真实 HTTP；legacy 降级、生产内部 Token、真实 Go API 联调未完成 |
| PHASE 30（历史快照） | PASS（范围自限） | 当时包含在线额度的阶段实现；其在线咨询功能已由后续离线化清理移除，报告仅保留历史证据 |
| PHASE30（历史 RAG 启动编号） | CONDITIONAL PASS | 六服务真实启动、迁移真实执行、Go API 与 RAG 真实联调、Web nginx 代理、持久化重启；生产内部 Token、真实语料、真实 DeepSeek、Rerank 启用未验证 |

当前整体状态为 **CONDITIONAL PASS（最终交付整理）**：以 [FINAL-DELIVERY-FINAL 报告](docs/final-delivery-final-2026-11-30.md) 为准。主体交付完整且口径一致；浏览器交互、活动 RAG、Python 测试、数据库/容器运行态仍为 NOT VERIFIED。PHASE30 及此前的 PASS/运行态结果均为对应历史基线证据，不代表当前部署状态；在线咨询现已移除。

### 18.3 NOT VERIFIED 清单

以下事项没有在当前仓库证据中被验证，后续不得写成已完成：

1. 远程模型调用已由 PHASE35 移除；当前系统没有 DeepSeek 在线调用验收路径。
2. 生产环境内部 Token：Go 与 RAG 两个方向的真实生产令牌未验证。
3. Rerank 启用路径：默认关闭（PHASE 29 已做受控对比并决定保持关闭）；启用后的端到端效果与并发降级仍未验证。
4. Python RAG 测试：最后可引用的 187 项通过结果来自 2026-11-28 历史基线；本次最终交付复核未重跑，当前代码上的 Python 测试状态为 NOT VERIFIED。
5. 运动草案确认保存链路：已通过 API 冒烟与 Go DB 集成测试；历史测试库 schema 恢复问题已在 FINAL-DELIVERY 修复。
6. 管理员前端：后端接口存在，但前端没有实现；注册页面与 AI 历史会话 UI 已于 PHASE 29 补齐。
7. 移动端记录表：当前在卡片内横向滚动，未做到完整无横滚展示。
8. 平板部分页面的单独视觉验收：PHASE27 覆盖了主要页面，但未对每个页面单独截图验证。
9. Redis DB1 测试隔离运行时：需要外部 YAML，当前未验证。
10. 生产化能力：TLS、反向代理安全头、备份、监控、高可用与容量规划均未实现或未验收。

此外，历史阶段报告可能包含本机开发用户名、本地绝对路径或演示口令。本 README 不作为公开安全审查通过的证明；公开或投稿前需要对历史报告做独立脱敏评估，不能把整个仓库描述为已完成公开安全审查。

---

## 19. 已知限制、后续方向及毕业设计说明

### 19.1 已知限制

1. 知识问答依赖 RAG 服务与 active 索引；没有可用索引时无法回答知识问题。
2. 远程模型调用能力已在 PHASE35 移除；当前 API Provider 固定为本地 Mock，问安默认知识问答走离线 RAG。
3. 相关性门控已实施并在当前 5 文档/18 切片上实测（34 条校准 0 误杀/0 误放行）；语料或模型变化后必须重新校准，阈值不是通用结论。
4. Rerank 默认关闭；PHASE 29 对比显示 Top-1 提升 3/22 但延迟约 94×，决定 KEEP_DISABLED。
5. 生产环境内部 Token 已通过只读文件注入并用于 API↔RAG 实际通信，但尚未做外部 KMS 托管；部署时必须自行生成并保护两个方向的令牌。
6. 没有管理员前端；注册页已提供（PHASE 29），账号开通也可依赖管理员或开发 seed。
6.1 PHASE 30 未执行物理断网隔离（避免破坏 Docker 内部 DNS）；离线路径以“无 Provider 调用、无预算增量、无在线额度变化”的代码与运行态证据验证，物理断网属于 NOT_VERIFIED。
7. 运动草案确认保存已通过 API 冒烟与 Go DB 集成测试；前端确认按钮的浏览器自动化仅验证到页面加载与登录。
8. 移动端健康记录表在卡片内横向滚动，尚未提供完整的移动端卡片式记录展示。
9. Redis 是硬依赖且默认未启用 AUTH；生产网络隔离与访问控制需要另行设计。
10. 单机 Compose 部署没有高可用、TLS、自动备份和监控告警。
11. 历史阶段报告包含本地开发痕迹，公开前需要独立脱敏评估。
12. 本项目不是医疗器械，不提供诊断、处方或治疗建议。

### 19.2 后续方向

- 如需重新引入远程模型，须由新的阶段授权重新评估，不属于当前项目部署能力。
- 扩充并维护真实中文健康知识语料与索引；语料变化后重新跑 34 条校准集并校准门控。
- 验证 Rerank 启用路径、失败回退与效果。
- 完成生产内部 Token 的 KMS 托管、TLS、反向代理安全头、备份与监控。
- 增加管理员前端与账号开通流程，完善角色和权限管理界面。
- 补齐前端草案确认按钮与 AI 问答真实回答的浏览器端到端验收，并完善移动端记录表。
- 在不改变个人数据最小化和逐次授权语义的前提下，评估更多健康数据来源与可穿戴设备接入。

### 19.3 毕业设计说明

本项目是个人毕业设计工程实践，重点在于展示一个可运行的智能健康管理平台如何把业务功能、数据安全、AI 检索增强与工程可验证性结合起来。

- 已实现的功能以源码和阶段证据为准；未验证事项已在第 18 章明确列出。
- 本项目不声称通过医疗器械认证，不提供临床决策支持。
- 项目中的演示数据、演示账号与本地配置仅用于开发和答辩演示，不应作为生产数据。
- 历史阶段报告保留各自基线与适用范围；阅读时应区分 VERIFIED、NOT VERIFIED 与 BLOCKED。
