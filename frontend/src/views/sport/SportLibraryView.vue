<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Refresh, Search } from '@element-plus/icons-vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import { listSportDiseases, listSportInfos, listSportTypes } from '@/api/sport'
import { diseaseRiskMeta } from '@/utils/sport'
import type { SportDiseaseDetail, SportInfo, SportType } from '@/types/sport'

type TabKey = 'types' | 'infos' | 'diseases'

const route = useRoute()
const router = useRouter()

const tabs: { key: TabKey; label: string }[] = [
  { key: 'types', label: '运动类型' },
  { key: 'infos', label: '运动知识' },
  { key: 'diseases', label: '疾病注意事项' },
]

function parseTab(value: unknown): TabKey {
  return value === 'infos' || value === 'diseases' ? value : 'types'
}

const activeTab = ref<TabKey>(parseTab(route.query.tab))

const types = ref<SportType[]>([])
const typesLoading = ref(true)
const typesError = ref('')

const infos = ref<SportInfo[]>([])
const infoTotal = ref(0)
const infoPage = ref(1)
const infoPageSize = ref(10)
const infoLoading = ref(false)
const infoError = ref('')
const infoTypeCode = ref('')

const diseases = ref<SportDiseaseDetail[]>([])
const diseaseTotal = ref(0)
const diseasePage = ref(1)
const diseasePageSize = ref(10)
const diseaseLoading = ref(false)
const diseaseError = ref('')
const diseaseTypeCode = ref('')
const diseaseRiskLevel = ref<number | undefined>(undefined)
const diseaseName = ref('')

function typeNameOf(sportTypeId: string, sportType?: SportType | null) {
  return (
    sportType?.typeName ??
    types.value.find((type) => type.id === sportTypeId)?.typeName ??
    '类型 #' + sportTypeId
  )
}

function riskTone(level: number | null | undefined): 'success' | 'warning' | 'danger' | 'info' {
  const tagType = diseaseRiskMeta(level).tagType
  if (tagType === 'success') return 'success'
  if (tagType === 'warning') return 'warning'
  if (tagType === 'danger') return 'danger'
  return 'info'
}

async function loadTypes() {
  typesLoading.value = true
  typesError.value = ''
  try {
    types.value = await listSportTypes()
  } catch {
    types.value = []
    typesError.value = '运动类型字典加载失败，筛选项暂不可用。'
  } finally {
    typesLoading.value = false
  }
}

async function loadInfos() {
  infoLoading.value = true
  infoError.value = ''
  try {
    const data = await listSportInfos({
      page: infoPage.value,
      pageSize: infoPageSize.value,
      ...(infoTypeCode.value ? { typeCode: infoTypeCode.value } : {}),
    })
    infos.value = data.list
    infoTotal.value = data.total
  } catch {
    infos.value = []
    infoTotal.value = 0
    infoError.value = '运动知识加载失败，请稍后重试。'
  } finally {
    infoLoading.value = false
  }
}

async function loadDiseases() {
  diseaseLoading.value = true
  diseaseError.value = ''
  try {
    const trimmedName = diseaseName.value.trim()
    const data = await listSportDiseases({
      page: diseasePage.value,
      pageSize: diseasePageSize.value,
      ...(diseaseTypeCode.value ? { typeCode: diseaseTypeCode.value } : {}),
      ...(diseaseRiskLevel.value ? { riskLevel: diseaseRiskLevel.value } : {}),
      ...(trimmedName ? { diseaseName: trimmedName } : {}),
    })
    diseases.value = data.list
    diseaseTotal.value = data.total
  } catch {
    diseases.value = []
    diseaseTotal.value = 0
    diseaseError.value = '疾病风险字典加载失败，请稍后重试。'
  } finally {
    diseaseLoading.value = false
  }
}

function reloadInfos() {
  infoPage.value = 1
  void loadInfos()
}

function reloadDiseases() {
  diseasePage.value = 1
  void loadDiseases()
}

function changeInfoPage(nextPage: number) {
  infoPage.value = nextPage
  void loadInfos()
}

