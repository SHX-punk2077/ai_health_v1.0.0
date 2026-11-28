# PHASE 19 — DSH 项目上下文读取协议落地报告

- 阶段：PHASE 19
- 日期：2026-11-27（Asia/Shanghai）
- 状态：**CONDITIONAL PASS（规范落地完成，存在通用入口修改与运行时遵循两项条件）**
- 性质：本报告记录项目上下文读取规范的建立方式和静态证据，不是执行授权，也不代表任何业务、构建、运行或生产验收已经通过。
- 基线：分支 `main`，HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`。

## 1. 阶段结论

本阶段完成三件事：

1. 确认 DSH 当前实际自动加载的项目指令入口是根目录 `AGENTS.md`，有本会话运行时证据。
2. 在不复制 `docs/AI-CODE-MAP.md` 全部内容、不建立第二套分层体系的前提下，新增 `docs/DSH-CONTEXT-READING-PROTOCOL.md`，把 T0–T4、阶段报告读取、冻结决策保留和任务收尾汇报写成可执行规则。
3. 在 `AGENTS.md` 增加 5 行简短入口引用，使后续 DSH 项目任务从自动加载的 `AGENTS.md` 能定位到本协议，再由协议定位到代码地图。

本阶段技术交付完成，但阶段总评为 **CONDITIONAL PASS**。条件如下：

- 为让自动加载入口可发现协议，本阶段修改了项目级 `AGENTS.md`（第 5–9 行，5 行）；该文件不是 DSH 专用文件，且是 untracked，无法用 Git 历史保护变更。该修改在 Prompt 的 5 行引用许可内，但触发 Prompt 的条件通过条款。
- 详细协议仍是按需读取文件；`AGENTS.md` 的自动加载/重载有运行时证据，但“后续任务自动读取详细协议并逐任务遵循”无法静态证明，标 `NOT_VERIFIED`。

在上述条件之外，以下技术结果成立：

- 入口存在且唯一；
- T0–T4 规则与 `docs/AI-CODE-MAP.md` 的权威定义一致；
- 阶段报告读取规则可执行；
- 冻结决策和授权边界已写入；
- 修改文件在 PHASE 19 授权范围内；
- 报告记录了修改前/后状态。

不包含以下主张：

- 不主张后续每个任务都会自动读取详细协议；详细协议仍是按需读取文件。
- 不主张后续任务一定遵守协议；实际遵循情况必须在各任务开始/结束汇报中核验。
- 不主张任何构建、测试、Docker、数据库、外部服务或生产验收通过。

## 2. 执行环境、授权与边界

### 2.1 授权来源

用户在本阶段直接下发 PHASE 19 Prompt，明确允许：

- 新增 `docs/DSH-CONTEXT-READING-PROTOCOL.md`；
- 在现有 DSH 项目入口中增加简短引用；
- 如果现有项目只有 `AGENTS.md` 一个通用入口，允许在 `AGENTS.md` 中增加不超过 5 行的项目上下文引用；本阶段实际增加 5 行；
- 新增 `docs/phase19-dsh-context-reading-protocol-report-2026-11-27.md`；
- 只读检查项目根目录、`docs/` 和现有指令文件；
- 记录 Git 前/后只读状态。

Prompt 明确规定不得修改项目源码、配置、测试、Migration、API、Docker、RAG、前端或既有历史报告，不得运行构建/测试/Docker/数据库/外部服务，不得做 Git 写操作。本阶段未越过这些边界。

### 2.2 执行环境

- 工作目录：`D:\GoLand_workspace\Projects\ai_health`
- 时区：Asia/Shanghai
- 本阶段开始时约 20:09；报告写入前约 20:16。
- 仅使用只读文件读取、定向搜索、文件元数据统计和文档编辑；未调用项目构建工具或外部服务。
- 未读取 `.env`、密码、JWT Secret、API Key、DSN 或证书私钥。

### 2.3 不属于本阶段的事项

本阶段没有执行、也没有授权执行：

- Go 构建、Go 测试、前端构建、Python 测试；
- Docker build/run/create/exec/pull/compose；
- WSL、MySQL、Redis、DeepSeek、Playwright；
- Migration、Seed、SQL；
- 启动后端、前端或 RAG 服务；
- Git add/commit/reset/clean/stash/checkout/worktree；
- 清理缓存、临时目录、旧二进制或既有容器。

## 3. 实施前基线

### 3.1 Git 基线

| 项目 | 值 |
| --- | --- |
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --short` | 214 项 = 54 modified + 160 untracked |
| `git status --short -uall` | 7,096 项 = 54 modified + 7,042 untracked |
| 既有 modified/untracked | 保留，未恢复、未清理、未覆盖 |

