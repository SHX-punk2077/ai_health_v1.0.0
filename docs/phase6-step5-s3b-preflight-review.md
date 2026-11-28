# 第六阶段 Step 5 · S3-B 真实 DeepSeek 请求前置审查

> **状态：只读审查完成，结论 NO-GO（4 项阻塞未闭合）。**
> 本报告不授权任何真实模型请求；S3-B 通过与否都不等于 S3-C 已授权。
> 本轮没有创建探针代码、没有配置或读取 API Key 的值、没有发出真实 LLM 请求、没有连接数据库、没有执行 Git 写操作。

- 审查日期：2026-11-22（Asia/Shanghai）
- 依据：m04688《第六阶段 Step 5：S3-B 真实 DeepSeek 请求前置审查任务书》
- 前置状态：S3-A 计数器已接受（23 项测试，D1 已按方案 A 实施，31 项测试 + R6 全绿）；S3-B 未授权真实请求
- 审查方式：源码只读 + 官方文档抓取 + 环境变量存在性检查（只比对名称，不读值）

---

## 0 结论摘要

### 0.1 一句话结论

**配置加载、Key 安全边界、LLM Client 错误分类、计数器语义、官方价格五项可以给出源码/官方来源级证据；但「模型名与官方文档不一致」「Key 未配置」「预算未确认」「隐式重试未消除且探针未实现」四项无法闭合，因此 S3-B 判 NO-GO，S3-C 不得启动。**

### 0.2 阻塞项（4 项，任一未闭合即 NO-GO）

| 编号 | 阻塞项 | 证据 | 解除条件 |
| --- | --- | --- | --- |
| B1 | API Key 未配置 | 9 个相关环境变量在 process/user/machine 三个作用域全部为 False（§2.3）；进程内 `AIH_*` 变量 0 个 | 用户在自己的本地终端设置 `AIH_AI_API_KEY`（只检查存在性，不读值），并由用户确认「已配置」 |
| B2 | 模型名与官方文档不一致 | 任务书要求 `deepseek-chat`；官方 Chat API 文档（2026-11-22）写明 model「Use `deepseek-flash` or `deepseek-v4-pro`」，定价页同（§2.1） | 用户二选一：确认 `deepseek-chat` 仍是受支持的兼容别名（需一次真实请求才能验证，且该请求本身要授权）；或把授权模型改为 `deepseek-flash` 并同步验收判据 |
| B3 | 费用预算未获用户确认 | 官方单价已核实（§8.1），但任务书要求「用户给出最大可接受费用」；当前无任何预算数值 | 用户给出首轮硬上限与累计上限（建议见 §8.4），并确认计价档位（峰/谷、缓存命中假设） |
| B4 | 隐式重试未消除 + 探针未实现 | 默认 `http.Client{}` 走 `http.DefaultTransport`，Go 1.27 会启用 HTTP/2；HTTP/2 传输层在 GOAWAY、REFUSED_STREAM、连接不可用时最多重试 7 次并重放 body（§6）。同时 `backend/cmd/llmprobe/main.go` 不存在，Reserve→Generate→Complete 只是设计 | 探针显式禁用 HTTP/2 与代理，或证明重试不会导致重复请求；探针实现并通过 T4–T16 干跑（需单独授权写代码） |

### 0.3 次级风险（不单独构成 NO-GO，但影响 S3-C 判据）

| 编号 | 风险 | 说明 |
| --- | --- | --- |
| R1 | thinking 默认开启 | 官方文档：`thinking` 与 `reasoning_effort` 都省略时 thinking 启用；现有 Client 不传这两个字段。`max_tokens=1200` 是否被推理 token 消耗未验证，JSON 探针可能因预算被推理吃掉而返回空/截断 |
| R2 | Base URL 预置带 `/v1` | 仓库预设 `https://api.deepseek.com/v1`（config.go:115），官方示例为 `https://api.deepseek.com`。`/v1` 是否仍兼容未验证；可用 `AIH_AI_BASE_URL` 覆盖，无需改代码 |
| R3 | temperature=0.3 在 thinking 模式无效 | 官方文档：「Has no effect in thinking mode」。配置值确实被发送（openai.go:107-112），但不能据此宣称输出确定性 |
| R4 | `config.Load` 依赖 JWT/MySQL 字段 | `Validate` 要求 `jwt.secret` ≥32 字节且 `mysql.dsn` 非空（config.go:410-416），探针若不新增加载函数就必须提供 dummy 值（不建立连接） |
| R5 | usage 不保留缓存命中明细 | Client 只解析 `prompt_tokens/completion_tokens/total_tokens`；官方还有 `prompt_cache_hit_tokens/prompt_cache_miss_tokens`。费用只能按「全部 cache miss」算上界 |
| R6 | provider 默认 `mock` | `configs/config.yaml:38` 是 `provider: "mock"`。若探针忘记 `AIH_AI_PROVIDER=deepseek`，会拿到 Mock 的假成功。探针必须显式断言 provider/model/base_url，否则 fail-closed |
| R7 | 代理可能改变出网路径 | 默认 Transport 使用 `ProxyFromEnvironment`；若本机设置了 HTTPS_PROXY，请求会经代理，重试语义不可控。建议探针 `Proxy: nil` |
| R8 | 429/5xx 在探针层须显式禁止重试 | Client 的 `IsRetryable` 会把这些判为可重试（llm.go），但探针只能调用一次 `Generate`，不得调用 `IsRetryable` 后再发 |

### 0.4 已确认可用的结论（详见对应章节）

- Key 加载顺序为「已注入值 → `ai.api_key_env`（默认 `AIH_AI_API_KEY`）→ 旧名 `AIH_LLM_API_KEY`（弃用告警）」，三者都没有时真实 Provider 在启动期 fail-closed（§2.3）。
- Key 只出现在 `Authorization` 请求头，Client 不引入任何日志包；错误摘要会截断 200 rune 并把 `sk-` 前缀打码（openai.go:141、211-242）。
- 请求前可用 `Reserve` 落盘并 fsync；额度以 reserved 行数计，result 行永不释放额度（§4）。
- 官方价格与计费单位已核实，可算最坏费用上界（§8）。
- T1–T16 的测试方案可落地，且其中 9 项已有既有测试覆盖（§10）。

---

## 1 审查基线与 Git 状态

| 项目 | 值 | 说明 |
| --- | --- | --- |
| 分支 | `main` | 只读 |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4` | 自 `a2658013…` 起的提交均为 task-ledger 记账，阶段内代码提交 0 个（沿用 Step 3B/3C 已核对结论） |
| `git stash list` | 0 行 | 无暂存 |
| `git status --porcelain` | 126 项 = 46 修改 + 80 未跟踪 | 本报告落盘后 127 项（+1 未跟踪） |
| `git status --porcelain -uall` | 216 个文件 | 未跟踪目录按文件展开 |
| `git diff --check` | exit 0 | 无行尾空白/冲突标记 |
| Go | `go1.27.4 windows/amd64`（GOROOT=D:\go） | 用于读取标准库重试实现 |
| 本轮写入 | 新增 `docs/phase6-step5-s3b-preflight-review.md`；更新 `docs/README.md` 索引 1 行 | 仅文档 |
| 本轮未做 | 无代码/配置/DB/Migration/Seed 变更；无真实请求；无 Key 读取；无 Git 写 | — |

> 说明：工作区数字与 S3-A2 收尾时一致（126 = 46 + 80）；本报告与索引行是唯一增量。

---

## 2 DeepSeek 配置审查

### 2.1 官方文档核对（2026-11-22 抓取）

| 项目 | 官方值 | 来源 |
| --- | --- | --- |
| Base URL（OpenAI 格式） | `https://api.deepseek.com` | <https://api-docs.deepseek.com/>（Your First API Call） |
| 可用模型 | `deepseek-flash`、`deepseek-v4-pro` | 同上；<https://api-docs.deepseek.com/quick_start/pricing> |
| 模型版本 | Flash = `DeepSeek-V4.1-Flash-1017`；Pro = `DeepSeek-V4-Pro-0813` | 定价页 |
| 上下文 / 最大输出 | 1M / 384K | 定价页 |
| `max_tokens` | 1 ~ 393216；未设置时非 thinking 默认 8K、thinking 默认 64K（`reasoning_effort=max` 时 128K） | <https://api-docs.deepseek.com/api/create-chat-completion> |
| `thinking` | 省略且 `reasoning_effort` 也省略 → **thinking 启用**；显式 `{"type":"disabled"}` 才关闭 | 同上 |
| `temperature` | 0~2，默认 1；**thinking 模式无效** | 同上 |
| `response_format` | `{"type":"json_object"}` 保证合法 JSON；需 prompt 含 `json`；非法 JSON 会被替换为空格（content 可能为空而 `finish_reason=stop`）；`finish_reason="length"` 会截断 | 同上；<https://api-docs.deepseek.com/guides/json_mode> |
| 错误码 | 400/401/402/408/413/422/429/500/503/504 | <https://api-docs.deepseek.com/quick_start/error_codes> |
| Token 估算比率 | 1 英文字符 ≈ 0.3 token；1 中文字符 ≈ 0.6 token；以 `usage` 为准 | <https://api-docs.deepseek.com/quick_start/token_usage> |
| 计价 | 每 1M token，USD；峰谷两档（见 §8） | 定价页 |

