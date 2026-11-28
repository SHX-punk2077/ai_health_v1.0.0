package config

import (
	"testing"
	"time"
)

func TestRAGApplyDefaults(t *testing.T) {
	t.Run("零值补齐默认", func(t *testing.T) {
		cfg := RAGConfig{}
		if err := cfg.ApplyDefaults(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.BaseURL != "http://127.0.0.1:18082" {
			t.Fatalf("base_url=%q", cfg.BaseURL)
		}
		if cfg.Timeout != 10*time.Second {
			t.Fatalf("timeout=%v", cfg.Timeout)
		}
		// Step 4 要求问答链路默认关闭 Rerank（时延约 1s/请求），未配置即为关闭。
		if cfg.RerankEnabledValue() {
			t.Fatalf("rerank_enabled 未配置时应默认关闭")
		}
		if cfg.RerankMaxCandidates != 20 || cfg.RerankTopK != 5 || cfg.RerankMaxTopK != 10 || cfg.MaxQueryChars != 500 {
			t.Fatalf("默认值错误: %+v", cfg)
		}
	})

	t.Run("显式配置优先", func(t *testing.T) {
		disabled := false
		cfg := RAGConfig{
			BaseURL:             "http://10.0.0.5:18082",
			Timeout:             3 * time.Second,
			RerankEnabled:       &disabled,
			RerankMaxCandidates: 20,
			RerankTopK:          8,
			RerankMaxTopK:       12,
			MaxQueryChars:       200,
		}
		if err := cfg.ApplyDefaults(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.BaseURL != "http://10.0.0.5:18082" || cfg.Timeout != 3*time.Second {
			t.Fatalf("显式值被覆盖: %+v", cfg)
		}
		if cfg.RerankEnabledValue() {
			t.Fatalf("显式 false 不应被当成默认开启")
		}
		if cfg.RerankTopK != 8 || cfg.RerankMaxTopK != 12 || cfg.RerankMaxCandidates != 20 {
			t.Fatalf("显式值被覆盖: %+v", cfg)
		}

		enabled := true
		on := RAGConfig{RerankEnabled: &enabled}
		if err := on.ApplyDefaults(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !on.RerankEnabledValue() {
			t.Fatalf("显式 true 应保持开启")
		}
	})

	t.Run("越界报错", func(t *testing.T) {
		cases := []struct {
			name string
			cfg  RAGConfig
		}{
			{name: "max_top_k 过大", cfg: RAGConfig{RerankMaxTopK: 51}},
			{name: "top_k 超过 max_top_k", cfg: RAGConfig{RerankMaxTopK: 10, RerankTopK: 11}},
			{name: "max_candidates 过大", cfg: RAGConfig{RerankMaxCandidates: 51}},
			{name: "max_query_chars 为负", cfg: RAGConfig{MaxQueryChars: -1}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cfg := tc.cfg
				if err := cfg.ApplyDefaults(); err == nil {
					t.Fatalf("期望配置错误，实际通过: %+v", cfg)
				}
			})
		}
	})
}

func TestRAGValidateFallsBackInternalToken(t *testing.T) {
	newBase := func() Config {
		return Config{
			JWT:      JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
			MySQL:    MySQLConfig{DSN: "root:root@tcp(127.0.0.1:3306)/ai_health"},
			AI:       AIConfig{Provider: "mock"},
			Internal: InternalConfig{Token: "internal-shared-token"},
		}
	}

	// 未配置 rag.internal_token 时沿用 internal.token。
	cfg := newBase()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.RAG.InternalToken != "internal-shared-token" {
		t.Fatalf("rag.internal_token 未回落到 internal.token: %q", cfg.RAG.InternalToken)
	}
	if cfg.RAG.BaseURL == "" || cfg.RAG.Timeout <= 0 {
		t.Fatalf("Validate 应补齐 RAG 默认值: %+v", cfg.RAG)
	}

	// 显式配置优先，不被 internal.token 覆盖。
	cfg = newBase()
	cfg.RAG.InternalToken = "rag-only-token"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.RAG.InternalToken != "rag-only-token" {
		t.Fatalf("显式 rag.internal_token 被覆盖: %q", cfg.RAG.InternalToken)
	}
}
