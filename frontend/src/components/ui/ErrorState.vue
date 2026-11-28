<script setup lang="ts">
import { WarningFilled } from '@element-plus/icons-vue'

withDefaults(
  defineProps<{
    title?: string
    description?: string
    retryText?: string
    compact?: boolean
  }>(),
  {
    title: '加载失败',
    description: '请检查网络连接后重试。',
    retryText: '重新加载',
    compact: false,
  },
)

defineEmits<{ retry: [] }>()
</script>

<template>
  <div :class="['error-state', { compact }]" role="alert">
    <span class="error-state__icon" aria-hidden="true"><WarningFilled /></span>
    <div class="error-state__text">
      <p class="error-state__title">{{ title }}</p>
      <p class="error-state__desc">{{ description }}</p>
    </div>
    <el-button size="small" @click="$emit('retry')">{{ retryText }}</el-button>
  </div>
</template>

<style scoped>
.error-state {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 18px 18px;
  border: 1px solid var(--state-danger-border);
  border-radius: var(--radius-md);
  background: var(--state-danger-soft);
  color: var(--state-danger-strong);
}
.error-state.compact {
  padding: 12px 14px;
}
.error-state__icon {
  display: inline-flex;
  font-size: 20px;
  flex: 0 0 auto;
}
.error-state__icon > svg {
  width: 1em;
  height: 1em;
}
.error-state__text {
  flex: 1;
  min-width: 0;
}
.error-state__title {
  font-size: var(--fs-13);
  font-weight: 600;
}
.error-state__desc {
  margin-top: 2px;
  font-size: var(--fs-12);
  line-height: 1.6;
  color: var(--state-danger-strong);
  opacity: 0.85;
}
</style>
