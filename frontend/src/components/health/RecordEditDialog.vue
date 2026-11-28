<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import type { HealthRecord } from '@/types/api'
import {
  HEALTH_DRINKING_OPTIONS,
  HEALTH_EXERCISE_OPTIONS,
  HEALTH_SMOKING_OPTIONS,
  buildHealthRecordPayload,
  bloodPressureMessage,
  emptyHealthRecordForm,
  hasAnyRecordMetric,
  recordToForm,
} from '@/utils/health'
import type { HealthRecordPayload } from '@/utils/health'

const props = defineProps<{
  modelValue: boolean
  record: HealthRecord | null
  saving: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  submit: [payload: HealthRecordPayload]
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (value: boolean) => emit('update:modelValue', value),
})

const dialogTitle = computed(() => (props.record ? '编辑健康记录' : '新增健康记录'))

const formRef = ref<FormInstance>()
const form = reactive(emptyHealthRecordForm())

type ValidatorCallback = (error?: Error) => void

const DECIMAL_PATTERN = /^\d+(\.\d{1,2})?$/
const INTEGER_PATTERN = /^\d+$/

function validateDecimal(value: string, max: number, label: string, min = 0): string | null {
  if (value === '' || value === null || value === undefined) return null
  const numberValue = Number(value)
  if (!DECIMAL_PATTERN.test(value) || Number.isNaN(numberValue) || numberValue < min || numberValue > max) {
    return `${label}须为 ${min} 到 ${max}，最多两位小数`
  }
  return null
}

function validateInteger(value: string, max: number, label: string, min = 0): string | null {
  if (value === '' || value === null || value === undefined) return null
  const numberValue = Number(value)
  if (!INTEGER_PATTERN.test(value) || Number.isNaN(numberValue) || numberValue < min || numberValue > max) {
    return `${label}须为 ${min} 到 ${max} 的整数`
  }
  return null
}

function validateEnum(value: string, options: number[], label: string): string | null {
  if (value === '' || value === null || value === undefined) return null
  if (!options.includes(Number(value))) return `${label}选项无效`
  return null
}

function decimalRule(max: number, label: string, min = 0) {
  return (_rule: unknown, value: string, callback: ValidatorCallback): void => {
    const message = validateDecimal(value, max, label, min)
    callback(message ? new Error(message) : undefined)
  }
}

function integerRule(max: number, label: string, min = 0) {
  return (_rule: unknown, value: string, callback: ValidatorCallback): void => {
    const message = validateInteger(value, max, label, min)
    callback(message ? new Error(message) : undefined)
  }
}

function enumRule(options: number[], label: string) {
  return (_rule: unknown, value: string, callback: ValidatorCallback): void => {
    const message = validateEnum(value, options, label)
    callback(message ? new Error(message) : undefined)
  }
}

function measuredAtRule(_rule: unknown, value: string, callback: ValidatorCallback): void {
  if (!value) {
    callback(new Error('请选择测量时间'))
    return
  }
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) {
    callback(new Error('测量时间无效'))
    return
  }
  if (parsed.getTime() > Date.now()) {
    callback(new Error('测量时间不能晚于当前时间'))
    return
  }
  callback()
}

