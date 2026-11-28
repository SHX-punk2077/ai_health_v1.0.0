# PHASE26 — RAG 镜像构建卫生修复与安全验收报告

- 阶段：PHASE26（RAG 镜像构建卫生修复与安全验收）
- 执行者：DSH（lead）
- 日期：2026-11-27（Asia/Shanghai）
- 历史报告：docs/phase25-r1-rag-docker-image-build-report-2026-11-27.md
- 目标镜像：aihealth-rag:p25（本阶段未重建，见 §7）
- 结论：**PASS**（G1 静态修复完成、G2 路径级安全扫描完成；未重建镜像，见 §7）

## 1. 阶段结论

### 1.1 总结论

PHASE25-R1 遗留的两项缺口均已处理：

1. **G1（构建卫生）**：在 rag/.dockerignore 追加全层级缓存排除规则（**/__pycache__/、**/*.pyc、**/*.pyo），保留原有全部规则；通过静态构建上下文检查证明：修复后 app/ 下 40 个 .pyc 与 12 个 __pycache__ 目录不再进入构建上下文，40 个业务 .py 与 5 个根级文件不受影响，未发生误排除。
2. **G2（安全证据）**：以文件名/路径级方式完成构建上下文与 p25 镜像的敏感文件检查；上下文内唯一 .env 类文件为 rag/.env.example（被排除），镜像 9,776 个文件中不存在任何 .env 类文件，/app 下 81 个文件仅含 .py、.pyc 与 requirements.txt；未读取、未输出任何真实凭据。

### 1.2 验收项逐项核对

| 验收标准（Prompt §七） | 结果 | 证据 |
|---|---|---|
| G1：.dockerignore 正确排除任意层级 __pycache__ | 满足 | §3、§4：新增 **/__pycache__/ 等 6 条规则；静态检查纳入文件 85 → 45，缓存全排除 |
| G1：.pyc、.pyo 不会进入构建上下文 | 满足 | §4：上下文全量 2,767 个 .pyc 修复后纳入数为 0；app 内 40 个 .pyc 全部排除 |
| G1：未误排除必要业务文件 | 满足 | §4：40 个 .py 前后集合完全一致；newly-included=0、非缓存类 newly-excluded=0 |
| G1：有可复核的静态检查证据 | 满足 | §4、§12：匹配器经 p25 镜像逐文件验证（修复前 80/80 完全一致）；证据文件与哈希见 §8 |
| G2：已完成敏感文件路径检查 | 满足 | §5：上下文 7,033 文件全量匹配；敏感文件仅 3 个且全部被排除 |
| G2：已检查现有镜像中的敏感文件 | 满足 | §5、§6：rootfs 全量 11,019 条目匹配；/app 及全镜像无 .env 类文件 |
| G2：未输出任何真实凭据 | 满足 | 仅输出文件名/路径/计数；未读取 .env 类文件内容 |
| G2：所有扫描限制如实记录 | 满足 | §5.4、§10：内容级扫描未执行及原因、未重建镜像的限制 |

### 1.3 状态矩阵

| 工作项 | 状态 | 说明 |
|---|---|---|
| G1 规则修复 | DONE | rag/.dockerignore 追加 8 行（2 条注释 + 6 条规则） |
| G1 静态上下文检查 | DONE（静态） | 修复前 85 文件/9,661,480 B → 修复后 45 文件/9,430,113 B |
| G2 上下文敏感文件检查 | DONE | 3 个敏感文件名，全部被 .dockerignore 排除 |
| G2 镜像敏感文件检查 | DONE（路径级） | 152 个文件名命中全部为基础镜像 CA 证书/标准库/第三方包，无项目凭据 |
| 重新构建 aihealth-rag:p26 | NOT EXECUTED（按 §五判定不需要） | 见 §7；p25 保留，未创建 p26 |
| Docker 原生物化修复后上下文 | NOT VERIFIED | 未执行构建；静态结论依赖 Docker 文档语义 + 经镜像验证的匹配器（§10） |
| 运行时/服务/数据库/Redis/DeepSeek | NOT EXECUTED | 本阶段禁止，均未执行 |
| PHASE16 relevance gate | 仍 BLOCKED（独立问题） | 本阶段未处理、未改变其状态 |

### 1.4 结论边界

