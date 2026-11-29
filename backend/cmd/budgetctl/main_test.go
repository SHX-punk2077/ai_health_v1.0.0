package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ai_health/internal/ai/callcounter"
)

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	err := run(args, &buf)
	return buf.String(), err
}

func setupInit(t *testing.T) (epochPath, dataDir, anchorDir string) {
	t.Helper()
	// 测试统一注入“目录同步成功”，避免 Windows 平台差异影响业务断言；
	// 目录同步失败场景由专门用例单独覆盖注入缝。
	prevSyncDir := syncDirFunc
	syncDirFunc = func(string) error { return nil }
	t.Cleanup(func() { syncDirFunc = prevSyncDir })
	root := t.TempDir()
	epochPath = filepath.Join(root, "budget", "epoch.json")
	dataDir = filepath.Join(root, "data")
	anchorDir = filepath.Join(root, "anchors")
	if _, err := runCLI(t, "init", "--epoch", epochPath, "--data-dir", dataDir, "--operator", "tester"); err != nil {
		t.Fatalf("init: %v", err)
	}
	return epochPath, dataDir, anchorDir
}

func TestInitCreatesLocalCommittedAndAnchor(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	e, err := callcounter.LoadEpoch(epochPath, time.Now())
	if err != nil {
		t.Fatalf("load epoch: %v", err)
	}
	if e.State != callcounter.EpochStateLocalCommitted || e.Revision != 1 || e.Init == nil {
		t.Fatalf("unexpected epoch: state=%s revision=%d init=%v", e.State, e.Revision, e.Init)
	}
	if _, err := os.Stat(callcounter.AnchorPath(filepath.Join(dataDir, ledgerFileName))); err != nil {
		t.Fatalf("anchor missing: %v", err)
	}
}

func TestInitRefusesOverwrite(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	if _, err := runCLI(t, "init", "--epoch", epochPath, "--data-dir", dataDir, "--operator", "tester"); err == nil {
		t.Fatal("init must refuse existing epoch")
	}
}

func TestExportThenVerifySucceeds(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", out, "--anchor-dir", anchorDir, "--operator", "tester"); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, _, err := verifyPackage(out, anchorDir); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, manifestFileName)); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}
}

func TestVerifyDetectsTamperedManifest(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", out, "--anchor-dir", anchorDir); err != nil {
		t.Fatalf("export: %v", err)
	}
	p := filepath.Join(out, manifestFileName)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] = raw[0] ^ 0x01
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verifyPackage(out, anchorDir); err == nil {
		t.Fatal("tampered manifest must fail verification")
	}
}

func TestVerifyDetectsTamperedFile(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", out, "--anchor-dir", anchorDir); err != nil {
		t.Fatalf("export: %v", err)
	}
	anchorFile := filepath.Join(out, ledgerFileName+".anchor.json")
	raw, err := os.ReadFile(anchorFile)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] = raw[0] ^ 0x01
	if err := os.WriteFile(anchorFile, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := verifyPackage(out, anchorDir); err == nil {
		t.Fatal("tampered anchor must fail verification")
	}
}

func TestVerifyDetectsMissingExternalAnchor(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", out); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, _, err := verifyPackage(out, anchorDir); err == nil {
		t.Fatal("missing external anchor must fail verification")
	}
}

func TestAdvanceRequiresConfirm(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", out); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", out, "--to", "active"); err == nil {
		t.Fatal("advance without --confirm must fail")
	}
}

func TestAdvanceInstallsByteIdenticalActiveEpoch(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", out, "--anchor-dir", anchorDir, "--operator", "tester"); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", out, "--anchor-dir", anchorDir, "--to", "active", "--confirm"); err != nil {
		t.Fatalf("advance: %v", err)
	}
	installed, err := os.ReadFile(epochPath)
	if err != nil {
		t.Fatal(err)
	}
	packaged, err := os.ReadFile(filepath.Join(out, epochFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(installed, packaged) {
		t.Fatal("installed epoch must be byte-identical to package epoch")
	}
	e, err := callcounter.LoadEpoch(epochPath, time.Now())
	if err != nil {
		t.Fatalf("load installed: %v", err)
	}
	if e.State != callcounter.EpochStateActive || e.Export == nil {
		t.Fatalf("expected ACTIVE with export, got %s", e.State)
	}
	// 已 ACTIVE 后不允许再次导出/推进。
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", filepath.Join(t.TempDir(), "pkg2")); err == nil {
		t.Fatal("export must refuse ACTIVE epoch")
	}
	if _, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", out, "--to", "active", "--confirm"); err == nil {
		t.Fatal("advance must refuse non LOCAL_COMMITTED epoch")
	}
}

