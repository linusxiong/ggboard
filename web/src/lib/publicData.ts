/**
 * Public data for the landing/auth pages WITHOUT React Query: those pages must stay inside the
 * 120 KB first-load budget, and React Query (~11 KB gz) only loads with the authenticated
 * shells. Promises are cached for the session; the shells re-read through React Query.
 *
 *   loader: () => getGuestConfig().catch(() => null)      // route loader
 *   const config = Route.useLoaderData()                   // component
 *
 * The Go server puts both answers into the HTML (`<script type="application/json" id="gg-data">`,
 * docs/BRANDING.md §5): the config on every page, the plans on the landing page. They are used instead of the
 * two requests, so nothing the first commit needs is still on its way. Without the block (Vite dev server, an
 * older binary) or with one that cannot be read, the requests are made as before.
 */
import * as guestApi from '@/lib/api/guest'
import type { GuestConfig, Plan } from '@/lib/api/types'
import { type BootData, readBootData } from '@/lib/bootData'
import { applySiteBrand } from '@/stores/site'

let boot: BootData | undefined
function bootData(): BootData {
  if (!boot) {
    boot = readBootData()
    // Same as every `/guest/config` response (lib/api/guest.ts).
    if (boot.config) applySiteBrand(boot.config)
  }
  return boot
}

let configPromise: Promise<GuestConfig> | null = null
let plansPromise: Promise<Plan[]> | null = null

export function getGuestConfig(): Promise<GuestConfig> {
  const { config } = bootData()
  configPromise ??= config
    ? Promise.resolve(config)
    : guestApi.config().catch((error: unknown) => {
        configPromise = null
        throw error
      })
  return configPromise
}

export function getGuestPlans(): Promise<Plan[]> {
  const { plans } = bootData()
  // Low priority: the plans section is below the fold; the config and the route chunks go first.
  plansPromise ??= plans
    ? Promise.resolve(plans)
    : guestApi.plans(undefined, 'low').catch((error: unknown) => {
        plansPromise = null
        throw error
      })
  return plansPromise
}

/** The plans that came with the HTML, for a first render that waits for nothing. */
export const bootPlans = (): Plan[] | undefined => bootData().plans

/** Drops everything kept so far, as a new page load does (tests). */
export function forgetPublicData(): void {
  boot = undefined
  configPromise = null
  plansPromise = null
}

/** Resolves `null` instead of blocking a route loader when the backend is slow. */
export function withDeadline<T>(promise: Promise<T>, ms = 3000): Promise<T | null> {
  return Promise.race([promise, new Promise<null>((resolve) => setTimeout(() => resolve(null), ms))]).catch(
    () => null,
  )
}
