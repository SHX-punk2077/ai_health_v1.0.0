# PHASE 20 — 最终 Docker 交付与毕业设计验收报告

- 日期：2026-11-27（Asia/Shanghai）
- 执行者：DSH（唯一执行通道）
- Canonical Prompt：用户 m02044 / m02045 的 PHASE 20 任务书
- 阶段结论：**BLOCKED**
- 边界：BLOCKED 表示关键构建、Migration 授权、RAG 部署和运行时验收条件不具备，**不表示项目源码业务测试失败**；已完成的前端宿主构建和 Docker Engine 检查单独记录。

## 0. 结论摘要

| 项目 | 状态 | 结论 |
|---|---|---|
| Docker Engine 访问 | VERIFIED_RUNTIME | Client/Server 29.3.1，linux/amd64；version、ps、images、volume、network 只读命令成功 |
| 当前无挂载容器执行 | VERIFIED_RUNTIME | 临时 node:22-alpine 容器完成网络探测并 --rm 退出；只证明无项目挂载的最小执行 |
| 后端 Linux 构建 | BLOCKED | Dockerfile 的 go mod download 停住；宿主诊断默认 proxy.golang.org:443 不可达；未得到编译结果 |
| 后端最终镜像 | BLOCKED | backend/configs/config.yaml 第 40 行 api_key 非空；Dockerfile 会复制 configs，不能安全构建可交付镜像 |
| 前端生产构建（宿主） | VERIFIED_RUNTIME | npm run build（含 vue-tsc --noEmit）退出 0；35 个 dist 文件 / 1,632,262 B |
| 前端 Docker 镜像 | NOT_VERIFIED / BLOCKED | Dockerfile 卡在 RUN npm install 超过 10 分钟，无镜像、无错误输出 |
| RAG 部署 | BLOCKED | 无 RAG Dockerfile，Compose 无 RAG 服务；Go 18082 与 Python 默认 18080 不一致；未启动 |
| MySQL / Migration | BLOCKED | 未连接 MySQL；M2 未获单独授权；Compose 的 migrate 服务会自动迁移，故未运行 Compose |
| Redis | NOT_VERIFIED | 宿主 6379 有监听进程，但未连接；Docker 无 Redis 容器；实际部署版本 UNKNOWN |
| DeepSeek | BLOCKED（真实调用） | provider=mock；真实调用未授权；仅完成静态配置检查 |
| 核心业务联调 | NOT_VERIFIED | 无 API/数据库/RAG 运行；未做登录、健康、运动、AI 的真实请求 |
| 持久化/重启/安全验收 | NOT_VERIFIED | 仅静态审查 Compose 卷与 Dockerfile；未启动容器，未做重启或数据保留测试 |

## 1. 执行环境与时间

- 项目根目录：D:/GoLand_workspace/Projects/ai_health
- 分支：main；HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- 执行时间：2026-11-27 20:18 起，至本报告写入前
- 工具版本：Go go1.27.4 windows/amd64（仅版本检查）；Node v24.14.1；npm 11.11.0；Python 3.15.2；Docker 29.3.1；Docker Desktop 4.67.0；Docker Compose v5.1.1。
- Docker Engine：Server 29.3.1，API 1.54，OS linux，ARCH amd64，containerd v2.2.1，runc 1.3.4。
- Docker context：desktop-linux *（npipe:////./pipe/dockerDesktopLinuxEngine）；未切 context、未设 DOCKER_HOST、未重启 Docker/WSL、未提权。
- 开始读取：docs/DSH-CONTEXT-READING-PROTOCOL.md、AGENTS.md、docs/AI-CODE-MAP.md、README.md，再按 T1 读取部署文件。

## 2. Git 基线与工作区保护

### 2.1 执行前

