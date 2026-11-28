package config

import (
	"testing"
)

func TestAIApplyDefaults(t *testing.T) {
	tests := []struct {
		name      string
		provider  string
		baseURL   string
		model     string
		wantURL   string
		wantModel string
		wantErr   bool
	}{
		{name: "空 provider 回落到 deepseek", provider: "", wantURL: "https://api.deepseek.com/v1", wantModel: "deepseek-chat"},
		{name: "大小写归一", provider: "QWEN", wantURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", wantModel: "qwen-plus"},
		{name: "glm 预置", provider: "glm", wantURL: "https://open.bigmodel.cn/api/paas/v4", wantModel: "glm-4-flash"},
		{name: "显式配置优先", provider: "moonshot", baseURL: "https://proxy.example.com/v1", model: "moonshot-v1-32k", wantURL: "https://proxy.example.com/v1", wantModel: "moonshot-v1-32k"},
		{name: "mock 不填端点", provider: "mock", wantURL: "", wantModel: ""},
		{name: "未知 provider 报错", provider: "ernie", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ai := AIConfig{Provider: tt.provider, BaseURL: tt.baseURL, Model: tt.model}
			err := ai.ApplyDefaults()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际通过：%+v", ai)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ai.BaseURL != tt.wantURL || ai.Model != tt.wantModel {
				t.Fatalf("base_url/model = %q/%q, want %q/%q", ai.BaseURL, ai.Model, tt.wantURL, tt.wantModel)
			}
		})
	}
}

// Validate 只做配置自洽校验，不把 API Key 当硬条件；「非 mock 且无 key 拒绝启动」
// 由 AIConfig.CheckStartupKey 在 main 里显式调用（可用 AIH_AI_ALLOW_NO_KEY=1 豁免）。
func TestValidateAllowsMissingAPIKey(t *testing.T) {
	base := Config{
		JWT:   JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
		MySQL: MySQLConfig{DSN: "root:root@tcp(127.0.0.1:3306)/ai_health"},
	}

	mock := base
	mock.AI = AIConfig{Provider: "mock"}
	if err := mock.Validate(); err != nil {
		t.Fatalf("mock 不应要求 api_key: %v", err)
	}

	real := base
	real.AI = AIConfig{Provider: "deepseek"}
	if err := real.Validate(); err != nil {
		t.Fatalf("缺 api_key 不应阻塞启动（只应告警）: %v", err)
	}

	withKey := base
	withKey.AI = AIConfig{Provider: "deepseek", APIKey: "sk-test"}
	if err := withKey.Validate(); err != nil {
		t.Fatalf("填了 api_key 不应报错: %v", err)
	}
	if withKey.AI.BaseURL == "" || withKey.AI.Model == "" {
		t.Fatalf("Validate 应补齐端点：%+v", withKey.AI)
	}
}

// S1：temperature / max_retries 的 0 都是合法值，默认值必须在读取层生效。
func TestLoadAppliesAIValueDefaults(t *testing.T) {
	t.Setenv("AIH_AI_API_KEY", "")
	t.Setenv("AIH_LLM_API_KEY", "")
	t.Setenv("AIH_AI_PROVIDER", "")
	t.Setenv("AIH_AI_MODEL", "")

	cfg, err := Load("testdata/minimal.yaml")
	if err != nil {
		t.Fatalf("load minimal config: %v", err)
	}
	if cfg.AI.Temperature < 0.29 || cfg.AI.Temperature > 0.31 {
		t.Fatalf("temperature 默认应为 0.3，实际 %v", cfg.AI.Temperature)
	}
	if cfg.AI.MaxRetries != 1 {
		t.Fatalf("max_retries 默认应为 1，实际 %d", cfg.AI.MaxRetries)
	}
	if cfg.AI.APIKeyEnv != DefaultAPIKeyEnv {
		t.Fatalf("api_key_env 默认应为 %q，实际 %q", DefaultAPIKeyEnv, cfg.AI.APIKeyEnv)
	}
}

