# 第六阶段 Step 5 S3-B 补充任务：DeepSeek Thinking 开关最小化修复报告

> 执行日期：2026-11-22
> 授权依据：m04948（仅允许改 `backend/internal/ai/llm` 的 Request 定义、`openai.go` 请求体构造、直接相关单测）
> 结论：**修复完成，离线验证全绿；未发真实请求、未配 Key、未 Git 写、未进入 S3-C。**

## 0. 授权边界与执行摘要

| 项目 | 状态 |
| --- | --- |
| 修改 `llm.Request` 定义 | 已授权，已实施（新增可选 `Thinking *ThinkingConfig`） |
| 修改 `openai.go` 请求体构造 | 已授权，已实施（校验 + 序列化 `thinking`） |
| 直接相关单测 | 已新增 `thinking_test.go` 与 1 个探针测试 |
| 修改探针调用点 | 已授权隐含（探针需设置 disabled），仅加 1 个字段 |
| 其他生产模块 | 未改（`ai_service.go`、prompt、retrieval、计数器、预算均未动） |
| 真实 API Key / 真实请求 | 未配置、未读取、未发送 |
| Migration / Seed / DB | 未执行 |
| Git 写操作 | 未执行（0 提交） |
| S3-C | 未进入 |

修复后 DeepSeek 探针实际发出的请求体包含 `"thinking":{"type":"disabled"}`；未设置 Thinking 的调用方（包括现有 AI 问答链路）请求体与修复前完全一致，不含该字段。

## 1. 修改文件与 diff

### 1.1 文件清单

| 文件 | 类型 | 行数（前→后） | 字节 | sha256（修复后） |
| --- | --- | --- | --- | --- |
| `backend/internal/ai/llm/llm.go` | 修改 | 123 → 142 | 4,126 | `bdd217d43cd584f2cda84a0107c2a6fa6b04938590072c81063bd51065e97bf1` |
| `backend/internal/ai/llm/openai.go` | 修改 | 243 → 256 | 7,898 | `954fa51aecc5d260f36345ffffe52118c000acb010bf7729e9241f1dd029f44d` |
| `backend/internal/ai/llm/thinking_test.go` | 新增 | 0 → 114 | 3,879 | `0d5de57346918dbc3b2c2e467d97a60f8a0f2bc860d268579f59d8a7cf2e727d` |
| `backend/cmd/llmprobe/run.go` | 修改 | 465 → 468 | 15,618 | `2b519824d7e80a1f02b64b4aed68f0fae5551c7517892f3b7dd5cac6cd4f9d92` |
| `backend/cmd/llmprobe/run_test.go` | 修改 | 711 → 765 | 23,457 | `296657de4e5237de1205b337586706419ad97ccc3c6bae2c77c9828b1eeabcb3` |

说明：上述文件全部属于 Step 4/5 新增的未跟踪文件（仓库自 `a2658013` 后未提交任何代码），`git diff` 不会显示它们的改动。以下 diff 用「修复后文件减去新增行」还原出修复前版本，再由 `git diff --no-index` 生成，hunk 行号与上下文均为真实值。

### 1.2 `llm.go`（新增 19 行，无删除）

由「修复后文件」减去新增行还原出修复前版本，再用 `git diff --no-index` 生成，因此 hunk 行号与上下文均为真实值：

```diff
@@ -28,6 +28,22 @@ type Message struct {
 	Content string `json:"content"`
 }

+// ThinkingType 表示支持 thinking 的 Provider（如 DeepSeek）的模式开关。
+type ThinkingType string
+
+const (
+	// ThinkingEnabled 显式启用 thinking。
+	ThinkingEnabled ThinkingType = "enabled"
+	// ThinkingDisabled 显式关闭 thinking。
+	ThinkingDisabled ThinkingType = "disabled"
+)
+
+// ThinkingConfig 可选的 thinking 配置。Request.Thinking 为 nil 时不发送该字段，
+// 由 Provider 使用自身默认行为；非 nil 时必须显式给出 enabled 或 disabled。
+type ThinkingConfig struct {
+	Type ThinkingType
+}
+
 // Request 一次生成请求。零值字段由客户端按配置补齐。
 type Request struct {
 	Model       string
@@ -38,6 +54,9 @@ type Request struct {
 	// JSONMode 要求上游返回单个 JSON 对象（response_format=json_object）。
 	// 并非所有 OpenAI 兼容服务都支持；不支持时上游会报 400，由调用方退回文本解析。
 	JSONMode bool
+	// Thinking 是可选 thinking 开关。nil 表示不发送该字段、沿用 Provider 默认行为；
+	// 非 nil 时只有 enabled / disabled 两个合法值，其他值在发送前拒绝。
+	Thinking *ThinkingConfig
 }

 // Usage token 用量。Provider 不返回时为 nil —— 不允许用 0 冒充「没有消耗」。
```

