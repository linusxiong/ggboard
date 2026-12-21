/**
 * The built-in landing texts (the `landing` dictionaries), shown as placeholders, in the preview, and as a starting
 * point for cards and questions. Read as data, not through `t`: a text the landing page does not have (any more) is
 * simply not offered.
 */
import { useEffect, useState } from 'react'
import type { Dict } from '@/i18n'
import type { LandingFaq, LandingFeature, LandingIcon, Locale } from '@/lib/api/types'
import { ITEM_LIMITS, MAX_FAQ, MAX_FEATURES, type TextField } from './model'

const TEXT_KEYS: Readonly<Record<TextField, string>> = {
  eyebrow: 'hero.eyebrow',
  title: 'hero.title',
  highlight: 'hero.highlight',
  subtitle: 'hero.subtitle',
  cta_primary: 'hero.ctaPrimary',
  cta_secondary: 'hero.ctaSecondary',
  features_title: 'features.title',
  plans_title: 'plans.title',
  plans_subtitle: 'plans.subtitle',
  cta_title: 'cta.title',
  cta_body: 'cta.body',
}
/** Icon of a built-in card, by its id in `features.items`. */
const FEATURE_ICONS: Readonly<Record<string, LandingIcon>> = {
  protocols: 'shield',
  rules: 'route',
  clients: 'devices',
}

export interface BuiltInContent {
  texts: Partial<Record<TextField, string>>
  features: LandingFeature[]
  faq: LandingFaq[]
}

const at = (dict: Dict, path: string): string | Dict | undefined =>
  path
    .split('.')
    .reduce<string | Dict | undefined>(
      (node, key) => (typeof node === 'object' ? node[key] : undefined),
      dict,
    )
/** The entries of `path` (`{id: {…}}`). */
const items = (dict: Dict, path: string): Array<[string, Dict]> =>
  Object.entries(at(dict, path) ?? {}).filter((e): e is [string, Dict] => typeof e[1] === 'object')
const text = (node: Dict, key: string) => {
  const value = node[key]
  return typeof value === 'string' ? value : ''
}

export function readBuiltIn(dict: Dict): BuiltInContent {
  const texts: BuiltInContent['texts'] = {}
  for (const [field, key] of Object.entries(TEXT_KEYS) as Array<[TextField, string]>) {
    const value = at(dict, key)
    if (typeof value === 'string') texts[field] = value
  }
  return {
    texts,
    features: items(dict, 'features.items')
      .map(([id, card]) => ({
        icon: FEATURE_ICONS[id] ?? 'sparkles',
        title: text(card, 'title').slice(0, ITEM_LIMITS.title),
        body: text(card, 'body').slice(0, ITEM_LIMITS.body),
      }))
      .filter((card) => card.title)
      .slice(0, MAX_FEATURES),
    faq: items(dict, 'faq.items')
      .map(([, item]) => ({ q: text(item, 'q'), a: text(item, 'a') }))
      .filter((item) => item.q && item.a)
      .slice(0, MAX_FAQ),
  }
}

/** The same modules `loadNamespace('landing')` loads, so they are fetched once. */
const LOADERS: Readonly<Record<Locale, () => Promise<{ default: unknown }>>> = {
  'zh-CN': () => import('@/i18n/zh-CN/landing.json'),
  en: () => import('@/i18n/en/landing.json'),
}
const loaded = new Map<Locale, BuiltInContent>()
const EMPTY: BuiltInContent = { texts: {}, features: [], faq: [] }

/** Built-in texts of `locale`; empty until its dictionary is there (a few kB, loaded once). */
export function useBuiltInContent(locale: Locale): BuiltInContent {
  const [, setCount] = useState(0)
  useEffect(() => {
    if (loaded.has(locale)) return
    let live = true
    LOADERS[locale]().then(
      (module) => {
        loaded.set(locale, readBuiltIn(module.default as Dict))
        if (live) setCount((n) => n + 1)
      },
      // No placeholders then: the editor works without them.
      () => undefined,
    )
    return () => {
      live = false
    }
  }, [locale])
  return loaded.get(locale) ?? EMPTY
}
