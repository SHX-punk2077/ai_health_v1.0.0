import { http } from '@/utils/request'
import type { AiMessage, PageData } from '@/types/api'
import type { SportRecommendation, SportSymptomFlag } from '@/types/sport'

export interface Conversation {
  id: string
  title: string
  updatedAt: string
}

export interface ChatRequest {
  conversationId?: string
  message: string
}

export interface ChatCitation {
  chunkId: string
  documentId: string
  documentTitle: string
  sourceName: string
  sourceUrl?: string
  snippet: string
  reason?: string
}

export interface ChatRetrieval {
  strategy: string
  candidateCount: number
  returnedCount: number
  contextChunks: number
  rerankUsed: boolean
  degraded?: boolean
  indexVersionId?: string
}

export interface ChatSafetyNotice {
  level: 'emergency' | 'caution'
  reasons?: string[]
  notice: string
}

export type ChatMode = 'model' | 'no_evidence' | 'safety_fallback' | 'offline' | 'agent_required'

export interface ChatAnswer {
  conversationId: string
  userMessageId: string
  assistantMessageId: string
  answer: string
  citations: ChatCitation[]
  retrieval: ChatRetrieval
  model: string
  usage: {
    promptTokens: number | null
    completionTokens: number | null
    totalTokens: number | null
  } | null
  insufficientEvidence: boolean
  evidenceStatus: 'cited' | 'no_citation' | 'none'
  mode: ChatMode
  /** offline=本地健康知识库；online=历史远程来源；历史消息可能为空。 */
  source?: 'offline' | 'online' | string
  safety?: ChatSafetyNotice
  durationMs: number
}

export type AgentIntent = 'KNOWLEDGE_QA' | 'PERSONAL_HEALTH' | 'SPORT_RECOMMENDATION' | 'CLARIFY'

export interface AgentChatRequest {
  conversationId?: string
  message: string
  /** 允许本次读取个人健康数据；默认 false，且不跨请求复用。 */
  healthDataConsent?: boolean
  /** 允许把本次必要的个人健康数据发送给第三方模型处理；默认 false。 */
  healthThirdPartyConsent?: boolean
  symptomFlags?: SportSymptomFlag[]
}

export interface AgentChatAnswer {
  intent: AgentIntent
  needsClarification?: boolean
  clarification?: string
  consentRequired?: boolean
  /** 仍缺失的授权维度：healthData（读取）/ thirdParty（第三方处理）。 */
  consentMissing?: Array<'healthData' | 'thirdParty'>
  dataCategories?: string[]
  dataCategoriesUsed?: string[]
  dataInsufficient?: boolean
  answer?: ChatAnswer
  sportDraft?: SportRecommendation
}


export function listConversations(params: { page?: number; pageSize?: number }) {
  return http<PageData<Conversation>>({ url: '/ai/conversations', method: 'get', params })
}

export function deleteConversation(id: string) {
  return http<{ deleted: boolean }>({
    url: '/ai/conversations/' + encodeURIComponent(id),
    method: 'delete',
  })
}

export function createConversation(title?: string) {
  return http<Conversation>({ url: '/ai/conversations', method: 'post', data: { title } })
}

export function listMessages(cid: string, params: { page?: number; pageSize?: number }) {
  return http<PageData<AiMessage>>({
    url: '/ai/conversations/' + cid + '/messages',
    method: 'get',
    params,
  })
}

export function chat(payload: ChatRequest, signal?: AbortSignal) {
  // 对话页自己展示内联错误，silent 避免拦截器再弹一次 toast。
  return http<ChatAnswer>({
    url: '/ai/chat',
    method: 'post',
    data: payload,
    signal,
    silent: true,
  })
}

export function agentChat(payload: AgentChatRequest, signal?: AbortSignal) {
  return http<AgentChatAnswer>({
    url: '/ai/agent/chat',
    method: 'post',
    data: payload,
    signal,
    silent: true,
  })
}

/** 问安默认离线问答：本地 RAG + 规则/模板，不调用模型。 */
export function offlineChat(payload: ChatRequest, signal?: AbortSignal) {
  return http<ChatAnswer>({
    url: '/ai/offline/chat',
    method: 'post',
    data: payload,
    signal,
    silent: true,
  })
}
