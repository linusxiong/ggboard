import { createContext, useContext } from 'react'

/** Set by `<OverlayPresence>` (false while it plays an overlay's exit); true everywhere else. */
export const OverlayOpenContext = createContext(true)

/**
 * `isOpen` for a dialog or drawer that writes it itself: false while an enclosing `<OverlayPresence>` keeps it on screen
 * to close, true otherwise (also outside any `OverlayPresence`).
 */
export function useOverlayOpen(): boolean {
  return useContext(OverlayOpenContext)
}
