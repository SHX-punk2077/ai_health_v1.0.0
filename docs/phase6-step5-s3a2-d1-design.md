# 第六阶段 Step 5 S3-A2 · D1 Fail-Closed 修改方案（v1 · 待审核）

| 项 | 内容 |
| --- | --- |
| 状态 | **已实施**（m04469 授权；报告见 `docs/phase6-step5-s3a2-d1-report.md`）；D3 仍独立立项、未修改 |
| 日期 | 2026-11-22 |
| 依据 | m04293（D1 选方案 A，先交方案）、m04408（先审方案，不改代码） |
| 对应任务书 | `docs/phase6-step5-s3a2-task.md` |
| 目标文件 | `backend/internal/ai/callcounter/counter.go`（630 行，本方案不改动） |

## 0. 摘要

D1：JSONL 非空但水位文件缺失时，计数器把「没有水位」当成「没有历史」，于是旧副本可以合法回滚、额度被重置。

本方案用 **两个判定点** 封住它：

1. `snapshot` 读到「无水位 + 有记录」时返回 fail-closed 错误（所有读路径与 Reserve/Complete 都经过它）；
2. `AcceptRestore` 在同样条件下拒绝执行，堵死「删水位 → 用 AcceptRestore 重建」这条旁路。

改动量：1 个哨兵 + 1 个内部 helper + 2 处判定，净增约 20 行；不新增文件、不新增依赖、不改数据格式、不改锁与追加语义、不删除任何导出符号。
恢复通道不写进代码：只能「JSONL + watermark 成对、与工作区外锚点匹配」恢复，或在人工核对后按文档重建水位（重建值偏低会被现有前滚逻辑抬高、偏高会被回滚逻辑拒绝，因此只会更保守）。

## 1. 现状与缺陷链

### 1.1 相关代码（现行行号）

| 位置 | 行为 | 与 D1 的关系 |
| --- | --- | --- |
| `readWatermark` `:547-566` | 水位文件不存在时返回 `(nil, nil)`（`:550-551`） | 把「缺失」与「无水位」混为一谈 |
| `snapshot` `:388-404` | 只有 `wm != nil` 才做回滚/前滚比较（`:392`） | 缺失时直接 `return st, nil`（`:404`），旧副本通过 |
| `Reserve` `:269` | 追加 reserved 行后 `_ = c.writeWatermark(...)` | 忽略写失败；下一次 Reserve 会顺手把水位建出来 |
| `AcceptRestore` `:330-359` | 只比对「确认值 == 文件 used」（`:351`），随后写水位（`:358`） | 水位缺失时也能重建，且重建值取文件值 |
| `Open` `:171-173` | 启动即调用 `snapshot` 校验 | 当前对 D1 场景直接放行 |

### 1.2 缺陷链（三条）

- **路径 A（替换 + 删除）**：把 JSONL 换回旧副本（used=3）、删掉 `.watermark` → `Open` 通过且 `Used()=3` → 额度凭空多出。
- **路径 B（删除 + 重建）**：删掉水位 → `AcceptRestore(3)` 成功并写入新水位 → 与路径 A 等价，但留下了「合法重建」的记录。
- **路径 C（删除 + 直接调用）**：删掉水位后直接 `Reserve`，`:269` 会以「文件 used+1」写新水位，旧副本同样被合法化。

三条路径的共同前提都是「JSONL 非空 + 水位缺失被放行」。封住该前提即可同时封住 A/B/C。

## 2. 设计原则

1. **fail-closed**：不确定就不放行；宁可让人工介入，不可让额度被静默重置。
2. **不自动重建**：缺失水位绝不自动补写（这正是路径 C 的成因）。
3. **零写入**：判定失败的路径不改写任何既有文件、不创建新文件、不删文件。
4. **最小侵入**：只在既有判定函数里加分支，不动锁、追加、checksum、格式。
5. **错误可区分**：调用方要能区分「水位缺失（D1）」「文件损坏」「回滚」「额度用尽」，因为处置方式不同。
6. **恢复靠外部证据**：代码只认「成对且一致」的现场；历史额度是否可信，由工作区外的锚点记录决定。

