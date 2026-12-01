<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { ChatDotRound, CircleCheck, DataLine, Key, Lock, User } from '@element-plus/icons-vue'
import PageHeader from '@/components/ui/PageHeader.vue'
import SectionCard from '@/components/ui/SectionCard.vue'
import ErrorState from '@/components/ui/ErrorState.vue'
import LoadingState from '@/components/ui/LoadingState.vue'
import StatusIndicator from '@/components/ui/StatusIndicator.vue'
import { changePassword } from '@/api/auth'
import { updateProfile } from '@/api/user'
import { useUserStore } from '@/stores/user'
import { clearToken } from '@/utils/auth'

const router = useRouter()
const userStore = useUserStore()

const loading = ref(false)
const loadError = ref(false)

const profileFormRef = ref<FormInstance>()
const profileSaving = ref(false)
const profileForm = reactive({ nickname: '', email: '', phone: '' })

const passwordFormRef = ref<FormInstance>()
const passwordSaving = ref(false)
const passwordForm = reactive({ oldPassword: '', newPassword: '', confirmPassword: '' })

const profileRules: FormRules = {
  nickname: [
    { required: true, message: '请输入昵称', trigger: 'blur' },
    { max: 50, message: '昵称长度不能超过 50 个字符', trigger: 'blur' },
  ],
  email: [
    {
      validator: (_rule, value: string, callback) => {
        if (!value || !value.trim()) return callback()
        const valid = /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value.trim())
        return valid ? callback() : callback(new Error('请输入有效的邮箱地址'))
      },
      trigger: 'blur',
    },
  ],
  phone: [
    {
      validator: (_rule, value: string, callback) => {
        if (!value || !value.trim()) return callback()
        const valid = /^[0-9+\-\s]{6,20}$/.test(value.trim())
        return valid ? callback() : callback(new Error('请输入 6 至 20 位的有效联系电话'))
      },
      trigger: 'blur',
    },
  ],
}

const passwordRules: FormRules = {
  oldPassword: [{ required: true, min: 8, message: '请输入当前密码（至少 8 位）', trigger: 'blur' }],
  newPassword: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 8, max: 64, message: '新密码长度需为 8 至 64 位', trigger: 'blur' },
    {
      validator: (_rule, value: string, callback) => {
        if (value && value === passwordForm.oldPassword) return callback(new Error('新密码不能与当前密码相同'))
        return callback()
      },
      trigger: 'blur',
    },
  ],
  confirmPassword: [
    { required: true, message: '请再次输入新密码', trigger: 'blur' },
    {
      validator: (_rule, value: string, callback) => {
        if (value !== passwordForm.newPassword) return callback(new Error('两次输入的新密码不一致'))
        return callback()
      },
      trigger: 'blur',
    },
  ],
}

const roleLabels: Record<string, string> = {
  super_admin: '超级管理员',
  admin: '管理员',
  user: '普通用户',
  doctor: '医生',
}

const displayRoles = computed(() => {
  const roles = userStore.user?.roles ?? []
  if (!roles.length) return ['普通用户']
  return roles.map((role) => roleLabels[role] ?? role)
})

const statusLabel = computed(() => (userStore.user?.status === 0 ? '已禁用' : '正常'))
const statusTone = computed(() => (userStore.user?.status === 0 ? 'danger' : 'success'))
const avatarText = computed(() => {
  const name = userStore.user?.nickname || userStore.user?.username || '用户'
  return name.slice(0, 1)
})

function fillProfileForm(): void {
  profileForm.nickname = userStore.user?.nickname ?? ''
  profileForm.email = userStore.user?.email ?? ''
  profileForm.phone = userStore.user?.phone ?? ''
}

async function loadUser(): Promise<void> {
  loading.value = true
  loadError.value = false
  try {
    await userStore.fetchProfile()
    fillProfileForm()
  } catch {
    loadError.value = true
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  if (!userStore.user) {
    await loadUser()
  } else {
    fillProfileForm()
  }
})

