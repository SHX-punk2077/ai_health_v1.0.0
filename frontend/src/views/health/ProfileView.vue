<script setup lang="ts">
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import ProfilePanel from '@/components/health/ProfilePanel.vue'
import RecordsPanel from '@/components/health/RecordsPanel.vue'

type HealthTab = 'profile' | 'records'

const route = useRoute()
const router = useRouter()

function tabFromQuery(value: unknown): HealthTab {
  if (Array.isArray(value)) return value[0] === 'records' ? 'records' : 'profile'
  return value === 'records' ? 'records' : 'profile'
}

const activeTab = computed<HealthTab>(() => tabFromQuery(route.query.tab))

watch(
  () => route.query.tab,
  (tab) => {
    if (tab === undefined || tab === 'records' || tab === 'profile') return
    // 未知标签值回退到健康档案，并清理地址中的无效参数。
    void router.replace({ path: '/health/profile' })
  },
)
</script>

<template>
  <div class="app-page">
    <ProfilePanel v-if="activeTab === 'profile'" />
    <RecordsPanel v-else />
  </div>
</template>
