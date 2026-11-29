package main

// anchors.jsonl 一致性（P2-10-H4 E1）。
//
// 权威关系（冻结）：
//  1. 单包锚点 <packageId>.anchor.json 是对该导出包内容的权威承诺；
//  2. Epoch.export.* 是 local 状态侧对同一包身份的权威记录；
//  3. anchors.jsonl 是只追加的审计日志，必须与单包锚点逐字段一致，
//     但不代替单包锚点、也不代替 epoch 导出凭证。
//
// 因此正式验证（verify --anchor-dir）要求：日志结构合法、无重复、无冲突、
// 顺序单调，且必须存在与单包锚点完全一致的记录。任何缺失/截断/重复/冲突
// 都 fail-closed，工具绝不自动补写、绝不自动修复。
//
// 威胁模型：本日志用于发现意外损坏、截断、半写、历史被改写与多包分叉，
// 不能抵抗能同时改写单包锚点与日志的攻击者。若要抵抗后者，需要把日志/
// 锚点定期复制到受控的只追加外部存储（见 H4 运维文档），本工具不提供。

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"ai_health/internal/ai/callcounter"
)

// 锚点日志的明确错误分类；调用方与运维文档按这些类别处置，不自动修复。
var (
	ErrAnchorLogMissing   = errors.New("锚点日志缺失")
	ErrAnchorLogCorrupt   = errors.New("锚点日志损坏")
	ErrAnchorLogTruncated = errors.New("锚点日志截断")
	ErrAnchorLogDuplicate = errors.New("锚点日志重复")
	ErrAnchorLogMismatch  = errors.New("锚点日志与单包锚点不一致")
)

var anchorUUIDV4Pattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func anchorLogPath(dir string) string { return filepath.Join(dir, anchorLogName) }

func anchorFileName(packageID string) string { return packageID + ".anchor.json" }

// validateExternalAnchor 对单包锚点/日志记录做严格结构与时间校验。
func validateExternalAnchor(a *ExternalAnchor) error {
	if a.SchemaVersion != 1 {
		return fmt.Errorf("schemaVersion=%d（只接受 1）", a.SchemaVersion)
	}
	if strings.TrimSpace(a.PackageID) == "" || strings.ContainsAny(a.PackageID, " \t\r\n/\\") {
		return fmt.Errorf("packageId 非法: %q", a.PackageID)
	}
	if !isUpperHex64(a.ManifestSHA256) {
		return fmt.Errorf("manifestSha256 不是 64 位大写十六进制")
	}
	if !anchorUUIDV4Pattern.MatchString(a.EpochID) {
		return fmt.Errorf("epochId 不是 UUID v4")
	}
	if a.ExportedRevision < 1 {
		return fmt.Errorf("exportedRevision 必须 ≥ 1")
	}
	exportedAt, err := parseAnchorTime("exportedAt", a.ExportedAt, false)
	if err != nil {
		return err
	}
	recordedAt, err := parseAnchorTime("recordedAt", a.RecordedAt, true)
	if err != nil {
		return err
	}
	if recordedAt.Before(exportedAt) {
		return fmt.Errorf("recordedAt=%s 早于 exportedAt=%s", a.RecordedAt, a.ExportedAt)
	}
	if len(a.Operator) > 64 {
		return fmt.Errorf("operator 超过 64 字符")
	}
	return nil
}

// parseAnchorTime 解析 RFC3339 UTC 时间；allowNanos=false 时要求整秒。
func parseAnchorTime(field, value string, allowNanos bool) (time.Time, error) {
	if !strings.HasSuffix(value, "Z") {
		return time.Time{}, fmt.Errorf("%s 必须是 UTC（以 Z 结尾）: %q", field, value)
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s 非法: %v", field, err)
	}
	if !allowNanos && t.Nanosecond() != 0 {
		return time.Time{}, fmt.Errorf("%s 必须是整秒", field)
	}
	return t.UTC(), nil
}

// anchorEqual 逐字段比较单包锚点与日志记录。
func anchorEqual(a, b ExternalAnchor) bool {
	return a.SchemaVersion == b.SchemaVersion &&
		a.PackageID == b.PackageID &&
		a.ManifestSHA256 == b.ManifestSHA256 &&
		a.EpochID == b.EpochID &&
		a.ExportedRevision == b.ExportedRevision &&
		a.ExportedAt == b.ExportedAt &&
		a.RecordedAt == b.RecordedAt &&
		a.Operator == b.Operator
}

