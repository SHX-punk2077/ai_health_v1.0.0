# PHASE 22 — RAG Docker 镜像构建报告

- 日期：2026-11-27
- 阶段：PHASE 22 — RAG Docker 镜像构建完成
- 执行者：DSH
- 项目：D:\GoLand_workspace\Projects\ai_health
- 结论：**BLOCKED**（环境依赖下载吞吐不足；未生成 `aihealth-rag:p22`）

## 1. 阶段结论

本阶段按 PHASE 22 的只读检查、有限构建调整和有限构建规则执行，但未取得 RAG 镜像。

- Docker Engine 可访问，构建被 Docker 接受并实际进入 `pip install` 阶段。
- PHASE 21 构建缓存中的 apt 层被复用，本阶段构建未重新访问 Debian apt；apt 层日志为 `#6 DONE 438.9s`。
- pip 阶段在 100.3s 时停在 `jieba-0.42.1.tar.gz (19.2 MB)` 下载；从 21:36:12 到 21:52:05（约 15m54s）日志没有新增行，也没有 ReadTimeout、ConnectionError 或 pip 错误。
- 宿主对同一 PyPI 文件的只读 range 探测为 703,611 B / 30s，约 23,448 B/s；19.2MB 单文件理论下载时间约 14 分钟。结合 apt 日志的 23.2kB/s，判断为依赖源可达但吞吐低，而不是 Dockerfile 语法、Go/Python 编译或 Docker 权限错误。
- 按有界构建规则停止了 p22 构建客户端；`docker image inspect aihealth-rag:p22` 返回 `No such image`。
- **本阶段没有修改任何既有项目源码、配置、测试或部署文件；仅新增本报告**；未运行容器、Compose、Migration、MySQL、Redis、DeepSeek、模型或索引重建。

**重要历史纠正：** PHASE 21 报告所称“RAG 构建停在 apt Get:4、没有 pip 阶段、日志 34 行”与实际日志不一致。实际 PHASE 21 日志显示 apt 已完成并进入 pip，且 PHASE 21 的构建进程在本阶段开始时仍在运行。详见第 3 节。

## 2. 执行环境及 Docker Engine 状态

| 项目 | 实测值 | 状态 |
|---|---|---|
| 执行环境 | Windows + DSH，cwd `D:\GoLand_workspace\Projects\ai_health` | VERIFIED |
| Docker Client | 29.3.1，API 1.54，windows/amd64 | VERIFIED |
| Docker Server | Docker Desktop 4.67.0，Engine 29.3.1，linux/amd64 | VERIFIED |
| Docker context | `desktop-linux` | VERIFIED |
| Engine 响应 | `docker version`、`docker info`、`docker image inspect` 均成功 | VERIFIED |
| 基础镜像 | `python:3.12-slim`，`sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b`，linux/amd64，Python 3.12.16 | VERIFIED |
| RAG 目标镜像 | `aihealth-rag:p22` 不存在 | BLOCKED |
| 构建时间 | 2026-11-27 21:36:11 启动；21:52 左右有界停止 | VERIFIED |

本阶段未执行 `docker run`，未创建项目容器，未执行 `docker compose up/run`。既有容器、镜像、卷、网络未被删除或清理。

## 3. PHASE 21 阻塞证据复核

### 3.1 报告说法与实际日志

| 来源 | PHASE 21 报告说法 | 实际文件 | 差异 |
|---|---|---|---|
| PHASE 21 报告 §15 第 215 行 | 构建在 apt 阶段停滞，没有 pip 阶段 | `C:\Users\32951\AppData\Local\Temp\p21probe\rag-build-final.log` 显示 `#6 DONE 438.9s`，随后 `#10 [6/8] RUN pip install`，最后到 `jieba-0.42.1.tar.gz (19.2 MB)` | 不成立 |
| PHASE 21 报告 §17 第 239 行 | `rag-build-final.log` 34 行，停在 Get:4 | 该文件 6,698 字节，最后写入 21:31:14；内容包含 apt 完成和 pip 下载，不是 34 行/Get:4 | 不成立 |
| PHASE 21 报告 §20 第 295、297 行 | apt Get:4 停滞；RAG Python 依赖未到 pip 阶段 | 实际已到 pip；apt 已成功 | 不成立 |

