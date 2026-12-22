/**
 * Entrance on scroll for every `[data-reveal]` inside an element: it settles over a short distance as it comes into
 * view, once. Elements that share a `[data-reveal-group]` follow each other, and `[data-depth]` parts inside travel
 * further than the element they belong to.
 *
 * On arrival it gets `data-play`, for CSS to start something of its own; whoever does removes it again.
 *
 * Nothing is ever hidden. Until an element comes into view it only sits a little lower than its place, so whatever way
 * a visitor gets there (a link to a section, the End key, find in page, a restored scroll position, a fast fling), in
 * print and in a capture of the whole page, the content is there, at worst while it still moves.
 */
import type { Mount } from './enhance'

const RISE = 26
const DEPTH = 54
const DURATION = 700
/** Delays within a group: gaps shrink, and a long list does not keep its last items waiting. */
const DELAYS = [0, 70, 130, 180, 220, 250]
/** When an element looks arrived: the curve has covered most of the way. */
const SETTLED = 160

export const mountReveal: Mount = (root) => {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return () => undefined
  const held = new Map<Element, { delay: number; moves: Animation[] }>()

  const hold = (el: Element) => {
    const group = el.closest('[data-reveal-group]')
    const order = group ? [...group.querySelectorAll('[data-reveal]')].indexOf(el) : 0
    const delay = DELAYS[order] ?? DELAYS.at(-1)!
    const from = (node: Element, distance: number) => {
      const animation = node.animate([{ translate: `0 ${distance}px` }, { translate: '0 0' }], {
        duration: DURATION,
        delay,
        easing: 'cubic-bezier(0.23, 1, 0.32, 1)',
        fill: 'backwards',
      })
      animation.pause()
      return animation
    }
    held.set(el, {
      delay,
      moves: [from(el, RISE), ...[...el.querySelectorAll('[data-depth]')].map((n) => from(n, DEPTH))],
    })
  }
  const play = (el: Element) => {
    enter.unobserve(el)
    const item = held.get(el)
    if (!item) return
    held.delete(el)
    for (const animation of item.moves) animation.play()
    setTimeout(() => el.setAttribute('data-play', ''), item.delay + SETTLED)
  }
  /** Puts it in its place without a performance. */
  const place = (el: Element) => {
    enter.unobserve(el)
    for (const animation of held.get(el)?.moves ?? []) animation.cancel()
    held.delete(el)
  }

  const enter = new IntersectionObserver((entries) => {
    for (const { isIntersecting, boundingClientRect, target } of entries) {
      if (isIntersecting) play(target)
      // Passed at speed: it is above the viewport now.
      else if (boundingClientRect.bottom < 0) place(target)
    }
  })

  const waiting = [...root.querySelectorAll('[data-reveal]')].filter(
    (el) => el.getBoundingClientRect().top >= innerHeight,
  )
  for (const el of waiting) {
    hold(el)
    enter.observe(el)
  }

  const placeAll = () => {
    for (const el of held.keys()) place(el)
  }
  addEventListener('beforeprint', placeAll)
  return () => {
    enter.disconnect()
    placeAll()
    removeEventListener('beforeprint', placeAll)
  }
}
