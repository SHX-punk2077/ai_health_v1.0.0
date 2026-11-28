# PHASE 13-PRECHECK — 健康档案运行时环境只读预检报告

## 1. 阶段结论

**结论：BLOCKED**

本阶段仅执行只读环境预检，不执行 PHASE 13 健康档案业务验收，不启动任何服务，不连接数据库，不调用登录或健康 API，不修改项目代码。

阻断原因是环境与授权条件不足，不是本次预检发现的代码缺陷：

1. 专用测试数据库身份未确认。
2. Go 后端未运行，8080 无监听。
3. 前端未运行，5173 无监听。
4. 两个账号的数量已由用户确认，但登录会话未验证，专用测试账号属性未确认。
5. 健康档案没有删除或回滚 API，档案变更无法通过现有业务 API 独立清理。
6. 前端和后端均未运行时，Playwright 容器无法完成到宿主业务端口的 HTTP 验证。

## 2. 执行时间与环境

- 执行时间：2026-11-27 07:46:58 至 07:50（Asia/Shanghai）。
- 工作目录：D:\GoLand_workspace\Projects\ai_health
- 执行方式：Windows 本机只读检查；PowerShell、Git、Docker CLI。
- 本阶段未启动或停止 MySQL、Redis、后端、前端、Docker Desktop 或任何业务容器。
- 本阶段未执行 Go 编译/测试、前端构建、数据库连接、SQL、Migration、登录、健康 API 或真实 AI/RAG 调用。

## 3. Git 基线

### 3.1 执行前

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- git status --porcelain -uall：7073 条
- tracked modified：54
- untracked：7019
- 折叠后的 git status --porcelain：191 条
- 状态摘要 SHA-256：7E0138839B7D87911098268CEFD8E3F6D0DCA16A8EEBED1993AB299ECAC685EC
- 目标报告：docs/phase13-precheck-health-profile-runtime-report-2026-11-27.md，执行前不存在。

状态摘要计算约定：将 git status --porcelain -uall 的每一行按原顺序以 LF 连接，并在末尾追加一个 LF，再计算 SHA-256。该约定与部分历史报告的摘要约定可能不同，因此摘要值不能直接与历史值比较；本报告以条数、HEAD 和文件差异为准。

### 3.2 执行后

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4（未变化）
- git status --porcelain -uall：7074 条
- tracked modified：54
- untracked：7020
- 折叠后的 git status --porcelain：192 条
- 状态摘要 SHA-256：F479814356CB806AAD718A501662C68E366DE6E02BFC79C9368F4479ADA1AF59
- 新增文件仅为上述报告；没有修改任何已跟踪文件。

### 3.3 Git 操作

本阶段未执行 git add、commit、reset、checkout、stash、clean、rebase、merge 或其他 Git 写操作。

## 4. 检查 A：MySQL 与专用测试数据库身份

### 4.1 实际观测

- Windows 服务 MySQL80：Running，启动类型 Auto。
- 进程：mysqld.exe，PID 6880。
- 监听：3306，LocalAddress 为 ::。
- 服务二进制：C:\Program Files\MySQL\MySQL Server 8.0\bin\mysqld.exe。
- 启动参数包含：
  - --defaults-file="C:\ProgramData\MySQL\MySQL Server 8.0\my.ini"
  - --datadir=C:/ProgramData/MySQL/MySQL Server 8.0\Data
- 从 my.ini 仅提取了 port=3306 和 datadir，没有读取用户、密码或完整连接字符串。
- 数据目录中发现：
  - ai_health
  - ai_health_dev
  - ai_health_test
  - 大量 ai_health_rag_step*_test 和 ai_health_s3d101_test 历史测试库
  - 其他本地项目库
- 该实例同时承载多个项目和历史测试库，属于共享的本地 MySQL 实例，而不是已证明隔离的专用测试实例。
- 本阶段没有读取 .env，没有读取数据库密码，没有连接 MySQL，没有执行任何 SQL、Migration 或业务表查询。

