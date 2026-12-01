<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref } from 'vue'
import { ChatDotRound, Clock, Loading, Lock, MagicStick, Promotion, VideoPause } from '@element-plus/icons-vue'
import {
  agentChat,
  deleteConversation,
  listConversations,
  listMessages,
  offlineChat,
  type AgentChatAnswer,
  type AgentChatRequest,
  type AgentIntent,
  type ChatAnswer,
  type Conversation,
} from '@/api/ai'
import { confirmRecommendationDraft, discardRecommendationDraft } from '@/api/sport'
import PageHeader from '@/components/ui/PageHeader.vue'
import SourceCitation from '@/components/ai/SourceCitation.vue'
import AnswerBody from '@/components/ai/AnswerBody.vue'
import SymptomPicker from '@/components/sport/SymptomPicker.vue'
import type { SportSymptomFlag, SportSymptomMode } from '@/types/sport'
import { sportRiskMeta } from '@/utils/sport'
import { fmtDateTime } from '@/utils/format'
import { confirmAction } from '@/utils/dialog'
import { isRequestCanceled } from '@/utils/request'
import { CHAT_FEATURE_ENTRIES } from '@/utils/ux-entries'
import {
  CHAT_REVEAL_TICK_MS,
  CHAT_THINKING_DELAY_MS,
  prefersReducedMotion,
  revealFrames,
} from '@/utils/chat-reveal'

interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
  result?: AgentChatAnswer
  /** 历史消息来源；实时回答以 result.answer.source 为准。 */
  source?: 'offline' | 'online' | string
  /** 历史消息模型名；仅用于把 Mock 演示回答标成“演示”，不用于推断来源。 */
  model?: string
  pendingConsent?: boolean
  consentQuestion?: string
  actionLoading?: boolean
  actionError?: string
  /** 正在逐字显示：此时先不渲染引用与元信息，点击气泡可立即显示完整回答。 */
  revealing?: boolean
}

const input = ref('')
const messages = ref<ChatMessage[]>([])
const conversationId = ref<string>()
const loading = ref(false)
const errorMessage = ref('')
/** 失败后“重试”要复用的完整调用：保留原请求路径（离线/Agent）和本次授权上下文。 */
let retryHandler: (() => void) | undefined
const messageList = ref<HTMLElement | null>(null)
const symptomMode = ref<SportSymptomMode>('unspecified')
const selectedSymptoms = ref<SportSymptomFlag[]>([])
// 授权控件默认不勾选；两项均为本次请求单独授权。
const consentRead = ref(false)
const consentThirdParty = ref(false)
// 历史会话抽屉：只读取已持久化的会话与消息，不重新生成回答或引用。
const historyVisible = ref(false)
const historyLoading = ref(false)
const historyError = ref('')
const conversations = ref<Conversation[]>([])
const deletingConversationId = ref<string | null>(null)

// 回答逐字显示：后端一次性返回完整回答，这里只控制呈现节奏，不改写回答内容。
const thinkingAnswer = ref(false)
const typingAnswer = ref(false)
const announceText = ref('')
/** 中性提示（例如用户主动停止），与红色错误提示分开。 */
const noticeMessage = ref('')
let chatController: AbortController | null = null
let revealTimer: number | undefined
let revealWake: (() => void) | undefined
let revealToken = 0
let activeReveal:
  | { message: ChatMessage; full: string; mounted: boolean; mount: () => void }
  | undefined

function sourceLabel(message: ChatMessage): string {
  if (message.result?.answer?.mode === 'agent_required') return '请前往对应功能'
  const source = message.result?.answer?.source || message.source
  if (source === 'offline') return '本地健康知识库'
  if (source === 'online' && message.result) return '本地服务处理'
  if (source === 'online') return '历史回答'
  return '历史回答（来源未记录）'
}

/** 知识库/问答服务未就绪时给用户看的统一提示，不透出 503 与内部服务名。 */
const knowledgeUnavailableText = '知识库服务暂时不可用，请稍后重试。'
/** 检索与问答服务不可用的业务码：70008 RAG 不可用、60002 AI 不可用、60003 未配置。 */
const knowledgeErrorCodes = new Set([70008, 60002, 60003])

function responseBodyOf(error: unknown): { code?: number; message?: string } | undefined {
  return (error as { response?: { data?: { code?: number; message?: string } } })?.response?.data
}

function errorText(error: unknown): string {
  const body = responseBodyOf(error)
  if (body?.code != null && knowledgeErrorCodes.has(body.code)) return knowledgeUnavailableText
  if (body?.message?.trim()) return body.message.trim()
  if (error instanceof Error && error.message.trim()) {
    // 响应体没有业务码时 axios 只会给出英文状态串，这里按状态换成可读提示。
    if ((error as { response?: { status?: number } }).response?.status === 503) {
      return knowledgeUnavailableText
    }
    return error.message
  }
  return '问题发送失败，请稍后重试。'
}

async function refreshConversations() {
  historyLoading.value = true
  historyError.value = ''
  try {
    const page = await listConversations({ page: 1, pageSize: 20 })
    conversations.value = page.list ?? []
  } catch {
    historyError.value = '历史会话加载失败，请稍后重试。'
  } finally {
    historyLoading.value = false
  }
}

function openHistory() {
  historyVisible.value = true
  void refreshConversations()
}

async function openConversation(item: Conversation) {
  if (loading.value) return
  historyLoading.value = true
  historyError.value = ''
  try {
    const page = await listMessages(item.id, { page: 1, pageSize: 100 })
    const history = (page.list ?? [])
      .filter((message) => message.messageRole === 'user' || message.messageRole === 'assistant')
      .map((message) => ({
        role: message.messageRole as 'user' | 'assistant',
        content: message.content,
        source: message.answerSource ?? undefined,
        model: message.modelName ?? undefined,
      }))
    messages.value = history
    conversationId.value = item.id
    historyVisible.value = false
    errorMessage.value = ''
    retryHandler = undefined
    await scrollToLatest()
  } catch {
    historyError.value = '会话消息加载失败，请稍后重试。'
  } finally {
    historyLoading.value = false
  }
}