async function onSaveProfile(): Promise<void> {
  if (profileSaving.value || !profileFormRef.value) return
  const valid = await profileFormRef.value.validate().catch(() => false)
  if (!valid) return

  profileSaving.value = true
  try {
    const payload: { nickname?: string; email?: string; phone?: string } = {}
    const original = {
      nickname: userStore.user?.nickname ?? '',
      email: userStore.user?.email ?? '',
      phone: userStore.user?.phone ?? '',
    }
    const nickname = profileForm.nickname.trim()
    const email = profileForm.email.trim()
    const phone = profileForm.phone.trim()
    if (nickname !== original.nickname) payload.nickname = nickname
    if (email !== original.email) payload.email = email
    if (phone !== original.phone) payload.phone = phone

    if (!Object.keys(payload).length) {
      ElMessage.info('个人资料没有变化')
      return
    }

    const updated = await updateProfile(payload)
    userStore.user = updated
    fillProfileForm()
    ElMessage.success('个人资料已保存')
  } catch {
    // 错误提示由请求拦截器统一处理
  } finally {
    profileSaving.value = false
  }
}

async function onChangePassword(): Promise<void> {
  if (passwordSaving.value || !passwordFormRef.value) return
  const valid = await passwordFormRef.value.validate().catch(() => false)
  if (!valid) return

  passwordSaving.value = true
  try {
    await changePassword({
      oldPassword: passwordForm.oldPassword,
      newPassword: passwordForm.newPassword,
    })
    ElMessage.success('密码修改成功，请使用新密码重新登录')
    clearToken()
    userStore.user = null
    await router.replace({ name: 'login' })
  } catch {
    // 错误提示由请求拦截器统一处理（如当前密码不正确）
  } finally {
    passwordSaving.value = false
  }
}

const privacyItems = [
  {
    icon: DataLine,
    title: '健康数据仅用于本人健康管理',
    desc: '健康档案与健康记录按登录身份隔离存储与查询，不会展示给其他账号。',
  },
  {
    icon: Lock,
    title: '个人健康咨询逐次授权',
    desc: '每次向问安发起个人健康咨询前，都需要你单独确认；拒绝授权时不会读取个人健康数据。',
  },
  {
    icon: ChatDotRound,
    title: '知识问答展示引用来源',
    desc: '知识类回答会列出来源资料，便于核对信息；没有可靠依据时会明确提示，而不是编造答案。',
  },
  {
    icon: CircleCheck,
    title: '运动建议需确认后保存',
    desc: 'AI 生成的只是建议草稿，只有你点击确认后才会保存为正式运动建议记录。',
  },
]
</script>

