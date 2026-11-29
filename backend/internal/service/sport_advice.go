package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ai_health/internal/dto/request"
	"ai_health/internal/dto/response"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
)

// 运动建议流程版本：风险评估与计划模板分别有独立版本，组合写入 rule_version。
// 任一规则调整都必须升级对应版本，历史建议保存生成时的版本。
const (
	sportPlanRuleVersion   = "sport-plan-v1"
	sportAdviceRuleVersion = SportRiskRuleVersion + "+" + sportPlanRuleVersion
	sportAdviceMaxSymptoms = 10
)

// sportGoalTypeCodes 目标到运动类型的偏好顺序。只用于在已启用字典中挑选，
// 不创建字典、不假设类型一定存在。
var sportGoalTypeCodes = map[string][]string{
	entity.SportGoalLoseWeight:         {"walking", "cycling", "swimming", "running"},
	entity.SportGoalImproveEndurance:   {"cycling", "swimming", "running", "walking"},
	entity.SportGoalGeneralHealth:      {"walking", "yoga", "cycling", "swimming"},
	entity.SportGoalImproveFlexibility: {"yoga", "walking", "swimming", "cycling"},
}

var sportPlanContent = map[string]string{
	"walking":  "以能够正常交谈的速度步行，保持均匀呼吸，避免突然加速。",
	"running":  "采用慢速跑与步行交替的方式，以呼吸不急促为准，不追求速度。",
	"cycling":  "低阻力骑行，保持平稳踏频，注意路面与交通环境。",
	"swimming": "缓慢游泳或水中行走，注意水温、体力与陪同安全。",
	"yoga":     "进行基础拉伸与呼吸练习，不强行拉伸，不追求高难体式。",
}

var sportPlanDefaultPrecautions = []string{
	"运动前热身 5-10 分钟，运动后缓慢放松，不要突然停止。",
	"出现胸痛、胸闷、呼吸困难、头晕或心悸时立即停止运动并及时就医。",
	"根据当天身体感受调整强度，不要为了完成目标而勉强坚持。",
}

// sportAdviceConsentCategories 直接 API 读取个人健康数据前必须向用户展示的数据类别。
// 类别固定，不根据用户实际数据动态拼装，避免在授权前泄露数据存在性。
var sportAdviceConsentCategories = []string{
	"运动配置（目标、经验、每周频率、单次时长）",
	"健康档案（身高、体重）",
	"近 90 天健康记录中的运动风险相关指标",
}

// GenerateRecommendation 生成一次运动建议并保存历史快照。
//
// 流程固定为：校验本次健康数据授权 → 症状白名单 → SportRiskService.Analyze →
// 按风险等级决定是否生成计划 → 保存。未授权时在读取任何个人健康数据之前返回
// consentRequired 说明；这里不重新实现健康数据读取、指标范围或风险判断。
// 无运动配置时无法在不编造配置快照的前提下满足表 NOT NULL 约束，因此只返回
// 内存分析结果（saved=false、id=null），不落库。
func (s *SportService) GenerateRecommendation(ctx context.Context, uid uint64, req request.SportRecommendationCreateReq) (*response.SportRecommendation, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	if s.risk == nil {
		return nil, internalError(errors.New("sport risk service is not configured"))
	}

	// 个人健康数据逐次授权：未取得本次请求授权时，必须在任何配置/档案/记录读取
	// 之前返回说明，不能先生成结果再补授权，也不能复用上一次请求的授权。
	if !req.HealthDataConsent {
		return &response.SportRecommendation{
			Plan:            []response.SportPlanItem{},
			Warnings:        []response.SportRecommendationWarning{},
			SymptomFlags:    []string{},
			ConsentRequired: true,
			DataCategories:  append([]string(nil), sportAdviceConsentCategories...),
			Saved:           false,
			GeneratedAt:     time.Now().UTC(),
		}, nil
	}

	symptoms, err := normalizeAdviceSymptomFlags(req.SymptomFlags)
	if err != nil {
		return nil, err
	}
	analysis, err := s.risk.Analyze(ctx, uid, SportRiskInput{SymptomFlags: symptoms})
	if err != nil {
		return nil, err
	}

	plan, summary, extraWarnings, err := s.buildAdviceContent(ctx, analysis)
	if err != nil {
		return nil, err
	}
	warnings := mapRiskWarnings(analysis.Warnings)
	warnings = append(warnings, extraWarnings...)

	now := time.Now().UTC()
	out := &response.SportRecommendation{
		RiskLevel:            string(analysis.RiskLevel),
		SeekMedicalAttention: analysis.SeekMedicalAttention,
		Summary:              summary,
		Plan:                 plan,
		Warnings:             warnings,
		SymptomFlags:         symptoms,
		HealthSnapshot:       mapHealthSnapshot(analysis.HealthSnapshot),
		RuleVersion:          sportAdviceRuleVersion,
		Saved:                false,
		GeneratedAt:          now,
	}
	cfg := analysis.Config
	if cfg == nil {
		return out, nil
	}

	out.Goal = cfg.Goal
	out.Experience = cfg.Experience
	out.WeeklyTarget = cfg.WeeklyTarget
	out.SessionMinutes = cfg.SessionMinutes
	configID := cfg.ID
	out.ConfigID = &configID

	draft, err := persistSportRecommendationDraft(ctx, s.repo, uid, cfg, analysis, summary, plan, warnings, symptoms, now)
	if err != nil {
		return nil, internalError(err)
	}
	if draft == nil {
		return out, nil
	}
	out.DraftID = &draft.ID
	out.Status = draft.Status
	expires := draft.ExpiresAt
	out.ExpiresAt = &expires
	out.Saved = false
	return out, nil
}

