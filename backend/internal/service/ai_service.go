package service

import (
	"ai_health/internal/ai/llm"
	"ai_health/internal/ai/prompt"
	"ai_health/internal/config"
	"ai_health/internal/consts"
	"ai_health/internal/dto/request"
	"ai_health/internal/dto/response"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.uber.org/zap"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (

	// maxCitations 单次回答最多返回的来源条数。
	maxCitations = 5

	// citationSnippetChars 引用摘要的字符上限。
	citationSnippetChars = 120

	// citationReasonChars 模型引用理由的长度上限。
	citationReasonChars = 60

	// conversationTitleChars 自动生成的会话标题长度。
	conversationTitleChars = 30

	// historyMessageChars 历史消息进入 Prompt 前的截断长度。
	historyMessageChars = 300

	// noEvidenceAnswer 检索不到任何有效切片时的确定性回答。
	noEvidenceAnswer = "根据当前公开健康知识库，暂未找到与该问题直接相关的资料，无法给出可靠回答。你可以换一种问法，或咨询专业医生。"

	// 回答来源：用于历史消息展示与前后端来源标注；不得由前端根据模型名猜测。
	answerSourceOnline  = "online"
	answerSourceOffline = "offline"

	// offlineNoEvidenceAnswer 是问安离线模式的固定拒答话术（产品文案）。
	offlineNoEvidenceAnswer = "当前本地健康知识库暂未找到足够可靠的依据，问安暂时无法给出有依据的回答。您可以调整问题，或选择在线咨询。"
	// offlineOnlineRequiredAnswer 用于离线模式遇到个人健康/运动问题时，不读取个人数据、提示切换在线。
	offlineOnlineRequiredAnswer = "该问题涉及个人健康或运动建议，问安离线模式暂不支持。请切换到问安在线咨询，并按要求完成本次授权。"
)

// RetrievalService 是问答链路对检索侧的依赖。
// Step 3C 的 *KnowledgeRetrievalService 直接满足该接口；单测用假实现替换。
type RetrievalService interface {
	Retrieve(ctx context.Context, query string, topK int) (*RetrievalResult, error)
}

// AIChatRepository 是 Chat 调用链所需的最小会话/消息存储接口。
type AIChatRepository interface {
	GetConversation(ctx context.Context, uid, id uint64) (*entity.AIConversation, error)
	RecentMessages(ctx context.Context, cid uint64, n int) ([]entity.AIMessage, error)
	AppendTurn(ctx context.Context, conv *entity.AIConversation, userMsg, assistantMsg *entity.AIMessage, createConversation bool) error
	TouchConversation(ctx context.Context, cid uint64, title string) error
}

// KnowledgeChatRepository 只暴露 Chat 引用核验所需的公开文档读取能力。
type KnowledgeChatRepository interface {
	ListPublicDocumentsByIDs(ctx context.Context, ids []uint64) ([]entity.KnowledgeDocument, error)
}

// AIService 负责 RAG + LLM 问答闭环、会话与消息持久化、用户数据隔离。
//
// 分层约束：
//   - 这里不直接拼 SQL，会话与消息全部走 AIRepo（每个查询都带 user_id 约束）；
//   - 不直接调 Python Sidecar，检索只通过 RetrievalService；
//   - 不把 LLM 调用写进 Handler，也不在 Repository 里出现 Prompt。
type AIService struct {
	repo          *repository.AIRepo
	knowledge     *repository.KnowledgeRepo
	chatRepo      AIChatRepository
	chatKnowledge KnowledgeChatRepository
	retriever     RetrievalService
	client        llm.Client
	cfg           *config.Config
	// onlineQuota 非 nil 时启用问安在线咨询终身额度门禁（生产装配）。
	// nil 保留既有测试/旧路径行为，不改变历史测试语义。
	onlineQuota OnlineQuota
}

// NewAIService 构造问答服务。retriever / client 允许为 nil（对应能力不可用时返回明确错误）。
func NewAIService(
	repo *repository.AIRepo,
	knowledge *repository.KnowledgeRepo,
	retriever RetrievalService,
	client llm.Client,
	cfg *config.Config) *AIService {
	var chatRepo AIChatRepository
	if repo != nil {
		chatRepo = repo
	}
	var chatKnowledge KnowledgeChatRepository
	if knowledge != nil {
		chatKnowledge = knowledge
	}
	return &AIService{
		repo: repo, knowledge: knowledge,
		chatRepo: chatRepo, chatKnowledge: chatKnowledge,
		retriever: retriever, client: client, cfg: cfg,
	}
}

// SetOnlineQuota 装配在线咨询终身额度门禁；仅在 bootstrap 生产链路调用。
func (s *AIService) SetOnlineQuota(q OnlineQuota) { s.onlineQuota = q }

// OnlineQuotaStatus 返回当前 JWT 用户的在线咨询额度；allowed 结合 AI 总开关。
func (s *AIService) OnlineQuotaStatus(ctx context.Context, uid uint64) (*response.OnlineQuota, error) {
	if s.onlineQuota == nil {
		return &response.OnlineQuota{Total: OnlineQuotaLimit, Used: 0, Remaining: OnlineQuotaLimit, Allowed: false}, nil
	}
	used, remaining, err := s.onlineQuota.Status(ctx, uid)
	if err != nil {
		return nil, err
	}
	allowed := remaining > 0 && s.cfg != nil && s.cfg.AI.EnabledValue()
	return &response.OnlineQuota{Total: OnlineQuotaLimit, Used: used, Remaining: remaining, Allowed: allowed}, nil
}

