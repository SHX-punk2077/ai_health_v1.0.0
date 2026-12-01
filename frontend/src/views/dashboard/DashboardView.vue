<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ChatDotRound } from '@element-plus/icons-vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import StatCard from '@/components/ui/StatCard.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import TrendChart from '@/components/ui/TrendChart.vue'
import { createRecord, getSummary, getTrend, listRecords } from '@/api/health'
import QuickRecordDialog from '@/components/health/QuickRecordDialog.vue'
import type { HealthRecordPayload } from '@/utils/health'
import { getSportConfig, listRecommendations } from '@/api/sport'
import type { HealthRecord, HealthSummary, HealthTrend } from '@/types/api'
import type { SportConfig, SportRecommendationSummary } from '@/types/sport'
import { healthRecordCreateTarget } from '@/utils/ux-entries'
import { useUserStore } from '@/stores/user'
import { fmtDateTime } from '@/utils/format'
import { daysAgo, healthSourceLabel, today } from '@/utils/health'
import { sportGoalLabel, sportRiskMeta } from '@/utils/sport'

type IndicatorTone = 'success' | 'warning' | 'danger' | 'info' | 'neutral'

interface DashboardMetric {
  label: string
  value: string | number | null
  unit: string
  sourceLabel?: string
}

const router = useRouter()
const userStore = useUserStore()
const quickRecordVisible = ref(false)
const quickRecordMetric = ref<'weight' | 'bloodPressure' | 'heartRate'>('weight')
const quickRecordSaving = ref(false)

function openQuickRecord(metric: typeof quickRecordMetric.value): void {
  quickRecordMetric.value = metric
  quickRecordVisible.value = true
}

async function saveQuickRecord(payload: HealthRecordPayload): Promise<void> {
  if (quickRecordSaving.value) return
  quickRecordSaving.value = true
  try {
    await createRecord(payload)
    quickRecordVisible.value = false
    await Promise.all([loadSummary(), loadRecords(), loadTrend()])
  } catch {
    // 请求层负责展示可读错误；弹窗保留输入供用户修正后重试。
  } finally {
    quickRecordSaving.value = false
  }
}

/* ---------- 顶部问候 ---------- */
const now = new Date()
const dateLabel =
  now.getFullYear() + ' 年 ' + (now.getMonth() + 1) + ' 月 ' + now.getDate() + ' 日 · 周' +
  '日一二三四五六'[now.getDay()]

const displayName = computed(() => userStore.user?.nickname || userStore.user?.username || '')
const greeting = computed(() => {
  const hour = now.getHours()
  const prefix =
    hour < 5 ? '夜深了' : hour < 11 ? '早上好' : hour < 13 ? '中午好' : hour < 18 ? '下午好' : '晚上好'
  return displayName.value ? prefix + '，' + displayName.value : prefix
})

/* ---------- 关键指标 ---------- */
const summary = ref<HealthSummary | null>(null)
const summaryLoading = ref(true)
const summaryError = ref(false)

function sourceText(source?: string | null): string | undefined {
  if (!source) return undefined
  return source
    .split('+')
    .map((part) => (part === 'profile' ? '健康档案' : part === 'record' ? '健康记录' : part))
    .join(' + ')
}

const metrics = computed<DashboardMetric[]>(() => {
  const s = summary.value
  if (!s) return []
  const bloodPressure =
    s.latestSystolicPressure == null || s.latestDiastolicPressure == null
      ? null
      : s.latestSystolicPressure + '/' + s.latestDiastolicPressure
  return [
    { label: 'BMI', value: s.bmi, unit: '', sourceLabel: sourceText(s.bmiSource) },
    { label: '身高', value: s.latestHeight, unit: 'cm', sourceLabel: sourceText(s.sources?.heightCm) },
    { label: '体重', value: s.latestWeight, unit: 'kg', sourceLabel: sourceText(s.sources?.weightKg) },
    {
      label: '血糖',
      value: s.latestBloodSugar,
      unit: 'mmol/L',
      sourceLabel: sourceText(s.sources?.bloodSugarMmol),
    },
    {
      label: '血压',
      value: bloodPressure,
      unit: 'mmHg',
      sourceLabel: sourceText(s.sources?.systolicPressure),
    },
    { label: '心率', value: s.latestHeartRate, unit: 'bpm', sourceLabel: sourceText(s.sources?.heartRate) },
    {
      label: '睡眠时长',
      value: s.latestSleepDurationHours,
      unit: 'h',
      sourceLabel: sourceText(s.sources?.sleepDurationHours),
    },
  ]
})

