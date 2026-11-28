# S3-D-101-G2 执行报告：生产 AI 请求构造与启动配置约束实施

- 阶段：第六阶段 Step 5
- 任务：S3-D-101-G2
- 性质：小范围代码修改 + 离线测试 + 证据留档
- 执行日期：2026-11-23（Asia/Shanghai）
- 授权依据：用户消息 m00668「批准 S3-D-101 Gate 2」
- 上游设计：`docs/phase6-step5-s3d-101-design.md`（v2，2026-11-23）
- 上游任务书：`docs/phase6-step5-s3d-101-task.md`
- Gate2 任务书原文：仅存在于会话消息 m00619，未归档为 docs 文件（见 §7 D10/DEV-G2-2）

> 本报告只证明 Gate2 范围内的代码与离线测试结果。它不构成 Gate3 授权、不构成真实 LLM 调用授权、不构成生产 AIService 切换真实 Provider 的授权，也不构成 CallCounter 接入完成的证明。

---

## 1. 授权范围与执行解释

### 1.1 本轮授权（逐字）

- m00668：「批准 S3-D-101 Gate 2」
- 该授权在 S3-D-101 设计 Gate 模型内，仅覆盖：按 Gate2 任务书修改指定源码/测试/文档、执行离线测试、撰写本执行报告。

### 1.2 本轮禁止且实际未做

| 禁止项 | 本轮执行情况 |
|---|---|
| 真实 DeepSeek / 其他 LLM API 调用 | 未执行；测试仅连本机 httptest |
| llmprobe / Reserve / Complete | 未执行 |
| MySQL / Redis / Migration / Seed | 未执行；未连接 |
| 读取/输出/复制/转移 Key 值或 AIH_CARRIER | 未执行；测试只用虚构哨兵字符串 |
| Git add/commit/push/reset/checkout/stash/clean 等写操作 | 未执行；只读查询 |
| 构建或替换生产可执行文件 | 未执行 |
| 生产服务实际启动 | 未执行（启动检查用静态顺序 + 函数级测试证明） |
| 修复 CallCounter / 重试 / 预算 / RAG / 前端 / 部署文件 | 未执行 |
| 进入 Gate3 或真实调用阶段 | 未执行 |

### 1.3 Gate 模型解释（D1）

Gate2 任务书（m00619）§9 定义：Gate2 = 代码实施 + 离线测试 + 执行报告；旧任务书 §7 把「离线验证 + 报告」写在 Gate3。本轮以 Gate2 任务书为准，将原 Gate3 的离线验证与报告并入本轮并在此声明覆盖关系；未修改旧任务书。

### 1.4 前置确认项 D1–D12 的落地

| 编号 | 解释/决定 | 落地状态 |
|---|---|---|
| D1 | Gate2 含实施 + 离线测试 + 报告 | 本报告即执行证据 |
| D2 | 实际路径 `backend/internal/service/ai_service.go`；写域为 design §12.1 八文件 + 本报告 | 已遵守 |
| D3 | 报告名 `docs/phase6-step5-s3d-101-gate2-execution-report.md`；Gate2 不改 README | 已遵守 |
| D4 | 保留既有 allowNoKey 豁免；白名单不因 allowNoKey 放宽 | 已测试 ST-11 |
| D5 | 不新增 provider 留空拒绝逻辑；默认值陷阱由白名单拦截 | 见 docs/ai.md §3.1 与 ST-7/ST-8 |
| D6 | 构造器只验字段传递与 Thinking；目标校验归 config guard | 测试分层见 §5 |
| D7 | 启动检查用既有 TestCheckStartupKey + main.go 顺序 + ST-12 组合证明 | 见 §6 G2-07 |
| D8 | 补端口拒绝用例；归一化按 Q-8 | ST-8 含 :443/:8443 |
| D9 | Mock 回归仅部分可离线证明 | 见 §8 四态表 |
| D10 | G2 任务书不归档，只引用 m00619 | 见 §7 DEV-G2-2 |
| D11 | m00668 视为 Gate1 v2 评审通过 + Gate2 授权 | 本报告依据 |
| D12 | 报告含命令/计数/退出码、diff --check、race 尝试 | 见 §5、§10 |

---

## 2. 实施前基线（T-1）

### 2.1 Git 基线