func TestAdvanceRejectsIdentityMismatch(t *testing.T) {
	epochA, dataA, _ := setupInit(t)
	epochB, dataB, anchorB := setupInit(t)
	outB := filepath.Join(t.TempDir(), "pkgB")
	if _, err := runCLI(t, "export", "--epoch", epochB, "--data-dir", dataB, "--out", outB, "--anchor-dir", anchorB); err != nil {
		t.Fatalf("export B: %v", err)
	}
	if _, err := runCLI(t, "advance", "--epoch", epochA, "--data-dir", dataA, "--package", outB, "--anchor-dir", anchorB, "--to", "active", "--confirm"); err == nil {
		t.Fatal("advance must reject package of a different epoch identity")
	}
}

func TestVerifyIsReadOnly(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	out := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", out, "--anchor-dir", anchorDir); err != nil {
		t.Fatalf("export: %v", err)
	}
	before := snapshotDir(t, out)
	beforeAnchor := snapshotDir(t, anchorDir)
	if _, _, err := verifyPackage(out, anchorDir); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if after := snapshotDir(t, out); !equalSnapshots(before, after) {
		t.Fatal("verify must not modify package files")
	}
	if after := snapshotDir(t, anchorDir); !equalSnapshots(beforeAnchor, after) {
		t.Fatal("verify must not modify external anchors")
	}
}

type fileSnap struct {
	size int64
	mod  time.Time
}

func snapshotDir(t *testing.T, dir string) map[string]fileSnap {
	t.Helper()
	out := map[string]fileSnap{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	for _, ent := range entries {
		info, err := ent.Info()
		if err != nil {
			t.Fatalf("stat %s: %v", ent.Name(), err)
		}
		out[ent.Name()] = fileSnap{size: info.Size(), mod: info.ModTime()}
	}
	return out
}

func equalSnapshots(a, b map[string]fileSnap) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		w, ok := b[k]
		if !ok || v.size != w.size || !v.mod.Equal(w.mod) {
			return false
		}
	}
	return true
}

// ---------- H2-R2 回归测试 ----------

func readManifest(t *testing.T, dir string) Manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, manifestFileName))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return m
}

func exportWithAnchor(t *testing.T) (epochPath, dataDir, anchorDir, pkgDir string) {
	t.Helper()
	epochPath, dataDir, anchorDir = setupInit(t)
	pkgDir = filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", pkgDir, "--anchor-dir", anchorDir, "--operator", "tester"); err != nil {
		t.Fatalf("export: %v", err)
	}
	return
}

func TestAdvanceRequiresAnchorDir(t *testing.T) {
	epochPath, dataDir, _, pkgDir := exportWithAnchor(t)
	if _, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", pkgDir, "--to", "active", "--confirm"); err == nil {
		t.Fatal("advance without --anchor-dir must be rejected")
	} else if !strings.Contains(err.Error(), "anchor-dir") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAdvanceRejectsPackageExportedWithoutAnchor(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	pkgDir := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", pkgDir); err != nil {
		t.Fatalf("export without anchor: %v", err)
	}
	emptyAnchorDir := filepath.Join(t.TempDir(), "anchors-empty")
	if err := os.MkdirAll(emptyAnchorDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", pkgDir, "--anchor-dir", emptyAnchorDir, "--to", "active", "--confirm"); err == nil {
		t.Fatal("advance must reject package whose external anchor is missing")
	}
	if e, err := callcounter.LoadEpoch(epochPath, time.Now()); err != nil || e.State != callcounter.EpochStateLocalCommitted {
		t.Fatalf("epoch must stay LOCAL_COMMITTED on rejection: %v %v", e, err)
	}
}

