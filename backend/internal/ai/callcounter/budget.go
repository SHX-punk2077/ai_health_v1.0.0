package callcounter

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// dayLayout 是额度日界使用的日期格式（按 Counter.loc 时区折算）。
const dayLayout = "2006-01-02"

// budgetZone 是冻结的额度日界时区（Asia/Shanghai，固定 +08:00）。
// v1 记录没有 day 字段，只能按该固定偏移从 ts 推导日期，避免受服务器本地时区影响。
var budgetZone = time.FixedZone("UTC+08:00", 8*3600)

// Dim 是额度维度标识，取值与 R8 §21.4 冻结的 Dimension 一致。
type Dim string

// 三个额度维度：L2 用户日额度、L3 系统日额度、L4 生命周期额度。
const (
	DimUserDaily   Dim = "user_daily"
	DimSystemDaily Dim = "system_daily"
	DimLifetime    Dim = "lifetime"
)

// QuotaError 表示某一维度的额度已用尽。
// Unwrap 返回 ErrQuotaExceeded，因此既有的 errors.Is(err, ErrQuotaExceeded)
// 判断不受影响；调用方可用 errors.As 取到具体维度。
type QuotaError struct {
	Dim   Dim
	Used  int
	Limit int
}

func (e *QuotaError) Error() string {
	return fmt.Sprintf("%s: 维度 %s 已用 %d/%d", ErrQuotaExceeded.Error(), e.Dim, e.Used, e.Limit)
}

// Unwrap 保留 ErrQuotaExceeded 语义。
func (e *QuotaError) Unwrap() error { return ErrQuotaExceeded }

// BudgetConfig 是严格模式（L2/L3/L4 三层额度）的构造配置。
// WriterVersion 决定新记录写 v1 还是 v2；其权威来源在 Epoch（S-1/S-4），
// 由上层读取 Epoch 后与本配置交叉校验，本包不读取 Epoch 文件。
type BudgetConfig struct {
	Path             string
	EpochPath        string
	UserDailyLimit   int
	SystemDailyLimit int
	LifetimeLimit    int
	Location         *time.Location
	WriterVersion    int
}

// OpenBudget 是生产唯一严格预算构造入口（F001-2-B）。
// 顺序固定为：epoch 环境变量检查 → 读取并校验 epoch → 版本一致性 →
// 状态必须 ACTIVE → 账本与水位加载（E-03/E-04）→ v2EffectiveAt 校验 →
// anchor 读取与交叉核对（E-01）。任何一步失败都返回错误，绝不返回可用的
// 部分对象，也绝不降级到 legacy Open。
func OpenBudget(cfg BudgetConfig, opts ...Option) (*Counter, error) {
	if err := CheckEpochEnvOverride(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.EpochPath) == "" {
		return nil, fmt.Errorf("%w: 严格模式必须显式提供 epoch 路径", ErrInvalid)
	}
	e, err := LoadEpoch(cfg.EpochPath, time.Now())
	if err != nil {
		return nil, err
	}
	if cfg.WriterVersion != e.WriterVersion {
		return nil, fmt.Errorf("%w: config writerVersion=%d 与 epoch.writerVersion=%d 不一致（S-4）",
			ErrInvalid, cfg.WriterVersion, e.WriterVersion)
	}
	if err := e.RequireServiceable(); err != nil {
		return nil, err
	}
	c, err := openBudgetLedger(cfg, opts...)
	if err != nil {
		return nil, err
	}
	c.epoch = e
	c.anchorPath = AnchorPath(c.path)
	s, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	if err := validateV2EffectiveAt(e, s); err != nil {
		return nil, err
	}
	a, err := LoadAnchor(c.anchorPath)
	if err != nil {
		return nil, err
	}
	if err := a.VerifyAgainst(e, s); err != nil {
		return nil, err
	}
	return c, nil
}

