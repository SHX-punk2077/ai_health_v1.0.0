package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

// 运行器命令行入口。
//
// 它把验证器参数翻译成 -drill-dir / -limit 等 flag 后交给验证器 EXE，并强制
// 所有证据写入 -out-dir。退出码见 runner.go 常量；stdout/stderr 由证据文件承载，
// 本进程自己的诊断信息只写 stderr。
func main() {
	opts, err := parseRunnerOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "s3c002verifyrun: "+err.Error())
		os.Exit(runExitInputError)
	}
	res := Run(opts)
	fmt.Fprintf(os.Stderr, "s3c002verifyrun: exit=%d allOk=%v verifierExit=%d timedOut=%v evidence=%s\n",
		res.RunnerExitCode, res.AllOK, res.ExitCode, res.TimedOut, res.OutDir)
	if res.Error != "" {
		fmt.Fprintln(os.Stderr, "s3c002verifyrun: error: "+res.Error)
	}
	os.Exit(res.RunnerExitCode)
}

type runnerCLIOptions struct {
	verifier    string
	outDir      string
	workingDir  string
	timeout     time.Duration
	expectedSha string

	drillDir string
	limit    int

	expectedUsed            int64
	expectedMaxSeq          int64
	expectedJSONLSha256     string
	expectedJSONLBytes      int64
	expectedWatermarkSha256 string
	expectedWatermarkBytes  int64
}

// -2 表示「不传递该可选参数」。
const unset = int64(-2)

func parseRunnerOptions(args []string) (Options, error) {
	fs := flag.NewFlagSet("s3c002verifyrun", flag.ContinueOnError)
	var cli runnerCLIOptions
	fs.StringVar(&cli.verifier, "verifier", "", "验证器 EXE 路径（必填）")
	fs.StringVar(&cli.outDir, "out-dir", "", "证据输出目录（必填）")
	fs.StringVar(&cli.workingDir, "working-dir", "", "验证器工作目录；空表示当前目录")
	fs.DurationVar(&cli.timeout, "timeout", 2*time.Minute, "验证器执行超时")
	fs.StringVar(&cli.expectedSha, "expected-binary-sha256", "", "期望验证器 EXE SHA-256；空表示不比对")
	fs.StringVar(&cli.drillDir, "drill-dir", "", "恢复演练目录（必填）")
	fs.IntVar(&cli.limit, "limit", 0, "计数器额度上限（必填）")
	fs.Int64Var(&cli.expectedUsed, "expected-used", unset, "期望 used；未指定则不比对")
	fs.Int64Var(&cli.expectedMaxSeq, "expected-max-seq", unset, "期望 maxSeq；未指定则不比对")
	fs.StringVar(&cli.expectedJSONLSha256, "expected-jsonl-sha256", "", "期望 JSONL SHA-256")
	fs.Int64Var(&cli.expectedJSONLBytes, "expected-jsonl-bytes", unset, "期望 JSONL 字节数")
	fs.StringVar(&cli.expectedWatermarkSha256, "expected-watermark-sha256", "", "期望 watermark SHA-256")
	fs.Int64Var(&cli.expectedWatermarkBytes, "expected-watermark-bytes", unset, "期望 watermark 字节数")

	if err := fs.Parse(args); err != nil {
		return Options{}, err
	}
	if fs.NArg() != 0 {
		return Options{}, fmt.Errorf("存在多余参数：%v", fs.Args())
	}
	if cli.verifier == "" {
		return Options{}, fmt.Errorf("必须提供 -verifier")
	}
	if cli.outDir == "" {
		return Options{}, fmt.Errorf("必须提供 -out-dir")
	}
	if cli.drillDir == "" {
		return Options{}, fmt.Errorf("必须提供 -drill-dir")
	}
	if cli.limit <= 0 {
		return Options{}, fmt.Errorf("必须提供大于 0 的 -limit")
	}

	verifierArgs := []string{"-drill-dir", cli.drillDir, "-limit", fmt.Sprint(cli.limit)}
	if cli.expectedUsed != unset {
		verifierArgs = append(verifierArgs, "-expected-used", fmt.Sprint(cli.expectedUsed))
	}
	if cli.expectedMaxSeq != unset {
		verifierArgs = append(verifierArgs, "-expected-max-seq", fmt.Sprint(cli.expectedMaxSeq))
	}
	if cli.expectedJSONLSha256 != "" {
		verifierArgs = append(verifierArgs, "-expected-jsonl-sha256", cli.expectedJSONLSha256)
	}
	if cli.expectedJSONLBytes != unset {
		verifierArgs = append(verifierArgs, "-expected-jsonl-bytes", fmt.Sprint(cli.expectedJSONLBytes))
	}
	if cli.expectedWatermarkSha256 != "" {
		verifierArgs = append(verifierArgs, "-expected-watermark-sha256", cli.expectedWatermarkSha256)
	}
	if cli.expectedWatermarkBytes != unset {
		verifierArgs = append(verifierArgs, "-expected-watermark-bytes", fmt.Sprint(cli.expectedWatermarkBytes))
	}

	return Options{
		VerifierPath:         cli.verifier,
		VerifierArgs:         verifierArgs,
		OutDir:               cli.outDir,
		WorkingDir:           cli.workingDir,
		Timeout:              cli.timeout,
		ExpectedBinarySha256: cli.expectedSha,
	}, nil
}