### 1.3 `openai.go`（新增 13 行，无删除）

```diff
@@ -103,6 +103,14 @@ func (c *OpenAICompatible) Generate(ctx context.Context, req *Request) (*Respons
 	if len(req.Messages) == 0 {
 		return nil, &Error{Kind: KindBadResponse, Message: "messages 不能为空"}
 	}
+	if req.Thinking != nil {
+		switch req.Thinking.Type {
+		case ThinkingEnabled, ThinkingDisabled:
+		default:
+			// 非法值必须在发送前拒绝，避免把错误开关当作默认值静默发给上游。
+			return nil, &Error{Kind: KindBadResponse, Message: "thinking.type 必须是 enabled 或 disabled"}
+		}
+	}

 	payload := map[string]any{
 		"model":       model,
@@ -116,6 +124,11 @@
 	if req.JSONMode {
 		payload["response_format"] = map[string]string{"type": "json_object"}
 	}
+	if req.Thinking != nil {
+		// DeepSeek 等 Provider 的协议形态：{"thinking":{"type":"disabled"}}。
+		// 只在调用方显式设置时出现，nil 不添加该字段。
+		payload["thinking"] = map[string]string{"type": string(req.Thinking.Type)}
+	}
 	body, err := json.Marshal(payload)
 	if err != nil {
 		return nil, &Error{Kind: KindBadResponse, Message: "序列化请求失败", Err: err}
```

关键性质：

- 校验发生在任何网络 I/O 之前（`messages` 校验之后、构造 payload 之前），非法值不会发出请求（测试断言 `callCount == 0`）。
- 序列化结果固定为对象 `{"type":"disabled"}`，不会退化成布尔值 `false`（测试用类型断言排除）。
- `nil` 分支不写 key，因此既有调用方（`ai_service.go` 等未设置该字段）请求体字节级不变。

### 1.4 `backend/cmd/llmprobe/run.go`（新增 3 行，无删除）

```diff
@@ -238,6 +238,9 @@ func runProbe(ctx context.Context, opt probeOptions) int {
 			MaxTokens:   opt.MaxTokens,
 			Timeout:     opt.Timeout,
 			JSONMode:    prompt.JSONMode,
+			// 探针固定要求关闭 thinking：DeepSeek 在 thinking 模式下会忽略 temperature，
+			// 且输出预算与计费口径不同，与本次「最小连通性 + JSON 形态」验证目标不符。
+			Thinking: &llm.ThinkingConfig{Type: llm.ThinkingDisabled},
 		})
 		latency := time.Since(started)

```

### 1.5 测试文件

- 新增 `backend/internal/ai/llm/thinking_test.go`（114 行）：`TestGenerateThinkingPayload`（表驱动 3 例）、`TestGenerateRejectsUnknownThinkingType`。
- `backend/cmd/llmprobe/run_test.go` 新增 `TestProbeSendsThinkingDisabled`（第 319–371 行，53 行，含 2 行注释），并在 import 中加入 `math`（用于温度 float32→float64 的容差比较）；合计 +54 行、0 删除。

## 2. Request 新字段定义

```go
type ThinkingType string

const (
	ThinkingEnabled  ThinkingType = "enabled"
	ThinkingDisabled ThinkingType = "disabled"
)

type ThinkingConfig struct {
	Type ThinkingType
}

type Request struct {
	Model       string
	Messages    []Message
	Temperature float32
	MaxTokens   int
	Timeout     time.Duration
	JSONMode    bool
	Thinking    *ThinkingConfig // 可选；nil = 不发送该字段
}
```

设计取舍：

