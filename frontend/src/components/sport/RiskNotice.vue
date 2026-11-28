<script setup lang="ts">
import { computed } from 'vue'
import { sportRiskMeta } from '@/utils/sport'

type NoticeTone = 'success' | 'warning' | 'danger' | 'info'

const props = withDefaults(
  defineProps<{
    riskLevel: string
    seekMedicalAttention?: boolean
  }>(),
  { seekMedicalAttention: false },
)

const meta = computed(() => sportRiskMeta(props.riskLevel))

const tone = computed<NoticeTone>(() => {
  switch (props.riskLevel) {
    case 'low':
      return 'success'
    case 'medium':
      return 'warning'
    case 'high':
      return 'danger'
    default:
      return 'info'
  }
})

const isHigh = computed(() => props.riskLevel === 'high')
const isElevated = computed(() => props.riskLevel === 'high' || props.riskLevel === 'medium')

const ariaLive = computed<'assertive' | 'polite' | undefined>(() => {
  if (isHigh.value) return 'assertive'
  if (isElevated.value) return undefined
  return 'polite'
})

const mark = computed(() => {
  switch (props.riskLevel) {
    case 'low':
      return '✓'
    case 'high':
      return '!'
    case 'medium':
      return '!'
    default:
      return 'i'
  }
})
</script>

<template>
  <div
    :class="['risk-notice', 'is-' + tone, { 'is-high': isHigh }]"
    :role="isElevated ? 'alert' : 'status'"
    :aria-live="ariaLive"
  >
    <span class="risk-notice__mark" aria-hidden="true">{{ mark }}</span>
    <div class="risk-notice__body">
      <p class="risk-notice__title">{{ meta.title }}</p>
      <p class="risk-notice__desc">{{ meta.description }}</p>
      <p v-if="isHigh && props.seekMedicalAttention" class="risk-notice__action">
        如果症状正在发生或持续加重，请立即联系急救服务，不要先尝试运动测试。
      </p>
    </div>
  </div>
</template>

<style scoped>
.risk-notice {
  --notice-fg: var(--state-info-strong);
  --notice-bg: var(--state-info-soft);
  --notice-border: var(--state-info-border);

  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px 16px;
  border: 1px solid var(--notice-border);
  border-radius: var(--radius-md);
  background: var(--notice-bg);
  color: var(--notice-fg);
}

.risk-notice.is-success {
  --notice-fg: var(--state-success-strong);
  --notice-bg: var(--state-success-soft);
  --notice-border: var(--state-success-border);
}

.risk-notice.is-warning {
  --notice-fg: var(--state-warning-strong);
  --notice-bg: var(--state-warning-soft);
  --notice-border: var(--state-warning-border);
}

.risk-notice.is-danger {
  --notice-fg: var(--state-danger-strong);
  --notice-bg: var(--state-danger-soft);
  --notice-border: var(--state-danger-border);
}

.risk-notice.is-high {
  border-width: 1px 1px 1px 4px;
  box-shadow: var(--shadow-xs);
}

.risk-notice__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 22px;
  height: 22px;
  margin-top: 1px;
  border-radius: 50%;
  background: var(--notice-fg);
  color: var(--neutral-0);
  font-size: var(--fs-12);
  font-weight: 700;
  font-family: var(--font-number);
  line-height: 1;
}

.risk-notice__body {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.risk-notice__title {
  font-size: var(--fs-14);
  font-weight: 650;
  line-height: var(--lh-normal);
}

.risk-notice__desc {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  opacity: 0.92;
}

.risk-notice__action {
  margin-top: 4px;
  font-size: var(--fs-13);
  font-weight: 600;
  line-height: var(--lh-relaxed);
  color: var(--neutral-0);
  background: var(--state-danger-strong);
  border-radius: var(--radius-sm);
  padding: 6px 10px;
}

.risk-notice.is-high .risk-notice__action {
  color: var(--state-danger-strong);
  background: var(--neutral-0);
  border: 1px solid var(--state-danger-border);
}
</style>
