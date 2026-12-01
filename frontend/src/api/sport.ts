import { http } from '@/utils/request'
import type { PageData } from '@/types/api'
import type {
  SportConfig,
  SportConfigPayload,
  SportDiseaseDetail,
  SportInfo,
  SportRecommendation,
  SportRecommendationCreatePayload,
  SportRecommendationSummary,
  SportType,
} from '@/types/sport'

/** 查询类接口的 silent 由页面决定：页面已展示内联错误时不再弹 toast。 */
export interface QueryOptions {
  silent?: boolean
}

export function getSportConfig(options: QueryOptions = {}) {
  return http<SportConfig | null>({ url: '/sport/config', method: 'get', silent: options.silent })
}

export function saveSportConfig(data: SportConfigPayload) {
  return http<SportConfig>({ url: '/sport/config', method: 'put', data })
}

export function listSportTypes(options: QueryOptions = {}) {
  return http<SportType[]>({ url: '/sport/types', method: 'get', silent: options.silent })
}

export function listSportInfos(params: {
  page?: number
  pageSize?: number
  typeCode?: string
}) {
  return http<PageData<SportInfo>>({ url: '/sport/infos', method: 'get', params })
}

export function listSportDiseases(params: {
  page?: number
  pageSize?: number
  diseaseName?: string
  typeCode?: string
  riskLevel?: number
}) {
  return http<PageData<SportDiseaseDetail>>({ url: '/sport/diseases', method: 'get', params })
}

export function createRecommendation(data: SportRecommendationCreatePayload) {
  return http<SportRecommendation>({ url: '/sport/recommendations', method: 'post', data })
}

export function getRecommendationDraft(id: string) {
  return http<SportRecommendation>({
    url: '/sport/recommendation-drafts/' + encodeURIComponent(id),
    method: 'get',
  })
}

export function confirmRecommendationDraft(id: string) {
  return http<SportRecommendation>({
    url: '/sport/recommendation-drafts/' + encodeURIComponent(id) + '/confirm',
    method: 'post',
  })
}

export function discardRecommendationDraft(id: string) {
  return http<SportRecommendation>({
    url: '/sport/recommendation-drafts/' + encodeURIComponent(id) + '/discard',
    method: 'post',
  })
}

export function listRecommendations(
  params: { page?: number; pageSize?: number },
  options: QueryOptions = {},
) {
  return http<PageData<SportRecommendationSummary>>({
    url: '/sport/recommendations',
    method: 'get',
    params,
    silent: options.silent,
  })
}

export function getRecommendation(id: string) {
  return http<SportRecommendation>({
    url: '/sport/recommendations/' + encodeURIComponent(id),
    method: 'get',
  })
}
