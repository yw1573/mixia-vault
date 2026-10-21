// null 表示尚未尝试加载；'' 表示已知无 token（非 NAS 环境），避免每次调用都重新等待
let cached: string | null = null

export async function getThirdToken(): Promise<string> {
  if (cached !== null) return cached
  let result = ''
  try {
    const core: any = await import('@ugreen-nas/core')
    const cw: any = await import('@ugreen-nas/core/cloudWindow')
    core.default.init()
    // 无 NAS 桥（如本地开发/E2E 的普通浏览器）时 useCapacity 永不返回，
    // 显式超时让其走 catch 回退为空 token，否则所有 API 调用会被挂起
    const info = await cw.default.useCapacity('getThirdToken', undefined, 3000)
    result = info?.third_token ?? ''
  } catch {
    result = ''
  }
  cached = result
  return result
}
