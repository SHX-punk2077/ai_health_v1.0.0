# PHASE 25 — RAG Docker 镜像构建与静态验收报告（BLOCKED）

- 报告日期：2026-11-27
- 执行者：DSH（唯一执行通道；未使用 Codex、Codex CLI 或 Codex 子代理）
- 项目路径：D:/GoLand_workspace/Projects/ai_health
- 依据：PHASE 25 Prompt（本阶段唯一任务书）、AGENTS.md、docs/AI-CODE-MAP.md、docs/DSH-CONTEXT-READING-PROTOCOL.md、PHASE 21/22/23/24 报告
- 阶段判定：**BLOCKED（Linux 构建环境准入未通过；属环境阻塞，不是项目实现 FAIL）**

## 1. 阶段结论

- 本阶段首先执行 PHASE 25 第 4 节 Linux 构建环境准入检查（第一停止条件）。
- 本阶段 Prompt 没有提供任何具体 Linux 构建主机的身份、访问方式，也没有给出对本机 Docker Desktop 的明确使用批准。
- 当前唯一可访问的 Docker Engine 仍是 Windows 主机上的 Docker Desktop Linux 虚拟机（context = desktop-linux）。该环境是 PHASE 22 发生依赖下载阻塞的环境，PHASE 24 已判定其不满足 PHASE 23 方案 B；PHASE 25 第 4.2 节明确要求环境不满足时立即 BLOCKED，并禁止擅自切换回 Windows Docker Desktop 构建。
- 当前不存在远程 docker context、DOCKER_HOST/DOCKER_CONTEXT、已批准的 SSH 构建主机或其他可核验的 Linux 构建环境；本阶段未扫描局域网、未猜测 SSH 地址、未连接任何未知主机。
- 因此环境准入未通过：未执行 docker build、未拉取基础镜像、未生成 aihealth-rag:p25、未执行镜像静态验收、未执行依赖轻量化审查（按第 4 节在准入失败后停止执行）。

### 1.1 状态矩阵（严格区分已完成、未完成、NOT VERIFIED、BLOCKED）

| 项目 | 状态 | 说明 |
| --- | --- | --- |
| Linux 构建环境准入 | BLOCKED | 无本阶段已批准、已配置的可信 Linux/amd64 构建主机；唯一引擎为 Docker Desktop，第 4.2 节禁止擅自切换回 |
| 构建输入核验 | 已完成（只读补充） | 4 个输入文件哈希与 PHASE 24 基线一致，未发现漂移 |
| 依赖轻量化审查 | 未执行 | 按第 4 节准入失败后停止；未修改 requirements |
| RAG 镜像构建 | 未执行 | 无 docker build、无日志、无退出码、无镜像 |
| 镜像静态验收 | NOT VERIFIED | 镜像不存在 |
| 镜像轻量化评价 | NOT VERIFIED | 无镜像可评价 |
| RAG 容器启动 | 未执行 | 阶段禁止，属 PHASE 26 |
| RAG 健康检查 | 未执行 | 阶段禁止，属 PHASE 26 |
| Hybrid 索引加载与检索 | 未执行 | 阶段禁止，属 PHASE 26 |
| Go API 与 RAG 运行时集成 | 未验证 | 阶段禁止，属 PHASE 26 |

> 本报告不虚构任何构建记录。未执行的构建、未生成的镜像、未完成的静态验收均如实标记。

## 2. Linux 构建环境准入证据（PHASE 25 第 4 节）

### 2.1 当前可见的 Docker 环境

