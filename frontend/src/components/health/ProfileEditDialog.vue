<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import type { HealthProfile, HealthProfileInput } from '@/types/api'
import {
  HEALTH_DRINKING_OPTIONS,
  HEALTH_EXERCISE_OPTIONS,
  HEALTH_GENDER_OPTIONS,
  HEALTH_SMOKING_OPTIONS,
  buildHealthProfilePayload,
  bloodPressureMessage,
  emptyHealthProfileForm,
  isValidDateText,
} from '@/utils/health'

const props = defineProps<{
  modelValue: boolean
  profile: HealthProfile | null
  saving: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  submit: [payload: HealthProfileInput]
}>()

const visible = computed({
  get: () => props.modelValue,
  set: (value: boolean) => emit('update:modelValue', value),
})

const dialogTitle = computed(() => (props.profile ? '编辑健康档案' : '创建健康档案'))

const formRef = ref<FormInstance>()
const form = reactive(emptyHealthProfileForm())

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

function birthDateRule(_rule: unknown, value: string, callback: ValidatorCallback): void {
  if (!value) {
    callback()
    return
  }
  callback(isValidDateText(value) ? undefined : new Error('请选择有效日期'))
}

const profileRules: FormRules = {
  realName: [{ max: 50, message: '最多 50 个字符', trigger: 'blur' }],
  age: [{ validator: integerRule(150, '年龄'), trigger: 'blur' }],
  birthDate: [{ validator: birthDateRule, trigger: 'change' }],
  gender: [{ validator: enumRule([0, 1, 2], '性别'), trigger: 'change' }],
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
  dailyWaterMl: [{ validator: integerRule(20000, '每日饮水量'), trigger: 'blur' }],
  foodPreferences: [{ max: 500, message: '最多 500 个字符', trigger: 'blur' }],
  medicalHistory: [{ max: 2000, message: '最多 2000 个字符', trigger: 'blur' }],
  allergyHistory: [{ max: 2000, message: '最多 2000 个字符', trigger: 'blur' }],
}

function fillForm(profile: HealthProfile): void {
  form.realName = profile.realName ?? ''
  form.age = profile.age === null ? '' : String(profile.age)
  form.birthDate = profile.birthDate ? profile.birthDate.slice(0, 10) : ''
  form.gender = profile.gender === null ? '' : String(profile.gender)
  form.heightCm = profile.heightCm ?? ''
  form.weightKg = profile.weightKg ?? ''
  form.bloodSugarMmol = profile.bloodSugarMmol ?? ''
  form.systolicPressure = profile.systolicPressure === null ? '' : String(profile.systolicPressure)
  form.diastolicPressure = profile.diastolicPressure === null ? '' : String(profile.diastolicPressure)
  form.totalCholesterolMmol = profile.totalCholesterolMmol ?? ''
  form.heartRate = profile.heartRate === null ? '' : String(profile.heartRate)
  form.visionLeft = profile.visionLeft ?? ''
  form.visionRight = profile.visionRight ?? ''
  form.sleepDurationHours = profile.sleepDurationHours ?? ''
  form.sleepQuality = profile.sleepQuality ?? ''
  form.smokingStatus = profile.smokingStatus === null ? '' : String(profile.smokingStatus)
  form.drinkingStatus = profile.drinkingStatus === null ? '' : String(profile.drinkingStatus)
  form.exerciseHabit = profile.exerciseHabit === null ? '' : String(profile.exerciseHabit)
  form.foodPreferences = profile.foodPreferences ?? ''
  form.dailyWaterMl = profile.dailyWaterMl === null ? '' : String(profile.dailyWaterMl)
  form.medicalHistory = profile.medicalHistory ?? ''
  form.allergyHistory = profile.allergyHistory ?? ''
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    Object.assign(form, emptyHealthProfileForm())
    if (props.profile) fillForm(props.profile)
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
  emit('submit', buildHealthProfilePayload(form))
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="dialogTitle"
    width="min(880px, 96vw)"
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
          profile
            ? '编辑时：空白的文本与小数字段会清空；空白的整数或枚举字段按后端部分更新语义保持原值。'
            : '留空的字段表示未填写，不会被补成 0；之后可以随时补充修改。'
        "
      />
      <el-form ref="formRef" :model="form" :rules="profileRules" label-position="top" class="profile-form">
        <p class="form-group-title">基本资料</p>
        <div class="form-grid">
          <el-form-item label="姓名" prop="realName">
            <el-input v-model="form.realName" maxlength="50" placeholder="请输入姓名" clearable />
          </el-form-item>
          <el-form-item label="年龄" prop="age">
            <el-input v-model="form.age" placeholder="请输入年龄" clearable />
          </el-form-item>
          <el-form-item label="出生日期" prop="birthDate">
            <el-date-picker
              v-model="form.birthDate"
              type="date"
              value-format="YYYY-MM-DD"
              placeholder="请选择出生日期"
              style="width: 100%"
            />
          </el-form-item>
          <el-form-item label="性别" prop="gender">
            <el-select v-model="form.gender" placeholder="未说明" clearable>
              <el-option
                v-for="option in HEALTH_GENDER_OPTIONS"
                :key="option.value"
                :label="option.label"
                :value="String(option.value)"
              />
            </el-select>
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
        </div>

        <p class="form-group-title">生活方式与病史</p>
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
          <el-form-item label="每日饮水量（ml）" prop="dailyWaterMl">
            <el-input v-model="form.dailyWaterMl" placeholder="如 1800" clearable />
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
          <el-form-item label="既往病史" prop="medicalHistory" class="is-wide">
            <el-input
              v-model="form.medicalHistory"
              type="textarea"
              :rows="3"
              maxlength="2000"
              show-word-limit
              placeholder="请填写已知的既往病史，没有可留空"
            />
          </el-form-item>
          <el-form-item label="过敏史" prop="allergyHistory" class="is-wide">
            <el-input
              v-model="form.allergyHistory"
              type="textarea"
              :rows="2"
              maxlength="2000"
              show-word-limit
              placeholder="请填写已知的过敏史，没有可留空"
            />
          </el-form-item>
        </div>
      </el-form>
    </div>
    <template #footer>
      <div class="dialog-footer">
        <el-button :disabled="saving" @click="visible = false">取消</el-button>
        <el-button type="primary" :loading="saving" :disabled="saving" @click="handleSubmit">
          {{ profile ? '保存修改' : '创建档案' }}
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
