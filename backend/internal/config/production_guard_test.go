package config

import (
	"strings"
	"testing"
)

// guardBoolPtr 只用于本文件的启用/关闭开关，避免与既有测试助手重名。
func guardBoolPtr(v bool) *bool { return &v }

// TestCheckAuthorizedTarget 覆盖 ST-5 至 ST-13：白名单唯一三元组、拒绝集、豁免与归一化。
// 全部为纯方法离线测试：不读环境变量、不读真实 Key、不触碰 DB/Redis/网络。
func TestCheckAuthorizedTarget(t *testing.T) {
	enabled := guardBoolPtr(true)
	legal := func() *AIConfig {
		return &AIConfig{
			Enabled:  enabled,
			Provider: "deepseek",
			Model:    "deepseek-flash",
			BaseURL:  "https://api.deepseek.com",
		}
	}
	assertPass := func(t *testing.T, cfg *AIConfig) {
		t.Helper()
		if err := cfg.CheckAuthorizedTarget(); err != nil {
			t.Fatalf("应通过但被拒绝: %v", err)
		}
	}
	assertReject := func(t *testing.T, cfg *AIConfig, want ...string) string {
		t.Helper()
		err := cfg.CheckAuthorizedTarget()
		if err == nil {
			t.Fatal("应拒绝但通过")
		}
		msg := err.Error()
		for _, w := range want {
			if !strings.Contains(msg, w) {
				t.Fatalf("错误文案缺少 %q: %s", w, msg)
			}
		}
		return msg
	}

	t.Run("ST-5 合法三元组", func(t *testing.T) {
		assertPass(t, legal())
	})

	t.Run("ST-6 非白名单 Provider 拒绝", func(t *testing.T) {
		for _, provider := range []string{"qwen", "glm", "moonshot", "openai", "ernie", "deepseek-x", ""} {
			cfg := legal()
			cfg.Provider = provider
			assertReject(t, cfg, provider, AuthorizedAIProvider, AuthorizedAIModel, AuthorizedAIBaseURL)
		}
	})

	t.Run("ST-7 模型陷阱拒绝", func(t *testing.T) {
		for _, model := range []string{"", "deepseek-chat", "deepseek-flash-x", "DEEPSEEK-FLASH"} {
			cfg := legal()
			cfg.Model = model
			assertReject(t, cfg, model, AuthorizedAIModel)
		}
	})

	t.Run("ST-7 默认值不得掩盖非法目标", func(t *testing.T) {
		cfg := &AIConfig{Enabled: enabled, Provider: "deepseek"}
		if err := cfg.ApplyDefaults(); err != nil {
			t.Fatalf("ApplyDefaults 失败: %v", err)
		}
		if cfg.Model != "deepseek-chat" || cfg.BaseURL != "https://api.deepseek.com/v1" {
			t.Fatalf("预置值变了: model=%q base_url=%q", cfg.Model, cfg.BaseURL)
		}
		assertReject(t, cfg, "deepseek-chat", "https://api.deepseek.com/v1", AuthorizedAIModel)
	})

	t.Run("ST-8 Base URL 拒绝", func(t *testing.T) {
		badURLs := []string{
			"https://api.deepseek.com/v1",
			"https://api.deepseek.com/v1/chat/completions",
			"http://api.deepseek.com",
			"https://evil.example/v1",
			"https://api.deepseek.com/evil",
			"https://api.deepseek.com:443",
			"https://api.deepseek.com:8443",
			"https://api.deepseek.com?x=1",
			"https://api.deepseek.com#frag",
			"://api.deepseek.com",
		}
		for _, baseURL := range badURLs {
			cfg := legal()
			cfg.BaseURL = baseURL
			assertReject(t, cfg, baseURL, AuthorizedAIBaseURL)
		}
	})

	t.Run("ST-9 mock 豁免", func(t *testing.T) {
		for _, provider := range []string{"mock", "Mock", " mock "} {
			cfg := legal()
			cfg.Provider = provider
			cfg.Model = "any-model"
			cfg.BaseURL = "https://any.example/v1"
			assertPass(t, cfg)
		}
	})

	t.Run("ST-10 AI 关闭豁免", func(t *testing.T) {
		cfg := &AIConfig{
			Enabled:  guardBoolPtr(false),
			Provider: "deepseek",
			Model:    "",
			BaseURL:  "https://api.deepseek.com/v1",
		}
		assertPass(t, cfg)
	})

	t.Run("ST-11 allowNoKey 不绕过白名单", func(t *testing.T) {
		cfg := legal()
		cfg.Model = "deepseek-chat"
		t.Setenv("AIH_AI_ALLOW_NO_KEY", "1")
		msgOn := assertReject(t, cfg, "deepseek-chat", AuthorizedAIModel)
		// 对照：取值变化后判定必须完全一致，证明 Guard 不读取该开关。
		t.Setenv("AIH_AI_ALLOW_NO_KEY", "0")
		msgOff := assertReject(t, cfg, "deepseek-chat", AuthorizedAIModel)
		if msgOn != msgOff {
			t.Fatalf("环境开关影响了 Guard 判定: %q vs %q", msgOn, msgOff)
		}
	})

	t.Run("ST-12 错误文案不回显 Key", func(t *testing.T) {
		const sentinel = "sk-sentinel-DO-NOT-LEAK"
		const envName = "AIH_AI_API_KEY_SENTINEL"
		cfg := legal()
		cfg.Model = "deepseek-chat"
		cfg.APIKey = sentinel
		cfg.APIKeyEnv = envName
		msg := assertReject(t, cfg, "deepseek-chat")
		if strings.Contains(msg, sentinel) {
			t.Fatalf("错误文案泄漏 API Key: %s", msg)
		}
		if strings.Contains(msg, envName) {
			t.Fatalf("错误文案泄漏 Key 环境变量名: %s", msg)
		}
		if strings.Contains(msg, "sk-") || strings.Contains(msg, "DO-NOT-LEAK") {
			t.Fatalf("错误文案泄漏 Key 片段: %s", msg)
		}
	})

	t.Run("ST-13 归一化后精确匹配", func(t *testing.T) {
		cases := []struct {
			name     string
			provider string
			model    string
			baseURL  string
			pass     bool
		}{
			{"无尾斜杠", "deepseek", "deepseek-flash", "https://api.deepseek.com", true},
			{"单尾斜杠", "deepseek", "deepseek-flash", "https://api.deepseek.com/", true},
			{"多尾斜杠", "deepseek", "deepseek-flash", "https://api.deepseek.com///", true},
			{"大小写与空白", "  DEEPSEEK  ", " deepseek-flash ", "  https://api.deepseek.com///  ", true},
			{"尾斜杠后仍带 /v1", "deepseek", "deepseek-flash", "https://api.deepseek.com/v1", false},
			{"尾斜杠后仍带 /v1/", "deepseek", "deepseek-flash", "https://api.deepseek.com/v1/", false},
			{"model 大写", "deepseek", "DEEPSEEK-FLASH", "https://api.deepseek.com", false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := &AIConfig{Enabled: enabled, Provider: tc.provider, Model: tc.model, BaseURL: tc.baseURL}
				if tc.pass {
					assertPass(t, cfg)
					return
				}
				assertReject(t, cfg)
			})
		}
	})
}