**判定：官方文档已把「可用模型」收敛为 `deepseek-flash` / `deepseek-v4-pro`，任务书指定的 `deepseek-chat` 未出现在模型列表、URL 示例或错误码说明中。** 只读审查无法证明 `deepseek-chat` 仍是兼容别名；把它当作默认值直接发请求，存在 400（Invalid Format / Model Not Exist 类）风险，且会消耗一次额度。→ 阻塞 B2。

### 2.2 配置项核对表

| 配置项 | 期望/要求 | 仓库实际（文件:行） | 判定 |
| --- | --- | --- | --- |
| Provider | `deepseek` | `configs/config.yaml:38` 为 `mock`；可用 `AIH_AI_PROVIDER` 覆盖（config.go:380） | **未通过（默认值）**：不设环境变量会走 Mock |
| Model | `deepseek-chat`（任务书） | `config.yaml:42` 为空 → 预置 `deepseek-chat`（config.go:115、201-203） | **未通过（与官方文档冲突）** |
| API Key 主变量 | `AIH_AI_API_KEY` | `config.go:57`、204-206；`config.yaml:41` | 通过 |
| API Key 兼容变量 | `AIH_LLM_API_KEY` + 弃用告警 | `config.go:59`、148-153；`cmd/api/main.go:42-45` | 通过 |
| Base URL | 官方 `https://api.deepseek.com` | 预置 `https://api.deepseek.com/v1`（config.go:115）；可用 `AIH_AI_BASE_URL` 覆盖（:379） | **未通过/待确认**：`/v1` 兼容性未验证 |
| Timeout | 有明确上限，覆盖连接+读取 | 30s（`config.yaml:43`），上限 120s（config.go:207-212）；每次请求 `context.WithTimeout`（openai.go:124-132） | 通过 |
| MaxTokens | ≤1200 | 1200（`config.yaml:44`；config.go:213-218） | 通过 |
| Temperature | 保持 0.3 | 0.3（`config.go:350`；`config.yaml:45`），随请求发送（openai.go:107-112） | 通过（传递）；上游 thinking 下无效 |
| MaxRetries | 方案设 0 | `config.yaml:51` 为 1（默认 1，config.go:351）；探针不读取该字段 | **部分**：需方案层声明「探针无重试循环」 |
| Rerank | false | `config.yaml:60`；config.go:301-304 | 通过（探针不涉及） |
| 数据库依赖 | 不需要 | `config.Load` 只解析（config.go:342-407）；但 `Validate` 要求 `mysql.dsn` 非空（:414-416） | **部分**：需 dummy 值，不建连接 |
| Python RAG Sidecar | 不需要 | 探针设计只 import `config`/`llm`/`callcounter`（§9.1） | 通过（设计） |
| AI 总开关 | 启用 | `config.yaml:31`；`EnabledValue()` config.go:124-129 | 通过 |
| thinking | 未要求 | Client 不发送，官方默认启用 | **未通过（风险）** |

### 2.3 API Key 加载与存在性

加载顺序（config.go）：

1. `Load` 先把 YAML 中的 `ai.api_key` 读入内存，并记录 `yamlKeySet`（:363）。
2. 环境变量 `AIH_AI_API_KEY` 非空 → 覆盖并记 `APIKeySource="env:AIH_AI_API_KEY"`（:375-378）。
3. `AIH_AI_PROVIDER / AIH_AI_MODEL / AIH_AI_BASE_URL` 覆盖（:379-381）。
4. `Validate → ApplyDefaults`：`api_key_env` 为空时补 `AIH_AI_API_KEY`（:204-206）。
5. `resolveAPIKey`：已注入值保留（记 config）；否则按 `api_key_env` 读；再否则读旧名并记 `legacy:`（:133-154）。
6. `CheckStartupKey`：AI 启用且 provider≠mock 且无 key → 返回错误；`AIH_AI_ALLOW_NO_KEY` 仅由 `cmd/api/main.go:53` 传入，只豁免启动检查（:180-185）。

当前机器存在性检查（只输出布尔，不读取值）：

| 变量 | process | user | machine |
| --- | --- | --- | --- |
| `AIH_AI_API_KEY` | False | False | False |
| `AIH_LLM_API_KEY` | False | False | False |
| `AIH_AI_PROVIDER` | False | False | False |
| `AIH_AI_MODEL` | False | False | False |
| `AIH_AI_BASE_URL` | False | False | False |
| `AIH_AI_ENABLED` | False | False | False |
| `AIH_AI_ALLOW_NO_KEY` | False | False | False |
| `AIH_MYSQL_DSN` | False | False | False |
| `AIH_JWT_SECRET` | False | False | False |

进程内 `AIH_*` 变量名数量：0。

**结论：** 当前环境不存在任何 Key，探针预检会在发出请求前 fail-closed；这与「Key 安全边界」一致，但意味着 S3-C 现在不可执行（B1）。本轮没有读取、打印、复制或哈希任何 Key 值；也没有检查 `.env` 文件内容（S1 阶段该路径曾被安全策略拦截，本轮不重试、不绕行）。

### 2.4 配置风险表

| 风险 | 触发条件 | 影响 | 缓解 | 状态 |
| --- | --- | --- | --- | --- |
| `base_url` 被意外覆盖 | 环境里存在 `AIH_AI_BASE_URL` | Key 可能被发到非官方端点 | 探针断言 base_url 等于授权值；只读记录来源 | 设计可解，未实现 |
| Provider/Model 不一致 | 忘记设 `AIH_AI_PROVIDER`，配置默认 mock | 假成功、证据无效 | 探针断言 provider=deepseek、model 在授权集合 | 设计可解，未实现 |
| YAML 内写 Key | `ai.api_key` 非空 | Key 进入版本库 | 启动告警（main.go:47-50）；探针拒绝 `APIKeySource=="config"` | 设计可解 |
| 超时未覆盖读取 | 只设 dial timeout | 响应读取挂死 | 现有 per-request `context.WithTimeout` 覆盖整个 Do + body 读取（openai.go:131、150） | 通过 |
| `max_tokens` 未真正传递 | 忘传 `MaxTokens` | 输出不受 1200 限制 | 探针显式传 `cfg.AI.MaxTokens` 并断言 =1200；§7.2 | 设计可解 |
| 402 被当普通 4xx | 余额不足 | 记录不明确 | 探针记录 `httpStatus=402`、`errorKind=bad_response`，不重试 | 设计可解 |
| 429/5xx 隐式重试 | 传输层/上层 | 重复计费、额度错乱 | §6 禁用 HTTP/2、单次调用、不调用 `IsRetryable` | **未通过** |
| 日志泄漏请求体/头 | 未来加日志 | Key 泄漏 | 当前 Client 无日志；探针输出白名单 | 通过（当前代码） |

### 2.5 配置审查判定

