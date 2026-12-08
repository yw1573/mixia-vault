import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AppDialog from './AppDialog.vue'

function mountDialog(overrides: Record<string, unknown> = {}) {
  return mount(AppDialog, {
    props: { open: true, mode: 'prompt', title: '新建分组', fieldLabel: '分组名称', ...overrides },
  })
}

describe('AppDialog', () => {
  it('emits confirm with the input value', async () => {
    const wrapper = mountDialog({ defaultValue: 'Work' })
    await wrapper.find('[data-testid="dialog-input"]').setValue('Home')
    await wrapper.find('[data-testid="dialog-confirm"]').trigger('click')

    expect(wrapper.emitted('confirm')?.[0]).toEqual(['Home'])
  })

  it('emits cancel when cancel button is clicked', async () => {
    const wrapper = mountDialog()
    await wrapper.find('[data-testid="dialog-cancel"]').trigger('click')

    expect(wrapper.emitted('cancel')).toHaveLength(1)
    expect(wrapper.emitted('confirm')).toBeUndefined()
  })

  it('renders no input in confirm mode', () => {
    const wrapper = mountDialog({ mode: 'confirm', title: '删除条目', message: '删除该条目？' })

    expect(wrapper.find('[data-testid="dialog-input"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('删除该条目？')
  })

  it('emits cancel on Escape', async () => {
    const wrapper = mountDialog()
    await wrapper.find('[data-testid="dialog-input"]').trigger('keydown', { key: 'Escape' })

    expect(wrapper.emitted('cancel')).toHaveLength(1)
  })

  it('does not render while closed', () => {
    const wrapper = mountDialog({ open: false })

    expect(wrapper.find('[data-testid="dialog-confirm"]').exists()).toBe(false)
  })
})
