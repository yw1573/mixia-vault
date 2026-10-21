import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, setCSRFToken, setTokenProvider } from './client'

describe('api client', () => {
  beforeEach(() => {
    setCSRFToken('csrf-1')
    setTokenProvider(async () => 'ttk-1')
    vi.restoreAllMocks()
  })

  it('adds csrf and third-party token headers', async () => {
    const fetchMock = vi.fn(async (_url: string, _init: RequestInit) => new Response(JSON.stringify({ ok: true }), {
      status: 200,
      headers: { 'Content-Type': 'application/json' },
    }))
    vi.stubGlobal('fetch', fetchMock)

    const out = await api<{ ok: boolean }>('/context')
    expect(out.ok).toBe(true)
    const [, init] = fetchMock.mock.calls[0]
    const headers = init.headers as Headers
    expect(headers.get('X-CSRF-Token')).toBe('csrf-1')
    expect(headers.get('Ugreen-Ttk')).toBe('ttk-1')
    expect(init.credentials).toBe('same-origin')
  })

  it('throws ApiError with server code', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({ error: { code: 'E_VAULT_LOCKED', message: 'locked' } }),
      { status: 423, headers: { 'Content-Type': 'application/json' } },
    )))
    await expect(api('/groups')).rejects.toMatchObject({ status: 423, code: 'E_VAULT_LOCKED' })
  })
})
