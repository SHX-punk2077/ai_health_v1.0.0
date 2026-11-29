// Command budgetctl 是预算 Epoch 的受控管理工具（P2-10-H2/H3/H4）。
// 它只操作命名卷内目录：不访问容器、不联网、不调用模型、不读取业务秘密。
//
// 子命令：
//
//	init          生成合法 LOCAL_COMMITTED Epoch 和零状态 Anchor（拒绝覆盖）
//	export        真实预算导出（staging 原子安装 + 包外锚点 + 锚点日志）
//	verify        验证 Manifest/Epoch/包外锚点/锚点日志/账本（候选模式退出码 2）
//	advance       在真实导出正式验证通过后推进 ACTIVE（拒绝非 LOCAL_COMMITTED）
//	check         只读检查已安装预算状态是否自洽（DURABILITY=UNKNOWN）
//	snapshot      只读一致性快照（命名卷备份描述文件）
//	verify-backup 校验恢复后的卷内容与快照一致
//	provision     命名卷预置（空卷/权限/属主/挂载身份检查，不创建 Epoch）
//	version       输出二进制来源摘要（构建一致性证据）
package main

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

	"github.com/google/uuid"

	"ai_health/internal/ai/callcounter"
)

const (
	epochFileName    = "epoch.json"
	ledgerFileName   = "llm-callcounter.jsonl"
	manifestFileName = "manifest.json"
	anchorLogName    = "anchors.jsonl"

	// exitCodeCandidateOnly 表示候选材料验证通过但不是正式 PASS。
	exitCodeCandidateOnly = 2
)

// Manifest 是导出包的清单（v1，字段顺序与规范无关）。
type Manifest struct {
	SchemaVersion    int            `json:"schemaVersion"`
	PackageID        string         `json:"packageId"`
	EpochID          string         `json:"epochId"`
	EpochCoreSHA256  string         `json:"epochCoreSha256"`
	ExportedRevision uint64         `json:"exportedRevision"`
	WriterVersion    int            `json:"writerVersion"`
	ExportedAt       string         `json:"exportedAt"`
	RecordCount      int            `json:"recordCount"`
	Used             int            `json:"used"`
	Files            []ManifestFile `json:"files"`
}

// ManifestFile 是包内单个数据文件的指纹。
type ManifestFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// ExternalAnchor 是包外可信锚点（只增不改）。
type ExternalAnchor struct {
	SchemaVersion    int    `json:"schemaVersion"`
	PackageID        string `json:"packageId"`
	ManifestSHA256   string `json:"manifestSha256"`
	EpochID          string `json:"epochId"`
	ExportedRevision uint64 `json:"exportedRevision"`
	ExportedAt       string `json:"exportedAt"`
	RecordedAt       string `json:"recordedAt"`
	Operator         string `json:"operator"`
}

// ExitCodeError 表示一次有明确机器退出码的失败（例如候选验证）。
type ExitCodeError struct {
	Code int
	Err  error
}

func (e *ExitCodeError) Error() string { return e.Err.Error() }
func (e *ExitCodeError) Unwrap() error { return e.Err }

// exitCodeOf 把错误映射为进程退出码：0 成功、2 候选通过、其余 1。
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var coded *ExitCodeError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return 1
}

func main() {
	code := 0
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "budgetctl:", err)
		code = exitCodeOf(err)
	}
	os.Exit(code)
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return usageError()
	}
	switch args[0] {
	case "init":
		return cmdInit(args[1:], out)
	case "export":
		return cmdExport(args[1:], out)
	case "verify":
		return cmdVerify(args[1:], out)
	case "advance":
		return cmdAdvance(args[1:], out)
	case "check":
		return cmdCheck(args[1:], out)
	case "snapshot":
		return cmdSnapshot(args[1:], out)
	case "verify-backup":
		return cmdVerifyBackup(args[1:], out)
	case "provision":
		return cmdProvision(args[1:], out)
	case "version":
		return cmdVersion(args[1:], out)
	default:
		return usageError()
	}
}

func usageError() error {
	return errors.New("用法: budgetctl <init|export|verify|advance|check|snapshot|verify-backup|provision|version> [flags]；详见各子命令 -h")
}

func ledgerPath(dataDir string) string { return filepath.Join(dataDir, ledgerFileName) }

func budgetCfg(epochPath, dataDir string, writerVersion int) callcounter.BudgetConfig {
	return callcounter.BudgetConfig{
		Path:             ledgerPath(dataDir),
		EpochPath:        epochPath,
		UserDailyLimit:   callcounter.DefaultUserDailyLimit,
		SystemDailyLimit: callcounter.DefaultSystemDailyLimit,
		LifetimeLimit:    callcounter.DefaultLifetimeLimit,
		Location:         callcounter.BudgetLocation(),
		WriterVersion:    writerVersion,
	}
}

// ---------- init ----------

