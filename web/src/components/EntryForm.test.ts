import { mount, type VueWrapper } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import EntryForm from './EntryForm.vue'

const groups = [
  { uuid: 'root', name: 'root' },
  { uuid: 'work', name: 'Work' },
]

function selectedGroup(wrapper: VueWrapper) {
  return (wrapper.find('#entry-group').element as HTMLSelectElement).value
}

describe('EntryForm', () => {
  it('selects defaultGroupUuid when creating', () => {
    const wrapper = mount(EntryForm, { props: { groups, defaultGroupUuid: 'work' } })

    expect(selectedGroup(wrapper)).toBe('work')
  })

  it('falls back to the first group without defaultGroupUuid', () => {
    const wrapper = mount(EntryForm, { props: { groups } })

    expect(selectedGroup(wrapper)).toBe('root')
  })

  it('falls back to the first group when defaultGroupUuid is empty', () => {
    const wrapper = mount(EntryForm, { props: { groups, defaultGroupUuid: '' } })

    expect(selectedGroup(wrapper)).toBe('root')
  })

  it('prefers the entry group over defaultGroupUuid when editing', () => {
    const entry = {
      uuid: 'e1', title: 'GitHub', username: '', url: '', password: '', notes: '', groupUuid: 'root',
    }
    const wrapper = mount(EntryForm, { props: { entry, groups, defaultGroupUuid: 'work' } })

    expect(selectedGroup(wrapper)).toBe('root')
  })
})
