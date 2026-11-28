# S3-F-002 阶段集中验收报告

## 当前状态摘要（截至 2026-11-26）

**阶段结论：CONDITIONAL PASS；S3-F-002 尚未全部完成。** 本摘要依据 C1/C4 定向证据、C3 Docker/Linux 冻结权限设计审查及 R-11 Windows 与 Linux Docker 复验结果更新。原历史报告保留在下方历史快照中，不作为当前状态入口。

| 项目 | 当前状态 | 依据与边界 |
|---|---|---|
| C1 Stage 0 | **PASS** | Docker Stage 0 报告 SHA-256 为 `AF24EF813318C368A8F6E609170C8EC3940573D2EBC31725E9704306F038DEA5`；报告原件可访问且哈希匹配。 |
| C1 Stage 1 | **PASS（指定 Race 测试）** | `go test -race ./internal/ai/callcounter -run '^TestConcurrentReservationsNoDuplicates$' -count=1` 输出 `ok ai_health/internal/ai/callcounter 1.208s`，退出码 0。此定向测试不代表所有并发场景通过。 |
| C2 离机备份比对 | **BLOCKED** | 未提供并授权指定备份介质/位置、只读访问范围、备份时间点与完整性资料、权威基准及差异验收方法；未访问备份介质。后续须由用户明确上述输入及操作授权，再制定比对方案；条件满足前保持阻塞，不读取或改写备份。 |
| C3 Docker/Linux 权限与挂载 | **设计局部核验；运行验收 NOT VERIFIED** | 冻结验收边界为：API 非 root；预算目录明确持久化；Epoch 对 API 只读且仅宿主机脚本可写、API 无权替换；Ledger/Anchor/Watermark 可持久化并仅具所需写权限；限制 capabilities/特权并验证必要可写路径及重建后持久性。现有静态配置有缺口，容器运行时权限、挂载、文件属主/mode 和持久性未验证。 |
| C4 Bootstrap 正向初始化 | **PASS（定向验证）** | 既有定向执行证据仍仅覆盖 C4 指定场景。 |
| R-11 跨进程并发 | **OPEN** | Windows 复验未进入测试本体（创建系统临时 work dir 收到 Access is denied）；Linux Docker 复验中测试二进制启动失败（`fork/exec ... permission denied`，退出码 1）。两次均未验证目标行为；原始日志保留，未自动重试，历史间歇失败仍未解释。 |
| R-12 | **PROVENANCE-UNVERIFIED（冻结）** | 不重启来源调查或 PRECHECK。 |

因此，当前仍不得宣告 S3-F-002 全部完成或启动 S3-F-003。

## 本次剩余验收增量（2026-11-26）

### C1 证据整合

- Stage 0 原报告：`C:\ai_health_recovery\output\evidence\S3-F-002-C1-DOCKER-STAGE0-REPORT.md`；SHA-256 与冻结记录一致。
- Stage 1 日志：`C:\Users\32951\.codex\attachments\63dd9916-5e0b-436f-8cd9-0ab2c1d9bb94\C1-stage1-race-20261126.log`。日志内容为测试通过输出；命令和退出码由本次已记录的执行结果佐证。
- Stage 1 使用既有 `golang:1.27.4-bookworm` 镜像（digest `sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34`），源码只读挂载，`GOPROXY=off`，未启动 MySQL/Redis、未调用外部 API，临时容器自动移除。
- `go_newcache/` 从 5,639 个文件、463,748,846 bytes 增至 6,767 个文件、534,039,885 bytes，增加 1,128 个文件和 70,291,039 bytes（约 67.0 MiB / 70.3 MB）；按要求保留，未清理。
- Stage 1 只验证 `TestConcurrentReservationsNoDuplicates`。它不能替代跨进程测试、全部 Race 覆盖或生产验收。

### C3 Docker/Linux 权限与挂载只读审查（冻结边界与验证状态）

