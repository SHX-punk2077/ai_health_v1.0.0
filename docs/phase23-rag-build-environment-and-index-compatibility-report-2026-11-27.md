# PHASE 23 — RAG 构建环境方案评估与索引兼容性只读审查报告

- 日期：2026-11-27（Asia/Shanghai）
- 执行者：DSH（唯一执行者；未使用 Codex/Codex CLI）
- 阶段类型：**只读审查与方案评估，不是实施阶段**
- 阶段判定：**PASS**（只读审查完成；运行时加载、镜像构建、实际检索均**未**验证，见 §5.6 缺口清单）
- 唯一交付物：本报告（本阶段未修改任何既有项目文件）
- Prompt 来源：用户于 2026-11-27 给出的 PHASE 23 阶段 Prompt（本报告简称为“阶段 Prompt”）。该 Prompt 未给出阶段编号版本号与 SHA-256；本报告以其次序 §2–§10 的验收标准为依据。
- 工作区基线：仓库 D:\GoLand_workspace\Projects\ai_health，分支 main，HEAD ef7859d655683f63aad939193440bad2ac6e6aa4（只读）。
- 已读取并遵守：AGENTS.md、docs/AI-CODE-MAP.md、docs/DSH-CONTEXT-READING-PROTOCOL.md，以及 PHASE 15/16/21/22 历史报告。

> 本报告严格区分四类事实：**静态代码事实**（路径+行号）、**只读元数据事实**（文件大小/校验和/时间戳）、**历史报告结论**（注明来源）、**静态推断**。凡未实际加载或启动服务的结论，均在正文显式标注“静态推断/未运行时验证”。

---

## 1. A. 阶段摘要

### 1.1 阶段结论

1. **构建环境方案已完成评估**：PHASE 22 的阻塞是**官方 PyPI 下载吞吐不足**（宿主对同一 PyPI 文件只读 Range 探测约 23 KB/s；19.2 MB 的 jieba sdist 在约 15 分 54 秒内无 pip 日志更新），不是已证实的 Dockerfile 或 Python 编译错误。推荐方案为 **B（在最终 Linux Docker 环境/可信 Linux Docker 主机上按同一 Dockerfile 构建）**，备选方案为 **C（可信环境预取 linux/amd64 依赖缓存后离线构建）**；方案 D（第三方镜像）仅在用户明确批准并接受供应链风险时使用；方案 A（继续当前 Windows Docker Desktop）仅作为有足够长有界窗口时的兜底。
2. **索引兼容性已完成静态审查**：默认索引根 rag/data/indexes 下的 public/1..4 全部是 **legacy 纯向量索引**（各仅 faiss.index、id_map.json、manifest.json 三文件；indexKind 缺省为 vector；无 bm25.index；无 fingerprint），12 个索引目录的 manifest/id_map 结构自洽，按当前 checksum 公式复算全部匹配。混合索引产物存在于 indexes-step3b/3c/step4/step4fix，但**不在默认 RAG_INDEX_ROOT 挂载范围内**。
3. **BM25 缺失的失败链已静态核验**：Go 生产检索链只调用 RAG 的 hybrid 端点。若数据库 active 索引为 legacy 纯向量版本，registry.py:95-96 在 search_hybrid 中抛 INDEX_UNAVAILABLE，最终由 Go 映射为 70008/HTTP 503；若 active 为 hybrid 版本但当前挂载根下没有匹配的 bm25.index/目录或 checksum 不匹配，则在 artifacts.py:217-219/223-225/241-245 加载阶段即失败，同样 503。**在现有 deploy/docker-compose.yml 的只读挂载 + 默认根配置下，无论数据库 active 指向哪个已知版本，混合检索都无法成功**（静态推断；数据库 active 未连接核验）。
4. **Vector retrieval 可独立工作（静态）**：vector 路径不加载、不要求 BM25；legacy 索引在 _prepare 条件满足、manifest/checksum 与数据库记录一致、FAISS 二进制可读时可通过。**但 Go 侧没有 vector 客户端方法，生产业务不会走 vector 路径**，因此该“可独立工作”目前只是代码能力，不是线上可用的业务路径。
5. **PHASE 16 relevance gate 仍是 BLOCKED**，本阶段未做任何 relevance threshold 设计；BM25 缺失与 relevance gate 是两个独立问题（见 §4）。
6. 本阶段**未**构建 RAG 镜像、**未**启动 RAG/Go API/Web/MySQL/Redis、**未**执行检索、**未**重建或修改索引、**未**访问数据库、**未**调用 DeepSeek。RAG 镜像是否构建成功：**否（不存在 aihealth-rag 镜像）**；RAG 是否实际启动：**否**；RAG 是否实际检索成功：**否**；Go API 与 RAG 是否完成运行时集成：**否（仅代码层静态核验）**。

### 1.2 工作包 A（构建环境）结论

- 当前 Windows Docker Desktop 到官方 PyPI 的实际吞吐约 23 KB/s（PHASE 22 证据），pip 层在 jieba 处 15 分 54 秒无进展；即使 jieba 完成，numpy、onnxruntime、faiss-cpu 等 wheel 仍会消耗大量时间（PHASE 22 §7.2 已提示），在合理的有界窗口内完成概率低。
- 当前 Dockerfile 没有网络/镜像源相关配置（无 PIP_INDEX_URL、无 cache mount、无 hash 校验），因此“换环境无需改项目文件”是可行方向；瓶颈在宿主到上游的网络路径，不在 Dockerfile 实现。
- 推荐 B（Linux Docker 环境构建），备选 C（可信环境预取依赖缓存）；详见 §2。
- 本工作包只提交评估，未实施、未修改网络/依赖/项目配置。

### 1.3 工作包 B（索引兼容性）结论

- 现有默认 public 索引：faiss.index、id_map.json、manifest.json 三文件齐全，**bm25.index 全部缺失**；不同版本结构一致（12 个目录均已静态解析），但 rag/data/indexes 根下只有 4 个 legacy 版本，混合版本目录位于其他实验目录。
- vector retrieval 与 BM25 解耦；hybrid retrieval **强制**要求 BM25（registry.py:95-96），BM25 缺失时不会自动降级。
- Go 生产链只使用 hybrid（rag/client.go:34-38、172-181；knowledge_retrieval_service.go:150），没有检索模式开关，默认 rerank 关闭、hybrid_rrf 策略固定；错误最终以 HTTP 503 + body.code 70008 暴露给公开 AI chat API（response.go:41-51）。
- 兼容方案比较完成：A（改 Go 走 vector）、B（RAG 内部安全降级 vector）、C（为现有索引补 BM25）、D（重新生成完整索引）。C 受 Go API/数据库约束实际上不可行（active legacy 版本 bm25_path 为空且无法通过 API 补写）；D 是恢复“设计中的混合检索”的唯一受支持路径；A/B 属兼容性降级，会改变检索结果语义。推荐：**先按 D 重建混合索引恢复设计行为；如必须不重建，则采用 B（显式降级并标注）并保留 D 作为后续目标**，不推荐 A（改动 Go 业务检索路径且丢失 BM25 召回）。

### 1.4 未解决问题 / 缺口

| 编号 | 缺口 | 原因 | 影响 |
|---|---|---|---|
| G1 | 数据库当前 active 索引版本（id、checksum、bm25_path、scope）未核验 | 本阶段禁止访问 MySQL | §3.7 的结论只能条件化；运行时行为不能最终确定 |
| G2 | FAISS 二进制能否被当前 faiss-cpu 实际加载未验证；BM25 文件也未实际加载 | 本阶段禁止启动 RAG 服务/执行检索 | 只确认“静态自洽”，不能宣称“可加载成功” |
| G3 | 部署中的 RAG_INDEX_ROOT 与默认目录是否一致未在运行时核验 | 禁止启动容器/服务；compose 配置已静态确认 | 按 compose 静态配置推断，见 §3.7 |
| G4 | 混合索引目录 indexes-step3b/3c/step4/step4fix 与数据库历史记录的对应关系未核验 | 禁止 DB 访问；历史报告仅显示不同测试库 | 不能直接复用这些目录作为当前 RAG 根 |
| G5 | RAG 镜像未构建，Go-RAG 端到端集成未验证 | 阶段授权边界 | 本阶段不能给出运行时 PASS |
| G6 | 无当前阶段 Prompt 的编号/版本/SHA-256 记录 | 用户消息未提供 | 报告引用以用户消息为准，后续如提供编号需补记 |

### 1.5 状态矩阵

