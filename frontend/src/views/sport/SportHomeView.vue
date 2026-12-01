<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Aim, Calendar, MagicStick, Stopwatch, Tickets } from '@element-plus/icons-vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import StatCard from '@/components/ui/StatCard.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import RiskBadge from '@/components/sport/RiskBadge.vue'
import { getSportConfig, listRecommendations, listSportTypes } from '@/api/sport'
import { fmtDateTime } from '@/utils/format'
import {
  preferredTypeNames,
  sportExperienceLabel,
  sportGoalLabel,
  sportRiskMeta,
} from '@/utils/sport'
import type {
  SportConfig,
  SportRecommendationSummary,
  SportType,
} from '@/types/sport'

const router = useRouter()

const loading = ref(true)
const config = ref<SportConfig | null>(null)
const configError = ref('')
const latest = ref<SportRecommendationSummary | null>(null)
const latestTotal = ref(0)
const latestError = ref('')
const types = ref<SportType[]>([])
const typesError = ref('')

const preferredNames = computed(() => preferredTypeNames(config.value?.preferredTypeIds, types.value))
const goalLabel = computed(() => (config.value ? sportGoalLabel(config.value.goal) : ''))
const configUpdatedAt = computed(() => fmtDateTime(config.value?.updatedAt))
const latestMeta = computed(() => (latest.value ? sportRiskMeta(latest.value.riskLevel) : null))
const latestTime = computed(() => fmtDateTime(latest.value?.generatedAt))

async function load() {
  loading.value = true
  configError.value = ''
  latestError.value = ''
  typesError.value = ''

  const [configResult, latestResult, typesResult] = await Promise.allSettled([
    getSportConfig({ silent: true }),
    listRecommendations({ page: 1, pageSize: 1 }, { silent: true }),
    listSportTypes({ silent: true }),
  ])

  if (configResult.status === 'fulfilled') {
    config.value = configResult.value
  } else {
    config.value = null
    configError.value = '运动配置加载失败，无法确认你是否已经设置配置。'
  }

  if (latestResult.status === 'fulfilled') {
    latest.value = latestResult.value.list[0] ?? null
    latestTotal.value = latestResult.value.total
  } else {
    latest.value = null
    latestTotal.value = 0
    latestError.value = '最近一次运动建议加载失败，无法确认是否已有历史记录。'
  }

  if (typesResult.status === 'fulfilled') {
    types.value = Array.isArray(typesResult.value) ? typesResult.value : []
  } else {
    types.value = []
    typesError.value = '运动类型字典加载失败，偏好类型名称可能暂时无法显示。'
  }

  loading.value = false
}

function openAdvice() {
  void router.push({ name: 'sport-advice' })
}

function openConfig() {
  void router.push({ name: 'sport-config' })
}

function openLatest() {
  if (!latest.value) return
  void router.push({ name: 'sport-advice-detail', params: { id: latest.value.id } })
}

function openLibrary(tab: 'types' | 'infos' | 'diseases') {
  void router.push({ name: 'sport-library', query: { tab } })
}

onMounted(load)
</script>

