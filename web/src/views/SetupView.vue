<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { useContextStore } from '../stores/context'

const router = useRouter()
const context = useContextStore()
const password = ref('')
const confirm = ref('')
const error = ref('')
const importing = ref(false)
const replace = ref(false)

// 深链/刷新时预热 CSRF token，失败静默（提交时再报错）
onMounted(async () => {
  try { await context.load() } catch { /* 忽略 */ }
})

async function submit() {
  error.value = ''
  if (password.value.length < 8) { error.value = '主密码至少 8 个字符'; return }
  if (password.value !== confirm.value) { error.value = '两次输入的主密码不一致'; return }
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
  <main class="page">
    <h1>创建密码库</h1>
    <form @submit.prevent="submit">
      <label>主密码
        <input data-testid="password" v-model="password" type="password" autocomplete="new-password" />
      </label>
      <label>确认主密码
        <input data-testid="confirm" v-model="confirm" type="password" autocomplete="new-password" />
      </label>
      <button type="submit">创建</button>
    </form>
    <p v-if="error" role="alert">{{ error }}</p>

    <hr />
    <h2>导入已有 .kdbx</h2>
    <label><input v-model="replace" type="checkbox" /> 替换现有密码库</label>
    <input data-testid="import" type="file" accept=".kdbx" :disabled="importing" @change="onFile" />
  </main>
</template>
