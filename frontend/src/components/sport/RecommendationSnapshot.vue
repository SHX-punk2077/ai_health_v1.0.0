<script setup lang="ts">
import { computed } from 'vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import { fmtDateTime } from '@/utils/format'
import { bmiSourceLabel, metricSourceLabel } from '@/utils/sport'
import type { SportRecommendationMetric, SportRecommendationSnapshot } from '@/types/sport'

const props = withDefaults(defineProps<{ snapshot?: SportRecommendationSnapshot }>(), {
  snapshot: undefined,
})

const metrics = computed<SportRecommendationMetric[]>(() =>
  Object.values(props.snapshot?.metrics ?? {}),
)
const bmi = computed(() => props.snapshot?.bmi ?? null)
const bmiSource = computed(() => props.snapshot?.bmiSource ?? '')
const hasProfileSource = computed(() => metrics.value.some((metric) => metric.source === 'profile'))
const hasData = computed(() => metrics.value.length > 0 || Boolean(bmi.value))
</script>

<template>
  <SectionCard
    title="本次使用的健康数据"
    subtitle="仅在生成时经你本次授权后读取，仅用于本次风险规则评估，不会写入公共知识库。"
  >
    <div v-if="hasData" class="snapshot">
      <p v-if="hasProfileSource" class="snapshot__note">
        标记为“健康档案信息”的指标来自健康档案，不是近期测量记录；其时间仅为档案更新时间。
      </p>

      <div class="metric-grid">
        <article
          v-for="(metric, index) in metrics"
          :key="metric.metric + '-' + index"
          class="metric-card"
        >
          <header class="metric-card__head">
            <span class="metric-card__name">{{ metric.name }}</span>
            <StatusIndicator
              :label="metricSourceLabel(metric.source)"
              :tone="metric.source === 'profile' ? 'warning' : 'info'"
            />
          </header>
          <p class="metric-card__value">
            <span class="num">{{ metric.value }}</span>
            <span v-if="metric.unit" class="metric-card__unit">{{ metric.unit }}</span>
          </p>
          <p class="metric-card__time">
            测量更新时间：
            <span class="num">{{ fmtDateTime(metric.measuredAt) }}</span>
          </p>
        </article>

        <article v-if="bmi" class="metric-card metric-card--bmi">
          <header class="metric-card__head">
            <span class="metric-card__name">BMI（仅展示，不参与风险分级）</span>
            <StatusIndicator
              v-if="bmiSource"
              :label="bmiSourceLabel(bmiSource)"
              :tone="bmiSource === 'profile' ? 'warning' : 'info'"
            />
          </header>
          <p class="metric-card__value">
            <span class="num">{{ bmi }}</span>
          </p>
          <p class="metric-card__time">该数值仅作展示，不作为风险分级依据。</p>
        </article>
      </div>
    </div>

    <EmptyState v-else compact title="本次未使用任何健康指标" />
  </SectionCard>
</template>

<style scoped>
.snapshot {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.snapshot__note {
  padding: 9px 12px;
  border: 1px solid var(--state-warning-border);
  border-radius: var(--radius-sm);
  background: var(--state-warning-soft);
  color: var(--state-warning-strong);
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
}

.metric-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 10px;
}

.metric-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 14px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-0);
}

.metric-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.metric-card__name {
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-600);
  line-height: var(--lh-normal);
}

.metric-card__value {
  display: flex;
  align-items: baseline;
  gap: 6px;
  font-family: var(--font-number);
  font-size: var(--fs-24);
  font-weight: 650;
  color: var(--neutral-900);
  font-variant-numeric: tabular-nums;
  line-height: 1.1;
  overflow-wrap: anywhere;
}

.metric-card__unit {
  font-family: var(--font-sans);
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--neutral-500);
}

.metric-card__time {
  font-size: var(--fs-11);
  line-height: var(--lh-relaxed);
  color: var(--neutral-400);
}
</style>