`AGENTS.md` 在本阶段前已经是未跟踪文件（`?? AGENTS.md`），不是本阶段新建。由于它未被 Git 跟踪，修改内容不会出现在普通 `git diff` 中；报告使用修改前备份、行数、字节数和 SHA-256 对比来记录变化。

### 3.2 目标文件状态

| 文件 | 状态 | 行数 | 字节 | SHA-256 |
| --- | --- | ---: | ---: | --- |
| `AGENTS.md` | 已存在、untracked | 57 | 7,918 | `4DD4F1DDBBC969525C6D581B8B2ACBFADB78AD3FAED0D9D8BCA43BD95A28BA9A` |
| `docs/AI-CODE-MAP.md` | 已存在、tracked | 578 | 42,055 | `25441C7682E50661976F27D7A2B96EFC742988E5F0E30FB59C6C160DE936D2B1` |
| `docs/README.md` | 已存在、modified（阶段前） | 62 | 12,409 | `1F5E26120DCA25E1A97AB3AFAB084F91853655FAC669DDF616F4456579A7A3B8` |
| `docs/DSH-CONTEXT-READING-PROTOCOL.md` | 不存在 | — | — | — |
| `docs/phase19-dsh-context-reading-protocol-report-2026-11-27.md` | 不存在 | — | — | — |

修改前已把 `AGENTS.md` 原始内容备份到系统临时目录：

- `%TEMP%\p19\AGENTS.before.md`
- 备份 SHA-256 与上表 `4DD4F1...` 一致。

该备份仅用于本阶段对比，不进入仓库，不作为交付物。

## 4. DSH 入口调查与决策

### 4.1 实际入口证据

本会话启动时，系统注入的项目指令明确标注：

> Instructions from: AGENTS.md

本阶段修改 `AGENTS.md` 后，系统在同一会话内立即注入：

> Updated instructions from: AGENTS.md

时间：2026-11-27 20:09:48（Asia/Shanghai）。

这两条是 DSH 实际加载 `AGENTS.md` 的直接运行时证据，不是从目录结构推测。由此确认：

- `AGENTS.md` 是当前 DSH 项目任务的实际自动加载入口；
- DSH 在文件变化后会重新加载该入口；
- 不需要把全部规则塞进入口文件，入口引用可以在后续任务中被看到。

限制：

- 该证据只证明 `AGENTS.md` 被加载/重载，不证明 DSH 已经自动读取它引用的详细协议。
- 详细协议是按需读取文件，是否读取取决于后续任务是否遵循入口引用；这一点属于行为约束，不能用静态文件证明。

### 4.2 现有入口排查

只读检查结果：

- 根目录存在 `AGENTS.md`，且它是 DSH 实际自动加载的文件。
- 根目录存在 `CODEX-AUTONOMOUS-DEVELOPMENT.md`，但它是 Codex 工作流程，不是 DSH 专用自动入口；其第 5–7 行把 `AGENTS.md` 作为配套强约束，未定义 DSH 的 T0–T4。
- `docs/AI-CODE-MAP.md` 第 1–5 行声明自己是“DSH 后续任务的默认入口”，第 454–462 行定义 T0；但地图是导航/代码地图，不是自动加载文件。
- 在 `docs/` 下检索 `DSH` / `CONTEXT` / `PROTOCOL` / `INSTRUCTION` 文件名，只命中本阶段新建的协议文件；没有发现第二份 DSH 上下文规范。
- 根目录 `README.md` 没有 DSH 上下文入口说明；`docs/README.md:11` 只有 PHASE 18 的 AI-CODE-MAP 索引条目，没有本协议条目。

