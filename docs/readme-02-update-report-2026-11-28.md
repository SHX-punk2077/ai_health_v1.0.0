# README-02 — README 正式更新与文档验证报告

- 阶段：README-02
- 执行日期：2026-11-28（Asia/Shanghai）
- 执行通道：DSH
- 授权范围：仅修改根 `README.md`，新建本报告；其余文件、配置、源码、迁移、Docker、`.gitignore` 均未修改。
- Git 写操作：未执行（无 add/commit/push/reset/checkout/restore/stash/clean）。

---

## 1. 阶段结论

**PASS（文档范围）**。

说明：这里的 PASS 仅表示 README-02 的文档更新、事实复核、结构检查和授权边界满足本阶段要求；**不代表项目整体功能已经最终验收通过**，也不把历史阶段的局部 PASS 扩展为整体 PASS。项目整体仍为未最终验收状态，PHASE16 仍为 BLOCKED，真实 DeepSeek、生产内部 Token、Rerank、运动草案确认保存等事项仍为 NOT VERIFIED。

本阶段完成情况：

1. 根 `README.md` 已按 README-01 的 19 章结构正式重写，覆盖项目简介、背景、需求、角色、R1–R16、非功能需求、架构、核心技术方案、技术栈、数据库、目录、环境、Docker 六服务、配置、启动、验收状态和毕业设计说明。
2. 写入前对版本、路由、JWT、AI 意图、逐次授权、运动规则、迁移、软删除、Compose、RAG 令牌方向、DeepSeek 约束、Redis 约定和 PHASE16–PHASE30 状态做了只读复核。
3. Markdown 标题、代码围栏、表格列数、相对链接、目录树和配置变量抽查通过。
4. 未发现真实 API Key、JWT Secret、数据库密码、RAG 内部令牌、演示口令、本机用户名或 Windows 绝对路径进入 README/本报告；示例值均为明显的占位文本。
5. 仅修改授权文件；Git 分支与 HEAD 不变，暂存区保持为空。

结论边界：

- 本阶段没有重新启动 Docker、MySQL、Redis、RAG 或后端服务，也没有调用真实 DeepSeek；README 中的阶段状态沿用相应阶段报告原文。
- 本阶段未使用 Markdown 渲染器，也未安装任何新依赖；结构检查为脚本化静态检查。
- 本报告不构成仓库公开安全审查结论；历史阶段报告中的本机开发痕迹未在本阶段处理。

---

## 2. README 修改摘要

| 项目 | 修改前 | 修改后 |
| --- | --- | --- |
| 行数 | 179 | 821 |
| 字节数 | 9,168 | 53,702 |
| SHA-256 | `45FD6F31BA3929AE0B03537A946822EA4D733075DADF6C4DAAC326025FC41B6E` | `EBDC7878B63BED7CB1129B374535BE2E5CD2C6D309484A12977B5A5A8275531E` |
| 一级标题 | 1 | 1 |
| 二级标题 | 8 | 20（文档导航 + 19 章） |
| 三级标题 | 0 | 33 |

主要变化：

- 从旧版「技术栈 + 快速开始 + 数据模型 + AI 接入」的工程说明，扩展为毕业设计项目入口文档。
- 新增项目背景、业务需求、角色、场景、R01–R16 功能需求、非功能需求、需求追踪、目标与非目标。
- 新增系统架构图、部署依赖图、页面清单（12 条路由/13 个页面）、六服务说明、配置矩阵和本地/RAG/Docker 启动路径。
- 修正旧 README 与当前事实不符的内容：Swagger 技术栈表述、软删除表数量、迁移版本说明、运动草案确认状态、过期 PHASE9 状态、注册提示、演示口令等。
- 明确标注 NOT VERIFIED 与 BLOCKED，不把局部验证写成整体 PASS。

---

## 3. 19 章保留与调整

