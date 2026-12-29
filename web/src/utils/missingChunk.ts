import { useNotifications } from '@/composables/useNotifications'

// Each page is a chunk named by a hash of its content, and the web image serves
// only its own release's chunks. A tab still running an older release asks for a
// name the server no longer holds, so the import fails and the navigation goes
// nowhere. Loading the target address afresh fetches the page and chunks of the
// release the server runs. The same recovery covers a chunk request that the
// edge redirects to its login once the session expires, which the browser
// refuses as a cross-origin script.
const CHUNK_LOAD_FAILURES = [
  /Failed to fetch dynamically imported module/i, // Chromium
  /error loading dynamically imported module/i, // Firefox
  /Importing a module script failed/i, // Safari
  /Unable to preload CSS/i, // Vite, for a chunk's stylesheet
  /Loading (chunk|CSS chunk) \S+ failed/i,
  /Cross-origin/i,
]

// A fresh load that fails again would reload forever, so a second failure within
// this long tells the person instead.
export const RELOAD_GUARD_MS = 60_000
export const RELOADED_AT_KEY = 'missingChunkReloadedAt'

export const MISSING_CHUNK_MESSAGE =
  'This page could not load its code, because the server runs a different release than this tab. Reload the page.'

export function isChunkLoadFailure(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error)
  return CHUNK_LOAD_FAILURES.some((pattern) => pattern.test(message))
}

/**
 * The router's onError handler. It loads the target address afresh once for a
 * failed chunk import, and returns whether it did.
 */
export function recoverFromMissingChunk(error: unknown, to: { fullPath: string }): boolean {
  if (!isChunkLoadFailure(error)) return false

  const reloadedAt = Number(sessionStorage.getItem(RELOADED_AT_KEY))
  const now = Date.now()
  if (!reloadedAt || now - reloadedAt > RELOAD_GUARD_MS) {
    sessionStorage.setItem(RELOADED_AT_KEY, String(now))
    window.location.assign(to.fullPath)
    return true
  }
  useNotifications().show(MISSING_CHUNK_MESSAGE, 'error')
  return false
}
