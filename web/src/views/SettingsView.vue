<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, apiRaw, ApiError } from '../api/client'
import { useContextStore } from '../stores/context'
import { useVaultStore } from '../stores/vault'
import { clearIfMatched } from '../clipboard'
import { dialog } from '../dialog'
import { t, localeSetting, setLocale, LOCALES, type LocaleSetting } from '../i18n'
import FilePicker from '../components/FilePicker.vue'

function readCopySeconds(): number {
  try {
    const n = Number(localStorage.getItem('copySeconds') ?? '10')
    return Number.isFinite(n) ? n : 10
  } catch {
    return 10
  }
}

function onLocaleChange(event: Event) {
  setLocale((event.target as HTMLSelectElement).value as LocaleSetting)
}

const router = useRouter()
const context = useContextStore()
const vault = useVaultStore()
const copySeconds = ref(readCopySeconds())
const copyError = ref('')
const copySaved = ref('')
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
  if (g.uuid === rootGroupUuid.value) return t('settings.rootGroupOption', { name: g.name })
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
    idleError.value = t('settings.idleInvalid')
    return
  }
  try {
    const st = await api<{ idleTimeoutSeconds: number }>('/settings', {
      method: 'PUT',
      body: JSON.stringify({ idleTimeoutSeconds: n }),
    })
    idleSeconds.value = st.idleTimeoutSeconds
    idleSaved.value = t('settings.saved')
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
  copyError.value = ''
  copySaved.value = ''
  const n = Number(copySeconds.value)
  if (!Number.isInteger(n) || n < 3 || n > 60) {
    copyError.value = t('settings.copySecondsInvalid')
    return
  }
  copySeconds.value = n
  try {
    localStorage.setItem('copySeconds', String(n))
  } catch {
    /* 存储不可用时仅当前会话生效 */
  }
  copySaved.value = t('settings.saved')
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
      error.value = t('common.locked')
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
      title: t('settings.exportCsvDialogTitle'),
      message: t('settings.exportCsvDialogMessage'),
      danger: true,
      confirmText: t('settings.exportCsvDialogConfirm'),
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
      error.value = t('common.locked')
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
    reader.onerror = () => reject(reader.error ?? new Error(t('settings.readFailed')))
    reader.readAsText(file, 'utf-8')
  })
}

