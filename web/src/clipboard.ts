export async function copyWithAutoClear(text: string, seconds: number): Promise<void> {
  if (!navigator.clipboard) throw new Error('当前环境不支持剪贴板')
  await navigator.clipboard.writeText(text)
  window.setTimeout(async () => {
    try {
      const current = await navigator.clipboard.readText()
      if (current === text) await navigator.clipboard.writeText('')
    } catch {
      // 浏览器拒绝读取时无法判断，保留用户剪贴板，不覆盖
    }
  }, Math.max(3, Math.min(60, seconds)) * 1000)
}
