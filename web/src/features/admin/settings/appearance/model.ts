/**
 * Appearance settings (docs/BRANDING.md §1, §3): the fixed choices, the limits, and the pure operations behind the
 * editors. The server checks everything again; its problems come back under the same dotted paths.
 */
import type {
  FooterLink,
  HeroEffect,
  LandingContent,
  LandingFaq,
  LandingFeature,
  LandingIcon,
  LandingSection,
  Locale,
} from '@/lib/api/types'
import { isImageValue } from '@/stores/site'

export const LANDING_SECTIONS: readonly LandingSection[] = [
  'features',
  'routing',
  'plans',
  'steps',
  'clients',
  'faq',
  'cta',
]
export const HERO_EFFECTS: readonly HeroEffect[] = ['network', 'particles', 'aurora', 'none']
export const LANDING_ICONS: readonly LandingIcon[] = [
  'shield',
  'route',
  'devices',
  'bolt',
  'globe',
  'lock',
  'sparkles',
  'gauge',
  'server',
  'support',
  'wallet',
  'play',
]
export const CONTENT_LOCALES: readonly Locale[] = ['zh-CN', 'en']

export const MAX_FEATURES = 6
export const MAX_FAQ = 12
export const MAX_LINKS = 8

/** The single texts of a locale (everything but the two lists). */
export type TextField = Exclude<keyof LandingContent, 'features' | 'faq'>
/** Characters per text. */
export const TEXT_LIMITS: Readonly<Record<TextField, number>> = {
  eyebrow: 60,
  title: 80,
  highlight: 80,
  subtitle: 300,
  cta_primary: 80,
  cta_secondary: 80,
  features_title: 80,
  plans_title: 80,
  plans_subtitle: 300,
  cta_title: 80,
  cta_body: 300,
}
export const ITEM_LIMITS = { title: 80, body: 300, q: 120, a: 1000, label: 40 } as const
export const FOOTER_TEXT_LIMIT = 300

/** Messages by path below a setting (`zh-CN.features.0.icon`), as the server sends them. */
export type NestedErrors = Readonly<Record<string, string>>

const NONE: NestedErrors = {}

/** The part of `errors` below `prefix`, with the prefix removed. Without any it is always the same object. */
export function errorsBelow(errors: NestedErrors, prefix: string): NestedErrors {
  const below = Object.entries(errors).filter(([path]) => path.startsWith(`${prefix}.`))
  if (below.length === 0) return NONE
  return Object.fromEntries(below.map(([path, message]) => [path.slice(prefix.length + 1), message]))
}

// ---------------------------------------------------------------- reading stored values

export type ContentByLocale = Partial<Record<Locale, LandingContent>>

const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v)

const NO_CONTENT: ContentByLocale = {}
export const readContent = (value: unknown): ContentByLocale => (isObject(value) ? value : NO_CONTENT)
export const readLinks = (value: unknown): FooterLink[] =>
  Array.isArray(value) ? value.filter((l): l is FooterLink => isObject(l)) : []

/** All sections in display order: the shown ones as stored, then the hidden ones where `previous` had them. */
export function orderSections(
  shown: readonly LandingSection[],
  previous: readonly LandingSection[] = LANDING_SECTIONS,
): LandingSection[] {
  const visible = shown.filter((s, i) => LANDING_SECTIONS.includes(s) && shown.indexOf(s) === i)
  // The previous order already says this: hidden sections keep their place in it.
  const kept = previous.filter((s) => visible.includes(s))
  if (kept.length === visible.length && kept.every((s, i) => s === visible[i])) return [...previous]
  return [...visible, ...LANDING_SECTIONS.filter((s) => !visible.includes(s))]
}

// ---------------------------------------------------------------- editing

export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
  const next = [...list]
  next.splice(to, 0, ...next.splice(from, 1))
  return next
}

/** `content` with one field of one locale replaced; empty fields and empty locales are left out (= built-in). */
export function withField<K extends keyof LandingContent>(
  content: ContentByLocale,
  locale: Locale,
  field: K,
  value: LandingContent[K],
): ContentByLocale {
  const { [field]: _old, ...rest } = content[locale] ?? {}
  const texts: LandingContent = value?.length ? { ...rest, [field]: value } : rest
  const { [locale]: _locale, ...others } = content
  return Object.keys(texts).length ? { ...others, [locale]: texts } : others
}