func TestVerifyRequiresAnchorByDefault(t *testing.T) {
	_, _, _, pkgDir := exportWithAnchor(t)
	if _, err := runCLI(t, "verify", "--package", pkgDir); err == nil {
		t.Fatal("verify without --anchor-dir must be rejected")
	} else if !strings.Contains(err.Error(), "anchor-dir") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifyCandidateOnlyIsMarked(t *testing.T) {
	_, _, _, pkgDir := exportWithAnchor(t)
	out, err := runCLI(t, "verify", "--package", pkgDir, "--candidate-only")
	// H4-E3：候选模式必须使用可区分的机器结果（退出码 2），不得等同正式 PASS。
	if err == nil {
		t.Fatal("candidate-only verify must not return a formal success signal")
	}
	if got := exitCodeOf(err); got != exitCodeCandidateOnly {
		t.Fatalf("candidate-only exit code = %d, want %d (err=%v)", got, exitCodeCandidateOnly, err)
	}
	if !strings.Contains(out, "CANDIDATE_ONLY") {
		t.Fatalf("candidate-only output must be marked: %q", out)
	}
	if !strings.Contains(out, "VERIFY_RESULT=CANDIDATE_ONLY") {
		t.Fatalf("candidate-only must emit machine result line: %q", out)
	}
	if strings.Contains(out, "verify ok") || strings.Contains(out, "VERIFY_RESULT=PASS") {
		t.Fatalf("candidate-only must not claim formal verification: %q", out)
	}
}

func TestVerifyRejectsTamperedAnchorContent(t *testing.T) {
	_, _, anchorDir, pkgDir := exportWithAnchor(t)
	m := readManifest(t, pkgDir)
	path := filepath.Join(anchorDir, m.PackageID+".anchor.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var a ExternalAnchor
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	a.ManifestSHA256 = strings.Repeat("A", 64)
	tampered, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "verify", "--package", pkgDir, "--anchor-dir", anchorDir); err == nil {
		t.Fatal("tampered anchor content must be rejected")
	}
}

func TestVerifyRejectsAnchorIdentityMismatch(t *testing.T) {
	_, _, anchorA, pkgA := exportWithAnchor(t)
	_, _, anchorB, _ := exportWithAnchor(t)
	mA := readManifest(t, pkgA)
	entries, err := os.ReadDir(anchorB)
	if err != nil || len(entries) == 0 {
		t.Fatalf("read anchorB dir: %v", err)
	}
	srcB, err := os.ReadFile(filepath.Join(anchorB, entries[0].Name()))
	if err != nil {
		t.Fatalf("read anchorB file: %v", err)
	}
	target := filepath.Join(anchorA, mA.PackageID+".anchor.json")
	if err := os.WriteFile(target, srcB, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "verify", "--package", pkgA, "--anchor-dir", anchorA); err == nil {
		t.Fatal("anchor of a different epoch identity must be rejected")
	}
}

func TestAdvanceReportsUnconfirmedOnDirSyncFailure(t *testing.T) {
	epochPath, dataDir, anchorDir, pkgDir := exportWithAnchor(t)
	epochDir := filepath.Dir(epochPath)
	prev := syncDirFunc
	syncDirFunc = func(dir string) error {
		if dir == epochDir {
			return errors.New("injected dir sync failure")
		}
		return nil
	}
	t.Cleanup(func() { syncDirFunc = prev })

	out, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", pkgDir, "--anchor-dir", anchorDir, "--to", "active", "--confirm")
	if err == nil {
		t.Fatal("advance must not succeed when parent dir fsync fails")
	}
	if !strings.Contains(err.Error(), "持久化未确认") {
		t.Fatalf("error must state unconfirmed durability: %v", err)
	}
	if strings.Contains(out, "advance ok") {
		t.Fatalf("advance must not print ok on unconfirmed install: %q", out)
	}
	// 文件已 rename，但工具必须明确未确认；不得自动回滚。
	if _, statErr := os.Stat(epochPath); statErr != nil {
		t.Fatalf("installed file expected after rename: %v", statErr)
	}
}

func TestWriteAtomicRenameFailureLeavesOriginal(t *testing.T) {
	epochPath, dataDir, anchorDir, pkgDir := exportWithAnchor(t)
	prev := renameFunc
	renameFunc = func(oldpath, newpath string) error {
		if newpath == epochPath {
			return errors.New("injected rename failure")
		}
		return os.Rename(oldpath, newpath)
	}
	t.Cleanup(func() { renameFunc = prev })

	out, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", pkgDir, "--anchor-dir", anchorDir, "--to", "active", "--confirm")
	if err == nil {
		t.Fatal("advance must fail when rename fails")
	}
	if strings.Contains(out, "advance ok") {
		t.Fatalf("must not report success: %q", out)
	}
	e, err := callcounter.LoadEpoch(epochPath, time.Now())
	if err != nil {
		t.Fatalf("original epoch must remain readable: %v", err)
	}
	if e.State != callcounter.EpochStateLocalCommitted {
		t.Fatalf("original epoch must stay LOCAL_COMMITTED, got %s", e.State)
	}
}

func TestWriteAtomicFileSyncFailure(t *testing.T) {
	prev := syncFileFunc
	syncFileFunc = func(*os.File) error { return errors.New("injected file sync failure") }
	t.Cleanup(func() { syncFileFunc = prev })

	root := t.TempDir()
	epochPath := filepath.Join(root, "budget", "epoch.json")
	dataDir := filepath.Join(root, "data")
	if _, err := runCLI(t, "init", "--epoch", epochPath, "--data-dir", dataDir, "--operator", "tester"); err == nil {
		t.Fatal("init must fail when file fsync fails")
	}
	if _, err := os.Stat(epochPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("epoch must not be installed when fsync fails: %v", err)
	}
}

func TestExportFailsWhenAnchorDirSyncFails(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	prev := syncDirFunc
	syncDirFunc = func(string) error { return errors.New("injected anchor dir sync failure") }
	t.Cleanup(func() { syncDirFunc = prev })

	out := filepath.Join(t.TempDir(), "pkg")
	anchorDir := filepath.Join(t.TempDir(), "anchors")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", out, "--anchor-dir", anchorDir); err == nil {
		t.Fatal("export must fail when anchor directory sync fails")
	}
}

func TestDefaultSyncDirReportsUnsupportedOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-only platform capability check")
	}
	if err := defaultSyncDir(t.TempDir()); !errors.Is(err, errDirSyncUnsupported) {
		t.Fatalf("windows dir sync must report unsupported, got %v", err)
	}
}