// ---------- 会话与历史 ----------
// ListConversations 分页列出当前用户的会话。
func (s *AIService) ListConversations(ctx context.Context, uid uint64, q *request.PageQuery) ([]response.Conversation, int64, error) {
	if uid == 0 {
		return nil, 0, errcode.ErrUnauthorized
	}
	q.Normalize()
	list, total, err := s.repo.ListConversations(ctx, uid, q.Offset(), q.PageSize)
	if err != nil {
		return nil, 0, errcode.ErrInternal.WithDetail("读取会话列表失败")
	}
	out := make([]response.Conversation, 0, len(list))
	for _, c := range list {
		out = append(out, toConversationResponse(c))
	}
	return out, total, nil
}

// CreateConversation 新建空会话，标题缺省为「新对话」。
func (s *AIService) CreateConversation(ctx context.Context, uid uint64, req *request.ConversationCreateReq) (*response.Conversation, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = entity.DefaultConversationTitle
	}
	conv := &entity.AIConversation{UserID: uid, Title: title, Status: consts.StatusEnabled}
	if err := s.repo.CreateConversation(ctx, conv); err != nil {
		return nil, errcode.ErrInternal.WithDetail("创建会话失败")
	}
	out := toConversationResponse(*conv)
	return &out, nil
}

// ConversationDetail 读取会话详情与第一页消息（默认 20 条，倒序取页后正序返回）。
func (s *AIService) ConversationDetail(ctx context.Context, uid, id uint64) (*response.ConversationDetail, error) {
	conv, err := s.requireConversation(ctx, uid, id)
	if err != nil {
		return nil, err
	}
	msgs, _, err := s.repo.ListMessages(ctx, id, nil, 0, 20)
	if err != nil {
		return nil, errcode.ErrInternal.WithDetail("读取会话消息失败")
	}
	return &response.ConversationDetail{
		Conversation: toConversationResponse(*conv),
		Messages:     toMessageResponses(msgs),
	}, nil
}

// Messages 分页读取当前用户某个会话的消息。
func (s *AIService) Messages(ctx context.Context, uid, id uint64, beforeSeq *uint32, q *request.PageQuery) ([]response.Message, int64, error) {
	if _, err := s.requireConversation(ctx, uid, id); err != nil {
		return nil, 0, err
	}
	q.Normalize()
	msgs, total, err := s.repo.ListMessages(ctx, id, beforeSeq, q.Offset(), q.PageSize)
	if err != nil {
		return nil, 0, errcode.ErrInternal.WithDetail("读取会话消息失败")
	}
	return toMessageResponses(msgs), total, nil
}

// DeleteConversation 软删当前用户的会话；不属于该用户时与不存在同样处理。
func (s *AIService) DeleteConversation(ctx context.Context, uid, id uint64) error {
	if uid == 0 {
		return errcode.ErrUnauthorized
	}
	rows, err := s.repo.DeleteConversation(ctx, uid, id)
	if err != nil {
		return errcode.ErrInternal.WithDetail("删除会话失败")
	}
	if rows == 0 {
		return errcode.ErrAIConversationDenied
	}
	return nil
}

// ---------- 问答主流程 ----------
// Chat 执行「校验 → 检索 → Prompt → LLM → 引用校验 → 安全处理 → 单事务落库」。
// 检索与模型调用都在数据库事务之外；只有最终回答确定后才开启事务写入本轮两条消息。
func (s *AIService) Chat(ctx context.Context, uid uint64, req *request.ChatReq) (*response.ChatAnswer, error) {
	return s.chatWithContext(ctx, uid, req, "", false)
}

// ChatWithContext 在本轮 RAG 上下文中附加由服务端按需构建的个人上下文。
// additionalContext 不来自请求体，且不会写入 ai_message。
func (s *AIService) ChatWithContext(ctx context.Context, uid uint64, req *request.ChatReq, additionalContext string) (*response.ChatAnswer, error) {
	return s.chatWithContext(ctx, uid, req, additionalContext, false)
}

// ChatWithSensitiveContext 把健康上下文限制在本次模型调用；会话中仅保留通用占位消息。
func (s *AIService) ChatWithSensitiveContext(ctx context.Context, uid uint64, req *request.ChatReq, additionalContext string) (*response.ChatAnswer, error) {
	return s.chatWithContext(ctx, uid, req, additionalContext, true)
}

