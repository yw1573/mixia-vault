<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, apiRaw, ApiError } from '../api/client'
import { useContextStore } from '../stores/context'
import { useVaultStore } from '../stores/vault'
import { clearIfMatched } from '../clipboard'
import { dialog } from '../dialog'

const router = useRouter()
const context = useContextStore()
const vault = useVaultStore()
const copySeconds = ref(Number(localStorage.getItem('copySeconds') ?? '10'))
const idleSeconds = ref(120)
const idleError = ref('')
const idleSaved = ref('')
const error = ref('')
const includePassword = ref(false)
const importFile = ref<File | null>(null)
const importStrategy = ref<'skip' | 'overwrite' | 'rename'>('skip')
const targetGroup = ref('')
const importing = ref(false)
const importResult = ref('')
const importError = ref('')

interface GroupOption { uuid: string; name: string; depth: number }

// 按 parentUuid 展开分组树，用缩进体现层级
const groupOptions = computed<GroupOption[]>(() => {
  const out: GroupOption[] = []
  const seen = new Set<string>()
  const walk = (parent: string | undefined, depth: number) => {
    for (const g of vault.groups) {
      if ((g.parentUuid || undefined) !== parent || seen.has(g.uuid)) continue
      seen.add(g.uuid)
      out.push({ uuid: g.uuid, name: g.name, depth })
      walk(g.uuid, depth + 1)
    }
  }
  walk(undefined, 0)
  return out
})
const rootGroupUuid = computed(() => groupOptions.value.find((g) => g.depth === 0)?.uuid ?? '')

function groupLabel(g: GroupOption): string {
  if (g.uuid === rootGroupUuid.value) return `根分组（${g.name}）`
  return `${'  '.repeat(g.depth)}${g.name}`
}

onMounted(async () => {
  try { await context.load() } catch { /* 解锁页会重新加载 */ }
  try {
    const st = await api<{ idleTimeoutSeconds: number }>('/settings')
    idleSeconds.value = st.idleTimeoutSeconds
  } catch { /* 读取失败时保留默认值 600 */ }
  try {
    await vault.loadGroups()
    if (!targetGroup.value) targetGroup.value = rootGroupUuid.value
  } catch { /* 未解锁或加载失败时由后端决定默认根分组 */ }
})

async function saveIdle() {
  idleError.value = ''
  idleSaved.value = ''
  const n = Number(idleSeconds.value)
  if (!Number.isInteger(n) || n < 30 || n > 86400) {
    idleError.value = '请输入 30 到 86400 之间的整数'
    return
  }
  try {
    const st = await api<{ idleTimeoutSeconds: number }>('/settings', {
      method: 'PUT',
      body: JSON.stringify({ idleTimeoutSeconds: n }),
    })
    idleSeconds.value = st.idleTimeoutSeconds
    idleSaved.value = '已保存'
  } catch (e: any) {
    idleError.value = e.message
  }
}

// 从 Content-Disposition 解析后端导出的文件名
function filenameFromDisposition(cd: string | null, fallback = 'vault.kdbx'): string {
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(cd ?? '')
  if (utf8) return decodeURIComponent(utf8[1])
  const plain = /filename="?([^";]+)"?/i.exec(cd ?? '')
  return plain ? plain[1] : fallback
}

function saveCopySeconds() {
  const n = Math.max(3, Math.min(60, copySeconds.value))
  copySeconds.value = n
  localStorage.setItem('copySeconds', String(n))
}