### 4.3 采用的方案

采用最小方案：

1. 新增 `docs/DSH-CONTEXT-READING-PROTOCOL.md`，承载完整规则；
2. 在 `AGENTS.md` 第 5–9 行增加“DSH 项目上下文入口”一节，只放两件事：
   - 指向协议文件；
   - 声明优先级：`AGENTS.md`、当前阶段 Prompt、用户授权边界高于协议，协议只规定读取方式，不构成执行授权。
3. 不修改 `docs/AI-CODE-MAP.md`，避免复制 T0–T4 或形成第二套权威定义；
4. 不修改 `docs/README.md`，避免超出本阶段“现有入口增加简短引用”的最小范围。

## 5. 实际修改

### 5.1 `AGENTS.md`

修改前：

- 57 行 / 7,918 字节
- SHA-256：`4DD4F1DDBBC969525C6D581B8B2ACBFADB78AD3FAED0D9D8BCA43BD95A28BA9A`

修改后：

- 62 行 / 8,349 字节
- SHA-256：`3427620CA07A1689970ECD7C1A29D58B85A98507684EF9578CA1502CFC53E622`

新增内容（第 5–9 行）：

```markdown
## DSH 项目上下文入口

- DSH 每次开始新的项目任务时，先读取 [docs/DSH-CONTEXT-READING-PROTOCOL.md](docs/DSH-CONTEXT-READING-PROTOCOL.md)，再按 [docs/AI-CODE-MAP.md](docs/AI-CODE-MAP.md) 的 T0–T4 规则按需读取；不得默认扫描全部历史报告或源码。
- 本文件、当前阶段 Prompt 和用户明确给出的授权边界优先；该协议只规定读取方式，不构成执行授权。
```

行级对比结果：

- 新增 5 行；
- 删除 0 行；
- 无 tab；
- 无行尾空格；
- 既有 57 行内容未改动。

说明：`AGENTS.md` 是未跟踪文件，Git 只会继续显示 `?? AGENTS.md`，不能从 Git diff 看到这 5 行。该修改不是 Git 写操作，但属于内容修改；本报告用前后哈希和备份对比记录，避免把它误写成“新增文件”。

### 5.2 `docs/DSH-CONTEXT-READING-PROTOCOL.md`

- 新建，107 行 / 7,818 字节
- SHA-256：`B88A1133716DD0F98F06B66DE1E3F9B3F883DAFA9CA8FA467FC72D3D6D61B8B8`
- 无 tab、无行尾空格。

章节：

| 章节 | 行号 | 内容 |
| --- | ---: | --- |
| 标题与元数据 | 1–7 | 版本、性质、入口、地图权威 |
| §1 目的与边界 | 9–13 | 只约束读取与汇报；不授权操作 |
| §2 唯一入口与启动顺序 | 15–39 | 启动顺序、开始时 5 条说明 |
| §3 T0–T4 执行规则 | 41–57 | 层级表、按需升级原则 |
| §4 阶段报告读取规则 | 59–67 | 最新优先、历史状态不改写、报告不是授权 |
| §5 必须保留的冻结决策 | 69–84 | 授权、数据库、清理、AI、隐私、RAG、Docker 等 |
| §6 任务结束汇报 | 86–94 | 读取/修改/验证/遗留/超范围 |
| §7 升级、停止与维护 | 96–102 | T4/敏感/外部服务、冲突停止、单一分层 |
| §8 加载与生效说明 | 104–107 | 自动加载有运行时证据；实际执行需逐任务核验 |

### 5.3 本报告

- `docs/phase19-dsh-context-reading-protocol-report-2026-11-27.md`
- 新建；内容即本文件。
- 报告自身 SHA-256 无法在文件内自指，由主 Agent 在最终交付说明中给出。

### 5.4 未修改

