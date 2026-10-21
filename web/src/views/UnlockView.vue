<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { useContextStore } from '../stores/context'

const router = useRouter()
const context = useContextStore()
const password = ref('')
const error = ref('')

// 深链/刷新时预热 CSRF token，失败静默（提交时再报错）
onMounted(async () => {
  try { await context.load() } catch { /* 忽略 */ }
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
  <main class="page">
    <h1>解锁密码库</h1>
    <form @submit.prevent="submit">
      <label>主密码
        <input data-testid="password" v-model="password" type="password" autofocus />
      </label>
      <button type="submit">解锁</button>
    </form>
    <p v-if="error" role="alert">{{ error }}</p>
  </main>
</template>
