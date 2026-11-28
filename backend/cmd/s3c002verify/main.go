package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

// 验证器命令行入口。
//
// stdout 只输出一个机器可读 JSON 结果（Result）；人类可读诊断信息一律走 stderr，
// 避免 runner 解析 stdout 时被提示文本污染。
//
// 退出码映射（与 runner 和文档共享）：
//
//	0 全部检查通过
//	1 数据一致性检查失败
//	2 输入、文件或配置错误
//	3 验证器执行异常
func main() {
	opts, err := parseOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "s3c002verify: "+err.Error())
		os.Exit(exitInputError)
	}

	res := Verify(opts)
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(res); err != nil {
		fmt.Fprintln(os.Stderr, "s3c002verify: 输出 JSON 结果失败："+err.Error())
		os.Exit(exitExecError)
	}
	os.Exit(res.ExitCode)
}

func parseOptions(args []string) (Options, error) {
	fs := flag.NewFlagSet("s3c002verify", flag.ContinueOnError)
	var opts Options
	fs.StringVar(&opts.DrillDir, "drill-dir", "", "恢复演练目录（包含 step5_s3_calls.jsonl 及其 .watermark）")
	fs.IntVar(&opts.Limit, "limit", 0, "计数器额度上限（必须与备份前一致）")
	fs.Int64Var(&opts.ExpectedUsed, "expected-used", -1, "期望 used；-1 表示不比对")
	fs.Int64Var(&opts.ExpectedMaxSeq, "expected-max-seq", -1, "期望 maxSeq；-1 表示不比对")
	fs.StringVar(&opts.ExpectedJSONLSha256, "expected-jsonl-sha256", "", "期望 JSONL SHA-256；空表示不比对")
	fs.Int64Var(&opts.ExpectedJSONLBytes, "expected-jsonl-bytes", -1, "期望 JSONL 字节数；-1 表示不比对")
	fs.StringVar(&opts.ExpectedWatermarkSha256, "expected-watermark-sha256", "", "期望 watermark SHA-256；空表示不比对")
	fs.Int64Var(&opts.ExpectedWatermarkBytes, "expected-watermark-bytes", -1, "期望 watermark 字节数；-1 表示不比对")
	fs.StringVar(&opts.ExpectedBinarySha256, "expected-binary-sha256", "", "期望验证器 EXE SHA-256；空表示不比对")
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if fs.NArg() != 0 {
		return opts, fmt.Errorf("存在多余参数：%v", fs.Args())
	}
	if opts.DrillDir == "" {
		return opts, fmt.Errorf("必须提供 -drill-dir")
	}
	if opts.Limit <= 0 {
		return opts, fmt.Errorf("必须提供大于 0 的 -limit")
	}
	return opts, nil
}
