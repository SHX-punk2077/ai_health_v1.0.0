package callcounter

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestMain：Windows 不支持目录 fsync，单元测试统一注入“目录同步成功”，
// 避免平台差异污染既有业务断言；目录同步失败/默认实现行为由专门用例覆盖。
func TestMain(m *testing.M) {
	if runtime.GOOS == "windows" {
		syncDirFunc = func(string) error { return nil }
	}
	os.Exit(m.Run())
}

func withSyncDir(t *testing.T, fn func(string) error) {
	t.Helper()
	prev := syncDirFunc
	syncDirFunc = fn
	t.Cleanup(func() { syncDirFunc = prev })
}

func withSyncFile(t *testing.T, fn func(*os.File) error) {
	t.Helper()
	prev := syncFileFunc
	syncFileFunc = fn
	t.Cleanup(func() { syncFileFunc = prev })
}

func withCloseFile(t *testing.T, fn func(*os.File) error) {
	t.Helper()
	prev := closeFileFunc
	closeFileFunc = fn
	t.Cleanup(func() { closeFileFunc = prev })
}

func withRename(t *testing.T, fn func(string, string) error) {
	t.Helper()
	prev := renameFunc
	renameFunc = fn
	t.Cleanup(func() { renameFunc = prev })
}

func watermarkCounter(t *testing.T) (*Counter, string) {
	t.Helper()
	dir := t.TempDir()
	return &Counter{watermarkPath: filepath.Join(dir, "llm-callcounter.jsonl.watermark")}, dir
}

func anchorCounter(t *testing.T) (*Counter, string) {
	t.Helper()
	dir := t.TempDir()
	return &Counter{anchorPath: filepath.Join(dir, "llm-callcounter.jsonl.anchor.json")}, dir
}

