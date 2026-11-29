package llm

import (
	"context"
	"testing"

	"ai_health/internal/config"
)

func TestFromConfigSelectsProvider(t *testing.T) {
	if c := FromConfig(&config.AIConfig{Provider: "mock"}); c.Name() != "mock-health-qa" {
		t.Fatalf("provider=mock 应返回 Mock，实际 %q", c.Name())
	}

	openai := FromConfig(&config.AIConfig{Provider: "DeepSeek", BaseURL: "http://127.0.0.1:1", APIKey: "k", Model: "deepseek-chat"})
	if openai.Name() != "deepseek-chat" {
		t.Fatalf("OpenAI 兼容客户端应以 model 命名，实际 %q", openai.Name())
	}

	// 密钥缺失时客户端仍然构造成功（服务可以启动），只有真正调用才报 not_configured。
	noKey := FromConfig(&config.AIConfig{Provider: "deepseek", BaseURL: "http://127.0.0.1:1", Model: "deepseek-chat"})
	if _, err := noKey.Generate(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}}); KindOf(err) != KindNotConfigured {
		t.Fatalf("缺密钥应返回 not_configured，实际 %v", err)
	}

	// 空配置（未配置任何 provider）回退到 OpenAI 兼容实现，并且不允许联网。
	fallback := FromConfig(nil)
	if fallback == nil {
		t.Fatalf("nil 配置也必须返回可用客户端对象")
	}
	if _, err := fallback.Generate(context.Background(), &Request{Messages: []Message{{Role: RoleUser, Content: "hi"}}}); KindOf(err) != KindNotConfigured {
		t.Fatalf("空配置应返回 not_configured，实际 %v", err)
	}
}
