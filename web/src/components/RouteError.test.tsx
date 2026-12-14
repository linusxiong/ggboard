import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { documentNav } from '@/lib/build'
import { resetReload } from '@/lib/chunkReload'
import { useUiStore } from '@/stores/ui'
import { ErrorBoundary } from './ErrorBoundary'
import { RouteError } from './RouteError'

const CHUNK = 'Failed to fetch dynamically imported module: http://localhost/assets/settings-AbCd1234.js'

function renderRoute(error: Error) {
  const root = createRootRoute({ component: () => <Outlet /> })
  const page = createRoute({
    getParentRoute: () => root,
    path: '/',
    component: () => {
      throw error
    },
  })
  const router = createRouter({
    routeTree: root.addChildren([page]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
    defaultErrorComponent: RouteError,
  })
  return render(<RouterProvider router={router} />)
}

/** As if this URL had been reloaded for a missing chunk a moment ago. */
const reloadedJustNow = () =>
  sessionStorage.setItem('gg-chunk-reload', JSON.stringify({ url: location.href, at: Date.now() - 1000 }))

describe('chunk load failures', () => {
  let reload: ReturnType<typeof vi.spyOn>
  beforeEach(() => {
    useUiStore.setState({ locale: 'zh-CN' })
    resetReload()
    reload = vi.spyOn(documentNav, 'reload').mockImplementation(() => undefined)
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    vi.spyOn(console, 'warn').mockImplementation(() => undefined)
  })
  afterEach(() => resetReload())

  it('route error component: reloads the page once instead of showing the error', async () => {
    renderRoute(new TypeError(CHUNK))
    await waitFor(() => expect(reload).toHaveBeenCalledOnce())
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.queryByText('出错了')).toBeNull()
  })

  it('route error component: the same URL failing again within 30 s shows the error page', async () => {
    reloadedJustNow()
    renderRoute(new TypeError(CHUNK))
    expect(await screen.findByText('出错了')).toBeInTheDocument()
    expect(screen.getByText(CHUNK)).toBeInTheDocument()
    expect(reload).not.toHaveBeenCalled()
  })

  it('route error component: other errors show the error page as before', async () => {
    renderRoute(new Error('boom'))
    expect(await screen.findByText('boom')).toBeInTheDocument()
    expect(reload).not.toHaveBeenCalled()
  })

  it('app error boundary: reloads once, then shows its message', async () => {
    const Throw = ({ error }: { error: Error }) => {
      throw error
    }
    const first = render(
      <ErrorBoundary>
        <Throw error={new TypeError('Importing a module script failed.')} />
      </ErrorBoundary>,
    )
    await waitFor(() => expect(reload).toHaveBeenCalledOnce())
    expect(first.container).toBeEmptyDOMElement()
    first.unmount()

    resetReload()
    render(
      <ErrorBoundary>
        <Throw error={new TypeError('Importing a module script failed.')} />
      </ErrorBoundary>,
    )
    expect(await screen.findByText('Importing a module script failed.')).toBeInTheDocument()
    expect(reload).toHaveBeenCalledOnce()
  })
})
