import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setCSRFToken, setTokenProvider } from '../api/client'
import UnlockView from './UnlockView.vue'

function contextResponse(csrf: string) {
  return new Response(JSON.stringify({
    user: { id: 'u1', name: 'alice', type: 'users' },
    vault: { exists: true, unlocked: false, entryCount: 0, groupCount: 0 },
    csrfToken: csrf,
    idleTimeoutSeconds: 900,
  }), { status: 200, headers: { 'Content-Type': 'application/json' } })
}

describe('UnlockView', () => {
  beforeEach(() => {
    setCSRFToken('')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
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
})
