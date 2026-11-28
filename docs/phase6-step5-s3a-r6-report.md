# 第六阶段 Step 5 S3-A R6 跨进程并发测试报告

- 日期：2026-11-22
- 授权：m04293（仅授权 R6；D1 只确认设计决策、D2 暂不批准）
- 结论：**R6 通过**（范围仅限本报告 §6 列出的场景）。跨进程并发登记与「异常退出后额度保留」在 2 进程、同机本地 NTFS 条件下已验证。

## 0. 摘要

| 项 | 结果 |
| --- | --- |
| 改动文件 | 仅 `backend/internal/ai/callcounter/counter_test.go`（19 → 23 个测试函数，1088 行 / 35,043 字节） |
| `counter.go` | **未改**（630 行 / 18,300 字节，mtime 仍为 2026-11-22 18:17:52） |
| 新增用例 | `TestCrossProcessConcurrentReserveExhaustsQuota`、`TestCrossProcessAbruptExitKeepsQuotaUnderContention` |
| 新增 helper | `TestHelperRaceReserve`、`TestHelperAbortReserve`（子进程入口，env 未设置时直接 return） |
| 包门禁 | `go test -count=1` 23 项全 PASS（2.957s）；`-count=3` ok（6.790s）；新增两项 `-count=5` ok（5.937s） |
| 其他门禁 | `gofmt -l` 无输出；`go vet ./...` exit 0；`go build ./...` exit 0；`-race` 未执行（requires cgo） |
| 真实计数器 | `.tmp/step5_s3_calls.jsonl` 仍不存在；所有测试使用 `t.TempDir()` |

## 1. 边界执行（对应 m04293 第五条）

| 限制 | 执行情况 |
| --- | --- |
| 不修改 `counter.go` | 未修改；行数、字节数、mtime 与 S3-A 交付时一致 |
| 不开发探针 | 未新增 `cmd/llmprobe` 或任何探针代码 |
| 不配置、读取、使用真实 API Key | 未读取任何环境变量的值，未访问网络 |
| 不发送真实 LLM 请求 | 无任何 HTTP 请求 |
| 不连接/修改数据库，不 Migration/Seed | 未使用 MySQL/Redis |
| 不执行 Git 写操作 | 未 commit/add/reset/checkout/stash，HEAD 未变 |
| 不进入 S3-B | 未开始 S3-B 任何设计或开发 |

关于 D1/D2（本轮只记录决定，未实现）：

- **D1 方案 A 已确认设计**：JSONL 非空但 watermark 缺失时必须 fail-closed。实现需要修改 `counter.go`（`readWatermark` 缺失分支与 `snapshot` 判定），按授权要求须先提交修改方案，**本轮未改代码，当前代码行为仍是「检测不到」**。
- **D2 未批准**：不得自动截断损坏文件；恢复规范必须保证不丢失已消耗的 reserved 额度，原始损坏文件必须保留。本轮未新增任何截断/修复逻辑。
- **R1 已由用户书面接受**：掉电、磁盘故障、存储缓存丢失的持久性不可证，本报告不宣称已验证。

## 2. 测试环境

| 项 | 值 |
| --- | --- |
| OS | Windows 11 build 26100 |
| CPU / 内存 | i5-11400H（6C/12T）/ 15.9 GB |
| Go | go1.27.4 windows/amd64 |
| 子进程临时目录 | `t.TempDir()`（`GOTMPDIR` 指向工作区 `tmp_go_tmp`，避免 %TEMP% 写入被拒） |
| 文件系统 | 本地 NTFS（工作区所在盘） |
| 数据库 / 网络 | 未使用 |

命令环境变量：`GOTMPDIR`、`GOCACHE`、`TEMP`、`TMP` 全部指向工作区内目录；`go test` 在 `backend/`（模块根）执行。

## 3. 独立进程启动方式

两个用例都通过「同一测试二进制的两个实例」启动真实独立进程：

```
exec.Command(os.Args[0], "-test.run=TestHelperRaceReserve", "-test.v=false")
```

