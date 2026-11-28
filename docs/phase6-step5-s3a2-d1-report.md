# 第六阶段 Step 5 S3-A2 · D1 实施报告

| 项 | 内容 |
| --- | --- |
| 状态 | **已实施，等待审核**（实现授权 m04469；§7 于 2026-11-22 按 R2 修订任务书重写；不进入 S3-B） |
| 日期 | 2026-11-22 |
| 授权 | m04469：按 H1–H4 改 `counter.go`、按 T1–T8 改 `counter_test.go`、保留 23 项与 R6 两项、交报告与索引；追加 R2 强制断言；D3 不得顺带修改 |
| 基线 | HEAD `ef7859d655683f63aad939193440bad2ac6e6aa4`；`counter.go` 18,300 B / 630 行 / sha256 `7e5ccfb9…d3f5121cb`；`counter_test.go` 35,043 B / 1088 行 / sha256 `335e5b30…882ad8f43` |
| 改动后 | `counter.go` 19,253 B / 651 行（+22/-1）；`counter_test.go` 45,757 B / 1398 行（+310/-0）；31 个测试函数 |

## 0. 结论

D1 已按清单落地：JSONL 非空 + 水位缺失时，`Open`/`Used`/`Entries`/`Reserve`/`Complete`/`AcceptRestore` 全部 fail-closed（错误同时满足 `errors.Is(err, ErrWatermarkMissing)` 与 `errors.Is(err, ErrCorrupt)`），且不写 JSONL、不建水位、不残留锁；0 字节 JSONL 与双缺失仍按清单放行；`AcceptRestore` 的降额度行为（D3）一字未动。31 项测试 `-count=1`/`-count=3` 全绿，R6 两项 `-count=5` 全绿；gofmt/build/vet 全绿；`-race` 因 cgo 不可用**未执行**。

## 1. 范围与两处偏差（已如实列出）

| # | 偏差 | 原因 | 影响 |
| --- | --- | --- | --- |
| 1 | `counter_test.go` 的 import 块新增 1 行 `"crypto/sha256"`（清单写「不改 import 块」） | T1/T4/T5 要求文件哈希断言；同包无哈希工具，纯追加测试无法在无该导入的情况下计算 SHA-256 | 仅测试文件、仅 1 行；未改任何既有测试 |
| 2 | H2 的 `fmt.Errorf` 由清单中的 3 行折叠为 2 行（格式串与参数分开） | 清单把 H4 记为 6 行，实际守卫是 7 行；不折叠则总计 +23/-1，越过「+20~22 / -1」预算 | 语义与文案完全一致；总量回到 +22/-1 |

除此之外未超出 H1–H4，未改数据格式、锁、追加语义，未删除任何导出符号（新增了导出符号 `ErrWatermarkMissing`）。

## 2. 实际 diff

文件为未跟踪状态，故用「哈希已核对的基线副本」做 `git diff --no-index`；基线副本复算 sha256 与 §0 基线一致（18,300 B / `7e5ccfb9…`）。

```diff
--- a/backend/internal/ai/callcounter/counter.go
+++ b/backend/internal/ai/callcounter/counter.go
@@ -61,6 +61,8 @@ var (
 	ErrRollback = errors.New("callcounter: 计数器记录少于水位，疑似回滚")
 	// ErrInvalid 表示调用参数非法。
 	ErrInvalid = errors.New("callcounter: 参数非法")
+	// ErrWatermarkMissing 表示记录非空但水位文件缺失；D1 规则下必须 fail-closed。
+	ErrWatermarkMissing = errors.New("callcounter: 水位文件缺失但记录非空")
 )

 // Record 是 JSONL 中的一行。
@@ -342,6 +344,13 @@ func (c *Counter) AcceptRestore(confirmedUsed int) error {
 	if err != nil {
 		return err
 	}
+	wm, err := c.readWatermark()
+	if err != nil {
+		return err
+	}
+	if wm == nil && len(records) > 0 {
+		return c.missingWatermarkError(len(records))
+	}
 	used := 0
 	for _, rec := range records {
 		if rec.Kind == KindReserved {
@@ -366,6 +375,14 @@ type snapshotState struct {
 	resultByID   map[string]int
 }

+// missingWatermarkError 构造 D1 fail-closed 错误。
+// 同时包装 ErrWatermarkMissing 与 ErrCorrupt：前者供调用方区分处置，
+// 后者保持「损坏需人工介入」这一既有语义不变。
+func (c *Counter) missingWatermarkError(recordCount int) error {
+	return fmt.Errorf("%w: %w: 计数器 %s 有 %d 条记录但缺少水位文件 %s（拒绝自动重建；须从备份成对恢复或经锚点核验后人工重建水位）",
+		ErrWatermarkMissing, ErrCorrupt, c.path, recordCount, c.watermarkPath)
+}
+
 func (c *Counter) snapshot() (*snapshotState, error) {
 	records, maxSeq, err := c.readRecords()
 	if err != nil {
@@ -389,7 +406,11 @@ func (c *Counter) snapshot() (*snapshotState, error) {
 	if err != nil {
 		return nil, err
 	}
-	if wm != nil {
+	if wm == nil {
+		if len(records) > 0 {
+			return nil, c.missingWatermarkError(len(records))
+		}
+	} else {
 		if st.used < wm.Used || st.maxSeq < wm.MaxSeq {
 			return nil, fmt.Errorf("%w: 文件 used=%d maxSeq=%d，水位 used=%d maxSeq=%d",
 				ErrRollback, st.used, st.maxSeq, wm.Used, wm.MaxSeq)
```

