import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { setCSRFToken, setTokenProvider } from '../api/client'
import { useVaultStore } from './vault'

describe('vault store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setCSRFToken('')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
  })

  it('loads groups and entries', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ groups: [{ uuid: 'g1', name: 'Work' }] }), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ entries: [{ uuid: 'e1', title: 'GitHub' }], total: 1 }), { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)

    const store = useVaultStore()
    await store.loadGroups()
    await store.loadEntries('git')
    expect(store.groups).toHaveLength(1)
    expect(store.entries[0].title).toBe('GitHub')
    expect(store.total).toBe(1)
    expect(store.query).toBe('git')
    expect(fetchMock.mock.calls[1][0]).toContain('query=git')
  })

  it('lowercases the root group name only', async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({
      groups: [
        { uuid: 'root', name: 'Root' },
        { uuid: 'g2', name: 'Root Child', parentUuid: 'root' },
      ],
    }), { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)

    const store = useVaultStore()
    await store.loadGroups()
    expect(store.groups[0].name).toBe('root')
    expect(store.groups[1].name).toBe('Root Child')
  })

  it('loads entries on a given page and stores page/total', async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(new Response(
      JSON.stringify({ entries: [], total: 250, page: 2, pageSize: 100 }),
      { status: 200 },
    ))
    vi.stubGlobal('fetch', fetchMock)

    const store = useVaultStore()
    await store.loadEntries('', '', 2)
    expect(fetchMock.mock.calls[0][0]).toContain('page=2')
    expect(store.page).toBe(2)
    expect(store.total).toBe(250)
  })

  it('creates group then reloads groups', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ uuid: 'g2' }), { status: 201 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ groups: [{ uuid: 'g1', name: 'Work' }, { uuid: 'g2', name: 'Home' }] }), { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)

    const store = useVaultStore()
    await store.createGroup('Home', 'g1')
    expect(store.groups).toHaveLength(2)
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ name: 'Home', parentUuid: 'g1' })
  })

  it('deletes entry', async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetchMock)

    const store = useVaultStore()
    await store.deleteEntry('e1')
    expect(fetchMock.mock.calls[0][0]).toContain('/entries/e1')
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
  })
})
