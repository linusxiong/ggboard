/**
 * A canvas that fills an element and draws only while someone can see it: the loop stops off screen, in a hidden tab,
 * while the page's motion is paused and with reduced motion (`ambient` stages), and whenever `draw` reports that nothing
 * moves any more. A stopped stage still shows one frame, and draws it again for a new size or theme.
 */
import { isPaused, onPausedChange } from './pause'

/** Backing-store limits: a 3× phone gains nothing over 2×, and a large 2× window gets a little less than that. */
const MAX_SCALE = 2
const MAX_PIXELS = 3_600_000
/** A frame that takes longer than this (ms, averaged) on this machine halves the frame rate. */
const SLOW_FRAME = 7
/** Shortest time between two frames in ms, a little below 1/60 s and 1/30 s; screens with 120 Hz draw every other one. */
const FULL_RATE = 13
const HALF_RATE = 29

const REDUCED = '(prefers-reduced-motion: reduce)'
/** Whether motion that runs by itself has to stand still: paused by the visitor, or reduced in the system settings. */
export const isStill = (): boolean => isPaused() || matchMedia(REDUCED).matches

export interface StageOptions {
  /** Moves by itself: obeys the pause switch and reduced motion. */
  ambient?: boolean
  /** Drifts so slowly that 30 frames a second are enough on a phone. */
  calm?: boolean
  /** Colours by custom property, read again when theme or accent change. */
  colors: Record<string, string>
  resize: (width: number, height: number) => void
  /** Draws one frame; `dt` in seconds, at most 0.05. Returns whether another frame is needed. */
  draw: (ctx: CanvasRenderingContext2D, dt: number, colors: Record<string, string>) => boolean
}

export interface Stage {
  canvas: HTMLCanvasElement
  /** Draws again, e.g. after the pointer moved. */
  wake: () => void
  destroy: () => void
}

export function createStage(host: HTMLElement, options: StageOptions): Stage | null {
  const canvas = document.createElement('canvas')
  const ctx = canvas.getContext('2d')
  if (!ctx) return null
  canvas.setAttribute('aria-hidden', 'true')
  host.append(canvas)

  let width = 0
  let height = 0
  let scale = 1
  let frame = 0
  let last = 0
  let cost = 0
  const spare = options.calm && matchMedia('(pointer: coarse)').matches
  let visible = false
  let colors: Record<string, string> = {}

  const readColors = () => {
    const style = getComputedStyle(host)
    colors = Object.fromEntries(
      Object.entries(options.colors).map(([key, name]) => [key, style.getPropertyValue(name).trim()]),
    )
  }

  const render = (dt: number) => {
    ctx.setTransform(scale, 0, 0, scale, 0, 0)
    ctx.clearRect(0, 0, width, height)
    return options.draw(ctx, dt, colors)
  }

  const tick = (now: number) => {
    frame = 0
    if (last && now - last < (spare || cost > SLOW_FRAME ? HALF_RATE : FULL_RATE)) {
      frame = requestAnimationFrame(tick)
      return
    }
    const dt = last ? Math.min((now - last) / 1000, 0.05) : 1 / 60
    last = now
    const start = performance.now()
    const more = render(dt)
    cost += (performance.now() - start - cost) * 0.1
    if (more) wake()
    else last = 0
  }

  const running = () => visible && !document.hidden && !(options.ambient && isStill())
  const wake = () => {
    if (!frame && width && running()) frame = requestAnimationFrame(tick)
  }
  /** Starts or stops; a stopped stage keeps its last frame. */
  const update = () => {
    if (running()) wake()
    else if (frame) {
      cancelAnimationFrame(frame)
      frame = 0
      last = 0
    }
  }

  const measure = () => {
    const box = host.getBoundingClientRect()
    // A tilted or scaled ancestor changes the rectangle, not the layout size.
    width = host.offsetWidth || box.width
    height = host.offsetHeight || box.height
    if (!width || !height) return
    scale = Math.min(devicePixelRatio || 1, MAX_SCALE, Math.sqrt(MAX_PIXELS / (width * height)))
    canvas.width = Math.round(width * scale)
    canvas.height = Math.round(height * scale)
    options.resize(width, height)
    // Setting the size clears the canvas: paint in the same frame instead of flashing an empty one.
    render(0)
    wake()
  }

  const recolor = () => {
    readColors()
    if (width) render(0)
    wake()
  }

  readColors()
  const size = new ResizeObserver(measure)
  size.observe(host)
  const seen = new IntersectionObserver((entries) => {
    visible = entries.at(-1)?.isIntersecting ?? false
    update()
  })
  seen.observe(host)
  const theme = new MutationObserver(recolor)
  theme.observe(document.documentElement, { attributeFilter: ['data-theme', 'data-accent'] })
  const scheme = matchMedia('(prefers-color-scheme: dark)')
  scheme.addEventListener('change', recolor)
  document.addEventListener('visibilitychange', update)
  const offPause = options.ambient ? onPausedChange(update) : undefined
  const reduced = matchMedia(REDUCED)
  reduced.addEventListener('change', update)

  return {
    canvas,
    wake,
    destroy() {
      visible = false
      update()
      size.disconnect()
      seen.disconnect()
      theme.disconnect()
      scheme.removeEventListener('change', recolor)
      document.removeEventListener('visibilitychange', update)
      offPause?.()
      reduced.removeEventListener('change', update)
      canvas.remove()
    },
  }
}
