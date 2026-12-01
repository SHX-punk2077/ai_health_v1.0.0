<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { TrendCharts } from '@element-plus/icons-vue'
import { getTrend } from '@/api/health'
import type { HealthTrend, HealthTrendPoint } from '@/types/api'
import { useUserStore } from '@/stores/user'
import { HEALTH_METRIC_OPTIONS, daysAgo, today, trendRangeMessage } from '@/utils/health'
import { fmtDateTime } from '@/utils/format'
import SectionCard from '@/components/ui/SectionCard.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import TrendChart from '@/components/ui/TrendChart.vue'

const userStore = useUserStore()

const metric = ref('weightKg')
const granularity = ref<'day' | 'week' | 'month'>('day')
const startDate = ref(daysAgo(90))
const endDate = ref(today())

const trend = ref<HealthTrend | null>(null)
const trendLoading = ref(false)
const trendError = ref(false)

let requestGeneration = 0
let disposed = false

const GRANULARITY_LABELS: Record<string, string> = {
  day: '按日',
  week: '按周',
  month: '按月',
}

const granularityLabel = computed(() => GRANULARITY_LABELS[granularity.value] ?? granularity.value)

const chartPoints = computed(() =>
  (trend.value?.points ?? []).map((point: HealthTrendPoint) => ({
    label: point.time,
    value: Number(point.value),
  })),
)

const singlePoint = computed<HealthTrendPoint | null>(() => {
  const points = trend.value?.points
  if (!points || points.length !== 1) return null
  return points[0]
})

function formatPointValue(point: HealthTrendPoint): string {
  const unit = trend.value?.unit ?? ''
  return unit ? `${point.value} ${unit}` : point.value
}

async function loadTrend(): Promise<void> {
  const rangeMessage = trendRangeMessage(startDate.value, endDate.value)
  if (rangeMessage) {
    trendError.value = true
    ElMessage.warning(rangeMessage)
    return
  }
  const generation = ++requestGeneration
  const accountId = userStore.user?.id
  trendLoading.value = true
  trendError.value = false
  try {
    const result = await getTrend(
      {
        metric: metric.value,
        granularity: granularity.value,
        startDate: startDate.value,
        endDate: endDate.value,
      },
      { silent: true },
    )
    if (generation !== requestGeneration || disposed || accountId !== userStore.user?.id) return
    trend.value = result
  } catch {
    if (generation === requestGeneration && !disposed) trendError.value = true
  } finally {
    if (generation === requestGeneration) trendLoading.value = false
  }
}

function reload(): Promise<void> {
  return loadTrend()
}

defineExpose({ reload })

watch([metric, granularity], () => {
  if (!disposed) void loadTrend()
})

watch(
  () => userStore.user?.id,
  () => {
    requestGeneration++
    trend.value = null
    trendError.value = false
    if (!disposed && userStore.user?.id) void loadTrend()
  },
)

onBeforeUnmount(() => {
  disposed = true
  requestGeneration++
})
</script>

