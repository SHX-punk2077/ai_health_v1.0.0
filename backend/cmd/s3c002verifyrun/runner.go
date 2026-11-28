package main

// 恢复验证器运行器（S3-C-002 阶段 A）。
//
// 职责：在父进程中实际执行验证器 EXE，并把「实际退出码」与 stdout/stderr 作为
// 独立证据落盘。判定 PASS 的必要条件不是 allOk=true，而是：
//   1. 进程确实启动且未被超时终止；
//   2. 父进程通过 ProcessState.ExitCode() 捕获到真实退出码，且为 0；
//   3. stdout/stderr/退出码/结果四个证据文件全部成功保存；
//   4. stdout 中的机器可读报告可解析、allOk=true、自报退出码与真实退出码一致、
//      binarySha256 与本次实际执行的 EXE 哈希一致。

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	runnerSchemaVersion = 1

	// runner 退出码契约，文档与证据解析必须使用同一映射。
	runExitOK            = 0 // 验证器退出码 0 且全部证据保存成功
	runExitVerifyFailed  = 1 // 验证器判定失败 / 实际退出码非 0
	runExitInputError    = 2 // 输入或配置错误
	runExitExecError     = 3 // 验证器启动失败、输出不可解析等执行异常
	runExitEvidenceError = 4 // 证据文件保存失败
	runExitTimeout       = 5 // 验证器超时或被异常终止
)

const (
	verifierStdoutFile   = "verifier.stdout.txt"
	verifierStderrFile   = "verifier.stderr.txt"
	verifierExitCodeFile = "verifier.exitcode.json"
	runnerResultFile     = "runner.result.json"
)

// Options 是运行器一次执行的输入。
type Options struct {
	VerifierPath         string
	VerifierArgs         []string
	OutDir               string
	WorkingDir           string
	Timeout              time.Duration
	ExpectedBinarySha256 string
	Env                  []string

	// 以下钩子仅供测试注入失败路径；生产路径使用默认实现。
	OpenEvidenceFile func(path string) (io.WriteCloser, error)
	WriteJSONFile    func(path string, v any) error
	Now              func() time.Time
}

// Check 是一条具名判定。
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// verifierReport 只取 runner 需要核对的字段，其余字段由 verifier 自己的 JSON 保留。
type verifierReport struct {
	AllOK           bool   `json:"allOk"`
	ExitCode        int    `json:"exitCode"`
	BinarySha256    string `json:"binarySha256"`
	VerifierVersion string `json:"verifierVersion"`
	SourceRevision  string `json:"sourceRevision"`
	SourceSha256    string `json:"sourceSha256"`
	BuildTime       string `json:"buildTime"`
	GoVersion       string `json:"goVersion"`
	DrillDir        string `json:"drillDir"`
	JSONLSha256     string `json:"jsonlSha256"`
	WatermarkSha256 string `json:"watermarkSha256"`
	RecordMaxSeq    uint64 `json:"recordMaxSeq"`
	Used            int    `json:"used"`
	Remaining       int    `json:"remaining"`
	Error           string `json:"error,omitempty"`
}

// exitCodeEvidence 是独立保存的退出码证据，不依赖 stdout 可解析。
type exitCodeEvidence struct {
	SchemaVersion        int    `json:"schemaVersion"`
	ExitCode             int    `json:"exitCode"`
	ExitCodeSource       string `json:"exitCodeSource"`
	TimedOut             bool   `json:"timedOut"`
	StartTime            string `json:"startTime"`
	EndTime              string `json:"endTime"`
	DurationMS           int64  `json:"durationMs"`
	CommandLine          string `json:"commandLine"`
	WorkingDir           string `json:"workingDir"`
	VerifierPath         string `json:"verifierPath"`
	VerifierBinarySha256 string `json:"verifierBinarySha256"`
}

// Result 是运行器的机器可读结果，写入 outDir/runner.result.json。
type Result struct {
	SchemaVersion        int             `json:"schemaVersion"`
	VerifierPath         string          `json:"verifierPath"`
	VerifierBinarySha256 string          `json:"verifierBinarySha256"`
	VerifierArgs         []string        `json:"verifierArgs"`
	OutDir               string          `json:"outDir"`
	WorkingDir           string          `json:"workingDir"`
	CommandLine          string          `json:"commandLine"`
	StartTime            string          `json:"startTime"`
	EndTime              string          `json:"endTime"`
	DurationMS           int64           `json:"durationMs"`
	ExitCode             int             `json:"exitCode"`
	TimedOut             bool            `json:"timedOut"`
	StdoutPath           string          `json:"stdoutPath"`
	StderrPath           string          `json:"stderrPath"`
	ExitCodePath         string          `json:"exitCodePath"`
	ResultPath           string          `json:"resultPath"`
	StdoutBytes          int64           `json:"stdoutBytes"`
	StderrBytes          int64           `json:"stderrBytes"`
	StdoutSha256         string          `json:"stdoutSha256"`
	StderrSha256         string          `json:"stderrSha256"`
	VerifierReport       *verifierReport `json:"verifierReport,omitempty"`
	Checks               []Check         `json:"checks"`
	AllOK                bool            `json:"allOk"`
	RunnerExitCode       int             `json:"runnerExitCode"`
	Error                string          `json:"error,omitempty"`
}