### 4.2 数据库身份判定

专用测试数据库确认需要同时满足：用户明确指定、实例与库名可核验、能证明不是生产或真实用户数据、测试数据不会污染现有业务数据。

当前判断：

1. 用户未明确指定本次使用的专用测试数据库。
2. 虽然数据目录中存在 ai_health_test，但“库存在”不等于“本次专用”，也不能证明该库当前为空或可安全写入。
3. 实例同时存在 ai_health、ai_health_dev 和多个历史测试库，无法排除真实用户数据或并行使用。
4. 未连接数据库，无法核验库内数据性质、连接目标或隔离状态。

**状态：DATABASE_IDENTITY_NOT_VERIFIED。**

根据阶段停止条件，本阶段不执行数据库连接验证，不查询业务表，不执行 SQL，不执行 Migration，不创建或修改数据库。

### 4.3 说明

项目文档和健康隐私文档曾描述测试库名称与 Redis 测试 DB 约定，但文档描述不是当前运行时证明。本报告不把文档中的测试库名称当作已确认的专用测试数据库。

## 5. 检查 B：Go 后端运行状态

### 5.1 实际观测

- 8080：无监听。
- 8081：无监听。
- 18082：无监听。
- 未发现 Go、api、ai_health 或类似后端进程。
- 唯一发现的 Node 进程为 billion-context，监听 127.0.0.1:18787，与项目后端无关。
- HTTP GET http://127.0.0.1:8080/healthz 失败，错误为“由于目标计算机积极拒绝，无法连接”。
- Docker 中没有正在运行的项目后端容器；既有容器 elegant_poitras 为 Exited (0)，未操作。

### 5.2 状态

**BACKEND_NOT_RUNNING。**

该结论只表示当前没有可访问的后端监听，不归因于数据库、代码或配置缺陷。本阶段未启动后端，未执行 Go build、go test、go mod download 或 go mod tidy。

## 6. 检查 C：前端运行状态

### 6.1 实际观测

- 5173：无监听。
- 4173、3000、80、443：无监听。
- 未发现 Vite、npm、pnpm 或前端 dev server 进程。
- HTTP GET http://127.0.0.1:5173/ 失败，错误为“由于目标计算机积极拒绝，无法连接”。
- 未能读取到项目前端入口 HTML。

### 6.2 状态

**FRONTEND_NOT_RUNNING。**

本阶段未启动前端 dev server，未执行 npm install、npm run build，未修改 Vite 配置或前端 API Base URL。

## 7. 检查 D：Playwright 镜像与容器访问宿主机条件

### 7.1 Docker 与镜像

- Docker CLI/Engine：29.3.1。
- Context：desktop-linux。
- Engine：linux/x86_64。
- 镜像：mcr.microsoft.com/playwright:v1.56.1-noble。
- 镜像 ID：sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a。
- 镜像仍存在，未被删除。
- 既有容器 114c608b3d0a elegant_poitras（golang:1.27.4-bookworm，Exited (0)）未启动、停止、exec 或删除。
- 本阶段没有拉取新镜像，没有安装任何 npm 包，没有修改 Docker 网络配置。

### 7.2 临时容器

- 容器名：aihealth-p13-precheck-20261127。
- 使用 docker run --rm，bridge 网络。
- 无挂载、无端口映射、非 privileged、无 Docker socket。
- 容器内 Node.js：v22.20.0。
- 容器执行结束后退出码 0，未留下同名容器。

### 7.3 DNS/TCP/HTTP 结果

- 宿主机解析 host.docker.internal：A 记录 172.30.6.55。
- 容器内 getent hosts host.docker.internal：解析为 fdc4:f303:9324::254（IPv6）。
- 容器内 TCP 8080：失败，退出码 1。
- 容器内 TCP 5173：失败，退出码 1。
- 容器内 HTTP GET：未执行；因为宿主 8080/5173 均无监听，没有可确认的业务端点可请求。
- 由于本阶段只允许创建一个临时容器，未再创建第二个容器单独验证 IPv4 路径。

