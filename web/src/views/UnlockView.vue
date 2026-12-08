<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { useContextStore } from '../stores/context'

const router = useRouter()
const context = useContextStore()
const password = ref('')
const error = ref('')
const passwordInput = ref<HTMLInputElement | null>(null)

// 深链/刷新时预热 CSRF token，失败静默（提交时再报错）
onMounted(async () => {
  try { await context.load() } catch { /* 忽略 */ }
  // SPA 动态渲染下原生 autofocus 不生效，挂载后显式聚焦
  await nextTick()
  passwordInput.value?.focus()
})

async function submit() {
  error.value = ''
  try {
    await api('/vault/unlock', {
      method: 'POST',
      body: JSON.stringify({ masterPassword: password.value }),
    })
    await context.load()
    router.push('/vault')
  } catch (e: any) {
    error.value = e.message
  }
}
</script>

<template>
  <main class="auth-page">
    <div class="auth-card">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">
            <rect x="4" y="10" width="16" height="10" rx="2" />
            <path d="M8 10V7a4 4 0 0 1 8 0v3" />
          </svg>
        </span>
        <span>密匣</span>
      </div>
      <h1>解锁密码库</h1>
      <p class="auth-subtitle">输入主密码以访问保存在 NAS 上的密码库。</p>

      <form @submit.prevent="submit">
        <div class="field">
          <label for="unlock-password">主密码</label>
          <input id="unlock-password" ref="passwordInput" data-testid="password" v-model="password" type="password" autofocus />
        </div>
        <button type="submit" class="btn-primary btn-block auth-submit">解锁</button>
      </form>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
    </div>
  </main>
</template>

<style scoped>
.brand {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 18px;
  font-size: 13px;
  font-weight: 600;
  color: var(--muted);
}

.brand-mark {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  background: var(--primary-soft);
  color: var(--primary);
}
</style>