type evidenceWriter struct {
	dst io.WriteCloser
	buf bytes.Buffer
	err error
	n   int64
}

func (w *evidenceWriter) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	w.n += int64(n)
	w.buf.Write(p[:n])
	if err != nil && w.err == nil {
		w.err = err
	}
	return n, err
}

func (w *evidenceWriter) Close() error {
	if err := w.dst.Close(); err != nil && w.err == nil {
		w.err = err
	}
	return w.err
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sha256File(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return sha256Hex(b), nil
}

func writeJSONFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o600)
}

func defaultOpenEvidenceFile(path string) (io.WriteCloser, error) {
	return os.Create(path)
}

// parseVerifierReport 从 stdout 中解析最后一个 JSON 对象（验证器只输出一行 JSON，
// 但兼容未来在 JSON 前后追加诊断文本的情况）。
func parseVerifierReport(stdout []byte) (*verifierReport, error) {
	lines := bytes.Split(stdout, []byte{'\n'})
	for i := len(lines) - 1; i >= 0; i-- {
		line := bytes.TrimSpace(lines[i])
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var rep verifierReport
		if err := json.Unmarshal(line, &rep); err != nil {
			continue
		}
		return &rep, nil
	}
	return nil, errors.New("stdout 中没有可解析的验证器 JSON 报告")
}

func commandLine(path string, args []string) string {
	quoted := make([]string, 0, len(args)+1)
	quoted = append(quoted, quoteArg(path))
	for _, a := range args {
		quoted = append(quoted, quoteArg(a))
	}
	return strings.Join(quoted, " ")
}

