/**
 * Hero background `network`: a dotted globe rising over the lower edge, with light travelling along arcs between
 * places. Drawn over a CSS sphere (`[data-globe]`, landing.css) that is part of the first paint and gives it its
 * position and size, so the live version only adds dots and arcs. A mouse turns it; touch is left to scrolling.
 * Paused or with reduced motion it shows its dots and places and stands still.
 *
 * Land comes from Natural Earth's 1:110m outline (public domain), sampled on a 96 × 48 grid of latitude and longitude:
 * one bit per cell, row by row from the north-west.
 */
import type { Mount } from './enhance'
import { spring, step } from './spring'
import { createStage, isStill } from './stage'

const COLS = 96
const ROWS = 48
const LAND =
  'AAAAAAAAAAAAAAAAAAAAAAOAAAAAAAAAAAAD///wCgAAQAAAAABn5//gCACAfAQAAAH38H/AAAIH/8cAD//5/D+AB8H/////3///3j4wH///////D//+HBgAf///////Bh//HgAAO/////wwAAf/34ADP/////hgAAP//4AB//////wAAAH//sAB//////gAAAH/+AAD3xv///YAAAH/8AAHL/v//+QAAAD/8AAD4P///3gAAAB/4AAH9v///4AAAAA8IAAH//v//wAAAAA8AAAP/77//wAAAAAMkAAf/98efAAAAAAHgAAf//4ceIAAAAAAwAAf//gMOIAAAAAAXwAP//wIAUAAAAAAH8AH//gAAQAAAAAAH+AAP/AANwAAAAAAP/gAP+AAFxgAAAAAP/4AH+AACAYAAAAAH/4AH+AAAIEAAAAAH/wAH+AAABAAAAAAD/wAH8gAAH4AAAAAB/gAH8gAAf8AAAAAB/AAD4gAA/+AAAAAB+AAD4AAA/+AAAAAB8AABwAAAf+AAAAAD4AAAAAAAA8AAAAADwAAAAAAAAICAAAADgAAAAAAAAAEAAAADAAAAAAAAAAAAAAADAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA'

/** Latitude and longitude of the places arcs run between: large cities, spread over the visible half. */
const PLACES = [
  [35.7, 139.7],
  [37.6, 127],
  [22.3, 114.2],
  [1.35, 103.8],
  [19.1, 72.9],
  [25.2, 55.3],
  [50.1, 8.7],
  [51.5, -0.1],
  [40.4, -3.7],
  [59.3, 18.1],
  [41, 29],
  [40.7, -74],
  [34, -118.2],
  [47.6, -122.3],
  [41.9, -87.6],
  [19.4, -99.1],
  [-23.5, -46.6],
  [30, 31.2],
  [6.5, 3.4],
  [-33.9, 151.2],
] as const

const RAD = Math.PI / 180
/** Distance between dots in CSS pixels. */
const GAP = 11
/** Latitude facing the viewer. South of the equator, so the rim is at 62° N and the busy latitudes fill the cap. */
const TILT = -28 * RAD
/** Radians per second: one turn in about two and a half minutes. */
const DRIFT = 0.042
const ARCS = 8
const SEGMENTS = 26
/** Brightness steps from the rim to the front; dots of one step share one path. */
const SHADES = 5

type Vec = [number, number, number]

const toVec = (lat: number, lon: number): Vec => [
  Math.cos(lat) * Math.sin(lon),
  Math.sin(lat),
  Math.cos(lat) * Math.cos(lon),
]

/** Land dots on the unit sphere, evenly spaced (Fibonacci lattice). */
function landDots(radius: number): Float32Array {
  const bits = atob(LAND)
  const total = Math.min(34_000, Math.round((4 * Math.PI * radius * radius) / (GAP * GAP)))
  const out: number[] = []
  const golden = Math.PI * (3 - Math.sqrt(5))
  for (let i = 0; i < total; i++) {
    const y = 1 - ((i + 0.5) / total) * 2
    const lon = (i * golden) % (2 * Math.PI)
    const row = Math.min(ROWS - 1, Math.floor(((90 - Math.asin(y) / RAD) / 180) * ROWS))
    const col = Math.floor((((lon / RAD + 180) % 360) / 360) * COLS)
    const cell = row * COLS + col
    if (!((bits.charCodeAt(cell >> 3) >> (7 - (cell & 7))) & 1)) continue
    const r = Math.sqrt(1 - y * y)
    out.push(r * Math.sin(lon), y, r * Math.cos(lon))
  }
  return Float32Array.from(out)
}

