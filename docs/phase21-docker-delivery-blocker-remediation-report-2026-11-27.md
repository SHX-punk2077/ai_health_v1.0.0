# PHASE 21 Docker 交付阻塞修复报告

- 报告日期：2026-11-27（Asia/Shanghai）
- 阶段：PHASE 21 — Docker 交付阻塞修复与 api/web/rag 镜像构建
- 执行者：DSH 主 Agent（只读复核子代理 rag-deploy-reviewer 提供 RAG 静态审查）
- 阶段结论：CONDITIONAL PASS；api 与 web 镜像已构建并静态核验；rag 镜像因依赖下载停滞而 BLOCKED；未启动任何项目容器，未执行 Migration、数据库、Redis、DeepSeek 或 Compose up。
- 继承约束：PHASE 8E 保持 BLOCKED；PHASE 16 relevance gate 保持 BLOCKED；本阶段不进入 PHASE 22。

## 1. 阶段结论

本阶段完成了 Docker 交付阻塞中的三项主体工作：

1. 后端镜像 aihealth-api:p21 成功构建，linux/amd64，静态核验未发现 Go 工具链或真实密钥。
2. 前端镜像 aihealth-web:p21 成功构建，linux/amd64，使用 lockfile 的 npm ci，非 root nginx，静态核验未发现 .env、node_modules 或 src。
3. RAG 的 Dockerfile、.dockerignore、Compose 服务、地址与 token 配置已完成并通过 docker compose config 语法验证；但 rag 镜像未构建成功：apt 下载 Debian trixie Packages 时长时间无进展，按阶段规则停止，未切换镜像源、代理或网络通道。

因此整体为 CONDITIONAL PASS，而不是 PASS。三个镜像中的 api 与 web 已达到镜像交付条件；rag 只达到“构建定义与部署接线完成”，镜像实体不存在。所有运行时验收（容器启动、健康检查、API/前端/RAG 联通、Migration、持久化）均未执行，不能声称已交付可运行系统。

## 2. 时间、环境与工作区

- 工作区：D:\GoLand_workspace\Projects\ai_health。
- 时间：2026-11-27 约 21:15–21:27（Asia/Shanghai）。
- 宿主：Windows；Docker Desktop 4.67.0；Docker Client/Server 29.3.1；Docker context desktop-linux；Engine linux/amd64。
- 构建方式：全部 Linux 镜像通过 Docker BuildKit 构建，未使用 Windows 二进制冒充 Linux 产物。
- 前端宿主 Node 版本不作为 Docker node:22-alpine 的证据；本报告只采用 Docker 构建日志和镜像静态检查。
- 未启动 WSL、MySQL、Redis、RAG 服务、后端或前端容器。

## 3. Git 分支与 HEAD

- 分支：main
- HEAD：ef7859d655683f63aad939193440bad2ac6e6aa4
- HEAD 在阶段前后未变化。
- 本阶段未执行 git add、commit、reset、checkout、restore、clean、stash 或 worktree。

## 4. Git 前后 short / uall

阶段前基线（PHASE 21 开始时）：

- git status --short：217 项 = 54 modified + 163 untracked。
- git status --short -uall：7,099 项 = 54 modified + 7,045 untracked。
- 目标报告不存在。

阶段后（本报告写入后复核）：

- git status --short：226 项 = 60 modified + 166 untracked。
- git status --short -uall：7,110 项 = 60 modified + 7,050 untracked。
- 新增未跟踪项主要来自本阶段授权的 Dockerfile、.dockerignore、frontend/nginx.conf 与本报告；原有 dirty/untracked 均保留，无删除或清理。
- HEAD 仍为 ef7859d655683f63aad939193440bad2ac6e6aa4。
- git diff --check 只有既有 LF/CRLF warning，没有 whitespace error；具体计数见第 18 节。

## 5. 读取的文件与证据来源

只读读取或核对：

