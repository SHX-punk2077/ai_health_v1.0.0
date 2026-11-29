<script setup lang="ts">
import type { Component } from 'vue'
import { useRouter } from 'vue-router'
import { Tickets, User } from '@element-plus/icons-vue'

export type HealthTabValue = 'profile' | 'records'

interface HealthTabItem {
  value: HealthTabValue
  label: string
  icon: Component
}

const props = defineProps<{ active: HealthTabValue }>()

const router = useRouter()

const tabs: HealthTabItem[] = [
  { value: 'profile', label: '健康档案', icon: User },
  { value: 'records', label: '健康记录', icon: Tickets },
]

function selectTab(value: HealthTabValue): void {
  if (value === props.active) return
  // 使用 replace 同步查询参数，避免在浏览器历史中堆积标签切换记录。
  void router.replace(
    value === 'profile'
      ? { path: '/health/profile' }
      : { path: '/health/profile', query: { tab: 'records' } },
  )
}
</script>

<template>
  <nav class="health-tabs" role="tablist" aria-label="健康数据视图切换">
    <button
      v-for="tab in tabs"
      :key="tab.value"
      type="button"
      role="tab"
      class="health-tabs__item"
      :class="{ 'is-active': tab.value === active }"
      :aria-selected="tab.value === active"
      @click="selectTab(tab.value)"
    >
      <el-icon class="health-tabs__icon" aria-hidden="true"><component :is="tab.icon" /></el-icon>
      <span>{{ tab.label }}</span>
    </button>
  </nav>
</template>

<style scoped>
.health-tabs {
  display: inline-flex;
  align-items: center;
  gap: var(--sp-1);
  max-width: 100%;
  padding: 4px;
  background: var(--brand-sage-50);
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-pill);
}

.health-tabs__item {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--sp-2);
  min-height: 34px;
  padding: 0 var(--sp-4);
  border: 0;
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--neutral-500);
  font-family: inherit;
  font-size: var(--fs-13);
  font-weight: 600;
  line-height: var(--lh-tight);
  cursor: pointer;
  transition:
    color var(--dur-fast) var(--ease-out),
    background-color var(--dur-fast) var(--ease-out),
    box-shadow var(--dur-fast) var(--ease-out);
}

.health-tabs__item:hover {
  color: var(--neutral-800);
  background: rgba(255, 255, 255, 0.6);
}

.health-tabs__item.is-active {
  color: var(--brand-forest-700);
  background: var(--neutral-0);
  box-shadow: var(--shadow-xs);
}

.health-tabs__item:focus-visible {
  outline: none;
  box-shadow: var(--ring-focus);
}

.health-tabs__icon {
  font-size: var(--fs-14);
}

@media (max-width: 560px) {
  .health-tabs {
    display: flex;
    width: 100%;
  }

  .health-tabs__item {
    flex: 1;
    padding: 0 var(--sp-2);
  }
}
</style>
