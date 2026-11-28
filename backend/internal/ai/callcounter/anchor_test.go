package callcounter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testSnapshot() *snapshotState {
	return &snapshotState{
		used:             2,
		maxSeq:           5,
		lastDay:          "2026-11-20",
		lastTS:           "2026-11-20T02:00:00Z",
		dayCounts:        map[string]int{"2026-11-20": 2},
		systemDaily:      2,
		userDaily:        map[uint64]int{1: 2},
		maxFormatVersion: 2,
	}
}

func TestLoadAnchorValid(t *testing.T) {
	e := testEpoch(1)
	path := filepath.Join(t.TempDir(), "ledger.anchor.json")
	writeAnchorFile(t, path, e, 5, 2, "2026-11-20", 2, "2026-11-20T02:00:00Z")
	a, err := LoadAnchor(path)
	if err != nil {
		t.Fatalf("LoadAnchor: %v", err)
	}
	if a.TotalUsed != 2 || a.MaxSeq != 5 || a.Rev != e.Revision {
		t.Fatalf("unexpected anchor: %+v", a)
	}
	if err := a.VerifyAgainst(e, testSnapshot()); err != nil {
		t.Fatalf("VerifyAgainst: %v", err)
	}
}

func TestLoadAnchorMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nope.anchor.json")
	if _, err := LoadAnchor(path); !errors.Is(err, ErrAnchorMissing) {
		t.Fatalf("want ErrAnchorMissing, got %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadAnchor 不得创建文件")
	}
}

func TestAnchorRejectsCorrupt(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Anchor)
	}{
		{"schemaVersion", func(a *Anchor) { a.SchemaVersion = 2 }},
		{"epochId", func(a *Anchor) { a.EpochID = "bad" }},
		{"rev=0", func(a *Anchor) { a.Rev = 0 }},
		{"day格式", func(a *Anchor) { a.Day = "2026/11/20" }},
		{"lastTs格式", func(a *Anchor) { a.LastTS = "yesterday" }},
		{"checksum", func(a *Anchor) { a.Checksum = strings.Repeat("C", 64) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := testEpoch(1)
			a := buildAnchor(e, 5, 2, "2026-11-20", 2, "2026-11-20T02:00:00Z")
			sum, _ := a.ChecksumOf()
			a.Checksum = sum
			tc.mutate(a)
			data, err := canonicalJSON(*a)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			path := filepath.Join(t.TempDir(), "a.anchor.json")
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatalf("write: %v", err)
			}
			if _, err := LoadAnchor(path); !errors.Is(err, ErrAnchorInvalid) {
				t.Fatalf("want ErrAnchorInvalid, got %v", err)
			}
		})
	}
}

func TestAnchorVerifyAgainstMismatch(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Anchor, *Epoch, *snapshotState)
	}{
		{"epochId", func(a *Anchor, _ *Epoch, _ *snapshotState) { a.EpochID = "11111111-1111-4111-8111-111111111111" }},
		{"rev", func(a *Anchor, _ *Epoch, _ *snapshotState) { a.Rev = 99 }},
		{"maxSeq", func(a *Anchor, _ *Epoch, _ *snapshotState) { a.MaxSeq = 6 }},
		{"totalUsed", func(a *Anchor, _ *Epoch, _ *snapshotState) { a.TotalUsed = 3 }},
		{"day", func(a *Anchor, _ *Epoch, _ *snapshotState) { a.Day = "2026-11-19" }},
		{"dayUsed", func(a *Anchor, _ *Epoch, _ *snapshotState) { a.DayUsed = 1 }},
		{"lastTs", func(a *Anchor, _ *Epoch, _ *snapshotState) { a.LastTS = "2026-11-20T03:00:00Z" }},
		{"floor高于totalUsed", func(_ *Anchor, ep *Epoch, _ *snapshotState) { ep.Floor = 3 }},
		{"nil epoch", func(_ *Anchor, ep *Epoch, _ *snapshotState) { ep.EpochID = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ep := testEpoch(1)
			a := buildAnchor(ep, 5, 2, "2026-11-20", 2, "2026-11-20T02:00:00Z")
			s := testSnapshot()
			if tc.name == "nil epoch" {
				if err := a.VerifyAgainst(nil, s); !errors.Is(err, ErrAnchorInvalid) {
					t.Fatalf("want ErrAnchorInvalid, got %v", err)
				}
				return
			}
			tc.mutate(a, ep, s)
			if err := a.VerifyAgainst(ep, s); !errors.Is(err, ErrAnchorInvalid) {
				t.Fatalf("want ErrAnchorInvalid, got %v", err)
			}
		})
	}
}

func TestBuildAnchorUsesFrozenFields(t *testing.T) {
	e := testEpoch(2)
	a := buildAnchor(e, 7, 4, "2026-11-20", 3, "2026-11-20T04:00:00Z")
	if a.SchemaVersion != AnchorSchemaVersion || a.EpochID != e.EpochID || a.Rev != e.Revision {
		t.Fatalf("anchor 头部字段不符: %+v", a)
	}
	if a.MaxSeq != 7 || a.TotalUsed != 4 || a.Day != "2026-11-20" || a.DayUsed != 3 {
		t.Fatalf("anchor 统计字段不符: %+v", a)
	}
}
