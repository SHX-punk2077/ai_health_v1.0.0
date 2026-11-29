package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// SecretFileSuffix 是"密钥文件注入"变量的固定后缀（P2-10-R6-D）。
//
// 约定：任何敏感配置 NAME 都可以改用 NAME_FILE 注入；NAME_FILE 的值是
// 宿主机（或容器内）只读文件的路径，文件内容即配置值。
const SecretFileSuffix = "_FILE"

// maxSecretFileBytes 限制密钥文件大小，避免误挂载大文件导致内存浪费。
const maxSecretFileBytes = 64 << 10

var (
	// ErrSecretFileMissing 表示 *_FILE 指向的文件不存在或不是普通文件。
	ErrSecretFileMissing = errors.New("config: 密钥文件不存在")
	// ErrSecretFileEmpty 表示密钥文件内容为空（去除行尾换行后）。
	ErrSecretFileEmpty = errors.New("config: 密钥文件内容为空")
	// ErrSecretConflict 表示 NAME 与 NAME_FILE 同时提供，来源不确定。
	ErrSecretConflict = errors.New("config: 密钥环境变量与密钥文件同时配置")
)

// secretSource 标记敏感配置的取值来源，仅用于启动日志与诊断，不含内容。
type secretSource string

const (
	secretSourceNone secretSource = "none"
	secretSourceEnv  secretSource = "env"
	secretSourceFile secretSource = "file"
)

// resolveSecret 按确定性优先级解析一个敏感配置项。
//
// 规则（fail-closed，不存在静默回退）：
//  1. NAME 与 NAME_FILE 都非空 → 返回 ErrSecretConflict，拒绝启动；
//  2. NAME_FILE 非空 → 读取该文件；缺失/为空/不可读/超限一律报错，
//     **绝不回退到 NAME**（避免"文件损坏却静默用了旧环境变量"）；
//  3. 仅 NAME 非空 → 使用环境变量（开发与既有部署兼容）；
//  4. 两者都为空 → 返回空值，是否允许为空由调用方校验。
//
// 返回的错误文案只包含变量名与文件路径，不包含任何密钥内容。
func resolveSecret(name string) (string, secretSource, error) {
	fileVar := name + SecretFileSuffix
	filePath := strings.TrimSpace(os.Getenv(fileVar))
	envValue := os.Getenv(name)

	if filePath != "" && envValue != "" {
		return "", secretSourceNone, fmt.Errorf(
			"%w: %s 与 %s 不能同时设置（请二选一；生产推荐只用 %s）",
			ErrSecretConflict, name, fileVar, fileVar)
	}
	if filePath != "" {
		value, err := readSecretFile(fileVar, filePath)
		if err != nil {
			return "", secretSourceNone, err
		}
		return value, secretSourceFile, nil
	}
	if envValue != "" {
		return envValue, secretSourceEnv, nil
	}
	return "", secretSourceNone, nil
}

// readSecretFile 只读取一次文件并去掉行尾换行；错误信息不含文件内容。
func readSecretFile(fileVar, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: %s=%s", ErrSecretFileMissing, fileVar, path)
		}
		return "", fmt.Errorf("config: 读取密钥文件失败: %s=%s: %v", fileVar, path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("%w: %s=%s 是目录，必须是普通文件", ErrSecretFileMissing, fileVar, path)
	}
	if info.Size() <= 0 {
		return "", fmt.Errorf("%w: %s=%s", ErrSecretFileEmpty, fileVar, path)
	}
	if info.Size() > maxSecretFileBytes {
		return "", fmt.Errorf("config: 密钥文件过大（上限 %d 字节）: %s=%s", maxSecretFileBytes, fileVar, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("config: 读取密钥文件失败: %s=%s: %v", fileVar, path, err)
	}
	value := strings.TrimRight(string(raw), "\r\n")
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%w: %s=%s", ErrSecretFileEmpty, fileVar, path)
	}
	return value, nil
}
