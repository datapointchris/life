import { test, expect } from '@playwright/test'

// Smoke tests only — rendering details (sections, DB stats, masked secrets,
// status classes, user toggles) are covered by component integration tests
// in src/views/__tests__/AdminViews.test.ts

// E2E tests run as the person, admin@icb.com, whom tests/testing.env's
// PERSON_EMAIL names. The database's initialization makes that row admin,
// because the Vue router guard checks auth.isAdmin before allowing /admin routes.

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

  test('loads system health page with sections', async ({ page }) => {
    await page.goto('/admin')
    await expect(page.locator('.admin-section').first()).toBeVisible({ timeout: 10000 })
  })

  test('navigates between all tabs', async ({ page }) => {
    await page.goto('/admin')
    await expect(page.getByTestId('admin-subnav-system')).toHaveClass(/subnav__link--active/)

    await page.getByTestId('admin-subnav-scheduler').click()
    await expect(page).toHaveTitle('Admin — Scheduler | Life')

    await page.getByTestId('admin-subnav-users').click()
    await expect(page).toHaveTitle('Admin — Users | Life')

    await page.getByTestId('admin-subnav-config').click()
    await expect(page).toHaveTitle('Admin — Config | Life')
  })

  test('opens and closes signups from the users page', async ({ page }) => {
    const open = page.getByTestId('admin-signups-toggle-option-open')
    const closed = page.getByTestId('admin-signups-toggle-option-closed')

    // `aria-checked` turns only once the PATCH answers, so asserting it first keeps `reload()` from racing the write.
    await page.goto('/admin/users')
    await open.click()
    await expect(open).toHaveAttribute('aria-checked', 'true')
    await page.reload()
    await expect(open).toHaveAttribute('aria-checked', 'true')

    await closed.click()
    await expect(closed).toHaveAttribute('aria-checked', 'true')
    await page.reload()
    await expect(closed).toHaveAttribute('aria-checked', 'true')
  })

  test('sidebar shows active state on admin pages', async ({ page }) => {
    await page.goto('/admin')
    await expect(page.locator('.nav-link--active', { hasText: 'Admin' })).toBeVisible()
  })
})
