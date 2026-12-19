import { defineConfig } from '@playwright/test'

const port = 7421
export default defineConfig({
  testDir: './tests',
  timeout: 35000,
  workers: 2,
  use: {
    actionTimeout: 6000,
    baseURL: 'http://127.0.0.1:' + port,
    channel: process.env.PW_CHANNEL || 'chrome',
    screenshot: 'only-on-failure',
    reducedMotion: 'reduce',
    locale: 'zh-CN',
  },
  webServer: {
    command: 'npm run preview -- --port ' + port + ' --strictPort',
    url: 'http://127.0.0.1:' + port,
    reuseExistingServer: false,
  },
})
