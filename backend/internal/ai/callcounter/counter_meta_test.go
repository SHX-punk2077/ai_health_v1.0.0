package callcounter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReserveWithMetaPersistsFields 验证 S3-F-001 新增的关联字段真实落盘。
func TestReserveWithMetaPersistsFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calls.jsonl")
	c, err := Open(path, 5)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	meta := Meta{BusinessRequestID: "br-meta-1", AttemptKind: "initial"}
	res, err := c.ReserveWithMeta("deepseek-flash", "deepseek", meta)
	if err != nil {
		t.Fatalf("ReserveWithMeta: %v", err)
	}
	if res.BusinessRequestID != meta.BusinessRequestID || res.AttemptKind != meta.AttemptKind {
		t.Fatalf("Reservation 未回填 meta: %+v", res)
	}
	if err := c.Complete(res, Result{Status: StatusSuccess}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	entries, err := c.Entries()
	if err != nil {
		t.Fatalf("Entries: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("记录数=%d, want 2", len(entries))
	}
	if entries[0].Kind != KindReserved {
		t.Fatalf("首行 kind=%q", entries[0].Kind)
	}
	if entries[0].BusinessRequestID != "br-meta-1" || entries[0].AttemptKind != "initial" {
		t.Fatalf("reserved 行关联字段异常: %+v", entries[0])
	}
	if entries[1].BusinessRequestID != "br-meta-1" || entries[1].AttemptKind != "initial" {
		t.Fatalf("result 行应继承关联字段: %+v", entries[1])
	}
}

// TestOldFormatWithoutMetaStillReadable 验证旧 JSONL（无新增字段）仍可打开、
// 已用额度不变、可继续预登记：即只做向后兼容扩展，未改持久化协议。
func TestOldFormatWithoutMetaStillReadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calls.jsonl")
	c, err := Open(path, 5)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	res, err := c.ReserveWithMeta("deepseek-flash", "deepseek", Meta{BusinessRequestID: "br-old", AttemptKind: "repair"})
	if err != nil {
		t.Fatalf("ReserveWithMeta: %v", err)
	}
	if err := c.Complete(res, Result{Status: StatusSuccess}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	// 模拟旧版本写出的行：删掉两个新增可选字段后仍应可读。
	legacy := strings.ReplaceAll(string(raw), `"businessRequestId":"br-old",`, "")
	legacy = strings.ReplaceAll(legacy, `"attemptKind":"repair",`, "")
	if legacy == string(raw) {
		t.Fatal("测试前提不成立：未从行内删除新增字段")
	}
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	reopened, err := Open(path, 5)
	if err != nil {
		t.Fatalf("旧格式文件必须仍可打开: %v", err)
	}
	used, err := reopened.Used()
	if err != nil {
		t.Fatalf("Used: %v", err)
	}
	if used != 1 {
		t.Fatalf("旧格式文件已用额度=%d, want 1", used)
	}
	res2, err := reopened.Reserve("deepseek-flash", "deepseek")
	if err != nil {
		t.Fatalf("旧格式文件上继续 Reserve: %v", err)
	}
	if res2.Used != 2 {
		t.Fatalf("续用后 Used=%d, want 2", res2.Used)
	}
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatalf("Entries: %v", err)
	}
	if entries[0].BusinessRequestID != "" || entries[0].AttemptKind != "" {
		t.Fatalf("旧记录不应被补造字段: %+v", entries[0])
	}
	if entries[2].BusinessRequestID != "" || entries[2].AttemptKind != "" {
		t.Fatalf("空 Meta 不应写入字段: %+v", entries[2])
	}
}

// TestReserveWithMetaValidation 校验 meta 长度上限，防止日志被超长外部输入污染。
func TestReserveWithMetaValidation(t *testing.T) {
	c := newTestCounter(t, 5)
	_, err := c.ReserveWithMeta("m", "p", Meta{BusinessRequestID: strings.Repeat("x", maxBusinessRequestIDLen+1)})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("超长 businessRequestId 应报 ErrInvalid, 实际 %v", err)
	}
	_, err = c.ReserveWithMeta("m", "p", Meta{AttemptKind: strings.Repeat("y", maxAttemptKindLen+1)})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("超长 attemptKind 应报 ErrInvalid, 实际 %v", err)
	}
	if _, err := c.ReserveWithMeta("", "p", Meta{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("空 model 应报 ErrInvalid, 实际 %v", err)
	}
}