type sportDraftCreator interface {
	CreateRecommendationDraft(context.Context, *entity.SportRecommendationDraft) error
}

func persistSportRecommendationDraft(ctx context.Context, repo sportDraftCreator, uid uint64, cfg *entity.SportUserConfig, analysis *SportAnalysis, summary string, plan []response.SportPlanItem, warnings []response.SportRecommendationWarning, symptoms []string, now time.Time) (*entity.SportRecommendationDraft, error) {
	if analysis.RiskLevel != SportRiskLow || analysis.SeekMedicalAttention {
		return nil, nil
	}
	planJSON, err := json.Marshal(plan)
	if err != nil {
		return nil, err
	}
	warningsJSON, err := json.Marshal(warnings)
	if err != nil {
		return nil, err
	}
	snapshotJSON, err := json.Marshal(analysis.HealthSnapshot)
	if err != nil {
		return nil, err
	}
	var symptomsJSON json.RawMessage
	if symptoms != nil {
		symptomsJSON, err = json.Marshal(symptoms)
		if err != nil {
			return nil, err
		}
	}
	configID := cfg.ID
	draft := &entity.SportRecommendationDraft{
		UserID: uid, ConfigID: &configID, Goal: cfg.Goal, Experience: cfg.Experience,
		WeeklyTarget: cfg.WeeklyTarget, SessionMinutes: cfg.SessionMinutes,
		RiskLevel: riskLevelCode(analysis.RiskLevel), SeekMedicalAttention: analysis.SeekMedicalAttention,
		Summary: summary, Plan: planJSON, Warnings: warningsJSON, SymptomFlags: symptomsJSON,
		HealthSnapshot: snapshotJSON, RuleVersion: sportAdviceRuleVersion,
		Status: entity.SportDraftPending, CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour),
	}
	if err := repo.CreateRecommendationDraft(ctx, draft); err != nil {
		return nil, err
	}
	return draft, nil
}

func (s *SportService) GetRecommendationDraft(ctx context.Context, uid, id uint64) (*response.SportRecommendation, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	d, err := getSportRecommendationDraft(ctx, s.repo, uid, id)
	if err != nil {
		return nil, internalError(err)
	}
	if d == nil {
		return nil, errcode.ErrSportRecommendationNotFound
	}
	return draftResponse(d), nil
}

