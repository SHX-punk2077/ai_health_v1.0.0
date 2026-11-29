package callcounter

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestCounter(t *testing.T, limit int, opts ...Option) *Counter {
	t.Helper()
	dir := t.TempDir()
	c, err := Open(filepath.Join(dir, "calls.jsonl"), limit, opts...)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return c
}

func readFileLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		t.Fatalf("读取计数器失败: %v", err)
	}
	if len(data) == 0 {
		return nil
	}
	if data[len(data)-1] != '\n' {
		t.Fatalf("计数器最后一行未以换行结束: %q", string(data))
	}
	text := strings.TrimSuffix(string(data), "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, len(lines))
	copy(out, lines)
	return out
}

func decodeRecord(t *testing.T, line string) Record {
	t.Helper()
	var rec Record
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		t.Fatalf("记录不是合法 JSON: %v (%s)", err, line)
	}
	return rec
}

func intPtr(v int) *int { return &v }

// TestReserveAppendsReservedLineAndSyncs 验证预登记行内容、水位与额度口径。
func TestReserveAppendsReservedLineAndSyncs(t *testing.T) {
	c := newTestCounter(t, 3)
	fixed := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return fixed }

	r1, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	r2, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if r1.Seq != 1 || r2.Seq != 2 {
		t.Fatalf("序号应为 1/2，实际 %d/%d", r1.Seq, r2.Seq)
	}
	if r1.CallID == r2.CallID || !strings.HasPrefix(r1.CallID, "s3a-000001-") {
		t.Fatalf("callId 异常: %q %q", r1.CallID, r2.CallID)
	}
	if r2.Used != 2 || r2.Limit != 3 {
		t.Fatalf("预约回执异常: %+v", r2)
	}

	lines := readFileLines(t, c.Path())
	if len(lines) != 2 {
		t.Fatalf("应有 2 行，实际 %d", len(lines))
	}
	first := decodeRecord(t, lines[0])
	if first.Kind != KindReserved || first.Status != StatusReserved {
		t.Fatalf("首行类型/状态异常: %+v", first)
	}
	if first.Model != "deepseek-chat" || first.Provider != "deepseek" {
		t.Fatalf("首行 model/provider 异常: %+v", first)
	}
	if first.TS != fixed.Format(time.RFC3339Nano) {
		t.Fatalf("ts 应为注入时钟，实际 %q", first.TS)
	}

	used, err := c.Used()
	if err != nil || used != 2 {
		t.Fatalf("Used() = %d, %v", used, err)
	}
	remaining, err := c.Remaining()
	if err != nil || remaining != 1 {
		t.Fatalf("Remaining() = %d, %v", remaining, err)
	}

	wm, err := c.readWatermark()
	if err != nil {
		t.Fatalf("水位读取失败: %v", err)
	}
	if wm == nil || wm.Used != 2 || wm.MaxSeq != 2 {
		t.Fatalf("水位异常: %+v", wm)
	}
}

// TestQuotaCountsReservedNotResults 验证 result 行不会释放额度。
func TestQuotaCountsReservedNotResults(t *testing.T) {
	c := newTestCounter(t, 2)
	r1, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if err := c.Complete(r1, Result{
		Status:           StatusSuccess,
		HTTPStatus:       200,
		LatencyMS:        812,
		PromptTokens:     intPtr(31),
		CompletionTokens: intPtr(5),
		UsageVerified:    true,
		FinishReason:     "stop",
		ParseOK:          true,
	}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	used, err := c.Used()
	if err != nil || used != 2 {
		t.Fatalf("result 写入后 Used() 应为 2，实际 %d, %v", used, err)
	}
	if remaining, _ := c.Remaining(); remaining != 0 {
		t.Fatalf("Remaining() 应为 0，实际 %d", remaining)
	}
	if _, err := c.Reserve("deepseek-chat", "deepseek"); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("超额度 Reserve() 应返回 ErrQuotaExceeded，实际 %v", err)
	}
	lines := readFileLines(t, c.Path())
	if len(lines) != 3 {
		t.Fatalf("应有 2 reserved + 1 result = 3 行，实际 %d", len(lines))
	}
	res := decodeRecord(t, lines[2])
	if res.Kind != KindResult || res.Status != StatusSuccess || res.HTTPStatus != 200 {
		t.Fatalf("结果行异常: %+v", res)
	}
	if res.PromptTokens == nil || *res.PromptTokens != 31 || !res.UsageVerified || !res.ParseOK {
		t.Fatalf("结果 token/标志异常: %+v", res)
	}
}

// TestExclusiveLockFailsClosed 验证锁被占用时 fail-closed 且不写任何记录。
func TestExclusiveLockFailsClosed(t *testing.T) {
	c := newTestCounter(t, 3, WithLockWait(80*time.Millisecond))
	lockPath := c.Path() + lockSuffix
	if err := os.WriteFile(lockPath, []byte("pid=999\n"), 0o600); err != nil {
		t.Fatalf("写入锁文件失败: %v", err)
	}
	if _, err := c.Reserve("deepseek-chat", "deepseek"); !errors.Is(err, ErrLocked) {
		t.Fatalf("锁被占用时应返回 ErrLocked，实际 %v", err)
	}
	if _, err := c.Used(); !errors.Is(err, ErrLocked) {
		t.Fatalf("锁被占用时 Used() 应返回 ErrLocked，实际 %v", err)
	}
	if lines := readFileLines(t, c.Path()); len(lines) != 0 {
		t.Fatalf("锁冲突时不应写记录，实际 %d 行", len(lines))
	}
	if err := os.Remove(lockPath); err != nil {
		t.Fatalf("移除锁文件失败: %v", err)
	}
	if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
		t.Fatalf("释放锁后 Reserve() error = %v", err)
	}
}

