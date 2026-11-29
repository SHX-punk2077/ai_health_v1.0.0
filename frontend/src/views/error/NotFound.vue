<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { getToken } from '@/utils/auth'

const router = useRouter()
const loggedIn = computed(() => Boolean(getToken()?.accessToken))

function goHome() {
  void router.replace(loggedIn.value ? '/dashboard' : '/login')
}
</script>

<template>
  <main class="not-found">
    <div class="not-found__card">
      <span class="not-found__brand">
        <span class="not-found__mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
            <path
              d="M12 21c-4.2-2.4-7-6.1-7-10.1C5 7.7 7.5 5.3 10.4 5.3c1.3 0 2.5.5 3.4 1.4.9-.9 2.1-1.4 3.4-1.4 2.9 0 5.4 2.4 5.4 5.6 0 4-2.8 7.7-7 10.1z"
              fill="currentColor"
              opacity="0.9"
            />
          </svg>
        </span>
        AI 健康管理
      </span>
      <p class="not-found__code num">404</p>
      <h1>页面不存在</h1>
      <p class="not-found__desc">
        你访问的页面可能已被移动或删除。可以返回健康总览，或使用左侧导航继续浏览其他功能。
      </p>
      <div class="not-found__actions">
        <el-button type="primary" @click="goHome">
          {{ loggedIn ? '返回健康总览' : '前往登录' }}
        </el-button>
        <el-button @click="router.back()">返回上一页</el-button>
      </div>
      <p class="not-found__note">健康建议仅供参考，不能替代医生诊断。</p>
    </div>
  </main>
</template>

<style scoped>
.not-found {
  min-height: 100dvh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background:
    radial-gradient(90% 70% at 100% 0%, rgba(37, 140, 128, 0.16), transparent 60%),
    var(--brand-ivory);
}
.not-found__card {
  width: min(520px, 100%);
  padding: 40px 36px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-xl);
  background: var(--neutral-0);
  box-shadow: var(--shadow-lg);
  text-align: center;
}
.not-found__brand {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: var(--fs-13);
  font-weight: 650;
  color: var(--brand-forest-700);
}
.not-found__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 30px;
  border-radius: 9px;
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
}
.not-found__mark svg {
  width: 18px;
  height: 18px;
}
.not-found__code {
  margin-top: 22px;
  font-size: 56px;
  font-weight: 700;
  line-height: 1;
  letter-spacing: 0.04em;
  color: var(--brand-teal-700);
}
.not-found__card h1 {
  margin-top: 10px;
  font-size: var(--fs-24);
  color: var(--neutral-900);
}
.not-found__desc {
  margin: 10px auto 0;
  max-width: 380px;
  font-size: var(--fs-13);
  line-height: var(--lh-relaxed);
  color: var(--neutral-500);
}
.not-found__actions {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  flex-wrap: wrap;
  margin-top: 24px;
}
.not-found__note {
  margin-top: 22px;
  padding-top: 16px;
  border-top: 1px dashed var(--neutral-border);
  font-size: var(--fs-11);
  color: var(--neutral-400);
}
@media (max-width: 480px) {
  .not-found__card {
    padding: 28px 20px;
  }
  .not-found__code {
    font-size: 44px;
  }
}
</style>
