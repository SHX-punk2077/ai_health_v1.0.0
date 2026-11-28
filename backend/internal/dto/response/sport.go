package response

import (
	"time"

	"ai_health/internal/model/entity"
)

// SportInfo 运动建议（内嵌类型信息）。
type SportInfo struct {
	entity.SportInfo
}

// DiseaseDetail 疾病运动禁忌。
type DiseaseDetail struct {
	entity.SportDiseaseDetail
}

// SportConfig 当前用户运动配置。不返回关联实体。
type SportConfig struct {
	ID               uint64    `json:"id,string"`
	UserID           uint64    `json:"userId,string"`
	Goal             string    `json:"goal"`
	Experience       string    `json:"experience"`
	WeeklyTarget     uint8     `json:"weeklyTarget"`
	SessionMinutes   uint16    `json:"sessionMinutes"`
	PreferredTypeIDs []uint64  `json:"preferredTypeIds"`
	Limitations      *string   `json:"limitations"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// SportPlanItem 运动计划中的一项，字段固定、可解释，不含医学诊断。
type SportPlanItem struct {
	TypeID          uint64   `json:"typeId,string"`
	TypeCode        string   `json:"typeCode"`
	TypeName        string   `json:"typeName"`
	Content         string   `json:"content"`
	DurationMinutes uint16   `json:"durationMinutes"`
	WeeklyFrequency uint8    `json:"weeklyFrequency"`
	Intensity       string   `json:"intensity"`
	Precautions     []string `json:"precautions"`
}

// SportRecommendationWarning 面向用户的安全/数据质量提示，不是诊断结论。
type SportRecommendationWarning struct {
	Code    string `json:"code"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// SportRecommendationMetric 本次建议实际使用的一个健康指标。
type SportRecommendationMetric struct {
	Metric     string    `json:"metric"`
	Name       string    `json:"name"`
	Value      string    `json:"value"`
	Unit       string    `json:"unit"`
	MeasuredAt time.Time `json:"measuredAt"`
	Source     string    `json:"source"`
}

// SportRecommendationSnapshot 只包含生成建议时实际使用的指标。
type SportRecommendationSnapshot struct {
	Metrics   map[string]SportRecommendationMetric `json:"metrics"`
	BMI       *string                              `json:"bmi"`
	BMISource string                               `json:"bmiSource,omitempty"`
}

// SportRecommendation 一次运动建议的完整内容。
//
// ID 为 null 表示本次分析结果因缺少运动配置而没有落库（无法编造配置快照），
// 此时 saved=false；有 ID 时 saved=true 且内容与历史详情一致。
type SportRecommendation struct {
	DraftID              *uint64                      `json:"draftId,string,omitempty"`
	Status               string                       `json:"status,omitempty"`
	ExpiresAt            *time.Time                   `json:"expiresAt,omitempty"`
	ID                   *uint64                      `json:"id,string"`
	ConfigID             *uint64                      `json:"configId,string,omitempty"`
	Goal                 string                       `json:"goal"`
	Experience           string                       `json:"experience"`
	WeeklyTarget         uint8                        `json:"weeklyTarget"`
	SessionMinutes       uint16                       `json:"sessionMinutes"`
	RiskLevel            string                       `json:"riskLevel"`
	SeekMedicalAttention bool                         `json:"seekMedicalAttention"`
	Summary              string                       `json:"summary"`
	Plan                 []SportPlanItem              `json:"plan"`
	Warnings             []SportRecommendationWarning `json:"warnings"`
	SymptomFlags         []string                     `json:"symptomFlags"`
	HealthSnapshot       *SportRecommendationSnapshot `json:"healthSnapshot,omitempty"`

	// ConsentRequired 为 true 时表示本次请求未取得个人健康数据读取授权，
	// 除 DataCategories 外的业务字段均为空，服务端没有读取任何健康数据。
	ConsentRequired bool     `json:"consentRequired,omitempty"`
	DataCategories  []string `json:"dataCategories,omitempty"`

	RuleVersion string    `json:"ruleVersion"`
	Saved       bool      `json:"saved"`
	GeneratedAt time.Time `json:"generatedAt"`
	CreatedAt   time.Time `json:"createdAt"`
}

// SportRecommendationSummary 历史列表摘要，不返回 plan 和 healthSnapshot。
type SportRecommendationSummary struct {
	ID                   uint64    `json:"id,string"`
	ConfigID             *uint64   `json:"configId,string,omitempty"`
	Goal                 string    `json:"goal"`
	Experience           string    `json:"experience"`
	WeeklyTarget         uint8     `json:"weeklyTarget"`
	SessionMinutes       uint16    `json:"sessionMinutes"`
	RiskLevel            string    `json:"riskLevel"`
	SeekMedicalAttention bool      `json:"seekMedicalAttention"`
	Summary              string    `json:"summary"`
	RuleVersion          string    `json:"ruleVersion"`
	GeneratedAt          time.Time `json:"generatedAt"`
}

func NewSportConfig(c *entity.SportUserConfig) *SportConfig {
	if c == nil {
		return nil
	}
	return &SportConfig{
		ID:               c.ID,
		UserID:           c.UserID,
		Goal:             c.Goal,
		Experience:       c.Experience,
		WeeklyTarget:     c.WeeklyTarget,
		SessionMinutes:   c.SessionMinutes,
		PreferredTypeIDs: c.PreferredTypeIDs,
		Limitations:      c.Limitations,
		CreatedAt:        c.CreatedAt,
		UpdatedAt:        c.UpdatedAt,
	}
}
