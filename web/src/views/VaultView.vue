<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ENTRY_PAGE_SIZE, useVaultStore, type EntryDetail } from '../stores/vault'
import { useContextStore } from '../stores/context'
import { api, ApiError } from '../api/client'
import { clearIfMatched } from '../clipboard'
import { dialog } from '../dialog'
import { t } from '../i18n'
import GroupTree from '../components/GroupTree.vue'
import EntryList from '../components/EntryList.vue'
import EntryDetailPanel from '../components/EntryDetailPanel.vue'
import EntryDialog from '../components/EntryDialog.vue'
import { useIdleCountdown } from '../composables/useIdleCountdown'

const idle = useIdleCountdown()

const router = useRouter()
const context = useContextStore()
const store = useVaultStore()
const selectedGroup = ref('')
const search = ref('')
const error = ref('')
const selectedEntry = ref<EntryDetail>()
const showNewEntry = ref(false)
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

watch(selectedGroup, () => {
  selectedEntry.value = undefined
  store.loadEntries(search.value, selectedGroup.value)
})

// 前端倒计时归零时主动锁定，避免"显示 0 但仍未锁定"的窗口
watch(() => idle.expired.value, (v) => { if (v) lock() })

async function onSearch() {
  selectedEntry.value = undefined
  await store.loadEntries(search.value, selectedGroup.value)
}

async function gotoPage(p: number) {
  selectedEntry.value = undefined
  await store.loadEntries(search.value, selectedGroup.value, p)
}

async function openEntry(uuid: string) {
  try {
    selectedEntry.value = await api<EntryDetail>(`/entries/${uuid}`)
  } catch (e: any) {
    if (e instanceof ApiError && e.status === 423) { await goUnlock(); return }
    error.value = e.message
  }
}

async function onCreateGroup() {
  const name = await dialog.prompt({
    title: t('vault.newGroup'),
    fieldLabel: t('vault.groupNameLabel'),
    confirmText: t('common.create'),
  })
  if (!name) return
  try {
    await store.createGroup(name, selectedGroup.value)
  } catch (e: any) { error.value = e.message }
}

async function onDeleteGroup(uuid: string) {
  const ok = await dialog.confirm({
    title: t('vault.deleteGroupTitle'),
    message: t('vault.deleteGroupMessage'),
    danger: true,
    confirmText: t('common.delete'),
  })
  if (!ok) return
  try {
    await store.deleteGroup(uuid)
    if (selectedGroup.value === uuid) selectedGroup.value = ''
    selectedEntry.value = undefined
    await store.loadEntries(search.value, selectedGroup.value)
  } catch (e: any) { error.value = e.message }
}

async function onCreateEntry(payload: Record<string, unknown>) {
  error.value = ''
  try {
    await store.createEntry(payload)
    showNewEntry.value = false
    await store.loadEntries(search.value, selectedGroup.value, store.page)
  } catch (e: any) {
    if (e instanceof ApiError && e.status === 423) { await goUnlock(); return }
    error.value = e.message
  }
}

async function onSaveEntry(payload: Record<string, unknown>) {
  if (!selectedEntry.value) return
  error.value = ''
  try {
    const updated = await store.updateEntry(selectedEntry.value.uuid, payload)
    selectedEntry.value = updated
    await store.loadEntries(search.value, selectedGroup.value, store.page)
  } catch (e: any) {
    if (e instanceof ApiError && e.status === 423) { await goUnlock(); return }
    error.value = e.message
  }
}

async function onDeleteEntry() {
  if (!selectedEntry.value) return
  const ok = await dialog.confirm({
    title: t('vault.deleteEntryTitle'),
    message: t('vault.deleteEntryMessage'),
    danger: true,
    confirmText: t('common.delete'),
  })
  if (!ok) return
  error.value = ''
  try {
    await store.deleteEntry(selectedEntry.value.uuid)
    selectedEntry.value = undefined
    await store.loadEntries(search.value, selectedGroup.value, store.page)
  } catch (e: any) {
    if (e instanceof ApiError && e.status === 423) { await goUnlock(); return }
    error.value = e.message
  }
}

async function goUnlock() {
  clearIfMatched().catch(() => {})
  router.push('/unlock')
}

async function lock() {
  error.value = ''
  try {
    await api('/vault/lock', { method: 'POST' })
  } catch (e: any) {
    error.value = e.message
    return
  }
  await goUnlock()
}
</script>

