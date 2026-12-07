import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setCSRFToken, setTokenProvider } from '../api/client'
import SettingsView from './SettingsView.vue'

const contextBody = {
  user: { id: 'u1', name: 'alice', type: 'users' },
  vault: { exists: true, unlocked: true, entryCount: 0, groupCount: 0 },
  csrfToken: 'csrf-1',
  idleTimeoutSeconds: 600,
}

function stubFetch(idle: number) {
  const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    if (url === '/api/v1/context') {
      return new Response(JSON.stringify(contextBody), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    }
    if (url === '/api/v1/settings') {
      const method = init?.method ?? 'GET'
      if (method === 'GET') {
        return new Response(JSON.stringify({ idleTimeoutSeconds: idle }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      const body = JSON.parse(String(init?.body ?? '{}')) as { idleTimeoutSeconds: number }
      return new Response(JSON.stringify({ idleTimeoutSeconds: body.idleTimeoutSeconds }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    }
    return new Response('{}', { status: 404 })
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

function mountView() {
  return mount(SettingsView, { global: { plugins: [createPinia()], stubs: ['router-link'] } })
}

function saveButton(wrapper: ReturnType<typeof mountView>) {
  return wrapper.findAll('button').find((b) => b.text() === '保存')!
}

describe('SettingsView idle timeout', () => {
  beforeEach(() => {
    setCSRFToken('csrf-1')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
  })

  it('loads current value and saves a new one', async () => {
    const fetchMock = stubFetch(600)
    const wrapper = mountView()

    await vi.waitFor(() => {
      expect((wrapper.find('[data-testid="idle-seconds"]').element as HTMLInputElement).value).toBe('600')
    })

    await wrapper.find('[data-testid="idle-seconds"]').setValue(900)
    await saveButton(wrapper).trigger('click')

    await vi.waitFor(() => {
      const put = fetchMock.mock.calls.find((c) => (c[1] as RequestInit | undefined)?.method === 'PUT')
      expect(put).toBeTruthy()
      expect(JSON.parse(String((put![1] as RequestInit).body))).toEqual({ idleTimeoutSeconds: 900 })
    })
  })

  it('rejects out-of-range value without sending PUT', async () => {
    const fetchMock = stubFetch(600)
    const wrapper = mountView()

    await vi.waitFor(() => {
      expect((wrapper.find('[data-testid="idle-seconds"]').element as HTMLInputElement).value).toBe('600')
    })

    await wrapper.find('[data-testid="idle-seconds"]').setValue(10)
    await saveButton(wrapper).trigger('click')

    expect(wrapper.text()).toContain('请输入 30 到 86400 之间的整数')
    expect(fetchMock.mock.calls.some((c) => (c[1] as RequestInit | undefined)?.method === 'PUT')).toBe(false)
  })
})
