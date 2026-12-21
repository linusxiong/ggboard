/**
 * Writes the plans that came with the HTML (`gg-data`) into the blank cards of the landing snapshot, as soon as the
 * document is parsed: a visitor sees them with the page, not after the app has loaded. prerender.mjs builds this into a
 * small script of its own (`assets/fill-plans-*.js`); React later replaces the cards with the same ones.
 *
 * The cards are the markup Plans.tsx rendered (`data-fill`), the words come from the same `cardText()`.
 */
import type { Plan } from '@/lib/api/types'
import { readBootData } from '@/lib/bootData'
import { period as periods, periodUnit, plans as texts } from '@/i18n/zh-CN/landing.json'
import { type CardText, cardText, defaultPeriod, featuredPlan, offeredByAny } from './prices'

const DICT: Record<string, Record<string, string>> = { period: periods, periodUnit, plans: texts }

/** `t` for the three groups of texts a card uses. Snapshots are Chinese, which has one plural form. */
function translate(key: string, params: Record<string, string | number> = {}): string {
  const [group = '', name = ''] = key.split('.')
  const text = DICT[group]?.[name] ?? DICT[group]?.[`${name}_other`] ?? ''
  return text.replace(/\{(\w+)\}/g, (_, param: string) => String(params[param] ?? ''))
}

function fill(card: HTMLElement, text: CardText, featured: boolean, href: string) {
  const part = (name: string) => card.querySelector<HTMLElement>(`[data-fill="${name}"]`)
  const put = (name: 'name' | 'amount' | 'unit' | 'note' | 'choose') => {
    const el = part(name)
    if (el) el.textContent = text[name]
  }
  /** One copy of the blank row for each value. */
  const rows = (name: 'limits' | 'lines') => {
    const list = part(name)
    const row = list?.firstElementChild
    if (!list || !row) return
    list.replaceChildren(
      ...text[name].map((value) => {
        const copy = row.cloneNode(true) as HTMLElement
        ;(copy.querySelector('span') ?? copy).textContent = value
        return copy
      }),
    )
  }
  card.removeAttribute('aria-hidden')
  const box = card.querySelector('.lp-card')
  box?.removeAttribute('data-blank')
  if (featured) box?.setAttribute('data-featured', '')
  for (const name of ['name', 'amount', 'unit', 'note', 'choose'] as const) put(name)
  for (const name of ['tag', 'saving'] as const) {
    const el = part(name)
    if (text[name]) el?.append(text[name])
    else el?.remove()
  }
  const digits = card.querySelector('.fx-roll')
  if (digits) digits.textContent = text.amount
  rows('limits')
  rows('lines')
  const button = part('choose')
  button?.setAttribute('href', href)
  if (featured) button?.classList.replace('button--secondary', 'button--primary')
}

export function fillPlans(doc: Document): void {
  const list = doc.querySelector('.lp-plans[aria-busy]')
  const blank = list?.querySelector<HTMLElement>('.lp-plan')
  const { config, plans } = readBootData(doc)
  if (!list || !blank || !plans?.length) return
  const period = defaultPeriod(plans)
  const featured = featuredPlan(plans)
  const href = doc.documentElement.dataset.session === 'member' ? '/shop' : '/register'
  list.replaceChildren(
    ...plans.map((plan: Plan) => {
      const card = blank.cloneNode(true) as HTMLElement
      fill(card, cardText(plan, period, config, 'zh-CN', translate), plan.id === featured, href)
      return card
    }),
  )
  list.removeAttribute('aria-busy')
  list.removeAttribute('aria-label')
  // Where the period switch will be; one period needs none.
  if (offeredByAny(plans).length < 2) doc.querySelector('.lp-switch-empty')?.remove()
}