const recordRules: FormRules = {
  measuredAt: [{ required: true, validator: measuredAtRule, trigger: 'change' }],
  heightCm: [{ validator: decimalRule(250, '身高', 30), trigger: 'blur' }],
  weightKg: [{ validator: decimalRule(500, '体重', 2), trigger: 'blur' }],
  bloodSugarMmol: [{ validator: decimalRule(50, '血糖', 0.5), trigger: 'blur' }],
  systolicPressure: [{ validator: integerRule(300, '收缩压', 40), trigger: 'blur' }],
  diastolicPressure: [{ validator: integerRule(200, '舒张压', 20), trigger: 'blur' }],
  totalCholesterolMmol: [{ validator: decimalRule(30, '总胆固醇', 1), trigger: 'blur' }],
  heartRate: [{ validator: integerRule(300, '心率', 20), trigger: 'blur' }],
  visionLeft: [{ validator: decimalRule(20, '左眼视力', 0), trigger: 'blur' }],
  visionRight: [{ validator: decimalRule(20, '右眼视力', 0), trigger: 'blur' }],
  sleepDurationHours: [{ validator: decimalRule(24, '睡眠时长', 0), trigger: 'blur' }],
  sleepQuality: [{ max: 30, message: '最多 30 个字符', trigger: 'blur' }],
  smokingStatus: [{ validator: enumRule([0, 1, 2], '吸烟情况'), trigger: 'change' }],
  drinkingStatus: [{ validator: enumRule([0, 1, 2], '饮酒情况'), trigger: 'change' }],
  exerciseHabit: [{ validator: enumRule([0, 1, 2], '运动习惯'), trigger: 'change' }],
  foodPreferences: [{ max: 500, message: '最多 500 个字符', trigger: 'blur' }],
  dailyWaterMl: [{ validator: integerRule(20000, '每日饮水量'), trigger: 'blur' }],
  remark: [{ max: 500, message: '最多 500 个字符', trigger: 'blur' }],
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    Object.assign(form, emptyHealthRecordForm())
    if (props.record) Object.assign(form, recordToForm(props.record))
    void nextTick(() => formRef.value?.clearValidate())
  },
)

