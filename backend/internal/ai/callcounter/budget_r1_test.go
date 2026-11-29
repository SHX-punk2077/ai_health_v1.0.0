package callcounter

// S3-F-002-F001-1-R1：v1/v2 日期聚合、水位写入失败、L2/L3 并发与 Option 边界的补充测试。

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

func strictConfig(path string, ud, sd, lt, wv int) BudgetConfig {
	return BudgetConfig{Path: path, UserDailyLimit: ud, SystemDailyLimit: sd, LifetimeLimit: lt, Location: cst, WriterVersion: wv}
}

func recordLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

func rewriteLine(t *testing.T, path string, idx int, mut func(map[string]any)) {
	t.Helper()
	lines := recordLines(t, path)
	var m map[string]any
	if err := json.Unmarshal([]byte(lines[idx]), &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	mut(m)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	lines[idx] = string(b)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

// v2 记录必须按 day 字段聚合：ts 的 UTC 日期是 11-23，day 是 +08 的 11-24。
func TestBudgetV2AggregatesByDayField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	cur, opt := fixedClock(t, time.Date(2026, 11, 24, 0, 30, 0, 0, cst))
	c := newStrict(t, path, 10, 1, 200, 2, opt)

	r := mustReserve(t, c, 7)
	if r.Day != "2026-11-24" {
		t.Fatalf("预约 day=%q, want 2026-11-24", r.Day)
	}
	m := lastLine(t, path)
	if m["day"] != "2026-11-24" {
		t.Fatalf("账本 day=%v, want 2026-11-24", m["day"])
	}
	if ts, _ := m["ts"].(string); !strings.HasPrefix(ts, "2026-11-23T16:30") {
		t.Fatalf("ts=%v, want UTC 2026-11-23T16:30Z（与 day 不同日）", m["ts"])
	}

	*cur = time.Date(2026, 11, 24, 9, 0, 0, 0, cst)
	if _, err := c.ReserveWithMeta("m", "p", Meta{UserID: 7}); err == nil {
		t.Fatal("同一天第二次预约必须被 L3 拒绝")
	} else {
		requireQuota(t, err, DimSystemDaily, 1, 1)
	}
}

// v1 记录没有 day：按固定 +08:00 从 ts 推导，计入 L3，且 UTC 与 +08 日期不同时以 +08 为准。
func TestBudgetV1UsesFixedPlus8ForSystemDaily(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	cur := time.Date(2026, 11, 24, 0, 30, 0, 0, cst) // UTC 2026-11-23T16:30
	legacy, err := Open(path, 1000, WithClock(func() time.Time { return cur }))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := legacy.Reserve("m", "p"); err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	cur = time.Date(2026, 11, 24, 1, 0, 0, 0, cst) // UTC 2026-11-23T17:00
	if _, err := legacy.Reserve("m", "p"); err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	for _, line := range recordLines(t, path) {
		if strings.Contains(line, "formatVersion") || strings.Contains(line, "\"day\"") {
			t.Fatalf("v1 记录不得携带 formatVersion/day: %s", line)
		}
	}

	c, err := openBudgetLedger(strictConfig(path, 10, 2, 200, 2), WithClock(func() time.Time {
		return time.Date(2026, 11, 24, 10, 0, 0, 0, cst)
	}))
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	if _, err := c.ReserveWithMeta("m", "p", Meta{UserID: 7}); err == nil {
		t.Fatal("两条 v1 记录必须占满 L3=2")
	} else {
		requireQuota(t, err, DimSystemDaily, 2, 2)
	}
}

// v1 记录仍计入 L4（生命周期）。
func TestBudgetV1CountsLifetime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	cur := time.Date(2026, 11, 24, 10, 0, 0, 0, cst)
	legacy, err := Open(path, 1000, WithClock(func() time.Time { return cur }))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := legacy.Reserve("m", "p"); err != nil {
			t.Fatalf("Reserve: %v", err)
		}
	}
	c, err := openBudgetLedger(strictConfig(path, 10, 200, 2, 2), WithClock(func() time.Time { return cur }))
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	if _, err := c.ReserveWithMeta("m", "p", Meta{UserID: 7}); err == nil {
		t.Fatal("L4=2 已满时必须拒绝")
	} else {
		requireQuota(t, err, DimLifetime, 2, 2)
	}
}

// v1 记录不得计入 L2：同一用户当天仍可再用 1 次。
func TestBudgetV1NotCountedInL2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	cur := time.Date(2026, 11, 24, 9, 0, 0, 0, cst)
	legacy, err := Open(path, 1000, WithClock(func() time.Time { return cur }))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := legacy.Reserve("m", "p"); err != nil {
			t.Fatalf("Reserve: %v", err)
		}
	}
	c, err := openBudgetLedger(strictConfig(path, 1, 100, 100, 2), WithClock(func() time.Time { return cur }))
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	mustReserve(t, c, 7)
	if _, err := c.ReserveWithMeta("m", "p", Meta{UserID: 7}); err == nil {
		t.Fatal("L2=1 时该用户第二次必须被拒绝")
	} else {
		requireQuota(t, err, DimUserDaily, 1, 1)
	}
}

