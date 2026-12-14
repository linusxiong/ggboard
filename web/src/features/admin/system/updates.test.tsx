/**
 * Panel updates in the admin UI: the version card on /admin/system (every state, 「立即检查」),
 * the dashboard's security banner (dismissed per version) and the sidebar dot (admins only).
 */
import { type QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { createMemoryHistory, createRootRoute, createRouter, RouterProvider } from '@tanstack/react-router'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ReactNode } from 'react'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { AppShell } from '@/components/layout/AppShell'
import { ADMIN_NAV, USER_NAV } from '@/components/layout/nav'
import { UpdateBanner } from '@/features/admin/stats/UpdateBanner'
import { loadNamespaces } from '@/i18n'
import type { UpdateStatus, User } from '@/lib/api/types'
import { createQueryClient } from '@/lib/queryClient'
import { toast } from '@/lib/toast'
import { useAuthStore } from '@/stores/auth'
import { useUiStore } from '@/stores/ui'
import config from '../../../../scripts/fixtures/guest-config.json'
import fixtureUser from '../../../../scripts/fixtures/user'
import { UpdateCard } from './UpdateCard'
import { BANNER_DISMISSED_KEY, updateView } from './updates'

const TOKEN = 'header.eyJleHAiOjQxMDI0NDQ4MDB9.sig'
const admin: User = { ...(fixtureUser as User), is_admin: true }
const staff: User = { ...(fixtureUser as User), is_admin: false, is_staff: true }

const RELEASE = {
  version: '1.2.4',
  tag: 'v1.2.4',
  url: 'https://github.com/linusxiong/ggboard/releases/tag/v1.2.4',
  published_at: '2026-12-20T08:00:00Z',
  security: true,
}
const AVAILABLE: UpdateStatus = {
  enabled: true,
  current: 'v1.2.3',
  current_base: '1.2.3',
  latest: RELEASE,
  available: true,
  checked_at: '2026-12-21T05:37:00Z',
  error: '',
}
const status = (patch: Partial<UpdateStatus>): UpdateStatus => ({ ...AVAILABLE, ...patch })

type Reply = { status?: number; body: unknown }

/** Routes answer in order (the last answer repeats); returns the calls made ("METHOD /path"). */
function mockFetch(routes: Record<string, Reply[]>) {
  const calls: string[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(input instanceof Request ? input.url : input.toString(), 'http://localhost')
      const key = `${(init?.method ?? 'GET').toUpperCase()} ${url.pathname.replace(/^\/api\/v1/, '')}`
      calls.push(key)
      const queue = routes[key]
      const reply = queue && (queue.length > 1 ? queue.shift()! : queue[0])
      if (!reply)
        return Promise.resolve(
          new Response(JSON.stringify({ code: 'not_found', message: 'nope' }), { status: 404 }),
        )
      const code = reply.status ?? 200
      return Promise.resolve(
        new Response(JSON.stringify(code < 300 ? { data: reply.body } : reply.body), {
          status: code,
          headers: { 'Content-Type': 'application/json' },
        }),
      )
    }),
  )
  return calls
}

function renderInRouter(Component: () => ReactNode, client: QueryClient = createQueryClient()) {
  const router = createRouter({
    routeTree: createRootRoute({ component: Component }),
    history: createMemoryHistory(),
  })
  const view = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
  return { client, ...view }
}

