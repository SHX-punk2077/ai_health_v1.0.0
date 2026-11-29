package handler

import (
	"github.com/gin-gonic/gin"

	"ai_health/internal/dto/request"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/pkg/response"
	"ai_health/internal/service"
)

// AIHandler 健康知识问答：会话管理与 RAG + LLM 问答。
//
// 所有方法都以 JWT 上下文里的 uid 作为唯一身份来源，请求体不接受 user_id。
type AIHandler struct {
	svc   *service.AIService
	agent *service.AIAgentService
}

func NewAIHandler(svc *service.AIService, agent ...*service.AIAgentService) *AIHandler {
	h := &AIHandler{svc: svc}
	if len(agent) > 0 {
		h.agent = agent[0]
	}
	return h
}

// ListConversations 会话列表
func (h *AIHandler) ListConversations(c *gin.Context) {
	var q request.PageQuery
	if !bindQuery(c, &q) {
		return
	}
	q.Normalize()

	list, total, err := h.svc.ListConversations(c.Request.Context(), currentUID(c), &q)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, q.Page, q.PageSize)
}

// CreateConversation 新建会话
func (h *AIHandler) CreateConversation(c *gin.Context) {
	var req request.ConversationCreateReq
	if !bindJSON(c, &req) {
		return
	}

	conv, err := h.svc.CreateConversation(c.Request.Context(), currentUID(c), &req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, conv)
}

// ConversationDetail 会话详情（含第一页消息）
func (h *AIHandler) ConversationDetail(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}

	detail, err := h.svc.ConversationDetail(c.Request.Context(), currentUID(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, detail)
}

// Messages 会话消息分页
func (h *AIHandler) Messages(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}

	var q request.MessageQuery
	if !bindQuery(c, &q) {
		return
	}
	q.Normalize()

	list, total, err := h.svc.Messages(c.Request.Context(), currentUID(c), id, q.BeforeSeq, &q.PageQuery)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, list, total, q.Page, q.PageSize)
}

// Chat 提问：RAG 混合检索 → 受控 Prompt → LLM → 引用校验 → 落库。
//
// 不支持流式（stream=true 由 Service 返回 10001），Step 4 不实现 SSE。
func (h *AIHandler) Chat(c *gin.Context) {
	var req request.ChatReq
	if !bindJSON(c, &req) {
		return
	}

	answer, err := h.svc.Chat(c.Request.Context(), currentUID(c), &req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, answer)
}

// OfflineChat 问安默认离线公共知识问答：本地 RAG + 规则/模板，不调用模型。
func (h *AIHandler) OfflineChat(c *gin.Context) {
	var req request.ChatReq
	if !bindJSON(c, &req) {
		return
	}
	answer, err := h.svc.OfflineChat(c.Request.Context(), currentUID(c), &req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, answer)
}

// OnlineQuota 返回当前 JWT 用户的在线咨询终身额度状态（只读）。
func (h *AIHandler) OnlineQuota(c *gin.Context) {
	q, err := h.svc.OnlineQuotaStatus(c.Request.Context(), currentUID(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, q)
}

// AgentChat 统一入口：UID 只取 JWT 上下文，不接受客户端归属字段。
func (h *AIHandler) AgentChat(c *gin.Context) {
	var req request.AgentChatReq
	if !bindJSON(c, &req) {
		return
	}
	if h.agent == nil {
		response.Fail(c, errcode.ErrAINotConfigured)
		return
	}
	answer, err := h.agent.Chat(c.Request.Context(), currentUID(c), &req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, answer)
}

// DeleteConversation 删除会话
func (h *AIHandler) DeleteConversation(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}

	if err := h.svc.DeleteConversation(c.Request.Context(), currentUID(c), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

var _ = errcode.ErrAIConversationDenied
