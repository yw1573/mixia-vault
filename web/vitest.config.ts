import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  // vite 8(rolldown) 与 vitest 内嵌 vite 的 Plugin 类型不兼容，运行时无影响
  plugins: [vue() as any],
  // exclude e2e/（Playwright spec），否则 Vitest 会误收集并解析 @playwright/test
  test: { environment: 'jsdom', globals: true, exclude: ['node_modules/**', 'dist/**', 'e2e/**'] },
})
