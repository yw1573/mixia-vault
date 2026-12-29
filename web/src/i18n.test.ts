import { describe, expect, it } from 'vitest'
import { detectLocale, locale, messages, setLocale, t } from './i18n'

describe('i18n', () => {
  it('has the same message keys in zh-CN and en-US', () => {
    const zhKeys = Object.keys(messages['zh-CN']).sort()
    const enKeys = Object.keys(messages['en-US']).sort()
    expect(enKeys).toEqual(zhKeys)
    for (const key of zhKeys) {
      expect(messages['zh-CN'][key as keyof typeof messages['zh-CN']]).not.toBe('')
      expect(messages['en-US'][key as keyof typeof messages['en-US']]).not.toBe('')
    }
  })

  it('interpolates params', () => {
    setLocale('zh-CN')
    expect(t('vault.count', { count: 3 })).toBe('共 3 条')
    setLocale('en-US')
    expect(t('vault.count', { count: 3 })).toBe('3 items')
  })

  it('setLocale switches t() immediately', () => {
    setLocale('en-US')
    expect(t('unlock.title')).toBe('Unlock Vault')
    expect(locale.value).toBe('en-US')
    setLocale('zh-CN')
    expect(t('unlock.title')).toBe('解锁密码库')
    expect(locale.value).toBe('zh-CN')
  })

  it('detects locale: zh* → zh-CN, others → en-US', () => {
    // jsdom 默认 navigator.language 为 en-US；且 localStorage 不可用时回退浏览器语言
    expect(detectLocale()).toMatch(/^(zh-CN|en-US)$/)
    const original = navigator.language
    try {
      Object.defineProperty(navigator, 'language', { value: 'zh-CN', configurable: true })
      expect(detectLocale()).toBe('zh-CN')
      Object.defineProperty(navigator, 'language', { value: 'fr-FR', configurable: true })
      expect(detectLocale()).toBe('en-US')
    } finally {
      Object.defineProperty(navigator, 'language', { value: original, configurable: true })
    }
  })
})
