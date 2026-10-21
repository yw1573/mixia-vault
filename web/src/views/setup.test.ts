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