| 项 | 值 |
|---|---|
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 分支 | `main` |
| staged | 0 |
| modified | 46（均为 Gate1 前既有 dirty） |
| untracked（默认 porcelain） | 99 条目录/文件条目 |
| `git status --porcelain` 总行数 | 145 |
| `git diff --check` | 空输出，exit 0 |

基线 dirty 非本轮产生；本轮新增 4 个文件、修改 4 个既有 dirty 文件。

### 2.2 仓库外备份

备份目录（本轮创建，仓库外，不进入交付）：

`D:/GoLand_workspace/Projects/ai_health_gate2_backup_20261123-1410`

修改前 SHA-256：

| 文件 | 修改前 SHA-256 |
|---|---|
| `backend/internal/service/ai_service.go` | `FF6DDBD7165B744BD8834146D45E47D62F4A9374F0BDD5576EDE13B06C2DCEED` |
| `backend/internal/config/config.go` | `04A611391ED3F07E6BE0D093334BFA82C2DCE98248BF19DBBAAB3AFF307A5A5F` |
| `backend/cmd/api/main.go` | `473B865DADC10A5965B2E4CB2933C9F933598EC47A964BF68B56C827647EA652` |
| `docs/ai.md` | `F5CE7A7ACFDB1D7D48791BADEE178F4CCFA05E7AF6B694BB7E2EADF2C3CA1730` |

设计/任务书/README 基线（本轮未改）：design `269494246B8B4CA6718423263AD76F06E36BEB7119806856F1D8E6AF524E6A38`（73527 B/939 行）；taskbook `0A10ACD7BFE542DFFDD88F99B1BA2B010511A9F9D27C638F82DE4CCECCF3FC7D`（58322 B/821 行）；README `1D9843072E333D7FB1711F3064CD17A22E5F903843EF13A1988C84DFC52C8780`（11796 B/59 行）。

---

## 3. 变更集与预算

### 3.1 变更清单（8 个既有写域文件）

| 类型 | 文件 | 变更 |
|---|---|---|
| 新增 | `backend/internal/ai/llm/request.go` | 25 行，6 字段构造器 + 无条件 Thinking disabled |
| 新增 | `backend/internal/ai/llm/request_test.go` | 113 行，ST-1/ST-2 |
| 新增 | `backend/internal/service/ai_service_generate_test.go` | 107 行，ST-3/ST-4 |
| 新增 | `backend/internal/config/production_guard_test.go` | 136 行，ST-5..ST-13 |
| 修改 | `backend/internal/service/ai_service.go` | 8 行替换，净 0 行 |
| 修改 | `backend/internal/config/config.go` | +35 行（常量块 + guard） |
| 修改 | `backend/cmd/api/main.go` | +5/−1，净 +4 行 |
| 修改 | `docs/ai.md` | +42 行（§3.1） |

未修改：`openai.go`、`llm.go`、`provider.go`、`mock.go`、`thinking_test.go`、`config_test.go`、部署文件、根 README、docs/README.md、任务书、设计文档。

### 3.2 预算核对

| 预算项 | 上限 | 实际 | 结论 |
|---|---:|---:|---|
| 生产代码新增 | 80 行 | 64 行（request.go 25 + config.go 35 + main.go 4 + ai_service.go 0） | PASS |
| 测试代码新增 | 600 行 | 356 行（113 + 107 + 136） | PASS |
| 新增依赖 | 0 | 0（仅标准库与既有内部包） | PASS |
| 新增网络请求路径 | 0 | 0（复用既有 `client.Generate`） | PASS |
| 修改生产入口 | 仅必要位置 | `cmd/api/main.go` 启动校验 4 行 | PASS |

预算偏差：生产净增 64 行，比设计估算 63 行多 1 行（config 常量/注释块比估算多 1 行）；测试 356 行显著低于设计估算 530 行（表驱动 `t.Run` 压缩了重复代码）。两者均在硬上限内，不构成超预算。

### 3.3 修改后哈希/大小/行数