- `docs/AI-CODE-MAP.md`：未改，仍为 578 行 / 42,055 字节 / `25441C7682E50661976F27D7A2B96EFC742988E5F0E30FB59C6C160DE936D2B1`。
- `docs/README.md`：未改，仍为 62 行 / 12,409 字节 / `1F5E26120DCA25E1A97AB3AFAB084F91853655FAC669DDF616F4456579A7A3B8`。
- 项目源码、配置、测试、Migration、Dockerfile、Compose、RAG、前端：未改。
- 既有历史报告：未改、未覆盖、未删除。

## 6. 协议内容摘要

### 6.1 唯一入口与启动顺序

协议规定 DSH 每次任务开始按以下顺序建立上下文：

1. `AGENTS.md`（自动加载的常驻约束）；
2. `docs/AI-CODE-MAP.md`（项目总览、调用地图、T0–T4 权威定义）；
3. 当前阶段 Prompt（目标、范围、禁止、验收、停止条件）；
4. 与任务直接相关的冻结决策和阶段状态（只读相关部分）；
5. 按 T1 选择首轮文件；只在必要时进入 T2/T3，默认不进入 T4。

协议不重复维护模块清单；模块首轮文件以 `docs/AI-CODE-MAP.md` 为准。若地图与源码不一致，应先指出差异并按当前任务授权定向核对，不凭地图猜测实现。

### 6.2 T0–T4

| 层级 | 内容 | 执行要求 |
| --- | --- | --- |
| T0 | `AGENTS.md`；`README.md` 当前有效总览；`docs/AI-CODE-MAP.md`；当前阶段 Prompt；直接相关冻结决策 | 所有任务必读；忽略已过时段落；不因 T0 自动读全部 `docs/` |
| T1 | 当前模块入口、路由/接口、核心 service、数据流、必要测试 | 首轮 5–15 个核心文件；清单以地图 T1 表为准；不足时定向扩展 |
| T2 | `docs/api.md`、`docs/database.md`、`docs/ai.md`、`docs/health-privacy.md`、`docs/seed.md` 等 | 仅在任务涉及接口、表结构、AI 边界、隐私、种子数据时读取 |
| T3 | `docs/phase*.md`、历史验收、故障分析、环境调查 | 仅在追溯决策、解释证据冲突、确认限制仍有效或用户要求时读取；引用带阶段和日期 |
| T4 | 缓存、临时目录、旧二进制、`node_modules`、`dist`、`rag/data`、未知大型未跟踪区域 | 禁止默认读取；需明确任务、用户授权和边界；不得为省阅读量删除/清理 |

执行原则中明确：

- 默认按需升级；
- 先定位目录、路由、符号、调用链，再定向读取；
- 地图不足时写出缺失证据，不猜测；
- 首轮不足时说明扩展原因，不因数量限制漏掉安全、隐私、隔离检查；
- 不把静态调用、历史报告或配置默认值写成运行时已验证。

### 6.3 阶段报告读取规则

协议 §4 规定：

1. 优先当前任务直接相关的最新报告；
2. 已被后续报告覆盖的旧报告不默认重复读取；
3. 只在追溯决策、解释冲突、确认来源或核对冻结依据时读旧报告；
4. 历史状态不是当前运行时状态，引用必须带阶段、日期和证据边界；
5. `BLOCKED`、`UNKNOWN`、`NOT_VERIFIED` 必须原样保留，不得为了“完整结论”降级或改写；
6. 不得因省 Token 省略当前任务相关的安全冻结、隐私约束、授权门槛和停止条件；
7. 报告只是证据，不是执行授权；历史 PASS 不等于当前 PASS。

### 6.4 必须保留的冻结决策

协议 §5 写入以下检查项：