测试文件：`310 插入 / 0 删除`，全部为追加；既有 23 个测试函数与全部 helper 未改动。新增内容：

| 类型 | 名称 |
| --- | --- |
| 辅助 | `fileSHA256`、`listDir`、`mustBeAbsent`、`writeWatermarkForTest`、`assertJSONLUnchanged` |
| 测试 | `TestMissingWatermarkNonEmptyJSONLFailsClosed`（T1） |
| 测试 | `TestMissingWatermarkZeroByteJSONLAllowed`（T2） |
| 测试 | `TestEmptyCounterWithoutAnyFilesAllowed`（T3） |
| 测试 | `TestWatermarkDeletedAfterOpenFailsClosed`（T4） |
| 测试 | `TestAcceptRestoreRejectsMissingWatermark`（T5） |
| 测试 | `TestManualRebuildWatermarkRestoresQuota`（T6，含 2 个子用例） |
| 测试 | `TestWatermarkZeroUsedWithMissingJSONLAllowed`（T7） |
| 测试 | `TestWatermarkPresentJSONLMissingRollback`（T8） |

## 3. H1–H4 对照（改动后行号）

| Hunk | 清单要求 | 实际位置 | 结果 |
| --- | --- | --- | --- |
| H1 | 导出哨兵并加注释 | `counter.go:64-65`，`ErrInvalid` 之后、`var` 块闭合前 | +2 行，与清单一致 |
| H2 | `missingWatermarkError` helper | `counter.go:378-385`（`snapshotState` 与 `snapshot` 之间） | +8 行（含 1 空行），格式串折叠为 2 行 |
| H3 | `snapshot` 改为 `wm == nil` 判定 | `counter.go:410-414`，原 `if wm != nil` 改为 `else` | -1/+5；回滚与前滚分支逐字保留 |
| H4 | `AcceptRestore` 守卫 | `counter.go:347-353`，`used := 0`（:354）之前 | +7 行（实测比清单多 1 行） |

## 4. 判定顺序（与清单 §5 一致）

### 4.1 `snapshot`（`:387`）

| 步 | 行号 | 行为 |
| --- | --- | --- |
| 1 | :388 | `readRecords()`：损坏/半行/序号问题先报 `ErrCorrupt` |
| 2 | :392-405 | 构建 `st`（used/maxSeq/两索引） |
| 3 | :406 | `readWatermark()`：水位非法仍报 `ErrCorrupt` |
| 4 | :410-413 | **P1**：`wm == nil && len(records) > 0` → 立即返回缺失错误 |
| 5 | :414-425 | 否则进入原 `else`：回滚检查 → 前滚写水位 |
| 6 | :426 | `return st, nil` |

### 4.2 `AcceptRestore`（`:330`）