- AGENTS.md、docs/DSH-CONTEXT-READING-PROTOCOL.md、docs/AI-CODE-MAP.md、docs/phase20-final-docker-delivery-acceptance-report-2026-11-27.md。
- backend/Dockerfile、backend/.dockerignore、backend/configs/config.yaml、backend/go.mod、backend/internal/config/config.go、backend/internal/service/knowledge_retrieval_service.go。
- frontend/Dockerfile、frontend/.dockerignore、frontend/package.json、frontend/package-lock.json、frontend/src/utils/request.ts、frontend/vite.config.ts、frontend/nginx.conf。
- deploy/docker-compose.yml、deploy/nginx.conf、deploy/.env.example。
- rag/Dockerfile、rag/.dockerignore、rag/requirements.txt、rag/app/main.py、rag/app/config.py、rag/app/index/registry.py、rag/README.md。
- rag/data/indexes/public 下文件清单（只列文件名，不读内容）；rag/data/indexes-step4fix 的 manifest 存在性。
- 子代理 rag-deploy-reviewer 的只读静态复核结论（PyPI 元数据、compose、索引与 token 路径）。

未读取或输出 .env、密码、JWT Secret、API Key、证书私钥或真实凭据。backend/configs/config.yaml 中的敏感字段在本阶段前已按 PHASE 21 授权置空；本报告不输出旧值。

## 6. 修改文件与原因

| 文件 | 类型 | 原因 |
|---|---|---|
| backend/Dockerfile | 修改 | 固定 golang:1.27.4-alpine（与 go.mod 的 1.27.4 对齐）；构建阶段使用 goproxy.cn；CGO_ENABLED=0；运行阶段非 root，保留配置目录与 healthcheck。 |
| backend/.dockerignore | 新建 | 将 backend 构建上下文从约 503MB 缩减到源码/依赖描述范围，排除 .tmp、.gobuild、Go 缓存、旧二进制、测试产物、.env、本地凭据、证书、VCS 和编辑器状态。 |
| backend/configs/config.yaml | 修改 | 将 jwt.secret、ai.api_key、rag.internal_token 置空，避免真实密钥进入镜像或构建上下文；运行期由环境变量注入。旧值未输出。 |
| frontend/Dockerfile | 修改 | 使用 package-lock.json 的 npm ci；构建后使用 nginx:1.27-alpine；复制 self-contained nginx.conf；非 root nginx；8080 端口与 healthcheck。 |
| frontend/.dockerignore | 修改 | 排除 node_modules、dist、.vite、.env、.env.*、日志、Git、编辑器状态和 coverage。 |
| frontend/nginx.conf | 新建 | 镜像自带配置，保证不依赖 bind mount 也能运行；内容与 deploy/nginx.conf 相同，避免 frontend 构建上下文无法引用 ../deploy。 |
| deploy/docker-compose.yml | 修改 | api 指向 rag:18082；新增 rag 服务；web 容器端口 8080；RAG 入站/出站 token 拆分为两个方向性 secret；模型/索引只读挂载。 |
| deploy/nginx.conf | 修改 | listen 80 改为 listen 8080，配合非 root nginx。 |
| deploy/.env.example | 修改 | 增加 RAG_INTERNAL_TOKEN、RAG_GO_INTERNAL_TOKEN 占位符与说明，修复按示例启动时 Compose 必填变量缺失的问题。 |
| rag/Dockerfile | 新建 | python:3.12-slim；安装 libgomp1；非 root appuser；复制 requirements 与 app；不复制 data；18082 端口、healthcheck、uvicorn 入口。 |
| rag/.dockerignore | 新建 | 排除 data、.venv、缓存、tests、eval、.env、Git、pip/pytest 临时目录，避免模型和索引进入构建上下文。 |
| rag/app/main.py | 修改 | 文档字符串端口 18080 与 Compose/Go 的 18082 对齐；无业务逻辑改动。 |
| rag/README.md | 修改 | 启动命令端口 18080 与 Compose/Go 的 18082 对齐。 |
| docs/phase21-docker-delivery-blocker-remediation-report-2026-11-27.md | 新建 | 本报告。 |

未修改 backend/go.mod、go.sum、业务源码、数据库 Migration、PHASE 14 运动授权实现或 PHASE 16 门控代码；未修改 PHASE 17 报告与既有历史报告。

