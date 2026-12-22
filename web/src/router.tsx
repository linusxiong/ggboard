import { createRouter } from '@tanstack/react-router'
import { LoadingPage } from '@/components/LoadingPage'
import { NotFound } from '@/components/NotFound'
import { RouteError } from '@/components/RouteError'
import {
  setMfaReauthRequiredHandler,
  setMfaSetupRequiredHandler,
  setUnauthorizedHandler,
} from '@/lib/api/client'
import { loadNamespaces, t } from '@/i18n'
import { guardStaleNavigation, onStale } from '@/lib/build'
import { recoverPreloadError } from '@/lib/chunkReload'
import { toast } from '@/lib/toast'
import { showUpdateNotice } from '@/lib/updateNotice'
import { routeTree } from './routeTree.gen'

export const router = createRouter({
  routeTree,
  defaultPreload: 'intent',
  // Let React Query decide freshness (authenticated areas); the router just triggers loaders.
  defaultPreloadStaleTime: 0,
  defaultPendingComponent: () => <LoadingPage />,
  defaultPendingMs: 400,
  defaultPendingMinMs: 200,
  defaultErrorComponent: RouteError,
  defaultNotFoundComponent: NotFound,
  scrollRestoration: true,
})

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

// The data in the HTML (`gg-data`, lib/publicData.ts) is as old as the page: it answers the first load, nothing later.
const dropBootData = router.subscribe('onResolved', () => {
  dropBootData()
  document.getElementById('gg-data')?.remove()
})

// A newer frontend is deployed (lib/build.ts). Registered before any `useBlocker`: it lets the unsaved-changes guards
// decide first, then loads the next page from the server. The notice stays until dismissed, once per new build.
guardStaleNavigation(router.history)
onStale(() => void showUpdateNotice())

// A chunk of the page being navigated to failed to load (Vite's preload helper): reload that page once instead of
// rendering its error (lib/chunkReload.ts). Hover preloads are left alone: they must not reload the page under the
// user, and a failure surfaces again, in the error component, if the user does go there.
window.addEventListener('vite:preloadError', (event) =>
  recoverPreloadError(event, router.state.status === 'pending', () =>
    // The navigation got past the unsaved-changes guards already: no native prompt on top.
    router.history._ignoreNextBeforeUnload?.(location.href),
  ),
)

// 401 on an authenticated request → session cleared in the API client → back to login.
setUnauthorizedHandler(() => {
  const { pathname, searchStr } = router.state.location
  if (pathname === '/login') return
  void router.navigate({ to: '/login', search: { redirect: `${pathname}${searchStr}` }, replace: true })
})

// ---- FE-1 ---- admin/staff API → 403 `mfa_setup_required` → enable 2FA first (profile → security tab).
setMfaSetupRequiredHandler(() => {
  const { pathname } = router.state.location
  if (pathname === '/profile') return
  void router.navigate({ to: '/profile', search: { tab: 'security' }, replace: true })
  void loadNamespaces(['security']).then(() => toast.warning(t('security', 'mfaRequired.toast')))
})

// Admin/staff API → 403 `mfa_reauth_required` (session cleared in the API client) → sign in again with the
// 2FA code or a passkey, then come back.
setMfaReauthRequiredHandler(() => {
  const { pathname, searchStr } = router.state.location
  void loadNamespaces(['security']).then(() => toast.warning(t('security', 'mfaRequired.reauth')))
  if (pathname === '/login') return
  void router.navigate({ to: '/login', search: { redirect: `${pathname}${searchStr}` }, replace: true })
})
