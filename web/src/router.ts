import { createRouter, createWebHashHistory } from 'vue-router'
import SetupView from './views/SetupView.vue'
import UnlockView from './views/UnlockView.vue'
import VaultView from './views/VaultView.vue'
import EntryView from './views/EntryView.vue'
import SettingsView from './views/SettingsView.vue'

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