func (s *AIService) chatWithContext(ctx context.Context, uid uint64, req *request.ChatReq, additionalContext string, redactHistory bool) (*response.ChatAnswer, error) {
	started := time.Now()
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	if s.cfg == nil || s.chatRepo == nil {
		return nil, errcode.ErrAINotConfigured.WithDetail("AI 服务未初始化")
	}
	if !s.cfg.AI.EnabledValue() {
		return nil, errcode.ErrAINotConfigured.WithDetail("AI 问答未启用")
	}
	if req != nil && req.Stream {
		return nil, errcode.ErrInvalidParam.WithHTTPStatus(http.StatusBadRequest).WithDetail("暂不支持流式对话，请使用非流式模式")
	}
	question := strings.TrimSpace(req.Question())
	if question == "" {
		return nil, errcode.ErrInvalidParam.WithHTTPStatus(http.StatusBadRequest).WithDetail("message 不能为空")
	}
	if n := prompt.Runes(question); n > s.cfg.AI.MaxMessageChars {
		return nil, errcode.ErrInvalidParam.WithHTTPStatus(http.StatusBadRequest).WithDetail("message 超过长度上限（%d 字符）", s.cfg.AI.MaxMessageChars)
	}
	if s.retriever == nil || s.client == nil || s.chatKnowledge == nil {
		return nil, errcode.ErrAINotConfigured.WithDetail("AI 服务依赖未就绪")
	}
	// 问安在线咨询的终身额度：在检索/模型调用前原子预占。
	// 无证据、检索失败、未发出 HTTP 的失败会在 defer 中释放；一旦 HTTP 已发出则保留。
	keepQuota := false
	if s.onlineQuota != nil {
		reserved, qerr := s.onlineQuota.Reserve(ctx, uid)
		if qerr != nil {
			return nil, qerr
		}
		if !reserved {
			return nil, errcode.ErrAIOnlineQuotaExhausted
		}
		defer func() {
			if keepQuota {
				return
			}
			releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if rerr := s.onlineQuota.Release(releaseCtx, uid); rerr != nil {
				zap.L().Error("online quota release failed", zap.Uint64("uid", uid), zap.Error(rerr))
			}
		}()
	}
	// 可信 UID 与业务请求 ID 都在进入生产 LLM 调用链之前写入 context。
	ctx = trustedLLMContext(ctx, uid)
	assessment := assessSafety(question)
	conversationQuestion := question
	if redactHistory {
		conversationQuestion = "个人健康咨询"
	}
	conv, autoCreate, err := s.resolveConversation(ctx, uid, req.ConversationID, conversationQuestion)
	if err != nil {
		return nil, err
	}

	// 历史必须在写入本轮消息之前取，否则会把当前问题重复塞进上下文。
	// 本轮消息要等回答确定后才与助手消息一起落库：失败请求不会留下孤儿提问。
	var history []entity.AIMessage
	if !autoCreate && !redactHistory {
		history, err = s.chatRepo.RecentMessages(ctx, conv.ID, s.cfg.AI.HistoryLimit)
		if err != nil {
			return nil, errcode.ErrInternal.WithDetail("读取会话历史失败")
		}
	}
	userMsg := &entity.AIMessage{MessageRole: entity.RoleUser, Content: question}
	if redactHistory {
		// 即使后续走无证据或安全兜底分支，也不能把个人问题正文写入普通会话历史。
		userMsg.Content = "个人健康咨询问题（内容未保存在会话历史）"
	}
	retrievalStarted := time.Now()
	retrievalQuestion := question
	if redactHistory {
		// RAG 只接收通用知识主题，不接收用户提供的个人指标、数值或病情描述。
		retrievalQuestion = "健康指标的一般解释、数据理解边界和健康安全提示"
	}
	retrieval, err := s.retriever.Retrieve(ctx, retrievalQuestion, s.cfg.AI.RetrievalTopK)
	retrievalMS := float64(time.Since(retrievalStarted).Microseconds()) / 1000
	if err != nil {
		if assessment.Emergency {
			return s.safetyFallback(ctx, uid, conv, autoCreate, userMsg, assessment, retrieval, started, "retrieval_error")
		}
		logChat(uid, conv.ID, "failed", "retrieval_error", retrievalMS, 0, 0, 0, 0, 0, 0, "")
		return nil, mapRetrievalError(err)
	}
	meta := retrievalMeta(retrieval, 0, s.rerankUsed(retrieval))
	if retrieval == nil || len(retrieval.Items) == 0 {
		return s.finishNoEvidence(ctx, uid, conv, autoCreate, userMsg, assessment, meta, retrievalMS, started, "empty_retrieval")
	}
	built, docs, err := s.buildContext(ctx, retrieval)
	if err != nil {
		return nil, err
	}
	meta.ContextChunks = len(built.Chunks)
	if len(built.Chunks) == 0 {
		return s.finishNoEvidence(ctx, uid, conv, autoCreate, userMsg, assessment, meta, retrievalMS, started, "no_valid_chunk")
	}
	if strings.TrimSpace(additionalContext) != "" {
		remaining := s.cfg.AI.MaxContextChars - prompt.Runes(built.Text)
		if remaining > 0 {
			personal := prompt.Truncate(strings.TrimSpace(additionalContext), remaining)
			built.Text = strings.TrimSpace(built.Text + "\n" + personal)
		}
	}
	messages := s.buildMessages(history, question, built.Text)
	llmStarted := time.Now()
	var gen *llm.Response
	var answer *modelAnswer
	sent := true
	if s.onlineQuota != nil {
		// 在线模式：单次 Generate，禁止 JSON fallback/修复/重试。
		gen, answer, sent, err = s.generateOnlineOnce(ctx, messages)
		if sent {
			keepQuota = true
		}
	} else {
		gen, answer, err = s.generate(ctx, messages)
	}
	llmMS := float64(time.Since(llmStarted).Microseconds()) / 1000
	if err != nil {
		if assessment.Emergency && llm.KindOf(err) != llm.KindQuota {
			return s.safetyFallback(ctx, uid, conv, autoCreate, userMsg, assessment, retrieval, started, "llm_error")
		}
		logChat(uid, conv.ID, "failed", "llm_error:"+string(llm.KindOf(err)), retrievalMS, llmMS, 0, 0, len(built.Chunks), 0, 0, "")
		return nil, mapLLMError(err)
	}
	citations, invalidCount, duplicateCount := s.verifyCitations(answer.Citations, built.Chunks, docs)
	// 违规用药判定同时覆盖正文与引用理由：引用理由也会透出给用户。
	blocked := medicationAdviceViolation(answer.Answer) || citationsAdviceViolation(answer.Citations)
	answerText, citations, notice := s.composeAnswer(answer, citations, assessment, blocked)
	assistant := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: answerText, AnswerSource: stringPtr(answerSourceOnline)}
	if redactHistory {
		userMsg.Content = "个人健康咨询问题（内容未保存在会话历史）"
		assistant.Content = "个人健康咨询结果（内容未保存在会话历史）"
	}
	assistant.ModelName = stringPtr(gen.Model)
	if total := gen.Usage.TotalTokens; total != nil {
		v := uint32(*total)
		assistant.TokenCount = &v
	}
	if err := s.saveTurn(ctx, conv, userMsg, assistant, autoCreate); err != nil {
		logChat(uid, conv.ID, "failed", "turn_save_failed", retrievalMS, llmMS, 0, len(citations), len(built.Chunks), invalidCount, duplicateCount, gen.Model)
		return nil, err
	}
	titleQuestion := question
	if redactHistory {
		titleQuestion = "个人健康咨询"
	}
	s.maybeRenameConversation(ctx, *conv, userMsg.SequenceNo, titleQuestion)
	total := float64(time.Since(started).Microseconds()) / 1000
	logChat(uid, conv.ID, "ok", "model", retrievalMS, llmMS, total, len(citations), len(built.Chunks), invalidCount, duplicateCount, gen.Model)
	return &response.ChatAnswer{
		ConversationID:       conv.ID,
		UserMessageID:        userMsg.ID,
		AssistantMessageID:   assistant.ID,
		Answer:               answerText,
		Citations:            citations,
		Retrieval:            meta,
		Model:                gen.Model,
		Usage:                toTokenUsage(gen.Usage),
		InsufficientEvidence: answer.InsufficientEvidence,
		EvidenceStatus:       evidenceStatus(citations, answer.InsufficientEvidence),
		Mode:                 "model",
		Source:               answerSourceOnline,
		Safety:               notice,
		DurationMS:           int64(total),
	}, nil
}

