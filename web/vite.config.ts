import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { UgosViteBuilder } from '@ugreen-nas/builder-open'

const builder = new UgosViteBuilder({
  windowConfig: { width: 1200, height: 800 },
  getIgnoreFolder: (patterns: unknown) => patterns,
})

export default defineConfig({
  base: './',
  plugins: [vue(), ...(builder.pluginEntry() as any)],
  server: {
    proxy: { '/api': 'http://127.0.0.1:31573' },
  },
})
