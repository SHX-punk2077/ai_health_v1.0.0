package service

import (
	"context"
	"strconv"
	"strings"

	"ai_health/internal/dto/request"
	"ai_health/internal/dto/response"
	"ai_health/internal/pkg/errcode"
)

type AgentIntent string

const (
	AgentIntentKnowledgeQA         AgentIntent = "KNOWLEDGE_QA"
	AgentIntentPersonalHealth      AgentIntent = "PERSONAL_HEALTH"
	AgentIntentSportRecommendation AgentIntent = "SPORT_RECOMMENDATION"
	AgentIntentClarify             AgentIntent = "CLARIFY"
)

type agentAI interface {
	Chat(context.Context, uint64, *request.ChatReq) (*response.ChatAnswer, error)
	ChatWithContext(context.Context, uint64, *request.ChatReq, string) (*response.ChatAnswer, error)
	ChatWithSensitiveContext(context.Context, uint64, *request.ChatReq, string) (*response.ChatAnswer, error)
}

type agentHealthContext interface {
	Categories(string) []string
	Build(context.Context, uint64, string) (*healthContext, error)
}

type agentSport interface {
	GenerateRecommendation(context.Context, uint64, request.SportRecommendationCreateReq) (*response.SportRecommendation, error)
}

type AIAgentService struct {
	ai          agentAI
	health      agentHealthContext
	sport       agentSport
	onlineQuota OnlineQuota
}

func NewAIAgentService(ai *AIService, health *HealthService, sport *SportService) *AIAgentService {
	return &AIAgentService{ai: ai, health: newHealthContextBuilder(health), sport: sport}
}

// SetOnlineQuota 装配在线额度预检查；实际原子预占仍由 AIService 在调用模型前执行。
func (s *AIAgentService) SetOnlineQuota(q OnlineQuota) { s.onlineQuota = q }

// 授权维度标识：与前端 consentMissing 字段一一对应。
const (
	consentHealthData = "healthData"
	consentThirdParty = "thirdParty"
)

// missingAgentConsents 返回本次请求仍缺失的授权维度。
// nil 请求按两项均缺失处理（fail-closed），不因字段缺省而放行。
func missingAgentConsents(req *request.AgentChatReq) []string {
	missing := make([]string, 0, 2)
	if req == nil || !req.HealthDataConsent {
		missing = append(missing, consentHealthData)
	}
	if req == nil || !req.HealthThirdPartyConsent {
		missing = append(missing, consentThirdParty)
	}
	return missing
}

func classifyAgentIntent(question string) AgentIntent {
	q := strings.ToLower(strings.TrimSpace(question))
	if q == "" {
		return AgentIntentClarify
	}
	sportTerm := containsAny(q, "运动计划", "运动建议", "锻炼计划", "健身计划", "训练计划", "运动目标", "帮我运动", "制定运动", "生成运动", "推荐运动")
	if sportTerm {
		return AgentIntentSportRecommendation
	}
	if containsAny(q, "帮我看看", "帮我处理", "帮我安排", "帮我规划", "给我建议", "帮帮我", "怎么办", "帮忙") {
		return AgentIntentClarify
	}
	personalCue := containsAny(q, "我的", "我最近", "我目前", "根据我", "结合我", "对我来说", "我个人")
	healthCue := containsAny(q, "档案", "记录", "病史", "过敏史", "检查结果", "化验", "身体情况", "健康数据", "血压", "收缩压", "舒张压", "血糖", "体重", "身高", "心率", "脉搏", "睡眠", "bmi", "blood pressure", "glucose", "weight", "sleep")
	if personalCue && healthCue {
		return AgentIntentPersonalHealth
	}
	return AgentIntentKnowledgeQA
}

func containsAny(value string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(value, strings.ToLower(term)) {
			return true
		}
	}
	return false
}

