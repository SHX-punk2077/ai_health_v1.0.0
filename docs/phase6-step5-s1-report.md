# 第六阶段 Step 5 · S1 配置与密钥治理报告

- 执行日期：2026-11-22
- 授权来源：用户 m03842「确认六项决策，正式接受 S0。授权 S1 和 S2 并行开展，严格按照 v2.1 任务书执行；不授权 S3，不进行任何真实 LLM 调用。」
- 决策 1 口径：选项 **A** —— 统一为 `AIH_AI_API_KEY`，`AIH_LLM_API_KEY` 仅作兼容回退并打印弃用告警。
- 结论：S1 五条验收标准全部满足；本阶段只改配置、启动日志与文档，未碰 `ai_service.go` 业务逻辑、未改 Prompt 文本、未改检索/重排，未执行 Migration / Seed / 真实 LLM 调用 / 任何 Git 写操作。

## 1. 交付文件

| 文件 | 变更 | 内容 |
| --- | --- | --- |
| [backend/internal/config/config.go](../backend/internal/config/config.go) | 修改 | 密钥常量（:55-60）、`APIKeySource` 来源字段（:75-77）、`resolveAPIKey`（:125-148）、`DeprecatedAPIKeyEnv`（:150-156）、`KeyState`（:158-164）、`CheckStartupKey`（:166-175）、默认变量名（:193）、删除 `retrieval_candidate_k`、值默认值下移到读取层（:338-339） |
| [backend/internal/config/config_test.go](../backend/internal/config/config_test.go) | 修改 | 新增 `TestLoadAppliesAIValueDefaults`、`TestLoadAPIKeyResolution`（3 子例）、`TestCheckStartupKey`（5 子例）；原 `TestValidateAllowsMissingAPIKey` 注释改为「Validate 不管密钥，启动校验在 main」 |
| [backend/internal/config/testdata/minimal.yaml](../backend/internal/config/testdata/minimal.yaml) | 新增 | 测试夹具：AI 段刻意不写 `temperature` / `max_retries`，用于验证默认值来自读取层 |
| [backend/cmd/api/main.go](../backend/cmd/api/main.go) | 修改 | 删旧的「仅告警」块；新增弃用告警（:42-45）、启动期密钥校验（:48-50）、固定启动日志（:51）、`allowNoAPIKey`（:96-103） |
| [backend/configs/config.yaml](../backend/configs/config.yaml) | 修改 | `api_key_env: "AIH_AI_API_KEY"`（含兼容回退注释）、删除 `retrieval_candidate_k`、补 temperature / max_retries 默认值说明 |
| [backend/internal/service/ai_service_test.go](../backend/internal/service/ai_service_test.go) | 修改 | 测试夹具删除已下线的 `RetrievalCandidateK: 20` |
| [backend/internal/router/ai_http_test.go](../backend/internal/router/ai_http_test.go) | 修改 | 同上 |
| [README.md](../README.md) | 修改 | 补旧变量兼容回退、非 mock 缺密钥拒绝启动、`AIH_AI_ALLOW_NO_KEY=1` 三条约定（:148-150） |
| [docs/ai.md](./ai.md) | 修改 | §3 配置项、默认值口径、启动期校验、`retrieval_candidate_k` 下线、§6 `max_retries` 默认 1 |

## 2. 设计与实现

### 2.1 变量名收敛（决策 1 = A）

```go
const (
    DefaultAPIKeyEnv = "AIH_AI_API_KEY"   // 唯一推荐名
    LegacyAPIKeyEnv  = "AIH_LLM_API_KEY"  // 仅兼容回退，命中即告警
)
```

解析顺序（`AIConfig.resolveAPIKey`，只在 `Load` 末尾调用一次）：

| 顺序 | 来源 | 生效条件 | `APIKeySource` |
| --- | --- | --- | --- |
| 1 | `ai.api_key`（yaml）或 `AIH_AI_API_KEY`（Load 覆盖，config.go:360-363） | 已有值则保留 | `config` / `env:AIH_AI_API_KEY` |
| 2 | `ai.api_key_env` 指定的变量名（默认 `AIH_AI_API_KEY`） | 前面为空 | `env:<名字>` |
| 3 | `AIH_LLM_API_KEY` | 前面为空且 `api_key_env` 不是旧名 | `legacy:AIH_LLM_API_KEY` |

`APIKeySource` 带 `mapstructure:"-"`，只用于启动日志与弃用判定，不会被 yaml 注入，也不含密钥内容。

### 2.2 启动期校验（验收③）

```go
func (a *AIConfig) CheckStartupKey(allowNoKey bool) error
```

