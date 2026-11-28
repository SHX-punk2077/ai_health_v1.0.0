# 第六阶段 Step 5 S3-B 实施报告：llmprobe 独立探针与离线验证

> 执行日期：2026-11-22　|　授权来源：用户 m04827《S3-B 补充执行任务：独立 llmprobe 实现与离线验证》
> 本轮结论：**探针实现完成、离线验证通过；真实调用仍为 NO-GO**，原因见 §9。
> 未执行任何真实 DeepSeek 请求，未读取或配置真实 API Key，未连接数据库/Redis，未执行任何 Git 写操作。

## 0. 授权边界

| 项目 | 本轮授权 | 实际执行 |
| --- | --- | --- |
| 创建 `backend/cmd/llmprobe/main.go` | 允许 | 已创建（另有 transport.go、run.go） |
| 创建探针专用测试文件 | 允许 | `run_test.go` |
| 独立 HTTP Transport 与单次请求控制 | 允许 | 已实现并通过实测 |
| S3-A Reserve / Complete 集成 | 允许 | 已实现，顺序与失败语义有测试证据 |
| 探针运行时 max_retries=0 | 允许 | 探针无重试循环，也不调用 `IsRetryable` |
| Fake Provider / httptest / 临时目录离线测试 | 允许 | 22 个顶层测试，全部使用 httptest 与 `t.TempDir()` |
| 真实 DeepSeek 请求 | **不授权** | 未执行（0 次） |
| 读取或配置 API Key | **不授权** | 未读取真实 Key、未设置环境变量 |
| 修改 `internal/ai/llm` 等生产代码 | **不授权** | 本轮未修改；thinking 项已于 m04948 单独授权修复（见 §9.2 第 1 条状态） |
| 数据库 / Redis / Migration / Seed | **不授权** | 未连接、未执行 |
| Git 写操作 | **不授权** | 未 commit/push/reset/checkout/stash |
| 进入 S3-C | **不授权** | 未进入 |

## 1. 交付文件

| 文件 | 行数 | 字节 | SHA-256 前 16 位 | 职责 |
| --- | --- | --- | --- | --- |
| `backend/cmd/llmprobe/main.go` | 64 | 2,206 | `fb4d1db670dfa731` | flag 解析、环境变量读取、装配 `probeOptions`、退出码 |
| `backend/cmd/llmprobe/transport.go` | 60 | 2,094 | `6ec53b249fd9412d` | 独立 Transport、HTTP Client、`llm.NewOpenAICompatible` 装配 |
| `backend/cmd/llmprobe/run.go` | 466 | 15,347 | `d3dacc5f2e77a244` | 预检、预算、Reserve/Generate/Complete、JSON 报告 |
| `backend/cmd/llmprobe/run_test.go` | 712 | 21,502 | `0335a532d849fea3` | 22 个顶层测试 + 2 个子进程 helper |
| **合计** | **1,302** | **41,149** | — | 仅新增文件，未改动任何既有文件 |

差异说明：四个文件均为新增（`git status` 中仍是未跟踪状态），因此 diff 为全量新增；本轮未修改任何既有文件（含 `internal/ai/llm`，见 §9.2 第 1 条）。

关键坐标（行号均指本轮文件）：

- `main.go:20` `run(args, out, lookup)`；`main.go:13` `officialBaseURL = "https://api.deepseek.com"`。
- `transport.go:27` `newProbeHTTPClient`；`transport.go:50` `newProbeClient`。
- `run.go:150` `runProbe`；`run.go:279` `validateTarget`；`run.go:299` `resolveAPIKey`；`run.go:316` `estimateInputTokens`；`run.go:320` `worstCaseCallCostUSD`；`run.go:337` `classifyOutcome`；`run.go:398` `writeCallReport`；`run.go:439` `writeSummary`。

## 2. 请求前检查流水线（任一失败即返回，不发送请求）