// readAnchorLog 只读解析并校验只追加日志。
// 缺失/截断/重复/冲突返回带分类的错误；绝不修改文件。
func readAnchorLog(dir string) ([]ExternalAnchor, error) {
	path := anchorLogPath(dir)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s 不存在（正式验证要求锚点日志）", ErrAnchorLogMissing, path)
		}
		return nil, fmt.Errorf("%w: 读取 %s 失败: %v", ErrAnchorLogCorrupt, path, err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: %s 为空文件", ErrAnchorLogCorrupt, path)
	}
	if data[len(data)-1] != '\n' {
		return nil, fmt.Errorf("%w: %s 最后一行没有结尾换行（半写/截断）", ErrAnchorLogTruncated, path)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	entries := make([]ExternalAnchor, 0, len(lines))
	seen := make(map[string]int, len(lines))
	var lastRecorded time.Time
	for i, line := range lines {
		lineNo := i + 1
		if strings.TrimSpace(line) == "" {
			return nil, fmt.Errorf("%w: 第 %d 行为空行", ErrAnchorLogCorrupt, lineNo)
		}
		var a ExternalAnchor
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&a); err != nil {
			return nil, fmt.Errorf("%w: 第 %d 行不是合法锚点 JSON: %v", ErrAnchorLogCorrupt, lineNo, err)
		}
		if dec.More() {
			return nil, fmt.Errorf("%w: 第 %d 行存在尾随内容", ErrAnchorLogCorrupt, lineNo)
		}
		if err := validateExternalAnchor(&a); err != nil {
			return nil, fmt.Errorf("%w: 第 %d 行: %v", ErrAnchorLogCorrupt, lineNo, err)
		}
		if prev, ok := seen[a.PackageID]; ok {
			return nil, fmt.Errorf("%w: packageId=%s 在第 %d 行重复（首次出现在第 %d 行）",
				ErrAnchorLogDuplicate, a.PackageID, lineNo, prev)
		}
		recorded, _ := parseAnchorTime("recordedAt", a.RecordedAt, true)
		if !lastRecorded.IsZero() && recorded.Before(lastRecorded) {
			return nil, fmt.Errorf("%w: 第 %d 行 recordedAt=%s 早于上一行（只追加顺序异常）",
				ErrAnchorLogCorrupt, lineNo, a.RecordedAt)
		}
		lastRecorded = recorded
		seen[a.PackageID] = lineNo
		entries = append(entries, a)
	}
	return entries, nil
}

// verifyAnchorLog 校验日志中恰好存在一条与单包锚点完全一致的记录。
func verifyAnchorLog(dir string, want ExternalAnchor) error {
	entries, err := readAnchorLog(dir)
	if err != nil {
		return err
	}
	var matched int
	for _, e := range entries {
		if e.PackageID != want.PackageID {
			continue
		}
		matched++
		if !anchorEqual(e, want) {
			return fmt.Errorf("%w: packageId=%s 的日志记录与单包锚点文件不一致", ErrAnchorLogMismatch, want.PackageID)
		}
	}
	if matched == 0 {
		return fmt.Errorf("%w: 日志中没有 packageId=%s 的记录（单包锚点存在但日志缺失，可能是导出崩溃窗口）",
			ErrAnchorLogMismatch, want.PackageID)
	}
	return nil
}

// readSingleExternalAnchor 读取并严格校验单包锚点文件。
func readSingleExternalAnchor(dir, packageID string) (ExternalAnchor, error) {
	var a ExternalAnchor
	path := filepath.Join(dir, anchorFileName(packageID))
	data, err := os.ReadFile(path)
	if err != nil {
		return a, fmt.Errorf("读取包外锚点失败: %w", err)
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return a, fmt.Errorf("包外锚点格式非法: %w", err)
	}
	if dec.More() {
		return a, errors.New("包外锚点存在尾随内容")
	}
	if err := validateExternalAnchor(&a); err != nil {
		return a, fmt.Errorf("包外锚点内容非法: %w", err)
	}
	if a.PackageID != packageID {
		return a, fmt.Errorf("包外锚点文件名与 packageId 不一致（文件名 %s，内容 %s）", packageID, a.PackageID)
	}
	return a, nil
}

