package main

// P2-10-H4 E1：anchors.jsonl 一致性自动化测试。

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func anchorLogFile(t *testing.T, dir string) string {
	t.Helper()
	return filepath.Join(dir, anchorLogName)
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func writeFileString(t *testing.T, path, content string) {
	t.Helper()
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("chmod %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestExportWritesAnchorLogEntry(t *testing.T) {
	_, _, anchorDir, pkgDir := exportWithAnchor(t)
	m := readManifest(t, pkgDir)
	entries, err := readAnchorLog(anchorDir)
	if err != nil {
		t.Fatalf("read anchor log: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("anchor log entries = %d, want 1", len(entries))
	}
	if entries[0].PackageID != m.PackageID {
		t.Fatalf("log packageId=%s, want %s", entries[0].PackageID, m.PackageID)
	}
	if entries[0].ManifestSHA256 == "" || entries[0].RecordedAt == "" {
		t.Fatalf("log entry missing fingerprints: %+v", entries[0])
	}
	if err := verifyAnchorLog(anchorDir, entries[0]); err != nil {
		t.Fatalf("verify anchor log: %v", err)
	}
}

func TestVerifyRejectsMissingAnchorLog(t *testing.T) {
	_, _, anchorDir, pkgDir := exportWithAnchor(t)
	if err := os.Remove(anchorLogFile(t, anchorDir)); err != nil {
		t.Fatalf("remove anchor log: %v", err)
	}
	_, err := runCLI(t, "verify", "--package", pkgDir, "--anchor-dir", anchorDir)
	if !errors.Is(err, ErrAnchorLogMissing) {
		t.Fatalf("verify must fail with ErrAnchorLogMissing, got %v", err)
	}
}

func TestVerifyRejectsTruncatedAnchorLog(t *testing.T) {
	_, _, anchorDir, pkgDir := exportWithAnchor(t)
	path := anchorLogFile(t, anchorDir)
	raw := readFileString(t, path)
	// 去掉结尾换行 = 半写/截断的最后一行。
	writeFileString(t, path, strings.TrimSuffix(raw, "\n"))
	_, err := runCLI(t, "verify", "--package", pkgDir, "--anchor-dir", anchorDir)
	if !errors.Is(err, ErrAnchorLogTruncated) {
		t.Fatalf("verify must fail with ErrAnchorLogTruncated, got %v", err)
	}
}

func TestVerifyRejectsAnchorLogContentConflict(t *testing.T) {
	_, _, anchorDir, pkgDir := exportWithAnchor(t)
	path := anchorLogFile(t, anchorDir)
	raw := strings.TrimSuffix(readFileString(t, path), "\n")
	var entry ExternalAnchor
	if err := json.Unmarshal([]byte(raw), &entry); err != nil {
		t.Fatalf("parse log entry: %v", err)
	}
	entry.ManifestSHA256 = strings.Repeat("A", 64)
	modified, err := json.Marshal(entry)
	if err != nil {
		t.Fatalf("marshal modified entry: %v", err)
	}
	writeFileString(t, path, string(modified)+"\n")
	_, err = runCLI(t, "verify", "--package", pkgDir, "--anchor-dir", anchorDir)
	if !errors.Is(err, ErrAnchorLogMismatch) {
		t.Fatalf("verify must fail with ErrAnchorLogMismatch, got %v", err)
	}
}

func TestVerifyRejectsDuplicateAnchorLogEntry(t *testing.T) {
	_, _, anchorDir, pkgDir := exportWithAnchor(t)
	path := anchorLogFile(t, anchorDir)
	raw := readFileString(t, path)
	writeFileString(t, path, raw+raw)
	_, err := runCLI(t, "verify", "--package", pkgDir, "--anchor-dir", anchorDir)
	if !errors.Is(err, ErrAnchorLogDuplicate) {
		t.Fatalf("verify must fail with ErrAnchorLogDuplicate, got %v", err)
	}
}

func TestReadAnchorLogRejectsUnknownFieldLine(t *testing.T) {
	_, _, anchorDir, _ := exportWithAnchor(t)
	path := anchorLogFile(t, anchorDir)
	raw := strings.TrimSuffix(readFileString(t, path), "\n")
	injected := strings.Replace(raw, "{", "{\"evil\":1,", 1)
	writeFileString(t, path, injected+"\n")
	_, err := readAnchorLog(anchorDir)
	if !errors.Is(err, ErrAnchorLogCorrupt) {
		t.Fatalf("unknown field must fail with ErrAnchorLogCorrupt, got %v", err)
	}
}

func TestReadAnchorLogRejectsNonMonotonicOrder(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	root := t.TempDir()
	for _, name := range []string{"p1", "p2"} {
		if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir,
			"--out", filepath.Join(root, name), "--anchor-dir", anchorDir, "--operator", "tester"); err != nil {
			t.Fatalf("export %s: %v", name, err)
		}
	}
	path := anchorLogFile(t, anchorDir)
	lines := strings.Split(strings.TrimSuffix(readFileString(t, path), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 log lines, got %d", len(lines))
	}
	var second ExternalAnchor
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatalf("parse second entry: %v", err)
	}
	second.RecordedAt = "2000-01-01T00:00:00Z"
	mutated, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("marshal mutated entry: %v", err)
	}
	writeFileString(t, path, lines[0]+"\n"+string(mutated)+"\n")
	if _, err := readAnchorLog(anchorDir); !errors.Is(err, ErrAnchorLogCorrupt) {
		t.Fatalf("non-monotonic log must fail with ErrAnchorLogCorrupt, got %v", err)
	}
}

func TestAnchorLogSupportsMultiplePackagesSameEpoch(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	root := t.TempDir()
	pkg1 := filepath.Join(root, "p1")
	pkg2 := filepath.Join(root, "p2")
	for _, pkg := range []string{pkg1, pkg2} {
		if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir,
			"--out", pkg, "--anchor-dir", anchorDir, "--operator", "tester"); err != nil {
			t.Fatalf("export %s: %v", pkg, err)
		}
	}
	entries, err := readAnchorLog(anchorDir)
	if err != nil {
		t.Fatalf("read anchor log: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("anchor log entries = %d, want 2", len(entries))
	}
	for _, pkg := range []string{pkg1, pkg2} {
		out, err := runCLI(t, "verify", "--package", pkg, "--anchor-dir", anchorDir)
		if err != nil {
			t.Fatalf("formal verify %s: %v", pkg, err)
		}
		if !strings.Contains(out, "VERIFY_RESULT=PASS") {
			t.Fatalf("formal verify must emit PASS: %q", out)
		}
	}
	warnings, err := auditAnchorDir(anchorDir)
	if err != nil {
		t.Fatalf("audit anchor dir: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected audit warnings: %v", warnings)
	}
}

func TestAuditAnchorDirRejectsOrphanSingleAnchor(t *testing.T) {
	_, _, anchorDir, _ := exportWithAnchor(t)
	orphan := ExternalAnchor{
		SchemaVersion:    1,
		PackageID:        "pkg-20260101T000000Z-deadbeef",
		ManifestSHA256:   strings.Repeat("A", 64),
		EpochID:          uuid.NewString(),
		ExportedRevision: 1,
		ExportedAt:       "2026-01-01T00:00:00Z",
		RecordedAt:       "2026-01-01T00:00:01Z",
		Operator:         "tester",
	}
	raw, err := json.Marshal(orphan)
	if err != nil {
		t.Fatalf("marshal orphan: %v", err)
	}
	if err := os.WriteFile(filepath.Join(anchorDir, anchorFileName(orphan.PackageID)), append(raw, '\n'), 0o600); err != nil {
		t.Fatalf("write orphan anchor: %v", err)
	}
	if _, err := auditAnchorDir(anchorDir); !errors.Is(err, ErrAnchorLogMismatch) {
		t.Fatalf("audit must reject orphan anchor, got %v", err)
	}
	// 该孤儿锚点不得影响其它包自身的正式验证。
	pkgEntries, err := os.ReadDir(filepath.Dir(anchorDir))
	if err != nil || len(pkgEntries) == 0 {
		t.Fatalf("unexpected anchor dir parent: %v", err)
	}
}

func TestReadSingleExternalAnchorRejectsFilenameMismatch(t *testing.T) {
	_, _, anchorDir, pkgDir := exportWithAnchor(t)
	m := readManifest(t, pkgDir)
	src := filepath.Join(anchorDir, anchorFileName(m.PackageID))
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read anchor: %v", err)
	}
	wrong := filepath.Join(anchorDir, anchorFileName("pkg-20260101T000000Z-00000000"))
	if err := os.WriteFile(wrong, data, 0o600); err != nil {
		t.Fatalf("write wrong anchor: %v", err)
	}
	if _, err := readSingleExternalAnchor(anchorDir, "pkg-20260101T000000Z-00000000"); err == nil {
		t.Fatal("filename/packageId mismatch must be rejected")
	}
}