实际日志中的关键行：

- `#6 [2/8] RUN apt-get ...`，最终 `#6 DONE 438.9s`；
- `#10 [6/8] RUN pip install --no-cache-dir -r requirements.txt`；
- `#10 99.93 Collecting jieba==0.42.1`；
- `#10 100.3 Downloading jieba-0.42.1.tar.gz (19.2 MB)`。

### 3.2 未终止的 PHASE 21 构建进程

本阶段开始时发现 PHASE 21 的构建进程仍在运行：

- `cmd.exe` PID 19412：`C:\Users\32951\AppData\Local\Temp\p21probe\build-rag.cmd`；
- `docker.exe` PID 2924：`docker build ... -t aihealth-rag:p21 -f rag/Dockerfile rag`；
- 相关 `docker-buildx.exe` PID 10596、12240、17448。

该进程在 PHASE 21 报告交付后仍存在，说明“已终止构建”的历史记录至少不完整。PHASE 22 在记录进程参数后停止了这些 p21 构建客户端；未删除镜像、容器、卷、网络或构建缓存。`aihealth-rag:p21` 仍不存在。

### 3.3 复核结论

PHASE 21 的阻塞原因不能继续表述为“apt 下载停滞且未进入 pip”。可验证的事实是：apt 下载很慢但已完成，pip 已开始并在 jieba 大包下载处长时间无日志更新。PHASE 22 因此重新执行了有限的 p22 构建，而不是重试 PHASE 21 的原命令。

## 4. 本阶段检查范围

只读检查：

- `rag/Dockerfile`、`rag/.dockerignore`、`rag/requirements.txt`；
- 基础镜像 `python:3.12-slim` 的 ID、平台、Python 版本和配置；
- 已有镜像清单、目标镜像是否已存在；
- Docker Engine、context、Docker build 日志；
- `rag/data/models`、`rag/data/indexes` 的目录/文件数量和总大小（未读取内容）；
- Git 分支、HEAD、`git status --short`、`git status --short -uall`；
- 宿主对 PyPI 文件的只读 range 探测（用于区分“无响应”与“低吞吐”）。

未读取 `.env`、密码、JWT Secret、API Key、证书私钥或模型/索引内容；未启动项目容器或业务服务。

## 5. 修改文件及原因

**本阶段未修改任何既有项目源码、配置、测试或部署文件；仅新增本报告。**

| 文件 | 修改前 | 修改后 | 说明 |
|---|---|---|---|
| `rag/Dockerfile` | 27 行，SHA-256 `76EA6FE12D3821F190B47E9497C43BA7D65ECE2BEB1232CDFEF4B5B14D83824E` | 未改 | 无需修改；现有 apt/pip 结构不是已证实的失败原因 |
| `rag/.dockerignore` | 20 行，SHA-256 `7C555967FFBBA87DF75B718B713CB73FF968A95B9095BD7E52C8D96459997858` | 未改 | `data/` 已排除，模型/索引不进上下文 |
| `rag/requirements.txt` | 14 行，SHA-256 `49F5477611D1406F5B36C729F8343CBD71BAC6EE922A4F9024450C01E94C25FE` | 未改 | 业务依赖版本未改变 |

本阶段只新增临时日志/探测文件（位于 `%TEMP%\p22probe`）和本报告；临时文件不属于项目源码。停止 p21/p22 构建客户端属于进程控制，不是镜像/容器/卷/缓存清理。

## 6. 实际构建命令和构建结果

命令：

```
docker build --platform linux/amd64 --progress=plain -t aihealth-rag:p22 -f rag/Dockerfile rag
```