| 检查项 | 实测结果 |
| --- | --- |
| docker context ls | 仅两个本地 context：default（npipe:////./pipe/docker_engine，Current DOCKER_HOST based configuration）、desktop-linux（npipe:////./pipe/dockerDesktopLinuxEngine，Docker Desktop） |
| docker context show | desktop-linux |
| DOCKER_HOST / DOCKER_CONTEXT | 均未设置；环境变量中无 DOCKER/BUILD/LINUX/SSH/REMOTE/HOST/PHASE 相关配置 |
| Docker Client | 29.3.1，API 1.54，OS/Arch = windows/amd64，Context = desktop-linux |
| Docker Server | Docker Desktop 4.67.0 (222858)，Engine 29.3.1，API 1.54，OS/Arch = linux/amd64，Experimental = false |
| Docker Engine 身份 | docker info Name=docker-desktop，OSType=linux，Arch=x86_64，CPUs=12，MemTotal=8,247,267,328 B，Root=/var/lib/docker，Driver=overlayfs |
| containerd / runc | v2.2.1 / 1.3.4 |
| buildx / BuildKit | buildx v0.32.1-desktop.1；builders default 与 desktop-linux* 均 running；BuildKit v0.28.1；platforms linux/amd64 (+4) |
| WSL2 发行版 | Ubuntu-24.04（Running，v2）、docker-desktop（Running，v2）——均为本机 WSL 虚拟机，未在其中执行 docker，也不构成已批准的构建主机 |
| 可用磁盘空间 | D 盘 Used = 166,424,662,016 B，Free = 640,543,694,848 B（约 596.6 GiB） |
| Docker 资源现状 | docker system df：Images 10 个共 9.919 GB（active 2）；Containers 1 个（已退出旧容器）；Local Volumes 24 个 562.2 MB；Build Cache 144 条 5.496 GB（reclaimable 2.894 GB）；本阶段未执行任何 prune/清理 |
| 现有 aihealth 镜像 | aihealth-web:p21（77ca54ab0b53，78 MB）、aihealth-api:p21（ba47a304d958，60.8 MB）、aihealth-web:p20（931aa5d29903，75.8 MB）；不存在任何 aihealth-rag 镜像标签，aihealth-rag:p25 不存在 |

### 2.2 PHASE 25 第 4.1 节准入条件逐项判定

| 准入条件 | 判定 | 证据/原因 |
| --- | --- | --- |
| 1. 可信的 Linux/amd64 环境 | 不满足 | 唯一引擎是 Windows 主机上的 Docker Desktop 虚拟机；不是用户为本阶段提供/批准的可信 Linux 构建主机 |
| 2. Docker Engine 可访问 | 满足（但非获批环境） | 本地命名管道可访问，无权限错误 |
| 3. Docker BuildKit/buildx 可用 | 满足 | buildx 0.32.1-desktop.1，BuildKit v0.28.1，linux/amd64 可用 |
| 4. 网络稳定访问官方 Debian/PyPI 源 | 未评估 | 无获批 Linux 候选主机可评估；Docker Desktop 环境历史证据为 PHASE 22 实测约 23,448 B/s，属低吞吐 |
| 5. 足够磁盘空间 | 满足 | D 盘可用约 596.6 GiB |
| 6. 合法、明确授权的访问方式 | 不满足 | 本阶段 Prompt 未提供任何构建主机、docker context、SSH 端点或访问凭据 |
| 7. 用户已明确批准 DSH 使用该环境 | 不满足 | 无任何明确的批准语句或环境标识；PHASE 24 已判定 Docker Desktop 不属方案 B |
| 8. 构建产物具备明确保存或取回方式 | 未确定 | 无获批环境；若使用本地 Docker Desktop 则镜像保存在本地，但该路径未获本阶段授权 |
| 结论 | **BLOCKED** | 第 4 节第一停止条件成立，停止执行 |

### 2.3 为什么没有自动退回 Windows Docker Desktop

- PHASE 25 第 4 节环境准入失败处理明确列出禁止事项，包括“擅自切换回 Windows Docker Desktop 构建”。
- PHASE 23 已判定当前 Windows Docker Desktop 为低吞吐环境（PHASE 22 实测：jieba-0.42.1.tar.gz 19.2 MB 约 15 分 54 秒无日志更新；宿主 PyPI 只读探测约 23,448 B/s），并建议不要在合理时间内重复尝试。
- PHASE 25 第 4.1 节要求“网络能够稳定访问官方 Debian/PyPI 依赖源”，Docker Desktop 的历史实测不满足该条件。
- 因此本阶段只提交 BLOCKED 准入报告和缺失条件，不执行任何构建，不切换方案 C/D，不更换依赖源。

## 3. 构建输入哈希（PHASE 25 第 5 节，只读补充）