- 部署目标按本轮用户决策为 Linux Docker 容器；本节审查静态文件 `backend/Dockerfile`、`deploy/docker-compose.yml`、Epoch 路径与加载代码，不代表镜像构建或运行时验收。
- **DESIGN VERIFIED（局部）：**Dockerfile 创建 `app` 用户（UID 10001）并设置 `USER app`，静态配置为非 root 进程。GID 未在 Dockerfile 中显式固定。
- **静态部署缺口：**Epoch 固定路径为 `/app/budget/epoch.json`，默认账本路径为 `/app/data/llm-callcounter.jsonl`。Compose 的 API 服务没有预算目录卷挂载；Dockerfile 未创建或复制 Epoch/预算目录，Compose 也未为其建立持久卷。因此当前 Compose 配置不能证明 Epoch/账本跨容器重建持久化；AI 启用且非 mock 时，缺失 Epoch 会触发既有 fail-closed 初始化错误。
- Dockerfile 将 `/app` 归 `app:app` 所有；API 未配置只读根文件系统、`cap_drop` 或 `security_opt`。由于没有预算目录挂载，当前配置未建立“宿主机脚本唯一写入、API 只读”的权限边界。仓库 `backend/` 与 `deploy/` 下未发现 Epoch/预算宿主机写入脚本。
- **冻结权限设计/验收边界：** API 以非 root 用户运行；预算状态使用明确的持久化挂载；Epoch 在 API 内只读、仅宿主机管理脚本可写且 API 无权替换；Ledger、Anchor、Watermark 持久化并按应用需求限制写权限；部署需限制特权与 capabilities，并明确必要可写路径。容器重建后状态须保留。该设计仅作为验收边界记录，不授权修改部署或权限实现。
- **C3 结论：设计局部核验；实际运行 NOT VERIFIED，静态部署配置仍有挂载/持久化/只读缺口。** 尚无实际镜像、容器、运行时 UID/GID、挂载属性、文件/目录所有者与 mode、宿主机脚本写入路径或容器重建后数据保留证据；本轮未构建、启动或修改容器/配置。Linux Docker 的 R-11 测试尝试因测试进程 `permission denied` 退出，不能作为 C3 权限验收证据。

### R-11 单次复验尝试

- 目标：`TestCrossProcessConcurrentReserveExhaustsQuota`，位于 `backend/internal/ai/callcounter/counter_test.go`。源码确认它启动两个独立子进程，共用临时账本并竞争额度；测试本身使用临时目录，不依赖 MySQL、Redis 或外部 API。
- 复验命令：`go test -run '^TestCrossProcessConcurrentReserveExhaustsQuota$' -count=1 -v ./internal/ai/callcounter`，工作目录 `backend/`，Go `go1.27.4 windows/amd64`，`GOPROXY=off`、`GOTOOLCHAIN=local`。
- 本轮获准尝试复用现有 `D:\GoLand_workspace\Projects\ai_health\.tmp\gocache`；该目录执行前已存在（9,716 文件，951,721,290 bytes），不属于受保护 `go_newcache/`。缓存目录初始化通过，但 Go 创建系统临时构建目录时失败：`go: creating work dir: mkdir C:\Users\32951\AppData\Local\Temp\go-build3575396879: Access is denied.` 退出码 1，测试本体未启动。
- 本次完整日志：`C:\Users\32951\.codex\attachments\0a2f3523-1eb9-4d88-a70e-7d6edf056b57\R11-cross-process-approved-20261126.log`；SHA-256 `E560B52FE5C60BF5C68211F100C61D1848249C1E8E97BB54148ED8FB1009E5D3`。先前自定义缓存目录失败日志保留于 `R11-cross-process-20261126.log`，SHA-256 `D93D029D3456074FCF642ABD0AEBC5AF5EDA1BBE97BA4C2CCC4E79400EF6C932`。
- 本次未自动重试。`.tmp/gocache` 文件数和字节数执行前后不变，受保护 `go_newcache/` 仍为 6,767 个文件。R-11 保持 **OPEN**；历史 7/7 记录和间歇失败未解释的事实均保留。
- **最新 Linux Docker 复验（2026-11-26）：** 使用既有 `golang:1.27.4-bookworm` 镜像（digest `sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34`），`--network none`，源码只读挂载，`/tmp` 为 tmpfs，`GOPROXY=off`、`GOTOOLCHAIN=local`、`CGO_ENABLED=1`，运行同一目标 `TestCrossProcessConcurrentReserveExhaustsQuota`。Go 编译完成但容器无法执行测试二进制：`fork/exec /tmp/go-build3611778733/b001/callcounter.test: permission denied`，退出码 1；目标测试本体未启动，结果不是测试失败或通过。日志：`C:\Users\32951\.codex\attachments\553492ea-1df3-44d7-ac14-24d23b410633\R11-linux-docker-20261126.log`；SHA-256 `B81B19788EB6109167026263369156394EDBF5092EFD6CFF8C20BA8957CABFDC`。未自动重试。
- 后续 R-11 复验须另行授权并先明确可执行的临时文件/构建目录权限与挂载策略；不得据此修改受保护缓存、Docker 配置或生产权限。