| 章 | 标题 | 保留/调整说明 |
| --- | --- | --- |
| 1 | 项目名称与简介 | 保留项目定位、核心能力与三条产品边界；补充「非医疗器械」声明 |
| 2 | 项目背景与建设意义 | 按 README-01 的四类现实问题展开，不虚构调研数据 |
| 3 | 业务需求、用户角色与使用场景 | 新增 B01–B11 业务需求、三个角色、9 个典型场景 |
| 4 | 功能需求 R01–R16 | 逐项列出业务目的、实现位置和当前状态 |
| 5 | 非功能需求 | 覆盖安全、隔离、隐私、可维护、可部署、可靠性、性能、可用性、可测试、兼容性 |
| 6 | 需求与实现追踪 | 把 R01–R16 对应到前端入口、后端实现与验证状态 |
| 7 | 建设目标与非目标 | 明确不接多供应商、不做管理员前端/注册页、不承诺医学诊断 |
| 8 | 系统功能模块与页面 | 列出 12 条路由、13 个页面及登录要求 |
| 9 | 系统整体架构 | 增加组件图、部署依赖图与架构原则 |
| 10 | 核心技术方案 | 覆盖前后端分离、Go 后端、RAG、DeepSeek/预算、混合检索与引用、逐次授权、运动风险与确认 |
| 11 | 技术栈 | 区分 Go 迁移库版本与 Compose 迁移镜像版本；删除 Swagger 技术栈表述 |
| 12 | 数据库与核心数据设计 | 19 张应用表、000001–000006 迁移、软删除 3 表、核心关系与演示数据 |
| 13 | 项目目录结构 | 补充 rag/、cmd/migrate、cmd/seed、nginx、migrations 等实际目录 |
| 14 | 开发环境要求 | 补充 Python 3.11/3.12、RAG 模型资产与磁盘要求 |
| 15 | Docker 六服务部署架构 | 六服务、端口、依赖顺序、只读挂载、fail-closed 令牌、持久化卷 |
| 16 | 配置说明 | 后端/前端/RAG 环境变量、Redis DB 约定、密钥安全 |
| 17 | 本地启动、RAG 启动及 Docker 运行说明 | 三条启动路径、令牌方向、账号说明、常见问题 |
| 18 | 测试、阶段验收及 NOT VERIFIED 清单 | 测试命令、PHASE16–PHASE30 状态、NOT VERIFIED 与验收口径 |
| 19 | 已知限制、后续方向及毕业设计说明 | 12 条已知限制、后续方向、毕业设计边界 |

结构上在 19 章之前增加「文档导航」表，链接到架构、接口、数据库、AI、隐私、seed、RAG 和 Compose 文档；不改变 19 章正文顺序。

---

## 4. 关键事实复核结果

