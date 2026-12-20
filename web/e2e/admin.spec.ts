import { test, expect } from '@playwright/test'

// Smoke tests only — rendering details (job rows, masked secrets) are covered
// by component integration tests in src/views/__tests__/AdminViews.test.ts

// E2E tests run as the person, admin@icb.com, whom tests/testing.env's
// PERSON_EMAIL names. No page checks for an admin, so the sidebar always links here.

test.describe('Admin Pages', () => {
  test('API calls on the page succeed through the dev server proxy', async ({ page }) => {
    const apiErrors: string[] = []
    page.on('console', (msg) => {
      if (msg.type() === 'error' && msg.text().includes('request_')) {
        apiErrors.push(msg.text())
      }
    })

    await page.goto('/admin')
    await expect(page.locator('.admin-section').first()).toBeVisible({ timeout: 10000 })
    expect(apiErrors).toEqual([])
  })

  test('the sidebar reaches the admin pages, which open on Scheduler', async ({ page }) => {
    await page.goto('/')
    await page.locator('.nav-link', { hasText: 'Admin' }).click()

    await expect(page).toHaveTitle('Admin — Scheduler | Life')
    await expect(page.getByTestId('admin-subnav-scheduler')).toHaveClass(/subnav__link--active/)
    await expect(page.locator('.nav-link--active', { hasText: 'Admin' })).toBeVisible()
  })

  test('shows the Scheduler, Config and Design pages and no System, Users or Smoke page', async ({ page }) => {
    await page.goto('/admin')
    await expect(page.locator('h2', { hasText: 'Scheduler Jobs' })).toBeVisible({ timeout: 10000 })

    await page.getByTestId('admin-subnav-config').click()
    await expect(page).toHaveTitle('Admin — Config | Life')
    await expect(page.locator('h2', { hasText: 'Environment Configuration' })).toBeVisible()

    await page.getByTestId('admin-subnav-design').click()
    await expect(page).toHaveTitle('Admin — Design | Life')
    await expect(page.locator('.design-page')).toBeVisible()

    for (const removed of ['system', 'users', 'smoke']) {
      await expect(page.getByTestId(`admin-subnav-${removed}`)).toHaveCount(0)
    }
  })
})
