// 与后端 internal/dto/{request,response}/sport.go 及 sport 实体保持一致。
// 所有 BIGINT 主键/外键均由后端序列化为字符串，前端不得自行转成 number 后回传。

export type SportRiskLevel = 'unknown' | 'low' | 'medium' | 'high'
export type SportSymptomMode = 'unspecified' | 'none' | 'present'
export type SportRecommendationDraftStatus = 'PENDING' | 'CONFIRMED' | 'DISCARDED' | 'EXPIRED'

export type SportSymptomFlag =
  | 'chest_pain'
  | 'chest_tightness'
  | 'dyspnea'
  | 'syncope'
  | 'severe_dizziness'
  | 'palpitation'

export interface SportType {
  id: string
  typeCode: string
  typeName: string
  description: string | null
  status: number
  createdAt: string
  updatedAt: string
}

export interface SportInfo {
  id: string
  sportTypeId: string
  suitableTime: string | null
  suitableHeartRate: string | null
  suitableFrequency: string | null
  recommendedSpeed: string | null
  durationMinutes: number | null
  intensity: string | null
  description: string | null
  status: number
  createdAt: string
  updatedAt: string
  sportType?: SportType | null
}

export interface SportDiseaseDetail {
  id: string
  sportTypeId: string
  diseaseName: string
  recommendedMethod: string | null
  precautions: string | null
  riskLevel: number | null
  createdAt: string
  updatedAt: string
  sportType?: SportType | null
}

export interface SportConfig {
  id: string
  userId: string
  goal: string
  experience: string
  weeklyTarget: number
  sessionMinutes: number
  preferredTypeIds: number[] | null
  limitations: string | null
  createdAt: string
  updatedAt: string
}

/** PUT /sport/config 为整体替换，必须一次性提交全部业务字段。 */
export interface SportConfigPayload {
  goal: string
  experience: string
  weeklyTarget: number
  sessionMinutes: number
  preferredTypeIds: number[]
  limitations: string
}

export interface SportPlanItem {
  typeId: string
  typeCode: string
  typeName: string
  content: string
  durationMinutes: number
  weeklyFrequency: number
  intensity: string
  precautions: string[]
}

export interface SportRecommendationWarning {
  code: string
  level: string
  message: string
}

export interface SportRecommendationMetric {
  metric: string
  name: string
  value: string
  unit: string
  measuredAt: string
  source: string
}

export interface SportRecommendationSnapshot {
  metrics: Record<string, SportRecommendationMetric>
  bmi: string | null
  bmiSource?: string
}

export interface SportRecommendation {
  /** null 表示当前响应尚无已确认的历史建议记录。 */
  id: string | null
  /** 低风险且有配置时，结果先作为待确认草稿保存。 */
  draftId?: string
  status?: SportRecommendationDraftStatus
  expiresAt?: string
  configId?: string
  goal: string
  experience: string
  weeklyTarget: number
  sessionMinutes: number
  riskLevel: SportRiskLevel
  seekMedicalAttention: boolean
  summary: string
  plan: SportPlanItem[]
  warnings: SportRecommendationWarning[]
  /** null 表示用户未填写症状，不能解释为“确认无症状”。 */
  symptomFlags: string[] | null
  healthSnapshot?: SportRecommendationSnapshot
  /** 为 true 时表示本次未授权，服务端未读取任何个人健康数据。 */
  consentRequired?: boolean
  /** 授权所需的数据类别，仅在 consentRequired 时有值。 */
  dataCategories?: string[]
  ruleVersion: string
  saved: boolean
  generatedAt: string
  createdAt: string
}

export interface SportRecommendationSummary {
  id: string
  configId?: string
  goal: string
  experience: string
  weeklyTarget: number
  sessionMinutes: number
  riskLevel: SportRiskLevel
  seekMedicalAttention: boolean
  summary: string
  ruleVersion: string
  generatedAt: string
}

export interface SportRecommendationCreatePayload {
  /** 不传表示未填写；[] 表示用户明确表示没有列出的症状。 */
  symptomFlags?: SportSymptomFlag[]
  /** 仅对本次请求有效；true 表示用户已同意读取本次所需的个人健康数据。 */
  healthDataConsent?: boolean
}