## 3. 判定点总览

| # | 位置 | 触发条件 | 结果 |
| --- | --- | --- | --- |
| P1 | `snapshot`（水位读取之后、比较之前） | `wm == nil` 且 `len(records) > 0` | 返回 `ErrWatermarkMissing`（同时包装 `ErrCorrupt`） |
| P2 | `AcceptRestore`（读记录之后、比对确认值之前） | 同上 | 同一错误，且**不写水位** |

两个判定点合起来覆盖「读」「写」「恢复」三类入口。

## 4. counter.go 的最小修改设计（交付项 1）

### 4.1 新增哨兵（放在现有 `Err*` 声明块 `:53-64` 内）

```go
// ErrWatermarkMissing 表示记录非空但水位文件缺失；D1 规则下必须 fail-closed。
ErrWatermarkMissing = errors.New("callcounter: 水位文件缺失但记录非空")
```

### 4.2 新增内部 helper（放在 `snapshot` 之前）

```go
// missingWatermarkError 构造 D1 fail-closed 错误。
// 同时包装 ErrWatermarkMissing 与 ErrCorrupt：前者供调用方区分处置，
// 后者保持「损坏需人工介入」这一既有语义不变。
func (c *Counter) missingWatermarkError(recordCount int) error {
	return fmt.Errorf("%w: %w: 计数器 %s 有 %d 条记录但缺少水位文件 %s"+
		"（拒绝自动重建；须从备份成对恢复或人工重建水位）",
		ErrWatermarkMissing, ErrCorrupt, c.path, recordCount, c.watermarkPath)
}
```

说明：Go 1.20+ 支持多个 `%w`（本机 Go 1.27.4），`errors.Is` 对两个哨兵都成立。

### 4.3 snapshot 判定（`:388-404`）

现状：

```go
wm, err := c.readWatermark()
if err != nil {
	return nil, err
}
if wm != nil {
	if st.used < wm.Used || st.maxSeq < wm.MaxSeq { /* ErrRollback */ }
	if st.used > wm.Used || st.maxSeq > wm.MaxSeq { /* 前滚写水位 */ }
}
return st, nil
```

改为（伪 diff，实际改 1 行、加 5 行，不重排缩进）：

```diff
-	if wm != nil {
+	if wm == nil {
+		if len(records) > 0 {
+			return nil, c.missingWatermarkError(len(records))
+		}
+	} else {
 		if st.used < wm.Used || st.maxSeq < wm.MaxSeq {
 			return nil, fmt.Errorf(...ErrRollback...)
 		}
 		if st.used > wm.Used || st.maxSeq > wm.MaxSeq {
 			if err := c.writeWatermark(...); err != nil { return nil, err }
 		}
 	}
 	return st, nil
```

行为要点：

- 无水位 + 无记录（`len(records)==0`）：不进入任何写入分支，直接 `return st, nil`，空计数器照常可用；
- 无水位 + 有记录：在任何比较/写入之前返回，因此不会触发前滚写水位（`:399`），也不会创建文件；
- 有水位：完全沿用现有回滚/前滚逻辑，一行不改。

### 4.4 AcceptRestore 守卫（在 `:341-344` 之后插入）

```go
wm, err := c.readWatermark()
if err != nil {
	return err
}
if wm == nil && len(records) > 0 {
	return c.missingWatermarkError(len(records))
}
```

行为要点：

- 判定在「比对 `confirmedUsed`」之前（`:351`），失败时不泄露文件当前 used、不写水位；
- 水位存在（哪怕是 `ErrRollback` 场景）时行为不变：仍可按 `:351-358` 确认并重建水位；
- 空计数器（`len(records)==0`）仍允许 `AcceptRestore(0)` 写 `{0,0}` 水位——这不涉及任何已消耗额度，风险为零。