| 子项 | 状态 | 证据 |
|---|---|---|
| 工作包 A 候选方案比较 | **完成（静态）** | 本报告 §2.3 |
| 工作包 A 推荐/备选方案 | **完成** | §2.5 |
| 索引文件结构静态核验 | **完成（12 个目录）** | §3.1、附录 A |
| Vector retrieval 调用链 | **完成（静态）** | §3.3 |
| Hybrid retrieval 失败链 | **完成（静态）** | §3.4-§3.5 |
| Go API 实际检索模式 | **完成（静态）** | §3.6 |
| BM25 缺失影响范围 | **完成（条件化结论）** | §3.7 |
| 兼容性方案比较 | **完成** | §3.9 |
| 未授权修改/服务操作 | **未发生** | §5 |
| 运行时验证（加载/检索/镜像/集成） | **NOT VERIFIED（本阶段禁止）** | §5.6 |

---

## 2. B. 构建环境方案评估

### 2.1 PHASE 21/22 证据摘要

**PHASE 21（docs/phase21-docker-delivery-blocker-remediation-report-2026-11-27.md，CONDITIONAL PASS）**：
- 已建立 rag/Dockerfile（27 行，1,229 B，SHA-256 76ea6fe1…824e）、rag/.dockerignore（20 行，330 B，SHA 7c555967…7858），rag/app/main.py 端口改为 18082；api/web 镜像 aihealth-api:p21、aihealth-web:p21 已构建；RAG 镜像未构建。
- PHASE 21 原报告曾描述 RAG 构建“停在 apt Get:4、日志 34 行”——**该描述不准确**，PHASE 22 用原始日志已证明实际 apt 层完成并进入 pip 阶段。

**PHASE 22（docs/phase22-rag-docker-image-build-report-2026-11-27.md，BLOCKED）**：
- 构建命令：docker build --platform linux/amd64 -t aihealth-rag:p22 -f rag/Dockerfile rag，启动于 2026-11-27 21:36:11。
- PHASE 21 的 apt 层缓存复用：#6 DONE 438.9s；随后 #10 [6/8] RUN pip install 在 100.3s 时停在 Downloading jieba-0.42.1.tar.gz (19.2 MB)，自 21:36:12 到 21:52:05 约 15 分 54 秒无日志、无 pip 错误、无 Dockerfile 解析错误。
- 宿主对同一 PyPI 文件只读 Range 探测：30 秒 703,611 B，约 23,448 B/s；apt 日志 Fetched 10.1 MB in 7min 15s（约 23.2 kB/s），两者一致指向链路吞吐瓶颈。
- 构建客户端按有界规则停止；aihealth-rag:p22 未生成；未修改任何项目文件；构建上下文 410.62 kB；rag 目录 7,033 文件/1,638,554,320 B（模型与索引不进入上下文）。
- 基础镜像 python:3.12-slim 当前 digest：sha256:191083cdf6c7bda8c76158983163ead5d5cf7b77cf3033e805bb0f5296f51b4b（Python 3.12.16, linux/amd64）。
- **历史事实纠正引用**：PHASE 21 报告关于构建停滞阶段的描述不准确；PHASE 22 的原始日志是当前历史事实基线。本报告不修改 PHASE 21 原报告，仅标注其描述不准确，且不再将其作为技术判断依据。

**本次只读环境核验（2026-11-27，未构建/未运行/未清理）**：
- docker version：client/server 29.3.1，API 1.54，server os=linux/arch=amd64；Storage Driver overlayfs；HTTP/HTTPS Proxy 均为 http.docker.internal:3128（Docker Desktop 内建代理，属既有环境，未修改）；Registry Mirrors 为空。
- docker buildx ls：default 与 desktop-linux* 两个 builder 均 running，BuildKit v0.28.1，支持 linux/amd64。
- docker images：存在 aihealth-web:p21（77ca54ab0b53，78 MB）、aihealth-api:p21（ba47a304d958，60.8 MB）、aihealth-web:p20（931aa5d29903，75.8 MB）、python:3.12-slim（191083cdf6c7，179 MB）、golang/node/alpine/playwright 等基础镜像；**不存在 aihealth-rag 镜像**。
- docker system df：Images 10 个 9.919 GB（active 2）；Containers 1 个 4.096 kB；Local Volumes 24 个 562.2 MB；Build Cache 144 条 5.496 GB（其中 reclaimable 2.894 GB；本阶段明确禁止清理）。
- docker ps -a：仅 1 个约 8 小时前退出的旧容器 elegant_poitras（golang:1.27.4-bookworm，Exited (0)），非本阶段启动。
- 宿主机 Python 3.15.2 与 Python312 均存在，rag/.venv 存在（Windows 本地，仅作参考，不能替代 linux/amd64 构建）。

### 2.2 为什么当前环境无法在合理时间内完成依赖安装

1. **瓶颈定位为上游下载吞吐，而非 Dockerfile 错误**：apt 层与 PyPI 探测均约 23 KB/s（PHASE 22）；pip 停在 jieba sdist 下载阶段且无错误输出，说明不是解析/编译失败，而是网络读阻塞。
2. **依赖体量与下载方式**：rag/requirements.txt 14 行、11 个直接依赖，全部精确 pin（fastapi==0.115.6、uvicorn==0.32.1、pydantic==2.10.4、pypdf==5.1.0、httpx==0.28.1、python-multipart==0.0.20、numpy==2.5.5、onnxruntime==1.32.0、fastembed==0.9.1、faiss-cpu==1.16.0、jieba==0.42.1）。其中 jieba 0.42.1 仅有 sdist（19.2 MB 下载后还需本地构建），onnxruntime、faiss-cpu、numpy 等为大体量二进制 wheel。按 23 KB/s 估算，仅 19.2 MB 就需约 14 分钟，全部依赖（约百 MB 量级）需要数小时且受链路抖动影响，无法在“合理的有界窗口”内稳定完成。该量为下载量级估计，实际镜像层大小未测（本阶段禁止下载）。
3. **无缓存可复用**：Dockerfile 设置 PIP_NO_CACHE_DIR=1，pip 层没有 BuildKit cache mount；即使 apt 层已缓存，pip 层每次失败后重新开始（除非成功一次形成层缓存）。本机 pip 缓存存在但 Docker 构建未使用。
4. **当前 Docker Desktop 代理为内建转发**：HTTP/HTTPS Proxy 均为 http.docker.internal:3128，上游可用带宽仍受限；修改代理/DNS/网络配置属本阶段明令禁止，且未必能解决上游瓶颈。
5. **时间不确定性高**：PHASE 22 使用有界客户端停止构建是正确处置；继续重试需要更长窗口，但成功率仍取决于上游吞吐。

### 2.3 候选方案比较

评价维度按阶段 Prompt §4.2；表中“改项目文件/改 Dockerfile/改依赖版本/额外工具/维护成本/复现性”均指为完成最终 linux/amd64 镜像所需。

| 方案 | 是否改项目文件 | 是否改 Dockerfile | 是否改依赖版本 | 额外工具/环境 | 网络与供应链风险 | 构建复现能力 | 维护成本 | 最终 Linux 部署兼容性 | 额外授权 |
|---|---|---|---|---|---|---|---|---|---|
| **A. 当前 Windows Docker Desktop 继续构建** | 否 | 否 | 否 | 无（现有 Docker Desktop） | 仍为官方 PyPI + Docker Hub；HTTPS 源可信，但下载吞吐约 23 KB/s、易超时；无新增第三方源 | 中低：Dockerfile 与 pin 固定，但网络窗口不可控，失败重试代价高 | 高：需要长时间占用机器、可能多次重试；失败不产生镜像 | 兼容（linux/amd64 builder，产物即目标平台） | 需要显式 Docker build 授权（本阶段无） |
| **B. 具备稳定网络与 Docker Engine 的 Linux 构建环境** | 否 | 否 | 否 | 需要可用的 Linux Docker 主机/CI（当前未验证可用） | 通常仍用官方 PyPI + Docker Hub；风险取决于该主机信任边界与网络策略；不引入第三方包源 | 高：同一 Dockerfile+pin，环境差异小；可重复构建并记录基础镜像 digest | 低：一次配置，后续常规构建；若使用最终部署主机则产物本地可用 | 最高：与最终 Linux Docker 部署同平台/同引擎语义；避免镜像跨环境搬运 | 需要用户提供/授权该构建环境 + Docker build 授权 |
| **C. 可信环境预取 linux/amd64 依赖缓存，再离线构建** | 否（若把缓存放在构建上下文之外则项目文件不变；若放 rag/ 内则产生新文件） | **是**（需增加 COPY wheelhouse 或 --find-links 或 BuildKit cache/bind mount、可能增加 ARG） | 否（版本 pin 不变） | 需要可信 Linux 环境执行 pip download/pip wheel/wheelhouse 生成与校验工具 | 缓存来源仍应来自官方 PyPI；需记录 wheel 哈希/来源并校验，防止中间人/缓存污染；比 B 多一层缓存信任 | 高：一旦 wheelhouse 固定，可离线、可重复；但 wheelhouse 必须与 cp312/linux x86_64 匹配 | 中：需要维护 wheelhouse、需求变更时重新生成；缓存体积约百 MB 量级 | 兼容（若在正确平台生成 manylinux cp312 wheel；jieba 需 sdist 构建） | 需要 Dockerfile 修改授权 + 构建授权 + 缓存生成环境授权 |
| **D. 经明确批准的可信 PyPI 镜像/依赖代理** | 否（但通常需 Dockerfile 增加 ARG/PIP_INDEX_URL 才能生效） | **是**（当前 Dockerfile 无 ARG/index-url，必须改才能切换源） | 否 | 无需额外工具（pip 直接访问镜像） | 最高：镜像可返回被篡改/滞后的包，需单独安全评估、来源记录与哈希校验；引入非官方第三方依赖源 | 中：镜像可用性与内容保存策略不可控 | 中：镜像地址/证书/账号维护；镜像不可用会再次阻塞 | 兼容，但镜像来源可能影响供应链合规 | 需要用户明确批准镜像/代理 + Dockerfile 修改授权 + 构建授权 |

