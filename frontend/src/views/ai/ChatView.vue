<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { ChatDotRound, Loading, Lock, MagicStick, Promotion } from '@element-plus/icons-vue'
import { agentChat, type AgentChatAnswer, type AgentChatRequest, type AgentIntent } from '@/api/ai'
import { confirmRecommendationDraft, discardRecommendationDraft } from '@/api/sport'
import PageHeader from '@/components/ui/PageHeader.vue'
import SourceCitation from '@/components/ai/SourceCitation.vue'
import SymptomPicker from '@/components/sport/SymptomPicker.vue'
import type { SportSymptomFlag, SportSymptomMode } from '@/types/sport'
import { sportRiskMeta } from '@/utils/sport'

interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
  result?: AgentChatAnswer
  pendingConsent?: boolean
  consentQuestion?: string
  actionLoading?: boolean
  actionError?: string
}

const SUGGESTED_QUESTIONS = [
  {
    title: '健康知识问答',
    question: '高血压人群在日常生活中需要注意什么？',
    description: '回答会标注知识库引用来源',
  },
  {
    title: '个人健康咨询',
    question: '结合我的健康记录，我最近的血压情况需要注意什么？',
    description: '需要你本次单独授权后才会读取个人数据',
  },
  {
    title: '运动建议',
    question: '我想每周运动三次，请给我一个循序渐进的运动建议。',
    description: '生成建议草案，需要你确认后才会保存',
  },
]

const input = ref('')
const messages = ref<ChatMessage[]>([])
const conversationId = ref<string>()
const loading = ref(false)
const errorMessage = ref('')
const retryRequest = ref<AgentChatRequest>()
const retryMessageIndex = ref<number>()
const messageList = ref<HTMLElement | null>(null)
const symptomMode = ref<SportSymptomMode>('unspecified')
const selectedSymptoms = ref<SportSymptomFlag[]>([])

const hasPendingConsent = computed(() => messages.value.some((message) => message.pendingConsent))
const showWelcome = computed(() => messages.value.length === 0 && !loading.value)