### 4.5 明确不改的部分

| 不改 | 理由 |
| --- | --- |
| `readWatermark` 的 `(nil, nil)` 语义 | 保持「文件是否存在」的底层事实，由上层判定；`AcceptRestore` 与诊断代码可复用 |
| `Reserve` `:269` 忽略水位写失败 | 失败只会让水位更旧，前滚逻辑会把额度抬高到文件值（更保守）；改成硬失败会引入「请求已发出但预登记未确认」的新歧义 |
| `Open` 不持锁调用 `snapshot` | 属既有并发设计（R6 已覆盖），本轮不扩大范围 |
| checksum 算法、写入方式、锁、JSONL 格式 | 与 D1 无关；改动会破坏既有水位兼容性 |
| 自动截断损坏文件（D2） | m04293 明确未批准 |

### 4.6 变更规模

| 项 | 数量 |
| --- | --- |
| 修改文件 | 1（`counter.go`） |
| 新增导出符号 | 1 个哨兵变量（不破坏 API） |
| 新增内部函数 | 1（`missingWatermarkError`） |
| 判定点 | 2（`snapshot`、`AcceptRestore`） |
| 净增行数 | 约 20 行（含注释） |
| 新增依赖/文件 | 0 |

## 5. watermark 缺失 + JSONL 非空时的错误处理（交付项 2）

### 5.1 判定条件

判定只看两件事：`c.readWatermark()` 返回 `(nil, nil)`（即 `os.ReadFile` 报 `fs.ErrNotExist`），且 `len(records) > 0`。

- 水位文件存在但为空/非法 JSON/checksum 不符/used 越界 → 仍是 `ErrCorrupt`（`:556-564`），不归入 D1；
- JSONL 本身的解析错误优先：`readRecords` 在 `snapshot` 最前面执行（`:370`），损坏行仍先报 `ErrCorrupt`；
- 判定不使用 mtime、大小、进程状态等易变信息，只依赖「文件是否存在 + 记录条数」。

### 5.2 错误类型与文案

- `errors.Is(err, ErrWatermarkMissing)` → true（新增哨兵，表示 D1 场景，处置是「恢复或人工重建水位」）；
- `errors.Is(err, ErrCorrupt)` → true（保持「损坏须人工介入」的既有分类，避免调用方漏处理）；
- 文案包含绝对路径、记录条数、水位路径；**不包含任何记录正文/Token/Key**。

### 5.3 各入口行为

| 入口 | 是否加锁 | 结果 | 写入 |
| --- | --- | --- | --- |
| `Open` | 否（`:171`） | 返回错误，计数器不可用 | 无 |
| `Used` / `Remaining` / `Entries` | 是 | 返回错误 | 无（`defer unlock` 删除锁文件） |
| `Reserve` | 是 | 返回错误，调用方不得发请求 | 无：`appendRecord`（`:265`）不会被调用 |
| `Complete` | 是 | 返回错误 | 无：结果行不会追加 |
| `AcceptRestore` | 是 | 返回错误 | 无：`writeWatermark`（`:358`）不会被调用 |

### 5.4 零写入证据要求（实现阶段测试必须断言）

1. JSONL 的 SHA-256 前后一致、行数一致；
2. `<path>.watermark` 仍不存在（不得被创建）；
3. 目录中不出现 `.watermark.tmp`、不残留 `.lock`；
4. 重开一次（再次 `Open`）仍返回同一错误——不会「第二次就好了」。

### 5.5 恢复通道（代码不放宽）

fail-closed 之后有且只有两条路：

- **成对恢复**：把备份的 JSONL 与 watermark 一起放回，且两者哈希与同一条锚点记录匹配（流程见 §7）；
- **人工重建水位**：在人工核对 JSONL 条数后，写一条合法水位。安全性来自现有前滚逻辑：
  - 重建值 `used` 低于真实条数 → `snapshot` 前滚（`:397-402`）把水位抬到真实值，额度不会被放宽；
  - 重建值高于真实条数 → 触发 `ErrRollback`（`:393-396`），拒绝启动；
  - 因此人工重建只可能「更保守」，不可能多放行。
