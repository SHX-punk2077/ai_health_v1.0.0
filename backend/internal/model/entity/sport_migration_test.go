package entity_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/gorm"

	"ai_health/internal/model/entity"
)

// TestSportMigrationDownAndUp 验证 000004 的回滚和重新执行；测试结束必须恢复新表。
func TestSportMigrationDownAndUp(t *testing.T) {
	db := openTestDB(t)
	dir := filepath.Join("..", "..", "..", "migrations")
	up := filepath.Join(dir, "000004_sport_recommendation.up.sql")
	down := filepath.Join(dir, "000004_sport_recommendation.down.sql")

	if !db.Migrator().HasTable("sport_user_config") || !db.Migrator().HasTable("sport_recommendation") {
		t.Fatalf("000004 up 后缺少运动配置/建议表")
	}

	// 000006 依赖 000004：回滚/恢复 000004 后必须同时恢复草稿表与 source_draft_id，
	// 否则同一测试库上的后续 service 测试会看到不完整 schema。
	draftUp := filepath.Join(dir, "000006_sport_recommendation_draft.up.sql")
	restore := func() {
		if !db.Migrator().HasTable("sport_user_config") {
			if err := execSQLFile(db, up); err != nil {
				t.Logf("清理时恢复 000004 失败: %v", err)
				return
			}
		}
		if !db.Migrator().HasTable("sport_recommendation_draft") ||
			!db.Migrator().HasColumn(&entity.SportRecommendation{}, "source_draft_id") {
			if err := db.Exec("DROP TABLE IF EXISTS sport_recommendation_draft").Error; err != nil {
				t.Logf("清理时移除残留草稿表失败: %v", err)
				return
			}
			if err := execSQLFile(db, draftUp); err != nil {
				t.Logf("清理时恢复 000006 失败: %v", err)
			}
		}
	}
	t.Cleanup(restore)

	if err := execSQLFile(db, down); err != nil {
		t.Fatalf("执行 000004 down 失败: %v", err)
	}
	if db.Migrator().HasTable("sport_recommendation") {
		t.Fatalf("down 后 sport_recommendation 仍存在")
	}
	if db.Migrator().HasTable("sport_user_config") {
		t.Fatalf("down 后 sport_user_config 仍存在")
	}

	if err := execSQLFile(db, up); err != nil {
		t.Fatalf("回滚后重新执行 000004 up 失败: %v", err)
	}

	for _, table := range []string{"sport_user_config", "sport_recommendation"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("重新 up 后缺少表 %s", table)
		}
	}
	if !db.Migrator().HasIndex(&entity.SportUserConfig{}, "uk_sport_user_config_user") {
		t.Errorf("sport_user_config 缺少 uk_sport_user_config_user")
	}
	if !db.Migrator().HasIndex(&entity.SportRecommendation{}, "idx_sport_recommendation_user_generated") {
		t.Errorf("sport_recommendation 缺少用户生成时间索引")
	}
	if !db.Migrator().HasIndex(&entity.SportRecommendation{}, "idx_sport_recommendation_config") {
		t.Errorf("sport_recommendation 缺少 config_id 索引")
	}
	restore()
	if !db.Migrator().HasTable("sport_recommendation_draft") {
		t.Fatalf("恢复后缺少 sport_recommendation_draft")
	}
	if !db.Migrator().HasColumn(&entity.SportRecommendation{}, "source_draft_id") {
		t.Fatalf("恢复后 sport_recommendation 缺少 source_draft_id")
	}
}

func execSQLFile(db *gorm.DB, path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, stmt := range strings.Split(string(raw), ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}
