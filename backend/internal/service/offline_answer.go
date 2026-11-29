package service

import (
	"context"
	"net/http"
	"strings"
	"time"

	"ai_health/internal/ai/prompt"
	"ai_health/internal/dto/request"
	"ai_health/internal/dto/response"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
)

// 问安离线问答：只使用本地 RAG + 规则/模板组织答案，不调用任何 LLM/外部 API。
// 该路径不经过 GuardedClient，也不消耗在线额度或全局预算。

type offlineTopic string

const (
	offlineTopicHypertension offlineTopic = "hypertension"
	offlineTopicGlucose      offlineTopic = "glucose"
	offlineTopicLipid        offlineTopic = "lipid"
	offlineTopicExercise     offlineTopic = "exercise"
	offlineTopicGeneral      offlineTopic = "general"
)

// OfflineChat 是问安默认的公共健康知识问答入口。
func (s *AIService) OfflineChat(ctx context.Context, uid uint64, req *request.ChatReq) (*response.ChatAnswer, error) {
	started := time.Now()
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	if req == nil {
		return nil, errcode.ErrInvalidParam.WithHTTPStatus(http.StatusBadRequest).WithDetail("请求不能为空")
	}
	if s.cfg == nil || s.chatRepo == nil {
		return nil, errcode.ErrAINotConfigured.WithDetail("问安离线服务未初始化")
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
	if s.retriever == nil || s.chatKnowledge == nil {
		return nil, errcode.ErrAINotConfigured.WithDetail("问安离线检索服务未就绪")
	}

	assessment := assessSafety(question)
	intent := classifyAgentIntent(question)
	// CLARIFY 仅是通用澄清词（如“怎么办”），离线仍可尝试公共知识模板；
	// 个人健康/运动建议必须切换在线，且不读取任何个人数据。
	needsOnline := intent == AgentIntentPersonalHealth || intent == AgentIntentSportRecommendation
	conversationQuestion := question
	if needsOnline {
		conversationQuestion = "个人健康或运动咨询（离线模式未处理）"
	}
	conv, autoCreate, err := s.resolveConversation(ctx, uid, req.ConversationID, conversationQuestion)
	if err != nil {
		return nil, err
	}

	if needsOnline {
		text := offlineOnlineRequiredAnswer
		if notice := safetyNotice(assessment, false); notice != nil {
			text = notice.Notice + "\n\n" + text
		}
		userMsg := &entity.AIMessage{MessageRole: entity.RoleUser, Content: conversationQuestion}
		assistant := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: text, AnswerSource: stringPtr(answerSourceOffline)}
		if err := s.saveTurn(ctx, conv, userMsg, assistant, autoCreate); err != nil {
			return nil, err
		}
		s.maybeRenameConversation(ctx, *conv, userMsg.SequenceNo, conversationQuestion)
		return &response.ChatAnswer{
			ConversationID:       conv.ID,
			UserMessageID:        userMsg.ID,
			AssistantMessageID:   assistant.ID,
			Answer:               text,
			Citations:            []response.Citation{},
			Retrieval:            response.RetrievalMeta{Strategy: "offline_template"},
			Model:                "",
			Usage:                nil,
			InsufficientEvidence: true,
			EvidenceStatus:       "none",
			Mode:                 "online_required",
			Source:               answerSourceOffline,
			DurationMS:           int64(time.Since(started).Microseconds()) / 1000,
		}, nil
	}

	retrievalStarted := time.Now()
	retrieval, err := s.retriever.Retrieve(ctx, question, s.cfg.AI.RetrievalTopK)
	retrievalMS := float64(time.Since(retrievalStarted).Microseconds()) / 1000
	if err != nil {
		logChat(uid, conv.ID, "failed", "offline_retrieval_error", retrievalMS, 0, 0, 0, 0, 0, 0, "")
		return nil, mapRetrievalError(err)
	}
	meta := retrievalMeta(retrieval, 0, s.rerankUsed(retrieval))
	meta.Strategy = "offline_template"
	userMsg := &entity.AIMessage{MessageRole: entity.RoleUser, Content: question}
	if retrieval == nil || len(retrieval.Items) == 0 {
		return s.offlineFinishNoEvidence(ctx, uid, conv, autoCreate, userMsg, assessment, meta, retrievalMS, started)
	}
	built, _, err := s.buildContext(ctx, retrieval)
	if err != nil {
		return nil, err
	}
	meta.ContextChunks = len(built.Chunks)
	if len(built.Chunks) == 0 {
		return s.offlineFinishNoEvidence(ctx, uid, conv, autoCreate, userMsg, assessment, meta, retrievalMS, started)
	}

	answerText, citations := s.composeOfflineAnswer(question, built.Chunks, assessment)
	assistant := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: answerText, AnswerSource: stringPtr(answerSourceOffline)}
	if err := s.saveTurn(ctx, conv, userMsg, assistant, autoCreate); err != nil {
		return nil, err
	}
	s.maybeRenameConversation(ctx, *conv, userMsg.SequenceNo, question)
	total := float64(time.Since(started).Microseconds()) / 1000
	evidenceStatus := "no_citation"
	if len(citations) > 0 {
		evidenceStatus = "cited"
	}
	logChat(uid, conv.ID, "ok", "offline_template", retrievalMS, 0, total, len(citations), len(built.Chunks), 0, 0, "")
	return &response.ChatAnswer{
		ConversationID:       conv.ID,
		UserMessageID:        userMsg.ID,
		AssistantMessageID:   assistant.ID,
		Answer:               answerText,
		Citations:            citations,
		Retrieval:            meta,
		Model:                "",
		Usage:                nil,
		InsufficientEvidence: len(citations) == 0,
		EvidenceStatus:       evidenceStatus,
		Mode:                 "offline",
		Source:               answerSourceOffline,
		DurationMS:           int64(total),
	}, nil
}

