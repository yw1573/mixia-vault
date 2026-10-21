<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useVaultStore } from '../stores/vault'
import { useContextStore } from '../stores/context'
import { ApiError } from '../api/client'
import GroupTree from '../components/GroupTree.vue'
import EntryList from '../components/EntryList.vue'

const router = useRouter()
const context = useContextStore()
const store = useVaultStore()
const selectedGroup = ref('')
const search = ref('')
const error = ref('')
let poll: number | undefined

onMounted(async () => {
  try {
    await context.load()
    if (!context.vault.exists) { router.replace('/setup'); return }
    if (!context.vault.unlocked) { router.replace('/unlock'); return }
    await store.loadGroups()
    await store.loadEntries()
    poll = window.setInterval(async () => {
      try {
        await context.load()
        if (!context.vault.unlocked) router.replace('/unlock')
      } catch (e) {
        if (e instanceof ApiError && e.status === 423) router.replace('/unlock')
      }
    }, 30_000)
  } catch (e: any) { error.value = e.message }
})

onUnmounted(() => { if (poll) window.clearInterval(poll) })

watch(selectedGroup, () => store.loadEntries(search.value, selectedGroup.value))

async function onSearch() {
  await store.loadEntries(search.value, selectedGroup.value)
}

async function onCreateGroup() {
  const name = window.prompt('分组名称')
  if (!name) return
  try {
    await store.createGroup(name, selectedGroup.value)
  } catch (e: any) { error.value = e.message }
}

async function onDeleteGroup(uuid: string) {
  if (!window.confirm('删除该分组及其所有子分组和条目？')) return
  try {
    await store.deleteGroup(uuid)
    if (selectedGroup.value === uuid) selectedGroup.value = ''
    await store.loadEntries(search.value, selectedGroup.value)
  } catch (e: any) { error.value = e.message }
}
</script>

<template>
  <main class="vault">
    <header>
      <input data-testid="search" v-model="search" placeholder="搜索标题、用户名、网址" @input="onSearch" />
      <button @click="onCreateGroup">新建分组</button>
      <button @click="router.push('/settings')">设置</button>
    </header>
    <p v-if="error" role="alert">{{ error }}</p>
    <div class="columns">
      <GroupTree :groups="store.groups" :selected="selectedGroup" @select="selectedGroup = $event" @remove="onDeleteGroup" />
      <section>
        <button data-testid="new-entry" @click="router.push('/vault/entry/new')">新建条目</button>
        <EntryList :entries="store.entries" @select="router.push(`/vault/entry/${$event}`)" />
      </section>
    </div>
  </main>
</template>
