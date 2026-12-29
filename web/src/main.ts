import { createApp, watchEffect } from 'vue'
import { createPinia } from 'pinia'
import { router } from './router'
import { applyDocumentLang } from './i18n'
import App from './App.vue'
import './styles.css'

applyDocumentLang()
watchEffect(applyDocumentLang)

createApp(App).use(createPinia()).use(router).mount('#app')
