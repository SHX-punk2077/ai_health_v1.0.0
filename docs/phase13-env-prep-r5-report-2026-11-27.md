# PHASE 13-ENV-PREP-R5 报告 — 当前源码后端合法构建与运行通道调查

- 阶段编号：PHASE 13-ENV-PREP-R5
- 报告状态：最终
- 执行日期：2026-11-27（Asia/Shanghai）
- 报告路径：docs/phase13-env-prep-r5-report-2026-11-27.md
- 执行依据：用户下发的 R5 Prompt；用户在会话中通过问答明确批准只读调查（问答 id：r5-readonly-approval，选择“批准执行只读调查（推荐）”）。
- 阶段结论：**BLOCKED**
- 一句话结论：**当前不存在一个已经获准、可实际执行、可以验证当前源码的后端构建与运行通道。**

> 本报告只记录只读调查结果。R5 未执行 MySQL/SQL、Migration/Seed、Go 构建或测试、Docker build/run/create/exec/pull/compose、WSL shell、后端/前端/Playwright 启动、Redis 写、系统配置修改或 Git 写操作；除本报告外没有新增或修改任何文件。

---

## 1. 执行授权、范围与边界

### 1.1 授权依据

R5 Prompt 第 8 节明确写明“本 Prompt 仅定义阶段任务，不构成执行授权。必须等待用户单独明确批准后才能执行”。用户在 R5 开始前通过会话问答明确批准“只读调查”，授权范围为：

- 只读复核 PHASE 8E/8E-R1 历史证据；
- 只读盘点 Windows、Docker、WSL 和现有工具能力；
- 只读检查当前后端源码、Dockerfile、Compose、配置加载和 healthz；
- 只读评估五条既有后端运行路径；
- 新增唯一报告 docs/phase13-env-prep-r5-report-2026-11-27.md。

### 1.2 本阶段未执行的操作

以下操作全部未执行：

- 未连接 MySQL，未执行任何 SQL；未执行 Migration、Seed、DDL、DML。
- 未读取、寻找或要求用户提供任何 MySQL 密码、DSN、JWT Secret、API Key 或凭据文件。
- 未执行 go mod download、go build、go test、gofmt 写回或其他 Go 构建/依赖命令。
- 未执行 docker run、docker create、docker exec、docker build、docker compose up/down、docker pull、docker rm、docker rmi、docker system prune。
- 未启动或停止任何容器、镜像、卷或网络。
- 未启动或停止后端、前端、Playwright、RAG sidecar。
- 未启动 WSL 发行版 shell，未修改 WSL 配置、网络、挂载或 localhost 转发。
- 未修改项目源码、配置、依赖、Migration、已有报告或 dirty/untracked 文件。
- 未修改 Windows、Docker、WSL、防火墙、网络、权限或安全策略。
- 未执行 Git add、commit、checkout、reset、stash、clean、merge、rebase、worktree 等写操作。
- 未调用真实 DeepSeek API；未创建测试用户或健康数据。

### 1.3 证据复用说明

MySQL 隔离、Redis DB1 空库、Migration 静态审查和前端静态准入分别由 R2、R3、R4 报告完成；R5 不重复执行 SQL、Redis 或 Migration 检查，直接复用其结论并只调查“当前源码后端构建/运行通道”这一 R5 专属问题。复用依据：这些证据的来源、目标环境和适用范围仍未变化；R5 的 Prompt 也禁止连接 MySQL/执行 Migration。

---

## 2. 执行时间、环境与 Git 基线

### 2.1 只读基线

| 项目 | 实测值 |
|---|---|
| 执行开始时间 | 2026-11-27T13:45:48+08:00 |
| 工作目录 | D:\GoLand_workspace\Projects\ai_health |
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain -uall | 7084 行 |
| tracked modified | 54 |
| untracked | 7030 |
| git status --porcelain（折叠） | 202 行 |
| 完整 status SHA-256 | 1B77AF0A435864C23127B2B6914CC8000679F52B9470BF251DBD3021DC4C1ACA |
| 折叠 status SHA-256 | 12E986426BF4E2AB166970C23C14C1940A3CF88BAEDD8C2F81BA4E678283C7CF |
| backend diff | 37 文件，+3085/-110 |
| R5 报告是否存在 | 否（执行前） |

SHA-256 计算方法与 R4 报告一致：对 git status --porcelain -uall 的文本按 LF 连接、去掉末尾换行，以 UTF-8 编码后计算 SHA-256；折叠统计使用 git status --porcelain（默认折叠未跟踪目录）按同一方法计算。注意：如果额外追加末尾换行，会得到不同哈希，不能与历史报告混用。

### 2.2 主机与工具

| 项目 | 实测值 |
|---|---|
| Windows | Microsoft Windows 11 家庭版 中文版，10.0.26100，Build 26100，64 位 |
| PowerShell | 7.7.0 Core |
| Go | D:\go\bin\go.exe，go1.27.4 windows/amd64 |
| CGO_ENABLED | 0 |
| GOROOT / GOPATH | D:\go / C:\Users\32951\go |
| GOMODCACHE | C:\Users\32951\go\pkg\mod |
| GOCACHE | D:\GoLand_workspace\Projects\ai_health\.tmp\gocache |
| GOTOOLCHAIN / GOPROXY | auto / https://goproxy.cn,direct |
| GOFLAGS / GOWORK | 空 / 空 |
| Docker CLI / Server | 29.3.1 / 29.3.1 |
| Docker Engine | linux/x86_64，docker-desktop，NCPU 12，内存 8,247,267,328 B，overlayfs |
| Docker context | desktop-linux |
| Docker Compose | v5.1.1 |
| Docker buildx | v0.32.1-desktop.1 |
| WSL | 默认发行版 Ubuntu-24.04，默认版本 2；WSL 2.6.3.0，内核 6.6.87.2-1 |
| MySQL80 服务 | Running，3306 有监听（PID 6880） |
| Redis | 6379 有监听（PID 2100，IPv4 与 IPv6） |
| 后端/前端端口 | 8080 无监听，5173 无监听 |
| 后端进程 | 未发现 api、go、air、backend、server 类进程 |