// prepareEpochDir 确保 epoch 目录存在且符合冻结策略（root:root、0755、无未知文件）。
func prepareEpochDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("检查 epoch 目录失败: %w", err)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建 epoch 目录失败: %w", err)
		}
		if runtime.GOOS == "linux" {
			if err := os.Chmod(dir, 0o755); err != nil {
				return fmt.Errorf("设置 epoch 目录权限失败: %w", err)
			}
		}
		return nil
	}
	if !info.IsDir() {
		return fmt.Errorf("epoch 目标父路径不是目录: %s", dir)
	}
	if runtime.GOOS == "linux" {
		if perm := info.Mode().Perm(); perm != 0o755 {
			return fmt.Errorf("epoch 目录权限必须为 0755（API 需要只读遍历），实际 %04o；请先按 H4-D 规程预置卷", perm)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("读取 epoch 目录失败: %w", err)
	}
	if len(entries) > 0 {
		names := make([]string, 0, len(entries))
		for _, ent := range entries {
			names = append(names, ent.Name())
		}
		return fmt.Errorf("epoch 目录存在未知文件，拒绝初始化: %v", names)
	}
	return nil
}

// checkInitDataDir 要求数据目录为空，或仅存在可替换的零状态 Anchor。
func checkInitDataDir(dataDir string) (*callcounter.Anchor, error) {
	info, err := os.Stat(dataDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("检查数据目录失败: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("数据目录路径不是目录: %s", dataDir)
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return nil, fmt.Errorf("读取数据目录失败: %w", err)
	}
	anchorName := ledgerFileName + ".anchor.json"
	var orphan *callcounter.Anchor
	for _, ent := range entries {
		if ent.Name() != anchorName || ent.IsDir() {
			return nil, fmt.Errorf("数据目录存在未知文件，拒绝初始化: %s", ent.Name())
		}
		a, err := callcounter.LoadAnchor(filepath.Join(dataDir, anchorName))
		if err != nil {
			return nil, fmt.Errorf("数据目录存在无法解析的 anchor，拒绝初始化: %w", err)
		}
		if a.MaxSeq != 0 || a.TotalUsed != 0 || a.Day != "" || a.LastTS != "" {
			return nil, errors.New("数据目录已存在有效预算状态（anchor 非零），拒绝重新初始化")
		}
		orphan = a
	}
	return orphan, nil
}

func cmdInit(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	epochPath := fs.String("epoch", "", "epoch 文件目标路径（必填）")
	dataDir := fs.String("data-dir", "", "预算数据目录（ledger/anchor/watermark，必填）")
	operator := fs.String("operator", "", "操作者标识（必填）")
	writerVersion := fs.Int("writer-version", 1, "写入版本（1 或 2）")
	dataOwner := fs.String("data-owner", "", "数据目录属主 uid:gid（Linux；helper 容器用 10001:10001）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *epochPath == "" || *dataDir == "" || strings.TrimSpace(*operator) == "" {
		return errors.New("init: --epoch、--data-dir、--operator 均为必填")
	}
	ownerUID, ownerGID := -1, -1
	if strings.TrimSpace(*dataOwner) != "" {
		uid, gid, err := parseOwnerSpec(*dataOwner)
		if err != nil {
			return fmt.Errorf("init: %w", err)
		}
		ownerUID, ownerGID = uid, gid
	}
	if _, err := os.Stat(*epochPath); err == nil {
		return fmt.Errorf("init: 目标已存在，拒绝覆盖: %s", *epochPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("init: 检查目标失败: %w", err)
	}
	if err := prepareEpochDir(filepath.Dir(*epochPath)); err != nil {
		return fmt.Errorf("init: %w", err)
	}
	orphan, err := checkInitDataDir(*dataDir)
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}
	if orphan != nil {
		fmt.Fprintln(out, "WARN: 数据目录存在零状态 anchor（疑似上次 init 中断），将以新 epoch 原子替换")
	}
	now := time.Now().UTC().Truncate(time.Second)
	ts := now.Format(time.RFC3339)
	e := &callcounter.Epoch{
		SchemaVersion: callcounter.EpochSchemaVersion,
		EpochID:       uuid.NewString(),
		WriterVersion: *writerVersion,
		Revision:      1,
		State:         callcounter.EpochStateLocalCommitted,
		Init: &callcounter.EpochInit{
			OperationID:  uuid.NewString(),
			AuthorizedAt: ts,
			ConsumedAt:   &ts,
			Operator:     strings.TrimSpace(*operator),
			InitialFloor: 0,
		},
		CreatedAt: ts,
	}
	checksum, err := e.ChecksumOf()
	if err != nil {
		return fmt.Errorf("init: 计算 checksum 失败: %w", err)
	}
	e.Checksum = checksum
	if err := e.Validate(now); err != nil {
		return fmt.Errorf("init: 生成的 epoch 未通过校验: %w", err)
	}
	raw, err := marshalJSONLine(e)
	if err != nil {
		return err
	}
	anchor := &callcounter.Anchor{
		SchemaVersion: callcounter.AnchorSchemaVersion,
		EpochID:       e.EpochID,
		Rev:           e.Revision,
	}
	anchorChecksum, err := anchor.ChecksumOf()
	if err != nil {
		return fmt.Errorf("init: 计算 anchor checksum 失败: %w", err)
	}
	anchor.Checksum = anchorChecksum
	anchorRaw, err := marshalJSONLine(anchor)
	if err != nil {
		return err
	}
	// 顺序：先零状态 Anchor，最后原子安装 Epoch。中断只会留下“无 Epoch + 零状态 Anchor”，
	// 重新 init 可安全替换；不会出现“已安装 Epoch 但数据卷缺 Anchor”的不可恢复组合。
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		return fmt.Errorf("init: 创建数据目录失败: %w", err)
	}
	anchorPath := callcounter.AnchorPath(ledgerPath(*dataDir))
	if err := writeAtomic(anchorPath, anchorRaw, 0o600); err != nil {
		return fmt.Errorf("init: 写入 anchor 失败: %w", err)
	}
	if err := applyDataOwner(out, []string{*dataDir, anchorPath}, ownerUID, ownerGID); err != nil {
		return fmt.Errorf("init: %w", err)
	}
	if err := writeAtomic(*epochPath, raw, 0o555); err != nil {
		return fmt.Errorf("init: 写入 epoch 失败: %w", err)
	}
	fmt.Fprintf(out, "init ok: epochId=%s revision=%d state=%s\n", e.EpochID, e.Revision, e.State)
	warnPermission(out)
	return nil
}

