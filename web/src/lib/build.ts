/**
 * Notices that a newer frontend has been deployed while this tab still runs an older one.
 *
 * `pnpm build` writes `<meta name="ggboard-build" content="<id>">` into every page (vite.config.ts) and the server
 * sends the id of the frontend it serves in `X-GGBoard-Build` on every response (internal/router). The API client
 * hands each response to `observeResponse` (no extra request); a tab that has seen no id for 30 minutes asks once
 * with `HEAD /healthz` when it becomes visible again (`watchBuild`, also on the public pages that make no API call).
 * A different id makes the tab stale: the chunks it has not loaded yet are gone from the server, so the next
 * navigation to another page becomes a full page load (`guardStaleNavigation`) and `onStale` listeners (the notice,
 * router.tsx) run once per new id. Dev builds have no meta: everything here is then off.
 *
 * Dependency-free: it is part of the entry of every page.
 */
import type { RouterHistory } from '@tanstack/react-router'

export const BUILD_HEADER = 'X-GGBoard-Build'
/** Without an id seen for this long, a tab that becomes visible asks the server. */
export const RECHECK_MS = 30 * 60_000

type NavigationBlocker = Parameters<RouterHistory['block']>[0]
type BlockerArgs = Parameters<NavigationBlocker['blockerFn']>[0]

/** Page loads go through here, so tests can watch them (jsdom's `location` cannot be spied on). */
export const documentNav = {
  assign: (href: string) => window.location.assign(href),
  replace: (href: string) => window.location.replace(href),
  reload: () => window.location.reload(),
}

const readMeta = () => document.querySelector<HTMLMetaElement>('meta[name="ggboard-build"]')?.content ?? ''

let page = readMeta()
let server = ''
/** When the server last told us its id; the page itself counts (it was just served). */
let seenAt = Date.now()
const notified = new Set<string>()
const listeners = new Set<(id: string) => void>()

/** True when the server serves another build than the one this page was loaded from. */
export const isStale = () => page !== '' && server !== '' && server !== page

/** Records the id the server sent (`X-GGBoard-Build`); a new, different one notifies the listeners once. */
export function observeBuild(id: string | null | undefined, now = Date.now()) {
  if (!page || !id) return
  server = id
  seenAt = now
  if (id === page || notified.has(id)) return
  notified.add(id)
  for (const listener of listeners) listener(id)
}

export const observeResponse = (res: Response) => observeBuild(res.headers.get(BUILD_HEADER))

/** Runs `listener` once for every new build id the server reports after this page's. */
export function onStale(listener: (id: string) => void): () => void {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

/** When the tab becomes visible and no id has been seen for `RECHECK_MS`: one `HEAD /healthz`. */
export function watchBuild(): () => void {
  const check = () => {
    const now = Date.now()
    if (!page || document.visibilityState !== 'visible' || now - seenAt < RECHECK_MS) return
    seenAt = now // one request per window, also when it fails
    fetch('/healthz', { method: 'HEAD', cache: 'no-store' }).then(observeResponse, () => undefined)
  }
  document.addEventListener('visibilitychange', check)
  return () => document.removeEventListener('visibilitychange', check)
}

/**
 * Once the tab is stale, a navigation to another page loads that page from the server instead of rendering it
 * here, but only after every other blocker (the unsaved-changes guards, `useBlocker`) has let it go: the history
 * runs blockers in order and stops at the first that blocks, so this one, registered first, runs the later ones
 * itself and loads the page only if none of them blocks. Same-page navigations (search changes: tabs, filters, a
 * settings group) stay in the app: they need no new chunk, and drafts kept across them must survive.
 */
export function guardStaleNavigation(history: RouterHistory): () => void {
  const self: NavigationBlocker = {
    enableBeforeUnload: false,
    blockerFn: async (args: BlockerArgs) => {
      const { currentLocation: from, nextLocation: to, action } = args
      // Also the router's own document navigations: they pass the current location as the next one.
      if (!isStale() || from.pathname === to.pathname) return false
      const blockers = history._getBlockers()
      for (const other of blockers.slice(blockers.indexOf(self) + 1)) {
        if (await other.blockerFn(args)) return true
      }
      // The guards have had their say: no second, native "leave site?" prompt for the same navigation.
      history._ignoreNextBeforeUnload?.(to.href)
      if (action === 'PUSH') documentNav.assign(to.href)
      else if (action === 'REPLACE') documentNav.replace(to.href)
      else {
        // Back / forward: the browser is already at `to`. Never settle, so the history does not step back meanwhile.
        documentNav.reload()
        return new Promise<boolean>(() => undefined)
      }
      return true
    },
  }
  return history.block(self)
}

/** @internal tests: start over as a page loaded from build `id`. */
export function resetBuild(id = readMeta()) {
  page = id
  server = ''
  seenAt = Date.now()
  notified.clear()
}