**方案 A 的补充判断**：如果用户愿意给一个足够长（例如数小时）的有界窗口，A 在零项目变更的前提下可能成功；但它不改变根因，失败后仍需重新下载，**不建议作为主方案**。

**方案 B 的补充判断**：若最终部署目标就是某台 Linux Docker 主机，直接在该主机按同一 Dockerfile 构建是语义上最正确、维护成本最低的方案；镜像无需经过 registry 或 save/load。当前是否具备该环境**未验证**，不能假设一定可用。

**方案 C 的补充判断**：Windows 本地 rag/.venv 的 wheel 为 win 平台，不能用于 linux 镜像；必须在 linux/amd64（或能生成 manylinux wheel 的可信环境）准备。jieba 0.42.1 无 wheel，缓存方案需要保留 sdist 并在镜像内编译，仍会执行 setup.py。

**方案 D 的补充判断**：项目现有约束优先“不引入不必要的第三方依赖源”，且本阶段 Prompt 明确要求“经过安全评估的依赖镜像方案”；默认不推荐，仅在用户明确选择可信镜像并接受供应链风险时采用。

### 2.4 供应链与网络安全分析

1. **基础镜像**：Dockerfile 使用 python:3.12-slim 标签（非 digest pin）。PHASE 22 记录的 digest 为 sha256:191083cdf6c7…51b4b；若追求更强复现性，未来可改为 digest pin，但本阶段不改 Dockerfile。当前本地该标签镜像已存在（179 MB），构建不依赖重新拉取。
2. **Python 依赖**：requirements.txt 全部精确版本 pin，但**没有 hash 锁定**（无 --require-hashes / 无 constraints hash）；因此“同版本但包内容被替换”的风险只能靠 PyPI HTTPS 与官方源信任缓解。该现状是既有实现，本阶段不修改。
3. **jieba sdist 风险**：pip install 会执行 sdist 的构建脚本（setup.py 路径），在构建容器内执行第三方代码；官方 PyPI 来源与固定版本是当前控制手段；若改用镜像/缓存，必须把“包内容完整性”纳入评估（建议未来加 hash）。
4. **第三方镜像风险**：镜像可能同步延迟、替换包、记录/劫持请求；用于毕业设计交付会增加不可控的供应链变量。除非用户明确批准且记录来源与校验方式，否则不应引入。
5. **网络配置**：本阶段禁止修改代理/DNS/防火墙/Docker Desktop 配置。现有 Docker Desktop 代理为内建转发，不属于需要修改的对象；换 Linux 构建环境时也应保持官方源直连，避免引入未知代理。
6. **构建缓存安全**：方案 C 的 wheelhouse 需要来源记录与哈希校验；方案 A 的 BuildKit 缓存只影响构建效率，不改变产物语义（但仍需确保最终镜像来自一次完整成功构建）。

### 2.5 推荐方案与备选方案

**推荐方案：B — 在具备稳定网络与 Docker Engine 的 Linux 构建环境（优先最终部署 Linux 主机）按现有 rag/Dockerfile 构建。**

理由（对应阶段 Prompt §4.3 的优先原则）：
1. 不改变业务依赖版本（requirements.txt 原样）、不改变 Python 运行时语义（python:3.12-slim + Dockerfile 原样）。
2. 不增加新的项目基础设施（无需 wheelhouse、无需镜像源、无需改 Dockerfile/Compose）。
3. 不引入第三方依赖源，供应链风险最低（官方 PyPI/Docker Hub）。
4. 构建结果可复现（同一 Dockerfile、同一 pin、同一平台；建议记录基础镜像 digest）。
5. 直接匹配最终 Linux Docker 部署环境，避免“开发机临时缓存”成为部署依赖。
6. 对用户操作负担最小（一次环境确认，后续常规构建命令）。

**备选方案：C — 在可信 Linux 环境预取依赖缓存后离线构建。**

适用条件：用户没有可用的 Linux Docker 构建环境，或 B 的网络仍不可用但可访问可信机器。需要：(a) 在可信 linux/amd64 环境用 pip download/pip wheel 生成 wheelhouse（含 jieba sdist 处理策略）；(b) 小改 Dockerfile 以 find-links/COPY 或 BuildKit cache mount 使用该缓存；(c) 记录每个文件来源与 SHA-256 并校验。该方案可在不改变依赖版本的前提下把构建从“在线下载”变为“本地安装”，但引入缓存维护成本与第二层信任，需要单独授权。

**不推荐为主方案**：
- A：根因未解，长时间窗口成功率不确定；仅在用户接受“有界长窗口 + 可能失败重试”时作为兜底。
- D：违反“不引入不必要第三方依赖源”原则，需要明确安全批准；仅当用户主动指定可信镜像时考虑。
- 其他变体（如把 Windows venv 依赖复制进镜像）不成立：平台 wheel 不兼容 linux/amd64，且会把依赖复制进项目/构建上下文，违反本阶段边界。

### 2.6 后续实施步骤（建议，本阶段未执行，需 PHASE 24 明确授权）

1. 用户确认选择 B 或 C，并提供/确认可用的 Linux Docker 环境（B）或可信缓存生成环境（C）。
2. 在目标环境获取当前仓库状态（注意 rag/ 为 untracked，需按实际文件内容传输，不能只靠 git clone；构建上下文排除 data/ 与模型/索引）。
3. 校验基础镜像：docker image inspect python:3.12-slim 的 digest 是否与 PHASE 22 记录一致（sha256:191083cdf6c7…51b4b）；若不一致，记录实际 digest 与差异，不擅自更换。
4. 构建命令（保持与 PHASE 22 相同的平台与 Dockerfile）：docker build --platform linux/amd64 -t aihealth-rag:p24 -f rag/Dockerfile rag，并将输出重定向到文件；使用有界窗口；**不修改网络/代理/DNS/镜像源**。
5. 构建成功后仅做镜像静态验收（docker image inspect、镜像内 python -c "import faiss, onnxruntime" 已在 Dockerfile 构建步骤执行；是否额外 docker run 验收属于 PHASE 24 授权范围，需明确）。
6. 不在开发机保留部署所需的临时缓存；镜像标签与 digest 记入报告；不执行 prune/清理。

所需授权（全部未获得，本阶段不得执行）：Docker build 授权；若选 B 的远程/部署主机访问授权；若选 C 的 Dockerfile 修改授权与缓存生成环境授权；若选 D 的第三方镜像安全批准。任何涉及网络配置修改的操作仍需单独授权，本阶段不包含。

## 3. C. 索引兼容性审查

### 3.1 索引文件结构静态核验（rag/data/indexes）

**核验方式**：只读列举目录、读取 manifest.json/id_map.json 元数据、按 artifacts.py:70-79 的公式复算 checksum；未加载 FAISS、未读取模型权重、未启动服务。核验时间 2026-11-27。

默认索引根 rag/data/indexes/public 下四个版本（均为 2026-11-22 14:08–14:12 生成，目录总 12 个文件/124,566 B）：

| 版本 | faiss.index | id_map.json | manifest.json | bm25.index | chunkCount | manifest.indexKind | fingerprint | checksum 复算 |
|---|---|---|---|---|---|---|---|---|
| public/1 | 24,762 B | 2,567 B | 424 B | **缺失** | 12 | 缺省（按代码为 vector） | 无（legacy） | **匹配** manifest.checksum |
| public/2 | 30,930 B | 3,170 B | 424 B | **缺失** | 15 | 缺省（vector） | 无 | 匹配 |
| public/3 | 30,930 B | 3,176 B | 424 B | **缺失** | 15 | 缺省（vector） | 无 | 匹配 |
| public/4 | 24,762 B | 2,573 B | 424 B | **缺失** | 12 | 缺省（vector） | 无 | 匹配 |

