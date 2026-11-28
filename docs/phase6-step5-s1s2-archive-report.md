# 第六阶段 Step 5 · S1/S2 文档归档与阶段状态登记

- 归档日期：2026-11-22
- 依据：用户 m04081（「正式验收结论：S1 通过，S2 通过。Step 5 可以进入 S3 计划准备，但 S3 仍未授权」）
- 本轮性质：**纯文档**。未改代码、未改配置、未连数据库、未配置或读取任何 API Key、未发起任何模型请求、未执行任何 Git 写操作。

## 1. 验收结论登记

| 阶段 | 结论 | 依据 | 状态 |
| --- | --- | --- | --- |
| S0 基线核对 | 已接受 | m03842 确认六项决策 + m04081 追认 | 已接受（冻结） |
| S1 配置与密钥治理 | **通过** | [phase6-step5-s1-report.md](./phase6-step5-s1-report.md) §6 验收对照 5/5 + §10 补充验收 5/5 | 通过（冻结） |
| S2 Prompt 围栏最小防护 | **通过** | [phase6-step5-s2-report.md](./phase6-step5-s2-report.md) §6 验收对照 5/5 + §8 补充验收 3/3 | 通过（冻结） |
| S3 真实连通性 | — | [phase6-step5-s3-plan.md](./phase6-step5-s3-plan.md) 计划就绪 | **未授权** |
| S4–S6 | — | 前置审查 §6.0.1 授权门槛 | 未授权 |

「冻结」指该阶段的代码、配置与文档基线不再变动；后续如需修改，必须重新走授权。

## 2. 归档清单

### 2.1 S1 交付物

| 类型 | 文件 | 说明 |
| --- | --- | --- |
| 代码 | [backend/internal/config/config.go](../backend/internal/config/config.go) | `DefaultAPIKeyEnv`/`LegacyAPIKeyEnv`、`APIKeySource`、`resolveAPIKey`、`DeprecatedAPIKeyEnv`、`KeyState`、`APIKeyFromConfigFile`、`CheckStartupKey`；默认值下移读取层；下线 `retrieval_candidate_k` |
| 代码 | [backend/cmd/api/main.go](../backend/cmd/api/main.go) | 弃用告警、YAML 密钥安全告警、启动期密钥校验、唯一的信息行日志 |
| 配置 | [backend/configs/config.yaml](../backend/configs/config.yaml) | `api_key_env` 改为推荐名；删除 `retrieval_candidate_k` |
| 测试 | [config_test.go](../backend/internal/config/config_test.go)、[testdata/minimal.yaml](../backend/internal/config/testdata/minimal.yaml)、[testdata/api_key_in_config.yaml](../backend/internal/config/testdata/api_key_in_config.yaml) | 8 个测试函数 |
| 文档 | [README.md](../README.md)、[docs/ai.md](./ai.md) | 密钥放置硬性规则、豁免边界、YAML 告警说明 |
| 报告 | [phase6-step5-s1-report.md](./phase6-step5-s1-report.md) | 10 节 |

### 2.2 S2 交付物

| 类型 | 文件 | 说明 |
| --- | --- | --- |
| 代码 | [backend/internal/ai/prompt/prompt.go](../backend/internal/ai/prompt/prompt.go) | `forgedMarkerReplacer` + `escapeForgedMarkers`，作用于正文与标题/来源/URL；块头不替换 |
| 测试 | [injection_test.go](../backend/internal/ai/prompt/injection_test.go) | 6 个用例（三种攻击形态 + rune 长度 + 截断一致 + 医学比较式可读） |
| 报告 | [phase6-step5-s2-report.md](./phase6-step5-s2-report.md) | 8 节 |

### 2.3 未进入归档的产物

- 真实调用证据、真实模型响应、真实费用记录：**不存在**（S3 未授权）。
- 任何评测结果：S1/S2 不含评测；22 题批量评测属于 S4/S5 范围，本轮未做。

## 3. 冻结基线

| 项 | 归档时取值 |
| --- | --- |
| 分支 / HEAD | `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`（阶段内 0 提交） |
| 工作区 | 117 项 = 46 修改 + 71 未跟踪（归档报告落盘前）；本报告与 S3 计划落盘后为 119 = 46 + 73 |
| 代码基线 | 与 `a2658013` 等价（HEAD 前移仅 task-ledger 记账） |
| 生效配置 | `ai.provider=mock`、`ai.api_key=""`、`ai.api_key_env=AIH_AI_API_KEY`、`temperature=0.3`、`max_retries=1`、`rag.rerank_enabled=false` |
| 环境变量 | 未设置任何 `AIH_*` / `DEEPSEEK_API_KEY`（只查存在性，未读值） |
| 密钥 | 仓库与工作区无真实密钥；配置文件 `ai.api_key` 为空串 |
| 未修缺陷 | Step 4 的 M1–M6 / L1–L7 保持未修（见 [phase6-step4-report.md](./phase6-step4-report.md) §23.2） |

## 4. 阶段状态登记（供后续会话读取）

```text
第六阶段 Step 5
  S0 基线核对        已接受（冻结）
  S1 配置与密钥治理   通过（冻结）
  S2 Prompt 围栏防护  通过（冻结）
  S3 真实连通性       计划就绪，未授权 —— 不得配置真实 Key、不得发起真实请求
  S4 最小 E2E        未授权，依赖 S3 验收
  S5 安全与异常专项   未授权，依赖 S4 验收
  S6 报告与收尾       未授权，依赖 S5 验收
```

四条判定规则继续有效：验收通过 ≠ 下一阶段授权；本地已配 Key ≠ 调用授权；授权按阶段按动作；授权可撤回、费用如实记账。

## 5. 一致性检查

| 检查项 | 结果 |
| --- | --- |
| 代码 / 配置 / 测试改动 | 本轮 0 处（只新增 2 个 md、改 2 个 md） |
| 数据库操作 | 0（未连接 MySQL / Redis） |
| API Key | 未配置、未读取、未输出；文档只有环境变量名 |
| 真实模型调用 | 0 次 |
| Git 写操作 | 0（无 commit / reset / checkout / stash / clean） |
| `git diff --check` | exit 0 |
| 报告行尾空白 | 0 行 |
| 密钥扫描（`docs/*.md` + README） | 3 处命中，均为**占位示例**：README 两处 19 字符的占位串，以及前置审查报告对该占位的引用；无真实密钥 |
| 测试可复跑性 | `go test ./internal/config/ ./internal/ai/prompt/` → ok 0.855s / ok 0.363s（无需数据库与密钥） |

## 6. 移交说明

1. **S3 未授权**：本报告不构成授权，也不代表已具备真实调用条件。
2. S3 计划见 [phase6-step5-s3-plan.md](./phase6-step5-s3-plan.md)，其中「只读探测入口 vs 一次性库」的取舍需在授权时由用户裁定。
3. 真实 Key 由用户在自己的本地终端配置；任何阶段都不写入 `config.yaml`、报告或日志。
4. S1/S2 冻结后，若 S3 发现必须修改 Prompt/检索/重排或配置默认值，应停下重新申请授权，不得顺手改。
