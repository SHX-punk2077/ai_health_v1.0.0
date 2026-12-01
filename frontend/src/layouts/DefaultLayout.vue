<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowDown, Calendar, ChatDotRound, Expand, Fold, Menu as MenuIcon, SwitchButton } from '@element-plus/icons-vue'
import SideNav from '@/components/layout/SideNav.vue'
import { useUserStore } from '@/stores/user'
import { getToken } from '@/utils/auth'
import { confirmAction } from '@/utils/dialog'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const mobileNav = ref(false)
const collapsed = ref(localStorage.getItem('aihealth_sidebar_collapsed') === '1')

watch(collapsed, (value) => {
  localStorage.setItem('aihealth_sidebar_collapsed', value ? '1' : '0')
})

watch(
  () => route.fullPath,
  () => {
    mobileNav.value = false
  },
)

const pageTitle = computed(() => {
  if (route.path === '/health/profile') {
    return route.query.tab === 'records' ? '健康记录' : '健康档案'
  }
  return (route.meta.title as string) || '健康总览'
})

const today = computed(() => {
  const now = new Date()
  const weekdays = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
  return now.getFullYear() + ' 年 ' + (now.getMonth() + 1) + ' 月 ' + now.getDate() + ' 日 · ' + weekdays[now.getDay()]
})

const userInitial = computed(() => {
  const name = userStore.user?.nickname || userStore.user?.username || '用户'
  return name.slice(0, 1)
})

const displayName = computed(() => userStore.user?.nickname || userStore.user?.username || '未登录')

// 刷新页面后 Pinia 状态会重置，但 token 仍在 localStorage；补拉一次用户信息。
onMounted(async () => {
  if (getToken()?.accessToken && !userStore.user) {
    try {
      await userStore.fetchProfile()
    } catch {
      // 401/网络错误已由请求层提示并跳转，这里不再重复弹窗。
    }
  }
})

function onQuickAi(): void {
  void router.push('/ai/chat')
}

async function onUserCommand(command: string): Promise<void> {
  if (command === 'settings') {
    void router.push('/settings')
    return
  }
  if (command === 'logout') {
    const confirmed = await confirmAction('退出登录后，需要重新登录才能查看个人健康数据。', '退出登录', {
      confirmText: '退出登录',
      cancelText: '取消',
      danger: true,
    })
    if (!confirmed) return
    await userStore.logout()
    await router.replace({ name: 'login' })
  }
}
</script>

<template>
  <div :class="['shell', { 'is-collapsed': collapsed }]">
    <aside class="shell__sidebar">
      <SideNav :collapsed="collapsed" />
      <button
        type="button"
        class="shell__collapse"
        :aria-label="collapsed ? '展开侧边导航' : '收起侧边导航'"
        @click="collapsed = !collapsed"
      >
        <el-icon><Expand v-if="collapsed" /><Fold v-else /></el-icon>
      </button>
    </aside>

    <el-drawer v-model="mobileNav" direction="ltr" size="278px" :with-header="false" class="nav-drawer">
      <SideNav @navigate="mobileNav = false" />
    </el-drawer>

    <div class="shell__workspace">
      <header class="topbar">
        <div class="topbar__left">
          <button type="button" class="topbar__menu" aria-label="打开导航菜单" @click="mobileNav = true">
            <el-icon><MenuIcon /></el-icon>
          </button>
          <div class="topbar__title">
            <span class="topbar__crumb">智能健康管理</span>
            <h2>{{ pageTitle }}</h2>
          </div>
        </div>

        <div class="topbar__right">
          <span class="topbar__date">
            <el-icon aria-hidden="true"><Calendar /></el-icon>
            {{ today }}
          </span>
          <button type="button" class="topbar__ai" @click="onQuickAi">
            <el-icon><ChatDotRound /></el-icon>
            <span>问安</span>
          </button>
          <el-dropdown trigger="click" @command="onUserCommand">
            <button type="button" class="topbar__user" aria-label="账号操作">
              <el-avatar :size="32" :src="userStore.user?.avatar || undefined" class="topbar__avatar">
                {{ userInitial }}
              </el-avatar>
              <span class="topbar__username">{{ displayName }}</span>
              <el-icon class="topbar__arrow"><ArrowDown /></el-icon>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="settings">个人设置</el-dropdown-item>
                <el-dropdown-item command="logout" divided>
                  <el-icon><SwitchButton /></el-icon>
                  退出登录
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>

      <main class="shell__content">
        <router-view />
      </main>
    </div>
  </div>