async function exportVault() {
  error.value = ''
  try {
    const res = await apiRaw('/vault/export', { method: 'POST' })
    const blob = await res.blob()
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = filenameFromDisposition(res.headers.get('Content-Disposition'))
    a.click()
    URL.revokeObjectURL(a.href)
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

async function exportCSV() {
  error.value = ''
  if (includePassword.value) {
    const ok = await dialog.confirm({
      title: '导出 CSV',
      message: '导出的 CSV 包含明文密码，请妥善保管。继续？',
      danger: true,
      confirmText: '继续导出',
    })
    if (!ok) return
  }
  try {
    const res = await apiRaw(`/export/csv?includePassword=${includePassword.value ? '1' : '0'}`)
    const blob = await res.blob()
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = filenameFromDisposition(res.headers.get('Content-Disposition'), 'vault.csv')
    a.click()
    URL.revokeObjectURL(a.href)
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

function onImportFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  importFile.value = input.files?.[0] ?? null
  importResult.value = ''
  importError.value = ''
}

// FileReader 兼容性优于 File.text()（部分 WebView 未实现后者）
function readFileText(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result ?? ''))
    reader.onerror = () => reject(reader.error ?? new Error('读取文件失败'))
    reader.readAsText(file, 'utf-8')
  })
}

async function importCSV() {
  importError.value = ''
  importResult.value = ''
  if (!importFile.value) {
    importError.value = '请选择要导入的 CSV 文件'
    return
  }
  importing.value = true
  try {
    const text = await readFileText(importFile.value)
    const params = new URLSearchParams({ strategy: importStrategy.value })
    if (targetGroup.value) params.set('group', targetGroup.value)
    const res = await apiRaw(`/import/csv?${params.toString()}`, {
      method: 'POST',
      headers: { 'Content-Type': 'text/csv; charset=utf-8' },
      body: text,
    })
    const stats = await res.json() as { imported: number; skipped: number; failed: number; createdGroups: number }
    importResult.value = `已导入 ${stats.imported} 条，跳过 ${stats.skipped} 条，失败 ${stats.failed} 条，新建分组 ${stats.createdGroups} 个`
    try { await vault.loadGroups() } catch { /* 刷新失败不影响导入结果 */ }
  } catch (e: any) {
    if (e instanceof ApiError && e.status === 423) {
      error.value = '密码库已锁定'
      clearIfMatched().catch(() => {})
      router.push('/unlock')
      return
    }
    importError.value = e.message
  } finally {
    importing.value = false
  }
}

async function lock() {
  error.value = ''
  try {
    await api('/vault/lock', { method: 'POST' })
  } catch (e: any) {
    error.value = e.message
    return
  }
  clearIfMatched().catch(() => {})
  try { await context.load() } catch { /* 解锁页会重新加载 */ } finally { router.push('/unlock') }
}
</script>

