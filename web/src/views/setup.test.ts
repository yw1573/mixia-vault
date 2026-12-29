import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setCSRFToken, setTokenProvider } from '../api/client'
import { setLocale } from '../i18n'
import SetupView from './SetupView.vue'

describe('SetupView', () => {
  beforeEach(() => {
    setLocale('zh-CN')
    setCSRFToken('')
    setTokenProvider(async () => '')
    // onMounted 预热 context.load 会调用 fetch，stub 掉避免真实请求
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({
      user: { id: 'u1', name: 'alice', type: 'users' },
      vault: { exists: false, unlocked: false, entryCount: 0, groupCount: 0 },
      csrfToken: 'csrf-setup',
      idleTimeoutSeconds: 900,
    }), { status: 200, headers: { 'Content-Type': 'application/json' } })))
  })

  it('requires matching passwords before submit', async () => {
    const wrapper = mount(SetupView, { global: { plugins: [createPinia()], stubs: ['router-link'] } })
    await wrapper.find('[data-testid="password"]').setValue('correct horse battery staple')
    await wrapper.find('[data-testid="confirm"]').setValue('different password')
    await wrapper.find('form').trigger('submit')
    expect(wrapper.text()).toContain('两次输入的主密码不一致')
  })

  it('挂载后自动聚焦主密码输入框', async () => {
    const wrapper = mount(SetupView, {
      attachTo: document.body,
      global: { plugins: [createPinia()], stubs: ['router-link'] },
    })
    const input = wrapper.find('[data-testid="password"]').element
    await vi.waitFor(() => {
      expect(document.activeElement).toBe(input)
    })
    wrapper.unmount()
  })
})