- 重建步骤（文档级，不写进代码）：停进程 → 确认无 `.lock` → 备份现场到工作区外 → 数 reserved 行得 R → 写 `{"maxSeq":R,"used":R,"checksum":sha256("maxSeq=R;used=R")}` → `Open` 校验 `Used()==R` → 记录一条 `manual-rebuild` 锚点。

## 6. 双缺失与完整状态矩阵（交付项 3）

### 6.1 矩阵

| # | JSONL | watermark | 现行行为 | 本方案行为 | 依据 |
| --- | --- | --- | --- | --- | --- |
| 1 | 不存在 | 不存在 | 通过，used=0 | **不变**，通过，used=0 | 全新计数器；无任何已消耗额度 |
| 2 | 0 字节 | 不存在 | 通过，used=0 | **不变**，通过，used=0 | 等价于不存在（`:415-417`） |
| 3 | 非空 | 不存在 | **通过（缺陷）** | **fail-closed：`ErrWatermarkMissing`** | 本方案 P1/P2 |
| 4 | 不存在 / 0 字节 | 存在且合法 `used=0` | 通过 | **不变**，通过 | 无记录、无消耗，`0 >= 0` |
| 5 | 非空 | 存在且合法（`used >= 文件 used`） | 通过 / 前滚 | **不变** | 既有逻辑 |
| 6 | 非空 | 存在且合法（`used < 文件 used` 或 `maxSeq < 文件`） | 前滚抬高 | **不变** | 只会更保守 |
| 7 | 不存在 / 更旧 | 存在且 `used > 0` | `ErrRollback` | **不变** | 既有回滚检测 |
| 8 | 非空 | 存在但 JSON/checksum/used 非法 | `ErrCorrupt` | **不变** | `:556-564` |
| 9 | 非空但行损坏 | 不存在 | `ErrCorrupt` | **不变**（先报损坏） | `readRecords` 先行 |

### 6.2 为什么「两个都不存在」必须允许

全新计数器天然没有任何文件；如果双缺失也 fail-closed，S3-B 第一次 `Reserve` 就永远起不来。安全性来自「没有任何记录 ⇒ 没有任何已消耗额度可被回滚」，这与「有记录却声称从未消耗」是本质不同的两种状态。

0 字节 JSONL 与不存在等价：没有可解析的记录，用量只能是 0。

### 6.3 崩溃窗口（必须写在实现报告里）

若进程在 `Reserve` 的「`appendRecord` 已 fsync、`writeWatermark` 未成功」之间崩溃，且此前从未建过水位，则落盘状态是「非空 JSONL + 无水位」⇒ 本方案下计数器会 fail-closed，需要人工恢复。这是方案 A 的既定代价：该次调用已经发生、额度必须被计入，自动重建会让「删水位」重新变成可用旁路，因此**不接受自动修复**。

## 7. 已有备份恢复时如何验证历史额度（交付项 4）

### 7.1 外部锚点（沿用 S3-A §8，不新增代码）

锚点文件保存在**工作区之外**（人工管理，不进 Git），每行一条 JSON：

```json
{"ts":"2026-11-22T10:00:00Z","event":"reserve","jsonlSha256":"...","watermarkSha256":"...","used":12,"limit":200}
```

事件取值：`before-run`（开跑前）、`reserve`（每次预登记后）、`restore`（恢复后）、`manual-rebuild`（人工重建水位后）。

### 7.2 恢复流程（命令级，7 步）

