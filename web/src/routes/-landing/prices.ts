/**
 * Periods, prices and texts of the landing plans. Money is integer cents. Shared by the page (Plans.tsx) and the script
 * that fills the plans into the snapshot (fillPlans.ts), so it must stay free of React and stores.
 */
import { offeredPeriods, PERIOD_MONTHS, type PriceOffer, savingPercent } from '@/features/shop/pricing'
import { type GuestConfig, type Locale, PLAN_PERIODS, type Plan, type PlanPeriod } from '@/lib/api/types'
import { formatMoney } from '@/lib/format'

type Priced = Pick<Plan, 'prices'>

/** Periods at least one plan is sold for, shortest first. */
export function offeredByAny(plans: readonly Priced[]): PlanPeriod[] {
  const offered = new Set(plans.flatMap((plan) => offeredPeriods(plan).map((o) => o.period)))
  return PLAN_PERIODS.filter((period) => offered.has(period))
}

/** The period most plans have, the shortest of them on a tie: the one that compares the most plans. */
export function defaultPeriod(plans: readonly Priced[]): PlanPeriod | undefined {
  let best: PlanPeriod | undefined
  let most = 0
  for (const period of offeredByAny(plans)) {
    const count = plans.filter((plan) => offeredPeriods(plan).some((o) => o.period === period)).length
    if (count > most) {
      best = period
      most = count
    }
  }
  return best
}

export interface ShownPrice extends PriceOffer {
  /** `false`: the plan is not sold for the selected period, this is another one it has. */
  selected: boolean
  /** Per-month equivalent for periods longer than a month. */
  monthly: number | null
  /** The per-month equivalent is exact, not rounded. */
  exact: boolean
  /** Whole percent saved against paying monthly. */
  saving: number | null
}

/** The price to show for `period`: the plan's own price, else its shortest other period. `null` = not for sale. */
export function priceFor(plan: Priced, period: PlanPeriod | undefined): ShownPrice | null {
  const offers = offeredPeriods(plan)
  const own = offers.find((o) => o.period === period)
  const offer = own ?? offers[0]
  if (!offer) return null
  const months = PERIOD_MONTHS[offer.period] ?? 1
  return {
    ...offer,
    selected: own !== undefined,
    monthly: months > 1 ? Math.round(offer.cents / months) : null,
    exact: offer.cents % months === 0,
    saving: savingPercent(plan, offer),
  }
}

/** The largest saving any plan gives for `period`, `null` when there is none. */
export function bestSaving(plans: readonly Priced[], period: PlanPeriod): number | null {
  const savings = plans.map((plan) => {
    const price = priceFor(plan, period)
    return price?.selected ? (price.saving ?? 0) : 0
  })
  return Math.max(0, ...savings) || null
}

const FEATURED = /推荐|热门|热销|最受欢迎|popular|recommended|best/i

/** The plan to set apart: the first one an administrator tagged as recommended or popular. */
export function featuredPlan(plans: readonly Pick<Plan, 'id' | 'tags'>[]): number | undefined {
  return plans.find((plan) => plan.tags.some((tag) => FEATURED.test(tag)))?.id
}

const ENTITIES: Record<string, string> = { nbsp: ' ', amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'" }

/**
 * A plan description (Markdown, or HTML on panels imported from Xboard) as a few plain lines. The full rendering
 * belongs to the shop; the Markdown renderer is far too big for this page.
 */
export function plainLines(content: string, max = 5): string[] {
  return content
    .replace(/<(script|style)[\s\S]*?<\/\1>/gi, '')
    .replace(/<br[^>]*>|<\/(p|li|div|h\d|tr)>/gi, '\n')
    .replace(/<[^>]*>/g, '')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/&(nbsp|amp|lt|gt|quot|#39);/g, (match, name: string) => ENTITIES[name] ?? match)
    .split('\n')
    .map((line) =>
      line
        .replace(/^\s*(#{1,6}|>|[-*+•]|\d+[.)])\s+/, '')
        .replace(/(\*\*|__|~~|`)(.+?)\1/g, '$2')
        .trim(),
    )
    .filter((line) => line !== '' && !/^[-*_=|:\s]+$/.test(line))
    .slice(0, max)
}

/** Everything a plan card says; an empty string stands for a part the plan does not have. */
export interface CardText {
  name: string
  tag: string
  amount: string
  unit: string
  note: string
  saving: string
  limits: string[]
  lines: string[]
  choose: string
}

type Translate = (key: string, params?: Record<string, string | number>) => string
export type SiteMoney = Partial<Pick<GuestConfig, 'currency' | 'currency_symbol'>> | null | undefined

export function cardText(
  plan: Plan,
  period: PlanPeriod | undefined,
  site: SiteMoney,
  locale: Locale,
  t: Translate,
): CardText {
  const price = priceFor(plan, period)
  const symbol = site?.currency_symbol
  const money = (cents: number) =>
    formatMoney(cents, site?.currency, locale, {
      trimZeros: true,
      ...(symbol === undefined ? {} : { symbol }),
    })
  const note = !price
    ? ''
    : !price.selected
      ? t('plans.only', { period: t(`period.${price.period}`) })
      : price.monthly !== null
        ? t(price.exact ? 'plans.perMonth' : 'plans.perMonthAbout', { price: money(price.monthly) })
        : ''
  return {
    name: plan.name,
    tag: plan.tags[0] ?? '',
    amount: price ? money(price.cents) : '',
    unit: price ? `/ ${t(`periodUnit.${price.period}`)}` : '',
    note,
    saving: price?.selected && price.saving !== null ? t('plans.save', { percent: price.saving }) : '',
    limits: [
      t('plans.traffic', { gb: plan.transfer_enable }),
      plan.device_limit ? t('plans.devices', { count: plan.device_limit }) : t('plans.unlimitedDevices'),
      ...(plan.conn_limit ? [t('plans.connections', { count: plan.conn_limit })] : []),
      plan.speed_limit ? t('plans.speed', { mbps: plan.speed_limit }) : t('plans.unlimitedSpeed'),
    ],
    lines: plan.content ? plainLines(plan.content) : [],
    choose: t('plans.choose', { name: plan.name }),
  }
}