- git status --short：216 项 = 54 modified + 162 untracked。
- git status --short -uall：7,098 项 = 54 modified + 7,044 untracked。
- tracked 文件：180。
- 目标报告写入前不存在（TARGET_EXISTS=False），无文件冲突。
- 54 个既有 modified、既有 untracked、go_newcache/、go_newtmp/、go_tmp_r1/、backend/.gobuild、backend/.tmp 均未被本阶段清理或回退。

### 2.2 执行后与差异

- 报告写入前复核：分支 main、HEAD 未变；short 216、uall 7,098 未变。
- 宿主前端构建写入 frontend/dist（未跟踪构建产物，35 文件 / 1,632,262 B）；未修改 tracked 源码、配置、Dockerfile、Compose 或 Migration。
- 报告写入后复核：分支 main、HEAD 未变；short 217 项 = 54 modified + 163 untracked，uall 7,099 项 = 54 modified + 7,045 untracked；新增仅本报告文件。
- 未执行 Git add/commit/reset/restore/clean/stash/checkout/worktree 等写操作。

## 3. 读取的关键文件

| 文件 | 读取范围/用途 |
|---|---|
| docs/DSH-CONTEXT-READING-PROTOCOL.md | 全文 107 行；T0–T4、报告读取、冻结边界 |
| docs/AI-CODE-MAP.md | 总览、部署链、T1/T3/T4、状态矩阵 |
| AGENTS.md | 项目、健康数据、授权、Git 与保护目录规则 |
| README.md | 技术栈、Docker/MySQL/Redis/DeepSeek 启动说明 |
| backend/Dockerfile | 19 行；构建与运行阶段 |
| frontend/Dockerfile | 10 行；Node 构建 + nginx |
| deploy/docker-compose.yml | 全文 107 行；服务、迁移、卷、端口 |
| deploy/nginx.conf | 全文；API 代理与 SSE |
| deploy/.env.example | 变量名称与示例默认值，未读取实际环境文件 |
| backend/cmd/api/main.go | 启动顺序与 DB/Redis 依赖 |
| backend/internal/bootstrap/app.go | repo/service/handler/router 装配 |
| backend/internal/bootstrap/db.go | 启动时 PingContext，DB 不可达即失败 |
| backend/internal/bootstrap/redis.go | Redis Ping，失败可降级 |
| backend/migrations/000001..000006 | 文件名、顺序、必要头部；未执行 SQL |
| rag/app/config.py、rag/app/main.py、rag/requirements.txt、rag/README.md | RAG 运行配置、端口、Python 版本、模型/索引要求 |
| frontend/package.json、frontend/vite.config.ts | 构建脚本、生产构建、开发代理 |

## 4. U1 与历史 PHASE 8E 证据对比

| 阶段 | 操作参数/证据 | 结果 | 可验证结论 |
|---|---|---|---|
| PHASE 8E（2026-11-26） | 尝试创建专用容器：只读挂载 backend、新建隔离缓存卷、执行依赖命令 | 执行工具返回 Rejected(...blocked by policy)；无 Docker daemon 错误、无容器 ID | 请求在执行工具层被拒；具体策略条目和内部原因不可得；8E 保持 BLOCKED |
| PHASE 8E-R1 | 只读 Docker CLI/Engine 检查 | Client/Server 29.3.1；1 个既有容器、23 个卷；容器创建通道未确认 | Docker CLI 可用不等于项目容器创建获准；BLOCKED |
| PHASE 13-UNBLOCK-U1 | docker run --name aihealth-p13-u1-20261127 --pull=never --user pwuser mcr.microsoft.com/playwright:v1.56.1-noble sh -lc "printf 'P13_U1_EXECUTION_OK\n'"；随后 docker rm -f | 退出 0；输出 P13_U1_EXECUTION_OK；删除退出 0 | 仅证明无项目挂载的最小容器执行；不证明源码挂载、Go 构建或 8E 恢复 |
| PHASE 13-U2（18:05 起） | 只读 version/info/images/ps 等 | Engine 访问被拒：permission denied ... npipe:////./pipe/dockerDesktopLinuxEngine | 当时 BLOCKED；未切 context、未设 DOCKER_HOST、未重启 |
| PHASE 20（本阶段） | version、ps、images、卷/网络；临时无挂载 node:22-alpine 探测；两次 Docker build | Engine 可达，Server 29.3.1；无挂载探测退出 0（NPM_HTTP=200）；build 被接受但未完成 | Docker Engine 访问恢复为当前运行时事实；项目源码挂载、Linux 构建、最终镜像仍未通过；不据此宣布 8E 恢复 |

