import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, apiRaw, setCSRFToken, setOnLocked, setTokenProvider } from './client'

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

  it('keeps structured error details on ApiError', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({
        error: { code: 'E_FILE_CORRUPT', message: 'corrupt', details: { backupAvailable: true } },
      }),
      { status: 422, headers: { 'Content-Type': 'application/json' } },
    )))
    await expect(api('/vault/unlock')).rejects.toMatchObject({
      code: 'E_FILE_CORRUPT',
      details: { backupAvailable: true },
    })
  })

  it('refreshes csrf and retries once on E_CSRF', async () => {
    setCSRFToken('stale')
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(
        JSON.stringify({ error: { code: 'E_CSRF', message: 'csrf' } }),
        { status: 403, headers: { 'Content-Type': 'application/json' } },
      ))
      .mockResolvedValueOnce(new Response(
        JSON.stringify({ csrfToken: 'fresh' }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ))
      .mockResolvedValueOnce(new Response(JSON.stringify({ ok: true }), { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)

    const out = await api<{ ok: boolean }>('/entries/e1', { method: 'PATCH', body: '{}' })
    expect(out.ok).toBe(true)
    expect(fetchMock).toHaveBeenCalledTimes(3)
    expect(fetchMock.mock.calls[1][0]).toBe('/api/v1/context')
    expect((fetchMock.mock.calls[2][1].headers as Headers).get('X-CSRF-Token')).toBe('fresh')
  })

  it('throws original E_CSRF without replay when refresh fails', async () => {
    setCSRFToken('stale')
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response(
        JSON.stringify({ error: { code: 'E_CSRF', message: 'csrf' } }),
        { status: 403, headers: { 'Content-Type': 'application/json' } },
      ))
      .mockResolvedValueOnce(new Response(null, { status: 500 }))
    vi.stubGlobal('fetch', fetchMock)

    await expect(api('/groups')).rejects.toMatchObject({ status: 403, code: 'E_CSRF' })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('triggers onLocked callback once on 423', async () => {
    const cb = vi.fn()
    setOnLocked(cb)
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({ error: { code: 'E_VAULT_LOCKED', message: 'locked' } }),
      { status: 423, headers: { 'Content-Type': 'application/json' } },
    )))

    await expect(api('/groups')).rejects.toMatchObject({ status: 423 })
    expect(cb).toHaveBeenCalledTimes(1)
  })

  it('triggers onLocked callback for apiRaw on 423', async () => {
    const cb = vi.fn()
    setOnLocked(cb)
    vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 423 })))

    await expect(apiRaw('/vault/export', { method: 'POST' })).rejects.toMatchObject({ status: 423 })
    expect(cb).toHaveBeenCalledTimes(1)
  })

  afterEach(() => setOnLocked(null))
})
