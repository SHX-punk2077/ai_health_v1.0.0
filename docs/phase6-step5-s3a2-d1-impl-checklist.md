# 第六阶段 Step 5 S3-A2 · D1 最终实施清单（v1 · 待授权）

| 项 | 内容 |
| --- | --- |
| 状态 | **已实施**（实现授权 m04469）——实际改动、diff、测试结果与偏差见 `docs/phase6-step5-s3a2-d1-report.md`；本清单保留为实施规格 |
| 日期 | 2026-11-22 |
| 依据 | m04293（D1 方案 A）、m04408（先审方案）、m04447（五项决策确认 + 八项清单要求 + D3 排除） |
| 方案文档 | `docs/phase6-step5-s3a2-d1-design.md`（v1，已审核） |
| 任务书 | `docs/phase6-step5-s3a2-task.md` |

## 0. 授权状态与实施边界

已确认的五项决策（m04447）：

| ID | 决策 |
| --- | --- |
| D1-a | 批准新增并导出 `ErrWatermarkMissing`，同时包装 `ErrCorrupt` |
| D1-b | 批准人工重建水位，但**必须**通过工作区外可信锚点核验 |
| D1-c | 保持 `Reserve` 水位写失败时的既有处理（忽略），前提是 JSONL 预约记录已成功 `Sync` |
| D1-d | 批准 0 字节 JSONL 等同没有有效记录 |
| D1-e | 不批准 `Open` 主动初始化 `{0,0}` |
| D3 | `AcceptRestore` 可能降低历史额度的问题**独立立项**，不得在 D1 实现中修改 |

本轮（提交清单）禁止：改 `counter.go`/`counter_test.go`、开发探针、配置或读取 Key、发送真实 API 请求、连接数据库、Migration/Seed、任何 Git 写操作。

## 1. 基线与改动前快照

| 项 | 值 |
| --- | --- |
| HEAD | `ef7859d655683f63aad939193440bad2ac6e6aa4`（阶段内 0 提交） |
| `counter.go` | 18,300 字节 / 630 行 / sha256 `7e5ccfb9b39e673339bc5340e302597bebf79b760057fe02058fbf9d3f5121cb` |
| `counter_test.go` | 35,043 字节 / 1088 行 / sha256 `335e5b300a2dd5737c1fe50a6a7ea80055f1ac5ccd43cdccdd0a653882ad8f43` |
| 工作区 | 124 项 = 46 修改 + 78 未跟踪（本清单落盘后变为 125 = 46 + 79） |

实施前必须重算一次双文件 sha256 并与上表比对；不一致即停止（说明基线被改动）。

## 2. 允许改动的文件与预算（要求 1）

| 文件 | 允许的改动 | 预算 |
| --- | --- | --- |
| `backend/internal/ai/callcounter/counter.go` | 4 个 hunk：1 个哨兵、1 个 helper、2 处判定 | **+20~22 行 / -1 行**（净增约 20） |
| `backend/internal/ai/callcounter/counter_test.go` | **仅追加**：8 个测试函数 + 1 个目录/哈希断言 helper | **+250~320 行 / -0 行** |
| 文档 | 实现报告 1 份 + 既有报告状态更新 | 不限 |

硬性约束：

- 不改 import 块（`fmt`、`errors`、`os`、`crypto/sha256` 等均已存在）；
- 不动既有 23 个测试函数的任何一行（只允许追加）；
- 不重排、不格式化无关行；`gofmt -l` 必须无输出；
- 改完 `git diff --numstat` 的两个数字必须落在上表范围内，否则视为越界。

## 3. 精确修改位置与 diff 范围（要求 1）

行号以基线 630 行版本为准；实施时按「锚点文本 + 行号」双确认，避免行号漂移。

### H1 · 哨兵声明（`counter.go:53-64` 的 `var` 块内，插在 `:63` 之后）

锚点：`ErrInvalid = errors.New("callcounter: 参数非法")` 之后、`)` 之前。

```go
// ErrWatermarkMissing 表示记录非空但水位文件缺失；D1 规则下必须 fail-closed。
ErrWatermarkMissing = errors.New("callcounter: 水位文件缺失但记录非空")
```

