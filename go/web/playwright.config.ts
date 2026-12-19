import { defineConfig } from '@playwright/test'

const baseURL = process.env.FINSIGHT_E2E_URL || 'http://127.0.0.1:8311'
if (!/^http:\/\/(localhost|127\.0\.0\.1):[0-9]+$/.test(baseURL)) throw Error('浏览器回归只允许本机临时测试库')
export default defineConfig({
  testDir: 'tests',
  testMatch: '**/*.spec.ts',
  workers: 1,
  timeout: 45_000,
  expect: { timeout: 7_000 },
  reporter: 'line',
  use: {
    baseURL,
    actionTimeout: 6500,
    channel: process.env.PW_CHANNEL === 'chromium' ? undefined : 'chrome',
    locale: 'zh-CN',
    reducedMotion: 'reduce',
    viewport: { width: 1360, height: 920 },
    serviceWorkers: 'block',
  },
})
