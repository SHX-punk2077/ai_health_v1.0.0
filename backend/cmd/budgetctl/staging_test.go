package main

// P2-10-H4 E2：export staging 原子性测试。

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func listStagingLeftovers(t *testing.T, parent string) []string {
	t.Helper()
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatalf("read parent %s: %v", parent, err)
	}
	var out []string
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), stagingPrefix) {
			out = append(out, ent.Name())
		}
	}
	return out
}

func TestExportRefusesExistingTargetAndKeepsItUntouched(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	root := t.TempDir()
	target := filepath.Join(root, "pkg")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(target, "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", target); err == nil {
		t.Fatal("export must refuse existing target directory")
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "keep" {
		t.Fatalf("existing target must stay untouched: %v %q", err, string(got))
	}
}

func TestExportRenameFailureLeavesNoFormalPackage(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	root := t.TempDir()
	target := filepath.Join(root, "pkg")
	prev := renameFunc
	renameFunc = func(oldpath, newpath string) error {
		if newpath == target {
			return errors.New("injected rename failure")
		}
		return os.Rename(oldpath, newpath)
	}
	t.Cleanup(func() { renameFunc = prev })

	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", target); err == nil {
		t.Fatal("export must fail when atomic install rename fails")
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("formal package must not exist after failed install: %v", err)
	}
	if leftovers := listStagingLeftovers(t, root); len(leftovers) != 0 {
		t.Fatalf("own staging artifact must be cleaned up, leftovers=%v", leftovers)
	}
}

func TestExportSuccessLeavesNoStagingArtifacts(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	root := t.TempDir()
	target := filepath.Join(root, "pkg")
	if _, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", target, "--anchor-dir", anchorDir); err != nil {
		t.Fatalf("export: %v", err)
	}
	if leftovers := listStagingLeftovers(t, root); len(leftovers) != 0 {
		t.Fatalf("staging artifacts must not survive successful export, leftovers=%v", leftovers)
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		t.Fatalf("read package: %v", err)
	}
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), stagingPrefix) || strings.HasSuffix(ent.Name(), stagingMarkerSuffix) {
			t.Fatalf("staging marker leaked into formal package: %s", ent.Name())
		}
	}
}

func TestExportWarnsAboutStaleStagingButKeepsIt(t *testing.T) {
	epochPath, dataDir, _ := setupInit(t)
	root := t.TempDir()
	target := filepath.Join(root, "pkg")
	// 模拟上次崩溃残留：staging 目录 + 旁路标记。
	stale, err := newStagingDir(root, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stale.path, "leftover.bin"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", target)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.Contains(out, "WARN") || !strings.Contains(out, "staging") {
		t.Fatalf("export must warn about stale staging: %q", out)
	}
	if _, err := os.Stat(stale.path); err != nil {
		t.Fatalf("stale staging of unknown identity must not be deleted: %v", err)
	}
}

func TestExportAnchorLogFailureLeavesInstalledUnanchoredPackage(t *testing.T) {
	epochPath, dataDir, anchorDir := setupInit(t)
	root := t.TempDir()
	target := filepath.Join(root, "pkg")
	prevAppend := appendAnchorLogFunc
	appendAnchorLogFunc = func(dir string, raw []byte) error { return errors.New("injected log failure") }
	t.Cleanup(func() { appendAnchorLogFunc = prevAppend })

	_, err := runCLI(t, "export", "--epoch", epochPath, "--data-dir", dataDir, "--out", target, "--anchor-dir", anchorDir)
	if err == nil {
		t.Fatal("export must fail when anchor log append fails")
	}
	if !strings.Contains(err.Error(), "不可用于 advance") {
		t.Fatalf("error must state package unusable for advance: %v", err)
	}
	// 包已原子安装，但缺日志：正式 verify 必须 fail-closed。
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("installed package expected after post-install anchor failure: %v", err)
	}
	if _, err := runCLI(t, "verify", "--package", target, "--anchor-dir", anchorDir); err == nil {
		t.Fatal("formal verify must fail for unanchored-log package")
	}
	// 候选模式仍可用于诊断，但必须是候选结论（退出码 2）。
	out, err := runCLI(t, "verify", "--package", target, "--candidate-only")
	if got := exitCodeOf(err); got != exitCodeCandidateOnly {
		t.Fatalf("candidate verify exit=%d, want %d (out=%q err=%v)", got, exitCodeCandidateOnly, out, err)
	}
}

func TestStagingCleanupDoesNotDeleteUnknownDirectory(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "pkg")
	unknown := filepath.Join(root, stagingPrefix+"pkg-unknown")
	if err := os.MkdirAll(unknown, 0o700); err != nil {
		t.Fatal(err)
	}
	stage, err := newStagingDir(root, target)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟身份不一致：把显存 FileInfo 换成一个不存在路径的目录身份，cleanup 必须跳过。
	other, err := newStagingDir(root, filepath.Join(root, "other-target"))
	if err != nil {
		t.Fatal(err)
	}
	stage.info = other.info
	stage.cleanup()
	for _, dir := range []string{unknown, stage.path, other.path} {
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("cleanup must not delete %s: %v", dir, err)
		}
	}
	// 正确身份才允许清理。
	other.cleanup()
	if _, err := os.Stat(other.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("own staging dir should be cleaned: %v", err)
	}
	if _, err := os.Stat(stagingMarkerPath(other.path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("own staging marker should be cleaned: %v", err)
	}
}
