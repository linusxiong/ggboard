import { act, fireEvent, screen, within } from '@testing-library/react'
import { readdirSync, readFileSync } from 'node:fs'
import path from 'node:path'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { setPaused } from '@/components/effects/pause'
import { forgetPublicData } from '@/lib/publicData'
import { fillPlans } from '@/routes/-landing/fillPlans'
import { makePlan } from '@/test/app'
import { GUEST_CONFIG, mockApi, renderAt, resetStores, signIn } from './fe1-helpers'

/** Config and plans are kept for the life of a page: every test here is a new one. */
function resetPage() {
  resetStores()
  forgetPublicData()
}

describe('landing plans', () => {
  beforeEach(() => {
    resetPage()
    mockApi({
      'GET /guest/config': GUEST_CONFIG,
      'GET /guest/plans': [
        makePlan({ id: 1, name: 'Lite', device_limit: 3, conn_limit: null }),
        makePlan({ id: 2, name: 'Pro', device_limit: 5, conn_limit: 64 }),
        makePlan({ id: 3, name: 'Ultra', device_limit: null, conn_limit: 0 }),
      ],
    })
  })
  afterEach(() => vi.unstubAllGlobals())

  it('lists the connection limit only on plans that set one', async () => {
    renderAt('/')
    const card = async (name: string) =>
      within((await screen.findByRole('heading', { level: 3, name }, { timeout: 8000 })).closest('li')!)

    expect((await card('Pro')).getByText('单节点 64 个连接')).toBeInTheDocument()
    expect((await card('Pro')).getByText('5 台设备')).toBeInTheDocument()
    // null and 0 both mean unlimited: no connection line.
    expect((await card('Lite')).queryByText(/个连接/)).not.toBeInTheDocument()
    expect((await card('Ultra')).queryByText(/个连接/)).not.toBeInTheDocument()
    expect((await card('Ultra')).getByText('不限设备')).toBeInTheDocument()
  })

  it('shows the exact price of the chosen period on every plan', async () => {
    mockApi({
      'GET /guest/config': GUEST_CONFIG,
      'GET /guest/plans': [
        makePlan({ id: 1, name: 'Lite', prices: { monthly: 1500, yearly: 15000 } }),
        makePlan({ id: 2, name: 'Pro', prices: { monthly: 3050 } }),
      ],
    })
    renderAt('/')
    const card = async (name: string) =>
      (await screen.findByRole('heading', { level: 3, name }, { timeout: 8000 })).closest('li')!
    const amount = (el: HTMLElement) => el.querySelector('.fx-roll')?.textContent
    expect(amount(await card('Lite'))).toBe('¥15')
    expect(screen.getByRole('radio', { name: '月付' })).toBeChecked()

    fireEvent.click(screen.getByRole('radio', { name: /^年付/ }))
    expect(amount(await card('Lite'))).toBe('¥150')
    expect(within(await card('Lite')).getByText('比月付省 16%')).toBeInTheDocument()
    // Not sold by the year: its own price stays, and the card says which period that is.
    expect(amount(await card('Pro'))).toBe('¥30.50')
    expect(within(await card('Pro')).getByText(/月付/)).toBeInTheDocument()
  })

  it('offers to try again when the plans cannot be loaded', async () => {
    let answer: unknown = new Response('{}', { status: 500 })
    mockApi({ 'GET /guest/config': GUEST_CONFIG, 'GET /guest/plans': () => answer })
    renderAt('/')
    const retry = await screen.findByRole('button', { name: '重新加载' }, { timeout: 8000 })
    answer = [makePlan({ id: 1, name: 'Lite' })]
    fireEvent.click(retry)
    expect(await screen.findByRole('heading', { level: 3, name: 'Lite' })).toBeInTheDocument()
  })
})

