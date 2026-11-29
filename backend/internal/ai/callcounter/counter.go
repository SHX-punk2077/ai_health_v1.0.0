// Package callcounter 实现 Step 5 S3 的真实 LLM 调用计数器。
//
// 设计要点（对应 docs/phase6-step5-s3-plan.md §2）：
//   - 预登记：先追加 reserved 行并 fsync，成功后才允许发起真实请求；
//   - 额度口径：已用额度 = reserved 行数，result 行只追加、永不释放额度；
//   - 并发：独占锁文件（O_CREATE|O_EXCL），等待超时后 fail-closed；
//   - 损坏即停：任何解析/校验失败都返回错误，不重建、不归零、不截断；
//   - 回滚检测：水位文件记录历史最大序号，文件回退到旧副本时拒绝启动，
//     需人工调用 AcceptRestore 显式确认。
//
// 本包不含任何网络调用，也不读取 API Key。
package callcounter

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 记录类型。
const (
	KindReserved = "reserved"
	KindResult   = "result"
)

// 结果状态。
const (
	StatusReserved = "reserved"
	StatusSuccess  = "success"
	StatusFailed   = "failed"
	StatusUnknown  = "unknown"
)

const (
	fileMode         os.FileMode = 0o600
	dirMode          os.FileMode = 0o700
	defaultLockWait              = 2 * time.Second
	lockPollInterval             = 20 * time.Millisecond
	watermarkSuffix              = ".watermark"
	lockSuffix                   = ".lock"
)

var (
	// ErrQuotaExceeded 表示已用额度达到上限，禁止再发起真实请求。
	ErrQuotaExceeded = errors.New("callcounter: 调用额度已用尽")
	// ErrLocked 表示计数器被其他进程占用，等待超时后 fail-closed。
	ErrLocked = errors.New("callcounter: 计数器被其他进程占用")
	// ErrCorrupt 表示计数器文件损坏或序列不闭合，必须人工介入。
	ErrCorrupt = errors.New("callcounter: 计数器文件损坏")
	// ErrRollback 表示计数器记录少于水位（疑似回滚到旧副本），必须人工确认。
	ErrRollback = errors.New("callcounter: 计数器记录少于水位，疑似回滚")
	// ErrInvalid 表示调用参数非法。
	ErrInvalid = errors.New("callcounter: 参数非法")
	// ErrWatermarkMissing 表示记录非空但水位文件缺失；D1 规则下必须 fail-closed。
	ErrWatermarkMissing = errors.New("callcounter: 水位文件缺失但记录非空")
)

// Record 是 JSONL 中的一行。
type Record struct {
	Kind   string `json:"kind"`
	CallID string `json:"callId"`
	Seq    uint64 `json:"seq"`
	// FormatVersion 为记录格式版本：缺省或 1 表示 v1，2 表示 v2。
	// 空账本的最大格式版本为 0，仅作哨兵，不写入任何记录。
	FormatVersion int `json:"formatVersion,omitempty"`
	// UserID 与 Day 仅 v2 记录携带：L2 按 (userId, day) 聚合。
	UserID   uint64 `json:"userId,omitempty"`
	Day      string `json:"day,omitempty"`
	TS       string `json:"ts"`
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
	// BusinessRequestID 关联同一次业务请求（L0）产生的多次调用；
	// AttemptKind 区分首次调用/JSON 降级/修复重试等尝试类型。
	// 两者均为可选字段：旧 JSONL 没有它们时仍可读取（向后兼容）。
	BusinessRequestID string `json:"businessRequestId,omitempty"`
	AttemptKind       string `json:"attemptKind,omitempty"`
	Status            string `json:"status"`
	HTTPStatus        int    `json:"httpStatus,omitempty"`
	LatencyMS         int64  `json:"latencyMs,omitempty"`
	PromptTokens      *int   `json:"promptTokens,omitempty"`
	CompletionTokens  *int   `json:"completionTokens,omitempty"`
	UsageVerified     bool   `json:"usageVerified"`
	FinishReason      string `json:"finishReason,omitempty"`
	ParseOK           bool   `json:"parseOk"`
	ErrorKind         string `json:"errorKind,omitempty"`
}

