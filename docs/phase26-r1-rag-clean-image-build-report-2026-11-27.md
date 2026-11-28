# PHASE26-R1 — RAG 清洁镜像构建与验收报告

- 阶段编号：PHASE26-R1
- 报告日期：2026-11-27
- 执行者：DSH（唯一执行通道；未使用 Codex、Codex CLI 或子代理）
- 任务书：用户提供的 PHASE26-R1 Prompt（本阶段唯一授权来源；报告结构按其 §八 的 13 项要求组织）
- 阶段结论：CONDITIONAL PASS（构建成功、卫生修复在 /app 生效；全镜像字面零缓存条件未满足，见 §6.1 与 §12 U1）
- 关键产物：aihealth-rag:p26（linux/amd64，Image ID sha256:b5dc39361e1465764d3780fc50ab6a0375dee7986b38204371ef99f66baea5f6）
- 历史对照：aihealth-rag:p25（sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3，未覆盖、未重新标记）

## 0 状态摘要矩阵

| 验收项 | 结论 | 证据位置 |
| --- | --- | --- |
| aihealth-rag:p26 构建成功且 ID 可确认 | PASS | §4、§5 |
| 平台 linux/amd64 | PASS | §5、§9 |
| G1 /app 构建上下文缓存清理（本阶段修复目标） | PASS | §6.1 |
| G1 全镜像文件系统字面零缓存 | NOT MET（U1） | §6.1、§12 |
| G2 业务 Python 源码完整、哈希一致 | PASS | §6.2、§7 |
| G3 非 root 运行用户（UID 10001） | PASS | §6.3、§9 |
| G3 Entrypoint / Healthcheck / 端口 | PASS | §6.3、§9 |
| G4 依赖、Python 版本、libgomp1 与 p25 基线一致 | PASS（依赖层继承，本阶段未重新下载） | §6.4、§8 |
| G5 敏感文件路径级检查 | PASS（有限范围，见局限） | §6.5 |
| PHASE25-R1 镜像完整保留、未覆盖 | PASS | §10 |
| Git HEAD 不变、未修改既有文件、未执行 Git 写操作 | PASS | §11 |
| 验收报告生成 | PASS | §13 |

## 1 阶段目标与最终结论

### 1.1 阶段目标

本阶段唯一目标是证明 PHASE26 的镜像卫生修复已经真实进入新镜像，不扩大为 RAG 运行时或全栈验收。具体为：

1. 基于 PHASE26 已通过的 .dockerignore 修复，重新构建 RAG Docker 镜像 aihealth-rag:p26（linux/amd64）。
2. 通过镜像实际内容验证：__pycache__、.pyc、.pyo 不再进入镜像。
3. 验证全部业务 Python 源码完整保留且哈希与构建输入一致。
4. 验证镜像运行用户仍为非 root（UID 10001）。
5. 验证 Python 依赖、Entrypoint、Healthcheck 与既有设计一致。
6. 保留 PHASE25-R1 镜像作为历史对照，不覆盖、不删除。

### 1.2 最终结论：CONDITIONAL PASS

已满足的部分：

- 构建成功：aihealth-rag:p26 已生成，标签、Image ID、manifest list digest 均已确认；平台 linux/amd64；镜像大小 163,684,933 B。
- 卫生修复目标验证通过：p26 镜像 /app 内 __pycache__ 目录 0 个、.pyc 文件 0 个、.pyo 文件 0 个；作为对照，p25 镜像 /app 内有 12 个 __pycache__ 目录与 40 个 .pyc。构建上下文中的缓存已不再进入新镜像。
- 源码完整：p26 镜像 /app 内 40 个业务 .py 文件与仓库 rag/app 逐文件 SHA-256 比对 40/40 一致，缺失 0、不一致 0；requirements.txt 哈希与构建输入一致。
- 运行安全与启动配置：镜像默认用户 appuser（UID/GID 10001），与 PHASE25-R1 验收值一致；Entrypoint、Healthcheck、EXPOSE 18082、WorkingDir /app 与既有设计一致。
- 依赖完整性：Python 3.12.16；39 个 dist-info；11 个直接依赖 pin 全部匹配 requirements.txt；libgomp1 14.2.0-19 已安装；由于依赖安装层与 p25 逐层 digest 相同，依赖集合无差异。

不能判定 PASS 的原因（唯一未满足项 U1）：

- Prompt §九 规定“镜像全文件系统不存在 __pycache__、.pyc、.pyo”是 PASS 的必要条件。实测 p26 全镜像仍有 295 个 __pycache__ 目录与 1,931 个 .pyc（.pyo 为 0），全部位于依赖安装层（site-packages 及基础镜像 Python 标准库），不在 /app，不受本阶段 .dockerignore 修复控制。
- 这些缓存与 p25 的对应层逐字节来自同一层（layers 1–10 的 digest 完全相同），不是本次修复遗漏，也无法在不修改 Dockerfile（例如 pip 增加 --no-compile、并清理基础镜像遗留的空 __pycache__ 目录）的前提下消除；Prompt §五.6 明确禁止本阶段修改 Dockerfile，因此本阶段未修改。
- 按 Prompt §九 字面标准，不能判 PASS；按 §九 的“构建成功但某项检查未完成/未满足，应如实判定 CONDITIONAL PASS；核心验收条件失败则 BLOCKED”的口径，判 CONDITIONAL PASS，并登记 U1。若用户将“全镜像字面零缓存”视为核心验收条件，则应把本阶段视为 BLOCKED-by-spec（规格阻塞，非构建失败）；达成该字面条件需要后续阶段单独授权修改 Dockerfile。
- 另需说明：G1 的“全镜像”口径与 Prompt §四.2 的原始表述（“检查范围至少覆盖整个镜像文件系统”）存在一定解释空间。本报告同时给出两个口径的实测结果（/app 构建上下文口径、全镜像口径），不隐瞒任一结果。

### 1.3 一句话结论

aihealth-rag:p26 已在现有 Docker Desktop 环境成功构建（linux/amd64，ID b5dc39361e14），PHASE26 的 .dockerignore 修复经实际镜像验证已在 /app 生效、业务源码 40/40 完整、非 root 与依赖启动配置符合基线；但全镜像字面零缓存条件因依赖层 pip 字节码缓存未满足（U1），故判 CONDITIONAL PASS，未执行 docker run/服务启动/检索/数据库操作，p25 镜像完整保留。

## 2 执行环境和 Docker 平台

| 项 | 实测值 |
| --- | --- |
| 宿主机 | Windows（DSH 会话工作目录 D:\GoLand_workspace\Projects\ai_health） |
| Docker Desktop | 4.67.0 (222858) |
| Docker Client / Server | 29.3.1 / 29.3.1，API 1.54 |
| Server 平台 | OSType linux，Architecture amd64（Docker Desktop WSL2 VM） |
| Docker context | desktop-linux（当前 context）；另一 context 为 default（同为 Docker Desktop） |
| buildx / BuildKit | v0.32.1-desktop.1 / v0.28.1；driver docker |
| 基础镜像 | python:3.12-slim，digest sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b（Python 3.12.16） |
| Docker 存储 | DockerRootDir /var/lib/docker（Docker Desktop VM 内）；构建缓存为既有 5.5GB 量级，本阶段未清理 |
| 磁盘可用空间（构建前） | D 盘 640,540,332,032 B |
| 时间采样 | 2026-11-27T23:11—23:17 +08:00（Asia/Shanghai） |