<template>
  <div class="app-page">
    <PageHeader
      eyebrow="运动健康"
      title="运动概览"
      description="查看当前运动目标与最近一次风险评估结果，并从这里生成建议、查看历史或浏览运动知识库。"
    >
      <template #actions>
        <el-button type="primary" :icon="MagicStick" @click="openAdvice">生成运动建议</el-button>
        <el-button @click="openConfig">运动配置</el-button>
      </template>
    </PageHeader>

    <div class="app-grid home-stats">
      <StatCard
        class="stat-col"
        label="运动目标"
        :value="config ? goalLabel : null"
        empty-text="未配置"
        :hint="config ? '当前目标' : '设置后生成建议更有针对性'"
        :icon="Aim"
        tone="accent"
        :loading="loading"
      />
      <StatCard
        class="stat-col"
        label="每周目标"
        :value="config?.weeklyTarget ?? null"
        unit="天"
        empty-text="未配置"
        :hint="config ? '每周计划频率' : '尚未设置配置'"
        :icon="Calendar"
        :loading="loading"
      />
      <StatCard
        class="stat-col"
        label="单次时长"
        :value="config?.sessionMinutes ?? null"
        unit="分钟"
        empty-text="未配置"
        :hint="config ? '单次运动时长' : '尚未设置配置'"
        :icon="Stopwatch"
        :loading="loading"
      />
      <StatCard
        class="stat-col"
        label="已保存建议"
        :value="loading ? null : latestTotal"
        unit="条"
        :hint="latestTotal > 0 ? '进入建议历史' : '确认保存后才会进入历史'"
        :icon="Tickets"
        :loading="loading"
        :to="latestTotal > 0 ? '/sport/history' : undefined"
      />
    </div>

    <div class="app-grid home-body">
      <div class="home-main">
        <SectionCard
          title="运动配置"
          subtitle="用于约束建议中的运动类型、频率与单次时长"
          link-text="编辑配置"
          to="/sport/config"
        >
          <LoadingState v-if="loading" compact :rows="3" text="正在加载运动配置" />
          <ErrorState
            v-else-if="configError"
            compact
            title="运动配置加载失败"
            :description="configError"
            @retry="load"
          />
          <template v-else-if="config">
            <div class="fact-grid">
              <div class="fact">
                <span class="fact__label">运动目标</span>
                <span class="fact__value">{{ sportGoalLabel(config.goal) }}</span>
              </div>
              <div class="fact">
                <span class="fact__label">运动经验</span>
                <span class="fact__value">{{ sportExperienceLabel(config.experience) }}</span>
              </div>
              <div class="fact">
                <span class="fact__label">每周目标</span>
                <span class="fact__value"><span class="num">{{ config.weeklyTarget }}</span> 天</span>
              </div>
              <div class="fact">
                <span class="fact__label">单次时长</span>
                <span class="fact__value"><span class="num">{{ config.sessionMinutes }}</span> 分钟</span>
              </div>
            </div>

            <div class="config-block">
              <span class="config-block__label">偏好运动类型</span>
              <div v-if="preferredNames.length" class="chip-row">
                <span v-for="name in preferredNames" :key="name" class="chip">{{ name }}</span>
              </div>
              <p v-else class="config-block__text">未指定偏好类型，由服务端按运动目标选择保守类型。</p>
              <p v-if="typesError && preferredNames.length" class="config-block__note">
                运动类型字典加载失败，偏好类型名称可能无法显示。
              </p>
            </div>

            <div class="config-block">
              <span class="config-block__label">限制说明</span>
              <p class="config-block__text">{{ config.limitations || '未填写' }}</p>
            </div>

            <p class="config-updated">最近保存：<span class="num">{{ configUpdatedAt }}</span></p>
          </template>
          <EmptyState
            v-else
            compact
            title="尚未设置运动配置"
            description="没有配置时仍可做一次数据检查，但结果不会保存，也不会生成可展示的运动计划。"
          >
            <el-button type="primary" @click="openConfig">设置运动配置</el-button>
          </EmptyState>
        </SectionCard>

        <SectionCard
          title="最近一次运动建议"
          subtitle="仅展示已保存到建议历史的确认结果"
          link-text="全部历史"
          to="/sport/history"
        >
          <LoadingState v-if="loading" compact :rows="3" text="正在加载建议历史" />
          <ErrorState
            v-else-if="latestError"
            compact
            title="最近一次运动建议加载失败"
            :description="latestError"
            @retry="load"
          />
          <EmptyState
            v-else-if="!latest"
            compact
            title="还没有已保存的运动建议"
            description="生成建议后，只有经你确认保存的结果才会出现在这里。"
          >
            <el-button type="primary" @click="openAdvice">生成运动建议</el-button>
          </EmptyState>
          <template v-else>
            <div class="latest-head">
              <RiskBadge :level="latest.riskLevel" size="large" />
              <StatusIndicator label="已保存" tone="success" />
              <span class="latest-head__time">生成时间：<span class="num">{{ latestTime }}</span></span>
            </div>

            <p class="latest-summary">{{ latest.summary }}</p>

            <div class="fact-grid">
              <div class="fact">
                <span class="fact__label">运动目标</span>
                <span class="fact__value">{{ sportGoalLabel(latest.goal) }}</span>
              </div>
              <div class="fact">
                <span class="fact__label">规则版本</span>
                <span class="fact__value num">{{ latest.ruleVersion }}</span>
              </div>
              <div class="fact">
                <span class="fact__label">历史记录</span>
                <span class="fact__value">共 <span class="num">{{ latestTotal }}</span> 条</span>
              </div>
            </div>

            <div v-if="latestMeta" class="risk-note">
              <span class="risk-note__label">风险说明</span>
              <p class="risk-note__text">{{ latestMeta.description }}</p>
            </div>

            <div class="latest-actions">
              <el-button type="primary" plain @click="openLatest">查看详情</el-button>
              <el-button @click="openAdvice">重新生成</el-button>
            </div>
          </template>
        </SectionCard>
      </div>

      <div class="home-side">
        <SectionCard
          title="运动知识库"
          subtitle="来自服务端词典的运动类型与注意事项"
          link-text="浏览全部"
          to="/sport/library"
        >
          <LoadingState v-if="loading" compact :rows="3" text="正在加载运动知识库" />
          <ErrorState
            v-else-if="typesError"
            compact
            title="运动类型字典加载失败"
            :description="typesError"
            @retry="load"
          />
          <template v-else-if="types.length">
            <p class="knowledge-desc">
              共收录 <span class="num">{{ types.length }}</span> 类运动，可查看运动要点与疾病注意事项。
            </p>
            <div class="chip-row">
              <span v-for="type in types.slice(0, 6)" :key="type.id" class="chip">{{ type.typeName }}</span>
              <span v-if="types.length > 6" class="chip chip--muted">等 {{ types.length }} 类</span>
            </div>
            <div class="knowledge-links">
              <el-button size="small" @click="openLibrary('types')">运动类型</el-button>
              <el-button size="small" @click="openLibrary('infos')">运动知识</el-button>
              <el-button size="small" @click="openLibrary('diseases')">疾病注意事项</el-button>
            </div>
          </template>
          <EmptyState
            v-else
            compact
            title="运动类型字典暂无数据"
            description="暂时无法展示知识库精选内容，可稍后重试。"
          >
            <el-button size="small" @click="load">重新加载</el-button>
          </EmptyState>
        </SectionCard>

        <SectionCard title="安全说明" subtitle="请在使用运动建议前阅读">
          <ul class="safety-list">
            <li>运动建议不是医学诊断，不能替代医生的检查、诊断和治疗。</li>
            <li>风险等级只代表本次规则评估结果，不代表已经确认你适合运动。</li>
            <li>出现胸痛、胸闷、呼吸困难、晕厥、严重头晕或心悸时，请停止运动并及时就医。</li>
            <li>健康数据仅在你本次授权后用于生成建议；页面不会展示未授权读取的数据。</li>
          </ul>
        </SectionCard>
      </div>
    </div>
  </div>
