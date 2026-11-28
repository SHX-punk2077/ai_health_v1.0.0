# PHASE 24 — RAG Docker 镜像构建恢复与静态验收报告

- 报告日期：2026-11-27
- 执行者：DSH（唯一执行通道；未使用 Codex、Codex CLI 或 Codex 子代理）
- 项目路径：D:/GoLand_workspace/Projects/ai_health
- 依据：PHASE 24 Prompt（本阶段唯一任务书）、AGENTS.md、docs/AI-CODE-MAP.md、docs/DSH-CONTEXT-READING-PROTOCOL.md、PHASE 21/22/23 报告
- 阶段判定：**BLOCKED（Linux 构建环境准入未通过，属环境阻塞）**

## 1. 阶段结论

- 本阶段按 PHASE 24 第 4 节执行 Linux 构建环境准入检查，这是本阶段第一个停止条件。
- 当前唯一可访问的 Docker Engine 是运行在 Windows 主机上的 Docker Desktop Linux 虚拟机（docker context desktop-linux，Server OS/Arch 为 linux/amd64）。该环境正是 PHASE 22 发生依赖下载阻塞的环境，也是 PHASE 23 方案比较中的方案 A；它不满足 PHASE 24 只授权的方案 B，即具备稳定网络与 Docker Engine 的可信 Linux 构建环境。
- 当前可见范围内不存在其他已批准、已配置或已有合法访问凭据的 Linux Docker 构建主机（无远程 docker context，无 DOCKER_HOST/DOCKER_CONTEXT，环境变量中无远程构建配置，项目文档未记录已批准的 Linux 构建环境）。
- 按 PHASE 24 第 4.2 节，不得擅自连接未知服务器、扫描局域网、尝试未经确认的 SSH 主机、使用其他用户凭据或修改网络/SSH/系统配置；也不得为了完成阶段而退回 Windows 低吞吐环境无限重试。因此准入判定为 BLOCKED，未进入构建步骤。
- 未执行 docker build、未执行 docker pull、未生成 aihealth-rag:p24、未启动任何容器、未做镜像静态验收。

### 1.1 状态矩阵（严格区分 PHASE 24 第 12 节各项）

| 项目 | 状态 | 说明 |
| --- | --- | --- |
| RAG 镜像构建 | 未执行（BLOCKED） | 环境准入未通过，无构建日志、无结束时间、无退出码 |
| 镜像静态验收 | 未执行 | 无镜像可验收 |
| RAG 容器启动 | 未执行 | 阶段禁止 |
| RAG 健康检查 | 未执行 | 阶段禁止 |
| Hybrid 索引加载 | 未执行 | 阶段禁止，且属 PHASE 25/26 范围 |
| 实际检索成功 | 未执行 | 阶段禁止 |
| Go API 与 RAG 运行时集成 | 未验证 | 本阶段不涉及运行时 |

> 本报告只证明：环境准入已被检查并判定 BLOCKED，项目构建输入未发生漂移，本阶段未越界。它不证明镜像可用、RAG 可启动、索引可加载或检索可成功。

## 2. Linux 构建环境身份及可信性依据

### 2.1 当前可见环境

- 主机名：LAPTOP-1NH84AIQ；操作系统：Microsoft Windows NT 10.0.26100.0；Shell：PowerShell 7.7.0。
- docker context ls 可见 context 仅两个，均为本机命名管道：
  - default：npipe:////./pipe/docker_engine
  - desktop-linux（当前选中）：npipe:////./pipe/dockerDesktopLinuxEngine
- docker context show = desktop-linux；DOCKER_HOST、DOCKER_CONTEXT 均未设置；不存在远程 docker context。
- Docker Desktop 4.67.0 (222858)；Server Engine 29.3.1，docker info 显示 Operating System = Docker Desktop，OSType = linux，Architecture = x86_64。即 Docker Engine 本身是 Linux 内核，但它运行在 Windows 主机的 Docker Desktop 虚拟机内。
- WSL2 可见发行版：Ubuntu-24.04（Running，v2）、docker-desktop（Running，v2）。两者均为本机 WSL 虚拟机；未在任何 WSL 发行版内执行 docker，也未将其视为独立的已批准 Linux 构建主机。
- 未发现 SSH 配置、远程 Docker 端点、云构建凭据或其他已批准 Linux 构建环境的证据；本阶段未连接任何外部主机。

### 2.2 为什么该环境不满足本阶段准入

