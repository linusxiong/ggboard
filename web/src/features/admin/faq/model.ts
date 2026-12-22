/**
 * The questions of the home page live in two settings (docs/BRANDING.md §3): `landing_content[locale].faq`, a part of
 * a value that is saved as a whole, and `landing_sections`, which has `faq` while the page shows them.
 */
import type {
  AdminSettingsResponse,
  LandingFaq,
  LandingSection,
  Locale,
  SettingsPatch,
} from '@/lib/api/types'
import {
  CONTENT_LOCALES,
  type ContentByLocale,
  isBlankFaq,
  LANDING_SECTIONS,
  readContent,
  withField,
} from '../settings/appearance/model'
import { sameValue } from '../settings/settingsMeta'

export interface StoredFaq {
  content: ContentByLocale
  sections: readonly LandingSection[]
}

export function readFaqSettings(resp: AdminSettingsResponse): StoredFaq {
  const own = resp.appearance as Record<string, unknown> | undefined
  return {
    content: readContent(own?.landing_content),
    sections: Array.isArray(own?.landing_sections)
      ? (own.landing_sections as LandingSection[])
      : LANDING_SECTIONS,
  }
}

/** Rows added and left empty go; so row 2 on the page is item 2 of what is checked and sent. */
export const withoutBlank = (list: readonly LandingFaq[]) => list.filter((item) => !isBlankFaq(item))

/** What is stored for a list on the page: `[]` while it is the built-in one, which then stays up to date. */
export function toStored(list: readonly LandingFaq[], builtIn: readonly LandingFaq[]): LandingFaq[] {
  const own = withoutBlank(list).map(({ q, a }) => ({ q: q.trim(), a: a.trim() }))
  return sameValue(own, builtIn) ? [] : own
}

/** `sections` with `faq` shown or hidden. A new one goes after everything it follows by default. */
export function withFaqShown(sections: readonly LandingSection[], shown: boolean): LandingSection[] {
  if (sections.includes('faq') === shown) return [...sections]
  if (!shown) return sections.filter((s) => s !== 'faq')
  const before = LANDING_SECTIONS.slice(0, LANDING_SECTIONS.indexOf('faq'))
  const at = sections.findLastIndex((s) => before.includes(s)) + 1
  return sections.toSpliced(at, 0, 'faq')
}

/**
 * What to save on top of `now`, the settings as they are on the server at this moment: the edited languages' questions
 * among all other texts, and the section. Nothing for what is that way already.
 */
export function faqPatch(
  now: StoredFaq,
  lists: Partial<Record<Locale, LandingFaq[]>>,
  shown: boolean | undefined,
): SettingsPatch {
  const patch: SettingsPatch = {}
  const content = CONTENT_LOCALES.reduce((all, locale) => {
    const list = lists[locale]
    return list ? withField(all, locale, 'faq', list) : all
  }, now.content)
  if (!sameValue(content, now.content)) patch.landing_content = content
  if (shown !== undefined && now.sections.includes('faq') !== shown)
    patch.landing_sections = withFaqShown(now.sections, shown)
  return patch
}
