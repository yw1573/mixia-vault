import { afterEach, describe, expect, it } from 'vitest'
import { clearHostLocale, detectLocale, locale, messages, setHostLocale, setLocale, t } from './i18n'

describe('i18n', () => {
  afterEach(() => {
    setLocale('auto')
    clearHostLocale()
  })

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

  it('宿主语言在"跟随系统"偏好下生效', () => {
    setLocale('auto')
    setHostLocale('en-US')
    expect(locale.value).toBe('en-US')
    expect(t('unlock.title')).toBe('Unlock Vault')

    setHostLocale('zh-CN')
    expect(locale.value).toBe('zh-CN')
    expect(t('unlock.title')).toBe('解锁密码库')
  })

  it('用户显式选择优先于宿主语言', () => {
    setHostLocale('en-US')
    setLocale('zh-CN')
    expect(locale.value).toBe('zh-CN')

    setLocale('auto')
    expect(locale.value).toBe('en-US')
  })

  it('不支持的语言回退英语', () => {
    setLocale('auto')
    setHostLocale('fr-FR')
    expect(locale.value).toBe('en-US')
  })

  it('detectLocale: zh* → zh-CN, others → en-US', () => {
    const original = navigator.language
    try {
      setLocale('auto')
      clearHostLocale()
      Object.defineProperty(navigator, 'language', { value: 'zh-CN', configurable: true })
      expect(detectLocale()).toBe('zh-CN')
      Object.defineProperty(navigator, 'language', { value: 'fr-FR', configurable: true })
      expect(detectLocale()).toBe('en-US')
    } finally {
      Object.defineProperty(navigator, 'language', { value: original, configurable: true })
    }
  })
})
