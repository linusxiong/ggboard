import { act, render, screen } from '@testing-library/react'
import { useRef } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import CountUp from '@/components/effects/CountUp'
import { type Mount, useEnhance } from '@/components/effects/enhance'
import { isPaused, setPaused } from '@/components/effects/pause'
import { mountReveal } from '@/components/effects/reveal'
import { RollingNumber } from '@/components/effects/RollingNumber'

/** IntersectionObserver that reports every observed element as visible at once. */
class VisibleIO {
  private readonly cb: IntersectionObserverCallback
  constructor(cb: IntersectionObserverCallback) {
    this.cb = cb
  }
  observe(el: Element) {
    this.cb(
      [{ isIntersecting: true, target: el } as IntersectionObserverEntry],
      this as unknown as IntersectionObserver,
    )
  }
  unobserve() {}
  disconnect() {}
  takeRecords() {
    return []
  }
}

describe('effects', () => {
  beforeEach(() => {
    vi.stubGlobal('IntersectionObserver', VisibleIO)
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('CountUp jumps to the final value when there is no duration and uses the formatter', async () => {
    render(<CountUp to={1234.5} duration={0} formatter={(v) => `¥${v.toFixed(1)}`} />)
    expect(await screen.findByText('¥1234.5')).toBeInTheDocument()
  })

  it('CountUp honours prefers-reduced-motion', async () => {
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (query: string) =>
        ({
          matches: true,
          media: query,
          addEventListener: () => {},
          removeEventListener: () => {},
        }) as unknown as MediaQueryList,
    )
    render(<CountUp to={42} duration={5} separator="" />)
    expect(await screen.findByText('42')).toBeInTheDocument()
  })

  it('useEnhance mounts an effect on its element and undoes it on unmount', async () => {
    const undo = vi.fn<() => void>()
    const mount = vi.fn<Mount>(() => undo)
    const load = () => Promise.resolve(mount)
    function Box() {
      const ref = useRef<HTMLDivElement>(null)
      useEnhance(ref, load)
      return <div ref={ref}>content</div>
    }
    const { unmount } = render(<Box />)
    await vi.waitFor(() => expect(mount).toHaveBeenCalledWith(screen.getByText('content')))
    unmount()
    expect(undo).toHaveBeenCalledOnce()
  })

  it('useEnhance leaves the content alone when the effect does not load', async () => {
    const load = vi.fn<() => Promise<Mount>>(() => Promise.reject(new Error('offline')))
    function Box() {
      const ref = useRef<HTMLDivElement>(null)
      useEnhance(ref, load)
      return <div ref={ref}>content</div>
    }
    render(<Box />)
    await vi.waitFor(() => expect(load).toHaveBeenCalled())
    expect(screen.getByText('content')).toBeInTheDocument()
  })

  it('remembers that motion is paused', () => {
    setPaused(true)
    expect(isPaused()).toBe(true)
    expect(localStorage.getItem('gg-motion')).toBe('paused')
    setPaused(false)
    expect(localStorage.getItem('gg-motion')).toBeNull()
  })
})

describe('RollingNumber', () => {
  const finish: (() => void)[] = []
  const frames = vi.fn<(el: HTMLElement, keyframes: Keyframe[]) => void>()
  beforeEach(() => {
    finish.length = 0
    frames.mockClear()
    vi.stubGlobal('matchMedia', () => ({ matches: false }))
    HTMLElement.prototype.animate = function animate(this: HTMLElement, keyframes) {
      frames(this, keyframes as Keyframe[])
      return { finished: new Promise<void>((resolve) => finish.push(resolve)) } as unknown as Animation
    }
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    Reflect.deleteProperty(HTMLElement.prototype, 'animate')
  })
  const settled = (root: HTMLElement) =>
    [...root.querySelectorAll<HTMLElement>('[data-cell]')].every((cell) => cell.style.visibility === '')

  it('rolls only the digits that change and ends on the exact amount', async () => {
    const { container, rerender } = render(<RollingNumber text="¥15.50" />)
    expect(frames).not.toHaveBeenCalled()
    rerender(<RollingNumber text="¥17.80" />)
    // 5 → 7 and 5 → 8; the 1 and the 0 stay.
    expect(frames).toHaveBeenCalledTimes(2)
    expect(frames.mock.calls.map(([, k]) => k[1]?.transform)).toEqual([
      'translateY(-70%)',
      'translateY(-80%)',
    ])
    expect(settled(container)).toBe(false)
    await act(async () => {
      for (const done of finish) done()
      await Promise.resolve()
    })
    expect(container.textContent).toBe('¥17.80')
    expect(container.querySelector('.fx-strip')).toBeNull()
    expect(settled(container)).toBe(true)
  })

  it('shows a longer amount and an unanimated one at once', () => {
    const { container, rerender } = render(<RollingNumber text="¥15" />)
    rerender(<RollingNumber text="¥1,150" animate={false} />)
    expect(container.textContent).toBe('¥1,150')
    expect(frames).not.toHaveBeenCalled()
    expect(settled(container)).toBe(true)
  })
})

describe('reveal', () => {
  let started: Array<{
    el: Element
    frames: Keyframe[]
    animation: Record<'pause' | 'play' | 'cancel', () => void>
    delay: number
  }>
  let arrive: (entries: Partial<IntersectionObserverEntry>[]) => void
  const report = (target: Element, entry: Partial<IntersectionObserverEntry>) =>
    arrive([{ target, ...entry }])

  beforeEach(() => {
    started = []
    // jsdom has no Web Animations.
    Object.defineProperty(Element.prototype, 'animate', {
      configurable: true,
      value(this: Element, frames: Keyframe[]) {
        const animation = { pause: vi.fn(), play: vi.fn(), cancel: vi.fn() }
        const start = { el: this, frames, animation, delay: 0 }
        started.push(start)
        const updateTiming = ({ delay }: OptionalEffectTiming) => {
          start.delay = delay ?? 0
        }
        return { ...animation, effect: { updateTiming } }
      },
    })
    vi.stubGlobal('matchMedia', () => ({ matches: false }))
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        constructor(cb: IntersectionObserverCallback) {
          arrive = (entries) =>
            cb(entries as IntersectionObserverEntry[], this as unknown as IntersectionObserver)
        }
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    )
    document.body.innerHTML = '<div id="root"><p data-reveal="">Above</p><p data-reveal="">Below</p></div>'
    const [above, below] = document.querySelectorAll('p')
    vi.spyOn(above!, 'getBoundingClientRect').mockReturnValue({ top: 100 } as DOMRect)
    vi.spyOn(below!, 'getBoundingClientRect').mockReturnValue({ top: innerHeight + 500 } as DOMRect)
  })
  afterEach(() => {
    Reflect.deleteProperty(Element.prototype, 'animate')
    document.body.innerHTML = ''
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('only moves what is still below the viewport and never hides it', () => {
    mountReveal(document.querySelector('#root')!)
    expect(started.map(({ el }) => el.textContent)).toEqual(['Below'])
    const properties = new Set(started.flatMap(({ frames }) => frames.flatMap((frame) => Object.keys(frame))))
    expect([...properties]).toEqual(['translate'])
  })

  it('plays on arrival, and is in place at once when passed by or printed', async () => {
    const below = document.querySelectorAll('p')[1]!
    const stop = mountReveal(document.querySelector('#root')!)
    report(below, { isIntersecting: true })
    expect(started[0]!.animation.play).toHaveBeenCalledOnce()
    await vi.waitFor(() => expect(below).toHaveAttribute('data-play'))
    stop()

    const again = mountReveal(document.querySelector('#root')!)
    report(below, { isIntersecting: false, boundingClientRect: { bottom: -10 } as DOMRect })
    expect(started[1]!.animation.cancel).toHaveBeenCalledOnce()
    again()

    mountReveal(document.querySelector('#root')!)
    dispatchEvent(new Event('beforeprint'))
    expect(started[2]!.animation.cancel).toHaveBeenCalledOnce()
  })

  it('lets only those wait that arrive together', () => {
    const root = document.querySelector<HTMLElement>('#root')!
    root.innerHTML = `<ul data-reveal-group="">${'<li data-reveal=""></li>'.repeat(4)}</ul>`
    const rows = [...root.querySelectorAll('li')]
    for (const row of rows)
      vi.spyOn(row, 'getBoundingClientRect').mockReturnValue({ top: innerHeight + 9 } as DOMRect)
    mountReveal(root)
    arrive(rows.slice(0, 3).map((target) => ({ target, isIntersecting: true })))
    arrive([{ target: rows[3]!, isIntersecting: true }])
    const [first, second, third, alone] = started.map(({ delay }) => delay)
    expect(first).toBe(0)
    expect(second).toBeGreaterThan(0)
    expect(third).toBeGreaterThan(second!)
    expect(alone).toBe(0)
  })
})

describe('pointer effects', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.resetModules()
  })

  it.each([
    ['a mouse', true, 1],
    ['a mouse and reduced motion', false, 0],
  ])('cards lean with %s: %s', async (_, welcome, listeners) => {
    // Only the query that asks for all three (hover, fine pointer, motion welcome) decides.
    vi.stubGlobal('matchMedia', (query: string) => ({
      matches: query.includes('prefers-reduced-motion: no-preference') ? welcome : true,
    }))
    vi.resetModules()
    const { mountTilt } = await import('@/components/effects/pointer')
    const root = document.createElement('div')
    const listen = vi.spyOn(root, 'addEventListener')
    const undo = mountTilt(root)
    expect(listen.mock.calls.filter(([type]) => type === 'pointermove')).toHaveLength(listeners)
    undo()
  })
})