async function scrollToLatest() {
  await nextTick()
  const list = messageList.value
  if (list) list.scrollTo({ top: list.scrollHeight, behavior: 'smooth' })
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

async function requestAgent(question: string, consent: boolean, messageIndex?: number) {
  if (loading.value) return
  loading.value = true
  errorMessage.value = ''
  const symptomFlags = buildSymptomFlags()
  const payload: AgentChatRequest = {
    ...(conversationId.value ? { conversationId: conversationId.value } : {}),
    message: question,
    healthDataConsent: consent,
    ...(consent && symptomMode.value !== 'unspecified' ? { symptomFlags } : {}),
  }
  retryRequest.value = payload
  retryMessageIndex.value = messageIndex
  try {
    const result = await agentChat(payload)
    if (result.answer?.conversationId) conversationId.value = result.answer.conversationId
    const message: ChatMessage = {
      role: 'assistant',
      content: result.consentRequired
        ? '本次请求需要使用以下个人数据。请确认后才会读取；拒绝不会读取个人数据。'
        : answerText(result),
      result,
      pendingConsent: result.consentRequired,
      consentQuestion: result.consentRequired ? question : undefined,
    }
    if (messageIndex !== undefined) messages.value[messageIndex] = message
    else messages.value.push(message)
    retryRequest.value = undefined
    retryMessageIndex.value = undefined
    symptomMode.value = 'unspecified'
    selectedSymptoms.value = []
    await scrollToLatest()
  } catch {
    errorMessage.value = '问题发送失败，请检查网络后重试。'
  } finally {
    loading.value = false
  }
}

async function submitQuestion() {
  const question = input.value.trim()
  if (!question || loading.value || hasPendingConsent.value) return
  messages.value.push({ role: 'user', content: question })
  input.value = ''
  errorMessage.value = ''
  await scrollToLatest()
  await requestAgent(question, false)
}

async function askSuggested(question: string) {
  if (loading.value || hasPendingConsent.value) return
  messages.value.push({ role: 'user', content: question })
  errorMessage.value = ''
  await scrollToLatest()
  await requestAgent(question, false)
}

function retry() {
  if (retryRequest.value && !loading.value) {
    const request = retryRequest.value
    void requestAgent(request.message, request.healthDataConsent === true, retryMessageIndex.value)
  }
}

function approveConsent(message: ChatMessage, index: number) {
  if (!message.consentQuestion || loading.value) return
  void requestAgent(message.consentQuestion, true, index)
}

function refuseConsent(message: ChatMessage) {
  if (!message.pendingConsent) return
  message.pendingConsent = false
  message.consentQuestion = undefined
  message.content = '你已拒绝本次授权。本次请求未读取个人健康数据。'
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
  retryRequest.value = undefined
  retryMessageIndex.value = undefined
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
  if (answer.safety?.level === 'emergency') return '安全提示'
  if (answer.mode === 'safety_fallback') return '安全提示'
  if (answer.mode === 'no_evidence' || answer.evidenceStatus === 'none') return '无资料回答'
  if (answer.citations.length) return answer.citations.length + ' 条引用'
  return '模型回答'
}
</script>

<template>
  <div class="app-page ai-page">
    <PageHeader
      eyebrow="AI 健康助手"
      title="AI 健康助手"
      description="支持健康知识问答、经本次授权的个人健康咨询和运动建议草案。回答不构成医学诊断，如有急性危险症状请及时就医。"
    >
      <template #actions>
        <el-button :disabled="loading || messages.length === 0" @click="clearConversation">
          清空当前会话
        </el-button>
      </template>
    </PageHeader>

    <div class="ai-workspace">
      <aside class="ai-side" aria-label="AI 助手说明">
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
            <li>每次咨询单独授权，不是长期授权，也不跨问题复用。</li>
            <li>拒绝授权不会读取任何个人健康数据。</li>
            <li>知识问答只检索健康知识库，不读取个人指标。</li>
          </ul>
        </section>

        <p class="ai-side__note">回答仅供参考，不能替代医生诊断和处方。</p>
      </aside>

      <section class="chat-surface" aria-label="AI 对话">
        <div ref="messageList" class="chat-scroll" aria-live="polite">
          <div v-if="showWelcome" class="chat-welcome">
            <span class="chat-welcome__mark" aria-hidden="true"><ChatDotRound /></span>
            <h2>开始一次有依据的健康咨询</h2>
            <p>描述你的健康问题，或从下面的示例开始。个人健康咨询会先询问你是否授权读取数据。</p>
            <ul class="chat-suggestions">
              <li v-for="item in SUGGESTED_QUESTIONS" :key="item.title">
                <button type="button" class="suggestion-card" @click="askSuggested(item.question)">
                  <strong>{{ item.title }}</strong>
                  <span>{{ item.question }}</span>
                  <em>{{ item.description }}</em>
                </button>
              </li>
            </ul>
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
              <div v-else class="bubble bubble--assistant">{{ message.content }}</div>

              <template v-if="message.result">
                <div class="message-meta">
                  <span class="message-intent">{{ intentLabel(message.result.intent) }}</span>
                  <span v-if="message.result.answer" class="message-mode">
                    {{ answerModeLabel(message.result) }}
                  </span>
                  <span v-if="message.result.answer?.durationMs" class="message-duration faint">
                    耗时 {{ (message.result.answer.durationMs / 1000).toFixed(1) }} 秒
                  </span>
                </div>

                <section v-if="message.pendingConsent" class="consent-panel" aria-label="个人数据授权">
                  <div class="consent-panel__head">
                    <span class="consent-panel__icon" aria-hidden="true"><Lock /></span>
                    <div>
                      <h3>本次数据使用授权</h3>
                      <p>仅为回答当前问题读取以下数据；拒绝不会读取，也不会形成长期授权。</p>
                    </div>
                  </div>
                  <ul class="consent-panel__categories">
                    <li v-for="category in message.result.dataCategories" :key="category">{{ category }}</li>
                  </ul>
                  <SymptomPicker
                    v-if="message.result.intent === 'SPORT_RECOMMENDATION'"
                    v-model:mode="symptomMode"
                    v-model:selected="selectedSymptoms"
                  />
                  <div class="consent-actions">
                    <el-button :disabled="loading" @click="refuseConsent(message)">
                      拒绝并继续（不读取个人数据）
                    </el-button>
                    <el-button type="primary" :loading="loading" @click="approveConsent(message, index)">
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

          <div v-if="loading" class="typing-row" role="status" aria-live="polite">
            <span class="chat-avatar" aria-hidden="true"><ChatDotRound /></span>
            <span class="typing-row__text">
              <el-icon class="is-loading"><Loading /></el-icon>
              正在检索健康知识并生成回答…
            </span>
          </div>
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

          <p v-if="hasPendingConsent" class="consent-hint">
            请先处理上方的数据授权，再继续提问。
          </p>

          <form class="composer" @submit.prevent="submitQuestion">
            <el-input
              v-model="input"
              type="textarea"
              :rows="2"
              resize="none"
              :disabled="loading || hasPendingConsent"
              placeholder="例如：什么是高血压？或：根据我的血压记录给些建议"
              aria-label="健康问题"
              @keydown.enter.exact.prevent="submitQuestion"
            />
            <el-button
              type="primary"
              :icon="Promotion"
              :loading="loading"
              :disabled="loading || hasPendingConsent || !input.trim()"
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
  color: #eaf6f0;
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
  color: #eaf6f0;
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
.chat-suggestions {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  width: 100%;
  margin-top: 8px;
  text-align: left;
}
.suggestion-card {
  display: flex;
  flex-direction: column;
  gap: 5px;
  width: 100%;
  height: 100%;
  padding: 14px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-0);
  text-align: left;
  cursor: pointer;
  transition: border-color var(--dur-fast) var(--ease-out), box-shadow var(--dur-fast) var(--ease-out),
    transform var(--dur-fast) var(--ease-out);
}
.suggestion-card:hover {
  border-color: var(--brand-teal-500);
  box-shadow: var(--shadow-sm);
  transform: translateY(-1px);
}
.suggestion-card:focus-visible {
  outline: none;
  box-shadow: var(--ring-focus);
}
.suggestion-card strong {
  font-size: var(--fs-13);
  color: var(--brand-forest-700);
}
.suggestion-card > span {
  font-size: var(--fs-13);
  line-height: 1.6;
  color: var(--neutral-800);
}
.suggestion-card em {
  font-style: normal;
  font-size: var(--fs-11);
  line-height: 1.55;
  color: var(--neutral-400);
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
  color: #f4faf7;
  border-bottom-right-radius: 4px;
  box-shadow: var(--shadow-xs);
}
.bubble--assistant {
  background: var(--neutral-25);
  border: 1px solid var(--neutral-border);
  color: var(--neutral-900);
  border-bottom-left-radius: 4px;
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
  .chat-suggestions {
    grid-template-columns: 1fr;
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
