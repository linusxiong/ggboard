/**
 * Pieces that answer a mouse: cards that lean towards it (`mountTilt`), a dock whose tiles grow near it (`mountDock`)
 * and a button that is drawn to it (`mountMagnet`). All follow through springs, run only while something is unsettled,
 * stay off with reduced motion and ignore touch and pen, so they never sit between a finger and the page.
 */
import type { Mount } from './enhance'
import { type Spring, spring, step } from './spring'

const mouse = matchMedia('(hover: hover) and (pointer: fine) and (prefers-reduced-motion: no-preference)')

/** Runs `frame` until it returns false. */
function loop(frame: (dt: number) => boolean) {
  let id = 0
  let last = 0
  const tick = (now: number) => {
    id = 0
    const dt = last ? Math.min((now - last) / 1000, 0.05) : 1 / 60
    last = now
    if (frame(dt)) id = requestAnimationFrame(tick)
    else last = 0
  }
  return {
    start() {
      if (!id) id = requestAnimationFrame(tick)
    },
    stop() {
      cancelAnimationFrame(id)
      id = 0
      last = 0
    },
  }
}

interface Card {
  el: HTMLElement
  glow: HTMLElement | null
  x: Spring
  y: Spring
  lift: Spring
}

/** Degrees at the edge of a card. */
const LEAN = 5

/** Tilt and a light under the pointer for every `[data-tilt]` in `root`, with its `[data-glow]` child as the light. */
export const mountTilt: Mount = (root) => {
  if (!mouse.matches) return () => undefined
  const cards = new Map<HTMLElement, Card>()
  let current: Card | null = null

  const run = loop((dt) => {
    let moving = false
    for (const [el, card] of cards) {
      const a = step(card.x, dt, 170, 17)
      const b = step(card.y, dt, 170, 17)
      const c = step(card.lift, dt, 170, 20)
      if (!a && !b && !c && card !== current) {
        // At rest: hand the element back untouched, without a layer of its own.
        el.style.transform = ''
        cards.delete(el)
        continue
      }
      moving ||= a || b || c
      el.style.transform = `perspective(900px) rotateX(${card.x.value}deg) rotateY(${card.y.value}deg) translateZ(${card.lift.value}px)`
    }
    return moving
  })

  const release = () => {
    if (!current) return
    current.x.target = 0
    current.y.target = 0
    current.lift.target = 0
    current = null
    run.start()
  }
  const onMove = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse' || !mouse.matches) return
    const el = e.target instanceof Element ? e.target.closest<HTMLElement>('[data-tilt]') : null
    if (el !== current?.el) release()
    if (!el) return
    // The untilted box: measuring the card itself would feed its own lean back into the angle.
    const box = (el.parentElement ?? el).getBoundingClientRect()
    let card = cards.get(el)
    if (!card) {
      card = { el, glow: el.querySelector('[data-glow]'), x: spring(), y: spring(), lift: spring() }
      cards.set(el, card)
    }
    current = card
    const px = Math.max(0, Math.min(1, (e.clientX - box.left) / box.width))
    const py = Math.max(0, Math.min(1, (e.clientY - box.top) / box.height))
    card.x.target = (0.5 - py) * 2 * LEAN
    card.y.target = (px - 0.5) * 2 * LEAN
    card.lift.target = 10
    if (card.glow) card.glow.style.transform = `translate(${px * box.width}px, ${py * box.height}px)`
    run.start()
  }
  root.addEventListener('pointermove', onMove)
  root.addEventListener('pointerleave', release)
  return () => {
    run.stop()
    for (const el of cards.keys()) el.style.transform = ''
    root.removeEventListener('pointermove', onMove)
    root.removeEventListener('pointerleave', release)
  }
}

/** Reach of the pointer along the dock and the extra size of the tile right under it. */
const DOCK_REACH = 150
const DOCK_GROW = 0.42