### 2.3 只读方法

使用 PowerShell 7.7.0 执行只读命令：git rev-parse、git status、Get-NetTCPConnection、Get-Process、go version、go env、docker version/info/context/images/ps/volume、wsl --status/--list/--version、Get-Command、Get-ChildItem、Get-CimInstance，以及对仓库文件的只读读取。所有 Docker 命令均为查询类；没有触发容器创建、镜像拉取、构建或删除。

---

## 3. PHASE 8E 历史阻塞证据摘要

### 3.1 证据来源

- docs/phase8e-linux-backend-build-offline-test-report-2026-11-26.md（72 行）
- docs/phase8e-r1-docker-execution-channel-diagnosis-report-2026-11-26.md（55 行）
- docs/phase13-tooling-r1-playwright-runtime-report-2026-11-27.md（Playwright 一次性容器证据）

### 3.2 PHASE 8E 的结论

PHASE 8E 报告结论为 BLOCKED，证据要点：

1. Docker Engine 环境预检 PASS：Engine 为 linux/x86_64；预检镜像 digest 为 sha256:8c4f7ee39e95f12739404475e5be21f2be462ddeb4470eb0f88f5edbd330a375（golang:1.27.4 linux/amd64）；镜像内 go1.27.4 linux/amd64；临时预检容器使用 --rm 清理。
2. PHASE 8E 专用依赖/工作容器（只读挂载 backend、创建隔离缓存卷）的创建命令返回 exec_command failed: Rejected(...blocked by policy)。
3. 没有 Docker daemon 错误，也没有返回容器 ID；说明失败发生在执行工具层，不是 Docker Engine 层。
4. 未运行 go mod download、go mod verify、go build、go test；未创建工作卷；项目构建没有执行。

### 3.3 PHASE 8E-R1 的补充结论

PHASE 8E-R1 报告结论亦为 BLOCKED：

- 拒绝层级确认为执行工具层，不是 Docker Engine；
- Docker CLI/Engine 29.3.1 可用；指定镜像存在且为 linux/amd64；
- 已有容器 114c608b3d0a（golang:1.27.4-bookworm，Exited(0)）和 23 个卷；卷归属不明，未操作；
- 已允许的容器创建通道未确认；最小容器验证未执行；
- 明确要求不重试、不修改策略、不切换执行通道。

### 3.4 Playwright 一次性容器证据的边界

Phase 13-TOOLING-R1 报告记录：2026-11-27 07:40:17 在当前执行层成功创建了一次性容器 aihealth-p13-r1-20261127，命令包含 docker run -d --name ... --user pwuser --network bridge --shm-size=1g mcr.microsoft.com/playwright:v1.56.1-noble sleep infinity；07:40:48 用 docker rm -f 删除，镜像保留，容器无挂载、无端口映射、无持久卷。

该证据证明“当前执行层在另一次获授权场景下可以创建一次性容器”，但不能证明 PHASE 8E 被拒的“只读项目挂载 + 新建缓存卷 + go mod download/build”通道已经恢复。R5 没有据此重试 8E，也没有把该证据写成 8E 已解除。

### 3.5 8E 证据状态

| 检查项 | 状态 | 说明 |
|---|---|---|
| Docker CLI 可用 | PASS | 29.3.1 |
| Docker Engine 可用 | PASS | linux/x86_64 |
| 指定 Go 镜像存在 | PASS | 8c4f7...，镜像内 go1.27.4 |
| 8E 工作容器创建 | BLOCKED | 执行工具层 Rejected，无容器 ID |
| 8E 构建执行 | BLOCKED | 未运行 go mod download/build/test |
| 8E 阻塞原因是否可精确定位 | NOT VERIFIED | 仅有 Rejected/blocked by policy 文本，策略细节不可用 |
| 8E 是否解除 | 否 | 仍为 BLOCKED |

---

## 4. Windows 本机能力清单

### 4.1 已具备能力

- Windows 11 26100，PowerShell 7.7.0 Core 可用；
- Go 1.27.4 windows/amd64 可用；
- CGO_ENABLED=0，依赖均为纯 Go（见第 7 节）；
- 可从命令行读取源码、配置和 Git 状态；
- 可执行只读环境盘点。

### 4.2 关键限制

- 本机没有当前源码构建产物。backend 下只有 backend/.tmp 中的旧二进制：
  - backend/.tmp/api.exe：20,015,616 B，2026-11-22T08:13:37；
  - backend/.tmp/api-step4.exe：20,142,592 B，2026-11-22T10:24:48；
  - backend/.tmp/api-step2-it.exe：20,232,192 B，2026-11-22T13:19:14。
  这些文件均早于当前源码的最新修改时间，禁止作为当前源码运行证据；R5 未使用、复制或删除。
- backend/.gobuild 当前为空（未发现文件）。
- 8080 无监听，没有后端进程。
- Windows Go 理论上可用 GOOS=linux GOARCH=amd64 交叉编译纯 Go 后端，但 R5/PHASE 8E 明确禁止用 Windows Go 替代受阻的 Linux 构建路径；R5 没有执行任何构建，也没有把“理论可行”写成已具备运行通道。

### 4.3 Windows 能力状态

| 能力 | 状态 | 证据/限制 |
|---|---|---|
| 只读环境盘点 | PASS | PowerShell 7.7.0 |
| Go 工具存在 | PASS | go1.27.4 windows/amd64 |
| 当前源码构建产物 | BLOCKED | 无当前源码二进制；旧二进制禁止使用 |
| Windows Go 构建当前源码 | BLOCKED | 政策禁止替代 Linux 构建路径；未授权、未执行 |
| Windows 原生运行 API | NOT APPLICABLE / BLOCKED | 项目不强制 Windows 原生运行；且无合法构建产物 |

---

## 5. Docker Engine 与现有镜像能力清单

