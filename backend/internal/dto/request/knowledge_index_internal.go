package request

import "encoding/json"

// KnowledgeIndexVersionCreateReq 由 RAG Sidecar 发起：为某 scope 创建一个 building 索引版本。
// scope 本阶段只允许 public；维度与模型名由 Sidecar 回报，Go 侧只做合法性与范围校验。
type KnowledgeIndexVersionCreateReq struct {
	Scope          string          `json:"scope"` // 留空默认 public
	EmbeddingModel string          `json:"embeddingModel" binding:"required"`
	Dimension      uint16          `json:"dimension" binding:"required"`
	Config         json.RawMessage `json:"config"` // 构建配置快照，仅落库追溯
}

// KnowledgeIndexBuildResultReq 构建成功后回报产物元数据。
// Step 3B 起同一索引版本必须同时回报 FAISS 与 BM25 双路产物：
// faissPath 必须是应用内部相对路径（public/<indexVersionId>/faiss.index），
// bm25Path 必须是应用内部相对路径（public/<indexVersionId>/bm25.index），
// 两者都由 Go 侧按版本 scope/id 严格校验，调用方无法指定任意文件路径。
type KnowledgeIndexBuildResultReq struct {
	ChunkCount uint32 `json:"chunkCount" binding:"required"`
	FAISSPath  string `json:"faissPath" binding:"required"`
	BM25Path   string `json:"bm25Path" binding:"required"`
	Checksum   string `json:"checksum" binding:"required"`
}

// KnowledgeChunkRef 检索命中的候选切片，回传给 Go 做有效性校验。
// 带上文档版本与内容 Hash，用于识别「索引构建后文档又更新」的陈旧命中。
type KnowledgeChunkRef struct {
	ChunkID         uint64 `json:"chunkId,string"`
	DocumentID      uint64 `json:"documentId,string"`
	DocumentVersion uint32 `json:"documentVersion"`
	ContentHash     string `json:"contentHash"`
}

// KnowledgeChunkValidateReq 批量校验检索候选切片。
type KnowledgeChunkValidateReq struct {
	Scope  string              `json:"scope"`
	Chunks []KnowledgeChunkRef `json:"chunks" binding:"required"`
}
