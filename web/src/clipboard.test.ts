import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearIfMatched, copyWithAutoClear } from './clipboard'

describe('copyWithAutoClear', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('clears only when clipboard still matches', async () => {
    let current = ''
    vi.stubGlobal('navigator', {
      clipboard: {
        writeText: vi.fn(async (v: string) => { current = v }),
        readText: vi.fn(async () => current),
      },
    })
    await copyWithAutoClear('secret', 10)
    expect(current).toBe('secret')
    await vi.advanceTimersByTimeAsync(10_000)
    expect(current).toBe('')
  })

  it('leaves clipboard alone when read fails', async () => {
    let current = ''
    vi.stubGlobal('navigator', {
      clipboard: {
        writeText: vi.fn(async (v: string) => { current = v }),
        readText: vi.fn(async () => { throw new Error('denied') }),
      },
    })
    await copyWithAutoClear('secret', 10)
    await vi.advanceTimersByTimeAsync(10_000)
    expect(current).toBe('secret')
  })
})

describe('clearIfMatched', () => {
  afterEach(() => vi.useRealTimers())

  it('clears clipboard when it still matches last copied text', async () => {
    vi.useFakeTimers()
    let current = ''
    vi.stubGlobal('navigator', {
      clipboard: {
        writeText: vi.fn(async (v: string) => { current = v }),
        readText: vi.fn(async () => current),
      },
    })
    await copyWithAutoClear('secret', 10)
    await clearIfMatched()
    expect(current).toBe('')
  })

  it('leaves clipboard alone when user copied something else', async () => {
    vi.useFakeTimers()
    let current = ''
    vi.stubGlobal('navigator', {
      clipboard: {
        writeText: vi.fn(async (v: string) => { current = v }),
        readText: vi.fn(async () => current),
      },
    })
    await copyWithAutoClear('secret', 10)
    current = 'other'
    await clearIfMatched()
    expect(current).toBe('other')
  })

  it('does not overwrite when read fails and forgets last copied text', async () => {
    vi.useFakeTimers()
    let current = ''
    let failRead = true
    vi.stubGlobal('navigator', {
      clipboard: {
        writeText: vi.fn(async (v: string) => { current = v }),
        readText: vi.fn(async () => {
          if (failRead) throw new Error('denied')
          return current
        }),
      },
    })
    await copyWithAutoClear('secret', 10)
    await clearIfMatched()
    expect(current).toBe('secret')
    // lastCopied 已清空：读取恢复后再次调用也不再清除
    failRead = false
    await clearIfMatched()
    expect(current).toBe('secret')
  })
})