### 5.1 Docker Engine

- Docker CLI 与 Server 均为 29.3.1；
- Engine OSType=linux，Architecture=x86_64，Name=docker-desktop，NCPU=12，MemTotal=8,247,267,328，Driver=overlayfs；
- 当前 context 为 desktop-linux；
- Docker Compose v5.1.1，buildx v0.32.1-desktop.1 可用；
- 现有容器只有 114c608b3d0a（golang:1.27.4-bookworm，Exited(0) 约 6 小时前，名称 elegant_poitras）；
- 现有卷 24 个；
- R5 未创建、启动、停止、删除任何容器、镜像、卷或网络。

### 5.2 本地镜像清单

| 镜像 | ID | 大小 | 平台 | 备注 |
|---|---|---|---|---|
| golang:<none> | sha256:8c4f7ee39e95f12739404475e5be21f2be462ddeb4470eb0f88f5edbd330a375 | 1.24GB / 300,740,544 B | linux/amd64 | 8E 预检镜像；GOLANG_VERSION=1.27.4 |
| golang:1.27.4-bookworm | sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 | 1.25GB / 300,747,070 B | linux/amd64 | GOLANG_VERSION=1.27.4，GOTOOLCHAIN=local |
| mcr.microsoft.com/playwright:v1.56.1-noble | sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a | 3.68GB | linux/amd64 | Playwright R1 已使用；非后端构建镜像 |

### 5.3 Dockerfile 所需镜像的本地可用性

backend/Dockerfile 使用两个基础镜像：

- 构建阶段：FROM golang:1.27-alpine
- 运行阶段：FROM alpine:3.20

只读检查结果：

| 镜像 | 本地是否存在 | 结果 |
|---|---|---|
| golang:1.27-alpine | 否 | MISSING |
| alpine:3.20 | 否 | MISSING |
| mysql:8.0（Compose 需要） | 否 | MISSING |
| redis:7-alpine（Compose 需要） | 否 | MISSING |
| migrate/migrate:v4.17.1（Compose 需要） | 否 | MISSING |

因此仅凭现有本地镜像不能离线执行 backend/Dockerfile 的 build；拉取基础镜像、执行 docker build 或 docker compose 均未获 R5 授权，R5 未执行。

### 5.4 Docker 能力状态

| 能力 | 状态 | 说明 |
|---|---|---|
| Docker CLI/Engine 查询 | PASS | 29.3.1，linux/x86_64 |
| 现有容器/镜像/卷盘点 | PASS | 1 个既有容器、3 个镜像、24 个卷 |
| Dockerfile 离线构建 | BLOCKED | 两个基础镜像本地缺失；需 pull |
| 项目镜像构建 | BLOCKED | 未授权；8E 构建通道未恢复 |
| 容器创建/运行 | BLOCKED | 8E 工作容器被拒；R5 不重试 |
| Compose 部署 | BLOCKED | 面向业务库 ai_health/root，不适用于测试库隔离；镜像缺失 |

---

## 6. WSL 可用性清单

### 6.1 只读状态

| 项目 | 实测值 |
|---|---|
| 默认发行版 | Ubuntu-24.04 |
| 默认版本 | 2 |
| 发行版状态 | Ubuntu-24.04 Running；docker-desktop Running |
| WSL 版本 | 2.6.3.0 |
| 内核 | 6.6.87.2-1 |
| WSLg | 1.0.71 |
| bash 路径 | C:\Windows\System32\bash.exe 与 WindowsApps 别名存在 |
| sh | 不在 PATH |
| 最近是否执行 WSL 发行版 shell | 否；R5 未执行，未重试历史失败路径 |

### 6.2 历史失败证据

docs/phase8a-linux-build-environment-report-2026-11-26.md 和 docs/phase8-unblock-report-2026-11-26.md 记录了同一失败：执行 wsl -d Ubuntu-24.04 -- sh -lc ... 时返回 WSL localhost 通信错误，发行版未能执行 shell 命令。该失败记录保留，R5 未反复尝试。

### 6.3 WSL 能力状态

| 能力 | 状态 | 说明 |
|---|---|---|
| 发行版存在且 Running | PASS | Ubuntu-24.04 / docker-desktop |
| WSL 版本查询 | PASS | 2.6.3.0 |
| WSL shell 入口 | BLOCKED | 历史 localhost 通信错误，未重试 |
| WSL 内 Linux Go | NOT VERIFIED | 未进入 shell，未检查 |
| 用 WSL 构建后端 | BLOCKED | 技术入口失败；且属于绕过 8E，未授权 |

结论：Ubuntu-24.04 处于 Running 状态不等于可用于构建。WSL 既没有已证明可用的 shell 通道，也不能作为绕过 PHASE 8E 的替代执行路径。

---

## 7. 当前源码后端静态运行依赖清单

### 7.1 源码身份与工作区状态

- 分支 main，HEAD ef7859d655683f63aad939193440bad2ac6e6aa4；
- 工作区不是干净状态：54 个 tracked modified（backend 37 个文件，+3085/-110）和 7030 个 untracked；
- 后端源码存在未提交修改，因此“当前源码”不能只用 HEAD 标识，必须同时记录工作树状态；
- 没有当前源码构建产物；旧 backend/.tmp/api*.exe 均早于当前源码，禁止使用；
- 没有 backend/.gobuild 产物；
- 未执行任何构建或版本注入，因此无法提供当前源码二进制的 SHA-256。

### 7.2 语言与构建依赖