补充核验：4 个 legacy manifest 的 indexVersionId 与 id_map.indexVersionId 一致，faissId==chunkId 全部成立、chunk_id 唯一（12/15/15/12）；dimension=512、embeddingModel=BAAI/bge-small-zh-v1.5、metric=cosine、indexType=IndexIDMap2(IndexFlatIP)、faissVersion=1.16.0、builtAt 为 ISO 时间；无 bm25File、无 fingerprint 字段。

**混合索引目录（存在，但不在默认索引根之下）**：

| 目录 | 文件数 | bm25.index 大小 | chunkCount | indexKind | fingerprint | checksum 复算 |
|---|---|---|---|---|---|---|
| rag/data/indexes-step3b/public/3 | 4 | 7,319 B | 12 | hybrid | 有 | 匹配 |
| rag/data/indexes-step3b/public/4 | 4 | 8,617 B | 15 | hybrid | 有 | 匹配 |
| rag/data/indexes-step3b/public/5 | 4 | 8,975 B | 15 | hybrid | 有 | 匹配 |
| rag/data/indexes-step3b/public/6 | 4 | 7,691 B | 12 | hybrid | 有 | 匹配 |
| rag/data/indexes-step3c/public/1 | 4 | 8,617 B | 15 | hybrid | 有 | 匹配 |
| rag/data/indexes-step3c/public/2 | 4 | 13,991 B | 30 | hybrid | 有 | 匹配（faiss 61,770 B） |
| rag/data/indexes-step4/public/1 | 4 | 8,617 B | 15 | hybrid | 有 | 匹配 |
| rag/data/indexes-step4fix/public/1 | 4 | 8,617 B | 15 | hybrid | 有 | 匹配 |

混合 manifest（1,112 B）包含：indexKind=hybrid、bm25File=bm25.index、fingerprint（model_optimized.onnx sha256=1294ea4b…ad38、tokenizer.json sha256=48cea5d4…fae26、maxLength=512、preprocessVersion=v1）、bm25 配置快照（format=bm25-json、formatVersion=1、k1=1.5、b=0.75、tokenizerVersion=jieba-0.42.1、preprocessVersion=v1）。

**Manifest 必需字段（rag/app/index/artifacts.py:132-162）**：indexVersionId、scope、embeddingModel、dimension、metric、indexType、chunkCount、faissFile、idMapFile、checksum、builtAt；Legacy 允许缺 indexKind（默认 vector）；hybrid 另要求 bm25File=="bm25.index" 且 bm25 为对象。缺字段/文件名不符/metric 或 indexType 不符 → 直接拒绝加载。

**四级区分（严格按阶段 Prompt §5.2.A）**：

| 级别 | public/1..4 事实 | 说明 |
|---|---|---|
| 文件存在 | **是**（各 3 个运行时文件；无 bm25.index） | 只读目录列举与大小确认 |
| 文件可解析 | **是**（manifest/id_map JSON 解析成功，checksum 复算匹配） | 静态解析，未加载 FAISS 二进制 |
| 文件符合当前代码要求 | **是（legacy vector 分支）**：三文件齐全、字段齐全、metric/indexType 正确、checksum 与 manifest 一致、indexKind 缺省走 vector；fingerprint 缺失被允许为 legacy（fingerprint.py:64-70） | 若数据库 expected_checksum 与 manifest.checksum 一致，则满足 load_index 的前置条件（静态推断） |
| 文件可实际加载 | **未验证** | 本阶段禁止启动服务/加载 FAISS/加载模型；不能宣称加载成功 |

### 3.2 不同索引版本之间的结构差异

1. **legacy 与 hybrid 差异**：hybrid 额外有 bm25.index、manifest.indexKind=hybrid、bm25File/bm25 配置快照、fingerprint；checksum 公式在 faiss+id_map 基础上追加 bm25 行（artifacts.py:70-79）。legacy 只有两件套公式。
2. **版本号跨实验目录复用**：例如 rag/data/indexes/public/3（legacy，chunkCount 15）与 indexes-step3b/public/3（hybrid，chunkCount 12）都是 version 3，但内容与 checksum 不同。若把 RAG_INDEX_ROOT 切到实验目录或数据库记录与目录不对齐，checksum 比对必然失败。
3. **fingerprint**：legacy 无 fingerprint（加载时 fingerprintStatus="legacy"，仅接受）；hybrid 有严格指纹，模型/分词器/预处理不一致会拒绝加载（fingerprint.py:94-110）。
4. **indexes-step3b 内部版本 3/4/5/6 与默认根 1..4 部分同号**：目录不是同一命名空间，不能据版本号推断对应关系。

### 3.3 Vector retrieval 调用链（静态）

请求路径：RAG API POST /internal/v1/retrieval/vector（rag/app/api/routes.py:228-240，需要内部 token）→ IndexService.search（rag/app/services/index_service.py:224-271）：

1. **校验参数**：query 非空、top_k 范围（index_service.py:179-193 一带）。
2. **_prepare**（index_service.py:179-203）：调用 Go 侧 GET /internal/v1/knowledge/index/versions/active?scope=public；无 active → index_unavailable（194-195）；active.embeddingDimension/embeddingModel 与当前 settings 不一致 → index_unavailable（196-202）。
3. **_load**（index_service.py:205-215）：将 active 的 indexVersionId/status/checksum/scope/faissPath/bm25Path 传给 ActiveIndexCache.get。
4. **registry.load_index**（rag/app/index/registry.py:139-208）：expected_checksum 必须非空（155-156）；stored faissPath 必须等于 scope/version_id/faiss.index（157-160）；verify_artifacts（163-169，artifacts.py:205-246：三文件存在、manifest/id_map 解析、版本/scope/chunkCount/dimension/embeddingModel 一致、compute_checksum==manifest.checksum、DB expected_checksum==manifest.checksum）；check_fingerprint（170；legacy 允许）；read_faiss_index（171；faiss_index.py:52-61）；validate_index（172；维度与 ntotal）。**仅当 manifest.indexKind=="hybrid" 才检查并加载 bm25（177-194）；legacy 分支完全不触碰 BM25。**
5. 编码 query（encoder.encode_query）后 LoadedIndex.search（registry.py:75-77，仅 FAISS）。
6. **_validate_refs** 回表：调用 Go POST /internal/v1/knowledge/index/chunks/validate（rag/app/clients/go_client.py:193-201；index_service.py:224-271 内），过滤已删除/失效 chunk。
7. 返回 {score, content} 等字段。

**结论**：vector retrieval **不依赖 BM25**，存在独立 FAISS 加载路径；BM25 缺失不影响 vector 路径（legacy 分支根本不检查 bm25.index）。前提是数据库 active 行存在、其 embeddingModel/Dimension 与 settings 一致、且数据库 checksum 与 manifest/文件内容一致（G1/G2 未验证）。Go 侧**没有** vector 客户端调用方法（rag/client.go:34-38 仅 hybrid/rerank/status），所以该路径目前不是 Go 业务的生产路径。

### 3.4 Hybrid retrieval 调用链与失败链（静态）

请求路径：POST /internal/v1/retrieval/hybrid（rag/app/api/routes.py:243-258，需要内部 token）→ IndexService.search_hybrid（rag/app/services/index_service.py:325-376）：

1. _prepare（同 §3.3：要求 active 存在、模型一致）。
2. _load → ActiveIndexCache.get（rag/app/index/registry.py:211-261）：要求 status=="active"（240-241）；缓存 key=(version_id, checksum, bm25Path)（242）；未命中 → load_index。
3. load_index（registry.py:139-208）：
   - **legacy 分支**：indexKind 非 hybrid，不检查 bm25，LoadedIndex._bm25 为 None，加载成功（静态推断：checksum/DB 条件满足时）。
   - **hybrid 分支**：要求 stored bm25Path==scope/version_id/bm25.index 且 read_bm25 成功（177-194）；任何 bm25 元数据/参数/文档不一致直接 index_unavailable（rag/app/index/bm25.py 的读取校验）。
4. encoder.encode_query → LoadedIndex.search_hybrid（registry.py:84-123）：
   - **若 _bm25 is None：立即 raise index_unavailable("当前 active 索引不含 BM25 产物，请先重建为混合索引")（registry.py:95-96）**——这是 legacy active 索引在 hybrid 请求下的确切失败点，发生在向量检索之前，不会返回部分结果。
   - 若 BM25 存在：先 FAISS search（search），再 bm25_search，再 rrf_fuse（99-104）；融合结果 ID 不在 id_map → index_unavailable。
5. 成功时经 Go chunks/validate 回表，响应包含 indexKind/fingerprintStatus/rrfK/faissTopN/bm25TopN/candidateCount；未命中通道为 null（index_service.py:379-393），不伪造 BM25 数值。