beforeAll(async () => {
  useUiStore.setState({ locale: 'zh-CN' })
  await loadNamespaces(['admin-system', 'admin-stats', 'common', 'nav', 'core'])
})
beforeEach(() => useAuthStore.setState({ token: TOKEN, user: admin }))
afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('version card', () => {
  const card = () => screen.findByRole('region', { name: /有新版本|已是最新|尚未检查|已关闭|开发版本|失败/ })

  it('leads with what to do', () => {
    expect(updateView(AVAILABLE)).toBe('available')
    expect(updateView(status({ available: false, latest: { ...RELEASE, version: '1.2.3' } }))).toBe('current')
    expect(updateView(status({ available: false, latest: null, checked_at: null }))).toBe('never')
    expect(updateView(status({ enabled: false }))).toBe('disabled')
    expect(updateView(status({ current: 'dev', current_base: null, available: false }))).toBe('dev')
    expect(
      updateView(
        status({ available: false, latest: null, checked_at: null, error: 'GitHub 返回了 HTTP 500' }),
      ),
    ).toBe('failed')
  })

  it('shows a security update with its notes and how to upgrade', async () => {
    mockFetch({ 'GET /admin/system/update': [{ body: AVAILABLE }] })
    renderInRouter(UpdateCard)
    const region = await card()
    expect(within(region).getByRole('heading', { name: '有新版本 1.2.4' })).toBeInTheDocument()
    expect(within(region).getByText('安全更新')).toBeInTheDocument()
    expect(within(region).getByText('v1.2.3')).toBeInTheDocument()
    expect(within(region).getByText('1.2.4')).toBeInTheDocument()
    const notes = within(region).getByRole('link', { name: /发布说明/ })
    expect(notes).toHaveAttribute('href', RELEASE.url)
    expect(notes).toHaveAttribute('target', '_blank')
    expect(notes).toHaveAttribute('rel', 'noopener noreferrer')
    expect(notes).toHaveAccessibleName('发布说明（在新标签页中打开）')
    expect(within(region).getByRole('button', { name: '立即检查' })).toBeEnabled()
    // The explanation sits behind the ⓘ, not on the card.
    expect(within(region).queryByText(/每天向 GitHub/)).toBeNull()
    expect(within(region).getByRole('button', { name: /版本更新/ })).toBeInTheDocument()

    const howTo = within(region).getByRole('button', { name: '如何升级' })
    expect(howTo).toHaveAttribute('aria-expanded', 'false')
    await userEvent.click(howTo)
    expect(howTo).toHaveAttribute('aria-expanded', 'true')
    expect(within(region).getByText(/GGBOARD_VERSION 改为 1\.2\.4/)).toBeVisible()
    expect(within(region).getByText(/docker compose -f docker-compose\.prebuilt\.yml pull/)).toBeVisible()
    expect(within(region).getByRole('link', { name: /部署文档/ })).toHaveAttribute(
      'href',
      'https://github.com/linusxiong/ggboard/blob/main/docs/DEPLOY.zh-CN.md#8-升级',
    )
  })

  it('says when it is up to date, never checked, off, failed or a development build', async () => {
    const cases: Array<[UpdateStatus, string, (region: HTMLElement) => void]> = [
      [
        status({ available: false, latest: { ...RELEASE, version: '1.2.3', security: false } }),
        '已是最新版本',
        (r) => expect(within(r).queryByText('安全更新')).toBeNull(),
      ],
      [
        status({ available: false, latest: null, checked_at: null }),
        '尚未检查更新',
        (r) => {
          expect(within(r).getByText('从未')).toBeInTheDocument()
          expect(within(r).queryByRole('link', { name: /发布说明/ })).toBeNull()
        },
      ],
      [
        status({ enabled: false }),
        '已关闭检查更新',
        (r) => {
          expect(within(r).queryByRole('button', { name: '立即检查' })).toBeNull()
          expect(within(r).getByRole('link', { name: '在站点设置中开启' })).toHaveAttribute(
            'href',
            '/admin/settings?group=site',
          )
          // The last result stays visible.
          expect(within(r).getByText('1.2.4')).toBeInTheDocument()
        },
      ],
      [
        status({ error: 'GitHub 返回了 HTTP 500' }),
        '有新版本 1.2.4',
        (r) => expect(within(r).getByText('上次检查失败：GitHub 返回了 HTTP 500')).toBeInTheDocument(),
      ],
      [
        status({ available: false, latest: null, checked_at: null, error: '无法连接 GitHub：请求超时' }),
        '检查更新失败',
        (r) => expect(within(r).getByText('上次检查失败：无法连接 GitHub：请求超时')).toBeInTheDocument(),
      ],
      [
        status({ current: 'dev', current_base: null, available: false }),
        '开发版本，不与正式版比较',
        (r) => {
          expect(within(r).getByText('dev')).toBeInTheDocument()
          expect(within(r).getByText('1.2.4')).toBeInTheDocument()
        },
      ],
    ]
    for (const [body, heading, more] of cases) {
      mockFetch({ 'GET /admin/system/update': [{ body }] })
      const { unmount } = renderInRouter(UpdateCard)
      const region = await card()
      expect(within(region).getByRole('heading', { name: heading })).toBeInTheDocument()
      more(region)
      unmount()
      vi.unstubAllGlobals()
    }
  })

  it('checks now and reports a refused or failed check', async () => {
    const success = vi.spyOn(toast, 'success')
    const error = vi.spyOn(toast, 'error')
    const newer = status({ latest: { ...RELEASE, version: '1.2.5', security: false } })
    const calls = mockFetch({
      'GET /admin/system/update': [
        { body: status({ available: false, latest: null, checked_at: null }) },
        { body: status({ error: 'GitHub 返回了 HTTP 502' }) },
      ],
      'POST /admin/system/update/check': [
        { body: newer },
        { status: 502, body: { code: 'update_check_failed', message: 'GitHub 返回了 HTTP 502' } },
        { status: 409, body: { code: 'update_check_disabled', message: '已关闭检查更新（update_check）' } },
      ],
    })
    renderInRouter(UpdateCard)
    const region = await card()
    await userEvent.click(within(region).getByRole('button', { name: '立即检查' }))
    expect(await within(region).findByRole('heading', { name: '有新版本 1.2.5' })).toBeInTheDocument()
    expect(success).toHaveBeenCalledWith('发现新版本 1.2.5')

    // 502: the server's (localized) reason, and the stored error is read again.
    await userEvent.click(within(region).getByRole('button', { name: '立即检查' }))
    await waitFor(() => expect(error).toHaveBeenCalledWith('GitHub 返回了 HTTP 502'))
    expect(await within(region).findByText('上次检查失败：GitHub 返回了 HTTP 502')).toBeInTheDocument()

    await userEvent.click(within(region).getByRole('button', { name: '立即检查' }))
    await waitFor(() => expect(error).toHaveBeenCalledWith('已关闭检查更新（update_check）'))
    expect(calls.filter((c) => c === 'POST /admin/system/update/check')).toHaveLength(3)
  })
})

