# 第六阶段 Step 5 S3-C-002 离线验证报告（阶段 A/B/C）

- 文档编号：S3-C-002-OFFLINE
- 所属阶段：第六阶段 / Step 5 / S3-C
- 任务编号：S3-C-002（本报告只覆盖阶段 A/B/C）
- 关联前置任务：S3-C-001、S3-C-001-ARCHIVE（均已验收，本报告不改变其结论）
- 执行日期：2026-11-22（本地 UTC+8，证据中的时间为 UTC）
- Git 基线：HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`，分支 `main`
- 真实 API 调用：**0 次**
- 当前状态：**S3-C-002 离线准备完成，等待真实调用单独授权**（不得表述为 S3-C-002 整体完成）
- 阶段 D（1 次真实 DeepSeek 调用）**未授权、未执行**；未创建 `docs/phase6-step5-s3c-002-real-call-report.md`

本报告是 S3-C-002 阶段 A/B/C 的离线验证与证据归档记录，不替代 S3-C-001 原始执行报告与审计补充说明，不修改其任何证据文件。

---

## 1. 阶段 A：恢复验证器审计机制补强

### 1.1 新增文件与职责

本任务不覆盖、不删除 S3-C-001 期间的旧验证器；新增实现为独立目录，新旧关系如下。

| 文件 | 行数 | 字节 | SHA-256 | 职责 |
|---|---:|---:|---|---|
| `backend/cmd/s3c002verify/verify.go` | 497 | 16,942 | `5693e923e5b27246d0c372f26a7f69ab1696608537fc06299caa41f9b1eb07ec` | 独立验证器核心：只读解析演练目录 JSONL/watermark、独立重算水位校验和、判定数据一致性与配对规则、输出机器可读 JSON |
| `backend/cmd/s3c002verify/main.go` | 63 | 2,335 | `80c0cf15a1fd3d3d431a61faa4ad0afd39a39397d0b1a01f0217fa8b5c25c4b7` | 验证器 CLI：flag 解析、stdout 输出单个 JSON、按判定结果设置进程退出码 |
| `backend/cmd/s3c002verify/verify_test.go` | 549 | 16,589 | `2591582a76f257ce6fe71432808ebf6f7ad69082bf39343fad637ff784116b09` | 验证器 25 项测试：健康恢复、各类损坏数据、只读性 |
| `backend/cmd/s3c002verifyrun/runner.go` | 513 | 17,513 | `f17b02ddf72515ab15ac2737334bc16402d6a7e5562c75193f94c7bee8db3e72` | 父进程运行器：`exec.CommandContext` 实际执行验证器 EXE，独立捕获 `ProcessState.ExitCode()`，保存 stdout/stderr/退出码/汇总四类证据 |
| `backend/cmd/s3c002verifyrun/main.go` | 115 | 4,264 | `d19a9f92d797b9489fb99c9b2db2cd9a7952a483db8e6846a2cb6c2b801a815a` | 运行器 CLI：组装验证器参数、输出目录与超时 |
| `backend/cmd/s3c002verifyrun/runner_test.go` | 344 | 9,946 | `648703ab4bd824d45bb8c87bd3062ba0954de5cd26467027a6c331c53f68fe9f` | 运行器 14 项测试：真实退出码、超时、启动失败、证据保存失败 |

**新旧关系（必须保留的事实）**

- 旧验证器目录 `tmp_go_tmp\s3c001verify\` 原样保留、未被覆盖：
  - `main.go`：5,086 字节，SHA-256 `24b1c2e91308a8e9e0fd7c660e498d9b0712bfe6a5c67156fc0151c2d010711d`（S3-C-001 修复前旧版源码，未改动）
  - `s3c001verify.exe`：4,531,712 字节，SHA-256 `e5c33a7dffac2e3d2e58ff4512745d28dfff3fc1c95e1102f44e6427717e6a33`（S3-C-001 最终执行 EXE，未改动）
- 新验证器 `backend/cmd/s3c002verify/` 是**独立重实现**：不 import `internal/ai/callcounter`，自行定义记录结构与水位校验和算法（`sha256("maxSeq=<n>;used=<n>")`），避免复用被测实现、避免对演练目录写水位前滚。
- 本报告不表述“S3-C-001 验证器源码已修复/已完整归档”；S3-C-001 的源码可复现性保留事项仍按其审计补充说明记录。

### 1.2 验证器判定覆盖

验证器对演练目录执行以下检查（全部只读，不创建 lock、不写 watermark）：

**数据层与哈希**

- `jsonl_sha256_expected` / `jsonl_bytes_expected`：调用方给出的 JSONL 期望 SHA-256 与字节数（期望值为负数或 0 时不做比对，字节数期望值需 > 0 才比对）
- `watermark_sha256_expected` / `watermark_bytes_expected`：watermark 期望 SHA-256 与字节数
- `jsonl_tail_terminated`：JSONL 尾部换行完整
- `jsonl_parse_ok`：每行可解析、字段合法（callId 非空、seq>0、ts 为 RFC3339Nano、reserved 的 status/model/provider 合法、result 的 status 三选一）

**配对与唯一性**

- `pairing_complete`：孤儿 result、无结果 reservation、重复 callId 均为 0
- `reserved_seq_continuous`：reserved 行 seq 严格 +1 连续（允许起始非 1）
- **同一 callId 的 reserved 与 result 是允许的配对**，不算重复 callId；重复 reservation、无 reservation 的 result、同一 reservation 的重复 result 分别判失败

**水位与额度**

- `watermark_parse_ok`、`watermark_checksum_ok`（独立重算校验和）
- `watermark_matches_records`：`maxSeq == 记录中最大 seq` 且 `used == reserved 行数`；水位缺失或回退判失败
- `used_within_limit`、`remaining_non_negative`、`used_expected`、`max_seq_expected`
- `lock_absent`：演练目录中不得残留计数器锁文件

**溯源（provenance）**

- `verifierVersion` / `sourceRevision` / `sourceSha256` / `buildTime` 由 `-ldflags -X` 注入；任一为默认值 `unknown` 即判失败
- 验证器运行时用 `os.Executable()` 计算自身 `binarySha256`，可与调用方传入的 `-expected-binary-sha256` 比对

**退出码契约**：`0` 全部通过；`1` 数据检查失败；`2` 输入/配置错误（缺目录、缺必需文件、limit≤0 等）；`3` 执行异常（输出编码失败等）。

**只读性测试**：`TestVerifyDoesNotMutateDrillDir` 在验证前后比对演练目录 JSONL/watermark 的字节与目录项，证明验证器不写入演练目录。

### 1.3 退出码证据链与文件格式

运行器退出码契约（文档与证据解析共用同一映射）：

| 退出码 | 含义 |
|---:|---|
| 0 | 验证器实际退出码 0，且 stdout/stderr/退出码/结果四类证据全部保存成功、报告可解析且与进程状态一致 |
| 1 | 验证器判定失败，或实际退出码非 0 |
| 2 | 运行器输入/配置错误 |
| 3 | 执行异常：验证器启动失败、stdout 不可解析等 |
| 4 | 证据保存失败 |
| 5 | 验证器超时或被异常终止 |

运行器在验证器工作目录之外保存四个证据文件：

1. `verifier.stdout.txt`：验证器 stdout 原文（验证器只输出一行机器可读 JSON）
2. `verifier.stderr.txt`：验证器 stderr 原文（诊断信息）
3. `verifier.exitcode.json`：独立机器可读退出码证据，字段包括：
   - `schemaVersion`、`exitCode`（真实退出码）
   - `exitCodeSource`：正常为 `parent.ProcessState.ExitCode`；启动失败时为 `process_not_started` 且 `exitCode=-1`
   - `timedOut`、`startTime`、`endTime`、`durationMs`
   - `commandLine`（含完整参数）、`workingDir`、`verifierPath`、`verifierBinarySha256`
4. `runner.result.json`：汇总结果，字段包括验证器路径/哈希/参数、命令、起止时间、实际退出码、超时标记、四个证据路径、stdout/stderr 字节与 SHA-256、验证器 JSON 报告、逐项 `checks`、`allOk`、`runnerExitCode`、`error`

**关键机制（相对 S3-C-001 的补强）**

- 退出码来自父进程 `cmd.ProcessState.ExitCode()`，**不由 `allOk=true` 推断**
- `allOk` 只是核对项之一：若验证器 `allOk=true` 但真实退出码非 0，运行器判失败
- 若验证器实际退出码 0 但任一必要证据文件保存失败，运行器返回 4，不判 PASS
- 启动失败、超时、异常终止分别有独立退出码，且都会写出退出码证据（启动失败场景 source=process_not_started）
- `runner.result.json` 自身保存失败时，结果中 `allOk` 置 false、退出码置 4，不静默成功

### 1.4 端到端证据样例（隔离目录，无真实 API）

- 隔离演练目录：`tmp_go_tmp\s3c002_restore_drill_20261122_234246\`
  - 由 `callcounter` 在隔离目录内生成 2 次**人工构造**调用（模型名仅作文本字段，本地未发起任何 HTTP 请求）
  - `step5_s3_calls.jsonl`：885 字节，SHA-256 `f5fc08b4d005086b86979750e76d3e0e24ae67642b486e66a4c7ef11a53de24b`
  - `step5_s3_calls.jsonl.watermark`：100 字节，SHA-256 `27d5ddcf474220539ef6882add9978301080daaa87bd993e0143b5cbcb958be1`
- 构建产物：`tmp_go_tmp\s3c002build\s3c002verify.exe`、`tmp_go_tmp\s3c002build\s3c002verifyrun.exe`

**正向样例**：`tmp_go_tmp\s3c002_evidence\pass\`

- 运行器实际退出码 `0`、`allOk=true`、验证器退出码 `0`
- 证据文件（字节 / SHA-256）：
  - `runner.result.json`：5,935 / `0fe1198b7edf9439475672569d01cc118dd7c3d6542eba8dd023cb4c06cdd11e`
  - `verifier.exitcode.json`：1,030 / `52727bf12c472bbe45f6e2bfacf8921b368017dd6da35b2506a999524029eb40`
  - `verifier.stdout.txt`：3,608 / `7da871c2daa523f3c8e99f965cb74efa335b79c8cd4b1321f45eb0b7d7125ccc`
  - `verifier.stderr.txt`：0 / `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`
- `verifier.exitcode.json` 关键字段：`exitCode=0`、`exitCodeSource=parent.ProcessState.ExitCode`、`timedOut=false`、起止时间与 `durationMs=163`、完整命令行、`verifierBinarySha256=c4a5e705…2f84`
- 验证器报告关键字段：`verifierVersion=s3c002verify/1`、`sourceRevision=ef7859d6…6aa4`、`sourceSha256=fb762bdf…b732`、`binarySha256=c4a5e705…2f84`、`buildTime=2026-11-22T23:43:03Z`、`goVersion=go1.27.4`、`used=2`、`recordMaxSeq=2`

**负向样例**：`tmp_go_tmp\s3c002_evidence\fail_hash\`

- 人为把期望 JSONL SHA-256 改为全 0
- 验证器实际退出码 `1`，运行器实际退出码 `1`、`allOk=false`
- `verifier.exitcode.json` 同样记录 `exitCode=1`、`exitCodeSource=parent.ProcessState.ExitCode`，证明非 0 退出码被独立捕获
- 运行器 checks 中 `exit_code_zero=false`、`verifier_all_ok=false`

**只读核验**：两次运行前后，演练目录仍为两个文件，JSONL 与 watermark 的 SHA-256 均未变化，未产生 lock 文件。

### 1.5 阶段 A 测试覆盖

- 验证器 25 项测试（`backend/cmd/s3c002verify/verify_test.go`）：健康恢复（1/2 次调用）、期望哈希、JSONL SHA/字节不匹配、watermark SHA 不匹配、缺目录/缺文件/limit=0、不完整尾部、非法 JSON 行、孤儿 result、重复 seq、seq 缺口、重复 reservation、重复 result、篡改 watermark 校验和、watermark 回退、expected used/maxSeq 不匹配、残留 lock、只读性、溯源 unknown 失败、expected binary sha 不匹配
- 运行器 14 项测试（`backend/cmd/s3c002verifyrun/runner_test.go`，helper-process 模式）：正常 PASS、真实退出码 3 且 `allOk=true` 仍失败、`allOk=false` 且退出码 0 失败、stdout 不可解析、超时 300ms、报告 binarySha 不符、expected binary sha 不符、stderr 捕获、缺验证器、缺输出目录、stdout 证据打开失败、退出码证据保存失败、结果保存失败

---

## 2. 阶段 B：llmprobe stdout latencyMs 修复

### 2.1 修改文件与目的

| 文件 | 行数 | 字节 | SHA-256 |
|---|---:|---:|---|
| `backend/cmd/llmprobe/run.go` | 510 | 17,742 | `b0cd8f5f3fe1e29c3587cc13d0b13e7ca9ff04d7f753b96e572b9b7b130354c5` |
| `backend/cmd/llmprobe/run_test.go` | 1,027 | 32,846 | `724d720241fb7d9599e053680694d14838be34a5ceec864d32081a786ce8474d` |

- `run.go`：一次调用只测量一次延迟 `latency := time.Since(started)`；同一个 `latency.Milliseconds()` 同时写入计数器 `callcounter.Result{LatencyMS: …}` 与 stdout 调用报告。`writeCallReport` 签名增加 `latencyMS int64` 参数并赋值报告字段 `LatencyMS`，修复此前 stdout 报告未赋值导致 `latencyMs=0` 的缺陷。
- `run_test.go`：`fakeCounter` 记录最近一次 `Reservation` 与 `Result`，供断言；新增 `TestProbeStdoutLatencyMatchesCounter`，覆盖 6 个子测试：`success`、`http_401`、`http_429`、`http_500`、`timeout`、`generate_error`。

### 2.2 测试与验证结果

- 命令：`go test -count=1 -run TestProbeStdoutLatencyMatchesCounter ./cmd/llmprobe/`
- 结果：PASS（6/6 子测试 PASS，0.22s）
- 每个子测试断言：stdout 报告 `latencyMs > 0`、计数器 result `LatencyMS > 0`、两者相等、callId 与 reservation 一致；成功场景退出码 `0`，其余场景退出码 `7`（`exitCallFailed`）
- 行为约束：错误、超时、非 2xx 均按实际测量值记录，不使用固定值/默认 0/推测值；未修改计数器 reservation/result 语义；未引入自动重试；未发起真实 API 请求

---

## 3. 阶段 C：离线测试、构建与证据归档

### 3.1 测试与检查命令结果

| 命令 | 结果 |
|---|---|
| `go test -count=1 ./cmd/llmprobe/ ./cmd/s3c002verify/ ./cmd/s3c002verifyrun/ ./internal/ai/callcounter/ ./internal/ai/llm/` | 全部 PASS：llmprobe 2.960s / s3c002verify 0.962s / s3c002verifyrun 1.272s / callcounter 2.718s / llm 1.455s |
| 顶层测试数量 | llmprobe 31、s3c002verify 25、s3c002verifyrun 14、callcounter 31、llm 20（合计 121） |
| 定向延迟测试 | `TestProbeStdoutLatencyMatchesCounter` PASS（6 子测试，0.22s） |
| 跨进程 R6 测试 | `TestCrossProcessConcurrentReserveExhaustsQuota` PASS（A 成功 8 次、B 成功 12 次，序号 1..20 无重复）；`TestCrossProcessAbruptExitKeepsQuotaUnderContention` PASS（退出前序号 1..3，后续进程 4..8） |
| `go vet`（5 个包） | exit 0，无告警 |
| `go build`（5 个包） | exit 0 |
| `gofmt -l`（5 个包） | 输出为空（全部已格式化） |
| `git diff --check` | exit 0 |

**race 测试未执行**：本机 `CGO_ENABLED=0`，且 `gcc` 不在 PATH，`go test -race` 不可用。本报告**不声称 race 通过**，该项列为限制。

### 3.2 构建与可追溯性

- Go 工具链：`go version go1.27.4 windows/amd64`
- 构建时间（UTC）：`2026-11-22T23:43:03Z`
- 构建命令（验证器）：

  ```
  go build -trimpath -buildvcs=false -ldflags "-X main.verifierVersion=s3c002verify/1 -X main.sourceRevision=ef7859d655683f63aad939193440bad2ac6e6aa4 -X main.sourceSha256=fb762bdf951319547eb414e1c7dd9d8e3163ad278e3178d55348e20c9256b732 -X main.buildTime=2026-11-22T23:43:03Z" -o tmp_go_tmp\s3c002build\s3c002verify.exe ./cmd/s3c002verify
  ```

- 构建命令（运行器）：

  ```
  go build -trimpath -buildvcs=false -o tmp_go_tmp\s3c002build\s3c002verifyrun.exe ./cmd/s3c002verifyrun
  ```

- 验证器源码文件 SHA-256：
  - `backend/cmd/s3c002verify/main.go`：`80c0cf15a1fd3d3d431a61faa4ad0afd39a39397d0b1a01f0217fa8b5c25c4b7`
  - `backend/cmd/s3c002verify/verify.go`：`5693e923e5b27246d0c372f26a7f69ab1696608537fc06299caa41f9b1eb07ec`
  - `backend/cmd/s3c002verify/verify_test.go`：`2591582a76f257ce6fe71432808ebf6f7ad69082bf39343fad637ff784116b09`
- `sourceSha256` 计算口径（源码清单哈希）：
  - 对 `"main.go:<sha>\n" + "verify.go:<sha>\n"` 的 UTF-8 字节求 SHA-256 = `fb762bdf951319547eb414e1c7dd9d8e3163ad278e3178d55348e20c9256b732`
  - 该值同时注入验证器并在报告 JSON 中回显，运行器核对报告字段与运行时 EXE 哈希
- 验证器 EXE：`tmp_go_tmp\s3c002build\s3c002verify.exe`，4,521,984 字节，SHA-256 `c4a5e7050d71acbc3551e7bc7639d91fa3063986100f0fffc0345268c2492f84`
- 运行器 EXE：`tmp_go_tmp\s3c002build\s3c002verifyrun.exe`，4,775,424 字节，SHA-256 `ad839c9ab2aa888d41d71078294090b522deaa11a04073a3869602e6fb7d9a5e`
- 源码未提交说明：上述源码位于未跟踪目录，Git HEAD 不包含它们；因此以 `sourceRevision=HEAD` 作基线，并用未提交源码文件 SHA-256（`sourceSha256`）标识实际源码版本，不使用动态路径或不稳定工作区信息代替源码版本。

### 3.3 S3-C-001 原始证据未修改核验

以下对象在本任务执行后重新计算，字节数与 SHA-256 均与 S3-C-001/归档时的记录一致，未被修改、删除、移动或重命名。

| 对象 | 字节 | SHA-256 | 结论 |
|---|---:|---|---|
| `docs/phase6-step5-s3c-001-execution-report.md` | 26,903 | `f514188c76d90370422ca95ca9b01d31aff5dcd05acf8a05731757b347b1e322` | 未修改 |
| `docs/phase6-step5-s3c-001-audit-addendum.md` | 10,660 | `18ea67ac3c4c80991b8bdb14b7362c408878636c1a77e2914b46d89994745e86` | 未修改 |
| `D:\ai_health_ops\s3b3_anchor\empty-baseline.json` | 951 | `ab578d1024a5bc6483039d7b592631728f1cec4a5c656ecdf7e29310ace10787` | 未修改 |
| `D:\ai_health_ops\s3b3_anchor\empty-baseline.json.sha256` | 86 | `994f032e205f69a4c40026980f27ec13bd4dc9ffd8d4fa372ae80474a8b27e23` | 未修改 |
| `D:\ai_health_ops\s3b3_anchor\s3c-001-call-001.json` | 3,701 | `8eaa2fb968c59d5e0787099d212e044a7eb8e4c6b77402f1a2aa516b8ce35f2b` | 未修改 |
| `D:\ai_health_ops\s3b3_anchor\s3c-001-call-001.json.sha256` | 88 | `df9f9ac6fbe494d8e7d5b18eda1279cda82dc5a39eaafc68170f49c64e308de2` | 未修改 |
| `C:\Users\32951\ai_health_ops\s3b3_backup\s3c-001-call-001\step5_s3_calls.jsonl` | 442 | `fdba3eb53ddf3f0ce8eb4f41118ce47d54641962170211845f3f63590eaba908` | 未修改 |
| `C:\Users\32951\ai_health_ops\s3b3_backup\s3c-001-call-001\step5_s3_calls.jsonl.watermark` | 100 | `d4cde7c472396a19336e76d214a5bd88274e1b8cdf26dd1c6771a0d88a9c1ca8` | 未修改 |
| 生产计数器 `backend\.tmp\step5_s3_calls.jsonl` | 442 | `fdba3eb53ddf3f0ce8eb4f41118ce47d54641962170211845f3f63590eaba908` | 未修改（与备份一致） |
| 生产计数器 `backend\.tmp\step5_s3_calls.jsonl.watermark` | 100 | `d4cde7c472396a19336e76d214a5bd88274e1b8cdf26dd1c6771a0d88a9c1ca8` | 未修改（与备份一致） |
| 生产计数器 lock `backend\.tmp\step5_s3_calls.jsonl.lock` | — | — | 不存在（未产生） |
| 旧验证器 `tmp_go_tmp\s3c001verify\main.go` | 5,086 | `24b1c2e91308a8e9e0fd7c660e498d9b0712bfe6a5c67156fc0151c2d010711d` | 未覆盖、未修改 |
| 旧验证器 `tmp_go_tmp\s3c001verify\s3c001verify.exe` | 4,531,712 | `e5c33a7dffac2e3d2e58ff4512745d28dfff3fc1c95e1102f44e6427717e6a33` | 未覆盖、未修改 |
| S3-C-001 演练目录 JSONL（2 文件） | 442 / 100 | `fdba3eb5…a908` / `d4cde7c4…1ca8` | 未修改 |
| S3-C-001 演练日志 `tmp_go_tmp\s3c001_restore_drill_20261122_222219_verifier.log` | 810 | `cb836b832fdb4af78f9634784b7cc9d461e3f4361e1db80e59949d237d596293` | 未修改 |

### 3.4 Git 状态

- `git rev-parse HEAD`：`ef7859d655683f63aad939193440bad2ac6e6aa4`
- 分支：`main`
- staged：0
- modified（已跟踪）：46 个，均为本任务之前的历史工作区改动（`git diff --stat` 显示 46 files changed, 3763 insertions(+), 172 deletions(-)），**不归因于本任务**
- untracked：94 条（含本报告）；其中本任务新增为 `backend/cmd/s3c002verify/`、`backend/cmd/s3c002verifyrun/` 两个目录与 `docs/phase6-step5-s3c-002-offline-verification-report.md`；`backend/cmd/llmprobe/` 目录在本任务前即未被跟踪（阶段 B 修改的 `run.go`、`run_test.go` 位于该未跟踪目录内，Git 状态无法体现其增量，故以文件 SHA-256 与测试结果留证）
- `git diff --stat` 中无本任务新增/修改的已跟踪文件；`docs/README.md` 在本任务前已是修改状态（历史未提交 diff），本任务只追加 1 行索引
- `git diff --check`：exit 0
- 本任务未执行任何 Git 写操作（add/commit/push/reset/checkout/switch/clean/stash/restore 等均未执行）

### 3.5 未完成事项与限制

1. **race 测试未执行**：本机 `CGO_ENABLED=0` 且无 `gcc`，不得声称 race 通过。
2. **阶段 B 修改的文件位于未跟踪目录**（`backend/cmd/llmprobe/`），Git diff 无法呈现其增量，以 SHA-256 与测试结果留证。
3. **验证器只覆盖离线文件层判定**：JSONL/watermark/配对/额度/溯源，不覆盖数据库、Redis、真实调用链路。
4. **新旧验证器关系**：S3-C-001 旧验证器源码仍为修复前版本且随 `backend\tmp_s3c001verify` 清理丢失；本任务新增的独立验证器不等同于“补回”旧验证器源码，也不改变 S3-C-001 的源码可复现性保留事项结论。
5. **工具链限制**：`go.exe` 不能直接在 `backend` 源码目录写文件（Access denied），`gofmt -w` 不可用；格式化通过输出到临时目录再写回完成，已用 `gofmt -l` 空输出复核。
6. **阶段 D 未授权**：1 次真实 DeepSeek 调用尚未申请独立授权；本报告不构成其授权；未创建 `docs/phase6-step5-s3c-002-real-call-report.md`。

### 3.6 结论

- 阶段 A/B 全部测试通过；S3-A counter 回归（31 项，含 2 项跨进程）通过；`go build`/`go vet`/`gofmt`/`git diff --check` 通过
- 验证器源码与 EXE 可追溯（源码 SHA-256、清单哈希、EXE SHA-256、构建命令、Go 版本、构建时间）
- 退出码有独立证据（`verifier.exitcode.json`，来源 `parent.ProcessState.ExitCode`），`allOk=true` 不能替代真实退出码
- stdout `latencyMs` 已与计数器 result 一致（6 项子测试）
- S3-C-001 原始证据未修改
- 无真实 API 调用、无数据库/Redis 操作、无 Git 写操作

**结论：S3-C-002 离线准备完成，等待真实调用单独授权。** 本阶段不将 S3-C-002 标记为整体完成，也不进入阶段 D、第二次真实调用、批量评测、AIService 联调或 Step 5 后续阶段。

---

## 4. 安全与授权确认

| 项目 | 确认 |
|---|---|
| 真实 API 调用 | 0 次（未启动 llmprobe，未发起任何 HTTP 请求到真实 Provider） |
| API Key 明文读取/写入 | 未读取、未写入、未记录 |
| 数据库 / Redis | 未连接、未操作 |
| Migration / Seed | 未执行 |
| Git 写操作 | 0 次 |
| S3-C-001 原始报告/审计补充说明 | 未修改 |
| 空基线锚点、调用后锚点及 sidecar | 未修改 |
| C 盘正式备份 | 未修改 |
| 生产计数器 JSONL/watermark/lock | 未修改、未产生 lock |
| S3-A 计数器实现 | 未修改 |
| LLM Client Thinking 机制 / AIService / RAG / Agent / 前端 | 未修改 |
| 真实调用报告 | 未创建（阶段 D 未授权） |

本报告仅为 S3-C-002 阶段 A/B/C 的离线验证与证据归档，不构成阶段 D 或任何后续真实调用的授权。
