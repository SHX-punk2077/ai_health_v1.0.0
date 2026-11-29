package request

import "encoding/json"

// SportInfoReq 运动建议维护入参。
type SportInfoReq struct {
	SportTypeID       uint64  `json:"sportTypeId" binding:"required"`
	SuitableTime      string  `json:"suitableTime" binding:"max=100"`
	SuitableHeartRate string  `json:"suitableHeartRate" binding:"max=100"`
	SuitableFrequency string  `json:"suitableFrequency" binding:"max=100"`
	RecommendedSpeed  string  `json:"recommendedSpeed" binding:"max=100"`
	DurationMinutes   *uint16 `json:"durationMinutes"`
	Intensity         string  `json:"intensity" binding:"max=30"`
	Description       string  `json:"description"`
	Status            *uint8  `json:"status" binding:"omitempty,oneof=0 1"`
}

// SportQuery 运动建议查询。
type SportQuery struct {
	PageQuery
	TypeCode string `form:"typeCode" binding:"max=50"`
	Status   *uint8 `form:"status"`
}

// DiseaseQuery 疾病运动禁忌查询。
type DiseaseQuery struct {
	PageQuery
	DiseaseName string `form:"diseaseName" binding:"max=100"`
	TypeCode    string `form:"typeCode" binding:"max=50"`
	RiskLevel   *uint8 `form:"riskLevel" binding:"omitempty,oneof=1 2 3"`
}

// SportRecommendationCreateReq 运动建议生成入参。
//
// SymptomFlags 为 nil 表示用户本次未填写症状；显式空数组表示用户明确表示
// 没有列出的症状。两者都会原样保存，不能互相冒充。
// 症状只接受服务端白名单标记，非法标记返回参数错误而不是静默忽略。
type SportRecommendationCreateReq struct {
	SymptomFlags *[]string `json:"symptomFlags"`

	// HealthDataConsent 表示用户已针对本次请求明确同意读取个人健康数据。
	// 缺失或 false 时服务端不读取运动配置、健康档案和健康记录，只返回授权说明。
	HealthDataConsent bool `json:"healthDataConsent"`

	ID             json.RawMessage `json:"id"`
	UserID         json.RawMessage `json:"userId"`
	UserIDSnake    json.RawMessage `json:"user_id"`
	GeneratedAt    json.RawMessage `json:"generatedAt"`
	GeneratedSnake json.RawMessage `json:"generated_at"`
	RiskLevel      json.RawMessage `json:"riskLevel"`
	HealthSnapshot json.RawMessage `json:"healthSnapshot"`
}

// ProtectedField 返回客户端试图提交的保护字段名；空字符串表示没有。
func (r *SportRecommendationCreateReq) ProtectedField() string {
	switch {
	case len(r.ID) > 0:
		return "id"
	case len(r.UserID) > 0:
		return "userId"
	case len(r.UserIDSnake) > 0:
		return "user_id"
	case len(r.GeneratedAt) > 0:
		return "generatedAt"
	case len(r.GeneratedSnake) > 0:
		return "generated_at"
	case len(r.RiskLevel) > 0:
		return "riskLevel"
	case len(r.HealthSnapshot) > 0:
		return "healthSnapshot"
	default:
		return ""
	}
}

// SportRecommendationQuery 运动建议历史分页查询。
type SportRecommendationQuery struct {
	PageQuery
}

// SportConfigReq 用户运动配置整体替换入参。
// goal/experience/weeklyTarget/sessionMinutes 必填；preferredTypeIds 省略或 null 表示清空，
// limitations 省略或 null 表示未填写。保护字段单独接收，出现即拒绝。
type SportConfigReq struct {
	Goal             *string  `json:"goal" binding:"omitempty,max=30"`
	Experience       *string  `json:"experience" binding:"omitempty,max=20"`
	WeeklyTarget     *uint8   `json:"weeklyTarget" binding:"omitempty,min=1,max=7"`
	SessionMinutes   *uint16  `json:"sessionMinutes" binding:"omitempty,min=10,max=120"`
	PreferredTypeIDs []uint64 `json:"preferredTypeIds" binding:"max=5"`
	Limitations      *string  `json:"limitations" binding:"omitempty,max=500"`

	ID           json.RawMessage `json:"id"`
	UserID       json.RawMessage `json:"userId"`
	UserIDSnake  json.RawMessage `json:"user_id"`
	CreatedAt    json.RawMessage `json:"createdAt"`
	CreatedSnake json.RawMessage `json:"created_at"`
	UpdatedAt    json.RawMessage `json:"updatedAt"`
	UpdatedSnake json.RawMessage `json:"updated_at"`
}

// ProtectedField 返回客户端试图提交的保护字段名；空字符串表示没有。
func (r *SportConfigReq) ProtectedField() string {
	switch {
	case len(r.ID) > 0:
		return "id"
	case len(r.UserID) > 0:
		return "userId"
	case len(r.UserIDSnake) > 0:
		return "user_id"
	case len(r.CreatedAt) > 0:
		return "createdAt"
	case len(r.CreatedSnake) > 0:
		return "created_at"
	case len(r.UpdatedAt) > 0:
		return "updatedAt"
	case len(r.UpdatedSnake) > 0:
		return "updated_at"
	default:
		return ""
	}
}