// TestConcurrentReservationsNoDuplicates 验证并发预登记不重号、不超额、不损坏文件。
func TestConcurrentReservationsNoDuplicates(t *testing.T) {
	const limit = 20
	c := newTestCounter(t, limit, WithLockWait(5*time.Second))

	var wg sync.WaitGroup
	var mu sync.Mutex
	okSeqs := make(map[uint64]bool)
	quotaErr := 0
	var otherErrs []error
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				r, err := c.Reserve("deepseek-chat", "deepseek")
				mu.Lock()
				switch {
				case err == nil:
					if okSeqs[r.Seq] {
						otherErrs = append(otherErrs, fmt.Errorf("序号重复 %d", r.Seq))
					}
					okSeqs[r.Seq] = true
				case errors.Is(err, ErrQuotaExceeded):
					quotaErr++
				default:
					otherErrs = append(otherErrs, err)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(otherErrs) > 0 {
		t.Fatalf("并发预登记出现非额度错误: %v", otherErrs[0])
	}
	if len(okSeqs) != limit || quotaErr != 40-limit {
		t.Fatalf("成功 %d 次（应为 %d）、额度错误 %d 次（应为 %d）", len(okSeqs), limit, quotaErr, 40-limit)
	}
	used, err := c.Used()
	if err != nil || used != limit {
		t.Fatalf("Used() = %d, %v", used, err)
	}
	fresh, err := Open(c.Path(), limit)
	if err != nil {
		t.Fatalf("并发写入后重新 Open() 失败: %v", err)
	}
	entries, err := fresh.Entries()
	if err != nil || len(entries) != limit {
		t.Fatalf("Entries() = %d, %v", len(entries), err)
	}
	seen := make(map[uint64]bool, limit)
	for _, rec := range entries {
		if seen[rec.Seq] {
			t.Fatalf("序号重复: %d", rec.Seq)
		}
		seen[rec.Seq] = true
	}
	for seq := uint64(1); seq <= limit; seq++ {
		if !seen[seq] {
			t.Fatalf("缺少序号 %d", seq)
		}
	}
}

// TestHalfLineWriteFailsClosed 验证半行写入被识别为损坏且不静默修复。
func TestHalfLineWriteFailsClosed(t *testing.T) {
	cases := map[string]string{
		"半行无换行": `{"kind":"reserved","callId":"x","seq":1`,
		"非法 JSON": `{"kind":"reserved",}
`,
		"未知 kind": `{"kind":"weird","callId":"c1","seq":1,"ts":"2026-11-22T10:00:00Z","status":"reserved","model":"m","provider":"p"}
`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "calls.jsonl")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatalf("准备损坏文件失败: %v", err)
			}
			if _, err := Open(path, 3); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("应返回 ErrCorrupt，实际 %v", err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("读取失败: %v", err)
			}
			if string(after) != content {
				t.Fatalf("损坏文件不应被改写: %q", string(after))
			}
		})
	}
}

// TestRollbackDetectedAndRestoreRequiresConfirmation 验证文件回退被拒绝，且恢复不增加额度。
func TestRollbackDetectedAndRestoreRequiresConfirmation(t *testing.T) {
	c := newTestCounter(t, 10)
	for i := 0; i < 3; i++ {
		if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
			t.Fatalf("Reserve() error = %v", err)
		}
	}
	backup := c.Path() + ".bak"
	data, err := os.ReadFile(c.Path())
	if err != nil {
		t.Fatalf("读取备份源失败: %v", err)
	}
	if err := os.WriteFile(backup, data, 0o600); err != nil {
		t.Fatalf("写备份失败: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
			t.Fatalf("Reserve() error = %v", err)
		}
	}
	if used, _ := c.Used(); used != 6 {
		t.Fatalf("Used() 应为 6，实际 %d", used)
	}
	// 模拟回滚到旧副本
	if err := os.WriteFile(c.Path(), data, 0o600); err != nil {
		t.Fatalf("覆盖为旧副本失败: %v", err)
	}
	if _, err := Open(c.Path(), 10); !errors.Is(err, ErrRollback) {
		t.Fatalf("应返回 ErrRollback，实际 %v", err)
	}
	if err := c.AcceptRestore(6); !errors.Is(err, ErrInvalid) {
		t.Fatalf("确认值与文件不符时应返回 ErrInvalid，实际 %v", err)
	}
	if err := c.AcceptRestore(3); err != nil {
		t.Fatalf("AcceptRestore(3) error = %v", err)
	}
	restored, err := Open(c.Path(), 10)
	if err != nil {
		t.Fatalf("确认后 Open() error = %v", err)
	}
	if used, _ := restored.Used(); used != 3 {
		t.Fatalf("恢复后 Used() 应为 3，实际 %d", used)
	}
	// 恢复不能凭空增加额度：limit=3 时立刻用尽
	limited, err := Open(c.Path(), 3)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if _, err := limited.Reserve("deepseek-chat", "deepseek"); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("恢复后额度应仍按已用 3 计算，实际 %v", err)
	}
	// 文件被删除但水位仍在 → 同样拒绝启动
	if err := os.Remove(c.Path()); err != nil {
		t.Fatalf("删除计数器失败: %v", err)
	}
	if _, err := Open(c.Path(), 10); !errors.Is(err, ErrRollback) {
		t.Fatalf("文件删除应返回 ErrRollback，实际 %v", err)
	}
}

// TestProcessExitStillConsumesQuota 用独立子进程模拟「预登记后崩溃」。
func TestProcessExitStillConsumesQuota(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperReserveThenExit", "-test.v=false")
	cmd.Env = append(os.Environ(), "CALLCOUNTER_HELPER=1", "CALLCOUNTER_HELPER_PATH="+path)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("子进程应异常退出，实际成功: %s", out)
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("子进程退出码应 3，实际 %v: %s", err, out)
	}
	c, err := Open(path, 3)
	if err != nil {
		t.Fatalf("崩溃后 Open() 应成功（reserved 残留属正常），实际 %v", err)
	}
	if used, _ := c.Used(); used != 1 {
		t.Fatalf("崩溃后 Used() 应为 1，实际 %d", used)
	}
	if remaining, _ := c.Remaining(); remaining != 2 {
		t.Fatalf("崩溃后 Remaining() 应为 2，实际 %d", remaining)
	}
	entries, err := c.Entries()
	if err != nil || len(entries) != 1 {
		t.Fatalf("Entries() = %d, %v", len(entries), err)
	}
	if entries[0].Kind != KindReserved || entries[0].Status != StatusReserved {
		t.Fatalf("残留行应为 reserved: %+v", entries[0])
	}
	r, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("崩溃后继续预登记失败: %v", err)
	}
	if r.Seq != 2 {
		t.Fatalf("崩溃后下一个序号应为 2，实际 %d", r.Seq)
	}
}