/* ---------- 最近健康记录 ---------- */
const records = ref<HealthRecord[]>([])
const recordsLoading = ref(true)
const recordsError = ref(false)

function recordMetrics(record: HealthRecord): { label: string; value: string; unit: string }[] {
  const items: { label: string; value: string; unit: string }[] = []
  if (record.weightKg) items.push({ label: '体重', value: record.weightKg, unit: 'kg' })
  if (record.systolicPressure != null && record.diastolicPressure != null) {
    items.push({
      label: '血压',
      value: record.systolicPressure + '/' + record.diastolicPressure,
      unit: 'mmHg',
    })
  }
  if (record.bloodSugarMmol) items.push({ label: '血糖', value: record.bloodSugarMmol, unit: 'mmol/L' })
  if (record.heartRate != null) items.push({ label: '心率', value: String(record.heartRate), unit: 'bpm' })
  if (record.sleepDurationHours) {
    items.push({ label: '睡眠', value: record.sleepDurationHours, unit: 'h' })
  }
  return items.slice(0, 4)
}

/* ---------- 健康趋势 ---------- */
const TREND_METRICS = [
  { value: 'weightKg', label: '体重', unit: 'kg' },
  { value: 'heartRate', label: '心率', unit: 'bpm' },
  { value: 'bloodSugarMmol', label: '血糖', unit: 'mmol/L' },
  { value: 'sleepDurationHours', label: '睡眠时长', unit: 'h' },
]

const trendMetric = ref('weightKg')
const trend = ref<HealthTrend | null>(null)
const trendLoading = ref(true)
const trendError = ref(false)
let trendSequence = 0

const activeTrendUnit = computed(
  () => TREND_METRICS.find((item) => item.value === trendMetric.value)?.unit ?? '',
)
const activeTrendLabel = computed(
  () => TREND_METRICS.find((item) => item.value === trendMetric.value)?.label ?? '健康指标',
)
const trendPoints = computed(() =>
  (trend.value?.points ?? [])
    .map((point) => ({
      label: point.time.length >= 10 ? point.time.slice(5, 10) : point.time,
      value: Number(point.value),
    }))
    .filter((point) => Number.isFinite(point.value)),
)

/* ---------- 运动概览 ---------- */
const sportConfig = ref<SportConfig | null>(null)
const latestRecommendation = ref<SportRecommendationSummary | null>(null)
const sportLoading = ref(true)
const sportError = ref(false)

const latestRisk = computed(() =>
  latestRecommendation.value ? sportRiskMeta(latestRecommendation.value.riskLevel) : null,
)

const RISK_TONE: Record<string, IndicatorTone> = {
  success: 'success',
  warning: 'warning',
  danger: 'danger',
  info: 'neutral',
}

function riskTone(tagType: string): IndicatorTone {
  return RISK_TONE[tagType] ?? 'neutral'
}

/* ---------- 导航 ---------- */
function goRecords() {
  void router.push({ path: '/health/profile', query: { tab: 'records' } })
}

function goCreateFullRecord() {
  void router.push(healthRecordCreateTarget())
}

function goAdvice() {
  void router.push('/sport/advice')
}

function goSportConfig() {
  void router.push('/sport/config')
}

function goChat() {
  void router.push('/ai/chat')
}

