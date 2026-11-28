# PHASE 13-TOOLING — PLAYWRIGHT DOCKER ENVIRONMENT REPORT

- 报告日期：2026-11-27（Asia/Shanghai）
- 项目目录：`D:\GoLand_workspace\Projects\ai_health`
- 阶段：PHASE 13-TOOLING（独立 Playwright Docker 运行环境准备）
- 授权依据：用户消息 m00821 的阶段规格；用户消息 m00827：“授权”
- 报告路径：`docs/phase13-tooling-playwright-docker-report-2026-11-27.md`
- 写入前检查：目标文件不存在；未覆盖任何已有报告。

## 1. 阶段结论

**CONDITIONAL PASS**

拆分结论：

| 项目 | 结论 | 说明 |
|---|---|---|
| Docker Engine / CLI 可用性 | **PASS** | 客户端与服务端均为 29.3.1，Linux 容器引擎可用 |
| 独立临时容器创建通道 | **PASS** | 使用既有镜像完成一次独立 probe 创建/删除；未触碰既有容器 |
| 固定版本镜像拉取 | **PASS** | `mcr.microsoft.com/playwright:v1.56.1-noble` 拉取成功，镜像保留 |
| Node.js 可用性 | **PASS** | 容器内 Node.js v22.20.0，npm 10.9.3 |
| Chromium 可启动性 | **PASS（直接二进制）** | Chromium 141.0.7390.37，headless shell 成功输出 DOM |
| Playwright npm 依赖包 | **FAIL / GAP** | 镜像内未发现 `playwright`/`@playwright/test` npm 包；`require('playwright')` 为 MODULE_NOT_FOUND |
| 宿主机 5173 / 8080 连通性 | **NOT VERIFIED** | 容器可解析 `host.docker.internal`，但宿主机当前无 5173/8080 监听，curl 均返回 exit 7 |
| 临时容器清理 | **PASS** | 本阶段容器已删除；镜像保留；无阶段容器残留 |
| 项目 / DB / Git 不变 | **PASS（有限定）** | Git 基线、HEAD、文件内容未变；本报告是唯一新增文件。存在一次外部触发的既有容器 start/die 事件，见 §9 |
| 完整 Playwright 测试执行能力 | **CONDITIONAL** | 浏览器与 Node 已就绪，但缺少 npm 包；本阶段禁止 npm install，故未补齐 |

因此，本阶段不是完整可用的 Playwright 测试环境验收；它证明了 Docker 通道、官方浏览器镜像、Node 和 Chromium 可用，同时明确记录了“镜像不带 npm 包”和“宿主服务未启动”两个缺口。

## 2. 范围与限制

### 2.1 本阶段允许

- 拉取固定镜像 `mcr.microsoft.com/playwright:v1.56.1-noble`。
- 创建一个独立、临时的验证容器。
- 读取镜像/容器版本信息。
- 在容器内验证 Node.js、Playwright 包是否存在、Chromium 最小 headless 启动。
- 仅以 HTTP GET/TCP 检查容器到宿主机 `5173` 与 `8080/healthz` 的连通性。
- 删除本阶段创建的临时容器；保留镜像。
- 写本报告。

### 2.2 本阶段未执行/禁止

未执行以下操作：

- 未修改项目源码、测试、依赖、锁文件、Dockerfile、Compose、nginx、配置文件或 `.env`。
- 未执行 Docker Compose。
- 未启动/停止 MySQL、Redis、后端、前端、RAG sidecar 或 Docker Desktop。
- 未创建/删除持久卷或网络。
- 未删除/重建/清理既有容器、镜像或缓存。
- 未使用 privileged 容器。
- 未挂载项目目录、用户目录、敏感目录或 Docker socket。
- 未登录、未调用健康/Agent 业务 API、未连接 MySQL/Redis、未执行 Migration/SQL。
- 未读取凭据或密钥。
- 未执行 Git 写操作。
- 未恢复 PHASE 8E，未通过 WSL、Windows Go 或其他通道绕行。
- 未自动启动 PHASE 13 运行时验收，也未启动 PHASE 14。

