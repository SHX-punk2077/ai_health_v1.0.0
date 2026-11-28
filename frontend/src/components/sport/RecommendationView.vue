<script setup lang="ts">
import { computed } from 'vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import RiskBadge from './RiskBadge.vue'
import RiskNotice from './RiskNotice.vue'
import RecommendationPlan from './RecommendationPlan.vue'
import RecommendationSnapshot from './RecommendationSnapshot.vue'
import { fmtDateTime } from '@/utils/format'
import {
  canShowSportConfigSummary,
  canShowSportPlan,
  formatSymptomFlags,
  sportExperienceLabel,
  sportGoalLabel,
} from '@/utils/sport'
import type { SportRecommendation, SportRecommendationWarning } from '@/types/sport'

type StatusTone = 'success' | 'warning' | 'danger' | 'info' | 'neutral'
type DraftAction = 'refresh' | 'confirm' | 'discard'
type BannerTone = 'info' | 'warning'

interface ResultBanner {
  tone: BannerTone
  title: string
  description: string
  expires?: string
}

const props = withDefaults(
  defineProps<{
    recommendation: SportRecommendation
    context?: 'generated' | 'history'
    draftBusy?: boolean
    busyAction?: DraftAction | null
  }>(),
  { context: 'generated', draftBusy: false, busyAction: null },
)

const emit = defineEmits<{
  refreshDraft: []
  confirmDraft: []
  discardDraft: []
}>()

const planVisible = computed(() => canShowSportPlan(props.recommendation))
const planItems = computed(() => props.recommendation.plan ?? [])
const configSummaryVisible = computed(() => canShowSportConfigSummary(props.recommendation))
const warnings = computed<SportRecommendationWarning[]>(() => props.recommendation.warnings ?? [])
const symptomText = computed(() => formatSymptomFlags(props.recommendation.symptomFlags))
const generatedAt = computed(() => fmtDateTime(props.recommendation.generatedAt))
const expiresText = computed(() => fmtDateTime(props.recommendation.expiresAt))
const isPendingDraft = computed(
  () => props.recommendation.status === 'PENDING' && Boolean(props.recommendation.draftId),
)
const summarySubtitle = computed(() =>
  props.context === 'history'
    ? '只读历史快照：以下内容为生成时保存的结果，无法在此修改。'
    : '以下为本次评估的服务端规则结果。',
)

const statusText = computed(() => {
  switch (props.recommendation.status) {
    case 'PENDING':
      return '待确认草稿'
    case 'CONFIRMED':
      return '已确认并保存'
    case 'DISCARDED':
      return '草稿已丢弃'
    case 'EXPIRED':
      return '草稿已过期'
    default:
      return props.recommendation.saved ? '已保存' : '未保存'
  }
})

const statusTone = computed<StatusTone>(() => {
  switch (props.recommendation.status) {
    case 'PENDING':
      return 'warning'
    case 'CONFIRMED':
      return 'success'
    case 'DISCARDED':
    case 'EXPIRED':
      return 'neutral'
    default:
      return props.recommendation.saved ? 'success' : 'neutral'
  }
})

const resultBanner = computed<ResultBanner | null>(() => {
  const recommendation = props.recommendation
  if (recommendation.status === 'PENDING' && recommendation.draftId) {
    return {
      tone: 'info',
      title: '运动建议等待你确认',
      description: '建议目前保存在待确认草稿中，确认后才会进入运动建议历史。草稿有效期为 24 小时。',
      expires: recommendation.expiresAt ? expiresText.value : undefined,
    }
  }
  if (recommendation.status === 'DISCARDED') {
    return {
      tone: 'info',
      title: '草稿已丢弃',
      description: '本次建议没有保存到运动建议历史。',
    }
  }
  if (recommendation.status === 'EXPIRED') {
    return {
      tone: 'warning',
      title: '草稿已过期',
      description: '该草稿已超过 24 小时有效期，不能再确认保存；你可以重新生成运动建议。',
    }
  }
  if (!recommendation.saved && !recommendation.draftId) {
    return {
      tone: 'warning',
      title: '本次结果未保存',
      description: recommendation.configId
        ? '当前风险等级或数据状态不生成待确认建议；本次分析仅在本页展示，不会出现在运动建议历史中。'
        : '当前没有运动配置，服务端不会编造配置快照；本次分析仅在本页展示，不会出现在运动建议历史中。',
    }
  }
  if (recommendation.saved && !configSummaryVisible.value) {
    return {
      tone: 'info',
      title: '已保存的运动配置仍然保留',
      description:
        '已保存的运动目标、频率和时长仅作为个人配置保留，本次没有生成可展示的运动计划；请以当前风险与数据提示为准，不要将配置视为本次运动安排。',
    }
  }
  return null
})

