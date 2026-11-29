package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeSecret 在临时目录写入合成假密钥文件（不是真实凭证）。
func writeSecret(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}
	return path
}

// clearSecretEnv 清理本测试涉及的敏感变量，避免宿主环境影响。
func clearSecretEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"AIH_JWT_SECRET", "AIH_JWT_SECRET_FILE",
		"AIH_MYSQL_DSN", "AIH_MYSQL_DSN_FILE",
		"AIH_INTERNAL_TOKEN", "AIH_INTERNAL_TOKEN_FILE",
		"AIH_RAG_INTERNAL_TOKEN", "AIH_RAG_INTERNAL_TOKEN_FILE",
		"AIH_AI_API_KEY", "AIH_AI_API_KEY_FILE", "AIH_LLM_API_KEY",
		"AIH_REDIS_PASSWORD", "AIH_REDIS_PASSWORD_FILE",
		"AIH_AI_PROVIDER", "AIH_AI_MODEL", "AIH_AI_BASE_URL",
	} {
		t.Setenv(name, "")
	}
}

// TestResolveSecretFromFile：_FILE 正常读取，且去掉行尾换行。
func TestResolveSecretFromFile(t *testing.T) {
	clearSecretEnv(t)
	path := writeSecret(t, "jwt", "synthetic-file-secret-value\n")
	t.Setenv("AIH_JWT_SECRET_FILE", path)

	value, src, err := resolveSecret("AIH_JWT_SECRET")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if value != "synthetic-file-secret-value" {
		t.Fatalf("value=%q, want trailing newline trimmed", value)
	}
	if src != secretSourceFile {
		t.Fatalf("source=%q, want %q", src, secretSourceFile)
	}
}

// TestResolveSecretFromEnv：仅环境变量时保持既有行为。
func TestResolveSecretFromEnv(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AIH_JWT_SECRET", "synthetic-env-secret-value")

	value, src, err := resolveSecret("AIH_JWT_SECRET")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if value != "synthetic-env-secret-value" || src != secretSourceEnv {
		t.Fatalf("value/source=%q/%q", value, src)
	}
}

// TestResolveSecretFileMissingFailsClosed：_FILE 指向不存在的文件必须报错，
// 且**不得**回退到同名的环境变量（防止静默使用旧凭证）。
func TestResolveSecretFileMissingFailsClosed(t *testing.T) {
	clearSecretEnv(t)
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	t.Setenv("AIH_JWT_SECRET_FILE", missing)
	// 关键：同时存在环境变量也不能被采用（但两者同时设置会先命中冲突规则，
	// 因此这里只验证 _FILE 单独存在时的缺失行为）。
	value, _, err := resolveSecret("AIH_JWT_SECRET")
	if err == nil {
		t.Fatalf("missing file must fail, got value=%q", value)
	}
	if !errors.Is(err, ErrSecretFileMissing) {
		t.Fatalf("error=%v, want ErrSecretFileMissing", err)
	}
	if strings.Contains(err.Error(), "synthetic") {
		t.Fatal("error must not contain secret content")
	}
}

// TestResolveSecretFileMissingDoesNotFallBackToEnv：即使环境变量也设置了，
// 只要 _FILE 存在就绝不回退；两者并存时返回冲突错误。
func TestResolveSecretFileMissingDoesNotFallBackToEnv(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AIH_JWT_SECRET", "synthetic-env-value")
	t.Setenv("AIH_JWT_SECRET_FILE", filepath.Join(t.TempDir(), "missing"))

	value, _, err := resolveSecret("AIH_JWT_SECRET")
	if err == nil {
		t.Fatalf("must fail, got value=%q", value)
	}
	if !errors.Is(err, ErrSecretConflict) {
		t.Fatalf("error=%v, want ErrSecretConflict (both sources set)", err)
	}
	if strings.Contains(err.Error(), "synthetic-env-value") {
		t.Fatal("error must not leak env value")
	}
}

// TestResolveSecretFileEmptyFailsClosed：空文件（含仅换行）必须 fail-closed。
func TestResolveSecretFileEmptyFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{"zero bytes", ""},
		{"only newline", "\n"},
		{"only whitespace", "   \n\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearSecretEnv(t)
			path := writeSecret(t, "empty", tc.content)
			t.Setenv("AIH_JWT_SECRET_FILE", path)

			_, _, err := resolveSecret("AIH_JWT_SECRET")
			if !errors.Is(err, ErrSecretFileEmpty) {
				t.Fatalf("error=%v, want ErrSecretFileEmpty", err)
			}
		})
	}
}

// TestResolveSecretFileIsDirectory：目录不是合法密钥文件。
func TestResolveSecretFileIsDirectory(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AIH_JWT_SECRET_FILE", t.TempDir())

	_, _, err := resolveSecret("AIH_JWT_SECRET")
	if !errors.Is(err, ErrSecretFileMissing) {
		t.Fatalf("error=%v, want ErrSecretFileMissing", err)
	}
}

// TestResolveSecretFileTooLarge：超大文件拒绝读取。
func TestResolveSecretFileTooLarge(t *testing.T) {
	clearSecretEnv(t)
	path := writeSecret(t, "big", strings.Repeat("A", maxSecretFileBytes+1))
	t.Setenv("AIH_JWT_SECRET_FILE", path)

	_, _, err := resolveSecret("AIH_JWT_SECRET")
	if err == nil || !strings.Contains(err.Error(), "过大") {
		t.Fatalf("error=%v, want size-limit error", err)
	}
}

