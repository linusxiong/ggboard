/**
 * Packets travelling through a routing diagram. The diagram itself (tiles, rules, wires) is plain markup with
 * `data-flow="in|rule|out"` and `data-kind="<name>"`; this draws moving lights over its wires: from a tile on the `in`
 * side to the first rule, down the rules until the one of its kind, then on to the tile on the `out` side.
 *
 * `el.dataset.pick` names the one kind to show, empty for all of them. Paused or with reduced motion no light sets out.
 */
import type { Mount } from './enhance'
import { createStage } from './stage'

type Point = [number, number]
/** One leg of a journey: where a packet is at `t` (0–1), and how long the leg is in CSS pixels. */
interface Leg {
  at: (t: number) => Point
  length: number
}
interface Path {
  /** Tile → rules, down the rail to the matching rule, rule → tile. */
  legs: [Leg, Leg, Leg]
  color: string
  rule: HTMLElement
  out: HTMLElement
  blocked: boolean
}
interface Packet {
  kind: string
  leg: number
  t: number
}

const SPEED = 330
const TRAIL = 9

const distance = (a: Point, b: Point) => Math.hypot(b[0] - a[0], b[1] - a[1])

/** Same curve as `wire()` in routes/-landing/Routing.tsx: leaves and arrives along the main axis. */
function curve(a: Point, b: Point, vertical: boolean): Leg {
  const mid = vertical ? (a[1] + b[1]) / 2 : (a[0] + b[0]) / 2
  const c: Point = vertical ? [a[0], mid] : [mid, a[1]]
  const d: Point = vertical ? [b[0], mid] : [mid, b[1]]
  return {
    length: Math.max(24, distance(a, b) * 1.12),
    at: (t) => {
      const u = 1 - t
      const w = [u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t] as const
      const mix = (i: 0 | 1) => a[i] * w[0] + c[i] * w[1] + d[i] * w[2] + b[i] * w[3]
      return [mix(0), mix(1)]
    },
  }
}

/** Two straight pieces with a corner. */
function corner(a: Point, b: Point, c: Point): Leg {
  const first = distance(a, b)
  const length = Math.max(1, first + distance(b, c))
  const between = (p: Point, q: Point, t: number): Point => [
    p[0] + (q[0] - p[0]) * t,
    p[1] + (q[1] - p[1]) * t,
  ]
  return {
    length,
    at: (t) => {
      const way = t * length
      return way < first ? between(a, b, way / first) : between(b, c, (way - first) / (length - first || 1))
    },
  }
}

