# mixia-vault 前端与发布实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 交付 Vue 3 + Vite + TypeScript 前端，完成建库/导入/解锁、分组与条目 CRUD、搜索、密码生成、剪贴板、锁定与备份导出，并打成绿联 NAS `.upk`。

**Architecture:** 前端由系统 Web 服务器托管，所有请求走 `/api/v1`；通过 `@ugreen-nas/core` 获取 `getThirdToken` 并附加 `Ugreen-Ttk`；使用 hash 路由与相对资源路径，避免网关子路径问题。

**Tech Stack:** Vue 3、Vite、TypeScript、Vue Router、Pinia、`@ugreen-nas/core`、`@ugreen-nas/builder-open`、Vitest、Playwright。

**Spec:** `docs/superpowers/specs/2026-10-21-mixia-vault-design.md`
**后端计划:** `docs/superpowers/plans/2026-10-21-mixia-vault-backend.md`

## Global Constraints

- 前端源码在 `web/`，构建产物复制到 `mixiavault/rootfs_common/www/`。
- `base: './'`，hash 路由；API 使用绝对 `/api/v1`。
- 所有写请求必须带 `X-CSRF-Token`；所有请求尽力带 `Ugreen-Ttk`。
- 不得把主密码、条目密码、备注写入 `localStorage` / `sessionStorage`。
- 列表不展示密码；详情页默认掩码，点击后显示。
- 剪贴板只在内容仍等于所复制值时清除；读取失败则不覆盖。
- 测试覆盖率 ≥80%；Vitest 单测 + Playwright 关键流程。
- 每个任务先写失败测试，再写最小实现，最后提交。

---

## 文件结构

```
web/package.json
web/package-lock.json
web/index.html
web/vite.config.ts
web/vitest.config.ts
web/tsconfig.json
web/src/main.ts
web/src/App.vue
web/src/router.ts
web/src/ugos.ts
web/src/api/client.ts
web/src/api/client.test.ts
web/src/stores/context.ts
web/src/stores/vault.ts
web/src/views/SetupView.vue
web/src/views/UnlockView.vue
web/src/views/VaultView.vue
web/src/views/EntryView.vue
web/src/views/SettingsView.vue
web/src/components/GroupTree.vue
web/src/components/GroupNode.vue
web/src/components/EntryList.vue
web/src/components/EntryForm.vue
web/src/components/PasswordGenerator.vue
web/src/clipboard.ts
web/src/clipboard.test.ts
web/e2e/mixia.spec.ts
web/playwright.config.ts
```

---

### Task 1: 前端骨架、UGOS 接入与 API 客户端

**Files:**
- Create: `web/package.json`
- Create: `web/index.html`
- Create: `web/vite.config.ts`
- Create: `web/vitest.config.ts`
- Create: `web/tsconfig.json`
- Create: `web/src/main.ts`
- Create: `web/src/router.ts`
- Create: `web/src/ugos.ts`
- Create: `web/src/api/client.ts`
- Test: `web/src/api/client.test.ts`

**Interfaces:**
- Produces: `api<T>(path, init?)`
- Produces: `setCSRFToken(token)`
- Produces: `setTokenProvider(fn)`
- Produces: `getThirdToken()`

- [ ] **Step 1: 写失败测试**

`web/src/api/client.test.ts`：

```ts
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, setCSRFToken, setTokenProvider } from './client'

describe('api client', () => {
  beforeEach(() => {
    setCSRFToken('csrf-1')
    setTokenProvider(async () => 'ttk-1')
    vi.restoreAllMocks()
  })

  it('adds csrf and third-party token headers', async () => {
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({ ok: true }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }))
    vi.stubGlobal('fetch', fetchMock)

    const out = await api<{ ok: boolean }>('/context')
    expect(out.ok).toBe(true)
    const [, init] = fetchMock.mock.calls[0]
    const headers = init.headers as Headers
    expect(headers.get('X-CSRF-Token')).toBe('csrf-1')
    expect(headers.get('Ugreen-Ttk')).toBe('ttk-1')
    expect(init.credentials).toBe('same-origin')
  })

  it('throws ApiError with server code', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({ error: { code: 'E_VAULT_LOCKED', message: 'locked' } }),
      { status: 423, headers: { 'Content-Type': 'application/json' } },
    )))
    await expect(api('/groups')).rejects.toMatchObject({ status: 423, code: 'E_VAULT_LOCKED' })
  })
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npm install && npm run test -- src/api/client.test.ts`
Expected: FAIL，模块不存在。`npm install` 会生成 `package-lock.json`，后续 CI 使用 `npm ci`。

