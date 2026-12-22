/**
 * Native disclosures: they open without JavaScript, find-in-page opens them, and the browser animates the height where
 * it can (`::details-content` with `interpolate-size`, landing.css); elsewhere they open at once.
 */
import type { LandingFaq } from '@/lib/api/types'
import { byPointer } from '@/components/effects/enhance'
import { Icon } from './icons'
import { Block } from './Block'

export function Faq({ title, items }: { title: string; items: LandingFaq[] }) {
  return (
    <Block id="faq" title={title} raised>
      <div className="lp-faq" data-reveal="">
        {items.map(({ q, a }, i) => (
          <details
            key={i}
            // A press animates; the keyboard opens and closes at once.
            onClick={(e) => {
              e.currentTarget.dataset.instant = byPointer(e) ? 'no' : ''
            }}
          >
            <summary>
              {q}
              <Icon name="down" />
            </summary>
            <p>{a}</p>
          </details>
        ))}
      </div>
    </Block>
  )
}