// TestHelperReserveThenExit 是子进程入口：预登记后立刻 os.Exit(3)，不写 result。
func TestHelperReserveThenExit(t *testing.T) {
	if os.Getenv("CALLCOUNTER_HELPER") != "1" {
		return
	}
	path := os.Getenv("CALLCOUNTER_HELPER_PATH")
	c, err := Open(path, 3)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(5)
	}
	if _, err := c.Reserve("helper-model", "deepseek"); err != nil {
		fmt.Fprintln(os.Stderr, "reserve:", err)
		os.Exit(6)
	}
	os.Exit(3)
}

// TestDuplicateResultRejected 验证同一 callId 不能写两次结果。
func TestDuplicateResultRejected(t *testing.T) {
	c := newTestCounter(t, 3)
	r, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if err := c.Complete(r, Result{Status: StatusSuccess, HTTPStatus: 200, LatencyMS: 10}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := c.Complete(r, Result{Status: StatusFailed, HTTPStatus: 500, LatencyMS: 20, ErrorKind: "upstream"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("重复结果应返回 ErrInvalid，实际 %v", err)
	}
	if lines := readFileLines(t, c.Path()); len(lines) != 2 {
		t.Fatalf("不应写入第三行，实际 %d 行", len(lines))
	}
}

// TestResultForUnknownReservationRejected 验证未登记 callId 的结果被拒绝。
func TestResultForUnknownReservationRejected(t *testing.T) {
	c := newTestCounter(t, 3)
	err := c.Complete(&Reservation{CallID: "s3a-999999-deadbeef", Seq: 1}, Result{Status: StatusUnknown})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("应返回 ErrInvalid，实际 %v", err)
	}
	if lines := readFileLines(t, c.Path()); len(lines) != 0 {
		t.Fatalf("不应写记录，实际 %d 行", len(lines))
	}
}

// TestInvalidResultPayloadRejected 验证结果参数校验。
func TestInvalidResultPayloadRejected(t *testing.T) {
	c := newTestCounter(t, 3)
	r, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	cases := []Result{
		{Status: "ok"},
		{Status: StatusFailed, HTTPStatus: 700},
		{Status: StatusFailed, LatencyMS: -1},
		{Status: StatusFailed, PromptTokens: intPtr(-1)},
	}
	for _, res := range cases {
		if err := c.Complete(r, res); !errors.Is(err, ErrInvalid) {
			t.Fatalf("非法结果 %+v 应返回 ErrInvalid，实际 %v", res, err)
		}
	}
}

// TestStaleWatermarkHealedForward 验证「先追加、后写水位」崩溃后可前滚且不放宽额度。
func TestStaleWatermarkHealedForward(t *testing.T) {
	c := newTestCounter(t, 5)
	for i := 0; i < 2; i++ {
		if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
			t.Fatalf("Reserve() error = %v", err)
		}
	}
	if err := c.writeWatermark(watermark{MaxSeq: 1, Used: 1}); err != nil {
		t.Fatalf("写入过期水位失败: %v", err)
	}
	fresh, err := Open(c.Path(), 5)
	if err != nil {
		t.Fatalf("前滚应成功，实际 %v", err)
	}
	wm, err := fresh.readWatermark()
	if err != nil || wm.Used != 2 || wm.MaxSeq != 2 {
		t.Fatalf("水位应前滚为 2，实际 %+v, %v", wm, err)
	}
}

// TestTamperedWatermarkRejected 验证水位校验和篡改检测。
func TestTamperedWatermarkRejected(t *testing.T) {
	c := newTestCounter(t, 5)
	if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	payload := `{"maxSeq":1,"used":1,"checksum":"deadbeef"}
`
	if err := os.WriteFile(c.watermarkPath, []byte(payload), 0o600); err != nil {
		t.Fatalf("篡改水位失败: %v", err)
	}
	if _, err := Open(c.Path(), 5); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("应返回 ErrCorrupt，实际 %v", err)
	}
}

// TestCorruptSequenceRejected 验证序号未递增/结果先于预登记被拒绝。
func TestCorruptSequenceRejected(t *testing.T) {
	reserved := func(callID string, seq int, status string) string {
		return fmt.Sprintf(`{"kind":"reserved","callId":%q,"seq":%d,"ts":"2026-11-22T10:00:00Z","model":"m","provider":"p","status":%q}
`,
			callID, seq, status)
	}
	cases := map[string]string{
		"序号重复":          reserved("a", 1, "reserved") + reserved("b", 1, "reserved"),
		"序号回退":          reserved("a", 2, "reserved") + reserved("b", 1, "reserved"),
		"状态不为 reserved": reserved("a", 1, "success"),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "calls.jsonl")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatalf("准备文件失败: %v", err)
			}
			if _, err := Open(path, 10); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("应返回 ErrCorrupt，实际 %v", err)
			}
		})
	}
}

// TestEntriesReturnsCopy 验证 Entries 返回副本。
func TestEntriesReturnsCopy(t *testing.T) {
	c := newTestCounter(t, 2)
	if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	entries, err := c.Entries()
	if err != nil || len(entries) != 1 {
		t.Fatalf("Entries() = %d, %v", len(entries), err)
	}
	entries[0].CallID = "mutated"
	again, err := c.Entries()
	if err != nil {
		t.Fatalf("Entries() error = %v", err)
	}
	if again[0].CallID == "mutated" {
		t.Fatalf("Entries() 应返回副本")
	}
}

// TestCrossProcessLockFailsClosed 验证另一个进程持锁时本进程 fail-closed。
func TestCrossProcessLockFailsClosed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperHoldLock", "-test.v=false")
	cmd.Env = append(os.Environ(), "CALLCOUNTER_HOLD_LOCK=1", "CALLCOUNTER_HELPER_PATH="+path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe() error = %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动持锁子进程失败: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()
	buf := make([]byte, 16)
	if _, err := stdout.Read(buf); err != nil {
		t.Fatalf("等待子进程持锁失败: %v", err)
	}
	c, err := Open(path, 3, WithLockWait(200*time.Millisecond))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if _, err := c.Reserve("deepseek-chat", "deepseek"); !errors.Is(err, ErrLocked) {
		t.Fatalf("跨进程锁冲突应返回 ErrLocked，实际 %v", err)
	}
	if lines := readFileLines(t, path); len(lines) != 0 {
		t.Fatalf("锁冲突时不应写记录，实际 %d 行", len(lines))
	}
}