- 触发条件：`EnabledValue()` 为真 **且** `provider != "mock"` **且** 取不到 key **且** 未显式豁免。
- 豁免：`AIH_AI_ALLOW_NO_KEY=1|true|yes|on`（main.go:96-103）。仅豁免密钥检查，不改变其他校验。
- 调用位置：`main.go:48`，**在连接 MySQL / Redis / 启动 HTTP 之前**，失败即 `lg.Fatal`（进程退出码 1）。
- 为什么加 `EnabledValue()` 闸门：`ai.enabled=false` 时 AI 能力整体停用，此时强制要求密钥会让「只跑健康档案模块」的部署无法启动；任务书要求的是「provider≠mock 且缺 key 时启动失败」，默认 `enabled=true`，因此该行为对正常部署完全成立。
- `Validate()` 仍然不校验密钥（保持 Step 4 的配置自洽语义），校验只发生在启动阶段，便于配置包单独被测试与复用。

### 2.3 temperature / max_retries 默认值（验收②）

`0` 对这两个键都是合法值（0=确定性输出、0=不重试），**无法在 `ApplyDefaults` 里用零值判断「未配置」**，因此默认值放在读取层：

```go
v.SetDefault("ai.temperature", 0.3)  // config.go:338
v.SetDefault("ai.max_retries", 1)    // config.go:339
```

- 显式写 `temperature: 0` 仍然生效（viper 只在键缺失时用默认值），已由 `TestLoadAppliesAIValueDefaults` 的夹具（不写这两个键 → 0.3/1）与 `config.yaml`（显式 0.3/1）双向覆盖。
- `ApplyDefaults` 保留 0~2 范围校验与 `max_retries` 的 0~2 钳制，不再承担默认值职责。

### 2.4 retrieval_candidate_k（验收④）

选择 **删除**，不是接线：

- 该字段在 Step 4 就无消费方（`grep` 只命中 config 与两个测试夹具），真正生效的候选深度是 `rag.rerank_max_candidates`（bootstrap → `RetrievalConfig.MaxCandidates`）。
- 接线必须改检索/重排装配，属于 S1 明确禁止的范围（不得改检索/重排）；保留一个与生效配置并存的死字段只会继续误导运维。
- 已删除：结构体字段、`ApplyDefaults` 校验、`configs/config.yaml` 行、两个测试夹具字段、`docs/ai.md` 说明。

### 2.5 启动日志（验收⑤）

```
INFO  ai provider=deepseek, api_key=已配置
WARN  检测到已弃用的密钥环境变量 AIH_LLM_API_KEY，请改用 AIH_AI_API_KEY（旧变量仍可用，但后续版本将移除）
```

- 只有「已配置/未配置」两态，不打印 key、不打印长度、不打印前缀。
- 弃用告警只出现在旧变量真正被使用时，避免正常部署刷警告。

## 3. 单元测试

`go test ./internal/config/ -count=1` → `ok ai_health/internal/config 1.048s`，7 个顶层用例全 PASS：

| 用例 | 覆盖点 |
| --- | --- |
| `TestAIApplyDefaults` | 既有：provider 预置、大小写归一、显式优先、未知 provider 报错 |
| `TestValidateAllowsMissingAPIKey` | 既有：`Validate` 不把密钥当硬条件（mock / deepseek 均放行），并补齐端点 |
| `TestLoadAppliesAIValueDefaults` | 新增：不写 `temperature`/`max_retries` 时取 0.3 / 1；`api_key_env` 默认 `AIH_AI_API_KEY` |
| `TestLoadAPIKeyResolution/推荐变量优先` | 新增：两名并存取 `AIH_AI_API_KEY`，无弃用告警 |
| `TestLoadAPIKeyResolution/旧变量回退并告警` | 新增：仅旧名时回退成功，`DeprecatedAPIKeyEnv()` 返回旧名 |
| `TestLoadAPIKeyResolution/未配置密钥` | 新增：key 为空、`KeyState()` 为「未配置」、无告警 |
| `TestCheckStartupKey`（5 子例） | 新增：deepseek 缺 key→报错；有 key→通过；mock→通过；显式豁免→通过；`enabled=false`→通过 |

## 4. 启动实验（真实进程，5 组）

二进制 `tmp_go_tmp\api-s1.exe`（`go build ./cmd/api` 产物），配置 `backend/configs/config.yaml`；DSN 故意指向不可达的 `127.0.0.1:3399`，这样密钥阶段通过后会停在数据库连接，无需任何数据库写入。