// S1：密钥只认 AIH_AI_API_KEY，旧名 AIH_LLM_API_KEY 兼容回退并记录来源用于告警。
func TestLoadAPIKeyResolution(t *testing.T) {
	clear := func(t *testing.T) {
		t.Helper()
		t.Setenv("AIH_AI_API_KEY", "")
		t.Setenv("AIH_LLM_API_KEY", "")
	}

	t.Run("推荐变量优先", func(t *testing.T) {
		clear(t)
		t.Setenv(DefaultAPIKeyEnv, "sk-main")
		t.Setenv(LegacyAPIKeyEnv, "sk-legacy")
		cfg, err := Load("testdata/minimal.yaml")
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if cfg.AI.APIKey != "sk-main" || cfg.AI.APIKeySource != "env:"+DefaultAPIKeyEnv {
			t.Fatalf("应优先取 %s：key=%q source=%q", DefaultAPIKeyEnv, cfg.AI.APIKey, cfg.AI.APIKeySource)
		}
		if got := cfg.AI.DeprecatedAPIKeyEnv(); got != "" {
			t.Fatalf("使用推荐变量时不应有弃用告警，实际 %q", got)
		}
	})

	t.Run("旧变量回退并告警", func(t *testing.T) {
		clear(t)
		t.Setenv(LegacyAPIKeyEnv, "sk-legacy")
		cfg, err := Load("testdata/minimal.yaml")
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if cfg.AI.APIKey != "sk-legacy" || cfg.AI.APIKeySource != "legacy:"+LegacyAPIKeyEnv {
			t.Fatalf("应回退到旧变量：key=%q source=%q", cfg.AI.APIKey, cfg.AI.APIKeySource)
		}
		if got := cfg.AI.DeprecatedAPIKeyEnv(); got != LegacyAPIKeyEnv {
			t.Fatalf("DeprecatedAPIKeyEnv = %q, want %q", got, LegacyAPIKeyEnv)
		}
	})

	t.Run("未配置密钥", func(t *testing.T) {
		clear(t)
		cfg, err := Load("testdata/minimal.yaml")
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if cfg.AI.APIKey != "" || cfg.AI.KeyState() != "未配置" {
			t.Fatalf("无 key 时应为空且状态为未配置：%q/%q", cfg.AI.APIKey, cfg.AI.KeyState())
		}
		if cfg.AI.DeprecatedAPIKeyEnv() != "" {
			t.Fatalf("无 key 时不应有弃用告警")
		}
	})
}

// S1：非 mock provider 缺 key 必须在启动期失败，其余组合放行。
func TestCheckStartupKey(t *testing.T) {
	tests := []struct {
		name      string
		cfg       AIConfig
		allowNo   bool
		wantError bool
	}{
		{name: "deepseek 缺 key", cfg: AIConfig{Provider: "deepseek"}, wantError: true},
		{name: "deepseek 有 key", cfg: AIConfig{Provider: "deepseek", APIKey: "sk-x"}},
		{name: "mock 不需要 key", cfg: AIConfig{Provider: "mock"}},
		{name: "显式豁免", cfg: AIConfig{Provider: "deepseek"}, allowNo: true},
		{name: "AI 关闭时不校验", cfg: AIConfig{Provider: "deepseek", Enabled: boolPtr(false)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.cfg
			c.APIKeyEnv = DefaultAPIKeyEnv
			err := c.CheckStartupKey(tt.allowNo)
			if tt.wantError && err == nil {
				t.Fatalf("期望启动失败，实际通过：%+v", c)
			}
			if !tt.wantError && err != nil {
				t.Fatalf("不应阻塞启动：%v", err)
			}
		})
	}
}

func boolPtr(b bool) *bool { return &b }

