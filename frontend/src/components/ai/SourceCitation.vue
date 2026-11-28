<script setup lang="ts">
import { computed } from 'vue'
import { Link } from '@element-plus/icons-vue'
import type { ChatCitation } from '@/api/ai'

const props = defineProps<{
  citation: ChatCitation
  index: number
}>()

// 仅放行 http/https，避免把后端数据渲染成可执行链接
const safeUrl = computed(() => {
  const url = props.citation.sourceUrl
  if (!url) return ''
  return /^https?:\/\//i.test(url) ? url : ''
})
</script>

<template>
  <article class="citation">
    <div class="citation__head">
      <span class="citation__index">{{ index }}</span>
      <h4 class="citation__title">{{ citation.documentTitle || citation.sourceName || '未命名资料' }}</h4>
      <a v-if="safeUrl" class="citation__link" :href="safeUrl" target="_blank" rel="noopener noreferrer">
        <el-icon><Link /></el-icon>
        查看原文
      </a>
    </div>
    <p v-if="citation.sourceName" class="citation__source">{{ citation.sourceName }}</p>
    <p v-if="citation.snippet" class="citation__snippet">{{ citation.snippet }}</p>
    <p v-if="citation.reason" class="citation__reason">匹配说明：{{ citation.reason }}</p>
  </article>
</template>

<style scoped>
.citation {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px 14px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-25);
}
.citation__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.citation__index {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 20px;
  height: 20px;
  border-radius: 6px;
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
  font-size: var(--fs-11);
  font-weight: 700;
  font-family: var(--font-number);
}
.citation__title {
  flex: 1;
  min-width: 0;
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-800);
  line-height: 1.5;
}
.citation__link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: 0 0 auto;
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--brand-teal-700);
}
.citation__link:hover {
  color: var(--brand-forest-700);
  text-decoration: underline;
}
.citation__source {
  font-size: var(--fs-11);
  color: var(--neutral-400);
}
.citation__snippet {
  font-size: var(--fs-12);
  line-height: 1.7;
  color: var(--neutral-600);
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.citation__reason {
  font-size: var(--fs-11);
  color: var(--neutral-400);
  line-height: 1.6;
}
</style>
