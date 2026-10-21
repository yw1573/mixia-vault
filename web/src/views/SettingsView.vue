<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, apiRaw } from '../api/client'
import { useContextStore } from '../stores/context'

const router = useRouter()
const context = useContextStore()
const copySeconds = ref(Number(localStorage.getItem('copySeconds') ?? '10'))

onMounted(async () => { await context.load() })

function saveCopySeconds() {
  const n = Math.max(3, Math.min(60, copySeconds.value))
  copySeconds.value = n
  localStorage.setItem('copySeconds', String(n))
}

async function exportVault() {
  const res = await apiRaw('/vault/export', { method: 'POST' })
  const blob = await res.blob()
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'vault.kdbx'
  a.click()
  URL.revokeObjectURL(a.href)
}

async function lock() {
  await api('/vault/lock', { method: 'POST' })
  await context.load()
  router.push('/unlock')
}
</script>

<template>
  <main class="page">
    <h1>设置</h1>
    <p>空闲超时：{{ context.idleTimeout }} 秒（由 NAS 应用设置控制，修改后需重启应用）。</p>
    <label>剪贴板清除秒数
      <input v-model.number="copySeconds" type="number" min="3" max="60" @change="saveCopySeconds" />
    </label>
    <button @click="exportVault">导出加密库备份</button>
    <button class="danger" @click="lock">锁定密码库</button>
    <p class="warning">卸载应用可能删除数据，请定期导出备份。</p>
  </main>
</template>