function startNewConversation() {
  clearConversation()
  historyVisible.value = false
}

/** 删除历史会话：当前打开的会话被删后要同时清空对话区，避免继续向已删会话发问。 */
async function removeConversation(item: Conversation): Promise<void> {
  if (deletingConversationId.value) return
  const confirmed = await confirmAction(
    `删除会话“${item.title || '未命名会话'}”后无法恢复，确定删除吗？`,
    '删除会话',
    { confirmText: '删除', danger: true },
  )
  if (!confirmed) return
  deletingConversationId.value = item.id
  try {
    await deleteConversation(item.id)
    conversations.value = conversations.value.filter((entry) => entry.id !== item.id)
    if (conversationId.value === item.id) clearConversation()
  } catch {
    // 失败提示由请求层统一给出，列表保持不变。
  } finally {
    deletingConversationId.value = null
  }
}

const hasPendingConsent = computed(() => messages.value.some((message) => message.pendingConsent))
const showWelcome = computed(() => messages.value.length === 0 && !loading.value)

async function scrollToLatest(instant = false) {
  await nextTick()
  const list = messageList.value
  if (list) list.scrollTo({ top: list.scrollHeight, behavior: instant ? 'auto' : 'smooth' })
}

function stopRevealTimer() {
  if (revealTimer !== undefined) {
    window.clearTimeout(revealTimer)
    revealTimer = undefined
  }
}

/** 提前唤醒等待中的帧（用户点击跳过或切换会话）。 */
function wakeReveal() {
  stopRevealTimer()
  const wake = revealWake
  revealWake = undefined
  wake?.()
}

function waitForFrame(ms: number): Promise<void> {
  return new Promise((resolve) => {
    revealWake = () => resolve()
    revealTimer = window.setTimeout(() => {
      revealTimer = undefined
      revealWake = undefined
      resolve()
    }, ms)
  })
}

/**
 * 结束当前逐字显示。
 * pushRemainder=true（用户点击跳过）时立即补全完整回答；false 用于卸载会话，不追加内容。
 */
function finishReveal(pushRemainder: boolean) {
  const active = activeReveal
  if (active && pushRemainder) {
    active.message.content = active.full
    active.message.revealing = false
    if (!active.mounted) {
      active.mount()
      active.mounted = true
    }
    announceText.value = active.full
  }
  activeReveal = undefined
  revealToken += 1
  wakeReveal()
  // 跳过（pushRemainder=true）时保留当前状态，由调用方 finally 与 loading 一起复位；卸载时直接清理。
  if (!pushRemainder) {
    thinkingAnswer.value = false
    typingAnswer.value = false
  }
}

function skipReveal() {
  finishReveal(true)
}

/**
 * 先“思考”片刻，再逐字显示完整回答。
 *
 * 后端回答内容与引用在请求返回时已经确定；这里只控制上屏节奏，回答本身逐字一致地来自后端。
 */
async function revealAnswer(message: ChatMessage, full: string, mount: () => void): Promise<void> {
  const frames = revealFrames(full)
  if (!frames.length) {
    mount()
    return
  }
  const token = ++revealToken
  const active = { message, full, mounted: false, mount }
  activeReveal = active
  message.content = ''
  message.revealing = true
  thinkingAnswer.value = true
  typingAnswer.value = false
  // 思考阶段先不上屏，避免出现空回答气泡；此时加载行显示“问安正在思考…”。
  if (CHAT_THINKING_DELAY_MS > 0) await waitForFrame(CHAT_THINKING_DELAY_MS)
  if (token !== revealToken) return
  mount()
  active.mounted = true
  thinkingAnswer.value = false
  typingAnswer.value = true
  await scrollToLatest(true)
  let index = 0
  for (const frame of frames) {
    if (token !== revealToken) return
    message.content = frame
    index += 1
    if (index % 6 === 0) void scrollToLatest(true)
    if (index < frames.length) await waitForFrame(CHAT_REVEAL_TICK_MS)
  }
  message.content = full
  message.revealing = false
  activeReveal = undefined
  announceText.value = full
  // 不在这里清除 typingAnswer：交给调用方 finally 与 loading 同时复位，避免“正在检索”提示闪一下。
  void scrollToLatest(true)
}

function answerText(result: AgentChatAnswer): string {
  if (result.needsClarification) return result.clarification || '请补充更多信息。'
  if (result.dataInsufficient) return result.clarification || '目前没有足够的个人数据进行分析。'
  if (result.answer) return result.answer.answer
  if (result.sportDraft) return result.sportDraft.summary
  return '本次操作已处理。'
}

function buildSymptomFlags(): SportSymptomFlag[] | undefined {
  if (symptomMode.value === 'none') return []
  if (symptomMode.value === 'present') return [...selectedSymptoms.value]
  return undefined
}

async function requestAgent(
  question: string,
  readConsent: boolean,
  thirdPartyConsent: boolean,
  messageIndex?: number,
): Promise<boolean> {
  if (loading.value) return false
  loading.value = true
  errorMessage.value = ''
  noticeMessage.value = ''
  const controller = new AbortController()
  chatController = controller
  const symptomFlags = buildSymptomFlags()
  const payload: AgentChatRequest = {
    ...(conversationId.value ? { conversationId: conversationId.value } : {}),
    message: question,
    healthDataConsent: readConsent,
    healthThirdPartyConsent: thirdPartyConsent,
    ...(readConsent && symptomMode.value !== 'unspecified' ? { symptomFlags } : {}),
  }
  // 失败重试必须复用本次请求路径与授权开关，不能把 Agent 请求误发到离线接口。
  retryHandler = () => void requestAgent(question, readConsent, thirdPartyConsent, messageIndex)
  try {
    const result = await agentChat(payload, controller.signal)
    if (result.answer?.conversationId) conversationId.value = result.answer.conversationId
    const message: ChatMessage = {
      role: 'assistant',
      content: result.consentRequired
        ? '本次请求如需使用个人健康数据，必须分别确认读取授权与第三方处理授权；拒绝时不会读取或发送。'
        : answerText(result),
      result,
      source: result.answer?.source,
      model: result.answer?.model,
      pendingConsent: result.consentRequired,
      consentQuestion: result.consentRequired ? question : undefined,
    }
    const mount = () => {
      if (messageIndex !== undefined) messages.value[messageIndex] = message
      else messages.value.push(message)
    }
    // 授权面板、澄清提示、运动草案和结构化面板必须立即呈现，只有纯文本回答才播放逐字显示。
    const plainAnswer =
      !result.consentRequired &&
      !result.needsClarification &&
      !result.dataInsufficient &&
      !result.sportDraft &&
      Boolean(result.answer)
    if (plainAnswer && !prefersReducedMotion()) {
      await revealAnswer(message, message.content, mount)
    } else {
      mount()
      await scrollToLatest()
    }
    retryHandler = undefined
    symptomMode.value = 'unspecified'
    selectedSymptoms.value = []
    await scrollToLatest()
    return true
  } catch (error) {
    // 用户主动停止不算失败，不弹红色错误。
    if (!isRequestCanceled(error)) errorMessage.value = errorText(error)
    return false
  } finally {
    if (chatController === controller) chatController = null
    loading.value = false
    thinkingAnswer.value = false
    typingAnswer.value = false
  }
}