func (s *SportService) ConfirmRecommendationDraft(ctx context.Context, uid, id uint64) (*response.SportRecommendation, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	if id == 0 {
		return nil, errcode.ErrSportRecommendationNotFound
	}
	rec, err := confirmSportRecommendationDraft(ctx, s.repo, uid, id, time.Now().UTC())
	if err != nil {
		return nil, mapSportDraftMutationError(err)
	}
	if rec == nil || rec.ID == 0 {
		return nil, errcode.ErrInvalidParam.WithMsg("草稿已过期")
	}
	return recommendationDetail(rec)
}

func (s *SportService) DiscardRecommendationDraft(ctx context.Context, uid, id uint64) (*response.SportRecommendation, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	if id == 0 {
		return nil, errcode.ErrSportRecommendationNotFound
	}
	d, err := discardSportRecommendationDraft(ctx, s.repo, uid, id, time.Now().UTC())
	if err != nil {
		return nil, mapSportDraftMutationError(err)
	}
	if d == nil {
		return nil, errcode.ErrSportRecommendationNotFound
	}
	return draftResponse(d), nil
}

type sportDraftLifecycleRepository interface {
	GetRecommendationDraft(context.Context, uint64, uint64) (*entity.SportRecommendationDraft, error)
	ConfirmRecommendationDraft(context.Context, uint64, uint64, time.Time) (*entity.SportRecommendation, error)
	DiscardRecommendationDraft(context.Context, uint64, uint64, time.Time) (*entity.SportRecommendationDraft, error)
}

func getSportRecommendationDraft(ctx context.Context, repo sportDraftLifecycleRepository, uid, id uint64) (*entity.SportRecommendationDraft, error) {
	return repo.GetRecommendationDraft(ctx, uid, id)
}

func confirmSportRecommendationDraft(ctx context.Context, repo sportDraftLifecycleRepository, uid, id uint64, now time.Time) (*entity.SportRecommendation, error) {
	return repo.ConfirmRecommendationDraft(ctx, uid, id, now)
}

func discardSportRecommendationDraft(ctx context.Context, repo sportDraftLifecycleRepository, uid, id uint64, now time.Time) (*entity.SportRecommendationDraft, error) {
	return repo.DiscardRecommendationDraft(ctx, uid, id, now)
}

func mapSportDraftMutationError(err error) error {
	switch {
	case errors.Is(err, repository.ErrSportDraftNotFound):
		return errcode.ErrSportRecommendationNotFound
	case errors.Is(err, repository.ErrSportDraftNotActionable):
		return errcode.ErrInvalidParam.WithMsg("草稿已过期或当前状态不可执行此操作")
	default:
		return internalError(err)
	}
}

func draftResponse(d *entity.SportRecommendationDraft) *response.SportRecommendation {
	var plan []response.SportPlanItem
	_ = json.Unmarshal(d.Plan, &plan)
	var warnings []response.SportRecommendationWarning
	_ = json.Unmarshal(d.Warnings, &warnings)
	var symptoms []string
	_ = json.Unmarshal(d.SymptomFlags, &symptoms)
	var snap *response.SportRecommendationSnapshot
	if len(d.HealthSnapshot) > 0 {
		snap = &response.SportRecommendationSnapshot{}
		_ = json.Unmarshal(d.HealthSnapshot, snap)
	}
	expires := d.ExpiresAt
	return &response.SportRecommendation{DraftID: &d.ID, Status: d.Status, ExpiresAt: &expires, ConfigID: d.ConfigID, Goal: d.Goal, Experience: d.Experience, WeeklyTarget: d.WeeklyTarget, SessionMinutes: d.SessionMinutes, RiskLevel: string(riskLevelFromCode(d.RiskLevel)), SeekMedicalAttention: d.SeekMedicalAttention, Summary: d.Summary, Plan: plan, Warnings: warnings, SymptomFlags: symptoms, HealthSnapshot: snap, RuleVersion: d.RuleVersion, GeneratedAt: d.CreatedAt}
}

