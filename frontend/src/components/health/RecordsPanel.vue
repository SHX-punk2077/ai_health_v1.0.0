<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Plus, Refresh, Search, Tickets } from '@element-plus/icons-vue'
import { createRecord, deleteRecord, getRecord, listRecords, updateRecord } from '@/api/health'
import type { HealthRecord, HealthWarning } from '@/types/api'
import type { HealthRecordPayload } from '@/utils/health'
import { HEALTH_METRIC_OPTIONS, healthSourceLabel } from '@/utils/health'
import { fmtDateTime } from '@/utils/format'
import { confirmAction } from '@/utils/dialog'
import { useUserStore } from '@/stores/user'
import PageHeader from '@/components/ui/PageHeader.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import HealthTabs from '@/components/health/HealthTabs.vue'
import RecordEditDialog from '@/components/health/RecordEditDialog.vue'
import RecordDetailDrawer from '@/components/health/RecordDetailDrawer.vue'

const userStore = useUserStore()
const route = useRoute()
const router = useRouter()

const pageSize = 10

/** 读取地址栏里的单值参数（数组取第一个），非法值交给调用方兜底。 */
function queryText(value: unknown): string {
  const raw = Array.isArray(value) ? value[0] : value
  return typeof raw === 'string' ? raw : ''
}

const initialStart = queryText(route.query.start)
const initialEnd = queryText(route.query.end)

const records = ref<HealthRecord[]>([])
const recordsTotal = ref(0)
// 列表状态来自地址栏，刷新/返回时不再回到第一页、也不丢筛选条件。
const page = ref(Math.max(1, Number.parseInt(queryText(route.query.page), 10) || 1))
const recordsLoading = ref(false)
const recordsError = ref(false)
const recordDateRange = ref<[string, string] | null>(
  initialStart && initialEnd ? [initialStart, initialEnd] : null,
)
const recordMetric = ref(queryText(route.query.metric))
const recordWarnings = ref<HealthWarning[]>([])
const recordDialog = ref(false)
const editingRecord = ref<HealthRecord | null>(null)
const savingRecord = ref(false)
const detailVisible = ref(false)
const detailRecord = ref<HealthRecord | null>(null)
const detailLoading = ref(false)
const detailError = ref(false)

let requestGeneration = 0
let disposed = false

const hasRecordFilters = computed(() =>
  Boolean(recordDateRange.value?.[0] || recordDateRange.value?.[1] || recordMetric.value),
)

async function loadRecords(generation = requestGeneration): Promise<void> {
  const accountId = userStore.user?.id
  recordsLoading.value = true
  recordsError.value = false
  try {
    const result = await listRecords(
      {
        page: page.value,
        pageSize,
        startAt: recordDateRange.value?.[0] || undefined,
        endAt: recordDateRange.value?.[1] || undefined,
        metric: recordMetric.value || undefined,
      },
      { silent: true },
    )
    if (generation !== requestGeneration || disposed || accountId !== userStore.user?.id) return
    records.value = result.list || []
    recordsTotal.value = result.total
  } catch {
    if (generation === requestGeneration && !disposed) recordsError.value = true
  } finally {
    if (generation === requestGeneration) recordsLoading.value = false
  }
}

/** 把分页与筛选同步到地址栏；值没变时不做无谓的 replace。 */
function syncListQuery(): void {
  const query: Record<string, string> = { tab: 'records' }
  if (page.value > 1) query.page = String(page.value)
  if (recordMetric.value) query.metric = recordMetric.value
  if (recordDateRange.value?.[0]) query.start = recordDateRange.value[0]
  if (recordDateRange.value?.[1]) query.end = recordDateRange.value[1]

  const unchanged =
    queryText(route.query.tab) === 'records' &&
    queryText(route.query.page) === (query.page ?? '') &&
    queryText(route.query.metric) === (query.metric ?? '') &&
    queryText(route.query.start) === (query.start ?? '') &&
    queryText(route.query.end) === (query.end ?? '')
  if (unchanged) return
  void router.replace({ path: route.path, query })
}