### 基线和未决项

- 分支/HEAD：`main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`，本轮前后未执行 Git 写操作。
- 前一份验收增量记录的开始/结束 Git 状态为 7,044 项（排除 `go_newcache/` 后 277 项）；该数字属于前一增量的历史快照，不代表本次报告同步的基线。本次同步前已确认分支/HEAD 为 `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`；报告是既有未跟踪文件，工作区原有大量未提交/未跟踪内容，本次只更新本主报告。更新后 `git status --short` 为 163 行；本次未运行测试、未执行 Docker，也未改动缓存或其他文件。
- C2 继续 **BLOCKED**，直至用户明确备份来源/访问范围、时间点、完整性资料、基准、差异验收方法及操作授权；R-12 继续 **PROVENANCE-UNVERIFIED（冻结）**，不重启来源调查或 PRECHECK。C3 运行验收与 R-11 均未关闭，因此 S3-F-002 继续 **CONDITIONAL PASS**。

## 历史快照：原执行摘要及后续验收记录

以下原执行摘要及原第 2–13 节保留当时的验收记录、命令与结论。与上方当前状态摘要不一致的内容属于历史快照；不得将其作为当前状态依据。子阶段原始报告和证据均保留，不因本次更新删除。

**最终结论：CONDITIONAL PASS。** 当前代码对已核验的预算计量、可信 UID、P5、Epoch/Anchor、生产严格初始化及 R-9 约束基本符合冻结决策；目标离线测试、静态检查和构建通过。R-11 根因未证实，C1 Race 不可用，C2 离机备份比对没有实现证据，C3 Windows 权限检查被显式跳过，C4 没有覆盖完整正向 Bootstrap 初始化。不得据此宣告 S3-F-002 全部完成或进入 S3-F-003。

没有修改生产代码。新增本报告一份。未连接数据库、Redis、LLM，未执行 Migration、Docker 或部署。

## 2. 执行前基线

- 仓库：`D:\GoLand_workspace\Projects\ai_health`。
- 预期规范 `CODEX-AUTONOMOUS-DEVELOPMENT.md`：仓库内不存在；用户在会话中提供了规范文本，本报告按其边界执行。
- 分支：`main`。
- HEAD：`ef7859d655683f63aad939193440bad2ac6e6aa4`。
- Git status：46 个 tracked 文件有变化，4,440 个未跟踪项，状态条目 4,486。
- 目标 callcounter 目录、Bootstrap、验证器及 R1 报告均已有未提交文件；不据此推断作者归属。
- 保护目录：`go_newcache/` 存在（4,218 文件，272,470,400 B）；`go_newtmp/`、`go_tmp_r1/` 存在且枚举到 0 个文件；`D:\tmp_go_dsh` 存在。未清理或移动这些目录。
- R1 报告在仓库中存在；预期的 F001-2 原始文件名没有直接找到。恢复目录包含 reconstructed 版本、F001-1-R1 报告和 baseline。本次把重建报告视为历史证据，不视为原始原件。