async function startPersonalHealthConsult(question: string): Promise<void> {
  if (loading.value || hasPendingConsent.value) return
  messages.value.push({ role: 'user', content: question })
  await scrollToLatest()
  await requestAgent(question, false, false)
}

/** 问安离线问答：本地 RAG + 规则/模板。 */
async function requestOffline(question: string): Promise<boolean> {
  if (loading.value) return false
  loading.value = true
  errorMessage.value = ''
  noticeMessage.value = ''
  retryHandler = () => void requestOffline(question)
  const controller = new AbortController()
  chatController = controller
  try {
    const result: ChatAnswer = await offlineChat(
      {
        ...(conversationId.value ? { conversationId: conversationId.value } : {}),
        message: question,
      },
      controller.signal,
    )
    if (result.conversationId) conversationId.value = result.conversationId
    const message: ChatMessage = {
      role: 'assistant',
      content: result.answer,
      result: { intent: 'KNOWLEDGE_QA', answer: result },
      source: result.source,
      model: result.model,
    }
    const mount = () => messages.value.push(message)
    // 优先播放“思考 + 逐字显示”；系统要求减少动态效果时直接呈现完整回答。
    if (prefersReducedMotion()) {
      mount()
      await scrollToLatest()
    } else {
      await revealAnswer(message, result.answer, mount)
    }
    retryHandler = undefined
    return true
  } catch (error) {
    if (!isRequestCanceled(error)) errorMessage.value = errorText(error)
    return false
  } finally {
    if (chatController === controller) chatController = null
    loading.value = false
    thinkingAnswer.value = false
    typingAnswer.value = false
  }
}

async function submitQuestion() {
  const question = input.value.trim()
  if (!question || loading.value || hasPendingConsent.value) return
  messages.value.push({ role: 'user', content: question })
  input.value = ''
  errorMessage.value = ''
  noticeMessage.value = ''
  await scrollToLatest()
  const ok = await requestOffline(question)
  // 失败（含超时）时把问题放回输入框，避免用户重打一遍；已停止则保留用户新输入。
  if (!ok && !input.value) input.value = question
}

function retry() {
  if (!retryHandler || loading.value) return
  retryHandler()
}

/** 主动停止：中断在途请求，并把已经拿到的回答立刻显示完，不留半截动画。 */
function stopChat() {
  if (!loading.value) return
  noticeMessage.value = '已停止本次回答。'
  errorMessage.value = ''
  chatController?.abort()
  finishReveal(true)
}

function needsThirdPartyConsent(intent?: AgentIntent): boolean {
  return intent === 'PERSONAL_HEALTH'
}

/** 只有读取授权（以及个人咨询场景下的第三方处理授权）都勾选时才允许提交。 */
function canApprove(intent?: AgentIntent): boolean {
  if (!consentRead.value) return false
  return !needsThirdPartyConsent(intent) || consentThirdParty.value
}

async function approveConsent(message: ChatMessage, index: number) {
  if (!message.consentQuestion || message.actionLoading || loading.value) return
  if (!canApprove(message.result?.intent)) return
  const thirdParty = needsThirdPartyConsent(message.result?.intent) && consentThirdParty.value
  const question = message.consentQuestion
  message.actionLoading = true
  try {
    const ok = await requestAgent(question, true, thirdParty, index)
    // 请求失败时保留授权面板与已勾选项，用户可以直接再试；成功后再清空本次授权状态。
    if (ok) {
      consentRead.value = false
      consentThirdParty.value = false
    }
  } finally {
    message.actionLoading = false
  }
}

function refuseConsent(message: ChatMessage) {
  if (!message.pendingConsent) return
  message.pendingConsent = false
  message.consentQuestion = undefined
  message.content = '你已拒绝本次授权。本次请求未读取、也未向第三方发送个人健康数据。'
  consentRead.value = false
  consentThirdParty.value = false
}

async function confirmDraft(message: ChatMessage) {
  const draft = message.result?.sportDraft
  if (!draft?.draftId || message.actionLoading) return
  message.actionLoading = true
  message.actionError = ''
  try {
    message.result!.sportDraft = await confirmRecommendationDraft(draft.draftId)
  } catch {
    message.actionError = '确认失败，请稍后重试。'
  } finally {
    message.actionLoading = false
  }
}

async function discardDraft(message: ChatMessage) {
  const draft = message.result?.sportDraft
  if (!draft?.draftId || message.actionLoading) return
  message.actionLoading = true
  message.actionError = ''
  try {
    message.result!.sportDraft = await discardRecommendationDraft(draft.draftId)
  } catch {
    message.actionError = '丢弃失败，请稍后重试。'
  } finally {
    message.actionLoading = false
  }
}

function clearConversation() {
  if (loading.value) return
  messages.value = []
  conversationId.value = undefined
  errorMessage.value = ''
  retryHandler = undefined
  input.value = ''
  symptomMode.value = 'unspecified'
  selectedSymptoms.value = []
}

