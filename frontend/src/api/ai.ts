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
  mode: 'model' | 'no_evidence' | 'safety_fallback'
  safety?: ChatSafetyNotice
  durationMs: number
}

export type AgentIntent = 'KNOWLEDGE_QA' | 'PERSONAL_HEALTH' | 'SPORT_RECOMMENDATION' | 'CLARIFY'

export interface AgentChatRequest {
  conversationId?: string
  message: string
  healthDataConsent?: boolean
  symptomFlags?: SportSymptomFlag[]
}

export interface AgentChatAnswer {
  intent: AgentIntent
  needsClarification?: boolean
  clarification?: string
  consentRequired?: boolean
  dataCategories?: string[]
  dataCategoriesUsed?: string[]
  dataInsufficient?: boolean
  answer?: ChatAnswer
  sportDraft?: SportRecommendation
}

export function listConversations(params: { page?: number; pageSize?: number }) {
  return http<PageData<Conversation>>({ url: '/ai/conversations', method: 'get', params })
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

export function chat(payload: ChatRequest) {
  return http<ChatAnswer>({
    url: '/ai/chat',
    method: 'post',
    data: payload,
  })
}

export function agentChat(payload: AgentChatRequest) {
  return http<AgentChatAnswer>({
    url: '/ai/agent/chat',
    method: 'post',
    data: payload,
  })
}