| 事实 | 复核证据 | 结果 |
| --- | --- | --- |
| Go 版本 | `backend/go.mod` 声明 `go 1.27.4` | 与 README 一致 |
| 前端依赖版本 | `frontend/package.json`：Vue 3.5、TS 5.6、Element Plus 2.8、Pinia 2.2、Vue Router 4.4、Vite 5.4、Axios 1.7 | 与 README 一致 |
| Python/RAG 技术栈 | `rag/requirements.txt`、`rag/README.md` 的 Python 3.11/3.12、FastAPI、FAISS、jieba | 与 README 一致；项目在 3.12.10 验证 |
| 路由与页面 | `frontend/src/router/index.ts`：12 条路由、13 个页面；健康档案/记录共用 `/health/profile` 并通过 `?tab=` 切换 | README 第 8 章一致 |
| JWT 生命周期 | `backend/internal/pkg/jwt/jwt.go`：HS256、issuer `ai-health`、Access 2h、Refresh 168h、校验 issuer 与 typ | README 一致 |
| JWT Redis 白名单 | `backend/internal/middleware/auth.go:52`、`backend/internal/pkg/consts/consts.go:18-19`：`aihealth:auth:access:<uid>:<jti>`、`aihealth:auth:refresh:<uid>:<jti>` | README 一致 |
| AI 意图与澄清分支 | `ai_agent_service.go:16-19` 四个取值；`:47-65` 关键词分类；`:85-89` CLARIFY 直接返回 `needsClarification`、不调用模型；`:111-114` 个人健康咨询类别为空时同样澄清 | README-03 已按源码补述 §10.5；原文「README 一致」属过度概括，已改 |
| 个人健康逐次授权 | `ai_agent_service.go:106-139`、`health_context.go:13`：未授权不调用健康数据构建；同意后读取最近 90 天；无数据返回 dataInsufficient | README 一致 |
| 运动风险与草案 | `sport_risk.go:24-27,38`、`sport_advice.go:20-23`：unknown/low/medium/high；规则版本 sport-risk-v1、sport-plan-v1；仅 low 且配置存在时生成 PENDING 草案，24h 过期 | README 一致 |
| 数据库表数量 | `backend/migrations/000001`、`000004`、`000005`、`000006`：合计 19 张应用表 | README 一致 |
| 软删除表 | `000001_init.up.sql:18,259`、`000005_knowledge_base.up.sql:42`：仅 sys_user、ai_conversation、knowledge_document 有 deleted_at | README 由旧的 2 表修正为 3 表 |
| 迁移版本 | `backend/go.mod` 使用 golang-migrate v4.18.1；`deploy/docker-compose.yml:45` 使用 migrate/migrate:v4.17.1 | README 明确区分两者 |
| Compose 六服务 | `deploy/docker-compose.yml`：mysql、redis、migrate、api、rag、web；启动顺序 mysql→migrate→api→rag，redis→api，web→api | README 一致 |
| RAG 端口与挂载 | Compose 中 rag 无 `ports`；只读挂载 `rag/data/models`、`rag/data/indexes` | README 一致 |
| DeepSeek 约束 | `backend/internal/config/config.go:124-131` 默认 preset 为 deepseek-chat；`:197-230` 生产授权三元组为 deepseek / deepseek-flash / https://api.deepseek.com | README 明确说明 preset 与生产授权目标的差异 |
| 调用预算 | `budget.go`：L2=10/用户/日、L3=200/系统/日、L4=200/生命周期；日界固定 +08:00；顺序 L2→L3→L4 | README 一致 |
| AIH_AI_CALLCOUNTER_LIMIT | `bootstrap/app.go:129-130` 出现该变量即拒绝启动 | README 标注已停用 |
| Redis DB 约定 | config.yaml 默认 db=0；测试 DB1 需外部 YAML；DB15 不使用不清理 | README 保留「DB1 运行时未验证」 |
| 管理员前端/注册页面 | 后端存在管理接口与注册接口；前端路由无管理员页、无注册页 | README 明确「接口存在但前端未实现」 |
| 000006 迁移状态 | PHASE27 证据显示现有测试库未应用 `sport_recommendation_draft` | README 保留该限制，并用于解释草案确认保存 NOT VERIFIED |

---

## 5. RAG 内部令牌方向核验

这是 README-01 指出的重点风险项。核验结果如下：

| 方向 | 发送方 | 接收方 | 证据 |
| --- | --- | --- | --- |
| Go → RAG | Go `AIH_RAG_INTERNAL_TOKEN` | RAG `RAG_INTERNAL_TOKEN` | `backend/internal/rag/client.go:222` 发送 `X-Internal-Token`；`rag/app/api/routes.py:68-72` 校验；`deploy/docker-compose.yml:85,106` 映射 |
| RAG → Go | RAG `RAG_GO_INTERNAL_TOKEN` | Go `AIH_INTERNAL_TOKEN` | `rag/app/clients/go_client.py:64` 发送；`backend/internal/middleware/internal_auth.go:22` 校验；`deploy/docker-compose.yml:83,107` 映射 |

补充事实：`rag/app/config.py:180,184` 分别把 `RAG_INTERNAL_TOKEN` 与 `RAG_GO_INTERNAL_TOKEN` 读入 `internal_token` 与 `go_internal_token`；Go 的 `config.go:468-470` 在 `rag.internal_token` 为空时回落到 `internal.token`，这是单机启动的兼容行为，不改变两个方向在生产 Compose 中应使用不同随机值的结论。

