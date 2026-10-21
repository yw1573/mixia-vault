<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, ApiError } from '../api/client'
import { useVaultStore, type EntryDetail } from '../stores/vault'
import { useContextStore } from '../stores/context'
import { clearIfMatched } from '../clipboard'
import EntryForm from '../components/EntryForm.vue'

const route = useRoute()
const router = useRouter()
const store = useVaultStore()
const context = useContextStore()
const entry = ref<EntryDetail>()
const error = ref('')
const isNew = route.params.uuid === 'new'

onMounted(async () => {
  // 深链/刷新进入时预热 CSRF token，否则保存/删除必 403
  try { await context.load() } catch { /* 保存时由 E_CSRF 兜底重试 */ }
  try {
    await store.loadGroups()
    if (!isNew) {
      entry.value = await api<EntryDetail>(`/entries/${route.params.uuid}`)
    }
  } catch (e: any) { error.value = e.message }
})

async function save(payload: Record<string, unknown>) {
  try {
    if (isNew) await store.createEntry(payload)
    else await store.updateEntry(String(route.params.uuid), payload)
    router.push('/vault')
  } catch (e: any) {
    if (e instanceof ApiError && e.status === 423) {
      error.value = '密码库已锁定'
      clearIfMatched().catch(() => {})
      router.push('/unlock')
      return
    }
    error.value = e.message
  }
}

async function remove() {
  if (!window.confirm('删除该条目？')) return
  try {
    await store.deleteEntry(String(route.params.uuid))
    router.push('/vault')
  } catch (e: any) {
    if (e instanceof ApiError && e.status === 423) {
      error.value = '密码库已锁定'
      clearIfMatched().catch(() => {})
      router.push('/unlock')
      return
    }
    error.value = e.message
  }
}
</script>

<template>
  <main class="page">
    <h1>{{ isNew ? '新建条目' : '编辑条目' }}</h1>
    <p v-if="error" role="alert">{{ error }}</p>
    <EntryForm :entry="entry" :groups="store.groups" @save="save" @delete="remove" />
  </main>
</template>
