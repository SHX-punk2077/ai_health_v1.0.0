package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 本测试二进制在子进程中充当「假验证器」：通过环境变量选择行为。
// 这样 runner 的 exec.CommandContext + ProcessState.ExitCode() 路径能被真实执行到。
func TestVerifierHelperProcess(t *testing.T) {
	mode := os.Getenv("S3C002_HELPER_MODE")
	if mode == "" {
		t.Skip("仅作为 runner 的 helper 子进程运行")
	}

	binSha := ""
	if p, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(p); err == nil {
			binSha = sha256Hex(b)
		}
	}
	report := map[string]any{
		"allOk":           true,
		"exitCode":        0,
		"binarySha256":    binSha,
		"verifierVersion": "s3c002verify/test-helper",
		"sourceRevision":  "test",
		"sourceSha256":    strings.Repeat("a", 64),
		"buildTime":       time.Now().UTC().Format(time.RFC3339),
		"goVersion":       "go-test",
		"drillDir":        "test-drill",
	}
	emit := func() {
		_ = json.NewEncoder(os.Stdout).Encode(report)
	}

	switch mode {
	case "pass":
		emit()
		os.Exit(0)
	case "exit3_allok_true":
		report["exitCode"] = 3
		emit()
		os.Exit(3)
	case "exit0_allok_false":
		report["allOk"] = false
		emit()
		os.Exit(0)
	case "garbage":
		fmt.Fprintln(os.Stdout, "this is not json")
		os.Exit(0)
	case "hang":
		time.Sleep(10 * time.Second)
		os.Exit(0)
	case "binary_sha_mismatch":
		report["binarySha256"] = strings.Repeat("0", 64)
		emit()
		os.Exit(0)
	case "stderr_and_pass":
		fmt.Fprintln(os.Stderr, "verifier diagnostic on stderr")
		emit()
		os.Exit(0)
	default:
		fmt.Fprintln(os.Stderr, "unknown helper mode: "+mode)
		os.Exit(9)
	}
}

func runHelper(t *testing.T, mode string, mutate func(*Options)) Result {
	t.Helper()
	opts := Options{
		VerifierPath: os.Args[0],
		VerifierArgs: []string{"-test.run=^TestVerifierHelperProcess$"},
		OutDir:       filepath.Join(t.TempDir(), "evidence"),
		Timeout:      10 * time.Second,
		Env:          append(os.Environ(), "S3C002_HELPER_MODE="+mode),
	}
	if mutate != nil {
		mutate(&opts)
	}
	return Run(opts)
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

func requireRunnerExit(t *testing.T, res Result, want int) {
	t.Helper()
	if res.RunnerExitCode != want {
		var failed []string
		for _, c := range res.Checks {
			if !c.OK {
				failed = append(failed, c.Name+"="+c.Detail)
			}
		}
		t.Fatalf("runner 退出码 got=%d want=%d allOk=%v exit=%d error=%q failed=%v",
			res.RunnerExitCode, want, res.AllOK, res.ExitCode, res.Error, failed)
	}
}

func readRunnerResult(t *testing.T, res Result) Result {
	t.Helper()
	b, err := os.ReadFile(res.ResultPath)
	if err != nil {
		t.Fatalf("读取 runner.result.json: %v", err)
	}
	var got Result
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("解析 runner.result.json: %v", err)
	}
	return got
}

func readExitEvidence(t *testing.T, res Result) exitCodeEvidence {
	t.Helper()
	b, err := os.ReadFile(res.ExitCodePath)
	if err != nil {
		t.Fatalf("读取退出码证据: %v", err)
	}
	var ev exitCodeEvidence
	if err := json.Unmarshal(b, &ev); err != nil {
		t.Fatalf("解析退出码证据: %v", err)
	}
	return ev
}