// ListRecommendations 当前用户的历史摘要，分页与排序固定，不返回计划与健康快照。
func (s *SportService) ListRecommendations(ctx context.Context, uid uint64, q request.SportRecommendationQuery) ([]response.SportRecommendationSummary, int64, error) {
	if uid == 0 {
		return nil, 0, errcode.ErrUnauthorized
	}
	q.Normalize()
	list, total, err := s.repo.ListRecommendations(ctx, uid, q.Offset(), q.PageSize)
	if err != nil {
		return nil, 0, internalError(err)
	}
	out := make([]response.SportRecommendationSummary, 0, len(list))
	for i := range list {
		rec := &list[i]
		out = append(out, response.SportRecommendationSummary{
			ID:                   rec.ID,
			ConfigID:             rec.ConfigID,
			Goal:                 rec.Goal,
			Experience:           rec.Experience,
			WeeklyTarget:         rec.WeeklyTarget,
			SessionMinutes:       rec.SessionMinutes,
			RiskLevel:            string(riskLevelFromCode(rec.RiskLevel)),
			SeekMedicalAttention: rec.SeekMedicalAttention,
			Summary:              rec.Summary,
			RuleVersion:          rec.RuleVersion,
			GeneratedAt:          rec.GeneratedAt,
		})
	}
	return out, total, nil
}

// GetRecommendation 读取当前用户的一条建议详情；不存在或不属于当前用户统一 50002。
func (s *SportService) GetRecommendation(ctx context.Context, uid, id uint64) (*response.SportRecommendation, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	if id == 0 {
		return nil, errcode.ErrSportRecommendationNotFound
	}
	rec, err := s.repo.GetRecommendation(ctx, uid, id)
	if err != nil {
		return nil, internalError(err)
	}
	if rec == nil {
		return nil, errcode.ErrSportRecommendationNotFound
	}
	return recommendationDetail(rec)
}

// buildAdviceContent 根据风险等级决定计划与文案：high/unknown/medium 一律空计划。
func (s *SportService) buildAdviceContent(ctx context.Context, analysis *SportAnalysis) ([]response.SportPlanItem, string, []response.SportRecommendationWarning, error) {
	emptyPlan := []response.SportPlanItem{}
	switch analysis.RiskLevel {
	case SportRiskHigh:
		return emptyPlan,
			"你报告了需要立即关注的身体症状，本次不生成运动计划。请停止运动并及时寻求医疗帮助；本系统不提供诊断。",
			nil, nil
	case SportRiskMedium:
		return emptyPlan,
			"当前分析存在需要谨慎处理的风险提示，本次不生成普通运动计划，建议先咨询专业人员。",
			[]response.SportRecommendationWarning{{
				Code:    "risk_medium",
				Level:   "attention",
				Message: "当前风险等级为 medium，只提供安全提示，不提供普通运动安排。",
			}}, nil
	case SportRiskUnknown:
		return emptyPlan,
			"当前健康数据或运动配置不足，无法生成个性化运动计划。请先完善运动配置和近期健康记录后再评估。",
			nil, nil
	case SportRiskLow:
		cfg := analysis.Config
		if cfg == nil {
			return emptyPlan,
				"当前健康数据或运动配置不足，无法生成个性化运动计划。请先完善运动配置和近期健康记录后再评估。",
				nil, nil
		}
		types, err := s.ListTypes(ctx)
		if err != nil {
			return nil, "", nil, err
		}
		if len(types) == 0 {
			return nil, "", nil, errcode.ErrSportTemplateUnavailable
		}
		plan := buildSportPlan(cfg, types)
		warnings := dataQualityWarnings(analysis.DataQuality)
		warnings = append(warnings, response.SportRecommendationWarning{
			Code:    "plan_general_advice",
			Level:   "info",
			Message: "本建议为一般健康管理建议，不代表已确认你适合运动，也不构成医学诊断。",
		})
		item := plan[0]
		summary := fmt.Sprintf(
			"已根据你的运动目标和当前健康数据生成基础运动建议：每周 %d 天，每次约 %d 分钟，以%s为主。该建议为一般健康管理建议，不构成医学诊断。",
			item.WeeklyFrequency, item.DurationMinutes, item.TypeName,
		)
		return plan, summary, warnings, nil
	default:
		return nil, "", nil, internalError(errors.New("unknown sport risk level"))
	}
}

