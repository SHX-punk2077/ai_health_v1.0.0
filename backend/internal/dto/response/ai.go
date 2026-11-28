package response

import (
	"ai_health/internal/model/entity"
	"time"
)

// Conversation 会话列表项。
type Conversation struct {
	ID         uint64    `json:"id,string"`
	Title      string    `json:"title"`
	Status     uint8     `json:"status"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	LastMsg    string    `json:"lastMessage,omitempty"`
	MessageCnt int64     `json:"messageCount,omitempty"`
}

// Message 消息项。
type Message struct {
	entity.AIMessage
}

// ConversationDetail 会话详情：会话元信息 + 一页消息。
type ConversationDetail struct {
	Conversation
	Messages []Message `json:"messages"`
}

// Citation 一条经过服务端校验的知识来源。
// 所有字段都由 Go 根据数据库记录组装，绝不直接采用模型返回的标题或链接。
type Citation struct {
	ChunkID       uint64 `json:"chunkId,string"`
	DocumentID    uint64 `json:"documentId,string"`
	DocumentTitle string `json:"documentTitle"`
	SourceName    string `json:"sourceName"`
	SourceURL     string `json:"sourceUrl,omitempty"`
	Snippet       string `json:"snippet"`

	// Reason 是模型给出的引用理由，仅在 chunk_id 校验通过后才透传，最长 60 字符。
	Reason string `json:"reason,omitempty"`
}

// RetrievalMeta 检索侧信息：只暴露用户可理解的部分，不返回任何相关性分数。
type RetrievalMeta struct {
	Strategy       string `json:"strategy"`
	CandidateCount int    `json:"candidateCount"`
	ReturnedCount  int    `json:"returnedCount"`
	ContextChunks  int    `json:"contextChunks"`
	RerankUsed     bool   `json:"rerankUsed"`
	Degraded       bool   `json:"degraded,omitempty"`
	IndexVersionID string `json:"indexVersionId,omitempty"`
}

// TokenUsage token 用量。Provider 不返回时为 null，不虚构为 0。
type TokenUsage struct {
	PromptTokens     *int `json:"promptTokens"`
	CompletionTokens *int `json:"completionTokens"`
	TotalTokens      *int `json:"totalTokens"`
}

// SafetyNotice 服务端命中的安全规则，与模型回答分开返回，便于前端突出展示。
type SafetyNotice struct {

	// Level: emergency（危险症状）| caution（用药等高风险话题）
	Level   string   `json:"level"`
	Reasons []string `json:"reasons,omitempty"`
	Notice  string   `json:"notice"`
}

// ChatAnswer 一次问答的完整结果。
type ChatAnswer struct {
	ConversationID     uint64        `json:"conversationId,string"`
	UserMessageID      uint64        `json:"userMessageId,string"`
	AssistantMessageID uint64        `json:"assistantMessageId,string"`
	Answer             string        `json:"answer"`
	Citations          []Citation    `json:"citations"`
	Retrieval          RetrievalMeta `json:"retrieval"`
	Model              string        `json:"model"`
	Usage              *TokenUsage   `json:"usage"`

	// InsufficientEvidence 为 true 表示模型或服务端判定资料不足以回答。
	InsufficientEvidence bool `json:"insufficientEvidence"`

	// EvidenceStatus: cited（全部引用已校验）| no_citation（回答无有效引用）| none（无证据）。
	EvidenceStatus string `json:"evidenceStatus"`

	// Mode: model（模型生成）| no_evidence（检索无资料，服务端兜底）| safety_fallback（模型不可用但命中危险症状）。
	Mode       string        `json:"mode"`
	Safety     *SafetyNotice `json:"safety,omitempty"`
	DurationMS int64         `json:"durationMs"`
}

// AgentChatAnswer 固定三类能力的统一结果；授权范围和实际使用范围均由服务端决定。
type AgentChatAnswer struct {
	Intent             string               `json:"intent"`
	NeedsClarification bool                 `json:"needsClarification,omitempty"`
	Clarification      string               `json:"clarification,omitempty"`
	ConsentRequired    bool                 `json:"consentRequired,omitempty"`
	DataCategories     []string             `json:"dataCategories,omitempty"`
	DataCategoriesUsed []string             `json:"dataCategoriesUsed,omitempty"`
	DataInsufficient   bool                 `json:"dataInsufficient,omitempty"`
	Answer             *ChatAnswer          `json:"answer,omitempty"`
	SportDraft         *SportRecommendation `json:"sportDraft,omitempty"`
}
