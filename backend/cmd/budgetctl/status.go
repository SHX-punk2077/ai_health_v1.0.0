package main

// check 子命令：只读判断已安装预算状态是否自洽（P2-10-H4 E4/E5 支撑）。
//
// 重要语义：只读 verify/check 只能证明“当前文件自洽”，不能证明历史上
// rename/目录 fsync 已经持久化（DURABILITY=UNKNOWN）。运维文档要求人工
// 判断是否继续，工具不会自动覆盖、重建或回滚任何 ACTIVE Epoch。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"ai_health/internal/ai/callcounter"
)

type checkReport struct {
	Result        string   `json:"result"`
	State         string   `json:"state"`
	EpochID       string   `json:"epochId"`
	WriterVersion int      `json:"writerVersion"`
	Revision      uint64   `json:"revision"`
	Floor         uint64   `json:"floor"`
	Records       int      `json:"records"`
	Used          int      `json:"used"`
	MaxSeq        uint64   `json:"maxSeq"`
	LedgerPresent bool     `json:"ledgerPresent"`
	WatermarkOK   bool     `json:"watermarkPresent"`
	AnchorPresent bool     `json:"anchorPresent"`
	EpochSHA256   string   `json:"epochSha256"`
	ExportChain   string   `json:"exportChain"`
	PackageID     string   `json:"packageId,omitempty"`
	Durability    string   `json:"durability"`
	Warnings      []string `json:"warnings,omitempty"`
	Errors        []string `json:"errors,omitempty"`
}

// fileSHA256OrEmpty 只读计算文件 SHA-256（大写十六进制）；文件不存在返回 ok=false。
func fileSHA256OrEmpty(path string) (sum string, exists bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	s := sha256.Sum256(data)
	return strings.ToUpper(hex.EncodeToString(s[:])), true
}

// appendWarning 去重追加告警。
func appendWarning(list []string, w string) []string {
	for _, existing := range list {
		if existing == w {
			return list
		}
	}
	return append(list, w)
}

// verifyExportChain 校验已安装 ACTIVE epoch 与导出包/包外锚点的完整链条。
func verifyExportChain(e *callcounter.Epoch, packageRoot, anchorDir string) (*Manifest, error) {
	if e.State != callcounter.EpochStateActive {
		return nil, fmt.Errorf("当前状态 %s，正式 ACTIVE 检查要求 ACTIVE", e.State)
	}
	if e.Export == nil {
		return nil, errors.New("ACTIVE epoch 缺少 export 导出凭证")
	}
	if strings.TrimSpace(packageRoot) == "" {
		return nil, errors.New("必须提供 --package-root（导出包根目录）")
	}
	if strings.TrimSpace(anchorDir) == "" {
		return nil, errors.New("必须提供 --anchor-dir（包外锚点目录）")
	}
	pkgDir := filepath.Join(packageRoot, e.Export.LastPackageID)
	m, pkgEpoch, err := verifyPackage(pkgDir, anchorDir)
	if err != nil {
		return nil, fmt.Errorf("导出包/包外锚点验证失败: %w", err)
	}
	if pkgEpoch.EpochID != e.EpochID {
		return nil, fmt.Errorf("包内 epochId=%s 与已安装 epochId=%s 不一致", pkgEpoch.EpochID, e.EpochID)
	}
	if pkgEpoch.Revision != e.Revision {
		return nil, fmt.Errorf("包内 revision=%d 与已安装 revision=%d 不一致", pkgEpoch.Revision, e.Revision)
	}
	if pkgEpoch.Checksum != e.Checksum {
		return nil, errors.New("包内 epoch checksum 与已安装 epoch 不一致（疑似不是同一次 advance 安装）")
	}
	installedCore, err := e.CoreDigest()
	if err != nil {
		return nil, err
	}
	if installedCore != m.EpochCoreSHA256 {
		return nil, errors.New("已安装 epoch 核心摘要与导出包 manifest 不一致")
	}
	return m, nil
}