## 7. 后端密钥处理（不输出值）

- backend/configs/config.yaml 在阶段前 SHA-256：B8B11EF2FBC8254684B62858135258806DA4481704FC7C633EE1429016D159D0。
- 处理后 SHA-256：30D7B64B73A0E1D3729C00464D93223C6601355D0AAB350F9A7ECE8849FADA4A。
- 处理字段：mysql.password、jwt.secret、ai.api_key、rag.internal_token。四项均为空字符串；未读取、打印、复制或恢复旧值。
- 旧 api_key 是否仍存在于工作区外（例如用户本地 .env 或历史文件）不由本阶段判断；本阶段没有读取 .env，也没有能力证明外部平台密钥已轮换。若旧值曾暴露，应在本阶段之外由用户在原平台确认/轮换。
- 运行时密钥通过 AIH_JWT_SECRET、AIH_AI_API_KEY、AIH_INTERNAL_TOKEN、AIH_RAG_INTERNAL_TOKEN 等环境变量注入；backend 的 config.Load 覆盖路径已在 PHASE 21 前期核实。
- 后端镜像静态解包确认 config.yaml 中上述四项为空；未发现真实密钥字符串。
- deploy/.env.example 仅含非真实占位符；未写入任何真实 secret。

## 8. 构建上下文前后大小

后端：

- 阶段前全目录：3,510 files / 502,954,531 bytes（约 479.6 MiB）。
- 使用 backend/.dockerignore 后的构建上下文：138 files / 740,504 bytes（约 0.706 MiB）。
- BuildKit 实际传输：61.69kB。
- 结论：.tmp（约 478MB 既有缓存/旧二进制）、.gobuild、测试产物、证书/本地凭据等被排除；这些文件未被删除、移动或清理。

前端：

- 最终 BuildKit 构建上下文传输：410.62kB。
- node_modules、dist、.env、.env.*、.git、coverage 等被 .dockerignore 排除；不把前端 .env 写入镜像。

RAG：

- 最终 BuildKit 构建上下文传输：410.62kB。
- rag/.dockerignore 排除 data/、.venv、tests、eval、缓存、.env、pip/pytest 临时目录；模型与索引不进入镜像，仅运行时只读挂载。

## 9. 后端 Dockerfile

最终文件：backend/Dockerfile，1,092 bytes，SHA-256 7CA21F3146C202ECAC73DE568CC729A07F2B8BB4CDE2810684EB362D59DF0361。

- 构建阶段：FROM golang:1.27.4-alpine AS build；WORKDIR /src。
- CGO_ENABLED=0、GOOS=linux、GOTOOLCHAIN=local。
- ARG GOPROXY=https://goproxy.cn,direct；GOSUMDB=sum.golang.google.cn；仅影响构建阶段依赖下载，未改全局 Go 配置。
- COPY go.mod go.sum；RUN go mod download。
- COPY . .；RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api。
- 运行阶段：FROM alpine:3.20；安装 ca-certificates、tzdata、wget；adduser -D -u 10001 app；WORKDIR /app。
- COPY --from=build /out/api /app/api；COPY configs /app/configs；chown app:app；USER app；EXPOSE 8080。
- HEALTHCHECK 访问 http://127.0.0.1:8080/healthz；ENTRYPOINT /app/api -config /app/configs/config.yaml。
- 结论：多阶段构建、linux/amd64、非 root、无 Go 工具链进入最终镜像、配置路径与启动入口符合现有应用。

## 10. 后端构建结果

执行命令：

    docker build --platform linux/amd64 --progress=plain -t aihealth-api:p21 -f backend/Dockerfile backend

结果：