// validateV2EffectiveAt 落实 S-2 方案 B：writerVersion=2 时，每条 v2 reserved
// 记录的 ts 必须不早于 epoch.v2EffectiveAt（整秒 UTC）。
func validateV2EffectiveAt(e *Epoch, s *snapshotState) error {
	if e.WriterVersion != 2 {
		return nil
	}
	t, err := parseEpochTime(e.V2EffectiveAt)
	if err != nil {
		return fmt.Errorf("%w: v2EffectiveAt 非法: %v", ErrEpochInvalid, err)
	}
	for _, rec := range s.records {
		if rec.Kind != KindReserved || recordVersion(rec) < 2 {
			continue
		}
		ts, err := time.Parse(time.RFC3339Nano, rec.TS)
		if err != nil {
			return fmt.Errorf("%w: 记录 %s 的 ts 非法: %v", ErrCorrupt, rec.CallID, err)
		}
		if ts.Before(t) {
			return fmt.Errorf("%w: v2 记录 %s 的 ts=%s 早于 v2EffectiveAt=%s",
				ErrCorrupt, rec.CallID, rec.TS, e.V2EffectiveAt)
		}
	}
	return nil
}

// openBudgetLedger 仅完成配置校验与账本/水位加载（不含 epoch 与 anchor）。
// 它不导出给生产初始化使用：生产只能走 OpenBudget；验证器以只读选项调用它，
// 同包测试也用它保持既有断言。
func openBudgetLedger(cfg BudgetConfig, opts ...Option) (*Counter, error) {
	path := strings.TrimSpace(cfg.Path)
	if path == "" {
		return nil, fmt.Errorf("%w: 计数器路径为空", ErrInvalid)
	}
	if cfg.UserDailyLimit <= 0 || cfg.SystemDailyLimit <= 0 || cfg.LifetimeLimit <= 0 {
		return nil, fmt.Errorf("%w: L2/L3/L4 额度上限必须均为正数", ErrInvalid)
	}
	if cfg.Location == nil {
		return nil, fmt.Errorf("%w: 必须显式指定额度日界时区", ErrInvalid)
	}
	if _, offset := time.Now().In(cfg.Location).Zone(); offset != 8*3600 {
		return nil, fmt.Errorf("%w: 额度日界时区必须为 Asia/Shanghai（固定 +08:00），实际偏移 %d 秒", ErrInvalid, offset)
	}
	if cfg.WriterVersion != 1 && cfg.WriterVersion != 2 {
		return nil, fmt.Errorf("%w: writerVersion 只能为 1 或 2，实际 %d", ErrInvalid, cfg.WriterVersion)
	}
	c := &Counter{
		path:             path,
		watermarkPath:    path + watermarkSuffix,
		lockPath:         path + lockSuffix,
		limit:            cfg.LifetimeLimit,
		lockWait:         defaultLockWait,
		now:              time.Now,
		budget:           true,
		userDailyLimit:   cfg.UserDailyLimit,
		systemDailyLimit: cfg.SystemDailyLimit,
		lifetimeLimit:    cfg.LifetimeLimit,
		loc:              cfg.Location,
		writerVersion:    cfg.WriterVersion,
	}
	for _, opt := range opts {
		opt(c)
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." && !c.readOnly {
		if err := os.MkdirAll(dir, dirMode); err != nil {
			return nil, fmt.Errorf("callcounter: 创建目录失败: %w", err)
		}
	}
	s, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	// E-03：writerVersion=1 时账本不得已含 v2 记录（禁止 v2 之后回退写 v1）。
	// E-04：writerVersion=2 而账本全为 v1 是允许的（等待首条 v2 记录）。
	if c.writerVersion == 1 && s.maxFormatVersion >= 2 {
		return nil, fmt.Errorf("%w: 配置 writerVersion=1 但账本已存在 v2 记录（禁止回退写入 v1）", ErrInvalid)
	}
	return c, nil
}

// checkQuota 按 L2 → L3 → L4 顺序判定，返回首个超限维度；未超限返回 nil。
// userID 为 0 时跳过 L2（v1 记录无法归属到用户，R8 §21.3）。
func (c *Counter) checkQuota(s *snapshotState, userID uint64) error {
	if userID != 0 && s.userDaily[userID] >= c.userDailyLimit {
		return &QuotaError{Dim: DimUserDaily, Used: s.userDaily[userID], Limit: c.userDailyLimit}
	}
	if s.systemDaily >= c.systemDailyLimit {
		return &QuotaError{Dim: DimSystemDaily, Used: s.systemDaily, Limit: c.systemDailyLimit}
	}
	if s.used >= c.lifetimeLimit {
		return &QuotaError{Dim: DimLifetime, Used: s.used, Limit: c.lifetimeLimit}
	}
	return nil
}
