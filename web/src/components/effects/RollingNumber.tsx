/**
 * A formatted amount whose digits roll to their new values. The text in the page is always the exact string; the
 * rolling strips are laid over it for the length of the animation and then removed, so nothing depends on them.
 * Digits keep their place by distance from the decimal mark: 15 → 150 adds a digit on the left.
 */
import { useLayoutEffect, useRef } from 'react'
import { prefersReducedMotion } from '@/lib/motion'

const DIGITS = '0123456789'
const DURATION = 560
/** Later digits start later: the amount settles from its largest digit to its smallest. */
const STAGGER = 45

interface Cell {
  key: string
  char: string
}

/** Splits an amount into characters, keyed by their distance from the decimal mark. */
function cellsOf(text: string): Cell[] {
  const chars = [...text]
  const joined = chars.join('')
  const fraction = /[.,]\d{1,2}(?!\d)/.exec(joined)
  const last = chars.findLastIndex((c) => DIGITS.includes(c))
  const pivot = fraction ? Array.from(joined.slice(0, fraction.index)).length : last + 1
  return chars.map((char, i) => ({ key: `${DIGITS.includes(char) ? 'd' : 's'}${i - pivot}`, char }))
}

interface RollingNumberProps {
  text: string
  /** `false` shows a new value at once (a change made from the keyboard). */
  animate?: boolean
}

/** Decorative twin of an amount: hidden from assistive technology, so put the amount itself next to it. */
export function RollingNumber({ text, animate = true }: RollingNumberProps) {
  const ref = useRef<HTMLSpanElement>(null)
  const shown = useRef(new Map<string, number>())
  const cells = cellsOf(text)

  useLayoutEffect(() => {
    const root = ref.current
    if (!root) return
    const before = shown.current
    const after = new Map<string, number>()
    let order = 0
    for (const cell of root.querySelectorAll<HTMLElement>('[data-cell]')) {
      const key = cell.dataset.cell ?? ''
      const to = DIGITS.indexOf(cell.textContent ?? '')
      if (to < 0) continue
      after.set(key, to)
      const from = before.get(key)
      if (from !== undefined && from !== to && animate && !prefersReducedMotion()) roll(cell, from, to, order)
      else settle(cell)
      order++
    }
    shown.current = after
  }, [text, animate])

  return (
    <span ref={ref} aria-hidden="true" className="fx-roll">
      {cells.map(({ key, char }) => (
        <span key={key}>
          <span data-cell={key}>{char}</span>
        </span>
      ))}
    </span>
  )
}

/** Lays a strip of digits over `cell` and moves it from `from` (or from where a running strip is) to `to`. */
function roll(cell: HTMLElement, from: number, to: number, order: number) {
  let start = -from * 10
  const running = cell.nextElementSibling
  if (running instanceof HTMLElement) {
    const y = new DOMMatrixReadOnly(getComputedStyle(running).transform).m42
    if (running.offsetHeight) start = (y / running.offsetHeight) * 100
    running.remove()
  }
  if (typeof cell.animate !== 'function') return
  const strip = document.createElement('span')
  strip.className = 'fx-strip'
  strip.dataset.to = String(to)
  strip.textContent = [...DIGITS].join('\n')
  cell.after(strip)
  cell.style.visibility = 'hidden'
  if (cell.parentElement) cell.parentElement.dataset.rolling = ''
  const animation = strip.animate(
    [{ transform: `translateY(${start}%)` }, { transform: `translateY(${-to * 10}%)` }],
    { duration: DURATION, delay: order * STAGGER, easing: 'cubic-bezier(0.23, 1, 0.32, 1)', fill: 'both' },
  )
  // A newer roll removes this strip and puts its own in place: then the digit stays covered.
  const done = () => strip.isConnected && settle(cell)
  animation.finished.then(done, done)
}

/** Takes the strip away and shows the digit itself. */
function settle(cell: HTMLElement) {
  cell.nextElementSibling?.remove()
  cell.style.visibility = ''
  if (cell.parentElement) delete cell.parentElement.dataset.rolling
}
