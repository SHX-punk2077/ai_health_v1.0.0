package callcounter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func strictCfg(epochPath, ledgerPath string, wv int) BudgetConfig {
	return BudgetConfig{
		Path:             ledgerPath,
		EpochPath:        epochPath,
		UserDailyLimit:   DefaultUserDailyLimit,
		SystemDailyLimit: DefaultSystemDailyLimit,
		LifetimeLimit:    DefaultLifetimeLimit,
		Location:         cst,
		WriterVersion:    wv,
	}
}

// strictFixture 准备一个自洽的空账本生产环境（epoch + 空账本 anchor）。
func strictFixture(t *testing.T, wv int) (epochPath, ledgerPath string, e *Epoch) {
	t.Helper()
	dir := t.TempDir()
	e = testEpoch(wv)
	epochPath = filepath.Join(dir, "epoch.json")
	ledgerPath = filepath.Join(dir, "ledger.jsonl")
	writeEpochFile(t, epochPath, e)
	writeAnchorFile(t, AnchorPath(ledgerPath), e, 0, 0, "", 0, "")
	return epochPath, ledgerPath, e
}

func TestOpenBudgetStrictSuccess(t *testing.T) {
	for _, wv := range []int{1, 2} {
		epochPath, ledgerPath, _ := strictFixture(t, wv)
		c, err := OpenBudget(strictCfg(epochPath, ledgerPath, wv))
		if err != nil {
			t.Fatalf("writerVersion=%d OpenBudget: %v", wv, err)
		}
		if c.epoch == nil || c.anchorPath != AnchorPath(ledgerPath) {
			t.Fatalf("严格模式未接线 epoch/anchor")
		}
		if !c.budget || c.writerVersion != wv {
			t.Fatalf("严格模式字段不符")
		}
	}
}

func TestOpenBudgetRequiresEpochPath(t *testing.T) {
	_, ledgerPath, _ := strictFixture(t, 1)
	cfg := strictCfg("", ledgerPath, 1)
	if _, err := OpenBudget(cfg); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}

func TestOpenBudgetEpochMissing(t *testing.T) {
	_, ledgerPath, _ := strictFixture(t, 1)
	cfg := strictCfg(filepath.Join(t.TempDir(), "absent.json"), ledgerPath, 1)
	if _, err := OpenBudget(cfg); !errors.Is(err, ErrEpochMissing) {
		t.Fatalf("want ErrEpochMissing, got %v", err)
	}
}

func TestOpenBudgetRejectsNonActiveEpoch(t *testing.T) {
	epochPath, ledgerPath, _ := strictFixture(t, 1)
	e := testEpoch(1)
	e.State = EpochStateUninitialized
	e.Init = nil
	e.Export = nil
	writeEpochFile(t, epochPath, e)
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1)); !errors.Is(err, ErrEpochState) {
		t.Fatalf("want ErrEpochState, got %v", err)
	}
}

func TestOpenBudgetWriterVersionMismatch(t *testing.T) {
	epochPath, ledgerPath, _ := strictFixture(t, 1)
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 2)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}

func TestVerifyBudgetWriterVersionValidation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		epochWV  int
		configWV int
		wantErr  bool
	}{
		{name: "v1 matches", epochWV: 1, configWV: 1},
		{name: "v2 matches", epochWV: 2, configWV: 2},
		{name: "config v1 epoch v2", epochWV: 2, configWV: 1, wantErr: true},
		{name: "config v2 epoch v1", epochWV: 1, configWV: 2, wantErr: true},
		{name: "zero rejected", epochWV: 1, configWV: 0, wantErr: true},
		{name: "invalid rejected", epochWV: 1, configWV: 3, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			epochPath, ledgerPath, _ := strictFixture(t, tc.epochWV)
			_, err := VerifyBudget(strictCfg(epochPath, ledgerPath, tc.configWV))
			if tc.wantErr {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("want ErrInvalid, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("VerifyBudget: %v", err)
			}
		})
	}
}

