package main

// 恢复演练验证器（S3-C-002 阶段 A）。
//
// 设计目标：让「最终运行的验证器」可追溯到唯一明确的源码版本、构建命令、
// 构建环境和源码 SHA-256，并且把判定过程与数据证据分层输出。
//
// 本文件刻意不 import ai_health/internal/ai/callcounter：
// 验证器应独立实现 JSONL / watermark 校验，避免复用被测实现导致「同一个 bug
// 两边同时通过」，也避免像旧验证器那样调用 callcounter.Open 而对演练目录
// 写入水位前滚（那会改变证据文件）。

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	verifierSchemaVersion = 1

	// 退出码是验证器对外契约的一部分，runner 与文档必须使用同一映射。
	exitOK              = 0 // 全部检查通过
	exitDataCheckFailed = 1 // 数据一致性检查失败
	exitInputError      = 2 // 输入、文件或配置错误
	exitExecError       = 3 // 验证器执行异常（输出/内部错误）
)

// 以下变量由构建命令通过 -ldflags -X 注入；默认值故意不可信，
// 未正确注入时 provenance_* 检查会失败，避免「裸编译」的 EXE 冒充可追溯产物。
var (
	verifierVersion = "s3c002verify/1"
	sourceRevision  = "unknown"
	sourceSha256    = "unknown"
	buildTime       = "unknown"
)

// Options 是验证器一次运行的输入。Expected* 为可选的期望值：空串或负数表示不比对，
// 只记录实测值；字节数期望值 0 也视为不比对（演练场景 JSONL 必非空）。
type Options struct {
	DrillDir string
	// Limit 是计数器额度上限，必须与建立演练副本时使用的一致。
	Limit int

	ExpectedUsed            int64
	ExpectedMaxSeq          int64
	ExpectedJSONLSha256     string
	ExpectedJSONLBytes      int64
	ExpectedWatermarkSha256 string
	ExpectedWatermarkBytes  int64
	ExpectedBinarySha256    string
}

// Check 是一条具名判定，便于审计逐项追溯。
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Result 是验证器的机器可读输出。stdout 只输出这一个 JSON 对象。
type Result struct {
	SchemaVersion   int    `json:"schemaVersion"`
	VerifierVersion string `json:"verifierVersion"`
	SourceRevision  string `json:"sourceRevision"`
	SourceSha256    string `json:"sourceSha256"`
	BuildTime       string `json:"buildTime"`
	GoVersion       string `json:"goVersion"`
	BinaryPath      string `json:"binaryPath"`
	BinarySha256    string `json:"binarySha256"`

	DrillDir      string `json:"drillDir"`
	JSONLPath     string `json:"jsonlPath"`
	WatermarkPath string `json:"watermarkPath"`
	LockPath      string `json:"lockPath"`
	Limit         int    `json:"limit"`

	JSONLBytes      int64  `json:"jsonlBytes"`
	JSONLSha256     string `json:"jsonlSha256"`
	WatermarkBytes  int64  `json:"watermarkBytes"`
	WatermarkSha256 string `json:"watermarkSha256"`

	LineCount      int    `json:"lineCount"`
	TailTerminated bool   `json:"tailTerminated"`
	ParseOK        bool   `json:"parseOk"`
	RecordCount    int    `json:"recordCount"`
	ReservedCount  int    `json:"reservedCount"`
	ResultCount    int    `json:"resultCount"`
	RecordMaxSeq   uint64 `json:"recordMaxSeq"`

	Used      int `json:"used"`
	Remaining int `json:"remaining"`

	WatermarkUsed       int    `json:"watermarkUsed"`
	WatermarkMaxSeq     uint64 `json:"watermarkMaxSeq"`
	WatermarkChecksumOK bool   `json:"watermarkChecksumOk"`

	DuplicateCallIDs      []string `json:"duplicateCallIds,omitempty"`
	DuplicateSeqs         []uint64 `json:"duplicateSeqs,omitempty"`
	OrphanResults         []string `json:"orphanResults,omitempty"`
	UnmatchedReservations []string `json:"unmatchedReservations,omitempty"`
	SeqGaps               []string `json:"seqGaps,omitempty"`

	PairingOK               bool `json:"pairingOk"`
	SeqContinuous           bool `json:"seqContinuous"`
	WatermarkMatchesRecords bool `json:"watermarkMatchesRecords"`
	LockExistsAfter         bool `json:"lockExistsAfter"`

	Checks   []Check `json:"checks"`
	AllOK    bool    `json:"allOk"`
	ExitCode int     `json:"exitCode"`
	Error    string  `json:"error,omitempty"`
}