1. PHASE 24 第 3.3 节明确：PHASE 23 推荐方案 B（可信 Linux Docker 环境直接构建），并且不建议在当前低吞吐 Windows 环境重复构建。
2. 本机唯一 Docker Engine 属于 PHASE 23 方案 A（当前 Windows Docker Desktop 环境）。PHASE 22 已在该环境测得官方 PyPI 只读探测约 23,448 B/s，jieba 19.2 MB 文件约 15 分 54 秒无日志更新；这是已被记录的环境吞吐事实，本阶段不重复探测，也不重新调查。
3. PHASE 24 第 4.2 节要求：如果没有现成且获准使用的 Linux Docker 环境，立即判定 BLOCKED；不得擅自寻找或切换环境；不得为完成阶段退回 Windows 低吞吐环境无限重试。
4. PHASE 24 第 2 节与第 3.3 节均写明：如果方案 B 不可用，不自动切换方案 C 或 D。因此本报告只提交 BLOCKED 结论，不执行任何替代构建方案。

### 2.3 环境准入核验表（PHASE 24 第 4.1 节）

| 核验项 | 结果 | 证据或说明 |
| --- | --- | --- |
| Linux 系统身份 | 仅 Docker Desktop Linux VM | Server OS/Arch = linux/amd64；宿主为 Windows，非独立 Linux 主机 |
| Docker Client 版本 | 29.3.1（API 1.54） | docker version |
| Docker Server 版本 | 29.3.1（Docker Desktop 4.67.0） | docker version / docker info |
| Docker Engine 可访问 | 是 | 本地命名管道，无权限错误 |
| BuildKit/buildx 可用 | 是 | buildx v0.32.1-desktop.1；BuildKit v0.28.1 |
| 目标架构 linux/amd64 支持 | 技术可用 | buildx platforms 含 linux/amd64 (+4) |
| 构建磁盘空间 | 充足 | D 盘可用 640,538,472,448 B（约 596.6 GiB） |
| 是否具备稳定网络的可信 Linux 构建环境 | 否 | 唯一可用引擎即 PHASE 22 低吞吐环境；无其他已批准 Linux 构建主机 |
| 结论 | **BLOCKED** | 第一停止条件成立，不进入构建 |

## 3. Docker Client / Server 版本与平台

| 项目 | 值 |
| --- | --- |
| Client | 29.3.1，API 1.54，OS/Arch windows/amd64，Context desktop-linux |
| Server（Engine） | 29.3.1，API 1.54（最低 1.40），Docker Desktop 4.67.0 (222858) |
| Server OS/Arch | linux/amd64（Experimental = false） |
| containerd | v2.2.1 |
| runc | 1.3.4 |
| buildx | github.com/docker/buildx v0.32.1-desktop.1（56d7a98f3ce2e9c260d9f75460a8308e4f157a47） |
| builders | default 与 desktop-linux* 均 running，BuildKit v0.28.1，platforms linux/amd64 (+4) |
| docker info | NCPU = 12，MemTotal = 8,247,267,328 B，DockerRootDir = /var/lib/docker，Driver = overlayfs |
| 构建平台 | 本阶段未构建；目标平台为 linux/amd64（未生成镜像） |

## 4. 历史基线

### 4.1 PHASE 21

- 建立 rag/Dockerfile、rag/.dockerignore；python:3.12-slim 基础镜像；libgomp1；非 root 用户 appuser（UID/GID 10001）；RAG 启动端口 18082。
- PHASE 21 原报告称构建停在 apt 阶段的描述不准确；该错误已由 PHASE 22 依据原始日志纠正，本报告不沿用该错误描述，也不修改 PHASE 21 历史报告。

### 4.2 PHASE 22（当前历史事实基线）

- Docker Engine 可访问；apt 层复用缓存完成（构建日志 #6 DONE 438.9s）；构建进入 pip install 阶段。
- pip 在 jieba-0.42.1.tar.gz（19.2 MB）下载阶段长期无日志更新（约 15 分 54 秒），无明确 pip 错误、Dockerfile 解析错误或 Python 编译错误。
- 宿主对同一 PyPI 文件的只读 Range 探测约 23,448 B/s。
- 按有界规则停止；aihealth-rag:p22 未生成；未修改既有项目文件；结论 BLOCKED = 依赖下载吞吐不足。
- PHASE 22 构建日志位置：C:/Users/32951/AppData/Local/Temp/p22probe/rag-p22-build.log（6,698 B，最后写入 21:36:12）。

### 4.3 PHASE 23