// buildSportPlan 只生成一条可解释的基础计划，避免堆叠重复内容。
// 时长不超过用户设置的单次时长，频率不超过每周目标；强度最高只到中等。
func buildSportPlan(cfg *entity.SportUserConfig, types []entity.SportType) []response.SportPlanItem {
	chosen := selectSportType(cfg, types)
	duration := cfg.SessionMinutes
	switch cfg.Experience {
	case entity.SportExperienceNone:
		if duration > 20 {
			duration = 20
		}
	case entity.SportExperienceBeginner:
		if duration > 30 {
			duration = 30
		}
	}
	frequency := cfg.WeeklyTarget
	switch cfg.Experience {
	case entity.SportExperienceNone:
		if frequency > 3 {
			frequency = 3
		}
	case entity.SportExperienceBeginner:
		if frequency > 4 {
			frequency = 4
		}
	}

	intensity := "低强度（以不感到明显吃力为准）"
	switch cfg.Experience {
	case entity.SportExperienceBeginner:
		intensity = "低强度"
	case entity.SportExperienceIntermediate:
		intensity = "中等强度（避免憋气和骤然加速）"
	case entity.SportExperienceAdvanced:
		intensity = "中等强度（不进行极限训练）"
	}

	content, ok := sportPlanContent[chosen.TypeCode]
	if !ok {
		content = "选择低冲击、节奏平稳的运动方式，量力而行，避免突然增加强度。"
	}
	precautions := append([]string{}, sportPlanDefaultPrecautions...)
	if cfg.Limitations != nil && strings.TrimSpace(*cfg.Limitations) != "" {
		precautions = append(precautions,
			"已记录的运动限制："+strings.TrimSpace(*cfg.Limitations),
			"如运动限制涉及伤病或运动中持续不适，请先咨询专业人员。",
		)
	}

	return []response.SportPlanItem{{
		TypeID:          chosen.ID,
		TypeCode:        chosen.TypeCode,
		TypeName:        chosen.TypeName,
		Content:         content,
		DurationMinutes: duration,
		WeeklyFrequency: frequency,
		Intensity:       intensity,
		Precautions:     precautions,
	}}
}

// selectSportType 先按用户偏好顺序，再按目标推荐顺序，最后退回第一个启用类型。
func selectSportType(cfg *entity.SportUserConfig, types []entity.SportType) entity.SportType {
	if len(types) == 0 {
		return entity.SportType{}
	}
	byID := make(map[uint64]entity.SportType, len(types))
	for _, t := range types {
		byID[t.ID] = t
	}
	for _, id := range cfg.PreferredTypeIDs {
		if t, ok := byID[id]; ok {
			return t
		}
	}
	for _, code := range sportGoalTypeCodes[cfg.Goal] {
		for _, t := range types {
			if t.TypeCode == code {
				return t
			}
		}
	}
	return types[0]
}

// normalizeAdviceSymptomFlags 校验症状白名单并归一化。
// nil 保持 nil（未填写）；显式空数组保持非 nil（明确表示没有相关症状）。
func normalizeAdviceSymptomFlags(raw *[]string) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	if len(*raw) > sportAdviceMaxSymptoms {
		return nil, errcode.ErrInvalidParam.WithMsg("症状标记最多 10 个")
	}
	out := make([]string, 0, len(*raw))
	seen := make(map[string]struct{}, len(*raw))
	for _, item := range *raw {
		flag := strings.ToLower(strings.TrimSpace(item))
		if flag == "" {
			return nil, errcode.ErrInvalidParam.WithMsg("症状标记不能为空")
		}
		if alias, ok := sportSymptomAliases[flag]; ok {
			flag = alias
		}
		if _, ok := sportHighRiskSymptoms[flag]; !ok {
			return nil, errcode.ErrInvalidParam.WithMsg("存在不支持的症状标记")
		}
		if _, ok := seen[flag]; ok {
			continue
		}
		seen[flag] = struct{}{}
		out = append(out, flag)
	}
	return out, nil
}