## 3. 自主验收工作包

1. WP-01：冻结决策与 callcounter 聚合/持久化代码核对。
2. WP-02：F001-1-R1 的 UID、P5、v1/v2 及 Watermark 证据核对。
3. WP-03：F001-2 Bootstrap、Epoch、Anchor 和验证器调用链核对。
4. WP-04：R-9 与 R1-A 顺序回归测试核对。
5. WP-05：R-11 历史报告与本轮重跑证据核对。
6. WP-06：C1–C4 遗留风险核对。
7. WP-07：运行目标离线测试、vet、build，形成集中报告。

## 4. 冻结决策一致性核对

| 决策 | 当前证据 | 结论 |
|---|---|---|
| L2→L3→L4 顺序 | `backend/internal/ai/callcounter/budget.go:185-195` 中 `checkQuota` 依次判断用户日、系统日、生命周期额度。 | PASS |
| L3/L4 固定 200 | `epoch.go:18-23` 常量为系统每日 200、生命周期 200；`bootstrap/app.go:125-132` 使用这些常量。 | PASS |
| v1/v2 日期与额度归属 | `counter.go:541-560` 对 v1 从 UTC timestamp 转固定 +08:00 日期；v2 使用记录 `Day` 并按 UID 计 L2。 | PASS |
| P5=maxRetries+2，范围 0–2 | `ai_service.go:387-395` 运行时拒绝越界并计算总 Generate 上限；`ai_service_generate_test.go:366-415` 覆盖边界和非法值。 | PASS（目标测试通过） |
| 可信 UID 覆盖调用方注入值，缺失 fail-closed | `ai_service.go:373-383` 从 Chat 的 uid 重写 context；`generate`/Guarded client 将 UID 写入 Meta；测试覆盖缺 UID、透传、覆盖伪造 UID。 | PASS（目标测试通过） |
| Watermark 失败 fail-closed，不退款/不删除 | `counter.go:347-367` 先持久化 reserved 记录，Watermark/Anchor 更新失败均返回错误，不返回可调用 Reservation；`budget_r1_test.go:168-189` 有故障注入测试。 | PASS（目标测试通过） |
| 固定独立 Epoch 路径、API 只读 | `epoch.go:14-16,141-177` 固定 `/app/budget/epoch.json` 并只读加载；`bootstrap/app.go:108-115` 生产入口传固定常量。 | PASS（代码证据） |
| v2EffectiveAt 由 Epoch 承载并验证 | `epoch.go:102-108,191-202` 校验 writerVersion 与字段；`budget.go:103-123` 验证 v2 reserved 时间不早于切换时刻。未发现 API 更新 Epoch 的代码路径。 | PASS（代码证据；宿主机脚本实际部署未验） |
| 严格初始化只走 OpenBudget，不回退 legacy Open | `bootstrap/app.go:108-137` 调用 `OpenBudget` 并错误即返回；`budget.go:62-100` 失败不降级。legacy `Open` 仍存在于库中供非生产/旧路径测试，生产 Bootstrap 未调用它。 | PASS |
| Anchor 严格交叉校验 | `anchor.go:108-136` 校验 Epoch ID/revision、序号、总数、日计数、最后时间和 floor；`budget.go:93-98` 初始化时调用。 | PASS |
| `AIH_AI_CALLCOUNTER_LIMIT` 不覆盖额度 | `bootstrap/app.go:118-120` 变量出现即拒绝；Bootstrap 测试覆盖拒绝。 | PASS |

## 5. F001-1-R1 审核

恢复报告 `core/s3f002-prerequisites/phase6-step5-s3f-002-f001-1-r1-correction-report.md` 声明相关修正和离线验证完成；当前代码复核与其核心结论一致：