- 启动时间：2026-11-27 21:36:11（Asia/Shanghai）。
- 构建日志：`C:\Users\32951\AppData\Local\Temp\p22probe\rag-p22-build.log`，6,698 字节，最后写入 21:36:12。
- 构建上下文：410.62kB。
- 阶段结果：apt 层复用 PHASE 21 构建缓存，`#4 DONE 438.9s`；进入 `#10 RUN pip install` 后停在 jieba 下载，无后续日志。
- 有界停止：21:52 左右停止构建客户端；批处理退出码记录为 `RC=-1`，这是终止构建客户端的结果，不是 Docker 编译错误码。
- 镜像结果：`docker image inspect aihealth-rag:p22` 输出 `[]` 和 `No such image: aihealth-rag:p22`。
- 没有 Docker daemon 错误、没有 Dockerfile 解析错误、没有源码编译错误。

因此：**构建被接受但未完成镜像；本阶段不能声称构建成功。**

## 7. apt 与 pip 依赖安装证据

### 7.1 apt

PHASE 21 日志（被 p22 复用其缓存层）：

```
#6 435.4 Fetched 10.1 MB in 7min 15s (23.2 kB/s)
#6 438.9 DONE 438.9s
```

p22 构建日志中该层为缓存命中，未重新访问 Debian apt。apt 没有报错；它是慢，不是本次 p22 构建的当前阻塞点。

### 7.2 pip

p22 日志：

```
#10 [6/8] RUN pip install --no-cache-dir -r requirements.txt
#10 22.66 Collecting fastapi==0.115.6
...
#10 100.3 Downloading jieba-0.42.1.tar.gz (19.2 MB)
```

- 从 21:36:12 到 21:52:05 没有新增日志行。
- 没有 `ReadTimeout`、`ConnectionError`、`ERROR`、`failed` 等文字。
- 宿主只读探测同一公开文件的尾部/前段：HTTP 206，30 秒收到 703,611 字节，约 23,448 B/s；19.2MB 单文件约需 14 分钟。
- 该吞吐量远低于正常构建所需；即使 jieba 完成，后续 numpy、onnxruntime、faiss-cpu 等 wheel 仍会继续消耗大量时间，无法在本次有界窗口内可靠完成。

**判定：** 当前证据支持“官方 PyPI 依赖下载吞吐不足”，不支持“Dockerfile 依赖命令错误”或“Docker Engine 权限错误”。未更换 pip index、代理或网络配置。

## 8. 镜像 ID、平台、大小和静态检查结果

| 项目 | 结果 | 状态 |
|---|---|---|
| `aihealth-rag:p22` | 不存在 | BLOCKED |
| 镜像 ID | 无 | NOT APPLICABLE |
| 平台 | 无镜像可核验 | NOT VERIFIED |
| 大小 | 无镜像可核验 | NOT VERIFIED |
| Python 版本 | 仅基础镜像为 3.12.16 | VERIFIED（基础镜像） |
| `libgomp1` 是否存在 | 构建未完成，无法核验镜像层 | NOT VERIFIED |
| requirements 是否安装成功 | 构建未完成 | NOT VERIFIED |
| 非 root 用户 | Dockerfile 静态为 `USER appuser`（uid 10001）；镜像未生成 | VERIFIED_STATIC / NOT VERIFIED（镜像） |
| 入口/端口 | Dockerfile 静态为 `uvicorn app.main:app --host 0.0.0.0 --port 18082` | VERIFIED_STATIC |
| 是否误带模型/索引 | 构建上下文 410.62kB，`data/` 被忽略；无镜像可最终核验 | VERIFIED_STATIC（上下文）/ NOT VERIFIED（镜像） |

基础镜像 `python:3.12-slim` 的 ID、平台和 Python 版本已核验；p22 镜像本身没有产生，因此不能给出镜像 ID、平台、大小或层内容结论。

## 9. 构建上下文大小