function intentLabel(intent?: AgentIntent): string {
  switch (intent) {
    case 'PERSONAL_HEALTH':
      return '个人健康咨询'
    case 'SPORT_RECOMMENDATION':
      return '运动建议草案'
    case 'KNOWLEDGE_QA':
      return '健康知识问答'
    default:
      return '需要补充意图'
  }
}

function draftStatus(status?: string): string {
  switch (status) {
    case 'PENDING':
      return '待确认草案'
    case 'CONFIRMED':
      return '已确认'
    case 'DISCARDED':
      return '已丢弃'
    case 'EXPIRED':
      return '已过期'
    default:
      return '未保存草案'
  }
}

function draftRiskLabel(level: string): string {
  return sportRiskMeta(level).label
}

function answerModeLabel(result: AgentChatAnswer): string {
  const answer = result.answer
  if (!answer) return ''
  if (answer.mode === 'agent_required') return '请前往对应功能'
  if (answer.safety?.level === 'emergency') return '安全提示'
  if (answer.mode === 'safety_fallback') return '安全提示'
  if (answer.mode === 'no_evidence' || answer.evidenceStatus === 'none') return '无资料回答'
  if (answer.source === 'online') return '本地服务处理'
  if (answer.citations.length) return answer.citations.length + ' 条引用'
  if (answer.source === 'offline') return '离线回答'
  return '回答'
}

// 卸载时中断在途请求并结束逐字显示，避免回调写入已销毁的列表。
onUnmounted(() => {
  chatController?.abort()
  finishReveal(false)
})
</script>

