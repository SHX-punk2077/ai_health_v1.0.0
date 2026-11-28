# PHASE27 前端 UI/UX 视觉统一与体验优化 执行报告

- 阶段：PHASE27
- 日期：2026-11-28
- 执行通道：DeepSeek Harness（DSH）根 Agent + 2 个并行子 Agent（健康页、运动页）
- 阶段性质：仅前端 UI/UX 视觉与交互改造，未修改数据库 Schema、Migration、后端 API 契约、认证与业务语义
- 唯一主报告：本文件（证据位于 docs/phase27-evidence/）

## 一、阶段结论

结论：**CONDITIONAL PASS（核心目标达成，存在明确受限验证项）**。

已达成：

1. 建立统一的 Clinical Intelligence 设计体系：设计 Token（颜色/字体/间距/圆角/阴影/布局/动效）+ 基础样式 + Element Plus 组件主题覆盖，全站页面统一使用同一套变量，未新增 UI 依赖。
2. 完成全部现有页面的视觉升级：登录页、健康总览、健康档案、健康记录、运动概览、运动配置、生成运动建议、建议历史、建议详情、运动知识库、AI 健康助手、个人设置（新增）、404。路由语义未变。
3. 建立公共组件体系：PageHeader、StatCard、SectionCard、EmptyState、LoadingState、ErrorState、StatusIndicator、TrendChart、SourceCitation、SideNav，并统一重写 DefaultLayout；健康/运动模块拆分为可复用面板组件。
4. 交互真实可用：登录/退出登录、健康档案与记录增删改查、删除二次确认、表单校验、AI 逐次授权（同意/拒绝）、运动建议两阶段授权与风险门控、失败重试与错误提示均经真实浏览器操作验证。
5. 三视口真实浏览器验收：1440×900、768×1024、390×844，共 71 张截图；关键页面无整体横向溢出，浏览器控制台 0 error、0 未捕获异常、0 失败请求（AI 预期内后端 503 除外，且 UIS 已显式呈现失败与重试）。
6. 前端类型检查、生产构建与既有 Node 直跑测试全部通过：TYPECHECK_EXIT=0、BUILD_EXIT=0、health-utils 9 项、request-error 5 项、sport-utils 11 项全部通过。

未完全验证项（详见第十二章）：

1. AI 知识问答的「成功回答 + 引用来源」渲染无法取得真实成功链路证据：本地 RAG Sidecar 可启动，但可用测试库中 active 索引的数据库 checksum 与磁盘索引产物不一致，检索稳定返回 503（INDEX_UNAVAILABLE）。未使用静态伪造数据替代，AI 成功回答与引用来源展示标记 NOT_VERIFIED；已真实验证的 AI 页面状态包括欢迎态、个人咨询授权面板、拒绝授权、失败与重试。
2. 运动建议「低风险生成待确认草案 → 确认并保存 → 历史详情」完整链路未验证：可用测试库均未应用 000006 迁移（sport_recommendation_draft 表不存在），服务端生成草案会 500。已真实验证两阶段授权、拒绝、无配置/数据不足时的只读分析结果与安全提示。
3. 移动端健康记录表格采用「卡片内横向滚动」方案，390px 下需左右滑动才能看到全部列，属于记录表格移动方案的已知限制（页面本身无横向溢出）。
4. 平板视口覆盖了健康总览、健康记录、AI 助手、运动概览/建议/历史；健康档案、个人设置平板视口仅通过响应式规则与移动/桌面端截图间接验证，未单独截图。

## 二、只读检查与原有前端架构

### 2.1 技术栈（改造前）