- 本阶段是**构建卫生与静态安全验收**，不是运行时验收：未启动任何容器/服务，未执行 RAG 检索，未连接 MySQL/Redis，未调用 DeepSeek。
- G1 修复的生效对象是**下次构建**：当前 p25 镜像仍保留 PHASE25-R1 记录的 52 个缓存条目（12 目录 + 40 .pyc）；本阶段按 Prompt §五不重建、不覆盖历史镜像。
- G2 为路径级检查：未读取 .env 类文件内容（AGENTS 约束与 Prompt §四.6 要求均不允许输出真实凭据）；由于上下文与镜像中均不存在 .env/私钥类文件，内容级扫描在当前范围内不构成必要证据（§5.4）。
- 本结论只覆盖 G1/G2，不代表 RAG 镜像可运行、索引兼容或 Go-RAG 集成完成。

## 2. 检查起点与基线

### 2.1 PHASE25-R1 遗留缺口（历史报告引用）

| 缺口 | PHASE25-R1 证据位置 | 原文要点 |
|---|---|---|
| G1 | docs/phase25-r1-...md:417、:421-426 | app/ 下 52 个条目（12 个 __pycache__ 目录 + 40 个 .pyc，231,367 B）随 COPY app ./app 进入镜像；旧 .dockerignore 第 4-5 行无 ** 规则；修复建议为 **/__pycache__/、**/*.pyc |
| G2 | docs/phase25-r1-...md:416、:442 | .env 类文件程序化扫描被 CC Safety Net 拦截（Rule: secret.basename.env），标记 NOT VERIFIED |

### 2.2 本阶段起点基线（实测）

| 项目 | 值 |
|---|---|
| Git 分支 / HEAD | main / ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain | 231 项（60 modified + 171 untracked） |
| git status --porcelain -uall | 7,115 项 |
| aihealth-rag:p25 | ID sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3；linux/amd64；163,789,249 B |
| aihealth-rag:p26 | 不存在（0 个标签） |
| rag/.dockerignore | 20 行、330 B、SHA-256 7C555967FFBBA87DF75B718B713CB73FF968A95B9095BD7E52C8D96459997858 |
| 构建上下文 rag/ | 7,033 个文件（含 data/.venv 等被排除目录；不含模型/索引内容的进入） |
| p25 rootfs 清单 | C:\Users\32951\AppData\Local\Temp\p25r1\p25r1-rootfs.tar（469,546,496 B，与 p25 镜像 ID 对应，PHASE25-R1 导出） |

说明：本阶段复用 PHASE25-R1 已导出的 rootfs tar 做镜像检查（镜像 ID 未变，证据连续）；未重新导出、未启动容器。

## 3. G1 修复前后差异

### 3.1 修改前（20 行 / 330 B / SHA-256 7C55…97858）

```
# Model/index artifacts are mounted at runtime; never send them in the build context.
data/
.venv/
__pycache__/
*.pyc
.pytest_cache/
.ruff_cache/
tests/
eval/
.env
.env.*
.git/
.gitignore
README.md
requirements-dev.txt
# Local pip/build/test scratch directories observed in the workspace.
pip-*
pytest-of-*
fastembed_cache/
tmp*/
```

### 3.2 修改后（28 行 / 557 B / SHA-256 A52926E692F2353F7FA4224E43139F1BEE99EF7993C9D414057828684D08F52E）

在原文件末尾追加 8 行（原 20 行逐字节保留）：

```
# Python caches at any nesting depth (Docker patterns without ** only match the context root).
**/__pycache__/
**/*.pyc
**/*.pyo
# .env files at any nesting depth; keep the root-level .env/.env.* rules above.
**/.env
**/.env.*
```

### 3.3 修改理由与最小性

- G1 的根因：Docker/.BuildKit 的 .dockerignore 模式在无 ** 时按相对路径/父目录匹配，根级 __pycache__/ 与 *.pyc 不会命中 app/**/__pycache__（PHASE25-R1 §9.3，已由本阶段匹配器复现验证）。
- 修复方式：只追加全层级规则，不删除、不改写任何原有规则；不修改 Dockerfile、requirements、业务代码、Compose。
- **/.env 与 **/.env.* 属同文件内的防御性补强：当前 rag/ 构建上下文中不存在嵌套 .env 文件（§5.2），追加规则对当前纳入文件集无影响（newly-included=0），但可防止未来新增嵌套环境文件时泄漏进构建上下文。
- 未删除工作区任何 __pycache__/.pyc 文件；未清理任何缓存或 untracked 目录。

### 3.4 规则安全性（不误排除业务文件）

| 规则 | 当前命中对象 | 对业务文件影响 |
|---|---|---|
| **/__pycache__/ | 仅目录名 __pycache__（根级或任意深度） | 无（Python 运行时不要求仓库内缓存） |
| **/*.pyc | 扩展名 .pyc 的文件 | 无（由 Python 在运行/构建时按需生成，且镜像内不预编译） |
| **/*.pyo | 扩展名 .pyo 的文件（当前上下文 0 个） | 无 |
| **/.env、**/.env.* | 任意深度 .env 或 .env.xxx 文件（当前仅根级 .env.example 命中，且原本已排除） | 无（Dockerfile 不 COPY 这些文件；运行期由 Compose 注入环境变量） |

证据：修复后 app/ 下 40 个 .py 全部仍在纳入集合中，集合与修复前完全一致（§4.3）。

## 4. G1 构建上下文静态检查

### 4.1 检查方法

本阶段禁止（且 §五判定不需要）重新构建镜像，因此构建上下文检查采用**静态匹配器 + 已构建镜像交叉验证**：

1. 生成两份全量清单：rag/ 构建上下文文件清单（7,033 项，Get-ChildItem 递归，仅名字/路径）与 p25 镜像 rootfs 文件清单（tar -tf，11,019 条目）。
2. 按 Docker/.BuildKit 的 .dockerignore 语义实现匹配器：模式按行顺序匹配、后匹配者生效、支持 ! 反转、无斜杠模式按完整相对路径与父目录逐级匹配、**/ 匹配零个或多个目录层级。
3. 交叉验证：用修复前规则对 rag/app 计算纳入集合，与 p25 镜像 /app/app/** 实际文件集合逐项比对；不一致则说明匹配器不可信。
4. 用修复后规则重新计算，输出纳入/排除差集、业务文件保留情况与字节量变化。

检查脚本（仓库外可复现）：C:\Users\32951\AppData\Local\Temp\p26\dockignore_check.mjs（3,212 B，SHA-256 96DBE01694E87A06948AA8183E9D910EA67A8C6F5DE9250F5715571B1AB1F17C）。

### 4.2 匹配器可信性交叉验证

| 验证项 | 期望 | 实测 | 结果 |
|---|---|---|---|
| 修复前规则下 app/ 纳入文件集合 | 等于镜像 /app/app/** 实际文件 | 80 vs 80，逐路径完全一致 | MATCH |
| 镜像 /app/app/** 实际文件 | 80 个（40 .py + 40 .pyc） | 80 个 | 一致 |
| 修复后规则下 app/ 纳入集合 | 等于镜像 app 文件去掉缓存后的 40 个 .py | 40 vs 40，逐路径完全一致 | MATCH |

该验证表明：匹配器在原有 20 条规则（含目录前缀 data/、tests/、.venv/ 与通配 pip-* 等）上的行为与 p25 实际构建结果一致，可作为上下文纳入/排除的静态判定依据。

### 4.3 修复前后纳入集合对比

| 指标 | 修复前 | 修复后 | 变化 |
|---|---|---|---|
| 上下文文件总数 | 7,033 | 7,033 | 0 |
| 纳入构建上下文文件数 | 85 | 45 | -40 |
| 纳入字节量 | 9,661,480 B | 9,430,113 B | -231,367 B |
| 其中 app/ 纳入文件 | 80（40 .py + 40 .pyc） | 40（40 .py） | -40 |
| app/ 下 .py 业务源码 | 40 | 40 | 0（集合完全一致） |
| 上下文全量 .pyc 纳入数 | 40（app 内；其余位于被排除目录） | 0 | -40 |
| 上下文全量 .pyc 文件数 | 2,767 | 2,767 | 0（文件未删除） |
| 上下文 .pyo 文件数 | 0 | 0 | 0 |
| 新纳入文件数 | — | 0 | 0（无规则误放行） |
| 非缓存类新排除文件数 | — | 0 | 0（无规则误排除） |
| 根级纳入文件 | 5 项 | 5 项 | 不变（.dockerignore、Dockerfile、jieba.cache、pyproject.toml、requirements.txt） |

新排除的 40 个 .pyc 分布在这 12 个目录（全部为 __pycache__）：

app/__pycache__、app/api/__pycache__、app/chunkers/__pycache__、app/cleaners/__pycache__、app/clients/__pycache__、app/embeddings/__pycache__、app/index/__pycache__、app/models/__pycache__、app/parsers/__pycache__、app/rerank/__pycache__、app/services/__pycache__、app/utils/__pycache__

说明：PHASE25-R1 统计的 52 个条目 = 12 个目录 + 40 个 .pyc；目录在构建上下文/COPY 中以目录形式存在，其全部文件被排除后目录不再产生内容，故本表以文件差集 40 项计。

### 4.4 结论

- G1 修复后，任意层级的 __pycache__ 目录内容与 .pyc/.pyo 文件均不进入构建上下文；COPY app ./app 将只复制 40 个 .py 源码。
- 未误排除必要业务文件：app/ 40 个 .py 与修复前完全一致；根级 5 个纳入文件保持不变。
- 未删除、未移动工作区任何缓存文件（上下文内 .pyc 文件数仍为 2,767）。

### 4.5 检查边界

- 本节是**静态检查**：未执行 Docker 构建来物化修复后的上下文（§七/§五限制，未重建）。结论依赖 Docker 官方 .dockerignore 语义 + 上述经镜像验证的匹配器。
- 未验证 buildx 对 ** 规则的实现版本差异；若未来构建环境不支持 **，行为将退化为包含缓存（与修复前一致），不会漏排除业务文件。该风险列入 §10。

### 4.6 附带观察（未修改）

- rag/jieba.cache（9,254,935 B，生成时间 2026-11-22 14:36:40）属于根级纳入文件，会被传输到构建上下文，但 Dockerfile 只 COPY requirements.txt 与 app ./app，不会进入镜像。
- 该文件不是 Python 字节码缓存，不在 G1 范围；本阶段未修改、未排除，建议后续阶段（如需要优化上下文体积）单独评估。

## 5. G2 安全扫描结果

### 5.1 方法与安全边界

- 全部检查均为**文件名/路径级**：只读取目录清单与 tar 清单，不读取任何 .env、私钥、证书内容；不输出任何凭据值。
- 检查对象：(a) .dockerignore 规则；(b) 构建上下文 7,033 个文件全量路径；(c) p25 镜像 11,019 个条目全量路径；(d) 镜像 Config.Env 的变量**名称**；(e) 仓库顶层 RAG 构建上下文之外的 .env 文件名清单。
- 敏感模式：.env / .env.*、.npmrc、.pypirc、.netrc、.git-credentials、id_rsa/id_ed25519、credentials、secret(s)、.htpasswd、*.pem、*.key、*.p12、*.pfx、*.jks、*.keystore。

### 5.2 构建上下文检查

| 命中文件（相对 rag/） | 类型 | 是否纳入上下文 | 排除依据 |
|---|---|---|---|
| .env.example | 环境变量模板（根级） | 否 | .env.*（原规则）与 **/.env.*（新增） |
| .venv/Lib/site-packages/certifi/cacert.pem | 第三方 CA 证书包 | 否 | .venv/（原规则） |
| .venv/Lib/site-packages/pip/_vendor/certifi/cacert.pem | 第三方 CA 证书包 | 否 | .venv/（原规则） |

- 上下文内无 .env、.env.local、.env.production 等嵌套环境文件；无 id_rsa/私钥/credentials/.npmrc/.pypirc 类文件。
- 修复后敏感文件名纳入数为 0（CTX_SENSITIVE_INCLUDED=[]）。
- rag/pyproject.toml（7 行）与 rag/requirements-dev.txt 以凭证关键词模式（api_key/secret/password/token）计数：命中 0，未读取输出文件内容。
- 仓库顶层（构建上下文之外）的 .env 类文件名清单：deploy/.env.example、frontend/.env.development、frontend/.env.production、rag/.env.example。仅记录文件名，未读取内容；前两者不属于 RAG 构建上下文，rag/.env.example 已被排除。

### 5.3 镜像检查（p25，rootfs 全量 11,019 条目 = 9,776 文件 + 1,243 目录）

| 位置 | 命中数 | 性质 | 结论 |
|---|---|---|---|
| etc/ssl/certs/*.pem | 148 | 基础镜像 Debian CA 信任包（公开根证书） | 非凭据；基础镜像标准内容 |
| usr/lib/ssl/cert.pem | 1 | CA 证书包（合并 bundle） | 非凭据 |
| usr/local/lib/python3.12/site-packages/certifi/cacert.pem、pip/_vendor/certifi/cacert.pem | 2 | certifi 公开 CA 证书包 | 非凭据 |
| usr/local/lib/python3.12/secrets.py | 1 | Python 标准库模块（文件名误命中） | 非凭据 |
| app/ 下敏感模式匹配 | 0 | /app 仅 .py、.pyc 与 requirements.txt | 通过 |
| 全镜像 .env 类路径 | 0 | 无任何 .env、.env.* 文件 | 通过 |
| 私钥文件（*.key、id_rsa 等） | 0 | 未发现 | 通过 |

镜像 /app 组成：106 个条目 = 81 个文件（40 个 .py、40 个 .pyc、1 个 requirements.txt）+ 25 个目录；无 .env、无 Git/Docker 构建文件、无项目测试/eval 目录、无模型/索引/数据文件。

镜像 Config.Env 变量名（仅名称，未输出值）：PATH、LANG、GPG_KEY、PYTHON_VERSION、PYTHON_SHA256、PYTHONDONTWRITEBYTECODE、PYTHONUNBUFFERED、PIP_NO_CACHE_DIR，全部为基础 Python 镜像标准变量，无 TOKEN/SECRET/PASSWORD/API_KEY 类变量。

### 5.4 扫描限制（如实记录）

1. **未读取 .env 类文件内容**：AGENTS 禁止读取/输出 .env 内容；Prompt §四.4/§四.6 亦要求不输出真实凭据。本阶段不读取任何 .env 或证书私钥文件内容。
2. **未做内容级密钥检测**：上下文与镜像中不存在 .env/私钥类候选文件（路径级已证明），因此无内容级检测对象；未运行 entropy/secret-scanner 工具。
3. **未做 OS 包 CVE 扫描**（Trivy/Grype 等）：不在本阶段授权范围。
4. **未做镜像签名/来源验证**（cosign 等）：与 PHASE25-R1 §10 一致，属后续供应链决策。
5. 文件名级检查无法覆盖“凭据改名混入源码”的极端情形；但 /app 仅 40 个项目 .py 源码（已逐文件哈希与仓库一致，PHASE25-R1 §9.2），其内容为项目业务代码，非环境凭据文件。

## 6. 镜像检查结果

### 6.1 p25 镜像标识（未变化）

| 项目 | 值 |
|---|---|
| 标签 | aihealth-rag:p25 |
| Image ID | sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3 |
| RepoDigest | aihealth-rag@sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3 |
| 平台 | linux/amd64 |
| 大小 | 163,789,249 B（docker images 显示 658MB） |
| Created | 2026-11-27T14:52:20.464449066Z |
| 本阶段操作 | 无（未重建、未打标签、未删除、未 push） |

### 6.2 p25 的 G1 历史状态（预期保留）

- p25 镜像仍包含 PHASE25-R1 记录的 52 个缓存条目（12 个 __pycache__ 目录 + 40 个 .pyc），因为本阶段未重建镜像。
- 本次 .dockerignore 修复将在**下一次构建**时生效；p25 作为历史产物保留，未覆盖、未删除。
- 该状态不影响本阶段 G1 结论（规则与上下文已修复），但意味着“当前镜像已清洁”不成立，必须如实区分（§10）。

### 6.3 是否有新镜像

- 未创建 aihealth-rag:p26（docker images 无该标签）。
- 未产生新旧镜像 ID/digest 差异（本阶段无新镜像）。

## 7. 是否重新构建及原因

### 7.1 决定：不重新构建，未创建 aihealth-rag:p26

依据 Prompt §五：优先完成静态检查；只有在验证修复确实需要新镜像时才进行一次重新构建。本阶段判定**不需要**，理由：

1. G1 的验收标准是 .dockerignore 规则正确 + .pyc/.pyo 不进入构建上下文 + 未误排除业务文件 + 可复核的静态检查证据；这些均可在不构建的情况下用“匹配器 + p25 镜像交叉验证”完成（§4）。
2. 静态检查已能证明修复对下次构建有效；重建镜像只是把结果物化，不改变规则正确性判定。
3. 重建存在明确成本与风险：需要重新下载/安装依赖（PHASE22 曾因官方 PyPI 约 23 kB/s 阻塞；PHASE25-R1 依靠清华镜像与代理才在 43s 完成），且 Prompt 要求单次 60 分钟上限、连续 10 分钟无进展即停；在静态证据充分的条件下重建属于不必要风险。
4. 最小修改原则：本阶段只改 .dockerignore，不产生新镜像/新标签，不覆盖或删除历史产物 p25。

### 7.2 重建可补充但未获得的证据

| 重建可补充的证据 | 当前替代证据 | 影响 |
|---|---|---|
| Docker/BuildKit 原生物化修复后上下文（确认 ** 规则实际生效） | 静态匹配器 + p25 镜像交叉验证（§4.2） | 结论为静态推断；已在 §10 标注 NOT VERIFIED |
| 清洁镜像（无 __pycache__/.pyc） | 规则与上下文已证明修复 | p25 仍含缓存，属历史产物；下次构建生效 |
| 新镜像 ID/digest 与层差异 | 无（未重建） | 无新旧对比对象；如实记录 |

### 7.3 新旧镜像 ID/digest

| 项目 | 旧（p25，保留） | 新（p26） |
|---|---|---|
| 是否存在 | 存在 | 不存在（未创建） |
| Image ID | sha256:dd6ba397116f8cb9d90590e0dd05dca0af04e4ad0dc788e7b331442e86cc4da3 | — |
| RepoDigest | aihealth-rag@sha256:dd6ba397…86cc4da3 | — |
| 本阶段操作 | 仅只读检查 | 未构建 |

结论：本阶段不产生镜像差异；p25 未被覆盖、未被删除、未被重新打标签。

## 8. 文件修改清单与 SHA-256

### 8.1 仓库内文件

| 文件 | 操作 | 修改前 | 修改后 |
|---|---|---|---|
| rag/.dockerignore | 追加 8 行（保留原 20 行） | 330 B / 20 行 / SHA-256 7C555967FFBBA87DF75B718B713CB73FF968A95B9095BD7E52C8D96459997858 | 557 B / 28 行 / SHA-256 A52926E692F2353F7FA4224E43139F1BEE99EF7993C9D414057828684D08F52E |
| docs/phase26-rag-image-hygiene-security-report-2026-11-27.md | 新增（本报告） | 不存在 | 见交付说明 |

- 未修改其他任何仓库文件：Dockerfile、requirements.txt、deploy/docker-compose.yml、RAG/Go/前端源码、测试、Migration、模型、索引、数据库元数据均只读检查。
- 未删除任何工作区缓存文件；未修改 jieba.cache；未执行任何清理。

### 8.2 仓库外临时证据（位于 %TEMP%\p26，不属于项目文件）

| 文件 | 大小 | SHA-256 | 用途 |
|---|---|---|---|
| rootfs-files.txt | 696,147 B | 051980F00E7D80FE1803FD4AED4D37B10E4337ADA4EC78896424E1CBF267F8B0 | p25 镜像 rootfs 清单（11,019 条目） |
| context-files.txt | 504,639 B | FDC7BDF3EC6C701868E373EC798942E1511C91CBCA18B781F604F7363E7FBB28 | rag/ 构建上下文清单（7,033 文件） |
| context-included-old.txt | 2,831 B | 0585A2F2757AEB3C57C28E1CDF6220D69A21C58EB37531E3A5563EECE18840A6 | 修复前纳入集合（85 文件） |
| context-included-new.txt | 950 B | C57945E2D8641543AF9B6BB355130B2ABD3435879AB1B3FFA5D1AEC2D82DC232 | 修复后纳入集合（45 文件） |
| newly-excluded.txt | 1,881 B | BA85184983038CB8BD3D1BF6AD2E455C088346A38600C190102EB1E86D5AC160 | 修复新排除的 40 个 .pyc |
| dockignore_check.mjs | 3,212 B | 96DBE01694E87A06948AA8183E9D910EA67A8C6F5DE9250F5715571B1AB1F17C | 可复现静态检查脚本 |

- 复用的既有证据：C:\Users\32951\AppData\Local\Temp\p25r1\p25r1-rootfs.tar（469,546,496 B，PHASE25-R1 导出的 p25 rootfs，镜像 ID 未变故可复用）。

### 8.3 Docker 对象变化

- 镜像：无新增、无删除、无重命名；p25 及其 ID/digest 不变。
- 容器：未 run/create/export；docker ps -a 仍只有既有已退出容器 elegant_poitras（本阶段未触碰）。
- 网络/卷/构建缓存：未创建、未清理、未 prune。

## 9. Git HEAD 与工作区状态

### 9.1 阶段前（本报告写入前实测）

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4 |
| git status --porcelain | 231 项（60 modified + 171 untracked） |
| git status --porcelain -uall | 7,115 项 |
| rag/.dockerignore | 20 行 / 330 B / SHA-256 7C55…97858 |

### 9.2 阶段后（本报告写入后实测）

| 项目 | 值 |
|---|---|
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4（未变） |
| git status --porcelain | 232 项（60 modified + 172 untracked） |
| git status --porcelain -uall | 7,116 项 |
| 新增 untracked | docs/phase26-rag-image-hygiene-security-report-2026-11-27.md |
| rag/.dockerignore | 28 行 / 557 B / SHA-256 A529…8F52E（rag/ 整体为 untracked，故 Git 状态计数不体现该文件内容变化） |

说明：60 项 modified 与既有 untracked 均为阶段前既有状态，本阶段未修改、未清理。未执行任何 Git 写操作（add/commit/push/reset/checkout/clean/stash/worktree 等）。

## 10. 未完成事项及风险

### 10.1 NOT VERIFIED

| # | 未完成项 | 原因 | 影响 |
|---|---|---|---|
| 1 | Docker 原生物化修复后的构建上下文 | §五判定无需重建；禁止为验证而构建 | G1 结论为静态推断（匹配器经 p25 交叉验证） |
| 2 | 清洁镜像（无 __pycache__/.pyc） | 未重建 p26 | p25 仍含历史缓存（52 条目）；下次构建生效 |
| 3 | .env/凭据文件的内容级扫描 | 上下文与镜像中无候选文件；AGENTS 禁止读取 .env 内容 | 仅路径级结论 |
| 4 | OS 包 CVE/漏洞扫描 | 不在本阶段授权 | 无安全评级结论 |
| 5 | 镜像签名/来源验证（cosign 等） | 未授权 | 供应链验证未完成 |
| 6 | 容器运行/健康检查/检索 | 本阶段禁止启动服务 | 运行时未验证 |
| 7 | ** 规则在目标 BuildKit 版本的实现验证 | 未重建 | 见风险 R3 |

### 10.2 风险登记

| ID | 风险 | 等级 | 说明与缓解 |
|---|---|---|---|
| R1 | p25 镜像仍含 12 个 __pycache__ 目录 + 40 个 .pyc | P3（构建卫生） | 非敏感、与 Python 3.12 同版本；不构成业务/安全漏洞；下次授权构建时自动消除 |
| R2 | rag/jieba.cache（9.25 MB）进入构建上下文传输 | P4 | 不进入镜像（Dockerfile 未 COPY 根级文件）；仅上下文传输开销；未修改，建议后续评估 |
| R3 | 若目标 BuildKit 不支持 ** 通配，缓存可能仍进入上下文 | P3 | Docker/BuildKit 官方语义支持 **；匹配器按该语义实现。下次构建验收时应检查镜像内 .pyc 数为 0 以最终确认 |
| R4 | 敏感文件检查为文件名级，改名的凭据可能漏检 | P4 | 当前 /app 仅 40 个项目 .py + requirements.txt，已逐文件哈希核对；无额外配置文件 |
| R5 | 基础镜像 CA 证书包存在（152 个文件名命中） | 无风险 | 公开信任锚/标准库，非私钥 |
| R6 | PHASE16 relevance gate 仍 BLOCKED | 独立问题 | 与 G1/G2 无关，本阶段未改变其状态 |

## 11. 后续阶段准入条件

本阶段结束后立即停止，不自动进入任何下一阶段。以下工作均需单独授权：

### 11.1 清洁镜像构建阶段（可选，建议在运行时验收前执行一次）

- 内容：使用修复后的 .dockerignore 构建 aihealth-rag:p26（linux/amd64，清华 PyPI 镜像 + 已验证代理，60 分钟上限、单依赖 10 分钟无进展即停），然后做镜像静态验收。
- 验收：镜像内 __pycache__ 目录数 = 0、.pyc 文件数 = 0；/app 仍为 40 个 .py + requirements.txt；业务文件哈希与仓库一致；p25 保留不删除。
- 需授权：一次 Docker build 与临时导出检查（docker create/export/rm，不 run）。

### 11.2 RAG 索引兼容性修复阶段

- 内容：按 PHASE23 报告 §3 的方案结论处理 BM25 缺失/hybrid 503（推荐方案 D/B）；需授权写索引目录或独立构建、核对 DB active 索引版本。
- 依赖：与 11.1 无强制顺序；若运行时验收要验证 hybrid 检索，则应先完成本项。

### 11.3 RAG 独立运行时验收阶段

- 内容：启动 RAG 容器（模型/索引挂载、内部 token、/health、内部检索端点），验证启动与检索行为；需授权 docker run/compose 与必要挂载。
- 依赖：hybrid 路径依赖 11.2；vector 路径可独立验证。

### 11.4 Go API ↔ RAG 集成验收阶段

- 内容：启动 Go API 与 RAG，验证 503/70008 错误链、引用机制与无证据保护。
- 依赖：11.1 + 11.3（以及 11.2 若验收 hybrid）。

### 11.5 PHASE16 relevance gate

- 状态保持 BLOCKED，需独立阶段授权；本阶段未涉及阈值设计、标注或校准。

依赖关系：

```
[已完成] PHASE26 G1 规则修复 + G2 路径级安全验收（静态）
      |
      +--> [需授权] 11.1 清洁镜像构建 p26（消除 p25 历史缓存，建议先做）
      |
      +--> [需授权] 11.2 索引兼容性修复
      |        |
      |        v
      +--> [需授权] 11.3 RAG 独立运行时验收（hybrid 依赖 11.2）
                    |
                    v
              [需授权] 11.4 Go API ↔ RAG 集成验收
