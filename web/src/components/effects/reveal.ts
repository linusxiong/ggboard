/**
 * Entrance on scroll for every `[data-reveal]` inside an element: it settles over a short distance once enough of it is
 * in view to be seen moving. Elements of a `[data-reveal-group]` that arrive together follow each other, and
 * `[data-depth]` parts inside travel further than the element they belong to.
 *
 * On arrival it gets `data-play`, for CSS to start something of its own; whoever does removes it again.
 *
 * Nothing is ever hidden. Until an element comes into view it only sits a little lower than its place, so whatever way
 * a visitor gets there (a link to a section, the End key, find in page, a restored scroll position, a fast fling), in
 * print and in a capture of the whole page, the content is there, at worst while it still moves.
 */
import type { Mount } from './enhance'

const RISE = 40
const DEPTH = 72
const DURATION = 700
/**
 * How far above the lower edge of the viewport the top of an element has to be. At the edge itself the movement is over
 * before there is anything to see. Less than the space under the last section, so every element gets there.
 */
const LINE = 80
/** Delays for those that arrive together: gaps shrink, and a long list does not keep its last items waiting. */
const DELAYS = [0, 70, 130, 180, 220, 250]
/** When an element looks arrived: the curve has covered most of the way. */
const SETTLED = 160

export const mountReveal: Mount = (root) => {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return () => undefined
  const held = new Map<Element, Animation[]>()

  const hold = (el: Element) => {
    const from = (node: Element, distance: number) => {
      const animation = node.animate([{ translate: `0 ${distance}px` }, { translate: '0 0' }], {
        duration: DURATION,
        easing: 'cubic-bezier(0.23, 1, 0.32, 1)',
        fill: 'backwards',
      })
      animation.pause()
      return animation
    }
    held.set(el, [from(el, RISE), ...[...el.querySelectorAll('[data-depth]')].map((n) => from(n, DEPTH))])
  }
  const play = (el: Element, order: number) => {
    enter.unobserve(el)
    const moves = held.get(el)
    if (!moves) return
    held.delete(el)
    const delay = DELAYS[order] ?? DELAYS.at(-1)!
    for (const animation of moves) {
      animation.effect?.updateTiming({ delay })
      animation.play()
    }
    setTimeout(() => el.setAttribute('data-play', ''), delay + SETTLED)
  }
  /** Puts it in its place without a performance. */
  const place = (el: Element) => {
    enter.unobserve(el)
    for (const animation of held.get(el) ?? []) animation.cancel()
    held.delete(el)
  }

  const enter = new IntersectionObserver(
    (entries) => {
      // Counted per arrival, not per list: a row that comes in alone does not wait for the rows before it.
      const arrived = new Map<Element | null, number>()
      for (const { isIntersecting, boundingClientRect, target } of entries) {
        if (isIntersecting) {
          const group = target.closest('[data-reveal-group]')
          const order = group ? (arrived.get(group) ?? 0) : 0
          arrived.set(group, order + 1)
          play(target, order)
        }
        // Passed at speed: it is above the viewport now.
        else if (boundingClientRect.bottom < 0) place(target)
      }
    },
    { rootMargin: `0px 0px -${LINE}px` },
  )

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
