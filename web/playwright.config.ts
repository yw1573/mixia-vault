import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  timeout: 60_000,
  use: {
    baseURL: 'http://127.0.0.1:5173',
    // 固定浏览器语言，避免依赖本机系统语言；mixia.spec 断言中文界面
    locale: 'zh-CN',
    trace: 'on-first-retry',
    // E2E 模拟网关注入的真实身份头（后端只接受 Ugreen-User-ID，无调试头后门）；
    // spec 内用 test.use 覆盖为运行级唯一 uid 做数据隔离
    extraHTTPHeaders: { 'Ugreen-User-ID': 'e2e-user' },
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
