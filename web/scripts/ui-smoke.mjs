#!/usr/bin/env node
/**
 * UI smoke crawl against a running ggboard (the Go binary serving dist/, seeded by scripts/e2e-full.sh):
 * visits every public, user and admin page in both locales, light + dark, desktop + phone width, and
 * reports console errors/warnings, page errors, failed requests, leaked i18n keys / placeholders, text lines a
 * clipping box cuts through, horizontal overflow and pages that scroll past their end. Optional screenshots.
 *
 *   BASE=http://127.0.0.1:18090 node scripts/ui-smoke.mjs                 # report (exit 1 on findings)
 *   BASE=… USER_EMAIL=user@example.com node scripts/ui-smoke.mjs --quick  # zh-CN light desktop + phone only
 *   BASE=… node scripts/ui-smoke.mjs --shots=../docs/screenshots           # also write screenshots
 *   BASE=… node scripts/ui-smoke.mjs --axe --only=admin --pages=settings   # accessibility of the settings pages
 *
 * Needs a Chrome binary (CHROME_PATH, default: macOS Google Chrome) — puppeteer-core does not download one.
 */
import fs from 'node:fs'
import path from 'node:path'
import puppeteer from 'puppeteer-core'

const BASE = process.env.BASE ?? 'http://127.0.0.1:18090'
const CHROME = process.env.CHROME_PATH ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const ADMIN = {
  email: process.env.ADMIN_EMAIL ?? 'admin@example.com',
  password: process.env.ADMIN_PASSWORD ?? 'Passw0rd!!',
}
const USER = {
  email: process.env.USER_EMAIL ?? 'user@example.com',
  password: process.env.USER_PASSWORD ?? 'Passw0rd!!',
}
const args = new Set(process.argv.slice(2))
const quick = args.has('--quick')
// --axe: run axe-core (the engine behind Lighthouse accessibility; resolved from the lighthouse dependency
// tree) on every page and report violations.
const axeSource = args.has('--axe')
  ? fs.readFileSync(
      path.join(
        path.dirname(fs.realpathSync(path.join(import.meta.dirname, '..', 'node_modules', '.pnpm'))),
        '.pnpm',
        fs
          .readdirSync(path.join(import.meta.dirname, '..', 'node_modules', '.pnpm'))
          .find((d) => d.startsWith('axe-core@')),
        'node_modules/axe-core/axe.min.js',
      ),
      'utf8',
    )
  : null
const only = [...args].find((a) => a.startsWith('--only='))?.slice(7)
// --pages=<text>: only the pages whose path contains it.
const pagesWith = [...args].find((a) => a.startsWith('--pages='))?.slice(8) ?? ''

async function api(method, p, body, token) {
  const res = await fetch(BASE + '/api/v1' + p, {
    method,
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  })
  const json = await res.json().catch(() => null)
  if (!res.ok) throw new Error(`${method} ${p} → ${res.status} ${JSON.stringify(json)}`)
  return json
}

async function session(who) {
  const { data } = await api('POST', '/passport/login', who)
  if (!data.token) throw new Error(`login ${who.email}: ${JSON.stringify(data)}`)
  return data
}

const user = await session(USER)
const admin = await session(ADMIN)
const orders = await api('GET', '/user/orders', undefined, user.token)
const tickets = await api('GET', '/user/tickets', undefined, user.token)
const tradeNo = orders.data[0]?.trade_no
const ticketId = tickets.data[0]?.id

const pages = {
  guest: ['/', '/login', '/register', '/forgot', '/nope-404'],
  user: [
    '/dashboard',
    '/shop',
    '/orders',
    tradeNo && `/orders/${tradeNo}`,
    '/subscription',
    '/profile',
    '/profile?tab=security',
    '/invite',
    '/tickets',
    ticketId && `/tickets/${ticketId}`,
    '/knowledge',
    '/notices',
  ].filter(Boolean),
  admin: [
    '/admin',
    '/admin/dashboard',
    '/admin/users',
    '/admin/plans',
    '/admin/groups',
    '/admin/nodes',
    '/admin/routes',
    '/admin/orders',
    '/admin/coupons',
    '/admin/payments',
    '/admin/tickets',
    '/admin/notices',
    '/admin/knowledge',
    '/admin/faq',
    '/admin/settings',
    ...['appearance', 'register', 'subscribe', 'order', 'invite', 'server', 'email', 'app', 'security'].map(
      (g) => `/admin/settings?group=${g}`,
    ),
    '/admin/mail-templates',
    '/admin/mail-templates?name=order_paid&locale=en',
    '/admin/rulesets',
    '/admin/system',
  ],
}