| 步 | 行号 | 行为 |
| --- | --- | --- |
| 1 | :331 | `confirmedUsed < 0` → `ErrInvalid` |
| 2 | :334-340 | 进程内锁 + 独占文件锁 |
| 3 | :341 | `readRecords()`，损坏优先 |
| 4 | :347-350 | `readWatermark()`，读取/校验失败原样返回 |
| 5 | :351-353 | **P2**：`wm == nil && len(records) > 0` → 立即返回，**不比对、不写水位** |
| 6 | :360-366 | 原比对与上限校验（未改） |
| 7 | :367 | 原 `writeWatermark`（未改，D3 行为保留） |

## 5. 错误包装

`missingWatermarkError`（`:381-385`）使用双 `%w`：

```go
return fmt.Errorf("%w: %w: 计数器 %s 有 %d 条记录但缺少水位文件 %s（拒绝自动重建；须从备份成对恢复或经锚点核验后人工重建水位）",
	ErrWatermarkMissing, ErrCorrupt, c.path, recordCount, c.watermarkPath)
```

- `errors.Is(err, ErrWatermarkMissing)` 与 `errors.Is(err, ErrCorrupt)` 同时为 true（T1/T5 断言）；
- 文案包含计数器路径、记录条数、水位路径；不含记录正文、Token、Key、model/provider；
- `ErrRollback` 与 `ErrWatermarkMissing` 互斥：P1/P2 在回滚比较之前返回（T8 断言反向）；
- 未改动任何既有 `Err*` 的定义或文案。

## 6. 测试结果

### 6.1 命令（均在 `backend/` 模块根，前置 `GOTMPDIR/GOCACHE/TEMP/TMP` 指向 `tmp_go_tmp`/`tmp_go_cache`）

```powershell
go test -count=1 -v ./internal/ai/callcounter/
go test -count=3 ./internal/ai/callcounter/
go test -count=5 -run 'TestCrossProcessConcurrentReserveExhaustsQuota|TestCrossProcessAbruptExitKeepsQuotaUnderContention' ./internal/ai/callcounter/
gofmt -l ./internal ./cmd
go build ./...
go vet ./...
go test -race ./internal/ai/callcounter/   # 仅记录失败原因，未作为通过项
```

### 6.2 结果

| 检查 | 结果 |
| --- | --- |
| 31 项 `-count=1 -v` | 全部 PASS，包耗时 `2.810s` |
| `-count=3` | `ok ai_health/internal/ai/callcounter 6.552s` |
| R6 两项 `-count=5` | `ok 5.166s` |
| `gofmt -l ./internal ./cmd` | 0 行输出 |
| `go build ./...` | exit 0 |
| `go vet ./...` | exit 0 |
| `go test -race` | **未执行**：`go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`（exit 2） |

31 项 = 既有 23 项 + 新增 8 项；既有 23 项含 5 个子进程 helper（`TestHelperReserveThenExit`/`TestHelperHoldLock`/`TestHelperReserveThenWait`/`TestHelperRaceReserve`/`TestHelperAbortReserve`），全部 PASS 且未修改。

### 6.3 T1/T4/T5 的零写入断言（逐条对应）

| 断言 | T1 | T4 | T5 |
| --- | --- | --- | --- |
| JSONL 行数不变 | 2 行 | 1 行 | 2 行 |
| JSONL sha256 不变 | 有 | 有 | 有 |
| 水位未被创建 | 有 | 有 | 有 |
| 目录清单仅 `calls.jsonl`（无 `.lock`、无 `.watermark.tmp`） | 有 | 有 | 有 |
| 二次调用仍 fail-closed | 二次 `Open` | 四入口各一次 | `AcceptRestore(0/2/3)` |

T4 的四个入口分别是 `Used`、`Reserve`、`Complete`、`Entries`；`Complete` 传入合法 `Result{Status: StatusSuccess, HTTPStatus: 200}`，因此确实走到 `snapshot` 而非提前参数校验。

## 7. 人工恢复的强制断言（m04469 追加；2026-11-22 修订 R1/R2 定义）

代码不校验锚点——锚点核验是**人工前置流程**：程序不执行它，也不提供自动验证。T6 只证明「按正确锚点重建后计数器行为正确」，既不证明锚点本身可信，也不证明核验自动发生过。任何一步无法证明即停止（见 §7.6）。

### 7.1 三个量：`used`、`maxSeq`、JSONL 行数不是同一个数

