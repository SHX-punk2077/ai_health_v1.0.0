package response

import "time"

// KnowledgeIndexVersionInfo 索引版本对外（内部）视图。
// 字段与 knowledge_index_version 保持一致，不含 config 快照以外的敏感信息。
type KnowledgeIndexVersionInfo struct {
	IndexVersionID     uint64     `json:"indexVersionId,string"`
	Scope              string     `json:"scope"`
	EmbeddingModel     string     `json:"embeddingModel"`
	EmbeddingDimension uint16     `json:"embeddingDimension"`
	ChunkCount         uint32     `json:"chunkCount"`
	FAISSPath          string     `json:"faissPath,omitempty"`
	BM25Path           string     `json:"bm25Path,omitempty"`
	Checksum           string     `json:"checksum,omitempty"`
	Status             string     `json:"status"`
	BuiltAt            *time.Time `json:"builtAt,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
}

// KnowledgeBuildChunk 索引构建输入切片，含正文，供 Sidecar 计算向量。
type KnowledgeBuildChunk struct {
	ChunkID         uint64 `json:"chunkId,string"`
	DocumentID      uint64 `json:"documentId,string"`
	DocumentVersion uint32 `json:"documentVersion"`
	ChunkIndex      uint32 `json:"chunkIndex"`
	Content         string `json:"content"`
	ContentHash     string `json:"contentHash"`
	TokenCount      uint32 `json:"tokenCount"`
}

// KnowledgeChunkPage 构建切片分页结果；nextAfterId=0 表示没有下一页。
type KnowledgeChunkPage struct {
	Items       []KnowledgeBuildChunk `json:"items"`
	NextAfterID uint64                `json:"nextAfterId,string"`
}

// KnowledgeValidatedChunk 校验通过的检索候选，正文来自数据库而非 FAISS 快照。
// DocumentKey 是稳定业务键，供 Sidecar 返回给评测/引用链路，避免依赖自增 id。
type KnowledgeValidatedChunk struct {
	ChunkID         uint64 `json:"chunkId,string"`
	DocumentID      uint64 `json:"documentId,string"`
	DocumentKey     string `json:"documentKey"`
	DocumentVersion uint32 `json:"documentVersion"`
	ChunkIndex      uint32 `json:"chunkIndex"`
	ContentHash     string `json:"contentHash"`
	Content         string `json:"content"`
	TokenCount      uint32 `json:"tokenCount"`
}

// KnowledgeChunkValidation 校验结果：items 仅含仍然有效的切片，其余计入 rejected。
type KnowledgeChunkValidation struct {
	Items         []KnowledgeValidatedChunk `json:"items"`
	RejectedCount int                       `json:"rejectedCount"`
	RejectedIDs   []uint64                  `json:"rejectedIds,omitempty"`
}
