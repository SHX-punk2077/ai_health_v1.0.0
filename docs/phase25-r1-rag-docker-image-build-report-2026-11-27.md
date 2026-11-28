# PHASE25-R1 — RAG Docker 镜像构建恢复与静态验收报告

- 阶段：PHASE25-R1（RAG Docker 镜像构建恢复与静态验收）
- 阶段 Prompt：用户消息 m00320（PHASE25-R1，2026-11-27 提交）；本报告为该 Prompt 唯一交付物
- 执行者：DSH（root agent lead）
- 执行时间：2026-11-27 22:49:10 起（Asia/Shanghai），构建窗口 22:51:50–22:52:33
- 项目路径：D:\GoLand_workspace\Projects\ai_health
- 工作区基线：分支 main，HEAD ef7859d655683f63aad939193440bad2ac6e6aa4
- 阶段结论：**CONDITIONAL PASS**
- 报告性质：PHASE25-R1 快照。构建成功不代表 RAG 服务可用、混合索引兼容或 PHASE16 已通过。

## 1. 阶段结论

### 1.1 判定结果

**CONDITIONAL PASS**：`aihealth-rag:p25` 已在授权边界内构建成功，平台为 linux/amd64，全部锁定依赖正常安装，镜像静态检查已完成；但存在两项缺口（G1 构建卫生、G2 一项安全检查 NOT VERIFIED），故不能判定 PASS。

判定为 CONDITIONAL 而非 PASS 的原因：

1. G1：镜像 `/app/app/__pycache__/` 包含 12 个 `__pycache__` 目录与 40 个 `.pyc` 文件（52 个条目，宿主机源目录合计 231,367 B）。`rag/.dockerignore` 第 4–5 行声明 `__pycache__/`、`*.pyc`，但 Docker/BuildKit 的 .dockerignore 模式（无 `**` 时）只按根路径/父路径匹配，未排除嵌套目录下的开发缓存，导致字节码进入镜像。属构建卫生 P2 问题，非密钥/模型/索引泄漏。
2. G2：对镜像内 `.env` 类文件的程序化扫描被运行环境 CC Safety Net 拦截（Rule: secret.basename.env，“Do not retry … Do not attempt any workaround”），本阶段未重试、未绕过，故该子项标记 **NOT VERIFIED**。
3. 未执行任何运行时验证（docker run、容器健康检查、模型加载、RAG 检索）；本阶段本不授权，均标记 NOT VERIFIED。

### 1.2 PASS 条件逐项核对

| # | 条件（Prompt 第九节） | 结果 | 证据 |
|---|---|---|---|
| 1 | 成功生成 `aihealth-rag:p25` | 满足 | 镜像 ID `sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3`，见 §7 |
| 2 | 镜像平台为 linux/amd64 | 满足 | `inspect` Os=linux、Architecture=amd64；构建参数 `--platform linux/amd64` |
| 3 | 所有锁定依赖正常安装 | 满足 | pip 层 DONE 28.7s；`Successfully installed` 38 个包；11 个直接依赖与 requirements 精确 pin 一致，见 §8 |
| 4 | 镜像静态检查完成 | 部分满足 | 13 项检查已执行，G1 发现 `__pycache__` 未排除、G2 `.env` 扫描 NOT VERIFIED，见 §9 |
| 5 | 未发现未解释的密钥、模型或索引泄漏 | 满足 | 无私钥；3 个非 CA pem 均为 CA 证书包；无项目模型权重（仅 onnxruntime 包自带 3 个测试用 onnx）；INDEX_FILES=0；见 §9 |
| 6 | 构建过程和产物信息可复核 | 满足 | 构建命令、日志路径/行数、四层 digest、镜像元数据、rootfs 导出证据均记录，见 §5/§7/附录 A/B |
| 7 | 原有项目配置及依赖定义没有未经批准的修改 | 满足 | 4 个输入文件 SHA-256 构建前后完全一致；临时 Dockerfile 在仓库外；Git 工作区仅新增本报告，见 §6/§11/§12 |

### 1.3 关键事实摘要

- 镜像：`aihealth-rag:p25`，manifest list digest `sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3`；`docker images` 显示 658MB，`docker image inspect` Size=163,789,249 B，rootfs 导出 tar=469,546,496 B——三者是不同计量视图，见 §7.4。
- 构建耗时 43s（22:51:50.4386089 → 22:52:33.6662799，+08:00），其中 pip 层 28.7s、exporting 13.1s；apt 层全部命中 PHASE21/22 构建缓存（CACHED）。
- 依赖下载源为清华 PyPI 镜像（构建日志中 TUNA URL 出现 40 次，pypi.org 0 次）；未使用 Clash 代理；未关闭 SSL 校验、未使用 `trusted-host`、未使用其他第三方镜像。
- jieba 0.42.1（19.2 MB，sdist）在容器内由 pip 记录为 13.9 MB/s，7.711s 开始下载、9.092s 完成（约 1.381s）；wheel 构建 18.94–20.68s。对照 PHASE22：官方 PyPI 约 23 kB/s、19.2 MB 15m54s 无进度。
- 原始 `rag/Dockerfile`、`rag/requirements.txt`、`rag/.dockerignore`、`deploy/docker-compose.yml` 均未修改；唯一临时改动是仓库外 `%TEMP%\p25r1\Dockerfile.p25r1` 的 pip 索引行，见 §6。
- 未执行 `docker run`、`docker compose`、未启动 MySQL/Redis/Go API/Web/RAG、未连数据库/Redis、未调用 DeepSeek、未改索引/模型、未做 Git 写操作；镜像构建本身不构成运行时验证。

### 1.4 与 PHASE 24/25 的关系

PHASE24 与 PHASE25 均因“缺少用户明确批准的可信 Linux/amd64 构建环境”判定 BLOCKED（PHASE25 报告：`docs/phase25-rag-docker-image-build-report-2026-11-27.md`，18,281 B，SHA-256 `ae9e4c3301fb28777df2b7bcad9737a088b3bb10d327cb91502adbbd5a08deb7`）。本阶段（PHASE25-R1）Prompt 第二节显式授权：在现有 Windows Docker Desktop 的 Linux Engine 上进行一次有界构建，允许清华 PyPI 镜像，允许在验证可达后使用 Clash Verge HTTP 代理，且明确“不得将本次 Windows Docker Desktop 构建结果描述为可信 Linux 原生构建环境的等价证明”。本报告遵守该约束。

### 1.5 未解决问题（缺口清单）