- 用户逐阶段授权；生成 Prompt 不代表执行授权；本阶段 PASS 不自动授权下一阶段。
- 未经授权不得修改数据库设计、Migration、业务架构或运行时配置。
- 不得擅自删除 PHASE 17 的 `SAFE_DELETE_CANDIDATE`；清理必须另行授权并限定范围。
- AI 非核心模块冻结；只保留现有核心 AI 意图和固定分发，不扩展多 Agent、动态工具编排、长期记忆或额外供应商。
- DeepSeek 是唯一 AI 供应商；真实调用需独立授权。
- 个人健康咨询逐次授权；拒绝时不得读取个人健康数据；普通知识问答不得读取健康上下文。
- 运动建议先草稿，用户明确确认后才能持久化；不得修改 PHASE 14 已实现的授权语义。
- UID 必须来自经过验证的认证上下文，不得信任请求体、query 或调用方自带 UID。
- RAG 保留真实引用和无证据保护；PHASE 16 relevance gate 仍为 `BLOCKED`。
- 不把历史静态证据、配置存在或接线存在写成当前运行时验证。
- Docker、MySQL、Redis、DeepSeek、WSL、部署操作符合当前阶段授权；PHASE 8E 仍为 `BLOCKED`，Docker Engine 当前状态未重新验证。
- 既有 dirty/untracked 和受保护缓存目录不得清理、覆盖或移动。

### 6.5 任务结束汇报

协议 §6 要求只汇报：

1. 实际读取的关键文件；
2. 实际修改的文件（没有则写“无”）；
3. 验证结果：静态、单元/集成、运行时、未执行项分开；
4. 未解决问题及 `BLOCKED` / `UNKNOWN` / `NOT_VERIFIED`；
5. 是否超出原授权；若超出，说明发现时刻、原因和停止/回退情况。

## 7. 验收核对

| 验收项 | 结果 | 证据 | 边界 |
| --- | --- | --- | --- |
| 存在清晰、唯一的 DSH 上下文读取入口 | VERIFIED | `AGENTS.md:5-9` 指向协议；协议 §2 定义顺序；`docs/` 无第二份协议 | 唯一性指“自动加载入口”；地图是导航文件，不是第二个自动入口 |
| T0–T4 可直接执行且与地图一致 | VERIFIED_STATIC | 协议 §3（41–49）；地图 `docs/AI-CODE-MAP.md:454-462` 定义 T0，协议复用地图 T1 表 | 未逐任务运行验证 |
| 阶段报告读取规则明确 | VERIFIED | 协议 §4（59–67） | 规则文本已落地，不证明执行 |
| 冻结决策和授权边界保留 | VERIFIED_STATIC | 协议 §5（69–84） | 与 `AGENTS.md`、PHASE 14/16/8E 状态一致 |
| 无重复规范、无复杂框架 | VERIFIED | 只新增 1 份协议；协议 §7 明确不建立第二套分层/Agent 框架；地图未改 | 未引入代码或运行时组件 |
| 仅修改授权文件 | VERIFIED | `AGENTS.md` 5 行引用；新增协议；新增本报告；地图与 `docs/README.md` 未改 | `AGENTS.md` 原为 untracked，已用备份和哈希记录 |
| 报告记录前后状态与摘要 | VERIFIED | 本报告 §3、§5、§9 | 报告自身哈希在交付说明给出 |
| DSH 自动加载机制 | VERIFIED_RUNTIME（仅 `AGENTS.md`） | 会话系统提示两次：加载 `AGENTS.md`；修改后“Updated instructions from: AGENTS.md” | 不证明协议被自动读取，也不证明后续任务遵守 |

结论：上述 7 项技术验收满足；但因 `AGENTS.md` 是非 DSH 专用的 untracked 项目入口，且详细协议的自动读取/逐任务遵循未验证，阶段总评按 Prompt 条件通过条款定为 **CONDITIONAL PASS**。第 8 项是额外运行时观察，只对 `AGENTS.md` 成立，对详细协议的实际执行程度标为 NOT_VERIFIED。

## 8. DSH 实际加载机制核验

### 8.1 已证实

- DSH 在本会话启动时加载了 `AGENTS.md`。
- 修改 `AGENTS.md` 后，DSH 在同一会话内重新加载并注入更新内容。
- `AGENTS.md` 第 5–9 行的引用在重新加载后的内容中存在。
- 因此，“后续任务从自动加载入口看到协议路径”具备直接运行时证据。

### 8.2 未证实