const variants = []
for (const locale of quick ? ['zh-CN'] : ['zh-CN', 'en'])
  for (const theme of quick ? ['light'] : ['light', 'dark'])
    for (const width of [1440, 375]) variants.push({ locale, theme, width })

// i18n leaks: a text node that is only a dotted key ("nodes.ps.tcpHeader", "common:actions.save") or an
// unreplaced {placeholder}.
const LEAK_SCRIPT = () => {
  const out = []
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
  const key = /^[a-z][\w-]*(:[\w-]+)?(\.[\w-]+)+$/
  const placeholder = /\{[a-zA-Z_]+\}/
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const t = n.textContent.trim()
    if (!t || n.parentElement?.closest('script,style,pre,code,textarea,[data-allow-raw]')) continue
    const host = /^[\w-]+(\.[\w-]+)*\.(com|org|net|io|top|cc|cn|dev|app)$/.test(t) || /^go\d/.test(t)
    if (
      (key.test(t) && !host && !t.includes('@')) ||
      (placeholder.test(t) && !t.includes('://') && !/ · /.test(t))
    )
      out.push(t)
  }
  // a form label that is still the raw setting / field key ("passkey_rp_id")
  for (const l of document.querySelectorAll('label,[data-slot=label]')) {
    const t = l.textContent.trim()
    if (/^[a-z][a-z0-9]*(_[a-z0-9]+)+$/.test(t)) out.push(`label=${t}`)
  }
  for (const el of document.querySelectorAll('[aria-label],[placeholder],[title]')) {
    for (const a of ['aria-label', 'placeholder', 'title']) {
      const v = el.getAttribute(a)
      if (v && (key.test(v) || placeholder.test(v))) out.push(`${a}=${v}`)
    }
  }
  return [...new Set(out)].slice(0, 20)
}

// Text a clipping box cuts through: a line partly drawn at the edge of an `overflow: hidden | clip` box, like the
// notice preview whose cut line showed its top 4 px (MISTAKES #336). Lines wholly outside the box (line-clamp, a
// closed section), lines in a scroll area (the reader moves them) and edges a mask fades out are fine.
const CLIP_SCRIPT = () => {
  const out = []
  const range = document.createRange()
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const host = n.parentElement
    if (!n.textContent.trim() || !host || host.closest('script,style,textarea,select,option')) continue
    if (!host.checkVisibility({ visibilityProperty: true, opacityProperty: true })) continue
    range.selectNodeContents(n)
    lines: for (const line of range.getClientRects()) {
      if (line.width < 2 || line.height < 4) continue
      for (let el = host; el && el !== document.documentElement; el = el.parentElement) {
        const cs = getComputedStyle(el)
        const scrolls = cs.overflowY === 'auto' || cs.overflowY === 'scroll'
        if (!scrolls && cs.overflowY !== 'hidden' && cs.overflowY !== 'clip') continue
        const box = el.getBoundingClientRect()
        if (box.height < 2) continue // visually hidden (sr-only)
        const margin = cs.overflowY === 'clip' ? Number.parseFloat(cs.overflowClipMargin) || 0 : 0
        const top = box.top + Number.parseFloat(cs.borderTopWidth) - margin
        const bottom = box.bottom - Number.parseFloat(cs.borderBottomWidth) + margin
        const shown = Math.min(line.bottom, bottom) - Math.max(line.top, top)
        if (shown >= line.height - 0.5) continue // whole line inside: ask the next box out
        if (scrolls || shown <= 0) continue lines
        const hidden = line.height - shown
        if (cs.maskImage === 'none' && shown > 2 && hidden > Math.max(3, line.height * 0.3)) {
          const name = `${el.tagName.toLowerCase()}${[...el.classList]
            .slice(0, 3)
            .map((c) => `.${c}`)
            .join('')}`
          out.push(
            `"${n.textContent.trim().slice(0, 24)}" in ${name} (${Math.round(shown)}/${Math.round(line.height)} px)`,
          )
        }
        continue lines
      }
    }
  }
  return [...new Set(out)].slice(0, 20)
}

const browser = await puppeteer.launch({
  executablePath: CHROME,
  headless: true,
  args: ['--no-first-run', '--disable-extensions'],
})
const findings = []
const shotsDir = [...args].find((a) => a.startsWith('--shots='))?.slice(8)

