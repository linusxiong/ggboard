/**
 * Clients the subscription works with, as a dock. Monograms, not the projects' logos. How each one imports is what the
 * subscription page offers for it (features/subscription/importLinks.ts, docs/USER_GUIDE.md §3.1).
 */
import { useRef, useState } from 'react'
import { type Mount, useEnhance } from '@/components/effects/enhance'
import { useT } from '@/i18n'
import { Icon } from './icons'
import { Block } from './Block'

const loadDock = (): Promise<Mount> => import('@/components/effects/pointer').then((m) => m.mountDock)

/** `[name, monogram, platforms, opens from an import link]` */
const CLIENTS: readonly (readonly [string, string, string, boolean])[] = [
  ['Clash Verge', 'CV', 'Windows · macOS · Linux', true],
  ['FlClash', 'Fl', 'Android · Windows · macOS · Linux', true],
  ['sing-box', 'sb', 'iOS · Android · macOS', true],
  ['Hiddify', 'Hi', 'iOS · Android · Windows · macOS · Linux', true],
  ['Shadowrocket', 'Sr', 'iOS', true],
  ['Stash', 'St', 'iOS · macOS', true],
  ['Surge', 'Su', 'iOS · macOS', true],
  ['Quantumult X', 'QX', 'iOS', true],
  ['Loon', 'Lo', 'iOS', true],
  ['v2rayN', 'vN', 'Windows · macOS · Linux', false],
  ['v2rayNG', 'NG', 'Android', false],
  ['NekoBox', 'Nb', 'Android', false],
]

export function Clients() {
  const t = useT('landing')
  const [picked, setPicked] = useState(0)
  /** The card moves only for a pointer: with arrow keys a visitor passes many clients quickly. */
  const [moves, setMoves] = useState(false)
  const dock = useRef<HTMLFieldSetElement>(null)
  useEnhance(dock, loadDock)
  const [name, , platforms, oneTap] = CLIENTS[picked] ?? CLIENTS[0]!

  return (
    <Block id="clients" title={t('clients.title')} subtitle={t('clients.subtitle')}>
      <div className="lp-clients" data-reveal="">
        <fieldset
          ref={dock}
          className="lp-dock"
          onPointerDown={() => setMoves(true)}
          onKeyDown={() => setMoves(false)}
        >
          <legend className="sr-only">{t('clients.pick')}</legend>
          {CLIENTS.map(([client, mono], i) => (
            <label key={client} data-dock="" data-hue={i % 6}>
              <input
                type="radio"
                name="lp-client"
                value={client}
                checked={i === picked}
                onChange={() => setPicked(i)}
              />
              <span aria-hidden="true">{mono}</span>
              <span className="sr-only">{client}</span>
            </label>
          ))}
        </fieldset>
        <div role="status" className="lp-client" data-moves={moves ? '' : undefined}>
          <div key={name}>
            <h3 className="text-title3 text-label">{name}</h3>
            <p className="text-subhead text-label-secondary">{platforms}</p>
            <p className="lp-method" data-one-tap={oneTap ? '' : undefined}>
              <Icon name={oneTap ? 'bolt' : 'check'} />
              {t(oneTap ? 'clients.oneTap' : 'clients.copy')}
            </p>
            <p className="text-subhead text-label-secondary">
              {t(oneTap ? 'clients.oneTapHint' : 'clients.copyHint', { name })}
            </p>
          </div>
        </div>
      </div>
    </Block>
  )
}