<template>
  <SectionCard title="指标趋势" subtitle="查看单个指标随时间的聚合变化，不生成诊断结论。">
    <div class="trend-controls">
      <label class="trend-field">
        <span class="trend-field__label">指标</span>
        <el-select v-model="metric" aria-label="趋势指标">
          <el-option
            v-for="option in HEALTH_METRIC_OPTIONS"
            :key="option.value"
            :label="option.label"
            :value="option.value"
          />
        </el-select>
      </label>
      <label class="trend-field">
        <span class="trend-field__label">聚合粒度</span>
        <el-select v-model="granularity" aria-label="聚合粒度">
          <el-option label="按日" value="day" />
          <el-option label="按周" value="week" />
          <el-option label="按月" value="month" />
        </el-select>
      </label>
      <div class="trend-dates">
        <label class="trend-field">
          <span class="trend-field__label">开始日期</span>
          <el-date-picker
            v-model="startDate"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="开始日期"
            aria-label="趋势开始日期"
            style="width: 100%"
          />
        </label>
        <label class="trend-field">
          <span class="trend-field__label">结束日期</span>
          <el-date-picker
            v-model="endDate"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="结束日期"
            aria-label="趋势结束日期"
            style="width: 100%"
          />
        </label>
      </div>
      <el-button type="primary" class="trend-query" :loading="trendLoading" @click="loadTrend">
        查询趋势
      </el-button>
    </div>

    <div class="trend-body">
      <LoadingState v-if="trendLoading && !trend" compact text="正在加载趋势数据" :rows="3" />
      <ErrorState
        v-else-if="trendError && !trend"
        compact
        title="趋势加载失败"
        description="请检查网络连接后重试。"
        @retry="loadTrend"
      />
      <template v-else-if="trend">
        <p v-if="trendError" class="trend-inline-error">
          趋势更新失败，以下为上次查询结果。
          <el-button link type="primary" @click="loadTrend">重试</el-button>
        </p>
        <p v-else-if="trendLoading" class="trend-updating">正在更新趋势…</p>

        <template v-if="trend.points.length === 0">
          <EmptyState
            compact
            title="暂无趋势数据"
            description="所选时间范围内暂无该指标记录。"
            :icon="TrendCharts"
          />
        </template>

        <div v-else-if="singlePoint" class="single-point">
          <p class="single-point__value num">{{ formatPointValue(singlePoint) }}</p>
          <p class="single-point__time">
            测量时间 {{ fmtDateTime(singlePoint.time) }} · 样本 {{ singlePoint.sampleCount }} 条
          </p>
          <StatusIndicator label="数据点不足" tone="warning" />
          <p class="single-point__note">数据点不足，暂无法形成趋势。继续记录该指标后即可查看变化曲线。</p>
        </div>

        <template v-else>
          <TrendChart
            :points="chartPoints"
            :unit="trend.unit"
            :height="220"
            :aria-label="`${trend.metricName}趋势图`"
          />
          <p class="trend-caption">
            {{ trend.metricName }} · {{ granularityLabel }}聚合 · {{ trend.startDate }} 至 {{ trend.endDate }}
          </p>
        </template>
      </template>
    </div>
  </SectionCard>
</template>

<style scoped>
.trend-controls {
  display: flex;
  flex-direction: column;
  gap: var(--sp-3);
}

.trend-field {
  display: flex;
  flex-direction: column;
  gap: var(--sp-1);
  min-width: 0;
}

.trend-field__label {
  color: var(--neutral-500);
  font-size: var(--fs-12);
  font-weight: 500;
}

.trend-dates {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--sp-2);
}

.trend-query {
  width: 100%;
}

.trend-body {
  margin-top: var(--sp-4);
  padding-top: var(--sp-4);
  border-top: 1px solid var(--neutral-border);
  min-width: 0;
}

.trend-inline-error {
  display: flex;
  align-items: center;
  gap: var(--sp-1);
  margin: 0 0 var(--sp-3);
  color: var(--state-warning-strong);
  font-size: var(--fs-12);
}

.trend-updating {
  margin: 0 0 var(--sp-2);
  color: var(--neutral-400);
  font-size: var(--fs-12);
}

.single-point {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--sp-2);
  padding: var(--sp-4);
  background: var(--brand-sage-50);
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
}

.single-point__value {
  margin: 0;
  color: var(--brand-forest-800);
  font-family: var(--font-number);
  font-size: var(--fs-24);
  font-weight: 600;
  line-height: var(--lh-tight);
}

.single-point__time {
  margin: 0;
  color: var(--neutral-500);
  font-size: var(--fs-12);
}

.single-point__note {
  margin: 0;
  color: var(--neutral-500);
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
}

.trend-caption {
  margin: var(--sp-3) 0 0;
  color: var(--neutral-500);
  font-size: var(--fs-12);
}

@media (max-width: 560px) {
  .trend-dates {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