期望：+2 行；块内其余声明零改动。

### H2 · 错误构造 helper（插在 `snapshotState` 结构体结束（`:367`）与 `snapshot` 函数（`:369`）之间）

锚点：`resultByID   map[string]int` … `}` 之后、`func (c *Counter) snapshot()` 之前。

```go
// missingWatermarkError 构造 D1 fail-closed 错误。
// 同时包装 ErrWatermarkMissing 与 ErrCorrupt：前者供调用方区分处置，
// 后者保持「损坏需人工介入」这一既有语义不变。
func (c *Counter) missingWatermarkError(recordCount int) error {
	return fmt.Errorf("%w: %w: 计数器 %s 有 %d 条记录但缺少水位文件 %s"+
		"（拒绝自动重建；须从备份成对恢复或经锚点核验后人工重建水位）",
		ErrWatermarkMissing, ErrCorrupt, c.path, recordCount, c.watermarkPath)
}
```

期望：+8 行 + 1 空行。

### H3 · `snapshot` 判定（`:388-404`）

锚点：`wm, err := c.readWatermark()`（`:388`）与其后的错误处理；被替换行为 `:392` 的 `if wm != nil {`。

```diff
 	wm, err := c.readWatermark()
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
 		}
 		if st.used > wm.Used || st.maxSeq > wm.MaxSeq {
 			if err := c.writeWatermark(watermark{MaxSeq: st.maxSeq, Used: st.used}); err != nil {
 				return nil, err
 			}
 		}
 	}
 	return st, nil
```

期望：-1 / +5（含替换行）；缩进不重排；`else` 分支内容逐字保留。

### H4 · `AcceptRestore` 守卫（`:341-344` 之后插入，即 `readRecords` 错误处理闭合之后）

锚点：`records, maxSeq, err := c.readRecords()` 及其后 `if err != nil { return err }`（`:343-345`），再往下是 `used := 0`。

```go
	wm, err := c.readWatermark()
	if err != nil {
		return err
	}
	if wm == nil && len(records) > 0 {
		return c.missingWatermarkError(len(records))
	}
```

期望：+6 行（可另加 1 空行）；`wm` 只用于该判断，不得引入未使用变量。

### 改动后可核查的差异形态

| 检查 | 期望 |
| --- | --- |
| `git diff --numstat -- backend/internal/ai/callcounter/counter.go` | 第 1 列 +20~22，第 2 列 1 |
| hunk 数 | 4 |
| `gofmt -l ./internal/ai/callcounter` | 无输出 |
| `go build ./...` / `go vet ./...` | exit 0 |

## 4. ErrWatermarkMissing 的错误包装方式（要求 2）

| 项 | 规定 |
| --- | --- |
| 声明位置 | H1；导出变量，可与 `ErrQuotaExceeded` 等并列 |
| 包装形式 | `fmt.Errorf("%w: %w: …", ErrWatermarkMissing, ErrCorrupt, …)`（两个 `%w`，Go ≥ 1.20；本机 1.27.4） |
| `errors.Is(err, ErrWatermarkMissing)` | 必须为 true |
| `errors.Is(err, ErrCorrupt)` | 必须为 true（既有「损坏须人工介入」分类不得丢失） |
| 文案 | 含计数器路径、记录条数、水位路径；不含记录正文、Token、Key、model/provider |
| 错误优先级 | `readRecords`（`:370`）先于水位判定：JSONL 损坏仍报 `ErrCorrupt`，不得被 D1 错误覆盖 |
| 判空条件 | 只认 `wm == nil`（即 `fs.ErrNotExist`）且 `len(records) > 0`；水位存在但非法仍走 `readWatermark` 的 `ErrCorrupt` |
| 判重 | 不得同时返回 `ErrRollback`：P1 在回滚比较之前返回 |

## 5. snapshot 与 AcceptRestore 的判定顺序（要求 3）

### 5.1 `snapshot`（`:369` 起）