- 只读审查 PASS。
- 构建环境方案比较：推荐 B（可信 Linux Docker 环境直接构建）；备选 C（可信环境预取依赖缓存后离线构建）；第三方镜像源只在用户明确批准供应链风险后才可考虑；不建议在当前低吞吐 Windows 环境无限重复构建。
- 该结论是本阶段准入判定的直接依据；本阶段不重新调查已冻结的历史事实。

## 5. 构建输入文件核验（只读）

说明：因环境准入未通过（第一停止条件），PHASE 24 第 5 节的完整构建输入核验流程未进入执行。为证明阻塞只来自环境而非项目文件漂移，本阶段补充了只读哈希核验；该补充不改变 BLOCKED 结论，也不构成构建实施。

### 5.1 构建输入哈希（与 PHASE 22/23 基线比较）

| 文件 | 大小 | SHA-256 | 与 PHASE 23 基线比较 |
| --- | --- | --- | --- |
| rag/Dockerfile | 1,229 B | 76ea6fe12d3821f190b47e9497c43ba7d65ece2beb1232cdfef4b5b14d83824e | 一致，未修改 |
| rag/.dockerignore | 330 B | 7c555967ffbba87df75b718b713cb73ff968a95b9095bd7e52c8d96459997858 | 一致，未修改 |
| rag/requirements.txt | 328 B | 49f5477611d1406f5b36c729f8343cbd71bac6ee922a4f9024450c01e94c25fe | 一致，未修改 |
| deploy/docker-compose.yml | 4,517 B | 0981e03dbe74ff74776f922cf9258cf51960d896a190fe38fc395fb38af91b7d | 一致，未修改 |

### 5.2 Dockerfile 静态事实（只读，未修改）

- 第 3 行：FROM python:3.12-slim。
- 第 5-7 行：ENV PYTHONDONTWRITEBYTECODE=1、PYTHONUNBUFFERED=1、PIP_NO_CACHE_DIR=1。
- 第 10-12 行：apt-get ForceIPv4、超时 30、重试 3，安装 libgomp1 并清理 /var/lib/apt/lists。
- 第 14-15 行：创建 appuser/appgroup，UID/GID 10001。
- 第 16-18 行：WORKDIR /app；COPY requirements.txt；pip install --no-cache-dir -r requirements.txt（无 index-url、无 hash 校验、无 cache mount、无 ARG）。
- 第 20 行：静态 import 自检 faiss、onnxruntime。
- 第 21 行：COPY --chown=appuser:appuser app ./app。
- 第 23-27 行：USER appuser；EXPOSE 18082；HEALTHCHECK 访问 /health；ENTRYPOINT uvicorn app.main:app --host 0.0.0.0 --port 18082。
- 以上为预期行为，镜像不存在，未做任何运行时验证。

### 5.3 .dockerignore 与 requirements

- .dockerignore 继续排除 data/、.venv/、__pycache__/、*.pyc、缓存目录、tests/、eval/、.env、.env.*、.git/、fastembed_cache/、tmp*/ 等；模型目录 rag/data/models 与索引目录 rag/data/indexes 均在 data/ 下，因此不会进入构建上下文（静态判断）。
- requirements.txt 仍为 PHASE 22 基线：11 个直接依赖，全部精确 pin（fastapi 0.115.6、uvicorn 0.32.1、pydantic 2.10.4、pypdf 5.1.0、httpx 0.28.1、python-multipart 0.0.20、numpy 2.5.5、onnxruntime 1.32.0、fastembed 0.9.1、faiss-cpu 1.16.0、jieba 0.42.1）；未修改版本。
- 未读取或输出 .env、密钥、密码、JWT Secret、API Key、证书私钥；未读取模型权重。

### 5.4 结论

构建输入与 PHASE 22/23 基线一致，未发现漂移；阻塞原因是环境准入，不是项目文件问题。本阶段未修改 Dockerfile、.dockerignore、requirements、compose 或任何既有文件。

## 6. 构建执行情况

### 6.1 未执行构建

- 未执行 docker build；未执行 docker pull；未推送或保存镜像。
- 计划命令（本阶段未运行，供后续获准环境使用）：
  docker build --platform linux/amd64 --progress=plain -t aihealth-rag:p24 -f rag/Dockerfile rag
- 无构建开始时间、无构建结束时间、无退出码、无构建日志、无 apt/pip 安装结果。
- 预期依赖下载与 apt 结果只能引用 PHASE 22 的历史证据，不得表述为本阶段结果。

### 6.2 镜像标签与已有镜像保护