func quoteArg(s string) string {
	if s == "" {
		return "\"\""
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	return "\"" + strings.ReplaceAll(s, "\"", "\\\"") + "\""
}

// Run 执行验证器并保存全部证据。
func Run(opts Options) Result {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	openEvidence := opts.OpenEvidenceFile
	if openEvidence == nil {
		openEvidence = defaultOpenEvidenceFile
	}
	writeJSON := opts.WriteJSONFile
	if writeJSON == nil {
		writeJSON = writeJSONFile
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}

	res := Result{
		SchemaVersion: runnerSchemaVersion,
		VerifierPath:  opts.VerifierPath,
		VerifierArgs:  append([]string(nil), opts.VerifierArgs...),
		OutDir:        opts.OutDir,
		WorkingDir:    opts.WorkingDir,
	}
	if res.WorkingDir == "" {
		if wd, err := os.Getwd(); err == nil {
			res.WorkingDir = wd
		}
	}
	checks := make([]Check, 0, 16)
	add := func(name string, ok bool, detail string) {
		checks = append(checks, Check{Name: name, OK: ok, Detail: detail})
	}

	// --- 输入校验 ---
	if strings.TrimSpace(opts.VerifierPath) == "" {
		add("input_verifier_path", false, "验证器路径为空")
		return finalize(res, checks, runExitInputError, false, "")
	}
	verifierAbs, err := filepath.Abs(opts.VerifierPath)
	if err != nil {
		add("input_verifier_path", false, "无法解析验证器路径："+err.Error())
		return finalize(res, checks, runExitInputError, false, "")
	}
	info, err := os.Stat(verifierAbs)
	if err != nil {
		add("input_verifier_exists", false, "验证器不存在："+err.Error())
		return finalize(res, checks, runExitInputError, false, "")
	}
	if info.IsDir() {
		add("input_verifier_exists", false, "验证器路径是目录")
		return finalize(res, checks, runExitInputError, false, "")
	}
	add("input_verifier_exists", true, verifierAbs)
	res.VerifierPath = verifierAbs

	if strings.TrimSpace(opts.OutDir) == "" {
		add("input_out_dir", false, "证据输出目录为空")
		return finalize(res, checks, runExitInputError, false, "")
	}
	outDir, err := filepath.Abs(opts.OutDir)
	if err != nil {
		add("input_out_dir", false, "无法解析证据目录："+err.Error())
		return finalize(res, checks, runExitInputError, false, "")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		add("input_out_dir", false, "创建证据目录失败："+err.Error())
		return finalize(res, checks, runExitEvidenceError, true, "")
	}
	add("input_out_dir", true, outDir)
	res.OutDir = outDir

	binarySha, err := sha256File(verifierAbs)
	if err != nil {
		add("verifier_binary_readable", false, "读取验证器 EXE 失败："+err.Error())
		return finalize(res, checks, runExitInputError, false, "")
	}
	res.VerifierBinarySha256 = binarySha
	add("verifier_binary_readable", true, binarySha)
	if strings.TrimSpace(opts.ExpectedBinarySha256) != "" {
		add("verifier_binary_sha_expected", strings.EqualFold(binarySha, opts.ExpectedBinarySha256), binarySha)
	}

	res.StdoutPath = filepath.Join(outDir, verifierStdoutFile)
	res.StderrPath = filepath.Join(outDir, verifierStderrFile)
	res.ExitCodePath = filepath.Join(outDir, verifierExitCodeFile)
	res.ResultPath = filepath.Join(outDir, runnerResultFile)
	res.CommandLine = commandLine(verifierAbs, res.VerifierArgs)

	// --- 打开 stdout/stderr 证据文件 ---
	stdoutDst, err := openEvidence(res.StdoutPath)
	if err != nil {
		add("stdout_evidence_opened", false, "创建 stdout 证据文件失败："+err.Error())
		return finalize(res, checks, runExitEvidenceError, true, "")
	}
	add("stdout_evidence_opened", true, res.StdoutPath)
	stderrDst, err := openEvidence(res.StderrPath)
	if err != nil {
		_ = stdoutDst.Close()
		add("stderr_evidence_opened", false, "创建 stderr 证据文件失败："+err.Error())
		return finalize(res, checks, runExitEvidenceError, true, "")
	}
	add("stderr_evidence_opened", true, res.StderrPath)

	stdoutW := &evidenceWriter{dst: stdoutDst}
	stderrW := &evidenceWriter{dst: stderrDst}

	// --- 实际执行 ---
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, verifierAbs, res.VerifierArgs...)
	cmd.Dir = res.WorkingDir
	if opts.Env != nil {
		cmd.Env = opts.Env
	}
	cmd.Stdout = stdoutW
	cmd.Stderr = stderrW

	res.StartTime = now().UTC().Format(time.RFC3339Nano)
	startedAt := now()
	startErr := cmd.Start()
	if startErr != nil {
		_ = stdoutW.Close()
		_ = stderrW.Close()
		add("process_started", false, "启动验证器失败："+startErr.Error())
		res.EndTime = now().UTC().Format(time.RFC3339Nano)
		res.DurationMS = now().Sub(startedAt).Milliseconds()
		writeExitCodeEvidence(res, true, writeJSON)
		return finalize(res, checks, runExitExecError, true, startErr.Error())
	}
	add("process_started", true, res.CommandLine)

	waitErr := cmd.Wait()
	endedAt := now()
	res.EndTime = endedAt.UTC().Format(time.RFC3339Nano)
	res.DurationMS = endedAt.Sub(startedAt).Milliseconds()
	closeStdoutErr := stdoutW.Close()
	closeStderrErr := stderrW.Close()

	res.TimedOut = ctx.Err() == context.DeadlineExceeded
	res.ExitCode = -1
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}

	evidenceErr := ""
	add("process_not_timed_out", !res.TimedOut, "")
	add("exit_code_zero", res.ExitCode == 0, fmt.Sprintf("实际退出码=%d", res.ExitCode))
	if waitErr != nil && !res.TimedOut && res.ExitCode == 0 {
		add("process_wait_ok", false, "Wait 返回错误但退出码为 0："+waitErr.Error())
	}

	// 读取落盘后的证据文件，计算字节数与哈希（以磁盘内容为准）。
	stdoutBytes, readStdoutErr := os.ReadFile(res.StdoutPath)
	if readStdoutErr != nil {
		evidenceErr = "读取 stdout 证据文件失败：" + readStdoutErr.Error()
		add("stdout_evidence_saved", false, evidenceErr)
	} else {
		res.StdoutBytes = int64(len(stdoutBytes))
		res.StdoutSha256 = sha256Hex(stdoutBytes)
		add("stdout_evidence_saved", true, fmt.Sprintf("%d bytes sha256=%s", len(stdoutBytes), res.StdoutSha256))
	}
	if closeStdoutErr != nil {
		evidenceErr = "关闭 stdout 证据文件失败：" + closeStdoutErr.Error()
		add("stdout_evidence_closed", false, evidenceErr)
	}
	stderrBytes, readStderrErr := os.ReadFile(res.StderrPath)
	if readStderrErr != nil {
		evidenceErr = "读取 stderr 证据文件失败：" + readStderrErr.Error()
		add("stderr_evidence_saved", false, evidenceErr)
	} else {
		res.StderrBytes = int64(len(stderrBytes))
		res.StderrSha256 = sha256Hex(stderrBytes)
		add("stderr_evidence_saved", true, fmt.Sprintf("%d bytes sha256=%s", len(stderrBytes), res.StderrSha256))
	}
	if closeStderrErr != nil {
		evidenceErr = "关闭 stderr 证据文件失败：" + closeStderrErr.Error()
		add("stderr_evidence_closed", false, evidenceErr)
	}
	if stdoutW.err != nil {
		evidenceErr = "写入 stdout 证据文件失败：" + stdoutW.err.Error()
		add("stdout_evidence_written", false, evidenceErr)
	}
	if stderrW.err != nil {
		evidenceErr = "写入 stderr 证据文件失败：" + stderrW.err.Error()
		add("stderr_evidence_written", false, evidenceErr)
	}

	// --- 解析验证器报告并核对 ---
	if readStdoutErr == nil {
		report, parseErr := parseVerifierReport(stdoutBytes)
		if parseErr != nil {
			res.Error = "验证器 stdout 不可解析：" + parseErr.Error()
			add("stdout_report_parsable", false, parseErr.Error())
		} else {
			res.VerifierReport = report
			add("stdout_report_parsable", true, "verifierVersion="+report.VerifierVersion)
			add("verifier_all_ok", report.AllOK, "")
			add("verifier_exit_code_matches_process", report.ExitCode == res.ExitCode,
				fmt.Sprintf("报告退出码=%d 实际退出码=%d", report.ExitCode, res.ExitCode))
			add("verifier_binary_sha_matches", strings.EqualFold(report.BinarySha256, binarySha),
				"报告="+report.BinarySha256+" 实际="+binarySha)
		}
	}

	// --- 独立保存退出码证据 ---
	exitCodeOK, exitErr := writeExitCodeEvidence(res, false, writeJSON)
	if !exitCodeOK {
		evidenceErr = "保存退出码证据失败：" + exitErr
		add("exit_code_evidence_saved", false, evidenceErr)
	} else {
		add("exit_code_evidence_saved", true, res.ExitCodePath)
	}

	return finalizeWithResult(res, checks, evidenceErr, writeJSON)
}