| 文件 | 大小（B） | 行数 | SHA-256 |
|---|---:|---:|---|
| `backend/internal/ai/llm/request.go` | 607 | 25 | `F04A5D135A643E5EBC79CB9913E98D9B033D38279FB14135F06CE3C8A9ED2EC3` |
| `backend/internal/ai/llm/request_test.go` | 3721 | 113 | `B429E2C8C9D2044226037881AF18CD377DD67293843C27D4EEC53F0F78A04157` |
| `backend/internal/service/ai_service_generate_test.go` | 3427 | 107 | `F509E572EDFF00BD374FB3EBCE32CBC24321CBF0FF80E8E83E62753C466F26F5` |
| `backend/internal/config/production_guard_test.go` | 3833 | 136 | `4177D6C61FA205144C5DEBB7891EAC4D5C240E8DDE29F83443A6BD040A8D086F` |
| `backend/internal/service/ai_service.go` | 27586 | 767 | `A63BCA2FD80E0DAE613807C7FA640D0FC9D8ED88ECEF8ECEE214F5B6AB84FAEC` |
| `backend/internal/config/config.go` | 17657 | 469 | `27C8909DDBC69AFBC28EB3769FA55D5E316F5A2433F2A3A1170DA7BA1BFA2C17` |
| `backend/cmd/api/main.go` | 3567 | 119 | `5599107706035557A15C9BCA18CD36225CB6506700C81ACC47DF42DC33735A22` |
| `docs/ai.md` | 18217 | 256 | `8D9A7BA1E22D181E46A03157355C236FD7A911780D4D84B393F2F33C6C2FA577` |

---

## 4. 实施细节

### 4.1 请求构造器 `backend/internal/ai/llm/request.go`

```go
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

要点：

- 无条件写入 `Thinking: &ThinkingConfig{Type: ThinkingDisabled}`（`request.go:23`），不存在配置项、环境变量、请求参数旁路；
- 不校验 Provider/Model/BaseURL（D6 分层：目标合法性归 config guard）；
- 无 IO、无网络、无全局状态；
- 六字段与改动前内联字面量逐一对应（见 4.2）。

### 4.2 生产调用点替换 `backend/internal/service/ai_service.go:378-385`

```diff
-		req := &llm.Request{
-			Model:       s.cfg.AI.Model,
-			Messages:    messages,
-			Temperature: s.cfg.AI.Temperature,
-			MaxTokens:   s.cfg.AI.MaxTokens,
-			Timeout:     s.cfg.AI.Timeout,
-			JSONMode:    jsonMode,
-		}
+		req := llm.BuildChatRequest(
+			s.cfg.AI.Model,
+			messages,
+			s.cfg.AI.Temperature,
+			s.cfg.AI.MaxTokens,
+			s.cfg.AI.Timeout,
+			jsonMode,
+		)
```

- `s.client.Generate(ctx, req)` 及后续 JSON 模式降级、错误分类、解析逻辑完全未改（`ai_service.go:387` 起）；
- 生产请求构造点仍唯一：`llm.BuildChatRequest` 全仓库仅 `ai_service.go:378` 一处调用，生产 `llm.Request` 字面量 0 处。

### 4.3 配置白名单 `backend/internal/config/config.go:187-220`

```go
const (
	AuthorizedAIProvider = "deepseek"
	AuthorizedAIModel    = "deepseek-flash"
	AuthorizedAIBaseURL  = "https://api.deepseek.com"
)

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

- 插入位置：`CheckStartupKey`（`:180-185`）之后、`ApplyDefaults`（`:222`）之前；
- 只接受空白裁剪与尾部 `/` 裁剪；`:206-208` 归一化后精确相等；
- 不接受 `/v1`、`http`、其他域名/路径/端口/query/fragment、大小写变体模型名；
- 错误文案只含实际三元组与允许值，不含 Key、不读取环境变量；
- 未修改既有 `CheckStartupKey`（D4 allowNoKey 行为保持）。

### 4.4 启动接线 `backend/cmd/api/main.go:56-60`

```diff
-	lg.Info("ai provider=" + cfg.AI.Provider + ", api_key=" + cfg.AI.KeyState())
+	// 生产真实 Provider 目标白名单：非 mock 且 AI 启用时必须与唯一授权三元组一致。
+	if err := cfg.AI.CheckAuthorizedTarget(); err != nil {
+		lg.Fatal(err.Error())
+	}
+	lg.Info("ai provider=" + cfg.AI.Provider + ", model=" + cfg.AI.Model + ", base_url=" + cfg.AI.BaseURL + ", api_key=" + cfg.AI.KeyState())
```