- 构建前检查 docker images（只读）：aihealth-web:p21（77ca54ab0b53，78 MB）、aihealth-api:p21（ba47a304d958，60.8 MB）、aihealth-web:p20（931aa5d29903，75.8 MB）。
- 不存在任何 aihealth-rag 标签，aihealth-rag:p24 不存在；无标签冲突，未删除或覆盖任何镜像。
- 未执行任何 prune 或清理操作。

### 6.3 构建上下文大小

- 本阶段未构建，未测量当前构建上下文大小。
- 历史记录：PHASE 22 记录当时构建上下文为 410.62 kB。
- 模型与索引位于 rag/data/ 且被 .dockerignore 排除（静态事实），因此不会进入上下文。

### 6.4 依赖下载

- 本阶段未下载任何依赖或基础镜像，未更换 pip index，未修改 apt 源，未设置代理，未修改 DNS/防火墙/路由。
- 未做新的 PyPI 探测；沿用 PHASE 22 已记录的低吞吐证据（约 23 KB/s）。

## 7. 镜像静态验收（未执行，全部 NOT VERIFIED）

| 验收项（PHASE 24 第 8 节） | 状态 | 原因 |
| --- | --- | --- |
| 镜像名称 aihealth-rag:p24 | NOT VERIFIED | 镜像未构建 |
| 镜像 ID / RepoDigest | NOT VERIFIED | 镜像未构建 |
| OS / Architecture = linux/amd64 | NOT VERIFIED | 镜像未构建 |
| 镜像大小 / 创建时间 / 基础镜像来源 | NOT VERIFIED | 镜像未构建 |
| Python 为 3.12 系列 | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 python:3.12-slim |
| libgomp1 存在 | NOT VERIFIED | 无镜像；仅 Dockerfile 静态安装声明 |
| requirements 全部安装成功 | NOT VERIFIED | 无镜像；无本阶段构建日志 |
| 默认用户非 root、UID 10001 | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 USER appuser |
| 启动命令、工作目录、端口 18082 | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 |
| 无 .env/密钥/证书私钥 | NOT VERIFIED | 无镜像可检查；.dockerignore 静态排除 .env/.env.* |
| 无模型 / FAISS / BM25 索引 | NOT VERIFIED | 无镜像可检查；.dockerignore 静态排除 data/ |
| 无测试数据 / 缓存 / 无关开发文件 | NOT VERIFIED | 无镜像可检查；.dockerignore 静态排除 tests/、缓存目录 |

- 本阶段未使用 docker run，未在容器内执行任何命令；上述静态声明不构成运行验证。
- 将上述项目留给 PHASE 25 获得镜像后进行（仍需单独授权）。

## 8. 操作边界证明

### 8.1 本阶段修改的文件

| 文件 | 操作 | 说明 |
| --- | --- | --- |
| docs/phase24-rag-docker-image-build-report-2026-11-27.md | 新增 | 本报告，唯一新增文件 |

- 既有项目文件修改数：0。Dockerfile、.dockerignore、requirements.txt、compose、RAG 代码、Go 代码、前端、索引、模型、migration 均未修改。

### 8.2 未执行的操作（逐项确认）

- 未执行 docker build、docker run、docker pull、docker compose up/down/run、docker system/image/builder prune。
- 未启动任何项目容器或服务（RAG、Go API、Web、MySQL、Redis 均未启动）。
- 未执行 SQL、Migration、AutoMigrate、Seed；未访问 MySQL 或 Redis。
- 未调用真实 DeepSeek API；未下载模型；未重建 FAISS/BM25 或任何索引；未修改 rag/data/models 或 rag/data/indexes。
- 未修改网络、DNS、代理、防火墙、系统权限或 Docker Desktop 配置；未更换依赖源。
- 未执行任何 Git 写操作（add/commit/reset/restore/clean/stash/worktree 等均未执行）。
- 未删除或清理任何镜像、容器、卷、网络、构建缓存或 dirty/untracked 文件。
- 未读取或执行 backend/.tmp 中冻结的历史 AI harness；未读取 .env 或任何密钥、密码、证书私钥。
- 未重新调查冻结的 R-12 provenance。

### 8.3 Git 前后状态

| 项目 | 写报告前（基线） | 写报告后（实测） |
| --- | --- | --- |
| 分支 | main | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 | ef7859d655683f63aad939193440bad2ac6e6aa4（未变） |
| git status --porcelain | 228 项（60 modified + 168 untracked） | 229 项（60 modified + 169 untracked）；-uall 7,113 项（60 + 7,053）；唯一新增为本报告 |
| docs/phase24 报告是否存在 | 否 | 是（唯一新增） |