- 退出码 0；BuildKit 构建成功；日志见第 17 节。
- 阶段数：6 layers；BuildKit 传输 61.69kB。
- go mod download 约 5.9s；go build 成功完成。
- 镜像：aihealth-api:p21；ID sha256:ba47a304d958368ed13cfd05b855d67ad8b2c33a4daf4439d6b144b4ade35b3b。
- 平台：linux/amd64。
- docker image inspect Size：17,085,287 bytes；docker image ls：60.8MB。
- Config.User：app；Entrypoint：/app/api -config /app/configs/config.yaml；HEALTHCHECK：wget /healthz。
- 静态解包：1553 entries；未发现 usr/local/go 或 go 二进制；存在 /app/api 与 /app/configs/config.yaml；etc/passwd 有 app 用户；config.yaml 四个敏感字段为空。
- 未使用 backend/.tmp 中的旧二进制；未运行 go build/go test 宿主命令。

## 11. 前端 lockfile 与 Dockerfile

- package.json 与 package-lock.json 均在 frontend 构建上下文中；Dockerfile 先 COPY 两者并运行 npm ci --no-audit --no-fund，确保依赖图来自 lockfile。
- 未升级无关依赖；未修改 package.json/package-lock.json 的依赖版本。
- 前端源码只使用 import.meta.env.VITE_API_BASE，默认 /api/v1；Docker 构建不注入 .env，VITE_API_BASE 未设置时使用默认值。
- .env.production/.env.development 存在，但被 frontend/.dockerignore 排除在构建上下文之外；不写入镜像。
- 运行阶段使用 nginx:1.27-alpine；复制 dist；复制 frontend/nginx.conf 到 /etc/nginx/conf.d/default.conf；将 nginx 主配置 pid 改为 /tmp/nginx.pid；chown html/cache；USER nginx；EXPOSE 8080；HEALTHCHECK 8080；ENTRYPOINT 覆盖 root entrypoint。
- 非 root 的关键修复：基础镜像实际使用 pid /run/nginx.pid，而不是 /var/run/nginx.pid；第一次修复未命中，静态检查发现后改为 ^pid .*;，重新构建。最终镜像 pid 配置为 /tmp/nginx.pid。
- 镜像自带 nginx.conf 与 deploy/nginx.conf 内容相同（SHA 均为 D34C18CB...）；Compose 仍以只读 bind mount 覆盖，保证部署配置可独立修改。该重复是为解决 frontend 构建上下文无法引用 ../deploy 的限制。

## 12. 前端构建结果

执行命令：

    docker build --platform linux/amd64 --progress=plain --no-cache -t aihealth-web:p21 -f frontend/Dockerfile frontend

结果：

- 退出码 0；npm ci added 100 packages（约 8s）；npm run build 成功（vue-tsc --noEmit && vite build，1,729 modules）。
- 早先一次构建的 COPY /app/dist 命中了 43 分钟前的 p20 缓存，已明确废弃，不作为本阶段证据；随后 --no-cache 重建。
- 最终镜像：aihealth-web:p21；ID sha256:77ca54ab0b53a446070880476502c811a727bdec214b8ead8935fbd3ed7b509a；Size 21,916,182 bytes；docker image ls 78MB。
- 平台：linux/amd64；User：nginx；Entrypoint：nginx -g daemon off;；ExposedPorts 80/tcp、8080/tcp；healthcheck 指向 8080。
- 静态解包：11 layers；2351 entries；index.html SHA E13D66BCF4956ABAC563774C9E89521251C894ACB6BD1C6987337C8761AA405F；未发现 .env、node_modules、src 或 .git。
- 自带 nginx 配置检查：listen 8080 为 true；listen 80 为 false；proxy_pass http://api:8080 为 true；location = /healthz 为 true；pid /tmp/nginx.pid 为 true。
- 结论：镜像可在无 bind mount 时以 nginx 用户监听 8080；Compose 部署时再由 deploy/nginx.conf 覆盖。

## 13. RAG Dockerfile 与 Compose

最终文件：rag/Dockerfile，1,229 bytes，SHA-256 76EA6FE12D3821F190B47E9497C43BA7D65ECE2BEB1232CDFEF4B5B14D83824E。