<template>
  <main class="vault">
    <header class="toolbar">
      <div class="search-box">
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="11" cy="11" r="6.5" />
          <path d="m16 16 4.5 4.5" />
        </svg>
        <input id="vault-search" data-testid="search" v-model="search" :placeholder="t('vault.searchPlaceholder')" @input="onSearch" />
      </div>
      <div class="toolbar-actions">
        <button type="button" class="btn-primary" data-testid="new-entry" @click="showNewEntry = true">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M12 5v14M5 12h14" />
          </svg>
          {{ t('vault.newEntry') }}
        </button>
        <button type="button" @click="onCreateGroup">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
            <path d="M12 11v5m-2.5-2.5h5" />
          </svg>
          {{ t('vault.newGroup') }}
        </button>
        <button type="button" @click="router.push('/settings')">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="3" />
            <path d="M19.4 15a1.7 1.7 0 0 0 .34 1.87l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.7 1.7 0 0 0-1.87-.34 1.7 1.7 0 0 0-1 1.55V21a2 2 0 1 1-4 0v-.09a1.7 1.7 0 0 0-1.11-1.55 1.7 1.7 0 0 0-1.87.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.7 1.7 0 0 0 .34-1.87 1.7 1.7 0 0 0-1.55-1H3a2 2 0 1 1 0-4h.09a1.7 1.7 0 0 0 1.55-1.11 1.7 1.7 0 0 0-.34-1.87l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.7 1.7 0 0 0 1.87.34H9a1.7 1.7 0 0 0 1-1.55V3a2 2 0 1 1 4 0v.09a1.7 1.7 0 0 0 1 1.55 1.7 1.7 0 0 0 1.87-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.7 1.7 0 0 0-.34 1.87V9a1.7 1.7 0 0 0 1.55 1H21a2 2 0 1 1 0 4h-.09a1.7 1.7 0 0 0-1.51 1Z" />
          </svg>
          {{ t('vault.settings') }}
        </button>
        <button type="button" @click="lock">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="4" y="10" width="16" height="10" rx="2" />
            <path d="M8 10V7a4 4 0 0 1 8 0v3" />
          </svg>
          {{ t('vault.lock') }}
        </button>
      </div>
    </header>

    <p v-if="error" role="alert" class="vault-error">{{ error }}</p>

    <div class="columns">
      <aside class="col-tree">
        <GroupTree :groups="store.groups" :selected="selectedGroup" @select="selectedGroup = $event" @remove="onDeleteGroup" />
      </aside>

      <section class="col-list">
        <div class="list-head">
          <span>{{ t('vault.count', { count: store.total }) }}</span>
          <div class="pager">
            <button type="button" class="btn-sm" data-testid="page-prev" :disabled="store.page <= 1" @click="gotoPage(store.page - 1)">{{ t('vault.prevPage') }}</button>
            <button type="button" class="btn-sm" data-testid="page-next" :disabled="store.page * ENTRY_PAGE_SIZE >= store.total" @click="gotoPage(store.page + 1)">{{ t('vault.nextPage') }}</button>
          </div>
        </div>
        <div class="list-scroll">
          <EntryList :entries="store.entries" :selected="selectedEntry?.uuid" @select="openEntry" />
          <p v-if="!store.entries.length" class="list-empty">{{ t('vault.noEntries') }}</p>
        </div>
      </section>

      <section class="col-detail">
        <EntryDetailPanel
          v-if="selectedEntry"
          :entry="selectedEntry"
          :groups="store.groups"
          @save="onSaveEntry"
          @delete="onDeleteEntry"
        />
        <div v-else class="empty-state">
          <svg viewBox="0 0 24 24" width="34" height="34" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="4" y="4" width="16" height="16" rx="2" />
            <path d="M8 9h8M8 13h5" />
          </svg>
          <span>{{ t('vault.selectEntryHint') }}</span>
        </div>
      </section>
    </div>

    <EntryDialog
      :open="showNewEntry"
      :groups="store.groups"
      :default-group-uuid="selectedGroup"
      @save="onCreateEntry"
      @cancel="showNewEntry = false"
    />

    <footer class="statusbar" data-testid="statusbar">
      <span class="stat">{{ t('vault.totalEntries') }} <strong data-testid="entry-total">{{ store.total }}</strong></span>
      <span class="stat">
        <span class="lock-label">{{ t('vault.autoLock') }}</span>
        <span class="progress" role="progressbar" :aria-valuenow="Math.round(idle.progressPercent())" aria-valuemin="0" aria-valuemax="100">
          <span class="progress-fill" :class="idle.stateClass()" :style="{ width: idle.progressPercent() + '%' }"></span>
        </span>
        <span class="countdown" data-testid="idle-countdown">{{ idle.formatRemaining() }}</span>
      </span>
    </footer>
  </main>