<template>
  <div class="app-page ai-page">
    <PageHeader
      eyebrow="问安"
      title="问安"
      description="问安使用本地健康知识库回答并标注资料来源；回答不构成医学诊断，如有急性危险症状请及时就医。"
    >
      <template #actions>
        <template v-for="item in CHAT_FEATURE_ENTRIES" :key="item.key">
          <el-button
            v-if="item.kind === 'action'"
            type="primary"
            plain
            :disabled="loading || hasPendingConsent"
            @click="startPersonalHealthConsult(item.question)"
          >
            {{ item.title }}
          </el-button>
          <router-link v-else class="header-route-link" :to="item.path">
            <el-button>{{ item.title }}</el-button>
          </router-link>
        </template>
        <el-button :icon="Clock" @click="openHistory">历史会话</el-button>
        <el-button :disabled="loading || messages.length === 0" @click="clearConversation">
          清空当前会话
        </el-button>
      </template>
    </PageHeader>

    <div class="ai-workspace">
      <aside class="ai-side" aria-label="问安说明">
        <div class="ai-side__brand">
          <span class="ai-side__mark" aria-hidden="true"><ChatDotRound /></span>
          <div>
            <strong>健康问答工作区</strong>
            <p>知识检索增强的健康咨询</p>
          </div>
        </div>

        <section class="ai-side__block">
          <h2>能做什么</h2>
          <ul class="ai-side__abilities">
            <li>
              <span class="ai-side__ability-icon" aria-hidden="true"><MagicStick /></span>
              <div>
                <strong>健康知识问答</strong>
                <p>解释常见健康概念与生活方式问题，回答附带引用来源。</p>
              </div>
            </li>
            <li>
              <span class="ai-side__ability-icon" aria-hidden="true"><Lock /></span>
              <div>
                <strong>个人健康咨询</strong>
                <p>结合你的健康档案与记录分析，每次咨询都需要单独授权。</p>
              </div>
            </li>
            <li>
              <span class="ai-side__ability-icon" aria-hidden="true"><Promotion /></span>
              <div>
                <strong>运动建议</strong>
                <p>根据运动配置生成建议草案，需要你确认后才会保存。</p>
              </div>
            </li>
          </ul>
        </section>

        <section class="ai-side__block ai-side__auth">
          <h2>数据授权说明</h2>
          <ul>
            <li>只有个人健康咨询和运动建议可能读取个人健康数据。</li>
            <li>个人健康咨询需要两项独立授权：读取授权与第三方处理授权；未授权时不读取个人数据。</li>
            <li>每次咨询单独授权，不是长期授权，也不跨问题复用。</li>
            <li>任一项被拒绝：不读取、不发送个人健康数据。</li>
            <li>撤回只能停止后续读取与发送，无法保证删除已发送至第三方的数据。</li>
            <li>知识问答只检索健康知识库，不读取个人指标。</li>
          </ul>
        </section>

        <p class="ai-side__note">回答仅供参考，不能替代医生诊断和处方。</p>
      </aside>

      <section class="chat-surface" aria-label="问安对话">
        <div ref="messageList" class="chat-scroll">
          <div v-if="showWelcome" class="chat-welcome">
            <span class="chat-welcome__mark" aria-hidden="true"><ChatDotRound /></span>
            <h2>开始一次有依据的健康咨询</h2>
            <p>健康知识问答在当前页面完成。个人健康咨询与运动建议入口位于页面上方，会分别进入授权咨询流程和独立功能页面。</p>
          </div>

          <article
            v-for="(message, index) in messages"
            :key="index"
            :class="['chat-message', 'is-' + message.role]"
          >
            <span v-if="message.role === 'assistant'" class="chat-avatar" aria-hidden="true">
              <ChatDotRound />
            </span>

            <div class="chat-body">
              <div v-if="message.role === 'user'" class="bubble bubble--user">
                {{ message.content }}
              </div>
              <div
                v-else
                :class="['bubble', 'bubble--assistant', { 'is-typing': message.revealing }]"
                :aria-live="message.revealing ? 'off' : undefined"
                @click="message.revealing ? skipReveal() : undefined"
              >
                <template v-if="message.revealing">
                  {{ message.content }}<span class="bubble__caret" aria-hidden="true" />
                </template>
                <AnswerBody v-else :text="message.content" />
              </div>

              <div v-if="message.role === 'assistant' && !message.result" class="message-meta">
                <span class="message-source">{{ sourceLabel(message) }}</span>
              </div>

              <p v-if="message.revealing" class="reveal-hint">回答正在逐字显示 · 点击气泡可立即显示完整内容</p>

              <template v-if="message.result && !message.revealing">
                <div class="message-meta">
                  <span class="message-intent">{{ intentLabel(message.result.intent) }}</span>
                  <span class="message-source">{{ sourceLabel(message) }}</span>
                  <span v-if="message.result.answer" class="message-mode">
                    {{ answerModeLabel(message.result) }}
                  </span>
                  <span v-if="message.result.answer?.durationMs" class="message-duration faint">
                    耗时 {{ (message.result.answer.durationMs / 1000).toFixed(1) }} 秒
                  </span>
                  <span
                    v-if="message.result.answer?.usage?.totalTokens != null"
                    class="message-duration faint"
                  >
                    tokens {{ message.result.answer.usage.totalTokens }}
                  </span>
                </div>

                <section v-if="message.pendingConsent" class="consent-panel" aria-label="个人数据与第三方处理授权">
                  <div class="consent-panel__head">
                    <span class="consent-panel__icon" aria-hidden="true"><Lock /></span>
                    <div>
                      <h3>
                        {{ message.result.intent === 'PERSONAL_HEALTH'
                          ? '本次个人健康数据使用与第三方处理授权'
                          : '本次数据使用授权' }}
                      </h3>
                      <p v-if="message.result.intent === 'PERSONAL_HEALTH'">
                        读取与发送是两项独立授权，必须分别勾选；仅本次咨询有效，不形成长期授权。
                      </p>
                      <p v-else>仅为回答当前问题读取以下数据；拒绝不会读取，也不会形成长期授权。</p>
                    </div>
                  </div>
                  <ul class="consent-panel__categories">
                    <li v-for="category in message.result.dataCategories" :key="category">{{ category }}</li>
                  </ul>

                  <dl v-if="message.result.intent === 'PERSONAL_HEALTH'" class="consent-disclosure">
                    <div><dt>用途</dt><dd>生成本次个人健康咨询回答</dd></div>
                    <div><dt>处理边界</dt><dd>当前版本使用本地服务，不向外部模型发送个人健康数据</dd></div>
                    <div><dt>数据范围</dt><dd>仅当前问题涉及的指标；不含病史与过敏史</dd></div>
                    <div><dt>授权期限</dt><dd>仅本次咨询，不跨问题复用</dd></div>
                    <div><dt>拒绝后果</dt><dd>不读取、不发送个人健康数据</dd></div>
                    <div><dt>撤回限制</dt><dd>可停止后续读取与发送，但无法保证删除已发送至第三方的数据</dd></div>
                  </dl>

                  <div class="consent-choices">
                    <el-checkbox v-model="consentRead">我同意本次读取上列个人健康数据</el-checkbox>
                    <el-checkbox
                      v-if="message.result.intent === 'PERSONAL_HEALTH'"
                      v-model="consentThirdParty"
                    >
                      我同意本次第三方处理授权（当前版本不调用外部模型）
                    </el-checkbox>
                  </div>

                  <SymptomPicker
                    v-if="message.result.intent === 'SPORT_RECOMMENDATION'"
                    v-model:mode="symptomMode"
                    v-model:selected="selectedSymptoms"
                  />
                  <div class="consent-actions">
                    <el-button :disabled="loading || message.actionLoading" @click="refuseConsent(message)">
                      拒绝并继续（不读取、不发送）
                    </el-button>
                    <el-button
                      type="primary"
                      :loading="message.actionLoading"
                      :disabled="loading || !canApprove(message.result.intent)"
                      @click="approveConsent(message, index)"
                    >
                      同意本次使用
                    </el-button>
                  </div>
                </section>

                <p v-if="message.result.dataCategoriesUsed?.length" class="data-used">
                  本次实际使用：{{ message.result.dataCategoriesUsed.join('、') }}
                </p>

                <el-alert
                  v-if="message.result.dataInsufficient"
                  type="info"
                  :closable="false"
                  show-icon
                  :title="message.result.clarification || '没有足够的个人记录完成分析。'"
                  class="answer-notice"
                />
                <el-alert
                  v-if="message.result.needsClarification && !message.result.consentRequired"
                  type="info"
                  :closable="false"
                  show-icon
                  :title="message.result.clarification || '请补充问题细节。'"
                  class="answer-notice"
                />

                <template v-if="message.result.answer">
                  <el-alert
                    v-if="
                      message.result.answer.mode === 'no_evidence' ||
                      message.result.answer.evidenceStatus === 'none' ||
                      message.result.answer.insufficientEvidence
                    "
                    type="warning"
                    :closable="false"
                    show-icon
                    title="现有知识资料不足以支持完整回答，请谨慎参考。"
                    class="answer-notice"
                  />
                  <el-alert
                    v-else-if="message.result.answer.citations.length === 0"
                    type="info"
                    :closable="false"
                    show-icon
                    title="本次回答没有可展示的知识库引用。"
                    class="answer-notice"
                  />
                  <el-alert
                    v-if="message.result.answer.safety"
                    :type="message.result.answer.safety.level === 'emergency' ? 'error' : 'warning'"
                    :closable="false"
                    show-icon
                    :title="message.result.answer.safety.notice"
                    class="answer-notice"
                  />

                  <section v-if="message.result.answer.citations.length" class="citations" aria-label="引用来源">
                    <div class="citations__head">
                      <h3>引用来源</h3>
                      <span class="faint small">共 {{ message.result.answer.citations.length }} 条</span>
                    </div>
                    <SourceCitation
                      v-for="(citation, citationIndex) in message.result.answer.citations"
                      :key="citation.chunkId"
                      :citation="citation"
                      :index="citationIndex + 1"
                    />
                  </section>

                  <p class="retrieval-meta">
                    检索到 {{ message.result.answer.retrieval.returnedCount }} 条相关资料
                    <template v-if="message.result.answer.retrieval.rerankUsed">· 已按相关性重排</template>
                  </p>
                </template>

                <section v-if="message.result.sportDraft" class="sport-draft">
                  <div class="sport-draft__head">
                    <h3>运动建议</h3>
                    <span class="sport-draft__status">{{ draftStatus(message.result.sportDraft.status) }}</span>
                  </div>
                  <p class="sport-draft__summary">{{ message.result.sportDraft.summary }}</p>
                  <p class="sport-draft__meta">
                    风险评估：{{ draftRiskLabel(message.result.sportDraft.riskLevel) }} ·
                    每周 {{ message.result.sportDraft.weeklyTarget }} 次 ·
                    每次 {{ message.result.sportDraft.sessionMinutes }} 分钟
                  </p>
                  <ul v-if="message.result.sportDraft.plan.length" class="sport-draft__plan">
                    <li
                      v-for="(item, planIndex) in message.result.sportDraft.plan"
                      :key="item.typeId + '-' + planIndex"
                    >
                      <strong>{{ item.typeName }}</strong>
                      <span>{{ item.content }}</span>
                      <em>
                        {{ item.durationMinutes }} 分钟 · 每周 {{ item.weeklyFrequency }} 次 ·
                        {{ item.intensity }}
                      </em>
                    </li>
                  </ul>
                  <el-alert
                    v-for="warning in message.result.sportDraft.warnings"
                    :key="warning.code"
                    :title="warning.message"
                    :type="warning.level === 'high' ? 'error' : 'warning'"
                    :closable="false"
                    show-icon
                    class="answer-notice"
                  />
                  <p v-if="message.result.sportDraft.seekMedicalAttention" class="medical-note">
                    当前风险评估提示先咨询医疗专业人员，再安排运动。
                  </p>
                  <div
                    v-if="message.result.sportDraft.status === 'PENDING' && message.result.sportDraft.draftId"
                    class="draft-actions"
                  >
                    <el-button
                      type="primary"
                      :loading="message.actionLoading"
                      @click="confirmDraft(message)"
                    >
                      确认并保存建议
                    </el-button>
                    <el-button :disabled="message.actionLoading" @click="discardDraft(message)">
                      丢弃草案
                    </el-button>
                  </div>
                  <el-alert
                    v-if="message.actionError"
                    type="error"
                    :closable="false"
                    show-icon
                    :title="message.actionError"
                  />
                </section>
              </template>
            </div>
          </article>

          <div v-if="loading && !typingAnswer" class="typing-row" role="status" aria-live="polite">
            <span class="chat-avatar" aria-hidden="true"><ChatDotRound /></span>
            <span class="typing-row__text">
              <el-icon class="is-loading"><Loading /></el-icon>
              {{ thinkingAnswer ? '问安正在思考…' : '正在检索健康知识并生成回答…' }}
            </span>
          </div>

          <p class="sr-only" role="status" aria-live="polite">{{ announceText }}</p>
        </div>

        <div class="composer-area">
          <el-alert
            v-if="errorMessage"
            type="error"
            :closable="false"
            show-icon
            :title="errorMessage"
            class="composer-error"
          >
            <template #default>
              <el-button link type="primary" :disabled="loading" @click="retry">重试</el-button>
            </template>
          </el-alert>

          <el-alert
            v-if="noticeMessage"
            type="info"
            show-icon
            :title="noticeMessage"
            class="composer-notice"
            @close="noticeMessage = ''"
          />

          <p v-if="hasPendingConsent" class="consent-hint">
            请先处理上方的数据授权，再继续提问。
          </p>

          <form class="composer" @submit.prevent="submitQuestion">
            <el-input
              v-model="input"
              type="textarea"
              :rows="2"
              resize="none"
              :disabled="hasPendingConsent"
              placeholder="例如：什么是高血压？或：根据我的血压记录给些建议"
              aria-label="健康问题"
              @keydown.enter.exact.prevent="submitQuestion"
            />
            <el-button v-if="loading" type="danger" plain :icon="VideoPause" @click="stopChat">
              停止
            </el-button>
            <el-button
              v-else
              type="primary"
              :icon="Promotion"
              :disabled="hasPendingConsent || !input.trim()"
              native-type="submit"
            >
              发送
            </el-button>
          </form>
          <p class="privacy-note">
            个人健康数据仅在你针对当前问题明确同意后按需读取；请勿输入姓名、联系方式或完整病史。
          </p>
        </div>
      </section>
    </div>

    <el-drawer v-model="historyVisible" title="历史会话" size="min(380px, 92vw)" append-to-body>
      <div class="history-panel">
        <p class="history-note">
          历史会话保留回答文本和已记录的来源标记；当前没有保存引用明细，因此无法回看历史引用。新问题仍可在回答后查看引用。
        </p>
        <div class="history-actions">
          <el-button size="small" @click="startNewConversation">新建会话</el-button>
          <el-button size="small" :loading="historyLoading" @click="refreshConversations">
            刷新
          </el-button>
        </div>

        <el-alert
          v-if="historyError"
          type="error"
          :closable="false"
          show-icon
          :title="historyError"
          class="history-error"
        />

        <div v-loading="historyLoading" class="history-list">
          <div
            v-for="item in conversations"
            :key="item.id"
            :class="['history-item', { 'is-active': item.id === conversationId }]"
          >
            <button type="button" class="history-item__main" @click="openConversation(item)">
              <strong>{{ item.title || '未命名会话' }}</strong>
              <span>{{ fmtDateTime(item.updatedAt) }}</span>
            </button>
            <el-button
              link
              type="danger"
              size="small"
              :loading="deletingConversationId === item.id"
              :aria-label="'删除会话：' + (item.title || '未命名会话')"
              @click="removeConversation(item)"
            >
              删除
            </el-button>
          </div>

          <p v-if="!historyLoading && conversations.length === 0" class="history-empty">
            暂无历史会话。发送第一个问题后，会话会保存在这里。
          </p>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<style scoped>