说明：

- 本阶段环境与 PHASE25-R1 相同（同一 Docker Desktop / Engine / buildx / 基础镜像 digest）。Prompt §四允许在“现有 Docker 构建环境”执行一次有界构建，并未要求新的 Linux 主机；PHASE23/PHASE24 曾把本环境归类为“方案 A（低吞吐，不推荐）”，但本阶段允许使用受控临时镜像源（§4.1）与 60 分钟上限（§6/§2），因此在本阶段授权下该环境可用。
- 本阶段未修改 Docker Desktop 配置、DNS、代理、防火墙或 Docker 守护进程设置；未执行 docker system prune / image prune / builder prune。

## 3 构建命令及使用的临时镜像源/代理配置

### 3.1 构建输入文件（构建前实测，本阶段未修改）

| 文件 | 大小 | 行数 | SHA-256 |
| --- | --- | --- | --- |
| rag/Dockerfile | 1,229 B | 27 | 76EA6FE12D3821F190B47E9497C43BA7D65ECE2BEB1232CDFEF4B5B14D83824E |
| rag/.dockerignore | 557 B | 27（Get-Content 计数；PHASE26 报告记 28 行，属计数口径差异，哈希一致） | A52926E692F2353F7FA4224E43139F1BEE99EF7993C9D414057828684D08F52E |
| rag/requirements.txt | 328 B | 14 | 49F5477611D1406F5B36C729F8343CBD71BAC6EE922A4F9024450C01E94C25FE |
| deploy/docker-compose.yml | 4,517 B | 139 | 0981E03DBE74FF74776F922CF9258CF51960D896A190FE38FC395FB38AF91B7D |
| rag/app 业务 .py | 40 个文件 | — | 逐文件 SHA-256 见附录 A |

PHASE26 报告中的 .dockerignore 修复仍然存在：已包含全层级 __pycache__、*.pyc、*.pyo、.env、.env.*、私钥类文件与缓存目录规则；本阶段构建上下文静态构成沿用 PHASE26 结论（45 文件、9,430,113 B，排除 40 个 .pyc 与 12 个 __pycache__ 目录）。

### 3.2 临时 Dockerfile（仓库外副本，项目文件未改）

- 路径：C:\Users\32951\AppData\Local\Temp\p26r1\Dockerfile.p26r1
- 大小：1,273 B；SHA-256：BD1DF5612A7EE48D3C25A368EE792ACE7F1FABDAD42E92063F43B40FD362F1C0
- 来源：与 PHASE25-R1 使用并已验收的临时副本 C:\Users\32951\AppData\Local\Temp\p25r1\Dockerfile.p25r1 内容完全相同（同大小、同哈希），本阶段复制到 p26r1 目录使用。
- 与仓库 rag/Dockerfile 的唯一差异：pip 安装行增加清华镜像参数，即
  RUN pip install --no-cache-dir -i https://pypi.tuna.tsinghua.edu.cn/simple -r requirements.txt
  其余 26 行逐字一致（含 apt 源设置、用户创建、WORKDIR、COPY、USER、EXPOSE、HEALTHCHECK、ENTRYPOINT）。
- 该临时文件位于仓库外，不进入构建上下文（构建上下文为 rag/），未修改项目任何文件。
- 安全合规：未关闭 SSL 验证、未使用 trusted-host、未使用 --trusted-host、未降级 HTTPS、未修改 requirements 或依赖版本、未使用 HTTP 代理。

### 3.3 镜像源/代理选择及依据

- Prompt §4.1 允许清华 PyPI 镜像与 Clash Verge HTTP 代理 127.0.0.1:7897，但要求先验证 Build 环境可达、保留 SSL 验证、不得修改永久依赖配置。
- 直连吞吐（PHASE25-R1 已记录、本阶段复用该证据）：宿主机从清华镜像下载 19.2MB jieba 用时 0.66s，约 28.9 MB/s；PHASE25-R1 构建日志中 pip 实测 13.9 MB/s。
- 代理吞吐（PHASE25-R1 已记录）：经 Clash HTTP 代理访问官方 files.pythonhosted 约 89,223 B/s（40s 传输 3.57MB），无法满足 10 分钟无进展阈值下的 19.2MB 下载。
- 结论：不使用代理；使用清华 index（仅构建命令级临时参数，位于仓库外临时 Dockerfile）；SSL 默认验证。
- 证据复用说明：上述吞吐证据来自 PHASE25-R1（PHASE25-R1 报告及构建日志），其来源、目标环境（同一 Docker Desktop Linux VM）、镜像源与适用范围均未变化，且本阶段未重新下载大文件，故复用而不重复探测（符合 AGENTS.md 证据复用要求）。
- 重要限制：本阶段构建 layers 1–10 全部命中既有构建缓存（见 §4），实际未重新下载任何依赖；清华 index 参数在本轮构建中未被实际使用，仅为命令可复现保留。依赖层内容来自 PHASE25-R1 构建（2026-11-27T22:52:19，同一临时 Dockerfile 语义 + 同一 requirements pin），本阶段通过层 digest 一致性确认其未变化（§8）。若后续要求“从零重新下载”的证明，需清理构建缓存后重建，本阶段禁止清理。

### 3.4 实际执行的构建命令

docker build --platform linux/amd64 --progress=plain -t aihealth-rag:p26 -f C:\Users\32951\AppData\Local\Temp\p26r1\Dockerfile.p26r1 D:\GoLand_workspace\Projects\ai_health\rag

- 工作目录：D:\GoLand_workspace\Projects\ai_health
- 使用默认 buildx builder 与 BuildKit；未设置 DOCKER_BUILDKIT=0。
- 未执行 docker run、docker compose、docker pull 或其他拉取/启动操作。

## 4 构建耗时和构建结果

| 项 | 实测值 |
| --- | --- |
| 构建开始 | 2026-11-27T23:14:36.731 +08:00 |
| 构建结束 | 2026-11-27T23:14:37.822 +08:00 |
| 总耗时 | 1.1 s（Stopwatch 实测；exit=0） |
| 日志文件 | C:\Users\32951\AppData\Local\Temp\p26r1\rag-p26r1-build.log（2,302 B，SHA-256 28A9D78A6487BF2F01FB2B3455B89C0F935E505B4D29DBD4455B16BE0D9AAD82） |
| 构建上下文传输 | 2.01 kB（PHASE25-R1 为 5.15 kB；上下文已按 .dockerignore 排除缓存） |
| 层缓存命中 | 第 1–9 步全部 CACHED；仅第 10 步 COPY app ./app 重新执行（0.1 s） |
| 构建结果 | SUCCESS；naming to docker.io/library/aihealth-rag:p26 |

构建产物引用（来自构建日志）：

| 产物 | digest |
| --- | --- |
| manifest list（镜像 ID） | sha256:b5dc39361e1465764d3780fc50ab6a0375dee7986b38204371ef99f66baea5f6 |
| linux/amd64 manifest | sha256:4e7156d105b5e29c7449c8befd299002a10ca7d56e13bea230f185a9595b5876 |
| config | sha256:04a128b91d64b6b04cf0d41aa01998345fa5d1d56d3df51395b9ea5d7b197f54 |
| attestation | sha256:1a8541657a25031bb710ba497ddf9052d0bc9a9a49ae198218af04fa6e1a9d5b |

