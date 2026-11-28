# 第六阶段 Step 5 S3-B2：最终放行方案（S3-C 前置结论）

- 日期：2026-11-22
- 依据：docs/phase6-step5-s3b-tokenizer-audit.md、docs/phase6-step5-s3b-budget-audit.md、S3-B 实施报告、S3-A/S3-A2 报告
- 结论：**NO-GO（当前不得发起真实调用）**
- 说明：NO-GO 只表示「现在还不能真实调用」，不表示方案不可行；第 3 节给出闭合条件。

## 0. 判定口径

| 结论 | 含义 |
| --- | --- |
| GO | 所有硬性条件已满足，可提交 S3-C 授权申请 |
| CONDITIONAL GO | 存在明确限制，需用户决定是否接受；**不等于允许真实调用** |
| NO-GO | 仍有无法证明的硬性条件，禁止真实调用 |

本报告判 **NO-GO**：输入 Token 上限在现有代码中不成立，且 Key 未配置、S3-C 未授权。任何一条都足以阻止真实调用。

## 1. 逐项检查

| # | 检查项 | 放行要求 | 现状与证据 | 结论 |
| --- | --- | --- | --- | --- |
| 1 | S3-A 计数器 | 已验收、保持不变 | 23 项测试 + R6 两项跨进程；D1 已实现（counter.go:64-65、:381-385、:409-414、:351-353），31 项回归全绿 | PASS |
| 2 | Thinking | 探针请求明确 disabled | run.go:241-243；openai.go:127-131；thinking_test.go 三态抓包；探针测试断言 | PASS |
| 3 | Tokenizer | 有可靠依据与固定版本 | 官方 zip SHA-256 E7310D1D…；tokenizer.json SHA-256 89085F12…；BPE 128,000+1,283；version 1.0 | CONDITIONAL（已取证，未在 Go 集成） |
| 4 | 输入限制 | 请求发送前严格校验 | run.go:319-320 用 Unicode 字符数，实测 1 字符最多 3 token；不是上界 | **FAIL** |
| 5 | 输出限制 | max_tokens ≤ 1200 | run.go:37、:238 显式 1200；API 允许 1–384K | PASS |
| 6 | 费用预算 | 最坏情况 ≤ 已批准预算 | 300×0.30/1e6 + 1200×1.20/1e6 = $0.00153/次；5 次 $0.00765 ≤ $0.02；200 次 $0.306 ≤ $0.50 | PASS（依赖 #4） |
| 7 | 重试 | 0 次自动重试 | 每次 Reserve 后只 Generate 一次（run.go:232-243），失败即停；Transport 禁 HTTP/2、禁重定向、禁 keep-alive | PASS |
| 8 | 计数器集成 | Reserve 持久化后才允许调用 | Reserve :223 → Generate :234 → Complete :259；Reserve 失败不调用 | PASS |
| 9 | API Key | 仅用户本地配置 | S0 只读核对：9 个 AIH_* 变量在 process/user/machine 均为 False；本轮未读取任何值 | **未配置** |
| 10 | 真实调用 | 必须单独授权 | 未获得 S3-C 授权 | **未授权** |

## 2. 阻塞项

### B1（技术，必须修）输入上限不是严格 Token 上界

- 代码：backend/cmd/llmprobe/run.go:316-321 用 utf8.RuneCountInString(strings.TrimSpace(text))。
- 反例：U+081F 为 1 字符、3 字节、3 token；emoji 1 字符 2 token。字符数会低估。
- 后果：emoji 或冷僻文字可在「≤300 字符」下实际超过 300 token；预算的 300 输入假设随之失效。
- 修法（需授权）：改为字节域上界 64 + Σ(len(UTF8(content)) + 32)，超 300 拒绝且不调用 Provider；只改探针与其测试。

### B2（用户动作）API Key 未配置

- 当前无任何 AIH_* / DEEPSEEK_API_KEY 环境变量（S0 结论）。
- Key 必须由用户在本地终端自行设置；本会话不得配置、读取或输出。

