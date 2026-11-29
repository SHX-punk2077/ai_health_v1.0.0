package config

import (
	"os"
	"path/filepath"
	"testing"
)

// clearMockGateEnv 清空可能影响 config.Load 的进程环境，避免宿主机变量污染用例；
// 测试结束时按原值恢复。
func clearMockGateEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"AIH_CONFIG", "AIH_SERVER_MODE", "AIH_MYSQL_DSN", "AIH_REDIS_ADDR", "AIH_REDIS_PASSWORD",
		"AIH_JWT_SECRET", "AIH_AI_API_KEY", "AIH_LLM_API_KEY", "AIH_AI_BASE_URL",
		"AIH_AI_PROVIDER", "AIH_AI_MODEL", "AIH_INTERNAL_TOKEN", "AIH_RAG_BASE_URL",
		"AIH_RAG_INTERNAL_TOKEN", "AIH_RAG_RERANK_ENABLED", "AIH_AI_ENABLED", "AIH_AI_ALLOW_NO_KEY",
	}
	for _, key := range keys {
		prev, ok := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
		if ok {
			k, v := key, prev
			t.Cleanup(func() { _ = os.Setenv(k, v) })
		}
	}
}

// writeDriftedAIConfig 写一个“历史漂移/恶意”配置文件：YAML 里仍声明 deepseek
// 端点、模型与一个明显假的 Key，用于验证显式 Mock 门禁不会携带这些物料。
func writeDriftedAIConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "server:\n" +
		"  addr: \"127.0.0.1:0\"\n" +
		"mysql:\n" +
		"  dsn: \"user:pass@tcp(127.0.0.1:3306)/ai_health\"\n" +
		"jwt:\n" +
		"  secret: \"0123456789abcdef0123456789abcdef\"\n" +
		"ai:\n" +
		"  provider: \"deepseek\"\n" +
		"  base_url: \"https://api.deepseek.com\"\n" +
		"  model: \"deepseek-flash\"\n" +
		"  api_key: \"yaml-fake-placeholder-not-real\"\n" +
		"  api_key_env: \"AIH_AI_API_KEY\"\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config fixture: %v", err)
	}
	return path
}

// P2-10-F8：显式 AIH_AI_PROVIDER=mock（普通部署由 Compose 固定注入）时，
// 配置层必须强制清空 model/base_url/api_key，即使 YAML 与其它环境变量携带真实物料。
func TestLoadExplicitMockEnvForcesSyntheticAIConfig(t *testing.T) {
	clearMockGateEnv(t)
	t.Setenv("AIH_AI_PROVIDER", "mock")
	t.Setenv("AIH_AI_MODEL", "host-model-should-be-cleared")
	t.Setenv("AIH_AI_BASE_URL", "https://host.invalid/v1")
	t.Setenv("AIH_AI_API_KEY", "test-sentinel-not-a-real-key")

	cfg, err := Load(writeDriftedAIConfig(t))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AI.Provider != "mock" {
		t.Fatalf("provider = %q, want mock", cfg.AI.Provider)
	}
	if cfg.AI.Model != "" {
		t.Fatalf("mock 部署 model 必须为空，实际 %q", cfg.AI.Model)
	}
	if cfg.AI.BaseURL != "" {
		t.Fatalf("mock 部署 base_url 必须为空，实际 %q", cfg.AI.BaseURL)
	}
	if cfg.AI.APIKey != "" || cfg.AI.KeyState() != "未配置" {
		t.Fatalf("mock 部署 api_key 必须未配置，实际 %q/%q", cfg.AI.APIKey, cfg.AI.KeyState())
	}
	if cfg.AI.APIKeySource != "" {
		t.Fatalf("mock 部署 APIKeySource 必须为空，实际 %q", cfg.AI.APIKeySource)
	}
	// 清空运行态物料不等于抹掉“YAML 曾写 key”的事实；启动告警仍需保留。
	if !cfg.AI.APIKeyFromConfigFile() {
		t.Fatal("YAML 中曾写 key 的告警事实应保留")
	}
}

// 对照用例：没有显式 AIH_AI_PROVIDER=mock 时不会触发配置层清空。
// 这用于说明普通部署的安全性来自 Compose 固定注入 mock（见 verify-mock-gate.ps1），
// 而不是依赖 YAML 自身干净；不要删除该对照用例。
func TestLoadWithoutExplicitMockEnvKeepsYAMLProvider(t *testing.T) {
	clearMockGateEnv(t)
	cfg, err := Load(writeDriftedAIConfig(t))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AI.Provider != "deepseek" || cfg.AI.Model != "deepseek-flash" || cfg.AI.BaseURL != "https://api.deepseek.com" {
		t.Fatalf("未显式 mock 时应保留 YAML 值，实际 %q/%q/%q", cfg.AI.Provider, cfg.AI.Model, cfg.AI.BaseURL)
	}
	if cfg.AI.APIKey != "yaml-fake-placeholder-not-real" {
		t.Fatalf("未显式 mock 时 YAML key 兼容读取应保留，实际 %q", cfg.AI.APIKey)
	}
}

// 配置文件缺失时必须直接失败，不能静默回落到任何“真实 Provider 默认值”。
func TestLoadMissingConfigFileFailsClosed(t *testing.T) {
	clearMockGateEnv(t)
	missing := filepath.Join(t.TempDir(), "absent.yaml")
	if _, err := Load(missing); err == nil {
		t.Fatal("缺失配置文件必须让 Load 失败（fail-closed）")
	}
}

// 显式真实 Provider 时不得被 Mock 清空逻辑误伤：既有授权三元组校验与启动密钥
// 校验必须保持原语义（本用例只验证配置层，不发起真实调用）。
func TestLoadExplicitRealProviderKeepsAuthorizedTriple(t *testing.T) {
	clearMockGateEnv(t)
	t.Setenv("AIH_AI_PROVIDER", "deepseek")
	t.Setenv("AIH_AI_MODEL", "deepseek-flash")
	t.Setenv("AIH_AI_BASE_URL", "https://api.deepseek.com")
	t.Setenv("AIH_AI_API_KEY", "test-sentinel-not-a-real-key")

	cfg, err := Load(writeDriftedAIConfig(t))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AI.Provider != "deepseek" || cfg.AI.Model != "deepseek-flash" || cfg.AI.BaseURL != "https://api.deepseek.com" {
		t.Fatalf("显式真实 Provider 三元组被错误修改：%+v", cfg.AI)
	}
	if err := cfg.AI.CheckStartupKey(false); err != nil {
		t.Fatalf("显式真实 Provider + key 应通过启动密钥检查: %v", err)
	}
	if err := cfg.AI.CheckAuthorizedTarget(); err != nil {
		t.Fatalf("授权三元组应保持不变: %v", err)
	}
}
