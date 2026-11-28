# S3-F-002-F001-2-R1 执行报告

## A. 执行摘要

总体结论：**CONDITIONAL PASS**。R-9 修复及目标包验证通过；R-11 指定测试连续 7 次通过但历史间歇失败未复现，因果原因未证实。Race 检查未验证。未修改并发、锁、持久化、Watermark 或 Anchor 逻辑。

- 修改文件：3 个既有未跟踪文件（`verify.go`、`budget.go`、`budget_strict_test.go`）；新增本报告 1 个文件。
- 新增测试：1 个表驱动测试，覆盖 6 种配置/Epoch 版本关系。
- HEAD：开始与结束均为 `ef7859d655683f63aad939193440bad2ac6e6aa4`。
- 未执行 Git 写操作。

## B. R-9 修复

根因是 `VerifyBudget` 原先将 `cfg.WriterVersion` 静默覆盖为 Epoch 值，导致输入不一致、零值和非法值被掩盖。现于打开 Ledger 前显式比较配置与 Epoch 版本；不一致时返回包装 `ErrInvalid` 的明确错误。生产 `OpenBudget(cfg)` 的既有校验未改动。

新增 `TestVerifyBudgetWriterVersionValidation` 覆盖：1/1、2/2 成功；1/2、2/1、0 和 3 拒绝。修复前测试确实失败：两种不一致和零/非法版本均返回 nil；修复后 callcounter 全包测试通过。

主要位置：`backend/internal/ai/callcounter/verify.go` 的 `VerifyBudget`；测试位于 `backend/internal/ai/callcounter/budget_strict_test.go`。

## C. R-11 调查

对 `TestCrossProcessConcurrentReserveExhaustsQuota` 运行 `-count=7`：7 次全部通过；每次两个进程合计成功 20 次，未观察到额度超额。最长锁等待样本在约 253–256ms，最低样本为数毫秒，存在明显时序差异。

测试结果说明本次运行中额度耗尽行为正确，但不能推翻此前 7 次中 2 次失败的历史记录。具体失败原因（锁竞争、测试时序或持久化错误）本次未复现，无法分类。未观察到超额、丢记录或 Anchor 不一致；这不证明这些风险不存在。没有证据证明 Anchor fsync+rename 是根因，也没有证据支持修改生产并发实现。建议保留 R-11，待取得原失败日志后再判断。

## D. 注释修正

调用关系已确认：`VerifyBudget` 在 `verify.go` 调用 `openBudgetLedger`，生产严格初始化由 `OpenBudget` 调用，同包测试也调用该函数。仅修正 `budget.go` 注释，说明它供验证器以只读选项调用，并继续说明生产初始化必须使用 `OpenBudget`。函数签名、行为和调用关系未变。

## E. 验证结果

- 修复前定向测试：**FAIL（预期）**，证明盲区可复现。
- `go test ./internal/ai/callcounter -count=1`：PASS。
- `go test ./cmd/s3f002verify -count=1`：PASS。
- `go test ./internal/bootstrap -run 'CallCounter' -count=1`：PASS。
- 跨进程指定测试 `-count=7`：PASS，7/7。
- `go vet ./internal/ai/callcounter ./cmd/s3f002verify ./internal/bootstrap`：PASS（设置 `GOFLAGS=-buildvcs=false` 后）。
- `go build ./internal/ai/callcounter ./cmd/s3f002verify ./internal/bootstrap`：PASS（同上）。
- `gofmt -d` 三个 Go 修改文件：无差异。
- Race：**NOT VERIFIED**。`go test -race` 报 `-race requires cgo; enable cgo by setting CGO_ENABLED=1`。
- 初次 gofmt 写入因 Windows 临时文件访问拒绝失败；改为核对格式差异，手动对齐后 `gofmt -d` 无差异。
- 首次 vet/build 遇到 VCS stamping 错误 `error obtaining VCS status: exit status 0xc0000142`；禁用 buildvcs 后目标包 vet/build 通过。
- 未运行全量 `go test ./...`，未运行数据库、Redis、LLM、Migration、Docker 或部署操作。

## F. Git 变更审查

- 开始：46 个 tracked 文件有状态变化，1954 个未跟踪文件；状态条目 2000。
- 结束：46 个 tracked 文件有状态变化，4422 个未跟踪文件；状态条目 4468。
- 结束状态增加的未跟踪项主要与测试期间使用仓库内 `go_newcache/` 作为 Go cache 有关；未删除或移动任何项。增量约 2468 项，属于测试环境缓存副作用，保留原样。
- 工作区中的目标源文件原本已是未跟踪文件，本工作包仅在其现有内容上作局部编辑；作者归属不由 Git 状态确定。
- 本工作包实际改动：上述 3 个既有目标文件；新增此报告。未修改其他源文件。
- HEAD 未变化；未执行 add、commit、push 或其他 Git 写操作。

## G. 遗留风险