- 详细协议文件不会自动加载；它需要后续任务按入口引用主动读取。
- 后续任务是否实际读取协议、是否按 T0–T4 执行、是否在报告中区分证据状态，均无法由本阶段静态文件保证。
- 本阶段没有检查 DSH 内部实现，也没有修改任何 harness、系统提示、权限或策略。

### 8.3 结论口径

可以写：

> `AGENTS.md` 的自动加载和变更重载已由本会话运行时证据确认；详细协议通过该入口可发现，但按需读取和逐任务遵循仍为 NOT_VERIFIED。

不可以写：

> DSH 已自动执行该协议。

## 9. Git 前后状态

### 9.1 实施前

| 项目 | 值 |
| --- | --- |
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| `git status --short` | 214 = 54 modified + 160 untracked |
| `git status --short -uall` | 7,096 = 54 modified + 7,042 untracked |

### 9.2 本报告写入前

| 项目 | 值 |
| --- | --- |
| 分支 | `main`（未变） |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变） |
| `git status --short` | 215 = 54 modified + 161 untracked |
| `git status --short -uall` | 7,097 = 54 modified + 7,043 untracked |
| 新增未跟踪 | `docs/DSH-CONTEXT-READING-PROTOCOL.md` 1 项 |
| `AGENTS.md` | 仍为 `?? AGENTS.md`；内容已变，Git 不显示差异 |

### 9.3 本报告写入后（最终）

| 项目 | 值 |
| --- | --- |
| 分支 | `main`（未变） |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变） |
| `git status --short` | 216 = 54 modified + 162 untracked |
| `git status --short -uall` | 7,098 = 54 modified + 7,044 untracked |
| 新增未跟踪 | 协议 1 项 + 本报告 1 项 |
| 受跟踪文件 diff | 本阶段未新增 tracked 修改；`git diff` 仍有 54 个阶段前既有 modified 文件 |
| Git 写操作 | 无 add/commit/reset/checkout/clean/stash/worktree |

说明：

- 54 个既有 modified 文件全部保留，未恢复到 HEAD。
- 既有 untracked 文件全部保留；本阶段新增 2 个 untracked 文件（协议、报告）。
- `AGENTS.md` 修改前后都计为 1 个 untracked 项，因此 short 计数只增加 2，不是 3。
- 本报告写入后已复核：short 216、uall 7,098，与上表一致。

## 10. 风险、限制与后续维护

### 10.1 风险

1. **协议是行为约束，不是强制机制。** 后续任务可能仍跳过详细协议；需要在每个任务的开始/结束汇报中核验。
2. **`AGENTS.md` 是 untracked。** 该入口文件没有 Git 历史保护，存在被覆盖、移动或误清理的风险；本阶段已保留临时备份和哈希，但没有获得 Git 跟踪或提交授权。
3. **地图可能漂移。** 协议把 T1 清单委托给 `docs/AI-CODE-MAP.md`；若源码变化而地图未更新，读者应按协议要求指出差异并定向核对，不能凭地图猜测。
4. **没有自动哈希校验。** 本阶段没有加入脚本或 CI 检查协议/地图哈希，避免扩大范围；后续若要防漂移，应单独授权。
5. **`docs/README.md` 未加入口。** 这是有意的范围控制；发现路径依赖 `AGENTS.md`，而不是文档索引。若未来需要文档站点可发现性，应单独修改索引。

### 10.2 未验证事项

- 后续任务是否真正按 T0–T4 执行：NOT_VERIFIED。
- 详细协议是否会在新会话中被读取：NOT_VERIFIED（取决于任务是否遵循入口引用）。
- 协议文本与未来源码变化的一致性：UNKNOWN，需要任务级核对。
- 任何构建、测试、运行、Docker、数据库、RAG、前端、生产验收：`NOT_VERIFIED`（本阶段未授权、未执行）。

### 10.3 维护规则