README 已按上表按方向说明，没有沿用「RAG_INTERNAL_TOKEN 与 Go 的 AIH_INTERNAL_TOKEN 相同」这种容易混淆的表述。本阶段未修改 `rag/README.md`，其原有措辞是否需要修订属于后续文档任务。

---

## 6. PHASE16–PHASE30 状态核对

| 阶段 | 报告结论 | 核对要点 |
| --- | --- | --- |
| PHASE16 | **BLOCKED** | 保留 BLOCKED；不因后续 Hybrid/Docker 成功而宣称相关性门控已解决 |
| PHASE25-R1 | CONDITIONAL PASS | 构建成功；**G1 镜像缓存卫生发现问题**（__pycache__ 未排除），G2 `.env` 类文件扫描 NOT VERIFIED |
| PHASE26 | PASS（范围自限） | 仅 G1 静态修复与 G2 路径级扫描范围；未重建镜像 |
| PHASE26-R1 | CONDITIONAL PASS | p26 构建成功、/app 缓存清理通过；全镜像字面零缓存未满足 |
| PHASE27 | CONDITIONAL PASS | 13 页面、三视口 71 张截图、控制台 0 error；AI 成功回答/引用 NOT VERIFIED；运动草案确认保存 NOT VERIFIED；移动端记录表卡片内横滚 |
| PHASE28 | PASS | FAISS+BM25+RRF、12 真实索引只读加载、legacy 降级修复、171 项测试通过 |
| PHASE29 | CONDITIONAL PASS | p26 真实启动、12 索引加载、Hybrid/vector 真实 HTTP；legacy 降级、生产内部 Token、真实 Go API 联调未完成 |
| PHASE30 | CONDITIONAL PASS | 六服务真实启动、迁移真实执行、Go/RAG 真实联调、nginx 代理、持久化重启；生产内部 Token、真实语料、真实 DeepSeek、Rerank 启用未验证 |

核对中发现的草案修正：

- 初稿曾把 PHASE25-R1 的 G1 写成「缓存卫生完成」。复核 `docs/phase25-r1-rag-docker-image-build-report-2026-11-27.md` 第 20–22、53–54 行后，确认 G1 是「__pycache__/.pyc 进入镜像」的构建卫生问题，G2 才是 NOT VERIFIED。README 已改为 G1 发现问题、G2 NOT VERIFIED。
- PHASE29 与 PHASE30 的范围分开描述，没有把 PHASE29 未完成的 Go API 联调写成 PHASE30 已完成，也没有把 PHASE30 的六服务联调成功扩展为生产内部 Token 已验证。
- 全文保留 PHASE16 BLOCKED 与整体未最终验收口径。

---

## 7. Markdown、相对链接和目录检查

### 7.1 结构检查

| 检查 | 结果 |
| --- | --- |
| 文件行数 | 821 |
| 文件字节数 | 53,702 |
| SHA-256 | 见第 11 章 |
| 一级标题 | 1 |
| 二级标题 | 20（文档导航 + 19 个编号章节） |
| 三级标题 | 33 |
| 编号章节 | 1–19 连续 |
| 代码围栏 | 16 个围栏标记，8 个代码块，全部成对且带语言 |
| 表格 | 19 个表格，表头/分隔行/数据行列数一致，0 个列数不一致 |
| 行尾空格 | 0 |
| Tab 字符 | 0 |

README-03 修正后（当前）：823 行 / 54,303 字节；标题为一级 1、二级 20、三级 33、四级 1（`README.md:296` 的「RAG 内部令牌方向」，README-02 §7.1 漏记四级标题）。

### 7.2 相对链接

共 9 个相对链接（8 个唯一目标，`docs/seed.md` 出现两次），全部存在：

- docs/architecture.md
- docs/api.md
- docs/database.md
- docs/ai.md
- docs/health-privacy.md
- docs/seed.md
- rag/README.md
- deploy/docker-compose.yml

README 中没有外链，也没有引用不存在的文档；没有为了通过链接检查而创建任何新文档。

