package bootstrap

import (
	"encoding/json"
	"errors"
	"os"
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

func TestOpenCallCounterSkipsMockProviderWithoutLedgerPath(t *testing.T) {
	cfg := strictTestConfig()
	cfg.AI.Provider = "mock"
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", "")
	c, err := openCallCounterAt(cfg, filepath.Join(t.TempDir(), "epoch.json"))
	if err != nil || c != nil {
		t.Fatalf("mock provider 未显式给账本路径时应跳过，get c=%v err=%v", c, err)
	}
}

func TestOpenCallCounterMockProviderWithExplicitPathOpensStrictBudget(t *testing.T) {
	clearEpochOverrideEnv(t)
	dir := t.TempDir()
	epochPath := filepath.Join(dir, "epoch.json")
	ledgerPath := filepath.Join(dir, "ledger.jsonl")
	writeC4StrictFixture(t, epochPath, ledgerPath)
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", ledgerPath)
	t.Setenv("AIH_AI_CALLCOUNTER_LIMIT", "")

	cfg := strictTestConfig()
	cfg.AI.Provider = "mock"
	c, err := openCallCounterAt(cfg, epochPath)
	if err != nil {
		t.Fatalf("mock + 显式账本路径应打开严格预算，got err=%v", err)
	}
	if c == nil {
		t.Fatal("mock + 显式账本路径必须返回可用 Counter")
	}
	if c.Path() != ledgerPath {
		t.Fatalf("counter path = %q, want %q", c.Path(), ledgerPath)
	}
}

func TestOpenCallCounterMockProviderFailsClosedWhenEpochMissing(t *testing.T) {
	cfg := strictTestConfig()
	cfg.AI.Provider = "mock"
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", filepath.Join(t.TempDir(), "ledger.jsonl"))
	_, err := openCallCounterAt(cfg, filepath.Join(t.TempDir(), "epoch.json"))
	if !errors.Is(err, callcounter.ErrEpochMissing) {
		t.Fatalf("mock + 显式账本路径 + epoch 缺失必须 fail-closed，got %v", err)
	}
}

func TestOpenCallCounterMockProviderFailsClosedWhenEpochNotActive(t *testing.T) {
	clearEpochOverrideEnv(t)
	dir := t.TempDir()
	epochPath := filepath.Join(dir, "epoch.json")
	ledgerPath := filepath.Join(dir, "ledger.jsonl")
	writeC4StrictFixture(t, epochPath, ledgerPath)
	rewriteC4EpochState(t, epochPath, callcounter.EpochStateLocalCommitted, true)
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", ledgerPath)

	cfg := strictTestConfig()
	cfg.AI.Provider = "mock"
	_, err := openCallCounterAt(cfg, epochPath)
	if !errors.Is(err, callcounter.ErrEpochState) {
		t.Fatalf("mock + 非 ACTIVE epoch 必须 fail-closed，got %v", err)
	}
}

// rewriteC4EpochState 改写夹具 epoch 的状态并重算 checksum；clearExport 用于
// 构造 LOCAL_COMMITTED（该状态不允许携带 export 凭证）。
func rewriteC4EpochState(t *testing.T, path, state string, clearExport bool) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read epoch fixture: %v", err)
	}
	var e callcounter.Epoch
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatalf("decode epoch fixture: %v", err)
	}
	e.State = state
	if clearExport {
		e.Export = nil
	}
	checksum, err := e.ChecksumOf()
	if err != nil {
		t.Fatalf("recompute epoch checksum: %v", err)
	}
	e.Checksum = checksum
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("encode epoch fixture: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("write epoch fixture: %v", err)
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