// TestHelperHoldLock 子进程：创建锁文件并阻塞，直到被父进程杀掉。
func TestHelperHoldLock(t *testing.T) {
	if os.Getenv("CALLCOUNTER_HOLD_LOCK") != "1" {
		return
	}
	path := os.Getenv("CALLCOUNTER_HELPER_PATH")
	f, err := os.OpenFile(path+lockSuffix, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lock:", err)
		os.Exit(7)
	}
	_, _ = f.WriteString("pid=helper\n")
	_ = f.Sync()
	_ = f.Close()
	fmt.Println("LOCKED")
	_ = os.Stdout.Sync()
	time.Sleep(30 * time.Second)
	os.Exit(0)
}

// TestHardKillAfterReserveKeepsQuota 验证预登记后进程被强杀，额度仍被占用。
func TestHardKillAfterReserveKeepsQuota(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperReserveThenWait", "-test.v=false")
	cmd.Env = append(os.Environ(), "CALLCOUNTER_RESERVE_WAIT=1", "CALLCOUNTER_HELPER_PATH="+path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe() error = %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动子进程失败: %v", err)
	}
	buf := make([]byte, 16)
	if _, err := stdout.Read(buf); err != nil {
		t.Fatalf("等待预登记完成失败: %v", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatalf("强杀子进程失败: %v", err)
	}
	_, _ = cmd.Process.Wait()

	c, err := Open(path, 3)
	if err != nil {
		t.Fatalf("强杀后 Open() error = %v", err)
	}
	if used, _ := c.Used(); used != 1 {
		t.Fatalf("强杀后额度应已占用 1 次，实际 %d", used)
	}
	if remaining, _ := c.Remaining(); remaining != 2 {
		t.Fatalf("强杀后剩余额度应为 2，实际 %d", remaining)
	}
}

// TestHelperReserveThenWait 子进程：完成预登记后阻塞，等待被强杀。
func TestHelperReserveThenWait(t *testing.T) {
	if os.Getenv("CALLCOUNTER_RESERVE_WAIT") != "1" {
		return
	}
	c, err := Open(os.Getenv("CALLCOUNTER_HELPER_PATH"), 3)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(5)
	}
	if _, err := c.Reserve("helper-model", "deepseek"); err != nil {
		fmt.Fprintln(os.Stderr, "reserve:", err)
		os.Exit(6)
	}
	fmt.Println("RESERVED")
	_ = os.Stdout.Sync()
	time.Sleep(30 * time.Second)
	os.Exit(0)
}

// waitForPath 轮询等待文件出现或消失，超时即失败。
func waitForPath(t *testing.T, path string, wantExist bool, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		_, err := os.Stat(path)
		if (err == nil) == wantExist {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待文件 %q（存在=%v）超时", path, wantExist)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// raceAttempt 是子进程记录的一次预登记尝试。
type raceAttempt struct {
	kind  string // ok / quota / err
	seq   uint64
	start int64
	end   int64
	msg   string
}

// readRaceAttempts 解析子进程写出的 TSV：kind<TAB>seq<TAB>unixNano<TAB>message。
func readRaceAttempts(t *testing.T, path string) []raceAttempt {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取子进程记录 %q 失败: %v", path, err)
	}
	text := strings.TrimSuffix(string(data), "\n")
	if text == "" {
		return nil
	}
	var out []raceAttempt
	for _, line := range strings.Split(text, "\n") {
		parts := strings.SplitN(line, "\t", 5)
		if len(parts) < 4 {
			t.Fatalf("子进程记录行格式非法: %q", line)
		}
		seq, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			t.Fatalf("子进程记录 seq 非法: %q", line)
		}
		start, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			t.Fatalf("子进程记录 start 非法: %q", line)
		}
		end, err := strconv.ParseInt(parts[3], 10, 64)
		if err != nil {
			t.Fatalf("子进程记录 end 非法: %q", line)
		}
		att := raceAttempt{kind: parts[0], seq: seq, start: start, end: end}
		if len(parts) == 5 {
			att.msg = parts[4]
		}
		out = append(out, att)
	}
	return out
}

// raceSummary 汇总单个子进程的尝试结果。
type raceSummary struct {
	seqs    []uint64
	quota   int
	errs    []string
	firstOK int64
	lastOK  int64
	firstTS int64
	lastTS  int64
	maxWait int64
}

func summarizeRace(t *testing.T, atts []raceAttempt) raceSummary {
	t.Helper()
	var s raceSummary
	for _, att := range atts {
		if s.firstTS == 0 || att.start < s.firstTS {
			s.firstTS = att.start
		}
		if att.start > s.lastTS {
			s.lastTS = att.start
		}
		if wait := att.end - att.start; wait > s.maxWait {
			s.maxWait = wait
		}
		switch att.kind {
		case "ok":
			s.seqs = append(s.seqs, att.seq)
			if s.firstOK == 0 || att.start < s.firstOK {
				s.firstOK = att.start
			}
			if att.start > s.lastOK {
				s.lastOK = att.start
			}
		case "quota":
			s.quota++
		default:
			s.errs = append(s.errs, att.msg)
		}
	}
	return s
}

// helperAtoi 子进程内解析环境变量。
func helperAtoi(t *testing.T, name, value string) int {
	t.Helper()
	n, err := strconv.Atoi(value)
	if err != nil {
		fmt.Fprintf(os.Stderr, "环境变量 %s 非法: %q\n", name, value)
		os.Exit(14)
	}
	return n
}