### 7.3 目录与配置抽查

- 目录树中列出的后端、前端、RAG、deploy、docs 路径共 50 项，逐一检查均存在。
- Compose 服务名、端口、依赖顺序、只读挂载和卷名称与 `deploy/docker-compose.yml` 一致。
- 环境变量抽查：AIH_*、RAG_*、VITE_PROXY_TARGET 均在 README 中出现且名称与源码/Compose 一致。
- 命令抽查：迁移、后端、前端、RAG、Compose 命令与 `backend/cmd/migrate/main.go`、`Makefile`、`frontend/package.json`、`rag/README.md` 的用法一致。

### 7.4 旧状态清理

- 未发现「健康管理前端仍为占位」「PHASE 8E BLOCKED」「PHASE9 盘点报告」等过期状态。
- 未发现旧版 Swagger 技术栈陈述、演示口令、注册技术提示或 `ai_health_mysql8_init.sql` 的建表来源表述。
- 文中唯一出现「占位」的位置是说明 `config.yaml` 与 `.env.example` 只保留空值或占位值，不是旧状态残留。

### 7.5 渲染验证边界

当前环境没有尝试安装 Markdown 渲染器；本阶段只做结构、围栏、表格和链接检查，没有声称在 GitHub/GitLab 或浏览器中完成渲染验收。

---

## 8. 敏感信息检查结果及检查范围

检查范围：本报告与根 `README.md` 的文本内容。未读取 `.env`、真实 API Key、数据库密码、证书或内部令牌文件内容。

检查项：

- 真实 API Key 形态（如 `sk-` 前缀、GitHub Token 形态）；
- 私钥/证书标记；
- JWT Secret、数据库密码、RAG 内部令牌的实际赋值；
- 演示口令与演示账号口令；
- 本机用户名、用户目录、Windows 绝对路径；
- 真实手机号、邮箱、健康数据或截图路径。

结果：

- 未发现真实 API Key、私钥、JWT Secret、数据库密码、RAG 内部令牌、演示口令、本机用户名、Windows 路径或真实健康数据。
- 命中的内容都是明显的占位示例：`replace-with-at-least-32-bytes`、`your_password`、`go-to-rag-token`、`rag-to-go-token`、`127.0.0.1`。这些值不构成凭据，但部署时不得直接照抄。
- 本检查是关键词/正则级检查，不是完整的熵扫描或秘密检测器；不能据此声称整个仓库已经完成公开安全审查。
- 历史阶段报告中的本机开发痕迹、演示口令与绝对路径未在本阶段处理；README 已注明公开前需要独立脱敏评估。

---

## 9. 未解决问题与 NOT VERIFIED

### 9.1 README 已明确标注的项目级 NOT VERIFIED

1. 真实 DeepSeek 调用与真实模型输出质量。
2. 生产环境 Go/RAG 两个方向的内部 Token。
3. Rerank 启用路径与效果。
4. 知识问答质量与引用有效性（PHASE16 相关性门控 BLOCKED）。
5. 运动草案确认保存链路的端到端验证（测试库未应用 000006）。
6. 管理员前端与注册页面。
7. 移动端记录表的完整展示（当前为卡片内横滚）。
8. 平板部分页面的单独视觉验证。
9. Redis DB1 测试隔离的运行时验证。
10. TLS、备份、监控、高可用等生产化能力。

### 9.2 本阶段未重新验证的事项

- 本阶段没有启动 Docker、MySQL、Redis、RAG、后端或前端，也没有调用真实外部 API。
- README 中的 PHASE16–PHASE30 状态来自相应报告原文，本阶段只核对结论与范围，没有重跑这些阶段的验收。
- 没有执行 Markdown 渲染器或浏览器渲染验收。

### 9.3 授权范围外的文档问题（未修改）