### B3（授权）S3-C 未授权

- 真实调用需要单独授权：首轮 3–5 次、失败也计额度、只验证连通/鉴权/最小 JSON。
- 未授权前，即使 B1/B2 解决也不得发请求。

## 3. 闭合条件（按顺序）

1. **授权修 B1**：只改 backend/cmd/llmprobe/run.go 与 run_test.go，实现字节域上界；新增测试：
   - 三条默认 prompt 的上界 126/196/201 ≤ 300；
   - 超限时 Provider 请求次数为 0；
   - U+081F、emoji、300 个 0、500 个 a 的边界；
   - 上界文案明确「上界，非精确 tokenizer」。
   修完复跑 gofmt/build/vet/探针 23 项/S3-A 31 项/R6，全绿后再评估。
2. **用户配置 Key**：在本地终端设置 AIH_AI_API_KEY（不写入配置、不写入报告、不回显）。
3. **价格复核**：运行前重查定价页，确认输入 miss 峰价 $0.30、输出峰价 $1.20；变动则停。
4. **计数器备份**：按 S3-A2 报告第 8 节，把 .tmp/step5_s3_calls.jsonl 与 .watermark 复制到工作区外并记录 SHA-256 锚点。
5. **S3-C 明确授权**：限定 3–5 次、用途、失败计入、不得重试、不得扩大预算。
6. **首调用校验**：第一次成功后核对 usage.prompt_tokens ≤ 我们的上界、completion_tokens ≤ 1200；不符立即停止并回报（这是 T1 的实证）。

## 4. 不属于放行范围

以下事项即使完成也不构成本次放行：

| 事项 | 原因 |
| --- | --- |
| 精确 Tokenizer 集成（自研 BPE 或第三方库） | 未授权新增代码/依赖；字节上界已足够探针 |
| 生产 AIService 的 Thinking 设置 | 探针只绕过 AIService；生产改动需单独立项 |
| System Prompt / 多轮 / RAG 片段的 Token 上限 | 探针不含这些内容；生产链路另审 |
| Rerank / 检索质量 | 不属于 S3-B2 |
| 200 次累计调用 | 总上限，不是本轮额度；首轮仍 ≤5 |
| 真实 LLM 效果评测 | S3-C 只验证连通与最小 JSON，不做质量结论 |

## 5. 残余风险

| 编号 | 风险 | 处置 |
| --- | --- | --- |
| R1 | API 侧 Tokenizer 与下载包不一致，字节上界失效 | 首调用用 usage.prompt_tokens 复核；不符即停 |
| R2 | chat template 结构与近似渲染不同 | 32/64 字节余量；usage 复核 |
| R3 | 官方价格或模型变动 | 运行前重查；变动即停 |
| R4 | usage 缺失导致费用无法核实 | 标记「无法核实」，不释放额度，不伪造费用 |
| R5 | 误开 thinking 导致空 content 或输出被推理占满 | 探针固定 disabled；finish_reason/completion_tokens 异常即停 |
| R6 | 掉电持久性不可证（S3-A 已书面接受） | 运行前外部备份 + SHA-256 锚点 |

## 6. Git 只读状态

| 项目 | 实测 |
| --- | --- |
| 分支 | main |
| HEAD | ef7859d655683f63aad939193440bad2ac6e6aa4（未变；S3 阶段内 0 次代码提交） |
| 工作区 | 133 项 = 46 修改 + 87 未跟踪（含本轮 3 份新文档） |
| stash | 空 |
| git diff --check | exit 0 |
| 新文档格式 | 行尾空白 0、CR 0、代码围栏成对 |

## 7. 声明

- 未修改生产代码；本轮只新增 3 份文档并更新 docs/README.md 索引。
- 未配置、未读取、未输出真实 API Key；未调用真实 LLM。
- 未访问或修改数据库；未执行 Migration/Seed。
- 未执行 Git add/commit/push/reset/checkout/clean/stash。
- 未进入 S3-C；本报告不构成真实调用授权。
