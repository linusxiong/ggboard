/**
 * Clients the subscription works with, as a dock of their logos (assets/clients/README.md). How each one imports is what the
 * subscription page offers for it (features/subscription/importLinks.ts, docs/USER_GUIDE.md §3.1).
 */
import { useRef, useState } from 'react'
import { byPointer, type Mount, useEnhance } from '@/components/effects/enhance'
import { useT } from '@/i18n'
import { Icon } from './icons'
import { Block } from './Block'

const loadDock = (): Promise<Mount> => import('@/components/effects/pointer').then((m) => m.mountDock)

/** Files of their own even when small: none of them is needed before the visitor gets here. */
const LOGOS = import.meta.glob<string>('../../assets/clients/*.svg', {
  eager: true,
  query: '?no-inline',
  import: 'default',
})

/** `[name, logo file, platforms, opens from an import link]` */
const CLIENTS: readonly (readonly [string, string, string, boolean])[] = [
  ['Clash Verge', 'clash-verge', 'Windows · macOS · Linux', true],
  ['FlClash', 'flclash', 'Android · Windows · macOS · Linux', true],
  ['sing-box', 'sing-box', 'iOS · Android · macOS', true],
  ['Hiddify', 'hiddify', 'iOS · Android · Windows · macOS · Linux', true],
  ['Shadowrocket', 'shadowrocket', 'iOS', true],
  ['Stash', 'stash', 'iOS · macOS', true],
  ['Surge', 'surge', 'iOS · macOS', true],
  ['Quantumult X', 'quantumult-x', 'iOS', true],
  ['Loon', 'loon', 'iOS', true],
  ['v2rayN', 'v2rayn', 'Windows · macOS · Linux', false],
  ['v2rayNG', 'v2rayng', 'Android', false],
  ['NekoBox', 'nekobox', 'Android', false],
]

export function Clients() {
  const t = useT('landing')
  const [picked, setPicked] = useState(0)
  /** Ring and card move only for a pointer: with arrow keys a visitor passes many clients quickly. */
  const [moves, setMoves] = useState(false)
  const dock = useRef<HTMLFieldSetElement>(null)
  useEnhance(dock, loadDock)
  const [name, , platforms, oneTap] = CLIENTS[picked] ?? CLIENTS[0]!

  return (
    <Block id="clients" title={t('clients.title')} subtitle={t('clients.subtitle')}>
      <div className="lp-clients" data-reveal="" data-moves={moves ? '' : undefined}>
        <fieldset ref={dock} className="lp-dock">
          <legend className="sr-only">{t('clients.pick')}</legend>
          {CLIENTS.map(([client, logo], i) => (
            <label key={client} data-dock="">
              <input
                type="radio"
                name="lp-client"
                value={client}
                checked={i === picked}
                onChange={(e) => {
                  setPicked(i)
                  setMoves(byPointer(e))
                }}
              />
              <img
                src={LOGOS[`../../assets/clients/${logo}.svg`]}
                alt=""
                width="56"
                height="56"
                loading="lazy"
                decoding="async"
                draggable={false}
              />
              <span className="sr-only">{client}</span>
            </label>
          ))}
        </fieldset>
        <div role="status" className="lp-client">
          <div key={name}>
            <h3 className="text-title3 text-label">{name}</h3>
            <p className="text-subhead text-label-secondary">{platforms}</p>
            <p className="lp-method" data-one-tap={oneTap ? '' : undefined}>
              <Icon name={oneTap ? 'bolt' : 'check'} />
              {t(oneTap ? 'clients.oneTap' : 'clients.copy')}
            </p>
            <p className="text-subhead text-label-secondary">
              {t(oneTap ? 'clients.oneTapHint' : 'clients.copyHint', {
                // The name stays on one line.
                name: name.replaceAll(' ', '\u00a0'),
              })}
            </p>
          </div>
        </div>
      </div>
    </Block>
  )
}