// ---------- export ----------

func cmdExport(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	epochPath := fs.String("epoch", "", "已安装的 epoch 路径（必填，必须为 LOCAL_COMMITTED）")
	dataDir := fs.String("data-dir", "", "预算数据目录（必填）")
	outDir := fs.String("out", "", "导出包目录（与 --package-root 二选一，必须不存在）")
	packageRoot := fs.String("package-root", "", "导出包根目录（与 --out 二选一；包目录名固定为 packageId）")
	anchorDir := fs.String("anchor-dir", "", "包外锚点目录（可选；提供则写入只增锚点与日志）")
	operator := fs.String("operator", "", "操作者标识（可选）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *epochPath == "" || *dataDir == "" {
		return errors.New("export: --epoch、--data-dir 均为必填")
	}
	outSet := strings.TrimSpace(*outDir) != ""
	rootSet := strings.TrimSpace(*packageRoot) != ""
	if outSet == rootSet {
		return errors.New("export: --out 与 --package-root 必须且只能提供一个")
	}
	e, err := callcounter.LoadEpoch(*epochPath, time.Now())
	if err != nil {
		return fmt.Errorf("export: 读取 epoch 失败: %w", err)
	}
	if e.State != callcounter.EpochStateLocalCommitted {
		return fmt.Errorf("export: 只允许从 LOCAL_COMMITTED 导出，当前 %s", e.State)
	}
	if e.Export != nil {
		return errors.New("export: epoch 已带导出凭证，拒绝重复导出")
	}
	cfg := budgetCfg(*epochPath, *dataDir, e.WriterVersion)
	res, err := callcounter.VerifyBudget(cfg)
	if err != nil {
		return fmt.Errorf("export: 导出前一致性校验失败: %w", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	exportedAt := now.Format(time.RFC3339)
	packageID := fmt.Sprintf("pkg-%s-%s", now.Format("20060102T150405Z"), uuid.NewString()[:8])
	var target string
	if rootSet {
		rootAbs, err := filepath.Abs(strings.TrimSpace(*packageRoot))
		if err != nil {
			return fmt.Errorf("export: 解析 package-root 失败: %w", err)
		}
		rootInfo, err := os.Stat(rootAbs)
		if err != nil || !rootInfo.IsDir() {
			return fmt.Errorf("export: --package-root 必须是已存在目录（先执行 provision）: %s", rootAbs)
		}
		target = filepath.Join(rootAbs, packageID)
	} else {
		abs, err := filepath.Abs(strings.TrimSpace(*outDir))
		if err != nil {
			return fmt.Errorf("export: 解析输出目录失败: %w", err)
		}
		target = abs
	}
	if _, err := os.Lstat(target); err == nil {
		return fmt.Errorf("export: 导出包目录已存在，拒绝覆盖: %s", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("export: 检查输出目录失败: %w", err)
	}
	parent := filepath.Dir(target)
	for _, stale := range findStaleStaging(parent, target) {
		fmt.Fprintf(out, "WARN: 发现疑似上次中断的 staging 目录（工具不会自动删除，请人工复核）: %s\n", stale)
	}
	stage, err := newStagingDir(parent, target)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	// 只清理本次创建且身份确认一致的 staging 目录。
	defer stage.cleanup()

	coreDigest, err := e.CoreDigest()
	if err != nil {
		return fmt.Errorf("export: 计算核心摘要失败: %w", err)
	}
	files := make([]ManifestFile, 0, 3)
	copyOne := func(src, name string, required bool) error {
		data, err := os.ReadFile(src)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && !required {
				return nil
			}
			return fmt.Errorf("export: 读取 %s 失败: %w", src, err)
		}
		if err := writeFileAtomic(filepath.Join(stage.path, name), data, 0o600); err != nil {
			return fmt.Errorf("export: 写入 %s 失败: %w", name, err)
		}
		sum := sha256.Sum256(data)
		files = append(files, ManifestFile{Path: name, Size: int64(len(data)), SHA256: strings.ToUpper(hex.EncodeToString(sum[:]))})
		return nil
	}
	if err := copyOne(ledgerPath(*dataDir), ledgerFileName, false); err != nil {
		return err
	}
	if err := copyOne(callcounter.AnchorPath(ledgerPath(*dataDir)), ledgerFileName+".anchor.json", true); err != nil {
		return err
	}
	if err := copyOne(ledgerPath(*dataDir)+".watermark", ledgerFileName+".watermark", false); err != nil {
		return err
	}

	manifest := Manifest{
		SchemaVersion:    1,
		PackageID:        packageID,
		EpochID:          e.EpochID,
		EpochCoreSHA256:  coreDigest,
		ExportedRevision: e.Revision,
		WriterVersion:    e.WriterVersion,
		ExportedAt:       exportedAt,
		RecordCount:      res.Records,
		Used:             res.Used,
		Files:            files,
	}
	manifestBytes, err := callcounter.CanonicalJSON(manifest)
	if err != nil {
		return fmt.Errorf("export: 序列化 manifest 失败: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(stage.path, manifestFileName), manifestBytes, 0o600); err != nil {
		return fmt.Errorf("export: 写入 manifest 失败: %w", err)
	}
	manifestSum := sha256.Sum256(manifestBytes)
	manifestSHA := strings.ToUpper(hex.EncodeToString(manifestSum[:]))

	candidate := *e
	candidate.State = callcounter.EpochStateActive
	candidate.Export = &callcounter.EpochExport{
		LastExportedAt:     exportedAt,
		LastVerifiedAt:     &exportedAt,
		LastPackageID:      packageID,
		LastManifestSHA256: manifestSHA,
	}
	checksum, err := candidate.ChecksumOf()
	if err != nil {
		return fmt.Errorf("export: 计算候选 epoch checksum 失败: %w", err)
	}
	candidate.Checksum = checksum
	if err := candidate.Validate(time.Now()); err != nil {
		return fmt.Errorf("export: 候选 ACTIVE epoch 未通过校验: %w", err)
	}
	epochRaw, err := marshalJSONLine(&candidate)
	if err != nil {
		return err
	}
	// 包内 epoch 与已安装 epoch 同一权限策略（0555 只读），保证 Linux 上 LoadEpoch 可校验。
	if err := writeFileAtomic(filepath.Join(stage.path, epochFileName), epochRaw, 0o555); err != nil {
		return fmt.Errorf("export: 写入包内 epoch 失败: %w", err)
	}

	// staging 内先做完整包内一致性自检；失败时不会留下正式包目录。
	if _, _, err := verifyPackage(stage.path, ""); err != nil {
		return fmt.Errorf("export: staging 包内自检失败（未安装正式包）: %w", err)
	}
	if err := stage.install(); err != nil {
		var syncErr *SyncAfterInstallError
		if errors.As(err, &syncErr) {
			return fmt.Errorf("export: 导出包已安装(%s)但父目录持久化未确认（不得自动回滚/删除，请人工复核后重新 verify）: %w", target, err)
		}
		return fmt.Errorf("export: %w", err)
	}
	// 正式包已原子安装；以下为包外锚点与日志（顺序冻结：单包锚点 → 日志）。
	anchored := false
	if strings.TrimSpace(*anchorDir) != "" {
		anchor := ExternalAnchor{
			SchemaVersion:    1,
			PackageID:        packageID,
			ManifestSHA256:   manifestSHA,
			EpochID:          e.EpochID,
			ExportedRevision: e.Revision,
			ExportedAt:       exportedAt,
			RecordedAt:       time.Now().UTC().Format(time.RFC3339),
			Operator:         strings.TrimSpace(*operator),
		}
		if err := writeExternalAnchor(*anchorDir, anchor); err != nil {
			var syncErr *SyncAfterInstallError
			if errors.As(err, &syncErr) {
				return fmt.Errorf("export: 导出包已安装(%s)，包外锚点已写入但持久化未确认（不得自动覆盖/删除，请人工复核后重新 verify）: %w", target, err)
			}
			return fmt.Errorf("export: 导出包已安装(%s)，写入包外锚点/日志失败（该包不可用于 advance；工具不自动删除、不自动补写，需人工复核）: %w", target, err)
		}
		if _, _, err := verifyPackage(target, *anchorDir); err != nil {
			return fmt.Errorf("export: 安装后正式自检失败（包已安装，需人工复核）: %w", err)
		}
		anchored = true
	} else {
		if _, _, err := verifyPackage(target, ""); err != nil {
			return fmt.Errorf("export: 安装后包内自检失败: %w", err)
		}
		fmt.Fprintln(out, "WARN: 未提供 --anchor-dir：该包没有包外锚点与锚点日志，只能作为候选材料，不能用于 advance")
	}
	fmt.Fprintf(out, "export ok: packageId=%s manifestSha256=%s records=%d used=%d files=%d\n",
		packageID, manifestSHA, res.Records, res.Used, len(files))
	if anchored {
		fmt.Fprintln(out, "EXPORT_RESULT=ANCHORED")
	} else {
		fmt.Fprintln(out, "EXPORT_RESULT=UNANCHORED")
	}
	return nil
}

// ---------- verify ----------

func cmdVerify(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	pkgDir := fs.String("package", "", "导出包目录（必填）")
	anchorDir := fs.String("anchor-dir", "", "包外锚点目录（正式校验必填）")
	candidateOnly := fs.Bool("candidate-only", false, "候选材料模式：跳过包外锚点校验，退出码 2（非正式 PASS）")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *pkgDir == "" {
		return errors.New("verify: --package 必填")
	}
	if *candidateOnly {
		m, e, err := verifyPackage(*pkgDir, "")
		if err != nil {
			return err
		}
		if *asJSON {
			payload := map[string]any{
				"result":    "CANDIDATE_ONLY",
				"formal":    false,
				"packageId": m.PackageID,
				"epochId":   e.EpochID,
				"revision":  e.Revision,
				"files":     len(m.Files),
			}
			raw, _ := marshalIndentJSON(payload)
			fmt.Fprintln(out, string(raw))
		} else {
			fmt.Fprintf(out, "CANDIDATE_ONLY: 包内部一致性通过；未验证包外锚点与 anchors.jsonl，不能作为正式验证结论: packageId=%s epochId=%s revision=%d files=%d\n",
				m.PackageID, e.EpochID, e.Revision, len(m.Files))
			fmt.Fprintln(out, "VERIFY_RESULT=CANDIDATE_ONLY")
		}
		return &ExitCodeError{Code: exitCodeCandidateOnly, Err: errors.New("候选验证通过但不是正式 PASS（CANDIDATE_ONLY）；正式验证必须提供 --anchor-dir 并核对锚点日志")}
	}
	if strings.TrimSpace(*anchorDir) == "" {
		return errors.New("verify: 正式校验必须提供 --anchor-dir；仅候选材料可用 --candidate-only")
	}
	m, e, err := verifyPackage(*pkgDir, *anchorDir)
	if err != nil {
		return err
	}
	if *asJSON {
		payload := map[string]any{
			"result":    "PASS",
			"formal":    true,
			"packageId": m.PackageID,
			"epochId":   e.EpochID,
			"revision":  e.Revision,
			"records":   m.RecordCount,
			"used":      m.Used,
			"files":     len(m.Files),
		}
		raw, _ := marshalIndentJSON(payload)
		fmt.Fprintln(out, string(raw))
		return nil
	}
	fmt.Fprintf(out, "verify ok: packageId=%s epochId=%s revision=%d records=%d used=%d files=%d\n",
		m.PackageID, e.EpochID, e.Revision, m.RecordCount, m.Used, len(m.Files))
	fmt.Fprintln(out, "VERIFY_RESULT=PASS")
	return nil
}

// verifyPackage 只读校验导出包（可选交叉核对包外锚点与 anchors.jsonl）。
func verifyPackage(pkgDir, anchorDir string) (*Manifest, *callcounter.Epoch, error) {
	e, err := callcounter.LoadEpoch(filepath.Join(pkgDir, epochFileName), time.Now())
	if err != nil {
		return nil, nil, fmt.Errorf("verify: 包内 epoch 校验失败: %w", err)
	}
	if e.State != callcounter.EpochStateActive || e.Export == nil {
		return nil, nil, fmt.Errorf("verify: 包内 epoch 必须是带导出凭证的 ACTIVE，当前 %s", e.State)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(pkgDir, manifestFileName))
	if err != nil {
		return nil, nil, fmt.Errorf("verify: 读取 manifest 失败: %w", err)
	}
	sum := sha256.Sum256(manifestBytes)
	manifestSHA := strings.ToUpper(hex.EncodeToString(sum[:]))
	if manifestSHA != e.Export.LastManifestSHA256 {
		return nil, nil, fmt.Errorf("verify: manifest 哈希不匹配（epoch 记录 %s，实际 %s）", e.Export.LastManifestSHA256, manifestSHA)
	}
	var m Manifest
	if err := json.Unmarshal(manifestBytes, &m); err != nil {
		return nil, nil, fmt.Errorf("verify: manifest 不是合法 JSON: %w", err)
	}
	if m.SchemaVersion != 1 {
		return nil, nil, fmt.Errorf("verify: manifest schemaVersion=%d", m.SchemaVersion)
	}
	if m.PackageID != e.Export.LastPackageID {
		return nil, nil, fmt.Errorf("verify: packageId 不一致（manifest %s，epoch %s）", m.PackageID, e.Export.LastPackageID)
	}
	if m.EpochID != e.EpochID {
		return nil, nil, errors.New("verify: epochId 不一致")
	}
	if m.ExportedRevision != e.Revision {
		return nil, nil, fmt.Errorf("verify: exportedRevision=%d 与 epoch.revision=%d 不一致", m.ExportedRevision, e.Revision)
	}
	if m.WriterVersion != e.WriterVersion {
		return nil, nil, errors.New("verify: writerVersion 不一致")
	}
	if m.ExportedAt != e.Export.LastExportedAt {
		return nil, nil, errors.New("verify: exportedAt 与 epoch.export.lastExportedAt 不一致")
	}
	core, err := e.CoreDigest()
	if err != nil {
		return nil, nil, fmt.Errorf("verify: 计算核心摘要失败: %w", err)
	}
	if core != m.EpochCoreSHA256 {
		return nil, nil, fmt.Errorf("verify: 核心摘要不匹配（manifest %s，epoch %s）", m.EpochCoreSHA256, core)
	}
	seen := make(map[string]bool, len(m.Files))
	for _, f := range m.Files {
		if f.Path == "" || strings.Contains(f.Path, "..") || filepath.IsAbs(f.Path) || strings.ContainsAny(f.Path, "/\\") {
			return nil, nil, fmt.Errorf("verify: 非法文件路径 %q", f.Path)
		}
		if seen[f.Path] {
			return nil, nil, fmt.Errorf("verify: manifest 重复登记文件 %q", f.Path)
		}
		seen[f.Path] = true
		data, err := os.ReadFile(filepath.Join(pkgDir, f.Path))
		if err != nil {
			return nil, nil, fmt.Errorf("verify: 缺少文件 %s: %w", f.Path, err)
		}
		if int64(len(data)) != f.Size {
			return nil, nil, fmt.Errorf("verify: %s 大小不符（manifest %d，实际 %d）", f.Path, f.Size, len(data))
		}
		s := sha256.Sum256(data)
		if strings.ToUpper(hex.EncodeToString(s[:])) != f.SHA256 {
			return nil, nil, fmt.Errorf("verify: %s 哈希不匹配", f.Path)
		}
	}
	if !hasFile(m.Files, ledgerFileName+".anchor.json") {
		return nil, nil, errors.New("verify: manifest 未登记 anchor")
	}
	if !hasFile(m.Files, ledgerFileName) {
		if _, err := os.Stat(filepath.Join(pkgDir, ledgerFileName)); err == nil {
			return nil, nil, errors.New("verify: 包内有 ledger 但 manifest 未登记")
		}
	}
	if !hasFile(m.Files, ledgerFileName+".watermark") && m.RecordCount > 0 {
		return nil, nil, errors.New("verify: 有记录但缺少 watermark 登记")
	}
	records, used, err := countLedger(filepath.Join(pkgDir, ledgerFileName))
	if err != nil {
		return nil, nil, err
	}
	if records != m.RecordCount || used != m.Used {
		return nil, nil, fmt.Errorf("verify: manifest 计数（%d/%d）与账本（%d/%d）不一致", m.RecordCount, m.Used, records, used)
	}
	// 包内只允许 manifest 登记的文件 + manifest + epoch；任何未知产物都拒绝。
	if err := verifyPackageLayout(pkgDir, &m); err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(anchorDir) != "" {
		if err := verifyExportAnchor(anchorDir, &m, manifestSHA); err != nil {
			return nil, nil, fmt.Errorf("verify: %w", err)
		}
	}
	return &m, e, nil
}

// verifyPackageLayout 拒绝包内未登记的文件（避免把半成品/残留误认为正式包）。
func verifyPackageLayout(pkgDir string, m *Manifest) error {
	allowed := map[string]bool{
		manifestFileName: true,
		epochFileName:    true,
	}
	for _, f := range m.Files {
		allowed[f.Path] = true
	}
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		return fmt.Errorf("verify: 读取包目录失败: %w", err)
	}
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() {
			return fmt.Errorf("verify: 包内存在未登记子目录 %s", name)
		}
		if !allowed[name] {
			return fmt.Errorf("verify: 包内存在 manifest 未登记的文件 %s", name)
		}
	}
	return nil
}

func hasFile(files []ManifestFile, name string) bool {
	for _, f := range files {
		if f.Path == name {
			return true
		}
	}
	return false
}

func countLedger(path string) (int, int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, 0, nil
		}
		return 0, 0, fmt.Errorf("verify: 读取账本失败: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return 0, 0, nil
	}
	count := 0
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		var rec struct {
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return 0, 0, fmt.Errorf("verify: 账本行不是合法 JSON: %w", err)
		}
		if rec.Kind == "reserved" {
			count++
		}
	}
	return count, count, nil
}

