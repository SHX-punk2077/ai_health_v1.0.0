package entity

import (
	"encoding/json"
	"time"
)

// KnowledgeIndexVersion 向量索引版本（FAISS + BM25 产物的元数据）。
//
// 同一 scope（public 或某个 user）最多一个 active 版本：active_owner_scope 只在
// status=active 时取值，配合唯一索引兜底；building/failed/retired 的值为 NULL，
// 不参与唯一性，因此可以并存。切换必须通过行锁 + 事务完成，见 repository。
// faiss_path/bm25_path 只能是应用内部相对路径，Repository 会拒绝绝对路径与 .. 路径。
type KnowledgeIndexVersion struct {
	ID                 uint64          `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement" json:"id,string"`
	Scope              string          `gorm:"column:scope;type:varchar(20);not null;check:ck_knowledge_index_scope,scope IN ('public','user');uniqueIndex:uk_knowledge_index_active_scope,priority:1" json:"scope"`
	OwnerUserID        *uint64         `gorm:"column:owner_user_id;type:bigint unsigned;check:ck_knowledge_index_scope_owner,(scope = 'public' AND owner_user_id IS NULL) OR (scope = 'user' AND owner_user_id IS NOT NULL);index:idx_knowledge_index_owner" json:"ownerUserId,string,omitempty"`
	EmbeddingModel     string          `gorm:"column:embedding_model;type:varchar(100);not null" json:"embeddingModel"`
	EmbeddingDimension uint16          `gorm:"column:embedding_dimension;type:smallint unsigned;not null;check:ck_knowledge_index_dimension,embedding_dimension > 0" json:"embeddingDimension"`
	ChunkCount         uint32          `gorm:"column:chunk_count;type:int unsigned;not null;default:0" json:"chunkCount"`
	FAISSPath          *string         `gorm:"column:faiss_path;type:varchar(255)" json:"faissPath,omitempty"`
	BM25Path           *string         `gorm:"column:bm25_path;type:varchar(255)" json:"bm25Path,omitempty"`
	Config             json.RawMessage `gorm:"column:config;type:json;serializer:json" json:"config,omitempty"`
	Checksum           *string         `gorm:"column:checksum;type:char(64)" json:"checksum,omitempty"`
	Status             string          `gorm:"column:status;type:varchar(20);not null;default:building;check:ck_knowledge_index_status,status IN ('building','active','retired','failed')" json:"status"`
	ActiveOwnerScope   *uint64         `gorm:"column:active_owner_scope;type:bigint unsigned;->;uniqueIndex:uk_knowledge_index_active_scope,priority:2" json:"activeOwnerScope,string,omitempty"`
	BuiltAt            *time.Time      `gorm:"column:built_at;type:datetime(3)" json:"builtAt,omitempty"`
	CreatedAt          time.Time       `gorm:"column:created_at;type:datetime(3);not null;autoCreateTime:milli" json:"createdAt"`
	UpdatedAt          time.Time       `gorm:"column:updated_at;type:datetime(3);not null;autoUpdateTime:milli" json:"updatedAt"`

	Owner *SysUser `gorm:"foreignKey:OwnerUserID;references:ID;constraint:fk_knowledge_index_owner,OnDelete:RESTRICT,OnUpdate:RESTRICT" json:"-"`
}

func (KnowledgeIndexVersion) TableName() string { return "knowledge_index_version" }