// Reservation 是成功预登记后交给调用方的凭据。
type Reservation struct {
	CallID            string
	Seq               uint64
	Model             string
	Provider          string
	BusinessRequestID string
	AttemptKind       string
	// 以下三项仅 v2 记录非零；Complete 据此原样回填结果行（R8 U-5.1）。
	FormatVersion int
	UserID        uint64
	Day           string
	Used          int
	Limit         int
}

// Meta 是随预登记落盘的调用关联信息。为空时由上层决定是否省略。
type Meta struct {
	BusinessRequestID string
	AttemptKind       string
	// UserID 是 v2 记录的归属用户（L2 维度）；writerVersion=2 时必填。
	UserID uint64
}

const (
	maxBusinessRequestIDLen = 128
	maxAttemptKindLen       = 32
)

// Result 由调用方在请求结束后回填。
type Result struct {
	Status           string
	HTTPStatus       int
	LatencyMS        int64
	PromptTokens     *int
	CompletionTokens *int
	UsageVerified    bool
	FinishReason     string
	ParseOK          bool
	ErrorKind        string
}

type watermark struct {
	MaxSeq   uint64 `json:"maxSeq"`
	Used     int    `json:"used"`
	Checksum string `json:"checksum"`
}

// Counter 是调用计数器的句柄，可被多个 goroutine 复用。
type Counter struct {
	path          string
	watermarkPath string
	lockPath      string
	limit         int
	lockWait      time.Duration
	now           func() time.Time

	// 以下字段仅 OpenBudget 严格模式使用；Open legacy 模式 budget=false。
	budget           bool
	userDailyLimit   int
	systemDailyLimit int
	lifetimeLimit    int
	loc              *time.Location
	writerVersion    int
	// epoch 与 anchorPath 仅在 OpenBudget 严格模式中设置；legacy Open 下为 nil/空。
	epoch      *Epoch
	anchorPath string

	// watermarkWrite 仅供测试注入确定性的水位写入失败（nil 时走 writeWatermark）。
	watermarkWrite func(watermark) error
	// anchorWrite 仅供测试注入确定性的 anchor 写入失败（nil 时走 writeAnchor）。
	anchorWrite func(*Anchor) error
	// readOnly 供离线验证器使用：只读检查，不创建目录、不修复水位。
	readOnly bool

	mu sync.Mutex // 仅用于本进程内串行化，跨进程依赖锁文件
}

// Option 用于定制 Counter。
type Option func(*Counter)

// WithLockWait 设置等待独占锁的最长时间。
func WithLockWait(d time.Duration) Option {
	return func(c *Counter) {
		if d > 0 {
			c.lockWait = d
		}
	}
}

// WithClock 注入时间源（测试用）。
func WithClock(f func() time.Time) Option {
	return func(c *Counter) {
		if f != nil {
			c.now = f
		}
	}
}

// Open 打开（必要时创建）计数器，并立即校验既有内容。
func Open(path string, limit int, opts ...Option) (*Counter, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("%w: 计数器路径为空", ErrInvalid)
	}
	if limit <= 0 {
		return nil, fmt.Errorf("%w: 额度上限必须为正数", ErrInvalid)
	}
	c := &Counter{
		path:          path,
		watermarkPath: path + watermarkSuffix,
		lockPath:      path + lockSuffix,
		limit:         limit,
		lockWait:      defaultLockWait,
		now:           time.Now,
		loc:           time.UTC,
		writerVersion: 1,
	}
	for _, opt := range opts {
		opt(c)
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, dirMode); err != nil {
			return nil, fmt.Errorf("callcounter: 创建目录失败: %w", err)
		}
	}
	if _, err := c.snapshot(); err != nil {
		return nil, err
	}
	return c, nil
}

// Limit 返回额度上限。
func (c *Counter) Limit() int { return c.limit }

// Path 返回计数器文件路径。
func (c *Counter) Path() string { return c.path }

// Used 返回已用额度（reserved 行数）。
func (c *Counter) Used() (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	unlock, err := c.lock()
	if err != nil {
		return 0, err
	}
	defer unlock()
	s, err := c.snapshot()
	if err != nil {
		return 0, err
	}
	return s.used, nil
}