- FROM python:3.12-slim；PYTHONUNBUFFERED、PIP_NO_CACHE_DIR。
- 安装 libgomp1（faiss-cpu / onnxruntime 的 OpenMP 运行时依赖），使用官方源并设置 ForceIPv4、超时和重试；本阶段未切换镜像源。
- groupadd/useradd uid 10001 appuser；COPY requirements.txt；pip install --no-cache-dir -r requirements.txt；RUN python -c "import faiss, onnxruntime" 作为构建期 native wheel 冒烟检查；COPY --chown=appuser:appuser app ./app。
- 不复制 rag/data；模型/索引运行时只读挂载。
- USER appuser；EXPOSE 18082；HEALTHCHECK 访问 /health；ENTRYPOINT uvicorn app.main:app --host 0.0.0.0 --port 18082。

Compose：

- 新增 rag 服务，build context ../rag，container_name aihealth-rag。
- depends_on api condition service_healthy；无循环依赖。
- 环境：RAG_INTERNAL_TOKEN（Go -> RAG 入站）、RAG_GO_INTERNAL_TOKEN（RAG -> Go 出站）、RAG_GO_BASE_URL=http://api:8080、RAG_INDEX_ROOT=/app/data/indexes、embedding/rerank 模型路径、RERANK_ENABLED=false、RERANK_PRELOAD=false。
- 卷：../rag/data/models 与 ../rag/data/indexes 均只读挂载到 /app/data/...。
- 不发布内部端口；healthcheck 使用 python urllib 访问 http://127.0.0.1:18082/health。
- docker compose config 使用 deploy/.env.example 验证，退出码 0；web 容器目标端口 8080；api 发布 8080；rag 无 published 端口。

## 14. RAG 地址与 Token 统一

- Python 实际监听：0.0.0.0:18082；rag/app/main.py 文档字符串与 rag/README.md 已从 18080 改为 18082。
- Go RAG Client：Compose 中 AIH_RAG_BASE_URL=http://rag:18082；未在容器内使用 127.0.0.1 访问其他容器。
- RAG -> Go：RAG_GO_BASE_URL=http://api:8080。
- 保留 X-Internal-Token 头；两端缺失 token 均 fail-closed。
- 方向性 token 拆分：
  - Go 入站（RAG -> Go）：AIH_INTERNAL_TOKEN 取 RAG_GO_INTERNAL_TOKEN。
  - Go 出站（Go -> RAG）：AIH_RAG_INTERNAL_TOKEN 取 RAG_INTERNAL_TOKEN。
  - RAG 服务：RAG_INTERNAL_TOKEN 与 RAG_GO_INTERNAL_TOKEN 分别取各自变量。
- deploy/.env.example 已增加两个非真实占位符；Compose 使用必填变量校验（缺失即拒绝启动）。本阶段未读取或写入真实 token。
- 结论：地址、端口、服务名、healthcheck 与 token 路径已统一；两个方向是否必须共用同一 secret 在阶段要求中没有强制，本实现选择方向隔离，降低横向复用风险。

## 15. RAG 构建结果

执行命令：

    docker build --platform linux/amd64 --progress=plain -t aihealth-rag:p21 -f rag/Dockerfile rag

结果：

- 基础镜像 python:3.12-slim 拉取成功；digest sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b。
- 构建上下文传输成功：410.62kB。
- 构建在 apt 阶段停滞：Get:4 http://deb.debian.org/debian trixie/main amd64 Packages [9679 kB] 之后数分钟无进展；没有 apt 错误、没有 pip 阶段、没有编译错误。
- 已在同一官方源增加 ForceIPv4、http 超时和重试参数；仍未完成。按阶段规则“若仍停在依赖下载，保存日志，停止，不换通道”，终止构建；未切换镜像源、代理、Docker 网络或其他通道。
- 结果：无 aihealth-rag:p21 镜像；docker image inspect aihealth-rag:p21 返回 1；无项目容器创建。
- 静态分析：python:3.12-slim 基础镜像 5,653 entries 中未发现 libgomp.so.1；因此 apt 安装 libgomp1 是必要步骤。该依赖下载停滞是镜像构建的 BLOCKED 条件，不是 Go/Java/Python 源码编译失败。
- 结论：RAG 镜像 BLOCKED；RAG Dockerfile/Compose/地址/token 静态工作完成；Python 依赖可用性、镜像平台和运行健康均 UNKNOWN/NOT_VERIFIED。