**静态语义**：hybrid retrieval **强制**要求 BM25；BM25 缺失不会自动降级为 vector，也不会返回部分结果。

### 3.5 错误传播完整路径

以 legacy active + 生产 Go 链路为例（静态推断；标注了每层证据）：

| 层 | 位置 | 行为 |
|---|---|---|
| RAG 路由 | rag/app/api/routes.py:243-258 | POST /internal/v1/retrieval/hybrid，Depends(require_internal_token)；无 token 401 AUTH_FAILED（routes.py:65-75 fail-closed） |
| RAG 服务 | rag/app/services/index_service.py:325-376 | _prepare/_load，调用 registry LoadedIndex.search_hybrid |
| RAG 失败点 | rag/app/index/registry.py:95-96 | raise index_unavailable（缺失 BM25） |
| RAG 错误构造 | rag/app/utils/errors.py:89-90 | RagError("INDEX_UNAVAILABLE", HTTP 503, "索引不可用…") |
| RAG HTTP 序列化 | rag/app/main.py:56-61 | 捕获 RagError → JSON {code, message, detail} + 对应 HTTP status（503） |
| Go HTTP 客户端 | backend/internal/rag/client.go:209-265 | do()：非 2xx → 解析 {code,message} → 返回 *APIError{StatusCode:503, Code:"INDEX_UNAVAILABLE"}；token 只放 X-Internal-Token |
| Go 检索服务 | backend/internal/service/knowledge_retrieval_service.go:149-156 | Hybrid 返回 err → classifyHybridFailure（446-456：无 INDEX_UNAVAILABLE 特判，归 hybrid_failed）→ logRetrieval → mapHybridFailure |
| Go 错误映射 | backend/internal/service/knowledge_retrieval_service.go:434-444 | ErrTimeout/DeadlineExceeded→70009；ErrUnavailable→70008；default（含 APIError 503）→errcode.ErrRAGUnavailable（70008，HTTP 503） |
| Go 业务层 | backend/internal/service/ai_service.go:249-267 | 非紧急：logChat failed retrieval_error + mapRetrievalError（769-775：errcode 原样返回）→ Chat 返回错误；紧急：safetyFallback("retrieval_error") |
| 公开 API 出口 | backend/internal/handler/ai_handler.go:98-110 + backend/internal/pkg/response/response.go:41-51 | response.Fail：errcode.HTTPStatus>0 优先 → HTTP 503 + body {code:70008, message:"RAG 检索服务不可用"} |
| 内部检索 API | backend/internal/handler/knowledge_retrieval_internal_handler.go:43-73 | 同样按 errcode HTTPStatus 输出 503/504（路径受内部 token 保护） |

**注意**：hybrid 失败发生在 rerank 之前，因此**不会**触发 rerank 的 RRF 降级（degradeToRRF 只在 rerank 失败/非法时触发，knowledge_retrieval_service.go:222-243、458-484）。最终业务层会以 503 暴露错误，而不是返回空证据或降级答案（除非紧急症状走 safetyFallback）。

### 3.6 Go API 当前实际使用的检索模式

- **唯一生产检索调用**：AIService.Chat（backend/internal/service/ai_service.go:255）→ KnowledgeRetrievalService.Retrieve → rag.Client.Hybrid（knowledge_retrieval_service.go:150）。RAG 客户端只实现 Hybrid/Rerank/Status（rag/client.go:34-38、172-206），**没有 vector 或 bm25 客户端方法**。
- **无检索模式开关**：config.go:309-323 的 RAGConfig 只有 BaseURL/InternalToken/Timeout/RerankEnabled/RerankMaxCandidates/RerankTopK/RerankMaxTopK/MaxQueryChars；没有 vector/hybrid 模式字段。默认（config.go:335-372）：BaseURL=http://127.0.0.1:18082、Timeout=10s、RerankEnabled=false（Step4 起默认关闭，因 CPU 约 1.1 s/请求；默认走 FAISS+BM25+RRF）、RerankTopK=5、RerankMaxCandidates=20、MaxQueryChars=500；AI.RetrievalTopK 默认 5、上限 10（config.go:281-285）。
- **环境变量覆盖范围**：仅 AIH_RAG_BASE_URL、AIH_RAG_INTERNAL_TOKEN、AIH_RAG_RERANK_ENABLED（config.go:427-434）；**没有**环境变量可切换检索模式或索引根（RAG 的索引根由 RAG 侧 RAG_INDEX_ROOT 控制，compose 固定为 /app/data/indexes）。
- **部署配置**：deploy/docker-compose.yml 的 api 服务 AIH_RAG_BASE_URL=http://rag:18082、双向内部 token 必填（83-85）；rag 服务 RAG_INDEX_ROOT=/app/data/indexes、模型/索引只读挂载（106-117）。
- **不同业务入口**：公开 AI chat（/api/v1/ai/chat）与 agent chat（/api/v1/ai/agent/chat）。backend/internal/service/ai_agent_service.go:94-104 的知识问答意图最终调用 s.ai.Chat，仍走同一 hybrid 检索链；个人健康意图（ai_agent_service.go:106-139）走 health.Build + s.ai.ChatWithSensitiveContext，运动意图（ai_agent_service.go:142-174）走 sport.GenerateRecommendation + ChatWithSensitiveContext，这两类不经过 RAG 检索。内部知识检索端点（backend/internal/router/v1_internal.go:31-33）复用同一 KnowledgeRetrievalService，受内部 token 保护。因此不同业务入口最终共享唯一 hybrid 检索路径，没有独立的 vector 业务入口。
- **业务层对 indexKind/fingerprintStatus 不敏感**：Go 只在 HybridResponse 解析这两个字段（client.go:96-112），knowledge_retrieval_service.go 不读取；因此即使 RAG 未来返回 indexKind=vector，Go 也不会因此报错（但当前 RAG 不会降级）。

### 3.7 BM25 缺失影响范围

**条件矩阵**（静态推断；G1 未验证）：

| 数据库 active 状态 | 默认索引根内容（本阶段实测） | RAG 加载/检索静态结果 | 业务结果 |
|---|---|---|---|
| legacy vector 版本（bm25_path 为 NULL/空），checksum 与 manifest 一致 | 对应 public/1..4 目录存在、checksum 复算匹配 | load_index 走 vector 分支成功（静态）；hybrid 请求在 registry.py:95-96 raise index_unavailable | Go hybrid → 503/70008；vector 请求本可工作但 Go 不调用 |
| hybrid 版本，但默认根无对应目录 | 默认根仅 1..4 legacy，且无 bm25 | verify_artifacts 三文件缺失（artifacts.py:217-219）→ index_unavailable | 503/70008；vector 也无法加载该版本 |
| hybrid 版本，默认根存在同名目录但为 legacy 内容 | 如 DB 指向 version 3 hybrid，而默认根 public/3 是 legacy | manifest 解析后 compute_checksum（含 bm25）与文件实际不符/无 bm25 → artifacts.py:223-225/241-245 → index_unavailable | 503/70008 |
| legacy 版本但 DB expected_checksum 与目录不一致（目录/DB 不同步） | 例如实验目录同号不同内容 | verify_artifacts DB checksum 比对失败（artifacts.py:244-245）→ index_unavailable | 503/70008（vector 也不可用） |
| 无 active 版本 | — | _prepare 返回 index_unavailable（index_service.py:194-195） | 503/70008 |

**关键结论**：在现有 deploy/docker-compose.yml 配置（RAG_INDEX_ROOT=/app/data/indexes，只读挂载 rag/data/indexes）下，默认根只有 legacy 版本，**没有任何已知数据库 active 状态能使 hybrid 检索成功**；最乐观情况（active legacy 且 DB checksum 匹配）也只在 registry.py:95-96 处失败。这是**静态推断**，仍需 G1 的数据库核验和 G2 的运行时验证。

**BM25 缺失是否导致 hybrid retrieval 失败**：是，确定性失败，且不是“结果质量下降”，而是整个请求失败（503）。**vector retrieval 是否可独立工作**：代码层可以（不加载 BM25），但（a）需要 DB active/checksum/模型一致；（b）Go 生产链不调用 vector；（c）本阶段未运行时验证。**是否必须重新生成 BM25 索引才能恢复混合检索**：是，除非修改代码接受降级（方案 B）或改变业务检索模式（方案 A）；仅补文件而不重建整版不可行（见 §3.9 方案 C）。

**错误暴露为 503 的确认**：业务层最终经 response.Fail 以 HTTP 503 + body.code=70008 暴露（§3.5 表末行）；内部检索端点同样 503（knowledge_retrieval_internal_handler.go:64-72）。若紧急症状触发 safetyFallback，则不会向用户抛 503 而是返回安全兜底答复（ai_service.go:257-262）；这是既有安全设计，不属于本阶段问题。

