import { t } from './i18n'

let lastCopied = ''

export async function copyWithAutoClear(text: string, seconds: number): Promise<void> {
  if (!navigator.clipboard) throw new Error(t('clipboard.unsupported'))
  await navigator.clipboard.writeText(text)
  lastCopied = text
  window.setTimeout(async () => {
    try {
      const current = await navigator.clipboard.readText()
      if (current === text) await navigator.clipboard.writeText('')
    } catch {
      // 浏览器拒绝读取时无法判断，保留用户剪贴板，不覆盖
    }
  }, Math.max(3, Math.min(60, seconds)) * 1000)
}

// 锁定/离场时的尽力清除：仍是我们复制的内容才清空；读失败不覆盖；无论结果都忘掉记录
export async function clearIfMatched(): Promise<void> {
  if (!navigator.clipboard || !lastCopied) return
  const copied = lastCopied
  lastCopied = ''
  try {
    const current = await navigator.clipboard.readText()
    if (current === copied) await navigator.clipboard.writeText('')
  } catch {
    // 浏览器拒绝读取时无法判断，保留用户剪贴板，不覆盖
  }
}
