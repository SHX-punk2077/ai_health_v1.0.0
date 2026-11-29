//go:build !linux

package main

// 非 Linux 平台（Windows/macOS）不提供 POSIX 属主与挂载点语义。
// 生产 helper 必须在 Linux 容器内运行；宿主机上运行只用于单元测试。

import "fmt"

func fileOwner(path string) (int, int, error) { return -1, -1, nil }

func chownPath(path string, uid, gid int) error {
	return fmt.Errorf("当前平台不支持 chown（必须在 Linux helper 容器内执行）")
}

func mountInfoFor(path string) (mountID string, isMount bool, err error) {
	return "", false, nil
}