| ID | 缺口 | 影响 | 后续处理要求 |
|---|---|---|---|
| G1 | 镜像包含 `app/app/__pycache__/` 与 `.pyc`（52 条目） | 构建卫生，镜像含开发缓存；不涉及密钥/模型/索引 | 后续授权阶段修正 `.dockerignore` 为 `**/__pycache__/`、`**/*.pyc` 或构建前清理工作区；本阶段未改 |
| G2 | `.env` 类文件程序化扫描被安全策略拦截 | 该子项 NOT VERIFIED，不能声称“镜像内无 .env” | 若需确认，由具备权限的环境执行；本阶段不得重试/绕过 |
| G3 | 未做运行时验证（启动、健康检查、模型加载、检索） | 仅静态构建验收，不能证明可运行 | 需单独授权 RAG 运行时验收阶段 |
| G4 | requirements 无 hash 校验；清华镜像内容一致性依赖镜像站与 PyPI 同步 | 供应链可复现性弱于 hash-locked 构建 | 记录风险；是否引入 hash 锁需单独决策 |
| G5 | 本构建运行在 Docker Desktop Linux VM | 不等价于可信 Linux 原生构建环境 | 若交付要求原生环境，需后续在批准的环境重建 |
| G6 | 索引/BM25 兼容、PHASE16 relevance gate 未涉及 | 本阶段范围外，状态不变 | 见 §14 |

## 2. Docker 环境与平台证据

### 2.1 主机与 Docker Desktop

| 项目 | 值 |
|---|---|
| 操作系统 | Windows（GoLand + PowerShell 环境） |
| Docker Desktop | 4.67.0 (222858) |
| Docker Client | 29.3.1，API 1.54，windows/amd64 |
| Docker Server | 29.3.1，API 1.54，linux/amd64（Docker Desktop Linux VM） |
| docker info | Name=docker-desktop；OSType=linux；Architecture=x86_64；NCPU=12；MemTotal=8,247,267,328 B；DockerRootDir=/var/lib/docker；Driver=overlayfs；DriverStatus=`[["driver-type","io.containerd.snapshotter.v1"]]`（containerd image store） |
| Docker contexts | `default`（npipe:////./pipe/docker_engine）与 `desktop-linux`（npipe:////./pipe/dockerDesktopLinuxEngine）；`docker context show` = desktop-linux；`DOCKER_HOST`、`DOCKER_CONTEXT` 未设置 |
| buildx | v0.32.1-desktop.1；BuildKit v0.28.1 |
| buildx 支持平台 | linux/amd64（及若干模拟平台，`buildx ls` 显示 linux/amd64 (+4)） |
| 磁盘 | D: Used=166,429,519,872 B；Free=640,538,836,992 B（约 596.6 GiB） |

结论：Docker Engine 可用；目标平台 linux/amd64 受支持；磁盘空间充足（构建前约 596.6 GiB 可用）。

### 2.2 构建前后的镜像基线

构建前（`docker images`，只读）：

| 镜像 | ID | 显示大小 |
|---|---|---|
| aihealth-web:p21 | 77ca54ab0b53 | 78MB |
| aihealth-api:p21 | ba47a304d958 | 60.8MB |
| aihealth-web:p20 | 931aa5d29903 | 75.8MB |
| python:3.12-slim | 191083cdf6c7 | 179MB |
| 其他既有镜像 | golang、node、alpine、playwright 等 | — |

构建前不存在任何 `aihealth-rag` 标签镜像。构建后新增且仅新增 `aihealth-rag:p25`（dd6ba397116f，658MB）；既有镜像均未删除、未修改（`docker image prune`/`rmi` 未执行）。

### 2.3 基础镜像

- 本地 `python:3.12-slim`：ID 191083cdf6c7，显示 179MB。
- 构建日志 `#5 [1/7] FROM docker.io/library/python:3.12-slim@sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b`（与 PHASE22 记录的基础镜像 digest 一致）。
- 镜像内 `PYTHON_VERSION=3.12.16`、`PYTHON_SHA256=b5796915dc45ff745cfb4e990a7e7c93d6f546328a102ce31448d69ebc37575c`、`LANG=C.UTF-8`。

## 3. 清华镜像与代理的实际使用情况

### 3.1 宿主机侧连通性探测（构建前，只读）

| 目标 | 直连 | 经 Clash Verge 代理 127.0.0.1:7897 |
|---|---|---|
| HTTPS pypi.tuna.tsinghua.edu.cn | curl.exe HTTP 200（6,683 B，total 0.133s），TLS 握手快 | HTTP 200（TLS 约 4.35s，明显更慢） |
| HTTPS pypi.org | SSL handshake timeout（.NET Invoke-WebRequest 与 curl 均失败） | HTTP 200（7,454 B） |
| http://pypi.tuna.tsinghua.edu.cn | — | HTTP 301（重定向到 https） |
| TCP 127.0.0.1:7897 | 通（Clash 进程：clash-verge PID 20664、verge-mihomo PID 18112） | — |

### 3.2 Docker Build 环境内探针（BuildKit 容器内，只读）

探针：`%TEMP%\p25r1` 临时上下文，`FROM python:3.12-slim`，`COPY probe.py`，`RUN python /probe.py`，使用 `docker buildx build --output type=cacheonly`（不产出镜像标签）。结果：

| 检查项 | 结果 |
|---|---|
| 代理环境变量 | `PROXY_ENV {}`（构建容器未注入代理变量） |
| DNS 解析 | pypi.tuna.tsinghua.edu.cn=101.6.15.130；pypi.org=151.101.64.223；host.docker.internal=192.168.65.254 |
| TCP host.docker.internal:7897 | 可连接（说明如需代理，须用 host.docker.internal 而非 127.0.0.1） |
| TCP 127.0.0.1:7897 | 拒绝（容器内 127.0.0.1 不是 Windows 宿主机，符合 Prompt 第三节第 3 条提醒） |
| TCP gateway.docker.internal:7897 | 不可达 |
| URL 清华 | HTTP 200（可直连） |
| URL pypi.org | handshake timeout（不可直连） |

### 3.3 实际决策与执行

- 因 BuildKit 容器内可直连清华镜像，本次构建 **未启用** Clash 代理：未设置 HTTP_PROXY/HTTPS_PROXY，未向构建传入代理参数，未修改 Clash/DNS/防火墙或 Docker Desktop 网络配置。
- pip 索引仅通过临时 Dockerfile 的 `-i https://pypi.tuna.tsinghua.edu.cn/simple` 指定；未使用 `trusted-host`、未关闭 SSL 校验（pip 正常校验证书，全程无 SSL 错误）。
- 构建日志中清华 URL 出现 40 次，`pypi.org` 出现 0 次；未使用其他第三方 Python 镜像或依赖下载服务。
- 清华镜像仅作为本次临时构建参数使用，未写入 `rag/Dockerfile`、requirements、compose 或任何仓库文件（见 §6、§11）。