describe('dashboard banner', () => {
  const banner = () => screen.queryByRole('status', { name: /安全更新/ })

  it('shows a security release until dismissed for that version', async () => {
    mockFetch({ 'GET /admin/system/update': [{ body: AVAILABLE }] })
    const { unmount } = renderInRouter(UpdateBanner)
    const alert = await screen.findByRole('status', { name: '安全更新 1.2.4 已发布' })
    expect(within(alert).getByText(/当前运行的是 v1\.2\.3/)).toBeInTheDocument()
    expect(within(alert).getByRole('link', { name: '查看升级方法' })).toHaveAttribute('href', '/admin/system')

    await userEvent.click(within(alert).getByRole('button', { name: '不再提醒 1.2.4' }))
    expect(banner()).toBeNull()
    expect(localStorage.getItem(BANNER_DISMISSED_KEY)).toBe('1.2.4')
    unmount()

    // Still dismissed on the next visit…
    renderInRouter(UpdateBanner).unmount()
    const again = renderInRouter(UpdateBanner)
    await waitFor(() => expect(document.querySelector('[data-slot="alert-root"]')).toBeNull())
    again.unmount()

    // …until a newer security release.
    vi.unstubAllGlobals()
    mockFetch({
      'GET /admin/system/update': [{ body: status({ latest: { ...RELEASE, version: '1.2.5' } }) }],
    })
    renderInRouter(UpdateBanner)
    expect(await screen.findByRole('status', { name: '安全更新 1.2.5 已发布' })).toBeInTheDocument()
  })

  it('stays away for ordinary releases, when up to date and when checks are off', async () => {
    for (const body of [
      status({ latest: { ...RELEASE, security: false } }),
      status({ available: false }),
      status({ enabled: false }),
    ]) {
      const calls = mockFetch({ 'GET /admin/system/update': [{ body }] })
      const { unmount } = renderInRouter(UpdateBanner)
      await waitFor(() => expect(calls).toContain('GET /admin/system/update'))
      await new Promise((r) => setTimeout(r, 20))
      expect(document.querySelector('[data-slot="alert-root"]')).toBeNull()
      unmount()
      vi.unstubAllGlobals()
    }
  })
})

describe('sidebar dot', () => {
  function renderShell(area: 'admin' | 'user') {
    const client = createQueryClient()
    return renderInRouter(
      () => <AppShell area={area} items={area === 'admin' ? ADMIN_NAV : USER_NAV} queryClient={client} />,
      client,
    )
  }
  const routes = (user: User, update: UpdateStatus) => ({
    'GET /guest/config': [{ body: config }],
    'GET /user/me': [{ body: user }],
    'GET /admin/system/update': [{ body: update }],
  })

  it('marks 系统状态 for an administrator while an update is available', async () => {
    mockFetch(routes(admin, status({ latest: { ...RELEASE, security: false } })))
    renderShell('admin')
    // Sidebar link (label + the dot's text) and the tab bar's "More" button, which holds the item.
    expect(await screen.findByRole('link', { name: /^系统状态\s?（有新版本）$/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /^更多\s?（有新版本）$/ })).toBeInTheDocument()
    expect(screen.getAllByTestId('update-dot')).toHaveLength(2)
  })

  it('has no dot when up to date or when checks are off', async () => {
    for (const update of [status({ available: false }), status({ enabled: false })]) {
      const calls = mockFetch(routes(admin, update))
      const { unmount } = renderShell('admin')
      await waitFor(() => expect(calls).toContain('GET /admin/system/update'))
      expect(await screen.findByRole('link', { name: '系统状态' })).toBeInTheDocument()
      expect(screen.queryByTestId('update-dot')).toBeNull()
      unmount()
      vi.unstubAllGlobals()
    }
  })

  it('never asks for staff or in the user area', async () => {
    useAuthStore.setState({ token: TOKEN, user: staff })
    let calls = mockFetch(routes(staff, AVAILABLE))
    const { unmount } = renderShell('admin')
    expect(await screen.findAllByRole('link', { name: '用户' })).not.toHaveLength(0)
    await waitFor(() => expect(calls).toContain('GET /user/me'))
    expect(calls).not.toContain('GET /admin/system/update')
    unmount()
    vi.unstubAllGlobals()

    useAuthStore.setState({ token: TOKEN, user: admin })
    calls = mockFetch(routes(admin, AVAILABLE))
    renderShell('user')
    await waitFor(() => expect(calls).toContain('GET /user/me'))
    expect(calls).not.toContain('GET /admin/system/update')
    expect(screen.queryByTestId('update-dot')).toBeNull()
  })
})
