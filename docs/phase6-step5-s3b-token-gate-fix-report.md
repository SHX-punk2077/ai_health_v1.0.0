# 第六阶段 Step 5：S3-B2-FIX 探针输入上界修复报告

- 任务编号：S3-B2-FIX
- 执行日期：2026-11-22
- 授权依据：m05254《S3-B2 探针输入上界修复任务书》
- 结论：**修改范围符合授权，输入闸门已由字符数改为 UTF-8 字节域保守上界，测试与门禁全部通过；未产生任何真实 API 调用。**

---

## 0. 摘要

| 项目 | 结果 |
|---|---|
| 修改文件 | `backend/cmd/llmprobe/run.go`、`backend/cmd/llmprobe/run_test.go`（均在授权范围内） |
| 计算公式 | `TokenUpperBound = 64 + Σ(len(UTF8(content)) + 32)`，int64 累加并带溢出保护 |
| 输入上限 | 保持 300，未提高 |
| 校验位置 | `run.go:178-193`，早于 `CounterOpener`（:195）与 `Reserve`（:239） |
| 边界行为 | 上界 300 放行；301 拒绝；拒绝时 0 次 Provider 调用、0 条计数器记录、额度不变 |
| 测试 | 探针 29 PASS + 1 SKIP（helper），`ok 2.650s`；S3-A callcounter 31 PASS；R6 跨进程 `-count=5` 15 PASS |
| 构建 | `go build ./...`、`go vet ./...` 均 exit 0；`gofmt -l` 无输出 |
| 真实调用 | 0 次；未配置、未读取 API Key |
| 数据库 | 未访问、未修改 |
| Git | HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4` 未变，阶段内 0 提交 |

---

## 1. 修改清单

### 1.1 文件与规模

| 文件 | 修改前 | 修改后 | 变化 |
|---|---|---|---|
| `backend/cmd/llmprobe/run.go` | 468 行 / 15,618 B | 507 行 / 17,430 B | +65 / -26 |
| `backend/cmd/llmprobe/run_test.go` | 765 行 / 23,457 B | 924 行 / 29,348 B | +159 / -0 |
| `docs/phase6-step5-s3b-token-gate-fix-report.md` | 不存在 | 本文件 | 新增 |
| `docs/README.md` | — | 第 38 行新增一条索引 | +1 行（仅索引） |

`run.go` 的 26 行删除中，多数是 const 块因新增两个标识符而重新对齐（纯空白变化），其余为旧的 `estimateInputTokens`、旧字符数闸门与旧的单条 user 消息构造。

### 1.2 逐处修改（行号为修改后）

| 位置 | 修改前 | 修改后 | 说明 |
|---|---|---|---|
| `run.go:41-42` | 无 | `inputStructureOverhead = 64`、`messageStructureOverhead = 32` | 结构余量集中为常量，避免散落魔数 |
| `run.go:58-60` | `probePrompt{ID, Text, JSONMode}` | 新增 `System string` | 固定探针不用；测试用于验证多消息累计 |
| `run.go:178-193` | `estimateInputTokens(p.Text) > InputCeiling` | 先 `probeMessages(p)` → 逐条 UTF-8 合法性检查 → `inputTokenUpperBound` → 与 300 比较 | 闸门覆盖实际发送的全部消息 |
| `run.go:252` | `Messages: []llm.Message{{Role: RoleUser, Content: prompt.Text}}` | `Messages: probeMessages(prompt)` | 让“计算的消息”与“发送的消息”是同一构造，杜绝漂移 |
| `run.go:335-341` | 无 | `probeMessages(p)`：System 非空先加 system，再加 user | 单一消息来源 |
| `run.go:349-360` | `estimateInputTokens(text string) int` 按 `utf8.RuneCountInString` | `inputTokenUpperBound([]llm.Message) int64` 按字节累加 | 字符数不再作为上界 |
| `run.go:455-456` | `EstimatedInputTokens: estimateInputTokens(p.Text)` | `int(inputTokenUpperBound(probeMessages(p)))` | 报告字段语义改为“字节域上界”，JSON 键名 `estimatedInputTokens` 保留 |

关键代码（`run.go:349-360`）：

```go
func inputTokenUpperBound(messages []llm.Message) int64 {
	const maxInt64 = int64(^uint64(0) >> 1)
	bound := int64(inputStructureOverhead)
	for _, m := range messages {
		add := int64(len(m.Content)) + messageStructureOverhead
		if add < 0 || bound > maxInt64-add {
			return maxInt64
		}
		bound += add
	}
	return bound
}
```

### 1.3 授权范围符合性

| 授权项 | 实际 | 结论 |
|---|---|---|
| 只改 `run.go` / `run_test.go` | 只改了这两个代码文件 | 符合 |
| 新增交付报告 | 只新增本报告 | 符合 |
| 更新 `docs/README.md` 索引 | 只加 1 行，未改其他阶段内容 | 符合（必要性见 §1.4） |
| 不改计数器 / Thinking / OpenAI Client / AIService / RAG / Prompt / Rerank / DB | 均未改动 | 符合 |
| 不装依赖、不改配置、不改模型与预算 | 均未改动 | 符合 |

### 1.4 额外修改说明

1. `probePrompt` 新增 `System` 字段（默认空串）。三条固定探针的请求形状不变（仍只有一条 user 消息）；该字段只服务于 T4/T5 的“多消息累计”验证。
2. `EstimatedInputTokens` 的数值语义从“字符数”变为“字节域上界”。字段名与 JSON 键未变，报告消费者需要按新语义解读；本任务不涉及真实调用，故无历史数据兼容问题。
3. `docs/README.md` 索引更新的必要性：该目录下每份阶段报告都有索引行，新增报告若不登记将无法从索引发现；本次只追加 1 行，未修改任何既有行。

---

## 2. 计算逻辑

### 2.1 公式

```text
TokenUpperBound = 64 + Σ(len(UTF8(content)) + 32)
```

依据：DeepSeek 官方 tokenizer 为字节级 BPE，每个 token 至少覆盖一个 UTF-8 字节，因此 token 数不超过正文字节数（S3-B2 tokenizer 审查已用 20,000 条 fuzz 验证）。再为每条消息加 32 字节、整个请求加 64 字节的结构余量，得到不会低于真实 token 数的保守上界。该值不是精确 tokenizer 计数，只用于发送前 fail-closed 闸门。

### 2.2 实际计算示例

| 输入 | 字符数 | UTF-8 字节数 | 上界 = 64 + 字节 + 32 | 旧字符法结果 |
|---|---|---|---|---|
| `高血压` | 3 | 9 | **105** | 3 |
| `\u081F`（1 个字符） | 1 | 3 | **99** | 1 |
| `😀`（1 个码点） | 1 | 4 | **100** | 1 |
| `a血😀` | 3 | 8 | **104** | 3 |
| 300 × `\u081F` | 300 | 900 | **996（拒绝）** | 300（旧逻辑恰好放行） |

最后一行的对比是本修复的核心证据：旧实现按字符数计数，300 个 U+081F 恰好等于上限 300 而被放行，但其真实 token 数可达 900；新实现给出 996，正确拒绝。

### 2.3 覆盖的消息范围

- 固定探针：只有一条 user 消息，纳入计算。
- 测试构造：system + user 两条消息，逐条 `len(Content) + 32`，另加固定 64。
- 发送与计算共用 `probeMessages`（`run.go:252` 与 `run.go:181`），不存在“算一套、发另一套”。

### 2.4 未计入上界的参数（如实披露）

以下 HTTP JSON 字段不属于消息正文，未计入 `TokenUpperBound`：

`model`、`temperature`、`max_tokens`、`response_format`、`thinking`、`stream`，以及 JSON 的键名、引号、逗号等序列化开销。

因此本报告不声称“计算了整个 HTTP 请求的精确 token 数”，只声称“消息正文的 token 上界”。此外，JSON 转义可能使序列化字节大于 `len(content)`（引号、反斜杠、控制字符、Go 默认转义 `<>&`）；32/64 的结构余量覆盖有限转义，但不是对任意输入的严格证明（见 §7）。

### 2.5 溢出防护

`add := int64(len(m.Content)) + 32`，并在累加前检查 `add < 0 || bound > maxInt64-add`，命中则直接返回 `maxInt64`（必然超过 300，等价于拒绝）。该路径只做了代码审查，未构造接近 `MaxInt64` 的字符串实测——单进程无法分配如此大的内存，故不声称运行时已覆盖。

---

## 3. 执行顺序证据

`runProbe` 的实际顺序（行号均指 `backend/cmd/llmprobe/run.go`）：

| 顺序 | 行号 | 动作 |
|---|---|---|
| 1 | 152 | `confirm` 确认检查 |
| 2 | 156 | `validateTarget` 校验 Provider/Model |
| 3 | 160 | `resolveAPIKey` 解析密钥（只查环境变量，不打印） |
| 4 | 172 | 计数器路径与上限基础校验 |
| 5 | **178-193** | **逐提示构造消息 → UTF-8 合法性 → 输入上界 → 与 300 比较** |
| 6 | 195 | `opt.CounterOpener(...)` 打开计数器 |
| 7 | 200-220 | `Used` 与调用额度检查 |
| 8 | 222-232 | 预算检查 |
| 9 | 239 | `counter.Reserve(...)` |
| 10 | 250 | `client.Generate(...)` |
| 11 | 275 | `counter.Complete(...)` |

超限分支在 `run.go:189-191` 直接 `return exitPreflight`，不会执行第 6 步及之后任何动作。

行为证据（T2）：

- Fake Provider 请求计数 `f.count() == 0`；
- 真实计数器文件在 `os.Stat` 下为 `IsNotExist`（连打开都没有发生）；
- `fakeCounter` 注入后 `reserved == 0`，`used` 保持 7，剩余额度仍为 193。

---

## 4. 测试结果

### 4.1 命令与结果

执行目录：`D:\GoLand_workspace\Projects\ai_health\backend`（Go 模块根）。环境：`GOTMPDIR`/`GOCACHE`/`TEMP`/`TMP` 指向 `tmp_go_tmp` / `tmp_go_cache`。

| 命令 | 结果 | 耗时 | 日志 |
|---|---|---|---|
| `go test -count=1 -v ./cmd/llmprobe/` | 29 PASS + 1 SKIP（helper） | `ok 2.650s` | `tmp_go_tmp/tokengate_probe.log` |
| `go test -count=1 ./internal/ai/llm/` | ok | `1.571s` | 控制台 |
| `go test -count=1 -v ./internal/ai/callcounter/` | 31 PASS | `2.960s` | `tmp_go_tmp/tokengate_callcounter.log` |
| `go test -count=5 -run TestCrossProcess ./internal/ai/callcounter/` | 15 PASS（3 测试 × 5） | `6.607s` | `tmp_go_tmp/tokengate_r6_count5.log` |
| `go build ./...` | exit 0 | — | — |
| `go vet ./...` | exit 0 | — | — |
| `gofmt -l ./cmd ./internal` | 无输出 | — | — |
| `git diff --check` | exit 0 | — | — |

未执行：`go test -race`。当前环境 `CGO_ENABLED=0` 且无 gcc，`-race` 报 `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`，不得记为通过。

### 4.2 T1–T4 对照

| 用例 | 构造 | 断言 | 结果 |
|---|---|---|---|
| T1 恰好 300 | 68 × `血` = 204 B → 300 | `exitOK`、1 次请求、请求体正文与原文逐字节一致（未截断） | PASS |
| T2 超过 300 | 68 × `血` + `a` = 205 B → 301 | `exitPreflight`、输出含“输入上界/301/300”、0 请求、计数器文件未创建、`reserved=0`、`used` 7→7、剩余 193 | PASS |
| T3 多字节 Unicode | 中文 / U+081F / emoji / 混合 / 空串 / 300×U+081F | 上界分别为 105 / 99 / 100 / 104 / 96 / 996；按字节而非字符 | PASS |
| T4 多消息累计 | system + user | 期望 `64+len(sys)+32+len(user)+32`，且不等于只算 user；gate 级 system(`a`)+204 B user → 333 拒绝 | PASS |

### 4.3 逐测试的 Provider 调用与计数器变化

| 新增测试 | Provider 调用 | 计数器动作 |
|---|---|---|
| `TestProbeInputUpperBoundExactlyAtCeilingPasses` | 1（Fake） | Reserve 1 次、Complete 成功，写入 1 条记录 |
| `TestProbeInputUpperBoundOverCeilingFailsClosed` | 0 | 真实计数器文件未创建；fakeCounter `reserved=0`、`used=7`、剩余 193 |
| `TestInputTokenUpperBoundCountsUTF8BytesNotRunes` | 0 | 纯函数，不涉及计数器 |
| `TestInputTokenUpperBoundCountsEveryMessage` | 0 | 纯函数 |
| `TestProbeInputUpperBoundIncludesSystemMessage` | 0 | 闸门拒绝，计数器未打开 |
| `TestProbeRejectsInvalidUTF8BeforeSend` | 0 | 闸门拒绝，计数器文件未创建 |

### 4.4 既有回归

- 探针原有 23 个 PASS 全部保留通过（含单请求、401/429/500 不重试、超时不重试、重定向不跟随、HTTP/2 关闭、代理忽略、Key 不落日志、进程退出额度保留、计数器损坏 fail-closed）。
- S3-A callcounter 31 项全 PASS（含 R6 两项跨进程测试、D1 的 T1–T8）。
- `TestProbeReserveThenExitHelper` 为子进程 helper，按设计 SKIP（由父测试启动）。

---

## 5. Git 状态

| 项目 | 值 |
|---|---|
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` |
| 阶段内新提交 | 0 |
| 工作区（本报告落盘前） | 133 项 = 46 修改 + 87 未跟踪 |
| 工作区（本报告落盘后） | 134 项 = 46 修改 + 88 未跟踪 |
| 本轮修改文件 | 2 个（均为未跟踪文件，故 `git diff` 无输出） |
| 本轮新增文件 | 1 个报告 + `docs/README.md` 1 行索引 |
| `git diff --check` | exit 0 |
| stash | 空 |