/* ---------- 数据加载 ---------- */
async function loadSummary(): Promise<void> {
  summaryLoading.value = true
  summaryError.value = false
  try {
    summary.value = await getSummary({ silent: true })
  } catch {
    summaryError.value = true
  } finally {
    summaryLoading.value = false
  }
}

async function loadRecords(): Promise<void> {
  recordsLoading.value = true
  recordsError.value = false
  try {
    const page = await listRecords({ page: 1, pageSize: 5 }, { silent: true })
    records.value = page.list ?? []
  } catch {
    recordsError.value = true
  } finally {
    recordsLoading.value = false
  }
}

async function loadTrend(): Promise<void> {
  const sequence = ++trendSequence
  trendLoading.value = true
  trendError.value = false
  try {
    const data = await getTrend(
      {
        metric: trendMetric.value,
        startDate: daysAgo(90),
        endDate: today(),
        granularity: 'week',
        limit: 30,
      },
      { silent: true },
    )
    if (sequence === trendSequence) trend.value = data
  } catch {
    if (sequence === trendSequence) trendError.value = true
  } finally {
    if (sequence === trendSequence) trendLoading.value = false
  }
}

async function loadSport(): Promise<void> {
  sportLoading.value = true
  sportError.value = false
  try {
    const [config, page] = await Promise.all([
      getSportConfig({ silent: true }),
      listRecommendations({ page: 1, pageSize: 1 }, { silent: true }),
    ])
    sportConfig.value = config
    latestRecommendation.value = page.list?.[0] ?? null
  } catch {
    sportError.value = true
  } finally {
    sportLoading.value = false
  }
}

function selectTrendMetric(metric: string): void {
  if (trendMetric.value === metric) return
  trendMetric.value = metric
  void loadTrend()
}

onMounted(() => {
  void loadSummary()
  void loadRecords()
  void loadTrend()
  void loadSport()
})
</script>