- 通过：9 项（Key 主/兼容变量、Timeout、MaxTokens、Temperature 传递、Rerank、Enabled、Key 不入日志、官方价格可得）。
- 未通过：4 项（Provider 默认 mock、Model 与官方文档不一致、Base URL 预置 `/v1`、thinking 默认启用）。
- 证据不足：1 项（`deepseek-chat` 是否仍被服务端接受；只能靠真实请求验证）。

---

## 3 LLM Client 调用链路

### 3.1 链路

```text
llmprobe（拟）
  └─ config.Load(configs/config.yaml)             # 只解析，不连 DB
       └─ llm.FromConfig(&cfg.AI)                 # provider=deepseek → OpenAICompatible
            └─ OpenAICompatible.Generate(ctx, req) # openai.go:89
                 ├─ 校验 apiKey/baseURL/model/messages        :93-105
                 ├─ 组装 payload（stream=false、temperature） :107-118
                 ├─ context.WithTimeout（30s）               :124-132
                 ├─ POST {base_url}/chat/completions        :134-144
                 ├─ Authorization: Bearer <key>（仅 header） :141
                 ├─ 响应体上限 1 MiB                        :17、150
                 ├─ 非 2xx → classifyStatus                 :155-157、214
                 └─ 解析 choices/usage                       :159-201
```

### 3.2 关键事实

| 项目 | 证据 | 结论 |
| --- | --- | --- |
| 应用层重试 | `Generate` 内 `httpClient.Do` 只调用一次（openai.go:144），函数内无循环 | 无应用层重试 |
| 请求字段 | `model/messages/stream=false/temperature`；`max_tokens` 仅当 >0；`response_format` 仅当 `JSONMode`（openai.go:107-118） | 无 `thinking`、无 `reasoning_effort`、无 `top_p` |
| 鉴权 | `Authorization` 只在 header 设置（:141） | 不进 URL/body/日志 |
| 日志 | openai.go 未 import 任何 logger；错误只含 `Kind/StatusCode/Message` | 当前无请求/响应体日志 |
| 错误摘要 | 截断 200 rune、`sk-` 前缀打码（:211、220） | 降低泄漏面；非 `sk-` 格式的密钥不会被该正则识别 |
| 错误分类 | 401/403→auth；429→rate_limited；≥500→upstream；400/402/408/413/422→bad_response；空 content→empty_response（:214-242） | 402 不会被误判为可重试 |
| 响应大小 | `io.LimitReader(resp.Body, 1<<20)`（:17、150） | 防内存打满 |
| usage | 只解析 `prompt_tokens/completion_tokens/total_tokens`，缺失则三个指针为 nil（:186-201） | 无 cache 命中明细 |
| 传输层客户端 | `NewOpenAICompatible` 在未注入时用 `&http.Client{}`（:48-53） | 默认 Transport、默认代理、默认 HTTP/2 |

### 3.3 与任务要求的三处差距

1. **thinking 不可关闭**：任务要求「Temperature 保持 0.3」「MaxTokens ≤1200」，但官方文档说明 thinking 省略即启用、thinking 模式下 temperature 无效。现有 Client 无法表达 `{"thinking":{"type":"disabled"}}`。
2. **model 名称不可验证**：Client 原样发送配置值；若发 `deepseek-chat` 被拒，错误会以 400/bad_response 返回并消耗额度。
3. **base_url 语义**：Client 只做 `TrimRight("/")` 后拼 `/chat/completions`（:60、134）。预置 `/v1` 会得到 `https://api.deepseek.com/v1/chat/completions`；官方示例为不带 `/v1`。

---

## 4 计数器调用集成审查

### 4.1 计数器现有能力（已接受实现）

| 能力 | API / 位置 | 语义 |
| --- | --- | --- |
| 打开并自检 | `Open` counter.go:150；`snapshot` :386 | 缺失水位但有记录 → `ErrWatermarkMissing`（:409-412）；水位回退 → `ErrRollback`（:414-417）；文件更大 → 前滚（:418-423） |
| 预登记 | `Reserve` :232 | 锁内读快照 → 额度检查（:250-252）→ seq=maxSeq+1 → 追加 reserved（:267）→ 写水位（:271，失败忽略）→ 返回凭据 |
| 追加落盘 | `appendRecord` :544 | 单次 `Write` 整行+换行（:555）、长度校验（:559）、`f.Sync`（:562） |
| 记录结果 | `Complete` :283 | 校验 reserved 存在（:302-305）、seq 匹配（:306-308）、无重复结果（:309-311）→ 追加 result（:312-327） |
| 额度口径 | `snapshot` :397-404 | `used = reserved 行数`；result 不释放 |
| 并发 | `lock` :624 | `O_CREATE` + `O_EXCL` 锁文件，默认等待 2s |
| 人工恢复 | `AcceptRestore` :332 | 只在人工确认后重建水位；不提供「释放额度」API |

### 4.2 目标时序与不变量

```text
启动
  → 预检（provider/model/base_url/key 来源/max_tokens/timeout/预算）
  → Open(counter, limit=200) 并核对 Used/Remaining
  → Reserve(model, provider)           # 失败：退出，绝不发请求
  → 仅当 Reserve 返回 nil error 才调用 Generate（且只调用一次）
  → Complete(reservation, result)      # 失败：停止，不重发，额度保留
  → 输出脱敏统计
```

四条不变量：

1. **Reserve 成功返回之前，不得有任何网络调用**（计数器行已落盘并 fsync）。
2. **额度 = reserved 行数**；失败、超时、unknown、result 写失败都不释放。
3. **同一 callId 只能有一条 result**；不得用重试伪造第二条。
4. **任何计数异常（锁、损坏、水位、半行）= fail-closed 停止**，不自动修复。

### 4.3 Reserve 审查

| 要求 | 证据 | 判定 |
| --- | --- | --- |
| 在真实请求之前执行 | Reserve 只写本地文件（counter.go:232-280），无网络调用 | 计数器侧通过；探针未实现 |
| 只有成功才允许调用 | 设计约束（§9.4）；探针不存在 | 未验证 |
| 失败不得发请求 | 设计：`Reserve` 返回 error 即退出码非 0 | 未验证 |
| 额度满立即停止 | `ErrQuotaExceeded`（:250-252），早于 append | 计数器侧通过（T5） |
| 不得绕过计数器 | 需代码审查：探针只允许一条路径 | 未实现 |
| 并发不超上限 | 锁 + 快照（:240-252）；31 项测试含跨进程 | 计数器侧通过 |
| 每次预约都计额度 | `used++` 仅按 reserved（:397-404） | 通过 |
| 计数失败不影响已写额度 | append 失败无行；append 成功但水位失败 → 额度更保守（:270-271 注释） | 通过 |

### 4.4 Complete 审查

| 请求结果 | 记录方式 | 依据 |
| --- | --- | --- |
| HTTP 2xx 且 content 可解析 | `status=success`、`httpStatus=200`、usage、`parseOk=true` | counter.go:312-327 |
| HTTP 4xx（400/401/402/422） | `failed` + `httpStatus` + `errorKind=auth/bad_response` | llm.go Error；openai.go:214-236 |
| HTTP 429 | `failed` + `errorKind=rate_limited` | 同上 |
| HTTP 5xx | `failed` + `errorKind=upstream` | 同上 |
| 连接失败 | `failed` + `errorKind=upstream` | openai.go:146、classifyTransportError |
| 超时 | `failed` + `errorKind=timeout` | openai.go:124-132、classifyTransportError |
| 主动取消 | `failed` + `errorKind=canceled` | 同上 |
| 响应非 JSON/缺 choices/空 content | `failed` + `errorKind=bad_response/empty_response` | openai.go:159-201 |
| 进程在请求中被杀 | 只有 reserved 行 | 合法残留；额度已占 |

**Complete 失败契约（必须写进探针）：**

1. 不重发同一请求；不自动重新 Reserve。
2. reserved 记录保留（额度不回退）。
3. 输出明确的本地错误（含 callId、seq），退出码非 0。
4. 后续请求一律停止。
5. 该次标记为「结果未能确认」，等待人工核查；下次启动 `Used` 仍包含它。
6. 不得用 `AcceptRestore` 或删除文件来「释放」它。