### 3.4 供应链风险说明

- R1：清华 PyPI 镜像属第三方镜像站，其内容与官方 PyPI 的一致性依赖镜像同步机制与传输链路；本阶段未对下载文件做额外 hash 校验（requirements 本身无 hash 锁定）。
- R2：本次仅临时使用镜像站，未形成新的项目基础设施依赖；若后续阶段需要长期构建可复现性，应单独评估 hash 锁定或受控依赖缓存方案（PHASE23 报告已给出方案分级）。

## 4. 下载速度、耗时、异常及重试记录

### 4.1 整体耗时

| 阶段 | 耗时/结果 |
|---|---|
| 构建命令启动（BUILD_BEGIN） | 2026-11-27T22:51:50.4386089+08:00 |
| 构建结束（BUILD_END） | 2026-11-27T22:52:33.6662799+08:00 |
| 总耗时 | 43s（exit code 0） |
| FROM 基础镜像 | #5 DONE（本地已有 python:3.12-slim，未重新拉取） |
| apt（libgomp1 等） | #6/#7/#8/#9 全部 CACHED（复用 PHASE21/22 缓存，未重新下载） |
| pip install | #10 DONE 28.7s |
| import 冒烟检查 | #11 `python -c "import faiss, onnxruntime"` DONE 0.6s |
| COPY app | #12 DONE 0.1s |
| exporting layers | #13 DONE 13.1s |

构建日志：`C:\Users\32951\AppData\Local\Temp\p25r1\rag-p25r1-build.log`，17,523 B，162 行。

### 4.2 pip 下载速度（容器内实测，日志原文）

| 依赖 | 大小 | pip 记录速度 | 下载区间（层内相对时间 s） |
|---|---|---|---|
| numpy-2.5.5 wheel | 15.7 MB | 16.0 MB/s | 2.960→3.947 |
| onnxruntime-1.32.0 wheel | 27.8 MB | 14.6 MB/s | 4.092→5.996 |
| faiss_cpu-1.16.0 wheel | 19.5 MB | 13.9 MB/s | 6.249→7.649 |
| **jieba-0.42.1.tar.gz（sdist）** | **19.2 MB** | **13.9 MB/s** | **7.711→9.092（约 1.381s）** |
| tokenizers-0.23.3 wheel | 3.4 MB | 13.7 MB/s | 16.24→16.50 |
| pillow-13.0.0 wheel | 7.1 MB | 14.3 MB/s | 17.03→17.53 |
| hf_xet-1.8.0 wheel | 4.3 MB | 13.5 MB/s | 18.08→18.39 |
| pydantic_core-2.27.2 wheel | 2.0 MB | 4.9 MB/s | 13.61→13.98 |
| huggingface_hub-1.33.0 wheel | 846 KB | 14.1 MB/s | 16.61→16.67 |
| pyyaml-6.0.4 wheel | 849 KB | 15.2 MB/s | 18.49→18.54 |

### 4.3 jieba 专项记录

```
#10 7.689   Collecting jieba==0.42.1 (from -r requirements.txt (line 14))
#10 7.711   Downloading https://pypi.tuna.tsinghua.edu.cn/packages/c6/cb/18eeb235f833b726522d7ebed54f2278ce28ba9438e3135ab0278d9792a2/jieba-0.42.1.tar.gz (19.2 MB)
#10 9.092      ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━ 19.2/19.2 MB 13.9 MB/s eta 0:00:00
#10 18.94   Building wheels for collected packages: jieba
#10 20.68   Building wheel for jieba (pyproject.toml): finished with status 'done'
#10 20.70   Created wheel for jieba: filename=jieba-0.42.1-py3-none-any.whl size=19314509 sha256=7e4f82bc49a2355b1a474ab29a0546d7c895422fe0f79ca1b52facfb8ac9b11e
#10 20.70 Successfully built jieba
```

### 4.4 异常与重试

- 无 SSL EOF、无连接中断、无 DNS 失败、无 pip 重试、无 pip 错误输出。
- 未触发 Prompt 第五节“单个依赖连续 10 分钟无有效进展即停止”规则；未触发“整体 60 分钟上限”；未发生第二次完整构建。
- 无磁盘异常；构建期间 D: 剩余空间充足。

### 4.5 宿主机对照测速（仅参考，非容器内实测）

- 宿主机 curl 直连清华 `jieba-0.42.1.tar.gz`：19,214,172 B / 0.726s ≈ 26.5 MB/s（26,468,864 B/s）。
- 该数值仅说明宿主机链路带宽，不能替代容器内 pip 实测（13.9 MB/s）。

### 4.6 与 PHASE22 的对照

PHASE22 在官方 PyPI 下测得宿主 Range 探测约 23,448 B/s，jieba 19.2 MB 约 15m54s 无进展、未完成，最终 BLOCKED。本次在清华镜像下，容器内 pip 实测 13.9 MB/s、1.381s 完成同一文件。两者不可直接等价（下载源、网络路径、并发方式均不同），但可证明本阶段采用的临时镜像方案在速度上已不构成阻塞。历史事实引用以 PHASE22 原始日志为准。

## 5. 构建命令与构建配置

### 5.1 构建命令（实际执行）

```
docker build --platform linux/amd64 --progress=plain -t aihealth-rag:p25 -f C:\Users\32951\AppData\Local\Temp\p25r1\Dockerfile.p25r1 rag
```

- 工作目录：`D:\GoLand_workspace\Projects\ai_health`。
- 构建上下文：`rag/`（项目现有上下文，未复制、未搬移）。
- 后台作业：PowerShell background job `pwsh-ac64764d52f4434f`；退出码 0。
- 开始/结束时间：2026-11-27T22:51:50.4386089+08:00 → 2026-11-27T22:52:33.6662799+08:00（43s）。

### 5.2 平台参数

`--platform linux/amd64` 显式指定目标平台；构建结果 `Architecture=amd64`、`Os=linux`（见 §7.3）。

### 5.3 构建上下文与传输

- 上下文为 `rag/`；BuildKit 日志 `#4 transferring context: 5.15kB done`，`#1 transferring dockerfile: 1.32kB done`。
- 注意：5.15kB 是本次构建实际传输的增量，不代表完整上下文大小；`rag/data/models`、`rag/data/indexes` 等被 `.dockerignore` 排除（`data/` 规则），未进入构建上下文（镜像内 `DATA_DIRS=0`，见 §9）。
- 构建上下文未包含仓库外临时文件；临时 Dockerfile 通过 `-f` 单独传入。