| 项目 | 事实 | 判断 |
|---|---|---|
| Go 版本 | backend/go.mod 声明 go 1.27.4；本机 Go 1.27.4；Docker 镜像 GOLANG_VERSION=1.27.4 | 版本匹配 |
| CGO | Dockerfile 设置 CGO_ENABLED=0；源码未发现 import "C"、cgo 或 build tag | 纯 Go，无 CGO 依赖 |
| 外部系统库 | 未发现依赖外部 C 库；运行镜像安装 ca-certificates、tzdata、wget | 无额外系统库要求 |
| MySQL | go-sql-driver/mysql、gorm.io/driver/mysql；启动时 NewDB 失败 Fatal | 必须有可达 MySQL |
| Redis | go-redis/v9；启动时 NewRedis 失败仅 Warn，但 healthz Ping 失败返回 503 | 必须有可用 Redis 才能 healthz 200 |
| AI | provider=mock 时 llm.NewMock，无网络、无密钥 | 可用 mock 避免真实 DeepSeek 调用 |
| 模块下载 | Dockerfile 中 RUN go mod download；本机未执行 | 构建需要模块缓存或网络 |
| vendor | backend/vendor 不存在 | 不能依赖 vendor 离线构建 |

### 7.3 启动入口与启动顺序

backend/cmd/api/main.go 的静态顺序：

1. 解析 -config（默认 AIH_CONFIG 或 configs/config.yaml）；
2. config.Load；失败 log.Fatalf；
3. 初始化 logger；
4. AI 启动检查：CheckStartupKey、CheckAuthorizedTarget；非 mock 且启用 AI 时必须有密钥并通过目标白名单；mock 不发起真实调用；
5. bootstrap.NewDB：GORM 打开 MySQL，normalizeDSN 强制 ParseTime=true、Loc=UTC、time_zone='+00:00'，PingContext 5 秒；失败 Fatal；
6. bootstrap.NewRedis：创建客户端并 Ping；失败仅 Warn；
7. bootstrap.New：构建 JWT、repository、service、handler、router；
8. http.Server Addr=cfg.Server.Addr；默认配置为 :8080；启动监听。

关键结论：

- 启动要求 MySQL 可达，但不要求 Schema 已初始化；NewDB 不执行 AutoMigrate，SetupJoinTables 只注册 join 表，不建表、不查询。
- Redis 不可用时进程可以启动，但 healthz 会返回 503；因此 healthz 200 需要可用 Redis。
- healthz 只检查 Redis，不检查 MySQL、Schema、Migration 或业务数据；healthz 200 不能证明 Schema 已初始化。

### 7.4 配置默认值与外部配置要求

backend/configs/config.yaml 的默认值（只读，不输出任何密钥）：

- server.addr 为 :8080，绑定所有接口；不是仅 127.0.0.1；
- mysql.dsn 为空；
- redis.addr 为 127.0.0.1:6379，password 为空，db 为 0；
- jwt.secret 为空；jwt.issuer 为 ai-health；access 2h，refresh 168h；
- ai.enabled 为 true，provider 为 mock，base_url 为空，api_key 为空，api_key_env 为 AIH_AI_API_KEY；
- rag.base_url 为 http://127.0.0.1:18082，internal_token 为空；
- cors 仅 http://localhost:5173；
- log 为 info/console。

配置校验要求：

- jwt.secret 至少 32 字节；
- mysql.dsn 不能为空；
- 因此仓库默认配置不能直接启动，必须在仓库外提供有效配置或安全环境变量注入。

环境变量覆盖的显式列表（config.go 的 override 段）：

- AIH_SERVER_MODE、AIH_MYSQL_DSN、AIH_REDIS_ADDR、AIH_REDIS_PASSWORD、AIH_JWT_SECRET、AIH_AI_API_KEY；
- AIH_AI_BASE_URL、AIH_AI_PROVIDER、AIH_AI_MODEL；
- AIH_INTERNAL_TOKEN、AIH_RAG_BASE_URL、AIH_RAG_INTERNAL_TOKEN、AIH_RAG_RERANK_ENABLED、AIH_AI_ENABLED；
- 没有显式的 AIH_REDIS_DB 或 AIH_SERVER_ADDR override。

Viper 行为补充（静态代码路径，未运行验证）：

- config.Load 使用 viper.New、SetEnvPrefix("AIH")、SetEnvKeyReplacer(".", "_")、AutomaticEnv()，然后 Unmarshal；
- Viper v1.19.0 的 Unmarshal 先取 AllKeys（包含 YAML 中已有的 redis.db、server.addr 键），再通过 Get/find 查找；find 在 automaticEnvApplied 为真时会检查带前缀的环境变量；
- 因而 AIH_REDIS_DB、AIH_SERVER_ADDR 可能覆盖 YAML 中已有键，尽管它们不在显式 override 列表中；
- 这是静态推断，未用运行验证；R5 不把 AIH_REDIS_DB 写成已验证可用。更可控的方案仍是仓库外 YAML 明确写 redis.db: 1；两种方式都需要在后续阶段单独验证。

### 7.5 Dockerfile 静态审查

backend/Dockerfile（20 行，SHA-256 7e49b6b206e7b0ea138a14fbbae87d5be1eea44b9b0dde9046924bee92015675）：

- 构建阶段：FROM golang:1.27-alpine AS build；WORKDIR /src；ENV CGO_ENABLED=0 GOOS=linux；COPY go.mod go.sum ./；RUN go mod download；COPY . .；RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api；
- 运行阶段：FROM alpine:3.20；RUN apk add --no-cache ca-certificates tzdata wget && adduser -D -u 10001 app；WORKDIR /app；COPY --from=build /out/api /app/api；COPY configs /app/configs；RUN chown -R app:app /app；USER app；EXPOSE 8080；ENTRYPOINT ["/app/api","-config","/app/configs/config.yaml"]。

静态判断：

1. 两个基础镜像本地均不存在，离线构建不可行；需要 pull 或替换基础镜像，二者都需单独授权。
2. RUN go mod download 需要模块缓存或网络；本机未执行，无法证明缓存完整。
3. backend/.dockerignore 不存在；COPY . . 会把 backend/.tmp、backend/.gobuild、dirty/untracked 内容带入构建上下文，构建非 hermetic，可能把旧二进制或无关文件带入镜像。
4. COPY configs /app/configs 会烘焙仓库默认配置；默认 DSN/JWT 为空，镜像直接启动会失败；需要环境变量覆盖或挂载外部配置。
5. ENTRYPOINT 固定 /app/configs/config.yaml；若使用外部配置，通常需要挂载或修改镜像，均超出 R5。
6. 镜像内运行用户为 UID 10001 的非 root 用户；这一点是正面设计，但不解决构建通道问题。
7. server.addr 默认 :8080，绑定所有接口；源码层面不存在仅绑定 127.0.0.1 而导致容器外部无法访问的配置问题。Docker 容器端口映射与容器网络仍未验证（R5 未启动容器）。