/** `content` with the questions of `from`, which are edited on a page of their own. */
export const withQuestionsOf = (content: ContentByLocale, from: ContentByLocale): ContentByLocale =>
  CONTENT_LOCALES.reduce((all, locale) => withField(all, locale, 'faq', from[locale]?.faq), content)

// ---------------------------------------------------------------- saving

const blank = (v: string | undefined) => !v?.trim()
const isBlankFeature = (f: LandingFeature) => blank(f.title) && blank(f.body)
export const isBlankFaq = (f: LandingFaq) => blank(f.q) && blank(f.a)
const isBlankLink = (l: FooterLink) => blank(l.label) && blank(l.url)

/** Drops the rows an administrator added and left empty, so rows and saved items keep the same numbers. */
export function withoutBlankRows(key: string, value: unknown): unknown {
  if (key === 'footer_links') return readLinks(value).filter((l) => !isBlankLink(l))
  if (key !== 'landing_content') return value
  let content = readContent(value)
  for (const locale of CONTENT_LOCALES) {
    const { features, faq } = content[locale] ?? {}
    if (features)
      content = withField(
        content,
        locale,
        'features',
        features.filter((f) => !isBlankFeature(f)),
      )
    if (faq)
      content = withField(
        content,
        locale,
        'faq',
        faq.filter((f) => !isBlankFaq(f)),
      )
  }
  return content
}

const LINK_RE = /^(https?:\/\/[^\s/]+\S*|mailto:[^\s@]+@[^\s@]+)$/i
export const isLink = (url: string) => LINK_RE.test(url.trim())
export const isImageInput = (value: string) => isImageValue(value.trim()) && !/\s/.test(value.trim())

export interface AppearanceMessages {
  required: string
  link: string
  image: string
}

/** Problems found before saving, by full path (`footer_links.1.url`); `{}` for keys without rules here. */
export function validateAppearance(
  key: string,
  value: unknown,
  msg: AppearanceMessages,
): Record<string, string> {
  const errors: Record<string, string> = {}
  if (key === 'logo' || key === 'logo_dark' || key === 'favicon') {
    if (typeof value === 'string' && value.trim() !== '' && !isImageInput(value)) errors[key] = msg.image
  } else if (key === 'footer_links') {
    readLinks(value).forEach((l, i) => {
      if (blank(l.label)) errors[`${key}.${i}.label`] = msg.required
      if (!isLink(l.url ?? '')) errors[`${key}.${i}.url`] = msg.link
    })
  } else if (key === 'landing_content') {
    const content = readContent(value)
    for (const locale of CONTENT_LOCALES) {
      content[locale]?.features?.forEach((f, i) => {
        if (blank(f.title)) errors[`${key}.${locale}.features.${i}.title`] = msg.required
      })
      content[locale]?.faq?.forEach((f, i) => {
        if (blank(f.q)) errors[`${key}.${locale}.faq.${i}.q`] = msg.required
        if (blank(f.a)) errors[`${key}.${locale}.faq.${i}.a`] = msg.required
      })
    }
  }
  return errors
}

// ---------------------------------------------------------------- uploads

export const MAX_IMAGE_BYTES = 512 * 1024
/** Accepted images by extension: some systems give an `.ico` no type, or one of several. */
const IMAGE_TYPES: Readonly<Record<string, string>> = {
  png: 'image/png',
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  webp: 'image/webp',
  ico: 'image/x-icon',
  svg: 'image/svg+xml',
}
export const IMAGE_ACCEPT = [
  ...new Set(Object.values(IMAGE_TYPES)),
  ...Object.keys(IMAGE_TYPES).map((e) => `.${e}`),
].join(',')

/** The content type to upload `file` with, `null` when it is not an image the panel takes. */
export function imageTypeOf(file: File): string | null {
  const byName = IMAGE_TYPES[file.name.split('.').pop()?.toLowerCase() ?? '']
  if (!file.type) return byName ?? null
  if (file.type === 'image/vnd.microsoft.icon') return 'image/x-icon'
  return Object.values(IMAGE_TYPES).includes(file.type) ? file.type : null
}