## 16. 镜像名称、ID、平台、大小

| 镜像 | ID | 平台 | 大小 | 状态 |
|---|---|---|---|---|
| aihealth-api:p21 | sha256:ba47a304d958368ed13cfd05b855d67ad8b2c33a4daf4439d6b144b4ade35b3b | linux/amd64 | 17,085,287 bytes（ls 60.8MB） | VERIFIED |
| aihealth-web:p21 | sha256:77ca54ab0b53a446070880476502c811a727bdec214b8ead8935fbd3ed7b509a | linux/amd64 | 21,916,182 bytes（ls 78MB） | VERIFIED |
| aihealth-rag:p21 | 不存在 | UNKNOWN | UNKNOWN | BLOCKED |
| aihealth-web:p20（既有） | 931aa5d29903 | 未作为本阶段产物核验 | 75.8MB | 保留，未删除、未使用 |
| python:3.12-slim（基础） | 191083cdf6c7 | 基础镜像 | 179MB | 已拉取；仅用于 RAG 构建 |

- 三个目标镜像要求 linux/amd64：api/web 已核验；rag 无镜像，不能声称满足。
- 既有容器 114c608b3d0a（elegant_poitras，Exited(0)，golang:1.27.4-bookworm）仍存在；未 start/stop/restart/rm/exec/logs/inspect 敏感配置。
- docker ps -a 仅显示该既有容器；本阶段没有创建新容器。

## 17. 日志位置

- 后端构建：C:\Users\32951\AppData\Local\Temp\p21probe\backend-build.log（85 行）。
- 前端最终构建：C:\Users\32951\AppData\Local\Temp\p21probe\frontend-build-final.log（111 行）。
- RAG 构建：C:\Users\32951\AppData\Local\Temp\p21probe\rag-build-final.log（34 行，停在 Get:4）。
- Compose 校验：C:\Users\32951\AppData\Local\Temp\p21probe\compose-config.txt（203 行，退出 0）。
- 前端/RAG 静态与镜像检查：C:\Users\32951\AppData\Local\Temp\p21probe\web-final2-static.txt、python312.tar、python312 层检查脚本、web-final2.tar。
- 镜像清单：C:\Users\32951\AppData\Local\Temp\p21probe\final-images.txt 与 final-containers.txt。
- 上述日志为构建附件，不是项目源码或历史报告；未清理。

## 18. 安全检查

已核验：

- 后端配置中 mysql.password、jwt.secret、ai.api_key、rag.internal_token 为空；未输出任何旧值。
- 后端 .dockerignore 排除 .env、.env.*、本地凭据、证书、.tmp、.gobuild、Go 缓存、旧二进制、测试产物、VCS/编辑器状态。
- 后端镜像静态解包未发现 Go 工具链；config.yaml 敏感字段为空；运行用户 app。
- 前端 .dockerignore 排除 node_modules、dist、.env、.env.*、.git、coverage；最终镜像静态检查未发现 .env、node_modules、src、.git。
- 前端镜像自带配置监听 8080，非 root nginx，healthcheck 8080。
- RAG .dockerignore 排除 data、.env、缓存、测试与 eval；Dockerfile 不 COPY data；非 root appuser；模型/索引只读挂载。
- Compose 校验使用示例环境文件，未读取真实 .env；必填 RAG token 以占位符出现在示例中，不写入真实 secret。
- 既有容器、镜像、卷、网络未被删除、停止或修改；未执行清理。
- 未执行 Migration、SQL、Seed、DDL/DML、MySQL/Redis 连接、DeepSeek 调用、项目容器启动或 Compose up。
- git diff --check：59 行，全部为既有 LF/CRLF warning，0 whitespace error；未发现本阶段引入的 whitespace error。

限制与残余风险：