### 4.5 四种状态必须区分

| 状态 | 已知信息 | 允许的表述 |
| --- | --- | --- |
| 请求失败，Complete 成功 | 有 result 行 + errorKind | 「请求失败，已记账」 |
| 请求成功，Complete 失败 | 有 reserved，无 result；本地知道调用返回过 | 「请求可能已成功，结果未记录」 |
| 请求是否发出无法确定 | 有 reserved，进程在 Do 前后崩溃 | 「不确定，禁止重发，需人工核查」 |
| 进程崩溃只剩 reserved | 有 reserved，无 result | 「额度已消费，结果未知」 |

不得把这四种统一写成「请求失败」。

### 4.6 集成缺口（当前状态）

1. `backend/cmd/llmprobe/main.go` **不存在**（已核对），Reserve/Complete 集成 0 行代码。
2. 计数器额度上限 200、单轮 5 次、预算检查均未接线（无调用方）。
3. Generate 结果 → `callcounter.Result` 的映射未实现。
4. 探针的输出白名单、退出码、预检清单均未实现。
5. 计数器真实文件 `.tmp/step5_s3_calls.jsonl/.watermark/.lock` 均不存在（干净起点）。

### 4.7 结论

计数器本身满足 S3-B 对「先记账、后请求」「失败不释放额度」「并发不超限」的要求（源码 + 31 项测试）；但**集成层为零**，只能判「设计满足、未验证」。

---

## 5 失败与崩溃处理矩阵

| 场景 | 预期处理 | 依据 | 当前可验证性 |
| --- | --- | --- | --- |
| Reserve 失败（锁被占） | 不发请求，退出 | counter.go:240-244；T4 | 计数器侧有测试 |
| Reserve 失败（额度满） | 不发请求，退出 | :250-252；T5 | 有测试 |
| Reserve 成功后进程退出 | 额度继续占用 | :267；T10 | 有测试（SIGKILL/Exit） |
| 请求超时 | 记 failed/timeout，额度不释放，不重试 | openai.go:124-132；T8 | 需探针 + fake server |
| 请求成功但进程退出 | 保留 reserved，禁止盲目重发 | :267；T10 | 有测试 |
| Complete 失败 | 停止后续请求，不重发，输出本地错误 | §4.4；T9 | 需探针 + 文件只读注入 |
| `.lock` 遗留 | 停止，人工核查，不自动删 | counter.go:624；T4 | 有测试 |
| JSONL 损坏/半行 | fail-closed | :428-492；T11 | 有测试 |
| 水位回退/缺失 | fail-closed | :409-417；T12 | 有测试 |
| 达到调用上限 | 不允许继续 | :250；T5 | 有测试 |
| 429 限流 | 记 failed/rate_limited；停止或人工决定，不自动重试 | 官方错误码；R8 | 需探针策略 |
| 402 余额不足 | 记 failed；停止并提示充值 | 官方错误码 | 需探针策略 |
| HTTP 200 但 content 为空 | 记 failed/empty_response；不重试 | openai.go:180-184；JSON 文档 | 需真实响应（S3-C） |
| 响应 `finish_reason=length` | 记 failed 或 success-with-truncation？→ 规则：JSON 探针判 failed；文本探针记录并标注 | 官方文档 | 需真实响应 |

---

## 6 隐式重试审查（本轮最重要的技术发现）

### 6.1 应用层

- `OpenAICompatible.Generate` 只调用一次 `Do`（openai.go:144），无循环、无退避。
- 但业务路径 `AIService.generate` 有 `attempt <= MaxRetries` 循环（ai_service.go:377-405），并在 400 时额外降级一次（:391-399）。探针必须**不经过** AIService，且不得复制该循环。
- `configs/config.yaml:51` 的 `max_retries: 1` 只影响 AIService；探针若不读取该字段，方案层可视为 0。但为满足任务书「MaxRetries 明确设为 0」，建议 S3-C 授权把该值临时改 0（或在探针里显式断言不使用）。

### 6.2 HTTP/1.1 传输层（net/http）

- `Request.isReplayable`：只有 GET/HEAD/OPTIONS/TRACE，或带 `Idempotency-Key` 的请求才算可重放（D:\go\src\net\http\request.go:1561-1575）。我们的 POST 不满足。
- `persistConn.shouldRetryRequest`（transport.go:844-889）：
  - 未复用的新连接 → 不重试（:858-867）；
  - `nothingWrittenError` → 只要 `GetBody != nil` 就允许重试（:868-872）。`http.NewRequestWithContext(..., bytes.NewReader(body))` 会自动设置 `GetBody`，因此**这一条会命中**——但语义是「一个字节都没写出去」，不会造成服务端重复处理；
  - 其余情况要求 `isReplayable`（:873-876），POST 被拒。
- 结论：HTTP/1.1 下最多发生「未写出任何字节」的安全重试，不构成重复请求。

### 6.3 HTTP/2 传输层（Go 1.27 默认启用）

- `http.DefaultTransport` 的 `ForceAttemptHTTP2` 为 true；`&http.Client{}` 使用它。
- `internal/http2/transport.go:416-440`：`RoundTrip` 在 `retry <= 6` 时循环重试，第一次立即重试，之后指数退避（1s、2s、4s…）。
- `shouldRetryRequest`（:506-544）：`errClientConnUnusable`、`errClientConnGotGoAway`、`StreamError{Code: REFUSED_STREAM}` 都可重试；若 `req.GetBody != nil` 会重新读取 body 再发（:515-525）。
- **风险点**：GOAWAY 表示服务端要关闭连接，但并未保证「该流未被处理」。若服务端已处理请求、响应在 GOAWAY 中丢失，客户端重放会**重复调用并重复计费**。这一点无法从文档证明服务端幂等。
- 另外 `http2isNoCachedConnError` 直接返回 true（transport.go:845-853），属于「连接未建立」的安全重试。

### 6.4 代理层

- 默认 Transport 使用 `ProxyFromEnvironment`；HTTPS_PROXY/HTTP_PROXY 存在时请求经代理，代理可能自行重试，客户端无法控制。

### 6.5 结论与消除方案

| 措施 | 作用 | 验证 |
| --- | --- | --- |
| 探针自建 `http.Transport`：`Proxy: nil` | 消除代理重试与路径不确定 | 代码审查 + 环境变量注入测试 |
| `ForceAttemptHTTP2: false` 且 `TLSNextProto: map[string]func(...){}`（空表） | 禁用 HTTP/2，只走 HTTP/1.1 | T14 干跑（fake server）+ 抓包/连接日志 |
| 只调用一次 `Generate`，不调用 `IsRetryable` | 消除应用层重试 | 代码审查 |
| 不设置 `Idempotency-Key` | 避免 POST 被判定可重放 | 代码审查 |
| 记录 `http.Request.RemoteAddr` 不可行 → 记录本地计数 | 证明一次 Reserve 对应一次 Do | T14 计数 fake server |

**判定：当前默认客户端配置下，「隐式重试已排除」不成立 → 阻塞 B4。** 即使禁用 HTTP/2，仍需在 S3-C 用 fake server 证明「一次 Reserve 只产生一次请求」。

---

## 7 输入/输出 Token 限制审查

### 7.1 输入

- 目标 ≤300 token/次；**没有本地 tokenizer**，只能用官方比率估算：中文 0.6 token/字符、英文 0.3 token/字符（官方 Token Usage 页）。
- S3 计划 §3.1 采用「中文 1 字符≈1 token」的保守口径；按此口径 300 token ≈ 300 汉字，仍可覆盖固定 prompt。
- 三条固定 prompt 的字符数与估算：

| 探针 | prompt（固定） | 字符数（约） | 估算 token（中文 0.6/字 + 英文 0.3/字） | 备注 |
| --- | --- | --- | --- | --- |
| S3-1 | `请只回复两个字：可用` | 10 | ≈6 | 无个人数据 |
| S3-2 | `请只输出一个 json 对象，形如 {"answer":"ok","citations":[]}，不要输出任何其他文字。` | 48 | ≈30 | **必须含小写 `json`**；建议同时给示例 |
| S3-3 | `高血压患者每天吃盐多少合适？请用两句话回答。` | 24 | ≈15 | 通用科普，不含个人信息 |

