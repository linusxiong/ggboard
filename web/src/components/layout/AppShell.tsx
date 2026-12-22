/**
 * Authenticated shell shared by the user and admin areas:
 * - desktop: collapsible sidebar (`md`+) + glass top bar,
 * - mobile: glass top bar + bottom tab bar (4 primary items + "More").
 * Renders `<main id="main">` with the route `<Outlet/>` inside a Suspense boundary.
 */
import { Avatar, Button, Dropdown, Header, Label, Separator } from '@heroui/react'
import { type QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { Link, Outlet, useMatchRoute, useNavigate } from '@tanstack/react-router'
import { Ellipsis, LogOut, PanelLeftClose, PanelLeftOpen, Shield, UserRound } from 'lucide-react'
import { Suspense, useEffect } from 'react'
import '@/styles/app.css'
import { AriaProviders } from '@/components/AriaProviders'
import { ConfirmHost } from '@/components/feedback/ConfirmHost'
import { LoadingPage } from '@/components/LoadingPage'
import { LocaleToggle } from '@/components/LocaleToggle'
import { Logo } from '@/components/Logo'
import { ThemeToggle } from '@/components/ThemeToggle'
import { useT } from '@/i18n'
import { meQuery, updateStatusQuery } from '@/lib/api/queries'
import { updateDue } from '@/lib/api/update'
import * as userApi from '@/lib/api/user'
import { cx } from '@/lib/cn'
import { toast } from '@/lib/toast'
import { isAdmin, isStaff, useAuthStore } from '@/stores/auth'
import { useAppName } from '@/stores/site'
import { useUiStore } from '@/stores/ui'
import { NAV_SECTIONS, type NavItem, type NavSection } from './nav'

interface AppShellProps {
  area: 'user' | 'admin'
  items: readonly NavItem[]
  /** From the layout's router context (`withQueryClient` loads React Query lazily). */
  queryClient: QueryClient
}

export function AppShell({ queryClient, ...props }: AppShellProps) {
  return (
    <QueryClientProvider client={queryClient}>
      <AriaProviders>
        <Shell {...props} />
      </AriaProviders>
    </QueryClientProvider>
  )
}

function Shell({ area, items }: Omit<AppShellProps, 'queryClient'>) {
  const t = useT(['nav', 'common', 'core'])
  const user = useAuthStore((s) => s.user)
  const token = useAuthStore((s) => s.token)
  const setUser = useAuthStore((s) => s.setUser)
  const collapsed = useUiStore((s) => s.sidebarCollapsed)
  const toggleSidebar = useUiStore((s) => s.toggleSidebar)
  const appName = useAppName()

  // Keep the persisted user fresh (plan, balance, flags).
  const me = useQuery({ ...meQuery(), enabled: Boolean(token) })
  useEffect(() => {
    if (me.data) setUser(me.data)
  }, [me.data, setUser])

  const visible = area === 'admin' && !isAdmin(user) ? items.filter((i) => i.staff) : items
  // A dot on 「系统状态」 while a newer panel release is known: administrators only (the endpoint is
  // admin-only, so staff and the user area never ask).
  const update = useQuery({ ...updateStatusQuery(), enabled: area === 'admin' && isAdmin(user) })
  const dotOn = updateDue(update.data) ? UPDATE_NAV_ITEM : undefined
  const primary = visible.filter((i) => i.primary).slice(0, 4)
  const more = visible.filter((i) => !primary.includes(i))
  // The page behind "More" is open: the tab shows as current, like the other tabs do.
  const matchRoute = useMatchRoute()
  const moreActive = more.some((item) => Boolean(matchRoute({ to: item.to, fuzzy: true })))
  const home = area === 'admin' ? '/admin/dashboard' : '/dashboard'
  const sections = groupBySection(visible)

  return (
    <div className="min-h-dvh md:flex">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:start-2 focus:z-50 focus:rounded-input focus:bg-elevated focus:px-3 focus:py-2"
      >
        {t('core:a11y.skipToContent')}
      </a>

      {/* ---------------------------------------------------------------- sidebar */}
      <aside
        className={cx(
          'sticky top-0 hidden h-dvh shrink-0 flex-col bg-elevated shadow-[inset_-0.5px_0_0_var(--hairline)] md:flex',
          // The theme's default transition is 200 ms on the ease-apple-out curve; only where motion is welcome.
          'motion-safe:transition-[width]',
          collapsed ? 'w-18' : 'w-62',
        )}
      >
        <div
          className={cx(
            'flex h-14 shrink-0 items-center gap-2',
            collapsed ? 'flex-col justify-center px-2' : 'justify-between ps-5 pe-3',
          )}
        >
          <Link to={home} className="rounded-input" title={collapsed ? appName : undefined}>
            <Logo withText={!collapsed} />
          </Link>
          {collapsed ? null : (
            <Button
              isIconOnly
              size="sm"
              variant="ghost"
              aria-label={t('collapseSidebar')}
              onPress={toggleSidebar}
              className="text-label-secondary"
            >
              <PanelLeftClose className="size-5" aria-hidden="true" />
            </Button>
          )}
        </div>
        {collapsed ? (
          <div className="flex justify-center pb-1">
            <Button
              isIconOnly
              size="sm"
              variant="ghost"
              aria-label={t('expandSidebar')}
              onPress={toggleSidebar}
              className="text-label-secondary"
            >
              <PanelLeftOpen className="size-5" aria-hidden="true" />
            </Button>
          </div>
        ) : null}
        <nav aria-label={t('mainNavigation')} className="no-scrollbar flex-1 overflow-y-auto px-3 pt-1 pb-4">
          {sections.map(({ section, items: sectionItems }) => (
            <div key={section ?? 'main'} className="flex flex-col">
              {section ? (
                collapsed ? (
                  <div className="mx-3 my-2.5 h-px bg-hairline" aria-hidden="true" />
                ) : (
                  <div
                    id={`nav-section-${section}`}
                    className="px-3 pt-5 pb-1.5 text-caption font-semibold text-label-secondary"
                  >
                    {t(`sections.${section}`)}
                  </div>
                )
              ) : null}
              <ul
                className="flex flex-col gap-0.5"
                aria-labelledby={section && !collapsed ? `nav-section-${section}` : undefined}
                aria-label={section && collapsed ? t(`sections.${section}`) : undefined}
              >
                {sectionItems.map((item) => (
                  <li key={item.to}>
                    <SidebarLink
                      item={item}
                      label={t(item.label)}
                      collapsed={collapsed}
                      dot={item.to === dotOn}
                    />
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
        {isStaff(user) ? (
          <div className="shrink-0 p-3 shadow-[inset_0_0.5px_0_var(--hairline)]">
            <Link
              to={area === 'admin' ? '/dashboard' : '/admin/dashboard'}
              className={cx(
                'flex h-9 items-center gap-3 rounded-input px-3 text-subhead text-label-secondary transition-colors hover:bg-fill-quaternary hover:text-label',
                collapsed && 'justify-center px-0',
              )}
              title={collapsed ? (area === 'admin' ? t('userPanel') : t('adminPanel')) : undefined}
            >
              {area === 'admin' ? (
                <UserRound className="size-5 shrink-0" aria-hidden="true" />
              ) : (
                <Shield className="size-5 shrink-0" aria-hidden="true" />
              )}
              <span className={collapsed ? 'sr-only' : 'truncate'}>
                {area === 'admin' ? t('userPanel') : t('adminPanel')}
              </span>
            </Link>
          </div>
        ) : null}
      </aside>

      {/* ---------------------------------------------------------------- content */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="glass glass-border-b sticky top-0 z-30 flex h-14 items-center justify-between gap-3 px-4 sm:px-6">
          <div className="flex min-w-0 items-center gap-2.5">
            <Link to={home} className="rounded-input md:hidden">
              <Logo />
            </Link>
            <span className="truncate text-headline text-label md:text-subhead md:font-semibold md:text-label-secondary">
              {area === 'admin' ? t('adminPanel') : t('userPanel')}
            </span>
          </div>
          <div className="flex items-center gap-0.5">
            <LocaleToggle />
            <ThemeToggle />
            <UserMenu area={area} />
          </div>
        </header>

        <main
          id="main"
          tabIndex={-1}
          className="flex-1 px-4 pt-6 pb-[calc(6rem+env(safe-area-inset-bottom))] outline-none sm:px-6 md:pt-8 md:pb-16"
        >
          <Suspense fallback={<LoadingPage />}>
            <Outlet />
          </Suspense>
        </main>
      </div>

      {/* ---------------------------------------------------------------- mobile tab bar */}
      <nav
        aria-label={t('mainNavigation')}
        data-tabbar=""
        className="glass glass-border-t pb-safe fixed inset-x-0 bottom-0 z-30 md:hidden"
      >
        <ul className="mx-auto flex h-12.5 max-w-lg items-stretch justify-around px-1">
          {primary.map((item) => (
            <li key={item.to} className="flex flex-1">
              <TabLink item={item} label={t(item.label)} dot={item.to === dotOn} />
            </li>
          ))}
          {more.length > 0 ? (
            <li className="flex flex-1">
              <Dropdown>
                <Button
                  variant="ghost"
                  className={cx(
                    'size-full flex-col gap-0.5 rounded-none px-0 pt-1 text-tab [&_svg]:m-0',
                    moreActive ? 'font-semibold text-label-blue' : 'font-medium text-label-secondary',
                    'relative',
                  )}
                >
                  <Ellipsis className="size-6" aria-hidden="true" />
                  <span>{t('more')}</span>
                  {more.some((i) => i.to === dotOn) ? <NavDot className={TAB_DOT} /> : null}
                </Button>
                <Dropdown.Popover placement="top end" className="min-w-52">
                  <Dropdown.Menu aria-label={t('more')}>
                    {more.map((item) => (
                      <Dropdown.Item key={item.to} id={item.to} href={item.to} textValue={t(item.label)}>
                        <item.icon className="size-5 text-label-secondary" aria-hidden="true" />
                        <Label>{t(item.label)}</Label>
                        {item.to === dotOn ? <NavDot className="ms-auto" /> : null}
                      </Dropdown.Item>
                    ))}
                  </Dropdown.Menu>
                </Dropdown.Popover>
              </Dropdown>
            </li>
          ) : null}
        </ul>
      </nav>

      <ConfirmHost />
    </div>
  )
}

/** Splits nav items into sidebar sections (items without a section come first, ungrouped). */
function groupBySection(items: readonly NavItem[]) {
  const out: Array<{ section: NavSection | undefined; items: NavItem[] }> = []
  const loose = items.filter((i) => !i.section)
  if (loose.length) out.push({ section: undefined, items: loose })
  for (const section of NAV_SECTIONS) {
    const inSection = items.filter((i) => i.section === section)
    if (inSection.length) out.push({ section, items: inSection })
  }
  return out
}

/** The nav item that carries the update dot. */
const UPDATE_NAV_ITEM = '/admin/system'
/** Tab bar: the dot sits at the top-right corner of the centred 24 px icon (after the label in DOM order). */
const TAB_DOT = 'absolute top-1.5 start-1/2 ms-2'

/**
 * The red dot of a newer panel release. Its accessible text ("（有新版本）", after the item's label in
 * DOM order) is in `admin-system`, which loads only once a dot shows.
 */
function NavDot({ className }: { className?: string }) {
  return (
    <Suspense fallback={null}>
      <UpdateDot className={className} />
    </Suspense>
  )
}

function UpdateDot({ className }: { className?: string }) {
  const t = useT('admin-system')
  return (
    <span
      data-testid="update-dot"
      className={cx('pointer-events-none size-2 shrink-0 rounded-full bg-system-red', className)}
    >
      {' '}
      <span className="sr-only">{t('update.navBadge')}</span>
    </span>
  )
}

function SidebarLink({
  item,
  label,
  collapsed,
  dot,
}: {
  item: NavItem
  label: string
  collapsed: boolean
  dot?: boolean
}) {
  const Icon = item.icon
  return (
    <Link
      to={item.to}
      title={collapsed ? label : undefined}
      className={cx(
        'group relative flex h-9 items-center gap-3 rounded-input px-3 text-subhead text-label transition-colors duration-150',
        'hover:bg-fill-quaternary data-[status=active]:bg-selection data-[status=active]:font-semibold data-[status=active]:text-label-blue-soft',
        collapsed && 'justify-center px-0',
      )}
    >
      <Icon
        className="size-5 shrink-0 text-label-secondary group-data-[status=active]:text-label-blue-soft"
        aria-hidden="true"
      />
      <span className={collapsed ? 'sr-only' : 'truncate'}>{label}</span>
      {dot ? <NavDot className={collapsed ? 'absolute top-1.5 end-2.5' : 'ms-auto'} /> : null}
    </Link>
  )
}

function TabLink({ item, label, dot }: { item: NavItem; label: string; dot?: boolean }) {
  const Icon = item.icon
  return (
    <Link
      to={item.to}
      className="relative flex flex-1 flex-col items-center justify-center gap-0.5 pt-1 text-tab font-medium text-label-secondary data-[status=active]:font-semibold data-[status=active]:text-label-blue"
    >
      <Icon className="size-6" aria-hidden="true" />
      <span>{label}</span>
      {dot ? <NavDot className={TAB_DOT} /> : null}
    </Link>
  )
}

function UserMenu({ area }: { area: 'user' | 'admin' }) {
  const t = useT(['nav', 'common'])
  const user = useAuthStore((s) => s.user)
  const navigate = useNavigate()
  const initial = user?.email.charAt(0).toUpperCase() ?? '?'

  const logout = async () => {
    await userApi.logout().catch(() => undefined)
    // Ends the session; the query cache drops this account's data by itself (`bindSessionCache` in
    // `lib/queryClient.ts`: unobserved queries now, the shell's own as it unmounts — no refetch without a token).
    useAuthStore.getState().logout()
    toast(t('loggedOut'))
    await navigate({ to: '/login', replace: true })
  }

  return (
    <Dropdown>
      <Button variant="ghost" size="sm" isIconOnly aria-label={t('userMenu')} className="rounded-full">
        <Avatar size="sm" className="size-8">
          {user?.avatar_url ? <Avatar.Image src={user.avatar_url} alt="" /> : null}
          <Avatar.Fallback>{initial}</Avatar.Fallback>
        </Avatar>
      </Button>
      <Dropdown.Popover placement="bottom end" className="min-w-56">
        <Dropdown.Menu
          aria-label={t('userMenu')}
          onAction={(key) => {
            if (key === 'logout') void logout()
          }}
        >
          <Dropdown.Section>
            <Header>
              <span className="block text-caption text-label-secondary">{t('signedInAs')}</span>
              <span className="block truncate text-subhead text-label">{user?.email}</span>
            </Header>
          </Dropdown.Section>
          <Separator />
          <Dropdown.Item id="profile" href="/profile" textValue={t('user.profile')}>
            <UserRound className="size-4 text-label-secondary" aria-hidden="true" />
            <Label>{t('user.profile')}</Label>
          </Dropdown.Item>
          {isStaff(user) ? (
            <Dropdown.Item
              id="switch"
              href={area === 'admin' ? '/dashboard' : '/admin/dashboard'}
              textValue={area === 'admin' ? t('userPanel') : t('adminPanel')}
            >
              {area === 'admin' ? (
                <UserRound className="size-4 text-label-secondary" aria-hidden="true" />
              ) : (
                <Shield className="size-4 text-label-secondary" aria-hidden="true" />
              )}
              <Label>{area === 'admin' ? t('userPanel') : t('adminPanel')}</Label>
            </Dropdown.Item>
          ) : null}
          <Dropdown.Item id="logout" textValue={t('logout')} variant="danger">
            <LogOut className="size-4" aria-hidden="true" />
            <Label>{t('logout')}</Label>
          </Dropdown.Item>
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  )
}