func TestRunnerPassesWhenVerifierPasses(t *testing.T) {
	res := runHelper(t, "pass", func(o *Options) {
		o.ExpectedBinarySha256 = ""
	})
	requireRunnerExit(t, res, runExitOK)
	if !res.AllOK {
		t.Fatalf("应判定 PASS：%v", res.Error)
	}
	if res.ExitCode != 0 {
		t.Fatalf("实际退出码应为 0，得到 %d", res.ExitCode)
	}
	requireCheck(t, res, "process_started", true)
	requireCheck(t, res, "process_not_timed_out", true)
	requireCheck(t, res, "exit_code_zero", true)
	requireCheck(t, res, "stdout_report_parsable", true)
	requireCheck(t, res, "verifier_all_ok", true)
	requireCheck(t, res, "verifier_exit_code_matches_process", true)
	requireCheck(t, res, "verifier_binary_sha_matches", true)
	requireCheck(t, res, "stdout_evidence_saved", true)
	requireCheck(t, res, "stderr_evidence_saved", true)
	requireCheck(t, res, "exit_code_evidence_saved", true)

	// 四个证据文件必须真实存在。
	for _, p := range []string{res.StdoutPath, res.StderrPath, res.ExitCodePath, res.ResultPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("证据文件不存在 %s: %v", p, err)
		}
	}
	ev := readExitEvidence(t, res)
	if ev.ExitCode != 0 || ev.ExitCodeSource != "parent.ProcessState.ExitCode" || ev.TimedOut {
		t.Fatalf("退出码证据不正确：%+v", ev)
	}
	got := readRunnerResult(t, res)
	if !got.AllOK || got.RunnerExitCode != runExitOK {
		t.Fatalf("result.json 判定不正确：allOk=%v runnerExit=%d", got.AllOK, got.RunnerExitCode)
	}
	// stdout 哈希必须与落盘内容一致。
	stdoutBytes, err := os.ReadFile(res.StdoutPath)
	if err != nil {
		t.Fatalf("读取 stdout: %v", err)
	}
	if res.StdoutSha256 != sha256Hex(stdoutBytes) || res.StdoutBytes != int64(len(stdoutBytes)) {
		t.Fatalf("stdout 证据哈希/字节数不一致")
	}
}

func TestRunnerFailsOnNonZeroExitEvenIfAllOkTrue(t *testing.T) {
	res := runHelper(t, "exit3_allok_true", nil)
	requireRunnerExit(t, res, runExitVerifyFailed)
	if res.ExitCode != 3 {
		t.Fatalf("实际退出码应为 3，得到 %d", res.ExitCode)
	}
	requireCheck(t, res, "verifier_all_ok", true) // stdout 声称通过
	requireCheck(t, res, "exit_code_zero", false) // 真实退出码否决 PASS
	if res.AllOK {
		t.Fatal("真实退出码非 0 时不得 PASS")
	}
	ev := readExitEvidence(t, res)
	if ev.ExitCode != 3 {
		t.Fatalf("退出码证据应记录 3，得到 %d", ev.ExitCode)
	}
}

func TestRunnerFailsWhenAllOkFalseExitZero(t *testing.T) {
	res := runHelper(t, "exit0_allok_false", nil)
	requireRunnerExit(t, res, runExitVerifyFailed)
	requireCheck(t, res, "verifier_all_ok", false)
	requireCheck(t, res, "exit_code_zero", true)
	if res.AllOK {
		t.Fatal("allOk=false 时不得 PASS")
	}
}

func TestRunnerFailsOnUnparsableStdout(t *testing.T) {
	res := runHelper(t, "garbage", nil)
	requireRunnerExit(t, res, runExitExecError)
	requireCheck(t, res, "stdout_report_parsable", false)
	if res.AllOK {
		t.Fatal("stdout 不可解析时不得 PASS")
	}
}

func TestRunnerTimesOut(t *testing.T) {
	res := runHelper(t, "hang", func(o *Options) {
		o.Timeout = 300 * time.Millisecond
	})
	requireRunnerExit(t, res, runExitTimeout)
	if !res.TimedOut {
		t.Fatal("应标记 TimedOut")
	}
	requireCheck(t, res, "process_not_timed_out", false)
	if res.AllOK {
		t.Fatal("超时不得 PASS")
	}
}

