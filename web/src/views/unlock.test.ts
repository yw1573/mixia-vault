import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { setCSRFToken, setTokenProvider } from '../api/client'
import { setDialogApi, type DialogOptions } from '../dialog'
import { setLocale } from '../i18n'
import UnlockView from './UnlockView.vue'

function contextResponse(csrf: string) {
  return new Response(JSON.stringify({
    user: { id: 'u1', name: 'alice', type: 'users' },
    vault: { exists: true, unlocked: false, entryCount: 0, groupCount: 0 },
    csrfToken: csrf,
    idleTimeoutSeconds: 900,
  }), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

function corruptResponse(withBackup: boolean) {
  return new Response(JSON.stringify({
    error: {
      code: 'E_FILE_CORRUPT',
      message: withBackup ? '数据库文件损坏，可尝试从备份恢复' : '数据库文件损坏，且没有可用的备份文件',
      ...(withBackup ? { details: { backupAvailable: true } } : {}),
    },
  }), { status: 422, headers: { 'Content-Type': 'application/json' } })
}

function makeRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/unlock', component: { template: '<div />' } },
      { path: '/vault', component: { template: '<div />' } },
    ],
  })
}

async function mountUnlock() {
  const router = makeRouter()
  await router.push('/unlock')
  await router.isReady()
  const wrapper = mount(UnlockView, { global: { plugins: [createPinia(), router] } })
  await flushPromises()
  return { wrapper, router }
}

function urlOf(arg: string | URL | Request): string {
  return typeof arg === 'string' ? arg : arg instanceof URL ? arg.toString() : arg.url
}

describe('UnlockView', () => {
  beforeEach(() => {
    setLocale('zh-CN')
    setCSRFToken('')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
  })

  afterEach(() => {
    setDialogApi(null)
  })

  it('预热 CSRF：挂载后请求 GET /context', async () => {
    const fetchMock = vi.fn(async (_url: string | URL | Request) => contextResponse('csrf-mount'))
    vi.stubGlobal('fetch', fetchMock)

    const wrapper = mount(UnlockView, { global: { plugins: [createPinia()] } })
    await vi.waitFor(() => {
      expect(fetchMock.mock.calls.some(([u]) => String(u).includes('/api/v1/context'))).toBe(true)
    })
    wrapper.unmount()
  })

  it('挂载后自动聚焦主密码输入框', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => contextResponse('csrf-focus')))

    const wrapper = mount(UnlockView, {
      attachTo: document.body,
      global: { plugins: [createPinia()] },
    })
    const input = wrapper.find('[data-testid="password"]').element
    await vi.waitFor(() => {
      expect(document.activeElement).toBe(input)
    })
    wrapper.unmount()
  })

  it('库损坏且备份可用时展示"从备份恢复"入口', async () => {
    vi.stubGlobal('fetch', vi.fn(async (url: string | URL | Request) => {
      if (urlOf(url).includes('/vault/unlock')) return corruptResponse(true)
      return contextResponse('csrf')
    }))
    const { wrapper } = await mountUnlock()
    await wrapper.find('[data-testid="password"]').setValue('master-pw')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').text()).toContain('数据库文件损坏')
    expect(wrapper.find('[data-testid="restore-backup"]').exists()).toBe(true)
  })

  it('库损坏但没有备份时不展示恢复入口', async () => {
    vi.stubGlobal('fetch', vi.fn(async (url: string | URL | Request) => {
      if (urlOf(url).includes('/vault/unlock')) return corruptResponse(false)
      return contextResponse('csrf')
    }))
    const { wrapper } = await mountUnlock()
    await wrapper.find('[data-testid="password"]').setValue('master-pw')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[data-testid="restore-backup"]').exists()).toBe(false)
  })

  it('点击恢复后需经用户确认；取消则不发起恢复请求', async () => {
    const fetchMock = vi.fn(async (url: string | URL | Request) => {
      if (urlOf(url).includes('/vault/unlock')) return corruptResponse(true)
      return contextResponse('csrf')
    })
    vi.stubGlobal('fetch', fetchMock)
    const confirm = vi.fn(async () => false)
    setDialogApi({ prompt: async () => null, confirm })

    const { wrapper } = await mountUnlock()
    await wrapper.find('[data-testid="password"]').setValue('master-pw')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    await wrapper.find('[data-testid="restore-backup"]').trigger('click')
    await flushPromises()

    expect(confirm).toHaveBeenCalledTimes(1)
    expect(fetchMock.mock.calls.some(([u]) => urlOf(u).includes('/vault/restore-backup'))).toBe(false)
  })

  it('用户同意后带 confirm=true 调用恢复接口并进入密码库', async () => {
    const restoreBodies: Array<Record<string, unknown>> = []
    const fetchMock = vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
      const u = urlOf(url)
      if (u.includes('/vault/unlock')) return corruptResponse(true)
      if (u.includes('/vault/restore-backup')) {
        restoreBodies.push(JSON.parse(String(init?.body)))
        return new Response(JSON.stringify({ ok: true }), {
          status: 200, headers: { 'Content-Type': 'application/json' },
        })
      }
      return contextResponse('csrf')
    })
    vi.stubGlobal('fetch', fetchMock)
    const confirm = vi.fn(async (_options: DialogOptions) => true)
    setDialogApi({ prompt: async () => null, confirm })

    const { wrapper, router } = await mountUnlock()
    await wrapper.find('[data-testid="password"]').setValue('master-pw')
    await wrapper.find('form').trigger('submit')
    await flushPromises()
    await wrapper.find('[data-testid="restore-backup"]').trigger('click')
    await flushPromises()

    expect(confirm).toHaveBeenCalledTimes(1)
    expect(confirm.mock.calls[0][0]).toMatchObject({ title: '从备份恢复密码库' })
    expect(restoreBodies).toEqual([{ masterPassword: 'master-pw', confirm: true }])
    expect(router.currentRoute.value.path).toBe('/vault')
  })
})