// ---------- 内部流程 ----------
// resolveConversation 解析目标会话。autoCreate=true 时只返回内存中的新会话，
// 由 saveTurn 在写入本轮消息的同一个事务里创建，避免失败请求留下空会话。
func (s *AIService) resolveConversation(ctx context.Context, uid uint64, id *uint64, question string) (*entity.AIConversation, bool, error) {
	if id != nil && *id > 0 {
		conv, err := s.requireConversation(ctx, uid, *id)
		if err != nil {
			return nil, false, err
		}
		if conv.Status != consts.StatusEnabled {
			return nil, false, errcode.ErrInvalidParam.WithHTTPStatus(http.StatusBadRequest).WithDetail("会话已关闭，请新建会话")
		}
		return conv, false, nil
	}
	conv := &entity.AIConversation{
		UserID: uid,
		Title:  prompt.Truncate(question, conversationTitleChars),
		Status: consts.StatusEnabled,
	}
	return conv, true, nil
}

// requireConversation 统一做归属校验：不存在与不属于当前用户返回同一个错误，避免探测。
func (s *AIService) requireConversation(ctx context.Context, uid, id uint64) (*entity.AIConversation, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	if id == 0 {
		return nil, errcode.ErrAIConversationDenied
	}
	conv, err := s.chatRepo.GetConversation(ctx, uid, id)
	if err != nil {
		return nil, errcode.ErrInternal.WithDetail("读取会话失败")
	}
	if conv == nil {
		return nil, errcode.ErrAIConversationDenied
	}
	return conv, nil
}