<template>
  <div class="app-page dashboard">
    <PageHeader
      eyebrow="健康总览"
      :title="greeting"
      :description="dateLabel + '。这里汇总你最近的健康数据，全部来自健康档案与健康记录。'"
    >
      <template #actions>
        <el-button @click="goRecords">记录健康数据</el-button>
        <el-button type="primary" @click="goAdvice">生成运动建议</el-button>
      </template>
    </PageHeader>

    <SectionCard title="快速记录" subtitle="只需填写本次测量的数据和时间。">
      <div class="quick-entry-actions">
        <el-button type="primary" @click="openQuickRecord('weight')">记录体重</el-button>
        <el-button type="primary" plain @click="openQuickRecord('bloodPressure')">记录血压</el-button>
        <el-button type="primary" plain @click="openQuickRecord('heartRate')">记录心率</el-button>
        <el-button plain @click="goCreateFullRecord">其他指标 / 完整记录</el-button>
      </div>
    </SectionCard>

    <div class="app-grid dash-grid">
      <section class="dash-metrics" aria-labelledby="dash-metrics-title">
        <header class="dash-section-head">
          <div>
            <h2 id="dash-metrics-title" class="dash-section-head__title">关键健康指标</h2>
            <p class="dash-section-head__desc">
              {{ summary?.lastMeasuredAt ? '最近更新：' + fmtDateTime(summary.lastMeasuredAt) : '来自健康档案与最近一次健康记录' }}
            </p>
          </div>
          <router-link class="dash-link" to="/health/profile">查看健康档案 →</router-link>
        </header>

        <LoadingState v-if="summaryLoading && !summary" compact :rows="2" />
        <ErrorState v-else-if="summaryError" compact @retry="loadSummary" />
        <div v-else class="metric-grid">
          <StatCard v-for="metric in metrics.filter((item) => ['体重', '血压', '心率'].includes(item.label))" :key="metric.label" :label="metric.label" :value="metric.value" :unit="metric.unit" :source-label="metric.sourceLabel" />
          <p v-if="!metrics.some((item) => ['体重', '血压', '心率'].includes(item.label))" class="metric-empty">还没有体重、血压或心率记录，使用上方快捷入口开始记录。</p>
        </div>
      </section>

      <aside class="ai-panel" aria-labelledby="ai-panel-title">
        <div class="ai-panel__top">
          <span class="ai-panel__mark" aria-hidden="true"><ChatDotRound /></span>
          <span class="ai-panel__badge">问安</span>
        </div>
        <h2 id="ai-panel-title" class="ai-panel__title">有依据的健康问答</h2>
        <p class="ai-panel__desc">
          基于健康知识库回答问题，知识问答会标注引用来源；个人健康咨询需要你逐次授权。
        </p>
        <ul class="ai-panel__features">
          <li>
            <span>知识问答</span>
            <p>健康常识与生活方式问题，回答附带引用来源。</p>
          </li>
          <li>
            <span>个人健康咨询</span>
            <p>每次咨询单独授权，拒绝则不会读取个人健康数据。</p>
          </li>
          <li>
            <span>运动建议</span>
            <p>结合运动配置给出建议，需要你确认后才会保存。</p>
          </li>
        </ul>
        <el-button class="ai-panel__cta" @click="goChat">开始咨询</el-button>
        <p class="ai-panel__note">AI 回答仅供参考，不能替代医生诊断。</p>
      </aside>
    </div>

    <div class="app-grid dash-grid">
      <SectionCard
        class="dash-trend"
        title="健康趋势"
        subtitle="按周聚合最近 90 天记录，仅展示后端聚合结果，不代表诊断结论"
      >
        <template #header>
          <div class="trend-tabs" role="tablist" aria-label="趋势指标">
            <button
              v-for="item in TREND_METRICS"
              :key="item.value"
              type="button"
              role="tab"
              :aria-selected="trendMetric === item.value"
              :class="['trend-tabs__btn', { 'is-active': trendMetric === item.value }]"
              @click="selectTrendMetric(item.value)"
            >
              {{ item.label }}
            </button>
          </div>
        </template>

        <LoadingState v-if="trendLoading" compact :rows="2" text="正在加载趋势数据" />
        <ErrorState v-else-if="trendError" compact @retry="loadTrend" />
        <template v-else-if="trendPoints.length >= 2">
          <TrendChart
            :points="trendPoints"
            :unit="activeTrendUnit"
            :height="240"
            :aria-label="activeTrendLabel + '趋势图'"
          />
          <p class="trend-foot">
            数据区间 {{ trend?.startDate }} 至 {{ trend?.endDate }} · 共 {{ trend?.points.length }} 个数据点
          </p>
        </template>
        <EmptyState
          v-else-if="trendPoints.length === 1"
          compact
          title="暂无法形成趋势"
          :description="(trend?.metricName ?? '该指标') + '目前只有 1 个数据点，持续记录后可以看到变化趋势。'"
        >
          <el-button @click="goRecords">记录健康数据</el-button>
        </EmptyState>
        <EmptyState
          v-else
          compact
          title="暂无趋势数据"
          description="记录体重、心率等指标后，这里会按周展示最近 90 天的变化。"
        >
          <el-button type="primary" @click="goRecords">记录健康数据</el-button>
        </EmptyState>
      </SectionCard>

      <SectionCard
        class="dash-sport"
        title="运动概览"
        subtitle="运动配置与最近一次已确认建议"
        link-text="运动管理"
        to="/sport"
      >
        <LoadingState v-if="sportLoading" compact :rows="2" text="正在加载运动数据" />
        <ErrorState
          v-else-if="sportError"
          compact
          title="运动数据加载失败"
          description="运动服务暂时不可用，请稍后重试。"
          @retry="loadSport"
        />
        <template v-else>
          <dl v-if="sportConfig" class="sport-facts">
            <div>
              <dt>运动目标</dt>
              <dd>{{ sportGoalLabel(sportConfig.goal) }}</dd>
            </div>
            <div>
              <dt>每周目标</dt>
              <dd class="num">{{ sportConfig.weeklyTarget }}<em>次</em></dd>
            </div>
            <div>
              <dt>单次时长</dt>
              <dd class="num">{{ sportConfig.sessionMinutes }}<em>分钟</em></dd>
            </div>
          </dl>
          <EmptyState v-else compact title="尚未配置运动目标" description="完成运动配置后，可以生成个性化运动建议。">
            <el-button type="primary" @click="goSportConfig">去配置</el-button>
          </EmptyState>

          <div v-if="latestRecommendation && latestRisk" class="sport-latest">
            <div class="sport-latest__head">
              <span class="small muted">最近一次建议</span>
              <StatusIndicator :label="latestRisk.label" :tone="riskTone(latestRisk.tagType)" />
            </div>
            <p class="sport-latest__time faint small">{{ fmtDateTime(latestRecommendation.generatedAt) }}</p>
            <p class="sport-latest__summary">{{ latestRecommendation.summary }}</p>
            <router-link class="dash-link" to="/sport/history">查看建议历史 →</router-link>
          </div>
          <div v-else-if="sportConfig" class="sport-latest sport-latest--empty">
            <p class="small muted">还没有已确认的运动建议。</p>
            <el-button size="small" type="primary" @click="goAdvice">生成运动建议</el-button>
          </div>
        </template>
      </SectionCard>
    </div>

    <SectionCard
      title="最近健康记录"
      subtitle="最近 5 条健康记录，点击可进入完整记录列表"
      link-text="查看全部"
      class="dash-records"
    >
      <template #header>
        <el-button size="small" @click="goRecords">新增记录</el-button>
      </template>

      <LoadingState v-if="recordsLoading" compact :rows="3" text="正在加载健康记录" />
      <ErrorState v-else-if="recordsError" compact @retry="loadRecords" />
      <ul v-else-if="records.length" class="record-list">
        <li v-for="record in records" :key="record.id">
          <button type="button" class="record-row" @click="goRecords">
            <span class="record-row__time">
              <span class="num">{{ fmtDateTime(record.measuredAt) }}</span>
              <span class="record-row__source">{{ healthSourceLabel(record.source) }}</span>
            </span>
            <span class="record-row__metrics">
              <span v-for="item in recordMetrics(record)" :key="item.label" class="record-chip">
                <em>{{ item.label }}</em>
                <span class="num">{{ item.value }}</span>
                <i>{{ item.unit }}</i>
              </span>
              <span v-if="!recordMetrics(record).length" class="faint small">本次未填写指标</span>
            </span>
            <span class="record-row__arrow" aria-hidden="true">→</span>
          </button>
        </li>
      </ul>
      <EmptyState
        v-else
        compact
        title="暂无健康记录"
        description="记录体重、血压、心率等数据，逐步形成可追溯的健康档案。"
      >
        <el-button type="primary" @click="goRecords">记录第一条数据</el-button>
      </EmptyState>
    </SectionCard>
    <QuickRecordDialog v-model="quickRecordVisible" :metric="quickRecordMetric" :saving="quickRecordSaving" @submit="saveQuickRecord" />
  </div>