function applyRecordFilters(): void {
  if (recordDateRange.value?.[0] && recordDateRange.value?.[1] && recordDateRange.value[0] > recordDateRange.value[1]) {
    ElMessage.warning('开始日期不能晚于结束日期')
    return
  }
  page.value = 1
  syncListQuery()
  void loadRecords()
}

function resetRecordFilters(): void {
  recordDateRange.value = null
  recordMetric.value = ''
  page.value = 1
  syncListQuery()
  void loadRecords()
}

function onPageChange(): void {
  syncListQuery()
  void loadRecords()
}

function openCreateRecord(): void {
  editingRecord.value = null
  recordWarnings.value = []
  recordDialog.value = true
}

watch(
  () => route.query.create,
  (value) => {
    if (value !== '1') return
    openCreateRecord()
    void router.replace({ query: { ...route.query, create: undefined } })
  },
  { immediate: true },
)

function openEditRecord(row: HealthRecord): void {
  editingRecord.value = row
  recordWarnings.value = []
  recordDialog.value = true
}

async function saveRecord(payload: HealthRecordPayload): Promise<void> {
  if (savingRecord.value) return
  const editing = editingRecord.value
  const accountId = userStore.user?.id
  savingRecord.value = true
  try {
    const saved = editing ? await updateRecord(editing.id, payload) : await createRecord(payload)
    if (accountId !== userStore.user?.id) return
    recordWarnings.value = saved.warnings ?? []
    recordDialog.value = false
    editingRecord.value = null
    if (!editing) {
      page.value = 1
      syncListQuery()
    }
    ElMessage.success(editing ? '健康记录已更新' : '健康记录已保存')
    if (detailRecord.value?.id === saved.id) detailRecord.value = saved
    await loadRecords()
  } catch {
    // 失败提示由请求拦截器统一给出，这里保留弹窗以便用户修改后重试。
  } finally {
    savingRecord.value = false
  }
}

async function showRecord(row: HealthRecord): Promise<void> {
  detailVisible.value = true
  detailLoading.value = true
  detailError.value = false
  detailRecord.value = row
  const accountId = userStore.user?.id
  try {
    const result = await getRecord(row.id, { silent: true })
    if (accountId === userStore.user?.id) detailRecord.value = result
  } catch {
    detailError.value = true
  } finally {
    detailLoading.value = false
  }
}

function editDetailRecord(): void {
  if (!detailRecord.value) return
  detailVisible.value = false
  openEditRecord(detailRecord.value)
}

function retryDetail(): void {
  if (!detailRecord.value) return
  void showRecord(detailRecord.value)
}

async function removeRecord(row: HealthRecord): Promise<void> {
  const confirmed = await confirmAction('删除后无法恢复，确定删除这条健康记录吗？', '删除记录', {
    confirmText: '删除',
    danger: true,
  })
  if (!confirmed) return
  const accountId = userStore.user?.id
  try {
    await deleteRecord(row.id)
    if (accountId !== userStore.user?.id) return
    if (detailRecord.value?.id === row.id) {
      detailVisible.value = false
      detailRecord.value = null
    }
    recordWarnings.value = []
    ElMessage.success('记录已删除')
    if (records.value.length === 1 && page.value > 1) {
      page.value--
      syncListQuery()
    }
    await loadRecords()
  } catch {
    // 删除失败的提示由请求拦截器统一给出。
  }
}

function bloodPressureCell(record: HealthRecord): string {
  if (record.systolicPressure == null && record.diastolicPressure == null) return '未记录'
  return `${record.systolicPressure ?? '—'}/${record.diastolicPressure ?? '—'} mmHg`
}