// waitUntilGone 轮询等待文件被删除（子进程内使用，超时即退出）。
func waitUntilGone(path string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return
		}
		if time.Now().After(deadline) {
			fmt.Fprintln(os.Stderr, "gate timeout")
			os.Exit(12)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestHelperRaceReserve 子进程：等待起跑门后连续预登记，逐行记录每次尝试。
func TestHelperRaceReserve(t *testing.T) {
	if os.Getenv("CALLCOUNTER_RACE_RESERVE") != "1" {
		return
	}
	path := os.Getenv("CALLCOUNTER_HELPER_PATH")
	outPath := os.Getenv("CALLCOUNTER_HELPER_OUT")
	gate := os.Getenv("CALLCOUNTER_HELPER_GATE")
	limit := helperAtoi(t, "CALLCOUNTER_HELPER_LIMIT", os.Getenv("CALLCOUNTER_HELPER_LIMIT"))
	tries := helperAtoi(t, "CALLCOUNTER_HELPER_TRIES", os.Getenv("CALLCOUNTER_HELPER_TRIES"))
	c, err := Open(path, limit, WithLockWait(10*time.Second))
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(5)
	}
	if gate != "" {
		if err := os.WriteFile(outPath+".ready", []byte("ready"), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "ready:", err)
			os.Exit(8)
		}
		waitUntilGone(gate, 30*time.Second)
	}
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "out:", err)
		os.Exit(9)
	}
	for i := 0; i < tries; i++ {
		start := time.Now().UnixNano()
		reservation, err := c.Reserve("race-model", "deepseek")
		end := time.Now().UnixNano()
		switch {
		case err == nil:
			fmt.Fprintf(out, "ok\t%d\t%d\t%d\t\n", reservation.Seq, start, end)
		case errors.Is(err, ErrQuotaExceeded):
			fmt.Fprintf(out, "quota\t0\t%d\t%d\t\n", start, end)
		default:
			fmt.Fprintf(out, "err\t0\t%d\t%d\t%s\n", start, end, strings.ReplaceAll(err.Error(), "\n", " "))
		}
		time.Sleep(15 * time.Millisecond)
	}
	if err := out.Sync(); err != nil {
		fmt.Fprintln(os.Stderr, "sync:", err)
		os.Exit(10)
	}
	if err := out.Close(); err != nil {
		fmt.Fprintln(os.Stderr, "close:", err)
		os.Exit(11)
	}
}

// TestHelperAbortReserve 子进程：预登记 N 次后直接退出（不写结果行、不做清理）。
func TestHelperAbortReserve(t *testing.T) {
	if os.Getenv("CALLCOUNTER_ABORT_RESERVE") != "1" {
		return
	}
	path := os.Getenv("CALLCOUNTER_HELPER_PATH")
	outPath := os.Getenv("CALLCOUNTER_HELPER_OUT")
	limit := helperAtoi(t, "CALLCOUNTER_HELPER_LIMIT", os.Getenv("CALLCOUNTER_HELPER_LIMIT"))
	reserves := helperAtoi(t, "CALLCOUNTER_HELPER_RESERVES", os.Getenv("CALLCOUNTER_HELPER_RESERVES"))
	c, err := Open(path, limit, WithLockWait(10*time.Second))
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(5)
	}
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "out:", err)
		os.Exit(9)
	}
	for i := 0; i < reserves; i++ {
		start := time.Now().UnixNano()
		reservation, err := c.Reserve("abort-model", "deepseek")
		end := time.Now().UnixNano()
		if err != nil {
			fmt.Fprintln(os.Stderr, "reserve:", err)
			os.Exit(13)
		}
		fmt.Fprintf(out, "ok\t%d\t%d\t%d\t\n", reservation.Seq, start, end)
	}
	if err := out.Sync(); err != nil {
		fmt.Fprintln(os.Stderr, "sync:", err)
		os.Exit(10)
	}
	_ = out.Close()
	os.Exit(3)
}

// TestCrossProcessConcurrentReserveExhaustsQuota 让两个独立进程在同一时刻竞争同一计数器的额度。
//
// 覆盖：跨进程锁互斥（无重复序号、无损坏即证明同一时刻只有一个写入者）、额度上限、
// 序号唯一且连续、跨进程并发登记（两进程成功时间窗重叠）、计数文件可重开。
func TestCrossProcessConcurrentReserveExhaustsQuota(t *testing.T) {
	const limit = 20
	const tries = 12

	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	gate := filepath.Join(dir, "gate")
	if err := os.WriteFile(gate, []byte("gate"), 0o600); err != nil {
		t.Fatalf("创建起跑门失败: %v", err)
	}
	outs := []string{filepath.Join(dir, "a.tsv"), filepath.Join(dir, "b.tsv")}
	cmds := make([]*exec.Cmd, 2)
	logs := make([]bytes.Buffer, 2)
	for i := range cmds {
		cmd := exec.Command(os.Args[0], "-test.run=TestHelperRaceReserve", "-test.v=false")
		cmd.Env = append(os.Environ(),
			"CALLCOUNTER_RACE_RESERVE=1",
			"CALLCOUNTER_HELPER_PATH="+path,
			"CALLCOUNTER_HELPER_OUT="+outs[i],
			"CALLCOUNTER_HELPER_GATE="+gate,
			"CALLCOUNTER_HELPER_LIMIT="+strconv.Itoa(limit),
			"CALLCOUNTER_HELPER_TRIES="+strconv.Itoa(tries),
		)
		cmd.Stdout = &logs[i]
		cmd.Stderr = &logs[i]
		if err := cmd.Start(); err != nil {
			t.Fatalf("启动子进程 %d 失败: %v", i, err)
		}
		cmds[i] = cmd
	}
	defer func() {
		for _, cmd := range cmds {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		}
	}()
	for i := range outs {
		waitForPath(t, outs[i]+".ready", true, 30*time.Second)
	}
	if err := os.Remove(gate); err != nil {
		t.Fatalf("移除起跑门失败: %v", err)
	}
	for i, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("子进程 %d 退出异常: %v\n%s", i, err, logs[i].String())
		}
	}

	sums := []raceSummary{
		summarizeRace(t, readRaceAttempts(t, outs[0])),
		summarizeRace(t, readRaceAttempts(t, outs[1])),
	}
	totalOK := len(sums[0].seqs) + len(sums[1].seqs)
	if totalOK != limit {
		t.Fatalf("成功预登记次数应为 %d，实际 %d（A=%d, B=%d）", limit, totalOK, len(sums[0].seqs), len(sums[1].seqs))
	}
	if got := sums[0].quota + sums[1].quota; got != 2*tries-limit {
		t.Fatalf("额度用尽次数应为 %d，实际 %d（A=%d, B=%d）", 2*tries-limit, got, sums[0].quota, sums[1].quota)
	}
	for i, s := range sums {
		if len(s.errs) > 0 {
			t.Fatalf("子进程 %d 出现非预期错误: %v", i, s.errs)
		}
		if len(s.seqs) < limit-tries {
			t.Fatalf("子进程 %d 成功预登记 %d 次，少于理论下限 %d（额度 %d，单进程最多尝试 %d 次）", i, len(s.seqs), limit-tries, limit, tries)
		}
	}
	seen := make(map[uint64]bool, limit)
	for i, s := range sums {
		for _, seq := range s.seqs {
			if seen[seq] {
				t.Fatalf("跨进程序号重复: %d（子进程 %d）", seq, i)
			}
			seen[seq] = true
		}
	}
	for seq := uint64(1); seq <= limit; seq++ {
		if !seen[seq] {
			t.Fatalf("缺少序号 %d", seq)
		}
	}
	if !(sums[0].firstTS < sums[1].lastTS && sums[1].firstTS < sums[0].lastTS) {
		t.Fatalf("两个进程的预登记尝试时间窗未重叠，无法证明并发：A[%d,%d] B[%d,%d]",
			sums[0].firstTS, sums[0].lastTS, sums[1].firstTS, sums[1].lastTS)
	}
	t.Logf("跨进程并发已观测：A 成功 %d 次，序号 %v，尝试窗 [%d,%d]，最长锁等待 %dms；B 成功 %d 次，序号 %v，尝试窗 [%d,%d]，最长锁等待 %dms",
		len(sums[0].seqs), sums[0].seqs, sums[0].firstTS, sums[0].lastTS, sums[0].maxWait/1e6,
		len(sums[1].seqs), sums[1].seqs, sums[1].firstTS, sums[1].lastTS, sums[1].maxWait/1e6)

	lines := readFileLines(t, path)
	if len(lines) != limit {
		t.Fatalf("记录文件行数应为 %d，实际 %d", limit, len(lines))
	}
	for i, line := range lines {
		rec := decodeRecord(t, line)
		if rec.Kind != KindReserved || rec.Status != StatusReserved {
			t.Fatalf("第 %d 行应为 reserved 记录，实际 kind=%q status=%q", i+1, rec.Kind, rec.Status)
		}
	}
	reopened, err := Open(path, limit)
	if err != nil {
		t.Fatalf("并发结束后 Open() error = %v", err)
	}
	if used, err := reopened.Used(); err != nil || used != limit {
		t.Fatalf("并发结束后 Used() = %d, %v（应为 %d）", used, err, limit)
	}
	if remaining, err := reopened.Remaining(); err != nil || remaining != 0 {
		t.Fatalf("并发结束后 Remaining() = %d, %v（应为 0）", remaining, err)
	}
	entries, err := reopened.Entries()
	if err != nil || len(entries) != limit {
		t.Fatalf("并发结束后 Entries() = %d, %v（应为 %d 条）", len(entries), err, limit)
	}
	if _, err := reopened.Reserve("race-model", "deepseek"); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("额度用尽后再次 Reserve() 应返回 ErrQuotaExceeded，实际 %v", err)
	}
}