| 量 | 定义 | 从哪里得到 |
| --- | --- | --- |
| `used` | **reserved 记录条数**（已占额度），**不是 JSONL 行数** | 水位 `used` 字段；也可独立数 JSONL 中 `kind=reserved` 的行数 |
| `maxSeq` | **最大预约序号**（最近一次 `Reserve` 分配的 seq） | 水位 `maxSeq` 字段；也可独立取所有记录的最大 `seq` |
| `jsonlLineCount` | 锚点时 JSONL 的**物理行数** | 本轮新增的锚点字段；等于 reserved 行数 + result 行数 |
| `jsonlBytes` | 锚点时 JSONL 的**字节长度** | 本轮新增的锚点字段；界定前缀哈希的字节区间 |
| `jsonlSha256` | 锚点时 JSONL **完整文件**（前 `jsonlBytes` 字节）的 SHA-256 | 锚点字段 |

三条必须记住的结论：

1. `used ≤ jsonlLineCount`，等号只在「完全没有 result 记录」时成立。result 记录与它的预约行**共用同一个 seq**，会额外占一行但**不占额度**，所以只要有 result，行数就大于 `used`。
2. 正常运行时 `used == maxSeq`，但这是运行结果而非常量（恢复、异常场景可能不等）。**序号校验一律以 `maxSeq` 为准**，`used` 只用于额度。
3. 因此**禁止**用 `used = N` 推导「前 N 行」，也**禁止**用 `used + 1` 校验新记录序号——这正是旧版 §7 的两处错误根源（见 §7.2）。
4. `Entries()` 统计**所有 JSONL 记录**（reserved 与 result 都计入），条数等于 `jsonlLineCount`，与 `used` 无关；恢复自检时不能拿它和 `used` 比。

### 7.1.1 callId 的语义（依据 `counter.go` 现有解析器，不按文档推断）

| 问题 | 代码事实 | 依据 |
| --- | --- | --- |
| `reserved` 与 `result` 是否复用同一 `callId` | **是，且必须复用**：`Complete` 用预约凭据里的同一个 `CallID` 写结果行 | `counter.go:312-315` |
| `result` 是否必须匹配已存在的 `reserved` | **是**：解析时找不到同 `callId` 的预约行即 `ErrCorrupt`；`Complete` 也要求该 `callId` 已登记 | `counter.go:472-476`、`:302-305` |
| 同一 `callId` 是否允许多条 `result` | **不允许**：每个预约只能有一条结果 | `counter.go:482-485`、`:309-311` |
| 解析器的重复 `callId` 判断范围 | **只判 `reserved` 行之间是否重复**；`result` 的 `callId` 是「引用」，只校验「有对应预约 + `seq` 一致 + 自身不重复」。`reserved` 与其 `result` 同 `callId` 是**正常配对，不是重复** | `counter.go:465-468`、`:472-487` |

允许出现的组合：

- 只有 `reserved`（R）：预约后崩溃/中止，结果行未写入——合法，且照样占额度；
- `reserved` + `result`（R+r）：正常一轮调用——合法，这是「同一 `callId` 出现两次」的唯一正当形式；
- 多轮即 R+r、R+r、……：合法。

禁止出现的组合：

- 两条 `reserved` 同 `callId`（`ErrCorrupt`）；
- `result` 无对应 `reserved`，或出现在其预约之前（`ErrCorrupt`）；
- 同一 `callId` 两条 `result`（`ErrCorrupt`）；
- `result` 的 `seq` 与预约行不一致（`ErrCorrupt`）。

`callId` 的生成格式是 `s3a-<seq 六位>-<8 位 hex>`（`counter.go:645-651`），内嵌 `seq` 只为可读，**不作为唯一性依据**；唯一性由解析器对 `reserved` 行的重复检查保证。

> 一句话口径：**`callId` 的唯一性只约束 `reserved` 行；`result` 行不产生新身份，它引用那条预约。** 核验时看到「同一 `callId` 两行（reserved + result）」必须放行，只有「两条 reserved 同 `callId`」「result 找不到预约」「同一 `callId` 两条 result」才是损坏。

### 7.2 旧规则错在哪（本次修订原因）

