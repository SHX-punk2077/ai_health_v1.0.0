import axios, {
  type AxiosInstance,
  type AxiosRequestConfig,
  type InternalAxiosRequestConfig,
} from 'axios'
import { ElMessage } from 'element-plus'
import { clearToken, getToken, redirectToLogin, setToken } from '@/utils/auth'
import {
  applyBusinessError,
  AUTH_FAILURE_CODES,
  resolveBusinessError,
  type BusinessErrorEffects,
} from '@/utils/request-error'
import type { ApiBody, LoginResult } from '@/types/api'

export interface HttpOptions extends AxiosRequestConfig {
  /** 页面自己展示内联错误时置 true，避免拦截器再弹一次 toast（同一次失败只说一次）。 */
  silent?: boolean
}

interface RetryableConfig extends InternalAxiosRequestConfig {
  /** 已经用新令牌重放过一次，禁止再次刷新，避免死循环。 */
  _authRetry?: boolean
  silent?: boolean
}

const instance: AxiosInstance = axios.create({
  baseURL: import.meta.env.VITE_API_BASE || '/api/v1',
  timeout: 30000,
})

instance.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const token = getToken()
  if (token?.accessToken) {
    config.headers.Authorization = 'Bearer ' + token.accessToken
  }
  return config
})

// 并发请求同时失效时只跳一次，避免多次整页重载。
let redirecting = false

// 业务错误码统一提示；只有明确的认证失效码才清除 Token 并跳转登录。
const businessErrorEffects: BusinessErrorEffects = {
  clearToken,
  redirectToLogin: () => {
    if (redirecting) return
    redirecting = true
    redirectToLogin()
    // 已经停在登录页时 redirectToLogin 会直接返回，这里恢复标志，避免后续再也不会跳转。
    window.setTimeout(() => {
      redirecting = false
    }, 3000)
  },
  notify: (message) => {
    ElMessage.error(message)
  },
}

function handleBusinessError(code: number, message: string, silent = false): void {
  // 静默只作用于“已由页面内联展示”的普通错误；会话失效必须让用户知道为什么会跳回登录页。
  const keepQuiet = silent && resolveBusinessError(code, message).action !== 'logout'
  applyBusinessError(
    code,
    message,
    keepQuiet ? { ...businessErrorEffects, notify: () => {} } : businessErrorEffects,
  )
}

/* ---------- 访问令牌静默续期 ---------- */

let refreshInFlight: Promise<boolean> | null = null

function persistLogin(res: LoginResult): void {
  setToken({
    accessToken: res.accessToken,
    refreshToken: res.refreshToken,
    tokenType: res.tokenType,
    expiresIn: res.expiresIn,
    refreshExpiresIn: res.refreshExpiresIn,
  })
}

/**
 * 用 refreshToken 换新令牌。
 *
 * 后端 refresh 是一次性轮换（旧 refresh 立即作废），所以并发请求必须共用同一个 Promise，
 * 否则第二个请求会拿着已作废的 refresh 去换，直接把用户踢下线。
 */
function refreshAccessToken(): Promise<boolean> {
  if (refreshInFlight) return refreshInFlight
  const token = getToken()
  if (!token?.refreshToken) return Promise.resolve(false)

  refreshInFlight = instance
    .post<ApiBody<LoginResult>>(
      '/auth/refresh',
      { refreshToken: token.refreshToken },
      { _authRetry: true, silent: true } as HttpOptions,
    )
    .then((resp) => {
      const body = resp.data
      if (!body || body.code !== 0 || !body.data?.accessToken) return false
      persistLogin(body.data)
      return true
    })
    .catch(() => false)
    .finally(() => {
      refreshInFlight = null
    })

  return refreshInFlight
}

/** 认证失效时先尝试静默续期并重放一次；失败则交由调用方清理登录态。 */
async function retryAfterRefresh(config: RetryableConfig): Promise<boolean> {
  if (config._authRetry) return false
  const refreshed = await refreshAccessToken()
  if (!refreshed) return false
  config._authRetry = true
  const token = getToken()
  if (token?.accessToken) {
    config.headers.set('Authorization', 'Bearer ' + token.accessToken)
  }
  return true
}

/** 请求被取消（用户点“停止”或组件卸载），调用方应静默处理，不当成失败。 */
export function isRequestCanceled(error: unknown): boolean {
  return axios.isCancel(error) || (error as { code?: string } | null)?.code === 'ERR_CANCELED'
}

instance.interceptors.response.use(
  async (resp) => {
    const body = resp.data as ApiBody
    if (body && typeof body.code === 'number' && body.code !== 0) {
      const config = resp.config as RetryableConfig
      if (AUTH_FAILURE_CODES.has(body.code) && (await retryAfterRefresh(config))) {
        return instance.request(config)
      }
      handleBusinessError(body.code, body.message, config.silent)
      return Promise.reject(new Error(body.message))
    }
    return resp
  },
  async (error) => {
    if (isRequestCanceled(error)) return Promise.reject(error)

    const config = (error?.config ?? {}) as RetryableConfig
    const status = error?.response?.status
    const body = error?.response?.data as ApiBody | undefined

    // 令牌过期分两种情况：后端返回 401，或 200 + 20001/20002/20003 业务码。
    const authExpired = status === 401 || (typeof body?.code === 'number' && AUTH_FAILURE_CODES.has(body.code))
    if (authExpired && (await retryAfterRefresh(config))) {
      return instance.request(config)
    }

    if (body?.code) {
      handleBusinessError(body.code, body.message, config.silent)
    } else if (status === 401) {
      businessErrorEffects.clearToken()
      businessErrorEffects.redirectToLogin()
      if (!config.silent) ElMessage.error('登录已过期，请重新登录')
    } else if (status === 403) {
      // 无响应体的 403 仍是“无权限”，不能按登录失效处理。
      if (!config.silent) ElMessage.error('没有权限执行该操作')
    } else if (!config.silent) {
      ElMessage.error(error?.message || '网络异常')
    }
    return Promise.reject(error)
  },
)

/** 直接返回业务 data，调用方不必再解包 */
export async function http<T>(config: HttpOptions): Promise<T> {
  const resp = await instance.request<ApiBody<T>>(config)
  return resp.data.data
}

export default instance
