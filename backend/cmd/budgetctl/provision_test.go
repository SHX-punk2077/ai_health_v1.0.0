package main

// P2-10-H4 H4-D：卷预置与空卷/未知文件保护的自动化测试。

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ai_health/internal/ai/callcounter"
)

func makeVolumes(t *testing.T) (epochDir, dataDir string) {
	t.Helper()
	root := t.TempDir()
	epochDir = filepath.Join(root, "epoch")
	dataDir = filepath.Join(root, "data")
	if err := os.MkdirAll(epochDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return epochDir, dataDir
}

func TestProvisionSucceedsOnEmptyVolumes(t *testing.T) {
	epochDir, dataDir := makeVolumes(t)
	out, err := runCLI(t, "provision", "--epoch-dir", epochDir, "--data-dir", dataDir)
	if err != nil {
		t.Fatalf("provision: %v (%s)", err, out)
	}
	if !strings.Contains(out, "PROVISION_RESULT=OK") {
		t.Fatalf("provision must report OK: %q", out)
	}
	if runtime.GOOS != "linux" && !strings.Contains(out, "PERM_ENFORCEMENT=SKIPPED_NON_LINUX") {
		t.Fatalf("non-linux must state skipped enforcement: %q", out)
	}
	// 预置不得创建 Epoch、账本或任何数据文件。
	for _, dir := range []string{epochDir, dataDir} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("provision must not create files in %s: %v", dir, entries)
		}
	}
}

func TestProvisionRefusesExistingEpoch(t *testing.T) {
	epochDir, dataDir := makeVolumes(t)
	if err := os.WriteFile(filepath.Join(epochDir, epochFileName), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runCLI(t, "provision", "--epoch-dir", epochDir, "--data-dir", dataDir)
	if err == nil || !strings.Contains(err.Error(), "拒绝预置或覆盖已有 Epoch") {
		t.Fatalf("provision must refuse existing epoch: %v", err)
	}
}

func TestProvisionRefusesUnknownEpochFile(t *testing.T) {
	epochDir, dataDir := makeVolumes(t)
	if err := os.WriteFile(filepath.Join(epochDir, "unknown.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runCLI(t, "provision", "--epoch-dir", epochDir, "--data-dir", dataDir)
	if err == nil || !strings.Contains(err.Error(), "未知文件") {
		t.Fatalf("provision must refuse unknown epoch content: %v", err)
	}
}

func TestProvisionRefusesNonEmptyDataVolume(t *testing.T) {
	epochDir, dataDir := makeVolumes(t)
	if err := os.WriteFile(filepath.Join(dataDir, ledgerFileName), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runCLI(t, "provision", "--epoch-dir", epochDir, "--data-dir", dataDir)
	if err == nil || !strings.Contains(err.Error(), "非空") {
		t.Fatalf("provision must refuse non-empty data volume: %v", err)
	}
}

func TestProvisionExportVolumeCreatesProtectedSubdirs(t *testing.T) {
	epochDir, dataDir := makeVolumes(t)
	exportDir := filepath.Join(t.TempDir(), "export")
	if err := os.MkdirAll(exportDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "provision", "--epoch-dir", epochDir, "--data-dir", dataDir, "--export-dir", exportDir); err != nil {
		t.Fatalf("provision with export dir: %v", err)
	}
	for _, sub := range []string{"packages", "anchors"} {
		info, err := os.Stat(filepath.Join(exportDir, sub))
		if err != nil || !info.IsDir() {
			t.Fatalf("export subdir %s missing: %v", sub, err)
		}
	}
	// 再次预置必须是幂等的（已存在的受控子目录）。
	if _, err := runCLI(t, "provision", "--epoch-dir", epochDir, "--data-dir", dataDir, "--export-dir", exportDir); err != nil {
		t.Fatalf("second provision must be idempotent: %v", err)
	}
	// 未知内容必须停止。
	if err := os.WriteFile(filepath.Join(exportDir, "evil.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "provision", "--epoch-dir", epochDir, "--data-dir", dataDir, "--export-dir", exportDir); err == nil {
		t.Fatal("provision must refuse unknown export content")
	}
}

func TestProvisionRejectsInvalidOwnerSpec(t *testing.T) {
	epochDir, dataDir := makeVolumes(t)
	if _, err := runCLI(t, "provision", "--epoch-dir", epochDir, "--data-dir", dataDir, "--data-owner", "oops"); err == nil {
		t.Fatal("provision must reject invalid owner spec")
	}
}

func TestInitRefusesUnknownDataDirContent(t *testing.T) {
	root := t.TempDir()
	epochPath := filepath.Join(root, "budget", "epoch.json")
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "unknown.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "init", "--epoch", epochPath, "--data-dir", dataDir, "--operator", "tester"); err == nil {
		t.Fatal("init must refuse unknown data dir content")
	}
}

func TestInitRefusesUnknownEpochDirContent(t *testing.T) {
	root := t.TempDir()
	epochDir := filepath.Join(root, "budget")
	epochPath := filepath.Join(epochDir, "epoch.json")
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(epochDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(epochDir, "unknown.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "init", "--epoch", epochPath, "--data-dir", dataDir, "--operator", "tester"); err == nil {
		t.Fatal("init must refuse unknown epoch dir content")
	}
}

func TestInitRecoversFromInterruptedEpochInstall(t *testing.T) {
	prevSync := syncDirFunc
	syncDirFunc = func(string) error { return nil }
	t.Cleanup(func() { syncDirFunc = prevSync })

	root := t.TempDir()
	epochPath := filepath.Join(root, "budget", "epoch.json")
	dataDir := filepath.Join(root, "data")
	prevRename := renameFunc
	renameFunc = func(oldpath, newpath string) error {
		if filepath.Clean(newpath) == filepath.Clean(epochPath) {
			return errors.New("injected epoch install failure")
		}
		return os.Rename(oldpath, newpath)
	}
	if _, err := runCLI(t, "init", "--epoch", epochPath, "--data-dir", dataDir, "--operator", "tester"); err == nil {
		t.Fatal("first init must fail under injected epoch install failure")
	}
	renameFunc = prevRename
	if _, err := os.Stat(epochPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("epoch must not be installed on failure: %v", err)
	}
	anchorPath := callcounter.AnchorPath(filepath.Join(dataDir, ledgerFileName))
	if _, err := os.Stat(anchorPath); err != nil {
		t.Fatalf("zero-state anchor expected from interrupted init: %v", err)
	}
	out, err := runCLI(t, "init", "--epoch", epochPath, "--data-dir", dataDir, "--operator", "tester")
	if err != nil {
		t.Fatalf("recovery init must succeed: %v (%s)", err, out)
	}
	e, err := callcounter.LoadEpoch(epochPath, time.Now())
	if err != nil {
		t.Fatalf("load epoch after recovery: %v", err)
	}
	a, err := callcounter.LoadAnchor(anchorPath)
	if err != nil {
		t.Fatalf("load anchor after recovery: %v", err)
	}
	if a.EpochID != e.EpochID || a.MaxSeq != 0 || a.TotalUsed != 0 {
		t.Fatalf("recovered anchor must match new zero-state epoch: anchor=%+v epoch=%s", a, e.EpochID)
	}
}
