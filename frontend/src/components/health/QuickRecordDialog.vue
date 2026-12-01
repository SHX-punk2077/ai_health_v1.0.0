<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { bloodPressureMessage, buildHealthRecordPayload, emptyHealthRecordForm, type HealthRecordPayload } from '@/utils/health'

const props = defineProps<{ modelValue: boolean; metric: 'weight' | 'bloodPressure' | 'heartRate'; saving: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; submit: [payload: HealthRecordPayload] }>()
const visible = computed({ get: () => props.modelValue, set: (value: boolean) => emit('update:modelValue', value) })
const formRef = ref<FormInstance>()
const form = reactive(emptyHealthRecordForm())
const title = computed(() => ({ weight: '记录体重', bloodPressure: '记录血压', heartRate: '记录心率' })[props.metric])
const rules = computed<FormRules>(() => ({
  measuredAt: [{ required: true, message: '请选择测量时间', trigger: 'change' }],
  ...(props.metric === 'weight' ? { weightKg: [{ required: true, message: '请输入体重', trigger: 'blur' }, { pattern: /^\d+(\.\d{1,2})?$/, message: '请输入最多两位小数的体重', trigger: 'blur' }, { validator: (_r: unknown, v: string, cb: (e?: Error) => void) => { const n = Number(v); cb(n >= 2 && n <= 500 ? undefined : new Error('体重须在 2 到 500 kg 之间')) }, trigger: 'blur' }] } : {}),
  ...(props.metric === 'bloodPressure' ? {
    systolicPressure: [{ required: true, message: '请输入收缩压', trigger: 'blur' }, { validator: (_r: unknown, v: string, cb: (e?: Error) => void) => { const n = Number(v); cb(/^\d+$/.test(v) && n >= 40 && n <= 300 ? undefined : new Error('收缩压须为 40 到 300 的整数')) }, trigger: 'blur' }],
    diastolicPressure: [{ required: true, message: '请输入舒张压', trigger: 'blur' }, { validator: (_r: unknown, v: string, cb: (e?: Error) => void) => { const n = Number(v); cb(/^\d+$/.test(v) && n >= 20 && n <= 200 ? undefined : new Error('舒张压须为 20 到 200 的整数')) }, trigger: 'blur' }],
  } : {}),
  ...(props.metric === 'heartRate' ? { heartRate: [{ required: true, message: '请输入心率', trigger: 'blur' }, { validator: (_r: unknown, v: string, cb: (e?: Error) => void) => { const n = Number(v); cb(/^\d+$/.test(v) && n >= 20 && n <= 300 ? undefined : new Error('心率须为 20 到 300 的整数')) }, trigger: 'blur' }] } : {}),
}))
watch(() => props.modelValue, (open) => { if (open) Object.assign(form, emptyHealthRecordForm()) })
async function submit() {
  if (!formRef.value || props.saving) return
  try { await formRef.value.validate() } catch { return }
  if (props.metric === 'bloodPressure') {
    const message = bloodPressureMessage(form.systolicPressure, form.diastolicPressure)
    if (message) { ElMessage.warning(message); return }
  }
  const payload = buildHealthRecordPayload(form, 'create')
  emit('submit', payload)
}
</script>

<template>
  <el-dialog v-model="visible" :title="title" width="min(420px, 94vw)" destroy-on-close>
    <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @submit.prevent="submit">
      <el-form-item v-if="metric === 'weight'" label="体重（kg）" prop="weightKg"><el-input v-model="form.weightKg" inputmode="decimal" placeholder="例如 65.5" /></el-form-item>
      <template v-else-if="metric === 'bloodPressure'">
        <el-form-item label="收缩压（mmHg）" prop="systolicPressure"><el-input v-model="form.systolicPressure" inputmode="numeric" placeholder="例如 120" /></el-form-item>
        <el-form-item label="舒张压（mmHg）" prop="diastolicPressure"><el-input v-model="form.diastolicPressure" inputmode="numeric" placeholder="例如 80" /></el-form-item>
      </template>
      <el-form-item v-else label="心率（次/分）" prop="heartRate"><el-input v-model="form.heartRate" inputmode="numeric" placeholder="例如 72" /></el-form-item>
      <el-form-item label="测量时间" prop="measuredAt"><el-date-picker v-model="form.measuredAt" type="datetime" value-format="YYYY-MM-DDTHH:mm" format="YYYY-MM-DD HH:mm" :disabled-date="(date: Date) => date.getTime() > Date.now()" /></el-form-item>
    </el-form>
    <template #footer><el-button @click="visible = false">取消</el-button><el-button type="primary" :loading="saving" :disabled="saving" @click="submit">保存记录</el-button></template>
  </el-dialog>
</template>