// TestCrossProcessAbruptExitKeepsQuotaUnderContention 验证进程异常退出后其预登记额度仍被占用，
// 后续进程只能使用剩余额度，且序号不复用。
func TestCrossProcessAbruptExitKeepsQuotaUnderContention(t *testing.T) {
	const limit = 8
	const reservedBeforeExit = 3
	const tries = 20

	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	abortOut := filepath.Join(dir, "abort.tsv")

	cmdA := exec.Command(os.Args[0], "-test.run=TestHelperAbortReserve", "-test.v=false")
	cmdA.Env = append(os.Environ(),
		"CALLCOUNTER_ABORT_RESERVE=1",
		"CALLCOUNTER_HELPER_PATH="+path,
		"CALLCOUNTER_HELPER_OUT="+abortOut,
		"CALLCOUNTER_HELPER_LIMIT="+strconv.Itoa(limit),
		"CALLCOUNTER_HELPER_RESERVES="+strconv.Itoa(reservedBeforeExit),
	)
	var logA bytes.Buffer
	cmdA.Stdout = &logA
	cmdA.Stderr = &logA
	if err := cmdA.Start(); err != nil {
		t.Fatalf("启动异常退出子进程失败: %v", err)
	}
	err := cmdA.Wait()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Fatalf("子进程应以退出码 3 终止，实际 err=%v\n%s", err, logA.String())
	}

	aborted := summarizeRace(t, readRaceAttempts(t, abortOut))
	if len(aborted.seqs) != reservedBeforeExit {
		t.Fatalf("退出前应预登记 %d 次，实际 %d 次", reservedBeforeExit, len(aborted.seqs))
	}
	if len(aborted.errs) > 0 {
		t.Fatalf("退出前出现非预期错误: %v", aborted.errs)
	}

	raceOut := filepath.Join(dir, "race.tsv")
	cmdB := exec.Command(os.Args[0], "-test.run=TestHelperRaceReserve", "-test.v=false")
	cmdB.Env = append(os.Environ(),
		"CALLCOUNTER_RACE_RESERVE=1",
		"CALLCOUNTER_HELPER_PATH="+path,
		"CALLCOUNTER_HELPER_OUT="+raceOut,
		"CALLCOUNTER_HELPER_GATE=",
		"CALLCOUNTER_HELPER_LIMIT="+strconv.Itoa(limit),
		"CALLCOUNTER_HELPER_TRIES="+strconv.Itoa(tries),
	)
	var logB bytes.Buffer
	cmdB.Stdout = &logB
	cmdB.Stderr = &logB
	if err := cmdB.Start(); err != nil {
		t.Fatalf("启动竞争子进程失败: %v", err)
	}
	if err := cmdB.Wait(); err != nil {
		t.Fatalf("竞争子进程退出异常: %v\n%s", err, logB.String())
	}

	rest := summarizeRace(t, readRaceAttempts(t, raceOut))
	if len(rest.errs) > 0 {
		t.Fatalf("竞争子进程出现非预期错误: %v", rest.errs)
	}
	if len(rest.seqs) != limit-reservedBeforeExit {
		t.Fatalf("剩余额度应允许 %d 次预登记，实际 %d 次", limit-reservedBeforeExit, len(rest.seqs))
	}
	if rest.quota != tries-(limit-reservedBeforeExit) {
		t.Fatalf("额度用尽次数应为 %d，实际 %d", tries-(limit-reservedBeforeExit), rest.quota)
	}
	seen := make(map[uint64]bool, limit)
	for _, seq := range aborted.seqs {
		seen[seq] = true
	}
	for _, seq := range rest.seqs {
		if seen[seq] {
			t.Fatalf("异常退出进程的序号 %d 被复用", seq)
		}
		seen[seq] = true
	}
	for seq := uint64(1); seq <= limit; seq++ {
		if !seen[seq] {
			t.Fatalf("缺少序号 %d", seq)
		}
	}
	t.Logf("异常退出后额度保留：退出前 %v，后续进程 %v", aborted.seqs, rest.seqs)

	lines := readFileLines(t, path)
	if len(lines) != limit {
		t.Fatalf("记录文件行数应为 %d，实际 %d", limit, len(lines))
	}
	reopened, err := Open(path, limit)
	if err != nil {
		t.Fatalf("异常退出后 Open() error = %v", err)
	}
	if used, err := reopened.Used(); err != nil || used != limit {
		t.Fatalf("异常退出后 Used() = %d, %v（应为 %d）", used, err, limit)
	}
	if remaining, err := reopened.Remaining(); err != nil || remaining != 0 {
		t.Fatalf("异常退出后 Remaining() = %d, %v（应为 0）", remaining, err)
	}
	if _, err := reopened.Reserve("abort-model", "deepseek"); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("额度用尽后再次 Reserve() 应返回 ErrQuotaExceeded，实际 %v", err)
	}
}
func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("计算文件哈希失败: %v", err)
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum)
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取目录失败: %v", err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

func mustBeAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s 不应存在，stat err=%v", path, err)
	}
}

func writeWatermarkForTest(t *testing.T, path string, maxSeq uint64, used int) {
	t.Helper()
	wm := watermark{MaxSeq: maxSeq, Used: used}
	wm.Checksum = watermarkChecksum(wm)
	payload, err := json.Marshal(wm)
	if err != nil {
		t.Fatalf("序列化测试水位失败: %v", err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(path+watermarkSuffix, payload, fileMode); err != nil {
		t.Fatalf("写测试水位失败: %v", err)
	}
}

func assertJSONLUnchanged(t *testing.T, path string, wantLines int, wantHash string) {
	t.Helper()
	if lines := readFileLines(t, path); len(lines) != wantLines {
		t.Fatalf("JSONL 行数应保持 %d，实际 %d", wantLines, len(lines))
	}
	if got := fileSHA256(t, path); got != wantHash {
		t.Fatalf("JSONL 哈希发生变化: %s != %s", got, wantHash)
	}
}

// T1：记录非空且水位缺失时，任何入口都必须 fail-closed，且不得产生写入。
func TestMissingWatermarkNonEmptyJSONLFailsClosed(t *testing.T) {
	c := newTestCounter(t, 5)
	for i := 0; i < 2; i++ {
		if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
			t.Fatalf("第 %d 次 Reserve() error = %v", i+1, err)
		}
	}
	jsonlHash := fileSHA256(t, c.Path())
	if err := os.Remove(c.Path() + watermarkSuffix); err != nil {
		t.Fatalf("删除水位失败: %v", err)
	}

	_, err := Open(c.Path(), 5)
	if !errors.Is(err, ErrWatermarkMissing) || !errors.Is(err, ErrCorrupt) {
		t.Fatalf("Open() 应同时返回 ErrWatermarkMissing 与 ErrCorrupt，实际 %v", err)
	}
	if !strings.Contains(err.Error(), c.Path()) || !strings.Contains(err.Error(), "缺少水位") {
		t.Fatalf("错误文案应包含路径与「缺少水位」，实际 %q", err.Error())
	}
	mustBeAbsent(t, c.Path()+watermarkSuffix)
	assertJSONLUnchanged(t, c.Path(), 2, jsonlHash)
	if names := listDir(t, filepath.Dir(c.Path())); len(names) != 1 || names[0] != "calls.jsonl" {
		t.Fatalf("目录不应出现锁或临时文件，实际 %v", names)
	}
	if _, err := Open(c.Path(), 5); !errors.Is(err, ErrWatermarkMissing) {
		t.Fatalf("再次 Open() 不得自愈，实际 %v", err)
	}
}

// T2：0 字节 JSONL 等同无有效记录，缺失水位属合法状态。
func TestMissingWatermarkZeroByteJSONLAllowed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	if err := os.WriteFile(path, nil, fileMode); err != nil {
		t.Fatalf("创建 0 字节 JSONL 失败: %v", err)
	}
	c, err := Open(path, 5)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if used, err := c.Used(); err != nil || used != 0 {
		t.Fatalf("Used() = %d, %v（应为 0）", used, err)
	}
	r, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if r.Seq != 1 {
		t.Fatalf("首个预约序号应为 1，实际 %d", r.Seq)
	}
	wm, err := c.readWatermark()
	if err != nil || wm == nil || wm.MaxSeq != 1 || wm.Used != 1 {
		t.Fatalf("水位应为 {1,1}，实际 %+v, %v", wm, err)
	}
	if lines := readFileLines(t, path); len(lines) != 1 {
		t.Fatalf("JSONL 应有 1 行，实际 %d", len(lines))
	}
}

// T3：文件全空（JSONL 与水位都不存在）属合法初始状态，Open 不得创建水位。
func TestEmptyCounterWithoutAnyFilesAllowed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	c, err := Open(path, 5)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if used, err := c.Used(); err != nil || used != 0 {
		t.Fatalf("Used() = %d, %v（应为 0）", used, err)
	}
	mustBeAbsent(t, path+watermarkSuffix)
	mustBeAbsent(t, path)
	r, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if r.Seq != 1 {
		t.Fatalf("首个预约序号应为 1，实际 %d", r.Seq)
	}
	wm, err := c.readWatermark()
	if err != nil || wm == nil || wm.MaxSeq != 1 || wm.Used != 1 {
		t.Fatalf("水位应为 {1,1}，实际 %+v, %v", wm, err)
	}
}

// T4：已打开后删除水位，所有入口都必须 fail-closed 且零写入。
func TestWatermarkDeletedAfterOpenFailsClosed(t *testing.T) {
	c := newTestCounter(t, 5)
	r, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	jsonlHash := fileSHA256(t, c.Path())
	if err := os.Remove(c.Path() + watermarkSuffix); err != nil {
		t.Fatalf("删除水位失败: %v", err)
	}

	if _, err := c.Used(); !errors.Is(err, ErrWatermarkMissing) {
		t.Fatalf("Used() 应 fail-closed，实际 %v", err)
	}
	if _, err := c.Reserve("deepseek-chat", "deepseek"); !errors.Is(err, ErrWatermarkMissing) {
		t.Fatalf("Reserve() 应 fail-closed，实际 %v", err)
	}
	if err := c.Complete(r, Result{Status: StatusSuccess, HTTPStatus: 200}); !errors.Is(err, ErrWatermarkMissing) {
		t.Fatalf("Complete() 应 fail-closed，实际 %v", err)
	}
	if _, err := c.Entries(); !errors.Is(err, ErrWatermarkMissing) {
		t.Fatalf("Entries() 应 fail-closed，实际 %v", err)
	}

	mustBeAbsent(t, c.Path()+watermarkSuffix)
	assertJSONLUnchanged(t, c.Path(), 1, jsonlHash)
	if names := listDir(t, filepath.Dir(c.Path())); len(names) != 1 || names[0] != "calls.jsonl" {
		t.Fatalf("目录不应出现锁或临时文件，实际 %v", names)
	}
}