- [ ] **Step 3: 写最小实现**

`web/package.json`：

```json
{
  "name": "mixia-vault-web",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vue-tsc --noEmit && vite build",
    "test": "vitest run",
    "test:e2e": "playwright test"
  },
  "dependencies": {
    "@ugreen-nas/core": "latest",
    "pinia": "^3.0.0",
    "vue": "^3.5.0",
    "vue-router": "^4.5.0"
  },
  "devDependencies": {
    "@playwright/test": "^1.50.0",
    "@ugreen-nas/builder-open": "latest",
    "@vitejs/plugin-vue": "^6.0.0",
    "@vue/test-utils": "^2.4.0",
    "jsdom": "^26.0.0",
    "typescript": "^5.7.0",
    "vite": "^8.0.0",
    "vitest": "^3.0.0",
    "vue-tsc": "^2.2.0"
  }
}
```

`web/index.html`：

```html
<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <meta http-equiv="Content-Security-Policy"
      content="default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws://127.0.0.1:* ws://localhost:*; base-uri 'self'" />
    <title>密匣</title>
  </head>
  <body>
    <div id="app"></div>
    <script type="module" src="/src/main.ts"></script>
  </body>
</html>
```

`web/vite.config.ts`：

```ts
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { UgosViteBuilder } from '@ugreen-nas/builder-open'

const builder = new UgosViteBuilder({
  windowConfig: { width: 1200, height: 800 },
  getIgnoreFolder: (patterns: unknown) => patterns,
})

export default defineConfig({
  base: './',
  plugins: [vue(), ...(builder.pluginEntry() as any)],
  server: {
    proxy: { '/api': 'http://127.0.0.1:31573' },
  },
})
```

`web/vitest.config.ts`：

```ts
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  test: { environment: 'jsdom', globals: true },
})
```

`web/tsconfig.json`：

```json
{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "strict": true,
    "jsx": "preserve",
    "resolveJsonModule": true,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "types": ["vite/client", "vitest/globals"]
  },
  "include": ["src", "e2e", "*.ts"]
}
```

`web/src/ugos.ts`：

```ts
let cached = ''

export async function getThirdToken(): Promise<string> {
  if (cached) return cached
  try {
    const core: any = await import('@ugreen-nas/core')
    const cw: any = await import('@ugreen-nas/core/cloudWindow')
    core.default.init()
    const info = await cw.default.useCapacity('getThirdToken')
    cached = info?.third_token ?? ''
  } catch {
    cached = ''
  }
  return cached
}
```

`web/src/api/client.ts`：

```ts
import { getThirdToken } from '../ugos'

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message)
  }
}

let csrfToken = ''
let tokenProvider: () => Promise<string> = getThirdToken

export function setCSRFToken(token: string) { csrfToken = token }
export function setTokenProvider(fn: () => Promise<string>) { tokenProvider = fn }

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const ttk = await tokenProvider()
  if (ttk) headers.set('Ugreen-Ttk', ttk)

  const res = await fetch(`/api/v1${path}`, {
    ...init,
    headers,
    credentials: 'same-origin',
  })
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    throw new ApiError(
      res.status,
      body?.error?.code ?? 'E_INTERNAL',
      body?.error?.message ?? res.statusText,
    )
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}
```

`web/src/router.ts`：

```ts
import { createRouter, createWebHashHistory } from 'vue-router'
import SetupView from './views/SetupView.vue'
import UnlockView from './views/UnlockView.vue'
import VaultView from './views/VaultView.vue'
import EntryView from './views/EntryView.vue'
import SettingsView from './views/SettingsView.vue'

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/vault' },
    { path: '/setup', component: SetupView },
    { path: '/unlock', component: UnlockView },
    { path: '/vault', component: VaultView },
    { path: '/vault/entry/:uuid', component: EntryView },
    { path: '/settings', component: SettingsView },
  ],
})
```

`web/src/main.ts`：

```ts
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { router } from './router'
import App from './App.vue'

createApp(App).use(createPinia()).use(router).mount('#app')
```