/* ---------- 工作区 ---------- */
.ai-workspace {
  display: grid;
  grid-template-columns: 300px minmax(0, 1fr);
  min-height: 560px;
  height: clamp(560px, calc(100dvh - 300px), 880px);
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-lg);
  background: var(--neutral-0);
  box-shadow: var(--shadow-sm);
  overflow: hidden;
}

/* ---------- 左侧说明区 ---------- */
.ai-side {
  display: flex;
  flex-direction: column;
  gap: 20px;
  padding: 22px 20px;
  background: linear-gradient(180deg, var(--brand-sage-50), var(--neutral-0) 64%);
  border-right: 1px solid var(--neutral-border);
  overflow-y: auto;
}
.ai-side__brand {
  display: flex;
  align-items: center;
  gap: 10px;
}
.ai-side__mark > svg,
.ai-side__ability-icon > svg,
.chat-welcome__mark > svg,
.chat-avatar > svg,
.consent-panel__icon > svg {
  width: 1em;
  height: 1em;
}
.ai-side__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 12px;
  font-size: 19px;
  color: var(--brand-on-dark);
  background: linear-gradient(150deg, var(--brand-forest-600), var(--brand-forest-800));
  box-shadow: var(--shadow-sm);
}
.ai-side__brand strong {
  display: block;
  font-size: var(--fs-14);
  color: var(--neutral-900);
}
.ai-side__brand p {
  margin-top: 2px;
  font-size: var(--fs-11);
  color: var(--neutral-500);
}
.ai-side__block h2 {
  font-size: var(--fs-12);
  font-weight: 650;
  letter-spacing: 0.08em;
  color: var(--neutral-500);
  text-transform: uppercase;
  margin-bottom: 10px;
}
.ai-side__abilities {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ai-side__abilities li {
  display: flex;
  gap: 10px;
}
.ai-side__ability-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  font-size: 15px;
  color: var(--brand-forest-700);
  background: var(--neutral-0);
  border: 1px solid var(--neutral-border);
}
.ai-side__abilities strong {
  display: block;
  font-size: var(--fs-13);
  color: var(--neutral-900);
}
.ai-side__abilities p {
  margin-top: 2px;
  font-size: var(--fs-12);
  line-height: 1.65;
  color: var(--neutral-500);
}
.ai-side__auth {
  padding: 14px;
  border: 1px solid var(--brand-teal-100);
  border-radius: var(--radius-md);
  background: var(--brand-sage-50);
}
.ai-side__auth ul {
  display: flex;
  flex-direction: column;
  gap: 7px;
  list-style: disc;
  padding-left: 16px;
}
.ai-side__auth li {
  font-size: var(--fs-12);
  line-height: 1.65;
  color: var(--neutral-600);
}
.ai-side__note {
  margin-top: auto;
  padding-top: 8px;
  font-size: var(--fs-11);
  line-height: 1.6;
  color: var(--neutral-400);
  border-top: 1px dashed var(--neutral-border);
}

