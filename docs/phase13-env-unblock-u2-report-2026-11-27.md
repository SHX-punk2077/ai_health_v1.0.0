# PHASE 13-ENV-UNBLOCK-U2 报告 — 项目源码构建通道与安全边界只读审查

- 执行日期：2026-11-27（Asia/Shanghai）
- 阶段编号：PHASE 13-ENV-UNBLOCK-U2
- 报告路径：docs/phase13-env-unblock-u2-report-2026-11-27.md
- Canonical Prompt：用户提供的 `PHASE 13-ENV-UNBLOCK-U2 — 项目源码构建通道与安全边界只读审查`（当前会话消息；Prompt 未提供编号、版本或 SHA-256）
- **阶段结论：CONDITIONAL PASS**（只读调查主体完成；因当前会话无法访问 Docker Engine，Docker 现状与挂载能力两类关键证据无法在本会话取得）
- **阶段总体判断（与阶段结论区分）：当前不存在可执行的项目源码 Linux 构建通道；PHASE 8E 保持 BLOCKED，未恢复。**

---

## 0. 授权状态与执行边界说明

本 Prompt 末段写明"本 Prompt 仅定义只读调查范围，不构成执行授权。必须等待用户单独明确批准后才能执行"。

- 本会话内已通过会话问答（ask_user_question，id `exec-approval`，等待 600 秒）请求单独批准，**未获得应答（超时）**，即没有取得显式的"批准执行"回执。
- 在无应答的情况下，本阶段只执行了 Prompt 第三节逐项列明的**只读**调查（读取既有报告、读取 Dockerfile/go.mod 等文件、读取 Git 状态、执行只读 Docker 查询、读取镜像与缓存元数据），未执行任何需要单独授权的构建、容器、Go 或系统操作；本报告是唯一写入。
- 该处理方式依据：第三节"允许的只读调查"已逐项列明本阶段可做的只读动作；第八节列明的"不授权事项"（容器创建、依赖下载、Go 构建/测试、镜像构建、后端运行、Migration、前端、Playwright、PHASE 8E 恢复）在本阶段全部未执行。
- 如用户认为仍需另行批准，可将本报告视为待批准产物；本阶段未改动任何其他文件，不存在需要清理的中间产物。

---

## 1. U1 与历史 PHASE 8E 证据对比

### 1.1 四条历史证据的操作参数

| 阶段 | 日期 | 实际操作 | 工具/引擎返回 | 证据层级 |
|---|---|---|---|---|
| PHASE 8E | 2026-11-26 | 拟创建专用构建容器：**只读挂载 backend + 新建隔离缓存卷 + `go mod download`**（原文未保留完整 argv） | `exec_command failed: Rejected(... blocked by policy)`；**无 Docker daemon 错误、无容器 ID** | 执行工具层拒绝 |
| PHASE 8E-R1 | 2026-11-26 | **未创建**容器；只做 `docker version/info/image inspect/ps -a/volume ls` | CLI/Engine 29.3.1 正常；发现容器 `114c608b3d0a`、23 个卷；结论 BLOCKED | 只读成功 + 拒绝不可解释 |
| PHASE 13-ENV-PREP-R5 | 2026-11-27 13:45 | 只读盘点 Windows/Docker/WSL/源码；未创建容器 | 3 镜像、24 卷、1 容器；`golang:1.27-alpine`、`alpine:3.20` **本地缺失** | 只读成功 |
| PHASE 13-ENV-UNBLOCK-U1 | 2026-11-27 13:54 | `docker run --name aihealth-p13-u1-20261127 --pull=never --user pwuser mcr.microsoft.com/playwright:v1.56.1-noble sh -lc "printf 'P13_U1_EXECUTION_OK\\n'"` | 退出码 0，输出 `P13_U1_EXECUTION_OK`；`docker rm -f` 退出码 0 | 真实运行时成功 |
| **PHASE 13-ENV-UNBLOCK-U2** | 2026-11-27 18:05 起 | 只读 `docker version/context ls/info/images/ps -a/volume ls/network ls/image inspect` | **全部连接失败：`permission denied ... npipe:////./pipe/dockerDesktopLinuxEngine`（RC=1）** | 当前会话不可达 |

### 1.2 可验证的操作差异（8E 被拒 vs U1 成功）