因果性说明：

- 8E 的拒绝不能归因于“挂载”“缓存卷”或“Go 命令”中的某一项；没有策略原因证据，标为 UNKNOWN。
- U1 成功不能反证策略已恢复；U1 没有项目挂载。
- 本阶段 Docker build 未被策略拒绝，说明当前执行环境允许该新操作；但这不是重试 8E 原 create，也不能证明项目源码只读挂载获准。
- 未重试 PHASE 8E 原始 docker create/run 参数。

## 5. Docker 当前状态

### 5.1 Engine 与资源

- docker version 退出 0：Client/Server 29.3.1；Server linux/amd64。
- docker images：
  - golang:<none> 8c4f7ee39e95，1.24GB
  - golang:1.27.4-bookworm ce59b41415e2，1.25GB
  - node:22-alpine 1314fb30ec37，239MB（本阶段为网络探测拉取）
  - mcr.microsoft.com/playwright:v1.56.1-noble f1e7e01021ef，3.68GB
  - 无 aihealth-api 或 aihealth-web 镜像。
- docker ps -a：仅 114c608b3d0a | elegant_poitras | golang:1.27.4-bookworm | Exited (0)。
- 卷：24 个（23 个长哈希 + kafka_demo_kafka_data）；网络：bridge、canal-network、host、none；docker compose ls 无项目。
- 既有容器只核实了存在性、镜像和状态；未 inspect 敏感配置，未 start/stop/restart/rm/exec/logs，未挂载或读取其数据。

### 5.2 当前无挂载容器探测

- 命令：docker run --rm node:22-alpine node -e "fetch('https://registry.npmjs.org')..."。
- 结果：退出 0，NPM_HTTP=200；容器以 --rm 自行退出，未形成长期容器。
- 含义：当前可以创建/运行无项目挂载的最小容器；不包含项目源码、不包含 Go 构建、不代表 8E 或源码挂载恢复。

## 6. Dockerfile 与构建上下文安全审查

### 6.1 后端

backend/Dockerfile：

- 构建阶段：FROM golang:1.27-alpine AS build；ENV CGO_ENABLED=0 GOOS=linux；COPY go.mod go.sum ./；RUN go mod download；COPY . .；RUN go build ... -o /out/api ./cmd/api。
- 运行阶段：FROM alpine:3.20；安装 ca-certificates/tzdata/wget；创建 uid 10001 的 app；复制二进制和 configs；USER app；EXPOSE 8080；入口 /app/api -config /app/configs/config.yaml。
- 正面：最终容器非 root；运行阶段有 wget 供健康检查。
- 风险：COPY . . 会读取整个 backend 构建上下文；backend 无 .dockerignore。
- 上下文规模：backend 3,509 文件 / 502,953,526 B。历史 U2 记录 backend/.tmp 3,278 文件 / 478.2 MB，含 api.exe、api-step2-it.exe、api-step4.exe 等旧二进制和本地凭据/配置文件；本阶段未读取其内容。
- 最终镜像只复制 /out/api 和 configs，不会把 .tmp 复制到运行层；但 COPY . . 会把 .tmp 送入 build stage 和构建缓存，存在敏感材料进入构建缓存、扩大上下文和拖慢构建的风险。
- 关键阻塞：backend/configs/config.yaml 第 40 行 api_key 非空（长度 32，未输出值）；第 38 行 provider=mock、第 31 行 enabled=true。Dockerfile 会复制整个 configs，因此当前源码构建的最终镜像会嵌入该非空值。无法确认它是占位符还是真实密钥，按敏感值处理，未构建最终 API 镜像。
- dotenv 类环境文件是否存在未核验（未读取）；无 .dockerignore 意味着若文件存在会进入构建上下文，这是残留风险，不是已证实泄漏。