### 7.6 healthz 与运行条件

healthz 实现（backend/internal/router/router.go）：

- GET /healthz；
- 调用 store.Ping（Redis）；
- Redis 失败返回 503，JSON 包含 status=degraded 与 redis 错误；
- Redis 成功返回 200，JSON 为 status=ok；
- 不检查 MySQL、Schema、Migration 或业务数据。

因此后端可启动的必要条件与 healthz 200 的必要条件不同：

- 启动最低条件：有效配置、JWT >=32 字节、MySQL 可达、bootstrap.New 成功；
- healthz 200 条件：Redis 可达；
- 业务验收条件：Schema 初始化（M2）、测试库账号、测试用户、健康数据等，均不在 R5 范围。

### 7.7 Compose 静态审查

deploy/docker-compose.yml（105 行，SHA-256 414f0f0cd340a02d5ae3613a4ebda700dd8a73d7c5bc83f7d34f8509e2dcc624）：

- name 为 ai-health；
- mysql 服务使用 mysql:8.0，业务库 ai_health，固定容器名，默认 root/app 口令为占位值；
- redis 服务使用 redis:7-alpine，AOF，6380 映射到 6379；
- migrate 服务使用 migrate/migrate:v4.17.1，root DSN，挂载 backend/migrations；
- api 服务 build backend/Dockerfile，使用业务库账号和 AIH_REDIS_ADDR=redis:6379，AIH_JWT_SECRET 为默认占位值，AIH_AI_PROVIDER=mock；
- web 服务 build frontend/Dockerfile，nginx，80。

该 Compose 面向业务库 ai_health 和 root 迁移，不适用于专用测试库 ai_health_p13_20261127_test 的隔离方案；所需 mysql、redis、migrate 镜像本地不存在；compose 会触发拉取/构建，R5 未执行。R5 报告不复制任何默认口令值。

---

## 8. 五条既有路径逐项评估矩阵

| # | 路径 | 所需能力 | 当前已具备 | 当前缺少 | 是否受 8E 冻结约束 | 是否需新授权 | 证据状态 | 结论 |
|---:|---|---|---|---|---|---|---|---|
| 1 | Windows 本机 Go | Windows Go 工具链、源码、构建依赖、运行环境 | go1.27.4 windows/amd64；CGO=0；源码可读 | 当前源码构建产物；构建授权；Linux 目标运行通道 | 是（禁止替代受阻 Linux 构建路径） | 是（构建与运行均需授权） | 静态可读；未构建 | BLOCKED |
| 2 | 当前 WSL Linux | 可用的 WSL shell、Linux Go、构建依赖 | Ubuntu-24.04 Running；WSL 2.6.3.0 | WSL shell 通道（历史 localhost 通信错误）；Linux Go 未验证；构建授权 | 是（禁止用 WSL 绕过 8E） | 是 | shell 未执行；历史失败有记录 | BLOCKED |
| 3 | 现有 Docker Go 镜像 | 可创建构建容器、挂载源码、隔离缓存、执行 go build | golang:1.27.4-bookworm 与 8c4f7... 存在且 linux/amd64，Go 1.27.4 | 8E 工作容器创建通道；容器创建授权；构建命令授权 | 是（8E 工作容器被拒，未恢复） | 是 | 镜像存在；容器创建被拒；未重试 | BLOCKED |
| 4 | 当前 Docker Engine | Docker build/buildx、基础镜像、模块下载、运行容器 | Docker CLI/Engine 29.3.1；buildx、compose 可用 | golang:1.27-alpine、alpine:3.20 等基础镜像；pull 授权；build/run 授权；8E 通道 | 是 | 是 | 只读盘点 PASS；构建未执行 | BLOCKED |
| 5 | 现有 Codex/DSH 执行能力 | 只读盘点、命令执行、容器创建策略 | PowerShell 与 Docker CLI 查询可用；Playwright 一次性容器在另一授权场景创建成功 | 8E 专用构建容器未被证明可创建；无重试授权；策略原因未知 | 是（不得重试、不得规避） | 是（新的最小验证需单独授权） | 只读能力 PASS；8E 构建通道 BLOCKED | BLOCKED（仅存在线索） |

补充说明：

- 路径 1 的“技术可行性”不等于合法性：R5 Prompt 和 PHASE 8E 冻结约束都禁止用 Windows Go 替代受阻的 Linux 构建路径；R5 未执行任何构建，不能把“能交叉编译”写成“已有运行通道”。
- 路径 3/4 的“镜像存在、Engine 运行、CLI 可用”不等于“项目构建通道可用”；8E 的失败点在执行工具层，且没有容器 ID。
- 路径 5 的 Playwright 证据只证明当前执行层在某次获授权的一次性容器场景可用，不能证明 8E 的只读源码挂载 + 新缓存卷 + go mod download/build 通道已恢复；R5 没有据此重试 8E。
- R5 没有创造第六条替代路径，也没有尝试 Windows Go、WSL 或现有容器来规避限制。

---

## 9. 最终结论：是否存在合法后端构建与运行通道

**结论：不存在。阶段结论为 BLOCKED。**

判断依据：