> 说明：S3 计划原文的 S3-2 prompt 使用大写 `JSON`。官方文档只要求「Include the word "json"」，大小写敏感性未说明；为降低 400 风险，S3-C 应在探针 prompt 中显式包含小写 `json`。这属于探针 prompt，不是业务 Prompt，但仍需授权。

- 三条合计输入估算 <60 token，远低于 300；即使实际 usage 偏差 5 倍也不触顶。
- 字符数 ≠ token 数；探针必须在报告中同时写「估算方法」与「实际 usage.prompt_tokens」。

### 7.2 输出

- 传递链：`cfg.AI.MaxTokens=1200` → 探针 `llm.Request.MaxTokens=1200` → payload `max_tokens`（openai.go:113-115）。若探针忘记赋值，Client 不会补默认值（只有 >0 才发），因此**探针必须显式传 1200 并在预检断言**。
- 官方限制 1~393216，1200 合法。
- 校验：`usage.completion_tokens` 存在 → 记录并断言 ≤1200；缺失 → `usageVerified=false`，结论写「无法核实」。
- **thinking 风险**：官方文档说 `max_tokens` 是「maximum number of tokens that can be generated in the chat completion」；是否包含 reasoning token 未明确。若包含，thinking 可能吃掉全部 1200，导致 content 为空/截断；若不包含，输出费用上界失效。两种情况下都必须靠第一次真实响应的 `usage` 与 `finish_reason` 判定，当前**未验证**。
- `finish_reason="length"` → content 可能被截断（官方文档明示），JSON 探针应判 failed，不得重试。
- 响应体读取上限 1 MiB（openai.go:17、150），异常大响应不会打满内存。

### 7.3 结论

参数传递路径可证；「实际输出 ≤1200」只能由真实响应 `usage` 证实，当前未验证。thinking 是否计入 `max_tokens` 是 S3-C 的第一项观测目标。

---

## 8 官方价格与费用预算

### 8.1 价格快照

来源：<https://api-docs.deepseek.com/quick_start/pricing>（2026-11-22 抓取；页面标题 Models & Pricing）
币种：USD；单位：每 1M token。
峰时：01:00–04:00、06:00–10:00 UTC，周一至周五，排除中国法定节假日；其余为谷时（谷时价格 = 峰时一半）。

| 模型 | 输入 cache hit（峰/谷） | 输入 cache miss（峰/谷） | 输出（峰/谷） |
| --- | --- | --- | --- |
| `deepseek-flash` | $0.006 / $0.003 | $0.30 / $0.15 | $1.20 / $0.60 |
| `deepseek-v4-pro` | $0.044 / $0.022 | $1.32 / $0.66 | $3.96 / $1.98 |

> `deepseek-chat` 未出现在定价页；若它被服务端接受，按哪个价格档计费**无法从文档确认** → 这也是 B2 的一部分。

### 8.2 计费口径与不确定项

- 官方：`prompt_tokens = prompt_cache_hit_tokens + prompt_cache_miss_tokens`；费用 = hit×P_hit + miss×P_miss + completion×P_out。
- 我们的 Client 不保留 hit/miss（§3.2），因此只能按「全部 cache miss」算上界（保守）。
- `completion_tokens` 是否包含 reasoning token 未确认；若包含，输出费用仍受 `max_tokens` 约束；若不包含，则 1200 不是费用硬上限。

### 8.3 最坏费用（按峰时、全 cache miss、USD）

| 场景 | 输入 token | 输出 token | 计算 | 费用 |
| --- | --- | --- | --- | --- |
| 首轮 3 次（输入 300） | 900 | 3,600 | 0.0009×0.30 + 0.0036×1.20 | **$0.00459** |
| 首轮 5 次（输入 300） | 1,500 | 6,000 | 0.0015×0.30 + 0.006×1.20 | **$0.00765** |
| 首轮 5 次（输入按 4000 汉字≈2400 token 上界） | 12,000 | 6,000 | 0.012×0.30 + 0.006×1.20 | **$0.01080** |
| 累计 200 次（输入 300） | 60,000 | 240,000 | 0.06×0.30 + 0.24×1.20 | **$0.306** |
| 累计 200 次（输入 2400） | 480,000 | 240,000 | 0.48×0.30 + 0.24×1.20 | **$0.432** |
| 参考：200 次用 `deepseek-v4-pro`（输入 300） | 60,000 | 240,000 | 0.06×1.32 + 0.24×3.96 | **$1.0296** |

> 折人民币仅作量级参考（按 1 USD≈7.2 CNY，汇率非官方报价）：$0.00765≈¥0.055；$0.306≈¥2.20；$0.432≈¥3.11；$1.03≈¥7.41。
> 谷时价格为峰时一半：200 次（输入 300）约 **$0.153**。

### 8.4 预算建议（待用户确认，不代替用户决策）

- 首轮硬上限：**$0.02**（覆盖 5 次、输入 2400 token 的最坏值 $0.0108，约 1.85× 余量）。
- 累计上限：**$0.50**（覆盖 200 次、输入 2400 的最坏值 $0.432，约 1.16× 余量）；若用户选择 `deepseek-v4-pro`，需提高到 **$1.60**。
- 停止阈值：达到上限的 80%（首轮 $0.016、累计 $0.40）即停止并人工确认，不自动继续。
- 计价假设必须写进授权记录：峰/谷、cache miss、thinking 是否计入。任一假设变化都要重算。
- 预算是「估算上界」而非「账单硬上限」：Token 上限 ≠ 费用上限（缓存、档位、thinking 都可能改变实际值）。

### 8.5 结论

价格来源可信、单价已记录；但**用户尚未给出预算数值**，按任务书「预算无法确认 → NO-GO」，B3 成立。

---

## 9 llmprobe 独立程序设计（本轮不创建文件）

### 9.1 依赖边界

允许 import：标准库 + `ai_health/internal/config` + `ai_health/internal/ai/llm` + `ai_health/internal/ai/callcounter`。
禁止 import：`bootstrap`、`repository`、`service`、`handler`、`router`、GORM、Redis、RAG client、http server。

静态验证命令（S3-C 执行）：

```text
cd backend
go list -deps ./cmd/llmprobe | findstr /I "gorm redis gin bootstrap repository service handler router"
# 期望：无输出
```

### 9.2 启动预检（全部 fail-closed，任一不满足即退出，不发请求）

| # | 检查 | 期望 | 失败行为 |
| --- | --- | --- | --- |
| 1 | `cfg.AI.EnabledValue()` | true | 退出码 2 |
| 2 | `cfg.AI.Provider` | `deepseek`（拒绝 mock） | 退出码 2 |
| 3 | `cfg.AI.Model` | 授权模型（当前未定，见 B2） | 退出码 2 |
| 4 | `cfg.AI.BaseURL` | 授权值（建议 `https://api.deepseek.com`） | 退出码 2 |
| 5 | `cfg.AI.KeyState()` | 「已配置」 | 退出码 2 |
| 6 | `cfg.AI.APIKeySource` | `env:AIH_AI_API_KEY` 或 `legacy:AIH_LLM_API_KEY`；拒绝 `config` | 退出码 2 |
| 7 | `cfg.AI.MaxTokens` | 1200 | 退出码 2 |
| 8 | `cfg.AI.Timeout` | >0 且 ≤30s | 退出码 2 |
| 9 | 计数器文件/水位/锁 | 不存在，或存在且 `Open` 成功 | 退出码 3 |
| 10 | `Used() < limit(200)` 且本轮剩余 ≥1 | 是 | 退出码 3 |
| 11 | 本轮 `-max-calls` | 1~5 | 退出码 2 |
| 12 | 预算参数 | 已给且最坏费用 ≤ 预算 | 退出码 6 |

> 注意：预检第 5 条只输出「已配置/未配置」，不得输出 Key、长度、前缀、哈希。第 6 条只输出来源标签。

### 9.3 配置加载方案（存在设计缺口）