| 步骤 | 代码位置 | 失败退出码 | 失败时是否已发请求 |
| --- | --- | --- | --- |
| 1. 显式确认真实请求 `-confirm-real-request` | `run.go:152-155` | 2 `exitPreflight` | 否 |
| 2. 目标锁定：provider/model/base 必须为 `deepseek` / `deepseek-flash` / `https://api.deepseek.com` | `run.go:156-159`、`run.go:279` | 2 | 否 |
| 3. Key 存在性检查（只判断是否为空，绝不打印值） | `run.go:160-167`、`run.go:299` | 2 | 否 |
| 4. 计数器路径非空 | `run.go:168-171` | 2 | 否 |
| 5. 输入估算上限（每条 prompt ≤ 300） | `run.go:172-177` | 2 | 否 |
| 6. 打开计数器（含锁、JSONL 解析、水位校验；损坏即 fail-closed） | `run.go:179-183` | 4 `exitCounter` | 否 |
| 7. 读取已用额度与剩余额度 | `run.go:184-204` | 4 / 3 `exitQuota` | 否 |
| 8. 最坏费用预检（单轮 ≤ $0.02、累计 ≤ $0.50） | `run.go:206-214` | 6 `exitBudget` | 否 |
| 9. Reserve 成功并完成持久化 | `run.go:223-230` | 3 / 4 | 否（Reserve 在发送之前） |
| 10. 单次 `Generate` | `run.go:234-241` | — | 是（恰一次） |
| 11. `Complete` 写结果 | `run.go:256-259` | 5 `exitCompleteFailed` | 已发；失败立即停止、禁止重发 |

`Reserve` 之前的任何一步失败都不会产生 HTTP 请求。测试 T1/T3/T4/T14/T17/T18 均以 Fake Server 的 `count()==0` 证明这一点。

## 3. Transport 配置与协议实测

`transport.go:27` 构造的 `http.Transport`：

| 要求 | 实现 | 实测证据 |
| --- | --- | --- |
| `Proxy=nil`（不使用环境代理） | 字段显式置 nil | `TestProbeIgnoresEnvironmentProxy` 断言字段，并在 `HTTP_PROXY/HTTPS_PROXY/ALL_PROXY=127.0.0.1:9` 下仍成功（请求数 1） |
| 禁用 HTTP/2 | `ForceAttemptHTTP2=false`，`TLSNextProto` 为非 nil 空 map | `TestProbeDisablesHTTP2`：`httptest` 启用 `EnableHTTP2` 的 TLS 服务器实测 `r.Proto == "HTTP/1.1"` |
| 禁用 keep-alive | `DisableKeepAlives=true` | 同上测试断言字段；每次请求独立连接 |
| 禁止自动重定向 | `CheckRedirect` 返回 `http.ErrUseLastResponse` | `TestProbeRedirectNotFollowed`：302 → 只收到 1 次请求、路径仍为 `/chat/completions`、退出码 7 |
| 连接超时 | `net.Dialer{Timeout:10s, KeepAlive:-1}` | 配置即生效，无单独测试（非本轮 18 项要求） |
| 响应头超时 | `ResponseHeaderTimeout:15s` | 同上 |
| 整体请求超时 | `http.Client.Timeout = -timeout`（默认 30s） | `TestProbeNoRetryOnTimeout`：服务端延迟 1.5s、客户端 60ms → 1 次请求、`status=unknown`、`errorKind=timeout` |
| 响应体大小限制 | 复用 `llm` 客户端 `maxResponseBytes = 1<<20`（`internal/ai/llm/openai.go:17`） | 探针未放宽；无超限测试（未在本轮 18 项要求内） |
| 无幂等头 | 不设置任何 `Idempotency-Key` / `X-Idempotency-Key` | `TestProbeNoIdempotencyHeader` 断言请求头不存在 |

