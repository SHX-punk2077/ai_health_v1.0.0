# 第六阶段 Step 5 · S3-A 最终验收报告（修订版 v2）

- 文档状态：**有条件通过**（依据 m04214 阶段结论）。本版仅落实 m04214 的 7 项要求，不构成对 S3-B 的授权。
- 首版日期：2026-11-22；本版日期：2026-11-22
- 修订范围：仅本报告 + `docs/README.md` 索引描述。**未修改计数器代码**（审查发现见 §10，按第 7 条先报告、等授权）。
- 结论摘要：计数器在「进程崩溃」语义下的 6 项可靠性要求已验证；**掉电持久性、Windows 目录 Sync、文件权限 ACL、两个独立进程同时 Reserve、`-race` 五项未验证**，已在 §4 明确标注，不得视为通过。

## 0. 修订对照（m04214 七项）

| # | 要求 | 落实位置 |
| --- | --- | --- |
| 1 | 保留 R1–R5，不得把未验证项描述为通过 | §4 三态矩阵、§11 风险表（R1–R5 原文保留，新增 R6） |
| 2 | 补充 JSONL 与 watermark 在不同崩溃位置的恢复规则，重点水位落后/超前 | §5 崩溃点矩阵与两条判定规则 |
| 3 | 确认是否做了两独立进程同时 Reserve；没有则标记未验证 | §6（结论：**未验证**，仅验证了跨进程锁互斥与进程内并发） |
| 4 | Complete 失败时额度仍有效、不得重复发送 | §7（契约 + 现有证据 + S3-B 强制要求） |
| 5 | 保留 `-race` 未执行事实 | §4、§9（标「未执行」，不标通过） |
| 6 | 补 S3-B 前 JSONL/watermark 外部备份与 SHA-256 锚点要求 | §8 |
| 7 | 只改报告与必要文档，不改代码；发现缺陷先报告等授权 | 本报告为唯一交付改动；§10 列 D1/D2 待授权 |

## 1. 本轮边界执行情况（沿用首版）

| m04126 要求 | 执行情况 |
| --- | --- |
| 只实现和验证调用计数器，不开发 DeepSeek 探针 | 仅新增计数器包；无 `cmd/llmprobe`、无 HTTP/LLM 客户端代码 |
| 不配置、读取或使用真实 API Key | 未读取任何 Key 变量，未打印 Key，计数器不感知 Key |
| 不发送任何真实 LLM 请求 | 计数器包无网络代码；测试仅本地文件 I/O 与进程控制 |
| 不连接或修改数据库，不 Migration/Seed | 未启动数据库连接、未执行 migrate、未触碰任何库 |
| 不修改 Prompt/RAG/Rerank/AIService/业务接口 | 除新增包外零改动 |
| 不执行 Git 写操作 | 无 add/commit/push/reset/checkout/switch/clean/stash |

本轮（v2）同样未执行上述任何被禁止动作；未新增测试、未改实现。

## 2. 交付物与文件变更清单

| 文件 | 类型 | 行数 | 说明 |
| --- | --- | --- | --- |
| `backend/internal/ai/callcounter/counter.go` | 新增（首版） | 630 | 计数器实现 |
| `backend/internal/ai/callcounter/counter_test.go` | 新增（首版） | 638 | 19 个测试（含 3 个子进程 helper） |
| `docs/phase6-step5-s3a-report.md` | 新增 → 本版重写 | 本文件 | S3-A 最终验收报告（v2） |
| `docs/README.md` | 修改（1 行描述更新） | — | 索引行改为「条件通过（修订版 v2）」 |
| `.tmp/step5_s3a_counter_test.log` | 产物（首版） | — | 全量测试 `-v` 输出 |
| `.tmp/step5_s3a_stress.log` | 产物（首版） | — | `-count=5` 稳定性复跑 |

## 3. 实现设计（含代码位置）

| 能力 | 位置 |
| --- | --- |
| 打开并立即校验既有内容 | `counter.go:148` `Open`（内部调 `snapshot`） |
| 预登记：额度检查 → 追加 reserved → Sync → 写水位 | `counter.go:230` `Reserve`，写水位在 `:269`（`_ = c.writeWatermark(...)`，失败不回滚、只更保守） |
| 结果行追加 | `counter.go:281` `Complete` |
| 额度计算与回滚判定 | `counter.go:369` `snapshot`，水位比较在 `:392` |
| 记录解析与严格校验 | `counter.go:407` `readRecords`、`:472` `validateRecord` |
| 单行追加 + fsync | `counter.go:523` `appendRecord` |
| 水位读写与校验和 | `counter.go:547`/`:568`/`:597` |
| 独占锁 | `counter.go:603` `lock`（`O_CREATE\|O_EXCL`） |