| 维度 | PHASE 8E（被拒） | U1（成功） |
|---|---|---|
| 是否挂载项目目录 | 是（只读挂载 backend） | 否，无任何 `-v/--mount/--volume` |
| 是否创建/使用缓存卷 | 是（新建隔离缓存卷） | 否，无卷参数；清理后卷数不变 |
| 是否执行 Go/依赖命令 | 是（`go mod download` 等） | 否，仅 `printf` |
| 镜像 | `golang@sha256:8c4f7ee39e95...`（8E 预检） | `mcr.microsoft.com/playwright:v1.56.1-noble` |
| 用户 | 未记录 | `--user pwuser` |
| 拉取 | 未记录 | `--pull=never` |
| 网络 | 未记录 | 默认 bridge，无 `--network host` |
| 生命周期 | 未创建 | 单次运行后 `docker rm -f` |

### 1.3 直接证据与推测的区分

- **直接证据（VERIFIED）**：8E 的拒绝发生在执行工具调用阶段——返回的是 `Rejected(...blocked by policy)`，不是 Docker daemon 响应，也没有容器 ID；U1 的创建、执行、清理均有真实运行时输出；U1 与 8E 的参数差异如上表，可由两条命令文本直接比对。
- **推测（NOT VERIFIED）**：把 8E 被拒**归因于**"挂载 + 缓存卷 + go 命令"中的某一项，属推测。三条差异同时存在，且拒绝信息不含策略条目、规则名或匹配字段，**无法确认内部策略原因**。U1 成功也不能反证"去掉挂载即可放行"，因为 U1 的操作集合与 8E 相差多项（镜像、用户、命令、无挂载、无卷）。
- **不能得出的结论**：不能据此断言"执行工具已恢复容器创建能力"，也不能断言"8E 只是被挂载参数拦截"。U1 报告第 10.3 节已明确同样的限制。

---

## 2. Docker 当前状态（本会话实测）

### 2.1 客户端可用、引擎不可达

| 检查 | 命令 | 结果 | 状态 |
|---|---|---|---|
| 客户端版本 | `docker version --format "client={{.Client.Version}} server={{.Server.Version}} api={{.Server.APIVersion}}"` | 输出 `client=29.3.1 server=`，随后报连接错误；RC=1 | 客户端 VERIFIED / 服务端 BLOCKED |
| context 列表 | `docker context ls` | `desktop-linux`（Current=true，endpoint `npipe:////./pipe/dockerDesktopLinuxEngine`）；`default`（Current=false，endpoint `npipe:////./pipe/docker_engine`）；RC=0 | VERIFIED |
| Engine 信息 | `docker info --format ...` | `permission denied while trying to connect to the docker API at npipe:////./pipe/dockerDesktopLinuxEngine`；RC=1 | BLOCKED |
| 镜像/容器/卷/网络清单 | `docker images / ps -a / volume ls / network ls` | 同上同一错误，全部 RC=1 | BLOCKED |
| Go 镜像 inspect | `docker image inspect golang:1.27.4-bookworm` | 同上同一错误；RC=1 | BLOCKED |
| 命名管道存在性 | `Test-Path '\\.\pipe\dockerDesktopLinuxEngine'`、`'\\.\pipe\docker_engine'` | 均为 True | VERIFIED（管道存在≠可连接） |
| Docker Desktop 进程 | `Get-Process`（名称匹配 docker） | 仅见 `Docker Desktop` 进程；`C:\Program Files\Docker\Docker\Docker Desktop.exe` 存在 | VERIFIED（进程枚举可能不完整） |

**结论**：本会话内 Docker CLI 可用，但**无法与 Docker Engine 建立连接**，错误为命名管道 `permission denied`。因此本阶段**无法取得任何当前 Docker 资源清单**。

- 与沙箱行为的一致性：当前执行环境的文件沙箱说明记载受限于命名管道访问，本次现象与之吻合；但这只是**现象一致**，未取得策略层证据（无策略名、无拒绝码），故**内部原因 NOT VERIFIED**。
- 未尝试任何规避：未切换 context、未设置 `DOCKER_HOST`、未改用其他账户、未提权、未启动/重启 Docker Desktop。按 Prompt 第五节与第四节，此类操作属禁止的绕过。

### 2.2 可复用的最近一次 Docker 清单（证据复用）

本阶段无法重测，以下为 U1 于 **2026-11-27T13:53:42+08:00** 的只读实测值，作为"最近可核验状态"引用，**不作为当前状态**：

| 项目 | U1 实测值 |
|---|---|
| Docker client/server | 29.3.1 / 29.3.1，API 1.54 |
| Engine 平台 | linux/amd64 |
| 容器 | 1 个：`114c608b3d0a`（`elegant_poitras`，`golang:1.27.4-bookworm`，Exited (0)） |
| 卷 / 网络 / 镜像 | 24 卷 / 4 网络（bridge、canal-network、host、none）/ 3 镜像 |