### 3.8 现有索引的其他兼容性风险

1. **默认根只有 legacy 索引，混合产物孤立在实验目录**：indexes-step3b/3c/step4/step4fix 不在 RAG_INDEX_ROOT 挂载范围内；即使数据库历史记录指向 hybrid 版本，当前部署看不到其 bm25.index（需改 compose 或索引根，属未授权变更）。
2. **版本号跨目录复用**：同名 version 在不同实验目录内容不同（如 public/3 与 step3b/public/3），切换根或 DB/目录不对齐会导致 checksum 不匹配（artifacts.py:241-245）而加载失败。
3. **compose 索引挂载为只读（:ro，deploy/docker-compose.yml:117）**：RAG 的 POST /internal/v1/index/build 需要写 root/.tmp 并 rename target（rag/app/index/builder.py:104、194-196），在部署容器内必然失败；仓库也没有任何 Go/脚本调用该构建端点（Go 只提供 create-version/build-result/activate/fail 内部端点；历史 PHASE 6 Step 3A 报告 :298 用 curl 手动触发），因此“在线重建”在现有部署形态下不可用，重建必须另外安排可写索引根（临时 rw 挂载/独立容器/本地 venv）并单独授权。
4. **builder 拒绝覆盖已存在版本目录**（rag/app/index/builder.py:101-103 index_conflict）：若数据库重置后新版本 id 落回 1..4，而默认根已存在 public/1..4，重建会安全失败（不会覆盖），需要新的 version id 或新的索引根。
5. **无法通过 Go API 给 legacy active 版本补 BM25**：backend/internal/repository/knowledge_repo.go:450-500 ActivateIndexVersion 要求目标版本 status=building 且 FAISS/BM25/checksum 均非空（463-471）；backend/internal/service/knowledge_index_service.go:130-167 UpdateBuildResult 只允许 building 版本；已 active 的 legacy 行 bm25_path 为空，没有受支持的补写入口（直接改 DB/索引文件属未授权写操作）。
6. **健康检查不反映索引就绪**：RAG /health（rag/app/api/routes.py:88-107）只返回进程/版本/rerank 状态，不检查 active 索引或 BM25；compose healthcheck 只依赖 /health，因此容器可显示 healthy 而 hybrid 检索 503。
7. **legacy 索引不校验模型指纹**：fingerprint 缺失被接受为 legacy（rag/app/index/fingerprint.py:64-70），只靠 embeddingModel/dimension 名字校验；若模型文件被替换但同名同维，静态无法发现（既有设计降级，不是本阶段修改项）。
8. **索引文件与数据库切片可能不同步**：检索结果需经 Go chunks/validate 回表；若索引引用的 chunk 已删除，结果会被过滤，可能触发“无证据”路径（不是 503，但业务效果下降）。本阶段未连库验证同步性。
9. **缺失基于索引的构建/运维编排**：Go 无触发 RAG 构建的客户端；RAG 构建端点需手工 curl + 内部 token；部署 compose 无构建 job；恢复混合索引的操作路径缺少文档化的一键流程，后续需要固化（属 PHASE 25 建议）。

### 3.9 兼容性方案比较

| 方案 | 需要改哪些代码 | 是否重建索引 | 检索结果变化 | 引用机制/无证据保护 | 数据库/外部服务 | Migration | 数据丢失/覆盖风险 | 测试与验收难度 |
|---|---|---|---|---|---|---|---|---|
| **A. 保持索引与代码，Go 改用独立 vector retrieval** | Go：rag client 增加 Vector 方法；KnowledgeRetrievalService 增加/切换 vector 调用；可能需配置或固定策略；检索响应/元数据适配（无 bm25 字段） | 否 | **明显变化**：失去 BM25 关键词召回与 RRF 融合，排序/证据集合改变；rerank 输入字段（faiss only）需适配 | 引用与回表校验不变；空结果/无证据保护不变 | 需要 RAG 服务与 MySQL（Go 服务本就依赖）；无新增外部服务 | 无 | 无索引覆盖风险 | 中高：需新增单测/集成测试并重新评估检索质量；影响 AI 答案证据 |
| **B. 不重建索引，RAG hybrid 在 BM25 不可用时显式安全降级为 vector** | RAG：registry.py search_hybrid 增加降级分支（_bm25 None → self.search），响应 indexKind/降级标志；index_service 响应与日志；Go 侧已可容忍 null bm25 字段与 indexKind 变化（client.go:80-112 解析但不读取），但建议在 RetrievalMeta/日志标注 degraded，便于观测 | 否 | **变化**：与 true hybrid 相比排序/召回不同；但不至于 503；需明确这是降级模式 | 引用/回表不变；无证据保护不变；PHASE 16 relevance 机制不变（不解决 relevance gate） | 仅需现有 RAG+Go+DB | 无 | 无索引覆盖 | 中：RAG 单测覆盖降级分支（现有 tests 已覆盖 hybrid/vector 路径，需新增“无 BM25 降级”用例）；属行为变更，需要阶段授权 |
| **C. 为现有索引补充 BM25 文件（不重建 FAISS）** | 理论上需生成与现有 id_map/chunk 集完全一致的 bm25.index，并让 manifest 变为 hybrid、checksum 改为含 bm25 的公式；但 active legacy 行 bm25_path 为空且 API 不允许更新 active/building 之外的版本 | **实际上需要重建整版或直接改 DB/索引文件** | 若实现：排序变为 hybrid | 引用不变 | 需要能访问索引文件与 DB 的正确写入路径 | 可能需要 DB 更新（当前无受支持接口） | **高**：manifest/checksum/DB 不一致会导致加载失败；直接改文件/DB 属未授权且易破坏一致性 | 高：需离线工具 + 严格校验；不建议 |
| **D. 重新生成完整混合索引（新建版本 → 构建 → 激活）** | 不需要改业务代码（现有 builder 生成 hybrid；Go 已支持 bm25_path/checksum） | **是**：RAG builder 重新计算 FAISS+BM25 并写新版本目录 | **恢复设计行为**；若文档/chunk 相同，向量部分确定性较高；BM25 新通道会改变最终排序（这是预期目标） | 引用与回表机制不变；无证据保护不变 | 需要 RAG 服务（含模型）、Go API、MySQL、可写索引根；不需要新增外部服务 | 无新 Migration：knowledge_index_version 已有 bm25_path 列（backend/migrations/000005_knowledge_base.up.sql:81-105；测试覆盖激活要求 bm25_path，knowledge_index_service_test.go:435、473） | 低：builder.py:101-103 拒绝覆盖已有目录、失败清理 tmp、发布后校验；但需新 version id 避免与 public/1..4 冲突；不会覆盖现有 legacy 目录 | 中：现有 RAG build/index 测试与 Go 激活测试可复用；需要运行时验收（把日志、构建报告、校验和、检索结果纳入验收） |

**推荐实施方案**：
1. **恢复设计行为优先选 D**：在不改业务代码/依赖版本的前提下新建索引版本并重建混合索引，这是唯一能恢复“hybrid_rrf 设计路径”且不降低检索质量的受支持方式。前置条件：可写索引根（compose 当前 :ro，需方案授权）、RAG 镜像或可运行 RAG 环境、Go+MySQL 可用、内部 token；注意新 version id 与现有 public/1..4 目录冲突时 builder 会安全失败（需先有新的 DB 版本 id 或临时根目录）。
2. **若阶段目标要求“不重建索引、不修改索引文件”的即时兼容**：选 B（RAG 内部显式降级）而不是 A。理由：只改 RAG 一个失败点，改动小、可测试、保留 Go 生产链合同（HybridResponse 已允许 BM25 字段为空；Go 不读取 indexKind）；A 需要改 Go 业务检索路径且直接改变业务语义，影响面更大。B 必须显式返回降级标识并记录日志/指标，避免“静默降级”掩盖索引不完整；同时 B 不解决 PHASE 16 relevance gate，也不能被描述为“修复索引”。
3. **不推荐 C**：受 Go 索引版本状态机限制，实际会退化为直接改 DB/文件或重建整版，风险高于 D。
4. 无论选 B 或 D，都**不能**把 BM25 分数当作 relevance threshold，也不能声称解决 PHASE 16（见 §4）。

## 4. D. PHASE 16 独立状态

