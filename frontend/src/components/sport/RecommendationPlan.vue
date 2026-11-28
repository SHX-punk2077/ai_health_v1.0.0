<script setup lang="ts">
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import type { SportPlanItem } from '@/types/sport'

withDefaults(defineProps<{ items?: SportPlanItem[] }>(), { items: () => [] })
</script>

<template>
  <SectionCard
    title="本次运动计划"
    subtitle="仅在未发现已识别风险且服务端生成计划时展示；运动过程中如有不适，请立即停止并咨询专业人员。"
  >
    <div v-if="items.length" class="plan-list">
      <article v-for="(item, index) in items" :key="item.typeId + '-' + index" class="plan-item">
        <header class="plan-item__head">
          <span class="plan-item__index num">{{ String(index + 1).padStart(2, '0') }}</span>
          <div class="plan-item__title-group">
            <h3 class="plan-item__title">{{ item.typeName }}</h3>
            <div class="plan-item__meta">
              <span class="plan-item__meta-item">
                <span class="plan-item__meta-label">单次时长</span>
                <span class="num">{{ item.durationMinutes }}</span> 分钟
              </span>
              <span class="plan-item__meta-item">
                <span class="plan-item__meta-label">每周</span>
                <span class="num">{{ item.weeklyFrequency }}</span> 天
              </span>
              <span v-if="item.intensity" class="plan-item__meta-item">
                <span class="plan-item__meta-label">强度</span>{{ item.intensity }}
              </span>
            </div>
          </div>
        </header>

        <p class="plan-item__content">{{ item.content }}</p>

        <div v-if="item.precautions && item.precautions.length" class="plan-item__precautions">
          <p class="plan-item__precautions-title">注意事项</p>
          <ul class="plan-item__precautions-list">
            <li v-for="(precaution, precautionIndex) in item.precautions" :key="precautionIndex">
              {{ precaution }}
            </li>
          </ul>
        </div>
      </article>
    </div>

    <EmptyState v-else compact title="本次未生成可展示的运动计划，请以风险提示为准" />
  </SectionCard>
</template>

<style scoped>
.plan-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.plan-item {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 16px 18px 16px 20px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-0);
  box-shadow: var(--shadow-xs);
  overflow: hidden;
}

.plan-item::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: 3px;
  background: var(--brand-teal-600);
}

.plan-item__head {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  min-width: 0;
}

.plan-item__index {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 34px;
  height: 34px;
  border-radius: var(--radius-sm);
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
  font-size: var(--fs-13);
  font-weight: 650;
}

.plan-item__title-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.plan-item__title {
  font-size: var(--fs-16);
  font-weight: 650;
  color: var(--neutral-900);
  line-height: var(--lh-normal);
}

.plan-item__meta {
  display: flex;
  align-items: center;
  gap: 6px 14px;
  flex-wrap: wrap;
  font-size: var(--fs-12);
  color: var(--neutral-600);
}

.plan-item__meta-item {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
}

.plan-item__meta-label {
  color: var(--neutral-400);
}

.plan-item__content {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-700);
}

.plan-item__precautions {
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--brand-sage-50);
}

.plan-item__precautions-title {
  font-size: var(--fs-12);
  font-weight: 650;
  color: var(--brand-forest-700);
  margin-bottom: 4px;
}

.plan-item__precautions-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding-left: 18px;
  list-style: disc;
}

.plan-item__precautions-list li {
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

@media (max-width: 560px) {
  .plan-item {
    padding: 14px 14px 14px 16px;
  }

  .plan-item__head {
    gap: 10px;
  }
}
</style>
