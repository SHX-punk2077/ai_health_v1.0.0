import type { HealthMetricsInput, HealthProfileInput, HealthRecord } from '@/types/api'

// 健康表单只负责界面状态与请求载荷的纯转换，便于用 Node 直接做回归检查。
// 所有数值字段都以字符串保存，避免输入框在编辑过程中丢失 "56.00" 这类精度文本。
export interface HealthProfileFormValues {
  realName: string
  age: string
  birthDate: string
  gender: string
  heightCm: string
  weightKg: string
  bloodSugarMmol: string
  systolicPressure: string
  diastolicPressure: string
  totalCholesterolMmol: string
  heartRate: string
  visionLeft: string
  visionRight: string
  sleepDurationHours: string
  sleepQuality: string
  smokingStatus: string
  drinkingStatus: string
  exerciseHabit: string
  foodPreferences: string
  dailyWaterMl: string
  medicalHistory: string
  allergyHistory: string
}

export interface HealthRecordFormValues {
  measuredAt: string
  heightCm: string
  weightKg: string
  bloodSugarMmol: string
  systolicPressure: string
  diastolicPressure: string
  totalCholesterolMmol: string
  heartRate: string
  visionLeft: string
  visionRight: string
  sleepDurationHours: string
  sleepQuality: string
  smokingStatus: string
  drinkingStatus: string
  exerciseHabit: string
  foodPreferences: string
  dailyWaterMl: string
  remark: string
}

export interface HealthEnumOption {
  value: number
  label: string
}

export interface HealthMetricOption {
  value: string
  label: string
  unit: string
}

// 与 backend/migrations/000001_init.up.sql 的列注释保持一致：
// 吸烟/饮酒 0 否、1 是、2 已戒；运动习惯 0 无、1 偶尔、2 规律。
export const HEALTH_GENDER_OPTIONS: HealthEnumOption[] = [
  { value: 0, label: '未说明' },
  { value: 1, label: '男' },
  { value: 2, label: '女' },
]

export const HEALTH_SMOKING_OPTIONS: HealthEnumOption[] = [
  { value: 0, label: '不吸烟' },
  { value: 1, label: '吸烟' },
  { value: 2, label: '已戒烟' },
]

export const HEALTH_DRINKING_OPTIONS: HealthEnumOption[] = [
  { value: 0, label: '不饮酒' },
  { value: 1, label: '饮酒' },
  { value: 2, label: '已戒酒' },
]

export const HEALTH_EXERCISE_OPTIONS: HealthEnumOption[] = [
  { value: 0, label: '无运动习惯' },
  { value: 1, label: '偶尔运动' },
  { value: 2, label: '规律运动' },
]

export const HEALTH_METRIC_OPTIONS: HealthMetricOption[] = [
  { value: 'heightCm', label: '身高', unit: 'cm' },
  { value: 'weightKg', label: '体重', unit: 'kg' },
  { value: 'bloodSugarMmol', label: '血糖', unit: 'mmol/L' },
  { value: 'systolicPressure', label: '收缩压', unit: 'mmHg' },
  { value: 'diastolicPressure', label: '舒张压', unit: 'mmHg' },
  { value: 'totalCholesterolMmol', label: '总胆固醇', unit: 'mmol/L' },
  { value: 'heartRate', label: '心率', unit: 'bpm' },
  { value: 'visionLeft', label: '左眼视力', unit: '' },
  { value: 'visionRight', label: '右眼视力', unit: '' },
  { value: 'sleepDurationHours', label: '睡眠时长', unit: 'h' },
  { value: 'dailyWaterMl', label: '饮水量', unit: 'ml' },
]

const healthSourceLabels: Record<HealthRecord['source'], string> = {
  manual: '手动',
  device: '设备',
  import: '导入',
  ai: 'AI',
}

export function healthEnumLabel(value: number | null | undefined, options: HealthEnumOption[]): string {
  if (value == null) return '未记录'
  return options.find((option) => option.value === value)?.label ?? '未记录'
}

export function healthSourceLabel(source: string): string {
  return healthSourceLabels[source as HealthRecord['source']] ?? '其他'
}

export function bloodPressureMessage(systolic: string, diastolic: string): string | null {
  if (systolic.trim() === '' || diastolic.trim() === '') return null
  return Number(systolic) <= Number(diastolic) ? '收缩压必须大于舒张压' : null
}