| 旧表述 | 错在哪 | 后果 |
| --- | --- | --- |
| 「锚点 `used = N`，对当前文件**前 N 行**算哈希」 | 行数与 reserved 条数不是一回事；有 result 时前 N 行只是文件的一个前缀子集，与锚点文件的全字节范围不等 | 旧计数器（已有 result）上前缀哈希永远对不上 → 误拒；或按行号错位切片 → 误判「不同源」 |
| 「第 N+1 行是新 reserved」 | 行号偏移应以锚点 `jsonlLineCount` 为基准 | 把 result 行当成新预约行 |
| 「序号恰为 N+1」 | 新预约序号 = `maxSeq + 1` | `used < maxSeq` 时放行了错误序号 |
| 「行数恰为 N+1」 | 行数 = `jsonlLineCount + 1` | 有 result 时必然不成立 |

### 7.3 锚点字段（修订后）

| 字段 | 必需 | 说明 |
| --- | --- | --- |
| `ts` | 是 | 锚点登记时间（RFC3339Nano） |
| `event` | 是 | 事件标记（`reserved` / `result` / `manual-rebuild` 等） |
| `used` | 是 | 登记时的 reserved 条数 |
| `maxSeq` | 是 | 登记时的最大预约序号 |
| `jsonlBytes` | 是（新） | 登记时 JSONL 的字节长度；前缀哈希的范围 |
| `jsonlLineCount` | 是（新） | 登记时 JSONL 的物理行数 |
| `jsonlSha256` | 是 | 登记时完整 JSONL（前 `jsonlBytes` 字节）的 SHA-256 |
| `watermarkSha256` | 是 | 登记时水位文件的 SHA-256 |
| `limit` | 是 | 本次调用额度上限，必须与本次恢复一致 |

缺 `jsonlBytes`/`jsonlLineCount`/`maxSeq` 的旧锚点**一律视为无法核验**：不得现场补算后当作锚点使用，只能走 §7.7 的成对恢复或额度损失处置。

### 7.4 核验规则（修订版第二稿 + callId 语义澄清；R1/R2 条件未变，二选一）

记锚点：`used = U`、`maxSeq = M`、`jsonlBytes = B`、`jsonlLineCount = L`、`jsonlSha256 = H`。记当前文件：字节长度 `C`、全文件 SHA-256 `S`、物理行数 `Lc`、reserved 行数 `Uc`、最大序号 `Mc`。

**A. 锚点侧自检（R1、R2 都必须先通过）**

| 检查 | 要求 |
| --- | --- |
| 锚点完整 | `ts/event/used/maxSeq/jsonlBytes/jsonlLineCount/jsonlSha256/watermarkSha256/limit` 全部存在且可解析 |
| 额度一致 | 锚点 `limit` 与本次 `limit` 完全相同 |

**B. 当前文件格式自检（R1、R2 都必须先通过）**

| 检查 | 要求 |
| --- | --- |
| 格式合法 | 全文件无空行、无未知 kind、无半行，且以单个换行符结尾；`reserved` 行之间 `callId` 互不重复；每条 `result` 都对应此前一条同 `callId`、同 `seq` 的 `reserved`，且同一 `callId` 至多一条 `result`（`reserved` + 其 `result` 同 `callId` 是正常配对，不算重复，见 §7.1.1） |
| 记录可数 | 全文件可逐行解析，解析出的记录条数等于 `Lc` |

> **不要把 `Uc == U`、`Mc == M` 当成通用前置条件**：R2 的当前文件里多了一条新 reserved，必然 `Uc == U + 1`、`Mc == M + 1`。旧稿把这两项写成 R1/R2 共同前置，会让 R2 因「新增记录」被无条件拒绝——本轮修订修的就是这个矛盾。期望值按规则分别给出：

| 规则 | `Uc` 期望 | `Mc` 期望 |
| --- | --- | --- |
| R1 | `== U` | `== M` |
| R2 | `== U + 1` | `== M + 1` |

**R1（精确一致）**

- 条件：`C == B` 且 `S == H` 且 `Lc == L` 且 `Uc == U` 且 `Mc == M`；
- 含义：文件与锚点逐字节相同，期间没有新记录；
- 重建水位：`{maxSeq: M, used: U}`。

**R2（单个在途预约）**

