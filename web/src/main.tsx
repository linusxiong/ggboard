import { StrictMode, startTransition } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider } from '@tanstack/react-router'
import { ErrorBoundary } from '@/components/ErrorBoundary'
import { FirstCommit } from '@/components/FirstCommit'
import { watchBuild } from '@/lib/build'
import { keepPasswordManagersUsable } from '@/lib/passwordManagers'
import { carryInputs, isPrerendering } from '@/lib/snapshot'
import { loadNamespaces, syncDocumentLanguage } from '@/i18n'
import { syncTheme } from '@/lib/theme'
import { useAuthStore } from '@/stores/auth'
import { router } from './router'
import './styles/index.css'

// Bootstrap before the first render: theme attribute, <html lang>, and start fetching the
// always-needed `core` dictionary in parallel with the route chunks.
syncTheme()
syncDocumentLanguage()
// Before any modal: password-manager menus stay usable over a modal's `inert` backdrop.
keepPasswordManagersUsable()
const core = loadNamespaces(['core'])
// A tab left in the background asks once whether a newer frontend has been deployed (lib/build.ts).
watchBuild()
// Signed-in users will land in the app shell: fetch React Query in parallel with the routes.
if (useAuthStore.getState().token) void import('@/lib/queryClient')

const container = document.getElementById('root')
if (!container) throw new Error('#root missing')

/**
 * Prerendered public routes (`scripts/prerender.mjs` → dist/index.html, dist/login/index.html, …) ship a
 * static snapshot of the page inside #root so the browser paints it before any JS runs (FCP/LCP on slow
 * mobile). The client does not hydrate — a snapshot taken from a client render can never match hydration
 * (`useId` values differ) — it waits for the matched route instead (loader data, route chunk,
 * dictionaries) so the first commit is the complete page, and `createRoot` swaps the snapshot for an
 * identical tree in one frame: no blank flash, no Suspense fallback, no layout shift.
 * The snapshot page loads the app through a tiny boot script only after its first paint has been reported
 * (FCP/LCP stay on the static paint); fields typed into before the swap are carried over.
 * A snapshot knows no visitor: session-dependent parts ship in both variants, and the boot script picks one
 * before that paint (scripts/session-mark.mjs), so a signed-in visitor never sees the signed-out page.
 * `window.__GG_PRERENDER__` is set by the prerender script: same path, then it reads the snapshot.
 */
const prerendering = isPrerendering()
const hasSnapshot = container.firstElementChild !== null

async function boot(root: HTMLElement) {
  if (hasSnapshot || prerendering) {
    // A failed loader still renders (error component); never keep the snapshot forever.
    await Promise.all([router.load(), core]).catch(() => undefined)
  } else {
    void core
  }
  const carried = hasSnapshot ? carryInputs(root) : null
  const app = (
    <StrictMode>
      <ErrorBoundary>
        <FirstCommit root={root} carried={carried} prerendering={prerendering}>
          <RouterProvider router={router} />
        </FirstCommit>
      </ErrorBoundary>
    </StrictMode>
  )
  const reactRoot = createRoot(root)
  // Behind a snapshot the page is already on screen: render it in slices instead of one long task. The swap itself
  // still happens in one commit. Not with a form: what is typed between `carryInputs` and the swap would be lost.
  if (hasSnapshot && !root.querySelector('form')) startTransition(() => reactRoot.render(app))
  else reactRoot.render(app)
}

void boot(container)