| 组 | 环境 | 退出码 | 关键日志（原文节选） |
| --- | --- | --- | --- |
| A | `AIH_AI_PROVIDER=deepseek`，无任何 key | 1 | `FATAL config: ai.provider="deepseek" 需要 API Key，但环境变量 AIH_AI_API_KEY 未配置；确需无密钥启动请设 AIH_AI_ALLOW_NO_KEY=1` |
| B | deepseek + `AIH_AI_API_KEY=一串本地假值`（假值，仅本地） | 1 | `INFO ai provider=deepseek, api_key=已配置` → 随后 `FATAL connect mysql failed`（预期：DSN 不可达） |
| C | `AIH_AI_PROVIDER=mock`，无 key | 1 | `INFO ai provider=mock, api_key=未配置` → 同样停在 DB 连接 |
| D | mock + `AIH_LLM_API_KEY=…`（旧名） | 1 | `WARN 检测到已弃用的密钥环境变量 AIH_LLM_API_KEY，请改用 AIH_AI_API_KEY…` + `INFO ai provider=mock, api_key=已配置` |
| E | deepseek + `AIH_AI_ALLOW_NO_KEY=1` | 1 | `INFO ai provider=deepseek, api_key=未配置` → 豁免生效，未 FATAL |

说明：B/C/D/E 的 `exit=1` 全部来自「MySQL 连不上」这一故意设置的 DSN，而非密钥校验；A 是唯一在密钥阶段就被拦截的用例。实验证明校验发生在数据库与端口占用之前，不需要真实数据库即可复现。

## 5. 文档同步

- `docs/ai.md` §3：`api_key_env` 改 `AIH_AI_API_KEY`；删除 `retrieval_candidate_k`；默认值段重写（含「0 是合法值，默认值在读取层」的解释）；环境变量段补旧名回退与弃用告警；启动期校验段补 `CheckStartupKey` 与 `AIH_AI_ALLOW_NO_KEY`；§6 重试默认值 0→1。
- `README.md`：安全约定后补三条（旧名兼容、缺 key 拒绝启动、豁免开关）。
- `backend/configs/config.yaml`：默认变量名与两处注释；不再出现已下线字段。

## 6. 兼容性与行为变更

| 项 | 变更前 | 变更后 | 影响 |
| --- | --- | --- | --- |
| 默认变量名 | `AIH_LLM_API_KEY` | `AIH_AI_API_KEY` | 与 README/compose 一致；旧名仍可用 |
| 旧变量 | 无提示 | 回退 + WARN | 有迁移窗口，不是硬删除 |
| 非 mock 缺 key | 仅 WARN，服务继续启动 | 启动失败（退出码 1） | **行为收紧**；本地无 key 场景需 `AIH_AI_ALLOW_NO_KEY=1` |
| `retrieval_candidate_k` | 无消费方的死配置 | 已删除 | yaml 里若仍写该键，viper 会忽略（不会报错） |
| 重试默认值 | 代码兜底 0 | 读取层默认 1 | 与 `config.yaml` 既有值一致，线上行为不变 |

## 7. 未做与边界

- 未接线 `retrieval_candidate_k`（按 2.4 删除）。
- 未跑依赖数据库的 Go 包（`repository` / `service` / `router`）：S1 的验收测试范围是 `./internal/config/`；这两个包本轮只删了一个未被引用的结构体字段，已由 `go build ./...` 与 `go vet ./...`（含测试文件类型检查）确认编译与类型正确，未做 DB 级回归，也不应据此宣称它们「本轮全绿」。
- 未做任何真实 LLM 调用，未注入真实密钥；实验中出现的 `一串本地假值` 为本地假串。
- 未改 `ai_service.go`、Prompt 文本、检索/重排、错误码；未执行 Migration / Seed；未 commit。

## 8. 验收对照（v2.1 §6 S1）

| # | 验收标准 | 结果 | 证据 |
| --- | --- | --- | --- |
| ① | 统一为 `AIH_AI_API_KEY`，旧名兼容回退并打印 deprecation | 满足 | 常量与 `resolveAPIKey`；实验 D；`grep` 全库旧名仅剩兼容说明与历史报告 |
| ② | `temperature` / `max_retries` 有显式默认值且单测覆盖（基准 0.3 / 1） | 满足 | `viper.SetDefault` + `TestLoadAppliesAIValueDefaults` |
| ③ | provider≠mock 且 key 空时启动失败，`AIH_AI_ALLOW_NO_KEY=1` 豁免 | 满足 | `CheckStartupKey` + 实验 A/E |
| ④ | `retrieval_candidate_k` 接线或删除 | 满足（删除） | 结构体/校验/yaml/文档/夹具全部移除 |
| ⑤ | 启动日志只打印「已配置/未配置」 | 满足 | 实验 B/C/D 日志原文 |

## 9. 验证命令与 Git 状态