- v1/v2 日期聚合分别使用固定 +08:00 timestamp 推导与经过校验的 `Day` 字段。
- Watermark 写入失败不返回 Reservation；已落盘记录不删除、不退款。
- `trustedLLMContext` 以认证调用链 UID 覆盖已有 context UID。
- `maxRetries` 越界拒绝，最大 Generate 次数为 retries+2。
- 当前服务测试代码覆盖上述关键路径。

历史报告的历史测试结果属于 B 级证据；当前实现和本轮包测试属于 A 级证据。恢复的 F001-1-R1 报告记录的字节/行数与早前哈希核验记录存在行数口径差异，本报告不将其恢复原件真实性视作已确认。

## 6. F001-2 严格初始化链审核

- `OpenBudget` 顺序：拒绝 Epoch 环境覆盖 → 读取/校验 Epoch → 比较 writerVersion → 要求 ACTIVE → 打开 ledger/watermark → 校验 v2EffectiveAt → 读取并交叉校验 Anchor（`budget.go:62-100`）。
- Bootstrap 仅对启用且非 mock 的 provider 构造严格 Counter；拒绝额度覆盖环境变量，传固定 Epoch 路径和固定 L3/L4 常量，任何初始化错误向上返回（`app.go:108-137`）。
- `s3f002verify` 是独立离线验证器：通过 `VerifyBudget` 只读检查，不要求 ACTIVE、不开启水位修复（`verify.go:9-32`）。
- 生产 `OpenBudget` 与验证器均显式比较配置/Epoch writerVersion；R1-A 版本 mismatch 测试已在当前工作区存在。
- `openBudgetLedger` 作为内部通用账本装载函数被严格初始化、离线验证器和同包测试调用；其注释已按调用范围修正。

结论：生产严格初始化链 **PASS**；离线验证器 R-9 **PASS（目标测试通过）**。

## 7. R-9 / R1-A 复核

`verify.go` 在 `LoadEpoch` 后比较 `cfg.WriterVersion != e.WriterVersion`，不一致返回 `ErrInvalid`，随后才进入 `openBudgetLedger`；静默赋值覆盖已移除。

`budget_strict_test.go` 中 `TestVerifyBudgetWriterVersionValidation` 覆盖 1/1、2/2、1/2、2/1、0、3；`TestVerifyBudgetRejectsWriterVersionMismatchBeforeLedgerOpen` 用缺失 Ledger 路径并断言明确的版本错误，证明检查先于 Ledger 路径。

本轮测试命令覆盖 callcounter 全包，结果通过。R1-A 记录的前置测试也通过。R-9 判定：**已解决**。

## 8. R-11 跨进程并发风险

恢复的 F001-2 独立审查报告记录历史运行 7 次失败 2 次；其中一次失败表现为 24 次尝试中 20 次成功之外，额度错误计数少 1。报告提到锁等待 216–255ms，并将 Anchor fsync+rename 可能放大时序敏感性标为推断，而非已证实根因。

R1 执行报告记录指定测试随后连续 7 次通过，20 次额度均耗尽，最长锁等待约 256ms。该重跑降低了当前可复现性疑虑，但不能否定历史失败，也无法证明 Anchor 操作是根因。当前没有直接证据证明发生实际超额、记录丢失或 Anchor 不一致；这不构成风险不存在的证明。

**R-11 保持未解决（P2）**，直到失败原因得到证实或通过足够重复/隔离的实验关闭。未修改锁、Reserve、ledger、Watermark、Anchor 或持久化策略。

## 9. C1–C4 状态

