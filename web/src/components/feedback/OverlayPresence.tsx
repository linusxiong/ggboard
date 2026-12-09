/**
 * Keeps a dialog or drawer on screen while it closes.
 *
 * Overlays here are often mounted only while something is selected (`{user ? <UserDrawer isOpen …/> : null}`), so
 * clearing the selection unmounted them at once and cut React Aria's exit (the dialog's fade, the sheet sliding back
 * down): they vanished in one frame. `<OverlayPresence>` renders its child from the last value for a moment after the
 * value clears, with `isOpen` false, so the exit plays; then it unmounts as before, and the child's state resets.
 *
 *   <OverlayPresence value={selected}>
 *     {(user, isOpen) => <UserDrawer key={user.id} user={user} isOpen={isOpen} onClose={() => setSelected(null)} />}
 *   </OverlayPresence>
 *
 * A child that writes `isOpen` itself reads it with `useOverlayOpen()` (`./overlayOpen`) instead.
 * A new value replaces the shown one at once, as before (the next queued confirmation, another row); one that opens it
 * again while it is still closing gets a fresh child, so no state carries over.
 */
import { Fragment, type ReactNode, useEffect, useState } from 'react'
import { OverlayOpenContext } from './overlayOpen'

/** Longer than any overlay exit here: HeroUI dialogs 100 ms, phone sheets and drawers 200 ms. */
export const OVERLAY_EXIT_MS = 300

export function OverlayPresence<T>({
  value,
  children,
}: {
  /** What the overlay shows; `null` / `undefined` closes it. */
  value: T | null | undefined
  children: (value: T, isOpen: boolean) => ReactNode
}) {
  const isOpen = value !== null && value !== undefined
  const [last, setLast] = useState<T | null>(isOpen ? value : null)
  // Remember the latest value during render (not in an effect), so the closing frame still has it.
  if (isOpen && value !== last) setLast(value)
  // Every opening gets a fresh child, as when closing unmounted it: one that opens while the last is still closing
  // must not inherit that one's state (ProfileTabs: a rename dialog, then a duplicate kept the rename's form).
  const [opening, setOpening] = useState({ open: isOpen, count: 0 })
  if (isOpen !== opening.open) setOpening({ open: isOpen, count: opening.count + (isOpen ? 1 : 0) })

  useEffect(() => {
    if (isOpen) return
    const timer = window.setTimeout(() => setLast(null), OVERLAY_EXIT_MS)
    return () => window.clearTimeout(timer)
  }, [isOpen])

  const shown = isOpen ? value : last
  if (shown === null) return null
  return (
    <OverlayOpenContext value={isOpen}>
      <Fragment key={opening.count}>{children(shown, isOpen)}</Fragment>
    </OverlayOpenContext>
  )
}