由于 `run.go` 与 `run_test.go` 在 Git 中是未跟踪文件，普通 `git diff` 不显示改动。为交付“实际 diff”，在 `backend/.tmp/`（已被 `.gitignore` 的 `.tmp/` 规则忽略）放置了逆操作重建的改前基线 `before_run.go` / `before_run_test.go`，并用：

```text
git diff --no-index --no-prefix --unified=3 .tmp/before_run.go cmd/llmprobe/run.go
git diff --no-index --no-prefix --unified=3 .tmp/before_run_test.go cmd/llmprobe/run_test.go
```

生成 `tmp_go_tmp/tokengate_run.diff`（+65 / -26）与 `tmp_go_tmp/tokengate_test.diff`（+159）。

---

## 6. 操作声明

- 未配置、未读取、未要求提供任何 API Key；未打印任何密钥。
- 未发送任何真实 LLM 请求；未运行真实模式的 llmprobe；所有 Provider 交互均来自本地 `httptest` Fake Server。
- 未访问、未修改任何数据库；未执行 Migration、Seed 或清库。
- 未修改 S3-A 计数器实现（`counter.go` 与 `counter_test.go` 的 mtime 与哈希均未变）。
- 未修改 Thinking 字段与序列化、OpenAI-compatible Client、AIService、RAG、Prompt、Rerank。
- 未执行任何 Git 写操作（add/commit/push/reset/stash 均无）。
- 未安装或升级依赖；未修改模型、Token 上限、预算或调用次数。
- 未进入 S3-C。

