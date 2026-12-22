#!/usr/bin/env node
/**
 * README screenshots (docs/screenshots/*.png, 1440×900) from a running, seeded, throwaway ggboard:
 *
 *   KEEP=1 USER_EMAIL=user@example.com GGBOARD_FRONTEND_DIR=$PWD/web/dist scripts/e2e-full.sh   # seed (repo root)
 *   BASE=http://127.0.0.1:<port> CHROME_PATH=… node scripts/screenshots.mjs [outDir]   # default ../docs/screenshots
 *   ONLY=orders,order BASE=… node scripts/screenshots.mjs                              # only these scenes
 *
 * Build web/ with prerendering first (`CHROME_PATH=… pnpm build`). Signs in through the API (ADMIN_EMAIL /
 * USER_EMAIL, password ADMIN_PASSWORD / USER_PASSWORD; accounts without 2FA), opens each scene in light and/or dark,
 * waits for data and idle-time animations and writes `<scene>-<theme>.png`. Needs Chrome (CHROME_PATH). Fonts are
 * the system's: macOS gives the intended SF / PingFang look; elsewhere install Noto Sans SC and Noto Color Emoji
 * (region flags are boxes without an emoji font).
 *
 * It writes to the panel, so point it at a throwaway instance only. Before the first scene it makes sure that
 * (idempotent; kept afterwards):
 * - the user's default profile uses the "standard" template (e2e-full leaves it on "none") and a second profile
 *   "手机" (slug `mobile`) has node operations (type/region filters, renames, flags);
 * - the user's age key is post-quantum (`age1pq1…`, generated when missing or legacy) and switched on;
 * - the access log starts with fetches by five client User-Agents (skipped when it already does);
 * - payments without an icon get their gateway's preset, e2e-full's "Alipay (EPay)" is renamed "支付宝", and
 *   "USDT" (Epusdt) and "信用卡" (Stripe) exist, with made-up credentials and example.com URLs;
 * - the e-mail suffix whitelist is on (example.com, example.org) and Telegram has a made-up admin chat ID (no bot
 *   token, so nothing is sent).
 * For the orders scenes it assigns the user a pending renewal as the admin (no balance, coupon or surplus is
 * used, so it cannot complete on the spot; asserted to be pending) and cancels it right after them; an unpaid
 * order that already existed is shown and left alone. A failed cancel is printed and makes the exit code 1.
 * Subscription tokens and node secrets (REALITY private keys, server keys, passwords) are replaced with dots in
 * the page before each shot; caret and scroll-bar gutter are hidden.
 */
import fs from 'node:fs'
import path from 'node:path'
import puppeteer from 'puppeteer-core'

const BASE = process.env.BASE ?? 'http://127.0.0.1:18090'
const OUT = path.resolve(process.argv[2] ?? path.join(import.meta.dirname, '..', '..', 'docs', 'screenshots'))
const CHROME = process.env.CHROME_PATH ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const ONLY = new Set((process.env.ONLY ?? '').split(',').filter(Boolean))
const ADMIN = {
  email: process.env.ADMIN_EMAIL ?? 'admin@example.com',
  password: process.env.ADMIN_PASSWORD ?? 'Passw0rd!!',
}
const USER = {
  email: process.env.USER_EMAIL ?? 'user@example.com',
  password: process.env.USER_PASSWORD ?? 'Passw0rd!!',
}

class ApiError extends Error {
  constructor(message, status) {
    super(message)
    this.status = status
  }
}

