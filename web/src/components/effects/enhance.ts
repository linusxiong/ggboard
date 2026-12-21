/**
 * Motion that a page works without. An effect is a `Mount`: it takes an element that is already complete, sets it in
 * motion and returns what undoes it. `useEnhance` loads and mounts it once the page is idle and the element is near
 * the viewport, so effects cost nothing before the first paint and a chunk that fails to load leaves the page as it is.
 */
import { type RefObject, useEffect } from 'react'
import { onIdle } from '@/lib/motion'

export type Mount = (el: HTMLElement) => () => void

/** `load` must be stable (declared outside the component); a new one, or `enabled` turning off, unmounts. */
export function useEnhance(
  ref: RefObject<HTMLElement | null>,
  load: () => Promise<Mount>,
  enabled = true,
): void {
  useEffect(() => {
    const el = ref.current
    if (!el || !enabled || typeof IntersectionObserver === 'undefined') return
    let unmounted = false
    let undo: (() => void) | undefined
    const near = new IntersectionObserver(
      (entries) => {
        if (!entries.some((entry) => entry.isIntersecting)) return
        near.disconnect()
        load().then(
          (mount) => {
            if (!unmounted) undo = mount(el)
          },
          () => undefined,
        )
      },
      { rootMargin: '400px' },
    )
    const cancel = onIdle(() => near.observe(el))
    return () => {
      unmounted = true
      cancel()
      near.disconnect()
      undo?.()
    }
  }, [ref, load, enabled])
}
