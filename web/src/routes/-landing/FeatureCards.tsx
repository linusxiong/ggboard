import { type PointerEvent, useRef } from 'react'
import { type Mount, useEnhance } from '@/components/effects/enhance'
import type { LandingText } from './content'
import { Icon } from './icons'
import { Block } from './Block'

const loadTilt = (): Promise<Mount> => import('@/components/effects/pointer').then((m) => m.mountTilt)

/** Plays a card's icon once; the reveal does the same when the card arrives (`data-play`, components/effects/reveal.ts). */
const play = (e: PointerEvent<HTMLElement>) => {
  if (e.pointerType === 'mouse') e.currentTarget.dataset.play = ''
}

export function FeatureCards({ title, items }: { title: string; items: LandingText['features'] }) {
  const list = useRef<HTMLUListElement>(null)
  useEnhance(list, loadTilt)
  return (
    <Block id="features" title={title}>
      <ul
        ref={list}
        className="lp-features"
        data-reveal-group=""
        // Always to its end, so an icon does not snap back when the pointer leaves halfway.
        onAnimationEnd={(e) => {
          const item = e.target instanceof Element ? e.target.closest('li') : null
          item?.removeAttribute('data-play')
        }}
      >
        {items.map(({ icon, title, body }, i) => (
          <li key={i} data-reveal="" onPointerEnter={play}>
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
