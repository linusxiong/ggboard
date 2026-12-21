/**
 * The visitor's choice to stop motion that runs by itself (WCAG 2.2.2). One switch for the whole page, remembered in
 * this browser; every animation that loops on its own follows it, whichever button was pressed.
 */
import { useSyncExternalStore } from 'react'

const KEY = 'gg-motion'
const listeners = new Set<() => void>()

function read(): boolean {
  try {
    return globalThis.localStorage?.getItem(KEY) === 'paused'
  } catch {
    return false
  }
}

let paused = read()

export const isPaused = (): boolean => paused

export function setPaused(next: boolean): void {
  paused = next
  try {
    if (next) localStorage.setItem(KEY, 'paused')
    else localStorage.removeItem(KEY)
  } catch {
    /* private mode: the choice lasts for this page */
  }
  for (const listener of listeners) listener()
}

export function onPausedChange(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export const usePaused = (): boolean => useSyncExternalStore(onPausedChange, isPaused, () => false)