1. **冻结现场**：停掉所有可能使用该计数器的进程；确认 `<path>.lock` 不存在或对应进程已死；把当前 `.jsonl`、`.watermark`、`.lock` 只读复制到工作区外留档（**不覆盖原始文件**）。
2. **取锚点**：从锚点文件取最近一条 `used` 最大的记录，记下 `used`、`limit`、双哈希；同时确认 `limit` 与本次运行一致（额度上限变了则整套判据失效）。
3. **算备份哈希**：对备份对分别计算 SHA-256（`Get-FileHash -Algorithm SHA256` 或 `certutil -hashfile <file> SHA256`），转小写。
4. **双哈希必须同源**：两个哈希必须**同时**匹配**同一条**锚点记录；只匹配其一是无效恢复（说明两文件来自不同时间点）。
5. **额度单调**：备份的 reserved 行数必须 `>=` 最近锚点 `used`，且 `> =` 已发出的物理请求数；任何「恢复后 used 变小」一律拒绝——这正是 D1 要防的。
6. **成对放回**：JSONL 与 watermark 必须同时放回同一路径，**禁止**只恢复一个文件；放回后不手工改内容。
7. **启动校验 + 记账**：`Open` 成功 → `Used()` 必须等于锚点 `used` → 追加一条 `restore` 锚点（含新双哈希与 used）→ 才能继续。

### 7.3 判据表

| 情形 | 处置 |
| --- | --- |
| 双哈希匹配同一锚点、used 不减 | 允许恢复，走第 6-7 步 |
| 只匹配 jsonl（watermark 是旧的或缺失） | 拒绝；不得单文件恢复 |
| 只匹配 watermark（jsonl 是旧副本） | 拒绝；这正是路径 A |
| 都不匹配但有更新的锚点 | 以更新的锚点重做第 2-6 步 |
| 都不匹配且无锚点 | 不得恢复；只能新建计数器并显式记录额度损失（人工决策、留档） |
| 恢复后 used 低于锚点 used | 拒绝；必要时按 §5.5 人工重建水位，而不是降额度 |

### 7.4 禁止事项

- 不得用 `AcceptRestore` 把 used 降到文件值来「配合恢复」；本方案已让它在水位缺失时直接失败，且把「降额度」列为待审问题（§11.3）。
- 不得手工截断或改写损坏的 JSONL（D2 未批准）；原始文件必须保留。
- 不得把 watermark 的 checksum 当作防伪签名：它是无密钥哈希，只能防误改。

## 8. 单元测试与回归设计（交付项 5）

### 8.1 新增测试（8 项，均用 `t.TempDir()`，不触碰真实计数器）

| ID | 名称 | 准备 | 动作 | 断言 |
| --- | --- | --- | --- | --- |
| T1 | `TestMissingWatermarkNonEmptyJSONLFailsClosed` | 正常 Reserve 2 次 | 删除 `.watermark`，`Open` | `errors.Is(err, ErrWatermarkMissing)` 且 `errors.Is(err, ErrCorrupt)`；wm 仍不存在；JSONL 哈希与行数不变；无 `.lock`/`.tmp` 残留；再次 `Open` 仍失败 |
| T2 | `TestMissingWatermarkZeroByteJSONLAllowed` | 建 0 字节 JSONL，无 wm | `Open` → `Reserve` | Open 成功、Used=0；Reserve 成功并写出 wm（`used=1`） |
| T3 | `TestEmptyCounterWithoutAnyFilesAllowed` | 空目录 | `Open` → `Used()` → `Reserve` | Open 成功、Used=0、Reserve 后 wm 存在且 used=1 |
| T4 | `TestWatermarkDeletedAfterOpenFailsClosed` | Open 成功并 Reserve 1 次 | 删除 wm 后调用 `Used`/`Reserve`/`Complete`/`Entries` | 四者全部返回 `ErrWatermarkMissing`；JSONL 行数不变；Complete 未追加结果行 |
| T5 | `TestAcceptRestoreRejectsMissingWatermark` | Reserve 2 次后删 wm | `AcceptRestore(2)` | 返回 `ErrWatermarkMissing`；wm 仍不存在（不得被重建）；JSONL 不变 |
| T6 | `TestManualRebuildWatermarkRestoresQuota` | 由 T1 的 fail-closed 状态出发 | 手工写 `{maxSeq:2,used:2,checksum}`，`Open` → `Used` → `Reserve`（limit=2） | Open 成功、Used=2、`Reserve` → `ErrQuotaExceeded`（额度没有被放宽） |
| T7 | `TestWatermarkZeroUsedWithMissingJSONLAllowed` | 只写合法 wm `{0,0}` | `Open` → `Used` | 成功、Used=0（矩阵第 4 行） |
| T8 | `TestWatermarkPresentJSONLMissingRollback` | 只写合法 wm `{2,2}` | `Open` | `ErrRollback`（既有行为，防误改） |

