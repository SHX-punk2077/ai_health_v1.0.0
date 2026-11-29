//go:build linux

package main

// Linux 平台能力：属主读取、chown、挂载点识别。
// 这些能力只在 helper 容器（Linux）内使用，用于验证 named volume 身份与权限边界。

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func fileOwner(path string) (int, int, error) {
	info, err := os.Stat(path)
	if err != nil {
		return -1, -1, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return -1, -1, fmt.Errorf("无法读取 %s 的属主信息", path)
	}
	return int(st.Uid), int(st.Gid), nil
}

func chownPath(path string, uid, gid int) error { return os.Chown(path, uid, gid) }

var mountEscapeReplacer = strings.NewReplacer(
	"\\040", " ",
	"\\011", "\t",
	"\\012", "\n",
	"\\134", "\\",
)

// mountInfoFor 返回路径对应的挂载 ID 及其是否为独立挂载点。
// 用于拒绝把预算文件写进镜像层/宿主目录，以及拒绝 epoch 与 data 共用同一个卷。
func mountInfoFor(path string) (mountID string, isMount bool, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false, err
	}
	abs = filepath.Clean(abs)
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return "", false, fmt.Errorf("读取 /proc/self/mountinfo 失败: %w", err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 5 {
			continue
		}
		mountPoint := mountEscapeReplacer.Replace(fields[4])
		if filepath.Clean(mountPoint) == abs {
			return fields[0], true, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", false, fmt.Errorf("解析 /proc/self/mountinfo 失败: %w", err)
	}
	return "", false, nil
}
