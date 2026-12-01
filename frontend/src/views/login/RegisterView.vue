<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { Lock, User } from '@element-plus/icons-vue'
import { register } from '@/api/auth'

const router = useRouter()

const formRef = ref<FormInstance>()
const submitting = ref(false)
const form = reactive({
  username: '',
  nickname: '',
  password: '',
  confirmPassword: '',
  email: '',
})

const rules: FormRules = {
  username: [
    { required: true, message: '请输入用户名', trigger: 'blur' },
    { min: 3, max: 50, message: '用户名长度为 3~50 个字符', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 8, max: 64, message: '密码长度为 8~64 位', trigger: 'blur' },
  ],
  confirmPassword: [{ required: true, message: '请再次输入密码', trigger: 'blur' }],
  email: [{ type: 'email', message: '请输入正确的邮箱地址', trigger: 'blur' }],
}

async function onSubmit() {
  if (submitting.value || !formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return
  if (form.password !== form.confirmPassword) {
    ElMessage.error('两次输入的密码不一致')
    return
  }
  submitting.value = true
  try {
    await register({
      username: form.username.trim(),
      password: form.password,
      ...(form.nickname.trim() ? { nickname: form.nickname.trim() } : {}),
      ...(form.email.trim() ? { email: form.email.trim() } : {}),
    })
    ElMessage.success('注册成功，请使用新账号登录')
    await router.replace({ name: 'login' })
  } catch {
    // 错误提示由请求拦截器统一处理（用户名已存在、参数不合法等）
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="register-page">
    <section class="register-card" aria-label="注册账号">
      <div class="register-card__brand">
        <span class="register-card__mark" aria-hidden="true">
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

      <h1 class="register-card__title">创建账号</h1>
      <p class="register-card__subtitle">注册后将以普通用户身份登录，健康数据按账号隔离。</p>

      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-position="top"
        size="large"
        class="register-form"
        @submit.prevent="onSubmit"
      >
        <el-form-item label="用户名" prop="username">
          <el-input
            v-model="form.username"
            placeholder="3~50 个字符，登录时使用"
            :prefix-icon="User"
            clearable
            autocomplete="username"
          />
        </el-form-item>
        <el-form-item label="昵称（可选）" prop="nickname">
          <el-input v-model="form.nickname" placeholder="不填则与用户名相同" maxlength="50" />
        </el-form-item>
        <el-form-item label="密码" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            show-password
            placeholder="8~64 位"
            :prefix-icon="Lock"
            autocomplete="new-password"
          />
        </el-form-item>
        <el-form-item label="确认密码" prop="confirmPassword">
          <el-input
            v-model="form.confirmPassword"
            type="password"
            show-password
            placeholder="请再次输入密码"
            :prefix-icon="Lock"
            autocomplete="new-password"
            @keyup.enter="onSubmit"
          />
        </el-form-item>
        <el-form-item label="邮箱（可选）" prop="email">
          <el-input v-model="form.email" placeholder="用于后续找回账号" autocomplete="email" />
        </el-form-item>

        <el-button
          type="primary"
          size="large"
          class="register-form__submit"
          :loading="submitting"
          native-type="submit"
        >
          注册
        </el-button>

        <p class="register-form__link">
          已有账号？
          <router-link :to="{ name: 'login' }">返回登录</router-link>
        </p>
      </el-form>

      <p class="register-card__privacy">
        注册只创建账号，不会自动采集健康数据。健康数据仅在你本人登录后由你主动填写；个人健康咨询仍需每次单独授权。
      </p>
    </section>
  </div>
</template>

<style scoped>
.register-page {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 100dvh;
  padding: 40px 20px;
  background: var(--brand-ivory);
}
.register-card {
  width: 100%;
  max-width: 460px;
  padding: 32px;
  border: 1px solid var(--neutral-border);
  border-radius: var(--radius-lg);
  background: var(--neutral-0);
  box-shadow: var(--shadow-md);
}
.register-card__brand {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: var(--fs-14);
  font-weight: 600;
  color: var(--neutral-800);
}
.register-card__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 12px;
  color: #eaf6f0;
  background: linear-gradient(150deg, var(--brand-forest-600), var(--brand-forest-900));
}
.register-card__mark > svg {
  width: 22px;
  height: 22px;
}
.register-card__title {
  margin-top: 22px;
  font-size: var(--fs-24);
  color: var(--neutral-900);
}
.register-card__subtitle {
  margin-top: 6px;
  font-size: var(--fs-13);
  line-height: 1.65;
  color: var(--neutral-500);
}
.register-form {
  margin-top: 20px;
}
.register-form__submit {
  width: 100%;
  margin-top: 4px;
}
.register-form__link {
  margin-top: 14px;
  font-size: var(--fs-13);
  text-align: center;
  color: var(--neutral-500);
}
.register-form__link a {
  color: var(--brand-forest-700);
  font-weight: 600;
}
.register-card__privacy {
  margin-top: 20px;
  padding-top: 14px;
  border-top: 1px dashed var(--neutral-border);
  font-size: var(--fs-11);
  line-height: 1.7;
  color: var(--neutral-400);
}
</style>