三个文件同目录：`<path>.jsonl`（记录）、`<path>.watermark`（水位）、`<path>.lock`（锁）。
不变量：先落盘后调用；额度只数 reserved 行；损坏即停；水位只能前滚（保守方向）；回滚需人工确认且不放宽额度。

## 4. 验证矩阵（三态，禁止把未验证项写成通过）

| 要求 | 状态 | 依据 / 边界 |
| --- | --- | --- |
| 独占锁（同进程） | 已验证 | `TestExclusiveLockFailsClosed`：占锁后 `Reserve`/`Used` 均 `ErrLocked`，零写入 |
| 独占锁（跨进程互斥） | 已验证（仅互斥） | `TestCrossProcessLockFailsClosed`：子进程持锁 → 父进程 `ErrLocked`，零写入 |
| 两个独立进程**同时** Reserve | 已验证（R6） | `TestCrossProcessConcurrentReserveExhaustsQuota`：同一起跑门、limit=20，成功 20 次、序号 1..20 无重，尝试窗重叠；见 §6 与 `docs/phase6-step5-s3a-r6-report.md` |
| 并发登记（进程内） | 已验证（进程内） | `TestConcurrentReservationsNoDuplicates`：8×5、limit=20，成功恰 20、序号 1..20 无重无缺 |
| 半行写入识别 | 已验证 | `TestHalfLineWriteFailsClosed`：三类损坏均 `ErrCorrupt`，原文件零改写 |
| 进程异常退出（正常退出码 3） | 已验证 | `TestProcessExitStillConsumesQuota`：used=1、remaining=2、下一序号 2 |
| 进程被硬杀（Kill） | 已验证 | `TestHardKillAfterReserveKeepsQuota`：used=1，额度未释放 |
| 行写入调用 `fsync` 且崩溃后可见 | 已验证（进程崩溃语义） | `appendRecord` 每次 `f.Sync()`；崩溃测试中记录完整可读 |
| **掉电 / 磁盘故障持久性** | **未验证** | 干跑无法证明；R1 |
| **Windows 目录 Sync 语义** | **未验证** | 未对目录做 `Sync`，Windows 下亦无定义行为；R4 |
| **文件权限 ACL 语义** | **未验证** | `0o600` 在 Windows 仅映射只读位，ACL 未测；R5 |
| 副本恢复 / 回滚拦截 | 已验证 | `TestRollbackDetectedAndRestoreRequiresConfirmation`：回退 `ErrRollback`，`AcceptRestore(3)` 后仍不放宽额度 |
| 水位前滚 | 已验证 | `TestStaleWatermarkHealedForward`：水位 1/1、文件 2 → 抬到 2 |
| 水位篡改 | 已验证 | `TestTamperedWatermarkRejected`：checksum 不符 → `ErrCorrupt` |
| `-race` | **未执行** | `CGO_ENABLED=0` 且无 gcc，`go test -race` 报 `requires cgo`；不标通过 |

## 5. 崩溃点与恢复规则（重点：水位落后 / 水位超前）

水位文件内容 `{"maxSeq":N,"used":M,"checksum":...}`；记录文件每次调用追加 1 行 reserved、可选 1 行 result。判定在 `snapshot`（`counter.go:369-406`）：

- **文件 `used < wm.Used` 或 `maxSeq < wm.MaxSeq`** → `ErrRollback`（水位超前），拒绝一切读写；只有 `AcceptRestore(文件实际 used)` 且 `used <= limit` 才能解除。
- **文件 `used > wm.Used` 或 `maxSeq > wm.MaxSeq`** → 自动把水位前滚到文件值（水位落后），不释放任何额度。
- **文件与水位一致** → 正常。
- **水位文件缺失** → 视为无锚点、**不做回滚检测**（见 D1）。

