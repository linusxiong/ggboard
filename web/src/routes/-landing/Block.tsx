/** Frame shared by the sections under the hero: anchor, heading, optional line under it. */
import type { ReactNode } from 'react'
import type { LandingSection } from '@/lib/api/types'
import { cx } from '@/lib/cn'

interface BlockProps {
  id: LandingSection
  title: string
  subtitle?: string | undefined
  /** On the raised surface instead of the page background. */
  raised?: boolean
  children: ReactNode
}

export function Block({ id, title, subtitle, raised, children }: BlockProps) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className={cx('lp-section', raised && 'lp-raised')}>
      <div className="mx-auto max-w-6xl px-4 sm:px-6">
        <div className="lp-head" data-reveal="">
          <h2 id={`${id}-title`} className="lp-title">
            {title}
          </h2>
          {subtitle ? <p className="lp-lead">{subtitle}</p> : null}
        </div>
        {children}
      </div>
    </section>
  )
}