- 顺序证据：`CheckStartupKey`（main.go:53）→ `CheckAuthorizedTarget`（:57）→ `bootstrap.NewDB`（:62）→ `bootstrap.NewRedis`（:72）；错误配置在外部资源初始化前失败，进程不会监听端口；
- 日志新增 model/base_url，仍不含密钥内容（Key 状态仍由 `KeyState()` 输出「已配置/未配置」）；
- 仅改唯一生产启动入口 `cmd/api`（Gate1 已核实 6 个 main 中只有该入口走 bootstrap.New/llm.FromConfig）。

### 4.5 文档 `docs/ai.md`（§3.1，第 81-121 行）

新增内容覆盖：唯一三元组表、Mock/AI 关闭豁免、`/v1` 与 http 等拒绝、校验在 DB 前、allowNoKey 不放宽、Thinking disabled 说明、最小配置示例、默认值陷阱（`/v1` + `deepseek-chat` 会被拒绝）、失败日志示例、扩展流程。既有第 79 行「启动日志只输出 api_key」未改，新增第 103 行 bullet 说明日志新增 model/base_url 且不含密钥。

### 4.6 关键代码 diff（对备份文件）

`git diff --no-index` 汇总（仅 Gate2 增量）：

| 文件 | 增量 |
|---|---|
| `ai_service.go` | 8 insertions / 8 deletions |
| `config.go` | 35 insertions |
| `main.go` | 5 insertions / 1 deletion |
| `docs/ai.md` | 42 insertions |

---

## 5. 离线测试执行记录

执行目录：`D:/GoLand_workspace/Projects/ai_health/backend`；测试均为纯内存/httptest，无 DB/Redis/真实 Key。

### 5.1 格式与静态检查

| 命令 | 结果 |
|---|---|
| `gofmt -l internal/ai/llm internal/config internal/service cmd/api` | 空输出，exit 0 |
| `go vet ./internal/ai/llm ./internal/config ./internal/service ./cmd/api` | 无输出，exit 0 |
| `git diff --check`（仓库根） | 空输出，exit 0 |

说明：首次 `gofmt -l` 曾输出 `internal\config\production_guard_test.go`（`Enabled: enabled,` 对齐），手工修正后复跑为空；首次 `go vet` 曾因测试闭包自引用 `fake` 报 `undefined: fake`，改为局部 `attempt` 计数器后复跑通过。两次均为本轮自身问题，已修复并复验，未使用 `gofmt -w`。

### 5.2 聚焦测试

| 命令 | 执行数 | 结果 |
|---|---:|---|
| `go test ./internal/ai/llm -run "^(TestBuildChatRequest|TestBuildChatRequestThinkingPayload)$" -count=1 -v` | 2 个顶层测试 | 2 `=== RUN` / 2 PASS，exit 0 |
| `go test ./internal/config -run "^TestCheckAuthorizedTarget$" -count=1 -v` | 1 顶层 + 9 子测试 | 10 个 `=== RUN` / 全 PASS，exit 0 |
| `go test ./internal/service -run "^(TestAIServiceGenerateDisabledThinking|TestAIServiceGenerateDegradeKeepsDisabled)$" -count=1 -v` | 2 个顶层测试 | 2 `=== RUN` / 2 PASS，exit 0 |

### 5.3 包级回归

| 命令 | 结果 |
|---|---|
| `go test ./internal/ai/llm ./internal/config -count=1 -v` | 两包 `ok`，exit 0；`=== RUN` 行 83（含子测试），顶层 `--- PASS` 31（llm 22 + config 9） |

未执行 `go test ./...`；service 包回归未整包运行（既有 `ai_service_test.go` 依赖真实 MySQL 且可能 TRUNCATE，`ai_service_test.go:22`），仅运行上述两个聚焦测试。

### 5.4 race 尝试

命令：`go test -race ./internal/ai/llm -run "^(TestBuildChatRequest|TestBuildChatRequestThinkingPayload)$" -count=1`

结果：exit 2，原文 `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`。当前环境 `CGO_ENABLED=0`，race 无法运行；记「无法运行」而非通过，未尝试修改 CGO 环境。

### 5.5 环境隔离证据