- `rag/README.md` 对内部令牌的表述容易与 Compose 的双向映射混淆；本阶段未修改。
- `docs/README.md` 的文档索引可能仍有过期阶段描述；本阶段未修改。
- `backend/configs/config.yaml` 中存在多供应商注释，与「仅 DeepSeek」冻结约束不一致；本阶段未修改配置。
- `deploy/.env.example` 的示例内部令牌值与占位规范是否合适，建议后续单独审查；本阶段未修改。

---

## 10. 修改文件清单

| 文件 | 类型 | 说明 |
| --- | --- | --- |
| `README.md` | 修改 | 按 19 章结构正式重写 |
| `docs/readme-02-update-report-2026-11-28.md` | 新增 | 本报告 |

未修改：`docs/` 下已有文档与历史阶段报告、`rag/README.md`、`deploy/`、Go/Python/Vue 源码、数据库 Migration、Dockerfile、Compose、`.gitignore`、模型、索引、演示数据及其他项目资产。

---

## 11. README 哈希（含 README-03 复核）

| 项目 | 修改前（README-01 基线） | README-02 完成时 | README-03 修正后（当前） |
| --- | --- | --- | --- |
| 路径 | `README.md` | `README.md` | `README.md` |
| 字节数 | 9,168 | 53,702 | 54,303 |
| 行数 | 179 | 821 | 823 |
| SHA-256 | `45FD6F31BA3929AE0B03537A946822EA4D733075DADF6C4DAAC326025FC41B6E` | `EBDC7878B63BED7CB1129B374535BE2E5CD2C6D309484A12977B5A5A8275531E` | `14CE9DEFC2293BB8ABD2F1C0E79CC63990C55597A9453C6BA5C9BA8E9E3E27CF` |

口径：SHA-256 均按文件原始字节（UTF-8、LF 行尾）计算，不排除任何行。

修改前哈希的可靠性：该值当时并未复算，只是转写 README-01 的记录。README-03 在 Git 对象库找到一个未被引用的 blob `f5d7e0084f7ec96b1e93c0fcc47536546ad6a775`（9,168 字节 / 179 行 / LF，首行「# AI 健康管理系统（ai_health）」），其字节 SHA-256 复算结果与上表修改前值逐字符一致，故该值可确认。

PRE-COMMIT AUDIT 记录的 `45FD6F31BA3929AE0B03737A946822EA4D733075DADF6C4DAAC326025FC41B6E` 与之在第 21 个字符处不同（`7` 与 `5`），README-03 判定为审计侧转写错误。详见第 15 章。

---

## 12. Git 分支、HEAD、工作区与暂存区前后对照

### 12.1 执行前（README-02 开始时）