- aihealth-rag:p21 不存在，因此无法核验 RAG 镜像的层、非 root 用户、libgomp、pip 依赖或是否误带模型/索引。
- 未做漏洞扫描（Trivy/Docker Scout 等均未执行）；基础镜像 tag 未固定 digest；RAG 基础镜像 digest 由 build 时解析。
- RAG 运行期存在已知 P1：rag/data/indexes/public/{1..4} 只有 faiss.index、id_map.json、manifest.json，无 bm25.index；rag/app/index/registry.py:95-96 对缺少 BM25 的索引抛 index_unavailable；backend/internal/service/knowledge_retrieval_service.go:434-442 将混合检索失败映射为 503，且没有候选可降级；Compose 的 RAG_INDEX_ROOT 指向 /app/data/indexes。该问题属于 PHASE 17 legacy 索引/Hybrid 兼容，阶段 Prompt 明确不得处理，故未修复、未改挂载目标；只记录为运行期 BLOCKED/NOT_VERIFIED。
- 两个方向 token 已拆分；若部署方只准备一个 secret，需要按第 14 节映射分别注入，否则 Compose 必填校验会拒绝启动。
- 前端/后端/RAG 均未启动，未验证健康检查、反向代理、SSE、CORS、JWT、真实 API 或持久化。
- 旧 aihealth-web:p20 仍在镜像清单中；本阶段未删除，也未用它作为 p21 证据。

## 19. 未完成事项与授权缺口

本阶段明确未完成：

1. aihealth-rag:p21 镜像构建（apt 依赖下载停滞）。
2. RAG 容器启动、/health、检索、引用、模型加载、索引 active 校验。
3. docker compose up、任何项目容器运行、API/前端联通验收。
4. MySQL Migration、数据库连接、Redis 读写、DeepSeek 真实调用。
5. 镜像漏洞扫描、镜像签名、运行时持久化/重启验收。
6. PHASE 8E 原命令重试或恢复；本阶段未重试，8E 仍 BLOCKED。
7. PHASE 16 relevance gate 修复；仍 BLOCKED。

这些不是“已失败的业务构建”，而是未执行/未获授权或依赖条件不足。后续若继续，需单独授权 RAG 构建通道、运行时验收与数据库/外部服务操作；本阶段不自动进入 PHASE 22。

## 20. BLOCKED / UNKNOWN / NOT_VERIFIED 汇总

| 项目 | 状态 | 依据 |
|---|---|---|
| Docker Engine 可构建 | VERIFIED | api/web 构建成功，BuildKit 日志完整 |
| 后端镜像 aihealth-api:p21 | VERIFIED | 构建退出 0；镜像 inspect/save 静态核验 |
| 前端镜像 aihealth-web:p21 | VERIFIED | 构建退出 0；最终镜像静态核验 |
| 后端上下文隔离 | VERIFIED | 3,510/502,954,531 B 降至 138/740,504 B；BuildKit 61.69kB |
| 后端密钥移除 | VERIFIED（静态） | config.yaml 四项为空；镜像内同 |
| 前端 lockfile/npm ci | VERIFIED | npm ci 100 packages；构建成功 |
| 前端 .env 不进镜像 | VERIFIED（静态） | .dockerignore 排除；最终镜像无 .env |
| RAG Dockerfile/Compose 定义 | VERIFIED（静态） | 文件存在；compose config 退出 0 |
| RAG 镜像 aihealth-rag:p21 | BLOCKED | apt Get:4 停滞；无镜像；按规则停止 |
| RAG 镜像平台/内容 | UNKNOWN | 无镜像可 inspect |
| RAG Python 依赖可安装 | NOT_VERIFIED | 未到 pip 阶段 |
| RAG 运行期混合检索 | BLOCKED / NOT_VERIFIED | legacy 索引无 BM25；registry.py:95-96；Go 503；阶段禁止处理 |
| Compose 服务/端口/token 静态配置 | VERIFIED | compose config 输出；token 映射 |
| api/web 运行时 | NOT_VERIFIED | 未启动容器 |
| 全栈运行/Migration/Redis/DeepSeek | NOT_VERIFIED | 未授权/未执行 |
| 镜像漏洞扫描 | NOT_VERIFIED | 未执行扫描工具 |
| PHASE 8E | BLOCKED（继承） | 未重试；原命令禁止 |
| PHASE 16 relevance gate | BLOCKED（继承） | 未修改；阶段不处理 |

