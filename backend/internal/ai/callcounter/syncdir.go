package callcounter

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

// errDirSyncUnsupported 表示当前平台不支持目录持久化同步（例如 Windows）。
// 生产运行环境是 Linux 容器（ext4 named volume），目录 fsync 可用；Windows 仅用于
// 开发/单元测试，因此在默认实现中返回明确错误而不是伪装成功。
var errDirSyncUnsupported = errors.New("当前平台不支持目录持久化同步")

// SyncAfterInstallError 表示文件已经完成原子 rename，但父目录同步失败：
// 安装结果存在于文件系统视图，但持久化未确认；调用方必须按 fail-closed 处理，
// 不得自动删除、回滚或重建该文件。语义与 cmd/budgetctl 的同名错误保持一致。
type SyncAfterInstallError struct {
	Target string
	Err    error
}

func (e *SyncAfterInstallError) Error() string {
	return "文件已替换但父目录同步失败（持久化未确认）: target=" + e.Target + " err=" + e.Err.Error()
}

func (e *SyncAfterInstallError) Unwrap() error { return e.Err }

// 以下变量是写入路径的最小注入点：生产默认值保持不变，测试可注入失败/记录顺序。
var (
	syncDirFunc   = defaultSyncDir
	syncFileFunc  = func(f *os.File) error { return f.Sync() }
	closeFileFunc = func(f *os.File) error { return f.Close() }
	renameFunc    = os.Rename
)

func syncDir(dir string) error { return syncDirFunc(dir) }

// syncDirForInstall 用于“文件已 rename 后的父目录同步”。
// Linux 生产容器（ext4 named volume）必须真实同步，失败即返回错误（fail-closed）。
// Windows 仅用于开发/单元测试，操作系统不支持目录 fsync；仅当错误明确是
// errDirSyncUnsupported 时按平台能力容忍，绝不吞掉真实的目录打开/同步错误。
func syncDirForInstall(dir string) error {
	err := syncDir(dir)
	if err == nil {
		return nil
	}
	if runtime.GOOS == "windows" && errors.Is(err, errDirSyncUnsupported) {
		return nil
	}
	return err
}

// defaultSyncDir 同步父目录；打开失败与 fsync 失败都必须返回错误。
// Windows 等不支持目录 fsync 的平台返回明确的“不支持”错误，不得伪装成功。
func defaultSyncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("打开目录失败: %w", err)
	}
	defer func() { _ = f.Close() }()
	if err := f.Sync(); err != nil {
		if runtime.GOOS == "windows" {
			return fmt.Errorf("%w: %v", errDirSyncUnsupported, err)
		}
		return fmt.Errorf("目录 fsync 失败: %w", err)
	}
	return nil
}
