import { defineConfig, devices } from '@playwright/test'

/**
 * Playwright E2E tests for life Vue frontend.
 *
 * Tests run against the real frontend + API + database (Docker-based).
 * Sequential execution to maintain consistent database state.
 *
 * LIFE_WEB_STACK_URL is the origin of the stack under test, whose Vite dev
 * server serves the page and proxies the API's paths with the edge secret. So
 * the suite reaches the pages and the API on that one origin, as a browser
 * does in production. `./ops/lifeops test e2e` runs the suite inside this
 * checkout's test stack, in its web container, and sets it there.
 */

const baseURL = process.env.LIFE_WEB_STACK_URL
if (!baseURL) {
  throw new Error('LIFE_WEB_STACK_URL names the stack the suite drives. Run it with: ./ops/lifeops test e2e')
}

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  workers: 1,
  reporter: [['list'], ['json', { outputFile: '../.test-reports/playwright-report.json' }]],
  timeout: 20000,
  maxFailures: 3,

  use: {
    baseURL,
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
  },

  projects: [
    {
      name: 'setup',
      testMatch: /global\.setup\.ts/,
      retries: 0,
    },
    {
      name: 'chromium',
      use: { ...devices['Desktop Chrome'] },
      dependencies: ['setup'],
    },
    {
      // Pixel 7 runs on Chromium, so phone size and touch need no second browser.
      name: 'phone',
      use: { ...devices['Pixel 7'] },
      testMatch: /(shell|shopping|today)\.spec\.ts/,
      dependencies: ['setup'],
    },
  ],
})
