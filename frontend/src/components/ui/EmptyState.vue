<script setup lang="ts">
import type { Component } from 'vue'

withDefaults(
  defineProps<{
    title?: string
    description?: string
    icon?: Component
    compact?: boolean
  }>(),
  { title: '暂无数据', compact: false },
)
</script>

<template>
  <div :class="['empty-state', { compact }]">
    <span v-if="icon" class="empty-state__icon" aria-hidden="true">
      <component :is="icon" />
    </span>
    <p class="empty-state__title">{{ title }}</p>
    <p v-if="description" class="empty-state__desc">{{ description }}</p>
    <div v-if="$slots.default" class="empty-state__action">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 40px 20px;
  text-align: center;
  color: var(--neutral-500);
}
.empty-state.compact {
  padding: 24px 12px;
}
.empty-state__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  margin-bottom: 4px;
  border-radius: 14px;
  background: var(--brand-sage-100);
  color: var(--brand-forest-600);
  font-size: 22px;
}
.empty-state__title {
  font-size: var(--fs-14);
  font-weight: 600;
  color: var(--neutral-700);
}
.empty-state__desc {
  max-width: 380px;
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-500);
}
.empty-state__action {
  margin-top: 8px;
}
</style>
