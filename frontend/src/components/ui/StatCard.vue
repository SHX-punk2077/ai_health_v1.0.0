<script setup lang="ts">
import { computed, type Component } from 'vue'
import { useRouter } from 'vue-router'

const props = withDefaults(
  defineProps<{
    label: string
    value?: string | number | null
    unit?: string
    hint?: string
    sourceLabel?: string
    icon?: Component
    tone?: 'default' | 'accent' | 'warning' | 'danger'
    to?: string
    loading?: boolean
    emptyText?: string
  }>(),
  { tone: 'default', loading: false, emptyText: '暂无数据' },
)

const router = useRouter()

const hasValue = computed(
  () => props.value !== null && props.value !== undefined && String(props.value).trim() !== '',
)
const displayValue = computed(() => (hasValue.value ? props.value : props.emptyText))
const longValue = computed(() => hasValue.value && String(props.value).length > 5)
const clickable = computed(() => Boolean(props.to))

function onClick() {
  if (props.to) void router.push(props.to)
}
</script>

<template>
  <article
    :class="['stat-card', 'tone-' + tone, { clickable, empty: !hasValue }]"
    :role="clickable ? 'link' : undefined"
    :tabindex="clickable ? 0 : undefined"
    :aria-label="clickable ? label + '，查看详情' : undefined"
    @click="onClick"
    @keydown.enter="onClick"
  >
    <header class="stat-card__head">
      <span class="stat-card__label">{{ label }}</span>
      <span v-if="icon" class="stat-card__icon" aria-hidden="true">
        <component :is="icon" />
      </span>
    </header>

    <div v-if="loading" class="stat-card__value skeleton" aria-hidden="true" />
    <p v-else class="stat-card__value num" :class="{ 'is-empty': !hasValue, 'is-long': longValue }">
      {{ displayValue }}<span v-if="hasValue && unit" class="stat-card__unit">{{ unit }}</span>
    </p>

    <footer class="stat-card__foot">
      <slot name="footer">
        <span v-if="sourceLabel" class="stat-card__source">{{ sourceLabel }}</span>
        <span v-if="hint" class="stat-card__hint">{{ hint }}</span>
      </slot>
    </footer>
  </article>
</template>

<style scoped>
.stat-card {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 18px 18px 16px;
  background: var(--neutral-0);
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-xs);
  min-width: 0;
  transition: box-shadow var(--dur-base) var(--ease-out), border-color var(--dur-base) var(--ease-out),
    transform var(--dur-base) var(--ease-out);
}
.stat-card::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: 3px;
  border-radius: var(--radius-lg) 0 0 var(--radius-lg);
  background: transparent;
}
.stat-card.tone-accent::before {
  background: var(--brand-teal-600);
}
.stat-card.tone-warning::before {
  background: var(--state-warning);
}
.stat-card.tone-danger::before {
  background: var(--state-danger);
}
.stat-card.clickable {
  cursor: pointer;
}
.stat-card.clickable:hover {
  border-color: var(--neutral-border-strong);
  box-shadow: var(--shadow-md);
  transform: translateY(-1px);
}
.stat-card.clickable:focus-visible {
  outline: none;
  box-shadow: var(--ring-focus), var(--shadow-sm);
}
.stat-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.stat-card__label {
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-500);
  letter-spacing: 0.01em;
}
.stat-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: var(--radius-sm);
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
  font-size: 16px;
}
.stat-card__value {
  display: flex;
  align-items: baseline;
  gap: 6px;
  font-family: var(--font-number);
  font-size: var(--fs-28);
  font-weight: 650;
  line-height: 1.15;
  color: var(--neutral-900);
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.01em;
  white-space: nowrap;
  min-width: 0;
}
.stat-card__value.is-long {
  font-size: var(--fs-22);
  letter-spacing: -0.02em;
}
.stat-card__value.is-empty {
  font-size: var(--fs-18);
  font-weight: 600;
  color: var(--neutral-400);
  font-family: var(--font-sans);
}
.stat-card__value.skeleton {
  display: block;
  width: 96px;
  height: 30px;
  border-radius: var(--radius-sm);
}
.stat-card__unit {
  flex: 0 0 auto;
  font-family: var(--font-sans);
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-500);
  white-space: nowrap;
}
.stat-card__foot {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  min-height: 18px;
  font-size: var(--fs-12);
  color: var(--neutral-400);
}
.stat-card__source {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  background: var(--brand-sage-100);
  color: var(--brand-forest-600);
  font-weight: 600;
}
.stat-card__hint {
  color: var(--neutral-400);
}
@media (max-width: 480px) {
  .stat-card {
    padding: 14px;
  }
  .stat-card__value {
    font-size: var(--fs-24);
  }
}
</style>