// v2 记录缺少 day 必须拒绝读取（不得退化为按 ts 猜测）。
func TestBudgetV2MissingDayRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 10, 200, 200, 2)
	mustReserve(t, c, 7)
	rewriteLine(t, path, 0, func(m map[string]any) { delete(m, "day") })
	if _, err := openBudgetLedger(strictConfig(path, 10, 200, 200, 2)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("期望 ErrCorrupt，实际 %v", err)
	}
}

// 水位写入失败：Reserve 必须返回错误（不返回可用 Reservation），但已落盘的 reserved 行不得删除或退款。
func TestBudgetWatermarkFailureFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c := newStrict(t, path, 100, 100, 5, 2)
	mustReserve(t, c, 7)

	injected := errors.New("注入的水位写入失败")
	c.watermarkWrite = func(watermark) error { return injected }
	r, err := c.ReserveWithMeta("m", "p", Meta{UserID: 7})
	if err == nil {
		t.Fatal("水位写入失败时 Reserve 必须返回错误")
	}
	if r != nil {
		t.Fatalf("不得返回可用 Reservation: %+v", r)
	}
	if !errors.Is(err, injected) {
		t.Fatalf("必须保留水位写入的原始错误: %v", err)
	}
	if errors.Is(err, ErrQuotaExceeded) {
		t.Fatal("水位故障不得伪装成额度超限")
	}

	c.watermarkWrite = nil
	if got := len(recordLines(t, path)); got != 2 {
		t.Fatalf("账本行数=%d, want 2（已落盘的 reserved 行不得删除）", got)
	}
	used, err := c.Used()
	if err != nil {
		t.Fatalf("Used: %v", err)
	}
	if used != 2 {
		t.Fatalf("Used=%d, want 2（不得退款）", used)
	}
	// 水位恢复后账本仍可继续使用，额度继续单调累计。
	mustReserve(t, c, 7)
	if used, err := c.Used(); err != nil || used != 3 {
		t.Fatalf("Used=%d, %v, want 3", used, err)
	}
}

// L2 并发争抢：同一用户最多成功 10 次。
func TestBudgetConcurrentL2RespectsUserDaily(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c, err := openBudgetLedger(strictConfig(path, 10, 100, 100, 2))
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	ok, quota, other := concurrentReserve(c, 25, func(int) uint64 { return 7 })
	if ok != 10 || quota != 15 || other != 0 {
		t.Fatalf("成功/超限/其他=%d/%d/%d, want 10/15/0", ok, quota, other)
	}
}

// L3 并发争抢：不同用户合计最多成功 7 次。
func TestBudgetConcurrentL3RespectsSystemDaily(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	c, err := openBudgetLedger(strictConfig(path, 100, 7, 100, 2))
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	ok, quota, other := concurrentReserve(c, 25, func(i int) uint64 { return uint64(i + 1) })
	if ok != 7 || quota != 18 || other != 0 {
		t.Fatalf("成功/超限/其他=%d/%d/%d, want 7/18/0", ok, quota, other)
	}
}

func concurrentReserve(c *Counter, n int, uid func(int) uint64) (ok, quota, other int) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := c.ReserveWithMeta("m", "p", Meta{UserID: uid(i)})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, ErrQuotaExceeded):
				quota++
			default:
				other++
			}
		}(i)
	}
	wg.Wait()
	return ok, quota, other
}

// Option 只能调整锁等待与时钟，不得覆盖严格模式的冻结配置。
func TestBudgetOptionsDoNotOverrideFrozenConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.jsonl")
	_, opt := fixedClock(t, time.Date(2026, 11, 24, 10, 0, 0, 0, cst))
	c := newStrict(t, path, 10, 200, 50, 2, opt, WithLockWait(5*time.Millisecond))
	if c.userDailyLimit != 10 || c.systemDailyLimit != 200 || c.lifetimeLimit != 50 {
		t.Fatalf("额度被 Option 改写: ud=%d sd=%d lt=%d", c.userDailyLimit, c.systemDailyLimit, c.lifetimeLimit)
	}
	if c.writerVersion != 2 || c.loc != cst || c.path != path {
		t.Fatalf("冻结配置被 Option 改写: wv=%d loc=%v path=%q", c.writerVersion, c.loc, c.path)
	}
	if !c.budget {
		t.Fatal("严格模式标记被 Option 清除")
	}
}

// 额度日界时区必须固定 +08:00，防止部署机时区改变 L2/L3 口径。
func TestOpenBudgetRejectsNonShanghaiZone(t *testing.T) {
	for _, loc := range []*time.Location{time.UTC, time.FixedZone("UTC-05:00", -5*3600)} {
		cfg := strictConfig(filepath.Join(t.TempDir(), "c.jsonl"), 10, 200, 200, 2)
		cfg.Location = loc
		if _, err := openBudgetLedger(cfg); !errors.Is(err, ErrInvalid) {
			t.Fatalf("loc=%v 期望 ErrInvalid，实际 %v", loc, err)
		}
	}
}