说明：

- 由于缓存复用，本阶段不是“从零构建”。其证明力在于：在 PHASE26 修改后的构建上下文与当前 Dockerfile/requirements 下，镜像可成功产出；新上下文内容确实重写了 app 层（COPY app 层大小 688kB → 303kB，见 §10），p25 的旧缓存随之被新层替代。
- 依赖层（第 5 步 pip install）的创建时间为 2026-11-27T22:52:19（来自 PHASE25-R1 构建），本阶段未重新执行依赖安装；该事实已在 §8 与 §12 风险 R2 中如实记录，不作为本阶段“全新安装”证明。
- 镜像创建时间 2026-11-27T15:14:37.390861009Z（UTC）= 23:14:37 +08:00，与构建结束时间一致。

## 5 新镜像标签、完整 Image ID、精确镜像大小

| 项 | 实测值 |
| --- | --- |
| 标签 | aihealth-rag:p26 |
| 完整 Image ID | sha256:b5dc39361e1465764d3780fc50ab6a0375dee7986b38204371ef99f66baea5f6 |
| 短 ID（docker images） | b5dc39361e14 |
| 精确大小 | 163,684,933 B |
| docker images 显示 | 657MB |
| RepoDigest | aihealth-rag@sha256:b5dc39361e1465764d3780fc50ab6a0375dee7986b38204371ef99f66baea5f6 |
| Created | 2026-11-27T15:14:37.390861009Z |
| 平台 | linux/amd64 |
| RootFS 层数 | 11 |
| 运行用户 | appuser（Config.User） |
| WorkingDir | /app |
| Entrypoint | ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "18082"] |
| Cmd | null（基础镜像 CMD 被 ENTRYPOINT 重置，符合既有设计） |
| ExposedPorts | 18082/tcp |
| Healthcheck | CMD-SHELL python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:18082/health', timeout=3).read()" || exit 1；interval 30s，timeout 5s，start-period 20s，retries 3 |
| Env | PATH；LANG=C.UTF-8；GPG_KEY=7169605F...；PYTHON_VERSION=3.12.16；PYTHON_SHA256=b5796915...；PYTHONDONTWRITEBYTECODE=1；PYTHONUNBUFFERED=1；PIP_NO_CACHE_DIR=1（共 8 项） |

RootFS 分层 digest（按顺序）：

1. sha256:54ae9782e24f4abba5eebc5cc388f983b590abb011b69f20e0e592240bb7a698
2. sha256:dc8af65e94dc68431087c659ec8fe872bd0554ddbfd8c82fdab7ce035d778857
3. sha256:e1beed03d15a898c7106b87ab2c37ddd392bd1f69b08600b6c886b5b80bc1ae6
4. sha256:7283aa26293991a17d79b1cdb1da7786e3242b5caa67439cec6964ee545ff2b8
5. sha256:4152e62af083918d0d0414c651c3ae85f746deb2aad106d959a5fed3b4676964
6. sha256:5a494370aa9b1d86a84478be138f1cd0580656caf2f05b6ce0c11ad7fce72fbe
7. sha256:ac9bde859eb7bb778960e2780c5ecb4736524f987134d4d0cff2a2910b033d38
8. sha256:8f4ac838946211d1017648e449a6333e6e84e26d1efbacf7c7b606eb555385b8
9. sha256:16f219b4cf90d90a599ea384640d764fe5cb37583d8c208a61571447e4f29c28
10. sha256:20c73373073461ce79924db812c15397745091d2806bdae19a9ba48ae6b5fa65
11. sha256:0171fbd1e8bc28515d3761d169bb20419105f0b735112b225095bbb71b83bb5c

与 p25 对照：前 10 层 digest 与 p25 完全相同，仅第 11 层（COPY app）不同（p25 第 11 层为 sha256:13af0f72...，p25 构建记录）。

## 6 G1–G5 逐项验收结果

验收方法总述：本阶段未运行任何容器。为检查镜像实际文件系统，使用 docker create 创建未启动的临时容器，再 docker export 导出其 rootfs tar，然后以只读方式枚举 tar 条目并做静态分析；分析完成后 docker rm 删除该临时容器，未执行 docker run。镜像元数据使用 docker image inspect 只读获取。

- 临时容器：p26r1-inspect（ID 2a43fb036472e388286f8c94d4e943c643f81373fffc71333cb3dc1bcf55b0fd），已删除。
- p26 rootfs tar：C:\Users\32951\AppData\Local\Temp\p26r1\p26r1-rootfs.tar（469,276,672 B，SHA-256 6A11A9ACA5F999BAEFF764ECB30FFBC685A30BFE9C6098D93164B5766C468DBE）。
- p25 rootfs tar（历史对照）：C:\Users\32951\AppData\Local\Temp\p25r1\p25r1-rootfs.tar（469,546,496 B，SHA-256 E36DFF61739FE36DB7F4DF8BCC7D6E3E67260712330F13BFDFC183CAC6440796）。
- 分析脚本与中间证据见 §13 证据清单。

### 6.1 G1：缓存清理

G1 采用两个口径分别实测，结论分开陈述，不合并、不隐瞒。

口径 A（构建上下文/运行时代码，即本阶段修复目标）：PASS

| 检查项 | p26 | p25（对照） | 结论 |
| --- | --- | --- | --- |
| /app 内 __pycache__ 目录数 | 0 | 12 | 修复已生效 |
| /app 内 .pyc 文件数 | 0 | 40 | 修复已生效 |
| /app 内 .pyo 文件数 | 0 | 0 | 无 |
| /app 内业务文件数（含 requirements.txt） | 41 | 81 | 81 = 41 业务文件 + 40 个 .pyc（缓存） |

说明：p25 的 /app 有 81 个文件，其中 41 个业务文件（40 个 .py 与 requirements.txt）与 40 个 .pyc；p26 的 /app 为 41 个业务文件，无任何缓存。COPY app 层大小由 p25 的 688kB 降为 p26 的 303kB（§10），进一步证明构建上下文中被排除的缓存未进入镜像。

口径 B（全镜像文件系统字面零缓存，Prompt §四.2/§九 的字面要求）：NOT MET（U1）

| 检查项 | p26 | p25（对照） | 差异 |
| --- | --- | --- | --- |
| rootfs tar 条目总数 | 10,967 | 11,019 | −52（恰为 /app 减少的 12 个缓存目录 + 40 个 .pyc） |
| __pycache__ 目录总数 | 295 | 307 | −12 |
| 其中 site-packages | 249 | 249 | 0 |
| 其中 Python 标准库（/usr/local/lib/python3.12） | 46 | 46 | 0 |
| 其中 /app | 0 | 12 | −12 |
| .pyc 文件总数 | 1,931 | 1,971 | −40 |
| 其中 site-packages | 1,931 | 1,931 | 0 |
| 其中 Python 标准库 | 0 | 0 | 0 |
| 其中 /app | 0 | 40 | −40 |
| .pyo 文件总数 | 0 | 0 | 0 |

事实解释（静态证据，不推断运行行为）：

