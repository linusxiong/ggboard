/**
 * The first viewport. Everything in it is part of the prerendered first paint, including a CSS version of the chosen
 * background (landing.css, keyed on `<html data-hero-effect>`, which the server writes); the canvas versions come in
 * over it once the page is idle.
 *
 * `data-slot` marks the texts the server replaces in the snapshot: it must be the last attribute of an element that
 * holds nothing but the text (docs/BRANDING.md §5).
 */
import { Link } from '@tanstack/react-router'
import { type CSSProperties, type MouseEventHandler, useEffect, useRef, useState } from 'react'
import { type Mount, useEnhance } from '@/components/effects/enhance'
import { usePaused } from '@/components/effects/pause'
import { useT } from '@/i18n'
import type { HeroEffect } from '@/lib/api/types'
import { buttonClass } from '@/lib/button'
import { useIdle } from '@/lib/motion'
import './landing.css'
import { BySession } from './BySession'
import type { LandingText } from './content'
import { Icon } from './icons'
import { PauseButton } from './PauseButton'

const loadGlobe = (): Promise<Mount> => import('@/components/effects/globe').then((m) => m.mountGlobe)
const loadLattice = (): Promise<Mount> => import('@/components/effects/lattice').then((m) => m.mountLattice)

/**
 * How far the entrance has already played, as a CSS time. The snapshot starts it with the first paint; React then
 * replaces every node, which would start it again, so the new nodes join in where the old ones were.
 */
function entranceOffset(): string {
  const painted = performance.getEntriesByName?.('first-contentful-paint')[0]?.startTime
  // No snapshot (a navigation inside the app): the entrance belongs to this mount and starts at zero.
  const fromSnapshot = document.querySelector('meta[name="gg-preload"]') && performance.now() < 6000
  return painted !== undefined && fromSnapshot ? `${Math.round(painted - performance.now())}ms` : '0ms'
}

interface HeroProps {
  text: LandingText['text']
  effect: HeroEffect
  signedIn: boolean
  /** Anchor of the section below, for the arrow at the bottom edge. */
  next: string | undefined
  /** Makes a click on a link inside the page scroll instead of jump. */
  glide: MouseEventHandler
}

export function Hero({ text, effect, signedIn, next, glide }: HeroProps) {
  const t = useT('landing')
  const idle = useIdle()
  const paused = usePaused()
  const globe = useRef<HTMLDivElement>(null)
  const lattice = useRef<HTMLDivElement>(null)
  const [offset] = useState(entranceOffset)
  useEnhance(globe, loadGlobe, effect === 'network')
  useEnhance(lattice, loadLattice, effect === 'particles')
  const loops = effect === 'network' || effect === 'aurora'

  // The server writes the attribute; without it (dev server) the config decides.
  useEffect(() => {
    document.documentElement.dataset.heroEffect = effect
  }, [effect])

  const primary = buttonClass({ size: 'lg', className: 'lp-big px-6' })
  return (
    <section className="lp-hero" style={{ '--lp-offset': offset } as CSSProperties}>
      <div className="lp-hero-bg" aria-hidden="true">
        <div ref={globe} className="lp-net">
          <div className="lp-globe" data-globe="" />
        </div>
        <div ref={lattice} className="lp-lattice" data-lattice="" />
        <div className="lp-aurora" data-live={idle && !paused ? '' : undefined}>
          <i />
          <i />
          <i />
        </div>
      </div>

      <div className="lp-hero-body">
        <p className="lp-eyebrow">
          <span data-slot="hero.eyebrow">{text('eyebrow')}</span>
        </p>
        <h1 className="lp-headline">
          <span className="lp-line" data-slot="hero.title">
            {text('title')}
          </span>
          <span className="lp-line lp-highlight" data-slot="hero.highlight">
            {text('highlight')}
          </span>
        </h1>
        <p className="lp-subtitle" data-slot="hero.subtitle">
          {text('subtitle')}
        </p>
        <div className="lp-actions">
          <BySession
            signedIn={signedIn}
            guest={
              <>
                <Link to="/register" className={primary}>
                  <span data-slot="hero.cta_primary">{text('cta_primary')}</span>
                </Link>
                <Link
                  to="/login"
                  className={buttonClass({
                    size: 'lg',
                    variant: 'secondary',
                    className: 'lp-big lp-quiet px-6',
                  })}
                >
                  <span data-slot="hero.cta_secondary">{text('cta_secondary')}</span>
                </Link>
              </>
            }
            member={
              <Link to="/dashboard" className={primary}>
                <span data-slot="hero.cta_primary">{text('cta_primary')}</span>
              </Link>
            }
          />
        </div>
      </div>

      <div className="lp-hero-foot">
        {next ? (
          <a href={`#${next}`} onClick={glide} className="lp-more" aria-label={t('hero.more')}>
            <Icon name="down" />
          </a>
        ) : null}
        {loops && idle ? <PauseButton /> : null}
      </div>
    </section>
  )
}