describe('landing snapshot', () => {
  beforeEach(resetPage)
  afterEach(() => {
    vi.unstubAllGlobals()
    delete document.documentElement.dataset.session
  })

  it.each([
    ['guest', [makePlan({ id: 1, name: 'Only', prices: { onetime: 9900 }, content: '**A**\n\nB' })]],
    [
      'member',
      [
        makePlan({ id: 1, name: '<Lite> & co', prices: { monthly: 1500, yearly: 15000 }, tags: ['入门'] }),
        makePlan({ id: 2, name: 'Pro', prices: { yearly: 8888 }, conn_limit: 64, tags: ['推荐'] }),
        makePlan({ id: 3, name: 'Max', prices: { yearly: 99900 }, device_limit: null, speed_limit: 500 }),
        makePlan({ id: 4, name: 'Not for sale', prices: {} }),
      ],
    ],
  ])('is filled with the cards the app renders (%s)', async (session, plans) => {
    const config = { ...GUEST_CONFIG, currency: 'USD', currency_symbol: 'US$' }
    mockApi({ 'GET /guest/config': config, 'GET /guest/plans': plans })
    if (session === 'member') signIn()
    const app = renderAt('/')
    await screen.findByRole('heading', { level: 3, name: plans[0]!.name }, { timeout: 8000 })
    // The digits are laid out one by one in the app and as one text in the snapshot.
    const cards = () => {
      const list = document.querySelector('.lp-plans')!.cloneNode(true) as HTMLElement
      for (const roll of list.querySelectorAll('.fx-roll')) roll.textContent = String(roll.textContent)
      return list.outerHTML
    }
    const rendered = cards()
    app.unmount()

    vi.stubGlobal('__GG_PRERENDER__', true)
    const { container } = renderAt('/')
    await screen.findByRole('heading', { level: 1 }, { timeout: 8000 })
    expect(container.querySelectorAll('[data-blank]')).toHaveLength(3)
    if (session === 'member') document.documentElement.dataset.session = 'member'
    const block = document.createElement('script')
    block.type = 'application/json'
    block.id = 'gg-data'
    block.textContent = JSON.stringify({ config, plans })
    document.body.append(block)
    fillPlans(document)
    block.remove()
    expect(cards()).toBe(rendered)
    expect(container.querySelectorAll('.lp-switch-empty')).toHaveLength(session === 'member' ? 1 : 0)
  })

  it('keeps its blank cards when the server sent no plans', async () => {
    mockApi({ 'GET /guest/config': GUEST_CONFIG, 'GET /guest/plans': [] })
    vi.stubGlobal('__GG_PRERENDER__', true)
    const { container } = renderAt('/')
    await screen.findByRole('heading', { level: 1 }, { timeout: 8000 })
    const before = container.innerHTML
    fillPlans(document)
    expect(container.innerHTML).toBe(before)
    // Nothing in a blank card can be focused or read.
    expect(container.querySelectorAll('.lp-plans [aria-hidden="true"] a[href]')).toHaveLength(0)
  })
})

