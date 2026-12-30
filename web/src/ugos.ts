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

// isUgreenHost 判断当前是否运行在 UGOS 宿主内：
// PC 客户端为 Electron 原生窗口（注入 __UGOS_NATIVE_CLOUD_WINDOW__），
// 浏览器桌面为独立窗口/iframe（存在 opener 或 parent 不同）。
export function isUgreenHost(): boolean {
  if (typeof window === 'undefined') return false
  if ((window as any).__UGOS_NATIVE_CLOUD_WINDOW__) return true
  if ((window as any).UGOSLauncher) return true
  try {
    if (window.parent !== window) return true
    if (window.opener) return true
  } catch {
    return true
  }
  return false
}

let hostLocalePromise: Promise<string | null> | null = null

// getHostLocale 读取 UGOS 宿主（NAS）回传的系统语言。
// CloudWindow 的 ready 动作由宿主应答 { ucVer, locale }，结果保存在 coreInfo.locale；
// 宿主也可能在稍后通过 ugos:locale-sync-parent 事件推送语言。
export function getHostLocale(): Promise<string | null> {
  if (!hostLocalePromise) {
    hostLocalePromise = (async () => {
      try {
        const core: any = await import('@ugreen-nas/core')
        const cw: any = await import('@ugreen-nas/core/cloudWindow')
        core.default.init()
        const win: any = cw.default
        // ready 已在 initCloudWindow 中发起；再次调用返回同一个待决 Promise
        if (typeof win?.ready === 'function') {
          await Promise.race([
            win.ready().catch(() => undefined),
            new Promise((r) => setTimeout(r, 1200)),
          ])
        }
        const locale = win?.coreInfo?.locale
        return typeof locale === 'string' && locale ? locale : null
      } catch {
        return null
      }
    })()
  }
  return hostLocalePromise
}
