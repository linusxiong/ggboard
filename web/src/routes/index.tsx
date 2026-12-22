import { createFileRoute, Link } from '@tanstack/react-router'
import { Fragment, type MouseEvent, type ReactNode, useEffect, useRef } from 'react'
import { byPointer, type Mount, useEnhance } from '@/components/effects/enhance'
import { LocaleToggle } from '@/components/LocaleToggle'
import { Logo } from '@/components/Logo'
import { ThemeToggle } from '@/components/ThemeToggle'
import { loadNamespaces, useLocale, useT } from '@/i18n'
import type { LandingSection } from '@/lib/api/types'
import { buttonClass } from '@/lib/button'
import { prefersReducedMotion } from '@/lib/motion'
import { getGuestConfig, getGuestPlans, withDeadline } from '@/lib/publicData'
import { useAuthStore } from '@/stores/auth'
import { useAppName } from '@/stores/site'
import { BySession } from './-landing/BySession'
import { Clients } from './-landing/Clients'
import { type Config, footerLinks, heroEffectOf, landingText, sectionsOf } from './-landing/content'
import { Cta } from './-landing/Cta'
import { Faq } from './-landing/Faq'
import { FeatureCards } from './-landing/FeatureCards'
import { Hero } from './-landing/Hero'
import { Plans } from './-landing/Plans'
import { Routing } from './-landing/Routing'
import { Steps } from './-landing/Steps'

export const Route = createFileRoute('/')({
  // Config, plans and texts for the first commit. Config and plans normally came with the HTML; without them the plans
  // load in the background and the page shows placeholders.
  loader: async () => {
    getGuestPlans().catch(() => undefined)
    const [config] = await Promise.all([withDeadline(getGuestConfig()), loadNamespaces(['landing'])])
    return { config }
  },
  component: LandingPage,
})

const loadReveal = (): Promise<Mount> => import('@/components/effects/reveal').then((m) => m.mountReveal)
/** Sections with a link in the header. */
const LINKED = ['features', 'routing', 'plans', 'faq'] as const satisfies readonly LandingSection[]

function LandingPage() {
  const t = useT(['landing', 'core'])
  const locale = useLocale()
  const { config } = Route.useLoaderData()
  const signedIn = useAuthStore((s) => Boolean(s.token))
  const appName = useAppName()
  const main = useRef<HTMLElement>(null)
  useEnhance(main, loadReveal)

  const { text, features, faq } = landingText(config, locale, t)
  const sections = sectionsOf(config)
  const eyebrow = text('eyebrow')
  useEffect(() => {
    document.title = `${appName} — ${eyebrow}`
  }, [appName, eyebrow])

  const render: Record<LandingSection, () => ReactNode> = {
    features: () => <FeatureCards title={text('features_title')} items={features} />,
    routing: () => <Routing customizable={config?.allow_user_rule_profile !== false} />,
    plans: () => (
      <Plans
        title={text('plans_title')}
        subtitle={text('plans_subtitle')}
        signedIn={signedIn}
        site={config}
      />
    ),
    steps: () => <Steps registerOpen={config?.register_enabled !== false} />,
    clients: () => <Clients />,
    faq: () => <Faq title={t('faq.title')} items={faq} />,
    cta: () => <Cta text={text} signedIn={signedIn} />,
  }

  return (
    <div className="lp flex min-h-dvh flex-col">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:start-2 focus:z-50 focus:rounded-input focus:bg-elevated focus:px-3 focus:py-2"
      >
        {t('core:a11y.skipToContent')}
      </a>
      <header className="glass glass-border-b sticky top-0 z-30">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between gap-3 px-4 sm:px-6">
          <Link to="/" className="rounded-input">
            <Logo withText />
          </Link>
          <nav aria-label={t('nav.label')} className="flex items-center gap-1">
            {LINKED.filter((id) => sections.includes(id)).map((id) => (
              <a key={id} href={`#${id}`} onClick={glide} className="lp-nav">
                {t(`nav.${id}`)}
              </a>
            ))}
            <LocaleToggle />
            <ThemeToggle />
            <BySession
              signedIn={signedIn}
              guest={
                <Link to="/login" className={buttonClass({ size: 'sm', variant: 'secondary' })}>
                  {t('nav.login')}
                </Link>
              }
              member={
                <Link to="/dashboard" className={buttonClass({ size: 'sm' })}>
                  {t('nav.console')}
                </Link>
              }
            />
          </nav>
        </div>
      </header>

      <main id="main" ref={main} className="flex-1">
        <Hero
          text={text}
          effect={heroEffectOf(config)}
          signedIn={signedIn}
          next={sections[0]}
          glide={glide}
        />
        {sections.map((id) => (
          <Fragment key={id}>{render[id]()}</Fragment>
        ))}
      </main>

      <Footer config={config} />
    </div>
  )
}

/** Lets the browser scroll to an anchor smoothly after a click; from the keyboard it jumps. */
function glide(event: MouseEvent) {
  if (!byPointer(event) || prefersReducedMotion()) return
  const root = document.documentElement
  root.style.scrollBehavior = 'smooth'
  const reset = () => {
    root.style.scrollBehavior = ''
  }
  // The timer for browsers without the event, and for a link to where the page already is: nothing scrolls then.
  addEventListener('scrollend', reset, { once: true })
  setTimeout(reset, 1200)
}

function Footer({ config }: { config: Config }) {
  const t = useT('landing')
  const appName = useAppName()
  // oxlint-disable-next-line react/purity -- the footer year: read on every render on purpose
  const year = new Date().getFullYear()
  const links = footerLinks(config)
  const note = config?.footer?.text.trim()
  return (
    <footer className="lp-footer hairline-t">
      <div className="mx-auto max-w-6xl px-4 sm:px-6">
        {links.length > 0 || config?.tos_url ? (
          <nav aria-label={t('footer.links')}>
            {links.map(({ label, url }) => (
              <a key={`${label} ${url}`} href={url} rel="noopener">
                {label}
              </a>
            ))}
            {config?.tos_url ? (
              <a href={config.tos_url} rel="noopener">
                {t('footer.tos')}
              </a>
            ) : null}
          </nav>
        ) : null}
        <div>
          <p>{t('footer.rights', { year, name: appName })}</p>
          {note ? <p>{note}</p> : null}
          {config?.footer?.powered_by === false ? null : <p>{t('footer.openSource')}</p>}
        </div>
      </div>
    </footer>
  )
}