// T5：AcceptRestore 在水位缺失且记录非空时必须拒绝，且不得重建水位。
func TestAcceptRestoreRejectsMissingWatermark(t *testing.T) {
	c := newTestCounter(t, 5)
	for i := 0; i < 2; i++ {
		if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
			t.Fatalf("第 %d 次 Reserve() error = %v", i+1, err)
		}
	}
	jsonlHash := fileSHA256(t, c.Path())
	if err := os.Remove(c.Path() + watermarkSuffix); err != nil {
		t.Fatalf("删除水位失败: %v", err)
	}
	for _, confirmed := range []int{0, 2, 3} {
		err := c.AcceptRestore(confirmed)
		if !errors.Is(err, ErrWatermarkMissing) || !errors.Is(err, ErrCorrupt) {
			t.Fatalf("AcceptRestore(%d) 应 fail-closed，实际 %v", confirmed, err)
		}
	}
	mustBeAbsent(t, c.Path()+watermarkSuffix)
	assertJSONLUnchanged(t, c.Path(), 2, jsonlHash)
	if names := listDir(t, filepath.Dir(c.Path())); len(names) != 1 || names[0] != "calls.jsonl" {
		t.Fatalf("目录不应出现锁或临时文件，实际 %v", names)
	}
}

// T6：经锚点核验后人工重建水位，额度从重建值继续，不得放宽。
func TestManualRebuildWatermarkRestoresQuota(t *testing.T) {
	t.Run("limit 等于已用", func(t *testing.T) {
		c := newTestCounter(t, 2)
		for i := 0; i < 2; i++ {
			if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
				t.Fatalf("第 %d 次 Reserve() error = %v", i+1, err)
			}
		}
		if err := os.Remove(c.Path() + watermarkSuffix); err != nil {
			t.Fatalf("删除水位失败: %v", err)
		}
		if _, err := Open(c.Path(), 2); !errors.Is(err, ErrWatermarkMissing) {
			t.Fatalf("重建前 Open() 应 fail-closed，实际 %v", err)
		}
		writeWatermarkForTest(t, c.Path(), 2, 2)

		reopened, err := Open(c.Path(), 2)
		if err != nil {
			t.Fatalf("重建后 Open() error = %v", err)
		}
		if used, err := reopened.Used(); err != nil || used != 2 {
			t.Fatalf("重建后 Used() = %d, %v（应为 2）", used, err)
		}
		if _, err := reopened.Reserve("deepseek-chat", "deepseek"); !errors.Is(err, ErrQuotaExceeded) {
			t.Fatalf("重建后不得放宽额度，实际 %v", err)
		}
		if lines := readFileLines(t, c.Path()); len(lines) != 2 {
			t.Fatalf("额度拒绝不得追加记录，实际 %d 行", len(lines))
		}
	})

	t.Run("limit 大于已用", func(t *testing.T) {
		c := newTestCounter(t, 5)
		for i := 0; i < 2; i++ {
			if _, err := c.Reserve("deepseek-chat", "deepseek"); err != nil {
				t.Fatalf("第 %d 次 Reserve() error = %v", i+1, err)
			}
		}
		if err := os.Remove(c.Path() + watermarkSuffix); err != nil {
			t.Fatalf("删除水位失败: %v", err)
		}
		writeWatermarkForTest(t, c.Path(), 2, 2)

		reopened, err := Open(c.Path(), 5)
		if err != nil {
			t.Fatalf("重建后 Open() error = %v", err)
		}
		r, err := reopened.Reserve("deepseek-chat", "deepseek")
		if err != nil {
			t.Fatalf("重建后 Reserve() error = %v", err)
		}
		if r.Seq != 3 {
			t.Fatalf("重建后下一个序号应为 3，实际 %d", r.Seq)
		}
		if used, err := reopened.Used(); err != nil || used != 3 {
			t.Fatalf("重建后 Used() = %d, %v（应为 3）", used, err)
		}
		if lines := readFileLines(t, c.Path()); len(lines) != 3 {
			t.Fatalf("应有 3 条记录，实际 %d", len(lines))
		}
	})
}

// T7：水位 {0,0} 且 JSONL 不存在属合法状态，可继续登记。
func TestWatermarkZeroUsedWithMissingJSONLAllowed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	writeWatermarkForTest(t, path, 0, 0)
	c, err := Open(path, 5)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if used, err := c.Used(); err != nil || used != 0 {
		t.Fatalf("Used() = %d, %v（应为 0）", used, err)
	}
	mustBeAbsent(t, path)
	r, err := c.Reserve("deepseek-chat", "deepseek")
	if err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if r.Seq != 1 {
		t.Fatalf("首个预约序号应为 1，实际 %d", r.Seq)
	}
	wm, err := c.readWatermark()
	if err != nil || wm == nil || wm.MaxSeq != 1 || wm.Used != 1 {
		t.Fatalf("水位应推进为 {1,1}，实际 %+v, %v", wm, err)
	}
}

// T8：水位存在但 JSONL 缺失仍按既有语义报 ErrRollback，不得被 D1 误判。
func TestWatermarkPresentJSONLMissingRollback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calls.jsonl")
	writeWatermarkForTest(t, path, 2, 2)
	wmHash := fileSHA256(t, path+watermarkSuffix)

	_, err := Open(path, 5)
	if !errors.Is(err, ErrRollback) {
		t.Fatalf("Open() 应返回 ErrRollback，实际 %v", err)
	}
	if errors.Is(err, ErrWatermarkMissing) {
		t.Fatalf("ErrRollback 不应同时是 ErrWatermarkMissing")
	}
	if got := fileSHA256(t, path+watermarkSuffix); got != wmHash {
		t.Fatalf("水位文件不得被改写: %s != %s", got, wmHash)
	}
	mustBeAbsent(t, path)
	if names := listDir(t, dir); len(names) != 1 || names[0] != "calls.jsonl.watermark" {
		t.Fatalf("目录不应出现锁文件，实际 %v", names)
	}
}