`web/src/App.vue`：

```vue
<template>
  <router-view />
</template>
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd web && npm run test -- src/api/client.test.ts`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add web
git commit -m "feat(web): 添加前端骨架与 API 客户端"
```

---

### Task 2: 上下文状态、建库/导入/解锁页面

**Files:**
- Create: `web/src/stores/context.ts`
- Create: `web/src/views/SetupView.vue`
- Create: `web/src/views/UnlockView.vue`
- Test: `web/src/stores/context.test.ts`
- Test: `web/src/views/setup.test.ts`

**Interfaces:**
- Produces: `useContextStore()` with `load()`, `user`, `vault`, `csrf`
- Produces: Setup / Unlock 页面路由

- [ ] **Step 1: 写失败测试**

`web/src/stores/context.test.ts`：

```ts
import { describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useContextStore } from './context'

describe('context store', () => {
  it('loads context and stores csrf token', async () => {
    setActivePinia(createPinia())
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({
      user: { id: 'u1', name: 'alice', type: 'users' },
      vault: { exists: true, unlocked: false, entryCount: 0, groupCount: 0 },
      csrfToken: 'csrf-xyz',
    }), { status: 200, headers: { 'Content-Type': 'application/json' } })))

    const store = useContextStore()
    await store.load()
    expect(store.vault.exists).toBe(true)
    expect(store.csrf).toBe('csrf-xyz')
  })
})
```

`web/src/views/setup.test.ts`：

```ts
import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { describe, expect, it } from 'vitest'
import SetupView from './SetupView.vue'