补充说明：

- T1/T4/T5 的「零写入」用「文件 SHA-256 + 行数 + 目录清单」三重断言，而不是只看错误；
- T6 是**正例关键**：证明 fail-closed 之后存在一条不放宽额度的恢复路径；
- 错误优先级（损坏 JSONL 先报 `ErrCorrupt`）由既有 `TestCorruptSequenceRejected` 覆盖：它在无水位的情况下写入非法序号，本方案下仍应在 `readRecords` 处先失败。

### 8.2 回归清单

| 用例 | 为何不受影响 |
| --- | --- |
| `TestStaleWatermarkHealedForward` | 水位存在（`{1,1}`），走前滚，未进入 P1 |
| `TestTamperedWatermarkRejected` | 水位存在但 checksum 错，`readWatermark` 先报 `ErrCorrupt` |
| `TestRollbackDetectedAndRestoreRequiresConfirmation` | 删除 JSONL 时水位仍在，走既有 `ErrRollback`；`AcceptRestore` 时水位存在，P2 不触发 |
| `TestProcessExitStillConsumesQuota` | 先 Reserve（已写 wm）再退出，重开时水位存在 |
| `TestHalfLineWriteFailsClosed` / `TestCorruptSequenceRejected` | 都是无水位 + 损坏行，`readRecords` 先失败（矩阵第 9 行） |
| `TestConcurrentReservationsNoDuplicates` | 全程正常 Reserve，水位随写随存在 |
| `TestCrossProcessLockFailsClosed` | 空目录 + 持锁，与其他文件无关 |
| R6 两个跨进程用例 | 见 §9 |

全量回归：既有 23 项 + 新增 8 项 = **31 项**，`-count=1` 与 `-count=3` 各跑一次；R6 两项另跑 `-count=5`。

### 8.3 仍然无法测试（如实保留）

掉电/磁盘故障持久性（R1，已书面接受）、Windows 目录项 Sync（R4）、ACL 语义（R5）、`-race`（本机 `CGO_ENABLED=0` 且无 gcc）、真实崩溃注入下的「行已落盘、水位未落盘」组合。不得把它们写成已通过。

## 9. 对现有 R6 跨进程测试的影响（交付项 6）

### 9.1 结论：无功能影响，必须复跑确认

| 维度 | 判断 |
| --- | --- |
| 数据前置 | R6 两用例都在 `t.TempDir()` 空目录 `Open` → 矩阵第 1 行（双缺失）→ 允许，P1 不触发 |
| 水位操作 | R6 全程不删除、不改写 `.watermark`；每次 Reserve 后水位都存在（`:269`） |
| 并发语义 | P1 只是水位读取之后的只读判定，不加锁、不加文件、不改锁等待与轮询间隔 |
| 序号分配 | `seq = maxSeq + 1` 未变；报告中的成功集合（A 12 次、B 8 次）不受影响 |
| 错误路径 | R6 关注的是 `ErrQuotaExceeded`/`ErrLocked`，P1 不会在这些场景触发 |

### 9.2 复跑口径

- 实现阶段必须复跑 `go test -count=1 -v ./internal/ai/callcounter/`（31 项全 PASS）与两个 R6 用例 `-count=5`；
- 若 R6 失败，一律按回归处理并停止，不得调宽测试判据；
- 唯一可能的新失败点：R6 用例 2 的 A 进程若恰好在「reserved 已写、watermark 写失败」时崩溃，B 进程会 fail-closed 而非拿到剩余额度。当前本地 NTFS 上 `writeWatermark` 正常，概率极低；若真实出现，应记录为「fail-closed 生效」而不是放宽判定（并在实现报告中说明）。

