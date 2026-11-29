package service_test

import (
	"errors"
	"net"
	"strings"
	"testing"

	driver "github.com/go-sql-driver/mysql"
)

const disposableTestDBName = "ai_health_s3d101_test"

// validateDisposableTestDSN 在建立任何测试数据库连接之前校验 DSN。
// 只允许显式 tcp/tcp4/tcp6 地址 + 本机回环主机 + 精确一次性测试库；
// 错误信息只描述失败类别，不回显 DSN、用户名或密码。
func validateDisposableTestDSN(dsn string) error {
	if strings.TrimSpace(dsn) == "" {
		return errors.New("测试 DSN 为空")
	}
	if _, err := rawTCPAddr(dsn); err != nil {
		return err
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil {
		return errors.New("测试 DSN 无法解析")
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Net)) {
	case "tcp", "tcp4", "tcp6":
	default:
		return errors.New("测试 DSN 必须使用 TCP 连接")
	}
	if strings.TrimSpace(cfg.Addr) == "" {
		return errors.New("测试 DSN 缺少显式 TCP 地址")
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(cfg.Addr))
	if err != nil {
		return errors.New("测试 DSN 的 TCP 地址无法解析")
	}
	if !isLoopbackHost(host) {
		return errors.New("测试 DSN 主机必须是本机回环地址")
	}
	if cfg.DBName != disposableTestDBName {
		return errors.New("测试 DSN 数据库名必须是 " + disposableTestDBName)
	}
	return nil
}

// rawTCPAddr 在解析前检查原始 DSN 的网络段，拒绝 tcp/db、tcp()/db 等
// 会被驱动补默认地址的写法；支持 user:pass@ 前缀与 ?param=value 后缀。
func rawTCPAddr(dsn string) (string, error) {
	rest := dsn
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		rest = rest[i+1:]
	}
	open := strings.Index(rest, "(")
	if open < 0 {
		return "", errors.New("测试 DSN 必须显式指定 tcp(...) 地址")
	}
	switch strings.ToLower(strings.TrimSpace(rest[:open])) {
	case "tcp", "tcp4", "tcp6":
	default:
		return "", errors.New("测试 DSN 必须显式指定 tcp(...) 地址")
	}
	closing := strings.Index(rest[open:], ")")
	if closing < 0 {
		return "", errors.New("测试 DSN 缺少 TCP 地址结束符")
	}
	addr := strings.TrimSpace(rest[open+1 : open+closing])
	if addr == "" {
		return "", errors.New("测试 DSN 的 TCP 地址为空")
	}
	if strings.ContainsAny(addr, "/?#") {
		return "", errors.New("测试 DSN 的 TCP 地址格式非法")
	}
	return addr, nil
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(host)
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	return ip != nil && ip.IsLoopback()
}

// TestValidateDisposableTestDSN 覆盖 DGUARD-01 至 DGUARD-12：
// 纯离线表驱动测试，不连接 MySQL/Redis，不读取环境变量。
func TestValidateDisposableTestDSN(t *testing.T) {
	const valid = "root:S3cret-Passw0rd@tcp(127.0.0.1:3306)/" + disposableTestDBName
	cases := []struct {
		id       string
		dsn      string
		wantPass bool
		leak     []string
	}{
		{"DGUARD-01 127.0.0.1+指定库", "tcp(127.0.0.1:3306)/" + disposableTestDBName, true, nil},
		{"DGUARD-02 localhost+指定库", "tcp(localhost:3306)/" + disposableTestDBName, true, nil},
		{"DGUARD-03 IPv6 loopback+指定库", "tcp([::1]:3306)/" + disposableTestDBName, true, nil},
		{"DGUARD-04 其他 loopback IP", "tcp(127.0.0.2:3306)/" + disposableTestDBName, true, nil},
		{"DGUARD-05 远程 IPv4", "tcp(203.0.113.10:3306)/" + disposableTestDBName, false, nil},
		{"DGUARD-06 远程域名", "tcp(db.example.com:3306)/" + disposableTestDBName, false, nil},
		{"DGUARD-07 ai_health_dev", "tcp(127.0.0.1:3306)/ai_health_dev", false, nil},
		{"DGUARD-08 其他 _test 库", "tcp(127.0.0.1:3306)/ai_health_rag_step2_test", false, nil},
		{"DGUARD-09 Unix socket", "unix(/tmp/mysql.sock)/" + disposableTestDBName, false, nil},
		{"DGUARD-10a 缺失库名", "tcp(127.0.0.1:3306)/", false, nil},
		{"DGUARD-10b DSN 格式错误", "%%%", false, nil},
		{"DGUARD-11a tcp/db", "tcp/" + disposableTestDBName, false, nil},
		{"DGUARD-11b tcp()/db", "tcp()/" + disposableTestDBName, false, nil},
		{"DGUARD-11c 缺失网络段", "/" + disposableTestDBName, false, nil},
		{"DGUARD-12a 合法三元组+凭据", valid, true, nil},
		{"DGUARD-12b 非法库名+凭据", "root:S3cret-Passw0rd@tcp(127.0.0.1:3306)/ai_health_dev", false, []string{"root", "S3cret-Passw0rd", "ai_health_dev"}},
		{"DGUARD-13 带查询参数", "tcp(127.0.0.1:3306)/" + disposableTestDBName + "?parseTime=true&loc=UTC", true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			err := validateDisposableTestDSN(tc.dsn)
			if tc.wantPass {
				if err != nil {
					t.Fatalf("应通过但被拒绝: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("应拒绝但通过")
			}
			msg := err.Error()
			for _, s := range tc.leak {
				if strings.Contains(msg, s) {
					t.Fatalf("错误信息泄露敏感片段 %q: %s", s, msg)
				}
			}
			if strings.Contains(msg, tc.dsn) {
				t.Fatalf("错误信息回显完整 DSN: %s", msg)
			}
		})
	}
}
