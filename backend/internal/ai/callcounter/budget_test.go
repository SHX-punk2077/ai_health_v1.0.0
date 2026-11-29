package callcounter

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// cst 固定 +08:00 时区，避免测试依赖系统 tzdata。
var cst = time.FixedZone("CST", 8*3600)

func fixedClock(t *testing.T, at time.Time) (*time.Time, Option) {
	t.Helper()
	cur := at
	return &cur, WithClock(func() time.Time { return cur })
}

func newStrict(t *testing.T, path string, ud, sd, lt int, wv int, opts ...Option) *Counter {
	t.Helper()
	c, err := openBudgetLedger(BudgetConfig{
		Path:             path,
		UserDailyLimit:   ud,
		SystemDailyLimit: sd,
		LifetimeLimit:    lt,
		Location:         cst,
		WriterVersion:    wv,
	}, opts...)
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	return c
}

func mustReserve(t *testing.T, c *Counter, uid uint64) *Reservation {
	t.Helper()
	r, err := c.ReserveWithMeta("m", "p", Meta{UserID: uid})
	if err != nil {
		t.Fatalf("ReserveWithMeta: %v", err)
	}
	return r
}

func lastLine(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	return m
}

func requireQuota(t *testing.T, err error, dim Dim, used, limit int) {
	t.Helper()
	if err == nil {
		t.Fatalf("期望额度错误 %s，实际 nil", dim)
	}
	var qe *QuotaError
	if !errors.As(err, &qe) {
		t.Fatalf("期望 *QuotaError，实际 %T: %v", err, err)
	}
	if qe.Dim != dim || qe.Used != used || qe.Limit != limit {
		t.Fatalf("QuotaError = %s %d/%d，期望 %s %d/%d", qe.Dim, qe.Used, qe.Limit, dim, used, limit)
	}
	if !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("QuotaError 必须仍满足 errors.Is(ErrQuotaExceeded)")
	}
}

func TestOpenBudgetValidation(t *testing.T) {
	base := BudgetConfig{Path: filepath.Join(t.TempDir(), "c.jsonl"), UserDailyLimit: 10, SystemDailyLimit: 200, LifetimeLimit: 200, Location: cst, WriterVersion: 2}
	cases := []struct {
		name string
		mut  func(*BudgetConfig)
	}{
		{"空路径", func(c *BudgetConfig) { c.Path = "  " }},
		{"用户日额度非正", func(c *BudgetConfig) { c.UserDailyLimit = 0 }},
		{"系统日额度非正", func(c *BudgetConfig) { c.SystemDailyLimit = -1 }},
		{"生命周期额度非正", func(c *BudgetConfig) { c.LifetimeLimit = 0 }},
		{"时区为空", func(c *BudgetConfig) { c.Location = nil }},
		{"writerVersion=0", func(c *BudgetConfig) { c.WriterVersion = 0 }},
		{"writerVersion=3", func(c *BudgetConfig) { c.WriterVersion = 3 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mut(&cfg)
			if _, err := openBudgetLedger(cfg); !errors.Is(err, ErrInvalid) {
				t.Fatalf("期望 ErrInvalid，实际 %v", err)
			}
		})
	}
}

func TestBudgetWritesV2Record(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	cur, opt := fixedClock(t, time.Date(2026, 11, 24, 10, 0, 0, 0, cst))
	c := newStrict(t, path, 10, 200, 200, 2, opt)
	r := mustReserve(t, c, 7)
	if r.FormatVersion != 2 || r.UserID != 7 || r.Day != "2026-11-24" {
		t.Fatalf("预约凭据 = v%d uid=%d day=%q", r.FormatVersion, r.UserID, r.Day)
	}
	m := lastLine(t, path)
	if m["formatVersion"] != float64(2) || m["userId"] != float64(7) || m["day"] != "2026-11-24" {
		t.Fatalf("落盘记录 = %v", m)
	}
	if m["ts"] != cur.UTC().Format(time.RFC3339Nano) {
		t.Fatalf("ts = %v，期望 %s", m["ts"], cur.UTC().Format(time.RFC3339Nano))
	}
}

func TestBudgetV2RequiresUserID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 200, 200, 2)
	if _, err := c.ReserveWithMeta("m", "p", Meta{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("期望 ErrInvalid，实际 %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("被拒绝的预约不得写文件，实际 err=%v", err)
	}
}

func TestBudgetL2UserDaily(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 2, 10, 10, 2)
	mustReserve(t, c, 7)
	mustReserve(t, c, 7)
	_, err := c.ReserveWithMeta("m", "p", Meta{UserID: 7})
	requireQuota(t, err, DimUserDaily, 2, 2)
	// 其他用户不受影响。
	if _, err := c.ReserveWithMeta("m", "p", Meta{UserID: 8}); err != nil {
		t.Fatalf("用户 8 首次预约失败: %v", err)
	}
}

