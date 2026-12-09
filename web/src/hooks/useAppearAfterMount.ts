import { useCallback } from 'react'

/**
 * Ref callback for a list whose later additions should animate in (a sent reply in a ticket thread) while the items it
 * opened with simply show. Sets `data-live` once the list's first frame has been painted; app.css `.gg-appear` gives the
 * children of a live list an `@starting-style` entrance, which only an element styled for the first time runs.
 *
 * Two frames: a callback from the first `requestAnimationFrame` still runs before that frame's style pass, so the
 * opening items would pick up the entrance too.
 */
export function useAppearAfterMount<T extends HTMLElement>() {
  return useCallback((node: T | null) => {
    if (!node) return
    let frame = requestAnimationFrame(() => {
      frame = requestAnimationFrame(() => node.setAttribute('data-live', ''))
    })
    return () => cancelAnimationFrame(frame)
  }, [])
}