1. **PHASE 16 RAG evidence relevance gate 仍然 BLOCKED**（docs/AI-CODE-MAP.md 中 PHASE 16 状态为 BLOCKED；docs/phase16 历史报告未改变）。本阶段没有设计、实现或校准任何相关性判定机制，没有标注数据，没有设定 relevance threshold。
2. **本阶段未解决 relevance gate**：现有检索代码中不存在最低相似度阈值或相关性分类器；混合检索只有 RRF 融合与条数截断（registry.py:99-104、index_service.py 按 top_k 截断）；BM25 仅过滤 score>0（bm25.py:103-126），这不是相关性判定。本次复核与 PHASE 15 报告 :226-227 的记录一致。
3. **BM25 缺失不能等同于 relevance gate 问题**：
   - BM25 缺失是**索引产物不完整/与加载逻辑不兼容**导致的**检索可用性失败**（hybrid 请求直接 503，不返回任何证据）。
   - relevance gate 是**检索可用但证据相关性无法可靠判断**的质量与校准问题，涉及标注、阈值/判定机制、评测集与校准流程。
   - 补齐/重建 BM25 只会恢复关键词召回通道（混合检索可用），**不会**产生相关性判定机制，也不能改善“证据是否真正相关”的判断能力。因此禁止声称“补充 BM25 即可解决 PHASE 16”。
4. 本阶段**不改变** PHASE 16 的冻结状态，也不把 BM25 分数（或 RRF 分数）当作 relevance threshold 的建议来源；若后续需要 relevance 工作，必须作为独立阶段立项并单独授权。

## 5. E. 操作边界证明

### 5.1 本阶段检查的文件（全部只读）

**规范与历史报告**：AGENTS.md、docs/AI-CODE-MAP.md、docs/DSH-CONTEXT-READING-PROTOCOL.md、docs/phase15-rag-quality-audit-report-2026-11-27.md（相关行）、docs/phase16 相关报告（相关行）、docs/phase21-docker-delivery-blocker-remediation-report-2026-11-27.md、docs/phase22-rag-docker-image-build-report-2026-11-27.md、docs/phase6-step3a/3b/4 报告（仅相关行）。

**RAG 源码与配置**：rag/Dockerfile、rag/.dockerignore、rag/requirements.txt、rag/app/main.py、rag/app/config.py、rag/app/api/routes.py、rag/app/utils/errors.py、rag/app/services/index_service.py、rag/app/index/registry.py、rag/app/index/artifacts.py、rag/app/index/builder.py、rag/app/index/bm25.py、rag/app/index/faiss_index.py、rag/app/index/fingerprint.py、rag/app/index/paths.py、rag/app/clients/go_client.py。

**Go 源码**：backend/internal/rag/client.go、backend/internal/service/knowledge_retrieval_service.go、backend/internal/service/ai_service.go、backend/internal/service/ai_agent_service.go、backend/internal/service/knowledge_index_service.go、backend/internal/repository/knowledge_repo.go、backend/internal/handler/ai_handler.go、backend/internal/handler/knowledge_retrieval_internal_handler.go、backend/internal/pkg/response/response.go、backend/internal/pkg/errcode/errcode.go（相关行）、backend/internal/config/config.go、backend/internal/bootstrap/app.go、backend/internal/router/v1_ai.go、backend/internal/router/v1_internal.go、backend/migrations/000005_knowledge_base.up.sql；以及 backend/internal/rag/client_test.go、backend/internal/service/knowledge_retrieval_service_test.go、backend/internal/service/knowledge_index_service_test.go、backend/internal/router/knowledge_retrieval_http_test.go（相关断言）；rag/tests/test_retrieval.py、rag/tests/test_index.py、rag/tests/test_bm25.py（相关用例）。

**部署与索引元数据**：deploy/docker-compose.yml、rag/data/indexes/public/{1,2,3,4} 下 manifest.json 与 id_map.json、rag/data/indexes-step3b|step3c|step4|step4fix 下各 manifest.json 与 id_map.json（仅元数据；未读取模型权重、未读取健康/用户数据、未读取 .env 或密钥）。

### 5.2 是否修改既有文件

- **没有修改任何既有文件**。本阶段唯一文件系统变更是**新增本报告**：docs/phase23-rag-build-environment-and-index-compatibility-report-2026-11-27.md。
- 未修改 Dockerfile、.dockerignore、requirements.txt、Compose、RAG 源码/索引/manifest、Go 源码/配置/测试、Migration、.env。
- 未创建、删除、覆盖任何索引文件（rag/data/indexes 与实验索引目录均只读访问；未执行构建脚本，未产生 .tmp 索引目录）。
- 未执行任何 Git 写操作（add/commit/reset/restore/clean/stash/worktree 均未执行）；Git 仅只读查询。

### 5.3 未执行的操作（明确清单）

- 未执行 docker build / docker run / docker compose up/down / docker system prune / docker image prune / docker builder prune。
- 未启动或停止任何容器、服务、进程；未启动 MySQL、Redis、RAG、Go API、Web。
- 未执行 SQL、Migration、AutoMigrate、Seed；未访问 MySQL；未访问 Redis DB0/DB1/DB15。
- 未执行 RAG 检索请求（vector/hybrid/bm25/rerank 均未调用）；未执行 RAG 索引构建端点。
- 未下载依赖包、基础镜像或模型；未做新的 PyPI Range 探测（PHASE 22 数据复用）。
- 未修改 pip index、apt 源、HTTP/HTTPS 代理、DNS、防火墙、Docker Desktop 配置或系统权限。
- 未调用真实 DeepSeek API 或任何外部 LLM API。
- 未读取模型权重、健康数据、用户数据、.env、密码、JWT Secret、API Key、证书私钥。
- 未清理任何容器、镜像、卷、网络、缓存或目录；未清理工作区 dirty/untracked 文件；未触碰 backend/.tmp、backend/.gobuild、go_newcache、go_newtmp、go_tmp_r1、D:\tmp_go_dsh。
- 未修改 PHASE 21 原报告或任何历史报告；对 PHASE 21 不准确描述的纠正只体现在本报告的引用说明中。
- 未自动开始下一阶段。

### 5.4 Git HEAD 与工作区前后状态

| 项目 | 写报告前（2026-11-27） | 写报告后（报告写入后实测） |
|---|---|---|
| 分支 | main | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain 条目数 | 227（60 modified + 167 untracked） | 228（60 modified + 168 untracked） |
| git status --porcelain -uall 条目数 | 7,111（60 modified + 7,051 untracked） | 7112（60 modified + 7052 untracked） |
| docs/phase23-*.md | 不存在 | 存在（新增唯一文件） |

说明：工作区在本阶段前即高度 dirty（大量既有 modified 与 untracked，含 rag/ 整体 untracked），本阶段未改变既有条目；报告新增使 porcelain 与 -uall 各 +1，属预期且是唯一变化。详细文件清单与哈希见附录。

### 5.5 服务、数据库与外部调用状态

- 容器：docker ps -a 仅见 1 个约 8 小时前退出的旧容器 elegant_poitras（golang:1.27.4-bookworm，Exited (0)），非本阶段启动；本阶段未创建/启动/停止任何容器。
- 镜像：未构建任何镜像；aihealth-api:p21、aihealth-web:p21、aihealth-web:p20 为既有镜像；**不存在 aihealth-rag 镜像**。
- 数据库/Redis：未连接、未查询、未写入。
- 外部 API：未调用 DeepSeek 或任何外部 API。
- 网络：未修改网络配置；未下载任何内容。

### 5.6 本阶段未验证事项（NOT VERIFIED）

| 事项 | 状态 | 原因 |
|---|---|---|
| 数据库 active 索引版本/checksum/bm25_path | NOT VERIFIED | 禁止访问 MySQL（G1） |
| FAISS 二进制实际加载 | NOT VERIFIED | 禁止启动 RAG/加载模型（G2） |
| BM25 实际加载与检索 | NOT VERIFIED | 同上 |
| RAG 服务实际启动与 /health | NOT VERIFIED | 禁止启动服务 |
| hybrid 请求实际返回 503/70008 | NOT VERIFIED | 禁止执行检索；静态链路已核验 |
| vector 请求实际成功 | NOT VERIFIED | 同上 |
| Go API 与 RAG 运行时集成 | NOT VERIFIED | RAG 镜像不存在、未启动（G5） |
| 索引目录与数据库记录对应 | NOT VERIFIED | 禁止 DB 访问（G4） |
| 镜像构建可行性（B/C/D） | NOT VERIFIED | 本阶段只评估，不构建 |
| 索引重建耗时/资源 | NOT VERIFIED | 本阶段禁止重建 |

## 6. F. 下一阶段建议（均需用户逐阶段明确授权，不得默认开始）

### 6.1 建议阶段 1：RAG 构建环境实施阶段

- 目标：按 §2.5 推荐（B）或备选（C）完成 aihealth-rag 的 linux/amd64 镜像构建，产出可核验的镜像标签与 digest。
- 前置输入：用户决定的方案（B/C）与可用构建环境；本报告 §2.1 的环境事实；rag/Dockerfile 与 requirements.txt 保持原样（方案 C 需额外授权 Dockerfile 修改）。
- 验收要点：构建日志完整；镜像 digest 记录；基础镜像 digest 与 PHASE 22 记录比对（不一致需说明）；不执行 prune/清理；不修改网络配置；构建失败时保留日志并停止。
- 不包含：启动容器、挂载模型/索引、执行检索、Go-RAG 集成（属 6.3）。