1. **源码静态可构建性不等于已获准可执行通道**：Go 1.27.4、CGO=0、纯 Go 依赖和 Dockerfile 多阶段构建在静态上看是完整的；但 R5 没有执行构建，也没有获得构建授权。
2. **8E 的执行工具层拒绝仍未解释或恢复**：8E 工作容器创建返回 Rejected(...blocked by policy)，没有 Docker daemon 错误、没有容器 ID；R5 不重试、不改策略，因此不能把 8E 视为已解除。
3. **Dockerfile 不能离线构建**：golang:1.27-alpine 与 alpine:3.20 本地缺失；需要 pull 或改基础镜像，均未授权。
4. **没有当前源码二进制**：backend/.tmp 中三个旧二进制均早于当前源码，禁止使用；backend/.gobuild 为空。
5. **Windows Go 和 WSL 都是被明确禁止的替代通道**：R5 Prompt 要求不得用 Windows Go 代替受阻 Linux 构建路径，不得用 WSL 或其他执行通道绕过 8E；WSL shell 本身还存在历史通信失败。
6. **即使有二进制，也还缺合法 Linux 运行通道和外部配置**：Docker 容器创建通道未确认；外部配置（测试库 DSN、独立 JWT Secret、Redis DB1、AI mock）需要安全注入；M2 Schema 仍需单独授权。
7. **healthz 不能作为 Schema 完成证据**：healthz 只检查 Redis，不检查 MySQL/Schema；后续不能把 healthz 200 写成 Schema 或 PHASE 13 已完成。

因此，本阶段不能给出 PASS 或 CONDITIONAL PASS；只能给出 BLOCKED。R5 的“只读调查”本身完成，但“当前源码后端合法构建与运行通道”不存在。

### 9.1 阶段结束条件四问四答

| 问题 | 回答 |
|---|---|
| 当前是否存在合法后端运行通道？ | **否**。阶段结论 BLOCKED。 |
| 如果不存在，真正缺少的最小条件是什么？ | 见第 10 节 U1–U4：8E 执行通道说明/新的最小容器验证、当前源码 Linux 二进制或合法构建授权、外部配置与凭据安全注入、合法 Linux 运行通道。 |
| 哪些问题可以通过单独授权解决？ | U2（构建或用户提供二进制）、U3（配置与凭据注入）、U4（运行通道）、U5（M2 Schema）、U6（前端/Playwright）均可通过用户另行明确授权推进；U1 还需要执行环境提供方说明策略或用户批准新的最小验证。 |
| 哪些问题仍然受到 PHASE 8E BLOCKED 限制？ | 8E 专用构建容器创建（只读源码挂载 + 新缓存卷 + go mod download/build）及其等价容器构建路径；Windows Go 和 WSL 不能作为绕过该限制的通道。 |

---

## 10. 最小解锁条件

以下条件按依赖顺序排列。每一项都需要用户单独明确授权或用户侧动作；R5 不自动执行任何一项。

### 10.1 必须先解决：8E 执行通道

需要用户或执行环境提供方明确以下之一：

1. 说明并解除 8E 被拒的执行工具策略，允许在受控条件下创建构建容器；
2. 明确授权一次新的、最小化的容器创建验证，使用本地已有的 golang:1.27.4-bookworm 或 8c4f7... 镜像，--pull=never，无项目挂载、无持久卷、无网络依赖，先验证容器创建和执行 go version；不得重试原 8E 命令；
3. 或由用户提供当前源码在合法环境中构建出的 Linux 二进制及可核验的构建证据。

注意：R5 不能把 Playwright 一次性容器成功写成 8E 已恢复；任何新的最小验证都必须单独批准，并且不能扩大到未经授权的挂载、构建或运行。

### 10.2 当前源码身份与构建产物

如果选择构建：

- 明确构建授权；
- 明确构建通道（不使用被拒的 8E 原命令）；
- 记录源码 HEAD、工作树状态、Go 版本、构建命令、CGO、目标 OS/ARCH；
- 构建后记录二进制路径、大小、SHA-256；
- 不得使用 backend/.tmp 旧二进制。

如果选择用户提供二进制：

- 提供当前源码对应的 Linux 二进制；
- 提供 SHA-256、构建时间、Go 版本、构建命令或等价构建证据；
- 提供源码 HEAD 与工作树差异说明，证明二进制与“当前源码”对应。

### 10.3 外部运行配置与凭据

需要安全注入，不得写入仓库或报告：

- 测试库 ai_health_p13_20261127_test 的 DSN，使用 aihealth_p13_app@127.0.0.1；
- 独立 JWT Secret，至少 32 字节；
- Redis 独立 DB（当前计划 DB1），不得使用 DB0；DB15 不使用、不清理；
- AI provider=mock，不配置真实 DeepSeek API Key；
- 不设置 AIH_TEST_MYSQL_DSN；
- 建议使用仓库外 YAML 明确 redis.db: 1；如果使用 AIH_REDIS_DB，必须先验证 Viper 覆盖行为，不能假定已生效。

凭据必须通过安全方式注入；R5 不读取、不寻找凭据文件。R3 报告中使用的凭据文件已删除；后续阶段需要用户重新提供安全注入方式或重置账号口令。

### 10.4 合法 Linux 运行通道

- 如果使用 Docker 运行后端，需要单独授权容器创建与运行，并确认 8E 策略是否允许；
- 如果使用用户本机或用户提供的合法 Linux 环境，需要明确运行命令、监听地址、配置路径和清理边界；
- 不得用 Windows Go 替代 Linux 构建路径，不得用 WSL 绕过 8E；
- 后端默认监听 :8080；运行后只验证 healthz，不进行健康业务写入。

### 10.5 Schema 与 PHASE 13 前置

- M2 手工 Migration 需要用户单独明确批准；migrate CLI 当前不存在（Get-Command migrate 为空），不能自动下载或安装；
- M2 成功后验证 19 张应用表、关键表、sys_user/health_profile/health_record 为空；
- 测试用户注册、登录、健康档案/记录 CRUD 留待 PHASE 13 单独授权；
- 不得把 M2 成功写成 PHASE 13 完成。

### 10.6 前端与 Playwright