describe('SetupView', () => {
  it('requires matching passwords before submit', async () => {
    const wrapper = mount(SetupView, { global: { plugins: [createPinia()], stubs: ['router-link'] } })
    await wrapper.find('[data-testid="password"]').setValue('correct horse battery staple')
    await wrapper.find('[data-testid="confirm"]').setValue('different password')
    await wrapper.find('form').trigger('submit')
    expect(wrapper.text()).toContain('两次输入的主密码不一致')
  })
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npm run test -- src/stores/context.test.ts src/views/setup.test.ts`
Expected: FAIL，模块不存在。

- [ ] **Step 3: 写最小实现**

`web/src/stores/context.ts`：

```ts
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api, setCSRFToken } from '../api/client'

export interface User { id: string; name: string; type: string }
export interface VaultStatus {
  exists: boolean
  unlocked: boolean
  entryCount: number
  groupCount: number
}
interface ContextResponse {
  user: User
  vault: VaultStatus
  csrfToken: string
  idleTimeoutSeconds: number
}

export const useContextStore = defineStore('context', () => {
  const user = ref<User>()
  const vault = ref<VaultStatus>({ exists: false, unlocked: false, entryCount: 0, groupCount: 0 })
  const csrf = ref('')
  const idleTimeout = ref(0)

  async function load() {
    const res = await api<ContextResponse>('/context')
    user.value = res.user
    vault.value = res.vault
    csrf.value = res.csrfToken
    idleTimeout.value = res.idleTimeoutSeconds
    setCSRFToken(res.csrfToken)
    return res
  }

  return { user, vault, csrf, idleTimeout, load }
})
```

`web/src/views/SetupView.vue`：

```vue
<script setup lang="ts">
import { ref } from 'vue'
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
```

`web/src/views/UnlockView.vue`：

```vue
<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { useContextStore } from '../stores/context'

const router = useRouter()
const context = useContextStore()
const password = ref('')
const error = ref('')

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
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd web && npm run test`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add web/src
git commit -m "feat(web): 添加上下文、建库、导入与解锁页面"
```

---

### Task 3: 密码库主界面与条目 CRUD

**Files:**
- Create: `web/src/stores/vault.ts`
- Create: `web/src/components/GroupTree.vue`
- Create: `web/src/components/EntryList.vue`
- Create: `web/src/components/EntryForm.vue`
- Create: `web/src/views/VaultView.vue`
- Create: `web/src/views/EntryView.vue`
- Test: `web/src/stores/vault.test.ts`

**Interfaces:**
- Produces: `useVaultStore()`：`loadGroups()`, `loadEntries(query)`, `createGroup()`, `deleteGroup()`, `createEntry()`, `updateEntry()`, `deleteEntry()`
- Components emit `select` / `save` / `delete`

- [ ] **Step 1: 写失败测试**

`web/src/stores/vault.test.ts`：

```ts
import { describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useVaultStore } from './vault'

describe('vault store', () => {
  it('loads groups and entries', async () => {
    setActivePinia(createPinia())
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ groups: [{ uuid: 'g1', name: 'Work' }] }), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ entries: [{ uuid: 'e1', title: 'GitHub' }], total: 1 }), { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)

    const store = useVaultStore()
    await store.loadGroups()
    await store.loadEntries('git')
    expect(store.groups).toHaveLength(1)
    expect(store.entries[0].title).toBe('GitHub')
  })
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npm run test -- src/stores/vault.test.ts`
Expected: FAIL，模块不存在。

- [ ] **Step 3: 写最小实现**

`web/src/stores/vault.ts`：

```ts
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api } from '../api/client'

export interface Group { uuid: string; name: string; parentUuid?: string; notes?: string; iconId: number }
export interface EntrySummary { uuid: string; title: string; username: string; url: string; groupUuid: string }
export interface EntryDetail extends EntrySummary { password: string; notes: string }

export const useVaultStore = defineStore('vault', () => {
  const groups = ref<Group[]>([])
  const entries = ref<EntrySummary[]>([])
  const total = ref(0)
  const query = ref('')

  async function loadGroups() {
    const res = await api<{ groups: Group[] }>('/groups')
    groups.value = res.groups ?? []
  }

  async function loadEntries(q = '', groupUuid = '') {
    query.value = q
    const res = await api<{ entries: EntrySummary[]; total: number }>(
      `/entries?query=${encodeURIComponent(q)}&groupUuid=${encodeURIComponent(groupUuid)}&page=1&pageSize=100`,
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

  return { groups, entries, total, query, loadGroups, loadEntries, createGroup, deleteGroup, createEntry, updateEntry, deleteEntry }
})
```

`web/src/components/GroupTree.vue`：

```vue
<script setup lang="ts">
import { computed } from 'vue'
import type { Group } from '../stores/vault'
import GroupNode from './GroupNode.vue'

const props = defineProps<{ groups: Group[]; selected?: string }>()
const emit = defineEmits<{ select: [uuid: string]; remove: [uuid: string] }>()
const roots = computed(() => props.groups.filter((g) => !g.parentUuid))
function childrenOf(uuid: string) { return props.groups.filter((g) => g.parentUuid === uuid) }
</script>

<template>
  <ul class="group-tree">
    <GroupNode
      v-for="g in roots"
      :key="g.uuid"
      :group="g"
      :children-of="childrenOf"
      :selected="selected"
      @select="emit('select', $event)"
      @remove="emit('remove', $event)"
    />
  </ul>
</template>
```

`web/src/components/GroupNode.vue`：

```vue
<script setup lang="ts">
import type { Group } from '../stores/vault'

const props = defineProps<{
  group: Group
  childrenOf: (uuid: string) => Group[]
  selected?: string
}>()
const emit = defineEmits<{ select: [uuid: string]; remove: [uuid: string] }>()
const children = props.childrenOf(props.group.uuid)
</script>

<template>
  <li>
    <button :class="{ active: selected === group.uuid }" @click="emit('select', group.uuid)">{{ group.name }}</button>
    <button title="删除分组" @click="emit('remove', group.uuid)">×</button>
    <ul v-if="children.length">
      <GroupNode
        v-for="child in children"
        :key="child.uuid"
        :group="child"
        :children-of="childrenOf"
        :selected="selected"
        @select="emit('select', $event)"
        @remove="emit('remove', $event)"
      />
    </ul>
  </li>
</template>
```

注意：`GroupNode` 递归引用自身，Vue 3 `<script setup>` 支持按文件名自引用；若构建报错，改为 `defineOptions({ name: 'GroupNode' })` 并在模板使用 `<GroupNode>`。

`web/src/components/EntryList.vue`：

```vue
<script setup lang="ts">
import type { EntrySummary } from '../stores/vault'
defineProps<{ entries: EntrySummary[] }>()
const emit = defineEmits<{ select: [uuid: string] }>()
</script>

<template>
  <ul class="entry-list">
    <li v-for="e in entries" :key="e.uuid" data-testid="entry-row">
      <button @click="emit('select', e.uuid)">
        <strong>{{ e.title }}</strong>
        <span>{{ e.username }}</span>
        <span>{{ e.url }}</span>
      </button>
    </li>
  </ul>
</template>
```

`web/src/views/VaultView.vue`：

```vue
<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useVaultStore } from '../stores/vault'
import { useContextStore } from '../stores/context'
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
      await context.load()
      if (!context.vault.unlocked) router.replace('/unlock')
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
  await store.createGroup(name, selectedGroup.value)
}

async function onDeleteGroup(uuid: string) {
  if (!window.confirm('删除该分组及其所有子分组和条目？')) return
  await store.deleteGroup(uuid)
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
```

`web/src/components/EntryForm.vue`：

```vue
<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import type { EntryDetail } from '../stores/vault'
import { copyWithAutoClear } from '../clipboard'
import PasswordGenerator from './PasswordGenerator.vue'

const props = defineProps<{ entry?: EntryDetail; groups: { uuid: string; name: string }[] }>()
const emit = defineEmits<{ save: [payload: Record<string, unknown>]; delete: [] }>()
const show = ref(false)
const form = reactive({
  groupUuid: props.entry?.groupUuid ?? props.groups[0]?.uuid ?? '',
  title: props.entry?.title ?? '',
  username: props.entry?.username ?? '',
  url: props.entry?.url ?? '',
  password: props.entry?.password ?? '',
  notes: props.entry?.notes ?? '',
})

watch(() => props.entry, (e) => {
  if (!e) return
  form.groupUuid = e.groupUuid
  form.title = e.title
  form.username = e.username
  form.url = e.url
  form.password = e.password
  form.notes = e.notes
}, { immediate: true })

function submit() {
  emit('save', { ...form })
}

async function copyPassword() {
  const seconds = Number(localStorage.getItem('copySeconds') ?? '10')
  await copyWithAutoClear(form.password, seconds)
}
</script>

<template>
  <form class="entry-form" @submit.prevent="submit">
    <label>分组
      <select v-model="form.groupUuid">
        <option v-for="g in groups" :key="g.uuid" :value="g.uuid">{{ g.name }}</option>
      </select>
    </label>
    <label>标题 <input data-testid="title" v-model="form.title" required /></label>
    <label>用户名 <input data-testid="username" v-model="form.username" /></label>
    <label>网址 <input data-testid="url" v-model="form.url" /></label>
    <label>密码
      <span class="password-row">
        <input data-testid="password" v-model="form.password" :type="show ? 'text' : 'password'" />
        <button type="button" @click="show = !show">{{ show ? '隐藏' : '显示' }}</button>
        <button type="button" @click="copyPassword">复制</button>
      </span>
    </label>
    <PasswordGenerator @use="form.password = $event" />
    <label>备注 <textarea v-model="form.notes" rows="4"></textarea></label>
    <div class="actions">
      <button type="submit">保存</button>
      <button v-if="entry" type="button" class="danger" @click="emit('delete')">删除</button>
    </div>
  </form>
</template>
```

`web/src/views/EntryView.vue`：

```vue
<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { useVaultStore, type EntryDetail } from '../stores/vault'
import EntryForm from '../components/EntryForm.vue'

const route = useRoute()
const router = useRouter()
const store = useVaultStore()
const entry = ref<EntryDetail>()
const error = ref('')
const isNew = route.params.uuid === 'new'

onMounted(async () => {
  await store.loadGroups()
  if (!isNew) {
    entry.value = await api<EntryDetail>(`/entries/${route.params.uuid}`)
  }
})

async function save(payload: Record<string, unknown>) {
  try {
    if (isNew) await store.createEntry(payload)
    else await store.updateEntry(String(route.params.uuid), payload)
    router.push('/vault')
  } catch (e: any) { error.value = e.message }
}

async function remove() {
  if (!window.confirm('删除该条目？')) return
  await store.deleteEntry(String(route.params.uuid))
  router.push('/vault')
}
</script>

<template>
  <main class="page">
    <h1>{{ isNew ? '新建条目' : '编辑条目' }}</h1>
    <p v-if="error" role="alert">{{ error }}</p>
    <EntryForm :entry="entry" :groups="store.groups" @save="save" @delete="remove" />
  </main>
</template>
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd web && npm run test`
Expected: PASS。

注意：`EntryForm.vue` 引用的 `PasswordGenerator.vue` 与 `clipboard.ts` 在 Task 4 创建。本任务只运行 Vitest（不会导入 `EntryForm`），`npm run build` 需在 Task 4 完成后执行。

- [ ] **Step 5: 提交**

```bash
git add web/src
git commit -m "feat(web): 添加密码库主界面与条目增删改查"
```

---

### Task 4: 密码生成、剪贴板、设置与锁定

**Files:**
- Create: `web/src/components/PasswordGenerator.vue`
- Create: `web/src/clipboard.ts`
- Create: `web/src/views/SettingsView.vue`
- Modify: `web/src/api/client.ts`（增加 `apiRaw` 与 `authHeaders`）
- Test: `web/src/clipboard.test.ts`

**Interfaces:**
- Produces: `copyWithAutoClear(text, seconds)`
- `PasswordGenerator` emits `use(password)`

- [ ] **Step 1: 写失败测试**

`web/src/clipboard.test.ts`：

```ts
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { copyWithAutoClear } from './clipboard'

describe('copyWithAutoClear', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('clears only when clipboard still matches', async () => {
    let current = ''
    vi.stubGlobal('navigator', {
      clipboard: {
        writeText: vi.fn(async (v: string) => { current = v }),
        readText: vi.fn(async () => current),
      },
    })
    await copyWithAutoClear('secret', 10)
    expect(current).toBe('secret')
    await vi.advanceTimersByTimeAsync(10_000)
    expect(current).toBe('')
  })

  it('leaves clipboard alone when read fails', async () => {
    let current = ''
    vi.stubGlobal('navigator', {
      clipboard: {
        writeText: vi.fn(async (v: string) => { current = v }),
        readText: vi.fn(async () => { throw new Error('denied') }),
      },
    })
    await copyWithAutoClear('secret', 10)
    await vi.advanceTimersByTimeAsync(10_000)
    expect(current).toBe('secret')
  })
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npm run test -- src/clipboard.test.ts`
Expected: FAIL，模块不存在。

- [ ] **Step 3: 写最小实现**

`web/src/clipboard.ts`：

```ts
export async function copyWithAutoClear(text: string, seconds: number): Promise<void> {
  if (!navigator.clipboard) throw new Error('当前环境不支持剪贴板')
  await navigator.clipboard.writeText(text)
  window.setTimeout(async () => {
    try {
      const current = await navigator.clipboard.readText()
      if (current === text) await navigator.clipboard.writeText('')
    } catch {
      // 浏览器拒绝读取时无法判断，保留用户剪贴板，不覆盖
    }
  }, Math.max(3, Math.min(60, seconds)) * 1000)
}
```

`web/src/components/PasswordGenerator.vue`：

```vue
<script setup lang="ts">
import { reactive, ref } from 'vue'
import { api } from '../api/client'

const emit = defineEmits<{ use: [password: string] }>()
const opts = reactive({ length: 20, lower: true, upper: true, digits: true, symbols: true, avoidRepeats: false, excludeAmbiguous: false })
const password = ref('')
const error = ref('')

async function generate() {
  error.value = ''
  try {
    const res = await api<{ password: string }>('/password/generate', { method: 'POST', body: JSON.stringify(opts) })
    password.value = res.password
  } catch (e: any) { error.value = e.message }
}
</script>

<template>
  <section class="generator">
    <h2>密码生成器</h2>
    <label>长度 <input v-model.number="opts.length" type="number" min="8" max="128" /></label>
    <label><input v-model="opts.lower" type="checkbox" /> 小写</label>
    <label><input v-model="opts.upper" type="checkbox" /> 大写</label>
    <label><input v-model="opts.digits" type="checkbox" /> 数字</label>
    <label><input v-model="opts.symbols" type="checkbox" /> 符号</label>
    <button type="button" @click="generate">生成</button>
    <p v-if="password"><code>{{ password }}</code></p>
    <button v-if="password" type="button" @click="emit('use', password)">使用</button>
    <p v-if="error" role="alert">{{ error }}</p>
  </section>
</template>
```

`web/src/views/SettingsView.vue`：

```vue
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
```

`exportVault` 需要带 CSRF 头。改用 `api` 无法处理二进制；增加一个 `apiRaw` 或在 client 中导出 `headersFor()`。为保持计划可执行，定义：

```ts
// web/src/api/client.ts 追加
export async function authHeaders(extra: Record<string, string> = {}) {
  const headers = new Headers(extra)
  if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const ttk = await tokenProvider()
  if (ttk) headers.set('Ugreen-Ttk', ttk)
  return headers
}

export async function apiRaw(path: string, init: RequestInit = {}) {
  const headers = await authHeaders()
  const res = await fetch(`/api/v1${path}`, { ...init, headers, credentials: 'same-origin' })
  if (!res.ok) throw new ApiError(res.status, 'E_INTERNAL', res.statusText)
  return res
}
```

`SettingsView` 使用：

```ts
const res = await apiRaw('/vault/export', { method: 'POST' })
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd web && npm run test`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add web/src
git commit -m "feat(web): 添加密码生成、剪贴板、设置与锁定"
```

---

### Task 5: Playwright 端到端测试

**Files:**
- Create: `web/playwright.config.ts`
- Create: `web/e2e/mixia.spec.ts`
- Modify: `internal/config/config.go`（增加 `DEV_INSECURE_HEADERS` 环境变量）

**Interfaces:**
- Consumes: 后端 `--dev` 模式与 Vite 代理
- Produces: `npm run test:e2e`

- [ ] **Step 1: 写失败测试**

`web/e2e/mixia.spec.ts`：

```ts
import { expect, test } from '@playwright/test'

test('create vault, add group and entry, lock and unlock', async ({ page }) => {
  await page.goto('/')
  await expect(page).toHaveURL(/#\/setup/)

  await page.getByTestId('password').fill('correct horse battery staple')
  await page.getByTestId('confirm').fill('correct horse battery staple')
  await page.getByRole('button', { name: '创建' }).click()
  await expect(page).toHaveURL(/#\/vault/)

  page.once('dialog', (d) => d.accept('Work'))
  await page.getByRole('button', { name: '新建分组' }).click()

  await page.getByTestId('new-entry').click()
  await page.getByTestId('title').fill('GitHub')
  await page.getByTestId('username').fill('alice')
  await page.getByTestId('url').fill('https://github.com')
  await page.getByTestId('password').fill('s3cret')
  await page.getByRole('button', { name: '保存' }).click()
  await expect(page).toHaveURL(/#\/vault/)
  await expect(page.getByText('GitHub')).toBeVisible()

  await page.getByRole('button', { name: '设置' }).click()
  await page.getByRole('button', { name: '锁定密码库' }).click()
  await expect(page).toHaveURL(/#\/unlock/)

  await page.getByTestId('password').fill('correct horse battery staple')
  await page.getByRole('button', { name: '解锁' }).click()
  await expect(page).toHaveURL(/#\/vault/)
})
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npx playwright test`
Expected: FAIL，配置或页面缺失。

- [ ] **Step 3: 写最小实现**

`web/playwright.config.ts`：

```ts
import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  use: { baseURL: 'http://127.0.0.1:5173', trace: 'on-first-retry' },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: [
    {
      command: 'go run ./cmd/mixiavault',
      cwd: '..',
      port: 31573,
      env: {
        DEV_INSECURE_HEADERS: 'true',
        UGAPP_DATA_DIR: '.e2e-data',
        COOKIE_SECURE: 'false',
        IDLE_TIMEOUT_SECONDS: '600',
      },
      reuseExistingServer: !process.env.CI,
    },
    {
      command: 'npm run dev',
      port: 5173,
      reuseExistingServer: !process.env.CI,
    },
  ],
})
```

后端配置增加：

```go
if v := os.Getenv("DEV_INSECURE_HEADERS"); v != "" {
	b, err := strconv.ParseBool(v)
	if err != nil {
		return Config{}, fmt.Errorf("invalid DEV_INSECURE_HEADERS %q", v)
	}
	cfg.DevInsecureHeaders = b
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `cd web && npx playwright install chromium && npm run test:e2e`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add web/e2e web/playwright.config.ts internal/config
git commit -m "test(e2e): 添加建库、CRUD、锁定与解锁流程"
```

---

### Task 6: 前端构建与 `.upk` 打包

**Files:**
- Modify: `Makefile`
- Modify: `mixiavault/project.yaml`
- Create/Replace: `mixiavault/rootfs_common/icon.png`（256×256 PNG，<100 KB）
- Create: `scripts/check-package.sh`

**Interfaces:**
- Produces: `make frontend` 生成 `mixiavault/rootfs_common/www`
- Produces: `make package` 生成 `.upk`

- [ ] **Step 1: 写失败检查**

```bash
test -f mixiavault/rootfs_common/www/index.html && echo ok || echo missing
```
Expected: `missing`。

- [ ] **Step 2: 实现构建**

`Makefile` 已有 `frontend` 与 `package` 目标；确认：

```make
frontend:
	cd web && npm ci && npm run build
	rm -rf mixiavault/rootfs_common/www/*
	cp -r web/dist/* mixiavault/rootfs_common/www/

package: backend frontend
	ugcli check
	ugcli pack --arch all --build 1
```

`scripts/check-package.sh`：

```bash
#!/usr/bin/env bash
set -euo pipefail
test -x mixiavault/rootfs_amd64/bin/mixiavault
test -x mixiavault/rootfs_arm64/bin/mixiavault
test -f mixiavault/rootfs_common/www/index.html
test -f mixiavault/rootfs_common/icon.png
ugcli check
```

- [ ] **Step 3: 替换图标**

使用任意图像工具生成 256×256、白/浅色背景、圆角、<100 KB 的 PNG，覆盖 `mixiavault/rootfs_common/icon.png`。

- [ ] **Step 4: 验证**

Run: `make package`
Expected: `build_dir/pkgs/upk/amd64_nasync_com.yw1573.mixiavault_0.1.0.0001.upk` 与 arm64 包存在。

在真机上安装并完成：

1. 打开应用，确认页面加载；
2. 建库、新建分组/条目、搜索、复制、锁定、解锁；
3. 重启应用后库仍在；
4. 导出备份；
5. 卸载前导出，确认提示。

- [ ] **Step 5: 提交**

```bash
git add Makefile mixiavault/rootfs_common scripts
git commit -m "build(package): 添加前端构建与 upk 打包校验"
```

---

### Task 7: CI

**Files:**
- Create: `.github/workflows/ci.yml`

**Interfaces:**
- Produces: push/PR 自动运行后端测试、前端测试、构建与打包检查

- [ ] **Step 1: 写失败检查**

Push 前本地运行：

```bash
go test ./... -race
cd web && npm ci && npm run test && npm run build
```
Expected: 全部通过。

- [ ] **Step 2: 添加工作流**

`.github/workflows/ci.yml`：

```yaml
name: ci

on:
  push:
  pull_request:

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version: "1.23"

      - name: Backend tests
        run: go test ./... -race -cover

      - uses: actions/setup-node@v4
        with:
          node-version: "22"
          cache: npm
          cache-dependency-path: web/package-lock.json

      - name: Frontend tests
        working-directory: web
        run: |
          npm ci
          npm run test
          npm run build

      - name: Cross compile
        run: make backend

      - name: Package check
        run: |
          test -x mixiavault/rootfs_amd64/bin/mixiavault
          test -x mixiavault/rootfs_arm64/bin/mixiavault
          test -f mixiavault/rootfs_common/www/index.html
```

- [ ] **Step 3: 验证 YAML**

Run: `python -c "import yaml,sys; yaml.safe_load(open('.github/workflows/ci.yml'))"`
Expected: 无输出、退出码 0。

- [ ] **Step 4: 提交**

```bash
git add .github/workflows/ci.yml
git commit -m "ci: 添加后端测试、前端测试与双架构构建"
```

---

## 自检清单

- [ ] 所有写请求都带 `X-CSRF-Token`。
- [ ] 启动时调用 `getThirdToken`，失败时仍能显示明确错误。
- [ ] 列表不渲染密码；详情页默认掩码。
- [ ] 剪贴板读取失败时不覆盖用户剪贴板。
- [ ] 建库、导入、解锁、锁定、备份导出均有 E2E 覆盖。
- [ ] `www` 构建产物使用哈希文件名，资源路径相对。
- [ ] `.upk` 在 Linux 上生成，双架构与图标校验通过。
- [ ] CI 在 push/PR 上运行并通过。