</template>

<style scoped>
/* ---------- 建档引导 ---------- */
.setup-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--sp-4);
  flex-wrap: wrap;
  padding: 16px 20px;
  border: 1px solid var(--brand-teal-100);
  border-left: 3px solid var(--brand-teal-600);
  border-radius: var(--radius-md);
  background: linear-gradient(90deg, var(--brand-sage-50), var(--neutral-0));
}
.setup-banner__text strong {
  display: block;
  font-size: var(--fs-14);
  color: var(--neutral-900);
}
.setup-banner__text p {
  margin-top: 2px;
  font-size: var(--fs-12);
  color: var(--neutral-500);
}

/* ---------- 两列网格 ---------- */
.dash-grid {
  align-items: stretch;
}
.dash-metrics {
  grid-column: span 8;
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}
.ai-panel {
  grid-column: span 4;
  min-width: 0;
}
.dash-trend {
  grid-column: span 8;
}
.dash-sport {
  grid-column: span 4;
}
.dash-records {
  width: 100%;
}
.quick-entry-actions { display: flex; flex-wrap: wrap; gap: 10px; }
.metric-empty { grid-column: 1 / -1; color: var(--neutral-500); font-size: var(--fs-13); }

/* ---------- 指标区 ---------- */
.dash-section-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--sp-3);
  flex-wrap: wrap;
  padding: 2px 2px 0;
}
.dash-section-head__title {
  font-size: var(--fs-16);
  font-weight: 650;
  color: var(--neutral-900);
}
.dash-section-head__desc {
  margin-top: 4px;
  font-size: var(--fs-12);
  color: var(--neutral-500);
}
.dash-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--brand-teal-700);
  white-space: nowrap;
}
.dash-link:hover {
  color: var(--brand-forest-700);
}
.metric-grid {
  display: grid;
  gap: 12px;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
}