/* ---------- 对话区 ---------- */
.chat-surface {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  background: var(--neutral-0);
}
.chat-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 24px clamp(16px, 3vw, 32px) 12px;
  display: flex;
  flex-direction: column;
  gap: 18px;
  scroll-behavior: smooth;
}

/* ---------- 欢迎与推荐问题 ---------- */
.chat-welcome {
  margin: auto;
  max-width: 560px;
  width: 100%;
  padding: 12px 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 10px;
}
.chat-welcome__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 52px;
  height: 52px;
  border-radius: 16px;
  font-size: 26px;
  color: var(--brand-on-dark);
  background: linear-gradient(150deg, var(--brand-forest-600), var(--brand-forest-900));
  box-shadow: var(--shadow-md);
}
.chat-welcome h2 {
  font-size: var(--fs-20);
  color: var(--neutral-900);
}
.chat-welcome p {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-500);
  max-width: 460px;
}

/* ---------- 消息 ---------- */
.chat-message {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  max-width: 100%;
}
.chat-message.is-user {
  justify-content: flex-end;
}
.chat-avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 32px;
  height: 32px;
  border-radius: 10px;
  font-size: 17px;
  color: var(--brand-forest-700);
  background: var(--brand-sage-100);
  border: 1px solid var(--brand-sage-100);
}
.chat-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  max-width: min(680px, 88%);
}
.bubble {
  padding: 12px 16px;
  border-radius: 14px;
  font-size: var(--fs-14);
  line-height: 1.75;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.bubble--user {
  background: var(--brand-forest-700);
  color: var(--brand-on-dark);
  border-bottom-right-radius: 4px;
  box-shadow: var(--shadow-xs);
}
.bubble--assistant {
  background: var(--neutral-25);
  border: 1px solid var(--neutral-border);
  color: var(--neutral-900);
  border-bottom-left-radius: 4px;
}
/* 逐字显示中的气泡：可点击跳过，尾部显示光标 */
.bubble--assistant.is-typing {
  cursor: pointer;
}
.bubble__caret {
  display: inline-block;
  width: 0.45em;
  height: 1em;
  margin-left: 2px;
  vertical-align: -0.12em;
  border-radius: 1px;
  background: var(--brand-forest-700);
  opacity: 0.65;
  animation: bubble-caret 1s steps(2, start) infinite;
}
@keyframes bubble-caret {
  50% {
    opacity: 0;
  }
}
.reveal-hint {
  font-size: var(--fs-11);
  color: var(--neutral-400);
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}
.message-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: var(--fs-11);
}
.message-intent {
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
  font-weight: 600;
}
.message-mode {
  color: var(--neutral-400);
}
.message-source {
  color: var(--brand-forest-700);
  font-weight: 600;
}
.header-route-link {
  color: inherit;
  text-decoration: none;
}
.message-duration {
  font-size: var(--fs-11);
}

