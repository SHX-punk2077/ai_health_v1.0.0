import { http } from '@/utils/request'
import type {
  HealthProfile,
  HealthProfileInput,
  HealthRecord,
  HealthMetricsInput,
  HealthSummary,
  HealthTrend,
  PageData,
} from '@/types/api'

export async function getProfile(): Promise<HealthProfile | null> {
  try {
    return await http<HealthProfile>({ url: '/health/profile', method: 'get' })
  } catch (error) {
    // The shared request layer currently exposes business errors as Error(message).
    // 40002 is the documented empty-profile result; do not disguise other failures.
    if (error instanceof Error && error.message === '健康档案不存在') return null
    throw error
  }
}

export function createProfile(data: HealthProfileInput) {
  return http<HealthProfile>({ url: '/health/profile', method: 'post', data })
}

export function updateProfile(data: Partial<HealthProfileInput>) {
  return http<HealthProfile>({ url: '/health/profile', method: 'put', data })
}

export function getSummary() {
  return http<HealthSummary>({ url: '/health/summary', method: 'get' })
}

export function listRecords(params: {
  page?: number
  pageSize?: number
  startAt?: string
  endAt?: string
  metric?: string
}) {
  return http<PageData<HealthRecord>>({ url: '/health/records', method: 'get', params })
}

export function getRecord(id: string) {
  return http<HealthRecord>({ url: '/health/records/' + encodeURIComponent(id), method: 'get' })
}

export function createRecord(data: HealthMetricsInput & { measuredAt: string; source?: HealthRecord['source']; remark?: string | null }) {
  return http<HealthRecord>({ url: '/health/records', method: 'post', data })
}

export function updateRecord(id: string, data: HealthMetricsInput & { measuredAt?: string; remark?: string | null }) {
  return http<HealthRecord>({ url: '/health/records/' + encodeURIComponent(id), method: 'put', data })
}

export function deleteRecord(id: string) {
  return http<{ id: string }>({ url: '/health/records/' + encodeURIComponent(id), method: 'delete' })
}

export function getTrend(params: {
  metric: string
  startDate?: string
  endDate?: string
  granularity?: 'day' | 'week' | 'month'
  limit?: number
}) {
  return http<HealthTrend>({ url: '/health/trends', method: 'get', params })
}