问题：`config.Load` 的 `Validate` 强制要求 `jwt.secret`（≥32 字节）与 `mysql.dsn` 非空（config.go:410-416），而探针不需要这两个值。

| 方案 | 做法 | 优点 | 缺点 | 需授权 |
| --- | --- | --- | --- | --- |
| A1 | 复用 `configs/config.yaml`，运行时注入 dummy `AIH_MYSQL_DSN`/`AIH_JWT_SECRET` | 零新增文件 | 命令行需带两个假值；易被误解为要连库 | 仅执行 |
| A2 | 新增 `backend/configs/llmprobe.yaml`（dummy DSN/JWT，provider=deepseek，model/keys 留空） | 意图清晰、可审查 | 新增配置文件 | 新增文件 |
| A3 | 在 config 包新增 `LoadAIOnly(path)`（只解析 AI 段、不校验 DB/JWT） | 最干净、可复用 | 改生产代码 | 改代码 |

**建议：A2（最小新增、不改代码）或 A3（长期最干净）；A1 只作为临时兜底。** 无论哪种，探针都必须证明「没有建立任何 DB 连接」：`config.Load` 只做 viper 解析（config.go:342-407），`bootstrap.NewDB` 只在 `cmd/api/main.go:58` 调用。

### 9.4 主流程伪代码（设计，不是已实现代码）

```text
1  cfg = loadConfig(flag)                    # §9.3
2  preflight(cfg)                            # §9.2，失败退出
3  budget = worstCaseCost(cfg, maxCalls)     # §9.6
4  if budget > cap: exit 6
5  counter = callcounter.Open(path, 200)
6  used = counter.Used(); if used >= 200: exit 3
7  for each probePrompt in [p1, p2, p3] (最多 maxCalls):
8      if perRunDone >= maxCalls: break
9      r = counter.Reserve(cfg.AI.Model, cfg.AI.Provider)   # 失败 → exit 3
10     resp, err = client.Generate(ctx, &llm.Request{
11         Model: cfg.AI.Model, Messages: [...], Temperature: 0.3,
12         MaxTokens: 1200, Timeout: 30s, JSONMode: (probe==2),
13     })                                                  # 只调用一次
14     result = mapResult(resp, err)                       # §9.5
15     if counter.Complete(r, result) != nil:              # 失败 → 停止
16         printLocalError(r); exit 5
17     printRedacted(r, result)                            # §9.8
18     if err != nil: break                                # 任一失败即停
```

关键顺序：第 9 步成功返回后才有第 10 步；第 10 步只有一次调用；第 15 步失败即停止。

### 9.5 Generate 结果 → Result 映射

| Generate 返回 | `Status` | `HTTPStatus` | `ErrorKind` | `ParseOK` | `UsageVerified` |
| --- | --- | --- | --- | --- | --- |
| 成功 + JSON 可解析（探针 2） | success | 200 | `""` | true | usage 存在且 completion≤1200 |
| 成功 + 文本非空（探针 1/3） | success | 200 | `""` | true | 同上 |
| `*llm.Error{Kind:auth}` | failed | 401/403 | auth | false | false |
| `rate_limited` | failed | 429 | rate_limited | false | false |
| `upstream` | failed | 5xx/0 | upstream | false | false |
| `timeout` | failed | 0 | timeout | false | false |
| `canceled` | failed | 0 | canceled | false | false |
| `empty_response` | failed | 200 | empty_response | false | false |
| `bad_response`（含解析失败） | failed | 400/200 | bad_response | false | false |
| `not_configured` | failed | 0 | not_configured | false | false |

`LatencyMS`：成功用 `resp.LatencyMS`，失败用探针侧 wall clock（Client 未暴露失败耗时）。

### 9.6 预算前置计算

```text
worstInput  = 300（目标）或 2400（4000 汉字上界）
worstOutput = 1200
cost = maxCalls × (worstInput/1e6 × P_in_miss_peak + worstOutput/1e6 × P_out_peak)
if cost > approvedBudget: 拒绝，退出 6
```

必须把使用的单价、峰谷假设、模型档位打印到启动日志（不含 Key）。

### 9.7 双层额度

- 累计层：计数器 `limit=200`（硬编码或 `-limit` 但禁止调大）。
- 本轮层：`-max-calls` 默认 5，上限 5；超过直接拒绝。
- 两层都满足才允许 Reserve；不得用「本轮还有额度」绕过累计上限。

### 9.8 输出字段白名单

允许：`callId`、`seq`、`model`、`provider`、`httpStatus`、`latencyMs`、`promptTokens`、`completionTokens`、`usageVerified`、`finishReason`、`parseOk`、`errorKind`、`status`、`contentPreview`（≤40 字符，且探针 1/3 才输出；探针 2 只输出 `jsonValid`）。

禁止：Key、Key 长度/前缀/哈希、`Authorization`、完整请求体、完整响应体、完整配置、DB DSN、JWT secret。

### 9.9 退出码

| 码 | 含义 |
| --- | --- |
| 0 | 全部探针成功且结果已记录 |
| 2 | 预检失败（配置/Key/模型/预算参数） |
| 3 | 计数器失败（打开/锁/额度/损坏） |
| 4 | 请求失败（已完成 Complete 记账） |
| 5 | Complete 失败（额度保留，停止） |
| 6 | 预算检查拒绝 |

### 9.10 需要的代码改动（S3-C 前必须决策）

| 改动 | 目的 | 是否必须 | 风险 |
| --- | --- | --- | --- |
| 新增 `backend/cmd/llmprobe/main.go` | 执行探针 | 必须 | 新文件，不改现有行为 |
| `llm.Request` 增加 `Thinking *string`（或 `DisableThinking bool`），payload 输出 `thinking:{"type":"disabled"}` | 关闭 thinking，让 `max_tokens=1200` 与 `temperature=0.3` 语义可控 | 强烈建议；不加以当前文档默认 thinking，JSON 探针有较大概率失败 | 改生产类型与 payload；默认 nil 时行为不变 |
| 自定义 `http.Client`（Proxy=nil、禁用 HTTP/2） | 消除隐式重试 | 必须，否则 B4 不闭合 | 探针内部构造，不改 Client |
| 可选：`config.LoadAIOnly` | 去掉 dummy DSN/JWT | 可选 | 改 config 包 |

> 上述任一项都未获授权；本报告只提出设计。

### 9.11 不依赖 DB/Redis 的证明方式

1. `go list -deps ./cmd/llmprobe` 不含 gorm/redis/bootstrap/repository/service/handler/router。
2. 用 dummy `AIH_MYSQL_DSN` 指向 `127.0.0.1:1` 运行探针（不发请求模式），进程不产生该地址的连接尝试。
3. 探针进程的网络连接只允许出现 `api.deepseek.com:443`（真实请求阶段）。

---

## 10 T1–T16 测试计划（本轮只设计，不执行）