- `AIH_TEST_MYSQL_DSN_PRESENT=False`、`AIH_TEST_REDIS_ADDR_PRESENT=False`（仅探测存在性，未打印值）；
- ST-2 只连接 `httptest` 本机 server（`newCaptureServer`，定义于 `backend/internal/ai/llm/openai_test.go:23`）；
- 新增测试没有 `t.Parallel`、没有真实网络地址、没有 DB/Redis 客户端；
- ST-12 使用内存哨兵 `sk-sentinel-DO-NOT-LEAK` 与虚构 env 名，不依赖本机真实 Key。

### 5.6 测试代码位置

| 覆盖 | 位置 |
|---|---|
| ST-1 构造器六字段 + Thinking | `request_test.go:11-44` |
| ST-2 wire JSON（httptest） | `request_test.go:49-113` |
| ST-3 生产 generate disabled | `ai_service_generate_test.go:42-68` |
| ST-4 降级两次均 disabled | `ai_service_generate_test.go:72-107` |
| ST-5..ST-13 guard | `production_guard_test.go:13-136`（子测试 `:44` 起） |

---

## 6. G2-01–G2-12 验收矩阵

| 编号 | 验收内容 | 状态 | 证据 |
|---|---|---|---|
| G2-01 | 生产请求明确 Thinking disabled | PASS | `request.go:23`；`ai_service.go:378-385`；ST-3/ST-4 PASS |
| G2-02 | 非白名单 Provider 拒绝 | PASS | `production_guard_test.go:48-54`（qwen/glm/moonshot/openai/ernie/deepseek-x/空） |
| G2-03 | 非白名单 Model 拒绝 | PASS | `:56-62`（""/deepseek-chat/deepseek-flash-x/DEEPSEEK-FLASH） |
| G2-04 | Base URL 仅允许规范化后指定 URL | PASS | `config.go:206-213`；ST-5/ST-13 PASS |
| G2-05 | `/v1` 必须拒绝 | PASS | `production_guard_test.go:64-82`（含 `/v1`、`/v1/chat/completions`） |
| G2-06 | 最终 JSON 证实 Thinking disabled | PASS | ST-2 捕获 wire JSON 断言 `thinking.type=disabled`、`stream=false`、`/chat/completions`、无 `/v1`（`request_test.go:69-108`） |
| G2-07 | 错误配置 fail-closed | PASS（静态+函数级） | `CheckAuthorizedTarget` 返回 error；main.go:57-59 `lg.Fatal`；位于 NewDB:62/NewRedis:72 之前；既有 `TestCheckStartupKey` 覆盖缺 Key 失败（`config_test.go:152-178`） |
| G2-08 | Mock 原行为不回归 | PASS（离线可证部分） | ST-9 mock 豁免 PASS；llm mock 包测试 PASS；provider 选择逻辑未改；service 层 mock 回归依赖真实 MySQL，未执行（见 §8） |
| G2-09 | 无真实 API/DB/Redis | PASS | 仅离线测试；测试环境变量探测为 False；未执行 llmprobe/DB/Redis 命令 |
| G2-10 | 无 Git 写 | PASS | 仅 `git status/rev-parse/diff` 只读；无 add/commit/push/stash/checkout |
| G2-11 | 测试数量/命令/退出码可复核 | PASS | §5 表格逐条列命令、数量、exit code |
| G2-12 | 报告与实际 diff 一致 | PASS | §3/§4 哈希与 no-index diff 对应；文件清单与 git status 一致 |

### 6.1 设计 AC 映射（关键项）

