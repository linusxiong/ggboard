import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Plan } from '@/lib/api/types'
import { readBootData } from '@/lib/bootData'
import { footerLinks, sectionsOf } from '@/routes/-landing/content'
import {
  bestSaving,
  defaultPeriod,
  featuredPlan,
  offeredByAny,
  plainLines,
  priceFor,
} from '@/routes/-landing/prices'
import { makePlan } from '@/test/app'
import { GUEST_CONFIG, mockApi } from './fe1-helpers'

const page = (json: string) => {
  const doc = document.implementation.createHTMLDocument()
  const block = doc.createElement('script')
  block.type = 'application/json'
  block.id = 'gg-data'
  block.textContent = json
  doc.body.append(block)
  return doc
}

describe('boot payload', () => {
  it('reads config and plans', () => {
    const plans = [makePlan({ id: 7, name: '<b>&' })]
    const data = readBootData(page(JSON.stringify({ config: GUEST_CONFIG, plans })))
    expect(data.config?.app_name).toBe(GUEST_CONFIG.app_name)
    expect(data.plans).toEqual(plans)
  })

  it('keeps what is usable when a part is missing or malformed', () => {
    expect(readBootData(document.implementation.createHTMLDocument())).toEqual({})
    for (const json of ['', '{"config":', 'null', '[]', '{"config":{},"plans":{}}', '{"plans":[null]}'])
      expect(readBootData(page(json))).toEqual({})
    expect(Object.keys(readBootData(page(JSON.stringify({ config: GUEST_CONFIG }))))).toEqual(['config'])
  })

  describe('requests', () => {
    beforeEach(() => vi.resetModules())
    afterEach(() => {
      vi.unstubAllGlobals()
      document.getElementById('gg-data')?.remove()
    })
    const embed = (value: unknown) => {
      const block = page(JSON.stringify(value)).getElementById('gg-data')
      if (block) document.body.append(block)
    }

    it('are not made for data that came with the page', async () => {
      const fetchMock = mockApi({})
      embed({ config: GUEST_CONFIG, plans: [makePlan({ id: 1, name: 'Lite' })] })
      const data = await import('@/lib/publicData')
      expect(data.bootPlans()).toHaveLength(1)
      await expect(data.getGuestConfig()).resolves.toMatchObject({ app_name: GUEST_CONFIG.app_name })
      await expect(data.getGuestPlans()).resolves.toHaveLength(1)
      expect(fetchMock).not.toHaveBeenCalled()
    })

    it('are made again after the first page load, so an old tab does not use the data of its HTML', async () => {
      const fetchMock = mockApi({ 'GET /guest/config': { ...GUEST_CONFIG, app_name: 'Now' } })
      embed({ config: { ...GUEST_CONFIG, app_name: 'Then' } })
      window.history.replaceState(null, '', '/no-such-page')
      const { router } = await import('@/router')
      await router.load()
      expect(document.getElementById('gg-data')).toBeNull()
      expect(fetchMock).not.toHaveBeenCalled()
      const data = await import('@/lib/publicData')
      await expect(data.getGuestConfig()).resolves.toMatchObject({ app_name: 'Now' })
      window.history.replaceState(null, '', '/')
    })

    it('leave the newest config, whoever asked for it', async () => {
      mockApi({ 'GET /guest/config': { ...GUEST_CONFIG, app_name: 'Saved' } })
      embed({ config: { ...GUEST_CONFIG, app_name: 'Old' } })
      const data = await import('@/lib/publicData')
      await expect(data.getGuestConfig()).resolves.toMatchObject({ app_name: 'Old' })
      const { config } = await import('@/lib/api/guest')
      await config()
      await expect(data.getGuestConfig()).resolves.toMatchObject({ app_name: 'Saved' })
    })

    it('fetch the plans alone when the server left them out', async () => {
      const fetchMock = mockApi({
        'GET /guest/plans': [makePlan({ id: 1, name: 'Lite' }), makePlan({ id: 2, name: 'Pro' })],
      })
      embed({ config: GUEST_CONFIG })
      const data = await import('@/lib/publicData')
      await data.getGuestConfig()
      expect(data.bootPlans()).toBeUndefined()
      await expect(data.getGuestPlans()).resolves.toHaveLength(2)
      expect(fetchMock).toHaveBeenCalledTimes(1)
    })
  })
})