1. site-packages 的 249 个 __pycache__ 目录与 1,931 个 .pyc 来自 pip 安装依赖时的默认字节码编译（Dockerfile 的 pip install 未使用 --no-compile；PIP_NO_CACHE_DIR=1 只关闭 pip 下载缓存，不关闭字节码编译）。示例路径：usr/local/lib/python3.12/site-packages/PIL/__pycache__/AvifImagePlugin.cpython-312.pyc。
2. Python 标准库的 46 个 __pycache__ 目录均为空目录（本阶段实测该范围内 .pyc 为 0），来自 python:3.12-slim 基础镜像的既有构建清理（删除 .pyc 但保留空目录），与本次构建无关。
3. 上述两处缓存所在的 layers 1–10 与 p25 的 layers 1–10 digest 逐层完全相同（§5、§10），即它们继承自同一基础镜像与同一 pip 安装层，不是 PHASE26 .dockerignore 修复遗漏，也不是本阶段构建新引入。
4. 要在字面口径 B 上达成零缓存，需要在 Dockerfile 中修改 pip 安装（例如 --no-compile）并清理基础镜像遗留的空 __pycache__ 目录；Prompt §五.6 明确禁止本阶段修改 Dockerfile，因此本阶段未修改，也不以任何方式绕过。

G1 结论：本阶段修复目标（构建上下文缓存不进镜像）经实际镜像验证已达成，/app 缓存为 0；Prompt §九 的字面条件“全镜像文件系统不存在 __pycache__、.pyc、.pyo”未达成，登记为唯一未满足项 U1。

### 6.2 G2：业务源码完整性

| 检查项 | 结果 |
| --- | --- |
| 本阶段构建输入（仓库 rag/app）业务 .py 文件数 | 40 |
| p26 镜像 /app 业务 .py 文件数 | 40 |
| 逐文件 SHA-256 比对 | 40/40 MATCH；missing=0，mismatch=0 |
| requirements.txt | 存在，SHA-256 49F5477611D1406F5B36C729F8343CBD71BAC6EE922A4F9024450C01E94C25FE，与仓库一致 |
| /app 目录结构 | 13 个目录（app 根 + 12 个子包目录），41 个文件（40 .py + requirements.txt） |
| /app 内缓存 | 0 个 __pycache__、0 个 .pyc、0 个 .pyo |
| /app 文件属主（tar 元数据） | uid/gid = 10001/10001（appuser） |

哈希对照证据文件：C:\Users\32951\AppData\Local\Temp\p26r1\p26-app-hash-compare.txt（7,001 B，SHA-256 9D10DF40EDD0F82FE7232C0237DEC681C9117BDD8BF534B5DA82244D010E8BDE），40 行逐文件记录 repo 与 image 两侧 SHA-256。完整对照表见附录 A。

补充：构建前已将 p25 镜像 /app 源码与仓库 rag/app 比对（40/40 一致），说明 PHASE25-R1 到本阶段之间业务源码未发生未经确认的变化；本阶段 p26 与仓库再次 40/40 一致，两段证据共同确认源码完整性。

### 6.3 G3：运行安全

| 检查项 | 结果 |
| --- | --- |
| 默认运行用户 | appuser（Config.User=appuser，非 root） |
| UID | 10001（/etc/passwd: appuser:x:10001:10001::/home/appuser:/bin/sh） |
| GID | 10001（/etc/group: appuser:x:10001） |
| 与 PHASE25-R1 一致性 | 一致（p25 验收值同为 UID/GID 10001） |
| WorkingDir | /app |
| Entrypoint | ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "18082"] |
| Cmd | null（基础镜像 CMD 被 ENTRYPOINT 重置） |
| ExposedPorts | 18082/tcp |
| Healthcheck | CMD-SHELL python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:18082/health', timeout=3).read()" || exit 1；interval 30s、timeout 5s、start-period 20s、retries 3 |
| 镜像平台 | linux/amd64 |

### 6.4 G4：依赖完整性

| 检查项 | 结果 |
| --- | --- |
| Python 版本 | 3.12.16（基础镜像 python:3.12-slim） |
| dist-info 数量 | 39（38 个已安装发行包 + pip 自身；完整清单见附录 B） |
| 11 个直接依赖 pin | 全部匹配 requirements.txt（见下方对照表） |
| libgomp1 | 14.2.0-19，amd64，dpkg 状态 install ok installed（/var/lib/dpkg/status 只读检查） |
| 与 PHASE25-R1 基线差异 | 依赖安装层（第 5 层，digest sha256:4152e62a...）与 p25 相同，dist-info 集合与版本无差异 |
| 运行时功能 | NOT VERIFIED（本阶段禁止 docker run，不以构建成功代替运行验收） |

直接依赖对照（requirements.txt pin vs 镜像内 dist-info 版本）：

| 依赖 | pin | 镜像内版本 | 结果 |
| --- | --- | --- | --- |
| fastapi | 0.115.6 | 0.115.6 | MATCH |
| uvicorn | 0.32.1 | 0.32.1 | MATCH |
| pydantic | 2.10.4 | 2.10.4 | MATCH |
| pypdf | 5.1.0 | 5.1.0 | MATCH |
| httpx | 0.28.1 | 0.28.1 | MATCH |
| python-multipart | 0.0.20 | 0.0.20 | MATCH |
| numpy | 2.5.5 | 2.5.5 | MATCH |
| onnxruntime | 1.32.0 | 1.32.0 | MATCH |
| fastembed | 0.9.1 | 0.9.1 | MATCH |
| faiss-cpu | 1.16.0 | 1.16.0 | MATCH |
| jieba | 0.42.1 | 0.42.1 | MATCH |

### 6.5 G5：敏感文件检查

| 检查项 | 结果 |
| --- | --- |
| .env 文件路径数 | 0 |
| *.pem 文件数 | 151，全部为 CA 证书或证书库：/etc/ssl/certs 148 个、/usr/lib/ssl/cert.pem、site-packages/certifi/cacert.pem、site-packages/pip/_vendor/certifi/cacert.pem |
| 私钥类文件（id_rsa、*.key、*.p12、*.pfx 等） | 0 |
| 文件名含 key/credential 的可疑项 | 2：huggingface_hub/utils/_git_credential.py 及其 .pyc（为库模块名，非凭据文件） |
| Config.Env | 仅 8 个常规变量（PATH/LANG/GPG_KEY/PYTHON_VERSION/PYTHON_SHA256/PYTHONDONTWRITEBYTECODE/PYTHONUNBUFFERED/PIP_NO_CACHE_DIR） |
| 构建上下文中的 .env | PHASE26 静态匹配器已排除 .env 与 .env.*；本阶段镜像内实测 0 个 .env 路径 |

局限（不得外推）：本阶段仅做路径与元数据级检查，未对镜像内全部文件内容做凭据审计，未做 CVE/漏洞扫描，未验证镜像签名或 attestation 内容。检查范围覆盖导出的 p26 rootfs tar 全部 10,967 个条目，但“文件存在性”不等于“内容无敏感信息”；该局限已列入 §12。

## 7 Python 源码路径与哈希对比结果

### 7.1 对比方法

- 仓库侧：枚举 D:\GoLand_workspace\Projects\ai_health\rag\app 下全部 .py 文件（排除 __pycache__/.pyc），计算 SHA-256。
- 镜像侧：从 p26 rootfs 导出物中读取 /app/app 对应文件，计算 SHA-256。
- 逐文件配对比较；同时检查 requirements.txt 与 /app 目录构成。
- 未使用容器运行，全部为静态文件读取。