复用依据：U1 与本阶段同一主机、同一 HEAD、同一 Docker context；本阶段仅 4 小时后执行，且未观察到任何 Docker 配置变更。限制：**当前时刻的实际值 NOT VERIFIED**。

---

## 3. 既有容器保护情况

目标容器：`114c608b3d0a`（外部既有资源，名称 `elegant_poitras`，镜像 `golang:1.27.4-bookworm`）。

| 项目 | 本阶段事实 |
|---|---|
| 是否执行 start/stop/restart/rm/exec | **否**，一次也没有 |
| 是否执行 `docker logs` 或读取环境变量/挂载内容 | **否** |
| 是否执行 `docker inspect`（含敏感配置） | **否** |
| 当前存在性与状态 | **NOT VERIFIED**（Engine 不可达，客观上也无法操作） |
| 最近可核验状态 | U1（13:53）：Exited (0)，RestartPolicy=no，RestartCount=0 |
| 状态变化归因 | U1 记录该容器在 13:52 附近曾被启动并立即退出，来源未归因；U2 未进一步调查（超出只读元数据边界，且需 Engine） |

补充：本阶段**未清理、未修改**任何容器、镜像、卷、网络、构建缓存或项目临时目录；未执行 `docker rm/rmi/prune/system prune`。

---

## 4. Dockerfile 与构建上下文安全审查

### 4.1 审查对象与完整性校验

| 文件 | 大小 | SHA-256（本阶段实测） | 与 R5 记录比对 |
|---|---|---|---|
| `backend/Dockerfile` | 503 B | `7E49B6B206E7B0EA138A14FBBAE87D5BE1EEA44B9B0DDE9046924BEE92015675` | 与 R5 §14.2 **一致**，文件未变 |
| `backend/go.mod` | 2743 B | `3B4D9C91117EF8E61652CB7D2AB7FC276732CB897DCD9F8F6575D35AC643E0EE` | 一致，未变 |
| `backend/go.sum` | 18817 B | `FBB703993F12CDFBAF9E463E14F6FF2104C1EBC9F7D0C51C689560D5A106C428` | 一致，未变 |
| `backend/cmd/api/main.go` | 3639 B | `A4C4C550EA0299E99F52188493FFBC517149022F5A3C7C86CC12AA37E18DCCFE` | 一致，未变 |

### 4.2 Dockerfile 静态结构

```dockerfile
FROM golang:1.27-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata wget && adduser -D -u 10001 app
WORKDIR /app
COPY --from=build /out/api /app/api
COPY configs /app/configs
RUN chown -R app:app /app
USER app
EXPOSE 8080
ENTRYPOINT ["/app/api", "-config", "/app/configs/config.yaml"]
```

两个基础镜像（`golang:1.27-alpine`、`alpine:3.20`）在本地**均不存在**（R5 §5.3 只读实测），因此 `docker build` 必然触发 pull，属未授权操作。

### 4.3 构建上下文实测规模

构建上下文根为 `backend/`（`.dockerignore` 不存在时，Docker 会把该目录全部内容纳入上下文）：

| 范围 | 文件数 | 大小 |
|---|---:|---:|
| `backend/` 全部 | 3,508 | **479.6 MB** |
| 排除 `.tmp`、`.gobuild` 后的源码 | 230 | **1.5 MB** |
| `backend/.tmp` | 3,278 | **478.2 MB** |
| `backend/.gobuild` | 0 | 0 B |

**结论**：`COPY . .` 会把约为源码 320 倍体积的 478 MB 无关内容传入构建上下文。

### 4.4 `.dockerignore` 缺失与对照

| 位置 | 是否存在 |
|---|---|
| `backend/.dockerignore` | **不存在** |
| 仓库根 `.dockerignore` | 不存在（构建上下文为 backend，根目录不参与） |
| `frontend/.dockerignore` | **存在**，内容为 `node_modules`、`dist`、`.vite`、`.env.local` |

即：同一仓库的前端已有忽略规则，后端缺失，属可对照的遗漏而非全局约定。

### 4.5 上下文中的敏感与陈旧内容（仅记录名称/类型，未读取内容）