### 6.2 建议阶段 2：RAG 索引兼容性修复阶段

- 目标：在“重建混合索引（D）”与“RAG 显式降级（B）”之间由用户决策并实施；本报告推荐 D 恢复设计行为，B 作为不重建时的兼容降级。
- 前置输入：本报告 §3；数据库 active 版本核验（G1）；可写索引根方案（当前 compose 索引挂载为只读，见 §3.8 第 3 条）；RAG 运行环境（可来自 6.1 的镜像或本地 venv，需授权）。
- 验收要点：新版本构建为 hybrid（indexKind=hybrid、bm25_path/checksum 完整）；激活前后 DB 状态记录；不覆盖既有索引目录；失败清理 tmp；不把 BM25 分数当 relevance threshold；PHASE 16 状态不变。
- 依赖：若采用重建方案且使用容器内构建，依赖 6.1 的 RAG 镜像；若采用本地 venv 构建，可与 6.1 并行，但需单独授权本地 RAG 运行环境。

### 6.3 建议阶段 3：RAG 独立运行时验收阶段

- 目标：在独立授权下启动 RAG（容器或本地）与必要的 Go API/MySQL，验证 /health、索引加载、vector/hybrid 检索、无证据路径、错误码（70008/503）与日志，不调用真实 DeepSeek（除非单独授权）。
- 前置输入：6.1 的镜像（或 6.2 的运行环境）、6.2 修复后的索引与数据库状态、内部 token 的授权提供方式（不得写入报告）。
- 验收要点：记录实际检索请求与响应摘要（不输出敏感内容）、indexKind/fingerprintStatus、空结果路径、503 路径；明确区分“服务启动成功”“加载成功”“检索成功”“Go-RAG 端到端成功”。
- 依赖：必须在 6.1 与 6.2 至少一项完成后进行；推荐两者都完成后进行完整验收。

**三者依赖关系**：6.1 与 6.2 在“本地 venv 构建”路径下可并行，但 6.3 依赖 6.1（镜像）与 6.2（索引修复）的产出；任何阶段都不得自动开始，且 PHASE 16 relevance gate 作为独立问题需另立项，不包含在上述三个阶段内。

---

## 附录 A 索引目录只读清单（2026-11-27）

| 目录 | 文件数 | chunkCount | indexKind | bm25.index | checksum 复算 |
|---|---|---|---|---|---|
| rag/data/indexes/public/1 | 3 | 12 | 缺省 vector | 无 | 匹配 |
| rag/data/indexes/public/2 | 3 | 15 | 缺省 vector | 无 | 匹配 |
| rag/data/indexes/public/3 | 3 | 15 | 缺省 vector | 无 | 匹配 |
| rag/data/indexes/public/4 | 3 | 12 | 缺省 vector | 无 | 匹配 |
| rag/data/indexes-step3b/public/3 | 4 | 12 | hybrid | 7,319 B | 匹配 |
| rag/data/indexes-step3b/public/4 | 4 | 15 | hybrid | 8,617 B | 匹配 |
| rag/data/indexes-step3b/public/5 | 4 | 15 | hybrid | 8,975 B | 匹配 |
| rag/data/indexes-step3b/public/6 | 4 | 12 | hybrid | 7,691 B | 匹配 |
| rag/data/indexes-step3c/public/1 | 4 | 15 | hybrid | 8,617 B | 匹配 |
| rag/data/indexes-step3c/public/2 | 4 | 30 | hybrid | 13,991 B | 匹配 |
| rag/data/indexes-step4/public/1 | 4 | 15 | hybrid | 8,617 B | 匹配 |
| rag/data/indexes-step4fix/public/1 | 4 | 15 | hybrid | 8,617 B | 匹配 |

说明：rag/data/indexes 目录总计 12 个文件/124,566 B；默认根下的 4 个 legacy 目录均无 bm25.index、无 fingerprint。混合目录均不在默认根下，当前 compose 只挂载 rag/data/indexes（deploy/docker-compose.yml:117）。

## 附录 B 关键文件 SHA-256（只读快照，2026-11-27）

| 文件 | SHA-256 |
|---|---|
| rag/Dockerfile | 76ea6fe12d3821f190b47e9497c43ba7d65ece2beb1232cdfef4b5b14d83824e |
| rag/.dockerignore | 7c555967ffbba87df75b718b713cb73ff968a95b9095bd7e52c8d96459997858 |
| rag/requirements.txt | 49f5477611d1406f5b36c729f8343cbd71bac6ee922a4f9024450c01e94c25fe |
| deploy/docker-compose.yml | 0981e03dbe74ff74776f922cf9258cf51960d896a190fe38fc395fb38af91b7d |
| rag/app/index/registry.py | 6bbb797c8df58a85700476f2060133e0727bd0a2d090b861134ff4fe7fe47490 |
| rag/app/index/artifacts.py | 51849a85b492954ad9e54b94cbcb3bf6c3985a3fd2650b2e6fd04f5600e03b19 |
| rag/app/index/builder.py | 55a69bacc296a83d722a2ff2c62492e2241809f4eb1b8ad794e6edc69c918e34 |
| rag/app/index/bm25.py | 4fa68424a862311c21f3ca51c01ee9fe17d6c03eeaaa1ed11796616654b3c915 |
| rag/app/index/fingerprint.py | 05222ba8bd13e48895a6c96e61186e4fc422db4a4885a4f9cb9a25285dfe33e6 |
| rag/app/index/faiss_index.py | 39ca51ab6093bf8133b5b94bda2de3f01aa1a3e9155b2b5f9c1f6714113d0908 |
| rag/app/services/index_service.py | a70bbfdb4652aa37abce7520941b4c3a34547a258ca08dfa81edfd579ca0cf31 |
| rag/app/api/routes.py | 9119613de992ab1b530473f3737621a82d4c26e9bdc422354baca6e5fae167a3 |
| rag/app/config.py | 229d9a80d003248fabbb21d7a3831e400a759132e5630acd68f24f658d62cf81 |
| rag/app/clients/go_client.py | 038a9538254029551a2a7e8633810cd79c8e1b10275010f59950dfbebdf2ad89 |
| rag/app/main.py | e7ae37752e52db8f09bc744d7e178aabd6b61f19ffa73f297dcfaa13f9614163 |
| rag/app/utils/errors.py | b2a653516fcd3a2fefd63104f23c74a4fc0da7a7e6711ac4bbf064d680fbd587 |
| backend/internal/rag/client.go | 568b4c162d3cac89c1d8745c1625ea594fc70dc6bcd9135daa7532606e564a7e |
| backend/internal/service/knowledge_retrieval_service.go | 4be533367c41c856c407a179b23ab0eeaa851a97ef8d3f76a3ca0e5451cb657c |
| backend/internal/service/knowledge_index_service.go | fa039aae2cde4382274f6bfe67efdecb0331c7cf9dd522ead7aae1545c8f5451 |
| backend/internal/repository/knowledge_repo.go | 9c84087c3805dc9816f50cdfdf462134ef155d7859c044a8eaa5d903627f7fe4 |
| backend/internal/service/ai_service.go | 55642fc8fdf86d7b90dc0f36c095f7cea17e43609d16cae261016debfba25ca1 |
| backend/internal/config/config.go | f008445e994a4a978826ac64f02ef7357f8005a49f839dd9fb1423f943f6e523 |
| backend/migrations/000005_knowledge_base.up.sql | 8f5652701b14fd4f8e0ca3f97ff4d0788c8eba7e597bab6189bfdc3f365896ff |

说明：以上哈希为只读快照；本阶段未修改这些文件，哈希用于证明审查基线，并可在后续阶段复核是否被改动。

## 附录 C 本阶段执行的只读命令与访问摘要

- Docker（只读，未修改任何状态）：docker version、docker info、docker buildx ls、docker buildx du（前 40 条可见）、docker images、docker system df、docker ps -a。
- Git（只读）：git rev-parse HEAD、git rev-parse --abbrev-ref HEAD、git status --porcelain、git status --porcelain -uall（用于前后基线对比）。
- 文件系统：目录列举（rag/data/indexes 与实验索引目录）、文件大小/时间戳、manifest.json/id_map.json 解析、Get-FileHash SHA-256（关键文件）。
- 网络：未执行新的下载或探测；PHASE 22 的 PyPI 探测数据作为历史证据复用。
- 未执行：docker build/run/compose/prune、服务启动、SQL/Migration、Redis 访问、真实外部 API 调用、索引构建、依赖下载。

---

**报告结束：PHASE 23 只读审查与方案评估完成。等待用户决定下一步，不自动实施任何推荐方案。**





