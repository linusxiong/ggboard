/**
 * Entrance on scroll for every `[data-reveal]` inside an element: a short rise with a fade, once. Elements that share
 * a `[data-reveal-group]` follow each other.
 *
 * Nothing is hidden by CSS. An element is made transparent only while it is still below the viewport, by an animation
 * this module holds at its first frame, so content is there without JavaScript, when this chunk does not load, for a
 * crawler and in print. What is already on screen when the effect starts is left alone.
 */
import type { Mount } from './enhance'

const RISE = 22
const DURATION = 620
/** Delays within a group: gaps shrink, and a long list does not keep its last items waiting. */
const DELAYS = [0, 70, 130, 180, 220, 250]

export const mountReveal: Mount = (root) => {
  const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches
  const held = new Map<Element, Animation>()

  const hold = (el: Element) => {
    const group = el.closest('[data-reveal-group]')
    const order = group ? [...group.querySelectorAll('[data-reveal]')].indexOf(el) : 0
    const animation = el.animate(
      reduced
        ? [{ opacity: 0 }, { opacity: 1 }]
        : [
            { opacity: 0, translate: `0 ${RISE}px` },
            { opacity: 1, translate: '0 0' },
          ],
      {
        duration: reduced ? 240 : DURATION,
        delay: reduced ? 0 : (DELAYS[order] ?? DELAYS.at(-1)),
        easing: 'cubic-bezier(0.23, 1, 0.32, 1)',
        fill: 'backwards',
      },
    )
    animation.pause()
    held.set(el, animation)
    animation.finished.then(
      () => held.delete(el),
      () => held.delete(el),
    )
  }
  const release = (el: Element) => {
    enter.unobserve(el)
    held.get(el)?.play()
    // For motion inside the element that belongs to its entrance (an icon drawing itself).
    el.setAttribute('data-seen', '')
  }

  const enter = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        // Passed at speed (an anchor link, the End key): show it without a performance.
        if (entry.isIntersecting) release(entry.target)
        else if (entry.boundingClientRect.bottom < 0) show(entry.target)
      }
    },
    { rootMargin: '0px 0px -8% 0px' },
  )
  const show = (el: Element) => {
    enter.unobserve(el)
    held.get(el)?.cancel()
  }

  for (const el of root.querySelectorAll('[data-reveal]')) {
    if (el.getBoundingClientRect().top < innerHeight) continue
    hold(el)
    enter.observe(el)
  }

  // Focus can reach an element before the scroll does, and paper has no scroll at all.
  const onFocus = (e: FocusEvent) => {
    for (const el of held.keys()) if (e.target instanceof Node && el.contains(e.target)) show(el)
  }
  const showAll = () => {
    for (const el of held.keys()) show(el)
  }
  root.addEventListener('focusin', onFocus)
  addEventListener('beforeprint', showAll)
  return () => {
    enter.disconnect()
    showAll()
    root.removeEventListener('focusin', onFocus)
    removeEventListener('beforeprint', showAll)
  }
}