// buildContext 把检索结果补上文档标题与来源，再渲染成受控文本。
// 文档已删除/取消审核的切片会被剔除：它们既不该进上下文，也不该成为引用。
func (s *AIService) buildContext(ctx context.Context, retrieval *RetrievalResult) (prompt.BuiltContext, map[uint64]entity.KnowledgeDocument, error) {
	docIDs := make([]uint64, 0, len(retrieval.Items))
	seenDoc := map[uint64]struct{}{}
	for _, item := range retrieval.Items {
		if _, ok := seenDoc[item.DocumentID]; ok {
			continue
		}

		seenDoc[item.DocumentID] = struct{}{}
		docIDs = append(docIDs, item.DocumentID)
	}
	docs := map[uint64]entity.KnowledgeDocument{}
	if len(docIDs) > 0 {
		list, err := s.chatKnowledge.ListPublicDocumentsByIDs(ctx, docIDs)
		if err != nil {
			return prompt.BuiltContext{}, nil, errcode.ErrInternal.WithDetail("读取知识来源失败")
		}
		for _, doc := range list {
			docs[doc.ID] = doc
		}
	}
	chunks := make([]prompt.Chunk, 0, len(retrieval.Items))
	for _, item := range retrieval.Items {
		doc, ok := docs[item.DocumentID]

		if !ok {
			continue
		}
		ch := prompt.Chunk{
			ChunkID:     item.ChunkID,
			DocumentID:  item.DocumentID,
			DocumentKey: doc.DocKey,
			ChunkIndex:  item.ChunkIndex,
			Title:       doc.Title,
			Content:     item.Content,
			RRFScore:    item.RRFScore,
			RerankScore: item.RerankScore,
		}
		if doc.SourceName != nil {
			ch.SourceName = *doc.SourceName
		}
		if doc.SourceURL != nil {
			ch.SourceURL = *doc.SourceURL
		}
		chunks = append(chunks, ch)
	}
	built := prompt.BuildContext(chunks, s.cfg.AI.MaxChunkChars, s.cfg.AI.MaxContextChars)
	return built, docs, nil
}
func (s *AIService) buildMessages(history []entity.AIMessage, question, contextText string) []llm.Message {
	messages := make([]llm.Message, 0, len(history)+2)
	messages = append(messages, llm.Message{Role: llm.RoleSystem, Content: prompt.SystemPrompt})
	for _, m := range history {
		role := llm.Role(m.MessageRole)
		if role != llm.RoleUser && role != llm.RoleAssistant {
			continue
		}
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		messages = append(messages, llm.Message{Role: role, Content: prompt.Truncate(content, historyMessageChars)})
	}
	messages = append(messages, llm.Message{Role: llm.RoleUser, Content: prompt.BuildUserPrompt(question, contextText)})
	return messages
}

// trustedLLMContext 写入可信身份与业务请求 ID。
// uid 只能来自认证链（Chat 参数），此处无条件覆盖 context 中已有的 WithUserID 值，
// 防止调用方（或未来的中间件）自行注入 uid 绕过 L2 归属。
func trustedLLMContext(ctx context.Context, uid uint64) context.Context {
	ctx = llm.WithUserID(ctx, uid)
	// 一次业务请求（L0）只生成一个关联 ID：本次请求内的 initial/json_fallback/repair/retry
	// 都会通过 context 带给 GuardedClient，写入 CallCounter 后可按 businessRequestId 串联。
	if llm.BusinessRequestID(ctx) == "" {
		ctx = llm.WithBusinessRequestID(ctx, llm.NewBusinessRequestID())
	}
	return ctx
}

// generate 调用 LLM 并解析结构化回答，失败按配置做有限次重试。
func (s *AIService) generate(ctx context.Context, messages []llm.Message) (*llm.Response, *modelAnswer, error) {
	maxRetries := s.cfg.AI.MaxRetries
	if maxRetries < 0 || maxRetries > config.MaxRetriesLimit {
		return nil, nil, &llm.Error{Kind: llm.KindNotConfigured,
			Message: fmt.Sprintf("ai.max_retries 必须在 0~%d 之间，实际 %d", config.MaxRetriesLimit, maxRetries)}
	}
	// D-P5：一次业务请求的 Generate 总次数上限（含首次、JSON 降级、修复与重试）。
	maxGenerate := maxRetries + config.MaxGenerateOverhead
	generated := 0
	jsonMode := true
	downgraded := false
	attemptKind := "initial"
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if generated >= maxGenerate {
			break
		}
		req := llm.BuildChatRequest(
			s.cfg.AI.Model,
			messages,
			s.cfg.AI.Temperature,
			s.cfg.AI.MaxTokens,
			s.cfg.AI.Timeout,
			jsonMode,
		)

		// attemptKind 只用于计数器审计（initial/json_fallback/repair/retry），不影响请求内容。
		generated++
		resp, err := s.client.Generate(llm.WithAttemptKind(ctx, attemptKind), req)
		if err != nil {
			// 部分 OpenAI 兼容服务不支持 response_format：只降级一次，且不消耗重试预算。

			if llm.KindOf(err) != llm.KindQuota && jsonMode && !downgraded && isBadRequest(err) {
				jsonMode = false

				downgraded = true

				attemptKind = "json_fallback"

				attempt--

				continue
			}
			lastErr = err

			if !llm.IsRetryable(err) {
				return nil, nil, err
			}
			attemptKind = "retry"
			continue
		}

		parsed, perr := parseModelAnswer(resp.Content)
		if perr == nil {
			return resp, parsed, nil
		}
		// 解析失败属于「上游返回了内容但不可用」，必须映射为 502/60005；
		// 直接返回普通 error 会被 mapLLMError 当成上游故障（503/60002）。
		lastErr = &llm.Error{Kind: llm.KindBadResponse, Message: "模型输出解析失败", Err: perr}

		messages = append(messages,
			llm.Message{Role: llm.RoleAssistant, Content: prompt.Truncate(resp.Content, 800)},
			llm.Message{Role: llm.RoleUser, Content: prompt.BuildRepairPrompt(resp.Content)},
		)
		attemptKind = "repair"
	}
	if lastErr == nil {
		lastErr = &llm.Error{Kind: llm.KindBadResponse, Message: "模型未返回可用结果"}
	}
	return nil, nil, lastErr
}