watch(
  () => userStore.user?.id,
  () => {
    requestGeneration++
    records.value = []
    recordsTotal.value = 0
    page.value = 1
    recordWarnings.value = []
    detailVisible.value = false
    detailRecord.value = null
    if (!disposed && userStore.user?.id) void loadRecords()
  },
)

onMounted(() => {
  void loadRecords()
})

onBeforeUnmount(() => {
  disposed = true
  requestGeneration++
})
</script>

<template>
  <div class="records-panel">
    <PageHeader
      eyebrow="个人健康"
      title="健康记录"
      description="记录按测量时间倒序排列；空值表示未记录，不会补成 0。"
    >
      <template #actions>
        <div class="header-actions">
          <el-button :icon="Refresh" :loading="recordsLoading" :disabled="recordsLoading" @click="loadRecords()">
            刷新列表
          </el-button>
          <el-button type="primary" :icon="Plus" @click="openCreateRecord">新增记录</el-button>
        </div>
      </template>
    </PageHeader>

    <HealthTabs active="records" />

    <div class="filter-bar" role="search" aria-label="记录筛选">
      <el-date-picker
        v-model="recordDateRange"
        class="filter-date"
        type="daterange"
        value-format="YYYY-MM-DD"
        range-separator="至"
        start-placeholder="开始日期"
        end-placeholder="结束日期"
      />
      <el-select v-model="recordMetric" class="filter-metric" clearable placeholder="全部指标" aria-label="记录指标筛选">
        <el-option v-for="item in HEALTH_METRIC_OPTIONS" :key="item.value" :label="item.label" :value="item.value" />
      </el-select>
      <div class="filter-actions">
        <el-button type="primary" plain :icon="Search" :loading="recordsLoading" @click="applyRecordFilters">
          查询
        </el-button>
        <el-button :disabled="!hasRecordFilters" @click="resetRecordFilters">重置</el-button>
      </div>
    </div>

    <el-alert
      v-if="recordWarnings.length"
      type="warning"
      :closable="true"
      title="保存结果提示"
      @close="recordWarnings = []"
    >
      <p v-for="warning in recordWarnings" :key="`${warning.metric}-${warning.message}`" class="warning-line">
        {{ warning.message }}
      </p>
    </el-alert>

    <SectionCard title="记录列表" subtitle="点击任意一行可查看该条记录的完整指标与备注。">
      <template #header>
        <span v-if="recordsTotal" class="muted small num">共 {{ recordsTotal }} 条</span>
      </template>

      <LoadingState v-if="recordsLoading && records.length === 0" text="正在加载健康记录" :rows="5" />
      <ErrorState
        v-else-if="recordsError && records.length === 0"
        title="健康记录加载失败"
        description="请检查网络连接后重试。"
        @retry="loadRecords()"
      />
      <template v-else>
        <p v-if="recordsError" class="inline-warning">
          刷新失败，以下为上次加载的数据。
          <el-button link type="primary" @click="loadRecords()">重试</el-button>
        </p>

        <div v-if="records.length" class="table-scroll">
          <el-table
            v-loading="recordsLoading"
            :data="records"
            row-key="id"
            class="record-table"
            @row-click="showRecord"
          >
            <el-table-column label="测量时间" min-width="165">
              <template #default="{ row }">{{ fmtDateTime(row.measuredAt) }}</template>
            </el-table-column>
            <el-table-column label="体重" min-width="100">
              <template #default="{ row }">
                <span class="num">{{ row.weightKg == null || row.weightKg === '' ? '未记录' : `${row.weightKg} kg` }}</span>
              </template>
            </el-table-column>
            <el-table-column label="血压" min-width="120">
              <template #default="{ row }">
                <span class="num">{{ bloodPressureCell(row) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="血糖" min-width="130">
              <template #default="{ row }">
                <span class="num">
                  {{ row.bloodSugarMmol == null || row.bloodSugarMmol === '' ? '未记录' : `${row.bloodSugarMmol} mmol/L` }}
                </span>
              </template>
            </el-table-column>
            <el-table-column label="心率" min-width="100">
              <template #default="{ row }">
                <span class="num">{{ row.heartRate == null ? '未记录' : `${row.heartRate} bpm` }}</span>
              </template>
            </el-table-column>
            <el-table-column label="来源" min-width="90">
              <template #default="{ row }">
                <el-tag size="small" effect="plain" type="info">{{ healthSourceLabel(row.source) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="170" fixed="right">
              <template #default="{ row }">
                <el-button
                  link
                  type="primary"
                  class="row-action"
                  :aria-label="'查看 ' + fmtDateTime(row.measuredAt) + ' 的记录详情'"
                  @click.stop="showRecord(row)"
                >
                  查看
                </el-button>
                <el-button link type="primary" class="row-action" @click.stop="openEditRecord(row)">编辑</el-button>
                <el-button link type="danger" class="row-action" @click.stop="removeRecord(row)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>

        <EmptyState
          v-else
          :icon="Tickets"
          :title="hasRecordFilters ? '没有符合筛选条件的记录' : '暂无健康记录'"
          :description="
            hasRecordFilters
              ? '可以调整日期范围或指标后重新查询。'
              : '记录每一次测量，健康档案中的概览会自动采用最新一次测量结果。'
          "
        >
          <el-button v-if="hasRecordFilters" @click="resetRecordFilters">清除筛选</el-button>
          <el-button v-else type="primary" :icon="Plus" @click="openCreateRecord">添加第一条记录</el-button>
        </EmptyState>

        <div v-if="recordsTotal > pageSize" class="pagination-row">
          <el-pagination
            v-model:current-page="page"
            :page-size="pageSize"
            :total="recordsTotal"
            layout="prev, pager, next, total"
            @current-change="onPageChange"
          />
        </div>
      </template>
    </SectionCard>

    <RecordEditDialog
      v-model="recordDialog"
      :record="editingRecord"
      :saving="savingRecord"
      @submit="saveRecord"
    />

    <RecordDetailDrawer
      v-model="detailVisible"
      :record="detailRecord"
      :loading="detailLoading"
      :error="detailError"
      @edit="editDetailRecord"
      @retry="retryDetail"
    />
  </div>
</template>

<style scoped>
.records-panel {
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

.filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--sp-3);
  padding: var(--sp-4);
  background: var(--brand-sage-50);
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-lg);
}

.filter-date {
  width: 260px;
}

.filter-metric {
  width: 160px;
}

.filter-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--sp-2);
  margin-left: auto;
}