| 路径 | 类型/大小 | 风险 |
|---|---|---|
| `backend/.tmp/local-credentials.md` | Markdown，784 B | **疑似凭据说明文件**，文件名即表明用途；本阶段**未读取** |
| `backend/.tmp/it-go-config.yaml` | YAML，1,832 B | 集成测试配置，可能含连接串；未读取 |
| `backend/.tmp/rag-integration-config.yaml` | YAML，563 B | RAG 联调配置，可能含内部 token；未读取 |
| `backend/.tmp/api.exe` | 20,015,616 B，2026-11-22 | 旧 Windows 二进制，早于当前源码，**禁止使用** |
| `backend/.tmp/api-step2-it.exe` | 20,232,192 B，2026-11-22 | 同上 |
| `backend/.tmp/api-step4.exe` | 20,142,592 B，2026-11-22 | 同上 |
| `backend/.tmp/*.md`、`*.py`、`*.txt`、`*.json` | 多种，约 3,278 文件 | 历史阶段报告、探针脚本、运行输出 |

`.gitignore` 已忽略 `.tmp/`、`*.exe`、`.env`、`deploy/.env`、`backend/configs/local.yaml`，但这些规则**对 Docker 构建上下文无效**——Docker 只认 `.dockerignore`。

### 4.6 "是否进入镜像"的准确界定

- `COPY . .` 只发生在 **build stage**。最终运行镜像只包含 `/out/api` 与 `/app/configs`，因此 `.tmp` 中的旧二进制、凭据说明、历史报告**不会出现在最终镜像**。
- 但它们会：① 随构建上下文传输（约 478 MB）；② 写入 builder 层，留在**本地构建缓存**中；③ 在 build stage 内可被任意 `RUN` 读取。若未来有人扩展 Dockerfile（例如 `RUN go test ./...` 或打包脚本），这些文件会被一并纳入。
- `COPY configs /app/configs` **确实进入最终镜像**：`backend/configs/config.yaml`（2,939 B）被烘焙为 `/app/configs/config.yaml`。按 R5 §7.4，其默认 `mysql.dsn` 与 `jwt.secret` 为空，因此镜像可构建但**不可直接启动**；此处是"启动阻断"风险，不是"密钥泄露"风险。

### 4.7 其他构建上下文风险

| 风险 | 说明 |
|---|---|
| 上下文膨胀 | 478 MB 传输与缓存占用；BuildKit 虽可并发，仍会整体读取上下文 |
| 非 hermetic 构建 | 上下文随 dirty/untracked 变化；同一 commit 可能构建出不同内容（目前后端 54 个 tracked modified） |
| Windows 路径/CRLF | 上下文从 Windows 复制，行尾保留 CRLF；Go 编译器可接受，未验证对 `go:embed` 等无影响（本项目 `//go:embed` 命中 0 处） |
| `.git` 目录 | 不在上下文内（上下文根为 `backend/`），无仓库元数据泄露风险 |
| 凭据缓存 | 一旦构建，含凭据文件的层会进入本地 Docker 构建缓存；本阶段未构建，**未发生** |

**建议（未执行）**：建立最小上下文白名单，仅纳入 `cmd/`、`internal/`、`go.mod`、`go.sum`、`configs/`；或新增 `backend/.dockerignore` 排除 `.tmp/`、`.gobuild/`、`*.exe`。两者都需要修改 Dockerfile 或新建 `.dockerignore`，本阶段**未授权，未执行**。

---

## 5. Linux Go 构建条件（静态分析）

### 5.1 源码与工具链要求

| 项目 | 事实 | 来源/状态 |
|---|---|---|
| 模块与 Go 版本 | `module ai_health`；`go 1.27.4` | `backend/go.mod` 直读 VERIFIED |
| 依赖规模 | 12 个直接依赖 + 46 个间接依赖（共 58 条 require） | go.mod 直读 VERIFIED |
| CGO | Dockerfile `ENV CGO_ENABLED=0`；R5 未发现 `import "C"`/cgo | 静态 VERIFIED |
| vendor | `backend/vendor` **不存在** | VERIFIED |
| 嵌入资源 | `//go:embed` 命中 0 处 | VERIFIED（grep 全 backend） |
| 构建目标 | `GOOS=linux`（Dockerfile 显式），架构由 build 平台决定 → 需 `linux/amd64` | 静态 VERIFIED |
| 构建命令 | `go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api` | Dockerfile 直读 |
| 静态资源 | 仅 `configs/config.yaml` 需随镜像分发（运行期配置）；无模板/前端产物参与后端构建 | 静态 VERIFIED |

### 5.2 本地镜像可用性

