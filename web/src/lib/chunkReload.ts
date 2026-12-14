/**
 * Recovery from a chunk that cannot be loaded: after a deploy, a tab running the older build asks for hashed files
 * that no longer exist. An error page would not help (its retry asks for the same file), a reload of the same URL
 * does. `reloadOnce` guards against a loop: the same URL reloaded within the last 30 s (a real outage, a broken
 * deploy) or no sessionStorage → no reload, the normal error page shows. Offline → no reload either.
 *
 * Dependency-free: the router's error component and the app's error boundary use it (entry).
 */
import { documentNav } from './build'

/** Same URL reloaded again within this window → show the error instead. */
export const RELOAD_WINDOW_MS = 30_000
const KEY = 'gg-chunk-reload'

/**
 * Chrome, Firefox and Safari's messages for a dynamic `import()` that failed, and Vite's for a stylesheet of the
 * chunk that failed (`vite:preloadError`).
 */
const MESSAGES = [
  'Failed to fetch dynamically imported module',
  'error loading dynamically imported module',
  'Importing a module script failed',
  'Unable to preload CSS for',
]

export function isChunkLoadError(error: unknown): boolean {
  const message =
    typeof error === 'object' && error !== null && 'message' in error ? String(error.message) : ''
  return MESSAGES.some((m) => message.startsWith(m))
}

let reloading = false

/** True once a reload has been started (the page is about to go). */
export const isReloading = () => reloading

/** Reloads the current URL unless the guard says no (`before` runs just before). True when the page is reloading. */
export function reloadOnce(before?: () => void, now = Date.now()): boolean {
  if (reloading) return true
  if (!navigator.onLine) return false
  const url = location.href
  try {
    const last = JSON.parse(sessionStorage.getItem(KEY) ?? 'null') as { url?: unknown; at?: unknown } | null
    if (last?.url === url && typeof last.at === 'number' && Math.abs(now - last.at) < RELOAD_WINDOW_MS)
      return false
    sessionStorage.setItem(KEY, JSON.stringify({ url, at: now }))
  } catch {
    return false // no record, no loop guard
  }
  reloading = true
  before?.()
  documentNav.reload()
  return true
}

/**
 * `vite:preloadError`: a chunk (or its stylesheet) failed while `navigating` loads a page → reload it once and keep
 * Vite from throwing. Otherwise (a hover preload) the error goes on to whoever imported the chunk.
 */
export function recoverPreloadError(event: Event, navigating: boolean, before?: () => void) {
  if (navigating && reloadOnce(before)) event.preventDefault()
}

/** @internal tests */
export function resetReload() {
  reloading = false
}
