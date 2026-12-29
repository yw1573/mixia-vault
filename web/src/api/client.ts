import { getThirdToken } from '../ugos'
import { locale } from '../i18n'

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public details?: Record<string, unknown>,
  ) {
    super(message)
  }
}

let csrfToken = ''
let tokenProvider: () => Promise<string> = getThirdToken
let onLocked: (() => void) | null = null

export function setCSRFToken(token: string) { csrfToken = token }
export function setTokenProvider(fn: () => Promise<string>) { tokenProvider = fn }
export function setOnLocked(cb: (() => void) | null) { onLocked = cb }

function notifyLocked(status: number) {
  if (status === 423 && onLocked) {
    try { onLocked() } catch { /* 回调失败不影响错误抛出 */ }
  }
}

export async function authHeaders(extra: Record<string, string> = {}) {
  const headers = new Headers(extra)
  if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const ttk = await tokenProvider()
  if (ttk) headers.set('Ugreen-Ttk', ttk)
  // 让后端按当前界面语言返回错误信息（zh-CN / en-US）
  headers.set('Accept-Language', locale.value)
  return headers
}

// E_CSRF 自愈：直连重取 /context 的 csrfToken（不走 api()，避免递归）
async function refreshCSRF(): Promise<void> {
  const headers = await authHeaders()
  const res = await fetch('/api/v1/context', { headers, credentials: 'same-origin' })
  if (!res.ok) return
  const body = await res.json().catch(() => null)
  if (body?.csrfToken) setCSRFToken(body.csrfToken)
}

// 页面卸载（关闭应用窗口/关闭标签页）时尽力锁定后端会话。
// keepalive 让请求在页面销毁后继续发送；失败静默，不影响关闭流程。
export async function lockOnExit(): Promise<void> {
  try {
    const headers = await authHeaders()
    await fetch('/api/v1/vault/lock', {
      method: 'POST',
      headers,
      credentials: 'same-origin',
      keepalive: true,
    })
  } catch {
    /* 退出路径无法重试 */
  }
}

export async function apiRaw(path: string, init: RequestInit = {}) {
  const headers = await authHeaders()
  const res = await fetch(`/api/v1${path}`, { ...init, headers, credentials: 'same-origin' })
  if (!res.ok) {
    notifyLocked(res.status)
    throw new ApiError(res.status, 'E_INTERNAL', res.statusText)
  }
  return res
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  try {
    return await apiOnce<T>(path, init)
  } catch (e) {
    if (!(e instanceof ApiError && e.code === 'E_CSRF')) throw e
    setCSRFToken('')
    try { await refreshCSRF() } catch { throw e }
    if (!csrfToken) throw e
    return apiOnce<T>(path, init) // 只重放一次，避免循环
  }
}

async function apiOnce<T>(path: string, init: RequestInit): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }
  if (csrfToken) headers.set('X-CSRF-Token', csrfToken)
  const ttk = await tokenProvider()
  if (ttk) headers.set('Ugreen-Ttk', ttk)
  headers.set('Accept-Language', locale.value)

  const res = await fetch(`/api/v1${path}`, {
    ...init,
    headers,
    credentials: 'same-origin',
  })
  if (!res.ok) {
    const body = await res.json().catch(() => null)
    notifyLocked(res.status)
    throw new ApiError(
      res.status,
      body?.error?.code ?? 'E_INTERNAL',
      body?.error?.message ?? res.statusText,
      body?.error?.details,
    )
  }
  if (res.status === 204) return undefined as T
  return res.json() as Promise<T>
}
