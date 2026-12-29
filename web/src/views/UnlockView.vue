<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { useContextStore } from '../stores/context'
import { dialog } from '../dialog'
import { t } from '../i18n'

const router = useRouter()
const context = useContextStore()
const password = ref('')
const error = ref('')
const canRestore = ref(false)
const restoring = ref(false)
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
  canRestore.value = false
  try {
    await api('/vault/unlock', {
      method: 'POST',
      body: JSON.stringify({ masterPassword: password.value }),
    })
    await context.load()
    router.push('/vault')
  } catch (e: any) {
    error.value = e.message
    // 文件损坏/无效且后端确认存在可用备份时，提供"从备份恢复"入口
    const corrupt = e.code === 'E_FILE_CORRUPT' || e.code === 'E_INVALID_FORMAT'
    canRestore.value = corrupt && e.details?.backupAvailable === true
  }
}

async function restoreFromBackup() {
  if (!password.value) {
    error.value = t('unlock.restoreNeedPassword')
    passwordInput.value?.focus()
    return
  }
  const agreed = await dialog.confirm({
    title: t('unlock.restoreConfirmTitle'),
    message: t('unlock.restoreConfirmMessage'),
    confirmText: t('unlock.restoreConfirmOk'),
    cancelText: t('unlock.restoreConfirmCancel'),
    danger: true,
  })
  if (!agreed) return

  error.value = ''
  restoring.value = true
  try {
    await api('/vault/restore-backup', {
      method: 'POST',
      body: JSON.stringify({ masterPassword: password.value, confirm: true }),
    })
    await context.load()
    router.push('/vault')
  } catch (e: any) {
    error.value = e.message
  } finally {
    restoring.value = false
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
        <span>{{ t('app.name') }}</span>
      </div>
      <h1>{{ t('unlock.title') }}</h1>
      <p class="auth-subtitle">{{ t('unlock.subtitle') }}</p>

      <form @submit.prevent="submit">
        <div class="field">
          <label for="unlock-password">{{ t('unlock.masterPassword') }}</label>
          <input id="unlock-password" ref="passwordInput" data-testid="password" v-model="password" type="password" autofocus />
        </div>
        <button type="submit" class="btn-primary btn-block auth-submit" :disabled="restoring">{{ t('unlock.submit') }}</button>
      </form>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
      <button
        v-if="canRestore"
        type="button"
        class="btn-restore"
        data-testid="restore-backup"
        :disabled="restoring"
        @click="restoreFromBackup"
      >
        {{ restoring ? t('unlock.restoring') : t('unlock.restoreFromBackup') }}
      </button>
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

.btn-restore {
  width: 100%;
  margin-top: 12px;
  padding: 9px 12px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius);
  background: var(--panel);
  color: var(--text);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}

.btn-restore:hover:not(:disabled) {
  border-color: var(--primary);
  color: var(--primary);
}

.btn-restore:disabled {
  opacity: 0.6;
  cursor: default;
}
</style>