说明：`TLSNextProto` 为空 map 显式阻断了 h2 的传输层注册；该结论由 `TestProbeDisablesHTTP2` 对启用 `EnableHTTP2` 的 TLS 服务器做真实握手、读取 `r.Proto` 验证（得到 `HTTP/1.1`），不是仅检查配置字段。

## 4. 单次请求保证与证据

- 每个 `Reservation` 之后恰好一次 `client.Generate`（`run.go:232-241`），循环体内无重试、无 `IsRetryable` 调用、无备用 provider/model 切换。
- 失败（4xx/5xx/超时/网络错误/解析失败）一律不释放额度：`Complete` 仍以 `failed` 或 `unknown` 记录，计数器不提供释放 API。
- 任一调用失败后立即 `writeSummary` 并返回 7，剩余 prompt 不再发送（`run.go:269-273`）。
- `Complete` 失败时立即返回 5，不重发（`run.go:256-259`）。

| 测试 | Fake Server 实际请求次数 | 关键断言 |
| --- | --- | --- |
| `TestProbeSingleGenerateSingleRequest` | 1 | `summary.usedAfter=1`，无第二次 |
| `TestProbeNoRetryOnHTTPError`（500） | 1 | `status=failed`、`errorKind=upstream` |
| `TestProbeNoRetryOnAuthError`（401） | 1 | `httpStatus=401`、`errorKind=auth` |
| `TestProbeNoRetryOnRateLimit`（429） | 1 | `errorKind=rate_limited` |
| `TestProbeNoRetryOnTimeout` | 1 | `status=unknown`、`errorKind=timeout` |
| `TestProbeRedirectNotFollowed` | 1 | 未跟随到 `/redirected` |
| `TestProbeCompleteFailureStops` | 1 | 退出码 5，未重发 |
| `TestProbeReserveFailureSkipsRequest` | 0 | 退出码 4 |
| `TestProbeQuotaExhaustedSkipsRequest` | 0 | 退出码 3 |
| `TestProbeCorruptCounterFailsClosed`（2 子例） | 0 | 退出码 4 |
| `TestProbeInputCeilingBeforeSend` | 0 | 301 字符 → 退出码 2 |
| `TestProbeBudgetInsufficientBeforeSend`（2 子例） | 0 | 退出码 6 |

## 5. Reserve / Complete 集成

顺序：`Reserve` → 追加 reserved 行 + `fsync` → 写水位 → 返回 → 才构造并发送 HTTP 请求（`run.go:223-241`）。计数器内部顺序由 S3-A 实现保证（`counter.go:232-280`：先 `appendRecord`，后 `writeWatermark`）。

| 场景 | 测试 | 结果 |
| --- | --- | --- |
| Reserve 后、请求前进程被强杀 | `TestProbeReserveSurvivesProcessExit`（子进程在 `Generate` 内 `os.Exit(3)`） | 父进程重开计数器 `Used()==1`，JSONL 中恰一条 `reserved`，无 `result` → 额度被占用、不可重发 |
| Reserve 失败 | `TestProbeReserveFailureSkipsRequest` | 0 请求、退出码 4 |
| 额度已满 | `TestProbeQuotaExhaustedSkipsRequest` | 0 请求、退出码 3 |
| Complete 失败 | `TestProbeCompleteFailureStops`（注入 fakeCounter） | 1 请求、退出码 5、不重发 |
| 计数器 JSONL 损坏 / 水位缺失 | `TestProbeCorruptCounterFailsClosed` | 打开即失败、0 请求、退出码 4 |

本轮测试全部使用 `t.TempDir()`，未创建或修改 `.tmp/step5_s3_calls.jsonl`（实测 `Test-Path` 为 `False`）。

## 6. 预算与 Token 限制

### 6.1 最坏情况公式

`worstCaseCallCostUSD(input, output) = input/1e6*0.30 + output/1e6*1.20`（`run.go:320`，峰时 Cache Miss 单价，USD）。

