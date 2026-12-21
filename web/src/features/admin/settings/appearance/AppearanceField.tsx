/** The editors of the `appearance` settings (docs/BRANDING.md), by key. `null` for any other key. */
import type { ReactNode } from 'react'
import { useT } from '@/i18n'
import type { FooterLink, LandingSection, Locale, LogoDisplay } from '@/lib/api/types'
import { TextInput } from '../inputs/Controlled'
import './appearance.css'
import { DraftLogo, DraftTab } from './BrandPieces'
import { ContentEditor } from './ContentEditor'
import { FooterLinksEditor } from './FooterLinksEditor'
import { ImageField } from './ImageField'
import { FOOTER_TEXT_LIMIT, isImageInput, type NestedErrors, readContent, readLinks } from './model'
import { AccentPicker, HeroEffectPicker, LogoDisplayPicker } from './pickers'
import { SectionsEditor } from './SectionsEditor'

/** Keys edited here. */
export const APPEARANCE_KEYS: ReadonlySet<string> = new Set([
  'logo',
  'logo_dark',
  'logo_display',
  'favicon',
  'brand_accent',
  'landing_hero_effect',
  'landing_sections',
  'landing_content',
  'footer_text',
  'footer_links',
])

interface AppearanceFieldProps {
  name: string
  label: string
  description?: string
  value: unknown
  /** `path`: what changed below the key, for values with parts. */
  onChange: (value: unknown, path?: string) => void
  error?: string
  /** Problems of the value's parts, by path below the key. */
  errors: NestedErrors
  unsaved: boolean
  options: readonly string[]
  /** Drafts of every setting. */
  values: Record<string, unknown>
  contentLocale: Locale
  setContentLocale: (locale: Locale) => void
}

const text = (v: unknown) => (typeof v === 'string' ? v : '')
const image = (v: unknown) => (isImageInput(text(v)) ? text(v).trim() : '')

export function AppearanceField({
  value,
  onChange,
  errors,
  unsaved,
  options,
  values,
  contentLocale,
  setContentLocale,
  ...common
}: AppearanceFieldProps): ReactNode {
  const t = useT('admin-settings')
  const siteName = text(values.app_name) || 'GG Bond'
  const display: LogoDisplay = values.logo_display === 'image' ? 'image' : 'icon_text'
  const choices = {
    ...common,
    value: text(value),
    onChange,
    options: options.map((o) => ({ value: o, label: t(`enums.${common.name}.${o}`) })),
  }
  const picture = { ...common, value: text(value), onChange, unsaved }
  switch (common.name) {
    case 'logo':
    case 'logo_dark': {
      // The dark logo falls back to the light one.
      const fallback = common.name === 'logo_dark' ? image(values.logo) : ''
      return (
        <ImageField
          {...picture}
          emptyLabel={t(fallback ? 'appearance.image.sameAsLogo' : 'appearance.image.builtIn')}
          renderImage={(src, onError) => (
            <DraftLogo src={src || fallback} name={siteName} display={display} onError={onError} />
          )}
        />
      )
    }
    case 'favicon': {
      const fallback = image(values.logo)
      return (
        <ImageField
          {...picture}
          emptyLabel={t(fallback ? 'appearance.image.sameAsLogo' : 'appearance.image.builtIn')}
          renderImage={(src, onError) => <DraftTab src={src || fallback} name={siteName} onError={onError} />}
        />
      )
    }
    case 'logo_display':
      return <LogoDisplayPicker {...choices} src={image(values.logo)} siteName={siteName} />
    case 'brand_accent':
      return <AccentPicker {...choices} />
    case 'landing_hero_effect':
      return <HeroEffectPicker {...choices} />
    case 'landing_sections':
      return (
        <SectionsEditor
          {...common}
          value={(Array.isArray(value) ? value : []) as LandingSection[]}
          onChange={onChange}
          error={common.error ?? Object.values(errors)[0]}
        />
      )
    case 'landing_content':
      return (
        <ContentEditor
          name={common.name}
          label={common.label}
          value={readContent(value)}
          onChange={onChange}
          error={common.error}
          errors={errors}
          locale={contentLocale}
          onLocaleChange={setContentLocale}
        />
      )
    case 'footer_links':
      return (
        <FooterLinksEditor
          {...common}
          value={readLinks(value) satisfies FooterLink[]}
          onChange={onChange}
          errors={errors}
        />
      )
    case 'footer_text':
      return <TextInput {...common} value={text(value)} onChange={onChange} maxLength={FOOTER_TEXT_LIMIT} />
    default:
      return null
  }
}
