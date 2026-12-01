<script setup lang="ts">
import { computed } from 'vue'
import { parseAnswer } from '@/utils/answer-blocks'

const props = defineProps<{ text: string }>()

// 解析是纯函数，文本变化（逐字显示完成、切换会话）会自然重算。
const blocks = computed(() => parseAnswer(props.text))
</script>

<template>
  <div class="answer-body">
    <template v-for="(block, index) in blocks" :key="index">
      <p v-if="block.kind === 'paragraph'" class="answer-body__p">{{ block.text }}</p>
      <ul v-else-if="block.kind === 'list'" class="answer-body__list">
        <li v-for="(item, itemIndex) in block.items" :key="itemIndex">{{ item }}</li>
      </ul>
      <p v-else class="answer-body__note">{{ block.text }}</p>
    </template>
  </div>
</template>

<style scoped>
.answer-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.answer-body__p {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.answer-body__list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-left: 1.15em;
  list-style: disc;
}
.answer-body__list li {
  padding-left: 2px;
  overflow-wrap: anywhere;
}
.answer-body__note {
  padding: 8px 10px;
  border-left: 2px solid var(--neutral-border-strong);
  border-radius: 0 var(--radius-xs) var(--radius-xs) 0;
  background: var(--brand-sage-50);
  font-size: var(--fs-12);
  line-height: 1.7;
  color: var(--neutral-600);
  white-space: pre-wrap;
}
</style>
