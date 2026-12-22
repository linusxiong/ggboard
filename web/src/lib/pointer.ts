/**
 * Sends the rest of a pointer's events to `el`. False when the pointer is already gone (its press was cancelled before
 * the handler ran): `setPointerCapture` throws then, and no `pointerup` will follow, so a drag must not start.
 */
export function capturePointer(el: Element, pointerId: number): boolean {
  try {
    el.setPointerCapture(pointerId)
    return true
  } catch {
    return false
  }
}