func TestVerifyBudgetRejectsWriterVersionMismatchBeforeLedgerOpen(t *testing.T) {
	epochPath, _, _ := strictFixture(t, 2)
	cfg := strictCfg(epochPath, filepath.Join(t.TempDir(), "missing", "ledger.jsonl"), 1)

	_, err := VerifyBudget(cfg)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid for writerVersion mismatch, got %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "config writerVersion=1 与 epoch.writerVersion=2 不一致") {
		t.Fatalf("want explicit writerVersion mismatch error, got %v", err)
	}
	if strings.Contains(err.Error(), "ledger") || strings.Contains(err.Error(), "水位") {
		t.Fatalf("version mismatch must be rejected before ledger validation, got %v", err)
	}
}

func TestOpenBudgetEnvOverrideRejected(t *testing.T) {
	epochPath, ledgerPath, _ := strictFixture(t, 1)
	t.Setenv("AIH_AI_EPOCH_STATE", "ACTIVE")
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1)); !errors.Is(err, ErrEpochEnvOverride) {
		t.Fatalf("want ErrEpochEnvOverride, got %v", err)
	}
}

func TestOpenBudgetAnchorMissing(t *testing.T) {
	epochPath, ledgerPath, _ := strictFixture(t, 1)
	if err := os.Remove(AnchorPath(ledgerPath)); err != nil {
		t.Fatalf("remove anchor: %v", err)
	}
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1)); !errors.Is(err, ErrAnchorMissing) {
		t.Fatalf("want ErrAnchorMissing, got %v", err)
	}
}

func TestOpenBudgetAnchorMismatch(t *testing.T) {
	epochPath, ledgerPath, e := strictFixture(t, 1)
	writeAnchorFile(t, AnchorPath(ledgerPath), e, 1, 1, "2026-11-20", 1, "2026-11-20T02:00:00Z")
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1)); !errors.Is(err, ErrAnchorInvalid) {
		t.Fatalf("want ErrAnchorInvalid, got %v", err)
	}
}

func TestOpenBudgetAnchorChecksumCorrupt(t *testing.T) {
	epochPath, ledgerPath, _ := strictFixture(t, 1)
	a := buildAnchor(testEpoch(1), 0, 0, "", 0, "")
	a.Checksum = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF"
	data, _ := canonicalJSON(*a)
	if err := os.WriteFile(AnchorPath(ledgerPath), data, 0o600); err != nil {
		t.Fatalf("write anchor: %v", err)
	}
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1)); !errors.Is(err, ErrAnchorInvalid) {
		t.Fatalf("want ErrAnchorInvalid, got %v", err)
	}
}

func TestOpenBudgetE03RejectsV2LedgerWithWriterV1(t *testing.T) {
	dir := t.TempDir()
	ledgerPath := filepath.Join(dir, "ledger.jsonl")
	c := newStrict(t, ledgerPath, 10, 200, 200, 2)
	mustReserve(t, c, 42)

	epochPath := filepath.Join(dir, "epoch.json")
	e := testEpoch(1)
	writeEpochFile(t, epochPath, e)
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want E-03 ErrInvalid, got %v", err)
	}
}