| AC | 状态 | 证据 |
|---|---|---|
| AC-1 生产构造点唯一 | PASS | `llm.BuildChatRequest` 全仓仅 `ai_service.go:378`；生产 `llm.Request{` 字面量 0 命中（§9） |
| AC-2 构造器无条件 disabled | PASS | `request.go:23`；无分支 |
| AC-3 无 Thinking 启用开关 | PASS | `ThinkingEnabled` 仅定义/序列化 case/既有测试，无生产赋值（§9） |
| AC-4 字段等价 | PASS | ST-1 六字段逐一断言 |
| AC-5 wire JSON | PASS | ST-2 |
| AC-6 生产层 req disabled | PASS | ST-3 |
| AC-7 降级未破坏 | PASS | ST-4；降级逻辑 diff 外未动 |
| AC-8 白名单常量唯一 | PASS | `config.go:190-194` |
| AC-9 非授权目标拒绝 | PASS | ST-6/7/8 |
| AC-10 mock/AI 关闭豁免 | PASS | ST-9/ST-10 |
| AC-11 allowNoKey 不绕过 | PASS | ST-11 |
| AC-12 启动接线 fail-closed | PASS（静态+函数级） | main.go:56-59 顺序 |
| AC-13 文档（Gate3 范围） | 部分 | docs/ai.md §3.1 已写；README 2 行未写（D3，Gate2 不改 README） |
| AC-14 改动集合受控 | PASS | §3.1 清单；无清单外生产修改 |
| AC-15 无真实外部调用 | PASS | §5/§10 |
| AC-16 离线测试通过 | PASS | §5 |
| AC-17 既有回归 | PASS | llm/config 整包回归；service 整包因 DB 风险未跑（记录） |
| AC-18 SHA 可核验 | PASS | §3.3 |
| AC-19 Git 边界 | PASS | HEAD/分支不变、无 Git 写 |
| AC-20 未解决问题登记 | PASS | §11 |

---

## 7. 偏差与解释登记

| 编号 | 偏差 | 处理 |
|---|---|---|
| DEV-G2-1 | 测试函数名冲突：既有 `backend/internal/ai/llm/thinking_test.go:12` 已定义 `TestGenerateThinkingPayload`（同 package）；设计 §11.4 原计划同名 ST-2 | 新 ST-2 命名为 `TestBuildChatRequestThinkingPayload`，命令改为 `-run "^(TestBuildChatRequest|TestBuildChatRequestThinkingPayload)$"`；未改既有测试 |
| DEV-G2-2 | G2 任务书仅存在于会话 m00619，未归档 docs（D10） | 本报告引用 m00619；归档需单独写授权 |
| DEV-G2-3 | Gate2 未修改 `docs/README.md`（D3） | 索引留待后续统一任务；本报告不宣称 README 完成 |
| DEV-G2-4 | `docs/ai.md:79` 既有句「启动日志只输出 api_key」未改，新增 §3.1 澄清日志字段 | 避免扩大写域；如需同步既有句需另行授权 |
| DEV-G2-5 | 生产净增 64 行，比设计估算 63 行多 1 行；测试 356 行低于估算 530 行 | 均在硬上限内，按实际记账 |
| DEV-G2-6 | G2 §2.1 原文路径 `backend/internal/ai/ai_service.go` 不存在 | 按 D2 修正为 `backend/internal/service/ai_service.go` |

---

## 8. 执行状态四态表

| 类别 | 内容 |
|---|---|
| 已执行并通过 | gofmt；go vet；ST-1/ST-2；ST-5..ST-13；ST-3/ST-4；llm+config 包级回归；git diff --check |
| 已执行但失败（已修复后复跑通过） | 首次 go vet（测试闭包自引用 `undefined: fake`）；首次 gofmt -l（guard test 对齐）。二者都是本轮自身问题，未留最终失败 |
| 未执行（主动未做/授权外） | race（CGO 不可用）；`go test ./...`；service 整包；生产构建/启动；llmprobe；真实 API；DB/Redis/Migration/Seed；Gate3 任何工作 |
| 无法证明 | Mock 的 service 层真实回归（依赖真实 MySQL）；最终 wire body 的完整字节留存（仅断言字段）；生产进程实际启动行为（未启动，故仅静态+函数级）；未来 provider 对 thinking 字段的兼容性 |

---

## 9. AC-1/AC-3 静态证据（grep）

执行方式：`tools.grep`（仓库内 ripgrep），只读。

| 检查 | 命中 |
|---|---|
| `llm.Request{` in `backend/internal` | 0（生产已无字面量） |
| `&Request{` in `backend/internal`（非测试意图） | 仅 `backend/internal/ai/llm/request.go:16` 为生产构造；其余均为既有 `_test.go` |
| `llm.BuildChatRequest` in `backend` | 仅 `backend/internal/service/ai_service.go:378`（另有 `request.go` 定义本身不含前缀） |
| `ThinkingEnabled` in `backend/internal` | `llm.go:35-36` 定义/注释、`openai.go:108` 序列化 case、`thinking_test.go:21` 既有测试；无生产赋值 |
| `llm.Request{` in `backend/cmd/llmprobe` | 1（`run.go:250`，冻结探针，未改） |