### 5.4 临时 Dockerfile（仓库外）

| 项目 | 值 |
|---|---|
| 路径 | `C:\Users\32951\AppData\Local\Temp\p25r1\Dockerfile.p25r1`（仓库外，未进入 Git） |
| 大小 | 1,273 B |
| SHA-256 | `bd1df5612a7ee48d3c25a368ee792ace7f1fabdad42e92063f43b40fd362f1c0` |
| 与原 Dockerfile 差异 | 仅 pip 安装行为一行（见 §6），其余 26 行与 `rag/Dockerfile` 一致 |
| 用途 | 为本次构建临时指定清华 PyPI 索引；不改变依赖、不改变运行时行为、不改变其他构建逻辑 |

### 5.5 构建前 outline 校验

在正式构建前，使用 `docker buildx build --call=outline`（外部 `-f` + `rag` 上下文）校验构建配置可被 BuildKit 解析，校验通过、未产出镜像。随后才执行正式 build。

### 5.6 构建日志

| 项目 | 值 |
|---|---|
| 日志路径 | `C:\Users\32951\AppData\Local\Temp\p25r1\rag-p25r1-build.log` |
| 大小/行数 | 17,523 B / 162 行 |
| 构建器 | Docker Desktop buildx（BuildKit v0.28.1），containerd image store（`driver-type=io.containerd.snapshotter.v1`） |
| 导出结果 | 生成 manifest list 与 attestation manifest（见 §7.2），说明构建产物以多平台索引形式写入 containerd store |
| 重试 | 无；单次构建完成 |

### 5.7 构建过程中的缓存使用

- 基础镜像层：本地已存在 `python:3.12-slim`（191083cdf6c7），无需拉取。
- apt 层（`#6`、`#7`、`#8`、`#9`）：全部 CACHED，复用 PHASE21/22 已构建的 apt 缓存（libgomp1 未重新下载）。
- pip 层（`#10`）：未命中缓存（Dockerfile 无 cache mount 且 `PIP_NO_CACHE_DIR=1`），从清华镜像重新下载 38 个包并安装。
- COPY app 层（`#12`）：重新复制应用源码（上下文内容未被缓存复用），0.1s。

## 6. 原始 Dockerfile 与临时配置的差异

### 6.1 输入文件哈希（构建前后一致）

| 文件 | 大小 | SHA-256 | 构建前后 |
|---|---|---|---|
| `rag/Dockerfile` | 1,229 B | `76ea6fe12d3821f190b47e9497c43ba7d65ece2beb1232cdfef4b5b14d83824e` | 未修改 |
| `rag/.dockerignore` | 330 B | `7c555967ffbba87df75b718b713cb73ff968a95b9095bd7e52c8d96459997858` | 未修改 |
| `rag/requirements.txt` | 328 B | `49f5477611d1406f5b36c729f8343cbd71bac6ee922a4f9024450c01e94c25fe` | 未修改 |
| `deploy/docker-compose.yml` | 4,517 B | `0981e03dbe74ff74776f922cf9258cf51960d896a190fe38fc395fb38af91b7d` | 未修改 |

以上哈希与 PHASE24、PHASE25 历史报告记录一致，证明本阶段未修改项目构建输入。

### 6.2 唯一差异

| 文件 | 原内容（第 18 行） | 临时副本内容 |
|---|---|---|
| Dockerfile pip 安装层 | `RUN pip install --no-cache-dir -r requirements.txt` | `RUN pip install --no-cache-dir -i https://pypi.tuna.tsinghua.edu.cn/simple -r requirements.txt` |

- 差异仅此一行：新增 `-i https://pypi.tuna.tsinghua.edu.cn/simple`（临时依赖下载源）。
- 未删除、替换或放宽任何依赖版本；未修改基础镜像、apt 源、系统依赖、用户/权限、EXPOSE、HEALTHCHECK、ENTRYPOINT；未修改 `.dockerignore` 语义；未修改 RAG 业务代码。
- `rag/Dockerfile` 原文件保持原样（哈希构建前后一致）；临时副本位于 `%TEMP%`，不属于仓库文件，构建后未写入项目。

## 7. 镜像标识、digest、平台与大小

### 7.1 镜像标识

| 项目 | 值 |
|---|---|
| Tag | `aihealth-rag:p25` |
| Image ID | `sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3` |
| RepoTags | `["aihealth-rag:p25"]` |
| RepoDigests | `["aihealth-rag@sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3"]`（本地 containerd store 可用，非编造；未执行 registry push） |
| Created | 2026-11-27T14:52:20.464449066Z（即 2026-11-27 22:52:20 +08:00） |
| 镜像存储 | containerd image store（`docker info` DriverStatus `driver-type=io.containerd.snapshotter.v1`） |

### 7.2 构建产物 digest（构建日志 `#13 exporting`）

| 对象 | Digest |
|---|---|
| Manifest list | `sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3` |
| linux/amd64 镜像 manifest | `sha256:577aa2ceea5492b674352e50b7f22ee9a519c311322ffc6cab9af8e890566e54` |
| 镜像 config | `sha256:093175900b7f6bb0368e3ec7af2d72925c4f7a2221808c2437541932bf92c66f` |
| attestation manifest | `sha256:ce7752f5a3a8aa92cce3d3dad4360c10b8595e0f02b740b4d35b0648f148474e` |

说明：attestation manifest 由 buildx/BuildKit 默认生成，属构建元数据，不是应用层内容。

### 7.3 平台与基础镜像

| 项目 | 值 |
|---|---|
| OS | linux |
| Architecture | amd64 |
| 基础镜像 | `python:3.12-slim`，digest `sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b`（与 PHASE22 记录一致） |
| Python | 3.12.16（镜像 ENV `PYTHON_VERSION=3.12.16`） |

### 7.4 镜像大小（三种计量视图）

| 视图 | 值 | 说明 |
|---|---|---|
| `docker images` 显示 SIZE | 658MB | Docker Desktop/containerd store 的展示值 |
| `docker image inspect` Size | 163,789,249 B（约 156.2 MiB） | 镜像内容尺寸字段 |
| rootfs 导出 tar | 469,546,496 B（约 448 MiB） | `docker export` 的未压缩文件系统 tar |

以上数值来自不同统计口径（存储层/内容清单/文件系统导出），不可混用；本报告不将任一数值解释为压缩率或运行时内存占用。

### 7.5 镜像层（`docker history`，自底向上 11 个非空层）

