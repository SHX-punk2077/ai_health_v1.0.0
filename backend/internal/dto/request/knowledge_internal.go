package request

import "encoding/json"

// KnowledgeImportReq 是 RAG Sidecar 导入公共文档的内部请求。
// 该接口只服务内部 Sidecar：请求体没有 visibility/owner/review 字段，
// 服务端强制 visibility=public、owner_user_id=NULL、review_status=pending，
// 因此私有文档与未审核内容不可能经由这里进入公共索引。
type KnowledgeImportReq struct {
	DocKey      string                `json:"docKey" binding:"required"`
	Title       string                `json:"title" binding:"required"`
	Category    string                `json:"category" binding:"required"`
	SourceType  string                `json:"sourceType" binding:"required"`
	SourceName  *string               `json:"sourceName"`
	SourceURL   *string               `json:"sourceUrl"`
	Publisher   *string               `json:"publisher"`
	PublishedAt *string               `json:"publishedAt"` // YYYY-MM-DD
	FetchedAt   *string               `json:"fetchedAt"`   // RFC3339
	License     *string               `json:"license"`
	Language    string                `json:"language"`
	ContentHash string                `json:"contentHash" binding:"required"` // 清洗后正文 SHA-256
	Chunks      []KnowledgeChunkInput `json:"chunks" binding:"required"`
}

// KnowledgeChunkInput 切片输入；tokenCount 为字符数估算，不是真实 tokenizer 结果。
type KnowledgeChunkInput struct {
	ChunkIndex  uint32          `json:"chunkIndex"`
	Content     string          `json:"content"`
	ContentHash string          `json:"contentHash"`
	TokenCount  uint32          `json:"tokenCount"`
	HeadingPath *string         `json:"headingPath"`
	PageNo      *uint32         `json:"pageNo"`
	Metadata    json.RawMessage `json:"metadata"`
}