// TestLoadFromSecretFiles：Load 能从 *_FILE 组装完整配置（JWT/MYSQL/两个内部 token）。
func TestLoadFromSecretFiles(t *testing.T) {
	clearSecretEnv(t)
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return p
	}
	t.Setenv("AIH_JWT_SECRET_FILE", write("jwt", strings.Repeat("j", 40)))
	t.Setenv("AIH_MYSQL_DSN_FILE", write("dsn", "aihealth:synthetic@tcp(mysql:3306)/ai_health?parseTime=true"))
	t.Setenv("AIH_INTERNAL_TOKEN_FILE", write("go", strings.Repeat("g", 40)))
	t.Setenv("AIH_RAG_INTERNAL_TOKEN_FILE", write("rag", strings.Repeat("r", 40)))
	t.Setenv("AIH_AI_PROVIDER", "mock")

	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("server:\n  mode: release\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.JWT.Secret != strings.Repeat("j", 40) {
		t.Fatal("jwt secret not loaded from file")
	}
	if !strings.Contains(cfg.MySQL.DSN, "aihealth:synthetic@") {
		t.Fatal("mysql dsn not loaded from file")
	}
	if cfg.Internal.Token != strings.Repeat("g", 40) {
		t.Fatal("internal token not loaded from file")
	}
	if cfg.RAG.InternalToken != strings.Repeat("r", 40) {
		t.Fatal("rag internal token not loaded from file")
	}
	// mock 模式：AI Key 必须为空，且不得因 _FILE 缺失而失败。
	if cfg.AI.APIKey != "" {
		t.Fatalf("mock deploy must not carry api key, got len=%d", len(cfg.AI.APIKey))
	}
}

// TestLoadMockDoesNotRequireAIKeyFile：Mock 模式不需要也不读取 AI Key 文件。
func TestLoadMockDoesNotRequireAIKeyFile(t *testing.T) {
	clearSecretEnv(t)
	dir := t.TempDir()
	t.Setenv("AIH_JWT_SECRET", strings.Repeat("k", 40))
	t.Setenv("AIH_MYSQL_DSN", "aihealth:synthetic@tcp(mysql:3306)/ai_health")
	t.Setenv("AIH_AI_PROVIDER", "mock")
	// 指向不存在的文件：mock 模式下不得因此失败。
	t.Setenv("AIH_AI_API_KEY_FILE", filepath.Join(dir, "missing-ai-key"))

	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("server:\n  mode: release\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("mock mode must not require AI key file: %v", err)
	}
	if cfg.AI.APIKey != "" || cfg.AI.Provider != "mock" {
		t.Fatalf("provider=%q keyLen=%d", cfg.AI.Provider, len(cfg.AI.APIKey))
	}
}

// TestLoadRealProviderRequiresKeyFile：非 mock 时 AI Key 文件缺失必须 fail-closed。
func TestLoadRealProviderRequiresKeyFile(t *testing.T) {
	clearSecretEnv(t)
	dir := t.TempDir()
	t.Setenv("AIH_JWT_SECRET", strings.Repeat("k", 40))
	t.Setenv("AIH_MYSQL_DSN", "aihealth:synthetic@tcp(mysql:3306)/ai_health")
	t.Setenv("AIH_AI_PROVIDER", "deepseek")
	t.Setenv("AIH_AI_BASE_URL", AuthorizedAIBaseURL)
	t.Setenv("AIH_AI_MODEL", AuthorizedAIModel)
	t.Setenv("AIH_AI_API_KEY_FILE", filepath.Join(dir, "missing-ai-key"))

	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("server:\n  mode: release\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := Load(cfgPath); !errors.Is(err, ErrSecretFileMissing) {
		t.Fatalf("error=%v, want ErrSecretFileMissing", err)
	}
}

// TestLoadJWTSecretFileEmptyFailsClosed：JWT 密钥文件为空时启动失败。
func TestLoadJWTSecretFileEmptyFailsClosed(t *testing.T) {
	clearSecretEnv(t)
	dir := t.TempDir()
	emptyPath := filepath.Join(dir, "empty-jwt")
	if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	t.Setenv("AIH_JWT_SECRET_FILE", emptyPath)
	t.Setenv("AIH_MYSQL_DSN", "aihealth:synthetic@tcp(mysql:3306)/ai_health")
	t.Setenv("AIH_AI_PROVIDER", "mock")

	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("server:\n  mode: release\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := Load(cfgPath); !errors.Is(err, ErrSecretFileEmpty) {
		t.Fatalf("error=%v, want ErrSecretFileEmpty", err)
	}
}

// TestSecretErrorsDoNotContainValues：所有错误路径都不得回显密钥内容。
func TestSecretErrorsDoNotContainValues(t *testing.T) {
	const sentinel = "SYNTHETIC-SENTINEL-DO-NOT-LEAK"
	clearSecretEnv(t)
	t.Setenv("AIH_JWT_SECRET", sentinel)
	t.Setenv("AIH_JWT_SECRET_FILE", filepath.Join(t.TempDir(), "missing"))

	_, _, err := resolveSecret("AIH_JWT_SECRET")
	if err == nil {
		t.Fatal("want error")
	}
	if strings.Contains(err.Error(), sentinel) {
		t.Fatalf("error leaked secret: %v", err)
	}
}
