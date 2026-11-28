package llm

import (
	"strings"

	"ai_health/internal/config"
)

// FromConfig 根据配置构造 Provider。mock 用于离线开发与集成测试；
// 其余厂商都是 OpenAI 兼容协议，密钥缺失时客户端仍然可用，但 Generate 会返回 KindNotConfigured。
func FromConfig(cfg *config.AIConfig) Client {
	if cfg == nil {
		return NewOpenAICompatible(OpenAIOptions{})
	}
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "mock" {
		return NewMock()
	}
	return NewOpenAICompatible(OpenAIOptions{
		BaseURL:  cfg.BaseURL,
		APIKey:   cfg.APIKey,
		Model:    cfg.Model,
		Provider: provider,
		Timeout:  cfg.Timeout,
	})
}
