/** Plans with one period switch for all of them. Real cards from the first render on: see usePlans.ts. */
import { Link } from '@tanstack/react-router'
import { type ReactNode, useRef, useState } from 'react'
import { Money } from '@/components/Formatters'
import { type Mount, useEnhance } from '@/components/effects/enhance'
import { RollingNumber } from '@/components/effects/RollingNumber'
import { useLocale, useT } from '@/i18n'
import type { Plan, PlanPeriod } from '@/lib/api/types'
import { buttonClass } from '@/lib/button'
import { formatMoney } from '@/lib/format'
import { Icon } from './icons'
import { PeriodSwitch } from './PeriodSwitch'
import { bestSaving, defaultPeriod, featuredPlan, offeredByAny, plainLines, priceFor } from './prices'
import { Block } from './Block'
import { usePlans } from './usePlans'

const loadTilt = (): Promise<Mount> => import('@/components/effects/pointer').then((m) => m.mountTilt)

interface PlansProps {
  title: string
  subtitle: string
  signedIn: boolean
  currency: string | undefined
  symbol: string | undefined
}

export function Plans({ title, subtitle, signedIn, currency, symbol }: PlansProps) {
  const t = useT('landing')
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
          onChange={(next, byPointer) => {
            setRoll(byPointer)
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
          aria-busy={plans === undefined || undefined}
          aria-label={plans === undefined ? t('plans.loading') : undefined}
        >
          {plans === undefined
            ? [0, 1, 2].map((i) => <Placeholder key={`placeholder-${i}`} />)
            : plans.map((plan) => (
                <PlanCard
                  key={plan.id}
                  plan={plan}
                  period={period}
                  roll={roll}
                  featured={plan.id === featured}
                  signedIn={signedIn}
                  currency={currency}
                  symbol={symbol}
                />
              ))}
        </ul>
      )}
    </Block>
  )
}

interface PlanCardProps extends Pick<PlansProps, 'signedIn' | 'currency' | 'symbol'> {
  plan: Plan
  period: PlanPeriod | undefined
  roll: boolean
  featured: boolean
}

function PlanCard({ plan, period, roll, featured, signedIn, currency, symbol }: PlanCardProps) {
  const t = useT('landing')
  const locale = useLocale()
  const price = priceFor(plan, period)
  const money = (cents: number) =>
    formatMoney(cents, currency, locale, { trimZeros: true, ...(symbol === undefined ? {} : { symbol }) })
  const note = !price
    ? null
    : !price.selected
      ? t('plans.only', { period: t(`period.${price.period}`) })
      : price.monthly !== null
        ? t(price.exact ? 'plans.perMonth' : 'plans.perMonthAbout', { price: money(price.monthly) })
        : null

  return (
    <li className="lp-plan" data-reveal="">
      <div className="lp-card" data-tilt="" data-featured={featured ? '' : undefined}>
        <span className="lp-shine" aria-hidden="true">
          <i data-glow="" />
        </span>
        <div className="flex items-start justify-between gap-2">
          <h3 className="text-title3 text-label">{plan.name}</h3>
          {plan.tags[0] ? <span className="lp-tag">{plan.tags[0]}</span> : null}
        </div>
        {price ? (
          <div>
            <p className="lp-price">
              <span className="sr-only">
                <Money cents={price.cents} currency={currency} symbol={symbol} trimZeros />
              </span>
              <RollingNumber text={money(price.cents)} animate={roll} />
              <span className="text-subhead text-label-secondary">/ {t(`periodUnit.${price.period}`)}</span>
            </p>
            <p className="lp-price-note">
              {note}
              {price.selected && price.saving !== null ? (
                <span className="lp-saving">{t('plans.save', { percent: price.saving })}</span>
              ) : null}
            </p>
          </div>
        ) : null}
        <ul className="lp-limits">
          <Limit>{t('plans.traffic', { gb: plan.transfer_enable })}</Limit>
          <Limit>
            {plan.device_limit
              ? t('plans.devices', { count: plan.device_limit })
              : t('plans.unlimitedDevices')}
          </Limit>
          {plan.conn_limit ? <Limit>{t('plans.connections', { count: plan.conn_limit })}</Limit> : null}
          <Limit>
            {plan.speed_limit ? t('plans.speed', { mbps: plan.speed_limit }) : t('plans.unlimitedSpeed')}
          </Limit>
        </ul>
        {plan.content ? (
          <div className="lp-plan-text">
            {plainLines(plan.content).map((line, i) => (
              <p key={i}>{line}</p>
            ))}
          </div>
        ) : null}
        <Link
          to={signedIn ? '/shop' : '/register'}
          className={buttonClass({
            fullWidth: true,
            variant: featured ? 'primary' : 'secondary',
            className: 'mt-auto',
          })}
        >
          {t('plans.choose', { name: plan.name })}
        </Link>
      </div>
    </li>
  )
}

function Limit({ children }: { children: ReactNode }) {
  return (
    <li>
      <Icon name="check" />
      <span>{children}</span>
    </li>
  )
}

/** The outline of a card with four limits, the same height as a real one. */
function Placeholder() {
  return (
    <li className="lp-plan" aria-hidden="true">
      <div className="lp-card lp-placeholder">
        {[0, 1, 2, 3, 4, 5, 6].map((i) => (
          <i key={i} />
        ))}
      </div>
    </li>
  )
}