| 量 | 值 |
| --- | --- |
| 单次输入上限 | 300 tokens（估算） |
| 单次输出上限 | 1200 tokens（`max_tokens`） |
| 单次最坏费用 | 300/1e6×0.30 + 1200/1e6×1.20 = **$0.00153** |
| 首轮 5 次最坏 | **$0.00765** ≤ $0.02（占 38.3%） |
| 累计 200 次最坏 | **$0.306** ≤ $0.50（占 61.2%） |

### 6.2 检查时机与口径

- 检查发生在 `ClientFactory` 与任何网络调用之前（`run.go:206-214`、`run.go:219`）。
- 本轮次数取 `min(len(prompts), RunLimit, TotalLimit-Used)`；累计预算按 `(used+calls)×单次最坏` 计算。
- 该检查是「最坏情况预留检查」，不是对 Provider 实际用量的硬扣费：它假设每次调用都打满 300 输入 / 1200 输出。若 Provider 无视 `max_tokens` 或计费口径变化，实际费用可能偏离，报告与运行时输出均以「上界」表述。
- **输入 300 不是 tokenizer 硬上限**：`estimateInputTokens` 用 `utf8.RuneCountInString`（`run.go:316`），对中文大致 1 rune≈1 token，对英文是明显高估，对 emoji 等可能低估。运行时文案与报告均标注「估算」。
- 缺少可靠 tokenizer 时，不能声称「硬上限已实现」；本轮仅承诺「按估算拒绝超限 prompt」，并在 §9 列为遗留项。
- Token 用量以响应 `usage` 复核：`usageVerified` 仅在 `prompt_tokens` 与 `completion_tokens` 均非空时为 true；缺失时如实记 false，不用 0 冒充。

## 7. T1–T18 对照

| 编号 | 要求 | 实现 / 测试 | 结果 |
| --- | --- | --- | --- |
| T1 | 缺 Key fail-closed | `TestProbeMissingAPIKeyFailsClosed` | PASS（0 请求、退出码 2、输出不含 Key） |
| T2 | Key 环境变量优先级 | `TestProbeAPIKeyPrecedence`（primary_wins / legacy_fallback_warns） | PASS（主变量优先；旧变量回退并告警） |
| T3 | Reserve 失败不发送请求 | `TestProbeReserveFailureSkipsRequest` | PASS（0 请求） |
| T4 | 额度满不发送请求 | `TestProbeQuotaExhaustedSkipsRequest` | PASS（0 请求） |
| T5 | 一次 Generate 只产生一次 HTTP 请求 | `TestProbeSingleGenerateSingleRequest` | PASS（count=1） |
| T6 | 4xx/5xx 不重试 | `TestProbeNoRetryOnHTTPError`(500)、`TestProbeNoRetryOnAuthError`(401)、`TestProbeNoRetryOnRateLimit`(429) | PASS（各 1 次） |
| T7 | 网络超时不重试 | `TestProbeNoRetryOnTimeout` | PASS（1 次、unknown/timeout） |
| T8 | HTTP 重定向不跟随 | `TestProbeRedirectNotFollowed` | PASS（1 次、原路径） |
| T9 | HTTP/2 未启用 | `TestProbeDisablesHTTP2` | PASS（TLS h2 服务器实测 HTTP/1.1） |
| T10 | 环境代理不被使用 | `TestProbeIgnoresEnvironmentProxy` | PASS（Proxy=nil；代理指向死端口仍成功） |
| T11 | 不存在 Idempotency-Key | `TestProbeNoIdempotencyHeader` | PASS |
| T12 | Complete 失败不重发 | `TestProbeCompleteFailureStops` | PASS（1 请求、退出码 5） |
| T13 | Reserve 后进程退出，额度保留 | `TestProbeReserveSurvivesProcessExit` | PASS（Used=1、单条 reserved） |
| T14 | JSONL 或水位异常 fail-closed | `TestProbeCorruptCounterFailsClosed`（invalid_jsonl / watermark_missing） | PASS（0 请求、退出码 4） |
| T15 | API Key 不进入日志 | `TestProbeKeyNotLogged` | PASS（输出不含 Key；Authorization 正确） |
| T16 | 探针不访问数据库和 Redis | `TestProbeNoDatabaseOrRedisImports`（`go list -deps` 黑名单） | PASS（无 gorm.io / go-redis / bootstrap / repository / service / handler / router / rag） |
| T17 | 输入 Token 上限在发送前生效 | `TestProbeInputCeilingBeforeSend` | PASS（301 字符 → 退出码 2、0 请求；仅估算） |
| T18 | 预算不足时不发送请求 | `TestProbeBudgetInsufficientBeforeSend`（run_budget / total_budget） | PASS（0 请求、退出码 6） |

