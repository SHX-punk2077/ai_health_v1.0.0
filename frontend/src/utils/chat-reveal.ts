/** 问安回答呈现节奏。
 *
 * 后端 /ai/offline/chat 一次性返回完整回答（项目冻结决策：不支持 SSE，stream=true 直接拒绝），
 * 所以“思考 + 逐字显示”只能在前端完成：先让“正在思考”状态停留一小段时间，再按帧显示已经拿到的完整文本。
 * 本文件只放纯函数和常量，便于用 node 脚本做回归检查，不依赖 Vue 运行时。
 */

/** 回答上屏前的“思考”停顿（毫秒）；设 0 表示不等待，直接开始逐字显示。 */
export const CHAT_THINKING_DELAY_MS = 2000

/** 逐字显示的帧间隔（毫秒）。 */
export const CHAT_REVEAL_TICK_MS = 24

/** 逐字显示的目标总时长（毫秒）；长回答会自动加大每帧字符数，避免回答越长等得越久。 */
export const CHAT_REVEAL_TARGET_MS = 1600

export interface RevealFrameOptions {
  tickMs?: number
  targetMs?: number
}

/**
 * 把完整回答切成“逐帧累积前缀”。
 *
 * 第 n 项是第 n 帧应当显示的文本，最后一项恒等于原文，因此逐字显示不会增删、改写后端回答。
 */
export function revealFrames(text: string, options: RevealFrameOptions = {}): string[] {
  if (!text) return []
  const tickMs = options.tickMs && options.tickMs > 0 ? options.tickMs : CHAT_REVEAL_TICK_MS
  const targetMs = options.targetMs && options.targetMs > 0 ? options.targetMs : CHAT_REVEAL_TARGET_MS
  const frameCount = Math.max(1, Math.round(targetMs / tickMs))
  const step = Math.max(1, Math.ceil(text.length / frameCount))
  const frames: string[] = []
  for (let end = step; end < text.length; end += step) {
    frames.push(text.slice(0, end))
  }
  frames.push(text)
  return frames
}

/** 系统要求“减少动态效果”时不播放逐字动画。 */
export function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}
