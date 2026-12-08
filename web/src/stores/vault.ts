import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '../api/client'

export interface Group { uuid: string; name: string; parentUuid?: string; notes?: string; iconId: number }
export interface EntrySummary { uuid: string; title: string; username: string; url: string; groupUuid: string; createdAt?: string; modifiedAt?: string }
export interface EntryDetail extends EntrySummary { password: string; notes: string }

export const ENTRY_PAGE_SIZE = 100

export const useVaultStore = defineStore('vault', () => {
  const groups = ref<Group[]>([])
  const entries = ref<EntrySummary[]>([])
  const total = ref(0)
  const page = ref(1)
  const query = ref('')

  async function loadGroups() {
    const res = await api<{ groups: Group[] }>('/groups')
    const list = res.groups ?? []
    // 后端按深度优先返回，第一个且无 parentUuid 的项即 KDBX 根分组
    groups.value = list.map((g, i) => (i === 0 && !g.parentUuid ? { ...g, name: g.name.toLowerCase() } : g))
  }

  async function loadEntries(q = '', groupUuid = '', p = 1) {
    query.value = q
    page.value = p
    const res = await api<{ entries: EntrySummary[]; total: number; page: number }>(
      `/entries?query=${encodeURIComponent(q)}&groupUuid=${encodeURIComponent(groupUuid)}&page=${p}&pageSize=${ENTRY_PAGE_SIZE}`,
    )
    entries.value = res.entries ?? []
    total.value = res.total
  }

  async function createGroup(name: string, parentUuid = '') {
    await api('/groups', { method: 'POST', body: JSON.stringify({ name, parentUuid }) })
    await loadGroups()
  }

  async function deleteGroup(uuid: string) {
    await api(`/groups/${uuid}`, { method: 'DELETE' })
    await loadGroups()
  }

  async function createEntry(input: Record<string, unknown>) {
    return api<EntryDetail>('/entries', { method: 'POST', body: JSON.stringify(input) })
  }

  async function updateEntry(uuid: string, input: Record<string, unknown>) {
    return api<EntryDetail>(`/entries/${uuid}`, { method: 'PATCH', body: JSON.stringify(input) })
  }

  async function deleteEntry(uuid: string) {
    await api(`/entries/${uuid}`, { method: 'DELETE' })
  }

  return { groups, entries, total, page, query, loadGroups, loadEntries, createGroup, deleteGroup, createEntry, updateEntry, deleteEntry }
})