| 项目 | 值 |
| --- | --- |
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --porcelain=v1` | 252 行 |
| 暂存区文件数 | 0 |
| README.md | 已跟踪并已修改（M）；9,168 字节 / 179 行 / SHA-256 `45FD6F31BA3929AE0B03537A946822EA4D733075DADF6C4DAAC326025FC41B6E`（该值已由对象库 blob 复核，见第 11、15 章） |

说明：工作区在 README-02 开始前已有大量前序阶段遗留的 modified/untracked 条目，README.md 和 docs/README.md 当时均已处于 modified 状态。本阶段未清理、未回滚这些既有改动。

### 12.2 执行后（本报告写入后）

| 项目 | 值 |
| --- | --- |
| 分支 | `main`（不变） |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（不变） |
| `git status --porcelain=v1` | 253 行（比执行前多 1 行，为本报告新增未跟踪文件） |
| 暂存区文件数 | 0（不变） |
| README.md | ` M README.md`；仍为 modified、未暂存 |
| 本报告 | `?? docs/readme-02-update-report-2026-11-28.md`；未跟踪、未暂存 |
| README diff 统计 | `1 file changed, 771 insertions(+), 121 deletions(-)` |
| docs/README.md | 仍为执行前已有的 ` M docs/README.md`，本阶段未修改 |

本阶段只执行了两次写入：重写 `README.md`、新建本报告。未发现由本阶段产生的其他文件变化。

### 12.3 Git 操作声明

- 未执行 `git add`、`git commit`、`git push`；暂存区为空。
- 未执行 `git reset`、`git checkout`、`git restore`、`git stash`、`git clean` 等写操作。
- 分支与 HEAD 前后一致。
- `git diff` 输出中的「LF will be replaced by CRLF」是当前 Git 换行配置的提示，不表示本阶段执行了换行转换或暂存；本阶段没有做任何 Git 写操作。

---

## 13. 禁止操作执行情况

| 禁止项 | 是否执行 |
| --- | --- |
| 修改 README 以外的项目文件 | 否（仅新增本报告） |
| 修改 docs 历史报告、docs/README.md、rag/README.md | 否 |
| 修改 Go/Python/Vue 源码、配置、迁移 | 否 |
| 修改 Dockerfile、Compose、.gitignore | 否 |
| 修改数据库结构、Migration 或业务数据 | 否 |
| 读取 .env、真实 Key、密码、令牌、证书 | 否 |
| Docker 构建/启停 | 否 |
| 数据库迁移/连接业务数据库或 Redis | 否 |
| 安装依赖或升级工具 | 否 |
| git add/commit/push | 否 |
| git reset/checkout/restore/stash/clean | 否 |
| 清理、删除或覆盖现有文件 | 否 |
| 启动 PRE-COMMIT AUDIT 或 PHASE31 | 否 |
| 把未验证事项改成 PASS | 否 |

---

## 14. 是否具备进入后续提交准备工作的条件

**具备，但仅限文档层面。**

- 根 README 已正式更新，事实复核、结构检查、相对链接检查和敏感信息检查通过。
- README-03 已修正 seed 库名限制、AI 澄清分支、注册角色指引、错误码表述与 healthz 端口口径，并完成历史哈希溯源。
- 本阶段只修改了 `README.md` 并新增本报告；Git HEAD 与暂存区未变。
- 工作区仍有大量前序阶段遗留的 modified/untracked 文件与缓存目录，提交前必须由用户决定提交范围，并使用显式路径执行 `git add`，禁止直接 `git add .`。
- 真实 DeepSeek、生产内部 Token、Rerank、运动草案确认保存、公开安全审查等事项仍未完成；提交 README 不代表项目整体验收通过。
- 本报告不授权、也没有启动 Git 提交、PRE-COMMIT AUDIT 或 PHASE31。

---

## 15. README-03 修正记录（2026-11-28）

### 15.1 按 PRE-COMMIT AUDIT 修正的事实

| # | 位置 | 修正前 | 修正后 | 依据 |
| --- | --- | --- | --- | --- |
| 1 | README §12.3 | 公开 seed 允许 `_test` 结尾库 | 公开命令仅 `_dev`/`_demo`；含 `test`/`prod` 直接拒绝；`_test` 仅内部测试 | `backend/internal/seed/seed.go:362-390` |
| 2 | README §17.1 | 同上（`_dev`/`_demo`/`_test`） | 库名需以 `_dev` 或 `_demo` 结尾 | 同上 |
| 3 | README §17.1 | 「注册后需在开发库绑定角色」 | 注册默认绑定 `user` 角色，可直接登录 | `backend/internal/service/auth_service.go:46,85` |
| 4 | README §5 非功能需求 | 「验证码类技术细节」 | 「错误码与内部技术细节」 | 项目无验证码能力 |
| 5 | README §17.3 | healthz 固定 8080 | 注明 8080 为 `API_PORT` 默认值 | `deploy/docker-compose.yml:87` |
| 6 | README §10.5 | 未描述 CLARIFY | 补述兜底分支：返回 `needsClarification`、不调用模型、不产生计量 | `ai_agent_service.go:19,47-65,85-89,111-114` |
| 7 | 本报告 §4 | 「三意图与澄清分支…README 一致」（过度概括） | 按源码改述四取值与两条澄清路径 | 同上 |

seed 核验链：`seed.Run` → `inspectDSN`（`allowTest=false`，`seed.go:362-363`）；`:381` 拒绝库名含 `test`；`:388` 要求 `_dev`/`_demo` 后缀；`_test` 仅 `apply(...,allowTest=true)`（`:384-386`），且 `seed_db_test.go:433` 断言公开 Apply 必须拒绝 `_test` 库。CLI 入口 `cmd/seed/main.go:25` 只从 `AIH_SEED_MYSQL_DSN` 取 DSN，无 `allowTest` 开关。

AI 澄清核验链：`AgentIntentClarify = "CLARIFY"`（`ai_agent_service.go:19`）；`classifyAgentIntent` 在问题为空或命中「帮我看看/怎么办」等泛化词时返回 CLARIFY（`:47-65`）；`Chat` 命中 CLARIFY 时直接返回 `needsClarification=true` 与固定提示语，不进入 `s.ai.Chat`（`:85-89`），故不产生模型调用；`PERSONAL_HEALTH` 在类别为空时也返回 `needsClarification`，提示语不同（`:111-114`）。

### 15.2 历史 SHA-256 差异调查

| 来源 | 记录值 | 性质 |
| --- | --- | --- |
| README-01 验收记录 | `45FD6F31BA3929AE0B03537A946822EA4D733075DADF6C4DAAC326025FC41B6E` | 原始记录 |
| 本报告 §2/§11/§12.1 | 同上 | 转写 README-01，未复算 |
| PRE-COMMIT AUDIT | `45FD6F31BA3929AE0B03737A946822EA4D733075DADF6C4DAAC326025FC41B6E` | 与上两者第 21 字符不同 |
| 本次实测 | 对象库 blob `f5d7e008…` 复算 = `45FD6F31BA3929AE0B03537A946822EA4D733075DADF6C4DAAC326025FC41B6E` | 支持 README-01 记录 |

取证过程（全程只读）：`git cat-file --batch-all-objects --batch-check` 筛出两个 9,168 字节 blob；`0fc05f8c…` 是前端 `<script setup>` 文件，`f5d7e0084f7ec96b1e93c0fcc47536546ad6a775` 才是旧 README（9,168 字节 / 179 行 / LF / 首行「# AI 健康管理系统（ai_health）」），其字节 SHA-256 与 README-01 记录逐字符一致。HEAD 中的 README blob 为 8,528 字节 / 171 行，故修改前工作区版本确实不等于 HEAD，符合「执行前已是 modified」的记录。

结论：README-01 记录正确，审计值系单字符转写错误；本报告保留原值并标注核验依据，不覆盖也不宣称曾由 README-02 复算。

残余不确定性：该 blob 处于未引用（dangling）状态，进入对象库的具体时机没有记录可查；但尺寸、行数、内容首行与 SHA-256 四项与 README-02 记录的「修改前」状态一致，哈希值本身可以确认。

### 15.3 复核结果（范围：仅 README.md 与本报告）

- README：823 行 / 54,303 字节；标题一级 1、二级 20、三级 33、四级 1；代码围栏 16 个、成对且带语言；表格 19 个、列数全部一致；相对链接 9 个、目标全部存在；目录树 52 个路径项全部存在；行尾空格 0、Tab 0。
- 本报告：表格 13 个、列数一致；行尾空格 0、Tab 0。
- 敏感信息：仅扫上述两个文件的文本，未读取 `.env` 或任何密钥文件；未命中 `sk-` 形态、私钥标记、Token/密码实际赋值、本机用户目录模式；示例值仍为 `your_password` 等占位文本。该结论不构成全仓库安全审查。
- PHASE16–PHASE30 状态与 NOT VERIFIED 条目未改动。

### 15.4 结论

- PRE-COMMIT AUDIT 的两项实质问题已在 README 与报告中修正，当前表述与源码一致。
- 哈希差异已定位为审计侧转写错误，README-01 记录值可确认；不需要修改任何历史哈希。
- 文档层面具备进入显式路径提交阶段的条件；仍禁止 `git add .`。
- README-03 未执行任何 Git 写操作。

---

报告正文 SHA-256（不含本行）：`5B4B144F3F6CC7DF1538EC00D0802AD3DF02400C360A2282B0FE04A048908CBA`