// generateOnlineOnce 是问安在线咨询的单次模型调用：
//   - 只构建一次请求、只调用一次 Provider；
//   - 不做 JSON fallback、repair 或 429/5xx 重试；
//   - 仍复用 GuardedClient 的全局预算 Reserve/Complete；
//   - sent 表示是否已尝试发出 HTTP，用于在线额度释放判定。
func (s *AIService) generateOnlineOnce(ctx context.Context, messages []llm.Message) (*llm.Response, *modelAnswer, bool, error) {
	req := llm.BuildChatRequest(
		s.cfg.AI.Model,
		messages,
		s.cfg.AI.Temperature,
		s.cfg.AI.MaxTokens,
		s.cfg.AI.Timeout,
		true,
	)
	callCtx := llm.WithAttemptKind(ctx, "initial")
	var resp *llm.Response
	var sent bool
	var err error
	if once, ok := s.client.(interface {
		GenerateOnce(context.Context, *llm.Request) (*llm.Response, bool, error)
	}); ok {
		resp, sent, err = once.GenerateOnce(callCtx, req)
	} else {
		// 测试/旧装配没有 GenerateOnce 时，仍只调用一次；但无法判断 sent，按已发出处理。
		resp, err = s.client.Generate(callCtx, req)
		sent = true
	}
	if err != nil {
		return nil, nil, sent, err
	}
	parsed, perr := parseModelAnswer(resp.Content)
	if perr != nil {
		return nil, nil, sent, &llm.Error{Kind: llm.KindBadResponse, Message: "模型输出解析失败", Err: perr}
	}
	return resp, parsed, sent, nil
}

// verifyCitations 只保留「本次上下文里真实存在 + 文档仍公开有效」的引用。
// 返回有效引用、被丢弃的无效引用数与重复引用数（后两者只进日志，不返回给前端）。
func (s *AIService) verifyCitations(cits []modelCitation, chunks []prompt.Chunk, docs map[uint64]entity.KnowledgeDocument) ([]response.Citation, int, int) {
	allowed := make(map[uint64]prompt.Chunk, len(chunks))
	for _, ch := range chunks {
		allowed[ch.ChunkID] = ch
	}
	out := make([]response.Citation, 0, len(cits))
	seen := make(map[uint64]struct{}, len(cits))
	invalid, duplicate := 0, 0
	for _, c := range cits {
		id := uint64(c.ChunkID)
		if id == 0 {
			invalid++

			continue
		}
		if _, ok := seen[id]; ok {
			duplicate++

			continue
		}

		ch, ok := allowed[id]

		if !ok {
			invalid++

			continue
		}

		doc, ok := docs[ch.DocumentID]

		if !ok {
			invalid++

			continue
		}
		sourceName := ""

		if doc.SourceName != nil {
			sourceName = *doc.SourceName
		}
		sourceURL := ""

		if doc.SourceURL != nil {
			sourceURL = *doc.SourceURL
		}

		seen[id] = struct{}{}
		out = append(out, response.Citation{
			ChunkID:       id,
			DocumentID:    ch.DocumentID,
			DocumentKey:   doc.DocKey,
			ChunkIndex:    ch.ChunkIndex,
			DocumentTitle: doc.Title,
			SourceName:    sourceName,
			SourceURL:     sourceURL,
			Snippet:       prompt.Truncate(ch.Content, citationSnippetChars),
			Reason:        prompt.Truncate(strings.TrimSpace(c.Reason), citationReasonChars),
		})
		if len(out) == maxCitations {
			break
		}
	}
	return out, invalid, duplicate
}

// composeAnswer 在模型回答上叠加服务端安全处理，返回最终正文、引用与结构化提示。
// blocked=true 表示命中违规用药建议：整段替换为固定话术，模型正文与引用都不返回。
func (s *AIService) composeAnswer(answer *modelAnswer, citations []response.Citation, assessment safetyAssessment, blocked bool) (string, []response.Citation, *response.SafetyNotice) {
	if blocked {
		text := medicationBlockedAnswer
		if assessment.Emergency {
			text = emergencyNotice + "\n\n" + text
		}
		return text, []response.Citation{}, safetyNotice(assessment, true)
	}
	text := strings.TrimSpace(answer.Answer)
	notice := safetyNotice(assessment, false)
	if len(citations) == 0 && !answer.InsufficientEvidence && !assessment.Emergency {
		text = noCitationNotice + "\n\n" + text
	}
	if notice != nil {
		text = notice.Notice + "\n\n" + text
	}
	return text, citations, notice
}