- C1 Race：未验证，当前 CGO 不可用。
- C2 E-05 离机备份比对：本工作包未调查，仍待验证。
- C3 Windows 权限位语义：本工作包未验证。
- C4 Bootstrap 正向集成测试：CallCounter 命名测试通过，但完整集成覆盖状态仍待审查。
- R-11：7 次未复现历史失败；根因与因果关系仍未证实。
- 本报告不宣告整个 S3-F-002 完成。

## H. 最终建议

R-9 修复具备进入代码审核的证据；R-11 仍应作为未解决调查项。建议审核本报告与差异后，再决定是否进入 S3-F-002 集中验收；本工作包不自动进入下一阶段。

## R1-A 补充：R-9 验证顺序与 Git 分类核对

### 执行前基线

- 分支：`main`。
- HEAD：`ef7859d655683f63aad939193440bad2ac6e6aa4`。
- Git 状态：46 个 tracked 文件有变化，4,423 个未跟踪项，状态条目共 4,469。
- `budget_strict_test.go`、`verify.go`、`budget.go` 和本报告均是既有未跟踪文件；其内容沿续 R1 中的对应成果。
- `go_newcache/`：4,201 个文件，270,626,566 B。

### 验证顺序审查与测试

只读检查确认 `VerifyBudget` 在 `LoadEpoch` 成功后，先比较 `cfg.WriterVersion` 与 `e.WriterVersion`，mismatch 返回 `ErrInvalid`，随后才调用 `openBudgetLedger`；未发现其他对传入 `cfg.WriterVersion` 的覆盖。

新增测试：`TestVerifyBudgetRejectsWriterVersionMismatchBeforeLedgerOpen`。它创建 writerVersion=2 的有效 Epoch，将配置设为 1，并把 Ledger 路径设为不存在的临时子路径。测试要求 `errors.Is(err, ErrInvalid)`，并要求错误包含明确的配置/Epoch 版本不一致信息；若先进入 Ledger 验证，预期将得到 Ledger/水位/文件错误，因此该断言区分了验证顺序。

执行结果：

- `go test ./internal/ai/callcounter -run '^TestVerifyBudgetRejectsWriterVersionMismatchBeforeLedgerOpen$' -count=1`：PASS。
- `go test ./internal/ai/callcounter -count=1`：PASS。
- `go vet ./internal/ai/callcounter`：PASS。
- 命令设置 `GOFLAGS=-buildvcs=false`，规避此前观察到的 Go VCS stamping 环境失败；`GOTMPDIR` 指向仓库既有 `go_tmp_r1`，`GOCACHE` 指向仓库既有 `go_newcache`。
- 首次定向测试因遗漏 `strings` 测试导入而编译失败；随后仅在授权测试文件补入导入，以上定向测试、全包测试和 vet 均通过。

### Git 分类差异核对

采用互斥顺序分类：先将 `go_newcache/` 归为 Go cache；再将明确临时目录归为 Temporary；测试文件后缀归为 Tests；`docs/` 和报告类文件归为 Docs/reports；其余指定源码扩展归为 Source；剩余归为 Other。分类总数等于同一次 `git status --porcelain=v1 -uall` 中的未跟踪项总数。

本次执行后统计：

| 类别 | 数量 |
|---|---:|
| Go cache | 4,218 |
| 项目源码 | 125 |
| 测试 | 45 |
| 文档和报告 | 42 |
| 其他 | 10 |
| **分类合计** | **4,440** |
| **Git 未跟踪总数** | **4,440** |

R1 报告中的 4,423 分类合计与当时记载的 4,422 个 Git 未跟踪项相差 1。补充核对发现，R1 执行报告本身是新增的未跟踪文档；报告创建后它计入 Git 状态，解释了该差额。当前分类没有遗漏或重复，统计口径一致。

测试期间 `go_newcache/` 从开始时 4,201 个文件增长到结束时 4,218 个文件（+17 个）；结束大小为 272,470,400 B。缓存未清理、移动或覆盖。缓存增长是运行 Go 验证所产生的工作区副作用，保留原样。

### 文件与基线收尾

- 本补充实际修改：`backend/internal/ai/callcounter/budget_strict_test.go`；在本报告末尾追加本节。未修改生产文件。
- HEAD 前后相同：`ef7859d655683f63aad939193440bad2ac6e6aa4`。
- 补充后 Git 状态：46 个 tracked 文件有变化，4,440 个未跟踪项。
- 未运行全仓测试；未执行 Git 写操作、外部服务连接或清理操作。
- 未解决风险保持原状：R-11 根因仍未证实；C1 Race 未验证；C2 E-05 离机备份比对、C3 Windows 权限位、C4 Bootstrap 正向集成测试仍待验证。R1-A 不代表 S3-F-002 整体完成。
- 本报告本次补充后的 SHA-256：执行结束时对最终文件计算并在交付消息中提供。

**R1-A 结论：PASS**（顺序测试、目标包测试和 vet 通过；分类合计与 Git 当前总数一致，R1 的 1 项差额由执行报告新增时间点解释）。