</template>

<style scoped>
.shell {
  display: flex;
  height: 100dvh;
  min-height: 100%;
  background: var(--brand-ivory);
  overflow: hidden;
}
.shell__sidebar {
  position: relative;
  flex: 0 0 var(--layout-sidebar-width);
  width: var(--layout-sidebar-width);
  height: 100%;
  transition: width var(--dur-base) var(--ease-out), flex-basis var(--dur-base) var(--ease-out);
  z-index: 30;
}
.is-collapsed .shell__sidebar {
  flex-basis: var(--layout-sidebar-collapsed);
  width: var(--layout-sidebar-collapsed);
}
.shell__collapse {
  position: absolute;
  top: 26px;
  right: -12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border: 1px solid var(--neutral-border);
  border-radius: 50%;
  background: var(--neutral-0);
  color: var(--neutral-500);
  box-shadow: var(--shadow-xs);
  cursor: pointer;
  z-index: 2;
}
.shell__collapse:hover {
  color: var(--brand-forest-700);
  border-color: var(--neutral-border-strong);
}
.shell__workspace {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  height: 100%;
}
.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex: 0 0 auto;
  height: var(--layout-header-height);
  padding: 0 var(--layout-page-gutter);
  background: var(--neutral-0);
  border-bottom: 1px solid var(--neutral-border);
  z-index: 20;
}
.topbar__left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.topbar__menu {
  display: none;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-sm);
  background: var(--neutral-0);
  color: var(--neutral-700);
  cursor: pointer;
}
.topbar__title {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}
.topbar__crumb {
  font-size: var(--fs-11);
  letter-spacing: 0.1em;
  color: var(--neutral-400);
}
.topbar__title h2 {
  font-size: var(--fs-15);
  font-weight: 650;
  color: var(--neutral-900);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.topbar__right {
  display: flex;
  align-items: center;
  gap: 14px;
  min-width: 0;
}
.topbar__date {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--fs-12);
  color: var(--neutral-500);
  white-space: nowrap;
}
.topbar__ai {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 14px;
  border: 1px solid var(--brand-teal-100);
  border-radius: var(--radius-pill);
  background: var(--brand-sage-50);
  color: var(--brand-forest-700);
  font-family: inherit;
  font-size: var(--fs-12);
  font-weight: 600;
  cursor: pointer;
  transition: background var(--dur-fast) var(--ease-out), border-color var(--dur-fast) var(--ease-out);
}
.topbar__ai:hover {
  background: var(--brand-sage-100);
  border-color: var(--brand-teal-500);
}
.topbar__user {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 38px;
  padding: 0 10px 0 4px;
  border: 1px solid transparent;
  border-radius: var(--radius-pill);
  background: transparent;
  cursor: pointer;
  font-family: inherit;
}
.topbar__user:hover {
  border-color: var(--neutral-border);
  background: var(--neutral-25);
}
.topbar__avatar {
  background: var(--brand-forest-700);
  color: var(--brand-on-dark);
  font-size: var(--fs-13);
  font-weight: 650;
}
.topbar__username {
  max-width: 140px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-800);
}
.topbar__arrow {
  font-size: 12px;
  color: var(--neutral-400);
}
.shell__content {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  scroll-behavior: smooth;
}
@media (max-width: 1180px) {
  .topbar__date {
    display: none;
  }
}
@media (max-width: 1024px) {
  .shell__sidebar {
    display: none;
  }
  .topbar__menu {
    display: inline-flex;
  }
  .topbar {
    padding: 0 18px;
  }
}
@media (max-width: 720px) {
  .topbar {
    gap: 8px;
    padding: 0 14px;
  }
  .topbar__ai span {
    display: none;
  }
  .topbar__ai {
    width: 34px;
    padding: 0;
    justify-content: center;
  }
  .topbar__username {
    display: none;
  }
  .topbar__crumb {
    display: none;
  }
}
</style>

<style>
.nav-drawer .el-drawer__body {
  padding: 0;
  background: var(--brand-forest-900);
  overflow: hidden;
}
</style>