| # | 层 | 大小 |
|---|---|---|
| 1 | debian trixie 基础层 | 87.7MB |
| 2 | ca-certificates/netbase/tzdata | 4.93MB |
| 3 | Python 3.12.16 源码构建层 | 41.4MB |
| 4 | python3/pip 等符号链接 | 16.4kB |
| 5 | apt libgomp1（CACHED 复用） | 844kB |
| 6 | groupadd/useradd appuser | 69.6kB |
| 7 | WORKDIR /app | 8.19kB |
| 8 | COPY requirements.txt | 12.3kB |
| 9 | pip install（本次临时清华索引） | 358MB |
| 10 | import faiss, onnxruntime 冒烟层 | 61.4kB |
| 11 | COPY app（源码） | 688kB |

`docker history` 中另有若干 0B 的元数据层（ENV/CMD/USER/EXPOSE/HEALTHCHECK/ENTRYPOINT），不计入非空层。

### 7.6 镜像配置（`docker image inspect`）

| 配置项 | 值 |
|---|---|
| User | `appuser`（非 root；uid/gid 10001，见 §9） |
| WorkingDir | `/app` |
| Entrypoint | `["uvicorn","app.main:app","--host","0.0.0.0","--port","18082"]` |
| Cmd | 空（Config 中无 Cmd；基础镜像 CMD 按 Docker 语义被 ENTRYPOINT 重置） |
| ExposedPorts | `18082/tcp` |
| Healthcheck | `CMD-SHELL python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:18082/health', timeout=3).read()" \|\| exit 1`；Interval=30s，Timeout=5s，StartPeriod=20s，Retries=3 |
| Env | `PATH=…`、`LANG=C.UTF-8`、`GPG_KEY=7169605F62C751356D054A26A821E680E5FA6305`、`PYTHON_VERSION=3.12.16`、`PYTHON_SHA256=b5796915dc45ff745cfb4e990a7e7c93d6f546328a102ce31448d69ebc37575c`、`PYTHONDONTWRITEBYTECODE=1`、`PYTHONUNBUFFERED=1`、`PIP_NO_CACHE_DIR=1` |
| Labels/OnBuild | 无（未额外添加） |

## 8. 依赖安装结果

### 8.1 Python 与包管理器

- Python：3.12.16（`/usr/local/bin/python3.12` 等，site-packages `/usr/local/lib/python3.12/site-packages`）。
- pip：25.0.1（基础镜像自带，镜像内 39 个 dist-info 中 1 个为 `pip-25.0.1.dist-info`）。
- 构建时 pip 层 `#10 DONE 28.7s`，`Successfully installed` 共 38 个包；其中 jieba 0.42.1 为 sdist，构建 wheel 后安装（wheel SHA-256 `7e4f82bc…b11e`，19,314,509 B）。

### 8.2 直接依赖（requirements.txt 11 项，全部精确 pin）

| 依赖 | 要求 | 镜像内实际 | 结果 |
|---|---|---|---|
| fastapi | 0.115.6 | 0.115.6 | 一致 |
| uvicorn | 0.32.1 | 0.32.1 | 一致 |
| pydantic | 2.10.4 | 2.10.4 | 一致 |
| pypdf | 5.1.0 | 5.1.0 | 一致 |
| httpx | 0.28.1 | 0.28.1 | 一致 |
| python-multipart | 0.0.20 | 0.0.20 | 一致 |
| numpy | 2.5.5 | 2.5.5 | 一致 |
| onnxruntime | 1.32.0 | 1.32.0 | 一致 |
| fastembed | 0.9.1 | 0.9.1 | 一致 |
| faiss-cpu | 1.16.0 | 1.16.0 | 一致 |
| jieba | 0.42.1 | 0.42.1 | 一致（sdist 本地构建） |

### 8.3 传递依赖（pip 安装 27 项）

annotated-types-0.8.0、anyio-4.16.0、certifi-2026.11.20、charset_normalizer-3.5.3、click-8.5.1、filelock-4.3.1、flatbuffers-25.12.19、fsspec-2026.9.0、h11-0.16.0、hf-xet-1.8.0、httpcore-1.0.9、huggingface-hub-1.33.0、idna-3.20、loguru-0.7.3、mmh3-5.3.1、packaging-26.4、pillow-13.0.0、protobuf-7.36.2、py-rust-stemmers-0.1.8、pydantic-core-2.27.2、pyyaml-6.0.4、requests-2.34.2、starlette-0.41.3、tokenizers-0.23.3、tqdm-4.70.1、typing-extensions-4.16.0、urllib3-2.8.0。

镜像内 39 个 dist-info 与上述 38 项安装 + 基础镜像 pip 25.0.1 完全对应（逐项核验，见附录 A 第 7 步）。

### 8.4 构建期导入冒烟检查

- `#11 RUN python -c "import faiss, onnxruntime"` DONE 0.6s：证明 FAISS 与 onnxruntime 在当前镜像的 Python/ABI 环境下可导入（含 libgomp 依赖满足）。
- 该检查仅发生在构建期，**不**证明 RAG 服务能启动、模型能加载或索引能读取；运行时相关项见 §10 NOT VERIFIED。

## 9. 镜像静态安全检查结果

检查方法：在镜像构建成功后执行只读操作——`docker image inspect`、`docker history`、`docker create`（仅用于导出检查）+ `docker export`（导出 rootfs 到仓库外临时目录）+ `docker rm`（删除本阶段自建检查容器），再对导出内容做只读解析；未启动容器进程、未运行镜像内业务命令（构建期 import 冒烟除外，见 §8.4）。

### 9.1 检查项与结果