```powershell
cd backend
$env:GOTMPDIR='D:\GoLand_workspace\Projects\ai_health\tmp_go_tmp'
$env:GOCACHE='D:\GoLand_workspace\Projects\ai_health\tmp_go_cache'
gofmt -l ./cmd ./internal      # 无输出
go build ./...                 # exit 0
go vet ./...                   # exit 0
go test ./internal/config/ ./internal/ai/prompt/ -count=1   # ok / ok
```

- HEAD：`ef7859d655683f63aad939193440bad2ac6e6aa4`（未变，阶段内 0 提交）
- 工作区：117 项 = 46 修改 + 71 未跟踪（含本报告、S0 报告与 S2 报告）
- `git diff --check`：exit 0
- 未执行任何 Git 写操作（无 commit / reset / checkout / stash / clean）。

## 10. 补充验收（m04011）

| 要求 | 落实 | 证据 |
| --- | --- | --- |
| ① 保留 `ai.api_key` 现有兼容读取能力，不扩大业务代码修改范围 | 保留：`Load` 仍先 `Unmarshal` yaml，`resolveAPIKey()` 只补空值 | `TestLoadDetectsAPIKeyInConfigFile/仅配置文件有_key`：yaml 值被原样读出，`APIKeySource="config"` |
| ② README / docs/ai.md 明确「只允许本地环境变量，禁止写 config.yaml / 提交 Git / 写报告或日志」 | [README.md:147-153](../README.md)、[docs/ai.md:66-77](./ai.md) 已写入硬性规则 | 文档行号可查 |
| ③ 明确 `AIH_AI_ALLOW_NO_KEY=1` 只豁免启动检查、不代表调用可用 | 两处文档均写明「无有效密钥时 `/api/v1/ai/chat` 仍返回 503/60003」；单测固定该语义 | `TestLoadDetectsAPIKeyInConfigFile/AIH_AI_ALLOW_NO_KEY_只豁免启动检查`：豁免后 `KeyState()` 仍为「未配置」 |
| ④ 评估「YAML 非空 api_key 是否告警」并按需实现（只碰配置检查与启动告警、不输出 Key） | **需要，已实现**：`AIConfig.APIKeyFromConfigFile()`（config.go:172-176）+ `main.go:46-51` 只打印存在性 | 见下方实测输出 |
| ⑤ 不读取 / 设置 / 输出真实 Key，不做真实 LLM 调用 | 未设置任何密钥环境变量；实验用占位值 + 不可达 DSN，未触达 MySQL 与任何 LLM | 实验输出无 key 内容 |

**为什么需要告警**：`config.yaml` 是被 Git 跟踪的文件，一旦写入真实密钥就等于提交到仓库；仅靠文档约定不足以发现「有人已经这么做了」。
告警只在启动时打印「存在性」，不打印值，也不阻断启动（旧部署仍可运行），属于最低成本的兜底。

**实测（`tmp_go_tmp\api-s1b.exe`，配置的 `mysql.dsn` 故意指向不可达的 `127.0.0.1:3399`，因此不连接任何数据库）**

```text
WARN  检测到 ai.api_key 在配置文件中非空（不打印内容）：真实密钥只允许通过本地环境变量 AIH_AI_API_KEY 注入，
      禁止写入 config.yaml、提交到 Git 或写入报告与日志
INFO  ai provider=deepseek, api_key=已配置
FATAL connect mysql failed: dial tcp 127.0.0.1:3399: connectex: No connection could be made...
```

即使用 `AIH_AI_API_KEY` 覆盖（env 胜出），只要文件里还残留值，警告同样打印 —— 因为风险在文件本身：

```text
WARN  检测到 ai.api_key 在配置文件中非空（不打印内容）：…
INFO  ai provider=deepseek, api_key=已配置
```

**新增测试**：`backend/internal/config/testdata/api_key_in_config.yaml`（占位值 `yaml-placeholder-not-a-real-key`，明显非真实密钥）+
`TestLoadDetectsAPIKeyInConfigFile` 四子例（仅 yaml 有 key / env 覆盖但 yaml 仍告警 / yaml 无 key 不告警 / ALLOW_NO_KEY 只豁免检查）。

**补充后的门禁**：`gofmt -l ./cmd ./internal` 无输出、`go build ./...` exit 0、`go vet ./...` exit 0、
`go test ./internal/config/` ok 0.846s（8 个测试函数全 PASS）、`go test ./internal/ai/prompt/` ok 0.350s（15 个全 PASS）。
Git：HEAD `ef7859d` 未变、0 提交；工作区仍 117 项（46 修改 + 71 未跟踪；`testdata/` 目录本就未跟踪，新增夹具不改变计数）。