- Vue 3.5 + TypeScript 5.6 + Vite 5 + vue-router 4 + Pinia + Axios + Element Plus 2.8.8。
- 构建：vue-tsc --noEmit && vite build；无 ESLint 配置文件、无组件测试框架；scripts/*.test.ts 为 Node 直跑纯逻辑测试。
- 入口：frontend/src/main.ts 引入 element-plus 全量 CSS 与 zh-cn locale，再引入 src/styles/index.css（覆盖顺序正确）。
- 请求封装：frontend/src/utils/request.ts（axios，baseURL /api/v1，30s 超时，Bearer Token 注入；业务 code 20001/20002/20003 清登录态并跳转 /login，20005 无权限提示；HTTP 401/403 统一处理）。
- 认证：localStorage 存取 accessToken（utils/auth.ts），路由守卫仅校验 token，无角色/权限路由；Pinia user store 提供 isLogin/hasPerm。
- 开发代理：vite.config.ts 将 /api 代理到 VITE_PROXY_TARGET 或 http://127.0.0.1:8080。
- Docker Web 镜像：frontend/Dockerfile 两阶段构建（node:22-alpine 构建，nginx:1.27-alpine 运行，监听 8080、非 root 用户、/healthz 健康检查）；deploy/nginx.conf 提供 history 路由回退与 /api 反向代理；deploy/docker-compose.yml 保持 mysql/redis/migrate/api/rag/web 六服务拓扑，本阶段未改动。

### 2.2 改造前页面清单（以真实路由为准）

| 路由 | 视图 | 改造前状态 |
|---|---|---|
| /login | views/login/LoginView.vue | Element 卡片 + 蓝色渐变背景；含「请先调用 /api/v1/auth/register 注册」技术性提示 |
| /dashboard | views/dashboard/DashboardView.vue | 仅 4 张静态入口卡 + 当前账号 descriptions，无任何真实数据请求 |
| /health/profile | views/health/ProfileView.vue | 单页聚合档案/记录/详情/趋势，蓝灰手写风；无 tab 结构 |
| /sport | views/sport/SportHomeView.vue | 运动概览，旧 Element 卡片 |
| /sport/config | SportConfigView.vue | 运动配置表单 |
| /sport/advice | SportAdviceView.vue | 生成建议 + 两阶段授权 |
| /sport/history | SportHistoryView.vue | 建议历史列表 |
| /sport/history/:id | SportAdviceDetailView.vue | 建议详情只读快照 |
| /sport/library | SportLibraryView.vue | 运动类型/知识/疾病字典 |
| /ai/chat | views/ai/ChatView.vue | 普通聊天布局，无独立 AI 工作区 |
| 404 | views/error/NotFound.vue | el-result 简版 |

不存在注册页、个人设置页、系统偏好页；未虚构新增页面。

### 2.3 改造前公共组件与样式

- 布局：layouts/DefaultLayout.vue，el-container + 208px #001529 深蓝侧栏 + 56px header，移动端 el-drawer；header 仅用户名下拉（退出登录）。
- 业务组件：components/sport/RecommendationView.vue、RiskNotice.vue、RiskBadge.vue、SymptomPicker.vue。
- 样式：src/styles/index.css 仅 30 行（--app-header-height 56px 与 .page-container/.page-card），其余依赖 Element Plus 默认蓝色主题。

### 2.4 原有业务契约（本阶段必须保持不变，已全部保留）

- AI 三种意图固定：KNOWLEDGE_QA / PERSONAL_HEALTH / SPORT_RECOMMENDATION。
- 个人健康咨询逐次授权：未授权时服务端返回 consentRequired + dataCategories，前端展示授权面板；同意后以 healthDataConsent=true 重发同一问题；拒绝时本地提示「本次请求未读取个人健康数据」，不发起读取个人数据的请求。UI 未绕过任何后端校验。
- 运动建议两阶段授权与风险门控：未授权只返回所需数据类别；low 风险才展示运动计划；medium/high/unknown 不展示计划并给出相应提示；草案 24 小时有效，确认后才写入正式建议。
- 健康档案/记录：22 字段档案、记录指标空值语义（空值表示未记录，不补 0）、删除为物理删除、趋势查询最多 366 天。
- 认证与权限：未修改 JWT、守卫、权限语义；密码修改后旧令牌失效由后端保证。

## 三、最终设计规范

### 3.1 设计 Token（frontend/src/styles/tokens.css）

- 品牌色：深林绿 --brand-forest-700 #174F46（主色）、--brand-teal-600 #258C80（AI/交互强调）、--brand-sage-100 #E7F0EA（浅底）、--brand-ivory #F7F8F4（页面底色）。
- 中性色：--neutral-0/25/50/100/400/500（#64748B）/600/700/800/900（#17211E）；边框 --neutral-border #E5EAE6。
- 状态色：success/warning/danger/info 各含 strong/soft/border 三档，均为低饱和。
- 字体：--font-sans（PingFang SC / HarmonyOS Sans / Microsoft YaHei / Noto Sans SC 系统栈，不下载网络字体，保证中文覆盖）、--font-number（等宽数字组合）；字号 --fs-11 至 --fs-34 七级、行高 tight/normal/relaxed。
- 间距：--sp-1 至 --sp-10（4/8/12/16/20/24/32/40/48/64px）；圆角 --radius-xs 6 至 --radius-pill 999；阴影 --shadow-xs/sm/md/lg 与焦点环 --ring-focus。
- 布局：--layout-sidebar-width 252px、折叠 76px、--layout-header-height 64px、--layout-content-max 1360px、--layout-page-gutter 32px。
- 动效：--ease-out 与 --dur-fast/base/slow，仅用于 hover/focus/进入态，无装饰性循环动画。

### 3.2 基础样式与 Element Plus 主题（base.css / element.css）

- base.css：盒模型重置、body 底色与字体、中文排版行高、滚动条、焦点可见性、页面容器 .app-page、12 列网格 .app-grid、通用工具类（.eyebrow/.muted/.faint/.surface/.divider）、骨架屏 shimmer。
- element.css：主色映射深林绿（含 light-3/5/7/8/9 与 dark-2），按钮（默认 min-height 38px、圆角 12px、primary hover 深绿 + 阴影、focus-visible 焦点环）、输入框/选择器/文本域（1px 边框 + 青绿 focus 环）、卡片（圆角 16、无重阴影）、表格（表头 #f3f6f2、hover #f1f6f2、数字等宽对齐、表头 12px/600）、弹窗（圆角 16、头/体/脚统一内边距）、提示、标签、分页、描述列表、下拉菜单、Radio/Checkbox、Tabs（active 深绿、active-bar 青绿 3px）。
- 全站颜色只允许通过 var(--*) 使用；业务页面未出现 #hex/rgba 硬编码（子 Agent 自查 0 命中，抽查确认）。

### 3.3 布局与响应式规范

- 桌面（≥1180）：左侧 252px 可折叠导航 + 64px 顶栏（面包屑标题、日期、AI 快捷入口、用户菜单）+ 中央内容区（最大 1360px、页边距 32px）。
- 1024–1180：隐藏侧栏，顶栏显示菜单按钮，抽屉导航。
- ≤1024：内容区单列为主，12 列网格降为 8 列/单列；表格卡片内横滚。
- ≤720：指标卡 2 列、表单单列、操作按钮全宽或 2 列、AI 左侧说明栏隐藏。
- ≤480：进一步压缩内边距，卡片间距 12px。

### 3.4 简体中文规范

- 导航、标题、说明、按钮、表单标签、校验提示、状态反馈、空状态、图表标题/图例、AI 对话、授权说明、设置页全部为简体中文。
- 技术名词仅保留 AI、DeepSeek（未展示）、API 等必要缩写；界面不暴露内部检索策略名、错误堆栈、接口路径。
- 统一日期格式为 YYYY-MM-DD HH:mm；数字使用等宽数字；单位随值展示（如 70.25 kg、118/76 mmHg）。
- 无 Lorem Ipsum、无英文占位文案、无中英重复标签；登录页已删除原 /api/v1/auth/register 技术提示。

## 四、主要页面改造记录

### 4.1 登录页（views/login/LoginView.vue）

- 左侧深林绿品牌区：眉题「临床智能 · 个人健康管理」、主标题、3 条产品能力（个人健康档案、逐次授权、有据可查）、底部免责声明；窄屏隐藏并回落为卡内品牌。
- 右侧白卡表单：账号（用户名/邮箱/手机号）、密码（≥8 位）、提交防重复、成功后按 redirect 跳转（仅接受 / 开头）；失败由统一拦截器给出中文提示。
- 移除注册接口技术提示，改为「账号由系统管理员开通，如忘记密码请联系管理员重置」（未虚构注册入口）。

### 4.2 健康总览（views/dashboard/DashboardView.vue，重写）

- 首屏：问候语（按小时 + 昵称）、中文日期、两个主操作（记录健康数据、生成运动建议）。
- 关键指标区：7 张 StatCard（BMI、身高、体重、血糖、血压、心率、睡眠时长），数据来自 HealthSummary；每张卡标注来源（健康记录/健康档案）与更新时间；缺失指标显示「暂无数据」；血压合并展示 120/76 mmHg。
- AI 入口：深林绿独立面板，中文说明三类能力与逐次授权规则，CTA 进入 AI 健康助手。
- 健康趋势：体重/心率/血糖/睡眠时长切换，按周聚合最近 90 天，TrendChart 使用真实 API points；0 数据与 1 个数据点分别给出空状态说明。
- 运动概览：真实读取运动配置与最近一条已保存建议（目标/每周次数/单次时长/风险标签）；未配置时引导去配置；接口失败显示错误态与重新加载（不伪造数据）。
- 最近健康记录：真实读取最近 5 条，展示测量时间、来源、指标摘要，点击进入记录列表。
- 未建立档案时显示引导条；各区块独立 loading/error/empty，互不阻塞。

### 4.3 健康档案（views/health/ProfileView.vue + components/health/ProfilePanel.vue）

- 顶部隐私提示「健康数据默认不进入 AI 咨询 / 仅本人可见」。
- 「最近指标」7 卡：来自健康记录最新值，缺失时回落到档案并标注来源；BMI 明确注明「仅为身高体重计算结果，不代表整体健康状况」，未造综合健康评分。
- 「档案信息」分组展示 21 项；编辑弹窗保留全部校验（范围、血压收缩压>舒张压、空值语义提示）；保存仅提交修改字段，成功后刷新摘要与趋势。
- 加载骨架、错误重试、空档案引导、无档案时健康记录区的空状态均保留。

### 4.4 健康记录（components/health/RecordsPanel.vue / RecordEditDialog.vue / RecordDetailDrawer.vue）

- 通过 /health/profile?tab=records 进入（健康档案/健康记录双 tab，URL 与 tab 同步，未知 tab 会被清理）。
- 筛选：日期范围 + 指标下拉；列表：测量时间、体重、血压、血糖、心率、来源、操作；空值显示「未记录」。
- 行点击打开详情抽屉（全部 18 项指标 + 来源 + 备注）；新增/编辑弹窗：留空表示未记录、不会补 0，至少填写一项指标校验，血压关系校验，提交后展示服务端 warnings。
- 删除为物理删除，使用中文二次确认弹窗并提示「删除后无法恢复」。分页 pageSize=10，共 92 条记录实测正常。

### 4.5 运动模块（views/sport/ 六页 + components/sport/）

- 运动概览：4 张 StatCard（目标/每周天数/单次时长/已保存建议数）+ 当前配置摘要 + 安全说明 + 知识库入口；未配置时展示配置引导。
- 运动配置：整体替换语义提示、必填与范围校验、偏好类型多选（最多 5 个，仅服务端字典）、限制说明 500 字、右侧当前保存快照与填写说明。
- 生成建议：本次分析依据（当前配置）、症状三态（未填写/明确无症状/有症状多选，明确「未填写不等于确认无症状」）、两阶段授权面板（拒绝不读取数据）、生成结果（风险等级、摘要、计划/Warning、就医提示、草案确认与丢弃）、右侧生成流程与安全说明。
- 建议历史/详情：卡片式列表 + 分页，详情为只读历史快照（风险、配置快照、健康数据快照、规则版本、安全与数据质量提示）。
- 运动知识库：运动类型 / 运动知识 / 疾病注意事项三 tab（与 URL 同步），字典风险等级使用中文文案。
- 保留原有业务语义，未新增打卡/连续习惯追踪，未改变删除行为。

### 4.6 AI 健康助手（views/ai/ChatView.vue，重写为独立工作区）

- 布局：左侧 300px AI 说明栏（能做什么、数据授权说明、免责声明），右侧对话区（整体高度自适应视口）；窄屏隐藏说明栏。
- 欢迎态：3 张真实可点击的中文建议卡（健康知识问答/个人健康咨询/运动建议），点击后走真实 agentChat 请求。
- 消息：用户消息深林绿右侧气泡，助手消息浅色卡片；意图徽标、回答模式（带引用/无资料回答/安全提示/模型回答）、耗时。
- 授权：待授权消息内嵌授权面板，列出 dataCategories；运动意图附带症状三态选择；「拒绝并继续（不读取个人数据）」与「同意本次使用」；同意后重发同一问题，拒绝后本地生成固定中文说明，不触发个人数据读取。
- 回答：知识问答展示引用来源（SourceCitation：文档标题/来源/片段/原因/安全原文链接，仅 http(s)），无引用时明示「未检索到可引用资料」；安全提示、数据不足、需要澄清均有中文提示。
- 运动建议草案：风险等级、计划、注意事项、就医提示、待确认/已确认/已丢弃/已过期状态、确认并保存与丢弃按钮（真实调用后端）。
- 输入区：多行输入、Enter 发送、发送中禁用、待授权时禁用并提示；「清空当前会话」仅清前端状态。
- 未接入真实 DeepSeek 时使用服务端 mock provider，界面未把 Mock 输出伪装成真实 DeepSeek 品牌输出（未展示模型品牌标识）。

### 4.7 个人设置（views/settings/SettingsView.vue，新增路由 /settings）

- 个人资料：昵称（必填）、邮箱（可选，格式校验）、联系电话（可选，格式校验）、用户名只读；仅提交发生变化的字段到 PUT /users/profile；支持「还原修改」。
- 安全设置：当前密码/新密码/确认密码校验（≥8 位、新旧不同、两次一致），调用 PUT /auth/password，成功后提示需重新登录并清理本地登录态跳转登录页。
- 账号信息：头像首字、昵称、用户名、账号状态（正常/已禁用）、角色中文标签。
- 数据授权与隐私：4 条真实说明（健康数据仅本人可见、AI 个人咨询逐次授权、知识问答展示引用来源、运动建议确认后保存）+ 就医免责。
- 快捷入口与安全提示；未虚构后端不支持的开关项。

### 4.8 404（views/error/NotFound.vue）

- 独立品牌化 404：说明、返回健康总览/登录（依登录态）、返回上一页、免责声明。

## 五、公共组件改造记录

新增 frontend/src/components/ui/：

- PageHeader（眉题/标题/说明 + actions）、SectionCard（标题/副标题/操作链接/浅绿底）、StatCard（数值/单位/来源/提示/图标/骨架/空值/点击跳转）、StatusIndicator（状态点 + 语义色）、EmptyState、LoadingState、ErrorState（重试事件）、TrendChart（SVG 折线 + 面积 + 网格 + hover tooltip + ResizeObserver 自适应）。

新增 frontend/src/components/ai/SourceCitation.vue（来源引用卡片，仅渲染 http(s) 链接）。

新增 frontend/src/components/layout/SideNav.vue 并重写 DefaultLayout：分组导航（健康管理、运动健康、智能服务、账号）、可折叠、移动端抽屉、顶部面包屑 + 日期 + AI 快捷键 + 用户菜单（个人设置/退出登录，中文确认）。

新增 frontend/src/components/health/ 7 个面板组件（ProfilePanel、ProfileEditDialog、RecordsPanel、RecordEditDialog、RecordDetailDrawer、TrendPanel、HealthTabs），新增 components/sport/RecommendationPlan.vue、RecommendationSnapshot.vue，并重写 RiskBadge/RiskNotice/SymptomPicker/RecommendationView。

新增 utils/dialog.ts：统一中文确认弹窗 confirmAction（取消不抛异常），用于删除与退出登录。

新增 api/user.ts（GET/PUT /users/profile、GET /users/roles）并在 api/auth.ts 增加 changePassword（PUT /auth/password）；均为消费既有后端接口，未改 API 契约。

依赖：未新增任何 npm 依赖（图标使用 element-plus 传递依赖 @element-plus/icons-vue）。

## 六、响应式适配结果

| 视口 | 验证页面 | 结果 | 备注 |
|---|---|---|---|
| 1440×900 | 登录、健康总览、健康档案、健康记录、运动 6 页、AI 助手、个人设置、404 | 通过 | 全部页面无横向溢出；console error 0 |
| 768×1024 | 健康总览、健康记录、AI 助手、运动概览/建议/历史 | 通过 | 侧栏收为抽屉；指标卡 2 列/4 列；无溢出 |
| 390×844 | 登录、健康总览、健康档案、健康记录、AI 助手（欢迎/授权/拒绝）、个人设置、404、运动概览/配置/建议/历史/知识库 | 通过 | 无页面级横向溢出；记录表格在卡片内横向滚动 |

证据：docs/phase27-evidence/browser-round-dev-responsive.json（dev 库 12 张移动/平板截图）、browser-round-testdb-3.json（运动模块移动/平板 15 张）。

## 七、交互验证结果

| 交互 | 验证方式 | 结果 | 证据 |
|---|---|---|---|
| 登录（真实账号） | 浏览器输入账号密码提交 | 通过 | shots/01-login-desktop.png、10-testdb-dashboard-desktop.png |
| 退出登录 | 用户菜单 → 中文确认弹窗 → 确认 | 通过，跳转 /login 且本地令牌清除 | shots/88、90 |
| 健康记录新增校验 | 空指标提交 | 通过，提示「请至少填写一项健康指标」 | shots/23、24 |
| 健康记录详情 | 点击行打开抽屉 | 通过 | shots/26 |
| 删除记录二次确认 | 点击删除 | 通过，中文物理删除提示 | shots/25、86 |
| 设置页密码表单校验 | 三项皆空提交 | 通过，三条中文校验提示 | shots/87 |
| AI 个人咨询授权面板 | 发送个人健康问题 | 通过，展示数据类别与同意/拒绝 | shots/37、44、55 |
| AI 拒绝授权 | 点击拒绝 | 通过，提示未读取个人数据，未发请求 | shots/45、56、38 |
| AI 发送失败提示与重试 | RAG 不可用 | 通过，中文错误 + 重试按钮（后端 503 为环境限制） | shots/41 |
| 运动建议授权（未配置用户） | 生成 → 授权面板 → 拒绝 | 通过，提示未授权未读取数据 | shots/81、82 |
| 运动建议风险门控 | 同意后生成（无健康数据） | 通过，返回数据不足/未保存警示，无计划 | shots/83 |
| 运动配置保存 | 修改字段提交 | 真实调用 PUT 成功并刷新快照 | shots/12（配置页）、72（移动端） |
| 运动历史/详情 | 点击查看详情 | 通过，只读快照 | shots/85、70 |
| 404 页面 | 访问未知路由 | 通过 | shots/40、58 |
| 空状态/错误态 | 运动接口失败（dev 库缺表）、无档案、无数据 | 通过，均显示中文空态或错误 + 重试 | shots/30、83、84 |

说明：运动建议「生成待确认草案 → 确认并保存」未验证（测试库缺 000006 迁移，草案表不存在导致 500），标记 NOT_VERIFIED，未用前端伪造结果替代。

## 八、前端构建和测试结果

最终重跑时间 2026-11-28 08:45（docs/phase27-evidence/frontend-build-test.log）：

- 类型检查：vue-tsc --noEmit → TYPECHECK_EXIT=0（strict + noUnusedLocals/noUnusedParameters）。
- 生产构建：vite build → 1792 modules transformed、built in 6.77s、BUILD_EXIT=0；产物 dist/assets/index-CU2u-Scs.js 约 1085.89 kB（gzip 358.70 kB）、index-Cm4CP7W4.css 约 376.36 kB（gzip 51.91 kB），各路由 chunk 均生成。
- 逻辑测试（Node 直跑）：scripts/health-utils.test.ts 9 项通过、scripts/request-error.test.ts 5 项通过、scripts/sport-utils.test.ts 11 项通过，EXIT=0。
- 未新增测试框架依赖；未降低既有测试覆盖要求。

## 九、浏览器视觉验收截图

环境：本机 Chrome headless + CDP 驱动（真实 Chromium 浏览器渲染，非 jsdom/静态检查）。两轮后端数据库：

- dev 轮：ai_health_dev（migration 3，缺 sport 表 → 运动接口真实报错，用于验证错误态与健康/AI 页面）。
- test 轮：ai_health_test（migration 4，含运动配置与历史建议；缺 000006 草案表）。

浏览器轮次日志：browser-round-dev-1.json、browser-round-dev-ai.json、browser-round-dev-responsive.json、browser-round-testdb-2.json、browser-round-testdb-3.json、browser-round-testdb-4.json、browser-round-testdb-5.json；全部轮次 console error=0、未捕获异常=0、失败请求=0（AI 预期 503 记入页面错误态）。

### 桌面（1440×900）

| 截图 | 页面 |
|---|---|
| shots/01-login-desktop.png | 登录页 |
| shots/20-testdb-dashboard-fixed-desktop.png | 健康总览（修正血压卡后） |
| shots/17-testdb-health-profile-desktop.png | 健康档案 |
| shots/16-testdb-health-records-desktop.png、86-testdb-records-delete-confirm-desktop.png | 健康记录与删除确认 |
| shots/10-testdb-dashboard-desktop.png、11-sport-home-desktop.png | 运动概览 |
| shots/12-testdb-sport-config-desktop.png、21-testdb-sport-advice-fixed-desktop.png | 运动配置、生成建议（症状图标修正后） |
| shots/14-testdb-sport-history-desktop.png、85-testdb-sport-detail-desktop.png | 建议历史、建议详情 |
| shots/15-testdb-sport-library-desktop.png、18-testdb-sport-library-knowledge-desktop.png | 运动知识库 |
| shots/27-testdb-ai-welcome-desktop.png | AI 健康助手欢迎态 |
| shots/44-dev-ai-consent-2-desktop.png、45-dev-ai-refused-desktop.png、41-dev-ai-knowledge-answer-desktop.png | AI 授权、拒绝、失败重试 |
| shots/19-testdb-settings-desktop.png、88-testdb-logout-confirm-desktop.png | 个人设置与退出确认 |
| shots/40-dev-404-desktop.png | 404 |

### 移动（390×844）

| 截图 | 页面 |
|---|---|
| shots/50-login-mobile.png | 登录页 |
| shots/51-dev-dashboard-mobile.png | 健康总览 |
| shots/52-dev-health-profile-mobile.png | 健康档案 |
| shots/53-dev-health-records-mobile.png | 健康记录（卡片内横滚） |
| shots/54-dev-ai-welcome-mobile.png、55-dev-ai-consent-mobile.png、56-dev-ai-refused-mobile.png | AI 助手 |
| shots/57-dev-settings-mobile.png、58-dev-404-mobile.png | 个人设置、404 |
| shots/71-testdb-sport-home-mobile.png、72-testdb-sport-config-mobile.png、73-testdb-sport-advice-mobile.png、74-testdb-sport-history-mobile.png、75-testdb-sport-library-mobile.png | 运动模块 |

### 平板（768×1024）

| 截图 | 页面 |
|---|---|
| shots/59-dev-dashboard-tablet.png | 健康总览 |
| shots/60-dev-records-tablet.png | 健康记录 |
| shots/61-dev-ai-tablet.png | AI 助手 |
| shots/76-testdb-sport-home-tablet.png、77-testdb-sport-advice-tablet.png、78-testdb-sport-history-tablet.png | 运动模块 |

无效/重复截图（不作为验收证据）：shots/02–04（首轮登录限流，实际为登录页）、shots/34/36/41–43 中重复帧（失败态重复，已用 41/44/45 作为最终证据）、shots/89（与 88 重复）。

## 十、修改文件清单

### 10.1 修改（tracked，19 个）

frontend/src/api/auth.ts、frontend/src/components/sport/RecommendationView.vue、RiskBadge.vue、RiskNotice.vue、SymptomPicker.vue、frontend/src/layouts/DefaultLayout.vue、frontend/src/router/index.ts、frontend/src/styles/index.css、frontend/src/views/ai/ChatView.vue、views/dashboard/DashboardView.vue、views/error/NotFound.vue、views/health/ProfileView.vue、views/login/LoginView.vue、views/sport/SportAdviceDetailView.vue、SportAdviceView.vue、SportConfigView.vue、SportHistoryView.vue、SportHomeView.vue、SportLibraryView.vue。

### 10.2 新增（25 个）

frontend/src/api/user.ts；components/ai/SourceCitation.vue；components/health/HealthTabs.vue、ProfileEditDialog.vue、ProfilePanel.vue、RecordDetailDrawer.vue、RecordEditDialog.vue、RecordsPanel.vue、TrendPanel.vue；components/layout/SideNav.vue；components/sport/RecommendationPlan.vue、RecommendationSnapshot.vue；components/ui/EmptyState.vue、ErrorState.vue、LoadingState.vue、PageHeader.vue、SectionCard.vue、StatCard.vue、StatusIndicator.vue、TrendChart.vue；styles/base.css、element.css、tokens.css；utils/dialog.ts；views/settings/SettingsView.vue。

### 10.3 证据与报告

docs/phase27-evidence/（证据目录）：git-status-before.txt、git-status-after.txt、git-head.txt、frontend-src-sha256-before.txt、frontend-src-sha256-after.txt、frontend-build-test.log、backend-dev.log、backend-test.log、backend-ragtest.log、rag-sidecar.log、vite-dev.log、browser-round-*.json、shots/（71 张截图）。

docs/phase27-ui-ux-visual-unification-report-2026-11-28.md（本报告）。

### 10.4 未修改

未修改 backend/**、rag/**、deploy/**、数据库 Schema/Migration、package.json、vite.config.ts、tsconfig.json、types/api.ts（字段未变）、API 契约与认证语义。

## 十一、Git 前后状态

| 项 | 改造前 | 改造后 |
|---|---|---|
| 分支 | main | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| 工作区状态条目 | 237（历史阶段遗留 dirty/untracked，未归属本阶段） | 251（快照时刻；新增 14 条均为 frontend/src 新文件/目录与 docs/phase27-evidence）；写入本报告文件后为 252 条（含本报告） |

- 本阶段遵守 Git 只读：未执行 add/commit/push/reset/clean/checkout/stash/rebase/merge 等写操作。
- 改造前已记录完整 git status（docs/phase27-evidence/git-status-before.txt）与前端 37 个源文件 SHA-256 基线；改造后记录 git status 与全量前端文件 SHA-256（frontend-src-sha256-after.txt）。
- 归属不明的历史 dirty/untracked 文件未被删除、覆盖或清理。

## 十二、未完成项及风险

| 编号 | 项目 | 状态 | 说明 |
|---|---|---|---|
| R1 | AI 知识问答成功回答 + 引用来源渲染 | NOT_VERIFIED | 本地 RAG Sidecar 可启动并健康，但可用测试库中 active 索引的数据库 checksum 与磁盘索引产物不一致（ai_health_rag_step4_test 期望 53634b…，磁盘 public/1 为 59843e…），检索返回 503 INDEX_UNAVAILABLE。无匹配的「有测试用户 + 索引一致」测试库；未创建用户、未改库、未伪造数据。前端成功态与引用组件已实现且类型检查/构建通过，但缺少真实浏览器成功链路证据。 |
| R2 | 运动建议草案确认/丢弃完整链路 | NOT_VERIFIED | 可用测试库均未应用 000006 迁移（sport_recommendation_draft 不存在），低风险生成草案会 500。两阶段授权、拒绝、数据不足只读结果已验证。 |
| R3 | 移动端记录表格 | 已知限制 | 390px 下表格在卡片内横向滚动，需滑动查看全部列；页面无整体横向溢出。 |
| R4 | 平板视口覆盖 | 部分完成 | 健康档案、个人设置、404 平板视口未单独截图，仅由响应式规则与移动端/桌面端证据间接覆盖。 |
| R5 | 视觉验收数据库 | 环境限制 | ai_health_dev 缺运动表导致首页运动概览显示错误态（真实缺表，已验证错误态与重试 UI 正常）；运动成功态改用 ai_health_test 补验，两库均不完整，无法在单一环境内完成全页面成功态验收。 |
| R6 | 本地运行环境 | 记录 | 验收期间临时启动本地 Redis（无持久化、独立临时目录）并删除临时 Redis 中的登录限流 key；未改动仓库配置与生产数据。RAG Sidecar/后端/前端/浏览器均为临时进程，证据采集后停止。 |
| R7 | 密码类凭据 | 安全 | 视觉验收使用的测试账号与数据库本地凭据未写入本报告与代码仓库。 |

风险结论：R1/R2 属环境与既有测试数据限制，非前端实现缺陷；前端已实现对应 UI 并通过构建与类型检查，但按用户要求「不得用静态代码检查冒充浏览器视觉验收」，故不标记为已验证。其余页面与交互无已知严重回归。

## 十三、报告 SHA-256

计算方法：对本报告正文（本行之前的全部内容，UTF-8）计算 SHA-256，结果记录在文末单独一行；该行本身不参与计算。

## 附录 A：环境与证据说明

- 后端：Go 1.27.4 本地构建产物（backend/.tmp/phase27-run/api.exe），启动参数 -config configs/config.yaml；数据库 DSN、JWT 密钥等通过进程环境变量注入，未写入仓库。
- 前端：Vite dev server http://127.0.0.1:5173（/api 代理到 127.0.0.1:8080）；生产构建产物已生成。
- 浏览器：本机 Chrome headless + CDP 9222，自定义 cdp.mjs（Node 标准库 WebSocket，无新增依赖），视口与截图均记录 innerWidth/innerHeight、scrollWidth/Height、console 错误、网络失败。
- 证据复用：同一基线（HEAD ef7859d）下的截图与日志按用途分组引用；重复截图已标注无效。

报告正文 SHA-256（不含本行）：77C6F3F638D2C046F8D9C246278670C4DA19E0BFAB7207E4D4C44BA93BCAC607
