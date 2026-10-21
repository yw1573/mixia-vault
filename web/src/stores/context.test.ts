import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { setCSRFToken, setTokenProvider } from '../api/client'
import { useContextStore } from './context'

describe('context store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setCSRFToken('')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
  })

  it('loads context and stores csrf token', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({
      user: { id: 'u1', name: 'alice', type: 'users' },
      vault: { exists: true, unlocked: false, entryCount: 0, groupCount: 0 },
      csrfToken: 'csrf-xyz',
      idleTimeoutSeconds: 900,
    }), { status: 200, headers: { 'Content-Type': 'application/json' } })))

    const store = useContextStore()
    await store.load()
    expect(store.vault.exists).toBe(true)
    expect(store.csrf).toBe('csrf-xyz')
  })
})
