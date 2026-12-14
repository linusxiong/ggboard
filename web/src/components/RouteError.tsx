import type { ErrorComponentProps } from '@tanstack/react-router'
import { lazy, Suspense, useState } from 'react'
import { isChunkLoadError, isReloading, reloadOnce } from '@/lib/chunkReload'

const RouteErrorPage = lazy(() => import('./RouteErrorPage'))

/**
 * Router `errorComponent` — lazy body, self-contained Suspense (works for any route level). A chunk that failed
 * to load (a tab still on the previous build after a deploy) reloads the page once instead (lib/chunkReload.ts):
 * the error page's retry would ask for the same missing file. The guard said no → the error page after all.
 */
export function RouteError(props: ErrorComponentProps) {
  // Decided once, on the first render: a started reload reports true again, so StrictMode's second call is a no-op.
  const [recovering] = useState(() => (isChunkLoadError(props.error) || isReloading()) && reloadOnce())
  if (recovering) return <div className="min-h-[50dvh]" />
  return (
    <Suspense fallback={<div role="alert" className="min-h-[50dvh]" />}>
      <RouteErrorPage {...props} />
    </Suspense>
  )
}
