# S3-D-101 Gate 1 设计定稿：生产请求单一构造、Thinking 强制 disabled、目标白名单启动校验

## 0 文档信息

| 项 | 值 |
|---|---|
| 文件 | docs/phase6-step5-s3d-101-design.md |
| 任务 | S3-D-101 / 第六阶段 Step 5 |
| Gate | Gate 1（只读复核 + 设计定稿；v2 修订） |
| 文档版本 | v2（Gate 1 修订；v1 = 59577 B / read totalLines 839 / SHA-256 E9C22818…DEAC） |
| 授权语句 | 「批准 S3-D-101 Gate 1」（用户 m00338，2026-11-23）；「修订 Gate 1，有条件通过；Gate 2 暂不授权」（用户 m00512，2026-11-23） |
| 上游 | docs/phase6-step5-s3d-101-task.md（Gate 0 任务书；v1 上游 57755 B / 821 换行 / SHA-256 0C07EF4F5E082F36B1F81EA75BFB61B93A6BE634B29C57A6392779E7DAD274B8；本 v2 已同步修订 Q-7 条目，修订后哈希见本轮交付记录，不回写正文以避免哈希递归）；docs/phase6-step5-s3d-001-preflight-review.md（S3-D-001 审查报告） |
| 代码基线 | v1 复核时 HEAD ef7859d655683f63aad939193440bad2ac6e6aa4，分支 main；工作区 144 项（46 M / 98 ?? / 0 staged）；v2 修订前工作区 145 项（46 M / 99 ?? / 0 staged，含设计 v1）；git diff --check 退出码 0 |
| 复核时间 | 2026-11-23（Asia/Shanghai）；v2 修订同日，基于同一 HEAD |
| 本轮写操作 | v1 仅新增本文件。v2 仅修改本文件与 docs/phase6-step5-s3d-101-task.md 的 Q-7 条目（FR-04 / Q-1 / ST-5 / ST-8 / AC-8 及相关一致性表述）。未改任何 Go/Python/Vue 源码、测试、配置、Prompt、Provider 参数、CallCounter、docs/README.md、根 README.md 或其他文档；未改 config.yaml |
| 文档状态 | v2 待用户评审；Gate 2 未授权。本文件不构成 Gate 2 授权，不构成真实 API 调用授权 |

## 1 摘要与 Gate 1 结论

### 1.1 设计结论摘要

1. **唯一生产启动路径已核实**：仓库内只有 cmd/api 会初始化生产 App 与真实 Provider；migrate / seed 不初始化 AI；llmprobe 是独立运维探针，自带更严的官方端点白名单；s3c002verify / s3c002verifyrun 不引用 llm 包。白名单 guard 接线在 cmd/api/main.go 可行，且在 DB/Redis 连接之前（fail-closed 不依赖数据库）。
2. **Base URL 定稿修订**：生产客户端最终 URL 为 baseURL + "/chat/completions"（openai.go:147），构造时对 baseURL 执行 TrimSpace + TrimRight("/")（openai.go:49）。S3-C-001 / S3-C-002-D-001 已接受真实调用使用的 Base URL 是 https://api.deepseek.com（不带 /v1），llmprobe 的 validateTarget 也精确拒绝 /v1。因此白名单常量 AuthorizedAIBaseURL 定稿为 https://api.deepseek.com；任务书 Q-1 建议的 https://api.deepseek.com/v1 属于未经验证的预置值，必须修订（DEV-1）。
3. **构造器方案可行**：生产唯一请求构造点为 ai_service.go:378-385，全部六字段可直接映射；新增 llm.BuildChatRequest 后调用点 8 行替换为 8 行，净变化 0（任务书 D2 的「约 -1 行」为计数误差，DEV-5）。openai.go 无需修改：Thinking 非 nil 时必然序列化为 payload["thinking"]={"type":"disabled"}（openai.go:127-131）。
4. **白名单单源方案可行**：在 config 包追加一组常量和纯方法 CheckAuthorizedTarget，不读 env、不读 Key、不做 IO；在 main.go Load 之后、CheckStartupKey 之后调用。env 覆盖（config.go:375-381）发生在 Load 内，因此 guard 看到的是最终生效配置，R-3 的「覆盖前值」风险闭合。
5. **测试方案需两处修订**：任务书 ST-3/ST-4 要求复用 ai_service_test.go:45-60 的 fakeLLM，但该文件是 package service_test，被测 generate 需要 package service，包边界不可见；改为同包新增最小 fake（DEV-2）。ST-5 / ST-8 / ST-13 的 Base URL 取值随 DEV-1 重映射（DEV-3）。

### 1.2 Gate 1 判定

| 判定项 | 结果 | 依据 |
|---|---|---|
| 设计是否就绪，可提交 Gate 2 评审 | PASS（v2 修订完成） | 第 5-13 节给出可实施设计、精确 diff 预算与回滚；第 19 节列出 v2 逐项修订 |
| 是否存在阻塞性源码不一致 | 无 | 参数值/测试实现口径修订，不改变 FR 语义与边界 |
| 是否发现 P0 级新风险 | 无 | 新增风险最高 P1；见第 15 节 |
| 是否改变 S3-D-001 GO/NO-GO | 不改变 | 生产切真实 Provider / 真实调用 / S3-E 仍 NO-GO；本任务只闭合三项前置 |
| 本轮是否越权 | 无 | v2 仅修改本设计文档与任务书 Q-7 条目（两文件） |

Gate 1 的结论是：v1 经源码/测试/范围三路只读复核后，用户 m00512 决定「修订 Gate 1，有条件通过；Gate 2 暂不授权」。本 v2 已落实 Q-7 至 Q-12 全部决策、任务书 Q-7 条目同步修订、三处引用漂移更正、AC/取证/回滚修订，并新增 R-22 登记；逐项见第 19 节。**Gate 2 仍需独立语句「批准 S3-D-101 Gate 2」，且不得早于本轮 v2 评审通过。**

## 2 执行边界与复核方法

### 2.1 授权边界（本轮实际执行）

允许且已执行：读取源码/配置/文档、grep/glob、只读 Git 命令（rev-parse / branch / status / diff --check）、文件哈希与行数统计、修订本设计文档、修订任务书 Q-7 涉及条目。

未执行：真实 LLM 调用；llmprobe；CallCounter Reserve/Complete；MySQL/Redis/Migration/Seed；Go 测试；构建或替换二进制；Git 写操作；读取任何 Key 值；读取或转移 AIH_CARRIER 的值；未修改任何 Go/Python/Vue 源码、测试、配置、docs/README.md、根 README.md 或其他文档。

### 2.2 复核方法

- 以 HEAD ef7859d 工作区当前内容为准重新核对行号与签名，不直接沿用 S3-D-001 或任务书行号；发现漂移时在本文记录实际行号。
- 每项结论至少给出一条源码证据（文件 + 行号 + 关键代码/文本）；证据不足的结论标记 UNKNOWN，不用推测替代。
- 对任务书建议实现逐项做「与源码是否一致」核对；不一致记入第 16 节 DEV 清单，不擅自扩大范围。
- 只读检查环境变量存在性/长度，不读取值；AIH_CARRIER 本轮未做任何处理。

### 2.3 复核基线文件哈希（Gate 2 前 before 基线）

| 文件 | 大小(B) | 行数（换行计） | SHA-256 |
|---|---:|---:|---|
| backend/internal/service/ai_service.go | 27656 | 767 | FF6DDBD7165B744BD8834146D45E47D62F4A9374F0BDD5576EDE13B06C2DCEED |
| backend/internal/config/config.go | 16208 | 434 | 04A611391ED3F07E6BE0D093334BFA82C2DCE98248BF19DBBAAB3AFF307A5A5F |
| backend/cmd/api/main.go | 3314 | 115 | 473B865DADC10A5965B2E4CB2933C9F933598EC47A964BF68B56C827647EA652 |
| docs/ai.md | 15992 | 214 | F5CE7A7ACFDB1D7D48791BADEE178F4CCFA05E7AF6B694BB7E2EADF2C3CA1730 |
| docs/README.md | 11796 | 59 | 1D9843072E333D7FB1711F3064CD17A22E5F903843EF13A1988C84DFC52C8780 |

说明：行数按换行符计数（wc -l 口径）。经 reviewer-a-source 实测复核：上述 5 个文件均以换行结尾，read 工具 totalLines 与换行数一致（实测 767 / 434 / 115 / 214 / 59），不存在「换行数 + 1」；v1 此处表述已更正。Gate 2 必须以本表为 before 基线重新实测并记录，不得只抄本表。

## 3 Q-1 至 Q-6 的落地

| 编号 | 用户决策（m00338） | Gate 1 处理与设计落地 |
|---|---|---|
| Q-1 | Provider 固定 deepseek；Model 固定 deepseek-flash；Base URL 待核实，须与真实调用证据一致 | 核实结果：已接受真实调用 Base URL 为 https://api.deepseek.com（无 /v1）；白名单定稿为该值。deepseek + 空 base_url 会回落到预置 /v1 而启动失败（有意 fail-closed），生产必须显式设 AIH_AI_BASE_URL。见第 5、8 节，DEV-1 |
| Q-2 | AI 关闭时跳过真实 Provider 目标校验 | 实现为 !EnabledValue() 直接返回 nil。注意 EnabledValue 语义：Enabled=nil 视为启用（config.go:123-129），只有显式 false 才豁免；nil 不会放行错误三元组。见第 8.7、10 节 |
| Q-3 | 有条件确认：核实 cmd/api 唯一生产启动路径，及其他真实 Provider 初始化入口 | 已核实唯一（第 4 节）；bootstrap.New 目前只有 cmd/api/main.go:73 调用。残余风险：bootstrap.New 是导出函数且不返回 error，未来新增 main 复用会绕过 main-only guard；本轮不改其签名（R-13 / INFO） |
| Q-4 | Mock 豁免白名单，但不得放宽真实 Provider 限制 | 校验函数先判 mock（ToLower + TrimSpace）再判三元组，mock 直接 nil；非 mock 无任何豁免分支。测试与工作区当前 config.yaml（provider=mock）不受影响。见第 8.7 节 |
| Q-5 | Gate 2 独立授权语句「批准 S3-D-101 Gate 2」 | 本文件不构成授权；第 20 节重申 |
| Q-6 | 生产模型固定 deepseek-flash，不允许 env/请求参数/其他配置入口覆盖 | 白名单常量冻结；env AIH_AI_MODEL 可注入但只有值等于 deepseek-flash 才能启动，否则 Fatal；请求级无 model 字段来源（ChatReq 无 model），无请求参数切换路径。见第 8.4 节 |

结论：Q-1 至 Q-6 均可落地；Q-1 的具体 Base URL 值已由 Q-7 确认（用户 m00512）：provider=deepseek、model=deepseek-flash、base_url=https://api.deepseek.com（无 /v1）；任务书 FR-04/Q-1 已同步修订。

## 4 唯一生产启动路径核实（Q-3）

