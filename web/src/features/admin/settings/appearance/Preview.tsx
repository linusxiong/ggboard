/**
 * What the form's values look like: browser tab, header, hero, sections and footer of the landing page, in light and
 * dark at once. Drawn from small pieces of its own (the landing page stays out of the admin code and the other way
 * round), so it shows brand, colours and texts, not the page's exact layout.
 */
import { ExternalLink } from 'lucide-react'
import { useState } from 'react'
import { useT } from '@/i18n'
import type { HeroEffect, LandingSection, Locale, LogoDisplay } from '@/lib/api/types'
import { BUILD_BRAND } from '@/stores/site'
import { DraftLogo, DraftTab, EffectArt } from './BrandPieces'
import { useBuiltInContent } from './builtIn'
import { isImageInput, LANDING_SECTIONS, readContent, readLinks } from './model'

interface PreviewProps {
  /** Draft values of every setting. */
  values: Record<string, unknown>
  /** Language of the texts (the one being edited). */
  locale: Locale
}

const text = (v: unknown) => (typeof v === 'string' ? v.trim() : '')
const image = (v: unknown) => (isImageInput(text(v)) ? text(v) : '')

export function Preview({ values, locale }: PreviewProps) {
  const t = useT('admin-settings')
  const builtIn = useBuiltInContent(locale)
  const [broken, setBroken] = useState<readonly string[]>([])
  const usable = (v: unknown) => (broken.includes(image(v)) ? '' : image(v))
  const failed = (src: string) => () => setBroken((list) => (list.includes(src) ? list : [...list, src]))

  const name = text(values.app_name) || BUILD_BRAND
  const logo = usable(values.logo)
  const icon = usable(values.favicon) || logo
  const content = readContent(values.landing_content)[locale] ?? {}
  const say = (field: 'eyebrow' | 'title' | 'highlight' | 'subtitle' | 'cta_primary' | 'cta_secondary') =>
    content[field]?.trim() || builtIn.texts[field]
  const sections = (Array.isArray(values.landing_sections) ? values.landing_sections : []).filter(
    (s): s is LandingSection => LANDING_SECTIONS.includes(s as LandingSection),
  )
  const links = readLinks(values.footer_links).filter((l) => l.label?.trim())
  const footer = text(values.footer_text)

  return (
    <section aria-labelledby="appearance-preview" className="gg-preview">
      <div className="flex items-center justify-between gap-2 px-1">
        <h3 id="appearance-preview" className="text-headline text-label">
          {t('appearance.preview.title')}
        </h3>
        <a
          href="/"
          target="_blank"
          rel="noreferrer"
          className="inline-flex items-center gap-1 text-subhead text-label-blue hover:underline"
        >
          {t('appearance.preview.open')}
          <ExternalLink className="size-4" aria-hidden="true" />
        </a>
      </div>
      <div className="gg-preview__frames">
        {(['light', 'dark'] as const).map((scheme) => {
          // Like the site: the dark logo and the word mark only count while there is a logo.
          const src = (scheme === 'dark' && logo && usable(values.logo_dark)) || logo
          return (
            <div
              key={scheme}
              role="img"
              aria-label={t(`appearance.preview.${scheme}`, { name })}
              className="gg-scheme gg-frame"
              data-scheme={scheme}
              data-accent={text(values.brand_accent) || 'blue'}
              lang={locale}
            >
              <div className="gg-frame__tabs">
                <DraftTab src={icon} name={name} onError={failed(icon)} />
              </div>
              <div className="gg-frame__header">
                <DraftLogo
                  src={src}
                  name={name}
                  display={(values.logo_display ?? 'icon_text') as LogoDisplay}
                  onError={failed(src)}
                />
                <span className="gg-frame__button" data-kind="small">
                  {t('appearance.preview.signUp')}
                </span>
              </div>
              <div className="gg-frame__hero">
                <EffectArt effect={(values.landing_hero_effect ?? 'network') as HeroEffect} />
                <span className="gg-frame__eyebrow">{say('eyebrow')}</span>
                <span className="gg-frame__title">
                  {say('title')} <span className="gg-frame__accent">{say('highlight')}</span>
                </span>
                <span className="gg-frame__text">{say('subtitle')}</span>
                <span className="gg-frame__actions">
                  <span className="gg-frame__button">{say('cta_primary')}</span>
                  <span className="gg-frame__button" data-kind="plain">
                    {say('cta_secondary')}
                  </span>
                </span>
              </div>
              {sections.length > 0 ? (
                <div className="gg-frame__sections">
                  {sections.map((s) => (
                    <span key={s}>{t(`enums.landing_sections.${s}`)}</span>
                  ))}
                </div>
              ) : null}
              <div className="gg-frame__footer">
                {footer ? <span>{footer}</span> : null}
                {links.length > 0 ? (
                  <span className="gg-frame__links">
                    {links.map((l, i) => (
                      <span key={i} className="gg-frame__accent">
                        {l.label}
                      </span>
                    ))}
                  </span>
                ) : null}
                <span>
                  © {new Date().getFullYear()} {name}
                  {values.show_powered_by === false ? null : ` · ${t('appearance.preview.poweredBy')}`}
                </span>
              </div>
            </div>
          )
        })}
      </div>
    </section>
  )
}