- 协议内容变化时，在获得文档修改授权的阶段内做最小修订，并记录前后 SHA-256 和理由（协议 §7）。
- 地图仍是 T0–T4 和模块清单的唯一权威；协议不复制模块表。
- `AGENTS.md` 只保留入口和最高优先级边界，不展开详细规则。
- 若未来把 `AGENTS.md` 纳入 Git 跟踪，需要单独授权；本阶段未执行。

## 11. 执行边界与未执行操作声明

本阶段实际执行：

- 读取 `AGENTS.md`、`docs/AI-CODE-MAP.md` 的相关段落、`docs/README.md`、`CODEX-AUTONOMOUS-DEVELOPMENT.md` 的入口段落；
- 用只读命令核对文件行数、字节数、SHA-256、tab/行尾空格、Git 分支/HEAD/status；
- 新增协议文件和本报告；
- 在 `AGENTS.md` 增加 5 行入口引用。

本阶段明确未执行：

- 任何 Go/Node/Python 构建或测试；
- 任何 Docker/WSL/MySQL/Redis/DeepSeek/Playwright 操作；
- 任何 Migration、Seed、SQL、DDL、DML；
- 任何项目服务启动；
- 任何 Git 写操作；
- 任何缓存、临时目录、旧二进制、容器、镜像、卷的清理或修改；
- 任何源码、配置、测试、Migration、API、Dockerfile、Compose、RAG、前端修改；
- 读取任何 `.env`、密码、JWT Secret、API Key、DSN 或证书私钥。

本阶段没有把任何历史 PASS 当作当前 PASS，也没有把 `AGENTS.md` 的自动加载扩大解释为详细协议已自动执行。

## 12. 文件变更清单

| 文件 | 操作 | 修改前 | 修改后 |
| --- | --- | --- | --- |
| `AGENTS.md` | 增加 5 行入口引用 | 57 行 / 7,918 B / `4DD4F1DDBBC969525C6D581B8B2ACBFADB78AD3FAED0D9D8BCA43BD95A28BA9A` | 62 行 / 8,349 B / `3427620CA07A1689970ECD7C1A29D58B85A98507684EF9578CA1502CFC53E622` |
| `docs/DSH-CONTEXT-READING-PROTOCOL.md` | 新建 | 不存在 | 107 行 / 7,818 B / `B88A1133716DD0F98F06B66DE1E3F9B3F883DAFA9CA8FA467FC72D3D6D61B8B8` |
| `docs/phase19-dsh-context-reading-protocol-report-2026-11-27.md` | 新建 | 不存在 | 本报告；自身 SHA 由交付说明给出 |
| `docs/AI-CODE-MAP.md` | 未改 | 578 行 / 42,055 B / `25441C7682E50661976F27D7A2B96EFC742988E5F0E30FB59C6C160DE936D2B1` | 同左 |
| `docs/README.md` | 未改 | 62 行 / 12,409 B / `1F5E26120DCA25E1A97AB3AFAB084F91853655FAC669DDF616F4456579A7A3B8` | 同左 |

## 13. 最终结论

PHASE 19 的文档规范技术落地完成，阶段总评为 **CONDITIONAL PASS**：

- 条件一：入口引用落在非 DSH 专用的 `AGENTS.md`，该文件为 untracked；修改仅 5 行且在 Prompt 许可内，但无法获得 Git 历史保护。
- 条件二：详细协议按需读取，后续任务是否自动遵循仍是 `NOT_VERIFIED`。
- 有唯一、可发现的 DSH 项目上下文入口；
- T0–T4 规则可直接执行，且与代码地图的权威定义一致；
- 阶段报告读取规则、冻结决策、授权边界和任务收尾汇报均已写入；
- 没有复制地图、没有建立第二套分层体系、没有修改源码/配置/测试；
- 修改范围仅 `AGENTS.md` 的 5 行入口引用、新增协议、新增报告；
- Git 分支和 HEAD 未变，本阶段未新增 tracked 修改，54 个既有 modified 与既有 untracked 全部保留；
- `AGENTS.md` 自动加载有运行时证据，但详细协议的逐任务执行仍是 NOT_VERIFIED。

本阶段到此停止，不进入 PHASE 20，不执行任何构建或清理。
