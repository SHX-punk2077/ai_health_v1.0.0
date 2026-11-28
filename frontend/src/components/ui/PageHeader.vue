<script setup lang="ts">
defineProps<{
  eyebrow?: string
  title: string
  description?: string
}>()
</script>

<template>
  <header class="page-header">
    <div class="page-header__main">
      <span v-if="eyebrow" class="eyebrow">{{ eyebrow }}</span>
      <h1 class="page-header__title">{{ title }}</h1>
      <p v-if="description" class="page-header__desc">{{ description }}</p>
    </div>
    <div v-if="$slots.actions" class="page-header__actions">
      <slot name="actions" />
    </div>
  </header>
</template>

<style scoped>
.page-header {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--sp-4);
  flex-wrap: wrap;
}
.page-header__main {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}
.eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: var(--fs-12);
  font-weight: 600;
  letter-spacing: 0.1em;
  color: var(--brand-teal-700);
}
.eyebrow::before {
  content: '';
  width: 18px;
  height: 2px;
  border-radius: 2px;
  background: var(--brand-teal-600);
}
.page-header__title {
  font-size: var(--fs-28);
  letter-spacing: -0.01em;
  color: var(--neutral-900);
}
.page-header__desc {
  max-width: 720px;
  font-size: var(--fs-14);
  line-height: var(--lh-relaxed);
  color: var(--neutral-500);
}
.page-header__actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
@media (max-width: 720px) {
  .page-header {
    align-items: flex-start;
  }
  .page-header__title {
    font-size: var(--fs-24);
  }
  .page-header__actions {
    width: 100%;
  }
}
</style>