func TestOpenBudgetV2EffectiveAt(t *testing.T) {
	t.Run("早于切换时刻被拒绝", func(t *testing.T) {
		dir := t.TempDir()
		ledgerPath := filepath.Join(dir, "ledger.jsonl")
		at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
		cur := at
		c := newStrict(t, ledgerPath, 10, 200, 200, 2, WithClock(func() time.Time { return cur }))
		mustReserve(t, c, 42)
		e := testEpoch(2)
		e.V2EffectiveAt = "2026-01-02T00:00:00Z"
		epochPath := filepath.Join(dir, "epoch.json")
		writeEpochFile(t, epochPath, e)
		if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 2)); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("want ErrCorrupt, got %v", err)
		}
	})

	t.Run("晚于切换时刻通过", func(t *testing.T) {
		dir := t.TempDir()
		ledgerPath := filepath.Join(dir, "ledger.jsonl")
		at := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
		cur := at
		c := newStrict(t, ledgerPath, 10, 200, 200, 2, WithClock(func() time.Time { return cur }))
		mustReserve(t, c, 42)
		recs, err := c.Entries()
		if err != nil || len(recs) != 1 {
			t.Fatalf("Entries: %v len=%d", err, len(recs))
		}
		e := testEpoch(2)
		epochPath := filepath.Join(dir, "epoch.json")
		writeEpochFile(t, epochPath, e)
		writeAnchorFile(t, AnchorPath(ledgerPath), e, recs[0].Seq, 1, recs[0].Day, 1, recs[0].TS)
		if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 2)); err != nil {
			t.Fatalf("OpenBudget: %v", err)
		}
	})
}

func TestReserveAdvancesAnchor(t *testing.T) {
	epochPath, ledgerPath, e := strictFixture(t, 2)
	at := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	cur := at
	c, err := OpenBudget(strictCfg(epochPath, ledgerPath, 2), WithClock(func() time.Time { return cur }))
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	r := mustReserve(t, c, 7)
	a, err := LoadAnchor(AnchorPath(ledgerPath))
	if err != nil {
		t.Fatalf("LoadAnchor: %v", err)
	}
	if a.MaxSeq != r.Seq || a.TotalUsed != 1 || a.Day != "2026-11-20" || a.DayUsed != 1 {
		t.Fatalf("anchor 未随 Reserve 推进: %+v", a)
	}
	if a.Rev != e.Revision || a.EpochID != e.EpochID {
		t.Fatalf("anchor 头部字段不符: %+v", a)
	}
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 2)); err != nil {
		t.Fatalf("再次 OpenBudget 应通过: %v", err)
	}
}

func TestReserveAnchorWriteFailureFailsClosed(t *testing.T) {
	epochPath, ledgerPath, _ := strictFixture(t, 1)
	c, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1))
	if err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	c.anchorWrite = func(*Anchor) error { return errors.New("boom") }
	if _, err := c.ReserveWithMeta("m", "p", Meta{}); err == nil {
		t.Fatalf("anchor 写入失败必须返回错误")
	}
	recs, err := c.Entries()
	if err != nil {
		t.Fatalf("Entries: %v", err)
	}
	if len(recs) != 1 || recs[0].Kind != KindReserved {
		t.Fatalf("已落盘记录不得删除: %+v", recs)
	}
	// 下次启动必须因 anchor 落后于账本而拒绝服务（不自动重建）。
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1)); !errors.Is(err, ErrAnchorInvalid) {
		t.Fatalf("want ErrAnchorInvalid, got %v", err)
	}
}

func TestOpenBudgetDoesNotModifyEpoch(t *testing.T) {
	epochPath, ledgerPath, _ := strictFixture(t, 1)
	before, err := os.ReadFile(epochPath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	infoBefore, _ := os.Stat(epochPath)
	if _, err := OpenBudget(strictCfg(epochPath, ledgerPath, 1)); err != nil {
		t.Fatalf("OpenBudget: %v", err)
	}
	after, err := os.ReadFile(epochPath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	infoAfter, _ := os.Stat(epochPath)
	if string(before) != string(after) {
		t.Fatalf("OpenBudget 修改了 epoch 内容")
	}
	if !infoBefore.ModTime().Equal(infoAfter.ModTime()) {
		t.Fatalf("OpenBudget 修改了 epoch mtime")
	}
}

func TestLegacyOpenStillWorks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.jsonl")
	c, err := Open(path, 5)
	if err != nil {
		t.Fatalf("legacy Open: %v", err)
	}
	if _, err := c.Reserve("m", "p"); err != nil {
		t.Fatalf("legacy Reserve: %v", err)
	}
}
