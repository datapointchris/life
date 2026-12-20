import { test, expect } from '@playwright/test'

// Gate for all E2E tests — if the API, database, or frontend is unreachable,
// skip the entire test suite instead of waiting for every test to timeout.
// Both requests go to the stack's one origin, and the dev server sends the
// first on to the API.

test('API is reachable', async ({ request }) => {
  test.setTimeout(180_000)
  await expect(async () => {
    const response = await request.get('/api/v1/users/me')
    expect(response.ok()).toBeTruthy()
  }).toPass({ intervals: [5_000] })
})

test('frontend is serving', async ({ request }) => {
  test.setTimeout(180_000)
  await expect(async () => {
    const response = await request.get('/')
    if (!response.ok()) {
      const body = await response.text().catch(() => '(no body)')
      throw new Error(`${response.url()} returned ${response.status()}: ${body.slice(0, 200)}`)
    }
  }).toPass({ intervals: [5_000] })
})