- 后端 healthz 200 后，才允许启动前端 5173 并验证 /login 与 /api 代理；
- 前端只能使用现有依赖和现有 Vite 配置，不修改 vite.config.ts、package.json 或 lockfile；
- Playwright 只能在固定镜像、一次性容器、pwuser、bridge、shm-size=1g、无项目挂载/无 socket/无端口/无持久卷条件下验证容器到宿主 5173/8080；
- 容器网络失败时不得改防火墙、路由或使用 privileged/host network。

### 10.7 最小解锁总结

| 编号 | 解锁项 | 责任方 | 当前状态 |
|---|---|---|---|
| U1 | 8E 执行通道说明或新的最小容器验证授权 | 用户/执行环境提供方 | 未解决 |
| U2 | 当前源码 Linux 二进制或合法构建授权 | 用户/执行者 | 未解决 |
| U3 | 测试库 DSN、JWT、Redis DB1、AI mock 的安全配置注入 | 用户 | 未解决 |
| U4 | 合法 Linux 运行通道与启动授权 | 用户 | 未解决 |
| U5 | M2 Migration 单独授权与 Schema 验证 | 用户 | 未解决 |
| U6 | 前端 5173、/api 代理、Playwright 连通性授权 | 用户 | 未解决 |

只有 U1–U4 同时成立，才可能获得“当前源码后端 healthz 200”的运行证据；U5 是 PHASE 13 业务验收前置；U6 是环境准入后续项。

---

## 11. 后续阶段依赖关系与禁止越权事项

### 11.1 依赖关系

1. 先解决 U1（8E 通道）与 U2（构建产物/构建授权）；
2. 再解决 U3（外部配置与凭据）与 U4（合法运行通道）；
3. 启动后端并验证 healthz 200；
4. 用户单独批准 M2，完成 Schema 初始化与空表检查；
5. 启动前端 5173，验证 /login 与 /api 代理；
6. 验证 Playwright 一次性容器到宿主 5173/8080；
7. 用户另行授权 PHASE 13，才可注册测试用户、登录和健康业务验收；
8. PHASE 8E 只有在出现新的、可核验且符合授权范围的执行能力证据后，才可建议重新评估；R5 不解除、不恢复 8E。

### 11.2 本阶段结束后的禁止事项

- 不自动执行 M2 Schema 初始化；
- 不自动启动后端；
- 不自动启动前端；
- 不自动启动 Playwright；
- 不自动进入 PHASE 13；
- 不自动恢复 PHASE 8E；
- 不执行任何 Docker build/run/create/exec/pull/compose；
- 不执行任何 MySQL SQL、Migration、Seed、DDL、DML；
- 不执行任何 Redis 写操作；
- 不修改项目源码、配置、依赖、Migration、已有报告或 dirty/untracked 文件；
- 不修改 Windows、Docker、WSL、防火墙、网络、权限或安全策略；
- 不读取或输出密码、DSN、JWT Secret、API Key、Token 或真实健康数据；
- 不执行 Git 写操作。

---

## 12. Git 前后状态对比

### 12.1 执行前

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| status --porcelain -uall | 7084 行（54 tracked modified + 7030 untracked） |
| status --porcelain（折叠） | 202 行 |
| 完整 status SHA-256 | 1B77AF0A435864C23127B2B6914CC8000679F52B9470BF251DBD3021DC4C1ACA |
| 折叠 status SHA-256 | 12E986426BF4E2AB166970C23C14C1940A3CF88BAEDD8C2F81BA4E678283C7CF |

### 12.2 执行后

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4（未变） |
| status --porcelain -uall | 7085 行（54 tracked modified + 7031 untracked） |
| status --porcelain（折叠） | 203 行 |
| 完整 status SHA-256 | BD8E01A3C605D97801C5F851AECDB038F7D443137378437A864E5F9C1C80696F |
| 折叠 status SHA-256 | 21694C9B98C9F3506781E62E9CD71DBF78A86B3A40C005ACBD2AC4BAD747D5DE |
| 新增文件 | docs/phase13-env-prep-r5-report-2026-11-27.md |
| 其他文件变化 | 无（除既有 dirty/untracked 外） |

说明：本阶段只新增该报告；没有修改任何已有文件，没有执行 Git 写操作。Git 后状态在报告写入后实测，详见本节最终值。

---

## 13. 未验证事项、风险与结论标记

### 13.1 未验证事项

| 事项 | 状态 | 原因 |
|---|---|---|
| 8E 被拒策略的具体原因 | NOT VERIFIED | 仅有 Rejected/blocked by policy 文本，策略细节不可得 |
| Dockerfile 实际构建 | NOT VERIFIED | 未授权；基础镜像缺失；未执行 |
| 当前源码二进制及 SHA-256 | NOT VERIFIED / BLOCKED | 无构建产物；旧二进制禁止使用 |
| WSL shell 与 Linux Go | NOT VERIFIED | 历史 localhost 通信错误；R5 未重试 |
| 后端实际启动与 healthz | NOT VERIFIED | 未获准启动；无合法通道 |
| AIH_REDIS_DB 是否覆盖 redis.db | NOT VERIFIED | 仅静态推断，未运行验证 |
| Docker 容器到宿主网络 | NOT VERIFIED | 未启动容器；R5 不授权 |
| M2 Schema | NOT VERIFIED | 未获授权；migrate CLI 不存在 |
| 前端 5173 与 /api 代理 | NOT VERIFIED | 后端未启动；未授权 |
| Playwright 到 5173/8080 | NOT VERIFIED | 未启动；R5 不授权 |

### 13.2 风险

