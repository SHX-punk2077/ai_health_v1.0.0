package entity_test

import (
	"path/filepath"
	"testing"

	"ai_health/internal/model/entity"
)

// TestKnowledgeMigrationDownAndUp 验证 000005 的回滚与重新执行；测试结束必须恢复三张新表。
func TestKnowledgeMigrationDownAndUp(t *testing.T) {
	db := openTestDB(t)
	dir := filepath.Join("..", "..", "..", "migrations")
	up := filepath.Join(dir, "000005_knowledge_base.up.sql")
	down := filepath.Join(dir, "000005_knowledge_base.down.sql")

	tables := []string{"knowledge_document", "knowledge_chunk", "knowledge_index_version"}
	for _, table := range tables {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("000005 up 后缺少表 %s", table)
		}
	}

	t.Cleanup(func() {
		for _, table := range tables {
			if db.Migrator().HasTable(table) {
				continue
			}
			if err := execSQLFile(db, up); err != nil {
				t.Logf("清理时恢复 000005 失败: %v", err)
			}
			return
		}
	})

	if err := execSQLFile(db, down); err != nil {
		t.Fatalf("执行 000005 down 失败: %v", err)
	}
	for _, table := range tables {
		if db.Migrator().HasTable(table) {
			t.Fatalf("down 后 %s 仍存在", table)
		}
	}

	if err := execSQLFile(db, up); err != nil {
		t.Fatalf("回滚后重新执行 000005 up 失败: %v", err)
	}
	for _, table := range tables {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("重新 up 后缺少表 %s", table)
		}
	}

	// 唯一键是隔离/并发安全的核心，回滚重建后必须仍在。
	indexCases := []struct {
		model  any
		table  string
		index  string
		reason string
	}{
		{&entity.KnowledgeDocument{}, "knowledge_document", "uk_knowledge_document_key_owner", "doc_key 命名空间唯一"},
		{&entity.KnowledgeChunk{}, "knowledge_chunk", "uk_knowledge_chunk_doc_version_index", "同版本 chunk_index 唯一"},
		{&entity.KnowledgeIndexVersion{}, "knowledge_index_version", "uk_knowledge_index_active_scope", "同 scope 只允许一个 active"},
	}
	for _, tc := range indexCases {
		if !db.Migrator().HasIndex(tc.model, tc.index) {
			t.Errorf("%s 缺少唯一索引 %s（%s）", tc.table, tc.index, tc.reason)
		}
	}

	// 生成列在回滚重建后仍须存在且由数据库计算。
	var generated int
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = DATABASE()
		  AND table_name = 'knowledge_document'
		  AND column_name = 'owner_scope'
		  AND extra LIKE '%GENERATED%'`).Scan(&generated).Error; err != nil {
		t.Fatalf("查询 knowledge_document.owner_scope 生成列失败: %v", err)
	}
	if generated != 1 {
		t.Errorf("knowledge_document.owner_scope 不是生成列")
	}
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.columns
		WHERE table_schema = DATABASE()
		  AND table_name = 'knowledge_index_version'
		  AND column_name = 'active_owner_scope'
		  AND extra LIKE '%GENERATED%'`).Scan(&generated).Error; err != nil {
		t.Fatalf("查询 knowledge_index_version.active_owner_scope 生成列失败: %v", err)
	}
	if generated != 1 {
		t.Errorf("knowledge_index_version.active_owner_scope 不是生成列")
	}

	// CHECK 约束回滚重建后仍在（隔离一致性由数据库兜底）。
	var checks int
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.table_constraints
		WHERE table_schema = DATABASE()
		  AND constraint_type = 'CHECK'
		  AND constraint_name LIKE 'ck_knowledge%'`).Scan(&checks).Error; err != nil {
		t.Fatalf("查询知识库 CHECK 约束失败: %v", err)
	}
	if checks < 9 {
		t.Errorf("知识库 CHECK 约束数量 = %d, want >= 9", checks)
	}
}
