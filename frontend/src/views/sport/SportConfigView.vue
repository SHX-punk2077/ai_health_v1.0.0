<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import { EditPen, Refresh, View } from '@element-plus/icons-vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import { getSportConfig, listSportTypes, saveSportConfig } from '@/api/sport'
import { fmtDateTime } from '@/utils/format'
import {
  SPORT_EXPERIENCES,
  SPORT_GOALS,
  buildConfigPayload,
  preferredTypeNames,
  sportExperienceLabel,
  sportGoalLabel,
} from '@/utils/sport'
import type { SportConfig, SportType } from '@/types/sport'

interface ConfigForm {
  goal: string
  experience: string
  weeklyTarget: number | undefined
  sessionMinutes: number | undefined
  preferredTypeIds: number[]
  limitations: string
}

const router = useRouter()

const loading = ref(true)
const saving = ref(false)
const loadError = ref('')
const typesError = ref('')
const saveError = ref('')
const types = ref<SportType[]>([])
const savedConfig = ref<SportConfig | null>(null)
const removedTypeIds = ref<number[]>([])
const formRef = ref<FormInstance>()

const form = reactive<ConfigForm>({
  goal: '',
  experience: '',
  weeklyTarget: 3,
  sessionMinutes: 30,
  preferredTypeIds: [],
  limitations: '',
})

const availableTypeIds = computed(() => new Set(types.value.map((type) => Number(type.id))))

const preferredNames = computed(() =>
  savedConfig.value ? preferredTypeNames(savedConfig.value.preferredTypeIds, types.value) : [],
)

const savedUpdatedAt = computed(() => fmtDateTime(savedConfig.value?.updatedAt))

const removedTypeText = computed(() =>
  removedTypeIds.value.map((id) => `#${id}`).join('、'),
)

const rules = reactive<FormRules>({
  goal: [{ required: true, message: '请选择运动目标', trigger: 'change' }],
  experience: [{ required: true, message: '请选择运动经验', trigger: 'change' }],
  weeklyTarget: [
    { required: true, message: '请填写每周目标次数', trigger: 'change' },
    {
      validator: (_rule, value, callback) => {
        if (typeof value === 'number' && Number.isInteger(value) && value >= 1 && value <= 7) {
          callback()
          return
        }
        callback(new Error('每周目标次数需为 1–7 之间的整数'))
      },
      trigger: 'change',
    },
  ],
  sessionMinutes: [
    { required: true, message: '请填写单次运动时长', trigger: 'change' },
    {
      validator: (_rule, value, callback) => {
        if (typeof value === 'number' && Number.isInteger(value) && value >= 10 && value <= 120) {
          callback()
          return
        }
        callback(new Error('单次运动时长需为 10–120 之间的整数'))
      },
      trigger: 'change',
    },
  ],
  preferredTypeIds: [
    {
      type: 'array',
      max: 5,
      message: '最多选择 5 个偏好运动类型',
      trigger: 'change',
    },
  ],
  limitations: [{ max: 500, message: '限制说明不能超过 500 字', trigger: 'change' }],
})

function applyConfig(config: SportConfig | null) {
  if (!config) {
    form.goal = ''
    form.experience = ''
    form.weeklyTarget = 3
    form.sessionMinutes = 30
    form.preferredTypeIds = []
    form.limitations = ''
    removedTypeIds.value = []
    return
  }

  form.goal = config.goal
  form.experience = config.experience
  form.weeklyTarget = config.weeklyTarget
  form.sessionMinutes = config.sessionMinutes
  form.limitations = config.limitations ?? ''

  const preferred = config.preferredTypeIds ?? []
  if (typesError.value) {
    form.preferredTypeIds = [...preferred]
    removedTypeIds.value = []
    return
  }

  const available = availableTypeIds.value
  form.preferredTypeIds = preferred.filter((id) => available.has(Number(id)))
  removedTypeIds.value = preferred.filter((id) => !available.has(Number(id)))
}

async function load() {
  loading.value = true
  loadError.value = ''
  typesError.value = ''
  saveError.value = ''

  const [configResult, typesResult] = await Promise.allSettled([
    getSportConfig(),
    listSportTypes(),
  ])

  if (typesResult.status === 'fulfilled') {
    types.value = Array.isArray(typesResult.value) ? typesResult.value : []
  } else {
    types.value = []
    typesError.value = '运动类型字典加载失败，暂无法选择偏好类型；你仍可保存其他配置。'
  }

  if (configResult.status === 'fulfilled') {
    savedConfig.value = configResult.value
    applyConfig(configResult.value)
  } else {
    savedConfig.value = null
    loadError.value = '运动配置加载失败。为避免覆盖已有配置，保存功能已禁用，请刷新后重试。'
    applyConfig(null)
  }

  loading.value = false
}

async function submit() {
  if (saving.value || loadError.value) return

  const instance = formRef.value
  if (!instance) return

  let valid = false
  try {
    valid = await instance.validate()
  } catch {
    valid = false
  }
  if (!valid) return

  saving.value = true
  saveError.value = ''
  try {
    const saved = await saveSportConfig(buildConfigPayload(form))
    savedConfig.value = saved
    applyConfig(saved)
    instance.clearValidate()
    ElMessage.success('运动配置已保存')
  } catch {
    saveError.value = '运动配置保存失败，请检查网络后重试；本次没有替换已保存的配置。'
  } finally {
    saving.value = false
  }
}

