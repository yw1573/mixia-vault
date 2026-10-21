let cached = ''

export async function getThirdToken(): Promise<string> {
  if (cached) return cached
  try {
    const core: any = await import('@ugreen-nas/core')
    const cw: any = await import('@ugreen-nas/core/cloudWindow')
    core.default.init()
    const info = await cw.default.useCapacity('getThirdToken')
    cached = info?.third_token ?? ''
  } catch {
    cached = ''
  }
  return cached
}