## 3. 执行前基线

### 3.1 Git

| 项目 | 值 |
|---|---|
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --porcelain -uall` | 7071 条（54 tracked modified + 7017 untracked） |
| `git status --porcelain`（折叠后） | 189 条 |
| 状态 SHA-256 | `48A3E25ACBEF301A64B7249E880263F985518F10BC4F7D7C77344A6536E3005D` |
| `AGENTS.md` SHA-256 | `CADBC9E62BDBF4FD632CE9F0ACEACFCF015AAF1422B901851EF68950C355899B` |
| `CODEX-AUTONOMOUS-DEVELOPMENT.md` SHA-256 | `AB68D5A146C6FEAA370C8C99B1F98E8CD7458DC5B18F5AF83390265D10E05773` |
| 目标报告 | 不存在 |
| PHASE 13 运行时报告 | 不存在 |

### 3.2 Docker 基线（2026-11-27 07:29:38）

| 项目 | 值 |
|---|---|
| Docker CLI | `C:\Program Files\Docker\Docker\resources\bin\docker.exe` |
| Client / Server | 29.3.1 / 29.3.1 |
| Context | `desktop-linux` |
| Engine OS / Arch / Driver | linux / x86_64 / overlayfs |
| 容器总数 / 运行中 | 1 / 0 |
| 既有容器 | `114c608b3d0a`，名称 `elegant_poitras`，镜像 `golang:1.27.4-bookworm`，状态 `Exited (0)` |
| 既有镜像 | `golang:<none>`（`8c4f7ee39e95`，1.24GB）；`golang:1.27.4-bookworm`（`ce59b41415e2`，1.25GB） |
| 既有卷 | 24 个，包含 `kafka_demo_kafka_data`；未逐一改动 |
| 目标镜像 | 不存在：`No such image: mcr.microsoft.com/playwright:v1.56.1-noble` |

既有容器配置只读检查（未启动/停止）：

- `Config.Entrypoint = null`
- `Config.Cmd = ["bash"]`
- `Mounts = []`
- `HostConfig.Binds = []`
- `RestartPolicy = no`
- `State.ExitCode = 0`

## 4. 实际执行时间线

| 时间 | 操作 | 结果 |
|---|---|---|
| 07:29:17 | 用户授权 m00827 | 开始 PHASE 13-TOOLING |
| 07:29:33 | 记录 Git 基线 | 7071 / 189，HEAD 未变 |
| 07:29:38 | 只读检查 Docker Engine、容器、镜像、卷 | 引擎可用；目标镜像缺失 |
| 07:30:08 | 单次 probe：`docker create ... --network none golang:1.27.4-bookworm true` | 成功，容器 `0babc2307f35...`，创建后立即删除 |
| 07:30:13–07:31:40 | `docker pull --quiet mcr.microsoft.com/playwright:v1.56.1-noble` | 成功 |
| 07:32:02 | 创建并启动临时容器 | 容器 `f53da61eaab6...`，running |
| 07:32:49 | 读取 Node/npm/目录布局 | Node v22.20.0；npm 10.9.3 |
| 07:33:14 | 搜索镜像内 Playwright 包 | 未发现 npm 包；仅浏览器目录与 `.docker-info` |
| 07:33:33 | Chromium 直接启动验证 | Chromium 141.0.7390.37；headless DOM 成功 |
| 07:33:45 | 容器到宿主机 5173/8080 检查 | DNS 可解析；两个端口均连接失败 |
| 07:34:04 | 删除本阶段临时容器 | 成功；镜像保留 |
| 07:34:10 | 最终 Git/Docker 复核 | Git 仍为 7071 / 189；无阶段容器残留 |

## 5. 镜像证据

| 项目 | 值 |
|---|---|
| 镜像 | `mcr.microsoft.com/playwright:v1.56.1-noble` |
| Image ID | `sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a` |
| RepoDigest | `mcr.microsoft.com/playwright@sha256:f1e7e01021efd65dd1a2c56064be399f3e4de00fd021ac561325f2bfbb2b837a` |
| 架构 | `linux/amd64` |
| 镜像创建时间 | `2025-10-17T01:07:01.659592902Z` |
| 大小（inspect） | 920,800,687 bytes |
| 大小（docker images） | 3.68GB |
| 基础发行版 | Ubuntu 24.04（`org.opencontainers.image.version=24.04`） |
| 环境变量 | `PLAYWRIGHT_BROWSERS_PATH=/ms-playwright`；`NODE_PATH` 未设置 |
| 默认 Cmd | `["/bin/bash"]` |
| `/ms-playwright/.docker-info` | `driverVersion=1.56.1`；`dockerImageName=mcr.microsoft.com/playwright:v1.56.1-noble` |

镜像保留，供后续阶段复用；未执行 `docker rmi`。

## 6. 临时容器证据

### 6.1 创建参数

```
docker run -d \
  --name aihealth-p13-pw-20261127-0732 \
  --user pwuser \
  --network bridge \
  --shm-size=1g \
  mcr.microsoft.com/playwright:v1.56.1-noble \
  sleep infinity
