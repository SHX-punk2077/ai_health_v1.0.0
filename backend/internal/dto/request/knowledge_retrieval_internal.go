package request

// KnowledgeRetrievalReq 内部检索请求（RAG Sidecar → Go 编排层）。
// topK 允许缺省，缺省时由 service 按 rag.rerank_top_k 补齐。
type KnowledgeRetrievalReq struct {
	Query string `json:"query" binding:"required"`
	TopK  int    `json:"topK"`
}
