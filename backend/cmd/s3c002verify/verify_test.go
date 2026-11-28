package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai_health/internal/ai/callcounter"
)

const testLimit = 200

func setTestProvenance(t *testing.T) {
	t.Helper()
	oldVersion, oldRevision, oldSha, oldBuild := verifierVersion, sourceRevision, sourceSha256, buildTime
	t.Cleanup(func() {
		verifierVersion, sourceRevision, sourceSha256, buildTime = oldVersion, oldRevision, oldSha, oldBuild
	})
	verifierVersion = "s3c002verify/test"
	sourceRevision = "test-revision"
	sourceSha256 = strings.Repeat("a", 64)
	buildTime = time.Now().UTC().Format(time.RFC3339)
}

func newHealthyDrill(t *testing.T, calls int) (dir string, used int64, maxSeq int64) {
	t.Helper()
	dir = t.TempDir()
	jsonlPath := filepath.Join(dir, "step5_s3_calls.jsonl")
	c, err := callcounter.Open(jsonlPath, testLimit)
	if err != nil {
		t.Fatalf("callcounter.Open: %v", err)
	}
	pt, ct := 12, 2
	for i := 0; i < calls; i++ {
		resv, err := c.Reserve("deepseek-flash", "deepseek")
		if err != nil {
			t.Fatalf("Reserve: %v", err)
		}
		if err := c.Complete(resv, callcounter.Result{
			Status:           callcounter.StatusSuccess,
			HTTPStatus:       200,
			LatencyMS:        375,
			PromptTokens:     &pt,
			CompletionTokens: &ct,
			UsageVerified:    true,
			FinishReason:     "stop",
			ParseOK:          true,
		}); err != nil {
			t.Fatalf("Complete: %v", err)
		}
		used = int64(resv.Used)
		maxSeq = int64(resv.Seq)
	}
	return dir, used, maxSeq
}

func findCheck(res Result, name string) (Check, bool) {
	for _, c := range res.Checks {
		if c.Name == name {
			return c, true
		}
	}
	return Check{}, false
}

func requireCheck(t *testing.T, res Result, name string, want bool) {
	t.Helper()
	c, ok := findCheck(res, name)
	if !ok {
		t.Fatalf("缺少检查项 %q", name)
	}
	if c.OK != want {
		t.Fatalf("检查项 %q: got ok=%v want %v (detail=%q)", name, c.OK, want, c.Detail)
	}
}

func requireAllOK(t *testing.T, res Result) {
	t.Helper()
	if !res.AllOK {
		var failed []string
		for _, c := range res.Checks {
			if !c.OK {
				failed = append(failed, c.Name+"="+c.Detail)
			}
		}
		t.Fatalf("期望 allOk=true，实际 false exit=%d failed=%v", res.ExitCode, failed)
	}
	if res.ExitCode != exitOK {
		t.Fatalf("期望 exitCode=0，实际 %d", res.ExitCode)
	}
}

// --- 人工构造 fixture ---

func mkReserved(callID string, seq uint64) record {
	return record{
		Kind:     "reserved",
		CallID:   callID,
		Seq:      seq,
		TS:       time.Now().UTC().Format(time.RFC3339Nano),
		Model:    "deepseek-flash",
		Provider: "deepseek",
		Status:   "reserved",
	}
}

func mkResult(callID string, seq uint64) record {
	return record{
		Kind:          "result",
		CallID:        callID,
		Seq:           seq,
		TS:            time.Now().UTC().Format(time.RFC3339Nano),
		Status:        "success",
		HTTPStatus:    200,
		LatencyMS:     375,
		UsageVerified: true,
		ParseOK:       true,
	}
}

func writeFixture(t *testing.T, dir string, recs []record, wm watermark) {
	t.Helper()
	var buf bytes.Buffer
	for _, rec := range recs {
		b, err := json.Marshal(rec)
		if err != nil {
			t.Fatalf("marshal record: %v", err)
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	jsonlPath := filepath.Join(dir, "step5_s3_calls.jsonl")
	if err := os.WriteFile(jsonlPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("写 JSONL: %v", err)
	}
	if wm.Checksum == "" {
		wm.Checksum = watermarkChecksum(wm)
	}
	wmBytes, err := json.Marshal(wm)
	if err != nil {
		t.Fatalf("marshal watermark: %v", err)
	}
	if err := os.WriteFile(jsonlPath+".watermark", wmBytes, 0o600); err != nil {
		t.Fatalf("写 watermark: %v", err)
	}
}

func readJSONL(t *testing.T, dir string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "step5_s3_calls.jsonl"))
	if err != nil {
		t.Fatalf("读 JSONL: %v", err)
	}
	return b
}

