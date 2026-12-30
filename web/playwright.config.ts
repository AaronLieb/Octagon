import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: 'e2e',
  testMatch: '*.e2e.ts',
  globalSetup: './e2e/global-setup.ts',
  // The tests share one fake start.gg and one API port.
  workers: 1,
  fullyParallel: false,
  retries: 0,
  timeout: 60_000,
  expect: { timeout: 10_000, toHaveScreenshot: { animations: 'disabled', caret: 'hide', maxDiffPixelRatio: 0.002 } },
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  // Screenshots are only compared where they were made: fonts render differently on other systems.
  ignoreSnapshots: process.platform !== 'darwin',
  snapshotPathTemplate: '{testDir}/screenshots/{arg}{ext}',
  use: {
    ...devices['Desktop Chrome'],
    viewport: { width: 1400, height: 900 },
    deviceScaleFactor: 1,
    colorScheme: 'dark',
    timezoneId: 'America/Los_Angeles',
    locale: 'en-US',
    trace: 'retain-on-failure',
  },
  projects: [{ name: 'chromium' }],
});