function warningTone(level: string): StatusTone {
  if (level === 'critical') return 'danger'
  if (level === 'warning') return 'warning'
  return 'info'
}

function warningLabel(level: string): string {
  if (level === 'critical') return '重要'
  if (level === 'warning') return '注意'
  return '提示'
}

function isLoading(action: DraftAction): boolean {
  if (!props.draftBusy) return false
  return props.busyAction === null || props.busyAction === action
}

function onDraftAction(action: DraftAction) {
  if (props.draftBusy) return
  if (action === 'refresh') emit('refreshDraft')
  else if (action === 'confirm') emit('confirmDraft')
  else emit('discardDraft')
}
</script>

<template>
  <div class="recommendation-view">
    <div v-if="resultBanner" :class="['result-banner', 'is-' + resultBanner.tone]" role="status">
      <div class="result-banner__body">
        <p class="result-banner__title">{{ resultBanner.title }}</p>
        <p class="result-banner__desc">{{ resultBanner.description }}</p>
        <p v-if="resultBanner.expires" class="result-banner__meta">
          草稿有效期至 <span class="num">{{ resultBanner.expires }}</span>
        </p>
      </div>
    </div>

    <RiskNotice
      :risk-level="recommendation.riskLevel"
      :seek-medical-attention="recommendation.seekMedicalAttention"
    />

    <SectionCard title="评估摘要" :subtitle="summarySubtitle">
      <div class="summary-head">
        <RiskBadge :level="recommendation.riskLevel" size="large" />
        <StatusIndicator :label="statusText" :tone="statusTone" />
        <span class="summary-head__time">
          生成时间：<span class="num">{{ generatedAt }}</span>
        </span>
      </div>

      <p class="summary-text">{{ recommendation.summary }}</p>

      <div class="meta-grid">
        <div v-if="configSummaryVisible" class="meta-item">
          <span class="meta-item__label">运动目标</span>
          <span class="meta-item__value">{{ sportGoalLabel(recommendation.goal) }}</span>
        </div>
        <div v-if="configSummaryVisible" class="meta-item">
          <span class="meta-item__label">运动经验</span>
          <span class="meta-item__value">{{ sportExperienceLabel(recommendation.experience) }}</span>
        </div>
        <div v-if="configSummaryVisible" class="meta-item">
          <span class="meta-item__label">每周目标</span>
          <span class="meta-item__value"><span class="num">{{ recommendation.weeklyTarget }}</span> 天</span>
        </div>
        <div v-if="configSummaryVisible" class="meta-item">
          <span class="meta-item__label">单次时长</span>
          <span class="meta-item__value"><span class="num">{{ recommendation.sessionMinutes }}</span> 分钟</span>
        </div>
        <div class="meta-item">
          <span class="meta-item__label">症状报告</span>
          <span class="meta-item__value">{{ symptomText }}</span>
        </div>
        <div class="meta-item">
          <span class="meta-item__label">规则版本</span>
          <span class="meta-item__value num">{{ recommendation.ruleVersion }}</span>
        </div>
      </div>

      <div v-if="isPendingDraft" class="draft-panel">
        <div class="draft-panel__info">
          <p class="draft-panel__title">待确认草稿</p>
          <p class="draft-panel__desc">
            确认保存后才会进入运动建议历史。你也可以先刷新草稿状态，确认服务端的最新状态后再操作。
          </p>
          <p v-if="recommendation.expiresAt" class="draft-panel__expiry">
            草稿有效期至 <span class="num">{{ expiresText }}</span>
          </p>
        </div>
        <div class="draft-panel__actions">
          <el-button
            :disabled="draftBusy"
            :loading="isLoading('refresh')"
            @click="onDraftAction('refresh')"
          >
            刷新草稿状态
          </el-button>
          <el-button
            type="primary"
            :disabled="draftBusy"
            :loading="isLoading('confirm')"
            @click="onDraftAction('confirm')"
          >
            确认并保存
          </el-button>
          <el-button
            type="danger"
            plain
            :disabled="draftBusy"
            :loading="isLoading('discard')"
            @click="onDraftAction('discard')"
          >
            丢弃草稿
          </el-button>
        </div>
      </div>
    </SectionCard>

    <SectionCard
      v-if="warnings.length"
      title="安全与数据质量提示"
      subtitle="来自服务端规则与数据校验，请逐条阅读。"
    >
      <ul class="warning-list">
        <li
          v-for="(warning, index) in warnings"
          :key="warning.code + '-' + index"
          :class="['warning-item', 'is-' + warningTone(warning.level)]"
        >
          <StatusIndicator :label="warningLabel(warning.level)" :tone="warningTone(warning.level)" />
          <p class="warning-item__message">{{ warning.message }}</p>
        </li>
      </ul>
    </SectionCard>

    <RecommendationPlan v-if="planVisible" :items="planItems" />
    <SectionCard v-else-if="recommendation.riskLevel === 'low'" title="本次运动计划">
      <EmptyState compact title="本次未生成可展示的运动计划，请以风险提示为准" />
    </SectionCard>

    <RecommendationSnapshot :snapshot="recommendation.healthSnapshot" />

    <p class="rec-disclaimer">
      本页面提供的是健康管理与运动安全提示，不是医学诊断。任何风险等级都不代表已确认你适合运动。
    </p>
  </div>