func writeOld(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("OLD-EVIDENCE"), 0o600); err != nil {
		t.Fatalf("write old fixture: %v", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func TestWriteWatermarkAtomicSuccessCallsDirSync(t *testing.T) {
	c, dir := watermarkCounter(t)
	var order []string
	withRename(t, func(oldPath, newPath string) error {
		order = append(order, "rename")
		return os.Rename(oldPath, newPath)
	})
	withSyncDir(t, func(d string) error {
		order = append(order, "dirsync:"+d)
		return nil
	})
	if err := c.writeWatermark(watermark{MaxSeq: 2, Used: 2}); err != nil {
		t.Fatalf("writeWatermark: %v", err)
	}
	want := "rename|dirsync:" + dir
	if got := strings.Join(order, "|"); got != want {
		t.Fatalf("order = %q, want %q", got, want)
	}
	if _, err := os.Stat(c.watermarkPath + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("tmp should be gone after rename, stat err=%v", err)
	}
	raw := readFile(t, c.watermarkPath)
	if !strings.Contains(raw, "\"used\":2") {
		t.Fatalf("watermark content unexpected: %s", raw)
	}
}

func TestWriteAnchorAtomicSuccessCallsDirSync(t *testing.T) {
	c, dir := anchorCounter(t)
	var order []string
	withRename(t, func(oldPath, newPath string) error {
		order = append(order, "rename")
		return os.Rename(oldPath, newPath)
	})
	withSyncDir(t, func(d string) error {
		order = append(order, "dirsync:"+d)
		return nil
	})
	a := &Anchor{
		SchemaVersion: AnchorSchemaVersion,
		EpochID:       "f5db2df6-4411-4524-9e76-9c58f361c784",
		Rev:           1,
		MaxSeq:        2,
		TotalUsed:     2,
		Day:           "2026-11-28",
		DayUsed:       2,
		LastTS:        "2026-11-28T04:10:00Z",
	}
	if err := c.writeAnchor(a); err != nil {
		t.Fatalf("writeAnchor: %v", err)
	}
	want := "rename|dirsync:" + dir
	if got := strings.Join(order, "|"); got != want {
		t.Fatalf("order = %q, want %q", got, want)
	}
	if _, err := LoadAnchor(c.anchorPath); err != nil {
		t.Fatalf("installed anchor should be valid: %v", err)
	}
}

func TestDefaultSyncDirPlatformBehavior(t *testing.T) {
	dir := t.TempDir()
	err := defaultSyncDir(dir)
	if runtime.GOOS == "windows" {
		if !errors.Is(err, errDirSyncUnsupported) {
			t.Fatalf("windows defaultSyncDir must report unsupported, got %v", err)
		}
		return
	}
	if err != nil {
		t.Fatalf("defaultSyncDir on supported platform: %v", err)
	}
	if err := defaultSyncDir(filepath.Join(dir, "absent-dir")); err == nil {
		t.Fatal("defaultSyncDir must fail when directory cannot be opened")
	}
}

func TestWriteWatermarkTmpOpenFailureKeepsOldTarget(t *testing.T) {
	c, _ := watermarkCounter(t)
	writeOld(t, c.watermarkPath)
	if err := os.Mkdir(c.watermarkPath+".tmp", 0o700); err != nil {
		t.Fatalf("mkdir tmp: %v", err)
	}
	if err := c.writeWatermark(watermark{MaxSeq: 1, Used: 1}); err == nil {
		t.Fatal("expected tmp open failure")
	}
	if got := readFile(t, c.watermarkPath); got != "OLD-EVIDENCE" {
		t.Fatalf("old watermark must be preserved, got %q", got)
	}
}

func TestWriteWatermarkFileSyncFailureRetainsEvidence(t *testing.T) {
	c, _ := watermarkCounter(t)
	writeOld(t, c.watermarkPath)
	withSyncFile(t, func(*os.File) error { return errors.New("injected file sync failure") })
	err := c.writeWatermark(watermark{MaxSeq: 1, Used: 1})
	if err == nil || !strings.Contains(err.Error(), "水位 fsync 失败") {
		t.Fatalf("want fsync failure, got %v", err)
	}
	if got := readFile(t, c.watermarkPath); got != "OLD-EVIDENCE" {
		t.Fatalf("old watermark must be preserved, got %q", got)
	}
	if _, statErr := os.Stat(c.watermarkPath + ".tmp"); statErr != nil {
		t.Fatalf("tmp evidence should remain after sync failure: %v", statErr)
	}
}

func TestWriteWatermarkCloseFailureFailsClosed(t *testing.T) {
	c, _ := watermarkCounter(t)
	writeOld(t, c.watermarkPath)
	withCloseFile(t, func(f *os.File) error {
		_ = f.Close()
		return errors.New("injected close failure")
	})
	err := c.writeWatermark(watermark{MaxSeq: 1, Used: 1})
	if err == nil || !strings.Contains(err.Error(), "水位关闭失败") {
		t.Fatalf("want close failure, got %v", err)
	}
	if got := readFile(t, c.watermarkPath); got != "OLD-EVIDENCE" {
		t.Fatalf("old watermark must be preserved, got %q", got)
	}
}

func TestWriteWatermarkRenameFailureRetainsTmp(t *testing.T) {
	c, _ := watermarkCounter(t)
	writeOld(t, c.watermarkPath)
	withRename(t, func(string, string) error { return errors.New("injected rename failure") })
	err := c.writeWatermark(watermark{MaxSeq: 1, Used: 1})
	if err == nil || !strings.Contains(err.Error(), "水位替换失败") {
		t.Fatalf("want rename failure, got %v", err)
	}
	if got := readFile(t, c.watermarkPath); got != "OLD-EVIDENCE" {
		t.Fatalf("old watermark must be preserved, got %q", got)
	}
	if raw := readFile(t, c.watermarkPath+".tmp"); !strings.Contains(raw, "\"used\":1") {
		t.Fatalf("tmp evidence should contain new content, got %q", raw)
	}
}

func TestWriteWatermarkDirSyncFailureIsFailClosedAfterInstall(t *testing.T) {
	c, _ := watermarkCounter(t)
	writeOld(t, c.watermarkPath)
	withSyncDir(t, func(string) error { return errors.New("injected dir sync failure") })
	err := c.writeWatermark(watermark{MaxSeq: 1, Used: 1})
	var syncErr *SyncAfterInstallError
	if !errors.As(err, &syncErr) {
		t.Fatalf("want SyncAfterInstallError, got %v", err)
	}
	if syncErr.Target != c.watermarkPath {
		t.Fatalf("target = %q, want %q", syncErr.Target, c.watermarkPath)
	}
	if !strings.Contains(syncErr.Error(), "持久化未确认") {
		t.Fatalf("error must state durability unconfirmed: %v", syncErr)
	}
	// rename 已完成：新文件保留为恢复证据，不得删除/回滚。
	raw := readFile(t, c.watermarkPath)
	if raw == "OLD-EVIDENCE" || !strings.Contains(raw, "\"used\":1") {
		t.Fatalf("replaced watermark must be retained, got %q", raw)
	}
	if _, statErr := os.Stat(c.watermarkPath + ".tmp"); !os.IsNotExist(statErr) {
		t.Fatalf("tmp should be consumed by rename, stat err=%v", statErr)
	}
}

func TestWriteAnchorDirSyncFailureIsFailClosedAfterInstall(t *testing.T) {
	c, _ := anchorCounter(t)
	writeOld(t, c.anchorPath)
	withSyncDir(t, func(string) error { return errors.New("injected anchor dir sync failure") })
	a := &Anchor{
		SchemaVersion: AnchorSchemaVersion,
		EpochID:       "f5db2df6-4411-4524-9e76-9c58f361c784",
		Rev:           1,
		MaxSeq:        1,
		TotalUsed:     1,
		Day:           "2026-11-28",
		DayUsed:       1,
		LastTS:        "2026-11-28T04:10:00Z",
	}
	err := c.writeAnchor(a)
	var syncErr *SyncAfterInstallError
	if !errors.As(err, &syncErr) {
		t.Fatalf("want SyncAfterInstallError, got %v", err)
	}
	if _, loadErr := LoadAnchor(c.anchorPath); loadErr != nil {
		t.Fatalf("replaced anchor must be retained as valid evidence: %v", loadErr)
	}
}

func TestWriteAnchorRenameFailureRetainsTmp(t *testing.T) {
	c, _ := anchorCounter(t)
	writeOld(t, c.anchorPath)
	withRename(t, func(string, string) error { return errors.New("injected anchor rename failure") })
	a := &Anchor{
		SchemaVersion: AnchorSchemaVersion,
		EpochID:       "f5db2df6-4411-4524-9e76-9c58f361c784",
		Rev:           1,
		MaxSeq:        1,
		TotalUsed:     1,
		Day:           "2026-11-28",
		DayUsed:       1,
		LastTS:        "2026-11-28T04:10:00Z",
	}
	if err := c.writeAnchor(a); err == nil || !strings.Contains(err.Error(), "原子替换失败") {
		t.Fatalf("want rename failure, got %v", err)
	}
	if got := readFile(t, c.anchorPath); got != "OLD-EVIDENCE" {
		t.Fatalf("old anchor must be preserved, got %q", got)
	}
	if _, statErr := os.Stat(c.anchorPath + ".tmp"); statErr != nil {
		t.Fatalf("anchor tmp evidence should remain: %v", statErr)
	}
}

func recFixture(seq uint64, callID string) Record {
	return Record{Kind: KindReserved, CallID: callID, Seq: seq, TS: "2026-11-28T04:10:00Z"}
}

func TestAppendRecordFirstCreateSyncsDirOnlyOnce(t *testing.T) {
	dir := t.TempDir()
	c := &Counter{path: filepath.Join(dir, "llm-callcounter.jsonl")}
	calls := 0
	withSyncDir(t, func(string) error { calls++; return nil })
	if err := c.appendRecord(recFixture(1, "s3a-000001-aaaaaaaa")); err != nil {
		t.Fatalf("first append: %v", err)
	}
	if calls != 1 {
		t.Fatalf("first create should dir-sync exactly once, calls=%d", calls)
	}
	if err := c.appendRecord(recFixture(1, "s3a-000001-bbbbbbbb")); err != nil {
		t.Fatalf("second append: %v", err)
	}
	if calls != 1 {
		t.Fatalf("existing file append must not dir-sync, calls=%d", calls)
	}
}

func TestAppendRecordFirstCreateDirSyncFailureKeepsLineAndFailsClosed(t *testing.T) {
	dir := t.TempDir()
	c := &Counter{path: filepath.Join(dir, "llm-callcounter.jsonl")}
	prev := syncDirFunc
	syncDirFunc = func(string) error { return errors.New("injected ledger dir sync failure") }
	err := c.appendRecord(recFixture(1, "s3a-000001-cccccccc"))
	syncDirFunc = prev
	var syncErr *SyncAfterInstallError
	if !errors.As(err, &syncErr) {
		t.Fatalf("want SyncAfterInstallError, got %v", err)
	}
	raw := readFile(t, c.path)
	if !strings.Contains(raw, "\"kind\":\"reserved\"") {
		t.Fatalf("ledger line must be retained as evidence, got %q", raw)
	}
	// 文件已存在后重试追加不应再次触发目录同步。
	noop := 0
	withSyncDir(t, func(string) error { noop++; return nil })
	if err := c.appendRecord(recFixture(1, "s3a-000001-dddddddd")); err != nil {
		t.Fatalf("append after failure: %v", err)
	}
	if noop != 0 {
		t.Fatalf("existing ledger must not dir-sync again, calls=%d", noop)
	}
}

func TestAppendRecordFileSyncFailureFailClosed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "llm-callcounter.jsonl")
	if err := os.WriteFile(path, []byte(""), 0o600); err != nil {
		t.Fatalf("seed ledger: %v", err)
	}
	c := &Counter{path: path}
	withSyncFile(t, func(*os.File) error { return errors.New("injected ledger file sync failure") })
	if err := c.appendRecord(recFixture(1, "s3a-000001-eeeeeeee")); err == nil || !strings.Contains(err.Error(), "fsync 失败") {
		t.Fatalf("want ledger fsync failure, got %v", err)
	}
}