- Docker 日志：`transferring context: 410.62kB`。
- 全量 `rag` 目录：7,033 文件 / 1,638,554,320 B（约 1.64GB），主要来自 `rag/data`。
- `rag/data/models`：12 文件 / 1,224,891,422 B。
- `rag/data/indexes`：12 文件 / 124,566 B。
- `rag/.dockerignore` 包含 `data/`，因此模型和索引未进入本次构建上下文；这是静态/上下文证据，不代表镜像已完成。
- 未读取模型或索引内容；未修改、删除或重建它们。

## 10. Git HEAD 与工作区前后状态

阶段前（本报告写入前）：

- 分支：`main`
- HEAD：`ef7859d655683f63aad939193440bad2ac6e6aa4`
- `git status --short`：226 项 = 60 modified + 166 untracked
- `git status --short -uall`：7,110 项 = 60 modified + 7,050 untracked
- 目标报告：不存在（写入前 glob 无结果）

阶段后（本报告写入后）：

- 分支：`main`
- HEAD：`ef7859d655683f63aad939193440bad2ac6e6aa4`
- `git status --short`：227 项 = 60 modified + 167 untracked
- `git status --short -uall`：7111 项 = 60 modified + 7051 untracked
- 本阶段唯一新增的项目文件：本报告。
- 未执行 Git add/commit/reset/checkout/clean/stash/worktree；未覆盖或删除既有 dirty/untracked 文件。

## 11. 未完成事项及具体阻塞

未完成：

1. `aihealth-rag:p22` 镜像未生成。
2. RAG 容器未启动；`/health`、内部 token、RAG 实际检索均未验证。
3. Go API 与 RAG 的容器间集成未验证。
4. 完整 Compose 部署、MySQL、Redis、Migration、DeepSeek 未执行。
5. PHASE 21 已发现的 legacy BM25 索引缺失、PHASE 16 relevance gate 保持原 BLOCKED 状态，本阶段未处理。

具体阻塞：

- 官方 PyPI 依赖源在当前网络下吞吐约 23kB/s；19.2MB 的 jieba 文件在 15m54s 内未完成下载，构建无法在有界窗口内完成。
- 当前授权禁止更换 pip 源、设置代理、修改网络/防火墙/Docker Desktop，也禁止把依赖复制进项目或镜像来绕过网络；因此没有可在本阶段采用的替代下载通道。
- 这不是 Docker Engine 不可访问、Dockerfile 语法错误或源码编译失败；不能把 BLOCKED 写成项目代码构建 FAIL。
- 构建缓存和未完成层保留在 Docker 中，未执行 prune/clean；p21/p22 构建客户端已停止，未删除任何镜像、容器、卷、网络或目录。

## 12. PHASE 23 建议

1. 先解决依赖下载吞吐：在获得单独授权后，使用具备足够带宽的构建环境，或使用经明确批准的依赖缓存/镜像方案；不得未经授权改 pip 源、代理或网络配置。
2. 保持 `rag/requirements.txt` 的版本和当前 Dockerfile 语义；若需调整，只根据新的、可复现的构建证据做最小修改。
3. 为下一次构建设置明确的较长有界窗口，并在构建前后记录镜像是否存在；如果仍无法完成，应再次按环境阻塞停止，而不是无限重试。
4. 镜像成功后先做静态验收（ID、平台、Python、libgomp、pip 包、非 root、入口、无模型/索引/密钥），再另行授权 RAG 容器启动与健康检查。
5. 不得把镜像构建成功等同于 RAG 服务运行成功，也不得在本阶段自动进入 PHASE 23、Compose、Migration、MySQL、Redis 或 DeepSeek 验收。

---

**边界声明：** 本阶段只执行了只读检查、宿主只读 PyPI 探测、Docker build（未完成）和构建进程控制；未执行 `docker run`、`docker compose up/run`、Go 构建、Python 服务启动、数据库/Redis/DeepSeek 调用、Migration 或任何 Git 写操作。报告中的 VERIFIED / VERIFIED_STATIC / NOT VERIFIED / BLOCKED 按各项证据分别标注。
