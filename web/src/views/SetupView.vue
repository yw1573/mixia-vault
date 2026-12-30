<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { useContextStore } from '../stores/context'
import { t } from '../i18n'
import FilePicker from '../components/FilePicker.vue'

const router = useRouter()
const context = useContextStore()
const password = ref('')
const confirm = ref('')
const error = ref('')
const importing = ref(false)
const replace = ref(false)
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
  if (password.value.length < 8) { error.value = t('setup.passwordTooShort'); return }
  if (password.value !== confirm.value) { error.value = t('setup.passwordMismatch'); return }
  try {
    await api('/vault/create', {
      method: 'POST',
      body: JSON.stringify({ masterPassword: password.value }),
    })
    await context.load()
    router.push('/vault')
  } catch (e: any) {
    error.value = e.message
  }
}

async function onFile(ev: Event) {
  const file = (ev.target as HTMLInputElement).files?.[0]
  if (!file) return
  error.value = ''
  importing.value = true
  try {
    const buf = await file.arrayBuffer()
    const qs = replace.value ? '?replace=true' : ''
    await api(`/vault/import${qs}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/octet-stream' },
      body: buf,
    })
    router.push('/unlock')
  } catch (e: any) {
    error.value = e.message
  } finally {
    importing.value = false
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
      <h1>{{ t('setup.title') }}</h1>
      <p class="auth-subtitle">{{ t('setup.subtitle') }}</p>

      <form @submit.prevent="submit">
        <div class="field">
          <label for="setup-password">{{ t('unlock.masterPassword') }}</label>
          <input id="setup-password" ref="passwordInput" data-testid="password" v-model="password" type="password" autocomplete="new-password" />
        </div>
        <div class="field">
          <label for="setup-confirm">{{ t('setup.confirmPassword') }}</label>
          <input id="setup-confirm" data-testid="confirm" v-model="confirm" type="password" autocomplete="new-password" />
        </div>
        <button type="submit" class="btn-primary btn-block auth-submit">{{ t('setup.submit') }}</button>
      </form>
      <p v-if="error" role="alert" class="error">{{ error }}</p>

      <div class="divider"></div>
      <h2>{{ t('setup.importHeading') }}</h2>
      <div class="import-row">
        <label class="checkbox"><input v-model="replace" type="checkbox" /> {{ t('setup.replaceExisting') }}</label>
        <FilePicker id="setup-import" testid="import" accept=".kdbx" :disabled="importing" @change="onFile" />
      </div>
      <p class="hint">{{ t('setup.importHint') }}</p>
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

.import-row {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.checkbox {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: #374151;
}

.checkbox input {
  height: auto;
  margin: 0;
}

.file-input {
  width: 100%;
  height: auto;
  padding: 6px;
  font-size: 12px;
  cursor: pointer;
}

.file-input::file-selector-button {
  height: 26px;
  margin-right: 8px;
  padding: 0 10px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius);
  background: var(--panel);
  color: var(--text);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
}
</style>