// Remaining 返回剩余额度。
func (c *Counter) Remaining() (int, error) {
	used, err := c.Used()
	if err != nil {
		return 0, err
	}
	if used >= c.limit {
		return 0, nil
	}
	return c.limit - used, nil
}

// Entries 返回全部记录（副本）。
func (c *Counter) Entries() ([]Record, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	unlock, err := c.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	s, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	out := make([]Record, len(s.records))
	copy(out, s.records)
	return out, nil
}

// Reserve 预登记一次真实调用。只有返回 nil 错误时才允许发起请求。
func (c *Counter) Reserve(model, provider string) (*Reservation, error) {
	return c.ReserveWithMeta(model, provider, Meta{})
}

// ReserveWithMeta 在 Reserve 基础上记录业务请求关联信息。
// JSONL 只新增可选字段，旧文件缺少这些字段时仍可正常读取（向后兼容）；
// 不改变 seq/watermark/额度语义。
func (c *Counter) ReserveWithMeta(model, provider string, meta Meta) (*Reservation, error) {
	model = strings.TrimSpace(model)
	provider = strings.TrimSpace(provider)
	meta.BusinessRequestID = strings.TrimSpace(meta.BusinessRequestID)
	meta.AttemptKind = strings.TrimSpace(meta.AttemptKind)
	if model == "" || provider == "" {
		return nil, fmt.Errorf("%w: model 与 provider 均不能为空", ErrInvalid)
	}
	if len(meta.BusinessRequestID) > maxBusinessRequestIDLen {
		return nil, fmt.Errorf("%w: businessRequestId 超过 %d 字符", ErrInvalid, maxBusinessRequestIDLen)
	}
	if len(meta.AttemptKind) > maxAttemptKindLen {
		return nil, fmt.Errorf("%w: attemptKind 超过 %d 字符", ErrInvalid, maxAttemptKindLen)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	unlock, err := c.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	s, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	now := c.now()
	if c.budget {
		if c.writerVersion == 2 && meta.UserID == 0 {
			return nil, fmt.Errorf("%w: writerVersion=2 时 meta.UserID 必填（L2 归属）", ErrInvalid)
		}
		if err := c.checkQuota(s, meta.UserID); err != nil {
			return nil, err
		}
	} else if s.used >= c.limit {
		return nil, fmt.Errorf("%w: 已用 %d/%d", ErrQuotaExceeded, s.used, c.limit)
	}
	seq := s.maxSeq + 1
	callID, err := newCallID(seq)
	if err != nil {
		return nil, err
	}
	rec := Record{
		Kind:              KindReserved,
		CallID:            callID,
		Seq:               seq,
		TS:                now.UTC().Format(time.RFC3339Nano),
		Model:             model,
		Provider:          provider,
		BusinessRequestID: meta.BusinessRequestID,
		AttemptKind:       meta.AttemptKind,
		Status:            StatusReserved,
	}
	if c.budget && c.writerVersion == 2 {
		rec.FormatVersion = 2
		rec.UserID = meta.UserID
		rec.Day = now.In(c.loc).Format(dayLayout)
	}
	if err := c.appendRecord(rec); err != nil {
		return nil, err
	}
	// 预登记落盘后立即推进水位。水位写入失败必须 fail-closed：reserved 行已 fsync，
	// 不得删除、不得退款，但也不得返回可用的 Reservation，否则上层会发起真实调用。
	if err := c.persistWatermark(watermark{MaxSeq: seq, Used: s.used + 1}); err != nil {
		return nil, fmt.Errorf("callcounter: 预登记已落盘但水位推进失败: %w", err)
	}
	// 严格模式下同步推进 anchor。选择 fail-closed（R8 第 10 项「尽力更新」的更严版本）：
	// 本次失败会返回错误，但已落盘的 reserved 行与水位不删除、不退款，
	// 因此下一次启动会因 anchor 不一致而拒绝服务，直至人工核对修复。
	if c.epoch != nil {
		day := rec.Day
		if rec.FormatVersion < 2 {
			day = now.In(budgetZone).Format(dayLayout)
		}
		a := buildAnchor(c.epoch, seq, s.used+1, day, s.dayCounts[day]+1, rec.TS)
		if err := c.persistAnchor(a); err != nil {
			return nil, fmt.Errorf("callcounter: 预登记与水位已落盘但 anchor 推进失败: %w", err)
		}
	}
	return &Reservation{
		CallID:            callID,
		Seq:               seq,
		Model:             model,
		Provider:          provider,
		BusinessRequestID: meta.BusinessRequestID,
		AttemptKind:       meta.AttemptKind,
		FormatVersion:     rec.FormatVersion,
		UserID:            rec.UserID,
		Day:               rec.Day,
		Used:              s.used + 1,
		Limit:             c.limit,
	}, nil
}

// Complete 追加一次调用的结果行。同一 callId 只能写入一次。
func (c *Counter) Complete(r *Reservation, res Result) error {
	if r == nil {
		return fmt.Errorf("%w: 预约凭据为空", ErrInvalid)
	}
	if err := validateResult(res); err != nil {
		return err
	}
	if r.FormatVersion == 2 && (r.UserID == 0 || r.Day == "") {
		return fmt.Errorf("%w: v2 预约缺少 userId/day，无法回填结果行", ErrInvalid)
	}
	if r.FormatVersion != 0 && r.FormatVersion != 1 && r.FormatVersion != 2 {
		return fmt.Errorf("%w: 预约格式版本 %d 未知", ErrInvalid, r.FormatVersion)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()

	s, err := c.snapshot()
	if err != nil {
		return err
	}
	idx, ok := s.reservedByID[r.CallID]
	if !ok {
		return fmt.Errorf("%w: callId %q 未登记", ErrInvalid, r.CallID)
	}
	if s.records[idx].Seq != r.Seq {
		return fmt.Errorf("%w: callId %q 序号不匹配", ErrInvalid, r.CallID)
	}
	// R8 U-5.1：结果行的 formatVersion/userId/day 必须与预约行一致。
	if s.records[idx].FormatVersion != r.FormatVersion || s.records[idx].UserID != r.UserID || s.records[idx].Day != r.Day {
		return fmt.Errorf("%w: callId %q 预约字段与落盘记录不一致", ErrInvalid, r.CallID)
	}
	if _, done := s.resultByID[r.CallID]; done {
		return fmt.Errorf("%w: callId %q 已有结果行", ErrInvalid, r.CallID)
	}
	rec := Record{
		Kind:              KindResult,
		CallID:            r.CallID,
		Seq:               r.Seq,
		FormatVersion:     r.FormatVersion,
		UserID:            r.UserID,
		Day:               r.Day,
		TS:                c.now().UTC().Format(time.RFC3339Nano),
		BusinessRequestID: s.records[idx].BusinessRequestID,
		AttemptKind:       s.records[idx].AttemptKind,
		Status:            res.Status,
		HTTPStatus:        res.HTTPStatus,
		LatencyMS:         res.LatencyMS,
		PromptTokens:      res.PromptTokens,
		CompletionTokens:  res.CompletionTokens,
		UsageVerified:     res.UsageVerified,
		FinishReason:      res.FinishReason,
		ParseOK:           res.ParseOK,
		ErrorKind:         res.ErrorKind,
	}
	return c.appendRecord(rec)
}

// AcceptRestore 在人工确认后接受当前文件的实际用量，重建水位。
// confirmedUsed 必须等于文件当前已用额度，且不得大于额度上限。
func (c *Counter) AcceptRestore(confirmedUsed int) error {
	if confirmedUsed < 0 {
		return fmt.Errorf("%w: 确认额度不能为负", ErrInvalid)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	unlock, err := c.lock()
	if err != nil {
		return err
	}
	defer unlock()
	records, maxSeq, err := c.readRecords()
	if err != nil {
		return err
	}
	wm, err := c.readWatermark()
	if err != nil {
		return err
	}
	if wm == nil && len(records) > 0 {
		return c.missingWatermarkError(len(records))
	}
	used := 0
	for _, rec := range records {
		if rec.Kind == KindReserved {
			used++
		}
	}
	if confirmedUsed != used {
		return fmt.Errorf("%w: 文件实际已用 %d，确认值 %d", ErrInvalid, used, confirmedUsed)
	}
	if used > c.limit {
		return fmt.Errorf("%w: 已用 %d 超过额度上限 %d", ErrInvalid, used, c.limit)
	}
	_ = maxSeq
	return c.writeWatermark(watermark{MaxSeq: maxSeq, Used: used})
}

type snapshotState struct {
	records      []Record
	used         int
	maxSeq       uint64
	reservedByID map[string]int
	resultByID   map[string]int

	// 以下为严格模式（L2/L3/L4）聚合结果，legacy 模式同样计算但只用于诊断。
	maxFormatVersion int
	systemDaily      int
	userDaily        map[uint64]int
	today            string
	// dayCounts 记录每个业务日（+08:00）的 reserved 记录数，供 anchor 交叉核对。
	dayCounts map[string]int
	// lastDay/lastTS 是最后一条 reserved 记录的业务日与原始 ts。
	lastDay string
	lastTS  string
}

// missingWatermarkError 构造 D1 fail-closed 错误。
// 同时包装 ErrWatermarkMissing 与 ErrCorrupt：前者供调用方区分处置，
// 后者保持「损坏需人工介入」这一既有语义不变。
func (c *Counter) missingWatermarkError(recordCount int) error {
	return fmt.Errorf("%w: %w: 计数器 %s 有 %d 条记录但缺少水位文件 %s（拒绝自动重建；须从备份成对恢复或经锚点核验后人工重建水位）",
		ErrWatermarkMissing, ErrCorrupt, c.path, recordCount, c.watermarkPath)
}

func (c *Counter) snapshot() (*snapshotState, error) {
	return c.snapshotInternal(!c.readOnly)
}

// snapshotInternal 是 snapshot 的实现；heal=false 时绝不写文件（离线验证器）。
func (c *Counter) snapshotInternal(heal bool) (*snapshotState, error) {
	records, maxSeq, err := c.readRecords()
	if err != nil {
		return nil, err
	}
	today := c.now().In(c.loc).Format(dayLayout)
	st := &snapshotState{
		records:      records,
		maxSeq:       maxSeq,
		reservedByID: make(map[string]int, len(records)),
		resultByID:   make(map[string]int, len(records)),
		userDaily:    make(map[uint64]int, len(records)),
		today:        today,
		dayCounts:    make(map[string]int, len(records)),
	}
	for i, rec := range records {
		v := recordVersion(rec)
		if v > st.maxFormatVersion {
			st.maxFormatVersion = v
		}
		if rec.Kind == KindReserved {
			st.used++
			st.reservedByID[rec.CallID] = i
			// v2 记录使用写入时已校验的 day 字段；v1 记录没有 day，
			// 只能按其 ts 在冻结的 +08:00 时区推导日期（不得用服务器本地时区）。
			day := rec.Day
			if v < 2 {
				if ts, err := time.Parse(time.RFC3339Nano, rec.TS); err == nil {
					day = ts.In(budgetZone).Format(dayLayout)
				} else {
					day = ""
				}
			}
			if day != "" {
				st.dayCounts[day]++
			}
			st.lastDay = day
			st.lastTS = rec.TS
			if day == today {
				st.systemDaily++
				if v == 2 {
					st.userDaily[rec.UserID]++
				}
			}
			continue
		}
		st.resultByID[rec.CallID] = i
	}
	wm, err := c.readWatermark()
	if err != nil {
		return nil, err
	}
	if wm == nil {
		if len(records) > 0 {
			return nil, c.missingWatermarkError(len(records))
		}
	} else {
		if st.used < wm.Used || st.maxSeq < wm.MaxSeq {
			return nil, fmt.Errorf("%w: 文件 used=%d maxSeq=%d，水位 used=%d maxSeq=%d",
				ErrRollback, st.used, st.maxSeq, wm.Used, wm.MaxSeq)
		}
		if st.used > wm.Used || st.maxSeq > wm.MaxSeq {
			if !heal {
				return nil, fmt.Errorf("%w: 只读检查发现文件 used=%d maxSeq=%d 高于水位 used=%d maxSeq=%d（需要启动期修复）",
					ErrCorrupt, st.used, st.maxSeq, wm.Used, wm.MaxSeq)
			}
			// 先追加、后写水位时崩溃：以文件为准抬高水位（只会更保守）。
			if err := c.writeWatermark(watermark{MaxSeq: st.maxSeq, Used: st.used}); err != nil {
				return nil, err
			}
		}
	}
	return st, nil
}

func (c *Counter) readRecords() ([]Record, uint64, error) {
	data, err := os.ReadFile(c.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, 0, nil
		}
		return nil, 0, fmt.Errorf("callcounter: 读取失败: %w", err)
	}
	if len(data) == 0 {
		return nil, 0, nil
	}
	if data[len(data)-1] != '\n' {
		return nil, 0, fmt.Errorf("%w: 最后一行未闭合（疑似写到一半）", ErrCorrupt)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	records := make([]Record, 0, len(lines))
	seenReserved := make(map[string]Record, len(lines))
	seenResult := make(map[string]bool, len(lines))
	var lastReservedSeq uint64
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			return nil, 0, fmt.Errorf("%w: 第 %d 行为空行", ErrCorrupt, i+1)
		}
		var rec Record
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, 0, fmt.Errorf("%w: 第 %d 行不是合法 JSON: %v", ErrCorrupt, i+1, err)
		}
		if err := c.validateRecord(rec, i+1); err != nil {
			return nil, 0, err
		}
		switch rec.Kind {
		case KindReserved:
			// 预登记行的序号必须严格递增（决定下一次调用的序号）。
			if rec.Seq <= lastReservedSeq {
				return nil, 0, fmt.Errorf("%w: 第 %d 行预登记序号 %d 未递增（上一行 %d）",
					ErrCorrupt, i+1, rec.Seq, lastReservedSeq)
			}
			if _, dup := seenReserved[rec.CallID]; dup {
				return nil, 0, fmt.Errorf("%w: 第 %d 行 callId %q 重复登记",
					ErrCorrupt, i+1, rec.CallID)
			}
			lastReservedSeq = rec.Seq
			seenReserved[rec.CallID] = rec
		case KindResult:
			res, ok := seenReserved[rec.CallID]
			if !ok {
				return nil, 0, fmt.Errorf("%w: 第 %d 行结果对应的 callId %q 未登记",
					ErrCorrupt, i+1, rec.CallID)
			}
			// 结果行必须回填其预约行的序号，且每个预约只能有一条结果。
			if rec.Seq != res.Seq {
				return nil, 0, fmt.Errorf("%w: 第 %d 行结果序号 %d 与预约 %d 不一致",
					ErrCorrupt, i+1, rec.Seq, res.Seq)
			}
			// R8 U-5.1：结果行的 formatVersion/userId/day 必须与预约行相同。
			if rec.FormatVersion != res.FormatVersion || rec.UserID != res.UserID || rec.Day != res.Day {
				return nil, 0, fmt.Errorf("%w: 第 %d 行结果的 formatVersion/userId/day 与预约行不一致",
					ErrCorrupt, i+1)
			}
			if seenResult[rec.CallID] {
				return nil, 0, fmt.Errorf("%w: 第 %d 行 callId %q 结果重复",
					ErrCorrupt, i+1, rec.CallID)
			}
			seenResult[rec.CallID] = true
		}
		records = append(records, rec)
	}
	return records, lastReservedSeq, nil
}

