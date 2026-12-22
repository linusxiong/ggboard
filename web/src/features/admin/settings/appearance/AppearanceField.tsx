/** The editors of the `appearance` settings (docs/BRANDING.md), by key. `null` for any other key. */
import { type ReactNode, useMemo } from 'react'
import type { LandingSection, Locale } from '@/lib/api/types'
import { BUILD_BRAND } from '@/stores/site'
import { TextInput } from '../inputs/Controlled'
import './appearance.css'
import { ContentEditor } from './ContentEditor'
import { FooterLinksEditor } from './FooterLinksEditor'
import { ImageField } from './ImageField'
import { FOOTER_TEXT_LIMIT, isImageInput, type NestedErrors, readContent, readLinks } from './model'
import { AccentPicker, HeroEffectPicker, LogoDisplayPicker } from './pickers'
import { SectionsEditor } from './SectionsEditor'
import { useStableCallback } from './useStableCallback'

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
  faqLink?: ReactNode
}

const text = (v: unknown) => (typeof v === 'string' ? v : '')
const image = (v: unknown) => (isImageInput(text(v)) ? text(v).trim() : '')

const NO_SECTIONS: readonly LandingSection[] = []

/*
 * Every change renders the whole settings page. The editors are memoized and get plain or unchanging props, so a key
 * typed into one of them renders that one, not all ten (`useStableCallback`, `useMemo`).
 */
export function AppearanceField({
  value,
  onChange: onAnyChange,
  errors,
  unsaved,
  options,
  values,
  contentLocale,
  setContentLocale,
  faqLink,
  ...common
}: AppearanceFieldProps): ReactNode {
  const onChange = useStableCallback(onAnyChange)
  const links = useMemo(() => readLinks(value), [value])
  const siteName = text(values.app_name) || BUILD_BRAND
  const logo = image(values.logo)
  const choices = { ...common, value: text(value), onChange, options }
  switch (common.name) {
    case 'logo':
    case 'logo_dark':
    case 'favicon':
      return (
        <ImageField
          {...common}
          value={text(value)}
          onChange={onChange}
          unsaved={unsaved}
          inherited={common.name === 'logo' ? '' : logo}
          siteName={siteName}
          display={
            common.name === 'favicon' ? 'tab' : values.logo_display === 'image' ? 'image' : 'icon_text'
          }
        />
      )
    case 'logo_display':
      return <LogoDisplayPicker {...choices} src={logo} siteName={siteName} />
    case 'brand_accent':
      return <AccentPicker {...choices} />
    case 'landing_hero_effect':
      return <HeroEffectPicker {...choices} />
    case 'landing_sections':
      return (
        <SectionsEditor
          {...common}
          value={Array.isArray(value) ? (value as LandingSection[]) : NO_SECTIONS}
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
          faqLink={faqLink}
        />
      )
    case 'footer_links':
      return <FooterLinksEditor {...common} value={links} onChange={onChange} errors={errors} />
    case 'footer_text':
      return <TextInput {...common} value={text(value)} onChange={onChange} maxLength={FOOTER_TEXT_LIMIT} />
    default:
      return null
  }
}