func (s *AIAgentService) Chat(ctx context.Context, uid uint64, req *request.AgentChatReq) (*response.AgentChatAnswer, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	if req == nil || strings.TrimSpace(req.Message) == "" {
		return nil, errcode.ErrInvalidParam.WithMsg("message 不能为空")
	}
	// 在线额度预检查：在读取个人健康数据/生成运动草案之前拒绝，避免额度已满时产生额外读取；
	// 真正的并发最终闸门仍是 AIService 的原子预占。
	if s.onlineQuota != nil {
		if _, remaining, qerr := s.onlineQuota.Status(ctx, uid); qerr != nil {
			return nil, qerr
		} else if remaining <= 0 {
			return nil, errcode.ErrAIOnlineQuotaExhausted
		}
	}
	intent := classifyAgentIntent(req.Message)
	out := &response.AgentChatAnswer{Intent: string(intent)}
	if intent == AgentIntentClarify {
		out.NeedsClarification = true
		out.Clarification = "请补充你想了解的健康问题。"
		return out, nil
	}
	chatReq, err := agentChatRequest(req)
	if err != nil {
		return nil, err
	}
	if intent == AgentIntentKnowledgeQA {
		if s.ai == nil {
			return nil, errcode.ErrAINotConfigured.WithDetail("AI 服务未初始化")
		}
		answer, err := s.ai.Chat(ctx, uid, chatReq)
		if err != nil {
			return nil, err
		}
		out.Answer = answer
		return out, nil
	}

	if intent == AgentIntentPersonalHealth {
		if s.health == nil {
			return nil, errcode.ErrAINotConfigured.WithDetail("健康上下文服务未初始化")
		}
		categories := s.health.Categories(req.Message)
		if len(categories) == 0 {
			out.NeedsClarification = true
			out.Clarification = "请明确要参考的指标，例如血压、血糖、体重、心率或睡眠时长。病史和过敏史暂不纳入个人咨询。"
			return out, nil
		}
		out.DataCategories = categories
		// 双重授权：读取授权与第三方处理授权必须同时为 true，否则既不读取也不发送。
		if missing := missingAgentConsents(req); len(missing) > 0 {
			out.ConsentRequired = true
			out.ConsentMissing = missing
			return out, nil
		}
		ctxData, err := s.health.Build(ctx, uid, req.Message)
		if err != nil {
			return nil, err
		}
		if len(ctxData.Metrics) == 0 {
			out.DataInsufficient = true
			out.Clarification = "最近 90 天内没有找到所选指标的有效记录，无法进行个人数据分析。"
			return out, nil
		}
		if s.ai == nil {
			return nil, errcode.ErrAINotConfigured.WithDetail("AI 服务未初始化")
		}
		out.DataCategoriesUsed = healthContextUsedCategories(ctxData)
		answer, err := s.ai.ChatWithSensitiveContext(ctx, uid, chatReq, ctxData.Text)
		if err != nil {
			return nil, err
		}
		out.Answer = answer
		return out, nil
	}

	if s.sport == nil {
		return nil, errcode.ErrAINotConfigured.WithDetail("运动建议服务未初始化")
	}
	out.DataCategories = []string{"运动目标和经验配置", "身高、体重、血糖、血压、心率、睡眠时长档案与近 90 天记录", "你在本次表单中明确选择的症状"}
	if !req.HealthDataConsent {
		out.ConsentRequired = true
		out.ConsentMissing = []string{consentHealthData}
		return out, nil
	}
	var symptoms *[]string
	if req.SymptomFlags != nil {
		symptoms = &req.SymptomFlags
	}
	// Agent 在上方已经取得本次请求的健康数据授权，这里显式传递，避免直接 API 的
	// 逐次授权检查把 Agent 已授权请求误判为未授权。
	draft, err := s.sport.GenerateRecommendation(ctx, uid, request.SportRecommendationCreateReq{SymptomFlags: symptoms, HealthDataConsent: true})
	if err != nil {
		return nil, err
	}
	out.DataCategoriesUsed = sportUsedCategories(draft, req.SymptomFlags != nil)
	out.SportDraft = draft
	if draft.SeekMedicalAttention || draft.RiskLevel != "low" || len(draft.Plan) == 0 {
		return out, nil
	}
	if s.ai == nil {
		return out, errcode.ErrAINotConfigured.WithDetail("AI 服务未初始化")
	}
	additionalContext := formatSportDraftContext(draft)
	answer, err := s.ai.ChatWithSensitiveContext(ctx, uid, chatReq, additionalContext)
	if err != nil {
		return out, err
	}
	out.Answer = answer
	return out, nil
}

func agentChatRequest(req *request.AgentChatReq) (*request.ChatReq, error) {
	out := &request.ChatReq{Message: req.Message}
	if strings.TrimSpace(req.ConversationID) == "" {
		return out, nil
	}
	id, err := strconv.ParseUint(req.ConversationID, 10, 64)
	if err != nil || id == 0 {
		return nil, errcode.ErrInvalidParam.WithMsg("conversationId 不合法")
	}
	out.ConversationID = &id
	return out, nil
}

func formatSportDraftContext(draft *response.SportRecommendation) string {
	if draft == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("本次运动建议业务草案（由现有运动服务生成，用户确认前不是正式建议）：\n")
	b.WriteString(strings.TrimSpace(draft.Summary))
	b.WriteByte('\n')
	for _, item := range draft.Plan {
		b.WriteString("- ")
		b.WriteString(strings.TrimSpace(item.TypeName))
		b.WriteString(": ")
		b.WriteString(strings.TrimSpace(item.Content))
		b.WriteByte('\n')
	}
	return b.String()
}

func sportUsedCategories(draft *response.SportRecommendation, symptomsProvided bool) []string {
	used := []string{}
	if draft != nil {
		used = append(used, "运动目标和经验配置")
		if draft.HealthSnapshot != nil {
			labels := map[string]string{
				"heightCm": "身高", "weightKg": "体重", "bloodSugarMmol": "血糖",
				"systolicPressure": "收缩压", "diastolicPressure": "舒张压",
				"heartRate": "心率", "sleepDurationHours": "睡眠时长",
			}
			seen := map[string]bool{}
			for metric := range draft.HealthSnapshot.Metrics {
				name := labels[metric]
				if name != "" && !seen[name] {
					used = append(used, name)
					seen[name] = true
				}
			}
		}
		if symptomsProvided {
			used = append(used, "用户明确选择的症状")
		}
	}
	return used
}
func healthContextUsedCategories(ctxData *healthContext) []string {
	if ctxData == nil {
		return nil
	}
	labels := map[string]string{
		"heightCm": "身高", "weightKg": "体重", "bloodSugarMmol": "血糖",
		"systolicPressure": "血压（收缩压）", "diastolicPressure": "血压（舒张压）",
		"heartRate": "心率", "sleepDurationHours": "睡眠时长",
	}
	used := make([]string, 0, len(ctxData.Metrics))
	for _, metric := range ctxData.Metrics {
		if label := labels[metric.Metric]; label != "" {
			used = append(used, label)
		}
	}
	return used
}