describe('landing appearance', () => {
  beforeEach(resetPage)
  afterEach(() => vi.unstubAllGlobals())

  const site = (landing: object, footer: object = {}) => {
    mockApi({
      'GET /guest/config': {
        ...GUEST_CONFIG,
        landing: { ...GUEST_CONFIG.landing, ...landing },
        footer: { ...GUEST_CONFIG.footer, ...footer },
      },
      'GET /guest/plans': [],
    })
    return renderAt('/')
  }

  it('shows the chosen sections in the chosen order', async () => {
    const { container } = site({ sections: ['faq', 'features'] })
    await screen.findByRole('heading', { level: 1 }, { timeout: 8000 })
    expect([...container.querySelectorAll('main > section[id]')].map((s) => s.id)).toEqual([
      'faq',
      'features',
    ])
    const nav = screen.getByRole('navigation', { name: '主导航' })
    expect([...nav.querySelectorAll('a[href^="#"]')].map((a) => a.getAttribute('href'))).toEqual([
      '#features',
      '#faq',
    ])
  })

  it('prefers the texts of the site and falls back to the built-in ones', async () => {
    site({
      content: {
        'zh-CN': { title: '你好', features: [{ icon: 'bolt', title: '<i>快</i>', body: '' }], faq: [] },
      },
    })
    const title = await screen.findByRole('heading', { level: 1 }, { timeout: 8000 })
    expect(title).toHaveTextContent(/^你好畅连世界。$/)
    // Plain text, never markup; the list replaces the built-in one as a whole.
    expect(screen.getByRole('heading', { level: 3, name: '<i>快</i>' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { level: 3, name: '主流协议都支持' })).not.toBeInTheDocument()
    expect(screen.getByText('需要安装什么软件？')).toBeInTheDocument()
  })

  it('marks only bare text as replaceable by the server', async () => {
    const { container } = site({})
    await screen.findByRole('heading', { level: 1 }, { timeout: 8000 })
    const slots = [...container.querySelectorAll('[data-slot]')]
    expect(slots.map((el) => el.getAttribute('data-slot'))).toEqual([
      'hero.eyebrow',
      'hero.title',
      'hero.highlight',
      'hero.subtitle',
      'hero.cta_primary',
      'hero.cta_secondary',
    ])
    for (const el of slots) {
      expect(el.childElementCount).toBe(0)
      expect(el.attributes.item(el.attributes.length - 1)?.name).toBe('data-slot')
    }
  })

  it('shows footer text and links, and hides the licence line on request', async () => {
    site(
      {},
      { text: 'Example Ltd', links: [{ label: '状态', url: 'https://example.com' }], powered_by: false },
    )
    expect(await screen.findByText('Example Ltd', {}, { timeout: 8000 })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '状态' })).toHaveAttribute('href', 'https://example.com')
    expect(screen.queryByText(/GPL-3\.0/)).not.toBeInTheDocument()
  })

  it('explains the path of the traffic a visitor picks', async () => {
    const { container } = site({})
    fireEvent.click(await screen.findByRole('radio', { name: 'AI 服务' }, { timeout: 8000 }))
    expect(container.querySelector('[data-flow="rule"][data-on]')).toHaveAttribute('data-kind', 'ai')
    expect(container.querySelector('[data-flow="out"][data-on]')).toHaveAttribute('data-kind', 'ai')
    // Ads are matched before AI services: the request passes that one rule.
    expect(container.querySelectorAll('[data-flow="rule"] > i')).toHaveLength(1)
    fireEvent.click(screen.getByRole('button', { name: '显示全部流量' }))
    expect(container.querySelector('[data-flow][data-on]')).toBeNull()
  })

  it('answers a pointer with motion and a key with the result', async () => {
    const { container } = site({})
    const kind = await screen.findByRole('radio', { name: 'AI 服务' }, { timeout: 8000 })
    const picks: [HTMLElement, string][] = [
      [kind, '.lp-route[data-moves]'],
      [screen.getByRole('radio', { name: 'Stash' }), '.lp-clients[data-moves]'],
      [screen.getByRole('button', { name: /选择套餐/ }), '.lp-steps[data-live]'],
      [container.querySelector('summary')!, '[data-instant="no"]'],
    ]
    for (const [control, moving] of picks) {
      // A click made by a key has no click count.
      fireEvent.click(control, { detail: 0 })
      expect(container.querySelector(moving)).toBeNull()
    }
    const others = [
      screen.getByRole('radio', { name: '流媒体' }),
      screen.getByRole('radio', { name: 'Loon' }),
      screen.getByRole('button', { name: /导入客户端/ }),
      container.querySelector('summary')!,
    ]
    for (const [i, control] of others.entries()) {
      fireEvent.click(control, { detail: 1 })
      expect(container.querySelector(picks[i]![1])).not.toBeNull()
    }
  })

  it('stops the film of the steps with the motion of the page', async () => {
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        private readonly cb: IntersectionObserverCallback
        constructor(cb: IntersectionObserverCallback) {
          this.cb = cb
        }
        observe(target: Element) {
          if (target.matches('.lp-film'))
            this.cb([{ isIntersecting: true, target } as IntersectionObserverEntry], this as never)
        }
        unobserve() {}
        disconnect() {}
      },
    )
    const { container } = site({})
    expect(await screen.findByRole('button', { name: '暂停演示' }, { timeout: 8000 })).toBeInTheDocument()
    act(() => setPaused(true))
    expect(screen.getByRole('button', { name: '播放演示' })).toBeInTheDocument()
    expect(container.querySelector('.lp-steps')).toHaveAttribute('data-hold')
    // Resuming the page does not restart it: that is what its own button is for.
    act(() => setPaused(false))
    expect(screen.getByRole('button', { name: '播放演示' })).toBeInTheDocument()
  })
})

