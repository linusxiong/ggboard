/**
 * Site brand — settings `app_name`, `logo`, `logo_dark`, `logo_display`, `favicon` and `brand_accent`
 * (docs/BRANDING.md) — for the chrome every page shares: the word mark and logo in the headers and sidebar, the
 * accent colour, the tab icon, and the `document.title` suffix. Not persisted.
 *
 * It starts from the HTML: the Go server (internal/static) writes `app_name` into `<meta name="application-name">`,
 * the logo into the `gg-logo*` metas, the accent into `<html data-accent>` and the icon into `<link rel="icon">`, so
 * the first paint already shows the site's brand, also on pages that never fetch `/guest/config`. Every
 * `/guest/config` response then keeps it current (`lib/api/guest.ts`), e.g. right after an admin saves a new logo.
 */
import { create } from 'zustand'
import type { BrandAccent, GuestConfig, LogoDisplay } from '@/lib/api/types'

/** The name built into the HTML (web/index.html, manifest.webmanifest); internal/static swaps in `app_name`. */
export const BUILD_BRAND = 'GG Bond'

/** `brand_accent` presets in display order; every one but blue has its colours in `styles/brand.css`. */
export const BRAND_ACCENTS: readonly BrandAccent[] = [
  'blue',
  'indigo',
  'purple',
  'pink',
  'red',
  'orange',
  'green',
  'teal',
  'graphite',
]

export interface SiteBrand {
  /** `app_name`, never empty. */
  name: string
  /** `logo`: an http(s) URL or a `/brand/…` path, `''` for the built-in mark. */
  logo: string
  /** `logo_dark`, `''` = `logo` in both appearances. */
  logoDark: string
  display: LogoDisplay
  accent: BrandAccent
  /** The tab icon in use: `favicon`, else `logo`, `''` for the built-in one. */
  favicon: string
}

type BrandSource = Partial<
  Pick<GuestConfig, 'app_name' | 'logo' | 'logo_dark' | 'logo_display' | 'favicon'> & { accent: string }
>

/** An image setting: an http(s) URL or an uploaded image, `/brand/<hash>.<ext>`. Anything else counts as unset. */
export const isImageValue = (value: string) => /^(https?:\/\/|\/brand\/)/i.test(value)

function image(value: string | undefined): string {
  const url = value?.trim() ?? ''
  return isImageValue(url) ? url : ''
}

function normalize(source: BrandSource): SiteBrand {
  const logo = image(source.logo)
  return {
    name: source.app_name?.trim() || BUILD_BRAND,
    logo,
    logoDark: image(source.logo_dark),
    display: source.logo_display === 'image' ? 'image' : 'icon_text',
    accent: BRAND_ACCENTS.find((a) => a === source.accent) ?? 'blue',
    favicon: image(source.favicon) || logo,
  }
}

const metaContent = (name: string) =>
  document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`)?.content ?? ''

/** The brand the server wrote into the current document. */
export function brandFromDocument(): SiteBrand {
  if (typeof document === 'undefined') return normalize({})
  return normalize({
    app_name: metaContent('application-name'),
    logo: metaContent('gg-logo'),
    logo_dark: metaContent('gg-logo-dark'),
    logo_display: metaContent('gg-logo-display') as LogoDisplay,
    accent: document.documentElement.dataset.accent,
    // The built-in icon is not an image value (`/favicon.svg`), so it reads as unset.
    favicon: document.querySelector('link[rel="icon"]')?.getAttribute('href') ?? '',
  })
}

export const useSiteStore = create<SiteBrand>()(() => brandFromDocument())

/** `<link>` icons of web/index.html: `[rel, built-in href, built-in type]`. */
const ICON_LINKS = [
  ['icon', '/favicon.svg', 'image/svg+xml'],
  ['apple-touch-icon', '/apple-touch-icon.png', ''],
] as const

/** Brings the document in line with the brand: `<html data-accent>` (absent for blue) and the icon links. */
function applyToDocument({ accent, favicon }: SiteBrand) {
  const root = document.documentElement
  if (accent === 'blue') delete root.dataset.accent
  else root.dataset.accent = accent
  for (const [rel, builtIn, type] of ICON_LINKS) {
    const link = document.querySelector(`link[rel="${rel}"]`)
    const href = favicon || builtIn
    if (!link || link.getAttribute('href') === href) continue
    // The type belongs to the built-in file; without it the browser goes by the response.
    if (!favicon && type) link.setAttribute('type', type)
    else link.removeAttribute('type')
    link.setAttribute('href', href)
  }
}

/** Adopts the brand of a `/guest/config` response. */
export function applySiteBrand(config: BrandSource) {
  const next = normalize(config)
  const current = useSiteStore.getState()
  if ((Object.keys(next) as (keyof SiteBrand)[]).some((key) => current[key] !== next[key]))
    useSiteStore.setState(next)
  applyToDocument(next)
}

/** `app_name`, never empty. */
export const useAppName = () => useSiteStore((s) => s.name)