- **构建上下文风险**：backend/.dockerignore 不存在，COPY . . 会把 backend/.tmp 旧二进制、backend/.gobuild 和 dirty/untracked 内容带入构建上下文；若未来授权构建，必须先审查上下文和清理边界。
- **默认配置风险**：Dockerfile 烘焙的默认配置 DSN/JWT 为空，直接启动会失败；必须通过环境变量或外部配置覆盖，不能把“镜像构建成功”写成“可启动”。
- **Redis DB 风险**：默认 redis.db=0；测试要求 DB1；AIH_REDIS_DB 覆盖行为未运行验证；不得假定已生效。
- **healthz 误读风险**：healthz 只检查 Redis；healthz 200 不能证明 MySQL、Schema、Migration 或业务数据就绪。
- **8E 重试风险**：Playwright 一次性容器成功不能证明 8E 构建通道恢复；不得据此重试 8E 或扩大授权。
- **凭据风险**：R5 未读取凭据；后续若需连接测试库，必须由用户安全注入，不得在命令行、报告、日志输出密码/DSN/JWT。
- **政策风险**：Windows Go、WSL 或现有容器都可能被视为绕过 8E；必须等用户明确政策决定，不能自行解释为允许。

### 13.3 结论标记汇总

| 项目 | 状态 | 说明 |
|---|---|---|
| PHASE 8E 历史证据复核 | PASS | 只读复核完成，失败层级与未执行项明确 |
| PHASE 8E 构建通道 | BLOCKED | 执行工具层拒绝未恢复 |
| Windows 环境盘点 | PASS | 版本、Go、端口、进程只读盘点完成 |
| Windows Go 构建通道 | BLOCKED | 禁止替代 Linux 构建路径；未授权 |
| Docker Engine/镜像盘点 | PASS | Engine、镜像、容器、卷只读盘点完成 |
| Dockerfile 离线构建 | BLOCKED | 基础镜像缺失；未授权 |
| WSL 状态盘点 | PASS | 发行版与版本只读检查完成 |
| WSL 构建通道 | BLOCKED | shell 历史失败；禁止绕过 8E |
| 后端源码静态检查 | PASS | 构建依赖、启动顺序、配置、healthz 已静态审查 |
| 当前源码二进制 | BLOCKED | 无合法当前源码构建产物 |
| 当前源码后端运行通道 | BLOCKED | 无已获准、可执行、可验证通道 |
| Git 只读基线 | PASS | 前后状态已记录；仅新增报告 |
| 阶段总体 | BLOCKED | 见第 9 节 |

---

## 14. 方法与可复核证据

### 14.1 关键只读命令

- git rev-parse --abbrev-ref HEAD；git rev-parse HEAD；git status --porcelain -uall；git status --porcelain；git diff --numstat -- backend
- go version；go env GOVERSION GOOS GOARCH CGO_ENABLED GOROOT GOPATH GOMODCACHE GOCACHE GOTOOLCHAIN GOPROXY GOFLAGS GOWORK
- docker version；docker info；docker context show；docker compose version；docker buildx version；docker ps -a；docker images；docker volume ls；docker image inspect
- wsl --status；wsl --list --verbose；wsl --version
- Get-NetTCPConnection -State Listen；Get-Process；Get-Command migrate；Get-ChildItem backend/.tmp、backend/.gobuild
- 只读读取 backend/Dockerfile、backend/go.mod、backend/go.sum、backend/cmd/api/main.go、backend/internal/config/config.go、backend/internal/bootstrap/db.go、redis.go、app.go、backend/internal/router/router.go、backend/configs/config.yaml、deploy/docker-compose.yml 等。

### 14.2 文件哈希（只读审查对象）

| 文件 | 行数/大小 | SHA-256 |
|---|---|---|
| backend/Dockerfile | 20 行 / 503 B | 7e49b6b206e7b0ea138a14fbbae87d5be1eea44b9b0dde9046924bee92015675 |
| backend/go.mod | 68 行 / 2743 B | 3b4d9c91117ef8e61652cb7d2ab7fc276732cb897dcd9f8f6575d35ac643e0ee |
| backend/go.sum | 213 行 / 18817 B | fbb703993f12cdfbaf9e463e14f6ff2104c1ebc9f7d0c51c689560d5a106c428 |
| backend/cmd/api/main.go | 123 行 / 3639 B | a4c4c550ea0299e99f52188493ffbc517149022f5a3c7c86cc12aa37e18dccfe |
| backend/internal/config/config.go | 479 行 / 18449 B | f008445e994a4a978826ac64f02ef7357f8005a49f839dd9fb1423f943f6e523 |
| backend/internal/bootstrap/db.go | 110 行 | 5c7bd71cc1dbf939e4f83fe2ada9394ca80e77c10eb140b5a825febb09d52299 |
| backend/internal/bootstrap/redis.go | 29 行 | bf9f05e82267df09b7d30cb9c190769dde1a8d77cf8c2386f656c51774f99aff |
| backend/internal/bootstrap/app.go | 149 行 | f857aa7943d66851c440ce8aeb5ed745f1b0e7f7dbd385429aa64f4849b0effa |
| backend/internal/router/router.go | 71 行 | 93df2e9ab317de8a3484bc267f66dfe490f582eaccf628a0d7e5d628cd3223db |
| deploy/docker-compose.yml | 105 行 / 3019 B | 414f0f0cd340a02d5ae3613a4ebda700dd8a73d7c5bc83f7d34f8509e2dcc624 |

### 14.3 未纳入本报告的内容

- 任何密码、DSN、JWT Secret、API Key、Token；
- Compose 默认口令的具体值；
- 任何真实用户数据或健康数据；
- 任何未授权读取的容器环境变量。

---

## 15. 阶段收尾

R5 已完成只读调查并新增本报告，阶段结论为 **BLOCKED**。当前不存在一个已经获准、可实际执行、可以验证当前源码的后端构建与运行通道。

后续必须由用户：

1. 明确 8E 执行通道的处理方式或授权新的最小容器验证；
2. 提供当前源码 Linux 二进制及构建证据，或单独授权合法构建；
3. 安全注入测试库 DSN、独立 JWT Secret、Redis DB1、AI mock 配置；
4. 提供合法 Linux 运行通道；
5. 单独批准 M2 Schema；
6. 在 healthz 通过后再授权前端与 Playwright；
7. 另行授权 PHASE 13。

PHASE 8E 保持 BLOCKED，不因本阶段结束而恢复；PHASE 13 不得自动开始。
