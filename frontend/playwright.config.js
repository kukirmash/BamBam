import { defineConfig } from '@playwright/test'
export default defineConfig({
  testDir: 'tests',
  timeout: 60000,
  use: { baseURL: process.env.WEB_URL || 'http://127.0.0.1:5186', actionTimeout: 5000 },
  reporter: 'line',
})