### 6.2 前端

frontend/Dockerfile：

- FROM node:22-alpine；只 COPY package.json；RUN npm install --no-audit --no-fund；COPY . .；RUN npm run build；FROM nginx:1.27-alpine；复制 dist。
- 风险：未复制 package-lock.json，使用 npm install 而不是 npm ci，构建不可复现；nginx 默认以 root 运行；没有额外安全头。
- frontend/.dockerignore 存在，内容为 node_modules、dist、.vite、.env.local；不排除通用环境变量文件或 .env.production。未读取实际环境文件，存在性 NOT_VERIFIED。
- 生产构建（宿主）已通过，但 Docker 镜像未完成。

### 6.3 Compose 与 Nginx

- Compose 服务：mysql、redis、migrate、api、web；无 rag。
- migrate 使用 migrate/migrate:v4.17.1，命令自动 up；api 依赖 migrate 完成。因此不能直接执行完整 docker compose up 而不触发未授权 Migration。
- MySQL 使用 root 执行迁移，业务账号为 aihealth；Redis 端口映射且没有 AUTH；JWT 和 MySQL 有开发默认值，生产必须替换。
- Nginx /api/ 代理到 api:8080，SSE 关闭缓冲、300s 读超时；/healthz 代理；静态资源缓存 7 天。

## 7. Linux Go / 前端构建条件

### 7.1 Go 源码与依赖

- backend/go.mod：module ai_health，go 1.27.4；SHA-256 3B4D9C91117EF8E61652CB7D2AB7FC276732CB897DCD9F8F6575D35AC643E0EE；go.sum 18,817 B。
- Dockerfile 目标 CGO_ENABLED=0 GOOS=linux，无 CGO 需求；无 vendor/，依赖从模块代理下载。
- 本机已有 Go 模块缓存和本地 golang:1.27.4-bookworm 镜像，但 Dockerfile 指定 golang:1.27-alpine；未使用本地缓存作为绕过代理的构建通道。

### 7.2 后端构建尝试

- 为避开 backend/.tmp 与配置密钥，创建源码专用上下文 C:/Users/32951/AppData/Local/Temp/p20ctx-backend-20261127202154，仅含 go.mod、go.sum、cmd、internal，217 文件 / 1,528,718 B。
- 第一次前台：docker build --target build ... 在 120s 外层超时，日志停在 #8 RUN go mod download。
- 第二次后台：docker build --target build --progress=plain -t aihealth-api-build:p20b -f backend/Dockerfile <ctx>；日志 C:/Users/32951/AppData/Local/Temp/p20backend-build-bg.log；仍停在 #8 RUN go mod download（28 行），无编译错误、无镜像。
- 诊断：宿主 Test-NetConnection proxy.golang.org -Port 443 失败；goproxy.cn:443、goproxy.io:443 成功。Dockerfile 没有设置 GOPROXY，推断默认代理不可达；已停止卡住的构建任务，未改用修改 Dockerfile 的绕过方案。
- 结论：后端 Linux 构建 BLOCKED，不是源码编译失败；最小修复是明确配置可达的 Go 代理或提前准备模块缓存，并重新构建。

### 7.3 前端构建尝试