### 7.2 对比结果

| 项 | 结果 |
| --- | --- |
| 仓库业务 .py 数 | 40 |
| 镜像业务 .py 数 | 40 |
| 匹配 | 40 |
| 不一致 | 0 |
| 缺失 | 0 |
| requirements.txt | 匹配（哈希一致） |

完整 40 文件路径与 SHA-256 对照见附录 A。逐文件证据文件：C:\Users\32951\AppData\Local\Temp\p26r1\p26-app-hash-compare.txt（7,001 B / SHA-256 9D10DF40EDD0F82FE7232C0237DEC681C9117BDD8BF534B5DA82244D010E8BDE）。

## 8 关键依赖版本及与 PHASE25-R1 的差异

### 8.1 关键依赖版本（镜像实测）

11 个直接依赖版本见 §6.4 对照表，全部与 requirements.txt 的精确 pin 一致。其余 27 个传递依赖（如 tokenizers 0.23.3、huggingface_hub 1.33.0、protobuf 7.36.2、pillow 13.0.0、starlette 0.41.3、pydantic_core 2.27.2、onnxruntime 相关运行库等）见附录 B。

### 8.2 与 PHASE25-R1 的差异

| 项 | PHASE25-R1（p25） | PHASE26-R1（p26） | 差异 |
| --- | --- | --- | --- |
| Python | 3.12.16 | 3.12.16 | 无 |
| 依赖安装层 digest | sha256:4152e62a...（第 5 层） | sha256:4152e62a...（第 5 层） | 完全相同 |
| dist-info 集合 | 39 项 | 39 项 | 无差异 |
| 11 个直接依赖 pin | 全部匹配 | 全部匹配 | 无差异 |
| libgomp1 | 14.2.0-19 已安装 | 14.2.0-19 已安装 | 无差异 |

结论：由于依赖安装层与基础层逐层 digest 相同，p25 与 p26 的依赖集合、版本、系统运行库均无差异；本阶段唯一内容差异是 COPY app 层（业务源码）与由此带来的 /app 缓存清理（§10）。这也意味着本阶段不构成对“依赖全新安装”的验证：依赖层来自 PHASE25-R1 的 2026-11-27T22:52:19 构建缓存，本阶段仅重建 app 层。

## 9 Entrypoint、Healthcheck、运行用户检查结果

| 检查项 | 实测值 | 来源 |
| --- | --- | --- |
| 默认运行用户 | appuser（非 root） | docker image inspect .Config.User |
| UID / GID | 10001 / 10001 | rootfs 内 /etc/passwd、/etc/group |
| Home | /home/appuser | /etc/passwd |
| Shell | /bin/sh | /etc/passwd |
| WorkingDir | /app | docker image inspect .Config.WorkingDir |
| Entrypoint | ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "18082"] | docker image inspect .Config.Entrypoint |
| Cmd | null | docker image inspect .Config.Cmd |
| ExposedPorts | 18082/tcp | docker image inspect .Config.ExposedPorts |
| Healthcheck 命令 | python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:18082/health', timeout=3).read()" || exit 1 | docker image inspect .Config.Healthcheck |
| Healthcheck 参数 | interval 30s，timeout 5s，start-period 20s，retries 3 | 同上 |
| 平台 | linux/amd64 | docker image inspect .Os/.Architecture |
| 镜像大小 | 163,684,933 B | docker image inspect .Size |
| 层数 | 11 | docker image inspect .RootFS.Layers |

与 PHASE25-R1 一致性：运行用户、UID/GID、Entrypoint、Healthcheck 参数、端口与平台均与 PHASE25-R1 验收基线一致，无未经解释的变化。

## 10 PHASE25-R1 与 PHASE26-R1 镜像对照

| 项 | aihealth-rag:p25（历史对照） | aihealth-rag:p26（本阶段） |
| --- | --- | --- |
| Image ID | sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3 | sha256:b5dc39361e1465764d3780fc50ab6a0375dee7986b38204371ef99f66baea5f6 |
| 短 ID | dd6ba397116f | b5dc39361e14 |
| 大小 | 163,789,249 B | 163,684,933 B（−104,316 B） |
| docker images 显示 | 658MB | 657MB |
| Created | 2026-11-27T14:52:20.464449066Z（22:52:20 +08） | 2026-11-27T15:14:37.390861009Z（23:14:37 +08） |
| COPY app 层大小 | 688kB | 303kB |
| /app 文件数 | 81（41 业务 + 40 .pyc） | 41（无缓存） |
| /app __pycache__ 目录 | 12 | 0 |
| /app .pyc | 40 | 0 |
| /app .pyo | 0 | 0 |
| 全镜像 __pycache__ 目录 | 307 | 295 |
| 全镜像 .pyc | 1,971 | 1,931 |
| 全镜像 .pyo | 0 | 0 |
| 依赖安装层 digest | sha256:4152e62a...（第 5 层） | sha256:4152e62a...（第 5 层） |
| 前 10 层 | 与 p26 相同 | 与 p25 相同 |
| 第 11 层（COPY app） | sha256:13af0f72... | sha256:0171fbd1... |
| 状态 | 完整保留，未覆盖、未删除、未重新标记 | 本阶段新建 |

结论：p25 与 p26 的差异被精确限定在 COPY app 层及其内容；p25 镜像仍存在且 ID/大小/创建时间与阶段开始时一致（§11 复核），符合 Prompt §九“PHASE25-R1 镜像完整保留”的要求。

## 11 Git HEAD、工作区前后变化

### 11.1 Git 状态（只读）

| 项 | 阶段开始（2026-11-27T23:11 左右） | 阶段结束（本报告写入后） | 变化 |
| --- | --- | --- | --- |
| 分支 | main | main | 无 |
| Git HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 | ef7859d655683f63aad939193440bad2ac6e6aa4 | 无 |
| git status --porcelain 条目 | 232 | 233 | +1（仅本报告） |
| 其中 modified | 60 | 60 | 无 |
| 其中 untracked | 172 | 173 | +1（仅本报告） |
| git status --porcelain -uall 条目 | 7,116 | 7,117 | +1（仅本报告） |
| docs/phase26-r1-*.md | 不存在 | 存在（唯一新增） | +1 |

说明：阶段开始时工作区已有大量未提交修改与未跟踪文件（PHASE21/22/23/24/25/25-R1/26 的既有状态），本阶段未清理、未回滚、未暂存任何既有文件，也未执行任何 Git 写操作（无 add/commit/checkout/reset/clean/stash/rebase/merge/worktree）。阶段结束时的 +1 条目即本报告文件。

### 11.2 镜像与容器状态

| 项 | 阶段开始 | 阶段结束 | 变化 |
| --- | --- | --- | --- |
| aihealth-rag:p25 | sha256:dd6ba397...（163,789,249 B） | sha256:dd6ba397...（163,789,249 B） | 无（完整保留） |
| aihealth-rag:p26 | 不存在 | sha256:b5dc39361e14（163,684,933 B） | +1（本阶段唯一新增镜像） |
| 其他镜像（web/api/golang/python/node/alpine/playwright） | 10 个既有镜像 | 同 | 无 |
| 容器 | 1 个既有已退出容器 elegant_poitras | 同（临时检查容器已删除） | 无 |
| 构建缓存 | 既有缓存（约 5.5GB） | 既有缓存 + 新 app 层 | 未清理 |