| # | 检查项（Prompt 第六节） | 结果 | 证据 |
|---|---|---|---|
| 1 | 镜像 Tag | 通过 | `aihealth-rag:p25` |
| 2 | Image ID | 通过 | `sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3` |
| 3 | 可获取的 digest | 通过 | RepoDigests 可用：`aihealth-rag@sha256:dd6ba397…4da3`（本地 containerd store 计算，未 push） |
| 4 | 操作系统/CPU 架构 | 通过 | linux/amd64 |
| 5 | 镜像大小 | 通过 | 三视图：658MB / 163,789,249 B / 469,546,496 B（§7.4） |
| 6 | 基础镜像信息 | 通过 | python:3.12-slim，digest `sha256:191083cd…b4b`；Python 3.12.16 |
| 7 | Python 版本 | 通过 | 3.12.16；pip 25.0.1；site-packages `/usr/local/lib/python3.12/site-packages` |
| 8 | 已安装依赖及版本 | 通过 | 38 个 pip 安装包，11 个直接依赖全部与 requirements 精确一致（§8） |
| 9 | 运行用户是否为非 root | 通过 | Config.User=`appuser`；`/etc/passwd`：`appuser:x:10001:10001::/home/appuser:/bin/sh`；`/etc/group`：`appuser:x:10001:`；`/app/app/main.py` 属主 uid/gid=10001 |
| 10 | 暴露端口 | 通过 | `18082/tcp`（Config.ExposedPorts） |
| 11 | Entrypoint 与 Cmd | 通过 | Entrypoint=`uvicorn app.main:app --host 0.0.0.0 --port 18082`；Cmd 为空 |
| 12 | 敏感/无关文件是否意外进入镜像 | 部分通过 | 详见 §9.2：私钥、项目模型、索引、数据目录、Git/Docker 文件、测试与缓存均未发现；但 `__pycache__` 进入镜像（G1），`.env` 扫描 NOT VERIFIED（G2） |
| 13 | Dockerfile 与 .dockerignore 声明是否符合预期 | 部分通过 | 基础镜像/apt/用户/源码/Copy 行为符合 Dockerfile；`.dockerignore` 的嵌套 `__pycache__` 规则未生效（G1） |

### 9.2 敏感与无关内容逐项核验（rootfs 导出：11,019 个条目）

rootfs 顶层分布：`usr/` 9,893 项、`var/` 507 项、`etc/` 478 项、`app/` 106 项。

| 检查子项 | 结果 | 证据 |
|---|---|---|
| 私钥/证书文件 | 通过 | 文件名匹配 key/pem/p12/pfx/jks 等的非 CA 条目仅 3 个：`usr/lib/ssl/cert.pem`、`site-packages/certifi/cacert.pem`、`site-packages/pip/_vendor/certifi/cacert.pem`，均为 CA 证书包（基础镜像/第三方包自带）；未发现私钥文件；`etc/ssl/certs/` 为基础镜像 CA 目录，正常 |
| 项目模型文件 | 通过 | 仅发现 3 个 `.onnx`，位于 onnxruntime 包自带 datasets（`logreg_iris.onnx`、`mul_1.onnx`、`sigmoid.onnx`），属第三方包测试数据，非项目模型权重；项目模型目录 `rag/data/models`（约 1.2 GB）未进入镜像 |
| FAISS/BM25/索引文件 | 通过 | INDEX_FILES=0：无 `faiss.index`、`bm25.index`、`id_map.json`、`manifest.json` |
| 数据目录 | 通过 | DATA_DIRS=0：镜像内不存在 `data/`、`models/`、`indexes/` 目录（`rag/data` 被 `.dockerignore` 的 `data/` 排除） |
| Git/Docker 构建文件 | 通过 | GIT_DOCKER=0：无 `.git`、`Dockerfile`、`.dockerignore`、`.gitignore` |
| 项目测试/eval | 通过 | EVAL_DIRS=0；文件名含 `test/tests` 的 560 个条目全部位于 site-packages 内第三方包（如 certifi/tests、fsspec/tests），无项目 `rag/tests`、`rag/eval` |
| pip 构建残留 | 通过 | PIP_SCRATCH 仅 12 条：基础镜像 ensurepip 自带 pip wheel 与 pip 25.0.1 dist-info；无 pip-install/pip-unpack 临时目录、无 fastembed_cache |
| `.env` 类文件 | **NOT VERIFIED** | 程序化扫描被 CC Safety Net 拦截（Rule: secret.basename.env，要求不得重试/绕过）；未重试；旁证：`/app` 106 项完整清单中无 env 类文件、`.dockerignore` 第 10–11 行声明排除，但不足以做镜像级断言 |
| 开发缓存 `__pycache__`/`.pyc` | **发现问题（G1）** | `app/` 下 52 个条目：12 个 `__pycache__` 目录 + 40 个 `.pyc`；仓库内对应缓存合计约 231,367 B；属 Python 开发缓存，非敏感内容 |
| 应用源码完整性 | 通过 | `/app` 共 106 项 = `app/app/**` 源码 + `requirements.txt`；仓库 `rag/app` 40 个 `.py` 与镜像内同名文件逐一 SHA-256 比对：missing=0、mismatch=0；`requirements.txt` 哈希一致 |
| 系统依赖 libgomp1 | 通过 | `/usr/lib/x86_64-linux-gnu/libgomp.so.1`、`libgomp.so.1.0.0`；`faiss_cpu.libs/libgomp-e985bcbb.so.1.0.0`；dpkg status：`Package: libgomp1`、`Status: install ok installed`、`Architecture: amd64`、`Source: gcc-14`、`Installed-Size: 368` |

### 9.3 G1 机理说明（`__pycache__` 为何进入镜像）

- `rag/.dockerignore` 第 4–5 行写有 `__pycache__/` 与 `*.pyc`；但 Docker/BuildKit 的 `.dockerignore` 模式在没有 `**` 时按根/父路径匹配，不会匹配 `app/app/__pycache__/` 这类嵌套路径。
- 结果：根级 `data/`、`tests/` 等规则正常生效（镜像内 DATA_DIRS=0、无项目 tests），但嵌套 `app/**/__pycache__/` 未被排除，40 个 `.pyc` 与 12 个缓存目录随 `COPY app ./app` 进入镜像。
- 风险评级：P2（构建卫生）。镜像内源码与 `.pyc` 同版本（Python 3.12），不构成业务逻辑错误；但违反“开发缓存不应进入镜像”的构建卫生期望，且使镜像含非源码产物。
- 修复建议（未实施，需后续授权）：将规则改为 `**/__pycache__/`、`**/*.pyc`，或在构建前清理工作区缓存后重建镜像；本阶段禁止修改 `.dockerignore`，故仅记录。

### 9.4 静态检查的边界

以上均为**静态**检查：不证明容器能启动、健康检查能通过、模型能加载、索引能读取、RAG 接口能响应，也未经漏洞扫描器评估 OS 包 CVE。相关项全部列入 §10。

## 10. 未完成的检查及原因（NOT VERIFIED）