interface Arc {
  points: Vec[]
  age: number
  duration: number
}

/** A great circle between two places, lifted off the surface in the middle. */
function arcBetween(a: Vec, b: Vec): Vec[] {
  const angle = Math.acos(Math.max(-1, Math.min(1, a[0] * b[0] + a[1] * b[1] + a[2] * b[2])))
  const sin = Math.sin(angle)
  return Array.from({ length: SEGMENTS + 1 }, (_, i) => {
    const t = i / SEGMENTS
    const p = Math.sin((1 - t) * angle) / sin
    const q = Math.sin(t * angle) / sin
    const lift = 1 + Math.sin(Math.PI * t) * Math.min(0.11, angle * 0.13)
    return [(a[0] * p + b[0] * q) * lift, (a[1] * p + b[1] * q) * lift, (a[2] * p + b[2] * q) * lift] as Vec
  })
}

const clamp01 = (v: number) => (v < 0 ? 0 : v > 1 ? 1 : v)
const smooth = (v: number) => v * v * (3 - 2 * v)
const easeInOut = (v: number) => (v < 0.5 ? 4 * v * v * v : 1 - (-2 * v + 2) ** 3 / 2)

export const mountGlobe: Mount = (host) => {
  const sphere = host.querySelector<HTMLElement>('[data-globe]')
  const area = host.closest<HTMLElement>('section') ?? host
  if (!sphere) return () => undefined

  const places = PLACES.map(([lat, lon]) => toVec(lat * RAD, lon * RAD))
  let dots: Float32Array = new Float32Array()
  let radius = 0
  let cx = 0
  let cy = 0
  let floor = 0
  /** Seconds since it went live; one that stands still starts with its entrance behind it. */
  let clock = isStill() ? 3 : 0
  let pace = 0
  let nextArc = 0.7
  // East Asia faces the viewer first.
  let turn = -100 * RAD
  let spin = 0
  const arcs: Arc[] = []
  const yaw = spring()
  const pitch = spring()

  // Rotation for the current frame, applied to unit vectors: about the axis, then towards the viewer.
  let sinT = 0
  let cosT = 1
  let sinP = 0
  let cosP = 1
  const view = ([x, y, z]: Vec): Vec => {
    const x1 = x * cosT + z * sinT
    const z1 = z * cosT - x * sinT
    return [x1, y * cosP - z1 * sinP, y * sinP + z1 * cosP]
  }
  const shown = (v: Vec) => v[2] > 0.12 && cy - v[1] * radius < floor

  function addArc() {
    const front = places.filter((p) => shown(view(p)))
    const a = front[Math.floor(Math.random() * front.length)]
    if (!a) return
    const partners = front.filter((b) => {
      const dot = a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
      return b !== a && dot < 0.97 && dot > -0.1
    })
    const b = partners[Math.floor(Math.random() * partners.length)]
    if (b) arcs.push({ points: arcBetween(a, b), age: 0, duration: 1.5 + Math.random() * 0.7 })
  }

  const stage = createStage(host, {
    ambient: true,
    calm: true,
    colors: { dot: '--globe-dot', light: '--globe-light', core: '--globe-core' },
    resize() {
      const size = sphere.offsetWidth / 2
      cx = sphere.offsetLeft + size
      cy = sphere.offsetTop + size
      floor = host.offsetHeight
      if (Math.abs(size - radius) > 1) {
        radius = size
        dots = landDots(radius)
      }
    },
    draw(ctx, dt, colors) {
      clock += dt
      // Starts from rest: the still sphere of the first paint picks up speed.
      pace = Math.min(1, pace + dt / 2.5)
      turn += (DRIFT * smooth(pace) + spin) * dt
      spin *= Math.exp(-dt * 2.4)
      step(yaw, dt, 30, 11)
      step(pitch, dt, 30, 11)
      sinT = Math.sin(turn + yaw.value)
      cosT = Math.cos(turn + yaw.value)
      sinP = Math.sin(TILT + pitch.value)
      cosP = Math.cos(TILT + pitch.value)

      const shades = Array.from({ length: SHADES }, () => new Path2D())
      // Below this radius a dot covers so few pixels that a square of the same area looks the same, for half the work.
      const small = 1.7 / ctx.getTransform().a
      for (let i = 0; i < dots.length; i += 3) {
        const x = dots[i]!
        const y = dots[i + 1]!
        const z = dots[i + 2]!
        const z1 = z * cosT - x * sinT
        const depth = y * sinP + z1 * cosP
        if (depth <= 0.02) continue
        const up = y * cosP - z1 * sinP
        const py = cy - up * radius
        if (py > floor) continue
        // The dots come up from the horizon in a wave when the globe goes live.
        const wave = clamp01(clock * 1.5 - (1 - up) * 1.1)
        if (wave <= 0) continue
        const r = (0.55 + depth * 0.85) * (0.4 + 0.6 * smooth(wave))
        const px = cx + (x * cosT + z * sinT) * radius
        const shade = shades[Math.min(SHADES - 1, Math.floor(depth * SHADES))]!
        if (r < small) shade.rect(px - r * 0.886, py - r * 0.886, r * 1.772, r * 1.772)
        else {
          shade.moveTo(px + r, py)
          shade.arc(px, py, r, 0, 7)
        }
      }
      ctx.fillStyle = colors.dot ?? ''
      shades.forEach((path, i) => {
        ctx.globalAlpha = 0.2 + (0.6 * (i + 1)) / SHADES
        ctx.fill(path)
      })

      ctx.fillStyle = colors.light ?? ''
      places.forEach((place, i) => {
        const at = view(place)
        if (!shown(at)) return
        // Each place breathes at its own moment.
        const pulse = 0.5 + 0.5 * Math.sin(clock * 1.7 + i * 2.4)
        const strength = clamp01(clock - 0.6) * clamp01(at[2] * 4)
        const px = cx + at[0] * radius
        const py = cy - at[1] * radius
        ctx.globalAlpha = strength * (0.1 + 0.14 * pulse)
        ctx.beginPath()
        ctx.arc(px, py, 5 + pulse * 4, 0, 7)
        ctx.fill()
        ctx.globalAlpha = strength
        ctx.beginPath()
        ctx.arc(px, py, 2.2, 0, 7)
        ctx.fill()
      })

      nextArc -= dt
      if (nextArc <= 0 && arcs.length < ARCS) {
        addArc()
        nextArc = 0.3 + Math.random() * 0.45
      }
      ctx.lineCap = 'round'
      for (let i = arcs.length - 1; i >= 0; i--) {
        const arc = arcs[i]!
        arc.age += dt
        if (arc.age > arc.duration + 1.1) arcs.splice(i, 1)
        else drawArc(ctx, arc, colors.light ?? '', colors.core ?? '')
      }
      ctx.globalAlpha = 1
      return true
    },
  })
  if (!stage) return () => undefined

  function drawArc(ctx: CanvasRenderingContext2D, arc: Arc, light: string, core: string) {
    const path = arc.points.map(view)
    const x = (v: Vec) => cx + v[0] * radius
    const y = (v: Vec) => cy - v[1] * radius
    const head = easeInOut(clamp01(arc.age / arc.duration))
    const tail = easeInOut(clamp01((arc.age - arc.duration * 0.42) / arc.duration))
    ctx.strokeStyle = light
    for (let i = 0; i < SEGMENTS; i++) {
      const t = (i + 1) / SEGMENTS
      if (t > head + 1 / SEGMENTS || i / SEGMENTS < tail - 1 / SEGMENTS) continue
      const from = path[i]!
      const to = path[i + 1]!
      // Fades towards the tail, and where the arc sinks behind the rim.
      const along = clamp01((t - tail) / Math.max(0.05, head - tail))
      const strength = along * along * clamp01(to[2] * 6 + 0.4)
      if (strength <= 0.01) continue
      ctx.beginPath()
      ctx.moveTo(x(from), y(from))
      ctx.lineTo(x(to), y(to))
      ctx.globalAlpha = strength * 0.22
      ctx.lineWidth = 5
      ctx.stroke()
      ctx.globalAlpha = strength
      ctx.lineWidth = 1.6
      ctx.stroke()
    }
    const ring = (at: Vec, age: number) => {
      if (age <= 0 || age >= 1 || at[2] < 0.05) return
      ctx.globalAlpha = (1 - age) * 0.7
      ctx.lineWidth = 1.2
      ctx.beginPath()
      ctx.ellipse(x(at), y(at), 3 + age * 13, (3 + age * 13) * Math.max(0.35, at[2]), 0, 0, 7)
      ctx.stroke()
    }
    ring(path[0]!, arc.age / 0.9)
    ring(path[SEGMENTS]!, (arc.age - arc.duration * 0.92) / 0.9)
    if (head > 0 && head < 1) {
      const at = path[Math.round(head * SEGMENTS)]!
      ctx.fillStyle = core
      ctx.globalAlpha = 1
      ctx.beginPath()
      ctx.arc(x(at), y(at), 2.1, 0, 7)
      ctx.fill()
    }
  }

  // Mouse only, and not while it stands still: hovering leans the globe a little, dragging spins it and it coasts to a
  // stop. The cursor says so where it can be taken hold of.
  const over = (e: PointerEvent) => {
    const box = host.getBoundingClientRect()
    return Math.hypot(e.clientX - box.left - cx, e.clientY - box.top - cy) < radius
  }
  let grabbed: number | null = null
  let lastX = 0
  let lastAt = 0
  const onMove = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse') return
    const still = isStill()
    if (grabbed === null) area.style.cursor = !still && over(e) ? 'grab' : ''
    if (still) return
    const box = area.getBoundingClientRect()
    yaw.target = ((e.clientX - box.left) / box.width - 0.5) * 0.3
    pitch.target = ((e.clientY - box.top) / box.height - 0.5) * -0.1
    if (grabbed !== e.pointerId) return
    const dx = (e.clientX - lastX) / radius
    const elapsed = Math.max(0.004, (e.timeStamp - lastAt) / 1000)
    turn += dx
    spin = spin * 0.6 + Math.max(-4, Math.min(4, dx / elapsed)) * 0.4
    lastX = e.clientX
    lastAt = e.timeStamp
  }
  const onDown = (e: PointerEvent) => {
    if (e.pointerType !== 'mouse' || e.button !== 0 || isStill() || !over(e)) return
    if (!(e.target instanceof Element) || e.target.closest('a, button, h1, p')) return
    e.preventDefault()
    try {
      area.setPointerCapture(e.pointerId)
    } catch {
      return // the pointer is already gone: no pointerup would end the drag
    }
    grabbed = e.pointerId
    lastX = e.clientX
    lastAt = e.timeStamp
    spin = 0
    area.style.cursor = 'grabbing'
  }
  const onUp = (e: PointerEvent) => {
    if (grabbed !== e.pointerId) return
    grabbed = null
    if (e.timeStamp - lastAt > 80) spin = 0
    area.style.cursor = 'grab'
  }
  const onLeave = () => {
    yaw.target = 0
    pitch.target = 0
  }
  area.addEventListener('pointermove', onMove)
  area.addEventListener('pointerdown', onDown)
  area.addEventListener('pointerup', onUp)
  area.addEventListener('pointercancel', onUp)
  area.addEventListener('pointerleave', onLeave)

  return () => {
    stage.destroy()
    area.style.cursor = ''
    area.removeEventListener('pointermove', onMove)
    area.removeEventListener('pointerdown', onDown)
    area.removeEventListener('pointerup', onUp)
    area.removeEventListener('pointercancel', onUp)
    area.removeEventListener('pointerleave', onLeave)
  }
}
