package callcounter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func testEpoch(wv int) *Epoch {
	consumed := "2026-01-01T01:00:00Z"
	e := &Epoch{
		SchemaVersion: EpochSchemaVersion,
		EpochID:       "3f2a1c8e-5b4d-4a6f-9c1e-2d7b8a9f0c11",
		WriterVersion: wv,
		Revision:      3,
		Floor:         0,
		State:         EpochStateActive,
		CreatedAt:     "2026-01-01T00:00:00Z",
	}
	e.Init = &EpochInit{
		OperationID:  "7c9e6679-7425-40de-944b-e07fc1f90ae7",
		AuthorizedAt: "2026-01-01T00:30:00Z",
		ConsumedAt:   &consumed,
		Operator:     "ops",
		InitialFloor: 0,
	}
	e.Export = &EpochExport{
		LastExportedAt:     "2026-01-01T02:00:00Z",
		LastPackageID:      "pkg-20260101",
		LastManifestSHA256: strings.Repeat("A", 64),
	}
	if wv == 2 {
		e.V2EffectiveAt = "2026-01-02T00:00:00Z"
	}
	return e
}

func writeEpochFile(t *testing.T, path string, e *Epoch) {
	t.Helper()
	sum, err := e.ChecksumOf()
	if err != nil {
		t.Fatalf("epoch checksum: %v", err)
	}
	cp := *e
	cp.Checksum = sum
	data, err := canonicalJSON(cp)
	if err != nil {
		t.Fatalf("epoch marshal: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("write epoch: %v", err)
	}
}

func writeAnchorFile(t *testing.T, path string, e *Epoch, maxSeq uint64, used int, day string, dayUsed int, lastTS string) {
	t.Helper()
	a := buildAnchor(e, maxSeq, used, day, dayUsed, lastTS)
	sum, err := a.ChecksumOf()
	if err != nil {
		t.Fatalf("anchor checksum: %v", err)
	}
	a.Checksum = sum
	data, err := canonicalJSON(a)
	if err != nil {
		t.Fatalf("anchor marshal: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("write anchor: %v", err)
	}
}

func TestLoadEpochValid(t *testing.T) {
	for _, wv := range []int{1, 2} {
		path := filepath.Join(t.TempDir(), "epoch.json")
		writeEpochFile(t, path, testEpoch(wv))
		got, err := LoadEpoch(path, testNow)
		if err != nil {
			t.Fatalf("writerVersion=%d LoadEpoch: %v", wv, err)
		}
		if got.WriterVersion != wv || got.State != EpochStateActive {
			t.Fatalf("unexpected epoch: %+v", got)
		}
	}
}

func TestLoadEpochDoesNotCreateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "epoch.json")
	if _, err := LoadEpoch(path, testNow); !errors.Is(err, ErrEpochMissing) {
		t.Fatalf("want ErrEpochMissing, got %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadEpoch 不得创建文件")
	}
}

func TestLoadEpochRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Epoch)
		raw    string
		want   error
	}{
		{name: "未知字段", raw: "{\"schemaVersion\":1,\"unknown\":true}", want: ErrEpochInvalid},
		{name: "空文件", raw: "", want: ErrEpochInvalid},
		{name: "非法JSON", raw: "{", want: ErrEpochInvalid},
		{name: "scheamVersion=2", mutate: func(e *Epoch) { e.SchemaVersion = 2 }, want: ErrEpochInvalid},
		{name: "writerVersion=3", mutate: func(e *Epoch) { e.WriterVersion = 3 }, want: ErrEpochInvalid},
		{name: "wv1带v2EffectiveAt", mutate: func(e *Epoch) { e.V2EffectiveAt = "2026-01-02T00:00:00Z" }, want: ErrEpochInvalid},
		{name: "wv2缺v2EffectiveAt", mutate: func(e *Epoch) { e.WriterVersion = 2 }, want: ErrEpochInvalid},
		{name: "v2EffectiveAt非整秒", mutate: func(e *Epoch) { e.WriterVersion = 2; e.V2EffectiveAt = "2026-01-02T00:00:00.500Z" }, want: ErrEpochInvalid},
		{name: "v2EffectiveAt非UTC", mutate: func(e *Epoch) { e.WriterVersion = 2; e.V2EffectiveAt = "2026-01-02T00:00:00+08:00" }, want: ErrEpochInvalid},
		{name: "revision=0", mutate: func(e *Epoch) { e.Revision = 0 }, want: ErrEpochInvalid},
		{name: "未知state", mutate: func(e *Epoch) { e.State = "RUNNING" }, want: ErrEpochInvalid},
		{name: "ACTIVE缺export", mutate: func(e *Epoch) { e.Export = nil }, want: ErrEpochInvalid},
		{name: "operationId非uuid", mutate: func(e *Epoch) { e.Init.OperationID = "not-a-uuid" }, want: ErrEpochInvalid},
		{name: "operator为空", mutate: func(e *Epoch) { e.Init.Operator = "" }, want: ErrEpochInvalid},
		{name: "initialFloor非0", mutate: func(e *Epoch) { e.Init.InitialFloor = 1 }, want: ErrEpochInvalid},
		{name: "checksum不匹配", mutate: func(e *Epoch) { e.Reason = "tampered" }, want: ErrEpochInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "epoch.json")
			if tc.raw != "" || tc.mutate == nil {
				if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
					t.Fatalf("write: %v", err)
				}
			} else {
				e := testEpoch(1)
				tc.mutate(e)
				// 篡改后仍用原始 checksum：模拟文件被改动或字段非法。
				sum, _ := e.ChecksumOf()
				if tc.name != "checksum不匹配" {
					e.Checksum = sum
				} else {
					e.Checksum = strings.Repeat("B", 64)
				}
				data, err := canonicalJSON(*e)
				if err != nil {
					t.Fatalf("marshal: %v", err)
				}
				if err := os.WriteFile(path, data, 0o600); err != nil {
					t.Fatalf("write: %v", err)
				}
			}
			if _, err := LoadEpoch(path, testNow); !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}

func TestLoadEpochRejectsDirectory(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadEpoch(dir, testNow); !errors.Is(err, ErrEpochInvalid) {
		t.Fatalf("want ErrEpochInvalid, got %v", err)
	}
}

func TestEpochRequireServiceable(t *testing.T) {
	e := testEpoch(1)
	if err := e.RequireServiceable(); err != nil {
		t.Fatalf("ACTIVE 应放行: %v", err)
	}
	for _, st := range []string{
		EpochStateUninitialized, EpochStateInitAuthorized, EpochStateInitializing,
		EpochStateLocalCommitted, EpochStateExportPending, EpochStateExportVerified,
		EpochStateRecoveryRequired,
	} {
		x := testEpoch(1)
		x.State = st
		if err := x.RequireServiceable(); !errors.Is(err, ErrEpochState) {
			t.Fatalf("state=%s want ErrEpochState, got %v", st, err)
		}
	}
}

func TestCheckEpochEnvOverride(t *testing.T) {
	if err := CheckEpochEnvOverride(); err != nil {
		t.Logf("环境已存在 epoch 覆盖变量: %v", err)
	}
	t.Setenv("AIH_AI_EPOCH_STATE", "ACTIVE")
	if err := CheckEpochEnvOverride(); !errors.Is(err, ErrEpochEnvOverride) {
		t.Fatalf("want ErrEpochEnvOverride, got %v", err)
	}
}

func TestProductionEpochPathIsFixed(t *testing.T) {
	if ProductionEpochPath != "/app/budget/epoch.json" {
		t.Fatalf("epoch 路径被改动: %s", ProductionEpochPath)
	}
	if DefaultUserDailyLimit != 10 || DefaultSystemDailyLimit != 200 || DefaultLifetimeLimit != 200 {
		t.Fatalf("冻结额度被改动: %d/%d/%d", DefaultUserDailyLimit, DefaultSystemDailyLimit, DefaultLifetimeLimit)
	}
}