### 7.4 判定

- 镜像存在：PASS。
- 浏览器执行通道：依据已完成的 PHASE 13-TOOLING-R1 结果，Playwright 1.56.1 和 Chromium 141.0.7390.37 在该镜像中可用；本阶段没有重新安装或重新启动浏览器。
- host.docker.internal DNS 解析：成功。
- 容器到宿主业务端口 TCP：失败；与宿主无监听一致，但不能据此证明网络路径本身可用。
- 容器到宿主 HTTP：NOT VERIFIED。

**状态：PLAYWRIGHT_IMAGE_AVAILABLE；CONTAINER_TO_HOST_HTTP_NOT_VERIFIED。**

## 8. 检查 E：两个测试账号准备情况

### 8.1 已知信息

- 用户此前明确表示存在两个测试账号；本阶段确认的是“数量为两个”，不是“两个专用测试账号已可用”。
- 未要求用户在聊天中提供密码。
- 未读取浏览器密码管理器、Cookie、Session 或 JWT。
- 未执行自动登录，未调用登录 API，未验证密码是否正确。

### 8.2 判定

- 账号数量：TWO_TEST_ACCOUNTS_CONFIRMED。
- 账号 A/账号 B 的独立标识与数据范围：未确认。
- 两个账号是否均为专用、可弃置测试账号：DEDICATED_TEST_ACCOUNTS_NOT_CONFIRMED。
- 用户是否已分别在本机浏览器成功登录：LOGIN_SESSION_NOT_VERIFIED。

因此，不能宣称跨账号隔离已具备运行时验证条件，也不能把“两个账号存在”写成“登录会话已准备好”。

## 9. 检查 F：健康测试数据创建、识别与清理能力

本阶段只做代码静态审查，没有调用任何健康 API，没有创建、修改或删除任何健康数据。

### 9.1 路由与身份

- backend/internal/router/v1_health.go:11 创建带认证的 prefixHealth 路由组。
- 路由包括：
  - GET/POST/PUT /health/profile
  - GET/POST /health/records
  - GET/PUT/DELETE /health/records/:id
  - GET /health/summary
  - GET /health/trends，另有 /health/trend 别名
- backend/internal/handler/bind.go:42-49 的 currentUID 只读取 consts.CtxUID，缺失时返回 0。
- backend/internal/handler/health_handler.go:30-240 的健康处理器全部使用 currentUID(c)，不接受请求体或 query 中的 UID 作为归属依据。

### 9.2 用户范围隔离

- backend/internal/repository/health_repo.go:148-169 的 ListRecords 固定使用 user_id = ?。
- 同文件 :191-198 的 GetRecord 使用 id + user_id。
- 同文件 :223-225 的 DeleteRecord 使用 id + user_id 的物理删除，没有软删除。
- 同文件 :243-246 的 UpdateRecord 使用 id + user_id。
- 同文件 :133-144 的 UpdateProfile 使用 user_id。
- backend/internal/service/health_service.go:261-312 的 CreateRecord 将 UserID 设为当前 uid。
- 同文件 :358-373 的 DeleteRecord 要求 uid 和 id，影响行数为 0 时返回记录不存在。

### 9.3 记录的可识别性

- backend/internal/dto/request/health.go:55-60 的 RecordCreateReq 包含必填 measuredAt、source 枚举、可选 remark（最长 500）。
- 创建响应和记录详情包含 id、userId、source、remark、warnings。
- 因此可以为测试记录写入唯一 remark 标记，并保存创建返回的 id。
- 但 backend/internal/dto/request/health.go:64-69 的 RecordQuery 只有 page、startAt、endAt、metric，没有 remark 或文本检索。
- 结论：测试记录可以按“唯一 remark + 保存的 id”识别和清理；不能依赖列表过滤直接按 remark 查找，必须在创建时保存 id，或通过分页人工核对。