// finishNoEvidence 检索无资料时的确定性收尾：不调用 LLM，也不编造知识。
func (s *AIService) finishNoEvidence(
	ctx context.Context, uid uint64, conv *entity.AIConversation, autoCreate bool, userMsg *entity.AIMessage,
	assessment safetyAssessment, meta response.RetrievalMeta, retrievalMS float64, started time.Time, reason string) (*response.ChatAnswer, error) {
	text := noEvidenceAnswer
	var notice *response.SafetyNotice
	if assessment.Emergency {
		notice = safetyNotice(assessment, false)
		text = notice.Notice + "\n\n" + text
	}
	assistant := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: text, AnswerSource: stringPtr(answerSourceOnline)}
	if err := s.saveTurn(ctx, conv, userMsg, assistant, autoCreate); err != nil {
		return nil, err
	}
	s.maybeRenameConversation(ctx, *conv, userMsg.SequenceNo, userMsg.Content)
	total := float64(time.Since(started).Microseconds()) / 1000
	logChat(uid, conv.ID, "ok", "no_evidence:"+reason, retrievalMS, 0, total, 0, 0, 0, 0, "")
	return &response.ChatAnswer{
		ConversationID:       conv.ID,
		UserMessageID:        userMsg.ID,
		AssistantMessageID:   assistant.ID,
		Answer:               text,
		Citations:            []response.Citation{},
		Retrieval:            meta,
		Model:                "",
		Usage:                nil,
		InsufficientEvidence: true,
		EvidenceStatus:       "none",
		Mode:                 "no_evidence",
		Source:               answerSourceOnline,
		Safety:               notice,
		DurationMS:           int64(total),
	}, nil
}

// safetyFallback 在命中危险症状而检索/模型不可用时，优先给出急救提示。
// 这不是模型回答：mode=safety_fallback 且 model 为空，前端可明确区分。
func (s *AIService) safetyFallback(
	ctx context.Context, uid uint64, conv *entity.AIConversation, autoCreate bool, userMsg *entity.AIMessage,
	assessment safetyAssessment, retrieval *RetrievalResult, started time.Time, reason string) (*response.ChatAnswer, error) {
	notice := safetyNotice(assessment, false)
	text := notice.Notice + "\n\n" + "当前问答服务暂时不可用，无法给出基于知识库的详细说明。请优先按上面的急救提示处理。"
	assistant := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: text, AnswerSource: stringPtr(answerSourceOnline)}
	if err := s.saveTurn(ctx, conv, userMsg, assistant, autoCreate); err != nil {
		return nil, err
	}
	total := float64(time.Since(started).Microseconds()) / 1000
	meta := retrievalMeta(retrieval, 0, s.rerankUsed(retrieval))
	logChat(uid, conv.ID, "degraded", "safety_fallback:"+reason, 0, 0, total, 0, 0, 0, 0, "")
	return &response.ChatAnswer{
		ConversationID:       conv.ID,
		UserMessageID:        userMsg.ID,
		AssistantMessageID:   assistant.ID,
		Answer:               text,
		Citations:            []response.Citation{},
		Retrieval:            meta,
		Model:                "",
		Usage:                nil,
		InsufficientEvidence: false,
		EvidenceStatus:       "none",
		Mode:                 "safety_fallback",
		Source:               answerSourceOnline,
		Safety:               notice,
		DurationMS:           int64(total),
	}, nil
}

// saveTurn 把本轮用户消息与助手消息放进同一个数据库事务；
// autoCreate=true 时会话也在该事务内创建，失败时三者都不落库。
func (s *AIService) saveTurn(ctx context.Context, conv *entity.AIConversation, userMsg, assistantMsg *entity.AIMessage, autoCreate bool) error {
	if err := s.chatRepo.AppendTurn(ctx, conv, userMsg, assistantMsg, autoCreate); err != nil {
		return errcode.ErrInternal.WithDetail("本轮问答保存失败，请重试")
	}
	return nil
}

func (s *AIService) maybeRenameConversation(ctx context.Context, conv entity.AIConversation, userSeq uint32, question string) {
	if conv.Title != entity.DefaultConversationTitle || userSeq > 1 {
		return
	}
	if err := s.chatRepo.TouchConversation(ctx, conv.ID, prompt.Truncate(strings.TrimSpace(question), conversationTitleChars)); err != nil {
		zap.L().Warn("ai_conversation_rename_failed", zap.Uint64("conversation_id", conv.ID))
	}
}
func (s *AIService) rerankUsed(result *RetrievalResult) bool {
	if result == nil {
		return false
	}
	for _, item := range result.Items {
		if item.RerankScore != nil {
			return true
		}
	}
	return false
}

// ---------- 模型输出解析 ----------
type modelAnswer struct {
	Answer               string          `json:"answer"`
	Citations            []modelCitation `json:"citations"`
	InsufficientEvidence bool            `json:"insufficient_evidence"`
}
type modelCitation struct {
	ChunkID flexibleID `json:"chunk_id"`
	Reason  string     `json:"reason"`
}

// flexibleID 兼容 chunk_id 写成数字或字符串两种形式（不同 Provider 的 JSON 习惯不同）。
type flexibleID uint64

