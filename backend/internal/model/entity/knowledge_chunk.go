package entity

import (
	"encoding/json"
	"time"
)

const (
	// KnowledgeChunkStatusActive 可用切片。
	KnowledgeChunkStatusActive = "active"
	// KnowledgeChunkStatusDisabled 已禁用切片，检索回表必须过滤。
	KnowledgeChunkStatusDisabled = "disabled"
)

// KnowledgeChunk 知识库切片。
//
// 切片按 (document_id, document_version, chunk_index) 唯一，写入后文本不可变；
// 文档更新只新增新版本切片，不覆盖旧版本，因此旧索引在切换期间仍可回表读取。
// 向量保存在应用侧 FAISS/BM25，这里只存原始文本与元数据。
// status=disabled 由软删文档等操作触发，检索回表时必须过滤。
type KnowledgeChunk struct {
	ID              uint64          `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement" json:"id,string"`
	DocumentID      uint64          `gorm:"column:document_id;type:bigint unsigned;not null;uniqueIndex:uk_knowledge_chunk_doc_version_index,priority:1" json:"documentId,string"`
	DocumentVersion uint32          `gorm:"column:document_version;type:int unsigned;not null;uniqueIndex:uk_knowledge_chunk_doc_version_index,priority:2" json:"documentVersion"`
	ChunkIndex      uint32          `gorm:"column:chunk_index;type:int unsigned;not null;uniqueIndex:uk_knowledge_chunk_doc_version_index,priority:3" json:"chunkIndex"`
	Content         string          `gorm:"column:content;type:mediumtext;not null" json:"content"`
	ContentHash     string          `gorm:"column:content_hash;type:char(64);not null" json:"contentHash"`
	TokenCount      uint32          `gorm:"column:token_count;type:int unsigned;not null;default:0" json:"tokenCount"`
	HeadingPath     *string         `gorm:"column:heading_path;type:varchar(512)" json:"headingPath,omitempty"`
	PageNo          *uint32         `gorm:"column:page_no;type:int unsigned" json:"pageNo,omitempty"`
	Metadata        json.RawMessage `gorm:"column:metadata;type:json;serializer:json" json:"metadata,omitempty"`
	Status          string          `gorm:"column:status;type:varchar(20);not null;default:active;check:ck_knowledge_chunk_status,status IN ('active','disabled')" json:"status"`
	CreatedAt       time.Time       `gorm:"column:created_at;type:datetime(3);not null;autoCreateTime:milli" json:"createdAt"`
	UpdatedAt       time.Time       `gorm:"column:updated_at;type:datetime(3);not null;autoUpdateTime:milli" json:"updatedAt"`

	Document *KnowledgeDocument `gorm:"foreignKey:DocumentID;references:ID;constraint:fk_knowledge_chunk_document,OnDelete:RESTRICT,OnUpdate:CASCADE" json:"-"`
}

func (KnowledgeChunk) TableName() string { return "knowledge_chunk" }