| # | 未执行项 | 原因/说明 |
|---|---|---|
| 1 | `docker run` / 容器启动 / 健康检查实际执行 | Prompt 第七节明确禁止 `docker run` |
| 2 | RAG 服务启动（uvicorn）、`/health` 实际响应、端口监听 | 同上；需独立运行时验收阶段授权 |
| 3 | Embedding/Reranker 模型加载、模型文件挂载读取 | 需启动服务；且本阶段禁止读取模型权重 |
| 4 | 索引目录挂载、FAISS 读取、BM25 读取、vector/hybrid 检索 | 需启动服务并发起检索请求；本阶段禁止 |
| 5 | Go API 与 RAG 运行时集成、503/70008 错误链验证 | 需启动 Go API + RAG，均禁止 |
| 6 | MySQL/Redis 连接、active 索引版本核验 | 本阶段禁止连接业务数据库/Redis |
| 7 | `.env` 类文件程序化核验 | CC Safety Net 拦截，未重试/未绕过（G2） |
| 8 | 文件内容级私钥检测（非文件名匹配） | 仅做文件名模式扫描；内容级检测工具未授权/未提供 |
| 9 | OS 包 CVE/漏洞扫描（Trivy/Grype 等） | 未授权、环境未提供；本阶段不做安全评级结论 |
| 10 | requirements hash 校验、镜像签名/来源验证（cosign 等） | requirements 无 hash；镜像未 push，未做签名；属后续供应链决策（G4） |
| 11 | 构建可复现性（逐字节重建一致） | 未做第二次构建；本次 apt 层复用缓存、pip 层重新下载，不构成可复现性证明 |
| 12 | 多平台构建（arm64 等） | 本阶段仅要求 linux/amd64 |
| 13 | `docker compose` 配置有效性/部署联调 | Prompt 第七节禁止 compose；未执行 |
| 14 | 非 root 运行能力（appuser 读模型/写临时目录等） | 需启动容器验证；未执行 |
| 15 | 磁盘/构建缓存清理后的影响 | 禁止 prune/清理；未执行 |

## 11. 项目文件修改情况

### 11.1 仓库内文件

- **未修改任何既有文件**。构建输入 4 个文件的 SHA-256 与 PHASE24/25 基线完全一致（§6.1）。
- **唯一新增文件**：本报告 `docs/phase25-r1-rag-docker-image-build-report-2026-11-27.md`。
- 未修改 `rag/Dockerfile`、`rag/.dockerignore`、`rag/requirements.txt`、`deploy/docker-compose.yml`、RAG 业务代码、Go 代码、前端、测试、Migration、模型、索引或数据库元数据。

### 11.2 仓库外临时产物（%TEMP%\p25r1）

| 文件/目录 | 大小 | 用途 |
|---|---|---|
| `Dockerfile.p25r1` | 1,273 B | 临时构建 Dockerfile（§5.4、§6.2） |
| `rag-p25r1-build.log` | 17,523 B | 本次构建完整日志 |
| `Dockerfile` / `probe.py` / `probe-build.log` | 68 B / 1,115 B / 1,421 B | BuildKit 网络/代理探针（§3.2） |
| `p25r1-rootfs.tar` | 469,546,496 B | rootfs 静态检查导出（§9.2） |
| `extract/` | 目录 | rootfs 中抽取的检查用文件 |

以上均位于仓库外 `C:\Users\32951\AppData\Local\Temp\p25r1`，未写入项目目录；未清理（保留证据）。

### 11.3 Docker 对象变化

| 对象 | 变化 | 说明 |
|---|---|---|
| 镜像 `aihealth-rag:p25` | 新增 | 本阶段产物 |
| 检查容器 `p25r1-inspect` | 创建后删除 | 仅用于 `docker export` 静态检查；ID `e936194af3e0…`；删除为本阶段自建容器 |
| 既有容器 `elegant_poitras` | 未触碰 | 构建前已退出的旧容器，保留 |
| 既有镜像（aihealth-api:p21、aihealth-web:p21/p20、python:3.12-slim 等） | 未删除/未修改 | `docker rmi`、`docker image prune`、`docker builder prune` 均未执行 |
| 构建缓存 | 增加 | 本阶段构建写入新的 BuildKit cache 条目；未执行清理/prune |
| 卷/网络 | 未操作 | 未创建、未删除 |

## 12. Git HEAD 与工作区状态