async function handleSubmit(): Promise<void> {
  if (!formRef.value || props.saving) return
  try {
    await formRef.value.validate()
  } catch {
    return
  }
  const bloodPressureIssue = bloodPressureMessage(form.systolicPressure, form.diastolicPressure)
  if (bloodPressureIssue) {
    ElMessage.warning(bloodPressureIssue)
    return
  }
  if (!hasAnyRecordMetric(form)) {
    ElMessage.warning('请至少填写一项健康指标')
    return
  }
  const mode: 'create' | 'edit' = props.record ? 'edit' : 'create'
  const payload = buildHealthRecordPayload(form, mode)
  if (!payload.measuredAt) {
    ElMessage.warning('测量时间无效')
    return
  }
  emit('submit', payload)
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="dialogTitle"
    width="min(780px, 96vw)"
    top="5vh"
    destroy-on-close
  >
    <div class="dialog-scroll">
      <el-alert
        class="form-alert"
        type="info"
        :closable="false"
        show-icon
        :title="
          record
            ? '编辑时：空白的小数字段会清空；空白的整数或枚举字段按后端部分更新语义保持原值。'
            : '留空的指标表示未记录，不会被补成 0；请至少填写一项健康指标。'
        "
      />
      <el-form ref="formRef" :model="form" :rules="recordRules" label-position="top" class="record-form">
        <p class="form-group-title">测量信息</p>
        <div class="form-grid">
          <el-form-item label="测量时间" prop="measuredAt">
            <el-date-picker
              v-model="form.measuredAt"
              type="datetime"
              value-format="YYYY-MM-DDTHH:mm"
              placeholder="请选择测量时间"
              style="width: 100%"
            />
          </el-form-item>
        </div>

        <p class="form-group-title">身体指标</p>
        <div class="form-grid">
          <el-form-item label="身高（cm）" prop="heightCm">
            <el-input v-model="form.heightCm" placeholder="如 175" clearable />
          </el-form-item>
          <el-form-item label="体重（kg）" prop="weightKg">
            <el-input v-model="form.weightKg" placeholder="如 65.5" clearable />
          </el-form-item>
          <el-form-item label="血糖（mmol/L）" prop="bloodSugarMmol">
            <el-input v-model="form.bloodSugarMmol" placeholder="如 5.6" clearable />
          </el-form-item>
          <el-form-item label="收缩压（mmHg）" prop="systolicPressure">
            <el-input v-model="form.systolicPressure" placeholder="如 120" clearable />
          </el-form-item>
          <el-form-item label="舒张压（mmHg）" prop="diastolicPressure">
            <el-input v-model="form.diastolicPressure" placeholder="如 80" clearable />
          </el-form-item>
          <el-form-item label="总胆固醇（mmol/L）" prop="totalCholesterolMmol">
            <el-input v-model="form.totalCholesterolMmol" placeholder="如 4.5" clearable />
          </el-form-item>
          <el-form-item label="心率（bpm）" prop="heartRate">
            <el-input v-model="form.heartRate" placeholder="如 72" clearable />
          </el-form-item>
          <el-form-item label="左眼视力" prop="visionLeft">
            <el-input v-model="form.visionLeft" placeholder="如 1.0" clearable />
          </el-form-item>
          <el-form-item label="右眼视力" prop="visionRight">
            <el-input v-model="form.visionRight" placeholder="如 1.0" clearable />
          </el-form-item>
          <el-form-item label="睡眠时长（小时）" prop="sleepDurationHours">
            <el-input v-model="form.sleepDurationHours" placeholder="如 7.5" clearable />
          </el-form-item>
          <el-form-item label="睡眠质量" prop="sleepQuality">
            <el-input v-model="form.sleepQuality" maxlength="30" placeholder="如 良好" clearable />
          </el-form-item>
          <el-form-item label="每日饮水量（ml）" prop="dailyWaterMl">
            <el-input v-model="form.dailyWaterMl" placeholder="如 1800" clearable />
          </el-form-item>
        </div>

        <p class="form-group-title">生活方式</p>
        <div class="form-grid">
          <el-form-item label="吸烟情况" prop="smokingStatus">
            <el-select v-model="form.smokingStatus" placeholder="未记录" clearable>
              <el-option
                v-for="option in HEALTH_SMOKING_OPTIONS"
                :key="option.value"
                :label="option.label"
                :value="String(option.value)"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="饮酒情况" prop="drinkingStatus">
            <el-select v-model="form.drinkingStatus" placeholder="未记录" clearable>
              <el-option
                v-for="option in HEALTH_DRINKING_OPTIONS"
                :key="option.value"
                :label="option.label"
                :value="String(option.value)"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="运动习惯" prop="exerciseHabit">
            <el-select v-model="form.exerciseHabit" placeholder="未记录" clearable>
              <el-option
                v-for="option in HEALTH_EXERCISE_OPTIONS"
                :key="option.value"
                :label="option.label"
                :value="String(option.value)"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="饮食偏好" prop="foodPreferences" class="is-wide">
            <el-input
              v-model="form.foodPreferences"
              type="textarea"
              :rows="2"
              maxlength="500"
              show-word-limit
              placeholder="如 清淡、少油少盐"
            />
          </el-form-item>
        </div>

        <p class="form-group-title">备注</p>
        <div class="form-grid">
          <el-form-item label="备注" prop="remark" class="is-wide">
            <el-input
              v-model="form.remark"
              type="textarea"
              :rows="3"
              maxlength="500"
              show-word-limit
              placeholder="可填写测量时的状态、设备等信息"
            />
          </el-form-item>
        </div>
      </el-form>
    </div>
    <template #footer>
      <div class="dialog-footer">
        <el-button :disabled="saving" @click="visible = false">取消</el-button>
        <el-button type="primary" :loading="saving" :disabled="saving" @click="handleSubmit">
          {{ record ? '保存修改' : '保存记录' }}
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.dialog-scroll {
  max-height: 64vh;
  overflow-y: auto;
  padding-right: var(--sp-1);
}

.form-alert {
  margin-bottom: var(--sp-4);
}

.form-group-title {
  margin: var(--sp-4) 0 var(--sp-2);
  color: var(--neutral-800);
  font-size: var(--fs-13);
  font-weight: 600;
}

.form-group-title:first-of-type {
  margin-top: 0;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 var(--sp-4);
}

.form-grid :deep(.el-form-item) {
  margin-bottom: var(--sp-3);
}

.form-grid .is-wide {
  grid-column: 1 / -1;
}

.dialog-footer {
  display: flex;
  justify-content: flex-end;
  gap: var(--sp-2);
}

@media (max-width: 640px) {
  .form-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .dialog-footer {
    flex-direction: column-reverse;
  }

  .dialog-footer :deep(.el-button) {
    width: 100%;
    margin-left: 0;
  }
}
</style>