说明：环境准入未通过后，按第 4 节“只提交准入报告和缺失条件，停止执行”，未进入第 5 节的完整核验流程。为证明阻塞只来自环境、项目输入没有漂移，补充了只读哈希核对；未读取 .env 或任何敏感内容，未修改任何文件。

| 文件 | 大小 | 当前 SHA-256 | 与 PHASE 24 基线比较 |
| --- | --- | --- | --- |
| rag/Dockerfile | 1,229 B | 76ea6fe12d3821f190b47e9497c43ba7d65ece2beb1232cdfef4b5b14d83824e | 一致 |
| rag/.dockerignore | 330 B | 7c555967ffbba87df75b718b713cb73ff968a95b9095bd7e52c8d96459997858 | 一致 |
| rag/requirements.txt | 328 B | 49f5477611d1406f5b36c729f8343cbd71bac6ee922a4f9024450c01e94c25fe | 一致 |
| deploy/docker-compose.yml | 4,517 B | 0981e03dbe74ff74776f922cf9258cf51960d896a190fe38fc395fb38af91b7d | 一致 |

- Dockerfile 静态事实（只读，未修改）：python:3.12-slim；libgomp1；appuser UID/GID 10001；/app；pip install --no-cache-dir -r requirements.txt；端口 18082；无 index-url、无 hash 校验、无 cache mount。
- .dockerignore 继续排除 data/（含 models/ 与 indexes/）、缓存目录、tests/、eval/、.env、.env.* 等；模型与索引不会进入构建上下文（静态判断）。
- requirements.txt 仍为 11 个精确 pin 的直接依赖，未修改版本。
- 未发现构建输入漂移。

## 4. 依赖轻量化审查结果（PHASE 25 第 6 节）

- 状态：未执行。原因：环境准入失败按第 4 节立即停止，未进入第 6 节。
- 未修改 requirements.txt、未升级/降级任何依赖、未删除任何依赖、未更换依赖源。
- 后续若用户提供获批环境并重新授权 PHASE 25，可在构建前完成以下只读审查（不改变业务语义）：
  - 逐项核对 11 个直接依赖在 rag/app 中的实际引用位置；
  - 检查是否存在重复/不必要的直接依赖或开发依赖；
  - 检查 onnxruntime、fastembed、faiss-cpu 的 linux/amd64 wheel 兼容性；
  - 检查是否存在构建期不必要的模型下载行为（fastembed 懒加载相关代码）；
  - 任何轻量化修改都必须单独形成证据与最小变更方案，不得为通过构建降低安全性。

## 5. 实际构建执行记录

- 未执行 docker build。
- 未执行 docker pull；未拉取或更新任何基础镜像。
- 计划命令（本阶段未运行）：
  docker build --platform linux/amd64 --progress=plain -t aihealth-rag:p25 -f rag/Dockerfile rag
- 构建开始时间：N/A（未开始）。
- 构建结束时间：N/A（未开始）。
- 构建日志路径：N/A（无日志）。
- 构建退出码：N/A（未执行）。
- 每个主要构建阶段结果：N/A（未执行）。
- 依赖下载及安装情况：N/A（未执行）。
- 最终镜像 ID、Digest、平台、大小：N/A（aihealth-rag:p25 不存在，镜像未生成）。
- 未覆盖、未删除任何已有镜像，未执行 prune。

## 6. 镜像静态验收矩阵（PHASE 25 第 8 节）

镜像 aihealth-rag:p25 不存在，以下项目全部 NOT VERIFIED：

