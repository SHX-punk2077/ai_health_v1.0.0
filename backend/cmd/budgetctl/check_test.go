package main

// P2-10-H4 E3/E4：候选验证退出码与安装后未确认恢复语义测试。

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai_health/internal/ai/callcounter"
)

func TestExitCodeMapping(t *testing.T) {
	if got := exitCodeOf(nil); got != 0 {
		t.Fatalf("nil error exit code = %d, want 0", got)
	}
	if got := exitCodeOf(errors.New("boom")); got != 1 {
		t.Fatalf("plain error exit code = %d, want 1", got)
	}
	candidate := &ExitCodeError{Code: exitCodeCandidateOnly, Err: errors.New("candidate")}
	if got := exitCodeOf(candidate); got != exitCodeCandidateOnly {
		t.Fatalf("candidate exit code = %d, want %d", got, exitCodeCandidateOnly)
	}
	wrapped := errors.Join(errors.New("outer"), candidate)
	if got := exitCodeOf(wrapped); got != exitCodeCandidateOnly {
		t.Fatalf("wrapped candidate exit code = %d, want %d", got, exitCodeCandidateOnly)
	}
}

func TestFormalVerifyEmitsPassResult(t *testing.T) {
	_, _, anchorDir, pkgDir := exportWithAnchor(t)
	out, err := runCLI(t, "verify", "--package", pkgDir, "--anchor-dir", anchorDir)
	if err != nil {
		t.Fatalf("formal verify: %v", err)
	}
	if !strings.Contains(out, "verify ok") || !strings.Contains(out, "VERIFY_RESULT=PASS") {
		t.Fatalf("formal verify must emit machine PASS: %q", out)
	}
}

func TestCandidateVerifyOfTamperedPackageIsPlainFailure(t *testing.T) {
	_, _, _, pkgDir := exportWithAnchor(t)
	path := filepath.Join(pkgDir, manifestFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] ^= 0x01
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = runCLI(t, "verify", "--package", pkgDir, "--candidate-only")
	if err == nil {
		t.Fatal("tampered package must fail candidate verification")
	}
	if got := exitCodeOf(err); got != 1 {
		t.Fatalf("tampered candidate exit code = %d, want 1 (not the candidate-only success code)", got)
	}
}

func TestAdvanceNeverAcceptsCandidateOnlyMaterial(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	pkgDir := filepath.Join(t.TempDir(), "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", pkgDir); err != nil {
		t.Fatalf("export without anchor: %v", err)
	}
	if out, err := runCLI(t, "verify", "--package", pkgDir, "--candidate-only"); exitCodeOf(err) != exitCodeCandidateOnly {
		t.Fatalf("candidate verify must use exit code 2: out=%q err=%v", out, err)
	}
	emptyAnchorDir := filepath.Join(t.TempDir(), "anchors-empty")
	if err := os.MkdirAll(emptyAnchorDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", pkgDir,
		"--anchor-dir", emptyAnchorDir, "--to", "active", "--confirm"); err == nil {
		t.Fatal("advance must reject material lacking a verified external anchor")
	}
	e, err := callcounter.LoadEpoch(epochPath, time.Now())
	if err != nil || e.State != callcounter.EpochStateLocalCommitted {
		t.Fatalf("epoch must stay LOCAL_COMMITTED: %v %v", e, err)
	}
}

func TestCheckReportsSelfConsistentAndDurabilityUnknown(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	out, err := runCLI(t, "check", "--epoch", epochPath, "--data-dir", dataDir)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	for _, want := range []string{"CHECK_RESULT=SELF_CONSISTENT", "DURABILITY=UNKNOWN", "state=LOCAL_COMMITTED"} {
		if !strings.Contains(out, want) {
			t.Fatalf("check output missing %q: %q", want, out)
		}
	}
}