describe('landing session', () => {
  beforeEach(() => {
    resetPage()
    // Without the closing panel, whose button repeats the first one.
    const config = { ...GUEST_CONFIG, landing: { ...GUEST_CONFIG.landing, sections: ['plans'] } }
    mockApi({ 'GET /guest/config': config, 'GET /guest/plans': [] })
  })
  afterEach(() => vi.unstubAllGlobals())

  const link = (name: string) => screen.findByRole('link', { name }, { timeout: 8000 })

  it('offers registration and sign-in to a guest', async () => {
    const { container } = renderAt('/')
    expect(await link('登录')).toHaveAttribute('href', '/login')
    expect(await link('立即开始')).toHaveAttribute('href', '/register')
    expect(await link('已有账户登录')).toHaveAttribute('href', '/login')
    expect(screen.queryByRole('link', { name: '进入控制台' })).not.toBeInTheDocument()
    expect(container.querySelector('[data-session-only]')).toBeNull()
  })

  it('leads a signed-in visitor to the console', async () => {
    signIn()
    const { container } = renderAt('/')
    expect(await link('进入控制台')).toHaveAttribute('href', '/dashboard')
    expect(await link('立即开始')).toHaveAttribute('href', '/dashboard')
    expect(screen.queryByRole('link', { name: '登录' })).not.toBeInTheDocument()
    expect(screen.queryByRole('link', { name: '已有账户登录' })).not.toBeInTheDocument()
    expect(container.querySelector('[data-session-only]')).toBeNull()
  })

  it('prerenders both variants for the boot script to choose from', async () => {
    vi.stubGlobal('__GG_PRERENDER__', true)
    const { container } = renderAt('/')
    await link('进入控制台')
    const links = (only: string) =>
      [...container.querySelectorAll(`[data-session-only="${only}"] a`)].map((a) => [
        a.textContent,
        a.getAttribute('href'),
      ])

    expect(links('guest')).toEqual([
      ['登录', '/login'],
      ['立即开始', '/register'],
      ['已有账户登录', '/login'],
    ])
    expect(links('member')).toEqual([
      ['进入控制台', '/dashboard'],
      ['立即开始', '/dashboard'],
    ])
  })
})

describe('client logos', () => {
  const dir = path.resolve(import.meta.dirname, '../assets/clients')

  it('shows one for every client', async () => {
    resetPage()
    mockApi({ 'GET /guest/config': GUEST_CONFIG, 'GET /guest/plans': [] })
    renderAt('/')
    const dock = await screen.findByRole('group', { name: '选择客户端' }, { timeout: 8000 })
    const logos = [...dock.querySelectorAll('img')].map((img) => img.getAttribute('src') ?? '')
    expect(within(dock).getAllByRole('radio')).toHaveLength(logos.length)
    const files = readdirSync(dir).filter((f) => f.endsWith('.svg'))
    expect(logos.map((src) => /([\w-]+\.svg)/.exec(src)?.[1]).sort()).toEqual(files.sort())
    vi.unstubAllGlobals()
  })

  it('are plain drawings', () => {
    const drawings = readdirSync(dir)
      .filter((f) => f.endsWith('.svg'))
      .map((f) => [f, readFileSync(path.join(dir, f), 'utf8')] as const)
    const start = '<svg xmlns="http://www.w3.org/2000/svg" viewBox='
    expect(drawings.filter(([, svg]) => !svg.startsWith(start)).map(([f]) => f)).toEqual([])
    const active = /<script|<filter|<image|<style|\son\w+=|href=/
    expect(drawings.filter(([, svg]) => active.test(svg)).map(([f]) => f)).toEqual([])
  })
})
