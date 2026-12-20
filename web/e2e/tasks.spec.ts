import { test, expect } from '@playwright/test'

const SUCCESS = '.flash-messages__message--success'
const ERROR = '.flash-messages__message--error'

/** Helper: open the add task modal, fill in fields, and submit */
async function createTask(page: import('@playwright/test').Page, name: string, windowDays = '15') {
  await page.getByTestId('task-add-button').click()
  await expect(page.getByTestId('task-name-input')).toBeVisible({ timeout: 5000 })
  await page.getByTestId('task-name-input').fill(name)
  await page.getByTestId('task-category-tile-Chore').click()
  await page.getByTestId('task-window-input').fill(windowDays)
  await page.getByTestId('task-window-input').press('Enter')
  await expect(page.getByTestId('task-name-input')).not.toBeVisible({ timeout: 5000 })
  await expect(page.locator(SUCCESS).first()).toBeVisible({ timeout: 5000 })
}

// Smoke tests only — interaction-heavy tests (complete, delete, snooze,
// drop, pin, drag, search) are covered by component integration tests in
// src/views/__tests__/TasksView.test.ts

test.describe('Tasks Page', () => {
  test('API calls on the page succeed through the dev server proxy', async ({ page }) => {
    const apiErrors: string[] = []
    page.on('console', (msg) => {
      if (msg.type() === 'error' && msg.text().includes('request_')) {
        apiErrors.push(msg.text())
      }
    })

    await page.goto('/tasks')
    await expect(page.getByTestId('task-info-bar')).toBeVisible({ timeout: 10000 })
    await expect(page.locator(ERROR)).not.toBeVisible()
    expect(apiErrors).toEqual([])
  })

  test('loads the page', async ({ page }) => {
    await page.goto('/tasks')
    await expect(page.getByTestId('task-info-bar')).toBeVisible()
  })

  test('navigates to outstanding tasks page', async ({ page }) => {
    await page.goto('/tasks/todo')
    await expect(page.getByTestId('task-info-bar')).toBeVisible({ timeout: 10000 })
  })

  test('navigates to completed tasks page', async ({ page }) => {
    await page.goto('/tasks/completed')
    await expect(page).toHaveTitle('Completed Tasks | Life')
  })

  test('opens add task modal and creates a task', async ({ page }) => {
    await page.goto('/tasks')
    await expect(page.getByTestId('task-info-bar')).toBeVisible({ timeout: 10000 })

    const taskName = `E2E Task ${Date.now()}`
    await createTask(page, taskName)

    await page.goto('/tasks/todo')
    await expect(page.getByTestId('task-item').filter({ hasText: taskName })).toBeVisible({ timeout: 10000 })
  })

  test('sidebar navigation to tasks works', async ({ page }) => {
    await page.goto('/tasks')
    await expect(page).toHaveTitle('Priority Tasks | Life')

    const sidebarLink = page.locator('.nav-link--active', { hasText: 'Tasks' })
    await expect(sidebarLink).toBeVisible()
  })
})