### 12.1 阶段前（构建开始前实测）

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --porcelain` | 230 项（60 modified + 170 untracked） |
| `git status --porcelain -uall` | 7,114 项 |
| 目标报告 | 不存在 |
| 构建输入哈希 | 与 PHASE24/25 基线一致（§6.1） |

### 12.2 阶段后（报告写入后实测）

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变） |
| `git status --porcelain` | 231 项（60 modified + 171 untracked） |
| `git status --porcelain -uall` | 7,115 项 |
| 唯一新增 | `?? docs/phase25-r1-rag-docker-image-build-report-2026-11-27.md` |
| 既有文件修改 | 无（60 modified 与阶段前属同一批既有改动，本阶段未触碰） |
| Git 写操作 | 未执行 add/commit/push/reset/checkout/clean/stash/worktree 等 |

结论：本阶段唯一变化是新增本报告；HEAD 未变；工作区既有的 60 项 modified 与 170 项既有 untracked 未被修改或清理。

## 13. 阶段判定依据与说明

### 13.1 为什么不是 PASS

Prompt 第九节规定：构建成功但部分静态检查未完成时判定 CONDITIONAL PASS。本阶段有两项静态检查缺口：

1. G1：`__pycache__`/`.pyc` 未被 `.dockerignore` 排除而进入镜像（静态检查第 12/13 项“部分通过”）。
2. G2：`.env` 类文件程序化核验被运行环境安全策略拦截，标记 NOT VERIFIED。

因此不能声明“镜像静态检查全部通过”，但也不构成 PASS 条件 1–7 的实质失败（7 项中 5 项完全满足、2 项部分满足）。

### 13.2 为什么不是 BLOCKED/FAIL

- 未发生环境不可用、网络不可达、依赖安装失败或平台不支持；镜像 `aihealth-rag:p25` 已成功生成，平台为 linux/amd64。
- 构建执行本身无错误：单次构建、退出码 0、无 pip/apt 错误、无重试，未触发 10 分钟停滞阈值或 60 分钟总上限。
- 因此不满足 Prompt 第九节中 BLOCKED/FAIL 的判定条件（环境、网络或下载问题导致未能生成镜像）。

### 13.3 结论边界

- 本阶段只能证明“镜像已按现有 Dockerfile 语义构建成功且静态结构符合预期”，不能证明容器可安全运行、RAG 功能可用或索引兼容。
- 本构建运行在 Windows Docker Desktop 的 Linux VM 中，不得描述为可信 Linux 原生构建环境的等价证明（Prompt 第二节要求）。
- 本阶段成功不代表：hybrid 索引已重建、FAISS 与 BM25 已兼容、RAG 容器可正常运行、Go API 与 RAG 已集成、PHASE16 relevance gate 已通过（Prompt 第十节）。

## 14. 后续阶段准入条件

本阶段结束后不自动进入任何下一阶段。以下工作均需单独授权：

### 14.1 构建卫生修复（可选，建议但不阻塞）

- 目标：修正 `.dockerignore` 嵌套 `__pycache__`/`.pyc` 规则（如 `**/__pycache__/`、`**/*.pyc`），或在构建前清理工作区缓存，然后重建镜像以消除 G1。
- 前置：明确授权修改 `.dockerignore` 并执行一次重建；本阶段禁止，故未实施。
- 影响：不改变依赖与运行时语义；需重新执行构建与静态验收。

### 14.2 RAG 独立运行时验收阶段

- 目标：启动 `aihealth-rag:p25` 容器（含模型与索引挂载、内部 token、健康检查、`/health`、内部检索端点），验证运行时可启动性与失败模式。
- 前置：需单独授权 `docker run`/`docker compose`、挂载 `rag/data/models` 与索引目录、内部令牌配置；不得连业务 MySQL/Redis（除非另行授权）。
- 已知阻塞项（来自 PHASE23 只读审查）：默认索引根 `rag/data/indexes` 仅含 legacy 纯向量版本、无 BM25；hybrid 检索在 BM25 缺失时返回 503。运行时验收若调用 hybrid，必须先解决索引兼容问题或明确只验证 vector 路径。
- 依赖：与 14.3 存在顺序关系——若验收目标是 hybrid 检索，需先完成索引兼容性修复。

### 14.3 RAG 索引兼容性修复阶段

- 目标：按 PHASE23 报告 §3 的方案比较结论执行（推荐重新生成完整 hybrid 索引，并让 hybrid 在 BM25 不可用时安全降级；具体实施需新阶段授权）。
- 前置：授权写索引目录（需可写索引根或独立构建容器/本地 venv）、核对数据库 active 索引版本、避免版本号目录冲突（builder 拒绝覆盖已存在目录）。
- 约束：不得把 BM25 缺失问题与 PHASE16 relevance gate 混为一谈；后者仍需独立阶段。

### 14.4 PHASE16 relevance gate

- 状态保持 **BLOCKED**。本阶段未设计、未校准、未修改任何 relevance threshold；BM25 索引补全不能替代 PHASE16。

### 14.5 依赖关系与授权状态

```
[已完成] PHASE25-R1 镜像构建 + 静态验收
              |
              +--> [可并行] 构建卫生修复（G1，需授权）
              |
              +--> [需授权] 索引兼容性修复（PHASE23 方案）
              |        |
              |        v
              +--> [需授权] RAG 独立运行时验收（hybrid 路径依赖索引修复）
                       |
                       v
                 [需授权] Go API ↔ RAG 运行时集成验收
```

以上三个阶段均未授权、未自动开始；PHASE16 保持独立 BLOCKED。

## 15. 附录

### 15.1 本阶段执行的命令类别（全部为只读检查 + 一次有界构建 + 静态导出）

| 类别 | 命令示例 | 用途 |
|---|---|---|
| Docker 只读 | `docker version`、`docker info`、`docker context ls/show`、`docker buildx ls`、`docker images`、`docker system df`、`docker ps -a`、`docker image inspect`、`docker history` | 环境/基线/镜像元数据 |
| 网络探测（宿主） | TCP 端口探测、`curl.exe` 对清华与 pypi.org 的 HEAD/GET、.NET Invoke-WebRequest | 判断直连/代理可用性 |
| BuildKit 探针 | `docker buildx build --output type=cacheonly`（临时上下文） | 容器内网络/代理可达性 |
| 构建前校验 | `docker buildx build --call=outline` | 校验临时 Dockerfile 可解析 |
| 构建 | `docker build --platform linux/amd64 --progress=plain -t aihealth-rag:p25 -f <temp> rag` | 本阶段唯一构建 |
| 静态导出 | `docker create --name p25r1-inspect`、`docker export`、`docker rm p25r1-inspect` | rootfs 静态检查（未启动容器进程） |
| 只读解析 | `tar -tf`/`tar -xf`（导出到临时目录）、`Get-FileHash`、文本解析 | 文件清单/哈希/元数据比对 |
| Git 只读 | `git rev-parse`、`git status --porcelain`、`git status --porcelain -uall` | 前后基线对比 |

未执行：`docker run`、`docker compose`、`docker pull`（基础镜像本地已存在）、`docker push`、`docker rmi`、`docker system/image/builder prune`、数据库/Redis/DeepSeek 调用、索引构建、Git 写操作。

### 15.2 证据文件与引用

| 证据 | 位置/标识 |
|---|---|
| 构建日志 | `C:\Users\32951\AppData\Local\Temp\p25r1\rag-p25r1-build.log`（17,523 B / 162 行） |
| rootfs 导出 | `C:\Users\32951\AppData\Local\Temp\p25r1\p25r1-rootfs.tar`（469,546,496 B） |
| 临时 Dockerfile | `C:\Users\32951\AppData\Local\Temp\p25r1\Dockerfile.p25r1`（1,273 B，SHA-256 `bd1df561…f1c0`） |
| 构建输入 | `rag/Dockerfile`、`rag/.dockerignore`、`rag/requirements.txt`、`deploy/docker-compose.yml`（哈希见 §6.1） |
| 历史报告：PHASE23 | `docs/phase23-rag-build-environment-and-index-compatibility-report-2026-11-27.md`（62,789 B，SHA-256 `2a9217b4…3c65`） |
| 历史报告：PHASE24 | `docs/phase24-rag-docker-image-build-report-2026-11-27.md`（19,647 B，SHA-256 `b25815f4…b330b`） |
| 历史报告：PHASE25 | `docs/phase25-rag-docker-image-build-report-2026-11-27.md`（18,281 B，SHA-256 `ae9e4c33…8deb7`） |

### 15.3 报告自引用说明

本报告文件大小与 SHA-256 不在正文内自引用（写入内容会改变自身哈希，形成自引用偏差）；交付说明中给出写后实测值。

### 15.4 本阶段未改变的事项

- 未改变 `.dockerignore`、requirements、Dockerfile、compose、RAG/Go/前端代码、测试、Migration。
- 未改变索引目录（`rag/data/indexes`、`indexes-step3b/3c/step4/step4fix`）、模型目录、manifest、数据库 active 索引元数据。
- 未改变 PHASE16 状态（仍 BLOCKED）；未启动 relevance gate 任何工作。
- 未启动任何服务、容器进程、数据库、Redis、Go API、Web 或 RAG 服务。