本阶段为检查镜像文件系统执行了 docker create（创建但不启动）p26r1-inspect、docker export 导出 rootfs、随后 docker rm 删除该临时容器；未执行 docker run、docker start、docker compose。

### 11.3 预期之外的文件变化

除新增本报告外，未产生预期之外的项目文件变化。阶段内所有脚本、日志、rootfs tar、临时 Dockerfile 均位于仓库外 C:\Users\32951\AppData\Local\Temp\p26r1\（及历史 p25r1 目录），未在仓库中新增缓存或临时文件。

## 12 未执行事项、未验证事项和遗留风险

### 12.1 未执行事项（Prompt §五 禁止项，逐项确认未执行）

1. 未执行 docker run；未启动任何容器（仅 docker create 未启动的检查容器并删除）。
2. 未执行 docker compose up/down 或启动任何项目服务。
3. 未连接 MySQL、Redis、DeepSeek 或其他外部服务；未执行 SQL/Migration/Seed。
4. 未执行 RAG API 调用、检索请求或索引查询；未启动 RAG 服务。
5. 未修改 FAISS 索引、Embedding 模型、Reranker 模型或任何模型/索引文件。
6. 未修改 Dockerfile、.dockerignore、requirements 或生产源码（临时 Dockerfile 在仓库外，唯一差异为 pip index，已记录）。
7. 未执行 docker system prune、docker image prune、docker builder prune 或任何清理；未删除任何缓存、卷、网络。
8. 未删除、覆盖或重新标记 aihealth-rag:p25。
9. 未执行 Git 写操作（add/commit/checkout/reset/clean/stash 等）；仅只读 git rev-parse/status。
10. 未清理工作区缓存、临时文件或其他用户文件。
11. 未修改 .env、环境变量文件或任何真实凭据。
12. 未实施 PHASE28、PHASE29 或后续阶段任务。
13. 未执行 docker pull（构建所需基础镜像 python:3.12-slim 已存在且缓存命中）。

### 12.2 未验证事项（标记 NOT VERIFIED）

| 项 | 状态 | 原因 |
| --- | --- | --- |
| 镜像运行时功能（进程启动、导入、健康检查实际通过） | NOT VERIFIED | 禁止 docker run |
| Entrypoint/Healthcheck 的实际执行效果 | NOT VERIFIED | 同上；仅静态核对配置 |
| RAG 检索、索引加载、模型加载 | NOT VERIFIED | 本阶段范围外，且禁止启动服务/检索 |
| 依赖“从零下载并安装”的可复现性 | NOT VERIFIED | 依赖层命中缓存，未重新下载（§8.2、R2） |
| 镜像 CVE/漏洞扫描 | NOT VERIFIED | 未授权该操作且非本阶段目标 |
| 镜像签名、attestation 内容验证 | NOT VERIFIED | 仅记录了构建日志中的 attestation digest |
| 敏感文件内容级审计 | NOT VERIFIED | 仅做路径/元数据检查（§6.5） |
| 多架构构建（linux/arm64 等） | NOT VERIFIED | 本阶段仅要求 linux/amd64 |

### 12.3 遗留风险

| 编号 | 风险 | 影响 | 建议 |
| --- | --- | --- | --- |
| R1 | U1：全镜像仍有 295 个 __pycache__ 目录、1,931 个 .pyc（依赖层 pip 字节码） | Prompt §九 字面 PASS 条件未满足；若用户视其为核心条件则本阶段应为 BLOCKED-by-spec | 由用户决定：接受“构建上下文缓存已清理”的现状，或在后续阶段明确授权修改 Dockerfile（例如 pip --no-compile 并清理基础镜像空目录）后重建达标 |
| R2 | 依赖层继承自 PHASE25-R1 构建缓存（2026-11-27T22:52:19），本阶段未重新下载安装 | 本阶段不能证明“从零构建”在 60 分钟内可完成；但层 digest 与 p25 相同，依赖内容与 PHASE25-R1 验收一致 | 如需要，后续在用户授权清理缓存/使用足够带宽环境后做一次从零构建验证 |
| R3 | 使用仓库外临时 Dockerfile（唯一差异 pip index）而非项目 Dockerfile | 严格字面要求“使用项目现有 RAG Dockerfile”；本阶段以 PHASE25-R1 相同方式构建，项目文件未改 | 若用户不接受临时副本，需在默认 PyPI 下构建（可能再次遭遇 PHASE22 吞吐阻塞）或授权修改项目 Dockerfile |
| R4 | 镜像未做运行时验收 | 静态验收不能替代运行时/集成验收 | 后续阶段单独授权 RAG 独立运行时验收（docker run + healthcheck），再谈 Go-RAG 集成 |
| R5 | p25 与 p26 并存，额外占用约 657MB 磁盘 | 磁盘占用增加 | 不自动清理；如需删除 p25 必须获得明确授权 |
| R6 | G5 仅路径级检查 | 不能宣称完成完整文件内容审计 | 后续如需要，授权后做内容级/基线比对审计 |

## 13 报告文件信息

| 项 | 值 |
| --- | --- |
| 报告路径 | docs/phase26-r1-rag-clean-image-build-report-2026-11-27.md |
| 生成方式 | 分两次写入（首次写入 §0–§5；第二次追加 §6–§13 及附录），未使用模板生成或外部内容 |
| 报告大小 / 行数 / SHA-256 | 因文件哈希无法在自身正文中精确自引用，最终实测值在阶段最终交付消息中给出（写入完成后计算，报告不再修改） |
| 证据来源 | 全部来自本阶段只读命令输出、rootfs tar 静态分析、既有 PHASE25-R1/PHASE26 报告与缓存基线 |

### 13.1 证据文件清单（均位于仓库外临时目录，未纳入 Git）

| 文件 | 大小 (B) | SHA-256 |
| --- | --- | --- |
| C:\Users\32951\AppData\Local\Temp\p26r1\Dockerfile.p26r1 | 1,273 | BD1DF5612A7EE48D3C25A368EE792ACE7F1FABDAD42E92063F43B40FD362F1C0 |
| C:\Users\32951\AppData\Local\Temp\p26r1\rag-p26r1-build.log | 2,302 | 28A9D78A6487BF2F01FB2B3455B89C0F935E505B4D29DBD4455B16BE0D9AAD82 |
| C:\Users\32951\AppData\Local\Temp\p26r1\p26r1-rootfs.tar | 469,276,672 | 6A11A9ACA5F999BAEFF764ECB30FFBC685A30BFE9C6098D93164B5766C468DBE |
| C:\Users\32951\AppData\Local\Temp\p26r1\p26-app-hash-compare.txt | 7,001 | 9D10DF40EDD0F82FE7232C0237DEC681C9117BDD8BF534B5DA82244D010E8BDE |
| C:\Users\32951\AppData\Local\Temp\p26r1\analyze.ps1 | 1,991 | 3E0F2CAF21554B144CEE13920436542DD46D500297688B3B45F48FE0334C0159 |
| C:\Users\32951\AppData\Local\Temp\p26r1\analyze2.ps1 | 2,679 | 2C1DF2621004B351B500ADD259545D1F758D3B686C7D5FE8E4F88185A445D5CC |
| C:\Users\32951\AppData\Local\Temp\p26r1\analyze3.ps1 | 1,692 | 7776D153DDB5AE329F7374F6532A6E7B7ED5FF5F2263917402D3669E012C668F |
| C:\Users\32951\AppData\Local\Temp\p26r1\evidence.ps1 | 1,721 | B4D3C097BD36D3823BE9E069BAE69148A7A48D10DE4E79DBB2AC749F3528ED93 |
| C:\Users\32951\AppData\Local\Temp\p26r1\evidence2.ps1 | 2,902 | 0A8761351481BC09309E5D9911551CA2D0C2E6C7BD59007B178AF192C5C69CB8 |
| C:\Users\32951\AppData\Local\Temp\p26r1\evidence3.ps1 | 1,884 | 43722A10A6252E2C41E0002E11C24CB5A783B07E1FBBD93658DA44A8C3EB4977 |
| C:\Users\32951\AppData\Local\Temp\p26r1\verify.ps1 | 1,525 | DEB25B5BB9EE46CBE706B2F2525D200540AB8A96F645AD25D745EDC9E7462E67 |
| C:\Users\32951\AppData\Local\Temp\p25r1\p25r1-rootfs.tar | 469,546,496 | E36DFF61739FE36DB7F4DF8BCC7D6E3E67260712330F13BFDFC183CAC6440796 |

