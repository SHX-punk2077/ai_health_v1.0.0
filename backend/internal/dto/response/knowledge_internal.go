package response

import "time"

// KnowledgeImportResult 导入结果。
type KnowledgeImportResult struct {
	DocumentID        uint64    `json:"documentId,string"`
	DocKey            string    `json:"docKey"`
	Version           uint32    `json:"version"`
	CreatedNewVersion bool      `json:"createdNewVersion"`
	ChunkCount        uint32    `json:"chunkCount"`
	ContentHash       string    `json:"contentHash"`
	Status            string    `json:"status"`
	ReviewStatus      string    `json:"reviewStatus"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// KnowledgeDocumentStatus 公共文档当前处理状态（供 Sidecar 查询）。
type KnowledgeDocumentStatus struct {
	DocumentID   uint64    `json:"documentId,string"`
	DocKey       string    `json:"docKey"`
	Title        string    `json:"title"`
	Version      uint32    `json:"version"`
	ChunkCount   uint32    `json:"chunkCount"`
	ContentHash  string    `json:"contentHash"`
	Status       string    `json:"status"`
	ReviewStatus string    `json:"reviewStatus"`
	Visibility   string    `json:"visibility"`
	UpdatedAt    time.Time `json:"updatedAt"`
}
