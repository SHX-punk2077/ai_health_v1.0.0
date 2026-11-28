<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { EditPen, MagicStick } from '@element-plus/icons-vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import SymptomPicker from '@/components/sport/SymptomPicker.vue'
import RecommendationView from '@/components/sport/RecommendationView.vue'
import {
  confirmRecommendationDraft,
  createRecommendation,
  discardRecommendationDraft,
  getRecommendationDraft,
  getSportConfig,
} from '@/api/sport'
import {
  buildSymptomFlags,
  sportExperienceLabel,
  sportGoalLabel,
  validateSymptomSelection,
} from '@/utils/sport'
import type {
  SportConfig,
  SportRecommendation,
  SportRecommendationCreatePayload,
  SportSymptomFlag,
  SportSymptomMode,
} from '@/types/sport'

type DraftAction = 'refresh' | 'confirm' | 'discard'

const router = useRouter()

const configLoading = ref(true)
const configError = ref('')
const config = ref<SportConfig | null>(null)

const mode = ref<SportSymptomMode>('unspecified')
const selected = ref<SportSymptomFlag[]>([])
const symptomError = ref('')

const generating = ref(false)
const generateError = ref('')

const consentRequired = ref(false)
const consentCategories = ref<string[]>([])
const pendingSymptomFlags = ref<SportSymptomFlag[] | undefined>(undefined)

const result = ref<SportRecommendation | null>(null)
const resultAnchor = ref<HTMLElement | null>(null)

const draftBusy = ref(false)
const busyAction = ref<DraftAction | null>(null)
const draftError = ref('')

async function loadConfig() {
  configLoading.value = true
  configError.value = ''
  try {
    config.value = await getSportConfig()
  } catch {
    config.value = null
    configError.value = '暂时无法确认运动配置状态。你仍可生成一次分析；如果确实没有配置，结果不会保存。'
  } finally {
    configLoading.value = false
  }
}

function generate() {
  if (generating.value) return
  const selectionError = validateSymptomSelection(mode.value, selected.value)
  if (selectionError) {
    symptomError.value = selectionError
    return
  }
  symptomError.value = ''
  consentRequired.value = false
  consentCategories.value = []
  pendingSymptomFlags.value = undefined
  draftError.value = ''
  void requestRecommendation(false)
}

async function requestRecommendation(consent: boolean) {
  if (generating.value) return
  generating.value = true
  generateError.value = ''
  result.value = null
  draftError.value = ''
  try {
    const flags = pendingSymptomFlags.value ?? buildSymptomFlags(mode.value, selected.value)
    const payload: SportRecommendationCreatePayload = {}
    if (flags !== undefined) payload.symptomFlags = flags
    if (consent) payload.healthDataConsent = true

    const recommendation = await createRecommendation(payload)

    if (recommendation.consentRequired) {
      consentRequired.value = true
      consentCategories.value = recommendation.dataCategories ?? []
      pendingSymptomFlags.value = flags
      return
    }

    consentRequired.value = false
    consentCategories.value = []
    pendingSymptomFlags.value = undefined
    result.value = recommendation

    if (recommendation.riskLevel === 'high') {
      ElMessage.warning('已生成高风险安全提示，请先查看页面中的就医建议')
    } else if (recommendation.status === 'PENDING' && recommendation.draftId) {
      ElMessage.info('建议已生成，请确认后保存到历史')
    } else if (!recommendation.saved) {
      ElMessage.warning('分析已完成，但本次结果未保存')
    } else if (recommendation.riskLevel === 'low') {
      ElMessage.success('运动建议已生成并保存')
    }

    await nextTick()
    resultAnchor.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  } catch {
    generateError.value = '运动建议生成失败，请稍后重试。页面不会用本地数据推算风险等级。'
  } finally {
    generating.value = false
  }
}

function confirmConsent() {
  if (!consentRequired.value || generating.value) return
  void requestRecommendation(true)
}

function declineConsent() {
  consentRequired.value = false
  consentCategories.value = []
  pendingSymptomFlags.value = undefined
  ElMessage.info('未授权，本次没有读取健康数据，也没有生成或保存建议')
}

async function runDraftAction(
  action: DraftAction,
  task: () => Promise<void>,
  errorMessage: string,
) {
  if (draftBusy.value) return
  draftBusy.value = true
  busyAction.value = action
  draftError.value = ''
  try {
    await task()
  } catch {
    draftError.value = errorMessage
  } finally {
    draftBusy.value = false
    busyAction.value = null
  }
}

