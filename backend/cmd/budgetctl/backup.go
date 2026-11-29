package main

// snapshot / verify-backup 子命令（P2-10-H4 E5 备份与恢复校验）。
//
// snapshot：只读一致性快照，作为命名卷备份的描述文件；
//   - 备份前必须通过 VerifyBudget（账本/水位/anchor 自洽）；
//   - 记录 epoch 身份、revision、文件 SHA-256、权限、属主、账本计数、
//     包外锚点与 anchors.jsonl 指纹；
//   - 数据目录出现未知文件或 API 锁文件时拒绝快照（拒绝在不一致状态下备份）。
//
// verify-backup：只读校验“恢复后的卷内容”与快照逐字段一致；
//   - 用于恢复前/后的完整性核对，不允许绕过预算完整性验证；
//   - 额外可用 --package-root 对 ACTIVE 导出链做正式验证；
//   - 权限/属主比较仅在 Linux（且以 root 运行时比较属主）执行，其他平台显式告警。

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ai_health/internal/ai/callcounter"
)

const snapshotSchemaVersion = 1

type snapshotFileFact struct {
	Name    string `json:"name"`
	Present bool   `json:"present"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	Mode    string `json:"mode"`
	UID     int    `json:"uid"`
	GID     int    `json:"gid"`
}

type snapshotEpochFact struct {
	EpochID       string           `json:"epochId"`
	State         string           `json:"state"`
	WriterVersion int              `json:"writerVersion"`
	Revision      uint64           `json:"revision"`
	Floor         uint64           `json:"floor"`
	Checksum      string           `json:"checksum"`
	File          snapshotFileFact `json:"file"`
}

type budgetSnapshot struct {
	SchemaVersion  int                `json:"schemaVersion"`
	Tool           string             `json:"tool"`
	CreatedAt      string             `json:"createdAt"`
	Epoch          snapshotEpochFact  `json:"epoch"`
	Records        int                `json:"records"`
	Used           int                `json:"used"`
	MaxSeq         uint64             `json:"maxSeq"`
	Ledger         snapshotFileFact   `json:"ledger"`
	Watermark      snapshotFileFact   `json:"watermark"`
	Anchor         snapshotFileFact   `json:"anchor"`
	DataDir        []snapshotFileFact `json:"dataDir"`
	ExternalAnchor *snapshotFileFact  `json:"externalAnchor,omitempty"`
	AnchorLog      *snapshotFileFact  `json:"anchorLog,omitempty"`
	PackageID      string             `json:"packageId,omitempty"`
}

func fileFactOf(name, path string) snapshotFileFact {
	fact := snapshotFileFact{Name: name}
	info, err := os.Stat(path)
	if err != nil {
		return fact
	}
	fact.Present = true
	fact.Size = info.Size()
	fact.Mode = fileModeString(info)
	fact.UID, fact.GID = fileOwnership(path)
	fact.SHA256, _ = fileSHA256OrEmpty(path)
	return fact
}

// scanDataDir 严格盘点数据目录；未知文件/子目录/锁文件一律拒绝。
func scanDataDir(dir string) ([]snapshotFileFact, error) {
	known := map[string]bool{
		ledgerFileName:                  true,
		ledgerFileName + ".anchor.json": true,
		ledgerFileName + ".watermark":   true,
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取数据目录失败: %w", err)
	}
	facts := make([]snapshotFileFact, 0, len(entries))
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() {
			return nil, fmt.Errorf("数据目录存在未知子目录 %s（只允许账本/水位/anchor 文件）", name)
		}
		if name == ledgerFileName+".lock" {
			return nil, fmt.Errorf("检测到 API 预算锁文件 %s：API 可能正在调用，备份前必须停止 API", name)
		}
		if !known[name] {
			return nil, fmt.Errorf("数据目录存在未知文件 %s（拒绝在不一致状态备份）", name)
		}
		facts = append(facts, fileFactOf(name, filepath.Join(dir, name)))
	}
	sort.Slice(facts, func(i, j int) bool { return facts[i].Name < facts[j].Name })
	return facts, nil
}

// collectSnapshot 只读采集一致性快照。
func collectSnapshot(epochPath, dataDir, anchorDir string) (*budgetSnapshot, *callcounter.Epoch, []string, error) {
	e, err := callcounter.LoadEpoch(epochPath, time.Now())
	if err != nil {
		return nil, nil, nil, err
	}
	res, err := callcounter.VerifyBudget(budgetCfg(epochPath, dataDir, e.WriterVersion))
	if err != nil {
		return nil, nil, nil, fmt.Errorf("备份前一致性校验失败: %w", err)
	}
	dataFacts, err := scanDataDir(dataDir)
	if err != nil {
		return nil, nil, nil, err
	}
	snap := &budgetSnapshot{
		SchemaVersion: snapshotSchemaVersion,
		Tool:          "budgetctl",
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		Epoch: snapshotEpochFact{
			EpochID:       e.EpochID,
			State:         e.State,
			WriterVersion: e.WriterVersion,
			Revision:      e.Revision,
			Floor:         e.Floor,
			Checksum:      e.Checksum,
			File:          fileFactOf(filepath.Base(epochPath), epochPath),
		},
		Records:   res.Records,
		Used:      res.Used,
		MaxSeq:    res.MaxSeq,
		Ledger:    fileFactOf(ledgerFileName, ledgerPath(dataDir)),
		Watermark: fileFactOf(ledgerFileName+".watermark", ledgerPath(dataDir)+".watermark"),
		Anchor:    fileFactOf(ledgerFileName+".anchor.json", callcounter.AnchorPath(ledgerPath(dataDir))),
		DataDir:   dataFacts,
	}
	var warnings []string
	if strings.TrimSpace(anchorDir) != "" {
		if e.State == callcounter.EpochStateActive && e.Export != nil {
			anchor, err := readSingleExternalAnchor(anchorDir, e.Export.LastPackageID)
			if err != nil {
				return nil, nil, nil, err
			}
			if err := verifyAnchorLog(anchorDir, anchor); err != nil {
				return nil, nil, nil, err
			}
			snap.PackageID = e.Export.LastPackageID
			fact := fileFactOf(anchorFileName(e.Export.LastPackageID), filepath.Join(anchorDir, anchorFileName(e.Export.LastPackageID)))
			snap.ExternalAnchor = &fact
			logFact := fileFactOf(anchorLogName, anchorLogPath(anchorDir))
			if !logFact.Present {
				return nil, nil, nil, fmt.Errorf("%w: %s 不存在", ErrAnchorLogMissing, anchorLogPath(anchorDir))
			}
			snap.AnchorLog = &logFact
			warnings, err = auditAnchorDir(anchorDir)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("锚点目录审计失败: %w", err)
			}
		} else {
			logFact := fileFactOf(anchorLogName, anchorLogPath(anchorDir))
			if logFact.Present {
				snap.AnchorLog = &logFact
			}
			warnings = append(warnings, "epoch 尚未 ACTIVE：快照只覆盖已安装状态与账本，不覆盖导出凭证链")
		}
	}
	return snap, e, warnings, nil
}

// writeSnapshotFile 原子写入快照描述文件（拒绝覆盖）。
func writeSnapshotFile(path string, snap *budgetSnapshot) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建快照目录失败: %w", err)
	}
	raw, err := callcounter.CanonicalJSON(snap)
	if err != nil {
		return fmt.Errorf("序列化快照失败: %w", err)
	}
	raw = append(raw, '\n')
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("快照文件已存在或无法创建（拒绝覆盖）: %w", err)
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return fmt.Errorf("写入快照失败: %w", err)
	}
	if err := syncFileFunc(f); err != nil {
		_ = f.Close()
		return fmt.Errorf("快照 fsync 失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("快照关闭失败: %w", err)
	}
	if err := syncDir(dir); err != nil {
		return &SyncAfterInstallError{Err: err}
	}
	return nil
}

// readSnapshotFile 严格读取快照（拒绝未知字段）。
func readSnapshotFile(path string) (*budgetSnapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取快照失败: %w", err)
	}
	var snap budgetSnapshot
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&snap); err != nil {
		return nil, fmt.Errorf("快照不是合法 JSON: %w", err)
	}
	if dec.More() {
		return nil, errors.New("快照存在尾随内容")
	}
	if snap.SchemaVersion != snapshotSchemaVersion {
		return nil, fmt.Errorf("快照 schemaVersion=%d（只接受 %d）", snap.SchemaVersion, snapshotSchemaVersion)
	}
	if snap.Tool != "budgetctl" {
		return nil, fmt.Errorf("快照 tool=%q 不是 budgetctl", snap.Tool)
	}
	return &snap, nil
}

// cmdSnapshot 生成只读一致性快照（备份前一致性门禁）。
func cmdSnapshot(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	epochPath := fs.String("epoch", "", "已安装 epoch 路径（必填）")
	dataDir := fs.String("data-dir", "", "预算数据目录（必填）")
	anchorDir := fs.String("anchor-dir", "", "包外锚点目录（ACTIVE 时必填）")
	outPath := fs.String("out", "", "快照输出文件路径（必填，必须不存在）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*epochPath) == "" || strings.TrimSpace(*dataDir) == "" || strings.TrimSpace(*outPath) == "" {
		return errors.New("snapshot: --epoch、--data-dir、--out 均为必填")
	}
	snap, e, warnings, err := collectSnapshot(*epochPath, *dataDir, *anchorDir)
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	if e.State == callcounter.EpochStateActive && e.Export != nil && strings.TrimSpace(*anchorDir) == "" {
		return errors.New("snapshot: ACTIVE epoch 必须提供 --anchor-dir 以记录导出凭证链")
	}
	if err := writeSnapshotFile(*outPath, snap); err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	for _, w := range warnings {
		fmt.Fprintf(out, "WARN: %s\n", w)
	}
	fmt.Fprintf(out, "SNAPSHOT_RESULT=OK path=%s epochId=%s revision=%d state=%s records=%d used=%d maxSeq=%d\n",
		*outPath, snap.Epoch.EpochID, snap.Epoch.Revision, snap.Epoch.State, snap.Records, snap.Used, snap.MaxSeq)
	if snap.PackageID != "" {
		fmt.Fprintf(out, "SNAPSHOT_CHAIN=ACTIVE_ANCHORED packageId=%s\n", snap.PackageID)
	} else {
		fmt.Fprintf(out, "SNAPSHOT_CHAIN=NO_EXPORT state=%s\n", snap.Epoch.State)
	}
	fmt.Fprintln(out, "NOTE: 备份请在 API 停止后进行；本快照只证明采集时文件自洽，不证明历史持久化")
	return nil
}

// compareFileFact 比较单个文件事实，返回不一致项。
func compareFileFact(kind string, want, got snapshotFileFact, checkPerm, checkOwner bool) []string {
	var out []string
	if want.Present != got.Present {
		out = append(out, fmt.Sprintf("%s 存在性不一致（快照 %t，当前 %t）", kind, want.Present, got.Present))
		return out
	}
	if !want.Present {
		return out
	}
	if want.Size != got.Size {
		out = append(out, fmt.Sprintf("%s 大小不一致（快照 %d，当前 %d）", kind, want.Size, got.Size))
	}
	if want.SHA256 != got.SHA256 {
		out = append(out, fmt.Sprintf("%s SHA-256 不一致（快照 %s，当前 %s）", kind, want.SHA256, got.SHA256))
	}
	if checkPerm && want.Mode != got.Mode {
		out = append(out, fmt.Sprintf("%s 权限不一致（快照 %s，当前 %s）", kind, want.Mode, got.Mode))
	}
	if checkOwner && (want.UID != got.UID || want.GID != got.GID) {
		out = append(out, fmt.Sprintf("%s 属主不一致（快照 %d:%d，当前 %d:%d）", kind, want.UID, want.GID, got.UID, got.GID))
	}
	return out
}

func compareInventory(want, got []snapshotFileFact, checkPerm, checkOwner bool) []string {
	var out []string
	wantMap := make(map[string]snapshotFileFact, len(want))
	for _, f := range want {
		wantMap[f.Name] = f
	}
	gotMap := make(map[string]snapshotFileFact, len(got))
	for _, f := range got {
		gotMap[f.Name] = f
	}
	nameSet := make(map[string]bool, len(wantMap)+len(gotMap))
	for name := range wantMap {
		nameSet[name] = true
	}
	for name := range gotMap {
		nameSet[name] = true
	}
	names := make([]string, 0, len(nameSet))
	for name := range nameSet {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, wok := wantMap[name]
		g, gok := gotMap[name]
		if !wok {
			out = append(out, fmt.Sprintf("数据目录存在快照未记录的文件: %s", name))
			continue
		}
		if !gok {
			out = append(out, fmt.Sprintf("数据目录缺少快照记录的文件: %s", name))
			continue
		}
		out = append(out, compareFileFact("数据目录文件 "+name, w, g, checkPerm, checkOwner)...)
	}
	return out
}

// cmdVerifyBackup 校验恢复后的卷内容与快照一致。
func cmdVerifyBackup(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("verify-backup", flag.ContinueOnError)
	snapshotPath := fs.String("snapshot", "", "快照文件路径（必填）")
	epochPath := fs.String("epoch", "", "恢复后 epoch 路径（必填）")
	dataDir := fs.String("data-dir", "", "恢复后预算数据目录（必填）")
	anchorDir := fs.String("anchor-dir", "", "恢复后包外锚点目录")
	packageRoot := fs.String("package-root", "", "恢复后导出包根目录（可选，ACTIVE 正式链校验）")
	expectEpochID := fs.String("expect-epoch-id", "", "期望 epochId（可选，恢复前人工核对）")
	expectRevision := fs.Uint64("expect-revision", 0, "期望 revision（可选，0 表示不校验）")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*snapshotPath) == "" || strings.TrimSpace(*epochPath) == "" || strings.TrimSpace(*dataDir) == "" {
		return errors.New("verify-backup: --snapshot、--epoch、--data-dir 均为必填")
	}
	snap, err := readSnapshotFile(*snapshotPath)
	if err != nil {
		return fmt.Errorf("verify-backup: %w", err)
	}
	if strings.TrimSpace(*expectEpochID) != "" && *expectEpochID != snap.Epoch.EpochID {
		return fmt.Errorf("verify-backup: 快照 epochId=%s 与期望 %s 不一致（恢复前核对失败，拒绝继续）", snap.Epoch.EpochID, *expectEpochID)
	}
	if *expectRevision != 0 && *expectRevision != snap.Epoch.Revision {
		return fmt.Errorf("verify-backup: 快照 revision=%d 与期望 %d 不一致（恢复前核对失败，拒绝继续）", snap.Epoch.Revision, *expectRevision)
	}
	current, e, warnings, err := collectSnapshot(*epochPath, *dataDir, *anchorDir)
	if err != nil {
		return fmt.Errorf("verify-backup: 当前状态不可采集: %w", err)
	}
	checkPerm := platformPermSemanticsSupported()
	checkOwner := checkPerm && os.Geteuid() == 0
	if checkPerm && !checkOwner {
		warnings = appendWarning(warnings, "当前不是 root：跳过属主(Uid/Gid)比较")
	}
	var mismatches []string
	if snap.Epoch.EpochID != current.Epoch.EpochID {
		mismatches = append(mismatches, fmt.Sprintf("epochId 不一致（快照 %s，当前 %s）", snap.Epoch.EpochID, current.Epoch.EpochID))
	}
	if snap.Epoch.State != current.Epoch.State {
		mismatches = append(mismatches, fmt.Sprintf("epoch state 不一致（快照 %s，当前 %s）", snap.Epoch.State, current.Epoch.State))
	}
	if snap.Epoch.WriterVersion != current.Epoch.WriterVersion {
		mismatches = append(mismatches, "writerVersion 不一致")
	}
	if snap.Epoch.Revision != current.Epoch.Revision {
		mismatches = append(mismatches, fmt.Sprintf("revision 不一致（快照 %d，当前 %d）", snap.Epoch.Revision, current.Epoch.Revision))
	}
	if snap.Epoch.Floor != current.Epoch.Floor {
		mismatches = append(mismatches, fmt.Sprintf("floor 不一致（快照 %d，当前 %d）", snap.Epoch.Floor, current.Epoch.Floor))
	}
	if snap.Epoch.Checksum != current.Epoch.Checksum {
		mismatches = append(mismatches, "epoch checksum 不一致")
	}
	mismatches = append(mismatches, compareFileFact("epoch 文件", snap.Epoch.File, current.Epoch.File, checkPerm, checkOwner)...)
	if snap.Records != current.Records {
		mismatches = append(mismatches, fmt.Sprintf("账本记录数不一致（快照 %d，当前 %d）", snap.Records, current.Records))
	}
	if snap.Used != current.Used {
		mismatches = append(mismatches, fmt.Sprintf("已用额度不一致（快照 %d，当前 %d）", snap.Used, current.Used))
	}
	if snap.MaxSeq != current.MaxSeq {
		mismatches = append(mismatches, fmt.Sprintf("maxSeq 不一致（快照 %d，当前 %d）", snap.MaxSeq, current.MaxSeq))
	}
	mismatches = append(mismatches, compareFileFact("账本", snap.Ledger, current.Ledger, checkPerm, checkOwner)...)
	mismatches = append(mismatches, compareFileFact("水位", snap.Watermark, current.Watermark, checkPerm, checkOwner)...)
	mismatches = append(mismatches, compareFileFact("账本锚点", snap.Anchor, current.Anchor, checkPerm, checkOwner)...)
	mismatches = append(mismatches, compareInventory(snap.DataDir, current.DataDir, checkPerm, checkOwner)...)
	if snap.ExternalAnchor != nil || snap.AnchorLog != nil {
		if strings.TrimSpace(*anchorDir) == "" {
			return errors.New("verify-backup: 快照记录了包外锚点，必须提供 --anchor-dir 复核")
		}
		if snap.ExternalAnchor != nil {
			if current.ExternalAnchor == nil {
				mismatches = append(mismatches, "当前缺少包外锚点记录")
			} else {
				mismatches = append(mismatches, compareFileFact("包外锚点", *snap.ExternalAnchor, *current.ExternalAnchor, checkPerm, checkOwner)...)
			}
		}
		if snap.AnchorLog != nil {
			if current.AnchorLog == nil {
				mismatches = append(mismatches, "当前缺少 anchors.jsonl")
			} else {
				mismatches = append(mismatches, compareFileFact("anchors.jsonl", *snap.AnchorLog, *current.AnchorLog, checkPerm, checkOwner)...)
			}
		}
		if snap.PackageID != "" {
			if current.PackageID != snap.PackageID {
				mismatches = append(mismatches, fmt.Sprintf("packageId 不一致（快照 %s，当前 %s）", snap.PackageID, current.PackageID))
			}
			if strings.TrimSpace(*packageRoot) != "" {
				if _, err := verifyExportChain(e, *packageRoot, *anchorDir); err != nil {
					mismatches = append(mismatches, "恢复后导出链正式校验失败: "+err.Error())
				}
			} else {
				warnings = appendWarning(warnings, "未提供 --package-root：未对恢复后的导出包做正式链校验")
			}
		}
	}
	result := "PASS"
	if len(mismatches) > 0 {
		result = "FAIL"
	}
	if *asJSON {
		payload := map[string]any{
			"result":     result,
			"mismatches": mismatches,
			"warnings":   warnings,
			"epochId":    snap.Epoch.EpochID,
			"revision":   snap.Epoch.Revision,
			"records":    snap.Records,
			"used":       snap.Used,
		}
		raw, _ := marshalIndentJSON(payload)
		fmt.Fprintln(out, string(raw))
	} else {
		for _, w := range warnings {
			fmt.Fprintf(out, "WARN: %s\n", w)
		}
		for _, m := range mismatches {
			fmt.Fprintf(out, "MISMATCH: %s\n", m)
		}
		fmt.Fprintf(out, "VERIFY_BACKUP_RESULT=%s epochId=%s revision=%d records=%d used=%d\n",
			result, snap.Epoch.EpochID, snap.Epoch.Revision, snap.Records, snap.Used)
	}
	if len(mismatches) > 0 {
		return fmt.Errorf("verify-backup: 恢复后卷内容与快照不一致（%d 项）", len(mismatches))
	}
	return nil
}