// writeExitCodeEvidence 写入独立退出码文件；返回是否成功。
func writeExitCodeEvidence(res Result, startFailed bool, writeJSON func(string, any) error) (bool, string) {
	ev := exitCodeEvidence{
		SchemaVersion:        runnerSchemaVersion,
		ExitCode:             res.ExitCode,
		ExitCodeSource:       "parent.ProcessState.ExitCode",
		TimedOut:             res.TimedOut,
		StartTime:            res.StartTime,
		EndTime:              res.EndTime,
		DurationMS:           res.DurationMS,
		CommandLine:          res.CommandLine,
		WorkingDir:           res.WorkingDir,
		VerifierPath:         res.VerifierPath,
		VerifierBinarySha256: res.VerifierBinarySha256,
	}
	if startFailed {
		if res.ExitCode == 0 {
			ev.ExitCode = -1
		}
		ev.ExitCodeSource = "process_not_started"
	}
	if err := writeJSON(res.ExitCodePath, ev); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// finalize 用于早期输入/证据错误：此时 runner.result.json 尚未写入。
func finalize(res Result, checks []Check, exitCode int, evidenceFailed bool, errText string) Result {
	res.Checks = checks
	res.Error = errText
	res.AllOK = false
	res.RunnerExitCode = exitCode
	if evidenceFailed && exitCode != runExitTimeout && exitCode != runExitExecError {
		res.RunnerExitCode = runExitEvidenceError
	}
	return res
}

// finalizeWithResult 汇总判定、写入 runner.result.json，并返回最终结果。
func finalizeWithResult(res Result, checks []Check, evidenceErr string, writeJSON func(string, any) error) Result {
	all := true
	for _, c := range checks {
		if !c.OK {
			all = false
			break
		}
	}
	res.AllOK = all
	if evidenceErr != "" {
		res.Error = evidenceErr
	}
	switch {
	case res.TimedOut:
		res.RunnerExitCode = runExitTimeout
	case res.ExitCode != 0:
		res.RunnerExitCode = runExitVerifyFailed
	case evidenceErr != "":
		res.RunnerExitCode = runExitEvidenceError
	case res.Error != "":
		res.RunnerExitCode = runExitExecError
	case !all:
		res.RunnerExitCode = runExitVerifyFailed
	default:
		res.RunnerExitCode = runExitOK
	}
	res.Checks = checks
	if err := writeJSON(res.ResultPath, res); err != nil {
		res.AllOK = false
		res.RunnerExitCode = runExitEvidenceError
		res.Error = "保存 runner 结果失败：" + err.Error()
	}
	return res
}
