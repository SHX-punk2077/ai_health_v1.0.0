<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { EditPen, Lock, Plus, Refresh, User } from '@element-plus/icons-vue'
import { createProfile, getProfile, getSummary, updateProfile } from '@/api/health'
import type { HealthProfile, HealthProfileInput, HealthSummary } from '@/types/api'
import {
  HEALTH_DRINKING_OPTIONS,
  HEALTH_EXERCISE_OPTIONS,
  HEALTH_GENDER_OPTIONS,
  HEALTH_SMOKING_OPTIONS,
  displayHealthValue,
  healthEnumLabel,
} from '@/utils/health'
import { fmtDateTime } from '@/utils/format'
import { useUserStore } from '@/stores/user'
import PageHeader from '@/components/ui/PageHeader.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import StatCard from '@/components/ui/StatCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import HealthTabs from '@/components/health/HealthTabs.vue'
import TrendPanel from '@/components/health/TrendPanel.vue'
import ProfileEditDialog from '@/components/health/ProfileEditDialog.vue'

interface TrendPanelExpose {
  reload: () => Promise<void>
}

interface SummaryMetric {
  label: string
  value: string | number | null
  unit: string
  sourceLabel?: string
  measuredAt?: string
}

interface ProfileField {
  label: string
  value: string
  wide?: boolean
}

interface ProfileGroup {
  title: string
  fields: ProfileField[]
}

const userStore = useUserStore()

const profile = ref<HealthProfile | null>(null)
const summary = ref<HealthSummary | null>(null)
const profileLoading = ref(false)
const summaryLoading = ref(false)
const profileError = ref(false)
const summaryError = ref(false)
const profileDialog = ref(false)
const savingProfile = ref(false)
const trendRef = ref<TrendPanelExpose | null>(null)

let requestGeneration = 0
let disposed = false

const profileExists = computed(() => profile.value !== null)
const refreshing = computed(() => profileLoading.value || summaryLoading.value)
const canEditProfile = computed(() => !profileLoading.value && !(profileError.value && !profile.value))

const profileUpdatedAt = computed(() => (profile.value ? fmtDateTime(profile.value.updatedAt) : ''))

function sourceLabel(source: string | null | undefined): string | undefined {
  if (source === 'profile') return '来自档案'
  if (source === 'record') return '来自健康记录'
  if (source === 'record+profile') return '记录 + 档案'
  return undefined
}

function bloodPressureText(systolic: number | null, diastolic: number | null): string {
  if (systolic === null && diastolic === null) return '未记录'
  return `${displayHealthValue(systolic)}/${displayHealthValue(diastolic)} mmHg`
}

const summaryMetrics = computed<SummaryMetric[]>(() => {
  const data = summary.value
  if (!data) return []
  const systolicValue =
    data.latestSystolicPressure == null || data.latestDiastolicPressure == null
      ? null
      : `${data.latestSystolicPressure}/${data.latestDiastolicPressure}`
  return [
    {
      label: 'BMI',
      value: data.bmi,
      unit: '',
      sourceLabel: sourceLabel(data.bmiSource),
      measuredAt: data.measuredAt?.weightKg,
    },
    {
      label: '身高',
      value: data.latestHeight,
      unit: 'cm',
      sourceLabel: sourceLabel(data.sources?.heightCm),
      measuredAt: data.measuredAt?.heightCm,
    },
    {
      label: '体重',
      value: data.latestWeight,
      unit: 'kg',
      sourceLabel: sourceLabel(data.sources?.weightKg),
      measuredAt: data.measuredAt?.weightKg,
    },
    {
      label: '血压',
      value: systolicValue,
      unit: 'mmHg',
      sourceLabel: sourceLabel(data.sources?.systolicPressure),
      measuredAt: data.measuredAt?.systolicPressure,
    },
    {
      label: '血糖',
      value: data.latestBloodSugar,
      unit: 'mmol/L',
      sourceLabel: sourceLabel(data.sources?.bloodSugarMmol),
      measuredAt: data.measuredAt?.bloodSugarMmol,
    },
    {
      label: '心率',
      value: data.latestHeartRate,
      unit: 'bpm',
      sourceLabel: sourceLabel(data.sources?.heartRate),
      measuredAt: data.measuredAt?.heartRate,
    },
    {
      label: '睡眠时长',
      value: data.latestSleepDurationHours,
      unit: 'h',
      sourceLabel: sourceLabel(data.sources?.sleepDurationHours),
      measuredAt: data.measuredAt?.sleepDurationHours,
    },
  ]
})

