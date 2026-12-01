package config

import "testing"

func TestAIApplyDefaultsFixesMockProvider(t *testing.T) {
	ai := AIConfig{Provider: "deepseek", MaxRetries: 1}
	if err := ai.ApplyDefaults(); err != nil {
		t.Fatal(err)
	}
	if ai.Provider != "mock" {
		t.Fatalf("provider = %q", ai.Provider)
	}
}

func TestLoadIgnoresLegacyRemoteModelEnvironment(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AIH_AI_PROVIDER", "deepseek")
	t.Setenv("AIH_AI_MODEL", "deepseek-chat")
	t.Setenv("AIH_AI_BASE_URL", "https://api.deepseek.com")
	t.Setenv("AIH_AI_API_KEY", "synthetic-key")
	t.Setenv("AIH_AI_API_KEY_FILE", "C:/missing/key")
	t.Setenv("AIH_LLM_API_KEY", "synthetic-legacy-key")
	cfg, err := Load("testdata/minimal.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AI.Provider != "mock" {
		t.Fatalf("remote env activated provider: %q", cfg.AI.Provider)
	}
}

func TestLoadAppliesOfflineParameterDefaults(t *testing.T) {
	clearSecretEnv(t)
	t.Setenv("AIH_AI_PROVIDER", "")
	t.Setenv("AIH_AI_MODEL", "")
	cfg, err := Load("testdata/minimal.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AI.Provider != "mock" {
		t.Fatalf("provider=%q", cfg.AI.Provider)
	}
	if cfg.AI.Temperature < 0.29 || cfg.AI.Temperature > 0.31 {
		t.Fatalf("temperature=%v", cfg.AI.Temperature)
	}
	if cfg.AI.MaxRetries != 1 {
		t.Fatalf("max_retries=%d", cfg.AI.MaxRetries)
	}
}

func TestAIApplyDefaultsRejectsMaxRetriesOutOfRange(t *testing.T) {
	for _, tc := range []struct {
		value   int
		wantErr bool
	}{{0, false}, {1, false}, {2, false}, {-1, true}, {3, true}} {
		ai := AIConfig{MaxRetries: tc.value}
		err := ai.ApplyDefaults()
		if (err != nil) != tc.wantErr {
			t.Fatalf("max_retries=%d err=%v", tc.value, err)
		}
	}
}