```

只读检查结果：

| 项目 | 值 |
|---|---|
| 容器 ID | `f53da61eaab6eece62f42d10bcee6c3cc5fb2b70f7ebb63a7b7f07d61ca52d0d` |
| 状态 | running |
| 容器用户 | `pwuser` |
| Privileged | `false` |
| NetworkMode | `bridge` |
| 挂载数量 | 0 |
| 端口映射数量 | 0 |
| ShmSize | 1,073,741,824 bytes |
| 项目目录挂载 | 无 |
| Docker socket 挂载 | 无 |

### 6.2 Node.js / npm

| 项目 | 值 |
|---|---|
| `node --version` | v22.20.0 |
| `npm --version` | 10.9.3 |
| `npm root -g` | `/usr/lib/node_modules` |
| 全局 npm 包 | 仅 `corepack@0.34.0`、`npm@10.9.3`、`yarn@1.22.22` |
| Node smoke test | `NODE_SMOKE_OK` |

### 6.3 Playwright npm 包

**未发现预装 npm 包。**

证据：

- `npm ls -g --depth=0` 未列出 `playwright` 或 `@playwright/test`。
- `find / -xdev -maxdepth 6 -iname "*playwright*"` 只返回：
  - `/ms-playwright`
  - `/ms-playwright/firefox-1495/firefox/playwright.cfg`
- `require('playwright')` 返回：
  ```
  Error: Cannot find module 'playwright/package.json'
  code: 'MODULE_NOT_FOUND'
  ```
- 镜像 `.docker-info` 的 `driverVersion=1.56.1` 是浏览器/驱动元数据，不等同于已安装 npm 包版本。

**重要偏差（已披露）：** 在尝试读取 Playwright CLI 版本时执行了 `npx playwright --version`。由于镜像没有该包，npx 自动下载并安装了 `playwright@1.65.1` 到临时容器的用户 npm 缓存：

```
/home/pwuser/.npm/_npx/e41f203b7505f1fb/node_modules/playwright-core
```

这属于本阶段禁止的 `npm install` 行为。影响范围仅限该临时容器的可写层；未写入宿主机、项目、镜像或全局包目录。该容器已在 07:34:04 删除，缓存随之消失；未使用 1.65.1 作为验收证据。此事是本阶段的操作偏差，不应被解释为已获授权的依赖安装。

### 6.4 Chromium

| 项目 | 值 |
|---|---|
| 完整 Chromium | `/ms-playwright/chromium-1194/chrome-linux/chrome` |
| 版本 | Chromium 141.0.7390.37 |
| Headless shell | `/ms-playwright/chromium_headless_shell-1194/chrome-linux/headless_shell` |
| 启动参数 | `--no-sandbox --disable-gpu --dump-dom` |
| 退出码 | 0 |
| 输出 | 包含 `<title>PHASE13-TOOLING</title>` 与 `<h1>ok</h1>` |

说明：

- 使用 headless shell 直接启动，属于 Chromium 最小启动验证，不等同于 Playwright API 驱动的浏览器测试。
- `--no-sandbox` 仅用于该临时、无挂载、非 privileged 的容器内；容器已删除。
- 出现 D-Bus/BlueZ 警告，属于无桌面容器环境的常见非致命 warning，不影响退出码与 DOM 输出。

## 7. 容器到宿主机网络检查

在临时容器内执行，仅使用 DNS 解析与 HTTP GET：

| 目标 | 结果 |
|---|---|
| `host.docker.internal` DNS | `fdc4:f303:9324::254` |
| `curl --max-time 5 http://host.docker.internal:5173/` | exit 7；HTTP 000；Couldn't connect to server |
| `curl --max-time 5 http://host.docker.internal:8080/healthz` | exit 7；HTTP 000；Couldn't connect to server |
| 宿主机 5173/8080/18082 监听 | 无监听 |