- **指针而非值**：nil 是「不发送」的唯一表达方式；若用值类型 + 零值会强迫所有 Provider 都收到该字段，违反「不得默认关闭 / 不得影响已有调用方」。
- **枚举而非 bool**：任务要求显式区分 enabled/disabled，且未来 Provider 可能扩展更多模式；bool 会把未知语义压扁，也容易误序列化成 `"thinking":false`。
- **不放 Provider 名分支**：字段是通用的请求级开关，是否支持由 Provider 侧决定；本轮不为 DeepSeek 写专属 Client，避免扩散。

## 3. HTTP 请求体序列化证据

测试用 httptest 捕获真实发出的 body（`captureServer.gotBody`），并在临时探针测试中打印 JSON 后删除临时文件（未留在仓库）。实测输出：

| 用例 | 实际请求体（截取 thinking 相关与既有字段） |
| --- | --- |
| disabled | `{"max_tokens":512,"messages":[{"content":"你好","role":"user"}],"model":"test-model","response_format":{"type":"json_object"},"stream":false,"temperature":0.3,"thinking":{"type":"disabled"}}` |
| enabled | `{"max_tokens":512,"messages":[{"content":"你好","role":"user"}],"model":"test-model","response_format":{"type":"json_object"},"stream":false,"temperature":0.3,"thinking":{"type":"enabled"}}` |
| nil | `{"max_tokens":512,"messages":[{"content":"你好","role":"user"}],"model":"test-model","response_format":{"type":"json_object"},"stream":false,"temperature":0.3}` |

探针实际请求体（`deepseek-flash`、默认 3 个 prompt 的第 1 个）：

```json
{"max_tokens":1200,"messages":[{"role":"user","content":"请只回复两个字：可用"}],"model":"deepseek-flash","stream":false,"temperature":0.3,"thinking":{"type":"disabled"}}
```

结论：

1. 非 nil 时存在 `thinking` 且是对象、只含 `type` 一个键；
2. nil 时字段完全不存在（不是 `null`、不是 `false`）；
3. 其余字段（model/stream/temperature/max_tokens/response_format/messages）与修复前一致。

## 4. 表驱动测试结果

### 4.1 `TestGenerateThinkingPayload`（`internal/ai/llm`，检查实际 HTTP JSON）

| 子用例 | 断言 | 结果 |
| --- | --- | --- |
| disabled | `thinking` 存在、是对象、仅 1 个键、`type == "disabled"`、不是 bool；`callCount == 1` | PASS |
| enabled | 同上，`type == "enabled"` | PASS |
| nil_omits_field | `thinking` 键不存在 | PASS |

三例共用「其他字段保持不变」断言：`model == test-model`、`stream == false`、`temperature == 0.3`、`max_tokens == 512`、`response_format == {type:json_object}`、`messages == [{role:user,content:你好}]`。

### 4.2 `TestGenerateRejectsUnknownThinkingType`

传 `Type: "off"`，断言：返回非 nil 错误、`KindOf(err) == KindBadResponse`、`errors.As` 可取出 `*Error`、`callCount == 0`（发送前拒绝）。结果 PASS。

### 4.3 `TestProbeSendsThinkingDisabled`（`cmd/llmprobe`）

跑完整 `runProbe` 后读取 fake server 收到的 body，断言 `thinking` 为 `{type:disabled}` 对象、`model == deepseek-flash`、`stream == false`、`temperature ≈ 0.3`、`max_tokens == 1200`、`messages[0]` 为默认第 1 个 prompt。结果 PASS。

> 温度比较说明：`defaultTemperature` 是 `float32(0.3)`，JSON 解析为 `float64` 后不满足 `== 0.3`（0.30000001192092896），首次运行因此失败；改为 `math.Abs(diff) <= 1e-6` 后通过。这是测试精度问题，不是实现问题。

## 5. 探针与回归测试结果

环境：`GOTMPDIR/GOCACHE/TEMP/TMP` 指向工作区 `tmp_go_tmp`、`tmp_go_cache`；命令在 `backend/` 模块根执行；`CGO_ENABLED` 默认（0），未启用 race。

### 5.1 三个相关包（-count=1，串行）

| 包 | 结果 | 通过用例数 | 耗时 | 日志 |
| --- | --- | --- | --- | --- |
| `./internal/ai/llm/` | ok | 20 PASS（18 既有 + 2 新增；含 3 个子用例） | 1.143s | `tmp_go_tmp/v_internalaillm.log` |
| `./cmd/llmprobe/` | ok | 23 PASS + 1 helper SKIP（原 22 + 1 新增） | 2.375s | `tmp_go_tmp/v_cmdllmprobe.log` |
| `./internal/ai/callcounter/` | ok | 31 PASS（含 R6 两个跨进程测试） | 2.730s | `tmp_go_tmp/v_internalaicallcounter.log` |