// ---------- advance ----------

func cmdAdvance(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("advance", flag.ContinueOnError)
	epochPath := fs.String("epoch", "", "目标 epoch 路径（必填）")
	dataDir := fs.String("data-dir", "", "预算数据目录（必填）")
	pkgDir := fs.String("package", "", "导出包目录（必填）")
	anchorDir := fs.String("anchor-dir", "", "包外锚点目录（必填：正式 ACTIVE 必须有可验证的包外锚点）")
	to := fs.String("to", "", "目标状态（当前仅支持 active）")
	confirm := fs.Bool("confirm", false, "确认执行状态推进（必填）")
	dataOwner := fs.String("data-owner", "", "数据目录属主 uid:gid（Linux；helper 容器用 10001:10001）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *epochPath == "" || *dataDir == "" || *pkgDir == "" {
		return errors.New("advance: --epoch、--data-dir、--package 必填")
	}
	if !*confirm {
		return errors.New("advance: 必须显式 --confirm")
	}
	if strings.ToLower(strings.TrimSpace(*to)) != "active" {
		return fmt.Errorf("advance: 仅支持 --to active，实际 %q", *to)
	}
	// B-1：正式 ACTIVE 不允许无锚点推进；空字符串与任意默认路径都不能绕过。
	if strings.TrimSpace(*anchorDir) == "" {
		return errors.New("advance: 必须提供 --anchor-dir（正式 ACTIVE 不允许无包外锚点推进）")
	}
	ownerUID, ownerGID := -1, -1
	if strings.TrimSpace(*dataOwner) != "" {
		uid, gid, err := parseOwnerSpec(*dataOwner)
		if err != nil {
			return fmt.Errorf("advance: %w", err)
		}
		ownerUID, ownerGID = uid, gid
	}
	m, _, err := verifyPackage(*pkgDir, *anchorDir)
	if err != nil {
		return fmt.Errorf("advance: 包验证失败: %w", err)
	}
	installed, err := callcounter.LoadEpoch(*epochPath, time.Now())
	if err != nil {
		return fmt.Errorf("advance: 读取已安装 epoch 失败: %w", err)
	}
	if installed.State != callcounter.EpochStateLocalCommitted {
		return fmt.Errorf("advance: 仅允许 LOCAL_COMMITTED → ACTIVE，当前 %s（禁止自动覆盖已有 ACTIVE Epoch）", installed.State)
	}
	installedCore, err := installed.CoreDigest()
	if err != nil {
		return fmt.Errorf("advance: 已安装 epoch 核心摘要失败: %w", err)
	}
	if installedCore != m.EpochCoreSHA256 {
		return errors.New("advance: 已安装 epoch 与导出包身份不一致（拒绝覆盖）")
	}
	epochRaw, err := os.ReadFile(filepath.Join(*pkgDir, epochFileName))
	if err != nil {
		return fmt.Errorf("advance: 读取包内 epoch 失败: %w", err)
	}
	if err := installAnchor(*pkgDir, *dataDir, m); err != nil {
		var syncErr *SyncAfterInstallError
		if errors.As(err, &syncErr) {
			return fmt.Errorf("advance: anchor 已写入但父目录持久化未确认，禁止自动覆盖或重建；请人工复核后重试: %w", err)
		}
		return fmt.Errorf("advance: 安装 anchor 失败: %w", err)
	}
	if err := applyDataOwner(out, []string{*dataDir, callcounter.AnchorPath(ledgerPath(*dataDir))}, ownerUID, ownerGID); err != nil {
		return fmt.Errorf("advance: %w", err)
	}
	if err := writeAtomic(*epochPath, epochRaw, 0o555); err != nil {
		var syncErr *SyncAfterInstallError
		if errors.As(err, &syncErr) {
			// ACTIVE epoch 已 rename 但目录同步失败：不得报告 advance ok，也不得自动回滚/覆盖。
			// 恢复语义：用只读 check 判断当前文件是否自洽（DURABILITY=UNKNOWN），由人工决定是否继续。
			return fmt.Errorf("advance: ACTIVE epoch 已安装但持久化未确认（不得自动覆盖或重建，请人工复核后执行 check 并决定是否继续）: %w", err)
		}
		return fmt.Errorf("advance: 安装 ACTIVE epoch 失败: %w", err)
	}
	got, err := os.ReadFile(*epochPath)
	if err != nil {
		return fmt.Errorf("advance: 安装后读取失败: %w", err)
	}
	if sha256.Sum256(got) != sha256.Sum256(epochRaw) {
		return errors.New("advance: 安装后字节与包内 epoch 不一致")
	}
	fmt.Fprintf(out, "advance ok: state=ACTIVE epochId=%s revision=%d packageId=%s\n", m.EpochID, m.ExportedRevision, m.PackageID)
	fmt.Fprintln(out, "ADVANCE_RESULT=PASS")
	warnPermission(out)
	return nil
}

