<script setup lang="ts">
import { computed, type Component } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ChatDotRound,
  Clock,
  Collection,
  DataLine,
  InfoFilled,
  MagicStick,
  Odometer,
  Operation,
  Setting,
  Tickets,
  User,
} from '@element-plus/icons-vue'

withDefaults(defineProps<{ collapsed?: boolean }>(), { collapsed: false })
const emit = defineEmits<{ navigate: [] }>()

const route = useRoute()
const router = useRouter()

interface NavItem {
  key: string
  label: string
  to: string
  icon: Component
  match: 'exact' | 'prefix'
}

interface NavGroup {
  title: string
  items: NavItem[]
}

const groups: NavGroup[] = [
  {
    title: '健康管理',
    items: [
      { key: 'dashboard', label: '健康总览', to: '/dashboard', icon: DataLine, match: 'exact' },
      { key: 'profile', label: '健康档案', to: '/health/profile', icon: User, match: 'exact' },
      { key: 'records', label: '健康记录', to: '/health/profile?tab=records', icon: Tickets, match: 'exact' },
    ],
  },
  {
    title: '运动健康',
    items: [
      { key: 'sport-home', label: '运动概览', to: '/sport', icon: Odometer, match: 'exact' },
      { key: 'sport-config', label: '运动配置', to: '/sport/config', icon: Operation, match: 'exact' },
      { key: 'sport-advice', label: '生成建议', to: '/sport/advice', icon: MagicStick, match: 'exact' },
      { key: 'sport-history', label: '建议历史', to: '/sport/history', icon: Clock, match: 'prefix' },
      { key: 'sport-library', label: '运动知识库', to: '/sport/library', icon: Collection, match: 'exact' },
    ],
  },
  {
    title: '智能服务',
    items: [{ key: 'ai-chat', label: '问安', to: '/ai/chat', icon: ChatDotRound, match: 'exact' }],
  },
  {
    title: '账号',
    items: [{ key: 'settings', label: '个人设置', to: '/settings', icon: Setting, match: 'exact' }],
  },
]

const activeKey = computed(() => {
  if (route.path === '/health/profile') {
    return route.query.tab === 'records' ? 'records' : 'profile'
  }
  const item = groups.flatMap((group) => group.items).find((entry) => {
    if (entry.match === 'prefix') return route.path === entry.to || route.path.startsWith(entry.to + '/')
    return route.path === entry.to.split('?')[0]
  })
  return item?.key ?? ''
})

function onSelect(item: NavItem): void {
  if (activeKey.value !== item.key) void router.push(item.to)
  emit('navigate')
}
</script>

<template>
  <div :class="['side-nav', { 'is-collapsed': collapsed }]">
    <router-link to="/dashboard" class="side-nav__brand" aria-label="返回健康总览">
      <span class="side-nav__mark" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none">
          <path
            d="M12 3.5c3.9 0 7 3 7 6.8 0 4.6-4.2 8.2-7 10.2-2.8-2-7-5.6-7-10.2 0-3.8 3.1-6.8 7-6.8Z"
            stroke="currentColor"
            stroke-width="1.5"
            stroke-linejoin="round"
          />
          <path d="M7.8 12.4h2.3l1.3-2.6 1.7 4.4 1.2-2.1h1.9" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
      </span>
      <span v-if="!collapsed" class="side-nav__brand-text">
        <strong>AI 健康管理</strong>
        <small>智能健康服务平台</small>
      </span>
    </router-link>

    <nav class="side-nav__body" aria-label="主导航">
      <div v-for="group in groups" :key="group.title" class="side-nav__group">
        <p v-if="!collapsed" class="side-nav__group-title">{{ group.title }}</p>
        <ul class="side-nav__list">
          <li v-for="item in group.items" :key="item.key">
            <button
              type="button"
              :class="['side-nav__link', { 'is-active': activeKey === item.key }]"
              :aria-current="activeKey === item.key ? 'page' : undefined"
              :title="collapsed ? item.label : undefined"
              @click="onSelect(item)"
            >
              <el-icon class="side-nav__icon"><component :is="item.icon" /></el-icon>
              <span v-if="!collapsed" class="side-nav__label">{{ item.label }}</span>
            </button>
          </li>
        </ul>
      </div>
    </nav>

    <p v-if="!collapsed" class="side-nav__foot">
      <el-icon aria-hidden="true"><InfoFilled /></el-icon>
      健康建议仅供参考，不能替代医生诊断
    </p>
  </div>
</template>

<style scoped>
.side-nav {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--brand-forest-900);
  color: var(--brand-on-dark);
}
.side-nav__brand {
  display: flex;
  align-items: center;
  gap: 12px;
  height: 76px;
  padding: 0 18px;
  flex: 0 0 auto;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  color: var(--brand-on-dark);
}
.side-nav__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  flex: 0 0 auto;
  border-radius: 12px;
  background: rgba(255, 255, 255, 0.1);
  border: 1px solid rgba(255, 255, 255, 0.14);
  color: var(--brand-teal-100);
}
.side-nav__mark svg {
  width: 22px;
  height: 22px;
}
.side-nav__brand-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.side-nav__brand-text strong {
  font-size: var(--fs-15);
  font-weight: 650;
  letter-spacing: 0.02em;
  white-space: nowrap;
}
.side-nav__brand-text small {
  font-size: var(--fs-11);
  color: rgba(255, 255, 255, 0.52);
  letter-spacing: 0.04em;
  white-space: nowrap;
}
.side-nav__body {
  flex: 1 1 auto;
  overflow-y: auto;
  padding: 14px 14px 20px;
  min-height: 0;
}
.side-nav__group + .side-nav__group {
  margin-top: 6px;
}
.side-nav__group-title {
  margin: 16px 0 6px;
  padding: 0 12px;
  font-size: var(--fs-11);
  font-weight: 600;
  letter-spacing: 0.12em;
  color: rgba(255, 255, 255, 0.36);
}
.side-nav__list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.side-nav__link {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 40px;
  padding: 0 12px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  color: rgba(255, 255, 255, 0.7);
  font-family: inherit;
  font-size: var(--fs-13);
  text-align: left;
  cursor: pointer;
  transition: background var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
}
.side-nav__link:hover {
  background: rgba(255, 255, 255, 0.06);
  color: var(--brand-on-dark);
}
.side-nav__link:focus-visible {
  outline: 2px solid var(--brand-teal-500);
  outline-offset: -2px;
}
.side-nav__link.is-active {
  background: rgba(255, 255, 255, 0.11);
  color: var(--brand-on-dark);
  font-weight: 600;
  box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.08);
}
.side-nav__link.is-active::before {
  content: '';
  position: absolute;
  left: -14px;
  top: 50%;
  width: 3px;
  height: 18px;
  border-radius: 0 3px 3px 0;
  background: var(--brand-teal-500);
  transform: translateY(-50%);
}
.side-nav__icon {
  flex: 0 0 auto;
  font-size: 17px;
  opacity: 0.9;
}
.side-nav__label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.side-nav__foot {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 0 0 auto;
  margin: 0;
  padding: 14px 18px 18px;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
  font-size: var(--fs-11);
  line-height: 1.6;
  color: rgba(255, 255, 255, 0.45);
}
.side-nav__foot .el-icon {
  flex: 0 0 auto;
}
.is-collapsed .side-nav__brand {
  justify-content: center;
  padding: 0;
}
.is-collapsed .side-nav__body {
  padding: 14px 10px 20px;
}
.is-collapsed .side-nav__link {
  justify-content: center;
  padding: 0;
}
.is-collapsed .side-nav__link.is-active::before {
  left: -10px;
}
</style>