## 8. 门禁与回归

| 命令 | 结果 |
| --- | --- |
| `gofmt -l ./internal ./cmd` | 无输出 |
| `go build ./...` | exit 0 |
| `go vet ./...` | exit 0 |
| `go build -o tmp_go_tmp\llmprobe.exe ./cmd/llmprobe` | exit 0（不能默认输出到 backend 目录，沙箱拒绝） |
| `go test ./cmd/llmprobe/ -count=1` | **ok 2.902s**；22 个顶层测试 PASS，1 个 helper SKIP |
| `go test ./internal/ai/callcounter/ -count=1` | **ok 3.068s**；31 项 PASS、0 FAIL（含 R6 两个跨进程测试） |
| `git diff --check` | exit 0 |

未执行：`-race`（`CGO_ENABLED=0` 且无 gcc，报 `go: -race requires cgo`，与 S3-A 一致，不得标通过）；`go test ./...` 全量（按授权禁止，避免触碰 `ai_health_test` 或开发库）；任何真实 API 请求。

## 9. 未解决问题与 NO-GO 现状

### 9.1 前置审查四项阻塞的现状

| 编号 | 前置审查结论 | 本轮状态 | 说明 |
| --- | --- | --- | --- |
| B1 Key 未配置 | 阻塞 | **仍未闭合** | 本轮不授权读取/配置 Key；9 个 `AIH_*` 变量仍为空（见 S3-B 前置审查 §2） |
| B2 模型名冲突 | 阻塞 | **已由决策闭合** | m04827 指定 `deepseek-flash`；探针 `validateTarget` 强制该值。真实可用性仍待首次调用验证 |
| B3 预算未确认 | 阻塞 | **已由决策闭合** | $0.02 / $0.50 已写入默认值并在发送前强制检查 |
| B4 隐式重试 | 阻塞 | **Transport 部分闭合** | 独立 Transport、HTTP/1.1、禁 keep-alive、禁重定向、禁代理、无重试循环；真实链路未验证 |

### 9.2 仍未闭合 / 本轮新发现

1. **`thinking` 无法关闭（新发现，阻塞真实调用）。** 现有 `llm.Request`（`internal/ai/llm/llm.go:32-41`）没有 thinking 字段，`openai.go:107-118` 的 payload 只含 `model/messages/stream/temperature/max_tokens/response_format`。DeepSeek 官方文档说明「省略 thinking 字段即启用 thinking」。因此本轮决定的 `Thinking: disabled` **无法通过现有 Client 表达**；若直接调用，模型会以 thinking 模式运行，`max_tokens=1200` 可能被推理过程耗尽、返回空内容，费用与 JSON 探针结论都会失真。修复需要扩展 `llm.Request`（或 DeepSeek 适配层）发送 `"thinking":{"type":"disabled"}`，属生产代码修改，**未获授权**，故未实施。

   **状态（m04948 后）：已修复。** 已按最小范围扩展 `llm.Request`（新增可选 `Thinking \*ThinkingConfig`）并在 `openai.go` 序列化 `{"thinking":{"type":"disabled"}}`；探针已固定发送 disabled，离线测试验证实际 HTTP 请求体。详见 `docs/phase6-step5-s3b-thinking-fix-report.md`。该项不再阻塞真实调用。
