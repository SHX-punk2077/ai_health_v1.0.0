package llm

import (
	"testing"

	"ai_health/internal/config"
)

func TestFromConfigAlwaysSelectsMock(t *testing.T) {
	for _, provider := range []string{"mock", "deepseek", "openai", ""} {
		t.Run(provider, func(t *testing.T) {
			client := FromConfig(&config.AIConfig{Provider: provider})
			if client == nil || client.Name() != "mock-health-qa" {
				t.Fatalf("provider %q selected %v, want Mock", provider, client)
			}
		})
	}
	if client := FromConfig(nil); client == nil || client.Name() != "mock-health-qa" {
		t.Fatalf("nil config selected %v, want Mock", client)
	}
}
