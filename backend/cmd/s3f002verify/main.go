// Command s3f002verify 是 S3-F-002 的离线预算验证器。
//
// 它只读检查 epoch / 账本 / 水位 / anchor 的一致性，绝不写任何文件，
// 也不连接数据库、Redis 或任何外部 API。退出码：
//
//	0 PASS      全部校验通过
//	1 FAIL      校验不通过（不一致、损坏、回退等）
//	2 USAGE     参数错误
//	3 IO        文件缺失或不可读
//	4 UNKNOWN   epoch 状态不是 ACTIVE，无法判定
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"ai_health/internal/ai/callcounter"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("s3f002verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	epochPath := fs.String("epoch", callcounter.ProductionEpochPath, "epoch 文件路径")
	ledgerPath := fs.String("ledger", "data/llm-callcounter.jsonl", "账本路径")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "s3f002verify: 不支持位置参数: %v\n", fs.Args())
		return 2
	}

	epoch, err := callcounter.LoadEpoch(*epochPath, nowFunc())
	if err != nil {
		return reportError(stdout, stderr, err)
	}
	fmt.Fprintf(stdout, "epoch: state=%s writerVersion=%d epochId=%s revision=%d floor=%d v2EffectiveAt=%q\n",
		epoch.State, epoch.WriterVersion, epoch.EpochID, epoch.Revision, epoch.Floor, epoch.V2EffectiveAt)
	if epoch.State != callcounter.EpochStateActive {
		fmt.Fprintf(stdout, "UNKNOWN: epoch 状态为 %s，仅 ACTIVE 参与生产预算判定\n", epoch.State)
		return 4
	}

	res, err := callcounter.VerifyBudget(callcounter.BudgetConfig{
		Path:             *ledgerPath,
		EpochPath:        *epochPath,
		UserDailyLimit:   callcounter.DefaultUserDailyLimit,
		SystemDailyLimit: callcounter.DefaultSystemDailyLimit,
		LifetimeLimit:    callcounter.DefaultLifetimeLimit,
		Location:         callcounter.BudgetLocation(),
	})
	if err != nil {
		return reportError(stdout, stderr, err)
	}
	fmt.Fprintf(stdout, "ledger: records=%d used=%d maxSeq=%d\n", res.Records, res.Used, res.MaxSeq)
	fmt.Fprintf(stdout, "anchor: verified=true initialized=%v\n", res.Initialized)
	fmt.Fprintln(stdout, "PASS: epoch/账本/水位/anchor 一致")
	return 0
}

func reportError(stdout, stderr io.Writer, err error) int {
	switch {
	case errors.Is(err, callcounter.ErrEpochMissing),
		errors.Is(err, callcounter.ErrAnchorMissing),
		errors.Is(err, os.ErrNotExist):
		fmt.Fprintf(stdout, "IO: %v\n", err)
		return 3
	case errors.Is(err, callcounter.ErrEpochEnvOverride):
		fmt.Fprintf(stdout, "FAIL: %v\n", err)
		return 1
	default:
		fmt.Fprintf(stdout, "FAIL: %v\n", err)
		return 1
	}
}

func nowFunc() time.Time { return time.Now() }
