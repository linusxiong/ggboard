/**
 * Hero background `particles`: a lattice of dots that scatter from the pointer and spring back; a press sends a wave
 * through them. It starts as a CSS pattern (`[data-lattice]`, landing.css) and the canvas draws the same dots at the same
 * places, so the hand-over is invisible. It moves only in answer to the visitor, apart from one wave at the start, and
 * not at all with reduced motion.
 */
import type { Mount } from './enhance'
import { createStage } from './stage'

/** Distance between dots and their radius: the same numbers as the CSS pattern. */
export const PITCH = 24
const DOT = 1.3
/** Reach of the pointer in CSS pixels. */
const REACH = 150
const PUSH = 7600
const STIFFNESS = 130
/** Under-damped on purpose (critical would be 22.8): the dots swing back past their place once. */
const DAMPING = 11
const WAVE_SPEED = 820
const WAVE_WIDTH = 70

interface Wave {
  x: number
  y: number
  radius: number
  strength: number
}

export const mountLattice: Mount = (host) => {
  const area = host.closest<HTMLElement>('section') ?? host
  const reduced = matchMedia('(prefers-reduced-motion: reduce)')
  let count = 0
  let home: Float32Array = new Float32Array()
  let offset: Float32Array = new Float32Array()
  let speed: Float32Array = new Float32Array()
  let reach = 0
  const waves: Wave[] = []
  const pointer = { x: 0, y: 0, active: false }

  function advance(dt: number): boolean {
    let moving = false
    for (const wave of waves) wave.radius += WAVE_SPEED * dt
    while (waves[0] && waves[0].radius > reach) waves.shift()
    if (waves.length > 0) moving = true
    for (let i = 0; i < count; i++) {
      const ix = i * 2
      const iy = ix + 1
      let ax = -STIFFNESS * offset[ix]! - DAMPING * speed[ix]!
      let ay = -STIFFNESS * offset[iy]! - DAMPING * speed[iy]!
      const x = home[ix]! + offset[ix]!
      const y = home[iy]! + offset[iy]!
      if (pointer.active) {
        const dx = x - pointer.x
        const dy = y - pointer.y
        const d2 = dx * dx + dy * dy
        if (d2 < REACH * REACH) {
          const d = Math.sqrt(d2) || 1
          const force = (PUSH * (1 - d / REACH) ** 2) / d
          ax += dx * force
          ay += dy * force
        }
      }
      for (const wave of waves) {
        const dx = home[ix]! - wave.x
        const dy = home[iy]! - wave.y
        const d = Math.sqrt(dx * dx + dy * dy) || 1
        const near = 1 - Math.abs(d - wave.radius) / WAVE_WIDTH
        if (near > 0) {
          const force = (near * wave.strength * (1 - wave.radius / reach)) / d
          ax += dx * force
          ay += dy * force
        }
      }
      speed[ix]! += ax * dt
      speed[iy]! += ay * dt
      offset[ix]! += speed[ix]! * dt
      offset[iy]! += speed[iy]! * dt
      // Under a pointer that rests, the dots come to rest too.
      if (!moving && Math.abs(speed[ix]!) + Math.abs(speed[iy]!) > 0.4) moving = true
    }
    return moving
  }

  const stage = createStage(host, {
    colors: { dot: '--lattice-dot', light: '--globe-light' },
    resize(width, height) {
      const cols = Math.ceil(width / PITCH)
      const rows = Math.ceil(height / PITCH)
      count = cols * rows
      home = new Float32Array(count * 2)
      for (let i = 0; i < count; i++) {
        home[i * 2] = ((i % cols) + 0.5) * PITCH
        home[i * 2 + 1] = (Math.floor(i / cols) + 0.5) * PITCH
      }
      offset = new Float32Array(count * 2)
      speed = new Float32Array(count * 2)
      reach = Math.hypot(width, height)
    },
    draw(ctx, dt, colors) {
      let moving = false
      for (let left = dt; left > 0; left -= 1 / 90) moving = advance(Math.min(left, 1 / 90))
      // Dots at rest, then four strengths of accent colour by how far a dot has been pushed.
      const paths = Array.from({ length: 5 }, () => new Path2D())
      for (let i = 0; i < count; i++) {
        const dx = offset[i * 2]!
        const dy = offset[i * 2 + 1]!
        const x = home[i * 2]! + dx
        const y = home[i * 2 + 1]! + dy
        const push = Math.abs(dx) + Math.abs(dy)
        const path = paths[push < 1.5 ? 0 : 1 + Math.min(3, Math.floor(push / 7))]!
        const r = DOT + Math.min(push, 28) * 0.032
        path.moveTo(x + r, y)
        path.arc(x, y, r, 0, 7)
      }
      paths.forEach((path, i) => {
        ctx.fillStyle = (i ? colors.light : colors.dot) ?? ''
        ctx.globalAlpha = i ? 0.4 + i * 0.15 : 1
        ctx.fill(path)
      })
      ctx.globalAlpha = 1
      return moving
    },
  })
  if (!stage) return () => undefined
  host.dataset.live = ''

  const wave = (x: number, y: number, strength: number) => {
    if (reduced.matches) return
    if (waves.length < 4) waves.push({ x, y, radius: 0, strength })
    stage.wake()
  }
  const place = (e: PointerEvent) => {
    const box = host.getBoundingClientRect()
    pointer.x = e.clientX - box.left
    pointer.y = e.clientY - box.top
  }
  const onMove = (e: PointerEvent) => {
    if (reduced.matches) return
    place(e)
    pointer.active = true
    stage.wake()
  }
  const onDown = (e: PointerEvent) => {
    place(e)
    wave(pointer.x, pointer.y, 3400)
  }
  const onLeave = () => {
    pointer.active = false
    stage.wake()
  }
  // A finger that starts to scroll ends in `pointercancel`: nothing here prevents the gesture.
  const onUp = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse') onLeave()
  }
  area.addEventListener('pointermove', onMove)
  area.addEventListener('pointerdown', onDown)
  area.addEventListener('pointerleave', onLeave)
  area.addEventListener('pointercancel', onLeave)
  area.addEventListener('pointerup', onUp)
  // Once half of it can be seen: the wave is over within a second.
  const seen = new IntersectionObserver(
    (entries) => {
      if (!entries.some((entry) => entry.isIntersecting)) return
      seen.disconnect()
      wave(host.offsetWidth / 2, host.offsetHeight * 0.45, 2200)
    },
    { threshold: 0.5 },
  )
  seen.observe(host)

  return () => {
    seen.disconnect()
    stage.destroy()
    delete host.dataset.live
    area.removeEventListener('pointermove', onMove)
    area.removeEventListener('pointerdown', onDown)
    area.removeEventListener('pointerleave', onLeave)
    area.removeEventListener('pointercancel', onLeave)
    area.removeEventListener('pointerup', onUp)
  }
}
