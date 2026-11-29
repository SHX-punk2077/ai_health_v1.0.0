// 与后端 internal/pkg/response 保持一致
export interface ApiBody<T = unknown> {
  code: number
  message: string
  data: T
  requestId?: string
}

export interface PageData<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}

export interface Token {
  accessToken: string
  refreshToken: string
  tokenType: string
  expiresIn: number
  refreshExpiresIn: number
}

export interface UserInfo {
  /** 后端把 BIGINT 序列化成字符串，避免 JS 精度丢失 */
  id: string
  username: string
  nickname: string
  avatar: string
  email: string
  phone: string
  status: number
  roles: string[]
  permissions: string[]
}

export interface LoginResult extends Token {
  user: UserInfo
}

export interface HealthProfile {
  id: string
  userId: string
  realName: string | null
  age: number | null
  birthDate: string | null
  gender: number | null
  heightCm: string | null
  weightKg: string | null
  bloodSugarMmol: string | null
  systolicPressure: number | null
  diastolicPressure: number | null
  totalCholesterolMmol: string | null
  heartRate: number | null
  visionLeft: string | null
  visionRight: string | null
  sleepDurationHours: string | null
  sleepQuality: string | null
  smokingStatus: number | null
  drinkingStatus: number | null
  exerciseHabit: number | null
  foodPreferences: string | null
  dailyWaterMl: number | null
  medicalHistory: string | null
  allergyHistory: string | null
  bmi: string | null
  createdAt: string
  updatedAt: string
}

export type HealthProfileInput = Omit<HealthProfile, 'id' | 'userId' | 'bmi' | 'createdAt' | 'updatedAt'>

export interface HealthMetricsInput {
  heightCm?: string | null
  weightKg?: string | null
  bloodSugarMmol?: string | null
  systolicPressure?: number | null
  diastolicPressure?: number | null
  totalCholesterolMmol?: string | null
  heartRate?: number | null
  visionLeft?: string | null
  visionRight?: string | null
  sleepDurationHours?: string | null
  sleepQuality?: string | null
  smokingStatus?: number | null
  drinkingStatus?: number | null
  exerciseHabit?: number | null
  foodPreferences?: string | null
  dailyWaterMl?: number | null
}

export interface AiMessage {
  id: string
  conversationId: string
  messageRole: 'system' | 'user' | 'assistant'
  content: string
  /** AI 回答来源：offline=本地知识库；online=问安在线咨询；历史消息可能为空。 */
  answerSource?: 'offline' | 'online' | null
  /** 历史消息的模型名，仅用于识别演示回答；不得据此推断来源。 */
  modelName?: string | null
  sequenceNo: number
  createdAt: string
}

export interface HealthRecord extends HealthMetricsInput {
  id: string
  userId: string
  measuredAt: string
  source: 'manual' | 'device' | 'import' | 'ai'
  remark: string | null
  createdAt: string
  updatedAt: string
  warnings?: HealthWarning[]
}

export interface HealthWarning {
  metric: string
  level: string
  message: string
}

export interface HealthSummary {
  bmi: string | null
  latestHeight: string | null
  latestWeight: string | null
  latestBloodSugar: string | null
  latestSystolicPressure: number | null
  latestDiastolicPressure: number | null
  latestHeartRate: number | null
  latestSleepDurationHours: string | null
  lastMeasuredAt: string | null
  measuredAt: Record<string, string>
  sources: Record<string, string>
  bmiSource: string | null
}

export interface HealthTrendPoint {
  time: string
  value: string
  sampleCount: number
}

export interface HealthTrend {
  metric: string
  metricName: string
  unit: string
  granularity: string
  startDate: string
  endDate: string
  points: HealthTrendPoint[]
}
