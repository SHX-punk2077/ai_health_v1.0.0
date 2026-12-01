package config

import (
	"os"
	"path/filepath"
	"testing"
)

// Remote-model environment variables left by an older deployment cannot change
// the fixed Mock provider or make OfflineChat require a model key.
func TestLoadAlwaysUsesMockProvider(t *testing.T) {
	clearSecretEnv(t)
	for name, value := range map[string]string{
		"AIH_AI_PROVIDER":     "deepseek",
		"AIH_AI_MODEL":        "deepseek-chat",
		"AIH_AI_BASE_URL":     "https://api.deepseek.com",
		"AIH_AI_API_KEY":      "synthetic-key",
		"AIH_AI_API_KEY_FILE": filepath.Join(t.TempDir(), "missing-key"),
		"AIH_LLM_API_KEY":     "synthetic-legacy-key",
	} {
		t.Setenv(name, value)
	}

	path := filepath.Join(t.TempDir(), "legacy-config.yaml")
	legacyYAML := "server:\n" +
		"  mode: debug\n" +
		"mysql:\n  dsn: root:root@tcp(127.0.0.1:3306)/ai_health\n" +
		"jwt:\n  secret: 0123456789abcdef0123456789abcdef\n" +
		"ai:\n  provider: deepseek\n  base_url: https://api.deepseek.com\n" +
		"  model: deepseek-chat\n  api_key: synthetic-key\n  api_key_env: AIH_AI_API_KEY\n"
	if err := os.WriteFile(path, []byte(legacyYAML), 0o600); err != nil {
		t.Fatalf("write legacy config fixture: %v", err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("legacy remote-model variables must not block offline config: %v", err)
	}
	if cfg.AI.Provider != "mock" {
		t.Fatalf("legacy variables changed provider: %q", cfg.AI.Provider)
	}
}

func TestLoadMissingConfigFileFailsClosed(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.yaml")
	if _, err := Load(missing); err == nil {
		t.Fatal("missing config must fail closed")
	}
}