export function displayHealthValue(value: unknown, unit = ''): string {
  if (value === null || value === undefined || value === '') return '未记录'
  return unit ? `${value} ${unit}` : String(value)
}

export function emptyHealthProfileForm(): HealthProfileFormValues {
  return {
    realName: '',
    age: '',
    birthDate: '',
    gender: '',
    heightCm: '',
    weightKg: '',
    bloodSugarMmol: '',
    systolicPressure: '',
    diastolicPressure: '',
    totalCholesterolMmol: '',
    heartRate: '',
    visionLeft: '',
    visionRight: '',
    sleepDurationHours: '',
    sleepQuality: '',
    smokingStatus: '',
    drinkingStatus: '',
    exerciseHabit: '',
    foodPreferences: '',
    dailyWaterMl: '',
    medicalHistory: '',
    allergyHistory: '',
  }
}

export function emptyHealthRecordForm(): HealthRecordFormValues {
  return {
    measuredAt: localDateTime(),
    heightCm: '',
    weightKg: '',
    bloodSugarMmol: '',
    systolicPressure: '',
    diastolicPressure: '',
    totalCholesterolMmol: '',
    heartRate: '',
    visionLeft: '',
    visionRight: '',
    sleepDurationHours: '',
    sleepQuality: '',
    smokingStatus: '',
    drinkingStatus: '',
    exerciseHabit: '',
    foodPreferences: '',
    dailyWaterMl: '',
    remark: '',
  }
}

export function dateInput(value: Date): string {
  return `${value.getFullYear()}-${String(value.getMonth() + 1).padStart(2, '0')}-${String(value.getDate()).padStart(2, '0')}`
}

export function today(): string {
  return dateInput(new Date())
}

export function daysAgo(days: number): string {
  const value = new Date()
  value.setDate(value.getDate() - days)
  return dateInput(value)
}

export function localDateTime(): string {
  const value = new Date()
  return `${dateInput(value)}T${String(value.getHours()).padStart(2, '0')}:${String(value.getMinutes()).padStart(2, '0')}`
}

export function toLocalDateTimeInput(value: string | null | undefined): string {
  if (!value) return ''
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return ''
  return `${dateInput(parsed)}T${String(parsed.getHours()).padStart(2, '0')}:${String(parsed.getMinutes()).padStart(2, '0')}`
}

export function isValidDateText(value: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false
  const [year, month, day] = value.split('-').map(Number)
  if (year < 1000 || month < 1 || month > 12 || day < 1 || day > 31) return false
  const parsed = new Date(Date.UTC(year, month - 1, day))
  return parsed.getUTCFullYear() === year && parsed.getUTCMonth() === month - 1 && parsed.getUTCDate() === day
}

function utcDay(value: string): number | null {
  if (!isValidDateText(value)) return null
  const [year, month, day] = value.split('-').map(Number)
  return Date.UTC(year, month - 1, day)
}

// 与后端一致：包含首尾最多 366 个自然日，即日期差最多 365 天。
export function trendRangeMessage(start: string, end: string): string | null {
  if (!start || !end) return null
  const startDay = utcDay(start)
  const endDay = utcDay(end)
  if (startDay === null || endDay === null) return '日期格式无效'
  if (startDay > endDay) return '开始日期不能晚于结束日期'
  if ((endDay - startDay) / 86_400_000 >= 366) return '趋势查询最多 366 天（含首尾）'
  return null
}

function numeric(value: string): number | null {
  const trimmed = value.trim()
  return trimmed === '' ? null : Number(trimmed)
}

function text(value: string): string {
  return value.trim()
}

function decimalForCreate(value: string): string | null {
  const trimmed = value.trim()
  return trimmed === '' ? null : trimmed
}

function decimalForUpdate(value: string): string {
  return value.trim()
}

function integer(value: string): number | null {
  return numeric(value)
}