func writeRawJSONL(t *testing.T, dir string, b []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "step5_s3_calls.jsonl"), b, 0o600); err != nil {
		t.Fatalf("写 JSONL: %v", err)
	}
}

// --- 正常路径 ---

func TestVerifyHealthyDrillPasses(t *testing.T) {
	setTestProvenance(t)
	dir, used, maxSeq := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedUsed: used, ExpectedMaxSeq: maxSeq})
	requireAllOK(t, res)
	if res.Used != 1 || res.Remaining != testLimit-1 || res.RecordMaxSeq != 1 {
		t.Fatalf("计数不正确：used=%d remaining=%d maxSeq=%d", res.Used, res.Remaining, res.RecordMaxSeq)
	}
	if len(res.DuplicateSeqs) != 0 || len(res.OrphanResults) != 0 || len(res.UnmatchedReservations) != 0 {
		t.Fatalf("健康数据不应有异常项：dupSeq=%v orphan=%v unmatched=%v", res.DuplicateSeqs, res.OrphanResults, res.UnmatchedReservations)
	}
}

func TestVerifyTwoCallHealthyDrillPasses(t *testing.T) {
	setTestProvenance(t)
	dir, used, maxSeq := newHealthyDrill(t, 2)
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedUsed: used, ExpectedMaxSeq: maxSeq})
	requireAllOK(t, res)
	if res.ReservedCount != 2 || res.ResultCount != 2 || res.Used != 2 || res.RecordMaxSeq != 2 {
		t.Fatalf("两笔调用计数不正确：reserved=%d result=%d used=%d maxSeq=%d", res.ReservedCount, res.ResultCount, res.Used, res.RecordMaxSeq)
	}
}

func TestVerifyExpectedHashesPass(t *testing.T) {
	setTestProvenance(t)
	dir, used, maxSeq := newHealthyDrill(t, 1)
	jsonl := readJSONL(t, dir)
	wm := mustReadFile(t, filepath.Join(dir, "step5_s3_calls.jsonl.watermark"))
	res := Verify(Options{
		DrillDir:                dir,
		Limit:                   testLimit,
		ExpectedUsed:            used,
		ExpectedMaxSeq:          maxSeq,
		ExpectedJSONLSha256:     sha256Hex(jsonl),
		ExpectedJSONLBytes:      int64(len(jsonl)),
		ExpectedWatermarkSha256: sha256Hex(wm),
		ExpectedWatermarkBytes:  int64(len(wm)),
	})
	requireAllOK(t, res)
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s: %v", path, err)
	}
	return b
}

// --- 哈希/字节数比对失败 ---

func TestVerifyJSONLShaMismatchFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedJSONLSha256: strings.Repeat("f", 64)})
	requireCheck(t, res, "jsonl_sha256_expected", false)
	if res.AllOK || res.ExitCode != exitDataCheckFailed {
		t.Fatalf("哈希不匹配必须失败：allOk=%v exit=%d", res.AllOK, res.ExitCode)
	}
}

func TestVerifyJSONLBytesMismatchFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedJSONLBytes: 1})
	requireCheck(t, res, "jsonl_bytes_expected", false)
	if res.AllOK {
		t.Fatal("字节数不匹配必须失败")
	}
}

func TestVerifyWatermarkShaMismatchFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedWatermarkSha256: strings.Repeat("f", 64)})
	requireCheck(t, res, "watermark_sha256_expected", false)
	if res.AllOK {
		t.Fatal("watermark 哈希不匹配必须失败")
	}
}

// --- 输入错误 ---

func TestVerifyMissingDrillDirExit2(t *testing.T) {
	setTestProvenance(t)
	res := Verify(Options{DrillDir: filepath.Join(t.TempDir(), "not-exist"), Limit: testLimit})
	requireCheck(t, res, "input_drill_dir", false)
	if res.AllOK || res.ExitCode != exitInputError {
		t.Fatalf("目录缺失应为输入错误：allOk=%v exit=%d", res.AllOK, res.ExitCode)
	}
}

func TestVerifyMissingJSONLExit2(t *testing.T) {
	setTestProvenance(t)
	dir := t.TempDir()
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "jsonl_readable", false)
	if res.AllOK || res.ExitCode != exitInputError {
		t.Fatalf("JSONL 缺失应为输入错误：allOk=%v exit=%d", res.AllOK, res.ExitCode)
	}
}