| 步 | 动作 | 失败结果 |
| --- | --- | --- |
| 1 | `readRecords()`（`:370`） | 任何解析/序号/半行错误 → `ErrCorrupt`（优先） |
| 2 | 构建 `st`（used/maxSeq/两张索引） | 不会失败 |
| 3 | `readWatermark()`（`:388`） | 非 `ErrNotExist` 的读失败 → 原始错误；JSON/checksum/used 越界 → `ErrCorrupt` |
| 4 | **P1**：`wm == nil && len(records) > 0` | → `ErrWatermarkMissing`（包装 `ErrCorrupt`），**立即返回**，不比较、不写入 |
| 5 | `wm == nil && len(records) == 0` | 直接 `return st, nil`（矩阵第 1/2 行） |
| 6 | 回滚检查：`st.used < wm.Used || st.maxSeq < wm.MaxSeq` | → `ErrRollback` |
| 7 | 前滚：文件更大 | 写水位（既有 `:399`），失败则返回错误 |
| 8 | 返回 `st` | — |

### 5.2 `AcceptRestore`（`:330` 起）

| 步 | 动作 | 失败结果 |
| --- | --- | --- |
| 1 | `confirmedUsed < 0` 校验（`:331`） | `ErrInvalid` |
| 2 | 加锁（`:336`） | `ErrLocked` / 系统错误 |
| 3 | `readRecords()`（`:341`） | 损坏类错误（优先） |
| 4 | `readWatermark()`（新增） | 读失败/校验失败 → 原错误 / `ErrCorrupt` |
| 5 | **P2**：`wm == nil && len(records) > 0` | → `ErrWatermarkMissing`；**在比对前返回**，不泄露文件 used、不写水位 |
| 6 | `confirmedUsed != used`（`:351`） | `ErrInvalid` |
| 7 | `used > c.limit`（`:354`） | `ErrInvalid` |
| 8 | 写水位（`:358`） | 既有行为；P2 路径不得到达此处 |

顺序理由：P2 必须在第 6 步之前——否则错误信息会先暴露文件当前 used，且「确认值 == 文件值」会诱使调用方把重建当成正常路径。

## 6. T1–T8 的具体断言（要求 4）

所有用例：新建 `t.TempDir()`、不触碰真实计数器、不改既有 helper；`newTestCounter`/`readFileLines`/`intPtr` 可复用；新增 1 个 helper 用于「目录清单 + 文件 SHA-256」断言。

### T1 `TestMissingWatermarkNonEmptyJSONLFailsClosed`

- 准备：limit=5；连续 `Reserve` 两次（断言均无错、Seq=1/2）；记录 JSONL 行数（2）与 sha256。
- 动作：`os.Remove(path + ".watermark")`；`Open(path, 5)`。
- 断言：
  1. `errors.Is(err, ErrWatermarkMissing)` 且 `errors.Is(err, ErrCorrupt)`；
  2. 水位文件仍不存在（不得被创建）；
  3. JSONL 行数 = 2、sha256 与动作前一致；
  4. 目录无 `.lock`、无 `.watermark.tmp`；
  5. 再次 `Open` 返回同一错误（不会自愈）；
  6. 错误文案包含计数器路径与「缺少水位」。

### T2 `TestMissingWatermarkZeroByteJSONLAllowed`

- 准备：创建 0 字节 `calls.jsonl`，无水位。
- 动作：`Open` → `Used()` → `Reserve("m","p")`。
- 断言：Open 无错；Used=0；Reserve 无错且 Seq=1；水位文件存在且 `Used=1/MaxSeq=1`；JSONL 1 行。

### T3 `TestEmptyCounterWithoutAnyFilesAllowed`

- 准备：空目录（JSONL 与水位都不存在）。
- 动作：`Open` → `Used()` → `Reserve`。
- 断言：Open 无错；Used=0；Reserve 后水位 `{1,1}`、JSONL 1 行；无残留 `.lock`。

### T4 `TestWatermarkDeletedAfterOpenFailsClosed`

- 准备：limit=5；Open 后 `Reserve` 一次，拿到 `r`；记录 JSONL 行数（1）与 sha256。
- 动作：删除水位；依次调用 `c.Used()`、`c.Reserve("m","p")`、`c.Complete(r, Result{Status: StatusSuccess, HTTPStatus: 200})`、`c.Entries()`。
- 断言：四个调用全部 `errors.Is(err, ErrWatermarkMissing)`；JSONL 仍 1 行、sha256 不变（无结果行、无新预约行）；水位仍不存在；每次调用后无 `.lock` 残留。