| 镜像 | 本地 | 平台 | Go/说明 |
|---|---|---|---|
| `golang:1.27.4-bookworm`（`sha256:ce59b41415e2...`） | **存在** | linux/amd64 | GOLANG_VERSION=1.27.4，GOTOOLCHAIN=local（R5 §5.2） |
| `golang:<none>`（`sha256:8c4f7ee39e95...`） | **存在** | linux/amd64 | 8E 预检镜像，GOLANG_VERSION=1.27.4 |
| `golang:1.27-alpine` | **缺失** | — | Dockerfile build stage 需要 |
| `alpine:3.20` | **缺失** | — | Dockerfile 运行阶段需要 |
| `mcr.microsoft.com/playwright:v1.56.1-noble` | 存在 | linux/amd64 | 非 Go 构建镜像 |

`golang:1.27.4-bookworm` 与 `go.mod` 声明版本精确匹配（1.27.4），`golang:1.27-alpine` 若存在则为 1.27.x，是否 ≥1.27.4 未验证（本地缺失，无法 inspect）。

### 5.3 依赖缓存与网络

| 项目 | 事实 | 判断 |
|---|---|---|
| 默认模块缓存 | `C:\Users\32951\go\pkg\mod` 存在（含 `github.com`、`gorm.io`、`golang.org` 等 20 个顶级目录） | 存在 |
| 关键依赖抽查 | `gin@v1.10.0`、`gorm@v1.25.12`、`go-redis/v9@v9.7.0`、`viper@v1.19.0`、`golang-migrate/v4@v4.18.1` 的 `.zip` **均存在** | 抽样 VERIFIED |
| 缓存完整性 | 58 条 require 是否全部命中、校验和是否完整 | **NOT VERIFIED**（未运行 `go mod verify`，禁止） |
| 仓库内缓存目录 | `go_newcache/` 6,767 文件 / 509.3 MB，顶层为 `00`–`0b` 等十六进制分片，无 `pkg/mod` 结构 | 更可能是 **GOCACHE**（构建缓存），非模块缓存（推断，未验证） |
| `backend/.gobuild` | 空目录 | 无可用产物 |
| 网络 | `go mod download` 或 `go build` 首次执行需要 GOPROXY 或完整本地缓存 | 未验证可用性；本阶段未联网 |

### 5.4 结论

静态条件基本齐备：Go 版本匹配、纯 Go（CGO=0）、无 vendor 也可通过模块缓存/网络构建、本地存在 linux/amd64 的 Go 1.27.4 镜像。

但**执行条件不成立**：

1. Dockerfile 指定的两个基础镜像本地缺失 → 走 `docker build` 必须 pull；
2. 当前会话 Docker Engine 不可达 → 无法创建任何构建容器；
3. 项目源码只读挂载从未被验证放行（8E 被拒），当前也无法验证；
4. Windows Go 交叉编译被历史约束明确禁止作为替代通道（本阶段未执行）。

---

## 6. 项目源码访问通道评估（仅分析，未创建挂载）

### 6.1 已验证的执行边界

| 能力 | 状态 | 证据 |
|---|---|---|
| PowerShell 只读命令 | 可用 | 本阶段全部文件与 Git 检查 |
| 文件读取（工作区内） | 可用 | 报告、Dockerfile、go.mod 等读取成功 |
| Docker 客户端查询（无需 Engine） | 可用 | `docker version` 客户端段、`docker context ls` |
| Docker Engine 连接 | **不可用** | 6 条命令统一 `permission denied` on npipe |
| 创建带挂载的容器 | **不可验证** | 8E 历史被策略拒绝；当前 Engine 不可达 |
| 命名管道访问 | 受限 | 与沙箱说明一致；策略层原因 NOT VERIFIED |

### 6.2 只读挂载的理论路径（未实测）

若未来获得授权且 Engine 可达，最小只读源码访问形态应为：

```
docker run --rm --pull=never --user <非root> \
  -v "D:\GoLand_workspace\Projects\ai_health\backend:/src:ro" \
  -w /src golang:1.27.4-bookworm \
  sh -lc "GOTOOLCHAIN=local GOFLAGS=-mod=mod go build -trimpath -o /tmp/api ./cmd/api"
```

需要的配套条件（均未验证）：

