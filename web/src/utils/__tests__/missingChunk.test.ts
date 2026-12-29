import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const mockNotify = vi.fn()
vi.mock('@/composables/useNotifications', () => ({
  useNotifications: () => ({ show: mockNotify }),
}))

import { RELOAD_GUARD_MS, RELOADED_AT_KEY, recoverFromMissingChunk } from '../missingChunk'

describe('recoverFromMissingChunk', () => {
  const assign = vi.fn()
  const originalLocation = window.location
  const target = { fullPath: '/shopping?list=2' }
  const missingChunk = new TypeError('Failed to fetch dynamically imported module: https://life.example/assets/ShoppingView-abc123.js')

  beforeEach(() => {
    assign.mockClear()
    mockNotify.mockClear()
    sessionStorage.clear()
    Object.defineProperty(window, 'location', { configurable: true, value: { assign } })
  })

  afterEach(() => {
    Object.defineProperty(window, 'location', { configurable: true, value: originalLocation })
    vi.useRealTimers()
  })

  it('loads the target address afresh when its chunk is gone', () => {
    expect(recoverFromMissingChunk(missingChunk, target)).toBe(true)
    expect(assign).toHaveBeenCalledExactlyOnceWith('/shopping?list=2')
  })

  it('leaves any other navigation error alone', () => {
    expect(recoverFromMissingChunk(new Error('guard refused'), target)).toBe(false)
    expect(assign).not.toHaveBeenCalled()
    expect(mockNotify).not.toHaveBeenCalled()
  })

  it('shows an error rather than loading again within the guard', () => {
    vi.useFakeTimers({ now: 1_000_000 })
    sessionStorage.setItem(RELOADED_AT_KEY, String(1_000_000 - RELOAD_GUARD_MS + 1))

    expect(recoverFromMissingChunk(missingChunk, target)).toBe(false)
    expect(assign).not.toHaveBeenCalled()
    expect(mockNotify).toHaveBeenCalledExactlyOnceWith(expect.any(String), 'error')
  })

  it('loads afresh again once the guard has passed', () => {
    vi.useFakeTimers({ now: 1_000_000 })
    sessionStorage.setItem(RELOADED_AT_KEY, String(1_000_000 - RELOAD_GUARD_MS - 1))

    expect(recoverFromMissingChunk(missingChunk, target)).toBe(true)
    expect(assign).toHaveBeenCalledOnce()
  })
})
