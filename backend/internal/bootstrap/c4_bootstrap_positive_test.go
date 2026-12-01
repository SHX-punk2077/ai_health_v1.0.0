package bootstrap

import (
	"testing"

	mysql "gorm.io/driver/mysql"
	"gorm.io/gorm"

	"ai_health/internal/config"
	"ai_health/internal/pkg/cache"
)

// 预算功能移除后，Mock Provider 不再需要预算卷/epoch，启动装配必须保持可离线完成。
func TestNewBuildsAppWithMockProviderWithoutExternalServices(t *testing.T) {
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
		JWT:    config.JWTConfig{Secret: "ssssssssssssssssssssssssssssssss", Issuer: "c4-test"},
		AI: config.AIConfig{
			Provider:   provider,
			MaxRetries: 1,
		},
	}
}
