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

export async function getProfile(
  options: { silent?: boolean } = {},
): Promise<HealthProfile | null> {
  try {
    return await http<HealthProfile>({ url: '/health/profile', method: 'get', silent: options.silent })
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

/** 查询类接口的 silent 由页面决定：页面已展示内联错误时不再弹 toast。 */
export interface QueryOptions {
  silent?: boolean
}

export function getSummary(options: QueryOptions = {}) {
  return http<HealthSummary>({ url: '/health/summary', method: 'get', silent: options.silent })
}

export function listRecords(
  params: {
    page?: number
    pageSize?: number
    startAt?: string
    endAt?: string
    metric?: string
  },
  options: QueryOptions = {},
) {
  return http<PageData<HealthRecord>>({
    url: '/health/records',
    method: 'get',
    params,
    silent: options.silent,
  })
}

export function getRecord(id: string, options: QueryOptions = {}) {
  return http<HealthRecord>({
    url: '/health/records/' + encodeURIComponent(id),
    method: 'get',
    silent: options.silent,
  })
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

export function getTrend(
  params: {
    metric: string
    startDate?: string
    endDate?: string
    granularity?: 'day' | 'week' | 'month'
    limit?: number
  },
  options: QueryOptions = {},
) {
  return http<HealthTrend>({ url: '/health/trends', method: 'get', params, silent: options.silent })
}