func TestRunnerFailsWhenReportedBinaryShaMismatches(t *testing.T) {
	res := runHelper(t, "binary_sha_mismatch", nil)
	requireRunnerExit(t, res, runExitVerifyFailed)
	requireCheck(t, res, "verifier_binary_sha_matches", false)
}

func TestRunnerFailsWhenExpectedBinaryShaMismatches(t *testing.T) {
	res := runHelper(t, "pass", func(o *Options) {
		o.ExpectedBinarySha256 = strings.Repeat("f", 64)
	})
	requireRunnerExit(t, res, runExitVerifyFailed)
	requireCheck(t, res, "verifier_binary_sha_expected", false)
}

func TestRunnerCapturesStderr(t *testing.T) {
	res := runHelper(t, "stderr_and_pass", nil)
	requireRunnerExit(t, res, runExitOK)
	if res.StderrBytes == 0 {
		t.Fatal("stderr 证据应非空")
	}
	if !strings.Contains(res.StderrSha256, "") {
		t.Fatalf("stderr 哈希为空")
	}
}

func TestRunnerMissingVerifierIsInputError(t *testing.T) {
	res := Run(Options{
		VerifierPath: filepath.Join(t.TempDir(), "missing.exe"),
		OutDir:       filepath.Join(t.TempDir(), "evidence"),
		Timeout:      time.Second,
	})
	requireRunnerExit(t, res, runExitInputError)
	requireCheck(t, res, "input_verifier_exists", false)
}

func TestRunnerMissingOutDirIsInputError(t *testing.T) {
	res := Run(Options{
		VerifierPath: os.Args[0],
		VerifierArgs: []string{"-test.run=^TestVerifierHelperProcess$"},
		Timeout:      time.Second,
		Env:          append(os.Environ(), "S3C002_HELPER_MODE=pass"),
	})
	requireRunnerExit(t, res, runExitInputError)
	requireCheck(t, res, "input_out_dir", false)
}

func TestRunnerFailsWhenStdoutEvidenceCannotBeOpened(t *testing.T) {
	res := runHelper(t, "pass", func(o *Options) {
		o.OpenEvidenceFile = func(path string) (io.WriteCloser, error) {
			if strings.HasSuffix(path, verifierStdoutFile) {
				return nil, errors.New("injected open failure")
			}
			return os.Create(path)
		}
	})
	requireRunnerExit(t, res, runExitEvidenceError)
	requireCheck(t, res, "stdout_evidence_opened", false)
	if res.AllOK {
		t.Fatal("证据保存失败时不得 PASS")
	}
}

func TestRunnerFailsWhenExitCodeEvidenceCannotBeSaved(t *testing.T) {
	res := runHelper(t, "pass", func(o *Options) {
		o.WriteJSONFile = func(path string, v any) error {
			if strings.HasSuffix(path, verifierExitCodeFile) {
				return errors.New("injected exitcode save failure")
			}
			return writeJSONFile(path, v)
		}
	})
	requireRunnerExit(t, res, runExitEvidenceError)
	requireCheck(t, res, "exit_code_evidence_saved", false)
	if res.AllOK {
		t.Fatal("退出码证据保存失败时不得 PASS")
	}
	if _, err := os.Stat(res.ResultPath); err != nil {
		t.Fatalf("result.json 仍应尽可能保存: %v", err)
	}
}

func TestRunnerFailsWhenResultEvidenceCannotBeSaved(t *testing.T) {
	res := runHelper(t, "pass", func(o *Options) {
		o.WriteJSONFile = func(path string, v any) error {
			if strings.HasSuffix(path, runnerResultFile) {
				return errors.New("injected result save failure")
			}
			return writeJSONFile(path, v)
		}
	})
	requireRunnerExit(t, res, runExitEvidenceError)
	if res.AllOK {
		t.Fatal("runner.result.json 保存失败时不得 PASS")
	}
	if res.Error == "" {
		t.Fatal("应记录保存失败原因")
	}
}