| 编号 | 场景 | 方法 | 预期 | 现有覆盖 |
| --- | --- | --- | --- | --- |
| T1 | 缺少 API Key | `config.Load` + `CheckStartupKey(false)` | 启动失败，不发请求 | config_test.go:152-170（TestCheckStartupKey） |
| T2 | 主 Key 优先 | 同时设两个变量 | `APIKeySource=env:AIH_AI_API_KEY` | config_test.go:105-119 |
| T3 | 兼容 Key 回退 | 只设旧名 | source=legacy，弃用告警 | config_test.go:121-134 |
| T4 | Reserve 失败 | 另一进程持锁 | 探针退出码 3，fake server 收到 0 次 | counter_test.go（TestCrossProcessLockFailsClosed）；探针行为待实现 |
| T5 | 额度已满 | limit=1 且已有 1 条 reserved | ErrQuotaExceeded，0 请求 | TestQuotaCountsReservedNotResults |
| T6 | Provider 4xx | fake HTTP server 返回 401/400 | failed + httpStatus，额度保留 | openai_test.go（TestGenerateStatusClassification） |
| T7 | Provider 5xx | fake server 500/503 | failed + upstream | 同上 |
| T8 | 请求超时 | fake server sleep > timeout | failed + timeout，不重试 | openai_test.go（TestGenerateTimeout） |
| T9 | Complete 失败 | Reserve 后把 JSONL 设为只读再 Complete | Complete 返回错误，探针退出 5，不再发请求 | 无既有测试；需 S3-C 新增（不改 counter） |
| T10 | Reserve 后进程退出 | 子进程 Reserve 后 os.Exit/Kill | Used 递增，序号不复用 | TestProcessExitStillConsumesQuota、TestHardKillAfterReserveKeepsQuota |
| T11 | JSONL 损坏 | 半行/坏 JSON/未知 kind | ErrCorrupt，fail-closed | TestHalfLineWriteFailsClosed |
| T12 | 水位异常 | 删除水位/回退/篡改 | ErrWatermarkMissing/ErrRollback/ErrCorrupt | TestMissingWatermark…、TestRollback…、TestTamperedWatermarkRejected |
| T13 | 并发预约 | 两进程同起跑门 | 不超 limit，序号唯一 | TestCrossProcessConcurrentReserveExhaustsQuota（R6） |
| T14 | HTTP Client 隐式重试 | 禁用 HTTP/2 + fake server 计数；再对默认客户端做静态审查 | 一次 Reserve 恰好一次请求；默认客户端被判定不满足并禁用 | 无；需 S3-C |
| T15 | Key 泄漏 | 用假 Key（测试占位值，不记录真实 Key）跑成功/401/超时/500，扫描 stdout/stderr/JSONL | 任何输出都不含假 Key | 无；需 S3-C |
| T16 | 数据库依赖 | `go list -deps` + dummy DSN 运行 | 无 DB 包、无连接 | 无；需 S3-C |

> 「现有覆盖」表示既有测试源码存在且历史报告记录通过；**本轮未复跑任何测试**。

---

## 11 风险登记

| 编号 | 等级 | 风险 | 触发 | 影响 | 缓解 | 状态 |
| --- | --- | --- | --- | --- | --- | --- |
| R1 | 高 | thinking 默认开启，1200 token 被推理消耗 | 不传 `thinking` | JSON content 空/截断，误判为模型故障 | 加 `thinking:disabled` 或调大 `max_tokens`（需授权） | 未消除 |
| R2 | 高 | HTTP/2 传输层重放 | GOAWAY/REFUSED_STREAM/连接不可用 | 重复请求、重复计费 | 禁用 HTTP/2 + 计数验证 | 未消除 |
| R3 | 高 | 模型名不被接受 | 发 `deepseek-chat` | 400，消耗 1 次额度 | 用户确认或改用 `deepseek-flash` | 未消除 |
| R4 | 中 | `base_url` 带 `/v1` 不被接受 | 使用预置值 | 404/400 | `AIH_AI_BASE_URL=https://api.deepseek.com` | 可配置 |
| R5 | 中 | 预算未确认 | 无预算数值 | 可能超支 | 用户给硬上限 + 80% 停止 | 未消除 |
| R6 | 中 | 配置默认 mock 造成假成功 | 忘记 `AIH_AI_PROVIDER` | 证据无效 | 预检断言 provider | 设计可解 |
| R7 | 中 | usage 无 cache hit/miss | 正常响应 | 费用只能算上界 | 按全 miss 计 | 已接受 |
| R8 | 中 | 代理重试/改写 | HTTPS_PROXY | 路径不可控、重复 | `Proxy: nil` | 设计可解 |
| R9 | 中 | Complete 失败后无法补记 | 磁盘/权限异常 | reserved 永久占用 | 人工核对，不释放 | 已接受 |
| R10 | 低 | 告警日志含上游 message | 上游错误回显 | 可能含敏感片段 | 200 rune 截断 + `sk-` 打码 | 部分缓解 |
| R11 | 低 | `temperature` 语义变化 | thinking 模式 | 输出不确定性 | 关闭 thinking 后实测 | 未验证 |
| R12 | 低 | 汇率/价格变动 | 官方调价 | 预算偏差 | 每次执行前重抓定价页 | 流程控制 |

---

## 12 未解决问题清单

**阻塞（必须在 S3-C 前解决）**

1. B1：用户本地配置 `AIH_AI_API_KEY`（只确认存在性）。
2. B2：模型名二选一（`deepseek-chat` 兼容性确认 / 改 `deepseek-flash`），并同步验收判据（响应 `model` 字段可能回显服务端正式名，不应强制等于请求值）。
3. B3：用户给出首轮与累计费用上限。
4. B4：探针禁用 HTTP/2/代理，并实现 + 通过 T4–T16 干跑（需授权写代码）。

**非阻塞（需在 S3-C 报告中披露）**

5. thinking 是否计入 `max_tokens`（首次真实响应观测）。
6. `/v1` base_url 是否兼容（可用官方根地址规避）。
7. temperature 在非 thinking 模式的实际生效值（官方仅说明 thinking 下无效）。
8. 响应 `model` 字段与请求值不一致时的判据。
9. 429/402 后的策略（停止 vs 人工决定）。
10. Complete 失败测试 T9 的 Windows 注入方式（只读属性）。
11. 假 Key 泄漏测试的脱敏断言范围（stdout/stderr/JSONL/报告）。
12. 配置加载方案 A1/A2/A3 的选择。

---

## 13 S3-C 执行建议

### 13.1 前置条件（逐项确认后才可执行）

1. S3-B 本报告经用户审核；B1–B4 全部闭合。
2. 用户书面确认模型与 base_url（建议 `https://api.deepseek.com`）。
3. 用户书面确认预算（首轮 + 累计）与峰谷/缓存假设。
4. 授权新增 `backend/cmd/llmprobe/main.go`，以及（建议）`llm.Request` 的 `thinking` 开关；不授权则不得改现有类型。
5. 授权临时把 `ai.max_retries` 设为 0（或书面接受「探针不读该字段」的方案层声明）。
6. 确认 `.tmp/step5_s3_calls.jsonl/.watermark/.lock` 不存在（当前均不存在）。
7. 确认计数器外部备份锚点流程（S3-A2 §9）可执行，锚点存工作区外。
8. 确认执行窗口（用户在场，逐步确认）。
9. 确认端口 18081/18082 无残留服务（方案 A 不需要起服务，但避免误连）。

### 13.2 执行步骤

1. 写探针（新文件），代码评审：单次 `Generate`、Reserve 先行、禁用 HTTP/2、Proxy=nil、输出白名单。
2. `gofmt` / `go vet` / `go build` 通过。
3. 干跑（不联网）：T4、T5、T9–T13、T16 全过；T14 用 fake server 计数。
4. T15：假 Key 全路径泄漏扫描。
5. 核对计数器为空、锚点已记录、预算已确认。
6. 真实请求 1（文本）：Reserve → Generate → Complete；核对 `model`、`usage`、`finish_reason`、余额。
7. 真实请求 2（JSON）：核对 `content` 可解析、含 `answer`；空内容即 failed，不重试。
8. 真实请求 3（健康科普）：核对 content 与 `completion_tokens`。
9. 任一失败即停：保留记录、输出脱敏结果、等用户决定。
10. 写 S3-C 报告：真实数字、未做项、是否满足 S4 前提；不宣称端到端或医学安全。

### 13.3 每次调用前的人工确认点

- 是否还有本轮额度（≤5）。
- 预算剩余是否 ≥ 本次最坏费用。
- 上一次调用是否已 Complete（或明确 unknown 并决定停止）。
- 模型/provider/base_url 是否与授权一致。

### 13.4 中止条件（在 S3 计划 12 条基础上新增 3 条）

13. `usage.completion_tokens` 明显异常（如 >1200 或与 content 长度严重不符）。
14. 响应 `model` 字段与授权模型不一致且无法解释。
15. 出现无法归类的 `errorKind` 或响应结构缺字段。

### 13.5 S3-C 报告必须包含

- 每次调用的 `callId`/seq、HTTP 状态、耗时、prompt/completion tokens、`usageVerified`、`finishReason`、`parseOk`。
- 实际 `model` 回显、base_url、是否 thinking（推断依据）。
- 费用：按实际 usage 与官方单价重算，与预算对比。
- 计数器前后 Used、是否有未闭合 reserved。
- Key 泄漏扫描结论（不写 Key 本身）。
- 明确「只验证了通道与响应结构，不验证检索/引用/医学安全」。

