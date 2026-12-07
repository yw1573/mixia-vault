<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, apiRaw, ApiError } from '../api/client'
import { useContextStore } from '../stores/context'
import { clearIfMatched } from '../clipboard'

const router = useRouter()
const context = useContextStore()
const copySeconds = ref(Number(localStorage.getItem('copySeconds') ?? '10'))
const idleSeconds = ref(600)
const idleError = ref('')
const idleSaved = ref('')
const error = ref('')

onMounted(async () => {
  try { await context.load() } catch { /* 解锁页会重新加载 */ }
  try {
    const st = await api<{ idleTimeoutSeconds: number }>('/settings')
    idleSeconds.value = st.idleTimeoutSeconds
  } catch { /* 读取失败时保留默认值 600 */ }
})

async function saveIdle() {
  idleError.value = ''
  idleSaved.value = ''
  const n = Number(idleSeconds.value)
  if (!Number.isInteger(n) || n < 60 || n > 86400) {
    idleError.value = '请输入 60 到 86400 之间的整数'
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

// 从 Content-Disposition 解析后端导出的 vault-<UTC>.kdbx 文件名
function filenameFromDisposition(cd: string | null): string {
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(cd ?? '')
  if (utf8) return decodeURIComponent(utf8[1])
  const plain = /filename="?([^";]+)"?/i.exec(cd ?? '')
  return plain ? plain[1] : 'vault.kdbx'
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
            min="60"
            max="86400"
            data-testid="idle-seconds"
          />
          <button type="button" @click="saveIdle">保存</button>
        </div>
        <p class="hint">范围 60–86400 秒，默认 600，修改后立即生效。</p>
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
</style>