# 第六阶段 Step 5：S3-B3 计数器备份、SHA-256 锚点与真实调用前最终安全核查报告

- 任务编号：S3-B3
- 审查时间：2026-11-22T20:42:02+08:00（Asia/Shanghai）
- 授权依据：m05400《S3-B3 任务书》+ m05403「继续执行」
- 结论：**NO-GO（2 项流程阻塞，非技术缺陷）**——计数器从未建立导致备份/锚点/恢复演练无对象；外部备份目录与独立锚点位置尚未由用户指定，备份动作未获授权。

---

## 0. 摘要

| 核查项 | 结果 |
|---|---|
| 计数器文件（JSONL / watermark / lock） | **三者均不存在**：从未发生过真实调用，空基线可确定 |
| JSONL 与 watermark 一致性 | N/A（无文件）；空基线 = reserved 0 / used 0 / maxSeq 0 / limit 200 |
| 外部备份 | **目录已创建但为空**：`C:\Users\32951\ai_health_ops\s3b3_backup\`（无计数器文件可备份；未创建伪造空 JSONL，§16） |
| 原始与备份 SHA-256 | **未执行**：无文件可算；已记录源码基线哈希（§6） |
| 空基线锚点方案 | 已按用户 m05471 意见**加强为 20 字段**（`event=initial_empty_baseline`、`counter_state=absent`、三文件 exists=false、绝对路径/CWD/检查时间/`limitBasis`/锚点自哈希），已于 2026-11-22T21:05 落盘至 `D:\ai_health_ops\s3b3_anchor\empty-baseline.json`（§16） |
| 独立 SHA-256 锚点 | **已落盘并复核一致**：951 字节、SHA-256 `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787`，sidecar 与重读校验一致，20 字段齐全（§16） |
| 隔离恢复演练 | **未执行**：无备份可恢复 |
| Provider / Model / Base URL | `deepseek` / `deepseek-flash`（官方模型版本 DeepSeek-V4.1-Flash-1017）/ `https://api.deepseek.com`（官方 OpenAI 格式 base_url） |
| Thinking | `disabled`（探针显式发送，且官方默认是 enabled，故必须显式关闭） |
| 输入上界 / 输出 / 调用次数 | 300（UTF-8 字节域保守上界）/ 1200 / 单轮 5、累计 200 |
| 预算（峰时 cache miss 保守价） | $0.00153/次、5 次 $0.00765、200 次 $0.306，均在 $0.02 / $0.50 内 |
| 网络与重试 | 无代理回退、无 HTTP/2、无重定向跟随、无应用层重试、Reserve→Generate 1:1 |
| 非破坏性测试 | 全部通过（callcounter 31、R6 2、llmprobe、llm thinking、gofmt/vet/build/diff --check） |
| 真实 API 调用 | 0 次；未配置、未读取 API Key |
| Git | HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4` 未变，阶段内 0 提交 |

---

## 1. 审查时间与基线 HEAD

| 项目 | 值 |
|---|---|
| 分支 | `main` |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（提交说明为任务台账「认领 …」；代码基线内容等价 `a2658013f83b7a91435f200d299fa07fbfeeabdd`，此前已用 `git show --name-status` 证实两个后续提交只改 `ledger/`） |
| 阶段内提交 | 0（S3-B3 期间无任何提交） |
| stash | 空（0 条） |
| 暂存区 | 空（0 个已暂存文件） |

本次只做只读检查、隔离目录验证（未执行）与报告落盘，未修改任何代码、配置、依赖、计数器或数据库。

---

## 2. Git 工作区状态

| 项目 | 值 |
|---|---|
| 工作区条目（porcelain） | 134 = 46 修改 + 88 未跟踪 |
| 已暂存 | 0 |
| `git diff --stat` | 46 files changed, 3756 insertions(+), 172 deletions(-) |
| `git diff --check` | exit 0（无空白错误） |
| 本轮新增 | 本报告 1 个未跟踪文件（工作区由 133 → 134） |

说明：`backend/cmd/llmprobe/*` 与 `backend/internal/ai/callcounter/*` 均为未跟踪文件（`??`），因此普通 `git diff` 不显示其内容；核查使用文件哈希与只读阅读（§6）。

---

## 3. 计数器原始状态（只读审计）

### 3.1 实际路径

任务书给出的路径为 `backend/.tmp/step5_s3_calls.jsonl`。探针实际默认值见 `backend/cmd/llmprobe/main.go:23`：

```go
counterPath := fs.String("counter", ".tmp/step5_s3_calls.jsonl", "S3-A 计数器 JSONL 路径（工作区 .tmp 下）")
```

即路径相对于**运行时的当前工作目录**（CWD）：
- 在 `backend/` 运行 → `backend/.tmp/step5_s3_calls.jsonl`（与任务书一致）；
- 在仓库根运行 → `<repo>/.tmp/step5_s3_calls.jsonl`。

两处均已检查，且对全仓库递归搜索 `step5_s3_calls*`：**0 命中**。未创建任何替代文件。

### 3.2 检查结果

| 检查项 | 结果 |
|---|---|
| 1. JSONL 是否存在 | 否（`Test-Path` = False） |
| 2. watermark 是否存在 | 否 |
| 3. lock 是否存在 | 否 |
| 4. JSONL 是否可完整解析 | N/A（文件不存在） |
| 5. 不完整行 / 重复序号 / 非法事件 / 孤立 result | N/A（无行） |
| 6. reserved 与 result 的 callId、seq 匹配 | N/A（无记录） |
| 7. watermark maxSeq 与 JSONL 一致 | N/A（两者均不存在） |
| 8. 已消耗额度 | **0**（额度口径 = reserved 行数；无 reserved 行） |
| 9. 序号回退 / 重复 / 不连续 | N/A（无记录） |
| 10. limit | 未落盘；计数器在 `Open(path, limit)` 时由 `-total-limit` 传入，探针默认 **200**（`run.go:33`） |

### 3.3 判定

- **状态明确、非损坏**：不存在"lock 存在 / 计数器损坏 / watermark 不一致 / 解析失败 / 状态不明"这些触发立即停止的条件，因为它们都以文件存在为前提。空基线是可确定的合法状态：`reserved=0, result=0, used=0, maxSeq=0, limit=200`。
- 与既有记录一致：`docs/phase6-step5-s3b-implementation-report.md` §5 已写明"未创建 `.tmp/step5_s3_calls.jsonl`"，本次只读审计独立复核成立。
- 因此不存在需要人工恢复的历史额度；但也意味着**当前没有任何可备份的计数器文件**（见 §5）。

### 3.4 当前额度口径的确认

依据 `backend/internal/ai/callcounter/counter.go` 文件头注释（第 5、9 行）与 `Reserve` 实现：

- 已用额度 = `reserved` 行数；
- `result` 行只追加，**永不释放额度**；
- 额度写满即 `ErrQuotaExceeded`（`counter.go:54-55`、`:251`）；
- 回滚只能通过人工 `AcceptRestore` 显式确认（`counter.go:330-367`）。

与本轮空基线一致：used = 0 / limit = 200 / remaining = 200。

---

## 4. JSONL 与 watermark 一致性

| 项目 | 结果 |
|---|---|
| 两文件是否存在 | 均不存在 |
| 一致性校验 | **N/A**；定义空基线：JSONL 无行、watermark 不存在、used=0、maxSeq=0 |
| 首次真实调用会发生什么 | `Reserve` 先 append `reserved` 行并 `fsync`（`counter.go:267`），再尽力写 watermark（`:271`，写失败有意忽略但额度已占）；因此**第一次真实调用前**必须先建立外部基线锚点，否则首次调用后无"调用前"证据可比对 |

结论：一致性校验对当前状态无对象；一旦 S3-C 首次调用产生文件，必须按 §6 建立首个锚点并从此保持"调用前 → 调用后"的链式锚点。

---

## 5. 外部备份位置与执行（未执行）

### 5.1 未执行原因

1. **无备份对象**：§3 已证明 JSONL 与 watermark 均不存在，`Copy-Item` 无源可复制；按任务书"不得自行猜测或创建替代文件"，本次未生成任何空文件或占位文件。
2. **位置未指定**：任务书 §5.1 明确"备份目录必须由用户明确指定"，且要求位于 Git 仓库之外、不使用项目 `.tmp`、不默认云同步/网络共享目录。用户尚未给出路径，故未执行。

### 5.2 已完成的备份前置核对

| 前置条件 | 结果 |
|---|---|
| 无正在运行的 llmprobe 进程 | 是（`Get-Process` 无匹配；无 `llmprobe` 进程） |
| 当前无有效 lock | 是（`.lock` 不存在） |
| JSONL 与 watermark 状态稳定 | 是（均不存在，天然稳定） |
| 连续两次只读快照一致 | 不适用（无文件）；两次 `Test-Path` 均为 False |

### 5.3 Windows ACL 说明

任务书要求"必须核实实际文件访问权限，不能仅凭 Unix `0600` 推断 ACL 安全"。由于当前无计数器文件，本轮**无法**核实其 ACL；且此前 S3-A 报告已书面记录"0o600 在 Windows 只映射只读位"这一未验证风险（R5）。待文件产生后再做 `icacls` 实测。

---

## 6. 原始与备份 SHA-256（未执行，记录源码基线）

### 6.1 未执行的校验

```text
SHA256(原始 JSONL)   == SHA256(备份 JSONL)          → 无文件，N/A
SHA256(原始 watermark) == SHA256(备份 watermark)     → 无文件，N/A
```

字节数、JSONL 行数、最大 seq、reserved 数量、已用额度、limit、备份时间：均无对象。

### 6.2 已记录的源码基线（供后续核对，防止核查期间被改动）

| 文件 | 字节 | 行数 | SHA-256 |
|---|---:|---:|---|
| `backend/cmd/llmprobe/run.go` | 17,430 | 507 | `55597D86A18F83804D16519C656CA482449D37D700DEFDE964D3D0EE5F84E5E2` |
| `backend/cmd/llmprobe/run_test.go` | 29,348 | 924 | `CB27810E8F55F8CC795F80A2B06B573E6813E525F072993A7CA1005600C52C7C` |
| `backend/cmd/llmprobe/main.go` | — | 64 | `FB4D1DB670DFA73137EA1F1C8FFE90CEEF47534FE171C323236DED0CCCF2F1FD` |
| `backend/cmd/llmprobe/transport.go` | — | 60 | `6EC53B249FD9412D630C0E1EFD4CD37452EB6D757013B7A0BC027B24650A1E1B` |
| `backend/internal/ai/callcounter/counter.go` | 19,253 | 651 | `503EE9C2ABC4D2668D1B33C140F63D8E4C23542EC48FF7D62EB11E65AB417547` |
| `backend/internal/ai/callcounter/counter_test.go` | 45,757 | 1398 | `F40519178089434543E5C7822B29FCEC6E60A7EB411F63AF77638F4BFCCF01FD` |

### 6.3 锚点字段（v2，按用户 2026-11-22 审查意见加强）

原计划的 11 个字段不足以表达「文件不存在」与「已备份空文件」的区别。现改为下列 20 字段，核心语义是：**`N/A` 不是有效的文件校验值**，它只表示「该文件不存在、无法计算」；一旦首次 `Reserve` 创建计数器，必须立即重新生成带真实 SHA-256 的文件锚点，此后不得再出现 `N/A`。

```json
{
  "checkedAt": "2026-11-22T20:52:28+08:00",
  "counterPath": "D:\\GoLand_workspace\\Projects\\ai_health\\backend\\.tmp\\step5_s3_calls.jsonl",
  "counter_state": "absent",
  "cwd": "D:\\GoLand_workspace\\Projects\\ai_health\\backend",
  "event": "initial_empty_baseline",
  "jsonlBytes": 0,
  "jsonlSha256": "N/A",
  "jsonl_exists": false,
  "limit": 200,
  "limitBasis": "run.go:33 defaultTotalLimit=200；main.go -total-limit 默认 200",
  "lineCount": 0,
  "llmprobe_running": false,
  "lockPath": "D:\\GoLand_workspace\\Projects\\ai_health\\backend\\.tmp\\step5_s3_calls.jsonl.lock",
  "lock_exists": false,
  "maxSeq": 0,
  "sha256Status": "not_applicable_file_absent",
  "used": 0,
  "watermarkPath": "D:\\GoLand_workspace\\Projects\\ai_health\\backend\\.tmp\\step5_s3_calls.jsonl.watermark",
  "watermarkSha256": "N/A",
  "watermark_exists": false
}
```

- **锚点自身 SHA-256**（对除 `anchorSha256` 外的全部字段，按键名排序、2 空格缩进、UTF-8 字节计算）：`12C1BBC54E44E5B726EF84B59F0B80505AED3E660CA398342A31EC4BBE6E0CD6`。这是**草案值**——实际落盘时 `checkedAt` 会变化，必须重新计算，并在同一锚点文件内记录该值。
- 落盘前须在目标位置**再次执行同一组检查**（三文件存在性、llmprobe 进程、CWD、实际 `-total-limit`），用新的 `checkedAt` 与新的 `anchorSha256` 覆盖草案；不得直接照抄本报告中的时间戳。
- `counterPath` / `watermarkPath` / `lockPath` 依据 `counter.go:159`（`path + watermarkSuffix`）与 `counter.go:49-50`（`.watermark` / `.lock`）；`counterPath` 相对 CWD，故必须同时记录 `cwd`。
- `limitBasis`：`run.go:33` `defaultTotalLimit = 200`，`main.go` 的 `-total-limit` 默认取该常量；若以其它 `-total-limit` 启动，`limit` 必须按实际值记录。
- 锚点不得包含 API Key、Authorization、请求正文、用户健康数据（本锚点只有路径、计数与摘要）。
- 锚点必须保存在**独立于备份文件**的可信位置；仅与备份同目录不构成防回滚锚点。
- `event` 取值集合：`initial_empty_baseline`（首调用前、计数器不存在）、`pre_s3c_baseline`（文件已存在时的首调用前）、`post_call`（每次真实调用后）、`pre_restore`（恢复前）、`post_restore`（恢复后）。

---

## 7. 独立锚点位置（已建立；候选方案与执行结果）

| 项目 | 结果 |
|---|---|
| 独立于备份的可信位置 | **已指定并创建**（用户 m05517 固定路径）：`D:\ai_health_ops\s3b3_anchor\` |
| 是否已保存任何锚点 | **是**：`empty-baseline.json` + `empty-baseline.json.sha256`（§16） |
| 当前防回滚保护状态 | **本机跨盘锚点已建立**；仍缺离线介质，故不宣称具备完整离线防回滚保护（§7.3） |

### 7.1 当前可用物理介质（实测 2026-11-22T20:52）

| 盘符 | 已用 | 空闲 | 说明 |
|---|---:|---:|---|
| `C:` | 86.80 GB | 113.30 GB | 系统盘；`C:\Users\32951\OneDrive` 目录不存在（未启用云同步） |
| `D:` | 157.10 GB | 594.40 GB | **仓库所在盘**（`D:\GoLand_workspace\Projects\ai_health`） |

结论：本机仅有 C:、D: 两块磁盘（无外接移动硬盘/U 盘挂载）。因此「与备份不同磁盘」最多只能做到 C: 与 D: 分离；更强的独立性仍需纸质抄录、密码管理器或手机拍照等离线介质。

### 7.2 候选方案（需用户选定；本轮未创建任何目录、未写入任何锚点）

| 方案 | 备份目录（仓库外） | 锚点位置（独立于备份） | 独立性评估 |
|---|---|---|---|
| **S1（推荐）** | `C:\Users\32951\ai_health_ops\s3b3_backup\` | `D:\ai_health_ops\s3b3_anchor\empty-baseline.json` | 备份在 C:、锚点在 D:，且都与仓库分离；不同盘、不同父目录 |
| S2 | `D:\ai_health_ops\s3b3_backup\` | `C:\Users\32951\ai_health_ops\s3b3_anchor\` | 与仓库同盘（单盘故障域相同），仅目录分离 |
| **S3（最强）** | S1 或 S2 之一 | 纸质抄录锚点 SHA-256 + 关键计数，或密码管理器条目 | 完全离线，不受本机磁盘故障/勒索软件影响 |

共同约束：均位于 Git 仓库之外、不在项目 `.tmp` 下、不在云同步目录（已核实 OneDrive 未启用）；`C:\` 根目录直接写入可能需要管理员权限，故 S1 选择用户 profile 下的路径。

未执行说明（撰写 §7 时）：按用户 m05471「不会替你猜测磁盘路径，也不会自行创建备份目录」，当时**未创建任何目录、未落盘任何锚点文件**。2026-11-22T21:05 用户 m05517 给出固定路径并授权后已执行，结果见 §7.3 与 §16。

---

### 7.3 实际执行结果（2026-11-22T21:05，授权 m05517）

| 项目 | 结果 |
|---|---|
| 备份目录 `C:\Users\32951\ai_health_ops\s3b3_backup\` | 创建成功，当前为空（0 个文件） |
| 锚点目录 `D:\ai_health_ops\s3b3_anchor\` | 创建成功 |
| 锚点文件 `empty-baseline.json` | 951 字节，UTF-8，2 空格缩进，键名排序，LF |
| 锚点 SHA-256 | `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787` |
| sidecar `empty-baseline.json.sha256` | `<sha256>  empty-baseline.json`，与重读摘要一致 |
| 独立性 | 备份在 C:、锚点在 D:，两者均在 Git 仓库外；**同一台电脑** |

风险与限制：

- 跨盘只解决单盘故障/误删，**不等于离线防回滚保护**：仍受同一台主机被入侵、勒索软件、同一用户权限被滥用影响。
- 建议用户把该 SHA-256 摘要另行抄录到独立介质（纸质 / 密码管理器 / 手机离线笔记），并在每次真实调用后按 §6.3 追加新锚点摘要。
- 备份目录为空是正确状态：当前不存在计数器文件，创建空 JSONL/watermark 会伪造「已备份」假象，故未创建。

---

## 8. 隔离恢复演练（未执行）

| 项目 | 结果 |
|---|---|
| 演练状态 | **未执行**：无外部备份可恢复 |
| 是否修改正式计数器 | 否（无文件、未执行 AcceptRestore） |
| 是否调用真实 Reserve/Generate/Complete | 否（0 次） |

待备份存在后的演练方案（按任务书 §7）：

1. 仅复制外部备份到**全新临时目录**（不得在正式计数器目录或正式备份目录上操作）；
2. 比对恢复文件 SHA-256 与锚点记录；
3. 校验 JSONL 完整性（末行换行、无半行、reserved 序号严格递增、result seq 等于预约 seq、同 callId 最多一条 result）；
4. 校验 watermark 与 JSONL 一致（`used`、`maxSeq`）；
5. 校验 reserved/result 配对；
6. 校验 used / maxSeq / limit 与锚点一致；
7. 用现有只读解析能力（`callcounter.Open` 读取 + `Used()`/`Entries()`）确认可被正确识别；必要时用 `WithLockWait` 指向临时目录。

禁止：为完成演练修改正式计数器、在正式路径执行 `AcceptRestore`、真实调用。若演练需要改生产计数器代码，立即停止并另行提任务书。

---

## 9. DeepSeek 官方模型与价格核查（2026-11-22 抓取）

### 9.1 官方来源

| 页面 | URL | 抓取结果 |
|---|---|---|
| 模型与价格（英文） | https://api-docs.deepseek.com/quick_start/pricing | HTTP 200 |
| 模型与价格（中文） | https://api-docs.deepseek.com/zh-cn/quick_start/pricing | HTTP 200 |
| 首次调用 / base_url | https://api-docs.deepseek.com/ | HTTP 200 |
| 思考模式开关 | https://api-docs.deepseek.com/guides/thinking_mode | HTTP 200 |
| 模型列表 | https://api-docs.deepseek.com/zh-cn/api/list-models.md | HTTP 200 |

### 9.2 模型身份

| 项目 | 官方取值 |
|---|---|
| 模型名 | `deepseek-flash`（官方脚注 (1)：旧名 `deepseek-v4-flash`、`deepseek-v4-flash-vision-exp` 仍被接受，但对应模型已下线，请求由 V4.1-Flash 提供并按 Flash 计价） |
| **模型版本** | **`DeepSeek-V4.1-Flash-1017`**（另有 `deepseek-v4-pro` = `DeepSeek-V4-Pro-0813`） |
| Base URL（OpenAI 格式） | `https://api.deepseek.com` |
| Base URL（Anthropic 格式） | `https://api.deepseek.com/anthropic` |
| Chat 端点 | `https://api.deepseek.com/chat/completions` |
| 上下文 / 输出上限 | 1M / 最大 384K |
| 思考模式 | 「支持非思考与思考模式（**默认**）」，默认 effort = `high` |
| 思考开关（OpenAI 格式） | `{"thinking": {"type": "enabled/disabled"}}` |

结论：**模型别名未变，底层版本为 DeepSeek-V4.1-Flash-1017**（不能假定底层模型版本未变——本轮已记录具体版本串）。探针固定 `deepseek-flash`，与官方当前模型名一致。

### 9.3 Base URL 口径（已定稿：不带 `/v1`）

| 来源 | 写法 | 判定 |
|---|---|---|
| 任务书 §8.1（旧） | `https://api.deepseek.com/v1` | 历史写法，后续不再沿用 |
| 探针 `main.go:13`（现行） | `https://api.deepseek.com` | **定稿口径**；`run.go:311` `validateTarget` 会拒绝 `/v1` |
| 官方文档（2026-11-22 抓取） | `https://api.deepseek.com`；chat 端点 `https://api.deepseek.com/chat/completions` | 与探针一致 |

决定（依据用户 m05471 §三）：**后续文档统一写 `https://api.deepseek.com`（不带 `/v1`）**，不为迁就旧任务书修改已通过测试的探针代码。

- 历史报告（`phase6-step5-s3b-preflight-review.md`、`phase6-step5-preflight-review.md`、`phase6-step0-rag-architecture-review.md`）中出现的 `/v1` 是当时基线记录，**保留不改**（历史不可篡改）。
- 仓库通用 provider preset（`backend/internal/config/config.go:115`）仍为 `https://api.deepseek.com/v1` + `deepseek-chat`，属另一用途（AIService 配置），本轮不动；仅在 `README.md` / `docs/ai.md` 的 provider 表下方补口径脚注说明探针约定。

### 9.4 价格（USD / 1M tokens）

| 项目 | 空闲时段（off-peak） | 高峰时段（peak） |
|---|---:|---:|
| 输入（缓存命中） | $0.003 | $0.006 |
| 输入（缓存未命中） | $0.15 | **$0.30** |
| 输出 | $0.60 | **$1.20** |

- 高峰时段：**UTC 01:00–04:00 与 06:00–10:00，周一至周五，不含中国法定节假日**；其余时间（含周末与节假日全天）为空闲时段，价格减半。
- 人民币页同口径：输入未命中空闲 1 元 / 高峰 2 元；输出空闲 4 元 / 高峰 8 元。

---

## 10. 输入、输出与调用次数限制核查

| 参数 | 要求 | 实现位置 | 实际值 | 结论 |
|---|---|---|---|---|
| Provider | `deepseek` | `run.go:43`、`main.go:43`、`validateTarget` `run.go:305-306` | `deepseek`（非法值直接拒绝） | 通过 |
| Model | `deepseek-flash` | `run.go:44`、`main.go:44`、`run.go:308-309` | `deepseek-flash`（强制相等） | 通过 |
| Base URL | 官方端点 | `main.go:13`、`run.go:311-313` | `https://api.deepseek.com` | 通过（口径差异见 §9.3） |
| Thinking | `disabled` | `run.go:259` `Thinking: &llm.ThinkingConfig{Type: llm.ThinkingDisabled}` | 显式 disabled | 通过（官方默认 enabled，故必须显式） |
| 单轮请求数 | ≤ 5 | `run.go:32`、`:211-212`（`calls` 被钳制到 `RunLimit`） | 5 | 通过 |
| 累计请求数 | ≤ 200 | `run.go:33`、`:195` `CounterOpener(path, TotalLimit)` | 200 | 通过 |
| 输入上界 | ≤ 300 | `run.go:39`、`:178-193` | 300（UTF-8 字节域上界） | 通过 |
| 输出 max_tokens | 1200 | `run.go:37`、`:257` | 1200 | 通过 |
| 单轮预算 | $0.02 | `run.go:34`、`:222-224` | $0.02 | 通过 |
| 累计预算 | $0.50 | `run.go:35`、`:227-228` | $0.50 | 通过 |
| 自动重试 | 0 | 未实现重试循环；`Reserve→Generate→Complete` 各一次 | 0 | 通过 |

补充说明：
- 输入闸门是**发送前保守上界**（`64 + Σ(len(UTF8)+32)`），不是服务端验证过的精确 token 数；本报告不声称它等于真实 token 数。
- 固定探针共 3 条（纯文本连通、JSON 模式、一般健康问答），`probeMessages` 仅在 `System` 非空时追加 system 消息，固定探针的 `System` 为空 → **未增加 System Prompt、历史消息或其他请求内容**。

---

## 11. 预算复核（峰时、缓存未命中保守价）

公式：

```text
input_cost  = input_tokens  × input_price  / 1,000,000
output_cost = output_tokens × output_price / 1,000,000
total_cost  = input_cost + output_cost
```

代入官方 2026-11-22 峰时未命中价（$0.30 / $1.20）：

```text
300  × $0.30 / 1,000,000 = $0.00009
1200 × $1.20 / 1,000,000 = $0.00144
单次最坏            = $0.00153

5 次   = $0.00765  ≤ $0.02   → 通过
200 次 = $0.306    ≤ $0.50   → 通过
```

- 与既有历史假设完全一致，**无需调整预算**。
- 若实际为高峰输出超限或 usage 显示更高 token 数，仍可能超出单次估算；探针以 `usage` 核对（缺 usage 记 `usage 未返回，无法核实`，不虚构用量）。
- 若执行当日官方价格变化导致超限：必须停止并提交新预算方案，**不得自行提高上限**。

---

## 12. 网络与重试安全核查

依据 `backend/cmd/llmprobe/transport.go:27-47` 与 `backend/internal/ai/llm/openai.go`：

| 要求 | 实现 | 结论 |
|---|---|---|
| 禁止自动代理回退 | `Proxy: nil`（不读 `HTTP_PROXY/HTTPS_PROXY`） | 通过 |
| 禁止 HTTP 自动重试 | `ForceAttemptHTTP2=false` + `TLSNextProto` 空 map（不协商 h2，规避 GOAWAY/REFUSED_STREAM 的传输层重试与 body 重放） | 通过 |
| 禁止应用层重试 | 探针无重试循环，单次 `Generate` | 通过 |
| 禁止重定向后再次发送 | `CheckRedirect` 返回 `http.ErrUseLastResponse` | 通过 |
| 禁止自动补发 | `DisableKeepAlives=true` + 上述三项 | 通过 |
| 单次 Reserve 对应最多一次 Generate | `run.go:239` Reserve → `:250` Generate，一比一 | 通过 |
| 失败调用不退还额度 | `counter.go` 只追加、无释放 API；`Complete` 写 `failed/unknown` 仍占额度 | 通过 |
| Complete 失败必须停止、不得再请求 | `run.go:275` 后写报告并以非零码退出，无重发路径 | 通过 |
| 超时分层 | 连接 10s / TLS 10s / 响应头 15s / 整体 30s；单次请求 `context.WithTimeout` | 通过 |
| 响应体上限 | `maxResponseBytes = 1 << 20` | 通过 |

本轮未修改探针实现。

---

## 13. 测试结果

执行目录：`D:\GoLand_workspace\Projects\ai_health\backend`（Go 模块根）；环境 `GOTMPDIR/GOCACHE/TEMP/TMP` 指向项目内 `tmp_go_tmp` / `tmp_go_cache`。日志：`tmp_go_tmp/s3b3/*.log`。

| 命令 | 结果 | 耗时/数量 |
|---|---|---|
| `gofmt -l ./cmd ./internal` | 无输出（0 行） | — |
| `go test -count=1 -v ./internal/ai/callcounter/` | **PASS**，exit 0 | 31 个测试 PASS，`ok 3.085s` |
| `go test -count=1 -v -run TestCrossProcess ./internal/ai/callcounter/` | **PASS**，exit 0 | R6 两项，`ok 2.043s` |
| `go test -count=1 ./cmd/llmprobe/` | **PASS**，exit 0 | `ok 2.515s` |
| `go test -count=1 -v -run Thinking ./internal/ai/llm/` | **PASS**，exit 0 | `TestGenerateThinkingPayload`、`TestGenerateRejectsUnknownThinkingType`，`ok 1.159s` |
| `go test -count=1 ./internal/ai/llm/` | **PASS**，exit 0 | `ok 1.309s` |
| `go vet ./cmd/llmprobe/ ./internal/ai/llm/ ./internal/ai/callcounter/` | exit 0 | — |
| `go build ./...` | exit 0 | — |
| `git diff --check` | exit 0 | — |

未执行（如实声明）：
- **全量 `go test ./...`**：会触碰数据库相关包，按任务书禁止"可能触碰现有数据库的全量测试"。
- **`go test -race`**：当前环境 `CGO_ENABLED=0` 且无 gcc，报 `-race requires cgo`，不得记为通过。
- **真实 API 调用**：0 次。

---

## 14. 剩余风险

| 编号 | 风险 | 等级 | 说明 |
|---|---|---|---|
| B1 | 外部备份 / SHA-256 锚点 / 隔离恢复演练未执行 | **阻塞** | 计数器文件不存在，无对象；且外部备份目录与独立锚点位置未指定、执行未授权 |
| B2 | 独立锚点位置缺失 | **阻塞** | 防回滚保护尚未建立；仅将 SHA 与备份同目录不构成独立锚点 |
| R-W1 | 无计数器文件的 ACL 未核实 | 中 | 0o600 在 Windows 只映射只读位；文件产生后需 `icacls` 实测 |
| R-W2 | 掉电/磁盘故障持久性不可证 | 中（已书面接受） | S3-A 已接受 R1；本报告不宣称已验证 |
| R-G1 | JSON 转义使序列化字节 > `len(content)` | 低 | 32/64 结构余量为保守经验值，非严格证明 |
| R-G2 | 非正文参数未计入输入上界 | 低 | `model/temperature/max_tokens/response_format/thinking/stream` 不计 |
| R-P1 | 官方价格/模型为抓取快照 | 低 | 执行当日（S3-C）必须再次复核模型版本与价格；若变化需重新预算 |
| R-P2 | Base URL 口径与任务书字面不同 | 低 | 探针用官方 `https://api.deepseek.com`，任务书写 `/v1`；需用户在授权时确认 |
| R-P3 | 首次调用将创建计数器 | 设计如此 | 首次 Reserve 前若无基线锚点，则首轮 5 次调用的"调用前"状态将无从证明 |

---

## 15. 最终 GO / NO-GO 结论

**结论：NO-GO。**

已通过的部分（核查实质内容）：

- §3 计数器状态明确：空基线（不存在文件），无 lock、无损坏、无不一致；
- §9 官方模型与价格已核对：`deepseek-flash` → `DeepSeek-V4.1-Flash-1017`，峰时未命中 $0.30 / 输出 $1.20；
- §10 输入/输出/次数/Thinking 全部符合要求；
- §11 预算复核通过（$0.00153 / $0.00765 / $0.306）；
- §12 网络与重试安全全部符合；
- §13 全部指定非破坏性测试通过。

NO-GO 的 2 项阻塞（均为流程/前置条件，不是技术缺陷）：

| 阻塞 | 内容 | 闭合条件 |
|---|---|---|
| B1 | 无计数器文件 → §5 外部备份、§6 SHA-256 对比、§8 隔离恢复演练**无对象可执行** | **部分闭合**：空基线锚点已于 2026-11-22T21:05 落盘至独立位置、SHA-256 双次复核一致（§16）。**仍开放**：§5/§6/§8 需计数器文件实际存在后才能执行，恢复演练不得记为 PASS |
| B2 | 外部备份目录与独立锚点位置未指定 | **已闭合（本机跨盘部分）**：按用户 m05517 创建 `C:\Users\32951\ai_health_ops\s3b3_backup\`（空）与 `D:\ai_health_ops\s3b3_anchor\empty-baseline.json`（§16）；**离线介质锚点仍开放** |

Base URL 口径已按用户 m05471 §三 定稿（§9.3）：`https://api.deepseek.com`（不带 `/v1`），不再列为待确认项。

用户 m05471 已**接受本次 NO-GO 判定**（「接受 NO-GO 判定，S3-B3 暂不整体验收通过，但没有必要因此修改代码」），故本轮修订仅涉及报告与文档口径，**未修改任何代码**。

2026-11-22T21:05 按用户 m05517 完成空基线锚点落盘（§16）后，结论**仍为 NO-GO**：12 项验收中 §5（外部备份）、§6（原始/备份摘要对比）、§8（隔离恢复演练）无对象可执行。但阻塞性质已改变——不再是「位置未指定、未授权」，而是「尚无计数器文件可备份/可恢复」。首次真实调用产生计数器后，须立即按 §6 生成正式文件锚点、按 §5 备份、按 §8 演练，方可转 PASS；真实调用本身仍须 S3-C 单独授权。

**即使 S3-B3 全部转 PASS，也只代表"具备申请 S3-C 真实调用授权的条件"**，不代表已允许：配置 API Key、发送真实请求、执行 3–5 次连通性测试、修改 AIService、执行 RAG 真实模型评测、扩大累计调用次数。S3-C 必须另行明确授权。

---

## 16. 空基线锚点落盘执行记录（2026-11-22）

### 16.1 授权与时间

| 项目 | 值 |
|---|---|
| 授权来源 | 用户 m05517《S3-B3 空基线锚点落盘执行指令》 |
| 授权范围 | 创建仓库外备份目录、创建独立锚点目录、重新执行空基线检查、写入空基线锚点、计算并复核 SHA-256、更新本报告 |
| 授权不含 | S3-C 真实 API 调用、API Key 配置或读取、数据库操作、计数器代码修改、任何 Git 写操作（add/commit/push/reset/checkout/clean/stash） |
| 授权消息时间 | 2026-11-22T21:03:46+08:00 |
| 执行检查时间 | 2026-11-22T21:05:40+08:00 |
| 落盘时间 | 2026-11-22T21:05–21:06 |

### 16.2 执行前重新检查（21:05:40）

| 检查项 | 结果 |
|---|---|
| 实际 CWD | `D:\GoLand_workspace\Projects\ai_health\backend`（与探针 canonical 运行目录一致） |
| 仓库根目录 | `D:\GoLand_workspace\Projects\ai_health` 存在 |
| llmprobe 进程 | **0 个** |
| `backend\.tmp\step5_s3_calls.jsonl` / `.watermark` / `.lock` | 全部 **False** |
| 仓库根 `.tmp` 下同名三文件 | 全部 **False** |
| 仓库范围递归搜索 `step5_s3_calls*` | **0 命中** |
| 实际计数器路径 | `D:\GoLand_workspace\Projects\ai_health\backend\.tmp\step5_s3_calls.jsonl`；与 `main.go:23` 默认 `.tmp/step5_s3_calls.jsonl`（相对 CWD）一致 |
| 目标目录是否已存在 | 两个目标目录均不存在（本次全新创建） |
| 状态一致性 | 无文件、无有效 lock、无运行中探针、无状态不一致 → **空基线成立，继续执行** |

路径依据：`main.go:23` `-counter` 默认 `.tmp/step5_s3_calls.jsonl`（相对 CWD）；`main.go:25` `-total-limit` 默认取 `defaultTotalLimit`；`run.go:33` `defaultTotalLimit = 200`；`counter.go:49-50`、`:159` 决定 `.watermark` / `.lock` 后缀。

### 16.3 目录创建结果

| 目录 | 结果 |
|---|---|
| 备份目录 `C:\Users\32951\ai_health_ops\s3b3_backup\` | **创建成功**，当前为空（0 个文件） |
| 锚点目录 `D:\ai_health_ops\s3b3_anchor\` | **创建成功**，含 `empty-baseline.json` 与 `empty-baseline.json.sha256` |
| 是否创建空 JSONL / watermark 冒充备份 | **否**——当前无计数器文件，伪造空文件会使「已备份」判断失真；备份目录保持为空并在此说明原因 |

### 16.4 锚点文件

- 路径：`D:\ai_health_ops\s3b3_anchor\empty-baseline.json`
- 落盘字节：**951 字节**（UTF-8，2 空格缩进，键名排序，LF 换行，末尾 1 个换行）
- 字段完整性：**20 / 20**，无缺失、无多余字段（`checkedAt, counterPath, counter_state, cwd, event, jsonlBytes, jsonlSha256, jsonl_exists, limit, limitBasis, lineCount, llmprobe_running, lockPath, lock_exists, maxSeq, sha256Status, used, watermarkPath, watermarkSha256, watermark_exists`）
- 空基线断言：`event=initial_empty_baseline`、`counter_state=absent`、三个 `*_exists=false`、`jsonlBytes=0`、`lineCount=0`、`used=0`、`maxSeq=0`、`limit=200`、`jsonlSha256=N/A`、`watermarkSha256=N/A`、`sha256Status=not_applicable_file_absent`、`llmprobe_running=false` —— 全部匹配。`N/A` 只表示「文件不存在、无法计算」，**不表示 SHA-256 校验通过**。

落盘原文：

```json
{
  "checkedAt": "2026-11-22T21:05:40+08:00",
  "counterPath": "D:\\GoLand_workspace\\Projects\\ai_health\\backend\\.tmp\\step5_s3_calls.jsonl",
  "counter_state": "absent",
  "cwd": "D:\\GoLand_workspace\\Projects\\ai_health\\backend",
  "event": "initial_empty_baseline",
  "jsonlBytes": 0,
  "jsonlSha256": "N/A",
  "jsonl_exists": false,
  "limit": 200,
  "limitBasis": "run.go:33 defaultTotalLimit=200；main.go:23 -counter 默认 .tmp/step5_s3_calls.jsonl（相对 CWD）；main.go:25 -total-limit 默认取 defaultTotalLimit",
  "lineCount": 0,
  "llmprobe_running": false,
  "lockPath": "D:\\GoLand_workspace\\Projects\\ai_health\\backend\\.tmp\\step5_s3_calls.jsonl.lock",
  "lock_exists": false,
  "maxSeq": 0,
  "sha256Status": "not_applicable_file_absent",
  "used": 0,
  "watermarkPath": "D:\\GoLand_workspace\\Projects\\ai_health\\backend\\.tmp\\step5_s3_calls.jsonl.watermark",
  "watermarkSha256": "N/A",
  "watermark_exists": false
}
```

### 16.5 SHA-256 计算与复核（避免自引用）

1. 先写入不含自身摘要字段的完整 JSON（20 字段，无 `anchorSha256`，规避自引用）；
2. 对**落盘文件实际 UTF-8 字节**计算 SHA-256；
3. 将摘要写入独立 sidecar `empty-baseline.json.sha256`，内容为 `<sha256>  empty-baseline.json`；
4. **重新读取 JSON 文件字节**并再次计算 SHA-256；
5. 与 sidecar 记录的摘要比较；
6. 双次摘要一致，且 `JSON.parse` 成功、20 字段齐全、空基线断言值全部匹配。

| 项目 | 值 |
|---|---|
| 锚点 JSON SHA-256（落盘实际字节） | `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787` |
| sidecar 记录 | `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787  empty-baseline.json` |
| 重读重算 | `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787` |
| 复核结论 | **一致** |
| 草案摘要（§6.3 的 `12C1BBC5…`） | **已失效、未沿用**：`checkedAt`、`limitBasis` 等按本次实际值重写，摘要必须由实际落盘字节计算 |

### 16.6 独立性与风险

| 项目 | 结果 |
|---|---|
| 备份目录所在盘 | `C:` |
| 锚点文件所在盘 | `D:`（仓库本身亦在 D:） |
| 是否均在 Git 仓库之外 | 是（两者都不在 `D:\GoLand_workspace\Projects\ai_health` 内） |
| 同一台电脑 | **是**——两台目录同属本机，非离线介质 |

必须记录的残余风险：跨盘只覆盖「单盘故障 / 误删」，**不能宣称等价于离线防回滚保护**。同一台主机被入侵、勒索软件、同一用户权限被滥用时，C: 与 D: 的锚点与备份可能同时被篡改。建议用户后续把 `ab578d10…0787` 另行抄录到独立介质（纸质 / 密码管理器 / 手机离线笔记），并保留每次真实调用后的新锚点摘要。

### 16.7 尚未执行项（不得记为 PASS）

| 项目 | 状态 | 原因 |
|---|---|---|
| 外部备份（复制 JSONL + watermark） | **未执行** | 当前不存在计数器文件，无对象可备份；非失败 |
| 原始与备份 SHA-256 对比（§6.1） | **N/A** | 无文件 |
| 隔离恢复演练（§8） | **未执行（NO-EXEC）** | 无备份可恢复；**不得写成 PASS** |
| 离线独立锚点（防回滚增强） | **未执行** | 需用户选择离线介质后另行落盘 |

### 16.8 最终交付核对

| 项目 | 结果 |
|---|---|
| 两个目录创建 | 成功（备份目录 C:，锚点目录 D:） |
| 锚点 JSON 落盘 | 成功（951 字节） |
| 锚点 SHA-256 | `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787` |
| sidecar 复核 | 一致 |
| 20 字段完整性 | 完整（20/20，无缺失/多余） |
| 报告修改位置 | 本报告 §0、§7、§7.3、§15、§16、附录；另更新 `docs/README.md` 索引描述 |
| Git HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`，**未变** |
| 工作区变更统计 | 见 §16.9 |
| 真实 API 调用 | **0 次** |
| API Key 读取 | **0 次**（未读取任何 Key/环境变量值） |
| 数据库操作 | **0 次** |

### 16.9 工作区与 Git 状态（执行后实测）

| 项目 | 值 |
|---|---|
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（阶段内 0 次代码提交，执行前后未变） |
| 分支 | `main` |
| `git stash list` | 0 条 |
| `git diff --cached --name-only` | 0 项（staged 为空） |
| 工作区变更 | **135 项** = 46 项已跟踪修改（M）+ 89 项未跟踪新增（??） |
| `git diff --stat` | `46 files changed, 3761 insertions(+), 172 deletions(-)`（仅统计已跟踪文件，89 项新增未计入） |
| `git diff --check` | exit 0（无空白错误） |
| 仓库外新增（不计入 Git） | `C:\Users\32951\ai_health_ops\s3b3_backup\`（空目录）、`D:\ai_health_ops\s3b3_anchor\empty-baseline.json`（951B）及其 `.sha256` |
| Git 写操作 | **0 次**（未执行 add/commit/push/reset/checkout/clean/stash/restore） |

---

## 附录：操作声明

- 未配置、未读取、未输出、未要求提供 API Key；未修改任何 `AIH_*` 环境变量（仅检查名称存在性，10 个变量在 process/user/machine 三域均为 False）。
- 未调用 DeepSeek 或其他真实 LLM API（0 次）；未运行真实模式 llmprobe。
- 未连接、未修改任何数据库；未执行 Migration、Seed、SQL。
- 未修改 S3-A 计数器实现、AIService、LLM Client、Prompt、RAG、Rerank、Agent。
- 未删除/清空/重建/修复任何计数器文件，未删除任何 lock 文件（本就不存在）。
- 未执行任何 Git 写操作（add / commit / push / reset / checkout / clean / stash 均无）。
- 未安装或升级依赖；未修改模型、Token 上限、预算或调用次数。
- 本报告经 `docs/README.md` 索引登记（+1 行）；另在 `README.md` 与 `docs/ai.md` 的 provider 预置表下方各加 1 行 base_url 口径脚注（§9.3），未修改其他阶段文档。
- 本轮修订 A（2026-11-22 20:5x，依据用户 m05471 审查意见）只改报告与文档：加强空基线锚点字段、给出备份/锚点候选位置、定稿 base_url 口径。
- 本轮执行 B（2026-11-22T21:05，依据用户 m05517 授权）在仓库外创建 2 个目录（`C:\Users\32951\ai_health_ops\s3b3_backup\`、`D:\ai_health_ops\s3b3_anchor\`）并写入 `empty-baseline.json` 与 `.sha256`；仓库内仅改文档（本报告、`docs/README.md`），未改代码、配置、计数器与数据库，未调用 API。
- 未在仓库内创建任何备份/锚点副本；锚点与其 sidecar 只存在于 `D:\ai_health_ops\s3b3_anchor\`。