### T5 `TestAcceptRestoreRejectsMissingWatermark`

- 准备：limit=5；`Reserve` 两次；删除水位；记录 JSONL 行数（2）与 sha256。
- 动作：`AcceptRestore(2)`。
- 断言：返回 `ErrWatermarkMissing`（且 `ErrCorrupt`）；水位文件仍不存在；JSONL 行数/sha256 不变；`AcceptRestore(0)`、`AcceptRestore(3)` 同样拒绝。

### T6 `TestManualRebuildWatermarkRestoresQuota`（正例）

- 准备：limit=2；`Reserve` 两次；删除水位；确认 `Open` 失败。
- 动作：写水位文件，内容为 `{"maxSeq":2,"used":2,"checksum":sha256("maxSeq=2;used=2")}` + 换行，权限 0o600；再 `Open(path, 2)` → `Used()` → `Reserve`。
- 断言：
  1. Open 无错，Used=2；
  2. `Reserve` 返回 `ErrQuotaExceeded`（额度未被放宽）；
  3. JSONL 仍 2 行（未因失败追加预约行）；
  4. 子用例 limit=5：Open 后 `Reserve` 成功且 Seq=3、Used=3（计数从重建值继续）。

### T7 `TestWatermarkZeroUsedWithMissingJSONLAllowed`

- 准备：只写合法水位 `{0,0}`，不创建 JSONL。
- 动作：`Open(path, 5)` → `Used()` → `Reserve`。
- 断言：Open 无错；Used=0；Reserve 成功 Seq=1；JSONL 变为 1 行、水位 `{1,1}`。

### T8 `TestWatermarkPresentJSONLMissingRollback`（既有语义保护）

- 准备：只写合法水位 `{2,2}`，不创建 JSONL；记录水位 sha256。
- 动作：`Open(path, 5)`。
- 断言：`errors.Is(err, ErrRollback)`（不是 `ErrWatermarkMissing`）；水位 sha256 不变；JSONL 仍不存在；无 `.lock`。

## 7. 现有 23 项与 R6 两项的回归要求（要求 5）

### 7.1 回归范围

| 类别 | 数量 | 要求 |
| --- | --- | --- |
| 既有测试函数 | 23 | 全部 PASS；**不允许修改、删除、放宽任何断言或超时** |
| 新增测试 | 8（T1–T8） | 全部 PASS |
| 合计 | 31 | `-count=1` 与 `-count=3` 各一次 |
| R6 两项 | 2 | `TestCrossProcessConcurrentReserveExhaustsQuota`、`TestCrossProcessAbruptExitKeepsQuotaUnderContention`，另跑 `-count=5` |

重点复核用例（必须逐条确认仍通过）：`TestStaleWatermarkHealedForward`、`TestTamperedWatermarkRejected`、`TestRollbackDetectedAndRestoreRequiresConfirmation`、`TestProcessExitStillConsumesQuota`、`TestHalfLineWriteFailsClosed`、`TestCorruptSequenceRejected`、`TestConcurrentReservationsNoDuplicates`、`TestCrossProcessLockFailsClosed`。

### 7.2 命令（必须在 `backend/` 模块根执行）

```powershell
$env:GOTMPDIR='D:\GoLand_workspace\Projects\ai_health\tmp_go_tmp'
$env:GOCACHE='D:\GoLand_workspace\Projects\ai_health\tmp_go_cache'
$env:TEMP=$env:GOTMPDIR; $env:TMP=$env:GOTMPDIR
cd D:\GoLand_workspace\Projects\ai_health\backend
go test -count=1 -v ./internal/ai/callcounter/
go test -count=3 ./internal/ai/callcounter/
go test -count=5 -run 'TestCrossProcessConcurrentReserveExhaustsQuota|TestCrossProcessAbruptExitKeepsQuotaUnderContention' ./internal/ai/callcounter/
gofmt -l ./internal/ai/callcounter
go vet ./...
go build ./...
```

### 7.3 判定