## 21. 文件 SHA-256

| 文件 | 字节 | 行 | SHA-256 |
|---|---:|---:|---|
| backend/Dockerfile | 1,092 | 30 | 7CA21F3146C202ECAC73DE568CC729A07F2B8BB4CDE2810684EB362D59DF0361 |
| backend/.dockerignore | 514 | 34 | EF7A04C0D181AF8F5C5744EFFF71497C2D85ABCCA3FACEDC14340ECCE28A23B3 |
| backend/configs/config.yaml | 2,841 | 72 | 30D7B64B73A0E1D3729C00464D93223C6601355D0AAB350F9A7ECE8849FADA4A |
| frontend/Dockerfile | 939 | 22 | 3A38BC2B05F72BA73FEA6597F6C6E38EC51C6AB8A27BB8A8CA24E36F8B665C87 |
| frontend/.dockerignore | 96 | 12 | 377D6EA1B9FD36DE172E896CA2D4B1911C1599A553031CAF105B3812C72F7379 |
| frontend/nginx.conf | 1,020 | 39 | D34C18CB0B1E24AE0AC198228978218769A71746CA12EEE400E02CACE0D613C6 |
| deploy/docker-compose.yml | 4,517 | 139 | 0981E03DBE74FF74776F922CF9258CF51960D896A190FE38FC395FB38AF91B7D |
| deploy/nginx.conf | 1,020 | 39 | D34C18CB0B1E24AE0AC198228978218769A71746CA12EEE400E02CACE0D613C6 |
| deploy/.env.example | 1,193 | 28 | 12E3078C950F65AEC5986431FB2B78A4D310D5292044B8C839DAB5BB71430DC0 |
| rag/Dockerfile | 1,229 | 27 | 76EA6FE12D3821F190B47E9497C43BA7D65ECE2BEB1232CDFEF4B5B14D83824E |
| rag/.dockerignore | 330 | 20 | 7C555967FFBBA87DF75B718B713CB73FF968A95B9095BD7E52C8D96459997858 |
| rag/app/main.py | 2,507 | 74 | E7AE37752E52DB8F09BC744D7E178AABD6B61F19FFA73F297DCFAA13F9614163 |
| rag/README.md | 10,569 | 127 | EBB4965FA598C624AA2DCBF4498C7E46D11441B26B33B4B2663F7BF44CB67A5B |
| rag/requirements.txt | 328 | 14 | 49F5477611D1406F5B36C729F8343CBD71BAC6EE922A4F9024450C01E94C25FE |

说明：报告文件自身的 SHA-256 不在正文内，因为写入前无法自引用；交付时另行给出。未列出未修改文件；未输出 .env 或任何敏感内容。

## 22. 是否越权

结论：未发现越权。

- 只修改了 PHASE 21 允许的 Dockerfile、.dockerignore、配置、Compose、Nginx、RAG 部署文档与报告。
- 新增 frontend/nginx.conf 是为解决 frontend 构建上下文无法引用 deploy/nginx.conf 的必要 Nginx 配置；内容与 deploy/nginx.conf 相同，未改变既有 deploy 行为。
- 未修改 Go/Python 业务逻辑、数据库 Migration、PHASE 14 运动授权、PHASE 16 门控、PHASE 17 清理对象或历史报告。
- 未执行 Git 写操作；未删除、覆盖、移动或清理既有文件/容器/镜像/卷/缓存。
- 未读取 .env、密码、JWT Secret、API Key、证书私钥；未输出敏感值。
- 未执行 Migration/SQL/Seed/DDL/DML、MySQL/Redis 连接、DeepSeek、Compose up、项目容器启动或 PHASE 8E 原命令。
- RAG 构建在依赖下载停滞时按规则停止，没有通过换镜像源、代理、Docker 网络或提权绕过。
- 阶段在报告完成后停止；不进入 PHASE 22。