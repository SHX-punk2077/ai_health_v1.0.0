package callcounter

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AnchorSchemaVersion 是 anchor 的 schema 版本（R8 7.9 冻结）。
const AnchorSchemaVersion = 1

// anchorSuffix 由账本路径派生 anchor 路径（D-B5：<ledger>.anchor.json）。
const anchorSuffix = ".anchor.json"

// Anchor 是账本状态的派生快照（P-A，API 可写），用于 O(1) 一致性核对与
// 「删除账本不可静默归零」检测。字段集与 R8 7.9 一致，不再包含
// formatVersion / writerVersion / budgetEpoch / v2EffectiveAt。
type Anchor struct {
	SchemaVersion int    `json:"schemaVersion"`
	EpochID       string `json:"epochId"`
	Rev           uint64 `json:"rev"`
	MaxSeq        uint64 `json:"maxSeq"`
	TotalUsed     uint64 `json:"totalUsed"`
	Day           string `json:"day"`
	DayUsed       uint64 `json:"dayUsed"`
	LastTS        string `json:"lastTs"`
	Checksum      string `json:"checksum"`
}

// AnchorPath 返回账本对应的 anchor 路径。
func AnchorPath(ledgerPath string) string { return ledgerPath + anchorSuffix }

// ChecksumOf 复算 anchor 的 checksum（覆盖除 checksum 外全部字段）。
func (a *Anchor) ChecksumOf() (string, error) {
	cp := *a
	cp.Checksum = ""
	return checksumOf(cp)
}

// LoadAnchor 只读加载并校验 anchor；缺失/损坏一律 fail-closed，绝不重建。
func LoadAnchor(path string) (*Anchor, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrAnchorMissing, path)
		}
		return nil, fmt.Errorf("%w: 读取 %s 失败: %v", ErrAnchorInvalid, path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%w: %s 是目录", ErrAnchorInvalid, path)
	}
	if info.Size() <= 0 || info.Size() > epochFileMaxBytes {
		return nil, fmt.Errorf("%w: %s 大小非法（%d 字节）", ErrAnchorInvalid, path, info.Size())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: 读取 %s 失败: %v", ErrAnchorInvalid, path, err)
	}
	var a Anchor
	if err := decodeStrictJSON(data, &a); err != nil {
		return nil, fmt.Errorf("%w: JSON 解析失败: %v", ErrAnchorInvalid, err)
	}
	if err := a.validate(); err != nil {
		return nil, err
	}
	return &a, nil
}

func (a *Anchor) validate() error {
	if a.SchemaVersion != AnchorSchemaVersion {
		return fmt.Errorf("%w: schemaVersion=%d", ErrAnchorInvalid, a.SchemaVersion)
	}
	if !uuidV4Pattern.MatchString(a.EpochID) {
		return fmt.Errorf("%w: epochId 不是 UUID v4", ErrAnchorInvalid)
	}
	if a.Rev < 1 {
		return fmt.Errorf("%w: rev 必须 ≥ 1", ErrAnchorInvalid)
	}
	if a.Day != "" {
		if _, err := time.Parse(dayLayout, a.Day); err != nil {
			return fmt.Errorf("%w: day 不是 YYYY-MM-DD", ErrAnchorInvalid)
		}
	}
	if a.LastTS != "" {
		if _, err := time.Parse(time.RFC3339Nano, a.LastTS); err != nil {
			return fmt.Errorf("%w: lastTs 不是 RFC3339Nano", ErrAnchorInvalid)
		}
	}
	if !isUpperHex64(a.Checksum) {
		return fmt.Errorf("%w: checksum 不是 64 位大写十六进制", ErrAnchorInvalid)
	}
	want, err := a.ChecksumOf()
	if err != nil {
		return fmt.Errorf("%w: checksum 复算失败: %v", ErrAnchorInvalid, err)
	}
	if want != a.Checksum {
		return fmt.Errorf("%w: checksum 不匹配", ErrAnchorInvalid)
	}
	return nil
}