| # | 崩溃位置 | 磁盘状态 | 下次 Open / 下一次 Reserve | 额度 | 处置 |
| --- | --- | --- | --- | --- | --- |
| 1 | Reserve 之前 | 无新行 | 正常 | 不变 | — |
| 2 | reserved 行写入中途（半行） | 最后一行无换行 | `ErrCorrupt`（整文件拒读） | 保守：无法计数即拒绝服务 | 人工截断半行（D2），不得自动修复 |
| 3 | reserved 行已 Sync、水位未写 | 文件 N+1 行，水位 N | 前滚水位到 N+1 | 已占 1 次 | 无需人工 |
| 4 | 水位 `.tmp` 已写、rename 未完成 | 旧水位仍生效 + 新行 | 同 #3 前滚 | 已占 1 次 | 残留 `.tmp` 不参与校验，可人工删除 |
| 5 | 水位 rename 后 | 文件与水位一致 | 正常 | 已占 1 次 | — |
| 6 | 请求进行中进程死亡 | reserved 行无 result | 正常（不闭合记录合法） | 已占 1 次 | 直接继续，序号不复用 |
| 7 | result 行写入中途 | 最后一行无换行 | `ErrCorrupt` | 已占 1 次 | 人工处理（D2）；**不得重发该次请求** |
| 8 | result 行已 Sync | reserved+result | 正常 | 已占 1 次 | — |
| 9 | 恢复旧副本（水位超前） | 文件 used < 水位 used | `ErrRollback` | 文件值 | 人工调查后 `AcceptRestore(实际值)`，并记新锚点 |
| 10 | 水位文件被删、文件回退 | 无锚点 | **检测不到**（D1） | 按文件值 | 依赖 §8 外部 SHA-256 锚点 |

要点：**水位落后一律前滚（只会更保守），水位超前一律 fail-closed**；任何情况下都不存在「自动把额度改小」的路径。

## 6. 跨进程并发测试（第 3 条；R6 已补测）

**「两个独立进程同时 Reserve」已于 R6 补测通过**（m04293 授权，2026-11-22；仅新增 `counter_test.go` 用例与子进程 helper，`counter.go` 未改）。完整方法、日志与未覆盖场景见 `docs/phase6-step5-s3a-r6-report.md`。

| 场景 | 状态 | 说明 |
| --- | --- | --- |
| 进程内多 goroutine 同时 Reserve | 已验证 | `TestConcurrentReservationsNoDuplicates`：8×5、limit=20，恰 20 次成功、序号无重无缺；只证明进程内互斥 |
| 跨进程锁互斥（一方持锁，另一方被拒） | 已验证 | `TestCrossProcessLockFailsClosed`：子进程持 `.lock`，父进程 `WithLockWait(200ms)` → `ErrLocked`、零写入 |
| 两个独立进程**同时** Reserve（真实竞争） | **已验证（R6）** | `TestCrossProcessConcurrentReserveExhaustsQuota`：同一起跑门、limit=20、两进程各 12 次；合计成功 20、序号 1..20 无重无缺、无 `ErrCorrupt`/其他错误；尝试窗重叠，最长锁等待 109ms / 190ms |
| 异常退出后额度保留（跨进程） | **已验证（R6）** | `TestCrossProcessAbruptExitKeepsQuotaUnderContention`：A 预登记 3 次后 `os.Exit(3)`，B 仅得剩余 5 次（序号 4–8）、15 次 `ErrQuotaExceeded`；`Used()=8`，序号不复用 |

R6 门禁：包内 23 项 PASS（2.957s）；`-count=3` ok（6.790s）；新增两项 `-count=5` ok（5.937s）。

结论边界：跨进程并发登记只在「同机、本地 NTFS、2 个进程、仅 `Reserve`」条件下验证。**不覆盖**：掉电持久性（R1）、目录 Sync（R4）、权限 ACL（R5）、`-race`、3+ 进程、`Reserve`×`Complete` 交叉、写行/写水位中途崩溃注入、多机/网络文件系统。

## 7. Complete 失败时的额度与重发规则（第 4 条）

**契约（必须由 S3-B 探针强制遵守）：**

1. 额度在 `Reserve` 成功时即已占用，与 `Complete` 是否成功无关；`Complete` 失败**不会**释放额度，包内也不存在释放 API。
2. `Complete` 失败时**不得重复发送同一请求**。正确处置：记录 `failed/unknown`、停止本次执行、保留 reserved 行；后续是否继续由人工决定（继续则消耗新额度，且必须新 `Reserve`）。
3. 同一 `Reservation` 重复 `Complete` 会被 `ErrInvalid` 拒绝（`callId 已有结果行`），既不会重复记账，也不会清账。
4. `Complete` 因锁冲突/文件损坏失败时：仍然是「已消费」，且此时应停止（损坏需人工处理）。