/* ---------- AI 入口面板 ---------- */
.ai-panel {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 22px;
  border-radius: var(--radius-lg);
  color: var(--brand-on-dark-soft);
  background:
    radial-gradient(120% 90% at 100% 0%, var(--brand-panel-glow), transparent 58%),
    var(--brand-panel-gradient);
  box-shadow: var(--shadow-md);
  overflow: hidden;
}
.ai-panel::after {
  content: '';
  position: absolute;
  right: -46px;
  bottom: -60px;
  width: 190px;
  height: 190px;
  border-radius: 50%;
  border: 1px solid rgba(255, 255, 255, 0.12);
  pointer-events: none;
}
.ai-panel__top {
  display: flex;
  align-items: center;
  gap: 10px;
}
.ai-panel__mark > svg {
  width: 1em;
  height: 1em;
}
.ai-panel__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  font-size: 18px;
  color: var(--brand-on-dark);
  background: rgba(255, 255, 255, 0.12);
  border: 1px solid rgba(255, 255, 255, 0.16);
}
.ai-panel__badge {
  padding: 3px 10px;
  border-radius: var(--radius-pill);
  font-size: var(--fs-11);
  font-weight: 600;
  letter-spacing: 0.04em;
  color: var(--brand-on-dark-soft);
  background: rgba(255, 255, 255, 0.1);
  border: 1px solid rgba(255, 255, 255, 0.14);
}
.ai-panel__title {
  font-size: var(--fs-20);
  font-weight: 650;
  color: var(--brand-on-dark);
  letter-spacing: 0.01em;
}
.ai-panel__desc {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: rgba(236, 245, 240, 0.72);
}
.ai-panel__features {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-top: 2px;
}
.ai-panel__features li {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding-left: 12px;
  border-left: 2px solid rgba(255, 255, 255, 0.16);
}
.ai-panel__features span {
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--brand-on-dark);
}
.ai-panel__features p {
  font-size: var(--fs-12);
  line-height: 1.6;
  color: rgba(236, 245, 240, 0.62);
}
.ai-panel__cta.el-button {
  align-self: flex-start;
  margin-top: auto;
  --el-button-bg-color: var(--brand-on-dark);
  --el-button-border-color: var(--brand-on-dark);
  --el-button-text-color: var(--brand-forest-800);
  --el-button-hover-bg-color: var(--brand-sage-50);
  --el-button-hover-border-color: var(--brand-sage-50);
  --el-button-hover-text-color: var(--brand-forest-900);
  --el-button-active-bg-color: var(--brand-sage-100);
  --el-button-active-border-color: var(--brand-sage-100);
  height: 40px;
  padding: 0 20px;
  font-weight: 650;
}
.ai-panel__note {
  font-size: var(--fs-11);
  color: rgba(236, 245, 240, 0.5);
}