// installAnchor 将包内 anchor 安装到数据目录；已存在时必须字节一致。
func installAnchor(pkgDir, dataDir string, m *Manifest) error {
	name := ledgerFileName + ".anchor.json"
	if !hasFile(m.Files, name) {
		return errors.New("advance: 包内缺少 anchor")
	}
	raw, err := os.ReadFile(filepath.Join(pkgDir, name))
	if err != nil {
		return fmt.Errorf("advance: 读取包内 anchor 失败: %w", err)
	}
	target := callcounter.AnchorPath(ledgerPath(dataDir))
	if existing, err := os.ReadFile(target); err == nil {
		if string(existing) != string(raw) {
			return fmt.Errorf("advance: 数据目录已有不同的 anchor，拒绝覆盖: %s", target)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("advance: 检查 anchor 失败: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("advance: 创建数据目录失败: %w", err)
	}
	if err := writeAtomic(target, raw, 0o600); err != nil {
		return fmt.Errorf("advance: 安装 anchor 失败: %w", err)
	}
	return nil
}

// ---------- helpers ----------

// SyncAfterInstallError 表示目标文件已完成 rename，但父目录同步失败：
// 安装结果存在，持久化状态未确认；调用方不得据此宣称成功，也不得自动覆盖或重建。
type SyncAfterInstallError struct{ Err error }

func (e *SyncAfterInstallError) Error() string {
	return "文件已 rename 但父目录同步失败（持久化未确认）: " + e.Err.Error()
}
func (e *SyncAfterInstallError) Unwrap() error { return e.Err }

// errDirSyncUnsupported 表示当前平台不支持目录持久化同步（例如 Windows）。
var errDirSyncUnsupported = errors.New("当前平台不支持目录持久化同步")

// 以下变量是可注入的测试缝；生产运行时指向真实实现。
var (
	syncFileFunc = func(f *os.File) error { return f.Sync() }
	syncDirFunc  = defaultSyncDir
	renameFunc   = os.Rename
)

func marshalJSONLine(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("序列化失败: %w", err)
	}
	return append(raw, '\n'), nil
}

// writeFileAtomic 写入文件并原子替换（用于 staging/包内文件）。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := syncFileFunc(tmp); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("文件 fsync 失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if os.PathSeparator == '\\' {
		// Windows 不允许 rename 覆盖只读文件；仅在本平台临时清位，Linux 不需要也不执行。
		if _, err := os.Stat(path); err == nil {
			_ = os.Chmod(path, 0o666)
		}
	}
	if err := renameFunc(tmpName, path); err != nil {
		return fmt.Errorf("原子 rename 失败: %w", err)
	}
	return nil
}

