import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { copyWithAutoClear } from './clipboard'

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
