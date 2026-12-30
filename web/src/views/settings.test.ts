import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setCSRFToken, setTokenProvider } from '../api/client'
import { setDialogApi } from '../dialog'
import { setLocale } from '../i18n'
import SettingsView from './SettingsView.vue'

const contextBody = {
  user: { id: 'u1', name: 'alice', type: 'users' },
  vault: { exists: true, unlocked: true, entryCount: 0, groupCount: 0 },
  csrfToken: 'csrf-1',
  idleTimeoutSeconds: 600,
}

function stubFetch(idle: number) {
  const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
    if (url === '/api/v1/context') {
      return new Response(JSON.stringify(contextBody), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    }
    if (url === '/api/v1/settings') {
      const method = init?.method ?? 'GET'
      if (method === 'GET') {
        return new Response(JSON.stringify({ idleTimeoutSeconds: idle }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      const body = JSON.parse(String(init?.body ?? '{}')) as { idleTimeoutSeconds: number }
      return new Response(JSON.stringify({ idleTimeoutSeconds: body.idleTimeoutSeconds }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    }
    if (url === '/api/v1/groups') {
      return new Response(JSON.stringify({
        groups: [
          { uuid: 'root-1', name: 'Root', iconId: 0 },
          { uuid: 'g-work', name: 'Work', parentUuid: 'root-1', iconId: 0 },
        ],
      }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    }
    if (url.startsWith('/api/v1/export/csv')) {
      return new Response('Group,Title\n', {
        status: 200,
        headers: { 'Content-Type': 'text/csv', 'Content-Disposition': 'attachment; filename="vault.csv"' },
      })
    }
    if (url.startsWith('/api/v1/import/csv')) {
      return new Response(JSON.stringify({ imported: 2, skipped: 1, failed: 0, createdGroups: 1 }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    }
    return new Response('{}', { status: 404 })
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

// jsdom 未实现下载相关 API，替换为无副作用桩
function stubDownload() {
  Object.defineProperty(URL, 'createObjectURL', { value: vi.fn(() => 'blob:mock'), configurable: true })
  Object.defineProperty(URL, 'revokeObjectURL', { value: vi.fn(), configurable: true })
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
}

function mountView() {
  return mount(SettingsView, { global: { plugins: [createPinia()], stubs: ['router-link'] } })
}

function saveButton(wrapper: ReturnType<typeof mountView>) {
  return wrapper.findAll('button').find((b) => b.text() === '保存')!
}

describe('SettingsView idle timeout', () => {
  beforeEach(() => {
    setLocale('zh-CN')
    setCSRFToken('csrf-1')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
  })

  it('loads current value and saves a new one', async () => {
    const fetchMock = stubFetch(600)
    const wrapper = mountView()

    await vi.waitFor(() => {
      expect((wrapper.find('[data-testid="idle-seconds"]').element as HTMLInputElement).value).toBe('600')
    })

    await wrapper.find('[data-testid="idle-seconds"]').setValue(900)
    await saveButton(wrapper).trigger('click')

    await vi.waitFor(() => {
      const put = fetchMock.mock.calls.find((c) => (c[1] as RequestInit | undefined)?.method === 'PUT')
      expect(put).toBeTruthy()
      expect(JSON.parse(String((put![1] as RequestInit).body))).toEqual({ idleTimeoutSeconds: 900 })
    })
  })

  it('rejects out-of-range value without sending PUT', async () => {
    const fetchMock = stubFetch(600)
    const wrapper = mountView()

    await vi.waitFor(() => {
      expect((wrapper.find('[data-testid="idle-seconds"]').element as HTMLInputElement).value).toBe('600')
    })

    await wrapper.find('[data-testid="idle-seconds"]').setValue(10)
    await saveButton(wrapper).trigger('click')

    expect(wrapper.text()).toContain('请输入 30 到 86400 之间的整数')
    expect(fetchMock.mock.calls.some((c) => (c[1] as RequestInit | undefined)?.method === 'PUT')).toBe(false)
  })
})

describe('SettingsView CSV', () => {
  let confirmMock: ReturnType<typeof vi.fn>

  beforeEach(() => {
    setLocale('zh-CN')
    setCSRFToken('csrf-1')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    stubDownload()
    confirmMock = vi.fn(async () => true)
    setDialogApi({ prompt: async () => null, confirm: confirmMock })
  })

  afterEach(() => setDialogApi(null))

  it('shows the CSV plaintext warning inline in red parentheses next to the checkbox', async () => {
    setLocale('zh-CN')
    stubFetch(600)
    const wrapper = mountView()
    await vi.waitFor(() => expect(wrapper.find('.csv-warning').exists()).toBe(true))
    expect(wrapper.find('.csv-warning').text()).toBe('（CSV 为未加密格式，包含密码时将导出明文，请妥善保管。）')
    expect(wrapper.text()).not.toContain('CSV 为未加密格式，包含密码时将导出明文，请妥善保管。\n')
  })

  it('exports CSV with includePassword=1 after confirmation', async () => {
    const fetchMock = stubFetch(600)
    const wrapper = mountView()

    await wrapper.find('[data-testid="include-password"]').setValue(true)
    const exportButton = wrapper.findAll('button').find((b) => b.text() === '导出 CSV')!
    await exportButton.trigger('click')

    await vi.waitFor(() => {
      const call = fetchMock.mock.calls.find((c) => String(c[0]).startsWith('/api/v1/export/csv'))
      expect(call).toBeTruthy()
      expect(String(call![0])).toBe('/api/v1/export/csv?includePassword=1')
    })
    expect(confirmMock).toHaveBeenCalledWith({
      title: '导出 CSV',
      message: '导出的 CSV 包含明文密码，请妥善保管。继续？',
      danger: true,
      confirmText: '继续导出',
    })
  })

  it('does not export when confirmation is cancelled', async () => {
    confirmMock.mockResolvedValue(false)
    const fetchMock = stubFetch(600)
    const wrapper = mountView()

    await wrapper.find('[data-testid="include-password"]').setValue(true)
    const exportButton = wrapper.findAll('button').find((b) => b.text() === '导出 CSV')!
    await exportButton.trigger('click')

    await vi.waitFor(() => expect(confirmMock).toHaveBeenCalled())
    expect(fetchMock.mock.calls.some((c) => String(c[0]).startsWith('/api/v1/export/csv'))).toBe(false)
  })

  it('imports CSV with selected strategy and file body', async () => {
    const fetchMock = stubFetch(600)
    const wrapper = mountView()

    await vi.waitFor(() => {
      expect(fetchMock.mock.calls.some((c) => String(c[0]) === '/api/v1/groups')).toBe(true)
    })

    const csv = 'Group,Title,Username,Password\nRoot,Example,alice,secret\n'
    const file = new File([csv], 'entries.csv', { type: 'text/csv' })
    const input = wrapper.find('[data-testid="import-file"]')
    Object.defineProperty(input.element, 'files', { value: [file], configurable: true })
    await input.trigger('change')

    await wrapper.find('[data-testid="import-strategy"]').setValue('overwrite')
    await wrapper.find('[data-testid="import-csv"]').trigger('click')

    await vi.waitFor(() => {
      const call = fetchMock.mock.calls.find((c) => String(c[0]).startsWith('/api/v1/import/csv'))
      expect(call).toBeTruthy()
      expect(String(call![0])).toContain('strategy=overwrite')
      expect((call![1] as RequestInit).body).toBe(csv)
    })
    await vi.waitFor(() => {
      expect(wrapper.text()).toContain('已导入 2 条，跳过 1 条，失败 0 条，新建分组 1 个')
    })
  })
})

describe('SettingsView clipboard', () => {
  beforeEach(() => {
    setLocale('zh-CN')
    setCSRFToken('csrf-1')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
    stubFetch(600)
  })

  it('rejects out-of-range copy timeout and saves a valid value with feedback', async () => {
    const wrapper = mountView()
    await vi.waitFor(() => {
      expect((wrapper.find('[data-testid="copy-seconds"]').element as HTMLInputElement).value).toBe('10')
    })

    await wrapper.find('[data-testid="copy-seconds"]').setValue(100)
    await wrapper.find('[data-testid="save-copy-seconds"]').trigger('click')
    expect(wrapper.text()).toContain('请输入 3 到 60 之间的整数')

    await wrapper.find('[data-testid="copy-seconds"]').setValue(45)
    await wrapper.find('[data-testid="save-copy-seconds"]').trigger('click')
    expect(wrapper.text()).toContain('已保存')
    expect(wrapper.text()).not.toContain('请输入 3 到 60 之间的整数')
  })
})

describe('SettingsView language', () => {
  beforeEach(() => {
    setLocale('zh-CN')
    setCSRFToken('csrf-1')
    setTokenProvider(async () => '')
    vi.unstubAllGlobals()
    stubFetch(600)
  })

  it('switches UI language immediately without reload', async () => {
    const wrapper = mountView()
    await vi.waitFor(() => expect(wrapper.find('[data-testid="locale-select"]').exists()).toBe(true))
    expect(wrapper.text()).toContain('空闲自动锁定秒数')

    await wrapper.find('[data-testid="locale-select"]').setValue('en-US')
    await vi.waitFor(() => {
      expect(wrapper.text()).toContain('Idle auto-lock (seconds)')
      expect(wrapper.text()).toContain('Danger Zone')
    })
    expect(wrapper.text()).not.toContain('空闲自动锁定秒数')
  })
})
