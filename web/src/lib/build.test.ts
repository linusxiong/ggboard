import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  BUILD_HEADER,
  RECHECK_MS,
  documentNav,
  guardStaleNavigation,
  isStale,
  observeBuild,
  observeResponse,
  onStale,
  resetBuild,
  watchBuild,
} from './build'

const PAGE = 'aaaaaaaaaaaa'
const NEXT = 'bbbbbbbbbbbb'
const LATER = 'cccccccccccc'

describe('build tracking', () => {
  let stop: (() => void) | undefined
  afterEach(() => {
    stop?.()
    stop = undefined
    resetBuild('')
  })

  it('reads the page id from the meta Vite writes into index.html', () => {
    const meta = document.createElement('meta')
    meta.name = 'ggboard-build'
    meta.content = PAGE
    document.head.append(meta)
    try {
      resetBuild()
      observeBuild(NEXT)
      expect(isStale()).toBe(true)
    } finally {
      meta.remove()
    }
  })

  it('is stale only when both ids are known and differ', () => {
    resetBuild(PAGE)
    expect(isStale()).toBe(false)
    observeBuild(null)
    observeBuild('')
    expect(isStale()).toBe(false)
    observeBuild(PAGE)
    expect(isStale()).toBe(false)
    observeBuild(NEXT)
    expect(isStale()).toBe(true)
    // Back to this page's build (a rollback, or another instance behind a load balancer): current again.
    observeBuild(PAGE)
    expect(isStale()).toBe(false)
  })

  it('is off on a page without a build id (dev server)', () => {
    resetBuild('')
    const listener = vi.fn()
    stop = onStale(listener)
    observeBuild(NEXT)
    expect(isStale()).toBe(false)
    expect(listener).not.toHaveBeenCalled()
  })

  it('tells the listeners once per new id', () => {
    resetBuild(PAGE)
    const listener = vi.fn()
    stop = onStale(listener)
    observeBuild(PAGE)
    observeBuild(NEXT)
    observeBuild(NEXT)
    observeBuild(PAGE)
    observeBuild(NEXT)
    expect(listener.mock.calls).toEqual([[NEXT]])
    observeBuild(LATER)
    expect(listener.mock.calls).toEqual([[NEXT], [LATER]])
  })

  it('reads the id from a response header', () => {
    resetBuild(PAGE)
    observeResponse(new Response('{}', { headers: { [BUILD_HEADER]: NEXT } }))
    expect(isStale()).toBe(true)
  })
})

describe('watchBuild: HEAD /healthz when a tab comes back', () => {
  const fetchMock = vi.fn<typeof fetch>()
  let visibility: DocumentVisibilityState = 'visible'
  let stop: () => void
  const show = (state: DocumentVisibilityState) => {
    visibility = state
    document.dispatchEvent(new Event('visibilitychange'))
  }

  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-12-13T10:00:00Z'))
    vi.spyOn(Document.prototype, 'visibilityState', 'get').mockImplementation(() => visibility)
    fetchMock.mockReset()
    fetchMock.mockResolvedValue(new Response(null, { headers: { [BUILD_HEADER]: NEXT } }))
    vi.stubGlobal('fetch', fetchMock)
    resetBuild(PAGE)
    stop = watchBuild()
  })
  afterEach(() => {
    stop()
    vi.unstubAllGlobals()
    vi.useRealTimers()
    resetBuild('')
  })

  const advance = (ms: number) => vi.setSystemTime(Date.now() + ms)

  it('asks only after 30 minutes without an id, once per window, and only when visible', async () => {
    show('hidden')
    advance(RECHECK_MS - 1)
    show('visible')
    expect(fetchMock).not.toHaveBeenCalled()

    show('hidden')
    advance(1)
    show('visible')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(fetchMock).toHaveBeenCalledWith('/healthz', { method: 'HEAD', cache: 'no-store' })
    await vi.waitFor(() => expect(isStale()).toBe(true))

    show('hidden')
    show('visible')
    expect(fetchMock).toHaveBeenCalledTimes(1)

    advance(RECHECK_MS)
    show('hidden') // hidden: nothing to update
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('an API response restarts the window (no extra request)', () => {
    advance(20 * 60_000)
    observeBuild(PAGE)
    advance(25 * 60_000)
    show('visible')
    expect(fetchMock).not.toHaveBeenCalled()
    advance(5 * 60_000)
    show('visible')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('does not ask more often when the request fails', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))
    advance(RECHECK_MS)
    show('visible')
    await Promise.resolve()
    show('visible')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(isStale()).toBe(false)
  })

  it('never asks on a page without a build id', () => {
    resetBuild('')
    advance(2 * RECHECK_MS)
    show('visible')
    expect(fetchMock).not.toHaveBeenCalled()
  })
})

describe('guardStaleNavigation: back / forward', () => {
  afterEach(() => resetBuild(''))

  it('reloads the URL the browser already moved to, after the other blockers, and never settles', async () => {
    type Blocker = Parameters<Parameters<typeof guardStaleNavigation>[0]['block']>[0]
    const blockers: Blocker[] = []
    const ignore = vi.fn()
    const history = {
      block: (b: Blocker) => {
        blockers.push(b)
        return () => undefined
      },
      _getBlockers: () => blockers,
      _ignoreNextBeforeUnload: ignore,
    } as unknown as Parameters<typeof guardStaleNavigation>[0]
    guardStaleNavigation(history)
    const order: string[] = []
    blockers.push({
      blockerFn: () => {
        order.push('guard')
        return false
      },
    })
    vi.spyOn(documentNav, 'reload').mockImplementation(() => order.push('reload'))
    resetBuild(PAGE)
    observeBuild(NEXT)

    const at = (pathname: string) => ({
      href: pathname,
      pathname,
      search: '',
      hash: '',
      state: { __TSR_index: 0 },
    })
    let settled = false
    void Promise.resolve(
      blockers[0]!.blockerFn({ currentLocation: at('/a'), nextLocation: at('/b'), action: 'BACK' }),
    ).then(() => (settled = true))
    await vi.waitFor(() => expect(order).toEqual(['guard', 'reload']))
    expect(ignore).toHaveBeenCalledWith('/b')
    await new Promise((r) => setTimeout(r, 10))
    expect(settled).toBe(false)
    expect(blockers[0]!.enableBeforeUnload).toBe(false)
  })
})