### 9.4 档案的可清理性

- 健康档案是一人一份的单例记录，只有 GET/POST/PUT，没有 DELETE 路由或服务方法。
- 档案更新是部分更新，未提供历史版本或回滚接口。
- 因此，档案字段一旦被测试修改，无法通过现有业务 API 恢复原值或删除档案。
- 只有在账号被确认是专用、可弃置测试账号，且档案残留可接受时，才具备安全测试条件。

### 9.5 判定

- 健康记录：可创建、可返回 id、可按 id 删除，删除受当前用户范围限制；静态上具备记录级清理能力。
- 健康档案：无删除/回滚 API，静态上不具备独立清理能力。
- 综合：**SAFE_TEST_DATA_CLEANUP_NOT_VERIFIED。**

不得用 SQL 清库、数据库回滚或删除真实数据代替安全清理。

## 10. 隐私、权限与 P0/P1 风险

### 10.1 本阶段未执行的数据访问

- 未读取真实用户健康记录。
- 未读取 .env、密码、JWT、API Key、Cookie 或 Session。
- 未调用登录、健康档案、健康记录、趋势、Agent、RAG 或 AI API。
- 未连接 MySQL 或 Redis。
- 未将任何健康数据发送给 DeepSeek、RAG 或外部服务。

### 10.2 静态检查到的正向约束

- 用户身份来自 JWT 认证上下文，不信任请求体、query 或 URL 中的 UID。
- 健康记录查询、更新、删除均带 user_id 条件。
- 档案更新不会把 user_id 写入更新字段。
- 删除为物理删除，但严格限定 id + user_id。

### 10.3 既有风险与本次判断

本次预检没有发现新的 P0 或新的 P1 隐私/权限漏洞；但没有进行运行时跨账号验证。

项目既有审计报告中仍有未关闭的 P1 事项，例如运动建议直接路由的授权范围、健康指标发送到外部模型与隐私文档的治理冲突、Compose 默认 JWT Secret、额度错误码 60007 映射缺失。这些事项不在本次健康档案预检的修复范围，也不能因为本次预检未复现就视为已关闭。

**本次新增 P0：无。**
**本次新增 P1：无。**
**既有 P1：仍未关闭，需按既有报告继续跟踪。**

## 11. 未验证事项

以下均为 NOT VERIFIED，不得写成 PASS：

1. 专用测试数据库的身份、隔离性和数据性质。
2. 后端真实启动、/healthz 可访问和健康 API 可用性。
3. 前端真实启动、页面可访问和 API Base 配置。
4. 两个账号是否可分别在本机登录。
5. 两个账号是否为专用、可弃置测试账号。
6. 跨账号健康数据隔离的运行时行为。
7. Playwright 容器到宿主 8080/5173 的 HTTP 连通性。
8. 容器内 IPv4 路径。
9. 健康档案创建/更新的浏览器行为。
10. 健康记录列表、筛选、分页、详情、创建、编辑、删除的浏览器行为。
11. 趋势 11 项指标 × 日/周/月的浏览器行为。
12. 错误状态、空状态、响应式布局和隐私检查的运行时行为。
13. 测试记录与档案的实际清理结果。

## 12. 本阶段实际执行与未执行操作

### 12.1 已执行