/* ---------- 趋势 ---------- */
.trend-tabs {
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  border-radius: var(--radius-pill);
  background: var(--neutral-50);
  border: 1px solid var(--neutral-border);
  flex-wrap: wrap;
}
.trend-tabs__btn {
  border: 0;
  padding: 5px 12px;
  border-radius: var(--radius-pill);
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--neutral-500);
  background: transparent;
  cursor: pointer;
  transition: background var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
}
.trend-tabs__btn:hover {
  color: var(--brand-forest-700);
}
.trend-tabs__btn.is-active {
  background: var(--neutral-0);
  color: var(--brand-forest-700);
  box-shadow: var(--shadow-xs);
}
.trend-foot {
  margin-top: 8px;
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

/* ---------- 运动概览 ---------- */
.sport-facts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin: 0;
}
.sport-facts div {
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--brand-sage-50);
  border: 1px solid var(--brand-sage-100);
}
.sport-facts dt {
  font-size: var(--fs-11);
  color: var(--neutral-500);
}
.sport-facts dd {
  margin: 3px 0 0;
  font-size: var(--fs-15);
  font-weight: 650;
  color: var(--neutral-900);
}
.sport-facts dd em {
  margin-left: 2px;
  font-style: normal;
  font-size: var(--fs-11);
  font-weight: 500;
  color: var(--neutral-500);
}
.sport-latest {
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px dashed var(--neutral-border);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.sport-latest__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.sport-latest__summary {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-700);
  display: -webkit-box;
  -webkit-line-clamp: 3;
  line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.sport-latest--empty {
  align-items: flex-start;
  gap: 10px;
}

/* ---------- 最近记录 ---------- */
.record-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.record-row {
  display: grid;
  grid-template-columns: minmax(140px, 210px) minmax(0, 1fr) 24px;
  align-items: center;
  gap: var(--sp-3);
  width: 100%;
  padding: 12px 10px;
  border: 0;
  border-radius: var(--radius-md);
  background: transparent;
  text-align: left;
  cursor: pointer;
  transition: background var(--dur-fast) var(--ease-out);
}
.record-row:hover {
  background: var(--brand-sage-50);
}
.record-row:focus-visible {
  outline: none;
  box-shadow: var(--ring-focus);
}
.record-row__time {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}
.record-row__time > .num {
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-800);
  font-variant-numeric: tabular-nums;
}
.record-row__source {
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  background: var(--neutral-50);
  border: 1px solid var(--neutral-border);
  font-size: var(--fs-11);
  color: var(--neutral-500);
}
.record-row__metrics {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-width: 0;
}
.record-chip {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
  padding: 3px 9px;
  border-radius: var(--radius-sm);
  background: var(--neutral-25);
  border: 1px solid var(--neutral-border);
  font-size: var(--fs-12);
  color: var(--neutral-800);
  font-variant-numeric: tabular-nums;
}
.record-chip em {
  font-style: normal;
  color: var(--neutral-500);
}
.record-chip i {
  font-style: normal;
  font-size: var(--fs-11);
  color: var(--neutral-400);
}
.record-row__arrow {
  color: var(--neutral-400);
  text-align: right;
}
.record-row:hover .record-row__arrow {
  color: var(--brand-teal-700);
}

/* ---------- 响应式 ---------- */
@media (max-width: 1100px) {
  .dash-metrics,
  .ai-panel,
  .dash-trend,
  .dash-sport {
    grid-column: span 12;
  }
  .ai-panel__cta.el-button {
    margin-top: 4px;
  }
}
@media (max-width: 720px) {
  .metric-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .sport-facts {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
  }
  .record-row {
    grid-template-columns: 1fr;
    gap: 8px;
    padding: 12px 8px;
  }
  .record-row__arrow {
    display: none;
  }
  .trend-tabs {
    width: 100%;
  }
}
@media (max-width: 480px) {
  .metric-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
  .sport-facts {
    grid-template-columns: 1fr;
  }
  .ai-panel {
    padding: 18px;
  }
}
</style>
