import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { documentNav } from './build'
import {
  isChunkLoadError,
  isReloading,
  RELOAD_WINDOW_MS,
  recoverPreloadError,
  reloadOnce,
  resetReload,
} from './chunkReload'

describe('isChunkLoadError', () => {
  it.each([
    // Chrome / Edge
    'Failed to fetch dynamically imported module: https://panel.example.com/assets/settings-AbCd1234.js',
    // Firefox
    'error loading dynamically imported module: https://panel.example.com/assets/settings-AbCd1234.js',
    // Safari
    'Importing a module script failed.',
    // Vite: the chunk's stylesheet
    'Unable to preload CSS for /assets/settings-AbCd1234.css',
  ])('recognises %s', (message) => {
    expect(isChunkLoadError(new TypeError(message))).toBe(true)
    expect(isChunkLoadError({ message })).toBe(true)
  })

  it.each([
    new Error('Network error'),
    new TypeError("Cannot read properties of undefined (reading 'default')"),
    new Error('request failed: Failed to fetch dynamically imported module'),
    'Failed to fetch dynamically imported module',
    null,
    undefined,
  ])('ignores %s', (error) => {
    expect(isChunkLoadError(error)).toBe(false)
  })
})

describe('reloadOnce', () => {
  const now = Date.parse('2026-12-13T10:00:00Z')
  let reload: ReturnType<typeof vi.spyOn>
  beforeEach(() => {
    resetReload()
    reload = vi.spyOn(documentNav, 'reload').mockImplementation(() => undefined)
  })
  afterEach(() => resetReload())

  it('reloads once, then not again for the same URL within 30 s', () => {
    const before = vi.fn()
    expect(reloadOnce(before, now)).toBe(true)
    expect(before).toHaveBeenCalledOnce()
    expect(reload).toHaveBeenCalledOnce()
    expect(isReloading()).toBe(true)
    // Still the same page (the reload is under way): nothing new.
    expect(reloadOnce(undefined, now + 10)).toBe(true)
    expect(reload).toHaveBeenCalledOnce()

    // The reloaded page fails again: no loop, the error shows.
    resetReload()
    const after = vi.fn()
    expect(reloadOnce(after, now + RELOAD_WINDOW_MS - 1)).toBe(false)
    expect(after).not.toHaveBeenCalled()
    expect(reload).toHaveBeenCalledOnce()
    expect(isReloading()).toBe(false)
  })

  it('reloads again after the window, or for another URL', () => {
    expect(reloadOnce(undefined, now)).toBe(true)
    resetReload()
    expect(reloadOnce(undefined, now + RELOAD_WINDOW_MS)).toBe(true)
    resetReload()
    history.replaceState(null, '', '/elsewhere')
    try {
      expect(reloadOnce(undefined, now + RELOAD_WINDOW_MS + 1)).toBe(true)
    } finally {
      history.replaceState(null, '', '/')
    }
    expect(reload).toHaveBeenCalledTimes(3)
  })

  it('does not reload offline or without sessionStorage (no loop guard)', () => {
    const online = vi.spyOn(navigator, 'onLine', 'get').mockReturnValue(false)
    expect(reloadOnce(undefined, now)).toBe(false)
    online.mockRestore()
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('quota', 'QuotaExceededError')
    })
    expect(reloadOnce(undefined, now)).toBe(false)
    expect(reload).not.toHaveBeenCalled()
  })

  it('vite:preloadError: reloads and keeps Vite from throwing only while a navigation loads', () => {
    const hover = new Event('vite:preloadError', { cancelable: true })
    recoverPreloadError(hover, false)
    expect(hover.defaultPrevented).toBe(false)
    expect(reload).not.toHaveBeenCalled()

    const navigating = new Event('vite:preloadError', { cancelable: true })
    recoverPreloadError(navigating, true)
    expect(navigating.defaultPrevented).toBe(true)
    expect(reload).toHaveBeenCalledOnce()

    // Guard says no: the error goes on to the error component.
    resetReload()
    const again = new Event('vite:preloadError', { cancelable: true })
    recoverPreloadError(again, true)
    expect(again.defaultPrevented).toBe(false)
  })
})