- 阅读 AGENTS.md、CODEX-AUTONOMOUS-DEVELOPMENT.md、PHASE 12 报告、PHASE 13-TOOLING 报告、PHASE 13-TOOLING-R1 报告和健康隐私文档相关章节。
- 只读检查 Git 分支、HEAD、git status 和报告目标是否存在。
- 只读检查 Windows 服务、MySQL 进程、Redis 进程、候选端口监听和进程列表。
- 只读获取 MySQL 服务路径、my.ini 的 port/datadir、数据目录名称。
- 只读 HTTP GET 127.0.0.1:8080/healthz、127.0.0.1:5173/、127.0.0.1:18082/healthz。
- 只读检查 Docker Engine、镜像和既有容器状态。
- 创建一个临时 Docker 容器进行 DNS/TCP 探测，容器使用 --rm，验证后无残留。
- 静态审查健康路由、handler、service、repository 和 DTO。
- 新增本报告。

### 12.2 未执行

- 未启动或停止 MySQL、Redis、后端、前端、Docker Desktop 或任何业务容器。
- 未执行 Go build、go test、go mod download、go mod tidy。
- 未执行前端 npm install、npm run build、dev server。
- 未连接 MySQL/Redis，未执行 SQL、Migration、Seed。
- 未调用登录、健康、Agent、RAG 或 AI API。
- 未创建、修改或删除任何真实或测试健康数据。
- 未读取 .env、密码、JWT、API Key、Cookie、Session。
- 未修改项目源码、配置、依赖、Migration、Dockerfile、Compose 或系统配置。
- 未执行 Git 写操作。
- 未启动 PHASE 13 业务验收，未启动 PHASE 14，未解除 PHASE 8E。

## 13. 对 PHASE 13 后续工作的建议

PHASE 13 不应在当前状态下启动。建议按以下顺序准备，并逐项取得用户确认：

1. **确认专用测试数据库**
   - 由用户明确指定数据库名称、实例和隔离方式。
   - 确认其中没有真实用户数据，且不会与现有业务并行写入。
   - 不能用“库存在”或“后端能连接”代替确认。

2. **确认专用测试账号**
   - 明确账号 A、账号 B 的标识和用途。
   - 由用户在本机分别登录验证；不要在聊天中提供密码。
   - 确认账号可弃置，或确认档案测试后的残留可接受。

3. **在单独授权下启动后端和前端**
   - 验证 8080/healthz 和前端入口可访问。
   - 不把启动操作混入本预检阶段。

4. **制定测试数据标记与清理方案**
   - 每条记录使用唯一 remark 标记，例如 PHASE13-<时间>-<序号>。
   - 创建后立即保存返回 id。
   - 只按保存的 id 调用 DELETE 清理。
   - 不使用 SQL 清库、数据库回滚或删除非本阶段数据。
   - 由于档案无删除 API，档案测试只应在专用可弃置账号上进行；否则应跳过档案写入测试。

5. **服务运行后再验证容器网络**
   - 在宿主机服务已监听后，重新用 Playwright 临时容器检查 host.docker.internal。
   - 分别记录 DNS、TCP、HTTP 状态码。
   - 必要时显式检查 IPv4，因为本次容器 DNS 返回的是 IPv6 地址。

6. **满足条件后再执行 PHASE 13**
   - 所有核心前置条件满足后，才可进行浏览器 + 真实 API 的健康档案验收。
   - 本预检的 BLOCKED 不代表 PHASE 13 失败，也不代表项目代码存在缺陷。

## 14. 最终结论

**PHASE 13-PRECHECK：BLOCKED。**

阻断项是专用测试数据库身份、后端运行、前端运行、登录会话和档案测试数据清理条件；不是本次新发现的代码安全漏洞。

本阶段未修改项目代码、配置、依赖、Migration、Dockerfile 或 Compose；未执行数据库、Docker Compose、Go 或前端构建操作；未调用真实健康、登录或 AI API。唯一新增项目文件是本报告；唯一运行时副作用是按授权创建并删除的临时 Playwright 探测容器，官方镜像保留。

在用户明确确认专用测试数据库、专用可弃置账号、登录会话和测试数据清理方案，并单独授权启动后端/前端之后，才可重新评估 PHASE 13 的 READY 条件。