func TestCheckDetectsInconsistentDataDir(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	if err := os.Remove(callcounter.AnchorPath(filepath.Join(dataDir, ledgerFileName))); err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, "check", "--epoch", epochPath, "--data-dir", dataDir)
	if err == nil {
		t.Fatal("check must fail when anchor is missing")
	}
	if !strings.Contains(out, "CHECK_RESULT=INCONSISTENT") {
		t.Fatalf("check must report INCONSISTENT: %q", out)
	}
}

func TestCheckRequireActiveRejectsLocalCommitted(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	out, err := runCLI(t, "check", "--epoch", epochPath, "--data-dir", dataDir,
		"--anchor-dir", anchorDir, "--package-root", t.TempDir(), "--require-active")
	if err == nil {
		t.Fatal("check --require-active must reject non-ACTIVE epoch")
	}
	if !strings.Contains(out, "CHECK_RESULT=NOT_READY") {
		t.Fatalf("check must report NOT_READY: %q", out)
	}
}

func TestCheckRequireActiveAfterAdvance(t *testing.T) {
	epochPath, dataDir, anchorDir, pkgDir := exportWithAnchor(t)
	if _, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", pkgDir,
		"--anchor-dir", anchorDir, "--to", "active", "--confirm"); err != nil {
		t.Fatalf("advance: %v", err)
	}
	m := readManifest(t, pkgDir)
	packageRoot := filepath.Join(t.TempDir(), "packages")
	if err := os.MkdirAll(packageRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(pkgDir, filepath.Join(packageRoot, m.PackageID)); err != nil {
		t.Fatalf("move package under package-root: %v", err)
	}
	out, err := runCLI(t, "check", "--epoch", epochPath, "--data-dir", dataDir,
		"--anchor-dir", anchorDir, "--package-root", packageRoot, "--require-active")
	if err != nil {
		t.Fatalf("check --require-active: %v (%s)", err, out)
	}
	for _, want := range []string{"CHECK_RESULT=READY_FOR_API", "EXPORT_CHAIN=VERIFIED", "DURABILITY=UNKNOWN"} {
		if !strings.Contains(out, want) {
			t.Fatalf("check output missing %q: %q", want, out)
		}
	}
}

func TestCheckAfterUnconfirmedInstallReportsSelfConsistentOnly(t *testing.T) {
	epochPath, dataDir, anchorDir, pkgDir := exportWithAnchor(t)
	prevSync := syncDirFunc
	epochDir := filepath.Dir(epochPath)
	syncDirFunc = func(dir string) error {
		if filepath.Clean(dir) == filepath.Clean(epochDir) {
			return errors.New("injected dir sync failure")
		}
		return nil
	}
	_, advErr := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", pkgDir,
		"--anchor-dir", anchorDir, "--to", "active", "--confirm")
	syncDirFunc = prevSync
	if advErr == nil {
		t.Fatal("advance must not report success when epoch parent dir fsync fails")
	}
	if !strings.Contains(advErr.Error(), "持久化未确认") {
		t.Fatalf("advance error must state unconfirmed durability: %v", advErr)
	}
	// 文件已在 rename 后存在：只读 check 必须能判断“当前自洽”，但不得声称历史持久化成功。
	out, err := runCLI(t, "check", "--epoch", epochPath, "--data-dir", dataDir)
	if err != nil {
		t.Fatalf("check after unconfirmed install: %v (%s)", err, out)
	}
	for _, want := range []string{"CHECK_RESULT=SELF_CONSISTENT", "state=ACTIVE", "DURABILITY=UNKNOWN"} {
		if !strings.Contains(out, want) {
			t.Fatalf("check output missing %q: %q", want, out)
		}
	}
	// 不得自动覆盖/重建 ACTIVE epoch。
	if _, err := runCLI(t, "advance", "--epoch", epochPath, "--data-dir", dataDir, "--package", pkgDir,
		"--anchor-dir", anchorDir, "--to", "active", "--confirm"); err == nil {
		t.Fatal("second advance must be rejected (already ACTIVE)")
	}
}