// writeAtomic 先写临时文件、设置目标权限、fsync，再原子 rename；并按平台能力同步父目录。
func writeAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := writeFileAtomic(path, data, perm); err != nil {
		return err
	}
	if err := syncDir(dir); err != nil {
		return &SyncAfterInstallError{Err: err}
	}
	return nil
}

func syncDir(dir string) error { return syncDirFunc(dir) }

// defaultSyncDir 同步父目录；打开失败与 fsync 失败都必须返回错误。
// Windows 等不支持目录 fsync 的平台返回明确的“不支持”错误，不得伪装成功。
func defaultSyncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("打开目录失败: %w", err)
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		if runtime.GOOS == "windows" {
			return fmt.Errorf("%w: %v", errDirSyncUnsupported, err)
		}
		return fmt.Errorf("目录 fsync 失败: %w", err)
	}
	return nil
}

// applyDataOwner 在 Linux 上把数据目录/数据文件属主设置为预算 UID/GID。
// helper 容器以 root 运行时必须显式做这一步，否则 API(10001) 无法读写运行数据。
func applyDataOwner(out io.Writer, paths []string, uid, gid int) error {
	if uid < 0 || gid < 0 {
		return nil
	}
	if runtime.GOOS != "linux" {
		fmt.Fprintf(out, "WARN-OWNER-SKIPPED: 当前平台不支持 chown，数据属主 %d:%d 未设置（生产必须在 Linux helper 内执行）\n", uid, gid)
		return nil
	}
	for _, path := range paths {
		if err := chownPath(path, uid, gid); err != nil {
			return fmt.Errorf("设置数据属主失败 %s: %w", path, err)
		}
		gotUID, gotGID, err := fileOwner(path)
		if err != nil {
			return fmt.Errorf("复核数据属主失败 %s: %w", path, err)
		}
		if gotUID != uid || gotGID != gid {
			return fmt.Errorf("数据属主复核失败 %s: 实际 %d:%d，要求 %d:%d", path, gotUID, gotGID, uid, gid)
		}
	}
	return nil
}

func warnPermission(out io.Writer) {
	if os.PathSeparator == '\\' {
		fmt.Fprintln(out, "WARN-PERMISSION-UNVERIFIED: 当前为 Windows 宿主，epoch 的 0555 权限语义需在 Linux helper 容器挂载后实测（H4）")
	}
}