- 宿主 npm run build：vue-tsc --noEmit && vite build，退出 0；1,729 modules；11.05s；35 个 dist 文件 / 1,632,262 B；frontend/dist/index.html SHA-256 E13D66BCF4956ABAC563774C9E89521251C894ACB6BD1C6987337C8761AA405F。
- 宿主 Node 24.14.1；Docker 目标 Node 22-alpine；宿主通过不等于 Docker 通过。
- Docker 前端构建：docker build --progress=plain -t aihealth-web:p20 -f frontend/Dockerfile frontend；日志停在 #10 RUN npm install --no-audit --no-fund 超过 10 分钟，无错误输出；已停止。容器内对 registry.npmjs.org 的探测返回 200，故不是简单的注册表不可达；未得到镜像，标记 NOT_VERIFIED/BLOCKED。
- 未使用开发服务器作为生产入口。

## 8. RAG 部署结果

- 仓库中无 rag/Dockerfile；deploy/docker-compose.yml 无 rag 服务。
- Go 默认 rag.base_url=http://127.0.0.1:18082（backend/configs/config.yaml）；Python README/default 使用 127.0.0.1:18080，端口不一致；Compose 未提供桥接。
- RAG 要求 Python 3.11/3.12（README），requirements.txt 固定依赖；本机 Python 3.15.2，未启动服务。
- rag/data/models 存在（12 文件 / 1,224,891,422 B，bge-small-zh-v1.5、bge-reranker-base）；rag/data/indexes 存在（12 文件 / 124,566 B，另有 indexes-step3b/3c/step4/step4fix）。未读取模型/索引内容，未重建索引。
- 未验证 /health、内部 Token、文档处理、检索、引用、空检索保护或错误处理；RAG 部署 BLOCKED。
- PHASE 16 relevance gate 仍为 BLOCKED；本阶段未修改阈值、算法、模型或索引，也不声称无关证据门控已解决。

## 9. MySQL 与 Migration

- 只读端口观测：宿主 3306 监听，PID 6880 mysqld；6379 监听，PID 2100 redis-server。未连接、未执行 SQL，未确认是否项目库或凭据。
- Docker 无 mysql/redis 镜像或容器；Compose 项目未启动。
- Migration 清单：000001_init、000002_seed、000003_rbac_permissions、000004_sport_recommendation、000005_knowledge_base、000006_sport_recommendation_draft（各 up/down），顺序 000001→000006。
- PHASE 13 已记录 M2（用 mysql CLI 按序执行六个 up 文件）需要用户单独明确批准；本阶段未获得该批准，未执行 M2、M1、SQL、Seed、DDL/DML，未创建/删除/重建数据库。
- Compose 的 migrate 服务会自动执行迁移，api 依赖它完成；因此未执行 docker compose up。MySQL/Migration BLOCKED。

## 10. Redis

- 宿主 6379 有 redis-server 监听；未连接、未读 key、未写入、未 FLUSHDB/FLUSHALL，未设置 AUTH。
- Docker 无 redis 容器；Compose 计划 redis:7-alpine，但计划版本不等于实际部署版本；本阶段未拉取/启动。
- 实际部署版本、DB0/DB1/DB15 用途、网络边界和持久化均 UNKNOWN/NOT_VERIFIED；未破坏既有 Redis。

## 11. DeepSeek

- 静态配置：enabled=true、provider=mock、base_url 为空、model 为空；Compose 默认 AI_PROVIDER=mock；仓库 README 明确真实调用未验收且需要独立授权。
- backend/configs/config.yaml 第 40 行 api_key 非空（未输出值）；provider 为 mock，故未发起真实调用。该非空值仍是镜像泄漏风险（见第 6.1 节）。
- 未读取真实 Key，未调用 DeepSeek，未验证真实模型、预算计数、超时、错误映射或引用质量；真实调用 BLOCKED（未授权）。
- 健康建议/个人健康逐次授权/无证据保护等约束未被本阶段修改；未做运行时验收。

## 12. 核心业务验收

未启动 API、MySQL、Redis、RAG 或前端容器，因此以下均为静态检查或 NOT_VERIFIED，不能写成 PASS：

