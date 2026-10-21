import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  use: {
    baseURL: 'http://127.0.0.1:5173',
    trace: 'on-first-retry',
    // 开发身份：后端 DEV_INSECURE_HEADERS=true 时信任 X-Debug-User-ID；
    // spec 内用 test.use 覆盖为运行级唯一 uid 做数据隔离
    extraHTTPHeaders: { 'X-Debug-User-ID': 'e2e-user' },
  },
  projects: [
    {
      name: 'chromium',
      // 本机 Chrome 作为 Chromium 系真实浏览器（网络下载 playwright chromium 过慢）
      use: { ...devices['Desktop Chrome'], channel: 'chrome' },
    },
  ],
  webServer: [
    {
      // 后端在仓库根（web/ 的上一级）；.e2e-data 相对后端 cwd 即仓库根
      command: 'go run ./cmd/mixiavault',
      cwd: '..',
      port: 31573,
      timeout: 180_000, // go run 首次编译慢
      env: {
        DEV_INSECURE_HEADERS: 'true',
        UGAPP_DATA_DIR: '.e2e-data',
        COOKIE_SECURE: 'false',
        IDLE_TIMEOUT_SECONDS: '600',
      },
      reuseExistingServer: !process.env.CI,
    },
    {
      // vite 默认只绑 IPv6 ::1，baseURL 用 127.0.0.1 会拒连；显式绑 IPv4
      command: 'npm run dev -- --host 127.0.0.1',
      port: 5173,
      timeout: 180_000,
      reuseExistingServer: !process.env.CI,
    },
  ],
})