</template>

<style scoped>
.home-stats .stat-col {
  grid-column: span 3;
}

.home-body {
  align-items: start;
}

.home-main {
  display: flex;
  flex-direction: column;
  gap: var(--sp-4);
  grid-column: span 8;
  min-width: 0;
}

.home-side {
  display: flex;
  flex-direction: column;
  gap: var(--sp-4);
  grid-column: span 4;
  min-width: 0;
}

.fact-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 12px 20px;
}

.fact {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.fact__label {
  font-size: var(--fs-11);
  letter-spacing: 0.02em;
  color: var(--neutral-400);
}

.fact__value {
  font-size: var(--fs-14);
  font-weight: 600;
  color: var(--neutral-800);
  line-height: var(--lh-normal);
  overflow-wrap: anywhere;
}

.config-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px solid var(--neutral-border);
}

.config-block__label {
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--neutral-500);
}

.config-block__text {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-700);
  overflow-wrap: anywhere;
}

.config-block__note {
  font-size: var(--fs-12);
  color: var(--state-warning-strong);
}

.chip-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.chip {
  display: inline-flex;
  align-items: center;
  padding: 3px 10px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-pill);
  background: var(--neutral-25);
  font-size: var(--fs-12);
  color: var(--neutral-700);
}

.chip--muted {
  border-style: dashed;
  color: var(--neutral-500);
}

.config-updated {
  margin-top: 12px;
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

.latest-head {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.latest-head__time {
  margin-left: auto;
  font-size: var(--fs-12);
  color: var(--neutral-400);
}

.latest-summary {
  margin-top: 12px;
  font-size: var(--fs-15);
  line-height: var(--lh-relaxed);
  color: var(--neutral-800);
  overflow-wrap: anywhere;
}

.latest-head + .latest-summary + .fact-grid {
  margin-top: 14px;
}

.risk-note {
  margin-top: 14px;
  padding: 10px 12px;
  border-left: 3px solid var(--brand-teal-600);
  border-radius: var(--radius-xs);
  background: var(--brand-sage-50);
}

.risk-note__label {
  font-size: var(--fs-11);
  font-weight: 600;
  color: var(--brand-forest-700);
}

.risk-note__text {
  margin-top: 2px;
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

.latest-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 16px;
}

.knowledge-desc {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

.knowledge-desc + .chip-row {
  margin-top: 10px;
}

.knowledge-links {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 14px;
}

.safety-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-left: 18px;
  list-style: disc;
}

.safety-list li {
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

@media (max-width: 1024px) {
  .home-stats .stat-col {
    grid-column: span 6;
  }

  .home-main,
  .home-side {
    grid-column: span 12;
  }
}

@media (max-width: 560px) {
  .home-stats .stat-col {
    grid-column: span 12;
  }

  .latest-head__time {
    margin-left: 0;
    width: 100%;
  }
}
</style>