| 验收项 | 要求 | 状态 | 原因 |
| --- | --- | --- | --- |
| 镜像标签 | aihealth-rag:p25 | NOT VERIFIED | 镜像未构建 |
| 镜像 ID | 有明确记录 | NOT VERIFIED | 无镜像 |
| RepoDigest | 有则记录 | NOT VERIFIED | 无镜像 |
| OS | linux | NOT VERIFIED | 无镜像 |
| Architecture | amd64 | NOT VERIFIED | 无镜像 |
| Python | 3.12 系列 | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 |
| libgomp1 | 已安装 | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 |
| requirements | 全部安装成功 | NOT VERIFIED | 无构建日志、无镜像 |
| 默认用户 | 非 root | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 |
| UID/GID | 10001 | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 |
| 工作目录 | /app | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 |
| 服务端口 | 18082 | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 |
| 启动命令 | uvicorn app.main:app | NOT VERIFIED | 无镜像；仅 Dockerfile 静态声明 |
| 敏感文件 | 不含密钥和 .env | NOT VERIFIED | 无镜像可检查；.dockerignore 静态排除 .env/.env.* |
| 模型权重 | 不包含 | NOT VERIFIED | 无镜像可检查；.dockerignore 静态排除 data/ |
| FAISS/BM25 索引 | 不包含 | NOT VERIFIED | 无镜像可检查；.dockerignore 静态排除 data/ |
| 测试数据 | 不包含 | NOT VERIFIED | 无镜像可检查；.dockerignore 静态排除 tests/ |
| 无关开发文件 | 不包含 | NOT VERIFIED | 无镜像可检查；.dockerignore 静态排除缓存等 |

- 本阶段未执行 docker run，未做任何镜像内部检查。

## 7. 镜像轻量化评价

- 状态：NOT VERIFIED（无镜像，无法记录最终镜像大小、基础镜像实际大小、依赖体积影响、重复依赖、可优化层）。
- 静态参考（不得视为验收结论）：本机已有 python:3.12-slim 镜像 191083cdf6c7，大小 179 MB；requirements 中 onnxruntime、fastembed、faiss-cpu、numpy 等为体积较大的主要依赖。
- 模型与索引是否被正确排除：仅能从 .dockerignore 静态确认 data/ 被排除，需在真实构建后以镜像内文件清单验证。
- 未为了轻量化修改任何文件。

## 8. 本阶段修改文件清单

| 文件 | 操作 | 说明 |
| --- | --- | --- |
| docs/phase25-rag-docker-image-build-report-2026-11-27.md | 新增 | 本报告，唯一新增文件 |

- 既有项目文件修改数：0。
- 未修改 Dockerfile、.dockerignore、requirements.txt、compose、RAG 代码、Go 代码、前端、索引、模型、migration。

## 9. 未执行操作清单（PHASE 25 第 9 节边界）

- 未执行 docker build、docker pull、docker run。
- 未执行 docker compose up/down/run。
- 未启动 Go API、Web、MySQL、Redis、RAG 或任何项目容器。
- 未执行 Migration、SQL、AutoMigrate、Seed；未访问业务数据库或 Redis。
- 未调用真实 DeepSeek API。
- 未下载或重建模型权重；未重建 FAISS/BM25 索引；未修改 rag/data/models 或 rag/data/indexes。
- 未修改 Go API、前端业务代码、数据库设计、Docker Compose 服务拓扑。
- 未新增独立 AI 服务或其他基础设施。
- 未执行 Git 写操作（add/commit/reset/restore/clean/stash 等）。
- 未清理任何容器、镜像、卷、网络或构建缓存；未执行 prune。
- 未修改网络、DNS、代理、防火墙、SSH 或系统权限；未更换依赖源；未采用第三方 Python 镜像源。
- 未处理与本阶段无关的历史问题；PHASE 16 relevance gate 仍独立 BLOCKED。

## 10. Git 前后状态

| 项目 | 写报告前（基线） | 写报告后（实测） |
| --- | --- | --- |
| 分支 | main | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 | ef7859d655683f63aad939193440bad2ac6e6aa4（未变） |
| git status --porcelain | 229 项（60 modified + 169 untracked） | 230 项（60 modified + 170 untracked）；-uall 7114 项；唯一新增为本报告 |
| git status --porcelain -uall | 7,113 项 | 7,114 项（60 modified + 7,054 untracked；唯一新增为本报告） |
| docs/phase25 报告是否存在 | 否 | 是（唯一新增） |

- 工作区在本阶段之前已高度 dirty（包含 PHASE 24 报告作为 untracked 新增文件）；本阶段未清理、未回滚、未触碰任何既有改动。
- 本阶段唯一新增文件为本报告。

## 11. 遗留问题与阻塞

