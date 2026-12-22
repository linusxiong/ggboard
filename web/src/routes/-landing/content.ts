/**
 * What the landing page says and in which order: the site's own texts and sections (`landing` and `footer` of
 * `/guest/config`, docs/BRANDING.md §3-4) over the built-in ones of the `landing` dictionary.
 */
import type {
  FooterLink,
  GuestConfig,
  HeroEffect,
  LandingFaq,
  LandingFeature,
  LandingSection,
  Locale,
} from '@/lib/api/types'
import type { TFunction } from '@/i18n'

const SECTIONS: readonly LandingSection[] = ['features', 'routing', 'plans', 'steps', 'clients', 'faq', 'cta']
const EFFECTS: readonly HeroEffect[] = ['network', 'particles', 'aurora', 'none']

/** The part of the site's config this page reads; `null` when it could not be loaded. */
export type Config = Pick<
  GuestConfig,
  'landing' | 'footer' | 'tos_url' | 'allow_user_rule_profile' | 'passkey_enabled'
> | null

/** Sections in display order; an unknown name (a newer server) and a repeated one are skipped. */
export function sectionsOf(config: Config): LandingSection[] {
  const wanted = config?.landing?.sections ?? SECTIONS
  return SECTIONS.filter((s) => wanted.includes(s)).sort((a, b) => wanted.indexOf(a) - wanted.indexOf(b))
}

export function heroEffectOf(config: Config): HeroEffect {
  return EFFECTS.find((e) => e === config?.landing?.hero_effect) ?? 'network'
}

/** The single-line texts an administrator can replace. The dictionary has them under `content.<field>`. */
export type TextField =
  | 'eyebrow'
  | 'title'
  | 'highlight'
  | 'subtitle'
  | 'cta_primary'
  | 'cta_secondary'
  | 'features_title'
  | 'plans_title'
  | 'plans_subtitle'
  | 'cta_title'
  | 'cta_body'

export interface LandingText {
  text: (field: TextField) => string
  features: LandingFeature[]
  faq: LandingFaq[]
}

/** Built-in list entries: `[icon, dictionary key]`. The two that depend on a setting say what this site offers. */
function builtInFeatures(config: Config): [LandingFeature['icon'], string][] {
  return [
    ['route', config?.allow_user_rule_profile === false ? 'rulesFixed' : 'rules'],
    ['globe', 'protocols'],
    ['devices', 'clients'],
    ['gauge', 'usage'],
    ['shield', 'rotate'],
    ['lock', config?.passkey_enabled ? 'securityPasskey' : 'security'],
  ]
}

function builtInFaq(config: Config): string[] {
  return [
    'software',
    'devices',
    'expiry',
    ...(config?.allow_user_rule_profile === false ? [] : ['rules']),
    'leak',
  ]
}

export function landingText(config: Config, locale: Locale, t: TFunction): LandingText {
  const own = config?.landing?.content?.[locale]
  return {
    text: (field) => own?.[field]?.trim() || t(`content.${field}`),
    features: own?.features?.length
      ? own.features
      : builtInFeatures(config).map(([icon, key]) => ({
          icon,
          title: t(`features.${key}.title`),
          body: t(`features.${key}.body`),
        })),
    faq: own?.faq?.length
      ? own.faq
      : builtInFaq(config).map((key) => ({ q: t(`faq.${key}.q`), a: t(`faq.${key}.a`) })),
  }
}

/** Footer links that lead to a web page or a mail address; anything else (`javascript:`) is dropped. */
export function footerLinks(config: Config): FooterLink[] {
  return (config?.footer?.links ?? []).filter(
    ({ label, url }) => label.trim() !== '' && /^(https?:\/\/|mailto:)/i.test(url),
  )
}