export function buildHealthProfilePayload(form: HealthProfileFormValues): HealthProfileInput {
  return {
    realName: text(form.realName),
    birthDate: text(form.birthDate),
    age: numeric(form.age),
    gender: numeric(form.gender),
    heightCm: text(form.heightCm),
    weightKg: text(form.weightKg),
    bloodSugarMmol: text(form.bloodSugarMmol),
    systolicPressure: integer(form.systolicPressure),
    diastolicPressure: integer(form.diastolicPressure),
    totalCholesterolMmol: text(form.totalCholesterolMmol),
    heartRate: integer(form.heartRate),
    visionLeft: text(form.visionLeft),
    visionRight: text(form.visionRight),
    sleepDurationHours: text(form.sleepDurationHours),
    sleepQuality: text(form.sleepQuality),
    smokingStatus: integer(form.smokingStatus),
    drinkingStatus: integer(form.drinkingStatus),
    exerciseHabit: integer(form.exerciseHabit),
    foodPreferences: text(form.foodPreferences),
    dailyWaterMl: integer(form.dailyWaterMl),
    medicalHistory: text(form.medicalHistory),
    allergyHistory: text(form.allergyHistory),
  }
}

export type HealthRecordPayload = HealthMetricsInput & {
  measuredAt: string
  source?: HealthRecord['source']
  remark: string | null
}

function toRfc3339(value: string): string {
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? '' : parsed.toISOString()
}

export function buildHealthRecordPayload(form: HealthRecordFormValues, mode: 'create' | 'edit'): HealthRecordPayload {
  const decimal = mode === 'create' ? decimalForCreate : decimalForUpdate
  const payload: HealthRecordPayload = {
    measuredAt: toRfc3339(form.measuredAt),
    heightCm: decimal(form.heightCm),
    weightKg: decimal(form.weightKg),
    bloodSugarMmol: decimal(form.bloodSugarMmol),
    systolicPressure: integer(form.systolicPressure),
    diastolicPressure: integer(form.diastolicPressure),
    totalCholesterolMmol: decimal(form.totalCholesterolMmol),
    heartRate: integer(form.heartRate),
    visionLeft: decimal(form.visionLeft),
    visionRight: decimal(form.visionRight),
    sleepDurationHours: decimal(form.sleepDurationHours),
    sleepQuality: mode === 'create' ? decimalForCreate(form.sleepQuality) : decimalForUpdate(form.sleepQuality),
    smokingStatus: integer(form.smokingStatus),
    drinkingStatus: integer(form.drinkingStatus),
    exerciseHabit: integer(form.exerciseHabit),
    foodPreferences: mode === 'create' ? decimalForCreate(form.foodPreferences) : decimalForUpdate(form.foodPreferences),
    dailyWaterMl: integer(form.dailyWaterMl),
    remark: mode === 'create' ? decimalForCreate(form.remark) : decimalForUpdate(form.remark),
  }
  if (mode === 'create') payload.source = 'manual'
  return payload
}

export function recordToForm(record: HealthRecord): HealthRecordFormValues {
  return {
    measuredAt: toLocalDateTimeInput(record.measuredAt),
    heightCm: record.heightCm ?? '',
    weightKg: record.weightKg ?? '',
    bloodSugarMmol: record.bloodSugarMmol ?? '',
    systolicPressure: record.systolicPressure == null ? '' : String(record.systolicPressure),
    diastolicPressure: record.diastolicPressure == null ? '' : String(record.diastolicPressure),
    totalCholesterolMmol: record.totalCholesterolMmol ?? '',
    heartRate: record.heartRate == null ? '' : String(record.heartRate),
    visionLeft: record.visionLeft ?? '',
    visionRight: record.visionRight ?? '',
    sleepDurationHours: record.sleepDurationHours ?? '',
    sleepQuality: record.sleepQuality ?? '',
    smokingStatus: record.smokingStatus == null ? '' : String(record.smokingStatus),
    drinkingStatus: record.drinkingStatus == null ? '' : String(record.drinkingStatus),
    exerciseHabit: record.exerciseHabit == null ? '' : String(record.exerciseHabit),
    foodPreferences: record.foodPreferences ?? '',
    dailyWaterMl: record.dailyWaterMl == null ? '' : String(record.dailyWaterMl),
    remark: record.remark ?? '',
  }
}

export function hasAnyRecordMetric(form: HealthRecordFormValues): boolean {
  return [
    form.heightCm,
    form.weightKg,
    form.bloodSugarMmol,
    form.systolicPressure,
    form.diastolicPressure,
    form.totalCholesterolMmol,
    form.heartRate,
    form.visionLeft,
    form.visionRight,
    form.sleepDurationHours,
    form.sleepQuality,
    form.smokingStatus,
    form.drinkingStatus,
    form.exerciseHabit,
    form.foodPreferences,
    form.dailyWaterMl,
  ].some((value) => value.trim() !== '')
}