### 4.1 Go main 入口全集

命令（只读）：glob backend/cmd/**/main.go；grep "bootstrap.New"、"llm.FromConfig"、"internal/ai/llm"。

| 入口 | 是否初始化 App | 是否可初始化真实 Provider | 用途 | 证据 |
|---|---|---|---|---|
| backend/cmd/api/main.go | 是，唯一 | 是，唯一生产路径 | HTTP API 服务 | main.go:31 Load → :36 logger → :53 CheckStartupKey → :58 NewDB → :68 NewRedis → :73 bootstrap.New → :84 ListenAndServe |
| backend/cmd/migrate/main.go | 否 | 否 | 只执行 DB migration | 无 bootstrap.New / llm 引用 |
| backend/cmd/seed/main.go | 否 | 否 | 只写种子数据 | 无 bootstrap.New / llm 引用 |
| backend/cmd/llmprobe/main.go | 否 | 是（独立探针） | 真实调用探针，自带上限白名单 | main.go:12-13 officialBaseURL（注释明确不带 /v1）；:43-45 默认 deepseek / deepseek-flash / officialBaseURL；:51 StrictOfficial=true；run.go:300-317 validateTarget 精确匹配 |
| backend/cmd/s3c002verify/main.go | 否 | 否 | 计数器验证器 | grep internal/ai/llm 0 命中 |
| backend/cmd/s3c002verifyrun/main.go | 否 | 否 | 计数器验证运行器 | grep internal/ai/llm 0 命中 |

### 4.2 装配链唯一性

- 唯一 bootstrap.New 调用：backend/cmd/api/main.go:73。（bootstrap.NewDB 在 :58、bootstrap.NewRedis 在 :68，不涉及 Provider。）
- 唯一 llm.FromConfig 生产调用：backend/internal/bootstrap/app.go:61；其余命中在 llm/provider_test.go（测试）。
- 唯一生产 llm.Client 注入点：bootstrap/app.go:60-62 构造 AIService 时注入；无其他 Service 持有 llm.Client（S3-D-001 已核实，本 Gate 复核行号一致）。
- 结论：当前仓库内无法通过其他 main、其他 Service 或路由构造真实 Provider 而不经过 cmd/api 启动路径。

### 4.3 部署与文档入口

- 生产镜像：backend/Dockerfile:8 固定 go build ./cmd/api；:19 ENTRYPOINT /app/api -config /app/configs/config.yaml。
- 编排：deploy/docker-compose.yml:60-63 api 使用该 Dockerfile；:71-81 env 注入 AIH_AI_PROVIDER / BASE_URL / MODEL / API_KEY。
- 本地/文档：Makefile:21、:30 指向 ./cmd/api；README.md:15、:54、:140；docs/ai.md:128、:131；docs/database.md:312 均以 cmd/api 为服务入口。
- llmprobe 不在镜像构建与编排中，只能人工执行，且有独立的 Confirm + 预算 + 计数 + 官方白名单校验。

### 4.4 结论与残余风险

结论：Q-3 的「cmd/api 为唯一生产启动路径」成立；guard 只接线在 main.go 符合用户条件确认。

残余风险（不阻塞，INFO/P2）：

1. bootstrap.New 是导出函数且返回 *App（无 error）。未来若新增 main 复用 bootstrap.New 而不复制 guard，会绕过白名单。当前无此入口。建议后续在 bootstrap 装配层重构（返回 error）时把 guard 下沉，需新任务书（R-13）。
2. 二进制级绕过（任何人改代码后自行编译）不属于本任务可在仓库内防御的范围；本设计目标是把「仓库内合法启动路径」收紧为 fail-closed。

## 5 Base URL 定稿（Q-1 关键修订）

### 5.1 客户端 URL 拼接方式

证据链：

1. openai.go:42-56 NewOpenAICompatible 保存 baseURL：:49 `baseURL: strings.TrimRight(strings.TrimSpace(opt.BaseURL), "/")`。
2. openai.go:147 发起请求：`http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", body)`。无 /v1 自动补全、无版本前缀逻辑。
3. provider.go:19-25 FromConfig 将 cfg.BaseURL 原样交给 OpenAIOptions；provider.go:15-18 mock 分支不构造 HTTP 客户端。
4. bootstrap/app.go:61 `llmClient := llm.FromConfig(&cfg.AI)` 是生产唯一装配点。

因此最终请求 URL = TrimRight(TrimSpace(配置 base_url), "/") + "/chat/completions"。配置是否带尾部斜杠、首尾空白不影响最终 URL；是否带 /v1 会改变路径。

### 5.2 配置来源与回落优先级

| 层级 | 行为 | 证据 |
|---|---|---|
| YAML config.yaml | 读取 ai.provider / base_url / model / api_key | config.go:341-360 |
| 环境变量覆盖 | AIH_AI_PROVIDER / AIH_AI_BASE_URL / AIH_AI_MODEL / AIH_AI_API_KEY 非空即覆盖 | config.go:375-381 |
| Validate → ApplyDefaults | provider 归一化小写；provider 空→deepseek；base_url 空→预置；model 空→预置 | config.go:409-419、:187-203 |
| deepseek 预置 | BaseURL=https://api.deepseek.com/v1；Model=deepseek-chat | config.go:114-121 |

当前仓库 config.yaml:38-42：provider=mock，base_url/api_key/model 均为空，因此本地默认不发起真实 HTTP，不受本次白名单影响。

### 5.3 已接受真实调用证据（决定性）

| 证据 | 内容 |
|---|---|
| docs/phase6-step5-s3c-001-execution-report.md:10-11 | Provider=deepseek，Model=deepseek-flash，Base URL=https://api.deepseek.com（不带 /v1） |
| 同上 :57 | 探针在环境变量 UNSET 时使用默认 deepseek / deepseek-flash / https://api.deepseek.com；validateTarget 精确校验 |
| 同上 :94 | 调用目标与端点记录 |
| docs/phase6-step5-s3c-002-d-001-execution-report.md:69 | Base URL=https://api.deepseek.com |
| backend/cmd/llmprobe/main.go:12-13 | 注释与常量明确「不带 /v1」 |
| backend/cmd/llmprobe/run.go:300-317 | validateTarget 要求 TrimRight(TrimSpace(BaseURL),"/") == officialBaseURL，即 /v1 会被拒绝 |

结论：真实调用验证过的端点是 https://api.deepseek.com + /chat/completions。https://api.deepseek.com/v1 虽可能是厂商文档允许的另一种写法，但**本项目从未用真实调用验证 /v1 路径**，且探针代码主动拒绝它。按用户「优先保持已验证的调用路径，不得未经论证修改」的指令，生产白名单必须取无 /v1 值。

### 5.4 定稿值

```
const (
	AuthorizedAIProvider = "deepseek"
	AuthorizedAIModel    = "deepseek-flash"
	AuthorizedAIBaseURL  = "https://api.deepseek.com"
)
```

判定口径：provider 归一化后必须 == deepseek；model TrimSpace 后必须 == deepseek-flash；base_url TrimSpace + TrimRight("/") 后必须 == https://api.deepseek.com。

### 5.5 影响与迁移