.warning-line {
  margin: 0;
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
}

.warning-line + .warning-line {
  margin-top: var(--sp-1);
}

.inline-warning {
  display: flex;
  align-items: center;
  gap: var(--sp-1);
  margin: 0 0 var(--sp-3);
  color: var(--state-warning-strong);
  font-size: var(--fs-12);
}

.table-scroll {
  width: 100%;
  overflow-x: auto;
}

.record-table {
  width: 100%;
  min-width: 860px;
}

.record-table :deep(.el-table__row) {
  cursor: pointer;
}

.row-action {
  min-height: 32px;
  padding: 0 var(--sp-1);
}

.pagination-row {
  display: flex;
  justify-content: flex-end;
  margin-top: var(--sp-4);
}

@media (max-width: 768px) {
  .filter-date,
  .filter-metric {
    width: 100%;
  }

  .filter-actions {
    width: 100%;
    margin-left: 0;
  }
}

@media (max-width: 560px) {
  .header-actions {
    flex-direction: column;
    width: 100%;
  }

  .header-actions :deep(.el-button) {
    width: 100%;
    margin-left: 0;
  }

  .filter-actions {
    flex-direction: column;
  }

  .filter-actions :deep(.el-button) {
    width: 100%;
    margin-left: 0;
  }

  .pagination-row {
    justify-content: center;
  }
}
</style>
