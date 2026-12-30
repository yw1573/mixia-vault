import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import FilePicker from './FilePicker.vue'
import { setLocale } from '../i18n'

describe('FilePicker', () => {
  afterEach(() => setLocale('zh-CN'))

  it('renders localized button and empty text', async () => {
    setLocale('en-US')
    const wrapper = mount(FilePicker, { props: { id: 'f1', testid: 'file' } })
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('Choose File')
    expect(wrapper.text()).toContain('No file chosen')

    setLocale('zh-CN')
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('选择文件')
    expect(wrapper.text()).toContain('未选择任何文件')
  })

  it('shows the chosen filename and emits change with the native event', async () => {
    setLocale('en-US')
    const wrapper = mount(FilePicker, { props: { id: 'f1', testid: 'file' } })
    const input = wrapper.find('[data-testid="file"]').element as HTMLInputElement
    const file = new File(['a,b\n'], 'entries.csv', { type: 'text/csv' })
    Object.defineProperty(input, 'files', { value: [file], configurable: true })
    await wrapper.find('[data-testid="file"]').trigger('change')

    expect(wrapper.text()).toContain('entries.csv')
    expect(wrapper.emitted('change')).toHaveLength(1)
  })
})