// auditAnchorDir 对包外锚点目录做整目录审计：
//   - 每个 *.anchor.json 必须合法、文件名与 packageId 一致；
//   - 每个单包锚点必须能在日志中找到完全一致的记录（禁止孤立锚点）；
//   - 日志中存在但没有锚点文件的记录仅告警（历史归档被裁剪时不阻断）。
//
// 该函数只读，不写任何文件。
func auditAnchorDir(dir string) (warnings []string, err error) {
	entries, err := readAnchorLog(dir)
	if err != nil {
		return nil, err
	}
	logged := make(map[string]ExternalAnchor, len(entries))
	for _, e := range entries {
		logged[e.PackageID] = e
	}
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取包外锚点目录失败: %w", err)
	}
	seenFiles := make(map[string]bool)
	for _, ent := range dirEntries {
		if ent.IsDir() {
			warnings = append(warnings, fmt.Sprintf("锚点目录存在子目录（未审计）: %s", ent.Name()))
			continue
		}
		name := ent.Name()
		if name == anchorLogName {
			continue
		}
		if !strings.HasSuffix(name, ".anchor.json") {
			warnings = append(warnings, fmt.Sprintf("锚点目录存在未知文件（未纳入审计）: %s", name))
			continue
		}
		packageID := strings.TrimSuffix(name, ".anchor.json")
		anchor, err := readSingleExternalAnchor(dir, packageID)
		if err != nil {
			return nil, err
		}
		loggedAnchor, ok := logged[packageID]
		if !ok {
			return nil, fmt.Errorf("%w: 存在孤立单包锚点 %s（日志无对应记录）", ErrAnchorLogMismatch, name)
		}
		if !anchorEqual(anchor, loggedAnchor) {
			return nil, fmt.Errorf("%w: 单包锚点 %s 与日志记录不一致", ErrAnchorLogMismatch, name)
		}
		seenFiles[packageID] = true
	}
	for packageID := range logged {
		if !seenFiles[packageID] {
			warnings = append(warnings, fmt.Sprintf("日志中存在但锚点目录已无单包锚点文件（可能已归档）: %s", packageID))
		}
	}
	return warnings, nil
}

// appendAnchorLogFunc 是只追加日志写入的测试缝。
var appendAnchorLogFunc = realAppendAnchorLog

func realAppendAnchorLog(dir string, raw []byte) error {
	path := anchorLogPath(dir)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("打开锚点日志失败: %w", err)
	}
	n, err := f.Write(raw)
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("写入锚点日志失败: %w", err)
	}
	if n != len(raw) {
		_ = f.Close()
		return fmt.Errorf("锚点日志写入不完整: %d/%d 字节", n, len(raw))
	}
	if err := syncFileFunc(f); err != nil {
		_ = f.Close()
		return fmt.Errorf("锚点日志 fsync 失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("锚点日志关闭失败: %w", err)
	}
	if err := syncDir(dir); err != nil {
		return &SyncAfterInstallError{Err: err}
	}
	return nil
}

// writeExternalAnchor 先持久化单包锚点，再追加日志，并做写入后一致性自检。
// 顺序冻结：单包锚点 → 日志；两步都要求父目录同步成功。
// 任一步失败都不会自动删除已写入的单包锚点，也不会自动补写日志。
func writeExternalAnchor(dir string, a ExternalAnchor) error {
	if err := validateExternalAnchor(&a); err != nil {
		return fmt.Errorf("包外锚点非法: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建包外锚点目录失败: %w", err)
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("序列化包外锚点失败: %w", err)
	}
	raw = append(raw, '\n')
	target := filepath.Join(dir, anchorFileName(a.PackageID))
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("锚点已存在或无法创建（拒绝覆盖）: %w", err)
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return fmt.Errorf("写入包外锚点失败: %w", err)
	}
	if err := syncFileFunc(f); err != nil {
		_ = f.Close()
		return fmt.Errorf("包外锚点 fsync 失败: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("包外锚点关闭失败: %w", err)
	}
	// 单包锚点必须先持久化，再追加日志。
	if err := syncDir(dir); err != nil {
		return &SyncAfterInstallError{Err: err}
	}
	if err := appendAnchorLogFunc(dir, raw); err != nil {
		return err
	}
	// 写入后自检：日志必须已包含与单包锚点一致的记录。
	if err := verifyAnchorLog(dir, a); err != nil {
		return fmt.Errorf("锚点日志写入后自检失败: %w", err)
	}
	return nil
}

// verifyExportAnchor 是 verify/advance 的包外锚点校验入口（含日志一致性）。
func verifyExportAnchor(dir string, m *Manifest, manifestSHA string) error {
	anchor, err := readSingleExternalAnchor(dir, m.PackageID)
	if err != nil {
		return err
	}
	if anchor.ManifestSHA256 != manifestSHA {
		return fmt.Errorf("%w: 包外锚点的 manifestSha256 与 manifest 内容不一致（锚点 %s，实际 %s）",
			ErrAnchorLogMismatch, anchor.ManifestSHA256, manifestSHA)
	}
	if anchor.EpochID != m.EpochID || anchor.ExportedRevision != m.ExportedRevision || anchor.ExportedAt != m.ExportedAt {
		return fmt.Errorf("%w: 包外锚点与 manifest 身份字段不一致", ErrAnchorLogMismatch)
	}
	return verifyAnchorLog(dir, anchor)
}

// isUpperHex64 判断 s 是否为 64 位大写十六进制（与 callcounter 内部约定一致）。
func isUpperHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

// canonicalAnchorJSON 供测试与快照复用：规范 JSON（键升序、无空白）。
func canonicalAnchorJSON(a ExternalAnchor) ([]byte, error) {
	return callcounter.CanonicalJSON(a)
}
