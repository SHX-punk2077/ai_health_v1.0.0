package main

// P2-10-H4 H4-B：helper 构建来源摘要与导出包目录约定测试。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceDigestStableAndSensitive(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, content string) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("go.mod", "module x\n")
	mustWrite("go.sum", "")
	mustWrite(filepath.Join("cmd", "budgetctl", "main.go"), "package main\n")
	mustWrite(filepath.Join("cmd", "budgetctl", "main_test.go"), "package main\n")
	mustWrite(filepath.Join("internal", "ai", "callcounter", "epoch.go"), "package callcounter\n")

	d1, err := sourceDigest(root)
	if err != nil {
		t.Fatalf("sourceDigest: %v", err)
	}
	if len(d1) != 64 || strings.ToUpper(d1) != d1 {
		t.Fatalf("digest must be 64 upper hex: %q", d1)
	}
	// 测试文件不参与摘要。
	mustWrite(filepath.Join("cmd", "budgetctl", "main_test.go"), "package main // changed\n")
	d2, err := sourceDigest(root)
	if err != nil || d2 != d1 {
		t.Fatalf("test files must not affect digest: %q vs %q (%v)", d1, d2, err)
	}
	// 源码变化必须改变摘要。
	mustWrite(filepath.Join("internal", "ai", "callcounter", "epoch.go"), "package callcounter // changed\n")
	d3, err := sourceDigest(root)
	if err != nil {
		t.Fatalf("sourceDigest: %v", err)
	}
	if d3 == d1 {
		t.Fatal("source change must change digest")
	}
	if _, err := sourceDigest(filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing source root must fail")
	}
}

func TestVersionPrintDigest(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"go.mod", "go.sum"} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{filepath.Join("cmd", "budgetctl"), filepath.Join("internal", "ai", "callcounter")} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "x.go"), []byte("package x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := runCLI(t, "version", "--source-root", root, "--print-digest")
	if err != nil {
		t.Fatalf("version --print-digest: %v", err)
	}
	if !strings.Contains(out, "SOURCE_DIGEST=") {
		t.Fatalf("version must print digest: %q", out)
	}
	// 默认 buildStamp=dev 时，与源码比对必须失败（防止把 dev 二进制当验收产物）。
	if _, err := runCLI(t, "version", "--source-root", root); err == nil {
		t.Fatal("version must reject digest mismatch against dev build stamp")
	}
}

func TestExportPackageRootNamesDirByPackageID(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	root := filepath.Join(t.TempDir(), "packages")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir,
		"--package-root", root, "--anchor-dir", anchorDir)
	if err != nil {
		t.Fatalf("export --package-root: %v (%s)", err, out)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("package root must contain exactly one package dir: %v %v", entries, err)
	}
	m := readManifest(t, filepath.Join(root, entries[0].Name()))
	if m.PackageID != entries[0].Name() {
		t.Fatalf("package dir name must equal packageId: dir=%s packageId=%s", entries[0].Name(), m.PackageID)
	}
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--package-root", root, "--anchor-dir", anchorDir); err != nil {
		t.Fatalf("second anchored export must be allowed (different packageId): %v", err)
	}
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--package-root", root, "--out", filepath.Join(root, "x")); err == nil {
		t.Fatal("export must reject both --package-root and --out")
	}
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--package-root", filepath.Join(root, "missing")); err == nil {
		t.Fatal("export must reject missing package-root (provision required)")
	}
}