### 5.2 稳定性复跑

| 命令 | 结果 |
| --- | --- |
| `go test -count=5 -run CrossProcess ./internal/ai/callcounter/` | ok 6.301s（R6 两测试 ×5） |
| `go test -count=5 -run Thinking ./internal/ai/llm/` | ok 1.129s |
| `go test -count=5 -run TestProbeSendsThinkingDisabled ./cmd/llmprobe/` | ok 1.308s |

### 5.3 门禁

| 检查 | 结果 |
| --- | --- |
| `gofmt -l ./internal/ai/llm ./cmd/llmprobe` | 无输出 |
| `go build ./...` | exit 0 |
| `go vet ./...` | exit 0 |
| `git diff --check` | exit 0 |
| `go test -race` | **未执行**（沿用 S3-A 实测：`-race requires cgo; enable cgo by setting CGO_ENABLED=1`），不得记为通过 |
| 全量 `go test ./...` | 未执行（任务禁止触及开发数据库的测试；本轮只跑上述三个无 DB 依赖的包） |

## 6. Git 只读状态

| 项目 | 值 |
| --- | --- |
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（自 Step 4 起未变） |
| 本阶段提交数 | 0 |
| 工作区（默认 porcelain） | 129 项 = 46 修改 + 83 未跟踪；本报告落盘后 130 = 46 + 84 |
| `git status --porcelain -uall` | 223 文件（含未跟踪目录内文件） |
| `git stash list` | 空 |
| `git diff --check` | exit 0 |
| 真实计数器 `.tmp/step5_s3_calls.jsonl` | 不存在 |

本轮只改 5 个代码/测试文件与 3 个文档（本报告、`docs/phase6-step5-s3b-implementation-report.md` 的 4 处状态标注、`docs/README.md` 索引行），未执行任何 Git 写操作。

## 7. 未解决风险

1. **生产问答链路仍未显式关闭 thinking。** 本轮遵守「不得影响已有调用方」，`ai_service.go` 未设置 `Thinking`；若生产配置切到 DeepSeek，请求仍不含该字段 → 按官方文档等同 thinking 开启，`temperature` 被忽略、`max_tokens=1200` 可能被推理耗尽。是否在 AIService 设置 disabled 需单独授权（会改变生产行为）。
2. **未在真实 DeepSeek 上验证字段形态。** 依据官方文档与 OpenAI 兼容协议实现，尚未用真实请求确认上游接受 `thinking` 对象；若上游返回 400 unknown field，探针会记 `bad_response` 并停止（不会重试）。
3. **枚举可能不够。** 目前只支持 enabled/disabled；若官方增加 `auto`/预算型配置，需要扩展枚举与测试，否则新值会被发送前拒绝。
4. **探针开关写死。** `run.go` 固定 disabled，没有 CLI 参数；若将来要对比 thinking 模式的时延/费用，需再改代码。
5. **非法值错误码语义。** 目前用 `KindBadResponse`（映射到 502/60005 一类上游响应错误），适合内部探针；若将来由用户输入驱动，应改为参数错误。
6. **mock Provider 忽略 Thinking**，单元测试无法覆盖 mock 分支的该字段（实际覆盖在 OpenAI 兼容 Client 的抓包测试中）。
7. **`-race` 未执行**，并发正确性未在本轮新增代码上做竞态检测；新增代码无共享状态（仅请求级字段），风险低但未证。
8. **响应侧未变**：本修复只影响请求体；若 DeepSeek 在响应中返回 reasoning 内容字段，现有解析只取 `choices[].message.content`，行为未变（也不在本任务范围）。

## 8. 结论

- 任务要求的四类序列化行为（disabled / enabled / nil / 其他字段不变）均已用实际 HTTP JSON 验证通过。
- 探针已固定发送 `{"thinking":{"type":"disabled"}}`，阻塞 S3-B 真实调用的 thinking 项闭合。
- 剩余阻塞仅为真实 Key 与调用授权，以及「输入 300 为字符估算」的口径确认（见 S3-B 实施报告 §9.3）。
- 未发真实请求、未配 Key、未改计数器与预算、未碰 DB、未 Git 写、未进入 S3-C。
