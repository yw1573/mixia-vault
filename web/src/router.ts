import { createRouter, createWebHashHistory } from 'vue-router'
import SetupView from './views/SetupView.vue'
import UnlockView from './views/UnlockView.vue'
import VaultView from './views/VaultView.vue'
import EntryView from './views/EntryView.vue'
import SettingsView from './views/SettingsView.vue'
import { useContextStore } from './stores/context'

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/vault' },
    { path: '/setup', component: SetupView },
    { path: '/unlock', component: UnlockView },
    { path: '/vault', component: VaultView },
    { path: '/vault/entry/:uuid', component: EntryView },
    { path: '/settings', component: SettingsView },
  ],
})

const publicPaths = new Set(['/', '/setup', '/unlock'])

// 首次导航前先取 /context：避免受保护页面先渲染骨架再被重定向，
// 出现"闪一下解锁后界面"。后续导航直接放行，由各页面自行守卫。
let contextLoaded = false

router.beforeEach(async (to) => {
  if (contextLoaded || publicPaths.has(to.path)) return true

  const context = useContextStore()
  try {
    await context.load()
  } catch {
    return true // 读取失败时放行，由目标页展示错误
  }
  contextLoaded = true

  if (!context.vault.exists) return '/setup'
  if (!context.vault.unlocked) return '/unlock'
  return true
})