// VerifyAgainst 在开放生产预算之前核对 anchor 与 epoch、账本是否严格一致。
// 任何不一致都返回错误；不存在降级或自动重建路径。
func (a *Anchor) VerifyAgainst(e *Epoch, s *snapshotState) error {
	if e == nil {
		return fmt.Errorf("%w: 缺少 epoch，无法核对 anchor", ErrAnchorInvalid)
	}
	if !strings.EqualFold(a.EpochID, e.EpochID) {
		return fmt.Errorf("%w: anchor.epochId=%s 与 epoch.epochId=%s 不一致", ErrAnchorInvalid, a.EpochID, e.EpochID)
	}
	if a.Rev != e.Revision {
		return fmt.Errorf("%w: anchor.rev=%d 与 epoch.revision=%d 不一致", ErrAnchorInvalid, a.Rev, e.Revision)
	}
	if a.MaxSeq != s.maxSeq {
		return fmt.Errorf("%w: anchor.maxSeq=%d 与账本 maxSeq=%d 不一致", ErrAnchorInvalid, a.MaxSeq, s.maxSeq)
	}
	if a.TotalUsed != uint64(s.used) {
		return fmt.Errorf("%w: anchor.totalUsed=%d 与账本 used=%d 不一致", ErrAnchorInvalid, a.TotalUsed, s.used)
	}
	if a.Day != s.lastDay {
		return fmt.Errorf("%w: anchor.day=%q 与账本最后记录日=%q 不一致", ErrAnchorInvalid, a.Day, s.lastDay)
	}
	if a.DayUsed != uint64(s.dayCounts[s.lastDay]) && !(s.lastDay == "" && a.DayUsed == 0) {
		return fmt.Errorf("%w: anchor.dayUsed=%d 与账本当日计数=%d 不一致", ErrAnchorInvalid, a.DayUsed, s.dayCounts[s.lastDay])
	}
	if a.LastTS != s.lastTS {
		return fmt.Errorf("%w: anchor.lastTs=%q 与账本最后记录 ts=%q 不一致", ErrAnchorInvalid, a.LastTS, s.lastTS)
	}
	if e.Floor > a.TotalUsed {
		return fmt.Errorf("%w: epoch.floor=%d 大于 anchor.totalUsed=%d（疑似额度回退）", ErrAnchorInvalid, e.Floor, a.TotalUsed)
	}
	return nil
}

// buildAnchor 由当前账本快照与本次追加的记录构造新 anchor。
func buildAnchor(e *Epoch, seq uint64, used int, day string, dayUsed int, lastTS string) *Anchor {
	if used < 0 {
		used = 0
	}
	if dayUsed < 0 {
		dayUsed = 0
	}
	return &Anchor{
		SchemaVersion: AnchorSchemaVersion,
		EpochID:       e.EpochID,
		Rev:           e.Revision,
		MaxSeq:        seq,
		TotalUsed:     uint64(used),
		Day:           day,
		DayUsed:       uint64(dayUsed),
		LastTS:        lastTS,
	}
}

// writeAnchor 原子写入 anchor（临时文件 + fsync + rename），并复算 checksum。
func (c *Counter) writeAnchor(a *Anchor) error {
	cp := *a
	sum, err := cp.ChecksumOf()
	if err != nil {
		return fmt.Errorf("callcounter: anchor 序列化失败: %w", err)
	}
	cp.Checksum = sum
	payload, err := json.Marshal(cp)
	if err != nil {
		return fmt.Errorf("callcounter: anchor 序列化失败: %w", err)
	}
	payload = append(payload, 0x0a)
	path := c.anchorPath
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fileMode)
	if err != nil {
		return fmt.Errorf("callcounter: anchor 写入失败: %w", err)
	}
	if _, err := f.Write(payload); err != nil {
		_ = closeFileFunc(f)
		return fmt.Errorf("callcounter: anchor 写入失败: %w", err)
	}
	if err := syncFileFunc(f); err != nil {
		_ = f.Close()
		return fmt.Errorf("callcounter: anchor fsync 失败: %w", err)
	}
	if err := closeFileFunc(f); err != nil {
		return fmt.Errorf("callcounter: anchor 关闭失败: %w", err)
	}
	if err := renameFunc(tmp, path); err != nil {
		return fmt.Errorf("callcounter: anchor 原子替换失败: %w", err)
	}
	// P2-10-F9：rename 后同步父目录，失败 fail-closed 且保留已替换文件作为恢复证据。
	if err := syncDirForInstall(filepath.Dir(path)); err != nil {
		return &SyncAfterInstallError{Target: path, Err: err}
	}
	return nil
}

// persistAnchor 推进 anchor；测试可用 anchorWrite 注入确定性失败。
func (c *Counter) persistAnchor(a *Anchor) error {
	if c.anchorWrite != nil {
		return c.anchorWrite(a)
	}
	return c.writeAnchor(a)
}
