/**
 * A stale tab (lib/build.ts) turns the next navigation to another page into a full page load, but only once every
 * unsaved-changes guard (`useBlocker`, as on /admin/settings and /admin/mail-templates) has let the navigation go.
 */
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
  useBlocker,
} from '@tanstack/react-router'
import { act, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { documentNav, guardStaleNavigation, observeBuild, resetBuild } from '@/lib/build'

type Decide = () => boolean | Promise<boolean>

function setup(decide: Decide) {
  const order: string[] = []
  const root = createRootRoute({ component: () => <Outlet /> })
  const a = createRoute({
    getParentRoute: () => root,
    path: '/a',
    validateSearch: (raw: Record<string, unknown>): { tab?: string } =>
      typeof raw.tab === 'string' ? { tab: raw.tab } : {},
    component: function PageA() {
      // Like the settings page's LeaveGuard: asks (async), true = stay.
      useBlocker({
        shouldBlockFn: async ({ current, next }) => {
          order.push(`guard ${current.pathname}→${next.pathname}`)
          return decide()
        },
        enableBeforeUnload: true,
      })
      return <p>page A</p>
    },
  })
  const b = createRoute({ getParentRoute: () => root, path: '/b', component: () => <p>page B</p> })
  const history = createMemoryHistory({ initialEntries: ['/a'] })
  history._ignoreNextBeforeUnload = (href: string) => order.push(`no prompt ${href}`)
  const router = createRouter({ routeTree: root.addChildren([a, b]), history })
  // As router.tsx does: before anything renders, so before every useBlocker.
  guardStaleNavigation(router.history)
  vi.spyOn(documentNav, 'assign').mockImplementation((href) => void order.push(`load ${href}`))
  vi.spyOn(documentNav, 'replace').mockImplementation((href) => void order.push(`load (replace) ${href}`))
  render(<RouterProvider router={router} />)
  // What `router.navigate` (a <Link>) ends in, without its route typing (the app's, via Register).
  const navigate = (href: string, opts: { replace?: boolean } = {}) =>
    act(() => (opts.replace ? router.history.replace(href) : router.history.push(href)))
  return { router, order, navigate }
}

const stale = () => {
  resetBuild('aaaaaaaaaaaa')
  observeBuild('bbbbbbbbbbbb')
}

describe('stale tab navigation', () => {
  afterEach(() => resetBuild(''))

  it('runs the unsaved-changes guard first: staying keeps the page, no load', async () => {
    stale()
    const { router, order, navigate } = setup(() => true)
    await screen.findByText('page A')
    navigate('/b')
    await waitFor(() => expect(order).toEqual(['guard /a→/b']))
    await new Promise((r) => setTimeout(r, 20))
    expect(order).toEqual(['guard /a→/b'])
    expect(router.state.location.pathname).toBe('/a')
    expect(screen.getByText('page A')).toBeInTheDocument()
  })

  it('loads the next page from the server only after the guard lets go (asked once)', async () => {
    stale()
    let answer!: (stay: boolean) => void
    const { router, order, navigate } = setup(() => new Promise<boolean>((resolve) => (answer = resolve)))
    await screen.findByText('page A')
    navigate('/b')
    await waitFor(() => expect(order).toEqual(['guard /a→/b']))
    // The user is still looking at the "discard changes?" dialog: nothing loads yet.
    await new Promise((r) => setTimeout(r, 20))
    expect(order).toEqual(['guard /a→/b'])
    act(() => answer(false))
    await waitFor(() => expect(order).toEqual(['guard /a→/b', 'no prompt /b', 'load /b']))
    // The app itself did not navigate: the page load replaces it.
    expect(router.state.location.pathname).toBe('/a')
  })

  it('a replace navigation replaces the history entry', async () => {
    stale()
    const { order, navigate } = setup(() => false)
    await screen.findByText('page A')
    navigate('/b', { replace: true })
    await waitFor(() => expect(order).toEqual(['guard /a→/b', 'no prompt /b', 'load (replace) /b']))
  })

  it('stays in the app on the same page (search change): drafts kept across it survive', async () => {
    stale()
    const { router, order, navigate } = setup(() => false)
    await screen.findByText('page A')
    navigate('/a?tab=mail')
    await waitFor(() => expect(router.state.location.search).toEqual({ tab: 'mail' }))
    expect(order).toEqual(['guard /a→/a'])
  })

  it('a current tab navigates in the app as before', async () => {
    resetBuild('aaaaaaaaaaaa')
    observeBuild('aaaaaaaaaaaa')
    const { order, navigate } = setup(() => false)
    await screen.findByText('page A')
    navigate('/b')
    await screen.findByText('page B')
    expect(order).toEqual(['guard /a→/b'])
  })
})
