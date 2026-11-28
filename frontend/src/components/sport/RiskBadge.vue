<script setup lang="ts">
import { computed } from 'vue'
import { sportRiskMeta } from '@/utils/sport'

type RiskTone = 'success' | 'warning' | 'danger' | 'neutral'

const props = withDefaults(
  defineProps<{
    level: string
    size?: 'small' | 'default' | 'large'
  }>(),
  { size: 'default' },
)

const meta = computed(() => sportRiskMeta(props.level))

const tone = computed<RiskTone>(() => {
  switch (props.level) {
    case 'low':
      return 'success'
    case 'medium':
      return 'warning'
    case 'high':
      return 'danger'
    default:
      return 'neutral'
  }
})
</script>

<template>
  <span :class="['risk-badge', 'is-' + tone, 'size-' + props.size]">
    <span class="risk-badge__dot" aria-hidden="true" />
    <span class="risk-badge__label">{{ meta.label }}</span>
  </span>
</template>

<style scoped>
.risk-badge {
  --badge-fg: var(--neutral-600);
  --badge-bg: var(--neutral-50);
  --badge-border: var(--neutral-border);

  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: 1px solid var(--badge-border);
  border-radius: var(--radius-pill);
  background: var(--badge-bg);
  color: var(--badge-fg);
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
}

.risk-badge.is-success {
  --badge-fg: var(--state-success-strong);
  --badge-bg: var(--state-success-soft);
  --badge-border: var(--state-success-border);
}

.risk-badge.is-warning {
  --badge-fg: var(--state-warning-strong);
  --badge-bg: var(--state-warning-soft);
  --badge-border: var(--state-warning-border);
}

.risk-badge.is-danger {
  --badge-fg: var(--state-danger-strong);
  --badge-bg: var(--state-danger-soft);
  --badge-border: var(--state-danger-border);
}

.risk-badge.size-small {
  gap: 5px;
  padding: 1px 8px;
  font-size: var(--fs-11);
}

.risk-badge.size-default {
  padding: 2px 10px;
  font-size: var(--fs-12);
}

.risk-badge.size-large {
  gap: 8px;
  padding: 5px 14px;
  font-size: var(--fs-14);
}

.risk-badge__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  flex: 0 0 auto;
}

.risk-badge.size-large .risk-badge__dot {
  width: 8px;
  height: 8px;
}
</style>