// recordVersion 返回记录格式版本：缺省或显式 1 视为 v1，2 视为 v2。
func recordVersion(rec Record) int {
	if rec.FormatVersion == 2 {
		return 2
	}
	return 1
}

// validateRecord 校验单行记录。v2 记录必须携带 userId 与与 ts 一致的 day；
// v1 记录不得携带这两个字段；未知格式版本一律拒绝（R8 §21.2 E-05/E-06 的库侧部分）。
func (c *Counter) validateRecord(rec Record, line int) error {
	if strings.TrimSpace(rec.CallID) == "" {
		return fmt.Errorf("%w: 第 %d 行缺少 callId", ErrCorrupt, line)
	}
	if rec.Seq == 0 {
		return fmt.Errorf("%w: 第 %d 行缺少 seq", ErrCorrupt, line)
	}
	ts, err := time.Parse(time.RFC3339Nano, rec.TS)
	if err != nil {
		return fmt.Errorf("%w: 第 %d 行 ts 非法", ErrCorrupt, line)
	}
	switch rec.FormatVersion {
	case 0, 1:
		if rec.UserID != 0 || rec.Day != "" {
			return fmt.Errorf("%w: 第 %d 行 v1 记录不得携带 userId/day", ErrCorrupt, line)
		}
	case 2:
		if rec.UserID == 0 {
			return fmt.Errorf("%w: 第 %d 行 v2 记录缺少 userId", ErrCorrupt, line)
		}
		if rec.Day == "" {
			return fmt.Errorf("%w: 第 %d 行 v2 记录缺少 day", ErrCorrupt, line)
		}
		// 结果行可能与预约跨日，其 day 必须等于预约行的 day（在 readRecords 交叉校验），
		// 故此处只对预约行做 ts→day 一致性检查。
		if rec.Kind == KindReserved {
			if want := ts.In(c.loc).Format(dayLayout); rec.Day != want {
				return fmt.Errorf("%w: 第 %d 行 day %q 与 ts 折算值 %q 不一致", ErrCorrupt, line, rec.Day, want)
			}
		}
	default:
		return fmt.Errorf("%w: 第 %d 行格式版本 %d 未知", ErrCorrupt, line, rec.FormatVersion)
	}
	switch rec.Kind {
	case KindReserved:
		if rec.Status != StatusReserved {
			return fmt.Errorf("%w: 第 %d 行 reserved 记录状态必须为 reserved", ErrCorrupt, line)
		}
		if strings.TrimSpace(rec.Model) == "" || strings.TrimSpace(rec.Provider) == "" {
			return fmt.Errorf("%w: 第 %d 行 reserved 记录缺少 model/provider", ErrCorrupt, line)
		}
	case KindResult:
		switch rec.Status {
		case StatusSuccess, StatusFailed, StatusUnknown:
		default:
			return fmt.Errorf("%w: 第 %d 行结果状态 %q 非法", ErrCorrupt, line, rec.Status)
		}
	default:
		return fmt.Errorf("%w: 第 %d 行 kind %q 未知", ErrCorrupt, line, rec.Kind)
	}
	return nil
}