---

## 7. 残余风险与已知限制

| 编号 | 风险 | 等级 | 说明 |
|---|---|---|---|
| G1 | JSON 转义导致序列化字节大于 `len(content)` | 低 | 32/64 余量覆盖常见转义；探针文本固定且很短，但这不是对任意输入的严格证明 |
| G2 | 非正文参数未计入上界 | 低 | `model`、`temperature`、`max_tokens`、`response_format`、`thinking`、`stream` 不计；报告只声称正文上界 |
| G3 | 溢出保护未运行时实测 | 低 | 仅代码审查；无法构造近 `MaxInt64` 的字符串 |
| G4 | 上界不等于 tokenizer 精确值 | 设计如此 | 字节域上界偏保守，可能拒绝实际未超限的极端输入；探针文本固定，无实际影响 |
| G5 | 结构余量 32/64 为经验值 | 低 | 不是官方协议字段，属于保守余量；若未来加入长 system/history 需重新评估 |

---

## 8. 验收标准对照

| 验收项 | 标准 | 实际 | 结论 |
|---|---|---|---|
| 修改范围 | 仅授权文件 | 仅 `run.go`、`run_test.go` + 报告 + README 索引 | 通过 |
| 计算方法 | UTF-8 字节域保守上界 | `64 + Σ(len+32)`，int64 | 通过 |
| 完整消息 | System 等全部纳入 | `probeMessages` 单一来源，T4/T5 验证 | 通过 |
| 边界 300 | 允许 | T1 `exitOK`、1 请求 | 通过 |
| 边界 301 | 拒绝 | T2 `exitPreflight`、0 请求 | 通过 |
| 拒绝顺序 | Reserve 之前 | `run.go:178-193` < :239 | 通过 |
| Provider | 超限调用 0 次 | T2/T5/T6 均 0 | 通过 |
| Counter | 超限无记录、额度不消耗 | 文件未创建；fakeCounter used 不变 | 通过 |
| Thinking | 保持 disabled | 未改；原有 `TestProbeSendsThinkingDisabled` PASS | 通过 |
| 输出上限 | 保持 1200 | 未改 | 通过 |
| 费用预算 | 不变 | $0.02 / $0.50 / 单次 $0.00153 未改 | 通过 |
| 测试 | 授权要求的测试全部通过 | 29 PASS + 1 SKIP | 通过 |
| 真实 API | 调用 0 次 | 0 | 通过 |
| 数据库 | 未触碰 | 未连接 | 通过 |

---

## 9. 结论

S3-B2-FIX 完成：探针输入闸门已从“Unicode 字符数”改为“UTF-8 字节域保守上界”，校验严格位于 Reserve 之前，超限路径不消耗额度、不写记录、不调用 Provider、不截断、不重试。全部离线测试与构建门禁通过，未产生任何真实调用。

本任务通过仅代表“探针输入上界代码修复完成，等待审查”，不代表 Tokenizer 已集成、真实模型已验证、API Key 已配置、费用预算已最终复核、S3-B 已 GO 或 S3-C 已授权。下一步等待人工审查与授权。
