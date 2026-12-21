import { useRef } from 'react'
import { type Mount, useEnhance } from '@/components/effects/enhance'
import type { LandingText } from './content'
import { Icon } from './icons'
import { Block } from './Block'

const loadTilt = (): Promise<Mount> => import('@/components/effects/pointer').then((m) => m.mountTilt)

export function FeatureCards({ title, items }: { title: string; items: LandingText['features'] }) {
  const list = useRef<HTMLUListElement>(null)
  useEnhance(list, loadTilt)
  return (
    <Block id="features" title={title}>
      <ul ref={list} className="lp-features" data-reveal-group="">
        {items.map(({ icon, title, body }, i) => (
          <li key={i} data-reveal="">
            <div className="lp-card" data-tilt="">
              <span className="lp-shine" aria-hidden="true">
                <i data-glow="" />
              </span>
              <span className="lp-ghost" data-hue={i % 6} aria-hidden="true">
                <span data-depth="">
                  <Icon name={icon} />
                </span>
              </span>
              <span className="lp-badge" data-hue={i % 6} aria-hidden="true">
                <Icon name={icon} />
              </span>
              <h3 className="text-title3 text-label">{title}</h3>
              <p className="text-subhead text-label-secondary">{body}</p>
            </div>
          </li>
        ))}
      </ul>
    </Block>
  )
}