**现有代码/测试证据：**

- 额度只由 reserved 行计数（`snapshot`，`counter.go:369`），result 行不参与；
- `TestQuotaCountsReservedNotResults`：写入 success 结果后 used 仍为 2、remaining=0、第 3 次 Reserve 仍 `ErrQuotaExceeded`；
- `TestDuplicateResultRejected`：第二次 `Complete` → `ErrInvalid`，文件仍为 2 行；
- `TestResultForUnknownReservationRejected`：未登记 callId 的结果被拒，不写行、不影响额度。

**尚未验证的部分（不得表述为已通过）**：真实调用路径下「Complete 写失败 → 不重发」的行为，取决于 S3-B 探针实现；本轮无探针，故仅为契约要求。

## 8. S3-B 前的备份与 SHA-256 锚点要求（第 6 条）

目的：弥补「水位文件缺失/被替换后回滚不可检测」（D1），并为 D2 的人工修复提供对照。

1. **位置**：工作区之外（例如 `D:\backup\ai_health_step5\`），不得放进 Git、不得放进 `.tmp`、不得写进报告正文。
2. **时机**：首次真实调用前；每次执行会话结束后；任何人工修复前后；任何恢复操作前后。
3. **内容**：`step5_s3_calls.jsonl`、`step5_s3_calls.jsonl.watermark` 的副本（按时间戳命名），以及锚点记录 `anchors.txt`。
4. **锚点格式**（每行一条，追加写入）：
   ```
   ts=<RFC3339> event=<before|after|restore> jsonl_sha256=<64hex> watermark_sha256=<64hex> used=<n> limit=<n>
   ```
   哈希用 `Get-FileHash -Algorithm SHA256` 计算。
5. **开跑前校验**：比对当前 jsonl 的 SHA-256 与最近一条锚点；不一致、或当前 used 小于锚点 used → **停止**，人工调查；不得直接 `AcceptRestore` 放行。
6. **恢复规则**：只允许恢复到哈希与某条锚点完全匹配的副本；恢复后立即重算水位、写新锚点（`event=restore`），且 used 序列必须单调不减。
7. **限额核对**：锚点中的 `limit` 必须与计划额度（首轮 ≤5）一致；不一致即停止。
8. **失败即停**：锚点文件损坏、哈希无法计算、备份目录不可写 → 不执行任何真实调用。

## 9. 实际结果（本轮复跑，未改代码）

| 项 | 结果 |
| --- | --- |
| `gofmt -l ./internal/ai/callcounter` | 无输出 |
| `go vet ./internal/ai/callcounter/` | exit 0 |
| `go test -count=1 -v` | 19 个测试全部 PASS（exit 0），包耗时 1.705s |
| `go test -count=5` | PASS（exit 0），5.306s（无偶发失败、无残留锁） |
| `go test -count=1`（R6 后复跑） | 23 个测试全部 PASS（exit 0），2.957s；`-count=3` ok（6.790s） |
| `go build ./...` / `go vet ./...`（backend 全量） | 均 exit 0 |
| `go test -race` | **未执行**（`requires cgo`；本机 `CGO_ENABLED=0`，无 gcc） |

命令环境：`GOTMPDIR`/`GOCACHE`/`TEMP`/`TMP` 全部指向工作区内目录，避免沙箱拒绝写 `%TEMP%`。

## 10. 审查发现（仅报告，等授权后再改）

| 编号 | 发现 | 影响 | 建议 | 状态 |
| --- | --- | --- | --- | --- |
| D1 | 水位文件缺失时不报错、也不做回滚检测（`counter.go:551` 返回 nil；`snapshot` 在 `wm == nil` 时跳过比较） | 仅删水位即可让旧副本「合法」回滚，额度可被复用 | **已决策方案 A**（m04293）：水位缺失且记录非空 → fail-closed；实现需改 `counter.go` | 决策已定，**实现待授权**（须先提交修改方案；当前代码行为未变） |
| D2 | 任何半行（含 result 行）都会让整文件不可读，且无自动修复 | fail-closed 安全，但需人工截断 | 保持不自动修复；人工步骤须保留原始损坏文件、不得覆盖、不得丢失已消耗的 reserved 额度 | **未批准自动截断**（m04293）；恢复规范待另批 |

按第 7 条，S3-A 正文修订轮**未修改** `counter.go` / `counter_test.go`；R6 轮（m04293）仅新增 `counter_test.go` 用例与 helper，`counter.go` 仍未修改（630 行，mtime 未变）。

## 11. 遗留风险（R1–R5 保留原文，新增 R6）

| 编号 | 风险 | 等级 | 说明 |
| --- | --- | --- | --- |
| R1 | 掉电/磁盘故障持久性不可证 | 中（已接受） | 只能证明「进程崩溃后行仍在」；**用户已书面接受该边界**（m04293），不得宣称已验证 |
| R2 | 锁文件残留 | 低 | 持锁瞬间被硬杀会留下 `.lock`，后续全部 `ErrLocked`；需人工删除，不自动清理 |
| R3 | 记录与水位同时丢失 | 低 | 无外部锚点则回滚不可检测；由 §8 锚点要求缓解 |
| R4 | 目录项未 fsync | 低 | Windows 对目录 `Sync` 无定义行为；新建文件本身已 `Sync` |
| R5 | 文件权限语义 | 低 | `0o600` 在 Windows 只映射只读位，不等于 ACL 保护 |
| R6 | 两独立进程同时 Reserve 未验证 | 已消解 | R6 补测通过（2026-11-22）：成功 20 次、序号 1..20 无重、尝试窗重叠；见 §6 与 `docs/phase6-step5-s3a-r6-report.md`。仍未覆盖写行/写水位中途崩溃注入与 3+ 进程 |

## 12. 未执行项与合规声明

- 未读取/设置/打印任何 API Key；未访问任何 LLM 端点；无 HTTP 客户端依赖。
- 未连接 MySQL/Redis；未执行 Migration/Seed；未创建或修改任何数据库。
- 未修改 Prompt、RAG、Rerank、AIService、路由、DTO、配置默认值。
- 未新增第三方依赖；未创建真实计数器文件（`step5_s3_calls.jsonl` 仍不存在，避免预置状态）。
- 未执行任何 Git 写操作。
- R6（m04293）：仅新增 `counter_test.go` 用例与两个子进程 helper；未改 `counter.go`；未读 Key、未联网、未连库。

## 13. Git 状态（只读核对，本版落盘后）

| 项 | 值 |
| --- | --- |
| 分支 / HEAD | `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变） |
| 阶段内提交 | 0 |
| 工作区（默认 porcelain，目录折叠） | 122 项 = 46 修改 + 76 未跟踪条目（含 R6 报告 1 个） |
| 工作区（`-uall`，按文件计） | 212 个文件 = 46 修改 + 166 未跟踪 |
| `git diff --check` | exit 0 |
| stash | 空 |