结论：

- 容器可以解析 `host.docker.internal`。
- 但宿主机当前没有 5173（前端）和 8080（后端）服务，故无法验证应用级连通性。
- 未启动任何宿主机服务来“制造”连通性；该检查保持只读。
- 未测试 MySQL 3306、Redis 6379，避免超出本阶段授权。

## 8. 清理与最终 Docker 状态

| 项目 | 结果 |
|---|---|
| 临时容器删除 | `docker rm -f aihealth-p13-pw-20261127-0732`，exit 0 |
| 阶段容器残留 | 无（`docker ps -a --filter name=aihealth-p13` 为空） |
| 既有容器 | 仍为 `elegant_poitras`（`114c608b3d0a`），Exited (0) |
| 镜像 | 新增并保留 `mcr.microsoft.com/playwright:v1.56.1-noble`；既有 golang 镜像未删除 |
| 卷数量 | 24，与执行前一致 |
| 网络 | 未创建/删除自定义网络 |
| Docker Compose | 未执行 |

## 9. 异常、偏差与安全说明

### 9.1 既有容器出现外部 start/die 事件

执行前（07:29:38）`elegant_poitras` 显示为 `Exited (0) 10 hours ago`。在拉取镜像期间，Docker 事件记录显示：

```
07:31:03 start 114c608b3d0a elegant_poitras
07:31:04 die   114c608b3d0a elegant_poitras
07:31:05 start 114c608b3d0a elegant_poitras
07:31:06 die   114c608b3d0a elegant_poitras
```

只读检查：

- `RestartPolicy=no`。
- `Config.Cmd=["bash"]`，无 TTY，启动后立即退出。
- `Mounts=[]`，`Binds=[]`，没有项目目录挂载。
- 最终状态仍为 `Exited (0)`。

本会话未执行 `docker start`、`docker restart`、`docker stop` 或 `docker exec` 该容器；无法从现有证据确定外部触发者。由于无挂载且 Git 状态未变，未发现对项目文件的写入。此事件作为环境异常保留记录，未做修复、清理或进一步干预。

### 9.2 npx 自动安装

见 §6.3。该操作是本阶段唯一的越界操作，已停止使用并随临时容器删除。报告不将其视为有效 Playwright 依赖。

### 9.3 镜像 inspect 模板错误

首次读取镜像 user 字段时使用了不存在的 `.Config.User` 模板键，返回 template parsing error；随后改用不含该字段的格式重新读取，不影响容器运行或验收证据。

## 10. 未完成与未验证事项

