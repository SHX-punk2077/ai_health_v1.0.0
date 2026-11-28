package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// officialBaseURL 是本轮唯一允许的 DeepSeek 端点（不带 /v1）。
const officialBaseURL = "https://api.deepseek.com"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.LookupEnv))
}

// run 解析命令行与环境变量后执行探针。返回值为进程退出码。
func run(args []string, out io.Writer, lookup func(string) (string, bool)) int {
	fs := flag.NewFlagSet("llmprobe", flag.ContinueOnError)
	fs.SetOutput(out)
	counterPath := fs.String("counter", ".tmp/step5_s3_calls.jsonl", "S3-A 计数器 JSONL 路径（工作区 .tmp 下）")
	runLimit := fs.Int("run-limit", defaultRunLimit, "本轮最多真实调用次数（首轮 3~5）")
	totalLimit := fs.Int("total-limit", defaultTotalLimit, "累计最多真实调用次数（硬上限 200）")
	runBudget := fs.Float64("run-budget", defaultRunBudgetUSD, "本轮费用上限（USD）")
	totalBudget := fs.Float64("total-budget", defaultTotalBudgetUSD, "累计费用上限（USD）")
	timeout := fs.Duration("timeout", defaultTimeout, "单次请求整体超时")
	confirm := fs.Bool("confirm-real-request", false, "必须显式确认本次运行会发出真实 API 请求")
	if err := fs.Parse(args); err != nil {
		return exitPreflight
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(out, "preflight error: 不接受位置参数 %q\n", fs.Args())
		return exitPreflight
	}

	opt := probeOptions{
		Confirm:        *confirm,
		LookupEnv:      lookup,
		Out:            out,
		CounterPath:    *counterPath,
		Provider:       envOrDefault(lookup, "AIH_AI_PROVIDER", "deepseek"),
		Model:          envOrDefault(lookup, "AIH_AI_MODEL", "deepseek-flash"),
		BaseURL:        envOrDefault(lookup, "AIH_AI_BASE_URL", officialBaseURL),
		RunLimit:       *runLimit,
		TotalLimit:     *totalLimit,
		RunBudgetUSD:   *runBudget,
		TotalBudgetUSD: *totalBudget,
		Timeout:        *timeout,
		StrictOfficial: true,
	}
	return runProbe(context.Background(), opt)
}

func envOrDefault(lookup func(string) (string, bool), key, fallback string) string {
	if v, ok := lookup(key); ok {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return fallback
}