## 14. 结论

S3-A **有条件通过**，条件已按 m04293 的决定部分闭合：

- 通过范围（进程崩溃语义）：锁互斥、进程内并发、半行识别、崩溃后额度保留、水位前滚与回滚拦截。
- **R6 已补测通过**：两个独立进程同时 Reserve 的真实竞争（成功 20 次、序号 1..20 无重无缺、尝试窗重叠、无损坏）与异常退出后的额度保留（崩溃进程的 3 次额度未被复用）。详见 `docs/phase6-step5-s3a-r6-report.md`。
- 仍未验证、不得表述为通过：掉电/磁盘故障持久性（R1，已由用户书面接受为不可证）、Windows 目录 Sync（R4）、文件权限 ACL（R5）、`-race`；另见 R6 报告的 10 项未覆盖场景。
- **D1 已决策为方案 A**（JSONL 非空 + watermark 缺失 → fail-closed），但实现需要修改 `counter.go`，**尚未实现**，当前代码行为仍是「检测不到」，须先提交修改方案再动代码。
- **D2 未批准**：不得自动截断损坏文件；恢复规范必须保留原始损坏文件，并保证已消耗的 reserved 额度不丢失。

S3-B/S3-C 仍未授权。下一步：提交 D1 实现方案（含测试与恢复流程）、给出 D2 人工恢复规范，再申请进入 S3-B。