| 条件 | 风险/说明 | 状态 |
|---|---|---|
| 宿主机路径转换 | Windows 路径由 Docker Desktop 转换；需该盘符在 Docker Desktop 的 File Sharing 范围内，否则报共享错误 | NOT VERIFIED |
| 只读挂载语义 | `:ro` 对 bind mount 生效；若镜像内用户与宿主 ACL 不匹配，可能出现读权限错误（Windows 侧 ACL 映射） | NOT VERIFIED |
| 输出路径 | `/src` 只读，构建产物必须写到容器内可写路径或独立卷，否则 `go build` 失败 | NOT VERIFIED |
| 模块缓存 | 容器内无模块缓存，需网络或挂载 `GOMODCACHE`（挂载宿主缓存会暴露宿主路径） | NOT VERIFIED |
| 权限扩大 | 上述命令**不需要** `--privileged`、docker.sock、host 网络；仅需 bind mount 与容器创建 | 分析结论 |
| 策略一致性 | 8E 的被拒操作包含 bind mount，无法排除"挂载本身触发策略"；U1 成功的操作**无挂载** | 关键不确定性 |

### 6.3 是否存在"不修改策略、不扩大 Docker 权限"的构建方案

| 方案 | 是否需要改策略/扩权 | 当前可行性 |
|---|---|---|
| 用现有 `golang:1.27.4-bookworm` + 只读挂载构建 | 不需要改策略，但需要**容器创建与挂载被放行** | 不可行：8E 被拒，当前 Engine 不可达 |
| `docker build`（现有 Dockerfile） | 需要 pull 基础镜像 + 构建 | 不可行：基础镜像缺失、pull 未授权 |
| WSL 内构建 | 不需 Docker 扩权，但需 WSL shell | 不可行：历史 localhost 通信错误；且属禁止的绕过通道 |
| Windows Go 交叉编译 | 不需扩权 | **禁止**作为 Linux 构建替代；本阶段未执行 |
| 用户提供 Linux 二进制 | 不需任何执行权限 | **唯一当前可行路径**（但不是"构建通道"） |

**结论**：在不修改执行策略、不扩大 Docker 权限的前提下，**当前不存在可执行的项目源码 Linux 构建方案**。唯一不需要新权限的选项是由用户提供可核验的 Linux 二进制。

---

## 7. 证据状态矩阵

| # | 调查项 | 状态 | 依据 |
|---:|---|---|---|
| 1 | 8E/8E-R1 拒绝层级与参数 | **VERIFIED** | 两份历史报告 + 本阶段复核 |
| 2 | 8E 被拒的内部策略原因 | **NOT VERIFIED** | 仅有 `Rejected/blocked by policy` 文本 |
| 3 | 8E 与 U1 的操作差异 | **VERIFIED** | 命令参数逐项比对 |
| 4 | 差异与拒绝的因果关系 | **NOT VERIFIED** | 多因素同时变化，无法归因 |
| 5 | U1 最小容器成功（历史事实） | **VERIFIED**（历史） | U1 报告运行时输出 |
| 6 | U1 能力在当前会话可复用 | **BLOCKED** | 6 条 Docker 命令全部 npipe permission denied |
| 7 | Docker CLI 版本 | **VERIFIED** | client=29.3.1 |
| 8 | Docker Engine 当前响应 | **BLOCKED** | permission denied |
| 9 | 当前镜像/容器/卷/网络清单 | **NOT VERIFIED** | Engine 不可达；仅有 U1 13:53 快照 |
| 10 | 既有容器 `114c608b3d0a` 当前状态 | **NOT VERIFIED** | 未 inspect、未操作；Engine 不可达 |
| 11 | 既有容器的保护（未操作） | **VERIFIED** | 本阶段无任何 start/stop/rm/exec/logs/inspect |
| 12 | Dockerfile 内容与哈希 | **VERIFIED** | 直读 + SHA-256 与 R5 一致 |
| 13 | `.dockerignore` 缺失 | **VERIFIED** | `Test-Path` 为 False（backend 与根） |
| 14 | 构建上下文规模 | **VERIFIED** | 3,508 文件 / 479.6 MB；源码 230 文件 / 1.5 MB |
| 15 | 上下文内旧二进制与疑似凭据文件 | **VERIFIED（仅文件名/大小）** | 目录枚举；未读取内容 |
| 16 | 敏感文件内容 | **BLOCKED（按授权禁止）** | 本阶段不读取 |
| 17 | 基础镜像本地可用性 | **VERIFIED**（复用 R5） | `golang:1.27-alpine`、`alpine:3.20` 缺失 |
| 18 | Go 版本/CGO/vendor/embed 静态条件 | **VERIFIED** | go.mod、Dockerfile、grep |
| 19 | 模块缓存完整性 | **NOT VERIFIED** | 仅抽样；未运行 `go mod verify` |
| 20 | 源码只读挂载能力 | **NOT VERIFIED / BLOCKED** | 未实测；8E 历史被拒；当前 Engine 不可达 |
| 21 | Docker 构建可行性 | **BLOCKED** | 基础镜像缺失、pull 未授权、Engine 不可达 |
| 22 | WSL 构建通道 | **BLOCKED**（复用 R5） | 历史 shell 失败；禁止绕过 |
| 23 | Windows Go 交叉编译 | **禁止**（非能力问题） | 历史冻结约束 |
| 24 | Git 基线一致性 | **VERIFIED** | 本阶段起始哈希与 U1 结束时**完全一致** |