- 连接参数只通过环境变量传递：`CALLCOUNTER_HELPER_PATH`（计数器路径）、`CALLCOUNTER_HELPER_OUT`（本进程 TSV 结果文件）、`CALLCOUNTER_HELPER_LIMIT`、`CALLCOUNTER_HELPER_TRIES` / `CALLCOUNTER_HELPER_RESERVES`、`CALLCOUNTER_HELPER_GATE`。
- **起跑门**：父进程先创建 `gate` 文件；每个子进程完成 `Open` 后写 `<out>.ready`，然后每 2 ms 轮询 `gate` 是否消失。父进程等到两个 `.ready` 都出现后删除 `gate`，两进程在毫秒级内同时开始 Reserve。
- **每次尝试都记录** `ok|quota|err`、序号、`start`（Reserve 调用前）与 `end`（返回后）的 `UnixNano`，写入各自 TSV；父进程解析后只做断言，不依赖 stdout 文本。
- **退出码约定**：`0` 正常；`3` 异常退出用例主动 `os.Exit(3)`；`5/8/9/10/11/12/13/14` 为 helper 环境错误（出现即失败）。

## 4. 用例设计

### 4.1 `TestCrossProcessConcurrentReserveExhaustsQuota`（两进程同时竞争额度）

参数：`limit=20`，两个子进程各尝试 12 次（`tries=12`），每次尝试之间 sleep 15 ms（使竞争方有机会抢到锁，避免一方连续独占）。

断言（全部通过）：

| 断言 | 内容 |
| --- | --- |
| 额度上限 | 两进程成功总数恰为 20 |
| 单进程上限与理论下限 | 每进程成功数 ≥ 8（因单进程最多尝试 12 次，20 = 12 + 8），实测 12 / 8 |
| 额度拒绝 | `ErrQuotaExceeded` 恰为 `2×12 − 20 = 4` 次 |
| 无其他错误 | 无 `ErrLocked`、`ErrCorrupt`、`ErrInvalid` 等 |
| 序号唯一性 | 20 个序号合并后无重复，且恰为 1..20 无缺 |
| 跨进程并发登记 | 两进程的**尝试开始时间窗重叠**（首尝试时间戳一致），且序号交错分布（A 得到 1,4,6,12–20；B 得到 2,3,5,7–11） |
| 记录完整性 | 文件恰 20 行，全部为 `kind=reserved` 且 `status=reserved` |
| 可重开 | `Open` 成功，`Used()=20`、`Remaining()=0`、`Entries()=20` |
| 额度耗尽 | 再次 `Reserve` → `ErrQuotaExceeded` |

### 4.2 `TestCrossProcessAbruptExitKeepsQuotaUnderContention`（异常退出后额度保留）

参数：`limit=8`。

1. 子进程 A 预登记 3 次（序号 1–3），直接 `os.Exit(3)`：不写 result 行、不删锁、不做任何清理。父进程断言退出码确为 3。
2. 子进程 B 在 A 已死亡后对同一计数器尝试 20 次：只能成功 5 次（`8−3`），其余 15 次均为 `ErrQuotaExceeded`。
3. 断言：B 的序号为 4–8、与 A 的序号无交集；文件 8 行；重开 `Used()=8`、`Remaining()=0`；再次 `Reserve` → `ErrQuotaExceeded`。即 A 崩溃不会释放其已占用额度。

### 4.3 并发判据的一次修正（如实记录）

初版用例把「成功返回时间窗」作为并发判据，实测失败：A 的最后一次成功比 B 的第一次成功早约 8.7 ms，两窗口不重叠。原因是跨进程锁采用 20 ms 轮询（`lockPollInterval`），竞争方可能整段错过对方的空闲间隙；**成功返回时间窗取决于调度，不能作为并发证据**。

修正（仅测试代码）：每次尝试单独记录 `start`/`end`，重叠判据改用**尝试开始时间窗**（两进程在同一时刻都在争同一把锁），并把 `max(end-start)` 作为锁等待证据输出。修正后用例稳定通过，且日志能直接看到一方最长等待 109 ms / 另一方 190 ms。