2. **输入 300 tokens 只是字符估算**（§6.2），不是 tokenizer 结果；真实调用前需决定是否接受估算口径，或授权引入 tokenizer。
3. **真实 API Key 未配置**（B1），无法执行连通性/鉴权验证。
4. **零真实请求**：本轮只证明「离线行为符合设计」，不证明 DeepSeek 可达、鉴权通过、JSON 模式可用、`usage` 字段存在。
5. **费用口径未含 Cache Hit / 谷时折扣**：按峰时 Cache Miss 的最坏值计算，实际通常更低，但若官方调价则需更新常量。
6. **`max_tokens` 被 Provider 忽略的风险**：预算检查假设输出 ≤1200；Provider 若违反，费用上界失效，需在首次真实调用后用 `usage` 复核。
7. **响应体上限为客户端级 1 MiB**，未针对探针单独收紧；超大响应会在解码前被截断并报错。
8. **超时测试依赖 60ms 客户端超时**，在极慢 CI 上可能抖动；本机连跑稳定（0.08s 级）。
9. **`-race` 未执行**（cgo 不可用），并发正确性只在 S3-A 的非 race 测试下验证。
10. **未做跨进程同时 Reserve 的探针级验证**：该能力已在 S3-A R6 两个独立进程测试中验证，探针仅复用同一计数器实现。

### 9.3 结论

- 探针代码与离线验证**满足 m04827 的实现与测试要求**（T1–T18 全 PASS，门禁全绿）。
- **真实调用仍为 NO-GO**，最小闭合条件是：① ~~授权扩展 `llm.Request` 以关闭 thinking~~（**已由 m04948 闭合**，见 §9.2 第 1 条状态）；② 配置真实 Key 并授权执行 3–5 次；③ 确认接受「字符估算输入上限」口径。

## 10. 安全与合规

- 未读取、未打印、未写入任何真实 API Key；测试使用 `test-key-value` / `primary-key-value` / `legacy-key-value` / `super-secret-key-value` 等假值，`TestProbeKeyNotLogged` 断言输出不含 Key。
- 探针日志只输出 callId/seq/状态/耗时/token 计数/错误类型/60 字内容预览，不含 Authorization、不含完整请求体。
- 未连接 MySQL/Redis；`TestProbeNoDatabaseOrRedisImports` 用 `go list -deps` 证明二进制依赖中不含数据库与业务包。
- 未写入真实计数器文件；所有测试在 `t.TempDir()` 的临时目录内完成。
- 未执行任何 Git 写操作；未修改既有生产代码与既有测试。

## 11. Git 与工作区（只读）

| 项目 | 值 |
| --- | --- |
| 分支 / HEAD | `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`（阶段内 0 提交） |
| 工作区 | 128 项 = 46 修改 + 82 未跟踪（新增 `backend/cmd/llmprobe/` 目录） |
| `git diff --check` | exit 0 |
| stash | 空 |

## 12. 运行方式（未执行，仅文档）

```powershell
# 在 backend/ 目录、由用户在本地终端设置 Key 后运行；本轮未执行
$env:AIH_AI_API_KEY = "<本地真实 Key>"
$env:AIH_AI_PROVIDER = "deepseek"
$env:AIH_AI_MODEL = "deepseek-flash"
go run ./cmd/llmprobe -confirm-real-request -counter .tmp/step5_s3_calls.jsonl
```

注意：thinking 项已由 m04948 闭合（探针固定发 `disabled`，实际请求体见 `docs/phase6-step5-s3b-thinking-fix-report.md`）；执行前仍需完成 §9.3 的 ②③——真实 Key 配置并获调用授权、确认输入估算口径。
