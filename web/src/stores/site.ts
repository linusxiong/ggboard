/**
 * Site brand — settings `app_name` and `logo` — for the chrome every page shares: the word mark and logo in the
 * headers and sidebar, and the `document.title` suffix. Not persisted.
 *
 * It starts from the HTML: the Go server (internal/static) writes `app_name` into
 * `<meta name="application-name">` and `logo` into `<meta name="gg-logo">`, so the first paint already shows
 * the site's brand, also on pages that never fetch `/guest/config`. Every `/guest/config` response then keeps it
 * current (`lib/api/guest.ts`), e.g. right after an admin renames the site.
 */
import { create } from 'zustand'

/** The name built into the HTML (web/index.html, manifest.webmanifest); internal/static swaps in `app_name`. */
export const BUILD_BRAND = 'GG Bond'

export interface SiteBrand {
  /** `app_name`, never empty. */
  name: string
  /** `logo` (an http(s) URL), `''` for the built-in mark. */
  logo: string
}

function metaContent(name: string): string {
  if (typeof document === 'undefined') return ''
  return document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content.trim() ?? ''
}

function normalize(name: string | undefined, logo: string | undefined): SiteBrand {
  const url = logo?.trim() ?? ''
  return { name: name?.trim() || BUILD_BRAND, logo: /^https?:\/\//i.test(url) ? url : '' }
}

/** The brand the server wrote into the current document. */
export function brandFromDocument(): SiteBrand {
  return normalize(metaContent('application-name'), metaContent('gg-logo'))
}

export const useSiteStore = create<SiteBrand>()(() => brandFromDocument())

/** Adopts the brand of a `/guest/config` response. */
export function applySiteBrand(config: { app_name?: string; logo?: string }) {
  const next = normalize(config.app_name, config.logo)
  const current = useSiteStore.getState()
  if (current.name !== next.name || current.logo !== next.logo) useSiteStore.setState(next)
}

/** `app_name`, never empty. */
export const useAppName = () => useSiteStore((s) => s.name)