// record 与 callcounter.Record 的 JSON 字段保持一致，但独立定义，避免复用它。
type record struct {
	Kind             string `json:"kind"`
	CallID           string `json:"callId"`
	Seq              uint64 `json:"seq"`
	TS               string `json:"ts"`
	Model            string `json:"model,omitempty"`
	Provider         string `json:"provider,omitempty"`
	Status           string `json:"status"`
	HTTPStatus       int    `json:"httpStatus,omitempty"`
	LatencyMS        int64  `json:"latencyMs,omitempty"`
	PromptTokens     *int   `json:"promptTokens,omitempty"`
	CompletionTokens *int   `json:"completionTokens,omitempty"`
	UsageVerified    bool   `json:"usageVerified"`
	FinishReason     string `json:"finishReason,omitempty"`
	ParseOK          bool   `json:"parseOk"`
	ErrorKind        string `json:"errorKind,omitempty"`
}

type watermark struct {
	MaxSeq   uint64 `json:"maxSeq"`
	Used     int    `json:"used"`
	Checksum string `json:"checksum"`
}

// watermarkChecksum 与计数器实现的算法一致，但在此独立实现并单独校验。
func watermarkChecksum(wm watermark) string {
	sum := sha256.Sum256([]byte("maxSeq=" + strconv.FormatUint(wm.MaxSeq, 10) +
		";used=" + strconv.Itoa(wm.Used)))
	return hex.EncodeToString(sum[:])
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		case c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}

func selfBinary() (path, digest string) {
	p, err := os.Executable()
	if err != nil {
		return "", ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return p, ""
	}
	return p, sha256Hex(b)
}

