import { Link } from '@tanstack/react-router'
import { useRef } from 'react'
import { type Mount, useEnhance } from '@/components/effects/enhance'
import { buttonClass } from '@/lib/button'
import { useReducedMotion } from '@/lib/motion'
import type { LandingText } from './content'
import { Icon } from './icons'

const loadMagnet = (): Promise<Mount> => import('@/components/effects/pointer').then((m) => m.mountMagnet)
const loadLattice = (): Promise<Mount> => import('@/components/effects/lattice').then((m) => m.mountLattice)

export function Cta({ text, signedIn }: { text: LandingText['text']; signedIn: boolean }) {
  const box = useRef<HTMLDivElement>(null)
  const dots = useRef<HTMLDivElement>(null)
  const reduced = useReducedMotion()
  useEnhance(box, loadMagnet, !reduced)
  useEnhance(dots, loadLattice, !reduced)
  return (
    <section id="cta" aria-labelledby="cta-title" className="lp-section">
      <div className="mx-auto max-w-6xl px-4 sm:px-6">
        <div ref={box} className="lp-cta" data-reveal="">
          <div ref={dots} className="lp-lattice" aria-hidden="true" />
          <h2 id="cta-title" className="lp-title">
            {text('cta_title')}
          </h2>
          <p className="lp-lead">{text('cta_body')}</p>
          <span className="lp-magnet" data-magnet="">
            <Link
              to={signedIn ? '/dashboard' : '/register'}
              className={buttonClass({ size: 'lg', className: 'lp-big px-6' })}
            >
              {text('cta_primary')}
              <Icon name="right" />
            </Link>
          </span>
        </div>
      </div>
    </section>
  )
}