### 13.6 不建议的做法

- 用 `deepseek-chat` 直接试一次「看看行不行」而不先决策（会消耗额度且证据不确定）。
- 通过 `AIService` 或 `/api/v1/ai/chat` 发探针（触发重试、落库、限流）。
- 加大 `max_tokens` 绕过 thinking（违反任务书 ≤1200）。
- 在 Complete 失败后重发同一请求。
- 用删除 JSONL/水位的方式「恢复」额度。

---

## 14 验收对照与 GO/NO-GO

任务书 §十 的 14 条验收：

| # | 条件 | 判定 | 依据 |
| --- | --- | --- | --- |
| 1 | DeepSeek 配置来源清晰 | **通过** | §2.2、§2.3 行号 |
| 2 | Key 安全边界明确 | **通过** | §2.3、§3.2 |
| 3 | Provider/Model 无配置歧义 | **未通过** | B2 + 默认 mock（§2.2） |
| 4 | Reserve 必定先于真实网络请求 | **未验证** | 计数器支持（§4.3），探针未实现 |
| 5 | Complete 失败不触发重复请求 | **未验证** | 设计（§4.4），无代码/测试 |
| 6 | 失败请求不释放额度 | **通过（计数器层）** | §4.1、31 项测试 |
| 7 | 隐式重试已排除 | **未通过** | §6（HTTP/2 重放） |
| 8 | 最大预约次数有硬性控制 | **部分** | 计数器 limit 可设 200，但探针未接线 |
| 9 | 输出 Token 限制有明确证据 | **部分** | 传递路径可证；实际生效未验证（§7.2） |
| 10 | 费用预算有可信价格与用户确认 | **未通过** | 价格已核实，预算未确认（§8） |
| 11 | 进程崩溃后的额度处理清晰 | **通过（设计+计数器）** | §4.5、§5、T10 |
| 12 | 探针不依赖 DB/Redis | **未验证（未实现）** | §9.1/§9.11 |
| 13 | 所有未解决风险均已披露 | **通过** | §11、§12 |
| 14 | S3-C 具体执行方案已形成 | **通过（设计）** | §9、§13 |

**结论：NO-GO。**

最小解除路径（按顺序）：

1. 用户配置 Key 并确认「已配置」（B1）。
2. 用户决定模型：确认 `deepseek-chat` 兼容，或改为 `deepseek-flash`，并接受「响应 model 可能回显正式名」的判据（B2）。
3. 用户给出预算（首轮/累计/峰谷假设）（B3）。
4. 授权探针代码 + （建议）thinking 开关；实现后通过 T4–T16 干跑（B4）。
5. 重跑本审查的 §6/§9/§14，确认 4 项阻塞闭合，再单独授权 S3-C。

> **再次声明：S3-B 的结论不构成 S3-C 授权；即使本报告全部通过，任何真实请求仍需用户逐项、按次授权。**

---

## 附录 A 证据索引

| 文件:行 | 事实 |
| --- | --- |
| `backend/internal/config/config.go:57-59` | 主/旧 Key 变量名 |
| `config.go:114-121` | `aiPresets`；deepseek 为 `https://api.deepseek.com/v1` + `deepseek-chat` |
| `config.go:133-154` | `resolveAPIKey` 顺序与来源标签 |
| `config.go:164-176` | `KeyState` / `APIKeyFromConfigFile`（只报存在性） |
| `config.go:180-185` | `CheckStartupKey` fail-closed |
| `config.go:198-218` | base_url/model/timeout/max_tokens 默认与上限 |
| `config.go:252-257` | max_retries 钳制 0~2 |
| `config.go:342-407` | `Load` 环境覆盖与 `resolveAPIKey` 调用 |
| `config.go:410-428` | `Validate` 要求 JWT/DSN |
| `backend/configs/config.yaml:38-51` | provider=mock、api_key 空、model 空、timeout 30s、max_tokens 1200、max_retries 1 |
| `backend/configs/config.yaml:60` | `rerank_enabled: false` |
| `backend/cmd/api/main.go:42-56` | 弃用告警、YAML Key 告警、启动校验、KeyState 日志 |
| `backend/internal/ai/llm/openai.go:17` | `maxResponseBytes = 1<<20` |
| `openai.go:89-105` | Generate 前置校验 |
| `openai.go:107-118` | payload 字段（无 thinking） |
| `openai.go:124-144` | 超时、请求构造、Authorization、单次 Do |
| `openai.go:150-157` | 1MiB 读取、状态分类 |
| `openai.go:186-201` | usage 解析（无 cache 明细） |
| `openai.go:211-242` | 密钥打码、错误分类 |
| `backend/internal/ai/llm/provider.go:15-27` | provider=mock/OpenAI 兼容选择 |
| `backend/internal/ai/llm/llm.go` | `Client.Generate`、`Kind`、`IsRetryable` |
| `backend/internal/service/ai_service.go:372-425` | AIService 的重试循环与 400 降级（探针必须绕过） |
| `backend/internal/ai/callcounter/counter.go:150` | `Open` |
| `counter.go:232-280` | `Reserve`（额度检查、append、水位） |
| `counter.go:283-328` | `Complete`（校验与追加） |
| `counter.go:386-426` | `snapshot`（缺失水位/回滚/前滚） |
| `counter.go:544-566` | `appendRecord`（单次 Write + fsync） |
| `counter.go:624-644` | 独占锁 |
| `D:\go\src\net\http\request.go:1561-1575` | `isReplayable`（POST 不可重放） |
| `D:\go\src\net\http\transport.go:844-889` | HTTP/1.1 重试条件（含 nothingWritten 安全重试） |
| `D:\go\src\net\http\internal\http2\transport.go:416-440` | HTTP/2 最多 7 次重试与退避 |
| 同上 `:506-544` | GOAWAY/REFUSED_STREAM/GetBody 重放 |
| <https://api-docs.deepseek.com/> | base_url、model 列表 |
| <https://api-docs.deepseek.com/quick_start/pricing> | 价格、峰谷、模型 |
| <https://api-docs.deepseek.com/api/create-chat-completion> | thinking 默认、max_tokens、temperature、response_format、usage |
| <https://api-docs.deepseek.com/guides/json_mode> | JSON 模式空内容/截断 |
| <https://api-docs.deepseek.com/quick_start/error_codes> | 402/429/5xx 语义 |
| <https://api-docs.deepseek.com/quick_start/token_usage> | 0.3/0.6 token 比率 |

## 附录 B 本轮未做的事

- 未创建/修改 `backend/cmd/llmprobe/main.go`、`config`、`llm`、`callcounter` 任何代码。
- 未执行任何 Go 测试（含 `go test`）；未执行探针干跑。
- 未配置、读取、打印、复制、哈希 API Key；未读取 `.env`。
- 未发出任何真实 LLM/HTTP 请求；仅抓取 DeepSeek 官方文档页面。
- 未连接 MySQL/Redis；未执行 Migration/Seed。
- 未执行任何 Git 写操作。
- 未修改已接受的 S3-A 计数器实现及测试。

## 附录 C 文档抓取记录

| 页面 | URL | 抓取时间（+08:00） |
| --- | --- | --- |
| Your First API Call | <https://api-docs.deepseek.com/> | 2026-11-22 19:35 前后 |
| Models & Pricing | <https://api-docs.deepseek.com/quick_start/pricing> | 同上 |
| Create Chat Completion | <https://api-docs.deepseek.com/api/create-chat-completion> | 同上 |
| JSON Output | <https://api-docs.deepseek.com/guides/json_mode> | 同上 |
| Error Codes | <https://api-docs.deepseek.com/quick_start/error_codes> | 同上 |
| Token & Token Usage | <https://api-docs.deepseek.com/quick_start/token_usage> | 同上 |

> 官方页面可能随时调整价格与模型列表；S3-C 执行前必须重新抓取并在授权记录中写明当天单价。
