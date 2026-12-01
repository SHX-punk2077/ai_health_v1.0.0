<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowRight, MagicStick } from '@element-plus/icons-vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import RiskBadge from '@/components/sport/RiskBadge.vue'
import { listRecommendations } from '@/api/sport'
import { fmtDateTime } from '@/utils/format'
import {
  sportExperienceLabel,
  sportGoalLabel,
} from '@/utils/sport'
import type { SportRecommendationSummary } from '@/types/sport'

const router = useRouter()

const list = ref<SportRecommendationSummary[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(10)
const loading = ref(false)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    const data = await listRecommendations(
      { page: page.value, pageSize: pageSize.value },
      { silent: true },
    )
    list.value = data.list
    total.value = data.total
  } catch {
    list.value = []
    total.value = 0
    error.value = '运动建议历史加载失败，请稍后重试。'
  } finally {
    loading.value = false
  }
}

function changePage(nextPage: number) {
  page.value = nextPage
  void load()
}

function changeSize(nextSize: number) {
  pageSize.value = nextSize
  page.value = 1
  void load()
}

function openDetail(id: string) {
  void router.push({ name: 'sport-advice-detail', params: { id } })
}

function goGenerate() {
  void router.push({ name: 'sport-advice' })
}

onMounted(load)
</script>

<template>
  <div class="app-page">
    <PageHeader
      eyebrow="运动健康"
      title="建议历史"
      description="这里仅保存经你确认的运动建议。点击任意记录查看生成时的完整评估快照。"
    >
      <template #actions>
        <el-button type="primary" :icon="MagicStick" @click="goGenerate">生成运动建议</el-button>
      </template>
    </PageHeader>

    <SectionCard
      title="历史记录"
      :subtitle="total > 0 ? `共 ${total} 条已保存建议` : '尚未保存任何建议'"
    >
      <LoadingState v-if="loading" :rows="4" text="正在加载运动建议历史" />

      <ErrorState
        v-else-if="error"
        title="运动建议历史加载失败"
        :description="error"
        @retry="load"
      />

      <EmptyState
        v-else-if="!list.length"
        title="还没有已保存的运动建议"
        description="只有在你已设置运动配置时，生成结果才会保存为历史；未保存的结果不会出现在这里。"
      >
        <el-button type="primary" :icon="MagicStick" @click="goGenerate">生成运动建议</el-button>
      </EmptyState>

      <template v-else>
        <ul class="history-list">
          <li v-for="item in list" :key="item.id">
            <article
              class="history-card"
              role="button"
              tabindex="0"
              :aria-label="`查看 ${fmtDateTime(item.generatedAt)} 的运动建议详情`"
              @click="openDetail(item.id)"
              @keydown.enter="openDetail(item.id)"
              @keydown.space.prevent="openDetail(item.id)"
            >
              <div class="history-card__head">
                <RiskBadge :level="item.riskLevel" />
                <StatusIndicator label="已保存" tone="success" />
                <span class="history-card__time num">{{ fmtDateTime(item.generatedAt) }}</span>
              </div>

              <p class="history-card__summary">{{ item.summary }}</p>

              <div class="history-card__meta">
                <span class="meta-item">
                  <span class="meta-label">运动目标</span>
                  <span class="meta-value">{{ sportGoalLabel(item.goal) }}</span>
                </span>
                <span class="meta-item">
                  <span class="meta-label">运动经验</span>
                  <span class="meta-value">{{ sportExperienceLabel(item.experience) }}</span>
                </span>
                <span class="meta-item">
                  <span class="meta-label">每周目标</span>
                  <span class="meta-value"><span class="num">{{ item.weeklyTarget }}</span> 天</span>
                </span>
                <span class="meta-item">
                  <span class="meta-label">规则版本</span>
                  <span class="meta-value num">{{ item.ruleVersion }}</span>
                </span>
              </div>

              <span class="history-card__enter">
                查看详情
                <el-icon><ArrowRight /></el-icon>
              </span>
            </article>
          </li>
        </ul>

        <div class="pager-wrap">
          <el-pagination
            :current-page="page"
            :page-size="pageSize"
            :page-sizes="[10, 20, 50]"
            :total="total"
            layout="total, sizes, prev, pager, next"
            :disabled="loading"
            @current-change="changePage"
            @size-change="changeSize"
          />
        </div>
      </template>
    </SectionCard>
  </div>
</template>

<style scoped>
.history-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.history-card {
  position: relative;
  display: block;
  padding: 16px 18px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-md);
  background: var(--neutral-0);
  cursor: pointer;
  transition:
    border-color var(--dur-fast) var(--ease-out),
    box-shadow var(--dur-fast) var(--ease-out),
    transform var(--dur-fast) var(--ease-out);
}

.history-card:hover {
  border-color: var(--brand-teal-500);
  box-shadow: var(--shadow-sm);
}

.history-card:focus-visible {
  outline: none;
  box-shadow: var(--ring-focus);
}

.history-card__head {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.history-card__time {
  margin-left: auto;
  font-size: var(--fs-12);
  color: var(--neutral-400);
}

.history-card__summary {
  margin-top: 10px;
  font-size: var(--fs-14);
  line-height: var(--lh-relaxed);
  color: var(--neutral-800);
  overflow-wrap: anywhere;
}

.history-card__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 24px;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--neutral-border);
}

.meta-item {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.meta-label {
  font-size: var(--fs-11);
  color: var(--neutral-400);
}

.meta-value {
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--neutral-700);
  overflow-wrap: anywhere;
}

.history-card__enter {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  margin-top: 10px;
  font-size: var(--fs-12);
  font-weight: 600;
  color: var(--brand-teal-700);
}

.pager-wrap {
  display: flex;
  justify-content: flex-end;
  margin-top: 20px;
  overflow-x: auto;
}

@media (max-width: 768px) {
  .history-card__time {
    margin-left: 0;
    width: 100%;
  }
}

@media (max-width: 560px) {
  .history-card {
    padding: 14px;
  }

  .history-card__meta {
    gap: 8px 16px;
  }

  .pager-wrap {
    justify-content: flex-start;
  }
}
</style>