const profileGroups = computed<ProfileGroup[]>(() => {
  const data = profile.value
  if (!data) return []
  return [
    {
      title: '基本资料',
      fields: [
        { label: '姓名', value: displayHealthValue(data.realName) },
        { label: '年龄', value: displayHealthValue(data.age, '岁') },
        { label: '出生日期', value: data.birthDate ? data.birthDate.slice(0, 10) : '未记录' },
        { label: '性别', value: healthEnumLabel(data.gender, HEALTH_GENDER_OPTIONS) },
      ],
    },
    {
      title: '身体指标',
      fields: [
        { label: '身高', value: displayHealthValue(data.heightCm, 'cm') },
        { label: '体重', value: displayHealthValue(data.weightKg, 'kg') },
        { label: 'BMI', value: displayHealthValue(data.bmi) },
        { label: '血压', value: bloodPressureText(data.systolicPressure, data.diastolicPressure) },
        { label: '血糖', value: displayHealthValue(data.bloodSugarMmol, 'mmol/L') },
        { label: '总胆固醇', value: displayHealthValue(data.totalCholesterolMmol, 'mmol/L') },
        { label: '心率', value: displayHealthValue(data.heartRate, 'bpm') },
        {
          label: '左/右眼视力',
          value: `${displayHealthValue(data.visionLeft)} / ${displayHealthValue(data.visionRight)}`,
        },
        { label: '睡眠时长', value: displayHealthValue(data.sleepDurationHours, '小时') },
        { label: '睡眠质量', value: displayHealthValue(data.sleepQuality) },
      ],
    },
    {
      title: '生活方式与病史',
      fields: [
        { label: '吸烟情况', value: healthEnumLabel(data.smokingStatus, HEALTH_SMOKING_OPTIONS) },
        { label: '饮酒情况', value: healthEnumLabel(data.drinkingStatus, HEALTH_DRINKING_OPTIONS) },
        { label: '运动习惯', value: healthEnumLabel(data.exerciseHabit, HEALTH_EXERCISE_OPTIONS) },
        { label: '每日饮水量', value: displayHealthValue(data.dailyWaterMl, 'ml') },
        { label: '饮食偏好', value: displayHealthValue(data.foodPreferences), wide: true },
        { label: '既往病史', value: displayHealthValue(data.medicalHistory), wide: true },
        { label: '过敏史', value: displayHealthValue(data.allergyHistory), wide: true },
      ],
    },
  ]
})

async function loadProfile(generation = requestGeneration): Promise<void> {
  const accountId = userStore.user?.id
  profileLoading.value = true
  profileError.value = false
  try {
    const result = await getProfile({ silent: true })
    if (generation !== requestGeneration || disposed || accountId !== userStore.user?.id) return
    profile.value = result
  } catch {
    if (generation === requestGeneration && !disposed) profileError.value = true
  } finally {
    if (generation === requestGeneration) profileLoading.value = false
  }
}

async function loadSummary(generation = requestGeneration): Promise<void> {
  const accountId = userStore.user?.id
  summaryLoading.value = true
  summaryError.value = false
  try {
    const result = await getSummary({ silent: true })
    if (generation !== requestGeneration || disposed || accountId !== userStore.user?.id) return
    summary.value = result
  } catch {
    if (generation === requestGeneration && !disposed) summaryError.value = true
  } finally {
    if (generation === requestGeneration) summaryLoading.value = false
  }
}

async function refreshAll(): Promise<void> {
  const generation = ++requestGeneration
  await Promise.allSettled([
    loadProfile(generation),
    loadSummary(generation),
    trendRef.value ? trendRef.value.reload() : Promise.resolve(),
  ])
}

function openProfileDialog(): void {
  if (!canEditProfile.value) return
  profileDialog.value = true
}