func TestBudgetL3SystemDaily(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 3, 10, 2)
	for uid := uint64(1); uid <= 3; uid++ {
		mustReserve(t, c, uid)
	}
	_, err := c.ReserveWithMeta("m", "p", Meta{UserID: 4})
	requireQuota(t, err, DimSystemDaily, 3, 3)
}

func TestBudgetL4Lifetime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 10, 2, 2)
	mustReserve(t, c, 1)
	mustReserve(t, c, 2)
	_, err := c.ReserveWithMeta("m", "p", Meta{UserID: 3})
	requireQuota(t, err, DimLifetime, 2, 2)
}

func TestBudgetOrderUserDailyBeforeSystemDaily(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 1, 1, 5, 2)
	mustReserve(t, c, 7)
	_, err := c.ReserveWithMeta("m", "p", Meta{UserID: 7})
	requireQuota(t, err, DimUserDaily, 1, 1)
}

func TestBudgetV1DaysDoNotCountTowardL2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	legacy, err := Open(path, 10)
	if err != nil {
		t.Fatalf("legacy Open: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := legacy.Reserve("m", "p"); err != nil {
			t.Fatalf("legacy Reserve: %v", err)
		}
	}
	// E-04：writerVersion=2 而账本全为 v1 允许打开。
	c := newStrict(t, path, 2, 10, 10, 2)
	mustReserve(t, c, 7)
	mustReserve(t, c, 7)
	// v1 的 3 条不计入 L2，但计入 L4（此处 L4=10 未满）。
	_, err = c.ReserveWithMeta("m", "p", Meta{UserID: 7})
	requireQuota(t, err, DimUserDaily, 2, 2)
	if used, err := c.Used(); err != nil || used != 5 {
		t.Fatalf("Used = %d, %v，期望 5", used, err)
	}
}

func TestBudgetE03RejectsV1WriterOnV2Ledger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 200, 200, 2)
	mustReserve(t, c, 7)
	_, err := openBudgetLedger(BudgetConfig{Path: path, UserDailyLimit: 10, SystemDailyLimit: 200, LifetimeLimit: 200, Location: cst, WriterVersion: 1})
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "writerVersion=1") {
		t.Fatalf("期望 writerVersion=1 拒绝，实际 %v", err)
	}
}

func TestBudgetDayRollover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	cur, opt := fixedClock(t, time.Date(2026, 11, 24, 23, 59, 0, 0, cst))
	c := newStrict(t, path, 1, 2, 5, 2, opt)
	mustReserve(t, c, 7)
	mustReserve(t, c, 8)
	_, err := c.ReserveWithMeta("m", "p", Meta{UserID: 9})
	requireQuota(t, err, DimSystemDaily, 2, 2)
	*cur = time.Date(2026, 11, 25, 0, 1, 0, 0, cst)
	mustReserve(t, c, 7)
	_, err = c.ReserveWithMeta("m", "p", Meta{UserID: 7})
	requireQuota(t, err, DimUserDaily, 1, 1)
	if used, err := c.Used(); err != nil || used != 3 {
		t.Fatalf("Used = %d, %v，期望 3", used, err)
	}
	m := lastLine(t, path)
	if m["day"] != "2026-11-25" {
		t.Fatalf("跨日后 day = %v，期望 2026-11-25", m["day"])
	}
}

func TestBudgetCorruptLedgerRejected(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"未知格式版本", func(m map[string]any) { m["formatVersion"] = 3 }},
		{"v2 缺 userId", func(m map[string]any) { delete(m, "userId") }},
		{"v2 day 与 ts 不符", func(m map[string]any) { m["day"] = "2000-01-01" }},
		{"v1 携带 userId", func(m map[string]any) { m["formatVersion"] = 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "c.jsonl")
			c := newStrict(t, path, 10, 200, 200, 2, fixedClockOpt(t))
			mustReserve(t, c, 7)
			m := lastLine(t, path)
			tc.mutate(m)
			line, err := json.Marshal(m)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if err := os.WriteFile(path, append(line, '\n'), 0o600); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
			if _, err := openBudgetLedger(BudgetConfig{Path: path, UserDailyLimit: 10, SystemDailyLimit: 200, LifetimeLimit: 200, Location: cst, WriterVersion: 2}); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("期望 ErrCorrupt，实际 %v", err)
			}
		})
	}
}

func fixedClockOpt(t *testing.T) Option {
	t.Helper()
	_, opt := fixedClock(t, time.Date(2026, 11, 24, 10, 0, 0, 0, cst))
	return opt
}

func TestBudgetCompleteCarriesV2Fields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 200, 200, 2)
	r := mustReserve(t, c, 7)
	if err := c.Complete(r, Result{Status: StatusSuccess, HTTPStatus: 200, ParseOK: true}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	m := lastLine(t, path)
	if m["kind"] != KindResult || m["formatVersion"] != float64(2) || m["userId"] != float64(7) || m["day"] != r.Day {
		t.Fatalf("结果行 = %v", m)
	}
	if _, err := openBudgetLedger(BudgetConfig{Path: path, UserDailyLimit: 10, SystemDailyLimit: 200, LifetimeLimit: 200, Location: cst, WriterVersion: 2}); err != nil {
		t.Fatalf("重开失败: %v", err)
	}
}

func TestBudgetCompleteRejectsTamperedReservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 200, 200, 2)
	r := mustReserve(t, c, 7)
	bad := *r
	bad.Day = ""
	if err := c.Complete(&bad, Result{Status: StatusSuccess, ParseOK: true}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("期望 ErrInvalid，实际 %v", err)
	}
}

func TestBudgetConcurrentReserveRespectsLifetime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c, err := openBudgetLedger(BudgetConfig{Path: path, UserDailyLimit: 1000, SystemDailyLimit: 1000, LifetimeLimit: 5, Location: cst, WriterVersion: 2})
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, quota := 0, 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := c.ReserveWithMeta("m", "p", Meta{UserID: uint64(i%3 + 1)})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				ok++
				return
			}
			if errors.Is(err, ErrQuotaExceeded) {
				quota++
				return
			}
			t.Errorf("非预期错误: %v", err)
		}(i)
	}
	wg.Wait()
	if ok != 5 || quota != 15 {
		t.Fatalf("成功 %d 次 / 超限 %d 次，期望 5/15", ok, quota)
	}
	if used, err := c.Used(); err != nil || used != 5 {
		t.Fatalf("Used = %d, %v", used, err)
	}
}

func TestBudgetWatermarkFailureReopenKeepsReservationConsumed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 10, 2, 2)
	mustReserve(t, c, 7)
	c.watermarkWrite = func(watermark) error { return errors.New("injected watermark failure") }
	if r, err := c.ReserveWithMeta("m", "p", Meta{UserID: 7}); err == nil || r != nil {
		t.Fatalf("Reserve = (%v, %v), want (nil, error)", r, err)
	}

	reopened := newStrict(t, path, 10, 10, 2, 2)
	used, err := reopened.Used()
	if err != nil || used != 2 {
		t.Fatalf("reopened Used = %d, %v, want 2", used, err)
	}
	if r, err := reopened.ReserveWithMeta("m", "p", Meta{UserID: 7}); r != nil || !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("next Reserve = (%v, %v), want consumed lifetime quota", r, err)
	}
}

func TestLegacyOpenKeepsSingleDimensionSemantics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c, err := Open(path, 2)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := c.Reserve("m", "p"); err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if _, err := c.Reserve("m", "p"); err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	_, err = c.Reserve("m", "p")
	if !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("期望 ErrQuotaExceeded，实际 %v", err)
	}
	var qe *QuotaError
	if errors.As(err, &qe) {
		t.Fatalf("legacy 模式不应返回 *QuotaError")
	}
	m := lastLine(t, path)
	if _, ok := m["formatVersion"]; ok {
		t.Fatalf("legacy 记录不应携带 formatVersion: %v", m)
	}
}

func TestBudgetCompleteCrossesMidnight(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	cur, opt := fixedClock(t, time.Date(2026, 11, 24, 23, 59, 0, 0, cst))
	c := newStrict(t, path, 10, 200, 200, 2, opt)
	r := mustReserve(t, c, 7)
	*cur = time.Date(2026, 11, 25, 0, 30, 0, 0, cst)
	if err := c.Complete(r, Result{Status: StatusSuccess, HTTPStatus: 200, ParseOK: true}); err != nil {
		t.Fatalf("跨日 Complete: %v", err)
	}
	m := lastLine(t, path)
	if m["day"] != "2026-11-24" {
		t.Fatalf("结果行 day = %v，应沿用预约行的 2026-11-24", m["day"])
	}
	if _, err := openBudgetLedger(BudgetConfig{Path: path, UserDailyLimit: 10, SystemDailyLimit: 200, LifetimeLimit: 200, Location: cst, WriterVersion: 2}); err != nil {
		t.Fatalf("跨日结果行必须仍可读，实际 %v", err)
	}
}

func TestBudgetResultMismatchRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	_, opt := fixedClock(t, time.Date(2026, 11, 24, 10, 0, 0, 0, cst))
	c := newStrict(t, path, 10, 200, 200, 2, opt)
	r := mustReserve(t, c, 7)
	if err := c.Complete(r, Result{Status: StatusSuccess, HTTPStatus: 200, ParseOK: true}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &rec); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	rec["userId"] = float64(8)
	bad, err := json.Marshal(rec)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	lines[1] = string(bad)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := openBudgetLedger(BudgetConfig{Path: path, UserDailyLimit: 10, SystemDailyLimit: 200, LifetimeLimit: 200, Location: cst, WriterVersion: 2}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("期望 ErrCorrupt，实际 %v", err)
	}
}

func TestBudgetEmptyLedgerMaxVersionZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 200, 200, 1)
	s, err := c.snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if s.maxFormatVersion != 0 || s.used != 0 || s.systemDaily != 0 {
		t.Fatalf("空账本聚合 = %+v", s)
	}
}