func TestVerifyMissingWatermarkExit2(t *testing.T) {
	setTestProvenance(t)
	dir, used, maxSeq := newHealthyDrill(t, 1)
	if err := os.Remove(filepath.Join(dir, "step5_s3_calls.jsonl.watermark")); err != nil {
		t.Fatalf("删除 watermark: %v", err)
	}
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedUsed: used, ExpectedMaxSeq: maxSeq})
	requireCheck(t, res, "watermark_readable", false)
	if res.AllOK || res.ExitCode != exitInputError {
		t.Fatalf("watermark 缺失应为输入错误：allOk=%v exit=%d", res.AllOK, res.ExitCode)
	}
}

func TestVerifyInvalidLimitExit2(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: 0})
	requireCheck(t, res, "input_limit", false)
	if res.AllOK || res.ExitCode != exitInputError {
		t.Fatalf("limit=0 应为输入错误：allOk=%v exit=%d", res.AllOK, res.ExitCode)
	}
}

// --- JSONL 结构损坏 ---

func TestVerifyIncompleteJSONLTailFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	b := readJSONL(t, dir)
	b = b[:len(b)-1] // 去掉末尾换行
	writeRawJSONL(t, dir, b)
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "jsonl_tail_terminated", false)
	if res.AllOK {
		t.Fatal("不完整尾部必须失败")
	}
}

func TestVerifyCorruptJSONLineFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	b := append(readJSONL(t, dir), []byte("{not-json}\n")...)
	writeRawJSONL(t, dir, b)
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "jsonl_parse_ok", false)
	if res.AllOK {
		t.Fatal("非法 JSON 行必须失败")
	}
}

// --- 配对/唯一性损坏 ---

func TestVerifyOrphanResultFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	raw := readJSONL(t, dir)
	raw = append(raw, []byte(mustJSONLine(t, mkResult("s3a-000099-deadbeef", 99)))...)
	writeRawJSONL(t, dir, raw)
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "pairing_complete", false)
	if res.AllOK {
		t.Fatal("孤儿 result 必须失败")
	}
	if len(res.OrphanResults) != 1 {
		t.Fatalf("孤儿 result 数量不正确：%v", res.OrphanResults)
	}
}

func mustJSONLine(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return append(b, '\n')
}

func TestVerifyDuplicateSeqFails(t *testing.T) {
	setTestProvenance(t)
	dir := t.TempDir()
	recs := []record{
		mkReserved("call-a", 1), mkResult("call-a", 1),
		mkReserved("call-b", 1), mkResult("call-b", 1),
	}
	writeFixture(t, dir, recs, watermark{MaxSeq: 1, Used: 2})
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "reserved_seq_continuous", false)
	if res.AllOK {
		t.Fatal("重复 seq 必须失败")
	}
	if len(res.DuplicateSeqs) != 1 || res.DuplicateSeqs[0] != 1 {
		t.Fatalf("重复 seq 识别不正确：%v", res.DuplicateSeqs)
	}
}

func TestVerifySeqGapFails(t *testing.T) {
	setTestProvenance(t)
	dir := t.TempDir()
	recs := []record{
		mkReserved("call-a", 1), mkResult("call-a", 1),
		mkReserved("call-b", 3), mkResult("call-b", 3),
	}
	writeFixture(t, dir, recs, watermark{MaxSeq: 3, Used: 2})
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "reserved_seq_continuous", false)
	if len(res.SeqGaps) == 0 {
		t.Fatal("应记录 seq 缺口")
	}
	if res.AllOK {
		t.Fatal("seq 缺口必须失败")
	}
}

func TestVerifyDuplicateReservationFails(t *testing.T) {
	setTestProvenance(t)
	dir := t.TempDir()
	recs := []record{
		mkReserved("call-a", 1), mkReserved("call-a", 2), mkResult("call-a", 1),
	}
	writeFixture(t, dir, recs, watermark{MaxSeq: 2, Used: 2})
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "pairing_complete", false)
	if res.AllOK {
		t.Fatal("重复 reservation 必须失败")
	}
}

func TestVerifyDuplicateResultFails(t *testing.T) {
	setTestProvenance(t)
	dir := t.TempDir()
	recs := []record{
		mkReserved("call-a", 1), mkResult("call-a", 1), mkResult("call-a", 1),
	}
	writeFixture(t, dir, recs, watermark{MaxSeq: 1, Used: 1})
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "pairing_complete", false)
	if res.AllOK {
		t.Fatal("同一 reservation 的重复 result 必须失败")
	}
}