```

## 12. 附录

### 12.1 执行的命令类别

| 类别 | 说明 |
|---|---|
| 只读文件检查 | Get-ChildItem 递归清单、Get-FileHash、Get-Content（.dockerignore/报告） |
| tar 只读解析 | tar -tf 列出既有 p25r1-rootfs.tar 清单（未启动容器） |
| Docker 只读 | docker images、docker ps -a、docker image inspect（p25 元数据与 Env 变量名） |
| 静态分析 | Node.js 实现的 .dockerignore 匹配器（仓库外脚本，见 §4.1） |
| 文件写入 | 仅 1 个既有文件（rag/.dockerignore）追加规则 + 新增本报告 |
| Git 只读 | git rev-parse、git status --porcelain、git status --porcelain -uall |

未执行：docker build、docker run、docker create/export、docker compose、docker pull/push、docker rmi/prune、数据库/Redis/DeepSeek、索引构建、模型加载、检索请求、Git 写操作。

### 12.2 引用文件

| 文件 | 说明 |
|---|---|
| docs/phase25-r1-rag-docker-image-build-report-2026-11-27.md | 历史报告（G1/G2 来源，§9.2/§9.3/§10） |
| docs/phase23-rag-build-environment-and-index-compatibility-report-2026-11-27.md | 索引兼容性静态审查（后续 11.2 依据） |
| rag/.dockerignore | 本阶段唯一修改的仓库文件 |
| rag/Dockerfile | 只读核对（COPY requirements.txt、COPY app ./app、USER appuser 等语义未变） |
| rag/requirements.txt | 只读核对（未修改，14 行精确 pin） |
| deploy/docker-compose.yml | 只读核对（未修改） |

### 12.3 报告自引用

本报告文件大小与 SHA-256 不在正文内自引用（写入会改变自身哈希）；交付说明给出写后实测值。

### 12.4 与 PHASE25-R1 缺口对应关系

| PHASE25-R1 缺口 | PHASE26 处理 | 当前状态 |
|---|---|---|
| G1：嵌套 __pycache__ 未排除（52 条目进入镜像） | .dockerignore 全层级规则 + 静态上下文验证 | 已修复（下次构建生效）；p25 历史缓存保留 |
| G2：.env 扫描被安全策略拦截（NOT VERIFIED） | 路径级扫描上下文与镜像 + 规则核查 + 明文限制记录 | 已完成路径级验收（未读取 .env 内容） |