// S1 补充：保留 ai.api_key 的兼容读取能力（不扩大业务代码改动），
// 同时记录「配置文件里有 key」这一事实，供启动期打印不含内容的安全告警。
func TestLoadDetectsAPIKeyInConfigFile(t *testing.T) {
	t.Run("仅配置文件有 key", func(t *testing.T) {
		t.Setenv(DefaultAPIKeyEnv, "")
		t.Setenv(LegacyAPIKeyEnv, "")

		cfg, err := Load("testdata/api_key_in_config.yaml")
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if cfg.AI.APIKey != "yaml-placeholder-not-a-real-key" {
			t.Fatalf("配置文件里的 api_key 应继续被读取，实际 %q", cfg.AI.APIKey)
		}
		if cfg.AI.APIKeySource != apiKeySourceConfig {
			t.Fatalf("来源应为 %q，实际 %q", apiKeySourceConfig, cfg.AI.APIKeySource)
		}
		if !cfg.AI.APIKeyFromConfigFile() {
			t.Fatal("配置文件里有 key 时应置位告警标记")
		}
		if cfg.AI.KeyState() != "已配置" {
			t.Fatalf("KeyState 应为已配置，实际 %q", cfg.AI.KeyState())
		}
		if cfg.AI.DeprecatedAPIKeyEnv() != "" {
			t.Fatal("配置文件来源不应触发弃用告警")
		}
	})

	t.Run("env 覆盖生效但配置文件里的 key 仍触发告警", func(t *testing.T) {
		t.Setenv(DefaultAPIKeyEnv, "env-wins")
		t.Setenv(LegacyAPIKeyEnv, "")

		cfg, err := Load("testdata/api_key_in_config.yaml")
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if cfg.AI.APIKey != "env-wins" || cfg.AI.APIKeySource != "env:"+DefaultAPIKeyEnv {
			t.Fatalf("env 应胜出：key=%q source=%q", cfg.AI.APIKey, cfg.AI.APIKeySource)
		}
		if !cfg.AI.APIKeyFromConfigFile() {
			t.Fatal("即使 env 胜出，配置文件里残留 key 仍应告警（文件可能被提交）")
		}
	})

	t.Run("配置文件无 key 不告警", func(t *testing.T) {
		t.Setenv(DefaultAPIKeyEnv, "")
		t.Setenv(LegacyAPIKeyEnv, "")

		cfg, err := Load("testdata/minimal.yaml")
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if cfg.AI.APIKeyFromConfigFile() {
			t.Fatal("配置文件没有 key 时不应告警")
		}
	})

	t.Run("AIH_AI_ALLOW_NO_KEY 只豁免启动检查", func(t *testing.T) {
		t.Setenv(DefaultAPIKeyEnv, "")
		t.Setenv(LegacyAPIKeyEnv, "")

		cfg, err := Load("testdata/minimal.yaml")
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if err := cfg.AI.CheckStartupKey(true); err != nil {
			t.Fatalf("显式豁免时不应阻塞启动: %v", err)
		}
		if cfg.AI.APIKey != "" || cfg.AI.KeyState() != "未配置" {
			t.Fatalf("豁免不代表拿到密钥：key=%q state=%q", cfg.AI.APIKey, cfg.AI.KeyState())
		}
	})
}

// max_retries 必须在 0~2 之间（D-P5）：配置层拒绝而不是静默夹取。
func TestAIApplyDefaultsRejectsMaxRetriesOutOfRange(t *testing.T) {
	cases := []struct {
		maxRetries int
		wantErr    bool
	}{
		{maxRetries: 0},
		{maxRetries: 1},
		{maxRetries: 2},
		{maxRetries: -1, wantErr: true},
		{maxRetries: 3, wantErr: true},
		{maxRetries: 100, wantErr: true},
	}
	for _, c := range cases {
		ai := AIConfig{Provider: "mock", MaxRetries: c.maxRetries}
		err := ai.ApplyDefaults()
		if c.wantErr && err == nil {
			t.Fatalf("max_retries=%d 期望报错，实际通过", c.maxRetries)
		}
		if !c.wantErr && err != nil {
			t.Fatalf("max_retries=%d 期望通过，实际 %v", c.maxRetries, err)
		}
	}
}