function backToHome() {
  void router.push({ name: 'sport-home' })
}

onMounted(load)
</script>

<template>
  <div class="app-page">
    <PageHeader
      eyebrow="运动健康"
      title="运动配置"
      description="设置运动目标、经验与频率约束。保存后会整体替换当前配置，并作为后续运动建议的依据。"
    >
      <template #actions>
        <el-button :icon="View" @click="backToHome">返回运动概览</el-button>
      </template>
    </PageHeader>

    <LoadingState v-if="loading" :rows="5" text="正在加载运动配置" />

    <template v-else>
      <ErrorState
        v-if="loadError"
        title="运动配置加载失败"
        :description="loadError"
        retry-text="重新加载"
        @retry="load"
      />

      <div class="app-grid config-body">
        <div class="config-main">
          <SectionCard title="运动配置" subtitle="以下字段将作为一个整体提交并替换当前配置">
            <el-alert
              v-if="typesError"
              class="config-alert"
              type="warning"
              :closable="false"
              show-icon
              :title="typesError"
            />
            <el-alert
              v-if="removedTypeIds.length"
              class="config-alert"
              type="warning"
              :closable="false"
              show-icon
              title="部分偏好类型已不可用"
              :description="`原配置中的类型 ${removedTypeText} 当前不在可用字典中，已从本次表单移除，请重新确认偏好后保存。`"
            />

            <el-form
              ref="formRef"
              :model="form"
              :rules="rules"
              label-position="top"
              class="config-form"
              :disabled="Boolean(loadError)"
              @submit.prevent
            >
              <div class="form-grid">
                <el-form-item label="运动目标" prop="goal">
                  <el-select v-model="form.goal" placeholder="请选择运动目标" class="full-width">
                    <el-option
                      v-for="goal in SPORT_GOALS"
                      :key="goal.value"
                      :label="goal.label"
                      :value="goal.value"
                    >
                      <span class="option-main">{{ goal.label }}</span>
                      <span class="option-desc">{{ goal.description }}</span>
                    </el-option>
                  </el-select>
                </el-form-item>

                <el-form-item label="运动经验" prop="experience">
                  <el-select v-model="form.experience" placeholder="请选择运动经验" class="full-width">
                    <el-option
                      v-for="experience in SPORT_EXPERIENCES"
                      :key="experience.value"
                      :label="experience.label"
                      :value="experience.value"
                    >
                      <span class="option-main">{{ experience.label }}</span>
                      <span class="option-desc">{{ experience.description }}</span>
                    </el-option>
                  </el-select>
                </el-form-item>

                <el-form-item label="每周目标次数" prop="weeklyTarget">
                  <el-input-number
                    v-model="form.weeklyTarget"
                    :min="1"
                    :max="7"
                    :step="1"
                    step-strictly
                    controls-position="right"
                    class="full-width"
                  />
                  <p class="field-hint">填写 1–7 天，表示每周计划运动的天数。</p>
                </el-form-item>

                <el-form-item label="单次运动时长" prop="sessionMinutes">
                  <el-input-number
                    v-model="form.sessionMinutes"
                    :min="10"
                    :max="120"
                    :step="5"
                    step-strictly
                    controls-position="right"
                    class="full-width"
                  />
                  <p class="field-hint">填写 10–120 分钟，建议包含热身与放松时间。</p>
                </el-form-item>
              </div>

              <el-form-item label="偏好运动类型" prop="preferredTypeIds">
                <el-select
                  v-model="form.preferredTypeIds"
                  multiple
                  filterable
                  collapse-tags
                  collapse-tags-tooltip
                  :multiple-limit="5"
                  :disabled="Boolean(typesError)"
                  placeholder="不选则由服务端按运动目标选择保守类型"
                  class="full-width"
                >
                  <el-option
                    v-for="type in types"
                    :key="type.id"
                    :label="type.typeName"
                    :value="Number(type.id)"
                  >
                    <span class="option-main">{{ type.typeName }}</span>
                    <span v-if="type.description" class="option-desc">{{ type.description }}</span>
                  </el-option>
                </el-select>
                <p class="field-hint">
                  最多选择 5 个，只能从服务端字典中选择；不选时由服务端按运动目标选择保守类型。
                </p>
              </el-form-item>

              <el-form-item label="限制说明" prop="limitations">
                <el-input
                  v-model="form.limitations"
                  type="textarea"
                  :rows="3"
                  maxlength="500"
                  show-word-limit
                  placeholder="例如医生建议避免的动作、既往伤病或其他运动限制（选填）"
                />
              </el-form-item>
            </el-form>

            <el-alert
              v-if="saveError"
              class="config-alert"
              type="error"
              :closable="false"
              show-icon
              :title="saveError"
            />

            <div class="form-actions">
              <el-button
                type="primary"
                :icon="EditPen"
                :loading="saving"
                :disabled="Boolean(loadError)"
                @click="submit"
              >
                保存配置
              </el-button>
              <el-button :disabled="saving" @click="backToHome">取消</el-button>
            </div>
            <p v-if="saveError" class="form-actions-note">保存失败时不会替换已保存的配置，可修改后重试。</p>
          </SectionCard>
        </div>

        <aside class="config-side">
          <SectionCard title="当前已保存配置" subtitle="最近一次保存成功的快照">
            <LoadingState v-if="loading" compact :rows="3" text="正在加载" />
            <template v-else-if="loadError">
              <EmptyState
                compact
                title="配置状态未知"
                description="加载失败，暂时无法确认当前已保存的配置。"
              >
                <el-button size="small" :icon="Refresh" @click="load">重新加载</el-button>
              </EmptyState>
            </template>
            <template v-else-if="savedConfig">
              <div class="snapshot-list">
                <div class="snapshot-item">
                  <span class="snapshot-label">运动目标</span>
                  <span class="snapshot-value">{{ sportGoalLabel(savedConfig.goal) }}</span>
                </div>
                <div class="snapshot-item">
                  <span class="snapshot-label">运动经验</span>
                  <span class="snapshot-value">{{ sportExperienceLabel(savedConfig.experience) }}</span>
                </div>
                <div class="snapshot-item">
                  <span class="snapshot-label">每周目标</span>
                  <span class="snapshot-value"><span class="num">{{ savedConfig.weeklyTarget }}</span> 天</span>
                </div>
                <div class="snapshot-item">
                  <span class="snapshot-label">单次时长</span>
                  <span class="snapshot-value"><span class="num">{{ savedConfig.sessionMinutes }}</span> 分钟</span>
                </div>
                <div class="snapshot-item">
                  <span class="snapshot-label">偏好运动类型</span>
                  <span class="snapshot-value">
                    <template v-if="preferredNames.length">
                      <span v-for="name in preferredNames" :key="name" class="snapshot-chip">{{ name }}</span>
                    </template>
                    <template v-else>未指定</template>
                  </span>
                </div>
                <div class="snapshot-item">
                  <span class="snapshot-label">限制说明</span>
                  <span class="snapshot-value">{{ savedConfig.limitations || '未填写' }}</span>
                </div>
              </div>
              <p class="snapshot-updated">更新时间：<span class="num">{{ savedUpdatedAt }}</span></p>
            </template>
            <EmptyState
              v-else
              compact
              title="尚未保存运动配置"
              description="保存后这里会显示当前生效的配置快照。"
            />
          </SectionCard>

          <SectionCard title="填写说明" subtitle="保存前请确认">
            <ul class="tips-list">
              <li>保存会整体替换当前运动配置，请确认所有字段后再提交。</li>
              <li>每周目标次数支持 1–7 天，单次时长支持 10–120 分钟。</li>
              <li>偏好运动类型最多 5 个，只能从服务端字典中选择；不选时由服务端按运动目标选择保守类型。</li>
              <li>配置只约束建议内容，不代表已经确认你适合运动；请以生成建议时的风险提示为准。</li>
            </ul>
          </SectionCard>
        </aside>
      </div>
    </template>
  </div>