| 验收项 | 状态 | 说明 |
|---|---|---|
| 注册、登录、JWT、权限 | NOT_VERIFIED | 仅有源码/路由静态证据；未发 HTTP 请求 |
| UID 隔离与跨用户拒绝 | NOT_VERIFIED | 未连接数据库、未创建用户 |
| 健康档案/记录/趋势/分页/异常输入 | NOT_VERIFIED | 无运行实例 |
| 三个 AI 意图与 DeepSeek | BLOCKED | 真实调用未授权；无 RAG/API 运行 |
| RAG 真实引用/无证据保护 | BLOCKED | RAG 未部署；PHASE 16 仍 BLOCKED |
| 个人健康逐次授权 | NOT_VERIFIED | 未运行；未修改 PHASE 14 实现 |
| 运动建议 draft→确认保存→历史 | NOT_VERIFIED | 无 API/数据库；未发请求 |
| 前端页面/登录/API/错误处理 | NOT_VERIFIED | 宿主静态构建通过；未启动生产入口 |
| 健康数据日志/隐私 | NOT_VERIFIED | 未运行日志验收；未读取健康数据 |

## 13. 安全与持久化

| 项目 | 状态 | 证据/风险 |
|---|---|---|
| 密钥不进入镜像 | BLOCKED | config 第 40 行 api_key 非空，Dockerfile 复制 configs；未构建最终镜像 |
| 密钥不进入 Git | NOT_VERIFIED | 未读取环境文件/密钥；config 已 modified，未检查其提交历史内容 |
| 容器最小权限 | VERIFIED_STATIC | API Dockerfile 创建 uid 10001 并 USER app；web 未降低 nginx 默认权限 |
| 数据库最小权限 | VERIFIED_STATIC（设计）/NOT_VERIFIED（运行） | Compose 业务使用 aihealth，migrate 使用 root；未连接验证 |
| Redis 网络边界 | NOT_VERIFIED | Compose 映射 6379 且无 AUTH；未运行 |
| 健康数据日志最小化 | NOT_VERIFIED | 未运行；仅源码层静态约束 |
| 用户数据隔离 | NOT_VERIFIED | 无运行数据库/API |
| CORS/JWT | VERIFIED_STATIC（配置）/NOT_VERIFIED（运行） | Compose 有 JWT 默认占位符；未做跨域/JWT 请求 |
| RAG 内部接口鉴权 | VERIFIED_STATIC | 代码要求 X-Internal-Token；未部署验证 |
| 数据持久化 | NOT_VERIFIED | mysql-data/redis-data 卷已声明；未启动/重启；API 的 callcounter 数据无 Compose 卷 |
| 异常退出恢复 | NOT_VERIFIED | 未启动容器，未测试 restart |

其他静态风险：

- Compose 的 MySQL/Redis 使用开发默认口令；生产必须通过部署环境覆盖。
- Redis 端口公开映射且无 AUTH，网络边界需确认。
- API 的调用预算账本默认写入容器内 data/llm-callcounter.jsonl，Compose 未挂载持久卷；真实 provider 下重启会丢失账本。
- 前端 Docker 构建不可复现且 nginx 以 root 运行。
- 后端无 .dockerignore，构建上下文 502,953,526 B，含 478.2 MB 级缓存/临时目录，构建缓存可能保留敏感材料。

## 14. Compose、启动与健康检查

- 未执行 docker compose up、docker compose run、docker compose build 或其他 compose 写操作；原因是 migrate 会自动执行未授权 Migration。
- 未创建项目容器；docker ps -a 仍只有既有 114c608b3d0a。
- 静态健康检查：Compose api 使用 wget -qO- http://127.0.0.1:8080/healthz；nginx /healthz 代理到 api；RAG GET /health 无鉴权。均未运行验证。
- 未测试容器重启、数据库持久化、Redis 持久化、服务异常恢复、SSE 长连接。

