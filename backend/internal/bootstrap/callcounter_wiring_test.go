package bootstrap

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"ai_health/internal/ai/callcounter"
	"ai_health/internal/config"
)

func strictTestConfig() *config.Config {
	return &config.Config{AI: config.AIConfig{
		Provider:            "deepseek",
		MaxRetries:          1,
		BudgetFormatVersion: 1,
	}}
}

func TestOpenCallCounterSkipsWhenAIDisabled(t *testing.T) {
	cfg := strictTestConfig()
	off := false
	cfg.AI.Enabled = &off
	c, err := openCallCounterAt(cfg, filepath.Join(t.TempDir(), "epoch.json"))
	if err != nil || c != nil {
		t.Fatalf("AI 关闭时应跳过，get c=%v err=%v", c, err)
	}
}

func TestOpenCallCounterSkipsMockProvider(t *testing.T) {
	cfg := strictTestConfig()
	cfg.AI.Provider = "mock"
	c, err := openCallCounterAt(cfg, filepath.Join(t.TempDir(), "epoch.json"))
	if err != nil || c != nil {
		t.Fatalf("mock provider 应跳过，get c=%v err=%v", c, err)
	}
}

func TestOpenCallCounterRejectsLimitEnv(t *testing.T) {
	cfg := strictTestConfig()
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", filepath.Join(t.TempDir(), "ledger.jsonl"))
	t.Setenv("AIH_AI_CALLCOUNTER_LIMIT", "10")
	if _, err := openCallCounter(cfg); err == nil || !strings.Contains(err.Error(), "已停用") {
		t.Fatalf("AIH_AI_CALLCOUNTER_LIMIT 必须被拒绝，got %v", err)
	}
}

func TestOpenCallCounterRejectsEpochEnvOverride(t *testing.T) {
	cfg := strictTestConfig()
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", filepath.Join(t.TempDir(), "ledger.jsonl"))
	t.Setenv("AIH_AI_EPOCH_STATE", "ACTIVE")
	if _, err := openCallCounterAt(cfg, filepath.Join(t.TempDir(), "epoch.json")); !errors.Is(err, callcounter.ErrEpochEnvOverride) {
		t.Fatalf("want ErrEpochEnvOverride, got %v", err)
	}
}

func TestOpenCallCounterFailsClosedWhenEpochMissing(t *testing.T) {
	cfg := strictTestConfig()
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", filepath.Join(t.TempDir(), "ledger.jsonl"))
	_, err := openCallCounterAt(cfg, filepath.Join(t.TempDir(), "epoch.json"))
	if !errors.Is(err, callcounter.ErrEpochMissing) {
		t.Fatalf("want ErrEpochMissing, got %v", err)
	}
}

func TestOpenCallCounterUsesFixedProductionEpochPath(t *testing.T) {
	cfg := strictTestConfig()
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", filepath.Join(t.TempDir(), "ledger.jsonl"))
	_, err := openCallCounter(cfg)
	if !errors.Is(err, callcounter.ErrEpochMissing) {
		t.Fatalf("want ErrEpochMissing, got %v", err)
	}
	if !strings.Contains(err.Error(), "/app/budget/epoch.json") {
		t.Fatalf("生产入口必须使用固定 epoch 路径，got %v", err)
	}
}

func TestNewFailsClosedWhenBudgetInitFails(t *testing.T) {
	cfg := strictTestConfig()
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", filepath.Join(t.TempDir(), "ledger.jsonl"))
	app, err := New(cfg, nil, nil)
	if err == nil {
		t.Fatalf("预算初始化失败时 New 必须返回错误")
	}
	if app != nil {
		t.Fatalf("预算初始化失败时不得返回可用 App")
	}
	if !errors.Is(err, callcounter.ErrEpochMissing) {
		t.Fatalf("want ErrEpochMissing, got %v", err)
	}
}