<template>
  <main class="page settings-page">
    <header class="page-head">
      <button type="button" class="back" @click="router.push('/vault')">
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M15 5l-7 7 7 7" />
        </svg>
        返回
      </button>
      <h1>设置</h1>
      <span class="head-spacer"></span>
    </header>

    <p v-if="error" role="alert" class="error">{{ error }}</p>

    <div class="settings-cards">
      <section class="card section">
        <h2>会话</h2>
        <div class="row">
          <label for="idle-seconds">空闲自动锁定秒数</label>
          <input
            id="idle-seconds"
            v-model.number="idleSeconds"
            type="number"
            min="30"
            max="86400"
            data-testid="idle-seconds"
          />
          <button type="button" @click="saveIdle">保存</button>
        </div>
        <p class="hint">范围 30–86400 秒，默认 120，修改后立即生效。</p>
        <p v-if="idleError" role="alert" class="error">{{ idleError }}</p>
        <p v-if="idleSaved" role="status" class="saved">{{ idleSaved }}</p>
      </section>

      <section class="card section">
        <h2>剪贴板</h2>
        <div class="row">
          <label for="copy-seconds">复制密码后自动清除秒数</label>
          <input id="copy-seconds" v-model.number="copySeconds" type="number" min="3" max="60" @change="saveCopySeconds" />
        </div>
        <p class="hint">范围 3–60 秒。</p>
      </section>

      <section class="card section">
        <h2>备份</h2>
        <p class="section-desc">导出当前密码库为加密的 .kdbx 文件，可用于离线保存或迁移。</p>
        <button type="button" @click="exportVault">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M12 4v10m0 0 4-4m-4 4-4-4" />
            <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
          </svg>
          导出加密库备份
        </button>
        <p class="warning">卸载应用可能删除数据，请定期导出备份。</p>

        <div class="divider"></div>

        <h3 class="csv-head">CSV 导出</h3>
        <div class="row">
          <label class="check" for="csv-include-password">
            <input id="csv-include-password" v-model="includePassword" type="checkbox" data-testid="include-password" />
            包含密码明文
          </label>
          <button type="button" data-testid="export-csv" @click="exportCSV">导出 CSV</button>
        </div>
        <p class="hint csv-hint">CSV 为未加密格式，包含密码时将导出明文，请妥善保管。</p>

        <h3 class="csv-head">CSV 导入</h3>
        <div class="row">
          <label for="csv-file">CSV 文件</label>
          <input id="csv-file" type="file" accept=".csv" data-testid="import-file" @change="onImportFileChange" />
        </div>
        <div class="row">
          <label for="csv-strategy">冲突策略</label>
          <select id="csv-strategy" v-model="importStrategy" data-testid="import-strategy">
            <option value="skip">跳过</option>
            <option value="overwrite">覆盖</option>
            <option value="rename">重命名</option>
          </select>
        </div>
        <div class="row">
          <label for="csv-group">目标分组</label>
          <select id="csv-group" v-model="targetGroup" data-testid="import-group">
            <option v-for="g in groupOptions" :key="g.uuid" :value="g.uuid">{{ groupLabel(g) }}</option>
            <option v-if="!groupOptions.length" value="">根分组</option>
          </select>
        </div>
        <div class="row">
          <span></span>
          <button type="button" data-testid="import-csv" :disabled="importing" @click="importCSV">
            {{ importing ? '导入中…' : '导入' }}
          </button>
        </div>
        <p v-if="importResult" role="status" class="saved">{{ importResult }}</p>
        <p v-if="importError" role="alert" class="error">{{ importError }}</p>
      </section>

      <section class="card section danger-zone">
        <h2>危险区</h2>
        <div class="row">
          <p class="section-desc">锁定后将清除当前会话，需要重新输入主密码。</p>
          <button type="button" class="btn-danger" @click="lock">锁定密码库</button>
        </div>
      </section>
    </div>
  </main>
</template>

<style scoped>
.settings-page {
  max-width: 640px;
}

.head-spacer {
  width: 62px;
}

.settings-cards {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.section {
  padding: 18px 20px;
}

.section h2 {
  margin-bottom: 10px;
}

.section-desc {
  color: var(--muted);
  font-size: 12px;
  margin-bottom: 10px;
}

.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  font-size: 13px;
}

.row input {
  width: 90px;
}

.row .section-desc {
  margin-bottom: 0;
}

.warning {
  margin-top: 10px;
  color: #b45309;
  font-size: 12px;
}

.saved {
  margin-top: 8px;
  color: #15803d;
  font-size: 12px;
}

.row .hint {
  margin-top: 6px;
}

.danger-zone {
  border-color: #f3d0d0;
}

.divider {
  height: 1px;
  margin: 18px 0;
  background: var(--border);
}

.csv-head {
  margin: 0 0 10px;
  font-size: 13px;
  font-weight: 600;
}

.row + .row {
  margin-top: 10px;
}

.check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.row input[type="checkbox"] {
  width: auto;
  height: auto;
}

.row input[type="file"],
.row select {
  width: 260px;
}

.row input[type="file"] {
  padding: 3px 9px;
}

.csv-hint {
  margin-top: 8px;
}

@media (max-width: 720px) {
  .settings-page {
    padding: 18px 14px 32px;
  }

  .section {
    padding: 14px;
  }

  /* 移动端标签不换行；文件选择与下拉框自适应剩余宽度，避免标签逐字竖排 */
  .row > label {
    flex: none;
    white-space: nowrap;
  }

  .row input[type="file"],
  .row select {
    width: auto;
    flex: 1;
    min-width: 0;
  }

  .row .section-desc {
    flex: 1;
  }
}
</style>