## 15. 证据矩阵（VERIFIED / NOT VERIFIED / BLOCKED / UNKNOWN）

| 项目 | 状态 | 证据 |
|---|---|---|
| Docker CLI/Engine 连接 | VERIFIED_RUNTIME | docker version Server 29.3.1；ps/images/volume/network 成功 |
| 当前无挂载容器执行 | VERIFIED_RUNTIME | 临时 node 容器退出 0，NPM_HTTP=200；--rm |
| 项目源码只读挂载 | NOT_VERIFIED | 本阶段未挂载项目；8E 原操作未重试 |
| 后端 Linux 编译 | BLOCKED | 默认 Go proxy 不可达；build 停在 go mod download |
| 后端最终镜像 | BLOCKED | config api_key 非空；未构建 |
| 前端宿主生产构建 | VERIFIED_RUNTIME | npm run build 退出 0，dist 35 文件 |
| 前端 Docker 镜像 | NOT_VERIFIED / BLOCKED | npm install 卡住超过 10 分钟，无镜像 |
| RAG 部署 | BLOCKED | 无 Dockerfile/Compose 服务；端口不一致 |
| MySQL 连接 | BLOCKED | 未授权/未连接；无项目容器 |
| Migration | BLOCKED | M2 未授权，未执行 |
| Redis 连接 | NOT_VERIFIED | 宿主端口监听，未连接；无 Docker 实例 |
| DeepSeek 真实调用 | BLOCKED | 未授权；provider=mock |
| 核心业务联调 | NOT_VERIFIED | 无 API/DB/RAG 运行 |
| 健康检查/持久化/重启 | NOT_VERIFIED | 未启动项目容器 |
| 既有容器 114c608b3d0a | VERIFIED_RUNTIME（仅存在/状态） | ps 显示 Exited(0)；未操作 |
| 8E 状态 | BLOCKED | 历史拒绝；未恢复 |
| PHASE 16 状态 | BLOCKED | 无相关性阈值；未修改 |
| 配置密钥泄漏风险 | VERIFIED_STATIC | config 第 40 行非空；Dockerfile COPY configs |

## 16. 最小解锁条件

以下均为后续独立授权项，本阶段未执行：

1. **处理配置密钥**：删除/轮换 backend/configs/config.yaml 第 40 行的非空 api_key，改为部署环境变量注入；确认镜像不复制真实密钥。需要用户授权修改配置/Dockerfile。
2. **恢复后端 Linux 构建**：在 Dockerfile 或构建环境显式设置可达的 GOPROXY=https://goproxy.cn,direct，或放通 proxy.golang.org；重新执行 build，记录镜像 ID/大小/平台。不得把 Windows Go 结果当作 Linux 证据。
3. **处理前端 Docker 构建**：诊断 npm install 卡住原因，使用 npm ci 和 package-lock，或修复镜像网络；构建 aihealth-web；需要修改 Dockerfile 时另行授权。
4. **Migration 授权**：单独批准“对指定的专用数据库按序执行 000001–000006 六个 up 文件”，限定库名、失败即停、不执行 down；或提供已初始化且可验证的既有 schema。未获授权前不得 Compose up。
5. **MySQL/Redis 运行边界**：授权专用实例/账号、DB 编号、网络边界和凭据注入；不得使用 root 运行业务，不读取未知业务 key/健康数据。
6. **RAG 部署**：新增 RAG Dockerfile/Compose 服务（或明确不纳入本阶段），统一 18082/18080，挂载只读模型/索引，配置内部 Token；需要代码/部署文件修改授权。
7. **DeepSeek**：真实调用、Key 注入和预算账本持久化需单独授权；在此之前只允许 mock/静态检查。
8. **安全与持久化复核**：增加后端 .dockerignore 或 COPY 白名单、前端通用 env 排除、Redis 网络收紧、JWT/MySQL 强口令、callcounter 持久卷；启动后做健康检查、重启保留、用户隔离和日志最小化验收。

