import { getThirdToken } from '../ugos'

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message)
  }
}

let csrfToken = ''
let tokenProvider: () => Promise<string> = getThirdToken

export function setCSRFToken(token: string) { csrfToken = token }
export function setTokenProvider(fn: () => Promise<string>) { tokenProvider = fn }

export async function authHeaders(extra: Record<string, string> = {}) {
  const headers = new Headers(extra)
  if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const ttk = await tokenProvider()
  if (ttk) headers.set('Ugreen-Ttk', ttk)
  return headers
}

export async function apiRaw(path: string, init: RequestInit = {}) {
  const headers = await authHeaders()
  const res = await fetch(`/api/v1${path}`, { ...init, headers, credentials: 'same-origin' })
  if (!res.ok) throw new ApiError(res.status, 'E_INTERNAL', res.statusText)
  return res
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const ttk = await tokenProvider()
  if (ttk) headers.set('Ugreen-Ttk', ttk)

  const res = await fetch(`/api/v1${path}`, {
    ...init,
    headers,
    credentials: 'same-origin',
  })
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    throw new ApiError(
      res.status,
      body?.error?.code ?? 'E_INTERNAL',
      body?.error?.message ?? res.statusText,
    )
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}