- 工作区在本阶段之前已高度 dirty（PHASE 22/23 记录一致），本阶段未清理、未回滚、未触碰任何既有改动。
- 唯一新增文件为本报告；其余 modified/untracked 均为既有状态。

## 9. 未完成事项与阻塞

### 9.1 阻塞分类

- 本阶段阻塞属于环境阻塞（Linux 构建环境准入未通过），不是依赖下载本阶段复现阻塞、不是权限错误、不是 Dockerfile 或 Python 代码错误、不是真实构建实现错误（未执行构建，无法也不得据此判定 FAIL）。

### 9.2 缺少的具体前置条件

1. 一个可信、网络稳定、可访问官方 Debian/PyPI 源的 Linux/amd64 Docker 构建环境（PHASE 23 方案 B），并且用户已明确授权 DSH 访问该环境。
2. 该环境的合法访问方式：已配置的 docker context 或 SSH 端点、凭据获取方式（不得写入仓库或日志）、构建产物取回方式（registry 推送或 docker save 等）。
3. 若用户不提供新环境，则需明确选择并授权替代方案：
   - 方案 A：显式授权在本机 Docker Desktop 做一次有界构建尝试，接受可能数小时并可能失败，明确等待窗口与停止条件（PHASE 23 已指出该环境低吞吐、不推荐；PHASE 24 第 4.2 节默认禁止退回该环境）。
   - 方案 C：显式批准在可信环境预取依赖缓存后离线构建，并对缓存来源、完整性与供应链风险做审查。
   - 第三方 Python 包镜像/代理：只有在用户明确批准供应链风险后才可考虑（PHASE 23 已冻结该前提）。

### 9.3 需要用户做的决定

请用户明确选择并提供对应授权与信息，然后重新授权 PHASE 25；未获授权前不执行任何构建。

## 10. PHASE 25 前置条件建议

1. **构建环境**：提供并授权可信 Linux/amd64 Docker 构建环境；核验 Docker Client/Server、buildx、磁盘空间与官方源可达性；确认网络吞吐足以在合理窗口内完成依赖下载。
2. **授权范围**：只授权构建 aihealth-rag:p25（linux/amd64）与镜像静态验收；不授权容器启动、不授权数据库/Redis/DeepSeek 访问、不授权索引重建。
3. **标签与镜像保护**：构建前确认 aihealth-rag:p25 不存在；不删除、不覆盖其他标签；不 prune。
4. **构建输入复核**：再次核验 Dockerfile/.dockerignore/requirements 是否仍与 PHASE 22/23 基线一致（本报告 5.1 哈希可作基线）。
5. **有界等待与停止条件**：明确构建超时与停滞判定（例如日志长时间无进展即停），保留日志与缓存，不做清理。
6. **静态验收清单**：按 PHASE 24 第 8 节逐项核验镜像 ID、digest、平台、Python 3.12、libgomp1、依赖、非 root、端口、模型/索引/敏感文件排除；必须启动容器才能验证的项目标记 NOT VERIFIED，留待运行时阶段。
7. **依赖关系**：PHASE 25（镜像构建与静态验收）→ PHASE 26（索引兼容性修复与运行时验收）必须分别授权；PHASE 24 的 BLOCKED 不代表 RAG 已可用，PHASE 16 relevance gate 仍独立 BLOCKED。

## 附录 A 本阶段只读命令与检查清单

- docker context ls / docker context show
- docker version / docker info / docker buildx version / docker buildx ls
- docker images / docker ps -a
- docker system df（PHASE 23 已记录，本阶段未重复）
- wsl -l -v
- Get-FileHash -Algorithm SHA256（4 个构建输入文件）、Get-Item（大小）
- git rev-parse HEAD / git rev-parse --abbrev-ref HEAD / git status --porcelain / git status --porcelain -uall
- Test-Path（报告是否已存在）

未执行：docker build、docker pull、docker run、docker compose、docker prune、任何写操作。

## 附录 B 报告与证据说明

- 本报告是 PHASE 24 唯一交付物；报告创建后不再修改项目既有文件。
- 历史证据来源：PHASE 21/22/23 报告（docs/ 下对应文件）与本阶段只读命令输出。
- 本阶段所有结论均为静态或环境可见状态；镜像是否存在、能否运行、索引能否加载、检索能否成功均未验证。
- PHASE 16 relevance gate 状态不变：仍为 BLOCKED；BM25 缺失与 relevance gate 是两个独立问题，本阶段未解决其中任何一个。
