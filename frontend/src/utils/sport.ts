import type {
  SportConfigPayload,
  SportDiseaseDetail,
  SportRecommendation,
  SportRiskLevel,
  SportSymptomFlag,
  SportSymptomMode,
  SportType,
} from '@/types/sport'

export interface SportOption {
  value: string
  label: string
  description?: string
}

export const SPORT_GOALS: SportOption[] = [
  { value: 'lose_weight', label: '减重', description: '以控制体重为主要目标' },
  { value: 'improve_endurance', label: '提升耐力', description: '以心肺耐力为主要目标' },
  { value: 'general_health', label: '综合健康', description: '维持活动量、改善整体状态' },
  { value: 'improve_flexibility', label: '提升柔韧性', description: '以拉伸和活动度为主要目标' },
]

export const SPORT_EXPERIENCES: SportOption[] = [
  { value: 'none', label: '无运动经验', description: '近期没有规律运动' },
  { value: 'beginner', label: '入门', description: '偶尔运动，尚未形成习惯' },
  { value: 'intermediate', label: '进阶', description: '有规律运动习惯' },
  { value: 'advanced', label: '熟练', description: '长期规律训练' },
]

export const SPORT_SYMPTOMS: { value: SportSymptomFlag; label: string }[] = [
  { value: 'chest_pain', label: '胸痛' },
  { value: 'chest_tightness', label: '胸闷' },
  { value: 'dyspnea', label: '呼吸困难' },
  { value: 'syncope', label: '晕厥' },
  { value: 'severe_dizziness', label: '严重头晕' },
  { value: 'palpitation', label: '心悸' },
]

const symptomLabelMap: Record<string, string> = Object.fromEntries(
  SPORT_SYMPTOMS.map((s) => [s.value, s.label]),
)

export interface RiskMeta {
  label: string
  tagType: 'info' | 'success' | 'warning' | 'danger'
  title: string
  description: string
  showPlan: boolean
}

const RISK_META: Record<SportRiskLevel, RiskMeta> = {
  unknown: {
    label: '数据不足',
    tagType: 'info',
    title: '数据不足，暂时无法评估',
    description: '当前可用的健康数据不足以支持风险评估。请先完善运动配置和近期健康数据，不要将本结果理解为“适合运动”。',
    showPlan: false,
  },
  low: {
    label: '未发现已识别风险',
    tagType: 'success',
    title: '未发现当前规则已识别的风险触发项',
    description: '这只表示本次分析没有命中已配置的风险规则，不代表医学低风险，也不代表已经确认你适合运动。',
    showPlan: true,
  },
  medium: {
    label: '需谨慎',
    tagType: 'warning',
    title: '当前情况需要谨慎处理',
    description: '本次不展示普通运动计划。请先关注提示内容，必要时咨询专业人员后再安排运动。',
    showPlan: false,
  },
  high: {
    label: '高风险提示',
    tagType: 'danger',
    title: '请停止运动并及时寻求医疗帮助',
    description: '你明确报告了需要重视的症状。请勿按普通运动计划锻炼，尽快联系医疗机构或急救服务。',
    showPlan: false,
  },
}

const FALLBACK_RISK_META: RiskMeta = {
  label: '未知风险等级',
  tagType: 'info',
  title: '无法识别本次风险等级',
  description: '请勿根据本页面自行判断是否适合运动，必要时咨询专业人员。',
  showPlan: false,
}

export function sportRiskMeta(level: string): RiskMeta {
  return RISK_META[level as SportRiskLevel] ?? FALLBACK_RISK_META
}

export function canShowSportPlan(recommendation: Pick<SportRecommendation, 'riskLevel' | 'plan'>): boolean {
  return recommendation.riskLevel === 'low' && sportRiskMeta(recommendation.riskLevel).showPlan &&
    Array.isArray(recommendation.plan) && recommendation.plan.length > 0
}

/**
 * 运动目标、经验、每周频率和单次时长属于“本次运动安排”的配置摘要。
 * 只有 low 且存在可展示计划时才允许出现，避免 high/medium/unknown 被误读为已给出运动安排。
 */
export function canShowSportConfigSummary(
  recommendation: Pick<SportRecommendation, 'riskLevel' | 'plan'>,
): boolean {
  return canShowSportPlan(recommendation)
}

export function sportGoalLabel(value?: string | null): string {
  return SPORT_GOALS.find((o) => o.value === value)?.label ?? (value || '-')
}

export function sportExperienceLabel(value?: string | null): string {
  return SPORT_EXPERIENCES.find((o) => o.value === value)?.label ?? (value || '-')
}

export function sportSymptomLabel(value: string): string {
  return symptomLabelMap[value] ?? value
}

export function formatSymptomFlags(flags?: string[] | null): string {
  if (flags === null || flags === undefined) return '未填写'
  if (flags.length === 0) return '明确表示没有列出的症状'
  return flags.map(sportSymptomLabel).join('、')
}

export function preferredTypeNames(ids: number[] | null | undefined, types: SportType[]): string[] {
  if (!ids || ids.length === 0) return []
  const byId = new Map(types.map((t) => [Number(t.id), t.typeName]))
  return ids.map((id) => byId.get(id) ?? '类型 #' + id)
}

export function metricSourceLabel(source?: string | null): string {
  if (!source) return '-'
  return source
    .split('+')
    .map((part) => {
      if (part === 'profile') return '健康档案信息'
      if (part === 'record') return '健康记录'
      return part
    })
    .join(' + ')
}

export function bmiSourceLabel(source?: string | null): string {
  if (!source) return '-'
  return metricSourceLabel(source)
}

export function diseaseRiskMeta(level?: number | null): {
  label: string
  tagType: 'info' | 'success' | 'warning' | 'danger'
} {
  if (level === 1) return { label: '一般', tagType: 'success' }
  if (level === 2) return { label: '谨慎', tagType: 'warning' }
  if (level === 3) return { label: '需专业评估', tagType: 'danger' }
  return { label: '未分级', tagType: 'info' }
}

/** 前端只做语义转换，不推断用户症状。undefined 表示“未填写”，[] 表示“明确无症状”。 */
export function buildSymptomFlags(
  mode: SportSymptomMode,
  selected: readonly SportSymptomFlag[],
): SportSymptomFlag[] | undefined {
  if (mode === 'unspecified') return undefined
  if (mode === 'none') return []
  return Array.from(new Set(selected))
}

export function validateSymptomSelection(
  mode: SportSymptomMode,
  selected: readonly SportSymptomFlag[],
): string | null {
  if (mode === 'present' && selected.length === 0) {
    return '请选择至少一个症状；如果无法确认，请改选“未填写”或“明确无症状”'
  }
  return null
}

/** PUT /sport/config 完整替换：始终包含全部业务字段，且绝不包含保护字段。 */
export function buildConfigPayload(draft: {
  goal: string
  experience: string
  weeklyTarget: number | undefined
  sessionMinutes: number | undefined
  preferredTypeIds: number[]
  limitations: string
}): SportConfigPayload {
  return {
    goal: draft.goal.trim(),
    experience: draft.experience.trim(),
    weeklyTarget: draft.weeklyTarget ?? 0,
    sessionMinutes: draft.sessionMinutes ?? 0,
    preferredTypeIds: Array.from(new Set(draft.preferredTypeIds)),
    limitations: draft.limitations.trim(),
  }
}

export function diseaseRiskLabel(detail: Pick<SportDiseaseDetail, 'riskLevel'>): string {
  return diseaseRiskMeta(detail.riskLevel).label
}