// Verify 执行一次完整判定，返回机器可读结果；不修改演练目录内任何文件。
func Verify(opts Options) Result {
	res := Result{
		SchemaVersion:   verifierSchemaVersion,
		VerifierVersion: verifierVersion,
		SourceRevision:  sourceRevision,
		SourceSha256:    sourceSha256,
		BuildTime:       buildTime,
		GoVersion:       runtime.Version(),
		DrillDir:        opts.DrillDir,
		Limit:           opts.Limit,
	}
	res.BinaryPath, res.BinarySha256 = selfBinary()

	checks := make([]Check, 0, 40)
	add := func(name string, ok bool, detail string) {
		checks = append(checks, Check{Name: name, OK: ok, Detail: detail})
	}

	// 构建溯源：没有注入元数据的 EXE 不允许被当作可追溯验证器使用。
	add("provenance_version", strings.TrimSpace(verifierVersion) != "", verifierVersion)
	add("provenance_source_revision", strings.TrimSpace(sourceRevision) != "" && sourceRevision != "unknown", sourceRevision)
	add("provenance_source_sha256", isHex64(sourceSha256), sourceSha256)
	if buildTime == "unknown" {
		add("provenance_build_time", false, "未注入构建时间")
	} else if _, err := time.Parse(time.RFC3339, buildTime); err != nil {
		add("provenance_build_time", false, "构建时间不是 RFC3339："+buildTime)
	} else {
		add("provenance_build_time", true, buildTime)
	}
	add("provenance_binary_sha256", isHex64(res.BinarySha256), res.BinarySha256)
	if strings.TrimSpace(opts.ExpectedBinarySha256) != "" {
		add("provenance_binary_sha256_expected", strings.EqualFold(res.BinarySha256, opts.ExpectedBinarySha256), res.BinarySha256)
	}

	// 输入检查。缺失输入属于配置/文件错误，用退出码 2。
	if strings.TrimSpace(opts.DrillDir) == "" {
		add("input_drill_dir", false, "演练目录为空")
		return finalize(res, checks, exitInputError)
	}
	info, err := os.Stat(opts.DrillDir)
	if err != nil {
		add("input_drill_dir", false, "演练目录不可访问："+err.Error())
		return finalize(res, checks, exitInputError)
	}
	if !info.IsDir() {
		add("input_drill_dir", false, "演练路径不是目录")
		return finalize(res, checks, exitInputError)
	}
	add("input_drill_dir", true, opts.DrillDir)

	if opts.Limit <= 0 {
		add("input_limit", false, fmt.Sprintf("limit=%d 必须大于 0", opts.Limit))
		return finalize(res, checks, exitInputError)
	}
	add("input_limit", true, strconv.Itoa(opts.Limit))

	jsonlPath := filepath.Join(opts.DrillDir, "step5_s3_calls.jsonl")
	wmPath := jsonlPath + ".watermark"
	lockPath := jsonlPath + ".lock"
	res.JSONLPath, res.WatermarkPath, res.LockPath = jsonlPath, wmPath, lockPath

	jsonl, err := os.ReadFile(jsonlPath)
	if err != nil {
		add("jsonl_readable", false, "读取 JSONL 失败："+err.Error())
		return finalize(res, checks, exitInputError)
	}
	res.JSONLBytes = int64(len(jsonl))
	res.JSONLSha256 = sha256Hex(jsonl)
	add("jsonl_readable", true, strconv.Itoa(len(jsonl))+" bytes")

	wmBytes, err := os.ReadFile(wmPath)
	if err != nil {
		add("watermark_readable", false, "读取 watermark 失败："+err.Error())
		return finalize(res, checks, exitInputError)
	}
	res.WatermarkBytes = int64(len(wmBytes))
	res.WatermarkSha256 = sha256Hex(wmBytes)
	add("watermark_readable", true, strconv.Itoa(len(wmBytes))+" bytes")

	if opts.ExpectedJSONLSha256 != "" {
		add("jsonl_sha256_expected", strings.EqualFold(res.JSONLSha256, opts.ExpectedJSONLSha256), res.JSONLSha256)
	}
	if opts.ExpectedJSONLBytes > 0 {
		add("jsonl_bytes_expected", res.JSONLBytes == opts.ExpectedJSONLBytes, strconv.FormatInt(res.JSONLBytes, 10))
	}
	if opts.ExpectedWatermarkSha256 != "" {
		add("watermark_sha256_expected", strings.EqualFold(res.WatermarkSha256, opts.ExpectedWatermarkSha256), res.WatermarkSha256)
	}
	if opts.ExpectedWatermarkBytes > 0 {
		add("watermark_bytes_expected", res.WatermarkBytes == opts.ExpectedWatermarkBytes, strconv.FormatInt(res.WatermarkBytes, 10))
	}

	// JSONL 结构解析。
	res.TailTerminated = len(jsonl) > 0 && jsonl[len(jsonl)-1] == '\n'
	parts := bytes.Split(jsonl, []byte{'\n'})
	if len(parts) > 0 && len(parts[len(parts)-1]) == 0 {
		parts = parts[:len(parts)-1]
	}
	res.LineCount = len(parts)
	parseOK := true
	var parseDetail string
	records := make([]record, 0, len(parts))
	for i, raw := range parts {
		if len(bytes.TrimSpace(raw)) == 0 {
			parseOK = false
			parseDetail = fmt.Sprintf("第 %d 行为空行", i+1)
			continue
		}
		var rec record
		if err := json.Unmarshal(raw, &rec); err != nil {
			parseOK = false
			parseDetail = fmt.Sprintf("第 %d 行不是合法 record JSON：%v", i+1, err)
			continue
		}
		if err := validateRecord(rec); err != nil {
			parseOK = false
			parseDetail = fmt.Sprintf("第 %d 行字段非法：%v", i+1, err)
			continue
		}
		records = append(records, rec)
	}
	res.ParseOK = parseOK
	add("jsonl_tail_terminated", res.TailTerminated, "文件末尾必须有换行")
	add("jsonl_parse_ok", parseOK, parseDetail)

	res.RecordCount = len(records)
	reservedByCall := map[string]record{}
	reservedBySeq := map[uint64]string{}
	resultByCall := map[string]record{}
	dupCalls := map[string]struct{}{}
	dupSeqs := map[uint64]struct{}{}
	reservedCount := 0
	resultCount := 0
	recordMaxSeq := uint64(0)
	reservedOrder := make([]uint64, 0)
	for _, rec := range records {
		switch rec.Kind {
		case "reserved":
			reservedCount++
			if _, ok := reservedByCall[rec.CallID]; ok {
				dupCalls[rec.CallID] = struct{}{}
			} else {
				reservedByCall[rec.CallID] = rec
				reservedOrder = append(reservedOrder, rec.Seq)
			}
			if _, ok := reservedBySeq[rec.Seq]; ok {
				dupSeqs[rec.Seq] = struct{}{}
			} else {
				reservedBySeq[rec.Seq] = rec.CallID
			}
			if rec.Seq > recordMaxSeq {
				recordMaxSeq = rec.Seq
			}
		case "result":
			resultCount++
			if _, ok := resultByCall[rec.CallID]; ok {
				dupCalls[rec.CallID] = struct{}{}
			} else {
				resultByCall[rec.CallID] = rec
			}
		}
	}
	res.ReservedCount = reservedCount
	res.ResultCount = resultCount
	res.RecordMaxSeq = recordMaxSeq

	orphanResults := make([]string, 0)
	for callID, r := range resultByCall {
		rv, ok := reservedByCall[callID]
		if !ok || rv.Seq != r.Seq {
			orphanResults = append(orphanResults, callID)
		}
	}
	unmatchedReservations := make([]string, 0)
	for callID, rv := range reservedByCall {
		r, ok := resultByCall[callID]
		if !ok || r.Seq != rv.Seq {
			unmatchedReservations = append(unmatchedReservations, callID)
		}
	}
	sort.Strings(orphanResults)
	sort.Strings(unmatchedReservations)
	dupCallList := make([]string, 0, len(dupCalls))
	for c := range dupCalls {
		dupCallList = append(dupCallList, c)
	}
	sort.Strings(dupCallList)
	dupSeqList := make([]uint64, 0, len(dupSeqs))
	for s := range dupSeqs {
		dupSeqList = append(dupSeqList, s)
	}
	sort.Slice(dupSeqList, func(i, j int) bool { return dupSeqList[i] < dupSeqList[j] })

	res.DuplicateCallIDs = dupCallList
	res.DuplicateSeqs = dupSeqList
	res.OrphanResults = orphanResults
	res.UnmatchedReservations = unmatchedReservations
	res.PairingOK = len(orphanResults) == 0 && len(unmatchedReservations) == 0 && len(dupCallList) == 0
	add("pairing_complete", res.PairingOK, fmt.Sprintf("orphan=%d unmatched=%d duplicateCallIds=%d", len(orphanResults), len(unmatchedReservations), len(dupCallList)))

	// reserved seq 必须严格 +1 递增（允许起始值不是 1，历史额度已使用过）。
	seqContinuous := true
	gaps := make([]string, 0)
	for i := 1; i < len(reservedOrder); i++ {
		if reservedOrder[i] != reservedOrder[i-1]+1 {
			seqContinuous = false
			gaps = append(gaps, fmt.Sprintf("%d->%d", reservedOrder[i-1], reservedOrder[i]))
		}
	}
	if len(dupSeqList) > 0 {
		seqContinuous = false
		gaps = append(gaps, fmt.Sprintf("duplicate seqs %v", dupSeqList))
	}
	res.SeqContinuous = seqContinuous
	res.SeqGaps = gaps
	add("reserved_seq_continuous", seqContinuous, strings.Join(gaps, ", "))

	// 水位文件解析与独立校验。
	var wm watermark
	wmParseOK := true
	var wmParseDetail string
	if err := json.Unmarshal(wmBytes, &wm); err != nil {
		wmParseOK = false
		wmParseDetail = "watermark 不是合法 JSON：" + err.Error()
	}
	res.WatermarkUsed = wm.Used
	res.WatermarkMaxSeq = wm.MaxSeq
	res.WatermarkChecksumOK = wmParseOK && wm.Checksum == watermarkChecksum(wm)
	add("watermark_parse_ok", wmParseOK, wmParseDetail)
	add("watermark_checksum_ok", res.WatermarkChecksumOK, wm.Checksum)

	res.Used = len(reservedByCall)
	res.Remaining = opts.Limit - res.Used
	res.WatermarkMatchesRecords = wmParseOK && wm.MaxSeq == recordMaxSeq && wm.Used == reservedCount
	add("watermark_matches_records", res.WatermarkMatchesRecords, fmt.Sprintf("watermark={maxSeq:%d,used:%d} records={maxSeq:%d,reserved:%d}", wm.MaxSeq, wm.Used, recordMaxSeq, reservedCount))

	add("used_within_limit", res.Used >= 0 && res.Used <= opts.Limit, fmt.Sprintf("used=%d limit=%d", res.Used, opts.Limit))
	add("remaining_non_negative", res.Remaining >= 0, fmt.Sprintf("remaining=%d", res.Remaining))
	if opts.ExpectedUsed >= 0 {
		add("used_expected", int64(res.Used) == opts.ExpectedUsed, fmt.Sprintf("used=%d expected=%d", res.Used, opts.ExpectedUsed))
	}
	if opts.ExpectedMaxSeq >= 0 {
		add("max_seq_expected", int64(recordMaxSeq) == opts.ExpectedMaxSeq, fmt.Sprintf("maxSeq=%d expected=%d", recordMaxSeq, opts.ExpectedMaxSeq))
	}

	// 演练副本不应残留 lock 文件（有则说明复制时计数器仍在写入或进程未退出）。
	_, lockErr := os.Stat(lockPath)
	res.LockExistsAfter = lockErr == nil
	add("lock_absent", !res.LockExistsAfter, lockPath)

	return finalize(res, checks, exitOK)
}