### 13.2 关键只读命令清单

- docker build --platform linux/amd64 --progress=plain -t aihealth-rag:p26 -f C:\Users\32951\AppData\Local\Temp\p26r1\Dockerfile.p26r1 D:\GoLand_workspace\Projects\ai_health\rag
- docker image inspect aihealth-rag:p26（Id/Size/Created/Os/Architecture/User/Cmd/Entrypoint/Healthcheck/ExposedPorts/Env/RootFS.Layers）
- docker image inspect aihealth-rag:p25（Id/Size/Created）
- docker create --name p26r1-inspect aihealth-rag:p26（未启动）
- docker export p26r1-inspect -o C:\Users\32951\AppData\Local\Temp\p26r1\p26r1-rootfs.tar
- docker rm p26r1-inspect
- tar -tf <rootfs.tar> 配合 PowerShell 枚举与计数（__pycache__ 目录、.pyc、.pyo、/app 文件、dist-info）
- Get-FileHash -Algorithm SHA256（仓库源码、镜像源码、报告输入文件、证据文件）
- git rev-parse --abbrev-ref HEAD；git rev-parse HEAD；git status --porcelain；git status --porcelain -uall（只读）

## 附录 A：业务源码 40 文件路径与 SHA-256 对照

| 文件路径（仓库 rag/ 与镜像 /app/ 同一相对路径） | 仓库 SHA-256 | 镜像 SHA-256 | 结果 |
| --- | --- | --- | --- |
| rag/app/__init__.py | 713def2c13970cad8959aca3d3ac9a1baf1ba9b7072bdf4fbe758571acec6323 | 713def2c13970cad8959aca3d3ac9a1baf1ba9b7072bdf4fbe758571acec6323 | MATCH |
| rag/app/api/__init__.py | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | MATCH |
| rag/app/api/routes.py | 9119613de992ab1b530473f3737621a82d4c26e9bdc422354baca6e5fae167a3 | 9119613de992ab1b530473f3737621a82d4c26e9bdc422354baca6e5fae167a3 | MATCH |
| rag/app/chunkers/__init__.py | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | MATCH |
| rag/app/chunkers/chunker.py | 296f6669f58522551c02fe222bac7d3dd0ec2c3bde11bcd60ed4e2b5193d1e7d | 296f6669f58522551c02fe222bac7d3dd0ec2c3bde11bcd60ed4e2b5193d1e7d | MATCH |
| rag/app/cleaners/__init__.py | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | MATCH |
| rag/app/cleaners/cleaner.py | 8dce8cd15cf8510e9b6171f973ec38d858ee7d0520482fdd3a1f206d895ead4a | 8dce8cd15cf8510e9b6171f973ec38d858ee7d0520482fdd3a1f206d895ead4a | MATCH |
| rag/app/clients/__init__.py | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | MATCH |
| rag/app/clients/go_client.py | 038a9538254029551a2a7e8633810cd79c8e1b10275010f59950dfbebdf2ad89 | 038a9538254029551a2a7e8633810cd79c8e1b10275010f59950dfbebdf2ad89 | MATCH |
| rag/app/config.py | 229d9a80d003248fabbb21d7a3831e400a759132e5630acd68f24f658d62cf81 | 229d9a80d003248fabbb21d7a3831e400a759132e5630acd68f24f658d62cf81 | MATCH |
| rag/app/embeddings/__init__.py | e800403668ef8e275e77b7b91e3c934526ac043def4b9e6185f51bdbdc4c54ed | e800403668ef8e275e77b7b91e3c934526ac043def4b9e6185f51bdbdc4c54ed | MATCH |
| rag/app/embeddings/encoder.py | 36572dd35fc35f7d04406183afdbd0bdc05c2cc4d6eeaeef34195ec1fe31e710 | 36572dd35fc35f7d04406183afdbd0bdc05c2cc4d6eeaeef34195ec1fe31e710 | MATCH |
| rag/app/index/__init__.py | 591d64e245d43b9ac906bd3a3894ba270da4921fae9f9e9bf1b77af871e454ed | 591d64e245d43b9ac906bd3a3894ba270da4921fae9f9e9bf1b77af871e454ed | MATCH |
| rag/app/index/artifacts.py | 51849a85b492954ad9e54b94cbcb3bf6c3985a3fd2650b2e6fd04f5600e03b19 | 51849a85b492954ad9e54b94cbcb3bf6c3985a3fd2650b2e6fd04f5600e03b19 | MATCH |
| rag/app/index/bm25.py | 4fa68424a862311c21f3ca51c01ee9fe17d6c03eeaaa1ed11796616654b3c915 | 4fa68424a862311c21f3ca51c01ee9fe17d6c03eeaaa1ed11796616654b3c915 | MATCH |
| rag/app/index/builder.py | 55a69bacc296a83d722a2ff2c62492e2241809f4eb1b8ad794e6edc69c918e34 | 55a69bacc296a83d722a2ff2c62492e2241809f4eb1b8ad794e6edc69c918e34 | MATCH |
| rag/app/index/faiss_index.py | 39ca51ab6093bf8133b5b94bda2de3f01aa1a3e9155b2b5f9c1f6714113d0908 | 39ca51ab6093bf8133b5b94bda2de3f01aa1a3e9155b2b5f9c1f6714113d0908 | MATCH |
| rag/app/index/fingerprint.py | 05222ba8bd13e48895a6c96e61186e4fc422db4a4885a4f9cb9a25285dfe33e6 | 05222ba8bd13e48895a6c96e61186e4fc422db4a4885a4f9cb9a25285dfe33e6 | MATCH |
| rag/app/index/paths.py | a556ede523e77929bcad7aa96e183adca9838d5f65dd87f5173fd108d3e8fd28 | a556ede523e77929bcad7aa96e183adca9838d5f65dd87f5173fd108d3e8fd28 | MATCH |
| rag/app/index/registry.py | 6bbb797c8df58a85700476f2060133e0727bd0a2d090b861134ff4fe7fe47490 | 6bbb797c8df58a85700476f2060133e0727bd0a2d090b861134ff4fe7fe47490 | MATCH |
| rag/app/index/rrf.py | 4a77ea536dac2f82b544d8ddf3351a33325ac1fe6705cffa690dd16a905e5359 | 4a77ea536dac2f82b544d8ddf3351a33325ac1fe6705cffa690dd16a905e5359 | MATCH |
| rag/app/index/tokenization.py | b7adf1458fde42a2d3ca7502e5bf2b471180c6ecc961b50a89e9301175c6297f | b7adf1458fde42a2d3ca7502e5bf2b471180c6ecc961b50a89e9301175c6297f | MATCH |
| rag/app/main.py | e7ae37752e52db8f09bc744d7e178aabd6b61f19ffa73f297dcfaa13f9614163 | e7ae37752e52db8f09bc744d7e178aabd6b61f19ffa73f297dcfaa13f9614163 | MATCH |
| rag/app/models/__init__.py | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | MATCH |
| rag/app/models/document.py | 2baaa7902fd5e674e5a9e133a16328a5a79f60a43b6977d077d5a266848af172 | 2baaa7902fd5e674e5a9e133a16328a5a79f60a43b6977d077d5a266848af172 | MATCH |
| rag/app/models/schemas.py | 8ff2e37eed21b492bb2ce3471de9e4660b7bcaccf89d14716a8fef53e8bcb222 | 8ff2e37eed21b492bb2ce3471de9e4660b7bcaccf89d14716a8fef53e8bcb222 | MATCH |
| rag/app/parsers/__init__.py | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | MATCH |
| rag/app/parsers/base.py | 65bcff6a13b7939aa5e677d9700c7bc79aadb9bd5d6048a2d700e8ad2a87af6b | 65bcff6a13b7939aa5e677d9700c7bc79aadb9bd5d6048a2d700e8ad2a87af6b | MATCH |
| rag/app/parsers/markdown.py | 5e5330e4521579b1262a2b6523eac4771e904dd068c4675a28ccbcc8698123cb | 5e5330e4521579b1262a2b6523eac4771e904dd068c4675a28ccbcc8698123cb | MATCH |
| rag/app/parsers/pdf.py | 7f54f73a3e674513c1831488a437cba24861b317513a32bc05d245e41620cf58 | 7f54f73a3e674513c1831488a437cba24861b317513a32bc05d245e41620cf58 | MATCH |
| rag/app/parsers/text.py | 2c3a7b9f968f66b13a66a16bf5aeb279ac2ec914f5855bb47f7a053b99ef9486 | 2c3a7b9f968f66b13a66a16bf5aeb279ac2ec914f5855bb47f7a053b99ef9486 | MATCH |
| rag/app/rerank/__init__.py | 9b3e7d478b5a8951cfaea5d41d79e41dc06ff727327f036684b72e533bdbb64e | 9b3e7d478b5a8951cfaea5d41d79e41dc06ff727327f036684b72e533bdbb64e | MATCH |
| rag/app/rerank/model.py | fdacaf8a44fd50c55b1282558123f5034c5c4527b2857a77acded83234a276b3 | fdacaf8a44fd50c55b1282558123f5034c5c4527b2857a77acded83234a276b3 | MATCH |
| rag/app/rerank/service.py | 12bc330a8e33f17e5043a255f1e8afe531a4202dd76d52ca458601fb0998c9b3 | 12bc330a8e33f17e5043a255f1e8afe531a4202dd76d52ca458601fb0998c9b3 | MATCH |
| rag/app/services/__init__.py | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | MATCH |
| rag/app/services/index_service.py | a70bbfdb4652aa37abce7520941b4c3a34547a258ca08dfa81edfd579ca0cf31 | a70bbfdb4652aa37abce7520941b4c3a34547a258ca08dfa81edfd579ca0cf31 | MATCH |
| rag/app/services/pipeline.py | 9436264506733e0c7dadc35f59be31bf205274d3b6d3fc1651a048eaebf004fe | 9436264506733e0c7dadc35f59be31bf205274d3b6d3fc1651a048eaebf004fe | MATCH |
| rag/app/utils/__init__.py | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 | MATCH |
| rag/app/utils/errors.py | b2a653516fcd3a2fefd63104f23c74a4fc0da7a7e6711ac4bbf064d680fbd587 | b2a653516fcd3a2fefd63104f23c74a4fc0da7a7e6711ac4bbf064d680fbd587 | MATCH |
| rag/app/utils/hashing.py | 5ba362dd9bd29e22991ab5d6eca25e1efb515af1adb402c613b9120e199115c7 | 5ba362dd9bd29e22991ab5d6eca25e1efb515af1adb402c613b9120e199115c7 | MATCH |