- 31 项任一失败 → **停止**，修正后全文重跑；不得跳过、不得放宽；
- R6 两项失败 → 按回归处理并停止（不得改测试判据）；
- `-race` 仍不可执行（`CGO_ENABLED=0` 且无 gcc，报 `go: -race requires cgo`）；实现报告必须写「未执行」，不得写成通过；
- 本包不连数据库，无需 DSN；实现报告须写明「无 DB 参与」。

## 8. 失败时零写入与额度不释放的保证（要求 6）

### 8.1 代码路径论证

| 入口 | 判定点 | 被跳过的写操作 | 额度影响 |
| --- | --- | --- | --- |
| `Reserve` | `snapshot` 的 P1（`:392` 附近） | `appendRecord`（`:265`）与 `writeWatermark`（`:269`）都不执行 | used 不增加；JSONL 不增行 |
| `Complete` | 同上（P1 在 `appendRecord` 前） | 结果行不追加 | used 本就只按 reserved 计，不变 |
| `AcceptRestore` | P2 在第 6 步比对之前 | `writeWatermark`（`:358`）不执行 | 水位不重建，额度不重置 |
| `Used`/`Entries` | 同上 | 本来就只读 | 无 |

不变式：`used == reserved 行数`；P1 在任何追加之前返回 ⇒ 行数不变 ⇒ used 不变。且进程重启后仍 P1 ⇒ 不存在「重启即放行」的路径。

### 8.2 测试断言

T1、T4、T5 必须同时断言三件事，缺一不可：

1. JSONL 的 sha256 前后一致且行数一致；
2. 水位文件仍不存在（未被创建）；
3. 目录清单无新增文件（`.lock`、`.watermark.tmp` 均不得残留）。

另加不变式断言：对失败前已打开的计数器，`Used()` 在失败前后都返回 `ErrWatermarkMissing`（既不返回旧值也不返回 0），避免调用方把「读不到」误当「没用过」。

## 9. 人工重建水位的锚点核验流程（要求 7；2026-11-22 修订 R1/R2 口径与 callId 语义）

D1-b 要求：人工重建**必须**通过工作区外可信锚点核验。本节给出规格；完整判定表、停止条件与处置方式以 `docs/phase6-step5-s3a2-d1-report.md` §7（修订版）为准。

**相对首版的修订要点**：`used` 是 reserved 记录条数、不是 JSONL 行数；前缀哈希按字节区间 `jsonlBytes` 计算、不按行号；新记录序号用 `maxSeq + 1` 校验、不用 `used + 1`；锚点新增 `jsonlBytes` 与 `jsonlLineCount`；存在 result 记录时 JSONL 行数大于 `used`（result 与预约行共用 seq，占行但不占额度）。

### 9.1 前置条件

- 状态是「水位缺失 + JSONL 非空」（P1 报错）；
- 所有使用该计数器的进程已停止，`.lock` 不存在；
- 现场已**只读**复制到工作区外（原文件不得覆盖、不得截断）；
- 存在工作区外锚点，且至少含 `ts/event/used/maxSeq/jsonlBytes/jsonlLineCount/jsonlSha256/watermarkSha256/limit`；缺任一必需字段即视为无法核验。

### 9.2 核验规则（二选一，必须成立）

记锚点 `used = U`、`maxSeq = M`、`jsonlBytes = B`、`jsonlLineCount = L`、`jsonlSha256 = H`；记当前文件字节长度 `C`、全文件 SHA-256 `S`、行数 `Lc`、reserved 条数 `Uc`、最大序号 `Mc`。

**A. 锚点侧自检（R1、R2 都必须先过）**：锚点字段齐全可解析；锚点 `limit` 与本次一致。

**B. 当前文件格式自检（R1、R2 都必须先过）**：无空行/未知 kind/半行，以单个换行结尾；解析出的记录条数等于 `Lc`；`reserved` 行之间 `callId` 互不重复，每条 `result` 对应此前一条同 `callId`、同 `seq` 的 `reserved`、且同一 `callId` 至多一条 `result`。**`reserved` + 其 `result` 同 `callId` 是正常配对，不是重复**（口径见 report §7.1.1）。