</template>

<style scoped>
.recommendation-view {
  display: flex;
  flex-direction: column;
  gap: var(--sp-4);
  min-width: 0;
}

.result-banner {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 13px 16px;
  border: 1px solid var(--state-info-border);
  border-left-width: 4px;
  border-radius: var(--radius-md);
  background: var(--state-info-soft);
  color: var(--state-info-strong);
}

.result-banner.is-warning {
  border-color: var(--state-warning-border);
  border-left-color: var(--state-warning);
  background: var(--state-warning-soft);
  color: var(--state-warning-strong);
}

.result-banner__body {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.result-banner__title {
  font-size: var(--fs-13);
  font-weight: 650;
  line-height: var(--lh-normal);
}

.result-banner__desc {
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  opacity: 0.95;
}

.result-banner__meta {
  margin-top: 2px;
  font-size: var(--fs-12);
  font-weight: 600;
  opacity: 0.9;
}

.summary-head {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.summary-head__time {
  margin-left: auto;
  font-size: var(--fs-12);
  color: var(--neutral-400);
}

.summary-text {
  margin-top: 12px;
  font-size: var(--fs-15);
  line-height: var(--lh-relaxed);
  color: var(--neutral-800);
  overflow-wrap: anywhere;
}

.meta-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  gap: 12px 20px;
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px solid var(--neutral-border);
}

.meta-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.meta-item__label {
  font-size: var(--fs-11);
  letter-spacing: 0.02em;
  color: var(--neutral-400);
}

.meta-item__value {
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-800);
  line-height: var(--lh-normal);
  overflow-wrap: anywhere;
}

.draft-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-top: 16px;
  padding: 14px;
  border: 1px solid var(--state-info-border);
  border-radius: var(--radius-md);
  background: var(--state-info-soft);
}

.draft-panel__title {
  font-size: var(--fs-13);
  font-weight: 650;
  color: var(--state-info-strong);
}

.draft-panel__desc {
  margin-top: 3px;
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

.draft-panel__expiry {
  margin-top: 6px;
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--state-warning-strong);
}

.draft-panel__actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.warning-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.warning-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid var(--neutral-border);
  border-left: 3px solid var(--state-info);
  border-radius: var(--radius-sm);
  background: var(--neutral-25);
}

.warning-item.is-warning {
  border-left-color: var(--state-warning);
  background: var(--state-warning-soft);
}

.warning-item.is-danger {
  border-left-color: var(--state-danger);
  background: var(--state-danger-soft);
}

.warning-item__message {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-700);
  overflow-wrap: anywhere;
}

.rec-disclaimer {
  padding: 12px 16px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-25);
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-500);
}

@media (max-width: 560px) {
  .summary-head__time {
    margin-left: 0;
    width: 100%;
  }

  .draft-panel__actions :deep(.el-button) {
    flex: 1 1 100%;
    margin-left: 0;
  }
}
</style>