<template>
  <div class="app-page">
    <PageHeader
      eyebrow="账号与数据"
      title="个人设置"
      description="管理个人资料、登录密码，以及了解健康数据在平台中的使用方式。"
    />

    <LoadingState v-if="loading" text="正在加载账号信息" :rows="4" />
    <ErrorState v-else-if="loadError" description="账号信息加载失败，请检查网络连接后重试。" @retry="loadUser" />

    <div v-else class="app-grid settings-grid">
      <div class="settings-main">
        <SectionCard title="个人资料" subtitle="昵称、邮箱与联系电话仅用于账号信息展示。">
          <el-form ref="profileFormRef" :model="profileForm" :rules="profileRules" label-position="top" class="profile-form">
            <div class="profile-form__grid">
              <el-form-item label="昵称" prop="nickname">
                <el-input v-model="profileForm.nickname" maxlength="50" placeholder="请输入昵称" :prefix-icon="User" />
              </el-form-item>
              <el-form-item label="邮箱（可选）" prop="email">
                <el-input v-model="profileForm.email" maxlength="100" placeholder="用于接收账号通知" clearable />
              </el-form-item>
              <el-form-item label="联系电话（可选）" prop="phone">
                <el-input v-model="profileForm.phone" maxlength="20" placeholder="请输入联系电话" clearable />
              </el-form-item>
              <el-form-item label="用户名">
                <el-input :model-value="userStore.user?.username || '—'" disabled />
              </el-form-item>
            </div>
            <div class="profile-form__actions">
              <el-button type="primary" :loading="profileSaving" @click="onSaveProfile">保存资料</el-button>
              <el-button :disabled="profileSaving" @click="fillProfileForm">还原修改</el-button>
            </div>
          </el-form>
        </SectionCard>

        <SectionCard title="安全设置" subtitle="修改密码后，该账号在所有设备上的登录状态都会失效。">
          <el-form
            ref="passwordFormRef"
            :model="passwordForm"
            :rules="passwordRules"
            label-position="top"
            class="password-form"
          >
            <div class="password-form__grid">
              <el-form-item label="当前密码" prop="oldPassword">
                <el-input
                  v-model="passwordForm.oldPassword"
                  type="password"
                  show-password
                  autocomplete="current-password"
                  placeholder="请输入当前密码"
                  :prefix-icon="Key"
                />
              </el-form-item>
              <el-form-item label="新密码" prop="newPassword">
                <el-input
                  v-model="passwordForm.newPassword"
                  type="password"
                  show-password
                  autocomplete="new-password"
                  placeholder="8 至 64 位，建议包含字母与数字"
                  :prefix-icon="Lock"
                />
              </el-form-item>
              <el-form-item label="确认新密码" prop="confirmPassword">
                <el-input
                  v-model="passwordForm.confirmPassword"
                  type="password"
                  show-password
                  autocomplete="new-password"
                  placeholder="请再次输入新密码"
                  :prefix-icon="Lock"
                />
              </el-form-item>
            </div>
            <div class="profile-form__actions">
              <el-button type="primary" :loading="passwordSaving" @click="onChangePassword">修改密码</el-button>
              <span class="faint small">修改成功后需要重新登录</span>
            </div>
          </el-form>
        </SectionCard>

        <SectionCard title="数据授权与隐私" subtitle="以下说明描述了平台当前实际采用的数据使用方式。">
          <ul class="privacy-list">
            <li v-for="item in privacyItems" :key="item.title">
              <span class="privacy-list__icon" aria-hidden="true"><component :is="item.icon" /></span>
              <div>
                <p class="privacy-list__title">{{ item.title }}</p>
                <p class="privacy-list__desc">{{ item.desc }}</p>
              </div>
            </li>
          </ul>
          <p class="privacy-note">健康建议仅供参考，不能替代医生诊断；如出现胸痛、呼吸困难等急性症状，请立即就医。</p>
        </SectionCard>
      </div>

      <aside class="settings-side">
        <SectionCard title="账号信息" tone="sage">
          <div class="account-card">
            <el-avatar :size="56" :src="userStore.user?.avatar || undefined" class="account-card__avatar">
              {{ avatarText }}
            </el-avatar>
            <div class="account-card__identity">
              <p class="account-card__name">{{ userStore.user?.nickname || userStore.user?.username }}</p>
              <p class="account-card__username">用户名：{{ userStore.user?.username || '—' }}</p>
            </div>
            <div class="account-card__meta">
              <div class="account-card__row">
                <span>账号状态</span>
                <StatusIndicator :label="statusLabel" :tone="statusTone" />
              </div>
              <div class="account-card__row">
                <span>账号角色</span>
                <span class="account-card__roles">
                  <el-tag v-for="role in displayRoles" :key="role" size="small" effect="plain" round>{{ role }}</el-tag>
                </span>
              </div>
            </div>
          </div>
        </SectionCard>

        <SectionCard title="快捷入口">
          <div class="shortcut-list">
            <button type="button" class="shortcut" @click="router.push('/health/profile')">
              <span class="shortcut__icon"><el-icon><User /></el-icon></span>
              <div><strong>健康档案</strong><span>查看与编辑个人健康信息</span></div>
            </button>
            <button type="button" class="shortcut" @click="router.push('/health/profile?tab=records')">
              <span class="shortcut__icon"><el-icon><DataLine /></el-icon></span>
              <div><strong>健康记录</strong><span>浏览历史测量与趋势</span></div>
            </button>
            <button type="button" class="shortcut" @click="router.push('/ai/chat')">
              <span class="shortcut__icon"><el-icon><ChatDotRound /></el-icon></span>
              <div><strong>问安</strong><span>知识问答与个人健康咨询</span></div>
            </button>
          </div>
        </SectionCard>

        <SectionCard title="安全提示">
          <p class="safety-text">
            请勿将账号借给他人使用。公共设备使用完毕后，请及时退出登录；如发现异常登录，请立即修改密码。
          </p>
        </SectionCard>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.settings-grid {
  align-items: start;
}
.settings-main {
  grid-column: span 8;
  display: flex;
  flex-direction: column;
  gap: var(--sp-4);
  min-width: 0;
}
.settings-side {
  grid-column: span 4;
  display: flex;
  flex-direction: column;
  gap: var(--sp-4);
  min-width: 0;
}
.profile-form__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 var(--sp-4);
}
.password-form__grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 0 var(--sp-4);
}
.profile-form__actions {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.account-card {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.account-card__avatar {
  background: var(--brand-forest-700);
  color: #fff;
  font-size: var(--fs-20);
  font-weight: 650;
}
.account-card__name {
  font-size: var(--fs-18);
  font-weight: 650;
  color: var(--neutral-900);
}
.account-card__username {
  margin-top: 3px;
  font-size: var(--fs-12);
  color: var(--neutral-500);
}
.account-card__meta {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-top: 14px;
  border-top: 1px solid var(--neutral-border);
}
.account-card__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: var(--fs-12);
  color: var(--neutral-500);
}
.account-card__roles {
  display: inline-flex;
  gap: 6px;
  flex-wrap: wrap;
  justify-content: flex-end;
}
.privacy-list {
  display: flex;
  flex-direction: column;
  gap: 16px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.privacy-list li {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.privacy-list__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 36px;
  height: 36px;
  border-radius: var(--radius-sm);
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
  font-size: 17px;
}
.privacy-list__title {
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-800);
}
.privacy-list__desc {
  margin-top: 3px;
  font-size: var(--fs-12);
  line-height: 1.7;
  color: var(--neutral-500);
}
.privacy-note {
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px dashed var(--neutral-border);
  font-size: var(--fs-12);
  line-height: 1.7;
  color: var(--state-warning-strong);
}
.shortcut-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.shortcut {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 10px 8px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  text-align: left;
  font-family: inherit;
  cursor: pointer;
  transition: background var(--dur-fast) var(--ease-out);
}
.shortcut:hover {
  background: var(--brand-sage-50);
}
/* 图标方块：inline-flex 居中，图标按 1em 铺满方块。
   注意：下面文案样式必须写成 .shortcut > div > span，
   否则 .shortcut span 会以更高优先级命中本容器，把它改成 block 并缩到 11px（图标偏左上）。 */
.shortcut__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
  width: 32px;
  height: 32px;
  border-radius: var(--radius-sm);
  background: var(--brand-sage-100);
  color: var(--brand-forest-700);
  font-size: 20px;
  line-height: 1;
}
.shortcut > div > strong {
  display: block;
  font-size: var(--fs-13);
  font-weight: 600;
  color: var(--neutral-800);
}
.shortcut > div > span {
  display: block;
  margin-top: 1px;
  font-size: var(--fs-11);
  color: var(--neutral-500);
}
.safety-text {
  font-size: var(--fs-12);
  line-height: 1.8;
  color: var(--neutral-500);
}
@media (max-width: 1024px) {
  .settings-main,
  .settings-side {
    grid-column: span 12;
  }
  .password-form__grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 640px) {
  .profile-form__grid,
  .password-form__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
