<script setup lang="ts">
import { computed } from 'vue'
import type { HealthRecord } from '@/types/api'
import { HEALTH_DRINKING_OPTIONS, HEALTH_EXERCISE_OPTIONS, HEALTH_SMOKING_OPTIONS, displayHealthValue, healthEnumLabel, healthSourceLabel } from '@/utils/health'
import { fmtDateTime } from '@/utils/format'
import LoadingState from '@/components/ui/LoadingState.vue'
import EmptyState from '@/components/ui/EmptyState.vue'

const props = defineProps<{
  modelValue: boolean
  record: HealthRecord | null
  loading: boolean
  error: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  edit: []
  retry: []
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (value: boolean) => emit('update:modelValue', value),
})

interface DetailItem {
  label: string
  value: string
}

function bloodPressureText(systolic: number | null | undefined, diastolic: number | null | undefined): string {
  if (systolic === null && diastolic === null) return '未记录'
  return `${displayHealthValue(systolic)}/${displayHealthValue(diastolic)} mmHg`
}

const detailItems = computed<DetailItem[]>(() => {
  const record = props.record
  if (!record) return []
  return [
    { label: '身高', value: displayHealthValue(record.heightCm, 'cm') },
    { label: '体重', value: displayHealthValue(record.weightKg, 'kg') },
    { label: '血压', value: bloodPressureText(record.systolicPressure, record.diastolicPressure) },
    { label: '血糖', value: displayHealthValue(record.bloodSugarMmol, 'mmol/L') },
    { label: '总胆固醇', value: displayHealthValue(record.totalCholesterolMmol, 'mmol/L') },
    { label: '心率', value: displayHealthValue(record.heartRate, 'bpm') },
    { label: '左眼视力', value: displayHealthValue(record.visionLeft) },
    { label: '右眼视力', value: displayHealthValue(record.visionRight) },
    { label: '睡眠时长', value: displayHealthValue(record.sleepDurationHours, '小时') },
    { label: '睡眠质量', value: displayHealthValue(record.sleepQuality) },
    { label: '吸烟情况', value: healthEnumLabel(record.smokingStatus, HEALTH_SMOKING_OPTIONS) },
    { label: '饮酒情况', value: healthEnumLabel(record.drinkingStatus, HEALTH_DRINKING_OPTIONS) },
    { label: '运动习惯', value: healthEnumLabel(record.exerciseHabit, HEALTH_EXERCISE_OPTIONS) },
    { label: '饮食偏好', value: displayHealthValue(record.foodPreferences) },
    { label: '每日饮水量', value: displayHealthValue(record.dailyWaterMl, 'ml') },
    { label: '备注', value: displayHealthValue(record.remark) },
  ]
})
</script>

<template>
  <el-drawer v-model="visible" title="健康记录详情" size="min(520px, 94vw)">
    <div class="drawer-body">
      <el-alert
        v-if="error"
        class="drawer-alert"
        type="warning"
        :closable="false"
        show-icon
        title="详情刷新失败，以下为列表中的概要数据。"
      />
      <el-button v-if="error && !loading" text type="primary" class="retry-button" @click="emit('retry')">
        重新加载详情
      </el-button>

      <LoadingState v-if="loading" compact text="正在加载记录详情" :rows="5" />
      <template v-else-if="record">
        <div class="detail-meta">
          <div class="detail-meta__item">
            <p class="detail-meta__label">测量时间</p>
            <p class="detail-meta__value num">{{ fmtDateTime(record.measuredAt) }}</p>
          </div>
          <div class="detail-meta__item">
            <p class="detail-meta__label">来源</p>
            <el-tag size="small" effect="plain" round>{{ healthSourceLabel(record.source) }}</el-tag>
          </div>
        </div>

        <dl class="detail-grid">
          <div v-for="item in detailItems" :key="item.label" class="detail-item">
            <dt>{{ item.label }}</dt>
            <dd>{{ item.value }}</dd>
          </div>
        </dl>

        <el-alert
          v-if="record.warnings && record.warnings.length > 0"
          class="detail-warning"
          type="warning"
          :closable="false"
          show-icon
          title="测量数据提示"
        >
          <p v-for="(warning, index) in record.warnings" :key="index" class="detail-warning__line">
            {{ warning.message }}
          </p>
        </el-alert>

        <div class="drawer-actions">
          <el-button @click="visible = false">关闭</el-button>
          <el-button type="primary" @click="emit('edit')">编辑记录</el-button>
        </div>
      </template>
      <EmptyState v-else title="记录详情不可用" description="请关闭后重新打开该记录。" />
    </div>
  </el-drawer>
</template>

<style scoped>
.drawer-body {
  display: flex;
  flex-direction: column;
  gap: var(--sp-3);
  min-width: 0;
}

.drawer-alert {
  margin-bottom: 0;
}

.retry-button {
  align-self: flex-start;
  padding: 0;
}

.detail-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--sp-3);
  padding: var(--sp-3) var(--sp-4);
  background: var(--brand-sage-50);
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
}

.detail-meta__label {
  margin: 0 0 var(--sp-1);
  color: var(--neutral-500);
  font-size: var(--fs-12);
}

.detail-meta__value {
  margin: 0;
  color: var(--neutral-800);
  font-size: var(--fs-14);
  font-weight: 600;
}

.detail-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--sp-3) var(--sp-4);
  margin: 0;
}

.detail-item {
  min-width: 0;
  padding-bottom: var(--sp-2);
  border-bottom: 1px solid var(--neutral-border);
}

.detail-item dt {
  color: var(--neutral-500);
  font-size: var(--fs-12);
}

.detail-item dd {
  margin: var(--sp-1) 0 0;
  color: var(--neutral-800);
  font-size: var(--fs-13);
  line-height: var(--lh-normal);
  overflow-wrap: anywhere;
}

.detail-warning {
  margin-bottom: 0;
}

.detail-warning__line {
  margin: var(--sp-1) 0 0;
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
}

.drawer-actions {
  display: flex;
  justify-content: flex-end;
  gap: var(--sp-2);
  margin-top: var(--sp-2);
}

@media (max-width: 560px) {
  .detail-meta {
    flex-direction: column;
    align-items: flex-start;
  }

  .detail-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .drawer-actions {
    flex-direction: column-reverse;
  }

  .drawer-actions :deep(.el-button) {
    width: 100%;
    margin-left: 0;
  }
}
</style>