func validateRecord(rec record) error {
	if rec.CallID == "" {
		return errors.New("callId 为空")
	}
	if rec.Seq == 0 {
		return errors.New("seq 为 0")
	}
	if _, err := time.Parse(time.RFC3339Nano, rec.TS); err != nil {
		return fmt.Errorf("ts 不是 RFC3339Nano：%q", rec.TS)
	}
	switch rec.Kind {
	case "reserved":
		if rec.Status != "reserved" {
			return fmt.Errorf("reserved 记录 status=%q", rec.Status)
		}
		if rec.Model == "" || rec.Provider == "" {
			return errors.New("reserved 记录缺少 model/provider")
		}
	case "result":
		switch rec.Status {
		case "success", "failed", "unknown":
		default:
			return fmt.Errorf("result 记录 status=%q 非法", rec.Status)
		}
	default:
		return fmt.Errorf("kind=%q 未知", rec.Kind)
	}
	return nil
}

// finalize 汇总 checks、计算 allOk 与最终退出码。dataExitCode 为早期失败时的建议退出码。
func finalize(res Result, checks []Check, dataExitCode int) Result {
	res.Checks = checks
	all := true
	for _, c := range checks {
		if !c.OK {
			all = false
			break
		}
	}
	res.AllOK = all && res.Error == ""
	switch {
	case res.Error != "":
		res.ExitCode = exitExecError
	case res.AllOK:
		res.ExitCode = exitOK
	default:
		res.ExitCode = dataExitCode
		if res.ExitCode == exitOK {
			res.ExitCode = exitDataCheckFailed
		}
	}
	return res
}