func validateResult(res Result) error {
	switch res.Status {
	case StatusSuccess, StatusFailed, StatusUnknown:
	default:
		return fmt.Errorf("%w: 结果状态 %q 非法", ErrInvalid, res.Status)
	}
	if res.HTTPStatus < 0 || res.HTTPStatus > 599 {
		return fmt.Errorf("%w: httpStatus %d 越界", ErrInvalid, res.HTTPStatus)
	}
	if res.LatencyMS < 0 {
		return fmt.Errorf("%w: latencyMs 不能为负", ErrInvalid)
	}
	if res.PromptTokens != nil && *res.PromptTokens < 0 {
		return fmt.Errorf("%w: promptTokens 不能为负", ErrInvalid)
	}
	if res.CompletionTokens != nil && *res.CompletionTokens < 0 {
		return fmt.Errorf("%w: completionTokens 不能为负", ErrInvalid)
	}
	return nil
}

func (c *Counter) appendRecord(rec Record) error {
	payload, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("callcounter: 序列化失败: %w", err)
	}
	payload = append(payload, '\n')
	// P2-10-F9：新建账本文件时，目录项本身也需要父目录同步，否则宿主机突然断电
	// 可能丢失“文件已创建”这一元数据。仅首次创建需要；已有文件追加只需文件 fsync。
	_, statErr := os.Stat(c.path)
	created := errors.Is(statErr, fs.ErrNotExist)
	f, err := os.OpenFile(c.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, fileMode)
	if err != nil {
		return fmt.Errorf("callcounter: 打开失败: %w", err)
	}
	n, err := f.Write(payload)
	if err != nil {
		_ = closeFileFunc(f)
		return fmt.Errorf("callcounter: 写入失败: %w", err)
	}
	if n != len(payload) {
		_ = closeFileFunc(f)
		return fmt.Errorf("callcounter: 写入不完整: %d/%d", n, len(payload))
	}
	if err := syncFileFunc(f); err != nil {
		_ = closeFileFunc(f)
		return fmt.Errorf("callcounter: fsync 失败: %w", err)
	}
	if err := closeFileFunc(f); err != nil {
		return fmt.Errorf("callcounter: 关闭失败: %w", err)
	}
	if created {
		if err := syncDirForInstall(filepath.Dir(c.path)); err != nil {
			return &SyncAfterInstallError{Target: c.path, Err: err}
		}
	}
	return nil
}