**期望值按规则分别给**：R1 → `Uc == U`、`Mc == M`；R2 → `Uc == U + 1`、`Mc == M + 1`。**不得把 `Uc == U`/`Mc == M` 当成通用前置**，否则 R2 会因新增记录被无条件拒绝。

| 规则 | 条件 | 结论 |
| --- | --- | --- |
| R1（精确一致） | `C == B` 且 `S == H` 且 `Lc == L` 且 `Uc == U` 且 `Mc == M` | 允许重建为 `{maxSeq:M, used:U}` |
| R2（单个在途） | `C > B`；**前缀**：前 `B` 字节哈希 == `H` 且可完整解析（含 reserved/result 组合合法）、reserved 条数 == `U`、最大 `seq` == `M`；**当前文件**：`Uc == U + 1` 且 `Mc == M + 1`；**增量**：`Lc == L + 1` 且第 `B` 字节后恰为「一行 + 换行」；该行合法 reserved（kind/status/callId/model/provider 合法、新行 callId 未在前缀的 reserved 行出现）；`seq == M + 1`；`ts` 可解析且不早于锚点文件最后一条记录与锚点 `ts` | 允许重建为 `{maxSeq:M + 1, used:U + 1}`（该行对应崩溃窗口内已发出的 1 次调用） |
| 拒绝 | `C < B`，或 R1 下 `C != B` | 疑似回滚或文件被改写 → 停止 |
| 拒绝 | 哈希不匹配（R1 全文件，或 R2 前 `B` 字节） | 与锚点不同源 → 停止 |
| 拒绝 | 行数不匹配（R1 下 `Lc != L`，R2 下 `Lc != L + 1`） | 存在无法解释的增删 → 停止 |
| 拒绝 | R1 下 `Uc != U` 或 `Mc != M`；R2 下 `Uc != U + 1` 或 `Mc != M + 1` | 文件与规则期望不一致 → 停止 |
| 拒绝 | R2 下前 `B` 字节解析出的 reserved 条数 != `U`、最大 `seq` != `M`，或前缀含半行/不以换行结尾 | 前缀无法证明 → 停止 |
| 拒绝 | R2 下新行不是完整合法 reserved（含该行其实是 result、callId 已在前缀的 reserved 行出现） | 增量不是新预约 → 停止 |
| 拒绝 | R2 下 `seq != M + 1`，或时间无法证明 | 序号/时间不可证 → 停止 |
| 拒绝 | 尾部仅多一条 result（`Uc == U`、`Mc == M`、`Lc == L + 1`） | 不属于 R1/R2 → 停止，转人工评估或成对恢复 |
| 拒绝 | 锚点缺失或缺新字段；存在额外记录、半行、空行 | 不得重建；只能成对恢复，或显式记录额度损失 |
| 拒绝 | `callId` 组合非法：两条 reserved 同 callId、result 无对应 reserved、同一 callId 两条 result、result 的 seq 与预约不一致 | 文件已损坏（`ErrCorrupt`）→ 停止；**reserved + 其 result 同 callId 不在此列** |

### 9.3 执行步骤

1. 取锚点：选 `used` 最大且 `limit` 与本次一致的一条；缺 `jsonlBytes/jsonlLineCount/maxSeq` 则停止（不得现场补算后当锚点）。
2. 读数：字节长度、全文件 SHA-256、物理行数、reserved 条数、最大 `seq`（`Get-FileHash` + 只读计数；脚本只读数，判定由人做）。
3. 判定：按 §9.2 表得出允许/拒绝；拒绝即停止并留档。R2 需**解析前 `B` 个字节**（不是前若干行）证明其中 reserved 条数为 `U`、最大 `seq` 为 `M`，再校验 `Uc == U + 1`、`Mc == M + 1`；组合判定按 report §7.1.1（唯一性只约束 reserved，result 只做引用校验）。
4. 写水位：内容为单行 JSON + 换行：`{"maxSeq":M,"used":U,"checksum":"<sha256('maxSeq=M;used=U')>"}`（R2 用 `M+1`/`U+1`）；权限 0o600；先写 `.watermark.tmp` 再改名。
5. 校验：`Open` 成功 → `Used()` 等于 `U`（R1）或 `U+1`（R2）→ `Entries()` 条数等于 `L`（R1）或 `L+1`（R2）——`Entries()` 统计所有 JSONL 记录（reserved 与 result 都计入），不是 `used`；不满足则删掉刚写的水位并停止。
6. 记账：追加一条 `manual-rebuild` 锚点（新的 `jsonlBytes/jsonlLineCount/jsonlSha256/watermarkSha256/used/maxSeq`、依据 R1/R2、操作人、时间、原因），并保留原始现场副本。