func (f *flexibleID) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	raw = strings.Trim(raw, "\"")
	if raw == "" || raw == "null" {
		*f = 0

		return nil
	}
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("chunk_id 不是合法整数: %q", raw)
	}
	*f = flexibleID(v)
	return nil
}

// parseModelAnswer 严格解析模型输出：允许 Markdown 代码块包裹，但必须是单个 JSON 对象。
func parseModelAnswer(raw string) (*modelAnswer, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, errors.New("模型返回为空")
	}
	if strings.HasPrefix(text, "```") {
		if idx := strings.Index(text, "\n"); idx >= 0 {
			text = text[idx+1:]
		}
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("模型返回不是 JSON 对象")
	}
	var out modelAnswer
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		return nil, fmt.Errorf("模型返回 JSON 解析失败: %w", err)
	}
	out.Answer = strings.TrimSpace(out.Answer)
	if out.Answer == "" {
		return nil, errors.New("模型返回缺少 answer")
	}
	return &out, nil
}

// ---------- 错误映射与工具 ----------
func mapRetrievalError(err error) error {
	var e *errcode.Error
	if errors.As(err, &e) {
		return e
	}
	return errcode.ErrAIUnavailable.WithDetail("知识检索服务不可用")
}

// mapLLMError 把 Provider/记账错误映射为对外业务错误。
//
// 额度超限（KindQuota）与预算内部故障（KindAccounting：Reserve 被非额度原因拒绝、Complete 失败、
// 账本损坏）必须严格区分：前者是用户可见的 60007/HTTP 429（S3-F-002 冻结契约），
// 后者仍按「AI 服务不可用」处理，绝不能伪装成额度超限。
// 映射只改变响应契约，不改变 Reserve/Complete/Fail-Closed 语义；底层原因通过 WithErr 保留在错误链中。
func mapLLMError(err error) error {
	switch llm.KindOf(err) {
	case llm.KindQuota:
		return errcode.ErrAIQuotaExceeded.WithErr(err)
	case llm.KindNotConfigured:
		return errcode.ErrAINotConfigured
	case llm.KindTimeout:
		return errcode.ErrAITimeout
	case llm.KindAuth:

		// 密钥无效属于部署/配置问题，返回「未配置/不可用」，绝不透出上游细节。

		return errcode.ErrAINotConfigured.WithDetail("LLM 鉴权失败，请检查后端配置")
	case llm.KindRateLimited:
		return errcode.ErrAIRateLimited
	case llm.KindEmptyResponse:
		return errcode.ErrAIUnavailable.WithDetail("模型返回内容为空")
	case llm.KindBadResponse:
		return errcode.ErrAIResponseInvalid
	default:
		return errcode.ErrAIUnavailable
	}
}
func isBadRequest(err error) bool {
	var e *llm.Error
	return errors.As(err, &e) && e.StatusCode == 400
}
func retrievalMeta(result *RetrievalResult, contextChunks int, rerankUsed bool) response.RetrievalMeta {
	meta := response.RetrievalMeta{Strategy: "hybrid_rrf", ContextChunks: contextChunks, RerankUsed: rerankUsed}
	if result == nil {
		return meta
	}
	meta.CandidateCount = result.CandidateCount
	meta.ReturnedCount = result.Returned
	meta.Degraded = result.Degraded
	meta.IndexVersionID = result.IndexVersionID
	if result.Mode != "" {
		meta.Strategy = result.Mode
	}
	return meta
}
func evidenceStatus(cits []response.Citation, insufficient bool) string {
	if len(cits) > 0 {
		return "cited"
	}
	if insufficient {
		return "none"
	}
	return "no_citation"
}
func toTokenUsage(u llm.Usage) *response.TokenUsage {
	if u.PromptTokens == nil && u.CompletionTokens == nil && u.TotalTokens == nil {
		return nil
	}
	return &response.TokenUsage{PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, TotalTokens: u.TotalTokens}
}
func toConversationResponse(c entity.AIConversation) response.Conversation {
	return response.Conversation{
		ID:        c.ID,
		Title:     c.Title,
		Status:    c.Status,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
}
func toMessageResponses(list []entity.AIMessage) []response.Message {
	out := make([]response.Message, 0, len(list))
	for _, m := range list {
		out = append(out, response.Message{AIMessage: m})
	}
	return out
}
func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// logChat 只记录可排查问题的结构化字段：不记问题正文、不记回答正文、不记令牌与密钥。
func logChat(uid, convID uint64, status, reason string, retrievalMS, llmMS, totalMS float64, citationCount, contextChunks, invalidCitations, duplicateCitations int, model string) {
	zap.L().Info("ai_chat",
		zap.Uint64("user_id", uid),
		zap.Uint64("conversation_id", convID),
		zap.String("status", status),
		zap.String("reason", reason),
		zap.Float64("retrieval_ms", retrievalMS),
		zap.Float64("llm_ms", llmMS),
		zap.Float64("total_ms", totalMS),
		zap.Int("citation_count", citationCount),
		zap.Int("context_chunks", contextChunks),
		zap.Int("invalid_citations", invalidCitations),
		zap.Int("duplicate_citations", duplicateCitations),
		zap.String("model", model),
	)
}
