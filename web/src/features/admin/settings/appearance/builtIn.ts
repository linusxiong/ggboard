/**
 * The built-in landing texts (the `landing` dictionaries), shown as placeholders, in the preview, and as a starting
 * point for cards and questions. Read as data, not through `t`: a text the landing page does not have (any more) is
 * simply not offered.
 */
import { queryOptions, useQuery } from '@tanstack/react-query'
import { useMemo } from 'react'
import type { Dict } from '@/i18n'
import { guestConfigQuery } from '@/lib/api/queries'
import type { GuestConfig, LandingFaq, LandingFeature, LandingIcon, Locale } from '@/lib/api/types'
import { TEXT_LIMITS, type TextField } from './model'

/** What decides which built-in cards and questions this site shows. */
type SiteFacts = Partial<Pick<GuestConfig, 'allow_user_rule_profile' | 'passkey_enabled'>>

/** Built-in cards, `[icon, id in `features`]`, as `-landing/content.ts` shows them. */
const cardsOf = (site: SiteFacts): Array<[LandingIcon, string]> => [
  ['route', site.allow_user_rule_profile === false ? 'rulesFixed' : 'rules'],
  ['globe', 'protocols'],
  ['devices', 'clients'],
  ['gauge', 'usage'],
  ['shield', 'rotate'],
  ['lock', site.passkey_enabled ? 'securityPasskey' : 'security'],
]
/** Built-in questions, by id in `faq`. */
const questionsOf = (site: SiteFacts): string[] => [
  'software',
  'devices',
  'expiry',
  ...(site.allow_user_rule_profile === false ? [] : ['rules']),
  'leak',
]

export interface BuiltInContent {
  texts: Partial<Record<TextField, string>>
  features: LandingFeature[]
  faq: LandingFaq[]
}

const textAt = (dict: Dict, path: string): string => {
  const node = path
    .split('.')
    .reduce<string | Dict | undefined>((d, key) => (typeof d === 'object' ? d[key] : undefined), dict)
  return typeof node === 'string' ? node : ''
}

export function readBuiltIn(dict: Dict, site: SiteFacts = {}): BuiltInContent {
  const fields = Object.keys(TEXT_LIMITS) as TextField[]
  return {
    texts: Object.fromEntries(
      fields.map((field) => [field, textAt(dict, `content.${field}`)]).filter(([, value]) => value),
    ) as BuiltInContent['texts'],
    features: cardsOf(site)
      .map(([icon, id]) => ({
        icon,
        title: textAt(dict, `features.${id}.title`),
        body: textAt(dict, `features.${id}.body`),
      }))
      .filter((card) => card.title),
    faq: questionsOf(site)
      .map((id) => ({ q: textAt(dict, `faq.${id}.q`), a: textAt(dict, `faq.${id}.a`) }))
      .filter((item) => item.q && item.a),
  }
}

/** The same modules `loadNamespace('landing')` loads, so they are fetched once. */
const LOADERS: Readonly<Record<Locale, () => Promise<{ default: unknown }>>> = {
  'zh-CN': () => import('@/i18n/zh-CN/landing.json'),
  en: () => import('@/i18n/en/landing.json'),
}
const landingTextsQuery = (locale: Locale) =>
  queryOptions({
    queryKey: ['landing-texts', locale] as const,
    queryFn: async () => (await LOADERS[locale]()).default as Dict,
    staleTime: Number.POSITIVE_INFINITY,
  })
const NO_TEXTS: Dict = {}

/**
 * Built-in texts of `locale`; empty until its dictionary is there (a few kB, loaded once). They are final once
 * `ready`: which questions there are also depends on the site's config.
 */
export function useBuiltInContent(locale: Locale): BuiltInContent & { ready: boolean; error: Error | null } {
  const site = useQuery(guestConfigQuery())
  const { data: dict, error } = useQuery(landingTextsQuery(locale))
  const ready = dict !== undefined && !site.isPending
  return useMemo(
    () => ({ ...readBuiltIn(dict ?? NO_TEXTS, site.data), ready, error }),
    [dict, site.data, ready, error],
  )
}
