<script setup lang="ts">
withDefaults(
  defineProps<{
    label: string
    tone?: 'success' | 'warning' | 'danger' | 'info' | 'neutral'
    dot?: boolean
  }>(),
  { tone: 'neutral', dot: true },
)
</script>

<template>
  <span :class="['status-indicator', 'tone-' + tone]">
    <span v-if="dot" class="status-indicator__dot" aria-hidden="true" />
    {{ label }}
  </span>
</template>

<style scoped>
.status-indicator {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 2px 10px;
  border-radius: var(--radius-pill);
  font-size: var(--fs-12);
  font-weight: 600;
  line-height: 1.6;
  white-space: nowrap;
}
.status-indicator__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}
.tone-neutral {
  background: var(--neutral-100);
  color: var(--neutral-600);
}
.tone-success {
  background: var(--state-success-soft);
  color: var(--state-success-strong);
}
.tone-warning {
  background: var(--state-warning-soft);
  color: var(--state-warning-strong);
}
.tone-danger {
  background: var(--state-danger-soft);
  color: var(--state-danger-strong);
}
.tone-info {
  background: var(--state-info-soft);
  color: var(--state-info-strong);
}
</style>
