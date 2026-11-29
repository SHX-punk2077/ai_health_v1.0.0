package bootstrap

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mysql "gorm.io/driver/mysql"
	"gorm.io/gorm"

	"ai_health/internal/ai/callcounter"
	"ai_health/internal/config"
	"ai_health/internal/pkg/cache"
)

func TestNewBuildsAppWithMockProviderWithoutExternalServices(t *testing.T) {
	clearEpochOverrideEnv(t)
	// 未显式配置账本路径时，Mock 保持离线演示语义：不打开预算、不写计数器文件。
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", "")
	db := offlineGORMHandle(t)
	cfg := c4BootstrapConfig("mock")

	app, err := New(cfg, db, cache.New(nil))
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if app == nil || app.Router == nil {
		t.Fatalf("New returned incomplete app: app=%v", app)
	}
}

func TestNewInitializesStrictBudgetFromTemporaryEpoch(t *testing.T) {
	clearEpochOverrideEnv(t)
	db := offlineGORMHandle(t)
	dir := t.TempDir()
	epochPath := filepath.Join(dir, "epoch.json")
	ledgerPath := filepath.Join(dir, "ledger.jsonl")
	writeC4StrictFixture(t, epochPath, ledgerPath)
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", ledgerPath)
	t.Setenv("AIH_AI_CALLCOUNTER_LIMIT", "")

	cfg := c4BootstrapConfig("deepseek")
	cfg.AI.BudgetFormatVersion = 1
	var opened *callcounter.Counter
	openCounter := func(cfg *config.Config) (*callcounter.Counter, error) {
		counter, err := openCallCounterAt(cfg, epochPath)
		opened = counter
		return counter, err
	}

	app, err := newWithCallCounterOpener(cfg, db, cache.New(nil), openCounter)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if app == nil || app.Router == nil {
		t.Fatalf("New returned incomplete app: app=%v", app)
	}
	if opened == nil {
		t.Fatal("strict budget counter was not initialized")
	}
	if opened.Path() != ledgerPath {
		t.Fatalf("counter path = %q, want isolated temp path %q", opened.Path(), ledgerPath)
	}
	for _, path := range []string{epochPath, callcounter.AnchorPath(ledgerPath)} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected persisted budget state %q: %v", filepath.Base(path), err)
		}
	}
	for _, path := range []string{ledgerPath, ledgerPath + ".watermark"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("empty initial budget state should not contain %q: stat err=%v", filepath.Base(path), err)
		}
	}
	if _, err := callcounter.OpenBudget(c4BudgetConfig(epochPath, ledgerPath)); err != nil {
		t.Fatalf("persisted strict budget state is not reopenable: %v", err)
	}
	if _, err := os.Stat(epochPath); err != nil {
		t.Fatalf("epoch was not preserved: %v", err)
	}
	if _, err := os.Stat(callcounter.AnchorPath(ledgerPath)); err != nil {
		t.Fatalf("anchor was not preserved: %v", err)
	}
}

// TestNewInitializesStrictBudgetForMockProvider 证明 Mock Provider 在显式给出
// 账本路径时会打开严格预算（P2-10-F6），而不是像纯离线演示那样跳过。
func TestNewInitializesStrictBudgetForMockProvider(t *testing.T) {
	clearEpochOverrideEnv(t)
	db := offlineGORMHandle(t)
	dir := t.TempDir()
	epochPath := filepath.Join(dir, "epoch.json")
	ledgerPath := filepath.Join(dir, "ledger.jsonl")
	writeC4StrictFixture(t, epochPath, ledgerPath)
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", ledgerPath)
	t.Setenv("AIH_AI_CALLCOUNTER_LIMIT", "")

	cfg := c4BootstrapConfig("mock")
	cfg.AI.BudgetFormatVersion = 1
	var opened *callcounter.Counter
	openCounter := func(cfg *config.Config) (*callcounter.Counter, error) {
		counter, err := openCallCounterAt(cfg, epochPath)
		opened = counter
		return counter, err
	}
	app, err := newWithCallCounterOpener(cfg, db, cache.New(nil), openCounter)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	if app == nil || app.Router == nil {
		t.Fatalf("New returned incomplete app: app=%v", app)
	}
	if opened == nil {
		t.Fatal("mock provider + 显式账本路径必须完成严格预算初始化")
	}
	if opened.Path() != ledgerPath {
		t.Fatalf("counter path = %q, want %q", opened.Path(), ledgerPath)
	}
}