func TestAppendRecordCloseFailureFailClosed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "llm-callcounter.jsonl")
	if err := os.WriteFile(path, []byte(""), 0o600); err != nil {
		t.Fatalf("seed ledger: %v", err)
	}
	c := &Counter{path: path}
	withCloseFile(t, func(f *os.File) error {
		_ = f.Close()
		return errors.New("injected ledger close failure")
	})
	if err := c.appendRecord(recFixture(1, "s3a-000001-ffffffff")); err == nil || !strings.Contains(err.Error(), "关闭失败") {
		t.Fatalf("want ledger close failure, got %v", err)
	}
}

func TestReserveCompletePairingUnaffectedByDirSync(t *testing.T) {
	dir := t.TempDir()
	ledgerPath := filepath.Join(dir, "llm-callcounter.jsonl")
	withSyncDir(t, func(string) error { return nil })
	c, err := openBudgetLedger(BudgetConfig{
		Path:             ledgerPath,
		EpochPath:        filepath.Join(dir, "epoch.json"),
		UserDailyLimit:   DefaultUserDailyLimit,
		SystemDailyLimit: DefaultSystemDailyLimit,
		LifetimeLimit:    DefaultLifetimeLimit,
		Location:         BudgetLocation(),
		WriterVersion:    1,
	})
	if err != nil {
		t.Fatalf("openBudgetLedger: %v", err)
	}
	resv, err := c.ReserveWithMeta("mock-health-qa", "mock", Meta{
		UserID:            0,
		BusinessRequestID: "br-f9-test",
		AttemptKind:       "initial",
	})
	if err != nil {
		t.Fatalf("ReserveWithMeta: %v", err)
	}
	if err := c.Complete(resv, Result{Status: StatusSuccess, ParseOK: true, LatencyMS: 1}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	entries, err := c.Entries()
	if err != nil {
		t.Fatalf("Entries: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries=%d, want 2", len(entries))
	}
	if entries[0].Kind != KindReserved || entries[1].Kind != KindResult {
		t.Fatalf("unexpected kinds: %+v", entries)
	}
	if entries[0].CallID != entries[1].CallID {
		t.Fatalf("reserved/result callId mismatch")
	}
}