### 9.4 明确禁止

- 无锚点、缺 `jsonlBytes/jsonlLineCount/maxSeq`、哈希/字节长度/行数不匹配、序号或时间无法证明时**不得**重建；
- 不得把 `Uc == U`/`Mc == M` 当作 R2 的前置条件（R2 必然 `U + 1`/`M + 1`）；
- 不得用 `used` 推导 JSONL 行数，也不得用 `used + 1` 校验新记录序号；
- 不得用 `AcceptRestore` 代替重建（P2 已拒绝，且 D3 不允许扩大其能力）；
- 不得截断/改写 JSONL（D2 未批准）；
- 不得把 checksum 当作防伪签名（它是无密钥哈希，只防误改）；
- 不得把正常的 `reserved` + `result` 组合（同 `callId` 两行）判成重复 `callId`；也不得把 `result` 的 `callId` 当作新身份去与 `reserved` 争唯一性；
- 不得把本节的人工核验描述成「系统自动校验」「程序已验证」。
## 10. D3 不在本次实施范围内（要求 8）

| 项 | 规定 |
| --- | --- |
| `AcceptRestore` 允许把 used 降到文件值（`:351-358`） | **本次不改**；不加锚点参数、不加二次确认、不改签名 |
| 新增 D3 相关字段/接口 | 禁止 |
| 实施中发现 D1 必须依赖 D3 改动 | 停止并提交新的 D3 方案，不得顺手改 |
| D3 立项 | 由人工单独立项与授权 |

同样不在本次范围：S3-B 探针、真实 LLM 请求、D2 截断恢复、`Open` 初始化水位（D1-e 否决）、checksum/格式/锁改动。

## 11. 实施阶段的停止条件与验收

### 11.1 停止条件（任一触发即停，回报后等指示）

1. 基线 sha256 与 §1 不一致；
2. 需要改动 §2 之外的任何文件；
3. 需要修改既有 23 个测试中的任何一行；
4. 实际 diff 超出 §2 预算（`counter.go` +20~22/-1；`counter_test.go` 纯增加）；
5. 任一既有测试或 R6 用例失败且无法在不修改测试的前提下解释；
6. 发现方案与已确认的五项决策冲突；
7. 需要 Git 写操作、数据库、Key 或真实请求。

### 11.2 验收（实现完成后）

| # | 判据 |
| --- | --- |
| 1 | 31 项测试 PASS（`-count=1`、`-count=3`），R6 两项 `-count=5` PASS |
| 2 | `gofmt -l` 无输出；`go build ./...`、`go vet ./...` exit 0 |
| 3 | diff 预算与 hunk 数符合 §3 |
| 4 | T1/T4/T5 的三重零写入断言全部存在并通过 |
| 5 | 实现报告列出：改动、测试、未执行项（`-race`、掉电、目录 Sync、ACL）、D3 未动 |
| 6 | 未 commit、未碰 DB/Key/探针 |

## 12. 实施清单勾选（授权后逐项打勾）

- [ ] 基线 sha256 复核；
- [ ] H1 哨兵；
- [ ] H2 helper；
- [ ] H3 snapshot 判定；
- [ ] H4 AcceptRestore 守卫；
- [ ] T1–T8 追加；
- [ ] 31 项 + R6 `-count=5` 回归；
- [ ] 门禁（gofmt/vet/build）；
- [ ] diff 预算核对；
- [ ] 实现报告（含 D3 未动声明）。

---

**当前状态：清单已提交，未授权实现；未改 `counter.go`/`counter_test.go`，未开发探针、未触碰 Key/网络/数据库、未执行 Git 写操作。**