// TestNewFailsClosedWhenMockBudgetEpochNotActive 证明 Mock 接入预算后，
// 非法 Epoch 状态会让 API 启动 fail-closed。
func TestNewFailsClosedWhenMockBudgetEpochNotActive(t *testing.T) {
	clearEpochOverrideEnv(t)
	db := offlineGORMHandle(t)
	dir := t.TempDir()
	epochPath := filepath.Join(dir, "epoch.json")
	ledgerPath := filepath.Join(dir, "ledger.jsonl")
	writeC4StrictFixture(t, epochPath, ledgerPath)
	rewriteC4EpochState(t, epochPath, callcounter.EpochStateLocalCommitted, true)
	t.Setenv("AIH_AI_CALLCOUNTER_PATH", ledgerPath)
	t.Setenv("AIH_AI_CALLCOUNTER_LIMIT", "")

	cfg := c4BootstrapConfig("mock")
	cfg.AI.BudgetFormatVersion = 1
	openCounter := func(cfg *config.Config) (*callcounter.Counter, error) {
		return openCallCounterAt(cfg, epochPath)
	}
	app, err := newWithCallCounterOpener(cfg, db, cache.New(nil), openCounter)
	if err == nil {
		t.Fatal("Mock 接入预算时非法 Epoch 必须让 New 失败（fail-closed）")
	}
	if app != nil {
		t.Fatal("预算初始化失败时不得返回可用 App")
	}
	if !errors.Is(err, callcounter.ErrEpochState) {
		t.Fatalf("want ErrEpochState, got %v", err)
	}
}

func offlineGORMHandle(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(mysql.New(mysql.Config{
		DSN:                       "user:pass@tcp(127.0.0.1:1)/unused",
		SkipInitializeWithVersion: true,
	}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("open offline GORM handle: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get offline sql.DB: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

func c4BootstrapConfig(provider string) *config.Config {
	return &config.Config{
		Server: config.ServerConfig{Mode: "release"},
		JWT:    config.JWTConfig{Secret: strings.Repeat("s", 32), Issuer: "c4-test"},
		AI: config.AIConfig{
			Provider:            provider,
			MaxRetries:          1,
			BudgetFormatVersion: 1,
		},
	}
}

func c4BudgetConfig(epochPath, ledgerPath string) callcounter.BudgetConfig {
	return callcounter.BudgetConfig{
		Path:             ledgerPath,
		EpochPath:        epochPath,
		UserDailyLimit:   callcounter.DefaultUserDailyLimit,
		SystemDailyLimit: callcounter.DefaultSystemDailyLimit,
		LifetimeLimit:    callcounter.DefaultLifetimeLimit,
		Location:         callcounter.BudgetLocation(),
		WriterVersion:    1,
	}
}

func writeC4StrictFixture(t *testing.T, epochPath, ledgerPath string) {
	t.Helper()
	epoch := &callcounter.Epoch{
		SchemaVersion: callcounter.EpochSchemaVersion,
		EpochID:       "3f2a1c8e-5b4d-4a6f-9c1e-2d7b8a9f0c11",
		WriterVersion: 1,
		Revision:      3,
		State:         callcounter.EpochStateActive,
		Init: &callcounter.EpochInit{
			OperationID:  "7c9e6679-7425-40de-944b-e07fc1f90ae7",
			AuthorizedAt: "2026-01-01T00:30:00Z",
			ConsumedAt:   c4StringPtr("2026-01-01T01:00:00Z"),
			Operator:     "c4-test",
		},
		Export: &callcounter.EpochExport{
			LastExportedAt:     "2026-01-01T02:00:00Z",
			LastPackageID:      "pkg-c4-test",
			LastManifestSHA256: strings.Repeat("A", 64),
		},
		CreatedAt: "2026-01-01T00:00:00Z",
	}
	epochChecksum, err := epoch.ChecksumOf()
	if err != nil {
		t.Fatalf("calculate epoch checksum: %v", err)
	}
	epoch.Checksum = epochChecksum
	writeC4JSON(t, epochPath, epoch)

	anchor := &callcounter.Anchor{
		SchemaVersion: callcounter.AnchorSchemaVersion,
		EpochID:       epoch.EpochID,
		Rev:           epoch.Revision,
	}
	anchorChecksum, err := anchor.ChecksumOf()
	if err != nil {
		t.Fatalf("calculate anchor checksum: %v", err)
	}
	anchor.Checksum = anchorChecksum
	writeC4JSON(t, callcounter.AnchorPath(ledgerPath), anchor)
}

func writeC4JSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal fixture %s: %v", filepath.Base(path), err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("write fixture %s: %v", filepath.Base(path), err)
	}
}

func c4StringPtr(v string) *string { return &v }

func clearEpochOverrideEnv(t *testing.T) {
	t.Helper()
	const prefix = "AIH_AI_EPOCH_"
	for _, entry := range os.Environ() {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || !strings.HasPrefix(strings.ToUpper(name), prefix) {
			continue
		}
		if err := os.Unsetenv(name); err != nil {
			t.Fatalf("unset epoch override %s: %v", name, err)
		}
		t.Cleanup(func() { _ = os.Setenv(name, value) })
	}
}
