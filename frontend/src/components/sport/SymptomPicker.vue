<script setup lang="ts">
import { computed, watch } from 'vue'
import { InfoFilled, WarningFilled } from '@element-plus/icons-vue'
import { SPORT_SYMPTOMS } from '@/utils/sport'
import type { SportSymptomFlag, SportSymptomMode } from '@/types/sport'

const mode = defineModel<SportSymptomMode>('mode', { required: true })
const selected = defineModel<SportSymptomFlag[]>('selected', { required: true })

interface ModeOption {
  value: SportSymptomMode
  label: string
  description: string
}

const modeOptions: ModeOption[] = [
  { value: 'unspecified', label: '未填写', description: '暂不报告症状；这不等于确认没有症状。' },
  { value: 'none', label: '明确无症状', description: '我已确认当前没有下列需要报告的症状。' },
  { value: 'present', label: '有症状需要报告', description: '选择你正在经历或近期出现的症状。' },
]

const hasSelected = computed(() => (selected.value?.length ?? 0) > 0)

watch(mode, (value) => {
  if (value !== 'present') {
    selected.value = []
  }
})
</script>

<template>
  <div class="symptom-picker">
    <div class="symptom-picker__modes" role="radiogroup" aria-label="症状填写方式">
      <label
        v-for="option in modeOptions"
        :key="option.value"
        :class="['mode-card', { 'is-active': mode === option.value }]"
      >
        <input
          v-model="mode"
          class="mode-card__input"
          type="radio"
          name="sport-symptom-mode"
          :value="option.value"
        />
        <span class="mode-card__indicator" aria-hidden="true">
          <span class="mode-card__indicator-dot" />
        </span>
        <span class="mode-card__text">
          <span class="mode-card__label">{{ option.label }}</span>
          <span class="mode-card__desc">{{ option.description }}</span>
        </span>
      </label>
    </div>

    <div v-if="mode === 'present'" class="symptom-picker__detail">
      <p class="symptom-picker__detail-title">
        请选择你正在经历或近期出现的症状
        <span class="symptom-picker__required">至少选择一项</span>
      </p>
      <div class="symptom-grid" role="group" aria-label="症状多选">
        <label
          v-for="symptom in SPORT_SYMPTOMS"
          :key="symptom.value"
          :class="['symptom-option', { 'is-active': selected.includes(symptom.value) }]"
        >
          <input
            v-model="selected"
            class="symptom-option__input"
            type="checkbox"
            :value="symptom.value"
          />
          <span class="symptom-option__box" aria-hidden="true">
            <span class="symptom-option__check" />
          </span>
          <span class="symptom-option__label">{{ symptom.label }}</span>
        </label>
      </div>

      <div v-if="hasSelected" class="symptom-picker__alert" role="alert">
        <WarningFilled class="symptom-picker__alert-icon" aria-hidden="true" />
        <div class="symptom-picker__alert-body">
          <p class="symptom-picker__alert-title">如果症状正在发生或持续加重，请优先就医</p>
          <p class="symptom-picker__alert-desc">
            不要仅依赖本页面的运动建议，也不要用运动来测试症状是否严重。
          </p>
        </div>
      </div>
    </div>

    <p class="symptom-picker__hint">
      <InfoFilled class="symptom-picker__hint-icon" aria-hidden="true" />
      <span>
        症状必须由你本人明确选择。系统不会从健康记录、运动限制或自由文本中推断症状。“未填写”不等于“确认无症状”。
      </span>
    </p>
  </div>
</template>

<style scoped>
.symptom-picker {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}

.symptom-picker__modes {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}

.mode-card {
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 14px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-0);
  cursor: pointer;
  transition: border-color var(--dur-fast) var(--ease-out), background var(--dur-fast) var(--ease-out),
    box-shadow var(--dur-fast) var(--ease-out);
}

.mode-card:hover {
  border-color: var(--neutral-border-strong);
}

.mode-card.is-active {
  border-color: var(--brand-teal-500);
  background: var(--brand-sage-50);
  box-shadow: inset 0 0 0 1px var(--brand-teal-500);
}

.mode-card:focus-within {
  box-shadow: var(--ring-focus);
}

