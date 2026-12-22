/** Plans with one period switch for all of them. Real cards from the first render on: see usePlans.ts. */
import { Link } from '@tanstack/react-router'
import { useRef, useState } from 'react'
import { type Mount, useEnhance } from '@/components/effects/enhance'
import { RollingNumber } from '@/components/effects/RollingNumber'
import { useLocale, useT } from '@/i18n'
import type { PlanPeriod } from '@/lib/api/types'
import { buttonClass } from '@/lib/button'
import { Icon } from './icons'
import { PeriodSwitch } from './PeriodSwitch'
import {
  bestSaving,
  type CardText,
  cardText,
  defaultPeriod,
  featuredPlan,
  offeredByAny,
  type SiteMoney,
} from './prices'
import { Block } from './Block'
import { usePlans } from './usePlans'

const loadTilt = (): Promise<Mount> => import('@/components/effects/pointer').then((m) => m.mountTilt)

interface PlansProps {
  title: string
  subtitle: string
  signedIn: boolean
  site: SiteMoney
}

export function Plans({ title, subtitle, signedIn, site }: PlansProps) {
  const t = useT('landing')
  const locale = useLocale()
  const { plans, retry } = usePlans()
  const [chosen, setChosen] = useState<PlanPeriod>()
  // A change made with the keyboard shows the new prices at once.
  const [roll, setRoll] = useState(true)
  const list = useRef<HTMLUListElement>(null)
  useEnhance(list, loadTilt, Boolean(plans?.length))

  const periods = plans ? offeredByAny(plans) : []
  const period = chosen && periods.includes(chosen) ? chosen : plans ? defaultPeriod(plans) : undefined
  const featured = plans ? featuredPlan(plans) : undefined

  return (
    <Block id="plans" title={title} subtitle={subtitle}>
      {plans && period && periods.length > 1 ? (
        <PeriodSwitch
          periods={periods}
          value={period}
          savings={(p) => bestSaving(plans, p)}
          onChange={(next, rolls) => {
            setRoll(rolls)
            setChosen(next)
          }}
        />
      ) : plans === undefined ? (
        <div className="lp-switch lp-switch-empty" aria-hidden="true" />
      ) : null}

      {plans === null || plans?.length === 0 ? (
        <div className="lp-plans-empty">
          <p role={plans === null ? 'alert' : undefined}>
            {t(plans === null ? 'plans.error' : 'plans.empty')}
          </p>
          {plans === null ? (
            <button type="button" className={buttonClass({ variant: 'secondary' })} onClick={retry}>
              {t('plans.retry')}
            </button>
          ) : null}
        </div>
      ) : (
        <ul
          ref={list}
          className="lp-plans"
          data-reveal-group=""
          data-moves={roll ? '' : undefined}
          aria-busy={plans === undefined || undefined}
          aria-label={plans === undefined ? t('plans.loading') : undefined}
        >
          {plans === undefined
            ? [0, 1, 2].map((i) => <PlanCard key={`placeholder-${i}`} />)
            : plans.map((plan) => (
                <PlanCard
                  key={plan.id}
                  text={cardText(plan, period, site, locale, t)}
                  roll={roll}
                  featured={plan.id === featured}
                  href={signedIn ? '/shop' : '/register'}
                />
              ))}
        </ul>
      )}
    </Block>
  )
}

interface PlanCardProps {
  /** Omitted: a blank card, the placeholder. Same markup, so nothing moves when the texts arrive. */
  text?: CardText
  roll?: boolean
  featured?: boolean
  href?: '/shop' | '/register'
}

/** `data-fill` names the parts for fillPlans.ts, which writes the plans into the snapshot before this code has loaded. */
function PlanCard({ text = BLANK, roll = false, featured = false, href }: PlanCardProps) {
  const choose = {
    'data-fill': 'choose',
    className: buttonClass({
      fullWidth: true,
      variant: featured ? 'primary' : 'secondary',
      className: 'mt-auto',
    }),
  }
  const blank = text === BLANK
  return (
    <li className="lp-plan" data-reveal="" aria-hidden={blank || undefined}>
      <div
        className="lp-card"
        data-tilt=""
        data-featured={featured ? '' : undefined}
        data-blank={blank ? '' : undefined}
      >
        <span className="lp-shine" aria-hidden="true">
          <i data-glow="" />
        </span>
        <div className="flex items-start justify-between gap-2">
          <h3 className="text-title3 text-label" data-fill="name">
            {text.name}
          </h3>
          {text.tag || blank ? (
            <span className="lp-tag" data-fill="tag">
              {text.tag}
            </span>
          ) : null}
        </div>
        <div>
          <p className="lp-price">
            <span className="sr-only" data-fill="amount">
              {text.amount}
            </span>
            <RollingNumber text={text.amount} animate={roll} />
            <span className="text-subhead text-label-secondary" data-fill="unit">
              {text.unit}
            </span>
          </p>
          {/* A new line for another period: it comes in while the digits roll. */}
          <p key={text.unit} className="lp-price-note">
            <span data-fill="note">{text.note}</span>
            {text.saving || blank ? (
              <span className="lp-saving" data-fill="saving">
                {text.saving}
              </span>
            ) : null}
          </p>
        </div>
        <ul className="lp-limits" data-fill="limits">
          {text.limits.map((limit, i) => (
            <li key={i}>
              <Icon name="check" />
              <span>{limit}</span>
            </li>
          ))}
        </ul>
        <div className="lp-plan-text" data-fill="lines">
          {text.lines.map((line, i) => (
            <p key={i}>{line}</p>
          ))}
        </div>
        {href ? (
          <Link to={href} {...choose}>
            {text.choose}
          </Link>
        ) : (
          // Without a target it is no link yet, and cannot be focused.
          <a {...choose}>{text.choose}</a>
        )}
      </div>
    </li>
  )
}

const BLANK: CardText = {
  name: '',
  tag: '',
  amount: '',
  unit: '',
  note: '',
  saving: '',
  limits: ['', '', ''],
  lines: [''],
  choose: '',
}
