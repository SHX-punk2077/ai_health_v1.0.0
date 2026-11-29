package main

// 导出包 staging 原子安装（P2-10-H4 E2）。
//
// 目标语义：
//  1. 导出包先在同一文件系统的 staging 目录内完整生成并做包内一致性校验；
//  2. 校验通过后才原子 rename 安装到最终目录；目标已存在时拒绝覆盖；
//  3. staging 失败不得留下可被误认为正式包的产物；清理只作用于本次创建、
//     身份可确认的目录（os.SameFile + 旁路标记文件 token 双重确认），不删除未知目录；
//  4. 崩溃窗口可解释：残留 staging 目录带旁路标记 .budgetctl-staging-*.marker，
//     export 后续运行只告警、绝不自动删除；正式包目录只有在 rename 之后才存在。

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// stagingPrefix 是本次运行创建的 staging 目录前缀（唯一可自动清理的对象）。
const stagingPrefix = ".budgetctl-staging-"
const stagingMarkerSuffix = ".marker"

// stagingMarker 用于证明 staging 目录身份，防止误删他人目录。
// 标记文件写在 staging 目录之外（同级），因此不会进入正式导出包。
type stagingMarker struct {
	SchemaVersion int    `json:"schemaVersion"`
	Target        string `json:"target"`
	Token         string `json:"token"`
	CreatedAt     string `json:"createdAt"`
}

type stagingDir struct {
	path          string
	target        string
	token         string
	info          os.FileInfo
	markerRemoved bool
}

func stagingMarkerPath(dir string) string { return dir + stagingMarkerSuffix }

// sanitizeDirBase 把目标目录名收敛为可安全放入目录名的字符集。
func sanitizeDirBase(base string) string {
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		out = "pkg"
	}
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

func randomToken() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("生成 staging token 失败: %w", err)
	}
	return hex.EncodeToString(buf[:]), nil
}

// newStagingDir 在最终目录的父目录下创建同文件系统的 staging 目录。
func newStagingDir(parent, target string) (*stagingDir, error) {
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return nil, fmt.Errorf("创建导出包父目录失败: %w", err)
	}
	base := sanitizeDirBase(filepath.Base(target))
	path, err := os.MkdirTemp(parent, stagingPrefix+base+"-")
	if err != nil {
		return nil, fmt.Errorf("创建 staging 目录失败: %w", err)
	}
	info, statErr := os.Lstat(path)
	if statErr != nil {
		_ = os.RemoveAll(path)
		return nil, fmt.Errorf("staging 目录状态读取失败: %w", statErr)
	}
	token, err := randomToken()
	if err != nil {
		_ = os.RemoveAll(path)
		return nil, err
	}
	marker := stagingMarker{
		SchemaVersion: 1,
		Target:        target,
		Token:         token,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339Nano),
	}
	raw, err := json.Marshal(marker)
	if err != nil {
		_ = os.RemoveAll(path)
		return nil, fmt.Errorf("序列化 staging 标记失败: %w", err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(stagingMarkerPath(path), raw, 0o600); err != nil {
		_ = os.RemoveAll(path)
		return nil, fmt.Errorf("写入 staging 标记失败: %w", err)
	}
	return &stagingDir{path: path, target: target, token: token, info: info}, nil
}

// cleanup 只清理本次创建且身份确认一致的 staging 目录与旁路标记；绝不触碰未知目录。
func (s *stagingDir) cleanup() {
	if s == nil || s.path == "" {
		return
	}
	cur, err := os.Lstat(s.path)
	if err != nil || cur == nil || !cur.IsDir() {
		return
	}
	if !os.SameFile(s.info, cur) {
		return
	}
	if !s.markerRemoved {
		marker, err := readStagingMarker(s.path)
		if err != nil || marker.Token != s.token {
			return
		}
	}
	_ = os.RemoveAll(s.path)
	_ = os.Remove(stagingMarkerPath(s.path))
}

func readStagingMarker(stagingPath string) (*stagingMarker, error) {
	raw, err := os.ReadFile(stagingMarkerPath(stagingPath))
	if err != nil {
		return nil, err
	}
	var m stagingMarker
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// install 原子安装 staging 目录到最终目标；目标已存在则拒绝。
func (s *stagingDir) install() error {
	if _, err := os.Lstat(s.target); err == nil {
		return fmt.Errorf("导出包目录已存在，拒绝覆盖: %s", s.target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("检查输出目录失败: %w", err)
	}
	if err := renameFunc(s.path, s.target); err != nil {
		return fmt.Errorf("原子安装导出包失败: %w", err)
	}
	s.markerRemoved = true
	// rename 已生效：staging 路径不再存在，正式包目录内容只含包内文件。
	_ = os.Remove(stagingMarkerPath(s.path))
	if err := syncDir(filepath.Dir(s.target)); err != nil {
		return &SyncAfterInstallError{Err: err}
	}
	return nil
}

// findStaleStaging 只读探测同一目标的历史残留 staging 目录，仅用于告警。
func findStaleStaging(parent, target string) []string {
	base := sanitizeDirBase(filepath.Base(target))
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil
	}
	var out []string
	for _, ent := range entries {
		if !ent.IsDir() || !strings.HasPrefix(ent.Name(), stagingPrefix+base+"-") {
			continue
		}
		full := filepath.Join(parent, ent.Name())
		marker, err := readStagingMarker(full)
		if err != nil {
			out = append(out, ent.Name()+" (无标记，未确认身份)")
			continue
		}
		if marker.Target != target {
			continue
		}
		token := marker.Token
		if len(token) > 8 {
			token = token[:8]
		}
		out = append(out, ent.Name()+" (token="+token+")")
	}
	return out
}
