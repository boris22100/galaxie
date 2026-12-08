import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  timeout: 30_000,
  retries: 1,
  use: {
    baseURL: process.env.GALAXIE_BASE_URL || '[http://127.0.0.1:8010](http://127.0.0.1:8010)',
    headless: true,
    trace: 'on-first-retry',
  },
});
