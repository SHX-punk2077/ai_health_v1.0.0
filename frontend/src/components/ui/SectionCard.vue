<script setup lang="ts">
withDefaults(
  defineProps<{
    title?: string
    subtitle?: string
    linkText?: string
    to?: string
    bodyClass?: string
    tone?: 'default' | 'sage'
  }>(),
  { tone: 'default' },
)
</script>

<template>
  <section :class="['section-card', 'tone-' + tone]">
    <header v-if="title || $slots.header" class="section-card__head">
      <div class="section-card__heading">
        <h2 v-if="title" class="section-card__title">{{ title }}</h2>
        <p v-if="subtitle" class="section-card__subtitle">{{ subtitle }}</p>
      </div>
      <div class="section-card__extra">
        <slot name="header" />
        <router-link v-if="to && linkText" :to="to" class="section-card__link">
          {{ linkText }}
        </router-link>
      </div>
    </header>
    <div :class="['section-card__body', bodyClass]">
      <slot />
    </div>
  </section>
</template>

<style scoped>
.section-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  background: var(--neutral-0);
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-xs);
  overflow: hidden;
}
.section-card.tone-sage {
  background: linear-gradient(180deg, var(--brand-sage-50), var(--neutral-0) 42%);
}
.section-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--sp-3);
  padding: 18px 20px 0;
  flex-wrap: wrap;
}
.section-card__heading {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.section-card__title {
  font-size: var(--fs-16);
  font-weight: 650;
  color: var(--neutral-900);
  letter-spacing: 0.005em;
}
.section-card__subtitle {
  font-size: var(--fs-12);
  color: var(--neutral-500);
  line-height: 1.6;
}
.section-card__extra {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.section-card__link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--brand-teal-700);
  padding: 4px 0;
}
.section-card__link::after {
  content: '→';
  transition: transform var(--dur-fast) var(--ease-out);
}
.section-card__link:hover::after {
  transform: translateX(2px);
}
.section-card__body {
  padding: 16px 20px 20px;
  min-width: 0;
}
.section-card__head + .section-card__body {
  padding-top: 14px;
}
@media (max-width: 560px) {
  .section-card__head {
    padding: 16px 16px 0;
  }
  .section-card__body {
    padding: 14px 16px 16px;
  }
}
</style>
