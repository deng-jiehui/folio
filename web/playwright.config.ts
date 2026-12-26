import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  workers: 1,
  timeout: 60000,
  expect: { timeout: 12000 },
  reporter: 'list',
  use: {
    baseURL: process.env.XNS_WEB || 'http://127.0.0.1:5173',
    viewport: { width: 1440, height: 1000 },
    locale: 'zh-CN',
    headless: process.env.XNS_HEADED !== '1',
    channel: process.env.XNS_BROWSER || undefined,
    // 不录制包含密码、令牌和签名链接的网络追踪。
    trace: 'off',
    screenshot: 'off',
  },
})