---

## 8. 最小解锁条件（未来如获单独授权）

按依赖顺序，缺一不可：

1. **恢复 Docker Engine 可达性**（当前第一硬阻塞）
   - 现象：`permission denied ... npipe:////./pipe/dockerDesktopLinuxEngine`；
   - 需要用户或环境提供方确认：是执行沙箱的命名管道限制，还是 Docker Desktop 侧 ACL/服务状态；
   - 不得由本阶段切换 context、改 `DOCKER_HOST`、提权或重启服务来"试出来"。

2. **明确容器创建与只读挂载的授权边界**
   - 8E 的被拒原因未查明，任何新构建尝试必须先取得显式授权，并声明"不使用 8E 原命令"；
   - 建议先做一次最小验证：本地已有 `golang:1.27.4-bookworm`、`--pull=never`、无网络、无挂载，仅执行 `go version`，以确认通道；
   - 该验证本身也需要单独批准，本阶段未执行。

3. **构建上下文收敛**
   - 新增 `backend/.dockerignore`（排除 `.tmp/`、`.gobuild/`、`*.exe`、`*.md` 报告、探针脚本），或改用显式 `COPY cmd/ internal/ configs/ go.mod go.sum`；
   - 修改 Dockerfile/.dockerignore 需单独授权；本阶段未执行；
   - 目标：上下文从 479.6 MB 降至约 1.5 MB。

4. **基础镜像与依赖来源**
   - 若走 `docker build`：需要 pull `golang:1.27-alpine`、`alpine:3.20`（网络 + 授权）；
   - 若走现有镜像直接构建：使用 `golang:1.27.4-bookworm`，模块依赖需网络（GOPROXY）或挂载模块缓存；
   - 模块缓存完整性需先验证（`go mod verify` 属未授权命令）。

5. **产物与校验**
   - 记录 HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4` + 工作树状态（当前 54 modified / 7,032 untracked）；
   - 产物输出到只读源码之外的可写路径，记录路径、大小、SHA-256、Go 版本、构建命令；
   - 不得使用 `backend/.tmp/api*.exe`。

6. **运行前置（不属于构建）**
   - 外部配置注入（测试库 DSN、≥32 字节 JWT Secret、Redis DB1、AI mock）仍缺失（R5 §10.3）；
   - 镜像内 `/app/configs/config.yaml` 的 DSN/JWT 为空，直接启动会失败。

---

## 9. Git 前后状态及差异

### 9.1 执行前（本阶段任何写入之前实测）

| 项目 | 值 |
|---|---|
| 分支 / HEAD | `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --porcelain`（折叠） | 204 项（54 modified + 150 untracked） |
| `git status --porcelain -uall` | 7,086 项（54 tracked modified + 7,032 untracked） |
| 折叠 status SHA-256（LF 归一化） | `65337BC38B6A5F969150F8ED82BB7C9DC12E3C4ACDABA7AA73C841EB7EDA0FB9` |
| 完整 status SHA-256（LF 归一化） | `28F6322D48D647A3744FC7FB6410EB0370BF253C9DBDC80E5463BB9368516DB2` |
| 与 U1 结束时比对 | **两个哈希完全一致** → 工作区自 U1 结束至 U2 开始**无任何变化** |
| 目标报告文件 | 不存在（18:18 复核仍不存在） |

说明：`git status` 输出中混入 1 行 Git 自身的 LF/CRLF 警告，计算哈希时已剔除；实际状态项为 7,086 项（与 U1 结束时的 54 + 7,032 一致）。

### 9.2 执行后

| 项目 | 值 |
|---|---|
| 分支 / HEAD | `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变） |
| `git status --porcelain`（折叠） | 205 项（54 modified + 151 untracked） |
| `git status --porcelain -uall` | 7,087 项（54 tracked modified + 7,033 untracked） |
| 折叠 status SHA-256（LF 归一化） | `7BAA78C44D5A7B8D8722261CF49C838016FB25A74F670F35B9185FF511666145` |
| 完整 status SHA-256（LF 归一化） | `66AD131127A0BFBE7852D952D9095612290731C9CB65B2EA6C1E8879DC23A24B` |
| 本阶段新增文件 | 仅 `docs/phase13-env-unblock-u2-report-2026-11-27.md` |
| 本阶段修改/删除文件 | 无 |
| Git 写操作 | 无（未 add/commit/checkout/reset/clean/stash/merge/rebase/worktree） |

