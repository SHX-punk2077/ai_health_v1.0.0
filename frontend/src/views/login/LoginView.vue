<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { ChatDotRound, CircleCheck, Lock, User } from '@element-plus/icons-vue'
import { useUserStore } from '@/stores/user'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const formRef = ref<FormInstance>()
const form = reactive({ account: '', password: '' })
const submitting = ref(false)

const rules: FormRules = {
  account: [{ required: true, message: '请输入用户名、邮箱或手机号', trigger: 'blur' }],
  password: [{ required: true, min: 8, message: '密码长度至少为 8 位', trigger: 'blur' }],
}

async function onSubmit() {
  if (submitting.value || !formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return

  submitting.value = true
  try {
    await userStore.login(form.account.trim(), form.password)
    const redirect = route.query.redirect
    const target = typeof redirect === 'string' && redirect.startsWith('/') ? redirect : '/dashboard'
    await router.replace(target)
    ElMessage.success('登录成功，欢迎回来')
  } catch {
    // 错误提示由请求拦截器统一处理（认证失败、网络异常等）
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <section class="login-brand" aria-label="平台介绍">
      <div class="login-brand__top">
        <span class="login-brand__mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none">
            <path
              d="M12 3.5c3.9 0 7 3 7 6.8 0 4.6-4.2 8.2-7 10.2-2.8-2-7-5.6-7-10.2 0-3.8 3.1-6.8 7-6.8Z"
              stroke="currentColor"
              stroke-width="1.5"
              stroke-linejoin="round"
            />
            <path
              d="M7.8 12.4h2.3l1.3-2.6 1.7 4.4 1.2-2.1h1.9"
              stroke="currentColor"
              stroke-width="1.5"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
        </span>
        <span class="login-brand__name">AI 健康管理平台</span>
      </div>

      <div class="login-brand__body">
        <p class="login-brand__eyebrow">把健康管理，过成日常</p>
        <h1>
          <span class="login-brand__title-accent">健康记录不必复杂</span><br /><span>一点一滴，慢慢来</span>
        </h1>
        <p class="login-brand__desc">
          汇集健康档案、测量记录与运动建议，并由可溯源的知识检索为你提供健康问答。数据如何使用，始终由你决定。
        </p>

        <ul class="login-brand__features">
          <li>
            <el-icon><User aria-hidden="true" /></el-icon>
            <div><strong>个人健康档案</strong><span>按登录身份隔离的健康数据空间</span></div>
          </li>
          <li>
            <el-icon><Lock aria-hidden="true" /></el-icon>
            <div><strong>逐次授权</strong><span>个人健康咨询每次单独授权，拒绝即不读取</span></div>
          </li>
          <li>
            <el-icon><ChatDotRound aria-hidden="true" /></el-icon>
            <div><strong>有据可查</strong><span>知识问答展示引用来源，便于核对</span></div>
          </li>
        </ul>
      </div>

      <p class="login-brand__foot">健康建议仅供参考，不能替代医生诊断。如出现急性不适，请及时就医。</p>
    </section>

    <section class="login-panel">
      <div class="login-card">
        <div class="login-card__brand">
          <span class="login-card__mark" aria-hidden="true">
            <svg viewBox="0 0 24 24" fill="none">
              <path
                d="M12 3.5c3.9 0 7 3 7 6.8 0 4.6-4.2 8.2-7 10.2-2.8-2-7-5.6-7-10.2 0-3.8 3.1-6.8 7-6.8Z"
                stroke="currentColor"
                stroke-width="1.5"
                stroke-linejoin="round"
              />
              <path
                d="M7.8 12.4h2.3l1.3-2.6 1.7 4.4 1.2-2.1h1.9"
                stroke="currentColor"
                stroke-width="1.5"
                stroke-linecap="round"
                stroke-linejoin="round"
              />
            </svg>
          </span>
          <span>AI 健康管理平台</span>
        </div>

        <h2 class="login-card__title">登录</h2>
        <p class="login-card__subtitle">使用你的账号继续管理个人健康数据</p>

        <el-form
          ref="formRef"
          :model="form"
          :rules="rules"
          label-position="top"
          size="large"
          class="login-form"
          @submit.prevent="onSubmit"
        >
          <el-form-item label="账号" prop="account">
            <el-input
              v-model="form.account"
              placeholder="请输入用户名、邮箱或手机号"
              :prefix-icon="User"
              clearable
              autocomplete="username"
            />
          </el-form-item>
          <el-form-item label="密码" prop="password">
            <el-input
              v-model="form.password"
              type="password"
              show-password
              placeholder="请输入登录密码"
              :prefix-icon="Lock"
              autocomplete="current-password"
              @keyup.enter="onSubmit"
            />
          </el-form-item>

          <el-button type="primary" size="large" class="login-form__submit" :loading="submitting" native-type="submit">
            登录
          </el-button>

          <p class="login-form__hint">
            <el-icon><CircleCheck aria-hidden="true" /></el-icon>
            没有账号？<router-link :to="{ name: 'register' }">立即注册</router-link>；忘记密码请联系管理员重置
          </p>
        </el-form>

        <div class="login-card__privacy">
          <strong>数据使用说明</strong>
          <span>健康数据仅用于你本人的健康管理；个人健康咨询需你每次明确授权，授权前不会读取个人健康数据。</span>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.login-page {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
  min-height: 100dvh;
  background: var(--brand-ivory);
}
.login-brand {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 48px;
  padding: 52px 64px 44px;
  overflow: hidden;
  background: var(--brand-forest-900);
  color: #fff;
}
.login-brand::before,
.login-brand::after {
  content: '';
  position: absolute;
  border-radius: 50%;
  border: 1px solid rgba(255, 255, 255, 0.08);
  pointer-events: none;
}
.login-brand::before {
  width: 520px;
  height: 520px;
  right: -220px;
  bottom: -180px;
}
.login-brand::after {
  width: 300px;
  height: 300px;
  right: -110px;
  bottom: -70px;
  border-color: rgba(47, 156, 143, 0.22);
}
.login-brand__top {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  z-index: 1;
}
.login-brand__mark,
.login-card__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  border-radius: 12px;
}
.login-brand__mark {
  background: rgba(255, 255, 255, 0.1);
  border: 1px solid rgba(255, 255, 255, 0.16);
  color: var(--brand-teal-100);
}
.login-brand__mark svg,
.login-card__mark svg {
  width: 23px;
  height: 23px;
}
.login-brand__name {
  font-size: var(--fs-15);
  font-weight: 650;
  letter-spacing: 0.03em;
}
.login-brand__body {
  position: relative;
  z-index: 1;
  max-width: 520px;
}
.login-brand__eyebrow {
  font-size: var(--fs-11);
  font-weight: 600;
  letter-spacing: 0.16em;
  color: var(--brand-teal-100);
}
.login-brand__body h1 {
  margin: 18px 0 16px;
  font-size: 34px;
  font-weight: 700;
  line-height: 1.32;
  letter-spacing: -0.01em;
  /* base.css 给全局 h1 定了 --neutral-900，深色面板上会变成近黑色，这里必须显式覆盖 */
  color: var(--brand-on-dark);
}
.login-brand__body h1 span {
  color: var(--brand-on-dark);
}
/* 高亮跳色只给第一行，第二行保持白色，避免两行都在抢视觉重心 */
.login-brand__body h1 span.login-brand__title-accent {
  color: var(--brand-accent-mint);
}
.login-brand__desc {
  font-size: var(--fs-14);
  line-height: 1.85;
  color: rgba(255, 255, 255, 0.82);
}
.login-brand__features {
  display: flex;
  flex-direction: column;
  gap: 18px;
  margin: 34px 0 0;
  padding: 0;
  list-style: none;
}
.login-brand__features li {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.login-brand__features .el-icon {
  flex: 0 0 auto;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  background: rgba(255, 255, 255, 0.07);
  color: var(--brand-teal-100);
  font-size: 16px;
}
.login-brand__features strong {
  display: block;
  font-size: var(--fs-13);
  font-weight: 600;
}
.login-brand__features span {
  display: block;
  margin-top: 3px;
  font-size: var(--fs-12);
  color: rgba(255, 255, 255, 0.55);
}
.login-brand__foot {
  position: relative;
  z-index: 1;
  font-size: var(--fs-11);
  color: rgba(255, 255, 255, 0.4);
}
.login-panel {
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 40px 32px;
}
.login-card {
  width: 100%;
  max-width: 404px;
  padding: 36px 36px 30px;
  background: var(--neutral-0);
  border: 1px solid var(--neutral-border);
  border-radius: 22px;
  box-shadow: var(--shadow-sm);
}
.login-card__brand {
  display: none;
  align-items: center;
  gap: 10px;
  margin-bottom: 26px;
  font-size: var(--fs-14);
  font-weight: 650;
  color: var(--brand-forest-700);
}
.login-card__mark {
  width: 34px;
  height: 34px;
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
}
.login-card__title {
  font-size: var(--fs-28);
  font-weight: 700;
  color: var(--neutral-900);
  letter-spacing: -0.01em;
}
.login-card__subtitle {
  margin-top: 8px;
  font-size: var(--fs-13);
  color: var(--neutral-500);
}
.login-form {
  margin-top: 28px;
}
.login-form__submit {
  width: 100%;
  margin-top: 6px;
}
.login-form__hint {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 16px;
  font-size: var(--fs-12);
  line-height: 1.6;
  color: var(--neutral-400);
}
.login-form__hint .el-icon {
  flex: 0 0 auto;
  margin-top: 2px;
  color: var(--state-success);
}
.login-form__hint a {
  color: var(--brand-forest-700);
  font-weight: 600;
}
.login-card__privacy {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 26px;
  padding: 14px 16px;
  border-radius: var(--radius-md);
  background: var(--brand-sage-50);
  border: 1px solid var(--brand-sage-100);
}
.login-card__privacy strong {
  font-size: var(--fs-12);
  font-weight: 650;
  color: var(--brand-forest-700);
}
.login-card__privacy span {
  font-size: var(--fs-11);
  line-height: 1.7;
  color: var(--neutral-600);
}
@media (max-width: 960px) {
  .login-page {
    grid-template-columns: minmax(0, 1fr);
  }
  .login-brand {
    display: none;
  }
  .login-panel {
    padding: 24px 18px;
    background: var(--brand-ivory);
  }
  .login-card {
    padding: 28px 24px 24px;
  }
  .login-card__brand {
    display: flex;
  }
  .login-card__title {
    font-size: var(--fs-24);
  }
}
</style>