function refreshDraft() {
  const draftId = result.value?.draftId
  if (!draftId || draftBusy.value) return
  void runDraftAction(
    'refresh',
    async () => {
      const draft = await getRecommendationDraft(draftId)
      if (draft.status === 'CONFIRMED') {
        const confirmed = await confirmRecommendationDraft(draftId)
        result.value = confirmed
        ElMessage.info('该草稿已确认并保存到历史')
        return
      }
      result.value = draft
      if (draft.status === 'EXPIRED') {
        ElMessage.warning('草稿已过期，不能再确认或保存')
      }
    },
    '草稿状态读取失败，请稍后重试。',
  )
}

function confirmDraft() {
  const draftId = result.value?.draftId
  if (!draftId || draftBusy.value) return
  if (result.value?.status !== 'PENDING') return
  void runDraftAction(
    'confirm',
    async () => {
      const confirmed = await confirmRecommendationDraft(draftId)
      result.value = confirmed
      ElMessage.success('运动建议已确认并保存到历史')
    },
    '确认保存失败。请先刷新草稿状态，再决定是否重试。',
  )
}

function discardDraft() {
  const draftId = result.value?.draftId
  if (!draftId || draftBusy.value) return
  void runDraftAction(
    'discard',
    async () => {
      const discarded = await discardRecommendationDraft(draftId)
      result.value = discarded
      ElMessage.success('草稿已丢弃，没有加入历史')
    },
    '丢弃草稿失败。请先刷新草稿状态后再操作。',
  )
}

function openConfig() {
  void router.push({ name: 'sport-config' })
}

onMounted(loadConfig)
</script>

<template>
  <div class="app-page">
    <PageHeader
      eyebrow="运动健康"
      title="生成运动建议"
      description="填写本次症状后生成服务端规则评估。只有低风险且已设置配置时才会生成运动计划与待确认草稿。"
    >
      <template #actions>
        <el-button :icon="EditPen" @click="openConfig">运动配置</el-button>
      </template>
    </PageHeader>

    <SectionCard title="本次分析依据" subtitle="当前生效的运动配置">
      <LoadingState v-if="configLoading" compact :rows="2" text="正在确认运动配置状态" />
      <el-alert
        v-else-if="configError"
        type="warning"
        :closable="false"
        show-icon
        :title="configError"
      />
      <template v-else-if="config">
        <div class="config-facts">
          <div class="config-fact">
            <span class="config-fact__label">运动目标</span>
            <span class="config-fact__value">{{ sportGoalLabel(config.goal) }}</span>
          </div>
          <div class="config-fact">
            <span class="config-fact__label">运动经验</span>
            <span class="config-fact__value">{{ sportExperienceLabel(config.experience) }}</span>
          </div>
          <div class="config-fact">
            <span class="config-fact__label">每周目标</span>
            <span class="config-fact__value"><span class="num">{{ config.weeklyTarget }}</span> 天</span>
          </div>
          <div class="config-fact">
            <span class="config-fact__label">单次时长</span>
            <span class="config-fact__value"><span class="num">{{ config.sessionMinutes }}</span> 分钟</span>
          </div>
          <div class="config-fact config-fact--wide">
            <span class="config-fact__label">限制说明</span>
            <span class="config-fact__value">{{ config.limitations || '未填写' }}</span>
          </div>
        </div>
      </template>
      <div v-else class="config-empty">
        <p class="config-empty__text">
          尚未设置运动配置。没有配置时仍可生成一次分析，但服务端不会生成可保存的草案，结果不会进入运动建议历史。
        </p>
        <el-button type="primary" plain @click="openConfig">去设置运动配置</el-button>
      </div>
    </SectionCard>

    <div class="app-grid advice-body">
      <div class="advice-main">
        <SectionCard title="症状与生成" subtitle="症状必须由你本人选择，系统不会从健康记录或文本中推断">
          <SymptomPicker v-model:mode="mode" v-model:selected="selected" />
          <p v-if="symptomError" class="field-error">{{ symptomError }}</p>

          <div class="generate-row">
            <el-button
              type="primary"
              size="large"
              :icon="MagicStick"
              :loading="generating"
              :disabled="generating"
              @click="generate"
            >
              生成运动建议
            </el-button>
            <span class="generate-hint">生成过程中请勿重复点击；结果由服务端规则计算。</span>
          </div>
        </SectionCard>

        <SectionCard
          v-if="consentRequired"
          title="需要你的健康数据授权"
          subtitle="同意后才会以本次授权重新发起分析"
        >
          <p class="consent-text">
            本次分析需要读取以下类别的个人健康数据用于风险识别。只有你同意后，才会以本次授权重新发起分析；拒绝不会生成本次建议。
          </p>
          <ul v-if="consentCategories.length" class="consent-list">
            <li v-for="category in consentCategories" :key="category">{{ category }}</li>
          </ul>
          <p v-else class="consent-text">服务端未返回具体数据类别，请确认是否继续。</p>
          <div class="consent-actions">
            <el-button type="primary" :loading="generating" @click="confirmConsent">同意并继续生成</el-button>
            <el-button :disabled="generating" @click="declineConsent">拒绝授权</el-button>
          </div>
          <p class="consent-foot">拒绝后不会再次请求健康数据，也不会伪造风险结果。</p>
        </SectionCard>

        <LoadingState v-if="generating" :rows="3" text="正在生成运动建议" />

        <ErrorState
          v-else-if="generateError"
          title="运动建议生成失败"
          :description="generateError"
          retry-text="重新尝试"
          @retry="generate"
        />

        <template v-else-if="result">
          <div ref="resultAnchor" class="result-anchor"></div>
          <el-alert
            v-if="draftError"
            class="draft-alert"
            type="error"
            :closable="false"
            show-icon
            :title="draftError"
          />
          <RecommendationView
            :recommendation="result"
            context="generated"
            :draft-busy="draftBusy"
            :busy-action="busyAction"
            @refresh-draft="refreshDraft"
            @confirm-draft="confirmDraft"
            @discard-draft="discardDraft"
          />
        </template>
      </div>

      <aside class="advice-side">
        <SectionCard title="生成流程" subtitle="一次生成、确认后保存">
          <ol class="flow-list">
            <li>选择本次症状：未填写、明确无症状，或选择具体症状。</li>
            <li>点击生成；若服务端要求授权，会先展示所需健康数据类别。</li>
            <li>查看风险等级与提示；只有低风险且配置完整时才展示运动计划。</li>
            <li>待确认草稿需点击“确认并保存”才进入历史，草稿 24 小时内有效。</li>
          </ol>
        </SectionCard>

        <SectionCard title="安全说明" subtitle="请优先关注以下内容">
          <ul class="safety-list">
            <li>出现胸痛、胸闷、呼吸困难、晕厥、严重头晕或心悸时，请立即就医，不要用运动测试症状。</li>
            <li>运动建议不是医学诊断，任何风险等级都不代表已经确认你适合运动。</li>
            <li>系统不会从健康记录、运动限制或自由文本中推断症状。</li>
            <li>草稿过期后无法恢复，需要重新生成。</li>
          </ul>
        </SectionCard>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.config-facts {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  gap: 12px 24px;
}