async function saveProfile(payload: HealthProfileInput): Promise<void> {
  if (savingProfile.value) return
  if (!profileExists.value && profileError.value) {
    ElMessage.warning('当前无法确认是否已有健康档案，请先刷新后再保存')
    return
  }
  const accountId = userStore.user?.id
  const creating = !profileExists.value
  savingProfile.value = true
  try {
    const saved = creating ? await createProfile(payload) : await updateProfile(payload)
    if (accountId !== userStore.user?.id) return
    profile.value = saved
    profileError.value = false
    profileDialog.value = false
    ElMessage.success(creating ? '健康档案已创建' : '健康档案已保存')
    await Promise.allSettled([
      loadProfile(),
      loadSummary(),
      trendRef.value ? trendRef.value.reload() : Promise.resolve(),
    ])
  } catch {
    // 失败提示由请求拦截器统一给出，这里保留弹窗以便用户修改后重试。
  } finally {
    savingProfile.value = false
  }
}

watch(
  () => userStore.user?.id,
  () => {
    requestGeneration++
    profile.value = null
    summary.value = null
    profileError.value = false
    summaryError.value = false
    if (!disposed && userStore.user?.id) void refreshAll()
  },
)

onMounted(() => {
  void refreshAll()
})

onBeforeUnmount(() => {
  disposed = true
  requestGeneration++
})
</script>

<template>
  <div class="profile-panel">
    <PageHeader
      eyebrow="个人健康"
      title="健康档案"
      description="健康数据仅用于个人健康管理，以及你在授权后发起的 AI 咨询。"
    >
      <template #actions>
        <div class="header-actions">
          <el-button :icon="Refresh" :loading="refreshing" :disabled="refreshing" @click="refreshAll">
            刷新数据
          </el-button>
          <el-button
            type="primary"
            :icon="profileExists ? EditPen : Plus"
            :disabled="!canEditProfile"
            @click="openProfileDialog"
          >
            {{ profileExists ? '编辑档案' : '创建档案' }}
          </el-button>
        </div>
      </template>
    </PageHeader>

    <HealthTabs active="profile" />

    <div class="privacy-strip">
      <el-icon class="privacy-strip__icon" aria-hidden="true"><Lock /></el-icon>
      <div class="privacy-strip__text">
        <p class="privacy-strip__title">健康数据默认不进入 AI 咨询</p>
        <p class="privacy-strip__desc">
          个人健康数据仅用于本人健康管理；每次向问安发起个人健康咨询前，都需要你单独授权。健康建议仅供参考，不能替代医生诊断。
        </p>
      </div>
      <StatusIndicator label="仅本人可见" tone="info" />
    </div>

    <SectionCard
      tone="sage"
      title="最近指标"
      subtitle="来自健康记录的最新测量；缺少记录时使用档案数据，并在卡片上标注来源。"
    >
      <template #header>
        <span v-if="summary?.lastMeasuredAt" class="muted small num">
          最近测量 {{ fmtDateTime(summary.lastMeasuredAt) }}
        </span>
      </template>

      <LoadingState v-if="summaryLoading && !summary" compact text="正在加载健康概览" :rows="2" />
      <ErrorState
        v-else-if="summaryError && !summary"
        compact
        title="健康概览加载失败"
        description="档案与记录数据不受影响，请检查网络后重试。"
        @retry="loadSummary()"
      />
      <template v-else>
        <p v-if="summaryError" class="inline-warning">
          概览更新失败，以下为上次加载的数据。
          <el-button link type="primary" @click="loadSummary()">重试</el-button>
        </p>
        <div class="metric-grid">
          <StatCard
            v-for="metric in summaryMetrics"
            :key="metric.label"
            :label="metric.label"
            :value="metric.value"
            :unit="metric.unit"
            :source-label="metric.sourceLabel"
            :hint="metric.measuredAt ? `更新于 ${fmtDateTime(metric.measuredAt)}` : undefined"
          />
        </div>
        <p class="overview-note">BMI 仅由身高与体重计算，是单一指标，不代表整体健康状况。</p>
      </template>
    </SectionCard>

    <div class="app-grid profile-layout">
      <div class="profile-layout__main">
        <SectionCard title="档案信息" subtitle="档案是当前资料快照；健康记录是独立的历史测量。">
          <template #header>
            <span v-if="profile" class="muted small">更新于 {{ profileUpdatedAt }}</span>
          </template>

          <LoadingState v-if="profileLoading && !profile" text="正在加载健康档案" :rows="4" />
          <ErrorState
            v-else-if="profileError && !profile"
            title="健康档案加载失败"
            description="请检查网络连接后重试。"
            @retry="loadProfile()"
          />
          <EmptyState
            v-else-if="!profile"
            title="尚未创建健康档案"
            description="创建档案后可补全健康记录中缺失的基础指标，也便于在授权后获得更贴合的个人健康参考。"
            :icon="User"
          >
            <el-button type="primary" :icon="Plus" @click="openProfileDialog">创建我的档案</el-button>
          </EmptyState>
          <template v-else>
            <p v-if="profileError" class="inline-warning">
              档案更新失败，以下为上次加载的数据。
              <el-button link type="primary" @click="loadProfile()">重试</el-button>
            </p>
            <section v-for="group in profileGroups" :key="group.title" class="profile-group">
              <h3 class="profile-group__title">{{ group.title }}</h3>
              <dl class="profile-fields">
                <div
                  v-for="field in group.fields"
                  :key="field.label"
                  class="profile-field"
                  :class="{ 'is-wide': field.wide }"
                >
                  <dt>{{ field.label }}</dt>
                  <dd>{{ field.value }}</dd>
                </div>
              </dl>
            </section>
          </template>
        </SectionCard>
      </div>

      <div class="profile-layout__aside">
        <TrendPanel ref="trendRef" />
      </div>
    </div>

    <ProfileEditDialog
      v-model="profileDialog"
      :profile="profile"
      :saving="savingProfile"
      @submit="saveProfile"
    />
  </div>