func (s *AIService) offlineFinishNoEvidence(ctx context.Context, uid uint64, conv *entity.AIConversation, autoCreate bool, userMsg *entity.AIMessage, assessment safetyAssessment, meta response.RetrievalMeta, retrievalMS float64, started time.Time) (*response.ChatAnswer, error) {
	text := offlineNoEvidenceAnswer
	if notice := safetyNotice(assessment, false); notice != nil {
		text = notice.Notice + "\n\n" + text
	}
	assistant := &entity.AIMessage{MessageRole: entity.RoleAssistant, Content: text, AnswerSource: stringPtr(answerSourceOffline)}
	if err := s.saveTurn(ctx, conv, userMsg, assistant, autoCreate); err != nil {
		return nil, err
	}
	s.maybeRenameConversation(ctx, *conv, userMsg.SequenceNo, userMsg.Content)
	total := float64(time.Since(started).Microseconds()) / 1000
	logChat(uid, conv.ID, "ok", "offline_no_evidence", retrievalMS, 0, total, 0, 0, 0, 0, "")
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
		Source:               answerSourceOffline,
		DurationMS:           int64(total),
	}, nil
}

// composeOfflineAnswer 用主题模板组织检索证据，不生成超出原文的医学结论。
func (s *AIService) composeOfflineAnswer(question string, chunks []prompt.Chunk, assessment safetyAssessment) (string, []response.Citation) {
	topic := offlineTopicOf(question)
	excerpts := make([]string, 0, 3)
	seen := map[string]struct{}{}
	for _, ch := range chunks {
		text := offlineExcerpt(topic, ch.Content, 180)
		if text == "" {
			continue
		}
		if _, ok := seen[text]; ok {
			continue
		}
		seen[text] = struct{}{}
		excerpts = append(excerpts, text)
		if len(excerpts) == 3 {
			break
		}
	}
	if len(excerpts) == 0 && topic == offlineTopicExercise {
		// 运动强度文档存在口径冲突：不给具体百分比，只给不依赖冲突数值的安全原则。
		excerpts = append(excerpts, "运动应循序渐进，运动前后做好热身和放松；血压未得到控制或出现明显不适时应暂缓运动并就医。")
	}

	var b strings.Builder
	b.WriteString(offlineIntro(topic))
	if len(excerpts) > 0 {
		b.WriteString("\n")
		for _, item := range excerpts {
			b.WriteString("- ")
			b.WriteString(item)
			b.WriteString("\n")
		}
	}
	if topic == offlineTopicExercise {
		b.WriteString("\n提示：不同资料对运动强度区间（如最大心率百分比）的口径存在差异，本回答不给出确定数值；具体运动强度请以医生或官方指南为准。\n")
	}
	b.WriteString("\n以上内容来自本地健康知识库（离线），仅供健康科普参考，不能替代医生诊断；如有急性不适请及时就医。")
	text := strings.TrimSpace(b.String())
	if notice := safetyNotice(assessment, false); notice != nil {
		text = notice.Notice + "\n\n" + text
	}
	return text, offlineCitations(topic, chunks)
}

