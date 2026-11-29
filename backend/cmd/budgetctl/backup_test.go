package main

// P2-10-H4 E5：备份/恢复校验自动化测试（不执行真实恢复、不覆盖真实卷）。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotVerifyBackupRoundTrip(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	snapPath := filepath.Join(t.TempDir(), "snap.json")
	out, err := runCLI(t, "snapshot", "--epoch", epochPath, "--data-dir", dataDir, "--out", snapPath)
	if err != nil {
		t.Fatalf("snapshot: %v (%s)", err, out)
	}
	if !strings.Contains(out, "SNAPSHOT_RESULT=OK") {
		t.Fatalf("snapshot must report OK: %q", out)
	}
	out, err = runCLI(t, "verify-backup", "--snapshot", snapPath, "--epoch", epochPath, "--data-dir", dataDir)
	if err != nil {
		t.Fatalf("verify-backup: %v (%s)", err, out)
	}
	if !strings.Contains(out, "VERIFY_BACKUP_RESULT=PASS") {
		t.Fatalf("verify-backup must PASS: %q", out)
	}
}

func TestSnapshotRefusesUnknownDataFile(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	if err := os.WriteFile(filepath.Join(dataDir, "unknown.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "snapshot", "--epoch", epochPath, "--data-dir", dataDir,
		"--out", filepath.Join(t.TempDir(), "snap.json")); err == nil {
		t.Fatal("snapshot must refuse unknown data file")
	}
}

func TestSnapshotRefusesInconsistentState(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	// 伪造校验和错误的水位文件：VerifyBudget 必须 fail-closed，快照拒绝生成。
	if err := os.WriteFile(filepath.Join(dataDir, ledgerFileName+".watermark"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "snapshot", "--epoch", epochPath, "--data-dir", dataDir,
		"--out", filepath.Join(t.TempDir(), "snap.json")); err == nil {
		t.Fatal("snapshot must refuse inconsistent watermark")
	}
}

func TestSnapshotRefusesExistingOutputPath(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	outPath := filepath.Join(t.TempDir(), "snap.json")
	if err := os.WriteFile(outPath, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "snapshot", "--epoch", epochPath, "--data-dir", dataDir, "--out", outPath); err == nil {
		t.Fatal("snapshot must refuse to overwrite existing snapshot file")
	}
	data, err := os.ReadFile(outPath)
	if err != nil || string(data) != "existing" {
		t.Fatalf("existing snapshot must stay untouched: %v %q", err, string(data))
	}
}

func TestVerifyBackupRejectsExpectedIdentityMismatch(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	snapPath := filepath.Join(t.TempDir(), "snap.json")
	if _, err := runCLI(t, "snapshot", "--epoch", epochPath, "--data-dir", dataDir, "--out", snapPath); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if _, err := runCLI(t, "verify-backup", "--snapshot", snapPath, "--epoch", epochPath, "--data-dir", dataDir,
		"--expect-epoch-id", "00000000-0000-4000-8000-000000000000"); err == nil {
		t.Fatal("verify-backup must reject epochId mismatch before restore")
	}
	if _, err := runCLI(t, "verify-backup", "--snapshot", snapPath, "--epoch", epochPath, "--data-dir", dataDir,
		"--expect-revision", "99"); err == nil {
		t.Fatal("verify-backup must reject revision mismatch before restore")
	}
}

func TestVerifyBackupDetectsDataDirDrift(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	snapPath := filepath.Join(t.TempDir(), "snap.json")
	if _, err := runCLI(t, "snapshot", "--epoch", epochPath, "--data-dir", dataDir, "--out", snapPath); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	// 恢复后出现未知文件 -> 不能被误报为 PASS。
	if err := os.WriteFile(filepath.Join(dataDir, "extra.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "verify-backup", "--snapshot", snapPath, "--epoch", epochPath, "--data-dir", dataDir); err == nil {
		t.Fatal("verify-backup must fail when data dir drifts")
	}
}

func TestCompareInventoryDetectsMissingAndExtra(t *testing.T) {
	want := []snapshotFileFact{{Name: "a", Present: true, Size: 1, SHA256: "AA"}}
	gotMissing := []snapshotFileFact{}
	if out := compareInventory(want, gotMissing, false, false); len(out) == 0 || !strings.Contains(out[0], "缺少") {
		t.Fatalf("missing file must be reported: %v", out)
	}
	gotExtra := []snapshotFileFact{{Name: "a", Present: true, Size: 1, SHA256: "AA"}, {Name: "b", Present: true, Size: 2, SHA256: "BB"}}
	if out := compareInventory(want, gotExtra, false, false); len(out) == 0 || !strings.Contains(out[0], "未记录") {
		t.Fatalf("extra file must be reported: %v", out)
	}
	gotDrift := []snapshotFileFact{{Name: "a", Present: true, Size: 1, SHA256: "CC"}}
	if out := compareInventory(want, gotDrift, false, false); len(out) == 0 || !strings.Contains(out[0], "SHA-256") {
		t.Fatalf("hash drift must be reported: %v", out)
	}
}

func TestCompareFileFactDetectsPermissionDrift(t *testing.T) {
	want := snapshotFileFact{Name: "x", Present: true, Mode: "0600", Size: 1, SHA256: "AA", UID: 10001, GID: 10001}
	got := snapshotFileFact{Name: "x", Present: true, Mode: "0644", Size: 1, SHA256: "AA", UID: 10001, GID: 10001}
	out := compareFileFact("x", want, got, true, true)
	if len(out) != 1 || !strings.Contains(out[0], "权限") {
		t.Fatalf("permission drift must be reported: %v", out)
	}
	got.Mode = "0600"
	got.UID = 0
	out = compareFileFact("x", want, got, true, true)
	if len(out) != 1 || !strings.Contains(out[0], "属主") {
		t.Fatalf("owner drift must be reported: %v", out)
	}
}

func TestSnapshotActiveChainThenTamperedLogFailsVerify(t *testing.T) {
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
		t.Fatalf("move package: %v", err)
	}
	snapPath := filepath.Join(t.TempDir(), "snap.json")
	out, err := runCLI(t, "snapshot", "--epoch", epochPath, "--data-dir", dataDir,
		"--anchor-dir", anchorDir, "--out", snapPath)
	if err != nil {
		t.Fatalf("snapshot: %v (%s)", err, out)
	}
	if !strings.Contains(out, "SNAPSHOT_CHAIN=ACTIVE_ANCHORED") {
		t.Fatalf("snapshot must record ACTIVE chain: %q", out)
	}
	out, err = runCLI(t, "verify-backup", "--snapshot", snapPath, "--epoch", epochPath, "--data-dir", dataDir,
		"--anchor-dir", anchorDir, "--package-root", packageRoot)
	if err != nil {
		t.Fatalf("verify-backup after restore simulation: %v (%s)", err, out)
	}
	if !strings.Contains(out, "VERIFY_BACKUP_RESULT=PASS") {
		t.Fatalf("verify-backup must PASS: %q", out)
	}
	// 篡改 anchors.jsonl（截断）后，复核必须失败。
	path := filepath.Join(anchorDir, anchorLogName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.TrimSuffix(string(raw), "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "verify-backup", "--snapshot", snapPath, "--epoch", epochPath, "--data-dir", dataDir,
		"--anchor-dir", anchorDir, "--package-root", packageRoot); err == nil {
		t.Fatal("verify-backup must fail when anchor log is tampered")
	}
}