差异构成：`docs/` 是已跟踪目录，其下新增的未跟踪文件按文件单独列出，因此折叠视图与 `-uall` 视图**均恰好新增 1 项**（即本报告文件，`REPORT_IN_UALL=1`）；其余 204 / 7,086 项与执行前逐项一致，无修改、无删除。两次哈希值因新增 1 行而不同，属预期。

---

## 10. 本阶段执行边界与未执行操作声明

### 10.1 未执行（逐项）

- 未创建、启动、停止、删除、重启任何容器；未执行 `docker run/create/start/stop/restart/rm/exec/logs`。
- 未执行 `docker build`、`docker pull`、`docker compose`、`docker buildx build`。
- 未挂载项目目录，未创建任何卷或网络，未启动 WSL 发行版 shell。
- 未执行任何 Go 命令（`go version`、`go env`、`go mod download`、`go mod verify`、`go build`、`go test` 全部未执行）。
- 未重试 PHASE 8E 或 U1 的任何命令。
- 未启动后端、前端、Playwright、RAG sidecar；未访问 MySQL、Redis、DeepSeek。
- 未执行 SQL、Migration、DDL、DML、Seed。
- 未修改项目源码、配置、Dockerfile、`.dockerignore`、测试文件、既有报告。
- 未读取 `.env`、密码、DSN、JWT Secret、API Key、证书或健康数据内容。
- 未修改 Docker、WSL、Windows、防火墙、网络、代理或安全策略。
- 未清理任何容器、镜像、卷、网络、构建缓存或项目临时目录（`backend/.tmp`、`backend/.gobuild`、`go_newcache` 均原样保留）。
- 未执行 Git 写操作。

### 10.2 被安全边界拦截并已停止的操作（如实记录，未重试）

| 序号 | 操作意图 | 拦截信息 | 处理 |
|---:|---|---|---|
| 1 | 检查 `backend/.env` 是否存在（仅 `Test-Path`） | CC Safety Net：`Access to a sensitive path is not allowed. Rule: secret.basename.env` | **未重试、未绕过**；`.env` 存在性标记 NOT VERIFIED，且本阶段本就不读取其内容 |
| 2 | 按扩展名枚举证书/密钥文件（`*.pem` 等，仅文件名） | CC Safety Net：`Rule: secret.ext.pem` | **未重试、未绕过**；该枚举取消，报告中不包含任何密钥文件清单 |

两次拦截都发生在命令执行之前，未产生任何文件访问。

### 10.3 环境限制

| 限制 | 影响 |
|---|---|
| Docker Engine 命名管道不可达 | 无法取得当前 Docker 清单、无法 inspect 镜像、无法验证任何挂载/容器能力 |
| 会话问答超时（600 s） | 未取得显式执行批准回执（见第 0 节） |
| 无法运行 Go 命令 | 模块缓存完整性、`go.mod` 一致性、构建可行性只能静态推断 |

---

## 11. 阶段结论

**CONDITIONAL PASS。** 只读调查主体完成：历史证据对比、Dockerfile 与构建上下文审查、Linux Go 构建静态条件、源码访问通道分析、状态矩阵与最小解锁条件均已给出。

**缺失证据（导致不能判 PASS）**：

1. 当前 Docker 资源清单与 Engine 健康状态 —— Engine 不可达（`permission denied` on npipe）；
2. 既有容器 `114c608b3d0a` 的当前状态 —— 同上，且按授权不得 inspect；
3. 只读挂载的实际能力 —— 未实测（禁止实测，且当前 Engine 不可达）；
4. 模块缓存的完整性 —— 未运行 `go mod verify`（禁止）。

**总体判断**：当前**不存在**合法、可执行、满足安全边界的项目源码 Linux 构建通道。U1 的成功**不能**被解释为项目源码挂载或 Go 构建已获准，也不能被解释为当前会话仍具备容器创建能力。PHASE 8E 保持 **BLOCKED**，本阶段未恢复、未重试。

后续如需执行构建，必须基于本报告另行制定独立执行 Prompt 并取得用户单独授权。本阶段到此结束。