## 附录 B：镜像内 39 个 dist-info（38 个已安装发行包 + pip）

| 包名（dist-info 规范名，小写连字符形式） | 版本 |
| --- | --- |
| annotated_types | 0.8.0 |
| anyio | 4.16.0 |
| certifi | 2026.11.20 |
| charset_normalizer | 3.5.3 |
| click | 8.5.1 |
| faiss_cpu | 1.16.0 |
| fastapi | 0.115.6 |
| fastembed | 0.9.1 |
| filelock | 4.3.1 |
| flatbuffers | 25.12.19 |
| fsspec | 2026.9.0 |
| h11 | 0.16.0 |
| hf_xet | 1.8.0 |
| httpcore | 1.0.9 |
| httpx | 0.28.1 |
| huggingface_hub | 1.33.0 |
| idna | 3.20 |
| jieba | 0.42.1 |
| loguru | 0.7.3 |
| mmh3 | 5.3.1 |
| numpy | 2.5.5 |
| onnxruntime | 1.32.0 |
| packaging | 26.4 |
| pillow | 13.0.0 |
| pip | 25.0.1 |
| protobuf | 7.36.2 |
| py_rust_stemmers | 0.1.8 |
| pydantic | 2.10.4 |
| pydantic_core | 2.27.2 |
| pypdf | 5.1.0 |
| python_multipart | 0.0.20 |
| pyyaml | 6.0.4 |
| requests | 2.34.2 |
| starlette | 0.41.3 |
| tokenizers | 0.23.3 |
| tqdm | 4.70.1 |
| typing_extensions | 4.16.0 |
| urllib3 | 2.8.0 |
| uvicorn | 0.32.1 |

说明：以上 39 个 dist-info 与 PHASE25-R1 镜像内的集合一致（依赖安装层 digest 相同）；其中 11 个为 requirements.txt 直接依赖，其余为传递依赖及基础镜像自带的 pip。

## 附录 C：阶段结论边界声明

本报告只证明：在现有 Docker Desktop 环境，aihealth-rag:p26 成功构建、平台为 linux/amd64、镜像实际内容中 /app 构建上下文缓存已清理、业务源码 40/40 完整、非 root 用户与 Entrypoint/Healthcheck/依赖符合既有设计、p25 镜像完整保留、未发生未授权项目/Git 修改。

本报告不证明：RAG 镜像可以正确运行；RAG 服务可以启动或通过健康检查；索引/模型可以加载；检索功能可用；Go API 与 RAG 完成运行时集成；镜像不存在漏洞或内容级敏感信息。以上均需后续阶段单独授权并验收。

阶段结束，不自动进入下一阶段，不自动生成 PHASE28/PHASE29 任务，等待用户审核与单独授权。