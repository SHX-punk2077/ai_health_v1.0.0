<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, MagicStick } from '@element-plus/icons-vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import RecommendationView from '@/components/sport/RecommendationView.vue'
import { getRecommendation } from '@/api/sport'
import type { SportRecommendation } from '@/types/sport'

const route = useRoute()
const router = useRouter()

const loading = ref(true)
const errorText = ref('')
const invalidId = ref(false)
const recommendation = ref<SportRecommendation | null>(null)

const routeId = computed(() => {
  const raw = route.params.id
  const id = Array.isArray(raw) ? raw[0] : raw
  return typeof id === 'string' ? id : ''
})

const headerDescription = computed(() =>
  recommendation.value
    ? '只读快照：以下内容为生成时保存的结果，无法在此修改。'
    : '查看运动建议生成时的完整评估快照。',
)

function isValidId(id: string) {
  return /^[1-9]\d*$/.test(id)
}

async function load() {
  loading.value = true
  errorText.value = ''
  invalidId.value = false
  recommendation.value = null

  const id = routeId.value
  if (!isValidId(id)) {
    invalidId.value = true
    errorText.value = '运动建议编号无效，请从历史列表进入。'
    loading.value = false
    return
  }

  try {
    recommendation.value = await getRecommendation(id)
  } catch {
    errorText.value = '该运动建议不存在，或不属于当前登录用户。'
  } finally {
    loading.value = false
  }
}

function backToHistory() {
  void router.push({ name: 'sport-history' })
}

function goGenerate() {
  void router.push({ name: 'sport-advice' })
}

watch(
  () => route.params.id,
  () => {
    void load()
  },
)

onMounted(load)
</script>

<template>
  <div class="app-page">
    <PageHeader eyebrow="运动健康" title="建议详情" :description="headerDescription">
      <template #actions>
        <el-button :icon="ArrowLeft" @click="backToHistory">返回历史</el-button>
        <el-button :icon="MagicStick" @click="goGenerate">重新生成</el-button>
      </template>
    </PageHeader>

    <LoadingState v-if="loading" :rows="5" text="正在加载运动建议详情" />

    <EmptyState
      v-else-if="invalidId"
      title="运动建议编号无效"
      :description="errorText"
    >
      <el-button type="primary" @click="backToHistory">返回历史</el-button>
    </EmptyState>

    <ErrorState
      v-else-if="errorText"
      title="无法查看该运动建议"
      :description="errorText"
      retry-text="重新加载"
      @retry="load"
    />

    <template v-else-if="recommendation">
      <SectionCard
        title="历史快照"
        subtitle="已确认保存的建议记录；内容不会随时间变化"
      >
        <p class="snapshot-note">
          该记录是生成时保存的结果，风险等级、计划与健康数据快照均为当时的服务端输出，不能在详情页修改或重新计算。
        </p>
      </SectionCard>
      <RecommendationView :recommendation="recommendation" context="history" />
    </template>

    <EmptyState
      v-else
      title="没有可展示的运动建议"
      description="请从历史列表进入，或重新生成一次建议。"
    >
      <el-button type="primary" @click="backToHistory">返回历史</el-button>
    </EmptyState>
  </div>
</template>

<style scoped>
.snapshot-note {
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-600);
}
</style>
