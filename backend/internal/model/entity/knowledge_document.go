package entity

import (
	"time"

	"gorm.io/gorm"
)

const (
	// KnowledgeVisibilityPublic 公共知识库，owner_user_id 必须为 NULL。
	KnowledgeVisibilityPublic = "public"
	// KnowledgeVisibilityPrivate 私有知识库，owner_user_id 必须非 NULL。
	KnowledgeVisibilityPrivate = "private"

	// KnowledgeDocumentStatusDraft 草稿：尚未审核或新版本待审核，不进入公共索引。
	KnowledgeDocumentStatusDraft = "draft"
	// KnowledgeDocumentStatusActive 已发布，可进入公共索引（仍需 review_status=approved）。
	KnowledgeDocumentStatusActive = "active"
	// KnowledgeDocumentStatusArchived 已归档。
	KnowledgeDocumentStatusArchived = "archived"
	// KnowledgeDocumentStatusFailed 处理失败。
	KnowledgeDocumentStatusFailed = "failed"

	// KnowledgeReviewPending 待审核。
	KnowledgeReviewPending = "pending"
	// KnowledgeReviewApproved 审核通过。
	KnowledgeReviewApproved = "approved"
	// KnowledgeReviewRejected 审核驳回。
	KnowledgeReviewRejected = "rejected"
)

// KnowledgeDocument 知识库文档主表。
//
// 版本语义：version 表示当前内容版本，内容更新时整体写入新版本切片并递增，
// 旧版本切片原样保留，因此索引重建/切换期间旧索引仍可回表读取旧文本。
//
// 隔离语义：visibility=public 的文档 owner_user_id 必须为 NULL，只有审核通过
// （review_status=approved）且 status=active 时才允许进入公共索引；
// visibility=private 的文档 owner_user_id 必须非 NULL，只能被 owner 自己的索引使用。
// doc_key 只在同一 owner_scope（公共=0，私有=owner_user_id）内唯一。
type KnowledgeDocument struct {
	ID           uint64         `gorm:"column:id;type:bigint unsigned;primaryKey;autoIncrement;index:idx_knowledge_document_owner,priority:2" json:"id,string"`
	DocKey       string         `gorm:"column:doc_key;type:varchar(128);not null;uniqueIndex:uk_knowledge_document_key_owner,priority:1" json:"docKey"`
	Title        string         `gorm:"column:title;type:varchar(255);not null" json:"title"`
	Category     string         `gorm:"column:category;type:varchar(50);not null" json:"category"`
	SourceType   string         `gorm:"column:source_type;type:varchar(30);not null" json:"sourceType"`
	SourceName   *string        `gorm:"column:source_name;type:varchar(200)" json:"sourceName,omitempty"`
	SourceURL    *string        `gorm:"column:source_url;type:varchar(1000)" json:"sourceUrl,omitempty"`
	Publisher    *string        `gorm:"column:publisher;type:varchar(200)" json:"publisher,omitempty"`
	PublishedAt  *time.Time     `gorm:"column:published_at;type:date" json:"publishedAt,omitempty"`
	FetchedAt    *time.Time     `gorm:"column:fetched_at;type:datetime(3)" json:"fetchedAt,omitempty"`
	License      *string        `gorm:"column:license;type:varchar(100)" json:"license,omitempty"`
	Language     string         `gorm:"column:language;type:varchar(20);not null;default:zh-CN" json:"language"`
	ContentHash  string         `gorm:"column:content_hash;type:char(64);not null" json:"contentHash"`
	Version      uint32         `gorm:"column:version;type:int unsigned;not null;default:1" json:"version"`
	Status       string         `gorm:"column:status;type:varchar(20);not null;default:draft;check:ck_knowledge_document_status,status IN ('draft','active','archived','failed');index:idx_knowledge_document_visibility_status,priority:2" json:"status"`
	ReviewStatus string         `gorm:"column:review_status;type:varchar(20);not null;default:pending;check:ck_knowledge_document_review_status,review_status IN ('pending','approved','rejected');index:idx_knowledge_document_visibility_status,priority:3" json:"reviewStatus"`
	ReviewedBy   *uint64        `gorm:"column:reviewed_by;type:bigint unsigned;index:idx_knowledge_document_reviewed_by" json:"reviewedBy,string,omitempty"`
	ReviewedAt   *time.Time     `gorm:"column:reviewed_at;type:datetime(3)" json:"reviewedAt,omitempty"`
	Visibility   string         `gorm:"column:visibility;type:varchar(20);not null;check:ck_knowledge_document_visibility,visibility IN ('public','private');index:idx_knowledge_document_visibility_status,priority:1" json:"visibility"`
	OwnerUserID  *uint64        `gorm:"column:owner_user_id;type:bigint unsigned;check:ck_knowledge_document_owner_visibility,(visibility = 'public' AND owner_user_id IS NULL) OR (visibility = 'private' AND owner_user_id IS NOT NULL);index:idx_knowledge_document_owner,priority:1" json:"ownerUserId,string,omitempty"`
	OwnerScope   uint64         `gorm:"column:owner_scope;type:bigint unsigned;not null;->;uniqueIndex:uk_knowledge_document_key_owner,priority:2" json:"ownerScope,string"`
	ChunkCount   uint32         `gorm:"column:chunk_count;type:int unsigned;not null;default:0" json:"chunkCount"`
	CreatedAt    time.Time      `gorm:"column:created_at;type:datetime(3);not null;autoCreateTime:milli" json:"createdAt"`
	UpdatedAt    time.Time      `gorm:"column:updated_at;type:datetime(3);not null;autoUpdateTime:milli" json:"updatedAt"`
	DeletedAt    gorm.DeletedAt `gorm:"column:deleted_at;type:datetime(3)" json:"-"`

	// 外键由 migration 管理；owner 是私有文档归属用户，reviewer 是审核人（权限由 Service 控制）。
	Owner    *SysUser `gorm:"foreignKey:OwnerUserID;references:ID;constraint:fk_knowledge_document_owner,OnDelete:RESTRICT,OnUpdate:RESTRICT" json:"-"`
	Reviewer *SysUser `gorm:"foreignKey:ReviewedBy;references:ID;constraint:fk_knowledge_document_reviewer,OnDelete:SET NULL,OnUpdate:CASCADE" json:"-"`
}

func (KnowledgeDocument) TableName() string { return "knowledge_document" }