1. **环境阻塞（P0）**：缺少用户已明确批准的、网络稳定的可信 Linux/amd64 Docker 构建主机及其访问方式。这是本阶段唯一阻断项。
2. **无 RAG 镜像**：aihealth-rag:p25 未生成；PHASE 26 的运行时验收没有可用的 RAG 镜像基础。
3. **PHASE 16 relevance gate**：仍为 BLOCKED，与本阶段无关，本阶段未解决也不能声称解决。
4. **PHASE 23 索引兼容性风险**：默认索引根 rag/data/indexes/public/1..4 为 legacy vector、缺 bm25.index，Go 生产链路使用 hybrid；该问题留给 PHASE 26（需单独授权），本阶段未触碰。
5. **镜像轻量化/依赖审查**：未执行，留待获得镜像构建授权后。
6. **无法验证项**：无镜像，因此所有镜像内部属性均为 NOT VERIFIED；网络稳定性和官方源可达性未在获批 Linux 主机上评估。

## 12. 缺失条件与所需用户决定

请用户在重新授权 PHASE 25 前提供或明确以下内容：

1. 构建环境标识与访问方式：可信 Linux/amd64 Docker 主机的 docker context 或 SSH 端点、端口、凭据获取方式（不得写入仓库或报告）。
2. 明确批准语句：用户明确批准 DSH 在该环境执行 RAG 镜像构建与静态验收。
3. 产物保存/取回方式：registry 推送、docker save 或本地镜像保留策略。
4. 构建等待窗口与停止条件：例如最大等待时长、日志停滞判定阈值。
5. 网络确认：该环境可稳定访问官方 Debian/PyPI 源（或按方案 C 提供缓存并单独批准）。

可选路径：

- **路径 A（推荐，符合 PHASE 25 方案 B）**：提供上述可信 Linux 构建主机与授权，PHASE 25 重跑时执行原计划构建命令。
- **路径 B（需用户明确书面变更授权）**：明确授权在 PHASE 22 的 Windows Docker Desktop 环境做一次有界构建尝试（需接受低吞吐、可能数小时、可能失败），并给出最长等待窗口；该路径偏离 PHASE 25 第 4.2 节默认禁止项，必须由用户显式批准。
- **路径 C（需用户明确批准）**：批准 PHASE 23 方案 C（可信环境预取依赖缓存后离线构建），并先审查缓存来源、完整性与供应链风险。
- 第三方 Python 包镜像/代理：仍需用户单独明确批准，本阶段未采用。

## 13. PHASE 26 前置条件

PHASE 26（RAG 容器启动、健康检查、Hybrid 索引兼容性修复、FAISS/BM25 验证、实际检索验证、Go API 与 RAG 运行时集成）在本阶段 BLOCKED 后尚不具备启动条件：

1. 必须先获得通过的 PHASE 25 构建环境授权并成功生成 aihealth-rag:p25；
2. 镜像静态验收通过（或明确列出 CONDITIONAL PASS 的缺口）；
3. PHASE 26 本身需单独授权，且不得在本阶段提前执行；
4. 索引兼容性修复与 PHASE 16 relevance gate 仍需分别独立处理，不得混为一谈。

## 附录 A 本阶段只读检查与证据

- docker context ls / docker context show / docker version / docker info / docker buildx ls / docker images / docker system df / docker ps -a。
- wsl -l -v。
- Get-FileHash -Algorithm SHA256（4 个构建输入文件）、Get-Item（大小）。
- git rev-parse HEAD / git rev-parse --abbrev-ref HEAD / git status --porcelain / git status --porcelain -uall。
- Test-Path（报告是否已存在）。

未执行：docker build、docker pull、docker run、docker compose、docker prune、任何写操作。

## 附录 B 状态区分声明

- 已完成：环境准入检查（结论 BLOCKED）、构建输入只读哈希核对、Git 前后状态记录、报告撰写。
- 未完成：镜像构建、静态验收、依赖审查、镜像轻量化评价。
- NOT VERIFIED：全部镜像内部属性（无镜像）。
- BLOCKED：环境准入（无获批可信 Linux/amd64 构建主机）。
- FAIL：未判定。本阶段未具备合格环境、未实际执行构建，不得将环境阻塞误判为项目实现错误。
- 本阶段未宣称已完成整个毕业设计的 Docker 部署验收；RAG 镜像未构建、RAG 未启动、未做任何实际检索。