## 17. 文件 SHA-256（关键文件）

| 文件 | 字节 | SHA-256 |
|---|---:|---|
| backend/Dockerfile | 503 | 7E49B6B206E7B0EA138A14FBBAE87D5BE1EEA44B9B0DDE9046924BEE92015675 |
| frontend/Dockerfile | 211 | DFED15076E82ADF3B6D2E650B710A6827743AAD061A088136D479B4E8B02FF31 |
| deploy/docker-compose.yml | 3,019 | 414F0F0CD340A02D5AE3613A4EBDA700DD8A73D7C5BC83F7D34F8509E2DCC624 |
| deploy/nginx.conf | 1,018 | C3151404BEC77B1C3B5F41329877BC6C20257C8CD292A849BC3F5777AD8D6959 |
| backend/configs/config.yaml | 2,939 | B8B11EF2FBC8254684B62858135258806DA4481704FC7C633EE1429016D159D0 |
| backend/go.mod | 2,743 | 3B4D9C91117EF8E61652CB7D2AB7FC276732CB897DCD9F8F6575D35AC643E0EE |
| frontend/dist/index.html | 448 | E13D66BCF4956ABAC563774C9E89521251C894ACB6BD1C6987337C8761AA405F |

报告文件自身的 SHA-256 会随写入变化，交付时在最终消息给出；不在报告内自引用。

## 18. 执行边界、未执行事项与授权缺口

### 18.1 未执行

- 未执行 Migration、Seed、SQL、DDL/DML；未连接 MySQL。
- 未连接/写入 Redis；未 FLUSHDB/FLUSHALL；未读业务 key。
- 未调用真实 DeepSeek；未读取真实 Key/密码/证书。
- 未执行 PHASE 8E 原 create；未重试其参数；未做项目源码挂载。
- 未执行 docker compose up/run/build；未创建项目容器；未启动后端/前端/RAG 服务。
- 未运行 Playwright、未做浏览器端到端；未运行 Go 测试/构建（仅 Go 版本检查）。
- 未修改源码、测试、配置、Dockerfile、Compose、Migration 或安全策略；未做 Git 写。
- 未清理/删除任何既有 Docker 容器、镜像、卷、网络、缓存或项目临时目录。

### 18.2 已执行且需记录的环境动作

- 拉取 node:22-alpine 并运行一次无挂载、--rm 的网络探测容器；未形成长期容器。
- 启动两次 Docker build（后端源码上下文、前端仓库上下文），均因阻塞停止；未产生 aihealth 镜像；构建缓存/基础层保留，未清理。
- 宿主执行 npm run build，写入 frontend/dist；未修改 tracked 源文件。
- 创建 %TEMP%/p20ctx-backend-20261127202154 及构建日志；均在项目工作区外，未清理。

### 18.3 安全网拦截记录

一次 PowerShell 命令因包含敏感环境文件 basename 被 CC Safety Net 以 secret.basename.* 规则拦截；拦截发生在执行前，未访问/读取文件，未重试、未换工具绕过。随后只复制 cmd/internal 源码建立构建上下文，未检查或复制环境文件。

### 18.4 结论

PHASE 20 BLOCKED：

- 前端宿主生产构建已真实通过；
- Docker Engine 和最小无挂载容器执行已真实通过；
- 但后端 Linux 编译、后端最终镜像、前端 Docker 镜像、RAG 部署、MySQL/Migration、Redis、DeepSeek 真实调用、核心业务联调、健康检查、持久化和安全验收均未完成；
- 其中配置密钥、Go 代理、Migration 授权、RAG 打包是必须先解决的关键条件，不能用历史 PASS 或静态配置替代。

本阶段到此停止；不自动进入 PHASE 21，不清理资源，不修改未授权文件。