function changeDiseasePage(nextPage: number) {
  diseasePage.value = nextPage
  void loadDiseases()
}

function clearInfoFilter() {
  infoTypeCode.value = ''
  reloadInfos()
}

function clearDiseaseFilter() {
  diseaseTypeCode.value = ''
  diseaseRiskLevel.value = undefined
  diseaseName.value = ''
  reloadDiseases()
}

function openTypeInfos(typeCode: string) {
  infoTypeCode.value = typeCode
  infoPage.value = 1
  activeTab.value = 'infos'
}

function openTypeDiseases(typeCode: string) {
  diseaseTypeCode.value = typeCode
  diseasePage.value = 1
  activeTab.value = 'diseases'
}

function loadActive() {
  if (activeTab.value === 'infos') {
    void loadInfos()
    return
  }
  if (activeTab.value === 'diseases') {
    void loadDiseases()
  }
}

watch(activeTab, (tab) => {
  void router.replace({ query: { ...route.query, tab } })
  loadActive()
})

onMounted(async () => {
  await loadTypes()
  loadActive()
})
</script>

<template>
  <div class="app-page">
    <PageHeader
      eyebrow="运动健康"
      title="运动知识库"
      description="浏览服务端维护的运动类型、运动要点与疾病注意事项。风险等级为服务端字典标注，仅供运动安排参考。"
    />

    <div class="tab-bar" role="tablist" aria-label="运动知识库分类">
      <button
        v-for="tab in tabs"
        :key="tab.key"
        type="button"
        role="tab"
        class="tab-button"
        :class="{ 'tab-button--active': activeTab === tab.key }"
        :aria-selected="activeTab === tab.key"
        @click="activeTab = tab.key"
      >
        {{ tab.label }}
      </button>
    </div>

    <SectionCard
      v-if="activeTab === 'types'"
      title="运动类型"
      subtitle="运动类型字典用于筛选运动知识与疾病注意事项"
    >
      <LoadingState v-if="typesLoading" :rows="4" text="正在加载运动类型" />
      <ErrorState
        v-else-if="typesError"
        title="运动类型字典加载失败"
        :description="typesError"
        @retry="loadTypes"
      />
      <EmptyState
        v-else-if="!types.length"
        title="运动类型字典暂无数据"
        description="暂时无法展示运动类型列表，可稍后重试。"
      >
        <el-button size="small" :icon="Refresh" @click="loadTypes">重新加载</el-button>
      </EmptyState>
      <div v-else class="card-grid">
        <article v-for="type in types" :key="type.id" class="dict-card">
          <h3 class="dict-card__title">{{ type.typeName }}</h3>
          <p class="dict-card__desc">{{ type.description || '暂无说明' }}</p>
          <div class="dict-card__actions">
            <el-button size="small" @click="openTypeInfos(type.typeCode)">查看运动知识</el-button>
            <el-button size="small" @click="openTypeDiseases(type.typeCode)">疾病注意事项</el-button>
          </div>
        </article>
      </div>
    </SectionCard>

    <SectionCard v-else-if="activeTab === 'infos'" title="运动知识" subtitle="按运动类型筛选阅读要点">
      <div class="filter-row">
        <el-select
          v-model="infoTypeCode"
          clearable
          filterable
          placeholder="全部运动类型"
          class="filter-select"
          @change="reloadInfos"
        >
          <el-option
            v-for="type in types"
            :key="type.id"
            :label="type.typeName"
            :value="type.typeCode"
          />
        </el-select>
        <el-button :icon="Refresh" @click="reloadInfos">刷新</el-button>
      </div>

      <LoadingState v-if="infoLoading" :rows="4" text="正在加载运动知识" />
      <ErrorState
        v-else-if="infoError"
        title="运动知识加载失败"
        :description="infoError"
        @retry="loadInfos"
      />
      <EmptyState
        v-else-if="!infos.length"
        title="暂无运动知识"
        description="当前筛选条件下没有运动知识条目，可更换运动类型后重试。"
      >
        <el-button v-if="infoTypeCode" size="small" @click="clearInfoFilter">清空筛选</el-button>
      </EmptyState>
      <template v-else>
        <div class="card-grid">
          <article v-for="info in infos" :key="info.id" class="info-card">
            <div class="info-card__head">
              <h3 class="info-card__title">{{ typeNameOf(info.sportTypeId, info.sportType) }}</h3>
              <span v-if="info.intensity" class="intensity-tag">{{ info.intensity }}</span>
            </div>
            <dl class="fact-list">
              <div class="fact-item">
                <dt>适宜时间</dt>
                <dd>{{ info.suitableTime || '未提供' }}</dd>
              </div>
              <div class="fact-item">
                <dt>适宜心率</dt>
                <dd>{{ info.suitableHeartRate || '未提供' }}</dd>
              </div>
              <div class="fact-item">
                <dt>适宜频率</dt>
                <dd>{{ info.suitableFrequency || '未提供' }}</dd>
              </div>
              <div class="fact-item">
                <dt>建议速度</dt>
                <dd>{{ info.recommendedSpeed || '未提供' }}</dd>
              </div>
              <div class="fact-item">
                <dt>建议时长</dt>
                <dd>
                  <template v-if="info.durationMinutes !== null">
                    <span class="num">{{ info.durationMinutes }}</span> 分钟
                  </template>
                  <template v-else>未提供</template>
                </dd>
              </div>
            </dl>
            <p v-if="info.description" class="dict-card__desc">{{ info.description }}</p>
          </article>
        </div>

        <div v-if="infoTotal > infoPageSize" class="pager-wrap">
          <el-pagination
            :current-page="infoPage"
            :page-size="infoPageSize"
            :total="infoTotal"
            layout="total, prev, pager, next"
            :disabled="infoLoading"
            @current-change="changeInfoPage"
          />
        </div>
      </template>
    </SectionCard>

    <SectionCard v-else title="疾病注意事项" subtitle="按疾病风险等级与运动类型筛选">
      <div class="filter-row filter-row--wrap">
        <el-select
          v-model="diseaseTypeCode"
          clearable
          filterable
          placeholder="全部运动类型"
          class="filter-select"
          @change="reloadDiseases"
        >
          <el-option
            v-for="type in types"
            :key="type.id"
            :label="type.typeName"
            :value="type.typeCode"
          />
        </el-select>
        <el-select
          v-model="diseaseRiskLevel"
          clearable
          placeholder="全部风险等级"
          class="filter-select filter-select--narrow"
          @change="reloadDiseases"
        >
          <el-option label="一般" :value="1" />
          <el-option label="谨慎" :value="2" />
          <el-option label="需专业评估" :value="3" />
        </el-select>
        <el-input
          v-model="diseaseName"
          clearable
          placeholder="按疾病名称搜索"
          class="filter-input"
          @keyup.enter="reloadDiseases"
          @clear="reloadDiseases"
        />
        <el-button type="primary" :icon="Search" @click="reloadDiseases">查询</el-button>
      </div>

      <LoadingState v-if="diseaseLoading" :rows="4" text="正在加载疾病注意事项" />
      <ErrorState
        v-else-if="diseaseError"
        title="疾病风险字典加载失败"
        :description="diseaseError"
        @retry="loadDiseases"
      />
      <EmptyState
        v-else-if="!diseases.length"
        title="暂无疾病注意事项"
        description="当前筛选条件下没有匹配的疾病条目，可调整筛选条件后重试。"
      >
        <el-button size="small" @click="clearDiseaseFilter">清空筛选</el-button>
      </EmptyState>
      <template v-else>
        <div class="card-grid">
          <article v-for="disease in diseases" :key="disease.id" class="disease-card">
            <div class="disease-card__head">
              <h3 class="disease-card__title">{{ disease.diseaseName }}</h3>
              <StatusIndicator
                :label="diseaseRiskMeta(disease.riskLevel).label"
                :tone="riskTone(disease.riskLevel)"
              />
            </div>
            <dl class="fact-list">
              <div class="fact-item">
                <dt>运动类型</dt>
                <dd>{{ typeNameOf(disease.sportTypeId, disease.sportType) }}</dd>
              </div>
            </dl>
            <p v-if="disease.recommendedMethod" class="dict-card__desc">
              <span class="dict-card__label">推荐运动方式：</span>{{ disease.recommendedMethod }}
            </p>
            <p v-if="disease.precautions" class="dict-card__desc dict-card__desc--pre">
              <span class="dict-card__label">注意事项：</span>{{ disease.precautions }}
            </p>
          </article>
        </div>

        <div v-if="diseaseTotal > diseasePageSize" class="pager-wrap">
          <el-pagination
            :current-page="diseasePage"
            :page-size="diseasePageSize"
            :total="diseaseTotal"
            layout="total, prev, pager, next"
            :disabled="diseaseLoading"
            @current-change="changeDiseasePage"
          />
        </div>
      </template>
    </SectionCard>
  </div>