1. provider=deepseek 且 base_url 留空（YAML 空且 env 未设）时，ApplyDefaults 会填入预置 /v1，guard 将 Fatal。这是有意的 fail-closed：宁可启动失败，也不静默走未验证路径。
2. 生产部署必须显式设置 AIH_AI_BASE_URL=https://api.deepseek.com（与 AIH_AI_PROVIDER=deepseek、AIH_AI_MODEL=deepseek-flash 一起）。
3. 因为 guard 在 Load 之后执行，无论 YAML 还是 env 提供，最终值都会被校验；不存在「配置文件写 /v1 但 env 写正确值却被放行」的漏洞（最终生效值正确才放行）。
4. mock 环境与 AI 关闭环境完全不受影响（第 10 节）。
5. 本任务不改 config.yaml、不改 deploy/**；运维迁移动作写入 docs/ai.md 新增小节（Gate 2 文档增量）。

### 5.6 与既有文档/模板的偏差（必须记录）

| 位置 | 现状 | 与定稿的关系 | 处置 |
|---|---|---|---|
| docs/phase6-step5-s3d-001-preflight-review.md:872 | 建议 Base URL 预设 https://api.deepseek.com/v1 | 与真实调用证据不一致；该建议未被真实验证 | 由本文 DEV-1 修正口径，不回改该报告（历史报告不可改写） |
| docs/phase6-step5-s3d-101-task.md（Q-1 / FR-04 / ST-5） | 白名单建议 /v1 | 被本文修订为无 /v1 | DEV-1 / DEV-3，Gate 2 前用户确认 |
| deploy/.env.example:14-15 | 注释写「BASE_URL/MODEL 留空，按 provider 预置」，deepseek 预置为 /v1 + deepseek-chat | 与生产接入要求冲突（会启动失败） | 本任务禁改 deploy/**；建议新开部署模板修订任务（Q-10 / R-11） |
| deploy/docker-compose.yml:77-81 | 注释同上；AIH_AI_BASE_URL 默认空 | 同上 | 同上 |
| docs/README.md:46 | s3d-101-task 索引描述含 /v1 三元组 | 已过时 | 任务书第 9.2 节不允许改既有行；需用户决定（Q-11 / R-20） |
| docs/ai.md:44 | 「base_url: "" 留空按 provider 预置」 | 一般描述仍成立，但生产真实 Provider 场景新增必填约束 | Gate 2 仅追加小节说明，不改既有行 |

## 6 生产请求构造器定稿

### 6.1 位置与签名

- 新增文件：backend/internal/ai/llm/request.go（与 llm.go 同包）。
- 理由：Request / ThinkingConfig 定义在 llm 包；service 已依赖 llm；同包可让「生产唯一构造点」在静态检查与测试中都易于验证；不引入新依赖（仅 import time）。
- 定稿签名（与任务书 D1 一致）：

```go
func BuildChatRequest(
	model string,
	messages []Message,
	temperature float32,
	maxTokens int,
	timeout time.Duration,
	jsonMode bool,
) *Request
```

- 不提供任何可指定 Thinking 的变体 API；不新增配置项、env、请求参数。

### 6.2 实现文本（计划写盘内容，≤40 行）

```go
package llm

import "time"

// BuildChatRequest 构造生产对话请求。
// 生产代码只能通过本函数构造 llm.Request；Thinking 无条件固定为 disabled，
// 不提供配置项、环境变量或参数旁路。
func BuildChatRequest(
	model string,
	messages []Message,
	temperature float32,
	maxTokens int,
	timeout time.Duration,
	jsonMode bool,
) *Request {
	return &Request{
		Model:       model,
		Messages:    messages,
		Temperature: temperature,
		MaxTokens:   maxTokens,
		Timeout:     timeout,
		JSONMode:    jsonMode,
		Thinking:    &ThinkingConfig{Type: ThinkingDisabled},
	}
}
```

行数预算：约 25 行（含注释），低于任务书 40 行上限。无分支、无校验、无 IO、无默认值填充；默认值仍由 config 层负责。

### 6.3 字段对账（替换前 → 构造器入参）

| 替换前字段（ai_service.go:378-385） | 新来源 | 一致性 |
|---|---|---|
| Model: s.cfg.AI.Model | 入参 model | 同值 |
| Messages: messages | 入参 messages | 同切片，引用语义不变（与直接字面量相同） |
| Temperature: s.cfg.AI.Temperature | 入参 temperature | 同值 |
| MaxTokens: s.cfg.AI.MaxTokens | 入参 maxTokens | 同值 |
| Timeout: s.cfg.AI.Timeout | 入参 timeout | 同值 |
| JSONMode: jsonMode | 入参 jsonMode | 同值（首次 true，降级后 false，逻辑不动） |
| Thinking: 无字段（nil） | 构造器内固定 &ThinkingConfig{Type: ThinkingDisabled} | 唯一语义变更，且为目标变更 |

messages 未做深拷贝：替换前也是把切片直接放入 Request，语义等价；Generate 在返回前完成序列化，循环后续 append 不影响已发出的请求。

### 6.4 调用点精确 diff（ai_service.go 单 hunk）

替换范围：backend/internal/service/ai_service.go:378-385（8 行）。

替换前：

```go
		req := &llm.Request{
			Model:       s.cfg.AI.Model,
			Messages:    messages,
			Temperature: s.cfg.AI.Temperature,
			MaxTokens:   s.cfg.AI.MaxTokens,
			Timeout:     s.cfg.AI.Timeout,
			JSONMode:    jsonMode,
		}
```

替换后：

```go
		req := llm.BuildChatRequest(
			s.cfg.AI.Model,
			messages,
			s.cfg.AI.Temperature,
			s.cfg.AI.MaxTokens,
			s.cfg.AI.Timeout,
			jsonMode,
		)
```

净变化 0 行；1 hunk；:387 Generate、:391-398 降级、:400-405 重试判断、:408-419 解析与 repair、:421-425 返回全部不动。

### 6.5 静态约束与验收口径（AC-1）

任务书 AC-1 期望「生产代码中 llm.Request{ 字面量仅剩构造器内部一处」。同包构造器写的是 &Request{（不是 llm.Request{），且 llmprobe/run.go:250 保留一处独立字面量。因此 Gate 2/3 必须按以下精确口径取证：

| 检查 | 命令（backend 目录或仓库根，只读） | Gate 2 后期望 |
|---|---|---|
| 生产 service 内联字面量消失 | grep -rn "llm.Request{" backend/internal --include=*.go | 0 命中（原 ai_service.go:378 消失） |
| 构造器内唯一同包字面量 | grep -rn "&Request{" backend/internal --include=*.go（排除 *_test.go） | 仅 backend/internal/ai/llm/request.go 1 处 |
| 生产构造调用点 | grep -rn "llm.BuildChatRequest" backend --include=*.go | 仅 backend/internal/service/ai_service.go:378 1 处 |
| 运维探针基线 | grep -rn "llm.Request{" backend/cmd/llmprobe --include=*.go | 1 处（run.go:250），且 Thinking 显式 disabled（run.go:257-259），属冻结基线，不改 |
| 无 Thinking 开关 | grep -rn "ThinkingEnabled" backend/internal --include=*.go | 仅类型定义/序列化分支/测试引用（llm.go:35-36、openai.go:108、thinking_test.go:21），无生产赋值（v2 口径修订） |

上述口径是把 AC-1 的意图（生产请求只能经构造器、Thinking 只能 disabled）落成可复核命令；llmprobe 不在本任务写范围（任务书第 9.3 节禁止修改）。该口径差异记入 DEV-4。

v2 增补：所有静态 grep 口径都必须「输出非空且命中数符合预期」才可判 PASS；grep 无输出、命令拼写错误或命中额外非预期文件均判 FAIL。grep 属静态证据，不属于任务书 §10.3 的测试运行命令，不改代码、不执行程序。

## 7 Thinking 参数设计

### 7.1 数据路径与现状

- llm.ThinkingType / ThinkingConfig 定义：llm.go:31-45；Request.Thinking 为 *ThinkingConfig：llm.go:57-59。
- 序列化：openai.go:106-113 先校验非 nil Thinking 必须是 enabled/disabled（其他值拒绝）；:127-131 仅当非 nil 时 payload["thinking"] = map[string]string{"type": string(...)}。
- 现状缺陷（S3-D-001 P0-2）：生产字面量 ai_service.go:378-385 未设置 Thinking，因此 nil → 请求 JSON 不含 thinking 字段 → DeepSeek 使用自身默认行为（可能开启 thinking），不符合本项目要求。
- llmprobe 已显式 disabled：run.go:257-259（注释说明 thinking 会忽略 temperature、改变输出预算与计费），且 run_test.go:322 有 disabled 测试。

### 7.2 强制点设计

唯一强制点在 llm.BuildChatRequest 内：`Thinking: &ThinkingConfig{Type: ThinkingDisabled}`，无分支、无参数、无可空值。任何经生产 service 发出的对话请求都必然携带：

```json
{"thinking":{"type":"disabled"}}
```

不改 openai.go：其现有「非 nil 必发、非法值拒绝」语义正好满足要求；改它会扩大范围并触碰已接受基线（任务书第 9.3 节禁止）。

### 7.3 无开关保证

- 生产代码不新增 thinking 配置项 / env / 请求字段；ChatReq（dto/request/ai.go:15-23）无 thinking/model 字段，客户端无法切换。
- 不提供 BuildChatRequestWithThinking 之类旁路 API。
- 静态检查：生产代码 grep "ThinkingEnabled" 应为 0；grep "Thinking:" 在 backend/internal（排除测试与 llm 包定义/探针）应仅构造器命中。

### 7.4 两层验证

| 层 | 测试 | 断言 |
|---|---|---|
| 客户端序列化 | request_test.go ST-2（httptest 捕获请求体） | thinking.type=="disabled"；stream == false（openai.go:118 固定写入 false）；model/messages/temperature/max_tokens 正确；请求次数 1；APIKey 用非空 dummy（openai.go:93 空 Key 早退） |
| Service 生产层 | ai_service_generate_test.go ST-3/ST-4（同包 fake client 捕获 *llm.Request） | req.Thinking != nil 且 Type==ThinkingDisabled；ST-4 降级路径两次请求均 disabled，第二次 JSONMode=false |

两层都离线，不依赖网络/DB/Redis/真实 Key。

## 8 白名单设计

### 8.1 常量（单源，仅 config 包）

定稿值见第 5.4 节。文件位置：backend/internal/config/config.go，追加于 CheckStartupKey（:178-185）之后、ApplyDefaults 注释（:187）之前；单个追加块（常量+方法），以满足任务书第 9.2 节「1 处追加 ≤40 行」。任务书已允许 config.go 作为该实现文件，不新建 production_guard.go（避免触发第 9.1 节清单变更）。

### 8.2 校验函数实现文本（计划写盘内容，约 34 行）

```go
// 生产真实 Provider 唯一授权目标（白名单单源）。
// 冻结：provider/model/base_url 任一不一致都必须启动失败。
// 扩展必须修改代码、通过新的安全审查并重新授权，不允许经 env/配置/请求参数覆盖。
const (
	AuthorizedAIProvider = "deepseek"
	AuthorizedAIModel    = "deepseek-flash"
	AuthorizedAIBaseURL  = "https://api.deepseek.com"
)

// CheckAuthorizedTarget 校验生产真实 Provider 是否落在唯一授权三元组内。
// 豁免：AI 显式关闭；provider=mock（单元/集成测试与本地离线开发）。
// 错误文案只包含配置目标与允许值，不包含 API Key，也不读取环境变量。
func (a *AIConfig) CheckAuthorizedTarget() error {
	if a == nil || !a.EnabledValue() {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(a.Provider), "mock") {
		return nil
	}
	provider := strings.ToLower(strings.TrimSpace(a.Provider))
	model := strings.TrimSpace(a.Model)
	baseURL := strings.TrimRight(strings.TrimSpace(a.BaseURL), "/")
	if provider == AuthorizedAIProvider &&
		model == AuthorizedAIModel &&
		baseURL == AuthorizedAIBaseURL {
		return nil
	}
	return fmt.Errorf(
		"config: AI 生产目标未授权：provider=%q model=%q base_url=%q；只允许 provider=%s model=%s base_url=%s"+
			"（扩展须修改代码并通过新的安全审查）",
		provider, model, baseURL,
		AuthorizedAIProvider, AuthorizedAIModel, AuthorizedAIBaseURL,
	)
}
```

依赖检查：config.go 已 import strings / fmt（现有代码使用），无新增 import；不读 os.Getenv；不引用 APIKey/APIKeyEnv。

### 8.3 归一化规则（与客户端一致）

| 字段 | 归一化 | 依据 |
|---|---|---|
| Provider | strings.ToLower(strings.TrimSpace(...))；mock 判定用 EqualFold | provider.go:15；config.go:190（ApplyDefaults 归一化）；新增方法沿用同款写法 |
| Model | strings.TrimSpace(...) | openai.go:51 客户端也 TrimSpace |
| BaseURL | strings.TrimRight(strings.TrimSpace(...), "/") | openai.go:49 客户端同款；保证 guard 比较值等同最终 URL 前缀 |

大小写对 provider 归一化（DEEPSEEK 可通过）；model 不做大小写折叠（模型名按冻结值精确匹配）；base_url 不做 scheme 改写（http:// 一律拒绝）。

### 8.4 行为矩阵

| AI enabled | Provider（归一化后） | Model / BaseURL | 结果 | 说明 |
|---|---|---|---|---|
| 显式 false | 任意 | 任意 | 跳过（nil） | Q-2；启动不因残留配置失败 |
| nil（默认启用） | mock | 任意 | 跳过（nil） | Q-4；测试/本地默认 |
| nil / true | deepseek | deepseek-flash / https://api.deepseek.com（允许尾部斜杠/空白） | 通过（nil） | 唯一授权目标 |
| nil / true | deepseek | model 空* / deepseek-chat / 其他 | Fatal | *真实启动中 model 空会先被 ApplyDefaults 填 deepseek-chat，因此同样拒绝 |
| nil / true | deepseek | base_url 空* / /v1 / http / 其他域名 | Fatal | *base_url 空会先被 ApplyDefaults 填 /v1，因此同样拒绝 |
| nil / true | qwen/glm/moonshot/openai/其他 | 任意 | Fatal | 真实 Provider 只授权 deepseek |
| 任意 | mock（大小写混合） | 任意 | 跳过（nil） | EqualFold 判定 |

说明：guard 在 Load（含 ApplyDefaults、env 覆盖）之后执行，因此矩阵中的「空值陷阱」是实际启动行为，不是假设。

### 8.5 错误文案与泄密边界

- 文案只拼接归一化后的 provider/model/base_url 与三个允许值；不拼接 APIKey、APIKeyEnv、KeyState，不打印 env 值。
- base_url 本身不是密钥，但若运维把令牌写进 URL，则会出现在错误日志。docs/ai.md 新增小节将明确禁止在 base_url 中携带凭据（R-18 / INFO）。
- 启动日志由 :56 的 Info 行负责 KeyState（已配置/未配置），guard 不重复输出 Key 状态。
- ST-12 用 sentinel Key 验证错误串不含密钥值。

### 8.6 接线（main.go 单 hunk）

位置：backend/cmd/api/main.go:53-56（CheckStartupKey 之后、NewDB 之前）。顺序理由：先保留既有密钥检查语义与顺序（任务书 D4 要求不改），再执行目标校验；两者都在监听与 DB/Redis 连接之前，失败不触碰外部依赖。

替换前：

```go
	if err := cfg.AI.CheckStartupKey(allowNoAPIKey()); err != nil {
		lg.Fatal(err.Error())
	}
	lg.Info("ai provider=" + cfg.AI.Provider + ", api_key=" + cfg.AI.KeyState())
```

替换后：

```go
	if err := cfg.AI.CheckStartupKey(allowNoAPIKey()); err != nil {
		lg.Fatal(err.Error())
	}
	// 生产真实 Provider 目标白名单：非 mock 且 AI 启用时必须与唯一授权三元组一致。
	if err := cfg.AI.CheckAuthorizedTarget(); err != nil {
		lg.Fatal(err.Error())
	}
	lg.Info("ai provider=" + cfg.AI.Provider + ", model=" + cfg.AI.Model + ", base_url=" + cfg.AI.BaseURL + ", api_key=" + cfg.AI.KeyState())
```

净 +4 行，1 hunk，hunk 总行数 8（≤10）；不新增 import；不改变既有启动顺序语义；Error 值不含 Key。

### 8.7 豁免边界

- AI 显式关闭（Enabled=false）跳过：避免「关闭 AI 但残留旧配置」无法启动；这是 Q-2 确认项。
- mock 跳过：真实 Provider 的限制不放宽；guard 的 mock 判定与 provider.go:15-18 的选择逻辑一致（归一化后 == mock 才选 Mock Provider）。
- allowNoKey 不参与：CheckAuthorizedTarget 无 allowNoKey 参数、不读 AIH_AI_ALLOW_NO_KEY；ST-11 验证。
- 探针不参与：llmprobe 使用自己的 validateTarget（更严），不调用本 guard；本任务不改 llmprobe。

## 9 Fail-closed 与迁移

### 9.1 启动失败场景（预期行为）

| 场景 | 启动结果 | 首个错误来源 | 是否触碰 DB/Redis |
|---|---|---|---|
| 生产 provider=deepseek，base_url 未显式设置 | Fatal，提示实际 /v1 与允许值 | CheckAuthorizedTarget（main.go） | 否（在 NewDB 前） |
| 生产 provider=deepseek，model 未显式设置 | Fatal，实际 deepseek-chat | 同上 | 否 |
| 生产 provider=qwen | Fatal | 同上 | 否 |
| 生产 AI 启用但 API Key 缺失 | Fatal（既有行为） | CheckStartupKey | 否 |
| mock 环境 | 正常启动 | — | 正常流程 |
| AI 显式关闭 | 正常启动 | — | 正常流程 |

### 9.2 运维迁移动作（Gate 2 文档将写明）

1. 生产环境显式设置：
   - AIH_AI_PROVIDER=deepseek
   - AIH_AI_MODEL=deepseek-flash
   - AIH_AI_BASE_URL=https://api.deepseek.com（不带 /v1）
   - AIH_AI_API_KEY 按既有密钥注入规范设置（只允许 env/secret，不写 config.yaml，不写入报告/日志）
2. 若继续使用 YAML，需显式写 provider/model/base_url 正确值；空值回落会启动失败。
3. 迁移前后用启动日志确认 provider/model/base_url 与 api_key 状态（日志不含 Key 值）。
4. 回退路径：恢复旧二进制/旧配置即可；本设计无数据迁移、无计数器迁移、无表结构变更。

### 9.3 对 mock / 测试 / 探针的影响

- mock：无影响（guard 豁免；provider.go mock 分支不构造 HTTP 客户端）。
- 单元/集成测试：不调用 cmd/api main，不触发 guard；新增 guard 测试直接调用纯方法。
- llmprobe：不调用 guard；其独立白名单早已要求无 /v1，与本次定稿一致。
- 工作区当前 config.yaml（mock）：本地 go run ./cmd/api 不会因 guard 失败。

## 10 Mock / AI 关闭行为表

| 环境/配置 | Provider 选择 | 真实 HTTP | guard 结果 | 依据 |
|---|---|---|---|---|
| 单元测试（新增 L1） | 不构造 Provider；直接测纯函数/构造器/httptest | 否（httptest loopback 除外） | 不涉及启动 guard | 第 11 节 |
| 集成测试（既有 service_test） | 注入 fake LLM；config provider=mock | 否 | 不涉及 cmd/api | ai_service_test.go:62-77 |
| 本地开发（当前 config.yaml） | mock | 否 | 跳过 | config.yaml:38；provider.go:16-18 |
| 本地开发（手工切 deepseek） | deepseek | 是（若调用 chat） | 必须显式无 /v1 三元组，否则启动失败 | 第 5、8 节 |
| 生产 | deepseek | 是 | 必须唯一三元组；否则启动失败 | 同上 |
| AI 显式关闭 | 任意（不构造调用） | 否（Chat 返回 503/60003 由 AI 关闭逻辑处理） | 跳过 | Q-2；config.go:123-129 |
| llmprobe | deepseek | 是（需 Confirm + 预算 + 计数） | 不调用 guard；独立 validateTarget | 第 4.1 节 |
| 缺少 Key + allowNoKey=1 | 非 mock 仍会选真实 Provider | 调用时 503/60003 | guard 仍校验目标；allowNoKey 不放宽白名单 | ST-11；docs/ai.md:76-79 |

## 11 测试矩阵定稿

### 11.1 文件、包与偏差决策

| 文件 | 包 | 内容 | 任务书偏差 |
|---|---|---|---|
| backend/internal/ai/llm/request_test.go（新增） | package llm | ST-1、ST-2 | 无 |
| backend/internal/service/ai_service_generate_test.go（新增） | package service | ST-3、ST-4 + 本地最小 fake client | DEV-2：不能复用 ai_service_test.go 的 fakeLLM（该文件 package service_test，:1；fakeLLM 定义 :45-60） |
| backend/internal/config/production_guard_test.go（新增） | package config | ST-5 至 ST-13 | DEV-3：ST-5/ST-8 的 base_url 取值随 DEV-1 调整 |

包先例：service 包已有内部测试（ai_safety_internal_test.go:1、health_rule_test.go:1、knowledge_retrieval_service_test.go:1）；config 测试均为 package config（config_test.go:1、rag_config_test.go:1）；llm 测试均为 package llm（thinking_test.go:1 等）。因此新文件的包选择与仓库惯例一致，不需新增导出 API。

### 11.2 同包最小 fake client（ST-3/ST-4 用，约 15 行）

```go
type fakeGenerateClient struct {
	fn    func(*llm.Request) (*llm.Response, error)
	calls int
	reqs  []*llm.Request
}

func (f *fakeGenerateClient) Name() string { return "fake-generate" }

func (f *fakeGenerateClient) Generate(_ context.Context, req *llm.Request) (*llm.Response, error) {
	f.calls++
	f.reqs = append(f.reqs, req)
	return f.fn(req)
}
```

构造 AIService 时只填 client 与 cfg：`&AIService{client: fake, cfg: &config.Config{AI: config.AIConfig{MaxRetries: 0, ...}}}`；不调用 Chat，不触碰 repo/knowledge/retriever，不连 DB。fake 首次返回内容必须能被 parseModelAnswer 解析为单 JSON 对象（如 {"answer":"ok","citations":[]}），避免进入 repair 分支污染调用次数断言。

### 11.3 ST 表（修订版，全部 L1 离线）

| 编号 | 层级 | 步骤 | 断言 | 网络/DB |
|---|---|---|---|---|
| ST-1 | 构造器 | 调 BuildChatRequest 传入已知六参数 | 非 nil；六字段逐一相等；Thinking != nil 且 Type==ThinkingDisabled | 无 |
| ST-2 | 序列化 | 构造器请求 + NewOpenAICompatible 指向 httptest（APIKey=dummy 非空）；读取捕获 JSON | thinking.type=="disabled"；stream == false；model/messages/temperature/max_tokens 正确；路径 /chat/completions；请求次数==1 | 仅 loopback |
| ST-3 | Service | 同包 fake，返回合法 JSON，调 generate | fake.reqs[0].Thinking.Type==disabled；calls==1；解析成功 | 无 |
| ST-4 | Service 降级 | fake 第 1 次返回 llm.Error{Kind:KindBadResponse,StatusCode:400}，第 2 次成功 | 两次 req.Thinking 均 disabled；第二次 JSONMode==false；calls==2 | 无 |
| ST-5 | 白名单通过 | Enabled=true；provider=deepseek；model=deepseek-flash；base_url=https://api.deepseek.com | CheckAuthorizedTarget()==nil | 无 |
| ST-6 | 拒绝 Provider | qwen/glm/moonshot/openai/ernie/deepseek-x（含未知值），model/base_url 用合法值 | 均非 nil；错误含实际 provider 与允许值 | 无 |
| ST-7 | 模型陷阱 | provider=deepseek、base_url 合法；model=""（ApplyDefaults 后为 deepseek-chat）与 model=deepseek-chat 各一例 | 均非 nil | 无 |
| ST-8 | Base URL 拒绝 | 合法 provider/model；base_url 分别 https://api.deepseek.com/v1、http://api.deepseek.com、https://evil.example/v1、https://api.deepseek.com/evil、https://api.deepseek.com/v1/chat/completions（完整 URL） | 均非 nil；错误含实际值 | 无 |
| ST-9 | mock 豁免 | provider=mock / Mock / " mock "；model/base_url 任意 | 均 nil | 无 |
| ST-10 | AI 关闭豁免 | Enabled=ptr(false)；provider=deepseek；model 空 | nil | 无 |
| ST-11 | allowNoKey 不绕过 | t.Setenv(AIH_AI_ALLOW_NO_KEY,"1")；provider=deepseek；model=deepseek-chat | 非 nil（guard 不读 env；变量存在不改变判定） | 无 |
| ST-12 | 错误不含 Key | 在内存 AIConfig.APIKey / APIKeyEnv 写入 sentinel（如 sk-sentinel-DO-NOT-LEAK / AIH_AI_API_KEY_SENTINEL）；触发拒绝；不依赖 t.Setenv | err.Error() 不含 sentinel；不含 KeyEnv 名与值；不读取真实 Key | 无 |
| ST-13 | 归一化 | 合法三元组 + 首尾空白 + base_url 尾部一个/多个斜杠 + provider 大写/混合 + model 首尾空白 | 均 nil（归一化后与授权值精确相等） | 无 |
| ST-14 | 回归 | 既有 llm / config 包整包测试与新增测试 | 全绿，无新增失败 | 无 |

ST-5/ST-8/ST-13 的取值修订说明见 DEV-3：在任务书原稿中「合法值」是 /v1，ST-8 把 https://api.deepseek.com 列为拒绝；Gate 1 依据真实调用证据反转：合法值为无 /v1，拒绝集合包含 /v1；用户 Q-7 已确认。

分层取证：ST-3 的同包 fake 只能看到 *llm.Request（接口 llm.go:78-82），断言 req.Thinking / calls / JSONMode；wire JSON 的 thinking.type 必须由 ST-2 使用真实 OpenAICompatible + httptest 捕获验证。两层组合取证，不要求 ST-3b。R-G2-1 至 R-G2-5 的落地见第 19.4 节。

### 11.4 允许运行的命令（Gate 3，v2 修订口径）

以下命令在 backend 目录运行；全部离线 L1，不连 MySQL/Redis、不读真实 Key、不出网（httptest 仅 loopback）。

```text
gofmt -l internal/ai/llm internal/config internal/service cmd/api
go vet ./internal/ai/llm ./internal/config ./internal/service ./cmd/api
go test ./internal/ai/llm -run "^(TestBuildChatRequest|TestGenerateThinkingPayload)$" -count=1 -v
go test ./internal/config -run "^TestCheckAuthorizedTarget$" -count=1 -v
go test ./internal/service -run "^(TestAIServiceGenerateDisabledThinking|TestAIServiceGenerateDegradeKeepsDisabled)$" -count=1 -v
go test ./internal/ai/llm ./internal/config -count=1
```

判定规则（v2 增补，R-G2-2 / R-G2-3）：

- `gofmt -l` 输出必须为空；非空判 FAIL。禁止 `gofmt -w` 修改文件。
- 每条 `go test` 的 `-run` 必须带 `^...$` 锚定，输出必须出现 `=== RUN` 及目标测试名。
- 若输出含 `no tests to run` 或以 0 tests 结束，判 FAIL（防止函数命名漂移造成假绿）。
- `-v` 与 `-count=1` 必须保留，不得用缓存结果替代本次运行。
- 命令中的测试函数名是 Gate 3 固定映射；Gate 2 落盘时必须使用同名函数。运行前用 `grep -n "^func Test" <新增测试文件>` 复核；若命名变化，先回写本表再运行，禁止运行未锚定的空过滤器。

| 新增测试文件 | 测试函数（固定名） | 覆盖 ST |
|---|---|---|
| backend/internal/ai/llm/request_test.go | TestBuildChatRequest | ST-1 |
| backend/internal/ai/llm/request_test.go | TestGenerateThinkingPayload | ST-2 |
| backend/internal/service/ai_service_generate_test.go | TestAIServiceGenerateDisabledThinking | ST-3 |
| backend/internal/service/ai_service_generate_test.go | TestAIServiceGenerateDegradeKeepsDisabled | ST-4 |
| backend/internal/config/production_guard_test.go | TestCheckAuthorizedTarget（内部 t.Run 覆盖 ST-5 至 ST-13） | ST-5..ST-13 |

禁止：go test ./...；任何 AIH_TEST_MYSQL_DSN / AIH_TEST_REDIS_ADDR 运行；llmprobe；s3c002verify；真实 LLM 调用；计数器 Reserve/Complete；构建并替换生产二进制；输出 api.exe 到仓库。注意 go test ./internal/service 整包禁止，只允许 -run 过滤到新增测试函数（既有 service_test 用例需要真实 MySQL，ai_service_test.go:22、:79-92）。

### 11.5 隔离保证

- 新增测试不 import model/entity 的 testdb、不连接 MySQL；不创建 Redis 客户端；不读真实 AIH_AI_API_KEY（除 sentinel 显式覆盖）；不使用 go test ./...。
- 白名单测试不读 os.Getenv：ST-11 的 t.Setenv 只影响 Load/resolveAPIKey 相关路径，而 CheckAuthorizedTarget 本身不读 env，测试用于证明「即使变量存在也不改变判定」；ST-12 改用内存 AIConfig sentinel，不依赖 t.Setenv。
- httptest 监听 127.0.0.1 临时端口，不出网。
- 不使用 Skip 掩盖失败；不新增 TestMain 改变包级环境；新增测试不使用 t.Parallel。
- ST-2 的 dummy Key 与 ST-12 的 sentinel 均为显式假值；不读取真实 Key、不读取 AIH_CARRIER。
- Gate 3 客观取证（AC-15）：运行前后各记录 git status --porcelain、HEAD、分支、git diff --check；对比计数器/备份目录 mtime 无变化；确认进程无新增外部监听依赖（httptest 随机端口随测试退出释放）；确认未设置 AIH_TEST_MYSQL_DSN / AIH_TEST_REDIS_ADDR。

## 12 精确 diff 预算与文件清单

### 12.1 Gate 2 写盘文件与 before 基线

| 文件 | 操作 | Gate 1 实测大小/行数 | before SHA-256 |
|---|---|---|---|
| backend/internal/ai/llm/request.go | 新增 | 不存在 | — |
| backend/internal/ai/llm/request_test.go | 新增 | 不存在 | — |
| backend/internal/service/ai_service_generate_test.go | 新增 | 不存在 | — |
| backend/internal/config/production_guard_test.go | 新增 | 不存在 | — |
| backend/internal/service/ai_service.go | 修改 1 hunk | 27656 B / 767 | FF6DDBD7165B744BD8834146D45E47D62F4A9374F0BDD5576EDE13B06C2DCEED |
| backend/internal/config/config.go | 修改 1 处追加 | 16208 B / 434 | 04A611391ED3F07E6BE0D093334BFA82C2DCE98248BF19DBBAAB3AFF307A5A5F |
| backend/cmd/api/main.go | 修改 1 hunk | 3314 B / 115 | 473B865DADC10A5965B2E4CB2933C9F933598EC47A964BF68B56C827647EA652 |
| docs/ai.md | 修改 1 处追加 | 15992 B / 214 | F5CE7A7ACFDB1D7D48791BADEE178F4CCFA05E7AF6B694BB7E2EADF2C3CA1730 |

Gate 2 T-1 必须先做只读基线：记录 git rev-parse HEAD、git branch --show-current、git status --porcelain、git diff --check 到实施报告；Gate 2 完成后再次记录，证明增量仅落在本表文件。工作区既有未提交 145 项是历史状态（46 M / 99 ?? / 0 staged），不得算作本任务增量，也不得借机整理。

开始修改前必须重新实测每个待改文件并写盘仓库外备份；实施后记录 after SHA-256 与 size/行数。docs/README.md 只在 Gate 3 修改；Gate 3 修改前单独备份并记录 before 基线 1D9843072E333D7FB1711F3064CD17A22E5F903843EF13A1988C84DFC52C8780（11796 B / read totalLines 59）。

交付文档哈希（AC-18）：本设计 v2、Gate 3 实施报告、docs/README.md（若 Gate 3 修改）均需记录 size / 行数 / SHA-256；被修改文件记录 before / after 两个 SHA-256。

### 12.2 文件级改动与预算核对

| 文件 | 改动 | 规模 | 任务书预算 | 核对 |
|---|---|---|---:|---:|---|
| backend/internal/ai/llm/request.go | 新增构造器 | 约 25 行 | 40 | PASS |
| backend/internal/ai/llm/request_test.go | ST-1、ST-2 | 约 140 行 | 180 | PASS |
| backend/internal/service/ai_service_generate_test.go | ST-3、ST-4、本地 fake | 约 160 行 | 180 | PASS（本地 fake 约 +15 行，DEV-2 说明） |
| backend/internal/config/production_guard_test.go | ST-5 至 ST-13 | 约 230 行 | 240 | PASS |
| backend/internal/service/ai_service.go | 8 行→8 行 | 净 0 | ≤15 / 1 hunk | PASS |
| backend/internal/config/config.go | 常量+方法单处追加 | 34 行（8.2 代码块 341-374 行实测；v1 写 36 为估算，v2 统一） | ≤40 / 1 处 | PASS |
| backend/cmd/api/main.go | +4 行，1 hunk 8 行 | 净 +4 | ≤10 | PASS |
| docs/ai.md | 追加小节 | ≤60 行 | ≤60 | PASS |
| docs/README.md（Gate 3） | 追加 2 行 | 2 行 | 2 行 | PASS |

生产代码净增预算（≤80 行）：request.go 25 + config.go 34 + main.go 4 + ai_service.go 0 = 63 行，PASS（v1 的 65 行沿用 36 行估算；v2 按 8.2 代码块实测 34 行统一，仍远低于上限）。测试新增预算（≤600 行）：140 + 160 + 230 = 530 行，PASS。依赖新增：0（request.go 仅用既有 stdlib time；config.go 已有 strings/fmt；main.go 无新 import）。

### 12.3 docs/ai.md 追加草案（插入第 79 行之后、第 81 行第 4 节之前，≤60 行）

草案要点（Gate 2 按此落盘，措辞可微调但不得扩展语义）：

```markdown
### 3.1 生产授权目标（S3-D-101）

生产环境使用真实 Provider 时，启动期执行唯一授权目标校验
（AIConfig.CheckAuthorizedTarget）。唯一允许的三元组：

| 项 | 唯一允许值 |
|---|---|
| provider | deepseek |
| model | deepseek-flash |
| base_url | https://api.deepseek.com（不带 /v1） |

行为：

- provider=mock：豁免校验（离线开发/测试）。
- AI 显式关闭（enabled: false）：豁免校验。
- 其他真实 Provider、其他模型、其他 Base URL（含 /v1、http、其他域名）：
  启动直接失败，进程不会监听端口，也不会连接数据库。
- 校验发生在配置加载完成后，YAML 与环境变量最终生效值都必须满足三元组。
- AIH_AI_ALLOW_NO_KEY 只豁免启动期密钥检查，不放宽本白名单。
- Thinking：构造器 BuildChatRequest 无条件写 {"thinking":{"type":"disabled"}}（无配置开关、无环境变量），由 openai.go:127-131 序列化进请求体；生产请求因此显式关闭 DeepSeek Thinking，不依赖厂商默认值。

生产最小配置示例（密钥只允许经环境变量/密钥注入）：

- AIH_AI_PROVIDER=deepseek
- AIH_AI_MODEL=deepseek-flash
- AIH_AI_BASE_URL=https://api.deepseek.com
- AIH_AI_API_KEY=（按部署密钥规范注入，禁止写入本文件/仓库）

注意默认值陷阱：provider=deepseek 时 base_url/model 留空会回落到预置
（https://api.deepseek.com/v1、deepseek-chat），二者均不在白名单内，启动会失败。
生产必须显式设置上述环境变量。

启动失败示例（只读日志，不含密钥）：

- config: AI 生产目标未授权：provider="deepseek" model="deepseek-chat" base_url="https://api.deepseek.com"；只允许 provider=deepseek model=deepseek-flash base_url=https://api.deepseek.com（扩展须修改代码并通过新的安全审查）

扩展流程：任何三元组变更必须修改代码常量、更新本文与白名单测试，并通过新的安全审查；
不允许通过环境变量、配置文件或请求参数临时覆盖。
```

### 12.4 docs/README.md Gate 3 索引草案（仅 Gate 3 追加 2 行）

```text
| [phase6-step5-s3d-101-design.md](./phase6-step5-s3d-101-design.md) | Step 5 S3-D-101 Gate 1 设计定稿 v2（结论 PASS，经三路交叉复核修订）：唯一启动路径核实、Base URL 无 /v1 定稿与真实调用证据、BuildChatRequest 构造器、Thinking 强制 disabled、白名单 fail-closed、测试矩阵、精确 diff 预算与回滚方案；仅写设计文档与任务书 Q-7 条目，未改代码、未发真实请求。 |
| [phase6-step5-s3d-101-implementation-report.md](./phase6-step5-s3d-101-implementation-report.md) | Step 5 S3-D-101 Gate 3 实施报告：变更文件 before/after SHA-256、L1 测试与命令输出、AC-1 至 AC-20 对账、残留限制与后续边界；未发真实 API 请求、未执行计数器 Reserve/Complete、未操作数据库。 |
```

位置：第 46 行（s3d-101-task 行）之后、原空行之前。第 9.2 节只允许 Gate 3 追加这两行，不修改第 46 行。第 46 行属 Gate 0 本次任务新增（E-64），用户 Q-11 决定保留并登记 R-20，本轮不改。

## 13 实施顺序与回滚

### 13.1 顺序（T-1 至 T-7）

1. T-1（Gate 2 起点只读基线）：记录 git rev-parse HEAD、git branch --show-current、git status --porcelain、git diff --check；实测 4 个待改文件的 before SHA-256/size/行数；把这 4 个文件与 docs/ai.md 复制到仓库外备份目录。docs/README.md 不在 Gate 2 修改；Gate 3 修改前需单独备份并记录 before 基线（§12.1）。
2. T-2：新增 request.go + request_test.go；跑 ST-1/ST-2 局部测试与 gofmt。
3. T-3：替换 ai_service.go:378-385 单 hunk；新增 ai_service_generate_test.go；跑 ST-3/ST-4 与编译检查。
4. T-4：追加 config.go 常量+方法；新增 production_guard_test.go；跑 ST-5..ST-13。
5. T-5：修改 main.go 单 hunk；go vet ./cmd/api；静态复核监听前调用顺序。
6. T-6：追加 docs/ai.md 小节；核对不改既有行。
7. T-7（Gate 3）：按第 11.4 节命令验证；生成实施报告；追加 README 两行；记录 after SHA 与 Git 只读状态；停止。

约束：ai_service.go / config.go / main.go 各自单一所有者，不并发改写；不得先改后报超范围文件。

### 13.2 回滚

- 触发：任一 MUST 级 FR 不满足；发现 P0 无法闭合；超出第 9 节文件/预算；测试无法离线通过；需改第 9.3 节禁止文件。
- 步骤：停手 → 用仓库外备份覆盖被改文件（ai_service.go、config.go、main.go、docs/ai.md；docs/README.md 若 Gate 3 已改也覆盖）→ 删除新增文件，且仅限四个：backend/internal/ai/llm/request.go、backend/internal/ai/llm/request_test.go、backend/internal/service/ai_service_generate_test.go、backend/internal/config/production_guard_test.go（逐一核对路径）→ 重新计算 SHA-256 证明与 before 一致 → 汇报等待指示。
- 设计文档 v2 与 Gate 3 实施报告是交付物，回滚不删除，保留供审计。
- 全程禁止 Git 写操作（reset/checkout/stash/clean/commit 等）；回滚本身属于 Gate 2 授权的一部分。

## 14 AC 映射（AC-1 至 AC-20）

| AC | 设计位置与计划证据 | 设计阶段状态（v2） | 最终取证 Gate |
|---|---|---|---|
| AC-1 | 6.5 静态口径（grep 输出须非空且命中符合预期）；6.4 单 hunk diff | 已覆盖（DEV-4 口径 v2 修订） | Gate 2/3 grep + diff |
| AC-2 | 6.2 构造器文本；7.2 | 已覆盖 | Gate 2 源码 + ST-1 |
| AC-3 | 7.3；无配置项/env/参数；6.5 grep 仅类型定义/序列化/测试引用，无生产赋值 | 已覆盖（v2 grep 口径） | Gate 2/3 grep + 评审 |
| AC-4 | 6.3 字段对账；6.4 diff；ST-3 只证 Thinking/调用次数，不证六字段（v2 修订） | 已覆盖 | Gate 2 6.3 对账 + 6.4 diff |
| AC-5 | 7.4 ST-2（dummy 非空 Key、stream==false、真实 wire JSON） | 已覆盖（v2 补强） | Gate 3 ST-2 输出 |
| AC-6 | 7.4 ST-3 | 已覆盖 | Gate 3 ST-3 输出 |
| AC-7 | 7.4 ST-4；既有 llm 测试 | 已覆盖 | Gate 3 ST-4 + 回归 |
| AC-8 | 8.1 / 5.4 单源常量；值与修订后 FR-04 完全一致（无 /v1，Q-7） | 已覆盖（DEV-1 v2 定稿） | Gate 2 源码 grep |
| AC-9 | 8.4 矩阵；11.3 ST-6/7/8（完整 URL、含 /v1 拒绝） | 已覆盖（取值 DEV-3 v2） | Gate 3 ST 输出 |
| AC-10 | 8.7；10 表；ST-9/10 | 已覆盖 | Gate 3 ST 输出 |
| AC-11 | 8.7；ST-11（guard 不读 env） | 已覆盖（v2 补注） | Gate 3 ST-11 |
| AC-12 | 8.6 接线；9.1 失败场景 | 已覆盖 | Gate 2 diff + 评审 + 启动失败示例（不实际跑生产服务，用代码顺序证据） |
| AC-13 | 12.3 / 12.4 草案；12.3 已含 Thinking disabled 段落（v2 补齐：构造器无条件写 disabled、无开关、openai.go:127-131 序列化） | 草案已给并补齐 | Gate 3 diff |
| AC-14 | 12.1 / 12.2 文件白名单；T-1 Gate 2 起点只读基线（v2 增加） | 已覆盖 | Gate 3 status 增量 + T-1 记录 |
| AC-15 | 11.4 / 11.5 隔离与客观取证（前后 git 状态、计数器/备份 mtime、无新增监听依赖、无 AIH_TEST_*） | 已覆盖（v2 增补） | Gate 3 命令记录与人工核查 |
| AC-16 | 11.4 命令（^...$ 锚定 + -v + no tests to run 判 FAIL + 固定函数名映射） | 已覆盖（v2 修订） | Gate 3 输出 |
| AC-17 | 11.4 回归命令（-count=1） | 已覆盖（v2 补注） | Gate 3 输出 |
| AC-18 | 2.3 / 12.1 基线；设计 v2、实施报告、docs/README.md 均记录 size/行数/SHA-256 | 已覆盖（v2 明确交付物） | Gate 2/3 哈希表 |
| AC-19 | 13.2；§20 停止声明；只读 Git 核验 | 已覆盖（v2 引 §20） | Gate 3 只读核验 |
| AC-20 | 15/16/17 残留与未决（含 R-20/Q-11、R-22/Q-12） | 已覆盖（v2 新增行） | Gate 3 实施报告 |

注 1：AC-12 的「启动失败」验证以源码顺序证据 + 单元测试为主，不要求真的启动一个错误配置的生产服务（避免误触发 DB/Redis）；若 Gate 3 用户希望演示，必须另给授权并用 mock 无关的独立 shell 启动（不连接生产依赖），默认不做。

注 2：上表即 AC-1 至 AC-20 的 v2 修订映射；§19.5 给出修订摘要，逐项验收仍以任务书 AC 原文 + 本表取证方式为准。

## 15 风险登记与修订

### 15.1 任务书既有风险 R-1 至 R-10 的设计状态

| 风险 | 设计处理 | 状态 |
|---|---|---|
| R-1 白名单过严阻断错误配置 | 第 5.5、9.2 迁移动作；错误文案给出允许值；mock 不受影响 | 已缓解（P1，预期行为） |
| R-2 构造器字段/顺序回归 | 6.3 逐字段对账 + 6.4 单 hunk diff；ST-3 只证 Thinking 与调用次数，不声称六字段断言（v2 修订） | 已缓解 |
| R-3 guard 读覆盖前值 | 证据：Load 内 env 覆盖（config.go:375-381 → :400 Validate → 返回），main.go:31 之后才 guard；ST 用最终 AIConfig | 闭合 |
| R-4 测试误触真实 API/DB | 第 11.4/11.5；禁 go test ./...；无真实 Key | 闭合（Gate 3 需记录命令） |
| R-5 deepseek-flash 口径漂移 | 白名单冻结该值；真实可用性留给 S3-D-107；本任务不访问官方 API | 记录，P1 |
| R-6 范围膨胀 | 第 12 节文件白名单；第 9.3 节禁止清单 | 闭合 |
| R-7 行号漂移 | 本文全部以 2026-11-23 HEAD 复核为准 | 已复核（INFO） |
| R-8 构造器被旁路 | 6.5 静态 grep；AC-1 口径 | 已缓解 |
| R-9 回滚依赖 Git 写 | 13.2 仓库外备份覆盖回滚（含 docs/ai.md；docs/README.md 若 Gate 3 已改亦覆盖）；删除仅限四个新增文件（v2 明确） | 已缓解 |
| R-10 错误文案泄漏 Key | 8.5；ST-12 用内存 AIConfig sentinel，不依赖 t.Setenv（v2 修订） | 已缓解 |

### 15.2 新增风险（Gate 1 发现）

| 编号 | 风险 | 等级 | 影响 | 建议/验证 |
|---|---|---|---|---|
| R-11 | deploy/.env.example:14-15 与 docker-compose.yml:77-81 仍指导「BASE_URL 留空、按预置 /v1」，与生产白名单冲突；部署方照做会导致启动失败 | P1 | 生产迁移失败/误判为代码缺陷 | 本任务禁改 deploy/**；建议新开部署模板修订任务；Gate 2 文档示例给出正确 env；R-11 记入实施报告 |
| R-12 | config 预置 deepseek 为 /v1 + deepseek-chat，guard 后「留空回落」变成启动失败 | P1（预期 fail-closed） | 运维需显式配置；否则起不来 | docs/ai.md 新增小节写默认值陷阱；错误文案给允许值；9.2 迁移动作 |
| R-13 | bootstrap.New 为导出函数、无 error，未来新增 main 复用会绕过 main-only guard | P2 | 未来白名单失效风险 | 当前唯一入口；建议后续重构 bootstrap 装配返回 error 时下沉 guard（新任务书）；INFO 记录 |
| R-14 | AC-1 字面 grep 会命中 llmprobe/run.go:250（冻结探针基线） | P2（口径问题） | 验收误判 | 6.5 明确口径与命令；探针已显式 disabled 且不改 |
| R-15 | 任务书 D2 净变化「约 -1 行」与实际净 0 不一致 | INFO | 预算评审偏差 | 6.4 精确 diff；不影响预算 |
| R-16 | 任务书 ST-3「复用 fakeLLM」因包边界不可行 | P2（实现口径） | 测试无法按原稿写 | DEV-2：同包本地 fake，增加约 15 行仍在预算内 |
| R-17 | guard 只是启动门禁，不是运行时能力限制；进程内其他代码理论上可直接 import llm 构造客户端 | INFO | 当前无此路径；未来新增调用方需评审 | 4.2 唯一注入点证据；AC-1/AC-3 静态检查；后续新调用方必须走构造器并评审 |
| R-18 | 错误文案回显 base_url/model；若运维把凭据写进 URL 会进日志 | INFO | 低概率信息泄漏 | 文案不含 Key/APIKeyEnv；docs/ai.md 明确禁止 URL 携带凭据 |
| R-19 | 无 /v1 端点仅由历史真实调用验证；Gate 2/3 不做网络验证 | P1（已知限制） | 端点变更/厂商差异需真实验证 | 冻结已接受路径；真实可用性由 S3-D-107 单独授权验证；迁移必须精确设置 |
| R-20 | docs/README.md:46 既有索引描述含 /v1，Gate 1 后被修订为过时；该行由 Gate 0 本次任务新增（E-64），非历史遗留 | P2 | 文档不一致 | 用户 Q-11 决定保留并登记，本轮不改；后续文档统一修订时处理 |
| R-21 | docs/ai.md:44「base_url 留空按 provider 预置」对生产真实 Provider 已不适用 | P2 | 运维误读 | Gate 2 只追加小节说明，不改既有行；新小节明确生产必须显式设置 |
| R-22 | 根目录 README.md:147-148 仍写「可通过 AIH_AI_MODEL / AIH_AI_BASE_URL 任意覆盖」，与 S3-D-101 生产白名单（唯一 deepseek-flash / 无 /v1）冲突 | P2 | 运维误读；按文档改 env 会导致启动失败 | 用户 Q-12 决定登记，纳入后续文档统一修订；本轮不修改根 README |

### 15.3 P0/P1 判定

- 本轮未发现新的 P0；R-3/R-4/R-6 属「若发生则 P0」，设计已闭合，Gate 2 不得放宽。
- P1：R-11、R-12、R-19，以及 R-1/R-5 既有；均不阻塞 Gate 2 代码实施，但 R-11/R-12 必须在生产接入前（S3-D-107 之前）由部署侧解决。
- P2/INFO：R-13、R-14、R-16、R-17、R-18、R-20、R-21、R-22、R-15。R-20/R-22 属文档一致性，分别由 Q-11/Q-12 决定保留并登记。

## 16 与任务书差异清单（DEV）

| 编号 | 任务书原文/建议 | Gate 1 实测 | 修订建议 | 需用户确认 |
|---|---|---|---|---|
| DEV-1 | Q-1/FR-04/ST-5：Base URL 白名单 https://api.deepseek.com/v1 | 客户端拼接 baseURL+"/chat/completions"；已接受真实调用使用无 /v1；探针 validateTarget 拒绝 /v1 | 常量改为 https://api.deepseek.com；生产显式设置 AIH_AI_BASE_URL | 是（Q-7） |
| DEV-2 | ST-3/ST-4「复用 ai_service_test.go:45-60 fakeLLM（同包可见）」 | 该文件 package service_test:1；generate 需 package service | 新增同包 ai_service_generate_test.go，本地最小 fake（11.2），不复制接口定义 | 是（Q-9） |
| DEV-3 | ST-5 合法 base_url=/v1；ST-8 拒绝 https://api.deepseek.com | 与 DEV-1 冲突 | 合法值=无 /v1；拒绝集合=/v1、http、evil、path 变体；ST-13 尾部斜杠仍放行 | 是（Q-7；非 Q-8，v2 更正关联） |
| DEV-4 | AC-1「生产代码 llm.Request{ 字面量仅剩构造器一处」 | 构造器同包写 &Request{；llmprobe/run.go:250 保留独立字面量（冻结基线） | Gate 2/3 用 6.5 的精确 grep 口径；"生产"限定 backend/internal + backend/cmd/api 非测试文件 | 建议确认（可并入 Gate 2 批准） |
| DEV-5 | D2「8 行替换为 7 行，净变化约 -1 行」 | 替换后为 8 行（req 行 + 6 参数 + 收尾） | 净变化 0；预算不变 | INFO，无需单独确认 |
| DEV-6 | D4 示例 lg.Fatal("...", zap.Error(err)) | 本项目 logger 无 zap.Error 用法；main.go:54 既有风格 lg.Fatal(err.Error()) | 用 err.Error()，不引入 zap | 建议确认（可并入 Gate 2 批准） |
| DEV-7 | 任务书未提及 README:46 旧描述含 /v1 | 该行已过时；经 git diff 确认由 Gate 0 本次任务新增（E-64），非历史遗留 | 保留该行 + 登记 R-20；不改既有行 | 是（Q-11，已确认保留） |
| DEV-8 | 任务书 §10.3 的 -run 过滤器未锚定（形如 "TestBuildChatRequest|..."），函数名漂移或拼错时可能「no tests to run」仍 exit 0 | 假绿风险 | 11.4 v2 改为 ^...$ 锚定 + -v + no tests to run 判 FAIL，并给出固定函数名映射 | 已并入 Gate 2 批准（m00512 R-G2-2 已确认） |

## 17 Gate 2 前待确认问题（Q-7 至 Q-12，v2 全部已确认）

| 编号 | 问题 | 最终状态（用户 m00512） | 影响/落点 |
|---|---|---|---|
| Q-7 | Base URL 白名单是否确认为 https://api.deepseek.com（无 /v1），并据此修订任务书 Q-1/FR-04 | 已确认：Provider=deepseek、Model=deepseek-flash、Base URL=https://api.deepseek.com（无 /v1）；任务书 FR-04/Q-1/ST-5/ST-8/AC-8 已同步修订 | 常量值、ST-5/8、docs/ai.md、部署要求；§0/§3/§5.4/§8.1 |
| Q-8 | base_url 尾部斜杠/首尾空白是否归一化放行 | 已确认：仅允许空白与尾部 / 归一化，且归一化后必须与授权 URL 完全相等 | ST-13；openai.go:49 同款归一化 |
| Q-9 | ST-3/ST-4 是否接受同包最小 fake 替代复用 service_test.fakeLLM | 已确认：Service fake 与 httptest 分层验证，不强制 ST-3b | §11.3/§11.4/§19.4 |
| Q-10 | deploy/** 模板仍写 /v1 与「留空预置」 | 已确认后置：登记 R-11，不修改模板；本轮只在 docs/ai.md 写正确值 | 迁移可用性；S3-D-107 前由部署侧解决 |
| Q-11 | README:46 既有索引描述含 /v1 已过时 | 已确认保留：不改该行，登记 R-20；该行由 Gate 0 本次任务新增（E-64） | 文档一致性；后续统一修订 |
| Q-12 | 根 README.md:147-148 模型/Base URL 覆盖说明与白名单冲突 | 已确认登记：不改根 README，登记 R-22，纳入后续文档统一修订 | 运维误读；R-22 |

Q-7 至 Q-12 已全部确认；Gate 2 仍需独立语句「批准 S3-D-101 Gate 2」，且不得早于 v2 评审通过。

## 18 证据索引

### 18.1 Gate 1 新增/复核证据

| 编号 | 结论 | 证据位置 |
|---|---|---|
| E-31 | 客户端最终 URL 拼接 | backend/internal/ai/llm/openai.go:147 |
| E-32 | 客户端 baseURL 去尾部斜杠/空白 | backend/internal/ai/llm/openai.go:49 |
| E-33 | Provider 选择（mock 分支） | backend/internal/ai/llm/provider.go:15-25 |
| E-34 | 生产 Provider 装配唯一调用 | backend/internal/bootstrap/app.go:61 |
| E-35 | 配置 Load 内 env 覆盖顺序 | backend/internal/config/config.go:375-381 |
| E-36 | Validate 调用 ApplyDefaults | backend/internal/config/config.go:409-419 |
| E-37 | deepseek 预置 /v1 + deepseek-chat | backend/internal/config/config.go:114-121 |
| E-38 | 预置回落逻辑 | backend/internal/config/config.go:187-203 |
| E-39 | 当前 config.yaml provider=mock 等 | backend/configs/config.yaml:38-42 |
| E-40 | 已接受真实调用 Base URL（无 /v1） | docs/phase6-step5-s3c-001-execution-report.md:10-11、:57、:94；docs/phase6-step5-s3c-002-d-001-execution-report.md:69 |
| E-41 | 探针官方端点常量（不带 /v1） | backend/cmd/llmprobe/main.go:12-13 |
| E-42 | 探针环境默认值 | backend/cmd/llmprobe/main.go:43-45 |
| E-43 | 探针 validateTarget 精确校验 | backend/cmd/llmprobe/run.go:300-317 |
| E-44 | 探针请求显式 Thinking disabled | backend/cmd/llmprobe/run.go:250-260（:257-259） |
| E-45 | 唯一生产启动入口与顺序 | backend/cmd/api/main.go:31、:36、:53-56、:58、:68、:73、:84 |
| E-46 | 镜像构建/入口固定 cmd/api | backend/Dockerfile:8、:19 |
| E-47 | 编排 env 默认值 | deploy/docker-compose.yml:60-63、:71-81 |
| E-48 | 部署模板过时注释 | deploy/.env.example:14-15；deploy/docker-compose.yml:77 |
| E-49 | 生产请求字面量（无 Thinking） | backend/internal/service/ai_service.go:378-385 |
| E-50 | 生产唯一 Generate 调用点 | backend/internal/service/ai_service.go:387 |
| E-51 | generate 完整控制流（降级/重试/repair） | backend/internal/service/ai_service.go:371-425 |
| E-52 | Request/Thinking 类型定义 | backend/internal/ai/llm/llm.go:31-45、:47-60 |
| E-53 | Thinking 序列化与非法值拒绝 | backend/internal/ai/llm/openai.go:106-113、:127-131 |
| E-54 | CheckStartupKey 与 AIConfig 既有方法 | backend/internal/config/config.go:123-129、:164-185 |
| E-55 | 既有 service 测试依赖真实 MySQL | backend/internal/service/ai_service_test.go:1、:22、:79-92 |
| E-56 | service_test.fakeLLM 定义位置 | backend/internal/service/ai_service_test.go:45-60 |
| E-57 | service 包内部测试先例 | backend/internal/service/ai_safety_internal_test.go:1；health_rule_test.go:1；knowledge_retrieval_service_test.go:1 |
| E-58 | 既有 Thinking 三态测试 | backend/internal/ai/llm/thinking_test.go:12、:93；backend/cmd/llmprobe/run_test.go:322 |
| E-59 | 现有 docs/ai.md 配置章节与插入点 | docs/ai.md:38-79、:81 |
| E-60 | README 索引当前尾部 | docs/README.md:44-46、:49 |
| E-61 | 任务书审计口径（AC/ST/预算/禁止清单） | docs/phase6-step5-s3d-101-task.md 第 9、10、11、12、16 节 |
| E-62 | S3-D-001 Base URL 建议（历史，未验证） | docs/phase6-step5-s3d-001-preflight-review.md:872 |
| E-63 | 根 README 模型/Base URL 覆盖说明（与白名单冲突） | README.md:147-148 |
| E-64 | docs/README.md:46 由 Gate 0 本次任务新增（非历史遗留） | git diff docs/README.md（当前工作区整块未提交新增） |
| E-65 | 任务书 Q-7 修订点 | docs/phase6-step5-s3d-101-task.md:35、:87、:285、:422、:488、:596、:598-599、:651、:698 附近（修订后行号） |
| E-66 | docs/ai.md 配置章节缺 Thinking 说明 | docs/ai.md:38-79、:81 |
| E-67 | ApplyDefaults 归一化位置 | backend/internal/config/config.go:190 |

### 18.2 复核命令记录（只读）

- git rev-parse HEAD → ef7859d655683f63aad939193440bad2ac6e6aa4
- git branch --show-current → main
- git status --porcelain → 145 行（0 staged / 99 ?? / 46 M；v2 修订前基线，因新增本设计文档与任务书归档文件）
- git diff --check → 退出码 0
- glob backend/cmd/**/main.go → 6 个入口
- grep llm.FromConfig / bootstrap.New / llm.Request{ / &Request{ → 结果见 4、6.5 节

## 19 Gate 1 v2 修订记录

### 19.1 授权依据

用户 m00512 决定「修订 Gate 1，有条件通过；Gate 2 暂不授权」，并在同一条消息中确认 Q-7 至 Q-12。本轮只允许修订本设计文档与任务书 Q-7 涉及条目；不进入 Gate 2。

### 19.2 修订项 M-1 至 M-18

| 编号 | 修订内容 | 来源 | 落点 |
|---|---|---|---|
| M-1 | Base URL 定稿 https://api.deepseek.com（无 /v1）并同步任务书 | Q-7 / DEV-1 / reviewer-a | §0、§3、§5.4、§8.1、§11.3、§12.3、§16、§17；任务书 FR-04/Q-1/ST-5/ST-8/AC-8 |
| M-2 | base_url 仅空白/尾斜杠归一化且精确相等 | Q-8 / reviewer-a | §8.3、§11.3 ST-13、§17 |
| M-3 | config.go:431 引用改 :190 | reviewer-a/c | §8.3、§18 E-67 |
| M-4 | main.go:82 改 :84 | reviewer-a | §4.1、§18 E-45 |
| M-5 | totalLines 说明更正（等于换行数，无 +1） | reviewer-a/c | §2.3 |
| M-6 | ST-2 stream==false + dummy 非空 Key | reviewer-b/c | §7.4、§11.3、§11.4 |
| M-7 | ST-12 改内存 sentinel，不依赖 t.Setenv | reviewer-b / R-G2-1 | §11.3、§11.5、§15.1 R-10 |
| M-8 | -run ^...$ 锚定、-v、no tests to run 判 FAIL、函数名固定映射 | reviewer-b / R-G2-2 / R-G2-5 | §11.4、§15.1 R-2、§16 DEV-8 |
| M-9 | gofmt -l 输出非空判 FAIL | reviewer-b / R-G2-3 | §11.4 |
| M-10 | ST-2 未知 Provider/ApplyDefaults 后拒绝/完整 URL 补齐 | reviewer-b / R-G2-4 / reviewer-c | §11.3 ST-6/7/8 |
| M-11 | service 测试保留 -run 过滤、禁止整包 | reviewer-b / R-G2-5 | §11.4 |
| M-12 | AC-1/AC-3 grep 口径与命中预期 | reviewer-c | §6.5、§14 |
| M-13 | AC-4/R-2 改为 6.3 对账 + diff，ST-3 不证六字段 | reviewer-c | §14、§15.1 |
| M-14 | AC-13 docs/ai.md 草案补 Thinking disabled | reviewer-c | §12.3、§14 |
| M-15 | Gate 2 T-1 只读基线、回滚备份含 README/docs/ai.md、删除仅四个新文件、AC-15/16/17/18 客观取证 | reviewer-c | §12.1、§13.1、§13.2、§14、§11.5 |
| M-16 | config 追加 34 行/生产净增 63 行统一口径 | reviewer-c | §12.2 |
| M-17 | R-20 来源更正 + 新增 R-22（根 README:147-148）+ Q-12 | reviewer-c / Q-11 / Q-12 | §15.2、§15.3、§16、§17、§18 E-63/E-64 |
| M-18 | 元数据/判定/引用与收尾：§0 v2 版本、§1.2 判定、§16 DEV-3/DEV-7 状态、§18 status 145、§19/§20 重编号、附录 A | 本轮修订 | 全文 |

### 19.3 Q-7 至 Q-12 最终状态

| 编号 | 最终状态 | 说明 |
|---|---|---|
| Q-7 | 已确认 | Provider=deepseek、Model=deepseek-flash、Base URL=https://api.deepseek.com（无 /v1）；任务书已同步 |
| Q-8 | 已确认 | 只允许空白/尾部 / 归一化，归一化后精确相等 |
| Q-9 | 已确认 | Service fake 与 httptest 分层，不强制 ST-3b |
| Q-10 | 已确认后置 | deploy 模板登记 R-11，不修改 |
| Q-11 | 已确认保留 | docs/README.md:46 不改，登记 R-20 |
| Q-12 | 已确认登记 | 根 README.md:147-148 不改，登记 R-22，后续统一修订 |

### 19.4 R-G2-1 至 R-G2-5 落地

| 编号 | 要求 | 落点 |
|---|---|---|
| R-G2-1 | ST-12 用内存 AIConfig sentinel，不用 t.Setenv 自证 | §11.3 ST-12、§11.5、§15.1 R-10 |
| R-G2-2 | -run '^Test...$' + -v；no tests to run 判 FAIL | §11.4 |
| R-G2-3 | gofmt -l 输出非空判 FAIL | §11.4 |
| R-G2-4 | ST-2 dummy 非空 Key、未知 Provider、ApplyDefaults 后拒绝、完整 URL | §11.3 ST-6/7/8、§7.4 |
| R-G2-5 | service 测试保留 -run 过滤，禁止整包 | §11.4 |

### 19.5 AC 修订摘要

AC-1/AC-3（grep 口径）、AC-4（取证改对账 + diff）、AC-8（无 /v1）、AC-13（Thinking 要素）、AC-14（T-1 基线）、AC-15（客观取证）、AC-16/AC-17（锚定命令与 -count=1）、AC-18（交付文档哈希）、AC-19（§20 与只读核验）、AC-20（R-22/Q-12）的逐项映射见 §14。

## 20 授权边界与停止声明

1. 本轮（Gate 1 v2 修订）只写两个文件：本设计文档修订为 v2；任务书 docs/phase6-step5-s3d-101-task.md 的 Q-7 涉及条目（FR-04、Q-1、ST-5、ST-8、AC-8 及同节引用）。未修改任何 Go/Python/Vue 源码、测试、配置、Prompt、Provider 参数、CallCounter、docs/README.md、根 README.md 或其他文档。
2. 本轮未执行：真实 LLM API 调用；llmprobe；CallCounter Reserve/Complete；MySQL/Redis/Migration/Seed；Go 测试；构建或替换二进制；任何 Git 写操作。
3. 本轮未读取、输出、复制或转移任何 Key 值；AIH_CARRIER 会话级残留仅按既有记录（存在、长度 35）保持原状，本轮未触碰、未处理。
4. 本文件不构成 Gate 2/Gate 3 授权，不构成真实 API 调用授权，不构成生产切换授权，不授权 S3-E 及后续阶段；本轮未进入 Gate 2。
5. 进入 Gate 2 需要：(a) 用户评审 v2 后明确语句「批准 S3-D-101 Gate 2」；(b) 确认 §19.3 的 Q-7 至 Q-12 状态与 §16 的 DEV 接受/修订结果（已由 m00512 给出，若评审无异议即沿用）；(c) 接受 R-G2-1 至 R-G2-5 的 Gate 3 取证要求。
6. 真实调用仍 NO-GO；累计额度仍为已用 2 / 200，本任务不得消耗；真实调用与生产切换由 S3-D-107 单独任务书与单独授权处理。
7. 本设计不改变 S3-D-001 报告结论：其 GO 仍只允许制定任务书；生产切真实 Provider 仍 NO-GO。

## 附录 A Gate 1 自检清单

| 项 | 结果 |
|---|---|
| v2 是否只写设计文档 + 任务书 Q-7 条目（两文件） | 是（不含其他文档） |
| 是否修改代码/配置/测试/其他文档 | 否 |
| 是否执行真实 API 调用 | 否 |
| 是否执行 llmprobe / Reserve / Complete | 否 |
| 是否操作 MySQL/Redis/Migration/Seed | 否 |
| 是否执行 Git 写操作 | 否 |
| 是否读取 Key 值 | 否 |
| 是否处理 AIH_CARRIER | 否（仅保留既有存在性记录） |
| 是否复核唯一启动路径 | 是 |
| 是否复核 URL 拼接与真实调用证据 | 是 |
| 是否给出 Base URL 定稿与修订理由 | 是 |
| 是否给出构造器可实施代码 | 是 |
| 是否给出白名单可实施代码 | 是 |
| 是否给出精确 diff 预算 | 是 |
| 是否给出测试矩阵与包决策 | 是 |
| 是否给出回滚方案 | 是 |
| 是否给出 AC 映射 | 是 |
| 是否登记新增风险与偏差 | 是 |
| 是否列出 Gate 2 前待确认问题 | 是（Q-7 至 Q-12 已确认） |
| 是否落实 Q-7 至 Q-12 | 是（§17、§19.3） |
| 是否纳入 R-G2-1 至 R-G2-5 | 是（§19.4） |
| 是否新增 R-22 / 记录 R-20 来源 | 是（§15.2、§16、§18 E-63/E-64） |
| 是否给出 AC-1 至 AC-20 修订映射 | 是（§14、§19.5） |
| 是否进入 Gate 2 | 否 |
| 是否声明停止等待评审 | 是 |