- 条件（须全部成立）：
  1. `C > B`；
  2. **前缀一致性（锚点侧）**：当前文件**前 `B` 个字节**的 SHA-256 == `H`，且这 `B` 个字节可完整解析为记录序列（以换行结尾、无半行，并满足 §7.1.1 的组合规则），其中 **reserved 条数 == `U`、最大 `seq` == `M`**；
  3. **当前文件一致性（增量侧）**：`Uc == U + 1` 且 `Mc == M + 1`（新增的正是那一条 reserved）；
  4. **增量恰好一行**：`Lc == L + 1`，且第 `B` 字节之后正好是「一条完整记录 + 换行符」，没有多余字节；
  5. 该行是完整合法的 reserved：JSON 可解析、`kind=reserved`、`status=reserved`、`callId/model/provider` 非空、`callId` 未在前缀的 `reserved` 行中出现过（前缀里 `result` 行的 `callId` 必然已有一条对应 `reserved`，故等价于「不与任何前缀 `reserved` 冲突」；唯一性只约束 `reserved`，不禁止该 `callId` 之后再多一条 `result`）；
  6. `seq == M + 1`（**不是 `U + 1`**）；
  7. 时间可证：该行 `ts` 可解析、不早于锚点文件最后一条记录的 `ts`、且不早于锚点 `ts`；
- 重建水位：`{maxSeq: M + 1, used: U + 1}`（新行占 1 次额度），记账须注明「依据 R2、在途 1 次」。

**不属于 R1/R2 的尾部形态（保守停止）**

- 尾部只多了一条 **result** 记录（`Uc == U`、`Mc == M`、`Lc == L + 1`）：既不是新预约，也不是精确一致，本流程不覆盖；按 §7.6 停止，转人工评估或成对恢复。

### 7.5 重建后的自检

1. 先把现场只读复制到工作区外（原文件不得覆盖、不得截断）；
2. 写 `.watermark.tmp`（单行 JSON + 换行）再改名为正式水位，权限 0o600；
3. `Open` 必须成功，且 `Used()` 分别为 `U`（R1）或 `U + 1`（R2）；
4. `Entries()` 条数必须分别为 `L`（R1）或 `L + 1`（R2）——`Entries()` 统计**所有 JSONL 记录**（reserved 与 result 都计入），所以等于行数，而不是 `used`；
5. 任一条不满足：删掉刚写的水位、停止，不得保留半成品；
6. 追加一条 `manual-rebuild` 锚点（新的 `jsonlBytes/jsonlLineCount/jsonlSha256/watermarkSha256/used/maxSeq`、依据 R1/R2、操作人、时间、原因），并保留原始现场副本。

### 7.6 停止条件（任一成立即停止，不得重建）

| # | 条件 | 适用 |
| --- | --- | --- |
| 1 | 锚点缺失，或缺 `jsonlBytes`/`jsonlLineCount`/`maxSeq` 等必需字段 | R1/R2 |
| 2 | 锚点 `limit` 与本次不一致 | R1/R2 |
| 3 | 字节长度：R1 下 `C != B`；R2 下 `C <= B` | 各自 |
| 4 | 哈希：R1 下 `S != H`；R2 下前 `B` 字节哈希 != `H` | 各自 |
| 5 | 行数：R1 下 `Lc != L`；R2 下 `Lc != L + 1`，或第 `B` 字节之后不是「一行 + 换行」 | 各自 |
| 6 | 计数与序号：R1 下 `Uc != U` 或 `Mc != M`；R2 下 `Uc != U + 1` 或 `Mc != M + 1` | 各自 |
| 7 | 前缀无法证明：R2 下前 `B` 字节解析出的 reserved 条数 != `U`、或最大 `seq` != `M`、或前缀含半行/不以换行结尾 | R2 |
| 8 | 新行不合法：R2 下该行不是完整合法 reserved（kind/status/callId/model/provider 非法、`callId` 已在前缀的 reserved 行出现、或该行其实是 result） | R2 |
| 9 | 序号无法证明：新行 `seq != M + 1`，或前序 reserved 序号不严格递增 | R1/R2 |
| 10 | 时间无法证明：新行 `ts` 不可解析、早于锚点文件最后一条记录，或早于锚点 `ts` | R2 |
| 11 | 存在额外记录、半行、空行、未知 kind，或尾部没有换行符；或 callId 组合非法——两条 reserved 同 callId、result 无对应 reserved、同一 callId 两条 result、result 的 seq 与预约不一致（reserved + 其 result 同 callId 是正常配对，不得据此判损坏，见 §7.1.1） | R1/R2 |
| 12 | 现场无法只读复制，或 `.lock` 存在、仍有进程持有该计数器 | R1/R2 |