## 10. 兼容性与迁移

| 项 | 结论 |
| --- | --- |
| 仓库内真实计数器 | 不存在（`.tmp/step5_s3_calls.jsonl` 从未创建；S3-B 探针未开发，包内无生产调用方） |
| 既有测试数据 | 全部由 `t.TempDir()` 生成，一次性；无迁移负担 |
| 旧版本留下的计数器（若在仓库外） | 水位缺失将 fail-closed；按 §5.5 人工重建或 §7 成对恢复，不提供自动迁移代码 |
| API 兼容性 | 只新增哨兵变量与错误类型，不删除、不改签名、不改格式 |
| 回滚本方案 | 删除两个判定即可回到现行行为（不建议；会重新打开 D1） |

## 11. 风险、开放决策与待拍板项

### 11.1 风险

| ID | 风险 | 等级 | 缓解 |
| --- | --- | --- | --- |
| R-a | 首次 Reserve 的崩溃窗口会让计数器进入需人工恢复状态 | 中 | 接受为方案 A 代价；§5.5 给出只可能更保守的重建路径；实现报告必须写明 |
| R-b | 人工重建时写错 used | 低 | 偏低会被前滚抬高、偏高会被回滚拒绝，不会放宽额度 |
| R-c | 恢复时只放回一个文件 | 中 | §7 强行要求成对 + 双哈希同源；失败即 fail-closed |
| R-d | 调用方把 `ErrWatermarkMissing` 当普通错误重试 | 低 | 同时包装 `ErrCorrupt`；探针实现阶段要求「非配额错误即停止」 |
| R-e | checksum 被误当防伪 | 低 | §7.4 明确它是无密钥哈希；锚点在外部 |

### 11.2 待人工拍板的决策（请逐条回复）

| ID | 决策 | 推荐 | 影响 |
| --- | --- | --- | --- |
| D1-a | 是否新增并导出 `ErrWatermarkMissing`，同时包装 `ErrCorrupt` | **是** | 调用方可区分 D1 与一般损坏；不破坏既有 `errors.Is(..., ErrCorrupt)` |
| D1-b | 是否允许「人工重建水位」作为文档流程（不写代码 API） | **是** | 否则首次 Reserve 崩溃窗口无法恢复；代码侧不新增旁路 |
| D1-c | `Reserve` 中水位写失败是否升级为硬失败 | **否（保持忽略）** | 保持「额度只更保守」；升级会引入「请求已发出但预登记未确认」歧义 |
| D1-d | 0 字节 JSONL 是否等同不存在 | **是** | 矩阵第 2 行；无可回滚额度 |
| D1-e | `Open` 是否初始化 `{0,0}` 水位 | **否** | `Open` 不持锁，写入会引入跨进程竞态与新崩溃面 |

### 11.3 顺带发现（不在本轮范围）

现有 `AcceptRestore` 允许在「水位超前」时把 used 降到文件值（`:351-358`），这与「额度只增不减」存在张力。本方案**不改**它，但建议单列为 **D3** 后续审查：要么要求同时提供锚点证据，要么把「降额度」改成显式二次确认。

## 12. 结论与下一步

- 方案仅 2 个判定点，约 20 行，封住 D1 的三条利用路径，不改变任何既有语义；
- 恢复不依赖新代码，依赖「成对 + 锚点 + 额度单调」的人工流程；
- R6 无功能影响，实现阶段 31 项复跑即可确认；
- **本轮未改任何代码**；`counter.go` 仍为 630 行、mtime 未变，`counter_test.go` 仍为 23 项；
- 实现阶段（S3-A2-实现）需在你批准本方案后另行授权；S3-B 探针仍未授权。
