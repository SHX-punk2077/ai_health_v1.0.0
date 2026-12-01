import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { getToken } from '@/utils/auth'

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/login/LoginView.vue'),
    meta: { public: true, title: '登录' },
  },
  {
    path: '/register',
    name: 'register',
    component: () => import('@/views/login/RegisterView.vue'),
    meta: { public: true, title: '注册' },
  },
  {
    path: '/',
    component: () => import('@/layouts/DefaultLayout.vue'),
    redirect: '/dashboard',
    children: [
      {
        path: 'dashboard',
        name: 'dashboard',
        component: () => import('@/views/dashboard/DashboardView.vue'),
        meta: { title: '健康总览' },
      },
      {
        path: 'health/profile',
        name: 'health-profile',
        component: () => import('@/views/health/ProfileView.vue'),
        meta: { title: '健康档案' },
      },
      {
        path: 'ai/chat',
        name: 'ai-chat',
        component: () => import('@/views/ai/ChatView.vue'),
        meta: { title: '问安' },
      },
      {
        path: 'sport',
        name: 'sport-home',
        component: () => import('@/views/sport/SportHomeView.vue'),
        meta: { title: '运动管理' },
      },
      {
        path: 'sport/config',
        name: 'sport-config',
        component: () => import('@/views/sport/SportConfigView.vue'),
        meta: { title: '运动配置' },
      },
      {
        path: 'sport/advice',
        name: 'sport-advice',
        component: () => import('@/views/sport/SportAdviceView.vue'),
        meta: { title: '生成运动建议' },
      },
      {
        path: 'sport/history',
        name: 'sport-history',
        component: () => import('@/views/sport/SportHistoryView.vue'),
        meta: { title: '运动建议历史' },
      },
      {
        path: 'sport/history/:id',
        name: 'sport-advice-detail',
        component: () => import('@/views/sport/SportAdviceDetailView.vue'),
        meta: { title: '运动建议详情' },
      },
      {
        path: 'settings',
        name: 'settings',
        component: () => import('@/views/settings/SettingsView.vue'),
        meta: { title: '个人设置' },
      },
      {
        path: 'sport/library',
        name: 'sport-library',
        component: () => import('@/views/sport/SportLibraryView.vue'),
        meta: { title: '运动知识库' },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    component: () => import('@/views/error/NotFound.vue'),
    meta: { public: true, title: '404' },
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

// 全局守卫：非公开页必须已登录
router.beforeEach((to) => {
  document.title = (to.meta.title as string) || 'AI 健康管理系统'
  if (to.meta.public) return true
  if (!getToken()?.accessToken) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