</template>

<style scoped>
.profile-panel {
  display: flex;
  flex-direction: column;
  gap: var(--sp-5);
  min-width: 0;
}

.header-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--sp-2);
}

.privacy-strip {
  display: flex;
  align-items: flex-start;
  gap: var(--sp-3);
  padding: var(--sp-4);
  background: var(--brand-sage-50);
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-lg);
}

.privacy-strip__icon {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border-radius: var(--radius-pill);
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
  font-size: var(--fs-16);
}

.privacy-strip__text {
  flex: 1;
  min-width: 0;
}

.privacy-strip__title {
  margin: 0 0 var(--sp-1);
  color: var(--brand-forest-800);
  font-size: var(--fs-13);
  font-weight: 600;
}

.privacy-strip__desc {
  margin: 0;
  color: var(--neutral-500);
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
}

.privacy-strip :deep(.status-indicator) {
  flex: none;
}

.metric-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--sp-3);
}

.overview-note {
  margin: var(--sp-3) 0 0;
  color: var(--neutral-400);
  font-size: var(--fs-12);
  line-height: var(--lh-normal);
}

.profile-layout {
  align-items: start;
}

.profile-layout__main {
  grid-column: span 8;
  min-width: 0;
}

.profile-layout__aside {
  grid-column: span 4;
  min-width: 0;
}

.profile-group + .profile-group {
  margin-top: var(--sp-4);
  padding-top: var(--sp-4);
  border-top: 1px solid var(--neutral-border);
}

.profile-group__title {
  margin: 0 0 var(--sp-3);
  color: var(--neutral-700);
  font-size: var(--fs-13);
  font-weight: 600;
}

.profile-fields {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--sp-3) var(--sp-4);
  margin: 0;
}

.profile-field {
  min-width: 0;
}

.profile-field dt {
  color: var(--neutral-500);
  font-size: var(--fs-12);
}

.profile-field dd {
  margin: var(--sp-1) 0 0;
  color: var(--neutral-800);
  font-size: var(--fs-13);
  line-height: var(--lh-normal);
  overflow-wrap: anywhere;
}

.profile-field.is-wide {
  grid-column: 1 / -1;
}

.inline-warning {
  display: flex;
  align-items: center;
  gap: var(--sp-1);
  margin: 0 0 var(--sp-3);
  color: var(--state-warning-strong);
  font-size: var(--fs-12);
}

@media (max-width: 1199px) {
  .metric-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 1024px) {
  .metric-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .profile-layout__main,
  .profile-layout__aside {
    grid-column: span 12;
  }

  .profile-fields {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 768px) {
  .profile-fields {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 560px) {
  .metric-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .profile-fields {
    grid-template-columns: minmax(0, 1fr);
  }

  .header-actions {
    flex-direction: column;
    width: 100%;
  }

  .header-actions :deep(.el-button) {
    width: 100%;
    margin-left: 0;
  }

  .privacy-strip {
    flex-wrap: wrap;
  }

  .privacy-strip :deep(.status-indicator) {
    margin-left: 46px;
  }
}
</style>
