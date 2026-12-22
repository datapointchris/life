import { test, expect } from '@playwright/test'
import { PROJECTS_APP_URL } from '../src/components/sidebarLinks'

// Projects live in the projects app at its own host. No component test covers
// this, because the link is one attribute. The old address's redirect is the
// web image's, and tests/web/test_caddyfile_routes.py checks it.

test.describe('Projects', () => {
  test('the sidebar link leaves for the projects app', async ({ page }) => {
    await page.goto('/tasks')
    await expect(page.getByTestId('sidebar-/projects')).toHaveAttribute('href', PROJECTS_APP_URL)
  })
})