/* ---------- 授权面板 ---------- */
.consent-panel {
  padding: 16px;
  border: 1px solid var(--brand-teal-100);
  border-left: 3px solid var(--brand-teal-600);
  border-radius: var(--radius-md);
  background: linear-gradient(180deg, var(--brand-sage-50), var(--neutral-0));
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.consent-panel__head {
  display: flex;
  gap: 10px;
}
.consent-panel__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 30px;
  height: 30px;
  border-radius: 8px;
  color: var(--brand-forest-700);
  background: var(--neutral-0);
  border: 1px solid var(--brand-teal-100);
}
.consent-panel h3 {
  font-size: var(--fs-14);
  color: var(--neutral-900);
}
.consent-panel p {
  margin-top: 3px;
  font-size: var(--fs-12);
  line-height: 1.65;
  color: var(--neutral-500);
}
.consent-panel__categories {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.consent-panel__categories li {
  padding: 3px 10px;
  border-radius: var(--radius-pill);
  background: var(--neutral-0);
  border: 1px solid var(--neutral-border);
  font-size: var(--fs-12);
  color: var(--neutral-700);
}
.consent-disclosure {
  display: grid;
  gap: 4px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--neutral-0);
  border: 1px dashed var(--neutral-border);
  font-size: var(--fs-12);
}
.consent-disclosure > div {
  display: flex;
  gap: 8px;
}
.consent-disclosure dt {
  flex: 0 0 64px;
  color: var(--neutral-500);
}
.consent-disclosure dd {
  color: var(--neutral-700);
  line-height: 1.6;
}
.consent-choices {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.consent-actions,
.draft-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

/* ---------- 回答附属信息 ---------- */
.answer-notice {
  margin-top: 2px;
}
.data-used {
  font-size: var(--fs-12);
  color: var(--brand-forest-700);
  background: var(--brand-sage-50);
  border-radius: var(--radius-sm);
  padding: 6px 10px;
}
.citations {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.citations__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}
.citations__head h3 {
  font-size: var(--fs-13);
  color: var(--neutral-900);
}
.retrieval-meta {
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

/* ---------- 运动草案 ---------- */
.sport-draft {
  padding: 16px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-0);
  display: flex;
  flex-direction: column;
  gap: 8px;
  box-shadow: var(--shadow-xs);
}
.sport-draft__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.sport-draft__head h3 {
  font-size: var(--fs-14);
  color: var(--neutral-900);
}
.sport-draft__status {
  padding: 2px 10px;
  border-radius: var(--radius-pill);
  font-size: var(--fs-11);
  font-weight: 600;
  color: var(--state-warning-strong);
  background: var(--state-warning-soft);
}
.sport-draft__summary {
  font-size: var(--fs-13);
  line-height: 1.7;
  color: var(--neutral-700);
}
.sport-draft__meta {
  font-size: var(--fs-12);
  color: var(--neutral-500);
}
.sport-draft__plan {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.sport-draft__plan li {
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--brand-sage-50);
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.sport-draft__plan strong {
  font-size: var(--fs-13);
  color: var(--brand-forest-700);
}
.sport-draft__plan span {
  font-size: var(--fs-12);
  line-height: 1.65;
  color: var(--neutral-700);
}
.sport-draft__plan em {
  font-style: normal;
  font-size: var(--fs-11);
  color: var(--neutral-500);
}
.medical-note {
  font-size: var(--fs-12);
  line-height: 1.6;
  color: var(--state-danger-strong);
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: var(--state-danger-soft);
}

/* ---------- 加载状态 ---------- */
.typing-row {
  display: flex;
  align-items: center;
  gap: 10px;
}
.typing-row__text {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 10px 16px;
  border-radius: 14px;
  border: 1px solid var(--neutral-border);
  background: var(--neutral-25);
  font-size: var(--fs-13);
  color: var(--neutral-500);
  border-bottom-left-radius: 4px;
}

/* ---------- 输入区 ---------- */
.composer-area {
  padding: 12px clamp(16px, 3vw, 32px) 16px;
  border-top: 1px solid var(--neutral-border);
  background: var(--neutral-0);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.composer-error {
  margin-bottom: 2px;
}
.consent-hint {
  font-size: var(--fs-12);
  color: var(--state-warning-strong);
}
.composer {
  display: flex;
  align-items: flex-end;
  gap: 10px;
}
.composer .el-input {
  flex: 1;
}
.composer :deep(.el-textarea__inner) {
  padding: 10px 12px;
  min-height: 60px !important;
}
.privacy-note {
  font-size: var(--fs-11);
  line-height: 1.6;
  color: var(--neutral-400);
}

/* ---------- 历史会话 ---------- */
.history-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.history-note {
  font-size: var(--fs-12);
  line-height: 1.65;
  color: var(--neutral-500);
}
.history-actions {
  display: flex;
  gap: 8px;
}
.history-error {
  margin-bottom: 2px;
}
.history-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-height: 80px;
}
.history-item {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  padding: 4px 8px 4px 12px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-sm);
  background: var(--neutral-0);
  transition: border-color var(--dur-fast) var(--ease-out), box-shadow var(--dur-fast) var(--ease-out);
}
.history-item__main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 8px 0;
  border: 0;
  background: none;
  text-align: left;
  color: inherit;
  cursor: pointer;
}
.history-item:hover {
  border-color: var(--brand-teal-500);
  box-shadow: var(--shadow-xs);
}
.history-item.is-active {
  border-color: var(--brand-forest-600);
  background: var(--brand-sage-50);
}
.history-item__main strong {
  font-size: var(--fs-13);
  color: var(--neutral-900);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.history-item__main span {
  font-size: var(--fs-11);
  color: var(--neutral-400);
}
.history-empty {
  padding: 12px 4px;
  font-size: var(--fs-12);
  line-height: 1.7;
  color: var(--neutral-400);
}

/* ---------- 响应式 ---------- */
@media (max-width: 1080px) {
  .ai-workspace {
    grid-template-columns: minmax(0, 1fr);
    height: clamp(520px, calc(100dvh - 240px), 820px);
  }
  .ai-side {
    display: none;
  }
}
@media (max-width: 720px) {
  .chat-scroll {
    padding: 16px 14px 8px;
    gap: 14px;
  }
  .chat-body {
    max-width: 100%;
  }
  .composer-area {
    padding: 10px 12px 14px;
  }
  .composer {
    flex-direction: column;
    align-items: stretch;
  }
  .composer .el-button {
    width: 100%;
  }
  .ai-workspace {
    height: auto;
    min-height: 0;
  }
  .chat-surface {
    height: calc(100dvh - 220px);
    min-height: 520px;
  }
}
</style>