// cmdCheck 只读检查已安装预算状态；不写任何文件。
func cmdCheck(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	epochPath := fs.String("epoch", "", "已安装 epoch 路径（必填）")
	dataDir := fs.String("data-dir", "", "预算数据目录（必填）")
	packageRoot := fs.String("package-root", "", "导出包根目录（--require-active 必填）")
	anchorDir := fs.String("anchor-dir", "", "包外锚点目录（--require-active 必填）")
	requireActive := fs.Bool("require-active", false, "要求 ACTIVE 且导出链可正式验证（API 启动前置检查）")
	auditAnchors := fs.Bool("audit-anchor-dir", false, "整体审计包外锚点目录与 anchors.jsonl 一致性")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*epochPath) == "" || strings.TrimSpace(*dataDir) == "" {
		return errors.New("check: --epoch 与 --data-dir 均为必填")
	}
	rep := &checkReport{Durability: "UNKNOWN"}
	printCheck := func() {
		if *asJSON {
			raw, _ := json.MarshalIndent(rep, "", "  ")
			fmt.Fprintln(out, string(raw))
			return
		}
		fmt.Fprintf(out, "CHECK_RESULT=%s state=%s epochId=%s revision=%d floor=%d writerVersion=%d\n",
			rep.Result, rep.State, rep.EpochID, rep.Revision, rep.Floor, rep.WriterVersion)
		fmt.Fprintf(out, "LEDGER_PRESENT=%t WATERMARK_PRESENT=%t ANCHOR_PRESENT=%t records=%d used=%d maxSeq=%d\n",
			rep.LedgerPresent, rep.WatermarkOK, rep.AnchorPresent, rep.Records, rep.Used, rep.MaxSeq)
		if rep.ExportChain != "" {
			fmt.Fprintf(out, "EXPORT_CHAIN=%s packageId=%s\n", rep.ExportChain, rep.PackageID)
		}
		for _, w := range rep.Warnings {
			fmt.Fprintf(out, "WARN: %s\n", w)
		}
		for _, e := range rep.Errors {
			fmt.Fprintf(out, "ERROR: %s\n", e)
		}
		fmt.Fprintln(out, "DURABILITY=UNKNOWN reason=只读检查不能证明历史 rename/目录fsync 已持久化")
	}

	e, err := callcounter.LoadEpoch(*epochPath, time.Now())
	if err != nil {
		rep.Result = "INVALID"
		rep.Errors = append(rep.Errors, err.Error())
		printCheck()
		return fmt.Errorf("check: epoch 不可读取/不可信: %w", err)
	}
	rep.State = e.State
	rep.EpochID = e.EpochID
	rep.WriterVersion = e.WriterVersion
	rep.Revision = e.Revision
	rep.Floor = e.Floor
	rep.EpochSHA256, _ = fileSHA256OrEmpty(*epochPath)

	cfg := budgetCfg(*epochPath, *dataDir, e.WriterVersion)
	res, verifyErr := callcounter.VerifyBudget(cfg)
	if verifyErr != nil {
		rep.Result = "INCONSISTENT"
		rep.Errors = append(rep.Errors, verifyErr.Error())
	} else {
		rep.Result = "SELF_CONSISTENT"
		rep.Records = res.Records
		rep.Used = res.Used
		rep.MaxSeq = res.MaxSeq
		if _, ok := fileSHA256OrEmpty(ledgerPath(*dataDir)); ok {
			rep.LedgerPresent = true
		}
		rep.AnchorPresent = true
		if _, err := os.Stat(ledgerPath(*dataDir) + ".watermark"); err == nil {
			rep.WatermarkOK = true
		}
	}
	if *auditAnchors {
		if strings.TrimSpace(*anchorDir) == "" {
			return errors.New("check --audit-anchor-dir 需要同时提供 --anchor-dir")
		}
		warnings, auditErr := auditAnchorDir(*anchorDir)
		for _, w := range warnings {
			rep.Warnings = appendWarning(rep.Warnings, w)
		}
		if auditErr != nil {
			rep.Result = "INCONSISTENT"
			rep.Errors = append(rep.Errors, "锚点目录审计失败: "+auditErr.Error())
		}
	}
	if *requireActive {
		if verifyErr != nil {
			rep.Result = "NOT_READY"
			printCheck()
			return fmt.Errorf("check --require-active: 预算状态不一致: %w", verifyErr)
		}
		m, chainErr := verifyExportChain(e, *packageRoot, *anchorDir)
		if chainErr != nil {
			rep.Result = "NOT_READY"
			rep.ExportChain = "FAILED"
			rep.Errors = append(rep.Errors, chainErr.Error())
			printCheck()
			return fmt.Errorf("check --require-active: 导出链不可正式验证: %w", chainErr)
		}
		rep.ExportChain = "VERIFIED"
		rep.PackageID = m.PackageID
		rep.Result = "READY_FOR_API"
	}
	printCheck()
	if verifyErr != nil {
		return fmt.Errorf("check: 预算状态自洽性校验失败: %w", verifyErr)
	}
	return nil
}

// fileModeString 返回 4 位权限字符串；非 Linux 平台的权限位仅作记录。
func fileModeString(info os.FileInfo) string {
	return fmt.Sprintf("%04o", info.Mode().Perm())
}

// fileOwnership 返回文件 uid/gid；非 Linux 平台返回 -1。
func fileOwnership(path string) (int, int) {
	uid, gid, err := fileOwner(path)
	if err != nil {
		return -1, -1
	}
	return uid, gid
}

// platformPermSemanticsSupported 表示当前平台具备 POSIX 权限/属主语义。
func platformPermSemanticsSupported() bool { return runtime.GOOS == "linux" }
