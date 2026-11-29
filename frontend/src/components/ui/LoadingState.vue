<script setup lang="ts">
withDefaults(
  defineProps<{
    text?: string
    rows?: number
    compact?: boolean
  }>(),
  { text: '正在加载', rows: 3, compact: false },
)
</script>

<template>
  <div :class="['loading-state', { compact }]" role="status" aria-live="polite">
    <div class="loading-state__skeletons" aria-hidden="true">
      <span v-for="row in rows" :key="row" class="skeleton" :style="{ width: row % 3 === 0 ? '64%' : row % 2 === 0 ? '88%' : '100%' }" />
    </div>
    <p class="loading-state__text">{{ text }}</p>
  </div>
</template>

<style scoped>
.loading-state {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 18px 0;
}
.loading-state.compact {
  padding: 8px 0;
}
.loading-state__skeletons {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.loading-state__skeletons .skeleton {
  height: 14px;
}
.loading-state__text {
  font-size: var(--fs-12);
  color: var(--neutral-500);
}
</style>
