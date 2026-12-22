/**
 * How a request finds its way: kinds of traffic on one side, the rules in the order they are matched, and where each
 * rule sends its traffic. Picking a kind lights up its path; until then lights of every kind travel along the wires
 * (components/effects/flow.ts). The diagram and the sentence under it are complete without either.
 *
 * The rules are those of the `full` template (internal/subscription/rulesets/catalog.json).
 */
import { type CSSProperties, useRef, useState } from 'react'
import { byPointer, type Mount, useEnhance } from '@/components/effects/enhance'
import { useT } from '@/i18n'
import { Icon, type IconName } from './icons'
import { PauseButton } from './PauseButton'
import { Block } from './Block'

const loadFlow = (): Promise<Mount> => import('@/components/effects/flow').then((m) => m.mountFlow)

const KINDS = ['ai', 'streaming', 'games', 'domestic', 'ads'] as const
type Kind = (typeof KINDS)[number]
/** Order in the rule list: ads are matched first, domestic sites last. */
const RULES: readonly Kind[] = ['ads', 'ai', 'streaming', 'games', 'domestic']
const ICON: Record<Kind, IconName> = {
  ai: 'ai',
  streaming: 'play',
  games: 'games',
  domestic: 'domestic',
  ads: 'ads',
}

const center = (index: number) => index * 20 + 10
/** Where the wires meet the rules: the height of the first one, or across the rail when stacked. */
const INLET = { row: center(0), column: 8 }

/** A wire between two edges of a 100 × 100 box that is stretched to the gap (`curve` in effects/flow.ts). */
function wire(from: number, to: number, vertical: boolean) {
  return vertical ? `M${from} 0C${from} 50 ${to} 50 ${to} 100` : `M0 ${from}C50 ${from} 50 ${to} 100 ${to}`
}

function Wires({ side, pick }: { side: 'in' | 'out'; pick: Kind | null }) {
  const path = (kind: Kind, vertical: boolean) => {
    const tile = center(KINDS.indexOf(kind))
    if (side === 'in') return wire(tile, vertical ? INLET.column : INLET.row, vertical)
    return wire(vertical ? 50 : center(RULES.indexOf(kind)), tile, vertical)
  }
  return [false, true].map((vertical) => (
    <svg
      key={String(vertical)}
      className={vertical ? 'lp-wires lp-wires-v' : 'lp-wires lp-wires-h'}
      viewBox="0 0 100 100"
      preserveAspectRatio="none"
      aria-hidden="true"
    >
      {KINDS.map((kind) => (
        <path key={kind} d={path(kind, vertical)} />
      ))}
      {KINDS.map((kind) => (
        <path
          key={kind}
          d={path(kind, vertical)}
          className="lp-live"
          data-kind={kind}
          data-on={pick === kind ? '' : undefined}
        />
      ))}
    </svg>
  ))
}

export function Routing({ customizable }: { customizable: boolean }) {
  const t = useT('landing')
  const [pick, setPick] = useState<Kind | null>(null)
  /** The path draws itself for a pointer only: with arrow keys a visitor passes the kinds quickly. */
  const [moves, setMoves] = useState(false)
  const diagram = useRef<HTMLDivElement>(null)
  useEnhance(diagram, loadFlow)
  const on = (kind: Kind) => (pick === kind ? '' : undefined)
  /** Place of the matching rule: a request passes the ones before it. */
  const match = pick ? RULES.indexOf(pick) : 0

  return (
    <Block id="routing" title={t('routing.title')} subtitle={t('routing.subtitle')} raised>
      <div data-reveal="">
        <div className="lp-route-card">
          <div
            ref={diagram}
            className="lp-route"
            data-pick={pick ?? ''}
            data-moves={moves ? '' : undefined}
            style={{ '--step': match } as CSSProperties}
          >
            <fieldset className="lp-tiles">
              <legend className="sr-only">{t('routing.pick')}</legend>
              {KINDS.map((kind) => (
                <label key={kind} className="lp-tile" data-kind={kind} data-flow="in" data-on={on(kind)}>
                  <input
                    type="radio"
                    name="lp-kind"
                    value={kind}
                    checked={pick === kind}
                    onChange={(e) => {
                      setPick(kind)
                      setMoves(byPointer(e))
                    }}
                  />
                  <Icon name={ICON[kind]} />
                  <span className="lp-long">{t(`routing.${kind}.name`)}</span>
                  <span className="lp-short" aria-hidden="true">
                    {t(`routing.${kind}.short`)}
                  </span>
                </label>
              ))}
            </fieldset>
            <Wires side="in" pick={pick} />
            <div className="lp-rules">
              <p className="lp-caption">{t('routing.rules')}</p>
              <span className="lp-rail" data-flow="rail" aria-hidden="true">
                {pick ? <i key={pick} data-kind={pick} /> : null}
              </span>
              <ol>
                {RULES.map((kind, i) => (
                  <li
                    key={kind}
                    data-kind={kind}
                    data-flow="rule"
                    data-on={on(kind)}
                    style={{ '--i': i } as CSSProperties}
                  >
                    {/* A new element for each pick: the rows a request passes light up every time. */}
                    {i < match ? <i key={pick} /> : null}
                    {t(`routing.${kind}.rule`)}
                  </li>
                ))}
              </ol>
            </div>
            <Wires side="out" pick={pick} />
            <ul className="lp-tiles" aria-label={t('routing.to')}>
              {KINDS.map((kind) => (
                <li
                  key={kind}
                  className="lp-tile lp-exit"
                  data-kind={kind}
                  data-flow="out"
                  data-on={on(kind)}
                  data-blocked={kind === 'ads' ? '' : undefined}
                >
                  <Icon name={kind === 'ads' ? 'ads' : kind === 'domestic' ? 'right' : 'route'} />
                  {t(`routing.${kind}.exit`)}
                </li>
              ))}
            </ul>
            <div className="lp-flow" data-flow-canvas="" aria-hidden="true" />
          </div>
          <div className="lp-route-foot">
            <p role="status" className="lp-path">
              {pick ? (
                <>
                  <strong>{t(`routing.${pick}.name`)}</strong> {t(`routing.${pick}.path`)}
                </>
              ) : (
                t('routing.hint')
              )}
            </p>
            <div className="lp-route-tools">
              {pick ? (
                <button type="button" className="lp-pause" onClick={() => setPick(null)}>
                  {t('routing.all')}
                </button>
              ) : null}
              <PauseButton />
            </div>
          </div>
        </div>
        {customizable ? <p className="lp-note">{t('routing.note')}</p> : null}
      </div>
    </Block>
  )
}