describe('plan prices', () => {
  const priced = (prices: Plan['prices']) => ({ prices })
  const lite = priced({ monthly: 1500, yearly: 15000 })
  const pro = priced({ monthly: 3000, quarterly: 8000, yearly: 30000 })
  const once = priced({ onetime: 9900 })

  it('offers the periods some plan has, starting with the one most plans share', () => {
    expect(offeredByAny([lite, pro, once])).toEqual(['monthly', 'quarterly', 'yearly', 'onetime'])
    expect(defaultPeriod([lite, pro, once])).toBe('monthly')
    expect(defaultPeriod([priced({ monthly: 100, yearly: 900 }), priced({ yearly: 800 }), once])).toBe(
      'yearly',
    )
    expect(defaultPeriod([])).toBeUndefined()
  })

  it('compares with the monthly price only by arithmetic', () => {
    expect(priceFor(lite, 'yearly')).toMatchObject({ cents: 15000, monthly: 1250, exact: true, saving: 16 })
    expect(priceFor(pro, 'quarterly')).toMatchObject({ cents: 8000, monthly: 2667, exact: false, saving: 11 })
    expect(priceFor(lite, 'monthly')).toMatchObject({ monthly: null, saving: null })
    expect(priceFor(priced({ yearly: 9000 }), 'yearly')?.saving ?? null).toBeNull()
    expect(bestSaving([lite, pro, once], 'yearly')).toBe(16)
    expect(bestSaving([lite, pro, once], 'monthly')).toBeNull()
  })

  it('falls back to a period the plan has', () => {
    expect(priceFor(lite, 'quarterly')).toMatchObject({ period: 'monthly', cents: 1500, selected: false })
    expect(priceFor(once, 'yearly')).toMatchObject({ period: 'onetime', cents: 9900, selected: false })
    expect(priceFor(priced({}), 'monthly')).toBeNull()
  })

  it('sets apart the first plan tagged as recommended', () => {
    const plans = [
      { id: 1, tags: ['入门'] },
      { id: 2, tags: ['Most popular'] },
      { id: 3, tags: ['推荐'] },
    ]
    expect(featuredPlan(plans)).toBe(2)
    expect(featuredPlan(plans.slice(0, 1))).toBeUndefined()
  })

  it('turns a description into plain lines', () => {
    expect(plainLines('## Fast\n\n- **4K** [video](https://example.com)\n- `AI` &amp; games\n---')).toEqual([
      'Fast',
      '4K video',
      'AI & games',
    ])
    expect(plainLines('<p>One</p><script>alert(1)</script><ul><li>Two</li></ul>')).toEqual(['One', 'Two'])
    expect(plainLines('a\nb\nc', 2)).toEqual(['a', 'b'])
  })
})

describe('landing settings', () => {
  const site = (landing: object, links: { label: string; url: string }[] = []) =>
    ({ ...GUEST_CONFIG, landing, footer: { text: '', links, powered_by: true } }) as unknown as Parameters<
      typeof sectionsOf
    >[0]

  it('keeps the chosen sections in the chosen order', () => {
    expect(sectionsOf(site({ sections: ['faq', 'plans', 'faq', 'unknown'], content: {} }))).toEqual([
      'faq',
      'plans',
    ])
    expect(sectionsOf(site({ sections: [], content: {} }))).toEqual([])
    expect(sectionsOf(null)).toHaveLength(7)
  })

  it('links only to web pages and mail addresses', () => {
    const urls = ['https://example.com', 'mailto:help@example.com', 'javascript:alert(1)', '//example.com']
    const links = footerLinks(
      site(
        {},
        urls.map((url) => ({ label: 'x', url })),
      ),
    )
    expect(links.map((l) => l.url)).toEqual(urls.slice(0, 2))
  })
})