func offlineIntro(topic offlineTopic) string {
	switch topic {
	case offlineTopicHypertension:
		return "关于血压管理与生活方式，本地健康知识库提供以下要点："
	case offlineTopicGlucose:
		return "关于血糖指标与日常管理，本地健康知识库提供以下要点："
	case offlineTopicLipid:
		return "关于血脂与心血管健康，本地健康知识库提供以下要点："
	case offlineTopicExercise:
		return "关于运动与心率，本地健康知识库强调以下安全原则："
	default:
		return "本地健康知识库中与您问题相关的要点如下："
	}
}

func offlineTopicOf(question string) offlineTopic {
	q := strings.ToLower(question)
	switch {
	case containsAny(q, "运动", "锻炼", "健身", "心率", "强度", "训练"):
		return offlineTopicExercise
	case containsAny(q, "血压", "高血压", "盐", "钠", "dash"):
		return offlineTopicHypertension
	case containsAny(q, "血糖", "糖化", "糖尿病", "低血糖", "餐后"):
		return offlineTopicGlucose
	case containsAny(q, "血脂", "胆固醇", "甘油三酯", "脂蛋白", "ldl", "hdl"):
		return offlineTopicLipid
	default:
		return offlineTopicGeneral
	}
}

// offlineExcerpt 取原始片段的前 1-2 句；运动主题过滤百分比/最大心率数值，
// 避免把已知冲突的强度数字当成确定性建议。
func offlineExcerpt(topic offlineTopic, content string, limit int) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	parts := strings.FieldsFunc(content, func(r rune) bool {
		return r == '。' || r == '！' || r == '？' || r == '!' || r == '?'
	})
	kept := make([]string, 0, 2)
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if topic == offlineTopicExercise && offlineNumericIntensity(part) {
			continue
		}
		kept = append(kept, part)
		if len(kept) == 2 {
			break
		}
	}
	if len(kept) == 0 {
		return ""
	}
	text := strings.Join(kept, "。")
	if !strings.HasSuffix(text, "。") {
		text += "。"
	}
	return prompt.Truncate(text, limit)
}

func offlineNumericIntensity(s string) bool {
	if strings.ContainsAny(s, "%％") {
		return true
	}
	if strings.Contains(s, "最大心率") && strings.IndexFunc(s, func(r rune) bool { return r >= '0' && r <= '9' }) >= 0 {
		return true
	}
	return false
}

func offlineCitations(topic offlineTopic, chunks []prompt.Chunk) []response.Citation {
	out := make([]response.Citation, 0, maxCitations)
	for _, ch := range chunks {
		if len(out) == maxCitations {
			break
		}
		snippet := prompt.Truncate(strings.TrimSpace(ch.Content), citationSnippetChars)
		if topic == offlineTopicExercise {
			snippet = offlineExcerpt(topic, ch.Content, citationSnippetChars)
		}
		out = append(out, response.Citation{
			ChunkID:       ch.ChunkID,
			DocumentID:    ch.DocumentID,
			DocumentKey:   ch.DocumentKey,
			ChunkIndex:    ch.ChunkIndex,
			DocumentTitle: ch.Title,
			SourceName:    ch.SourceName,
			SourceURL:     ch.SourceURL,
			Snippet:       snippet,
			Reason:        "本地知识库检索命中",
		})
	}
	return out
}