// --- 水位损坏 ---

func TestVerifyTamperedWatermarkChecksumFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	wmPath := filepath.Join(dir, "step5_s3_calls.jsonl.watermark")
	wmBytes := mustReadFile(t, wmPath)
	var wm watermark
	if err := json.Unmarshal(wmBytes, &wm); err != nil {
		t.Fatalf("解析 watermark: %v", err)
	}
	wm.Used = 0 // 改动字段但不更新 checksum
	b, _ := json.Marshal(wm)
	if err := os.WriteFile(wmPath, b, 0o600); err != nil {
		t.Fatalf("写 watermark: %v", err)
	}
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "watermark_checksum_ok", false)
	if res.AllOK {
		t.Fatal("被篡改的 watermark 必须失败")
	}
}

func TestVerifyWatermarkRollbackFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	wmPath := filepath.Join(dir, "step5_s3_calls.jsonl.watermark")
	rolledBack := watermark{MaxSeq: 0, Used: 0}
	rolledBack.Checksum = watermarkChecksum(rolledBack)
	b, _ := json.Marshal(rolledBack)
	if err := os.WriteFile(wmPath, b, 0o600); err != nil {
		t.Fatalf("写 watermark: %v", err)
	}
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "watermark_matches_records", false)
	if res.AllOK {
		t.Fatal("水位回退必须失败")
	}
}

// --- 期望值/锁 ---

func TestVerifyExpectedUsedMismatchFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedUsed: 5})
	requireCheck(t, res, "used_expected", false)
	if res.AllOK {
		t.Fatal("used 期望不匹配必须失败")
	}
}

func TestVerifyExpectedMaxSeqMismatchFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedMaxSeq: 5})
	requireCheck(t, res, "max_seq_expected", false)
	if res.AllOK {
		t.Fatal("maxSeq 期望不匹配必须失败")
	}
}

func TestVerifyLockPresentFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	if err := os.WriteFile(filepath.Join(dir, "step5_s3_calls.jsonl.lock"), []byte("lock"), 0o600); err != nil {
		t.Fatalf("写 lock: %v", err)
	}
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "lock_absent", false)
	if res.AllOK {
		t.Fatal("残留 lock 必须失败")
	}
}

// --- 不可变性与溯源 ---

func TestVerifyDoesNotMutateDrillDir(t *testing.T) {
	setTestProvenance(t)
	dir, used, maxSeq := newHealthyDrill(t, 1)
	jsonlPath := filepath.Join(dir, "step5_s3_calls.jsonl")
	beforeJSONL := mustReadFile(t, jsonlPath)
	beforeWM := mustReadFile(t, jsonlPath+".watermark")
	beforeEntries := dirEntries(t, dir)

	_ = Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedUsed: used, ExpectedMaxSeq: maxSeq})

	if !bytes.Equal(beforeJSONL, mustReadFile(t, jsonlPath)) {
		t.Fatal("验证器修改了 JSONL")
	}
	if !bytes.Equal(beforeWM, mustReadFile(t, jsonlPath+".watermark")) {
		t.Fatal("验证器修改了 watermark")
	}
	if got := dirEntries(t, dir); strings.Join(got, ",") != strings.Join(beforeEntries, ",") {
		t.Fatalf("验证器改变了演练目录内容：before=%v after=%v", beforeEntries, got)
	}
}

func dirEntries(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestVerifyProvenanceUnknownFails(t *testing.T) {
	setTestProvenance(t)
	verifierVersion = "s3c002verify/1"
	sourceRevision = "unknown"
	sourceSha256 = "unknown"
	buildTime = "unknown"
	dir, _, _ := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: testLimit})
	requireCheck(t, res, "provenance_source_revision", false)
	requireCheck(t, res, "provenance_source_sha256", false)
	requireCheck(t, res, "provenance_build_time", false)
	if res.AllOK || res.ExitCode != exitDataCheckFailed {
		t.Fatalf("未注入溯源信息必须失败：allOk=%v exit=%d", res.AllOK, res.ExitCode)
	}
}

func TestVerifyExpectedBinaryShaMismatchFails(t *testing.T) {
	setTestProvenance(t)
	dir, _, _ := newHealthyDrill(t, 1)
	res := Verify(Options{DrillDir: dir, Limit: testLimit, ExpectedBinarySha256: strings.Repeat("0", 64)})
	requireCheck(t, res, "provenance_binary_sha256_expected", false)
	if res.AllOK {
		t.Fatal("EXE 哈希不匹配必须失败")
	}
}
