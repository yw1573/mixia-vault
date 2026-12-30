import { createApp, watchEffect } from 'vue'
import { createPinia } from 'pinia'
import { router } from './router'
import { applyDocumentLang, setHostLocale } from './i18n'
import { getHostLocale, isUgreenHost } from './ugos'
import App from './App.vue'
import './styles.css'

watchEffect(applyDocumentLang)

// 界面语言以 NAS（宿主）系统语言为准：浏览器 navigator.language 反映的是访问端
// 电脑的语言，在 PC 客户端场景与 NAS 实际语言无关。宿主语言晚到时即时切换界面。
async function bootstrap() {
  // 宿主也可能通过事件推送系统语言（浏览器桌面场景）
  window.addEventListener('ugos:locale-sync-parent', (e: Event) => {
    const detail = (e as CustomEvent<{ locale?: string }>).detail
    if (detail?.locale) setHostLocale(detail.locale)
  })
  if (isUgreenHost()) {
    // 先取宿主语言再挂载，避免首屏用访问端语言闪一下再切回来
    const lang = await Promise.race([
      getHostLocale(),
      new Promise<null>((r) => setTimeout(r, 800)),
    ])
    if (lang) setHostLocale(lang)
  }
  applyDocumentLang()
  createApp(App).use(createPinia()).use(router).mount('#app')
}

void bootstrap()
