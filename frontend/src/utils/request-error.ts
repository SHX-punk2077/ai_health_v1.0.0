/**
 * 业务错误码 -> 前端动作的纯逻辑映射，便于在不启动浏览器的情况下做回归测试。
 *
 * 认证失效只认 20001/20002/20003；20005 是“无权限”，必须保留登录态。
 */
export type BusinessErrorAction = 'logout' | 'forbidden' | 'notice'

export interface BusinessErrorDecision {
  action: BusinessErrorAction
  message: string
}

export interface BusinessErrorEffects {
  clearToken: () => void
  redirectToLogin: () => void
  notify: (message: string) => void
}

export const AUTH_FAILURE_CODES: ReadonlySet<number> = new Set([20001, 20002, 20003])

export function resolveBusinessError(code: number, message?: string): BusinessErrorDecision {
  if (AUTH_FAILURE_CODES.has(code)) {
    return { action: 'logout', message: message || '登录已过期，请重新登录' }
  }
  if (code === 20005) {
    return { action: 'forbidden', message: message || '没有权限执行该操作' }
  }
  return { action: 'notice', message: message || '请求失败' }
}

export function applyBusinessError(
  code: number,
  message: string | undefined,
  effects: BusinessErrorEffects,
): void {
  const decision = resolveBusinessError(code, message)
  if (decision.action === 'logout') {
    effects.clearToken()
    effects.redirectToLogin()
  }
  effects.notify(decision.message)
}