func (c *Counter) readWatermark() (*watermark, error) {
	data, err := os.ReadFile(c.watermarkPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("callcounter: 读取水位失败: %w", err)
	}
	var wm watermark
	if err := json.Unmarshal(data, &wm); err != nil {
		return nil, fmt.Errorf("%w: 水位文件不是合法 JSON", ErrCorrupt)
	}
	if wm.Checksum != watermarkChecksum(wm) {
		return nil, fmt.Errorf("%w: 水位文件校验失败", ErrCorrupt)
	}
	if wm.Used < 0 || wm.Used > c.limit {
		return nil, fmt.Errorf("%w: 水位 used=%d 越界", ErrCorrupt, wm.Used)
	}
	return &wm, nil
}

// persistWatermark 推进水位；测试可用 watermarkWrite 注入确定性失败。
func (c *Counter) persistWatermark(wm watermark) error {
	if c.watermarkWrite != nil {
		return c.watermarkWrite(wm)
	}
	return c.writeWatermark(wm)
}

func (c *Counter) writeWatermark(wm watermark) error {
	wm.Checksum = watermarkChecksum(wm)
	payload, err := json.Marshal(wm)
	if err != nil {
		return fmt.Errorf("callcounter: 水位序列化失败: %w", err)
	}
	payload = append(payload, '\n')
	tmp := c.watermarkPath + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fileMode)
	if err != nil {
		return fmt.Errorf("callcounter: 水位写入失败: %w", err)
	}
	if _, err := f.Write(payload); err != nil {
		_ = closeFileFunc(f)
		return fmt.Errorf("callcounter: 水位写入失败: %w", err)
	}
	if err := syncFileFunc(f); err != nil {
		_ = f.Close()
		return fmt.Errorf("callcounter: 水位 fsync 失败: %w", err)
	}
	if err := closeFileFunc(f); err != nil {
		return fmt.Errorf("callcounter: 水位关闭失败: %w", err)
	}
	if err := renameFunc(tmp, c.watermarkPath); err != nil {
		return fmt.Errorf("callcounter: 水位替换失败: %w", err)
	}
	// P2-10-F9：rename 只保证命名空间原子替换，rename 元数据本身需要父目录 fsync
	// 才能在宿主机突然断电后仍然可见。失败必须 fail-closed，且不得删除已替换的文件。
	if err := syncDirForInstall(filepath.Dir(c.watermarkPath)); err != nil {
		return &SyncAfterInstallError{Target: c.watermarkPath, Err: err}
	}
	return nil
}

func watermarkChecksum(wm watermark) string {
	sum := sha256.Sum256([]byte("maxSeq=" + strconv.FormatUint(wm.MaxSeq, 10) +
		";used=" + strconv.Itoa(wm.Used)))
	return hex.EncodeToString(sum[:])
}

func (c *Counter) lock() (func(), error) {
	deadline := time.Now().Add(c.lockWait)
	for {
		f, err := os.OpenFile(c.lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode)
		if err == nil {
			_, _ = f.WriteString("pid=" + strconv.Itoa(os.Getpid()) + " ts=" +
				c.now().UTC().Format(time.RFC3339Nano) + "\n")
			_ = f.Sync()
			_ = f.Close()
			return func() { _ = os.Remove(c.lockPath) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("callcounter: 获取独占锁失败: %w", err)
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%w: %s", ErrLocked, c.lockPath)
		}
		time.Sleep(lockPollInterval)
	}
}

func newCallID(seq uint64) (string, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("callcounter: 生成 callId 失败: %w", err)
	}
	return fmt.Sprintf("s3a-%06d-%s", seq, hex.EncodeToString(buf)), nil
}