## 5. 实测结果

### 5.1 用例 1（一次真实运行的日志）

```
跨进程并发已观测：A 成功 12 次，序号 [1 4 6 12 13 14 15 16 17 18 19 20]，尝试窗 [1795343636850831600,1795343637264236500]，最长锁等待 109ms；
                B 成功 8 次，序号 [2 3 5 7 8 9 10 11]，尝试窗 [1795343636850831600,1795343637338455800]，最长锁等待 190ms
```

- 两进程首个尝试时间戳相同（Windows QPC 分辨率内），证明同时开始争锁；
- 序号交错（1,2,3,4,5,6,7...）证明两个进程都真正写入同一文件，而不是一方空转；
- 无重复序号、无损坏行，说明同一时刻只有一个写入者（锁互斥的行为证据）。

### 5.2 用例 2

```
异常退出后额度保留：退出前 [1 2 3]，后续进程 [4 5 6 7 8]
```

### 5.3 门禁

| 命令 | 结果 |
| --- | --- |
| `gofmt -l ./internal/ai/callcounter` | 无输出 |
| `go vet ./...`（backend） | exit 0 |
| `go build ./...`（backend） | exit 0 |
| `go test -count=1 -v ./internal/ai/callcounter/` | 23 项 PASS，包 2.957s |
| `go test -count=3 ./internal/ai/callcounter/` | ok，6.790s |
| `go test -count=5 -run 'TestCrossProcess(ConcurrentReserveExhaustsQuota|AbruptExitKeepsQuotaUnderContention)$' ...` | ok，5.937s |
| `go test -race` | **未执行**（`go: -race requires cgo`；本机 CGO_ENABLED=0 且无 gcc） |

## 6. 未覆盖场景（不得表述为已验证）

1. 掉电、磁盘故障、存储缓存丢失下的持久性（R1，已由用户书面接受为不可证）。
2. Windows 目录项 `Sync` 语义（R4）与文件权限 ACL 语义（R5）。
3. `-race` 竞态检测（requires cgo）。
4. 3 个及以上进程同时竞争（本轮仅 2 个进程）。
5. `Reserve` 与 `Complete` 的跨进程交叉竞争（本次只压 `Reserve`；`Complete` 也取同一把锁，未测）。
6. 写 reserved 行中途、写 watermark 中途崩溃的**跨进程**注入（S3-A §5 的崩溃矩阵仍是推演；单进程只用「Reserve 返回后退出」模拟）。
7. 持锁瞬间被强杀导致 `.lock` 残留后的恢复（现状为 fail-closed，需人工删锁，R2；本轮未新增测试）。
8. 多机 / 网络文件系统（NFS、SMB）上的 `O_EXCL` 语义。
9. 非 Windows 平台。
10. 极端负载/CPU 饱和下的公平性与饥饿（只验证了默认调度下两进程都能取得进展）。

## 7. 合规与 Git 状态（只读核对）

| 项 | 值 |
| --- | --- |
| 分支 / HEAD | `main` / `ef7859d655683f63aad939193440bad2ac6e6aa4`（未变） |
| 阶段内提交 | 0 |
| 工作区（本报告落盘后） | 122 项 = 46 修改 + 76 未跟踪条目（新增本报告 1 个） |
| stash | 空 |
| `git diff --check` | exit 0 |
| 改动范围 | 仅 `counter_test.go` 与本文档；`counter.go` mtime 未变 |

## 8. 下一步（均需另行授权）

1. D1 方案 A 的实现：需修改 `counter.go`（watermark 缺失且 JSONL 非空 → `ErrCorrupt`/fail-closed），先提交修改方案（含行为、测试、恢复流程、兼容性）再动代码。
2. D2 恢复规范：保留原始损坏文件、保证已消耗额度不丢失的人工流程，待批准后写入 S3-B 文档。
3. S3-B 探针仍未授权；R1/R4/R5/`-race` 维持未验证口径。