async function importCSV() {
  importError.value = ''
  importResult.value = ''
  if (!importFile.value) {
    importError.value = t('settings.chooseCsv')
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
    importResult.value = t('settings.importResult', {
      imported: stats.imported,
      skipped: stats.skipped,
      failed: stats.failed,
      createdGroups: stats.createdGroups,
    })
    try { await vault.loadGroups() } catch { /* 刷新失败不影响导入结果 */ }
  } catch (e: any) {
    if (e instanceof ApiError && e.status === 423) {
      error.value = t('common.locked')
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
        {{ t('common.back') }}
      </button>
      <h1>{{ t('settings.title') }}</h1>
      <span class="head-spacer"></span>
    </header>

    <p v-if="error" role="alert" class="error">{{ error }}</p>

    <div class="settings-cards">
      <section class="card section">
        <h2>{{ t('settings.languageSection') }}</h2>
        <div class="row">
          <label for="locale-select">{{ t('settings.languageLabel') }}</label>
          <select id="locale-select" data-testid="locale-select" :value="localeSetting" @change="onLocaleChange">
            <option v-for="l in LOCALES" :key="l.value" :value="l.value">
              {{ l.value === 'auto' ? t('settings.localeAuto') : l.label }}
            </option>
          </select>
        </div>
        <p class="hint">{{ t('settings.languageHint') }}</p>
      </section>

      <section class="card section">
        <h2>{{ t('settings.session') }}</h2>
        <div class="row">
          <label for="idle-seconds">{{ t('settings.idleLabel') }}</label>
          <input
            id="idle-seconds"
            v-model.number="idleSeconds"
            type="number"
            min="30"
            max="86400"
            data-testid="idle-seconds"
          />
          <button type="button" @click="saveIdle">{{ t('common.save') }}</button>
        </div>
        <p class="hint">{{ t('settings.idleHint') }}</p>
        <p v-if="idleError" role="alert" class="error">{{ idleError }}</p>
        <p v-if="idleSaved" role="status" class="saved">{{ idleSaved }}</p>
      </section>

      <section class="card section">
        <h2>{{ t('settings.clipboard') }}</h2>
        <div class="row">
          <label for="copy-seconds">{{ t('settings.copySecondsLabel') }}</label>
          <input id="copy-seconds" v-model.number="copySeconds" type="number" min="3" max="60" data-testid="copy-seconds" />
          <button type="button" data-testid="save-copy-seconds" @click="saveCopySeconds">{{ t('common.save') }}</button>
        </div>
        <p class="hint">{{ t('settings.copySecondsHint') }}</p>
        <p v-if="copyError" role="alert" class="error">{{ copyError }}</p>
        <p v-if="copySaved" role="status" class="saved">{{ copySaved }}</p>
      </section>

      <section class="card section">
        <h2>{{ t('settings.backup') }}</h2>
        <p class="section-desc">{{ t('settings.backupDesc') }}</p>
        <button type="button" @click="exportVault">
          <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M12 4v10m0 0 4-4m-4 4-4-4" />
            <path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />
          </svg>
          {{ t('settings.exportBackup') }}
        </button>
        <p class="warning">{{ t('settings.uninstallWarning') }}</p>

        <div class="divider"></div>

        <div class="csv-block">
          <h3 class="csv-head">{{ t('settings.csvExport') }}</h3>
          <div class="csv-export-row">
            <div class="csv-export-info">
              <label class="check" for="csv-include-password">
                <input id="csv-include-password" v-model="includePassword" type="checkbox" data-testid="include-password" />
                <span>{{ t('settings.includePassword') }}</span>
              </label>
              <p class="csv-warning">{{ t('settings.csvHint') }}</p>
            </div>
            <button type="button" class="csv-export-btn" data-testid="export-csv" @click="exportCSV">{{ t('settings.exportCsv') }}</button>
          </div>
        </div>

        <div class="csv-block">
          <h3 class="csv-head">{{ t('settings.csvImport') }}</h3>
          <div class="csv-import-rows">
            <div class="row">
              <label for="csv-file">{{ t('settings.csvFile') }}</label>
              <FilePicker id="csv-file" testid="import-file" accept=".csv" @change="onImportFileChange" />
            </div>
            <div class="row">
              <label for="csv-strategy">{{ t('settings.conflictStrategy') }}</label>
              <select id="csv-strategy" v-model="importStrategy" data-testid="import-strategy">
                <option value="skip">{{ t('settings.strategySkip') }}</option>
                <option value="overwrite">{{ t('settings.strategyOverwrite') }}</option>
                <option value="rename">{{ t('settings.strategyRename') }}</option>
              </select>
            </div>
            <div class="row">
              <label for="csv-group">{{ t('settings.targetGroup') }}</label>
              <select id="csv-group" v-model="targetGroup" data-testid="import-group">
                <option v-for="g in groupOptions" :key="g.uuid" :value="g.uuid">{{ groupLabel(g) }}</option>
                <option v-if="!groupOptions.length" value="">{{ t('settings.rootGroup') }}</option>
              </select>
            </div>
            <div class="csv-actions">
              <button type="button" data-testid="import-csv" :disabled="importing" @click="importCSV">
                {{ importing ? t('settings.importing') : t('settings.importBtn') }}
              </button>
            </div>
          </div>
          <p v-if="importResult" role="status" class="saved">{{ importResult }}</p>
          <p v-if="importError" role="alert" class="error">{{ importError }}</p>
        </div>
      </section>

      <section class="card section danger-zone">
        <h2>{{ t('settings.dangerZone') }}</h2>
        <div class="row">
          <p class="section-desc">{{ t('settings.dangerDesc') }}</p>
          <button type="button" class="btn-danger" @click="lock">{{ t('settings.lockVault') }}</button>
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
  margin: 0 0 12px;
  font-size: 13px;
  font-weight: 600;
}

.csv-block + .csv-block {
  margin-top: 18px;
  padding-top: 16px;
  border-top: 1px solid var(--border);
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

.row .file-picker,
.row select {
  width: 260px;
}

.csv-export-row {
  display: flex;
  align-items: center;
  gap: 16px;
}

.csv-export-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.csv-export-btn {
  flex: none;
}

.csv-warning {
  margin: 0;
  color: var(--danger);
  font-size: 12px;
  line-height: 1.5;
}

.csv-import-rows .row {
  gap: 16px;
}

.csv-actions {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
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

  .row .file-picker,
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