</template>

<style scoped>
.tab-bar {
  display: inline-flex;
  align-self: flex-start;
  gap: 4px;
  padding: 4px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-pill);
  background: var(--neutral-50);
}

.tab-button {
  min-height: 34px;
  padding: 6px 16px;
  border: none;
  border-radius: var(--radius-pill);
  background: transparent;
  font-family: inherit;
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-500);
  cursor: pointer;
  transition:
    background var(--dur-fast) var(--ease-out),
    color var(--dur-fast) var(--ease-out),
    box-shadow var(--dur-fast) var(--ease-out);
}

.tab-button:hover {
  color: var(--brand-forest-700);
}

.tab-button--active {
  background: var(--neutral-0);
  color: var(--brand-forest-700);
  box-shadow: var(--shadow-xs);
}

.tab-button:focus-visible {
  outline: none;
  box-shadow: var(--ring-focus);
}

.card-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.dict-card,
.info-card,
.disease-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-0);
}

.dict-card__title,
.info-card__title,
.disease-card__title {
  font-size: var(--fs-15);
  font-weight: 700;
  color: var(--neutral-800);
  overflow-wrap: anywhere;
}

.dict-card__desc {
  margin-top: 8px;
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
  overflow-wrap: anywhere;
}

.dict-card__desc--pre {
  white-space: pre-line;
}