.config-fact {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.config-fact--wide {
  grid-column: 1 / -1;
}

.config-fact__label {
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

.config-fact__value {
  font-size: var(--fs-14);
  font-weight: 600;
  color: var(--neutral-800);
  overflow-wrap: anywhere;
}

.config-empty {
  display: flex;
  flex-direction: column;
  gap: 10px;
  align-items: flex-start;
}

.config-empty__text {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

.advice-body {
  align-items: start;
}

.advice-main {
  display: flex;
  flex-direction: column;
  gap: var(--sp-4);
  grid-column: span 8;
  min-width: 0;
}

.advice-side {
  display: flex;
  flex-direction: column;
  gap: var(--sp-4);
  grid-column: span 4;
  min-width: 0;
}

.field-error {
  margin-top: 10px;
  font-size: var(--fs-12);
  color: var(--state-danger-strong);
}

.generate-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--neutral-border);
}

.generate-hint {
  font-size: var(--fs-12);
  color: var(--neutral-400);
}

.consent-text {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-700);
}

.consent-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 12px 0;
  padding-left: 18px;
  list-style: disc;
}

.consent-list li {
  font-size: var(--fs-13);
  color: var(--neutral-700);
}

.consent-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 14px;
}

.consent-foot {
  margin-top: 10px;
  font-size: var(--fs-12);
  color: var(--neutral-400);
}

.result-anchor {
  scroll-margin-top: 80px;
}

.draft-alert {
  margin-bottom: 0;
}

.flow-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-left: 18px;
  list-style: decimal;
}

.flow-list li {
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

.safety-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-left: 18px;
  list-style: disc;
}

.safety-list li {
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

@media (max-width: 1024px) {
  .advice-main,
  .advice-side {
    grid-column: span 12;
  }
}

@media (max-width: 560px) {
  .generate-row :deep(.el-button) {
    width: 100%;
  }

  .consent-actions {
    flex-direction: column;
    align-items: stretch;
  }

  .consent-actions :deep(.el-button) {
    width: 100%;
    margin-left: 0;
  }
}
</style>