</template>

<style scoped>
.config-body {
  align-items: start;
}

.config-main {
  grid-column: span 8;
  min-width: 0;
}

.config-side {
  display: flex;
  flex-direction: column;
  gap: var(--sp-4);
  grid-column: span 4;
  min-width: 0;
}

.config-alert {
  margin-bottom: 14px;
}

.full-width {
  width: 100%;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 20px;
}

.form-grid :deep(.el-input-number .el-input__inner) {
  text-align: left;
}

.option-main {
  margin-right: 8px;
  color: var(--neutral-800);
}

.option-desc {
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

.field-hint {
  margin-top: 6px;
  font-size: var(--fs-11);
  line-height: var(--lh-normal);
  color: var(--neutral-400);
}

.config-form :deep(.el-form-item__label) {
  font-weight: 600;
  color: var(--neutral-700);
}

.form-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 4px;
  padding-top: 16px;
  border-top: 1px solid var(--neutral-border);
}

.form-actions-note {
  margin-top: 8px;
  font-size: var(--fs-12);
  color: var(--state-danger-strong);
}

.snapshot-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.snapshot-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.snapshot-label {
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

.snapshot-value {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-800);
  line-height: var(--lh-normal);
  overflow-wrap: anywhere;
}

.snapshot-chip {
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  background: var(--brand-sage-50);
  color: var(--brand-forest-700);
  font-size: var(--fs-11);
  font-weight: 500;
}

.snapshot-updated {
  margin-top: 12px;
  padding-top: 10px;
  border-top: 1px solid var(--neutral-border);
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

.tips-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-left: 18px;
  list-style: disc;
}

.tips-list li {
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}

@media (max-width: 1024px) {
  .config-main,
  .config-side {
    grid-column: span 12;
  }

  .form-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 560px) {
  .form-actions {
    flex-direction: column;
    align-items: stretch;
  }

  .form-actions :deep(.el-button) {
    width: 100%;
    margin-left: 0;
  }
}
</style>