| 风险 | 状态 | 当前证据 |
|---|---|---|
| C1 Race | **NOT VERIFIED** | `go env CGO_ENABLED GOOS` 返回 `0 / windows`；R1 记录 `go test -race` 因 CGO 未启用失败。没有改构建环境。 |
| C2 E-05 离机备份比对 | **未解决** | 当前 callcounter 区域未发现离机备份比对实现；历史 R4 只读评审将异机备份与演练作为运维建议，并明确旧备份/备份不一致缺乏自动机制。未实施防回滚扩展。 |
| C3 Windows 权限位 | **NOT VERIFIED / 有明确限制** | `epoch.go:320-329` 在 Windows 直接跳过 POSIX 权限位检查；代码注释明确报告记录。不可据此声称 Windows 已验证权限安全。 |
| C4 Bootstrap 正向集成 | **未完成** | `callcounter_wiring_test.go` 覆盖 disabled/mock、拒绝 limit/env override、Epoch 缺失 fail-closed 和生产路径，但没有完整有效 ACTIVE Epoch + ledger + anchor 成功初始化的正向 Bootstrap 测试。 |

## 10. 测试、静态检查与构建

工作目录均为 `D:\GoLand_workspace\Projects\ai_health\backend`。使用 `GOFLAGS=-buildvcs=false` 以规避此前 VCS stamping 工具链错误；测试使用工作区既有 `go_tmp_r1` 和 `go_newcache`。

| 命令 | 结果 |
|---|---|
| `go test ./internal/ai/callcounter -count=1` | PASS |
| `go test ./cmd/s3f002verify -count=1` | PASS |
| `go test ./internal/bootstrap -run 'CallCounter' -count=1` | PASS |
| `go test ./internal/service -run 'Generate' -count=1` | PASS |
| `go vet ./internal/ai/callcounter ./cmd/s3f002verify ./internal/bootstrap ./internal/service` | PASS |
| `go build ./internal/ai/callcounter ./cmd/s3f002verify ./internal/bootstrap ./internal/service` | PASS |
| `go test -race` | NOT VERIFIED：Windows 环境 `CGO_ENABLED=0`，race 要求 CGO。 |
| 全量 `go test ./...` | 未执行；本阶段已有目标包和定向测试证据，不扩大到非相关包。 |

## 11. Git 前后变化与文件清单

- HEAD 前后：`ef7859d655683f63aad939193440bad2ac6e6aa4`，未变化。
- 执行前：46 tracked 变化、4,440 untracked。
- 执行后：Git 共 4,514 条，包含 46 tracked 变化和 4,468 untracked。
- 本阶段实际修改：仅新增 `docs/S3-F-002-autonomous-acceptance-report.md`；未修改生产代码或测试。
- 既有未跟踪文件均保留。Go cache 目录从测试前 4,218 文件、272,470,400 B 增至 4,245 文件、279,099,484 B（增加 27 个文件，6,629,084 B）；测试使用已有目录，未清理、移动或覆盖缓存文件。
- 未执行 Git add、commit、push 或其他 Git 写操作。

## 12. 后续建议

1. 保留 S3-F-002 为 **CONDITIONAL PASS**，不要据此关闭 R-11 或 C1–C4。
2. C1 优先评估已完成只读审查的 Docker Go 1.27.4 Bookworm 环境方案。先单独取得 Stage 0 授权，只拉取并检查 Go 镜像、工具链和资源占用，不运行测试。Stage 0 通过后，再单独授权执行目标 Race 测试。若 Docker 镜像获取失败，不得擅自修改 Docker Desktop 代理或配置；可另行评估 WSL2 原生工具链方案。不得下载 MySQL、Redis 或其他无关镜像。
3. **C3：**在启动其他遗留项前，先只读审查 Windows ACL 与 POSIX 权限要求的语义，形成 Windows 下权限安全的验收标准；此项不授权修改 ACL 或生产权限实现。
4. **R-11：**等待新的历史失败原始证据后再调查；不重复执行已有并发测试或消耗测试预算。
5. **C2：**等待用户明确备份来源、可读取范围及操作授权后，再决定是否开展离机备份比对。

本报告不授权或启动 S3-F-003、BYOK、生产操作或集中验收后的其他工作。

## 13. SHA-256

最终文件 SHA-256：在完成报告写入后单独计算并于交付消息报告。