try {
  for (const [role, list] of Object.entries(pages)) {
    if (only && only !== role) continue
    for (const v of variants) {
      const ctx = await browser.createBrowserContext()
      const page = await ctx.newPage()
      await page.setViewport({
        width: v.width,
        height: v.width < 768 ? 812 : 900,
        isMobile: v.width < 768,
        hasTouch: v.width < 768,
      })
      await page.emulateMediaFeatures([{ name: 'prefers-color-scheme', value: v.theme }])
      const sess = role === 'admin' ? admin : role === 'user' ? user : null
      await page.evaluateOnNewDocument(
        (s, locale) => {
          localStorage.setItem(
            'gg-ui',
            JSON.stringify({ state: { theme: 'system', locale, sidebarCollapsed: false }, version: 1 }),
          )
          if (s)
            localStorage.setItem(
              'gg-auth',
              JSON.stringify({ state: { token: s.token, user: s.user }, version: 1 }),
            )
        },
        sess,
        v.locale,
      )
      let current = ''
      const add = (kind, detail) => findings.push({ role, ...v, page: current, kind, detail })
      page.on('console', (m) => {
        if (m.type() === 'error' || m.type() === 'warn') add(`console.${m.type()}`, m.text().slice(0, 300))
      })
      page.on('pageerror', (e) => add('pageerror', String(e).slice(0, 300)))
      page.on('requestfailed', (r) => {
        if (!r.failure()?.errorText.includes('ERR_ABORTED'))
          add('requestfailed', `${r.url()} ${r.failure()?.errorText}`)
      })
      page.on('response', (r) => {
        const u = r.url()
        if (r.status() >= 400 && !(current === '/nope-404' && !u.includes('/api/')))
          add(`http ${r.status()}`, u.replace(BASE, ''))
      })
      for (const p of list.filter((path) => path.includes(pagesWith))) {
        current = p
        await page
          .goto(BASE + p, { waitUntil: 'networkidle0', timeout: 30000 })
          .catch((e) => add('goto', String(e)))
        await new Promise((r) => setTimeout(r, 400))
        const landed = new URL(page.url()).pathname
        const expected = p === '/admin' ? '/admin/dashboard' : new URL(BASE + p).pathname
        if (landed !== expected) add('redirect', `→ ${landed}`)
        const leaks = await page.evaluate(LEAK_SCRIPT)
        if (leaks.length) add('i18n', leaks.join(' | '))
        const clipped = await page.evaluate(CLIP_SCRIPT)
        if (clipped.length) add('clipped-text', clipped.join(' | '))
        if (axeSource) {
          await page.evaluate(axeSource)
          const violations = await page.evaluate(async () => {
            const r = await window.axe.run(document, { resultTypes: ['violations'] })
            return r.violations.map((v) => {
              const n = v.nodes[0]
              const why = (n?.any?.[0] ?? n?.all?.[0] ?? n?.none?.[0])?.message ?? ''
              return `${v.id}(${v.nodes.length}): ${n?.html?.slice(0, 140)} — ${why.slice(0, 160)}`
            })
          })
          for (const v of violations) add('axe', v)
        }
        // With mobile emulation, overflowing content widens the *layout* viewport (innerWidth > device width),
        // so compare against the emulated width too (MISTAKES #124).
        const overflow = await page.evaluate(
          (w) => Math.max(document.documentElement.scrollWidth, window.innerWidth) - w,
          v.width,
        )
        if (overflow > 1) add('overflow-x', `${overflow}px`)
        // Scrolls on after the end of the page: something out of the flow is taller than it looks (a `sr-only` table,
        // MISTAKES #380), and the sticky sidebar slides away with it.
        const past = await page.evaluate(() => {
          const shell = document.querySelector('#root > *')
          const end = Math.max(innerHeight, (shell?.getBoundingClientRect().bottom ?? 0) + scrollY)
          return Math.round(document.documentElement.scrollHeight - end)
        })
        if (past > 1) add('overflow-y', `${past}px below the page`)
        const title = await page.title()
        if (!title || (title === 'GG Bond' && p !== '/')) add('title', JSON.stringify(title))
        if (shotsDir) {
          const name = `${role}${p.replace(/[/?=]+/g, '_')}-${v.locale}-${v.theme}-${v.width}.png`
          fs.mkdirSync(shotsDir, { recursive: true })
          await page.screenshot({ path: path.join(shotsDir, name) })
        }
      }
      await ctx.close()
    }
  }
} finally {
  await browser.close()
}

// Collapse identical findings across variants.
const grouped = new Map()
for (const f of findings) {
  const k = `${f.role} ${f.page} ${f.kind} ${f.detail}`
  const g = grouped.get(k) ?? { ...f, variants: [] }
  g.variants.push(`${f.locale}/${f.theme}/${f.width}`)
  grouped.set(k, g)
}
for (const g of grouped.values())
  console.log(
    `[${g.kind}] ${g.role} ${g.page} :: ${g.detail}  (${g.variants.length === variants.length ? 'all' : g.variants.join(',')})`,
  )
console.log(`${grouped.size} distinct findings`)
process.exit(grouped.size ? 1 : 0)