async function api(method, p, body, token) {
  const res = await fetch(`${BASE}/api/v1${p}`, {
    method,
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  })
  const json = await res.json().catch(() => null)
  if (!res.ok) throw new ApiError(`${method} ${p} → ${res.status} ${JSON.stringify(json)}`, res.status)
  return json.data
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const user = await api('POST', '/passport/login', USER)
const admin = await api('POST', '/passport/login', ADMIN)
if (!user.token || !admin.token) throw new Error('sign-in needs accounts without 2FA')
const asUser = (method, p, body) => api(method, p, body, user.token)
const asAdmin = (method, p, body) => api(method, p, body, admin.token)

// ---------------------------------------------------------------------------------------------- scene data

const PROFILE = { name: '手机', slug: 'mobile' }
const NODE_OPS = {
  types: ['vless', 'shadowsocks'],
  regions: ['HK', 'JP', 'SG'],
  include: [],
  exclude: ['(?i)expire|traffic|官网'],
  rename: [
    { match: 'Hong Kong', replace: '香港' },
    { match: 'Tokyo', replace: '东京' },
    { match: 'Singapore', replace: '新加坡' },
  ],
  prefix: '',
  suffix: '',
  emoji: 'add',
  sort: 'region',
  dedupe: true,
  limit: 0,
}
/** Newest first in the access log (fetched in reverse). */
const CLIENTS = [
  'Shadowrocket/2070 CFNetwork/1568.300.101 Darwin/24.2.0',
  'SFI/1.11.4 (Build 2; sing-box 1.11.4; language zh_CN)',
  'mihomo/1.19.27',
  'clash-verge/v2.2.3',
  'Stash/2.7.6 Clash/1.9.0',
]
const PAYMENTS = [
  {
    gateway: 'epusdt',
    name: 'USDT',
    icon: 'preset:usdt',
    config: { api_url: 'https://epusdt.example.com', api_token: 'example-epusdt-token' },
  },
  {
    gateway: 'stripe',
    name: '信用卡',
    icon: 'preset:card',
    config: { secret_key: 'sk_test_example0000000000', webhook_secret: 'whsec_example0000000000' },
  },
]
const GATEWAY_ICON = {
  epusdt: 'usdt',
  stripe: 'card',
  alipay_f2f: 'alipay',
  coinbase: 'coinbase',
  btcpay: 'btcpay',
}

async function seedProfiles() {
  // e2e-full leaves the default profile on the "none" template: no categories to show.
  const current = await asUser('GET', '/user/rule-profile')
  if (current.template !== 'standard') await asUser('PUT', '/user/rule-profile', { template: 'standard' })
  const profiles = await asUser('GET', '/user/rule-profiles')
  if (!profiles.some((p) => p.slug === PROFILE.slug)) await asUser('POST', '/user/rule-profiles', PROFILE)
  const view = await asUser('GET', `/user/rule-profiles/${PROFILE.slug}`)
  await asUser('PUT', `/user/rule-profiles/${PROFILE.slug}`, { ...view.effective, nodes: NODE_OPS })
}

/** Returns the private key (masked by the page anyway; listed as a secret too). */
async function seedAgeKey() {
  let key = await asUser('GET', '/user/subscription/age')
  if (!key?.public_key?.startsWith('age1pq1')) {
    key = await asUser('POST', '/user/subscription/age', {
      regenerate: Boolean(key?.public_key),
      enabled: true,
    })
  } else if (!key.enabled) {
    key = await asUser('PATCH', '/user/subscription/age', { enabled: true })
  }
  if (!key.public_key.startsWith('age1pq1') || !key.enabled)
    throw new Error('age key is not post-quantum and on')
  return key.private_key
}

async function seedAccessLog(subscribeUrl) {
  const families = CLIENTS.map((ua) => ua.split(/[ ;(]/)[0])
  const log = await asUser('GET', '/user/subscription/access-log')
  if (families.every((f, i) => log[i]?.client === f)) return
  const url = new URL(subscribeUrl)
  for (const ua of CLIENTS.toReversed()) {
    const res = await fetch(`${BASE}${url.pathname}${url.search}`, { headers: { 'User-Agent': ua } })
    await res.arrayBuffer()
    if (!res.ok) throw new Error(`subscription fetch (${ua}) → ${res.status}`)
    await sleep(50) // distinct timestamps keep the order
  }
}

async function seedPayments() {
  const list = await asAdmin('GET', '/admin/payments')
  for (const p of list) {
    const patch = {}
    if (!p.icon) patch.icon = `preset:${GATEWAY_ICON[p.gateway] ?? p.config?.type ?? 'card'}`
    if (p.name === 'Alipay (EPay)') patch.name = '支付宝'
    if (Object.keys(patch).length) await asAdmin('PATCH', `/admin/payments/${p.id}`, patch)
  }
  for (const p of PAYMENTS) {
    if (!list.some((x) => x.name === p.name))
      await asAdmin('POST', '/admin/payments', { ...p, enabled: true })
  }
}

async function seedSettings() {
  await asAdmin('PUT', '/admin/settings', {
    email_whitelist_enable: true,
    email_whitelist_suffix: ['example.com', 'example.org'],
    telegram_admin_chat_ids: ['-1001234567890'],
  })
}

/** The pending order of the orders scenes: `{tradeNo, owned}` while open. */
let pending = null

async function openPendingOrder() {
  if (pending) return
  const me = await asUser('GET', '/user/me')
  const plans = await asUser('GET', '/user/plans')
  const plan = plans.find((p) => p.id === me.plan_id) ?? plans[0]
  const period = Object.keys(plan?.prices ?? {}).find((k) => k !== 'reset_traffic')
  if (!period) throw new Error('no plan with a price to order')
  try {
    // Admin-assigned: no balance, coupon or surplus, so it cannot be fulfilled on the spot (MISTAKES #155).
    const order = await asAdmin('POST', '/admin/orders', { email: USER.email, plan_id: plan.id, period })
    pending = { tradeNo: order.trade_no, owned: true }
  } catch (error) {
    if (error.status !== 409) throw error
    const [open] = await asUser('GET', '/user/orders?status=0')
    if (!open) throw error
    console.warn(`showing the unpaid order ${open.trade_no} that already existed (left as it is)`)
    pending = { tradeNo: open.trade_no, owned: false }
  }
  const { status } = await asUser('GET', `/user/orders/${pending.tradeNo}`)
  if (status !== 0) throw new Error(`order ${pending.tradeNo} is not pending (status ${status})`)
}

async function closePendingOrder() {
  if (!pending) return
  const { tradeNo, owned } = pending
  pending = null
  if (!owned) return
  try {
    await asUser('POST', `/user/orders/${tradeNo}/cancel`)
  } catch (error) {
    console.error(`could not cancel the pending order ${tradeNo}: ${error.message}`)
    process.exitCode = 1
  }
}

// ---------------------------------------------------------------------------------------------- page helpers

/** Scrolls the window so that `selector` sits `offset` px below the top (under the sticky header). */
async function scrollTo(page, selector, offset = 80) {
  await page.waitForSelector(selector, { visible: true })
  await page.evaluate(
    (sel, off) => {
      const el = document.querySelector(sel)
      window.scrollTo({ top: el.getBoundingClientRect().top + window.scrollY - off, behavior: 'instant' })
    },
    selector,
    offset,
  )
}

async function clickTab(page, label) {
  const tab = await page.waitForSelector(`::-p-xpath(//*[@role="tab"][normalize-space()="${label}"])`)
  await tab.click()
}

/** Scrolls the nearest scrolling ancestor of `handle` (a sheet body) so that it starts `gap` px below the
 *  sheet's title; when the sheet cannot scroll that far, back off until nothing is cut in half at the top. */
async function scrollWithin(handle, gap = 16) {
  await handle.evaluate((el, g) => {
    let box = el.parentElement
    while (
      box &&
      !(box.scrollHeight > box.clientHeight && /auto|scroll/.test(getComputedStyle(box).overflowY))
    ) {
      box = box.parentElement
    }
    const title = el.closest('[role="dialog"]')?.querySelector('h2')
    const edge = Math.max(box.getBoundingClientRect().top, title?.getBoundingClientRect().bottom ?? 0)
    box.scrollTop += el.getBoundingClientRect().top - edge - g
    const cut = [...box.querySelectorAll('label, legend, span, p, input, textarea, button')]
      .map((n) => n.getBoundingClientRect())
      .filter((r) => r.height > 0 && r.top < edge && r.bottom > edge)
    if (cut.length) box.scrollTop -= edge + g - Math.min(...cut.map((r) => r.top))
  }, gap)
}

/** Node secrets (REALITY private keys, server keys, passwords) from the admin API. */
async function nodeSecrets() {
  const out = []
  const walk = (value, key = '') => {
    if (Array.isArray(value)) value.forEach((v) => walk(v))
    else if (value && typeof value === 'object') Object.entries(value).forEach(([k, v]) => walk(v, k))
    else if (
      typeof value === 'string' &&
      value.length >= 8 &&
      /private_key|password|server_key|secret|token/i.test(key)
    )
      out.push(value)
  }
  walk(await asAdmin('GET', '/admin/nodes'))
  return out
}

/** Replaces subscription tokens and every known secret in text and fields with dots. */
async function maskSecrets(page) {
  await page.evaluate((list) => {
    const dots = (n) => '•'.repeat(Math.min(n, 24))
    const mask = (s) =>
      list.reduce(
        (acc, secret) => acc.split(secret).join(dots(secret.length)),
        s.replace(/([?&]token=)[^&\s"']+/g, `$1${dots(16)}`),
      )
    for (const el of document.querySelectorAll('input:not([type="password"]), textarea')) {
      const value = mask(el.value)
      if (value !== el.value) el.value = value
    }
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    for (let n = walk.nextNode(); n; n = walk.nextNode()) {
      const value = mask(n.nodeValue)
      if (value !== n.nodeValue) n.nodeValue = value
    }
  }, secrets)
}

// ---------------------------------------------------------------------------------------------- scenes

const subscription = await asUser('GET', '/user/subscription')
await seedProfiles()
const secrets = [subscription.token, await seedAgeKey(), ...(await nodeSecrets())].filter(Boolean)
await seedAccessLog(subscription.subscribe_url)
await seedPayments()
await seedSettings()

/** scene: name, who, path (string or function), themes, optional before() / after() and prepare(page). */
const scenes = [
  {
    name: 'landing',
    who: null,
    path: '/',
    themes: ['light', 'dark'],
    prepare: async (page) => {
      await page.waitForSelector('canvas') // the globe comes in when the browser is idle
      await sleep(2500) // and needs a moment to fade in and draw its first arcs
    },
  },
  { name: 'login', who: null, path: '/login', themes: ['light', 'dark'] },
  { name: 'dashboard', who: user, path: '/dashboard', themes: ['light', 'dark'] },
  {
    name: 'subscription-profiles',
    who: user,
    path: '/subscription',
    themes: ['light', 'dark'],
    prepare: async (page) => {
      await page.waitForSelector('#subscribe-url')
      await page.waitForSelector('[role="tab"]')
    },
  },
  {
    name: 'subscription-rules',
    who: user,
    path: '/subscription',
    themes: ['light', 'dark'],
    prepare: async (page) => {
      const heading = await page.waitForSelector(
        '::-p-xpath(//h2[contains(., "分流规则") or contains(., "Routing rules")])',
      )
      await heading.evaluate((h) => {
        window.scrollTo({ top: h.getBoundingClientRect().top + window.scrollY - 72, behavior: 'instant' })
      })
    },
  },
  {
    name: 'subscription-nodeops',
    who: user,
    path: `/subscription?profile=${PROFILE.slug}`,
    themes: ['light'],
    prepare: async (page) => {
      await clickTab(page, '节点处理')
      await page.waitForSelector('#nodeops-title', { visible: true })
      await page.waitForSelector('[aria-labelledby="nodeops-preview-title"] li')
      await scrollTo(page, '[role="tablist"][aria-label^="编辑「"]', 80)
    },
  },
  {
    name: 'subscription-age',
    who: user,
    path: '/subscription',
    themes: ['light'],
    prepare: async (page) => {
      await page.waitForSelector('[data-testid="age-private-key"]')
      await page.waitForSelector('[aria-labelledby="access-recent"] li')
      await scrollTo(page, 'section[aria-labelledby="access-title"]', 80)
    },
  },
  { name: 'shop', who: user, path: '/shop', themes: ['light', 'dark'] },
  { name: 'orders', who: user, path: '/orders', themes: ['light'], before: openPendingOrder },
  {
    name: 'order',
    who: user,
    path: () => `/orders/${pending.tradeNo}`,
    themes: ['light'],
    before: openPendingOrder,
    after: closePendingOrder,
  },
  { name: 'admin-dashboard', who: admin, path: '/admin/dashboard', themes: ['light', 'dark'] },
  {
    name: 'admin-node-editor',
    who: admin,
    path: '/admin/nodes',
    themes: ['light', 'dark'],
    prepare: async (page) => {
      const edit = await page.waitForSelector(
        'button[aria-label^="编辑节点"], button[aria-label^="Edit node"]',
      )
      await edit.click()
      await page.waitForSelector('[role="dialog"] [role="tab"]')
      await sleep(400)
      const tabs = await page.$$('[role="dialog"] [role="tab"]')
      await tabs[1]?.click() // protocol settings
    },
  },
  {
    name: 'admin-payments-icons',
    who: admin,
    path: '/admin/payments',
    themes: ['light'],
    prepare: async (page) => {
      const edit = await page.waitForSelector('button[aria-label^="编辑: "]')
      await edit.click()
      await page.waitForSelector('[role="dialog"] [role="radiogroup"]', { visible: true })
      await sleep(400)
      // From "显示与费用" (name, icon grid, fees) down.
      await scrollWithin(
        await page.waitForSelector('::-p-xpath(//*[@role="dialog"]//legend[normalize-space()="显示与费用"])'),
      )
    },
  },
  { name: 'admin-settings', who: admin, path: '/admin/settings', themes: ['light'] },
  { name: 'admin-settings-register', who: admin, path: '/admin/settings?group=register', themes: ['light'] },
  { name: 'admin-settings-telegram', who: admin, path: '/admin/settings?group=telegram', themes: ['light'] },
]

for (const name of ONLY) {
  if (!scenes.some((s) => s.name === name)) throw new Error(`ONLY: no scene "${name}"`)
}
fs.mkdirSync(OUT, { recursive: true })
const browser = await puppeteer.launch({
  executablePath: CHROME,
  headless: true,
  args: ['--no-first-run', '--hide-scrollbars'],
})
try {
  for (const scene of scenes) {
    if (ONLY.size && !ONLY.has(scene.name)) continue
    await scene.before?.()
    for (const theme of scene.themes) {
      const ctx = await browser.createBrowserContext()
      const page = await ctx.newPage()
      await page.setViewport({ width: 1440, height: 900, deviceScaleFactor: 1 })
      await page.emulateMediaFeatures([
        { name: 'prefers-color-scheme', value: theme },
        { name: 'prefers-reduced-motion', value: 'no-preference' },
      ])
      await page.evaluateOnNewDocument(
        (session) => {
          localStorage.setItem(
            'gg-ui',
            JSON.stringify({
              state: { theme: 'system', locale: 'zh-CN', sidebarCollapsed: false },
              version: 1,
            }),
          )
          if (session) localStorage.setItem('gg-auth', JSON.stringify({ state: session, version: 1 }))
          // Overlay scroll bars as on macOS and phones: no 15 px `scrollbar-gutter` strip (CSSOM, so CSP allows it).
          const sheet = new CSSStyleSheet()
          sheet.replaceSync('* { scrollbar-width: none !important; caret-color: transparent !important; }')
          document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet]
        },
        scene.who ? { token: scene.who.token, user: scene.who.user } : null,
      )
      const target = typeof scene.path === 'function' ? scene.path() : scene.path
      await page.goto(BASE + target, { waitUntil: 'networkidle0' })
      await sleep(1200) // idle-time animations (effects) and count-ups
      if (scene.prepare) {
        await scene.prepare(page)
        await sleep(900)
      }
      // No loading states, transient toasts or secrets in the README.
      await page.waitForFunction(() => !document.querySelector('[aria-busy="true"], .shimmer'), {
        timeout: 15_000,
      })
      await page.evaluate(() =>
        document.querySelectorAll('[data-slot="toast-region"]').forEach((t) => t.remove()),
      )
      await maskSecrets(page)
      const file = path.join(OUT, `${scene.name}-${theme}.png`)
      await page.screenshot({ path: file, type: 'png' })
      console.log(`${path.relative(process.cwd(), file)} ${(fs.statSync(file).size / 1024).toFixed(0)} KB`)
      await ctx.close()
    }
    await scene.after?.()
  }
} finally {
  await browser.close()
  await closePendingOrder()
}