func mapRiskWarnings(in []SportRiskWarning) []response.SportRecommendationWarning {
	out := make([]response.SportRecommendationWarning, 0, len(in))
	for _, w := range in {
		out = append(out, response.SportRecommendationWarning{Code: w.Code, Level: w.Level, Message: w.Message})
	}
	return out
}

// dataQualityWarnings 把低风险下仍存在的数据质量问题显式带给用户。
func dataQualityWarnings(q SportDataQuality) []response.SportRecommendationWarning {
	out := make([]response.SportRecommendationWarning, 0, len(q.Issues))
	for _, issue := range q.Issues {
		out = append(out, response.SportRecommendationWarning{
			Code:    issue.Code,
			Level:   "attention",
			Message: issue.Message,
		})
	}
	return out
}

func mapHealthSnapshot(s SportHealthSnapshot) *response.SportRecommendationSnapshot {
	if len(s.Metrics) == 0 && s.BMI == nil {
		return nil
	}
	metrics := make(map[string]response.SportRecommendationMetric, len(s.Metrics))
	for key, m := range s.Metrics {
		metrics[key] = response.SportRecommendationMetric{
			Metric:     m.Metric,
			Name:       m.Name,
			Value:      m.Value,
			Unit:       m.Unit,
			MeasuredAt: m.MeasuredAt,
			Source:     m.Source,
		}
	}
	return &response.SportRecommendationSnapshot{
		Metrics:   metrics,
		BMI:       s.BMI,
		BMISource: s.BMISource,
	}
}

// recommendationDetail 把数据库快照还原成完整响应。解析失败按内部错误处理，
// 不把原始 JSON 或数据库信息返回给客户端。
func recommendationDetail(rec *entity.SportRecommendation) (*response.SportRecommendation, error) {
	id := rec.ID
	plan := make([]response.SportPlanItem, 0)
	if len(rec.Plan) > 0 {
		if err := json.Unmarshal(rec.Plan, &plan); err != nil {
			return nil, internalError(err)
		}
	}
	warnings := make([]response.SportRecommendationWarning, 0)
	if len(rec.Warnings) > 0 {
		if err := json.Unmarshal(rec.Warnings, &warnings); err != nil {
			return nil, internalError(err)
		}
	}
	var symptoms []string
	if len(rec.SymptomFlags) > 0 {
		if err := json.Unmarshal(rec.SymptomFlags, &symptoms); err != nil {
			return nil, internalError(err)
		}
	}
	var snapshot *response.SportRecommendationSnapshot
	if len(rec.HealthSnapshot) > 0 {
		snapshot = &response.SportRecommendationSnapshot{}
		if err := json.Unmarshal(rec.HealthSnapshot, snapshot); err != nil {
			return nil, internalError(err)
		}
	}
	return &response.SportRecommendation{
		ID:                   &id,
		ConfigID:             rec.ConfigID,
		Goal:                 rec.Goal,
		Experience:           rec.Experience,
		WeeklyTarget:         rec.WeeklyTarget,
		SessionMinutes:       rec.SessionMinutes,
		RiskLevel:            string(riskLevelFromCode(rec.RiskLevel)),
		SeekMedicalAttention: rec.SeekMedicalAttention,
		Summary:              rec.Summary,
		Plan:                 plan,
		Warnings:             warnings,
		SymptomFlags:         symptoms,
		HealthSnapshot:       snapshot,
		RuleVersion:          rec.RuleVersion,
		Saved:                true,
		GeneratedAt:          rec.GeneratedAt,
		CreatedAt:            rec.CreatedAt,
	}, nil
}

// riskLevelCode 写入数据库 tinyint：0 unknown / 1 low / 2 medium / 3 high。
func riskLevelCode(level SportRiskLevel) uint8 {
	switch level {
	case SportRiskLow:
		return 1
	case SportRiskMedium:
		return 2
	case SportRiskHigh:
		return 3
	default:
		return 0
	}
}

func riskLevelFromCode(code uint8) SportRiskLevel {
	switch code {
	case 1:
		return SportRiskLow
	case 2:
		return SportRiskMedium
	case 3:
		return SportRiskHigh
	default:
		return SportRiskUnknown
	}
}