.dict-card__label {
  font-weight: 600;
  color: var(--neutral-700);
}

.dict-card__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: auto;
  padding-top: 14px;
}

.info-card__head,
.disease-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.intensity-tag {
  display: inline-flex;
  align-items: center;
  padding: 2px 10px;
  border-radius: var(--radius-pill);
  background: var(--brand-teal-100);
  color: var(--brand-forest-700);
  font-size: var(--fs-11);
  font-weight: 600;
}

.fact-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--neutral-border);
}

.fact-item {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}

.fact-item dt {
  flex: 0 0 64px;
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

.fact-item dd {
  min-width: 0;
  font-size: var(--fs-13);
  color: var(--neutral-700);
  overflow-wrap: anywhere;
}

.filter-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.filter-select {
  width: 200px;
}

.filter-select--narrow {
  width: 160px;
}

.filter-input {
  width: 220px;
}

.pager-wrap {
  display: flex;
  justify-content: flex-end;
  margin-top: 20px;
  overflow-x: auto;
}

@media (max-width: 900px) {
  .card-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 560px) {
  .filter-row {
    flex-direction: column;
    align-items: stretch;
  }

  .filter-select,
  .filter-select--narrow,
  .filter-input {
    width: 100%;
  }

  .filter-row :deep(.el-button) {
    width: 100%;
    margin-left: 0;
  }

  .tab-bar {
    display: flex;
    width: 100%;
  }

  .tab-button {
    flex: 1;
    padding: 6px 8px;
    font-size: var(--fs-12);
  }

  .pager-wrap {
    justify-content: flex-start;
  }
}
</style>