结论：生产请求构造唯一经过 `BuildChatRequest`；Thinking 无启用旁路；探针保持独立冻结。

---

## 10. Git 终态与边界

| 项 | 终态 |
|---|---|
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（与 T-1 一致） |
| 分支 | `main` |
| staged | 0 |
| modified | 46（仍为 Gate1 前既有 dirty，本轮在其中的 4 个文件内追加） |
| untracked（默认 porcelain） | 102 条（比基线 +3：`production_guard_test.go`、`ai_service_generate_test.go`、本报告；另 2 个新文件位于本就整目录 untracked 的 `backend/internal/ai/llm/`，折叠进既有目录条目） |
| `git status --porcelain` 总行数 | 148（基线 145，+3；本报告落盘前为 147） |
| `git status --porcelain -uall` 总行数 | 248（逐文件展开；用于识别 5 个本轮新文件） |
| `git diff --check` | 空输出，exit 0 |
| Git 写操作 | 0 |

隔离说明：由于基线已有 46 个 dirty 文件，不能仅凭 `git status` 区分历史改动与 Gate2 改动；本轮用「仓库外备份 + 修改前后 SHA-256 + `git diff --no-index`」作为 Gate2 增量证据。所有新增/修改均在本报告 §3.1 清单内。

---

## 11. 遗留风险与 Gate3 交接

| 编号 | 风险 | 等级 | 状态 |
|---|---|---|---|
| R-G2-1 | CallCounter 仍未接入生产 AIService，Reserve/Complete 缺失 | P0 | 未解决，Gate3 方案审查范围 |
| R-G2-2 | 生产 `generate` 仍有 JSON 模式降级与 `MaxRetries` 重试；ST-4 证明 400 会发第二次请求 | P0 | 未解决，Gate3 |
| R-G2-3 | 无生产 token/输入/美元预算上限，无 usageVerified | P0 | 未解决，Gate3 |
| R-G2-4 | 部署模板仍可能注入 `/v1` Base URL（R-11） | P1 | 未解决；若注入，新 guard 会启动失败（fail-closed），但部署配置需后续修正 |
| R-G2-5 | 根 README:147-148 仍宣传任意改 `AIH_AI_MODEL/AIH_AI_BASE_URL`，与白名单冲突（R-22） | P1 | 未解决，文档任务 |
| R-G2-6 | `/v1` 端点是否存在仅由历史真实调用证据支持（R-19） | P1 | 本轮未重验（无真实调用授权） |
| R-G2-7 | docs/README.md:46 索引描述与当前任务书不一致（R-20） | P2 | 未解决，文档任务 |
| R-G2-8 | `docs/ai.md:79` 旧句未同步（DEV-G2-4） | INFO | 新 §3.1 已澄清 |
| R-G2-9 | G2 任务书未归档（D10） | INFO | 可追溯性限制，需单独授权归档 |
| R-G2-10 | race 未运行（CGO=0），并发安全未由 race 证明 | INFO | 新增测试无并发/共享状态；记录为无法证明 |
| R-G2-11 | service 包 mock 回归未离线执行（依赖真实 MySQL） | INFO | 未改 mock/provider 代码；D9 已登记 |
| R-G2-12 | 生产启动实际行为未运行验证 | INFO | 静态顺序 + 函数级测试证明；实际启动属部署验证 |

G2 已闭合项：生产请求 Thinking disabled；生产目标白名单启动门禁；`/v1`/非授权目标 fail-closed；Mock/AI 关闭豁免；allowNoKey 不放宽；错误文案不含 Key。

---

## 12. 停止声明

1. 本报告完成后停止执行，等待独立 Gate2 验收审查。
2. 未获得 Gate3 授权；未获得真实 LLM 调用授权；未获得生产 AIService 切换真实 Provider 授权。
3. 未执行任何 Git 写操作；未执行任何数据库/Redis/Migration/Seed 操作；未执行 llmprobe/Reserve/Complete；未读取或输出任何 Key 值/AIH_CARRIER 值。
4. 后续必须在单独任务书与用户明确授权下，才可进入 Gate3（CallCounter 接入、重试收敛、预算上限、真实调用安全设计）。