.mode-card__input {
  position: absolute;
  width: 1px;
  height: 1px;
  margin: 0;
  opacity: 0;
  pointer-events: none;
}

.mode-card__indicator {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  margin-top: 2px;
  border: 1px solid var(--neutral-border-strong);
  border-radius: 50%;
  background: var(--neutral-0);
  transition: border-color var(--dur-fast) var(--ease-out);
}

.mode-card.is-active .mode-card__indicator {
  border-color: var(--brand-teal-600);
}

.mode-card__indicator-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--brand-teal-600);
  opacity: 0;
  transition: opacity var(--dur-fast) var(--ease-out);
}

.mode-card.is-active .mode-card__indicator-dot {
  opacity: 1;
}

.mode-card__text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.mode-card__label {
  font-size: var(--fs-14);
  font-weight: 600;
  color: var(--neutral-800);
  line-height: var(--lh-normal);
}

.mode-card.is-active .mode-card__label {
  color: var(--brand-forest-700);
}

.mode-card__desc {
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-500);
}

.symptom-picker__detail {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px;
  border: 1px dashed var(--neutral-border-strong);
  border-radius: var(--radius-md);
  background: var(--neutral-25);
}

.symptom-picker__detail-title {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-700);
}

.symptom-picker__required {
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  background: var(--state-warning-soft);
  color: var(--state-warning-strong);
  font-size: var(--fs-11);
  font-weight: 600;
}

.symptom-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}

.symptom-option {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 38px;
  padding: 6px 12px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-sm);
  background: var(--neutral-0);
  cursor: pointer;
  transition: border-color var(--dur-fast) var(--ease-out), background var(--dur-fast) var(--ease-out);
}

.symptom-option:hover {
  border-color: var(--neutral-border-strong);
}

.symptom-option.is-active {
  border-color: var(--brand-teal-500);
  background: var(--brand-teal-100);
}

.symptom-option:focus-within {
  box-shadow: var(--ring-focus);
}

.symptom-option__input {
  position: absolute;
  width: 1px;
  height: 1px;
  margin: 0;
  opacity: 0;
  pointer-events: none;
}

.symptom-option__box {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  border: 1px solid var(--neutral-border-strong);
  border-radius: var(--radius-xs);
  background: var(--neutral-0);
}

.symptom-option.is-active .symptom-option__box {
  border-color: var(--brand-teal-600);
  background: var(--brand-teal-600);
}

.symptom-option__check {
  width: 8px;
  height: 4px;
  border-left: 2px solid var(--neutral-0);
  border-bottom: 2px solid var(--neutral-0);
  transform: rotate(-45deg) translateY(-1px);
  opacity: 0;
}

.symptom-option.is-active .symptom-option__check {
  opacity: 1;
}

.symptom-option__label {
  font-size: var(--fs-13);
  color: var(--neutral-700);
  white-space: nowrap;
}

.symptom-option.is-active .symptom-option__label {
  color: var(--brand-forest-800);
  font-weight: 600;
}

.symptom-picker__alert {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 14px;
  border: 1px solid var(--state-warning-border);
  border-radius: var(--radius-md);
  background: var(--state-warning-soft);
  color: var(--state-warning-strong);
}

.symptom-picker__alert-icon {
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  margin-top: 2px;
}

.symptom-picker__alert-title {
  font-size: var(--fs-13);
  font-weight: 650;
  line-height: var(--lh-normal);
}

.symptom-picker__alert-desc {
  margin-top: 2px;
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  opacity: 0.95;
}

.symptom-picker__hint {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: var(--fs-12);
  line-height: var(--lh-relaxed);
  color: var(--neutral-500);
}

.symptom-picker__hint-icon {
  flex: 0 0 auto;
  width: 14px;
  height: 14px;
  line-height: 1;
  margin-top: 2px;
  color: var(--neutral-400);
}

@media (max-width: 1024px) {
  .symptom-picker__modes {
    grid-template-columns: 1fr;
  }

  .symptom-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 560px) {
  .symptom-grid {
    grid-template-columns: 1fr;
  }

  .symptom-option__label {
    white-space: normal;
  }
}
</style>