1. **Playwright npm 包未安装**：无法在容器内执行 Playwright 脚本；仅验证了 Chromium 二进制。
2. **宿主服务未运行**：5173/8080 无监听，容器到宿主机应用端口未完成端到端验证。
3. **PHASE 13 运行时验收仍为 BLOCKED**：仍缺已确认的测试数据库、专用测试账号会话和可用的后端监听；本阶段未改变该状态。
4. **真实健康数据/账号隔离未测试**：本阶段禁止登录、健康 API 和 DB 操作。
5. **Playwright 固定版本测试脚本未运行**：缺少 npm 包，不得用 npx 自动安装的 1.65.1 代替。

## 11. Git 最终对照

| 时点 | 条目 | tracked modified | untracked | 折叠 | 状态 SHA-256 | HEAD |
|---|---:|---:|---:|---:|---|---|
| 执行前 07:29:33 | 7071 | 54 | 7017 | 189 | `48A3E25ACBEF301A64B7249E880263F985518F10BC4F7D7C77344A6536E3005D` | `ef7859d...` |
| 报告写入前 07:34:10 | 7071 | 54 | 7017 | 189 | `48A3E25ACBEF301A64B7249E880263F985518F10BC4F7D7C77344A6536E3005D` | `ef7859d...` |
| 报告写入后 07:35:09 | 7072 | 54 | 7018 | 190 | `7A7506FDE4FE7BBC532A60EA0B62D06555D36EBBFCAC6F0A423DD4D76E3BAAC3` | `ef7859d...` |

说明：本报告是唯一新增文件；写入后实际为 7072 条 / 190 条折叠，上表已补充精确值与哈希。未执行 `git add`、`git commit`、`git reset`、`git checkout`、`git clean`、`git stash` 或其他 Git 写操作。

## 12. 建议

### 12.1 若要继续完成 Playwright 运行环境

优先顺序：

1. 保持镜像 `mcr.microsoft.com/playwright:v1.56.1-noble` 不变。
2. 单独授权一个“临时容器内安装固定版本 Playwright npm 包”的步骤；建议只在该一次性容器内执行，例如安装 `playwright@1.56.1` 或 `@playwright/test@1.56.1`，不修改项目 `package.json`/锁文件。
3. 安装后进行最小 Playwright 脚本验证：启动 Chromium、打开 `data:text/html` 或空白页、断言标题；不访问真实健康数据。
4. 验证后删除容器，保留镜像；不把 npm 缓存或依赖写入宿主机项目。

### 12.2 若要继续 PHASE 13 业务运行时验收

1. 确认专用测试数据库与专用测试账号；不得使用生产数据。
2. 启动后端/前端（以及 RAG sidecar，若 AI 问答参与验收），确认宿主机 5173、8080 监听。
3. 从临时容器重新执行 `curl` 到 `host.docker.internal:5173` 与 `:8080/healthz`，确认 HTTP 200。
4. 再按 PHASE 13 规格执行健康档案、记录、趋势、账号隔离和响应式验收。
5. 不自动启动；等待用户单独确认范围与授权。

### 12.3 不建议

- 不建议把 Playwright 依赖加入项目生产依赖，除非后续明确需要前端 e2e 测试基础设施。
- 不建议使用 npx 自动下载的 Playwright 1.65.1 作为 1.56.1 镜像的验收依据。
- 不建议为网络检查临时启动 MySQL/Redis/后端；本阶段无此授权。
- 不建议借本阶段恢复 PHASE 8E 或执行 Go 构建。

## 13. 最终判定

- PHASE 13-TOOLING 执行结论：**CONDITIONAL PASS**。
- Docker 通道/镜像/临时容器/Node/Chromium/清理：**PASS**。
- 完整 Playwright npm 运行环境：**CONDITIONAL**（缺包；本阶段禁止安装）。
- 宿主机应用端口连通性：**NOT VERIFIED**（服务未运行）。
- PHASE 13 健康业务运行时：**BLOCKED**（沿用既有阻塞，不由本阶段解除）。
- PHASE 14：未启动。

本阶段未修改生产代码、测试、数据库、Migration、Dockerfile、Compose、依赖、配置或 Git 历史。