> 第 6 条按规则分别给期望值：**R2 不得要求 `Uc == U` / `Mc == M`**（那会使任何带新增预约的恢复都被拒绝）；R2 只要求 `Uc == U + 1`、`Mc == M + 1`，而「前缀里有 `U` 条 reserved、最大 `seq = M`」由第 7 条单独证明。

### 7.7 两种安全处置（保留）

| 方式 | 做法 | 代价 |
| --- | --- | --- |
| 成对恢复 | 用同一备份点的 JSONL + 水位一起覆盖；覆盖前先按 §7.4 的 A/B 自检与双哈希校验 | 丢失备份点之后的所有记录，额度回到备份点 |
| 记录额度损失 | 不重建水位，保持 fail-closed；该计数器作废，并在账本记录「已消耗 `U` 次无法核验、剩余额度放弃」 | 不再使用该计数器；后续调用须换新计数器，额度不回收 |

### 7.8 人工与程序的边界（不得混淆）

- 本节全部判定由**人工**完成；脚本只做读数（`sha256`、字节长度、行数、序号、时间戳），判定与放行由人负责；
- 程序在 `Open`/`Used`/`Reserve`/`Complete`/`AcceptRestore` 时只会**拒绝**（水位缺失 fail-closed），不会替你核验锚点、不会自动重建；
- T6 只证明「按正确锚点重建后行为正确」，不证明任何一次真实恢复的锚点可信；
- 报告与运维文档中不得把本节描述为「系统自动校验」「自动恢复」「程序已验证」。

## 8. 风险与未验证项

| # | 项 | 状态 |
| --- | --- | --- |
| R1 | 掉电/磁盘故障/缓存丢失后的持久性 | 仍未验证（用户已书面接受；本实现不改变该结论） |
| R2 | Windows 目录项 fsync | 仍未验证 |
| R3 | 文件权限 ACL 语义（0o600 在 Windows 的映射） | 仍未验证 |
| R4 | `-race` | 未执行（requires cgo），不得视为通过 |
| R5 | D2（半行需人工截断） | 未批准、未修改；P1 报错优先于 D1 错误，半行仍是 `ErrCorrupt` |
| R6 | D3（`AcceptRestore` 可降低额度） | 未修改；diff 中 `:360-367` 原样保留 |
| R7 | 锚点核验 | 人工流程，代码不强制；漏做即等于绕过 D1 的恢复纪律 |
| R8 | `File.Sync` 的落盘语义 | 沿用既有实现与结论，未新增验证 |

另一个已知行为（非缺陷）：`Reserve` 在 `appendRecord` 成功后忽略 `writeWatermark` 的错误（D1-c 批准保持），此时 JSONL 已多一行而水位未动，下次 `Open` 会走前滚并补写水位；若在补写前水位文件被删，则进入 P1 fail-closed。

## 9. 文件清单与 Git 状态

| 文件 | 改动 |
| --- | --- |
| `backend/internal/ai/callcounter/counter.go` | H1–H4，+22/-1，4 个 hunk |
| `backend/internal/ai/callcounter/counter_test.go` | 追加 5 个辅助函数 + 8 个测试，+310/-0；import 增 1 行 |
| `docs/phase6-step5-s3a2-d1-report.md` | 本报告（新增） |
| `docs/phase6-step5-s3a2-d1-impl-checklist.md` | 状态行更新为「已实施」并指向本报告 |
| `docs/README.md` | 索引新增本报告一行 |

- HEAD 仍 `ef7859d655683f63aad939193440bad2ac6e6aa4`，阶段内 0 提交；
- 工作区：实现前 125 项（46 修改 + 79 未跟踪），本报告落盘后 126 项（46 + 80）；
- 未跟踪文件不在 `git diff --check` 覆盖内，故另做行尾空白检查；
- 未执行任何 Git 写操作。

## 10. 未做事项（明确）

未开发探针、未配置/读取/使用真实 Key、未发真实 LLM 请求、未连库/未 Migration/未 Seed、未进 S3-B、未改 D3、未改 D2、未改数据格式/锁/追加语义、未删除既有导出符号。

---

**等待审核；未获授权前不进入 S3-B，也不再改动本包代码。**