/** The `[data-dock]` children of `root` grow near the pointer and push their neighbours aside, row by row. */
export const mountDock: Mount = (root) => {
  if (!mouse.matches) return () => undefined
  const tiles = [...root.querySelectorAll<HTMLElement>('[data-dock]')].map((el) => ({
    el,
    x: 0,
    y: 0,
    width: 0,
    grow: spring(),
    shift: spring(),
  }))
  let inside = false

  const measure = () => {
    const base = root.getBoundingClientRect()
    for (const tile of tiles) {
      // offset* ignores the transforms this effect sets.
      tile.width = tile.el.offsetWidth
      tile.x = tile.el.offsetLeft + tile.width / 2
      tile.y = tile.el.offsetTop + tile.el.offsetHeight / 2
    }
    return base
  }
  const run = loop((dt) => {
    let moving = false
    for (const tile of tiles) {
      const a = step(tile.grow, dt, 260, 24)
      const b = step(tile.shift, dt, 260, 24, 0.01)
      moving ||= a || b
      const settled = !inside && !a && !b
      tile.el.style.transform = settled
        ? ''
        : `translate(${tile.shift.value}px, ${-tile.grow.value * 22}px) scale(${1 + tile.grow.value})`
    }
    return moving
  })
  const onMove = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse' || !mouse.matches) return
    inside = true
    const base = measure()
    const px = e.clientX - base.left
    const py = e.clientY - base.top
    for (const tile of tiles) {
      const near = Math.max(0, 1 - Math.hypot(px - tile.x, (py - tile.y) * 1.6) / DOCK_REACH)
      tile.grow.target = DOCK_GROW * Math.sin((near * Math.PI) / 2) ** 2
    }
    for (const tile of tiles) {
      // Each grown tile takes half its extra width on both sides, so tiles left of it move left and vice versa.
      let shift = 0
      for (const other of tiles) {
        if (other === tile || Math.abs(other.y - tile.y) > 4) continue
        shift += (Math.sign(tile.x - other.x) * other.width * other.grow.target) / 2
      }
      tile.shift.target = shift
    }
    run.start()
  }
  const onLeave = () => {
    inside = false
    for (const tile of tiles) {
      tile.grow.target = 0
      tile.shift.target = 0
    }
    run.start()
  }
  root.addEventListener('pointermove', onMove)
  root.addEventListener('pointerleave', onLeave)
  return () => {
    run.stop()
    for (const { el } of tiles) el.style.transform = ''
    root.removeEventListener('pointermove', onMove)
    root.removeEventListener('pointerleave', onLeave)
  }
}

/** Moves `[data-magnet]` towards a pointer that is near it, and lets it spring back. */
export const mountMagnet: Mount = (root) => {
  const target = root.querySelector<HTMLElement>('[data-magnet]')
  if (!target || !mouse.matches) return () => undefined
  const x = spring()
  const y = spring()
  const run = loop((dt) => {
    const a = step(x, dt, 180, 14, 0.01)
    const b = step(y, dt, 180, 14, 0.01)
    target.style.transform = a || b || x.value || y.value ? `translate(${x.value}px, ${y.value}px)` : ''
    return a || b
  })
  const onMove = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse' || !mouse.matches) return
    const box = target.getBoundingClientRect()
    const dx = e.clientX - (box.left + box.width / 2 - x.value)
    const dy = e.clientY - (box.top + box.height / 2 - y.value)
    const pull = Math.max(0, 1 - Math.hypot(dx / (box.width / 2 + 90), dy / (box.height / 2 + 90)))
    x.target = dx * 0.28 * pull
    y.target = dy * 0.34 * pull
    run.start()
  }
  const onLeave = () => {
    x.target = 0
    y.target = 0
    run.start()
  }
  root.addEventListener('pointermove', onMove)
  root.addEventListener('pointerleave', onLeave)
  return () => {
    run.stop()
    target.style.transform = ''
    root.removeEventListener('pointermove', onMove)
    root.removeEventListener('pointerleave', onLeave)
  }
}