</template>

<style scoped>
.vault {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 100vh;
  background: var(--bg);
}

.toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 50px;
  padding: 0 14px;
  background: var(--panel);
  border-bottom: 1px solid var(--border);
  flex: none;
}

.search-box {
  display: flex;
  align-items: center;
  gap: 7px;
  flex: 1;
  max-width: 420px;
  height: var(--control-h);
  padding: 0 9px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius);
  background: var(--panel);
  color: var(--muted);
}

.search-box:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 2px rgba(37, 99, 235, 0.15);
}

.search-box input {
  flex: 1;
  height: 100%;
  padding: 0;
  border: none;
  background: transparent;
  outline: none;
  box-shadow: none;
}

.search-box svg {
  flex: none;
}

.toolbar-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}

.vault-error {
  margin: 0;
  padding: 8px 14px;
  color: var(--danger);
  background: #fef2f2;
  border-bottom: 1px solid #fbd5d5;
  font-size: 12px;
}

.columns {
  display: grid;
  grid-template-columns: 240px 320px minmax(0, 1fr);
  flex: 1;
  min-height: 0;
}

.statusbar {
  display: flex;
  align-items: center;
  gap: 24px;
  height: 30px;
  padding: 0 14px;
  background: var(--panel);
  border-top: 1px solid var(--border);
  font-size: 12px;
  color: var(--muted);
  flex: none;
}

.statusbar .stat {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.statusbar strong {
  color: var(--text);
  font-weight: 600;
}

.lock-label {
  white-space: nowrap;
}

.progress {
  position: relative;
  width: 160px;
  height: 6px;
  border-radius: 3px;
  background: #eef0f3;
  overflow: hidden;
}

.progress-fill {
  display: block;
  height: 100%;
  border-radius: 3px;
  transition: width 0.4s linear, background-color 0.3s ease;
}

.progress-fill.ok { background: #22c55e; }
.progress-fill.warn { background: #f59e0b; }
.progress-fill.danger { background: #dc2626; }

.countdown {
  min-width: 48px;
  font-variant-numeric: tabular-nums;
}

.col-tree {
  min-height: 0;
  border-right: 1px solid var(--border);
  background: var(--panel);
  overflow: hidden;
}

.col-list {
  display: flex;
  flex-direction: column;
  min-height: 0;
  border-right: 1px solid var(--border);
  background: var(--panel);
}

.list-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: 34px;
  padding: 0 12px;
  color: var(--muted);
  font-size: 11px;
  border-bottom: 1px solid var(--border);
  flex: none;
}

.pager {
  display: flex;
  gap: 4px;
}

.list-scroll {
  flex: 1;
  overflow-y: auto;
}

.list-empty {
  padding: 28px 12px;
  color: var(--muted);
  text-align: center;
  font-size: 12px;
}

.col-detail {
  min-height: 0;
  overflow: hidden;
  background: var(--panel);
}

@media (max-width: 1099px) {
  .columns {
    grid-template-columns: 200px minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr) auto;
  }

  .col-tree {
    grid-row: span 2;
  }

  .col-detail {
    min-height: 220px;
    max-height: 46vh;
    border-top: 1px solid var(--border);
  }
}

@media (max-width: 720px) {
  .toolbar {
    flex-wrap: wrap;
    height: auto;
    padding: 8px 10px;
    gap: 8px;
  }

  .search-box {
    flex-basis: 100%;
    max-width: none;
    order: -1;
  }

  /* 移动端四个工具按钮等宽平分一行，收紧内边距与字号避免横向溢出被裁剪 */
  .toolbar-actions {
    margin-left: 0;
    width: 100%;
    gap: 4px;
  }

  .toolbar-actions button {
    flex: 1 1 0;
    min-width: 0;
    padding: 0 6px;
    gap: 4px;
    font-size: 12px;
  }

  .columns {
    grid-template-columns: 1fr;
    grid-template-rows: auto auto auto;
    overflow-y: auto;
  }

  .col-tree {
    grid-row: auto;
    max-height: 220px;
    border-right: none;
    border-bottom: 1px solid var(--border);
  }

  .col-list {
    border-right: none;
    border-bottom: 1px solid var(--border);
    max-height: 40vh;
  }

  .col-detail {
    max-height: none;
  }
}
</style>