export const mountFlow: Mount = (el) => {
  const host = el.querySelector<HTMLElement>('[data-flow-canvas]')
  if (!host) return () => undefined
  const find = (side: string, kind: string) =>
    el.querySelector<HTMLElement>(`[data-flow="${side}"][data-kind="${kind}"]`)
  const kinds = [...el.querySelectorAll<HTMLElement>('[data-flow="in"]')].map((n) => n.dataset.kind ?? '')

  const paths = new Map<string, Path>()
  const packets: Packet[] = []
  let next = 0
  let turn = 0
  /** The exit of a picked kind answers to its first light only: a tile that jumps twice a second is a nuisance. */
  let answered = false

  function measure() {
    paths.clear()
    const base = host!.getBoundingClientRect()
    const box = (n: HTMLElement) => {
      const r = n.getBoundingClientRect()
      return { l: r.left - base.left, r: r.right - base.left, t: r.top - base.top, b: r.bottom - base.top }
    }
    const rail = el.querySelector<HTMLElement>('[data-flow="rail"]')
    if (!rail) return
    const line = box(rail)
    const railX = (line.l + line.r) / 2
    for (const kind of kinds) {
      const from = find('in', kind)
      const rule = find('rule', kind)
      const out = find('out', kind)
      if (!from || !rule || !out) continue
      const a = box(from)
      const r = box(rule)
      const b = box(out)
      const panel = box(rule.parentElement ?? rule)
      const vertical = a.b <= panel.t
      const inlet: Point = vertical ? [railX, panel.t] : [panel.l, line.t]
      const start: Point = vertical ? [(a.l + a.r) / 2, a.b] : [a.r, (a.t + a.b) / 2]
      const outlet: Point = vertical ? [(panel.l + panel.r) / 2, panel.b] : [panel.r, (r.t + r.b) / 2]
      const end: Point = vertical ? [(b.l + b.r) / 2, b.t] : [b.l, (b.t + b.b) / 2]
      paths.set(kind, {
        legs: [
          curve(start, inlet, vertical),
          corner(inlet, [railX, line.t], [railX, (r.t + r.b) / 2]),
          curve(outlet, end, vertical),
        ],
        color: getComputedStyle(from).getPropertyValue('--kind').trim(),
        rule,
        out,
        blocked: out.dataset.blocked !== undefined,
      })
    }
  }

  /** Lights up a rule (its `::before` wash) or a tile (its `::after` ring) that is not lit already. */
  const flash = (node: HTMLElement, pseudoElement: '::before' | '::after') => {
    if (node.dataset.on === undefined)
      node.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 620, easing: 'ease-out', pseudoElement })
  }

  function drawPacket(ctx: CanvasRenderingContext2D, { at, length }: Leg, t: number) {
    for (let i = TRAIL; i >= 0; i--) {
      const back = t - (i * 3.4) / length
      if (back < 0) continue
      const [x, y] = at(back)
      const head = 1 - i / (TRAIL + 1)
      ctx.globalAlpha = head * head
      ctx.beginPath()
      ctx.arc(x, y, 1.1 + head * 2.4, 0, 7)
      ctx.fill()
    }
    const [x, y] = at(t)
    ctx.globalAlpha = 0.18
    ctx.beginPath()
    ctx.arc(x, y, 8, 0, 7)
    ctx.fill()
  }

  const stage = createStage(host, {
    ambient: true,
    colors: {},
    resize: measure,
    draw(ctx, dt) {
      const pick = el.dataset.pick ?? ''
      next -= dt
      if (dt && next <= 0 && paths.size > 0) {
        packets.push({ kind: pick || (kinds[turn % kinds.length] ?? ''), leg: 0, t: 0 })
        // Three steps of five visits every kind without marching down the list.
        turn += 3
        next = pick ? 0.55 : 0.42
      }
      for (let i = packets.length - 1; i >= 0; i--) {
        const packet = packets[i]!
        const path = paths.get(packet.kind)
        // Light still on its way when another kind is picked goes out where it is.
        if (!path || (pick && packet.kind !== pick)) {
          packets.splice(i, 1)
          continue
        }
        const leg = path.legs[packet.leg]!
        packet.t += (dt * SPEED) / leg.length
        ctx.fillStyle = path.color
        drawPacket(ctx, leg, Math.min(1, packet.t))
        if (packet.t < 1) continue
        packet.t = 0
        packet.leg++
        if (packet.leg === 2) flash(path.rule, '::before')
        if (packet.leg < 3) continue
        flash(path.out, '::after')
        if (pick && !answered) {
          answered = true
          path.out.animate([{ scale: path.blocked ? '0.95' : '1.04' }, { scale: '1' }], {
            duration: 520,
            easing: 'cubic-bezier(0.23, 1, 0.32, 1)',
          })
        }
        packets.splice(i, 1)
      }
      ctx.globalAlpha = 1
      return true
    },
  })
  if (!stage) return () => undefined

  // The kinds' colours are read from the tiles, so a theme change measures again.
  const theme = new MutationObserver(measure)
  theme.observe(document.documentElement, { attributeFilter: ['data-theme', 'data-accent'] })
  const picked = new MutationObserver(() => {
    next = 0
    answered = false
    stage.wake()
  })
  picked.observe(el, { attributeFilter: ['data-pick'] })

  return () => {
    stage.destroy()
    theme.disconnect()
    picked.disconnect()
  }
}
