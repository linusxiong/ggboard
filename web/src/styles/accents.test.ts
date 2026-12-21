/**
 * The accent presets (`brand.css`) against the surfaces of `theme.css`: every text pair reaches WCAG AA, and the
 * blocks that exist twice (OS dark mode, forced dark theme) say the same.
 */
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import { BRAND_ACCENTS } from '@/stores/site'

// Read as files: Vitest empties CSS imports (`css: false`).
const read = (name: string) => readFileSync(path.join(import.meta.dirname, name), 'utf8')

type Decls = Record<string, string>
interface Rule {
  selector: string
  media: string
  decls: Decls
}

/** Top-level rules, and those inside a top-level `@media`, with their custom properties. */
function parse(css: string, media = ''): Rule[] {
  const src = css.replace(/\/\*[\s\S]*?\*\//g, '')
  const rules: Rule[] = []
  let at = 0
  for (let open = src.indexOf('{'); open >= 0; open = src.indexOf('{', at)) {
    let depth = 1
    let end = open + 1
    for (; depth > 0; end++) depth += src[end] === '{' ? 1 : src[end] === '}' ? -1 : 0
    const selector = src.slice(at, open).split(';').pop()!.trim().replace(/\s+/g, ' ')
    const body = src.slice(open + 1, end - 1)
    if (selector.startsWith('@media')) rules.push(...parse(body, selector))
    else if (!selector.startsWith('@')) {
      const decls: Decls = {}
      for (const [, name, value] of body.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g))
        decls[name!] = value!.replace(/\s+/g, ' ').trim()
      rules.push({ selector, media, decls })
    }
    at = end
  }
  return rules
}

const themeRules = parse(read('theme.css'))
const brandRules = parse(read('brand.css'))
const appRules = parse(read('app.css'))
const DARK_MEDIA = '@media (prefers-color-scheme: dark)'

function declsOf(rules: Rule[], selector: string, media = ''): Decls {
  const found = rules.filter((r) => r.selector === selector && r.media === media)
  expect(found.length, `${media} ${selector}`).toBeGreaterThan(0)
  return Object.assign({}, ...found.map((r) => r.decls)) as Decls
}

const OS_DARK = ":root:not([data-theme='light'])"
const FORCED_DARK = ":root[data-theme='dark']"
const PRESET = ':root[data-accent][data-accent]'

type Scheme = 'light' | 'dark'
type Rgba = [number, number, number, number]

/** The custom properties on `<html data-accent=…>`, in cascade order. */
function tokens(scheme: Scheme, accent: string): Decls {
  const dark = scheme === 'dark'
  return {
    ...declsOf(themeRules, ':root'),
    ...(dark ? declsOf(themeRules, FORCED_DARK) : {}),
    ...(accent === 'blue'
      ? {}
      : {
          ...declsOf(brandRules, `[data-accent='${accent}']`),
          ...declsOf(brandRules, PRESET),
          ...(dark ? declsOf(brandRules, `${PRESET}[data-theme='dark']`) : {}),
        }),
  }
}

function color(value: string, vars: Decls): Rgba {
  const ref = /^var\((--[\w-]+)\)$/.exec(value)
  if (ref) return color(vars[ref[1]!]!, vars)
  const hex = /^#([0-9a-f]{6})$/i.exec(value)
  if (hex) {
    const n = Number.parseInt(hex[1]!, 16)
    return [n >> 16, (n >> 8) & 255, n & 255, 1]
  }
  const rgb = /^rgb\((\d+) (\d+) (\d+) \/ ([\d.]+)\)$/.exec(value)
  if (rgb) return [Number(rgb[1]), Number(rgb[2]), Number(rgb[3]), Number(rgb[4])]
  const mix = /^color-mix\(in srgb, (.+) ([\d.]+)%, transparent\)$/.exec(value)
  if (mix) {
    const [r, g, b, a] = color(mix[1]!, vars)
    return [r, g, b, (a * Number(mix[2])) / 100]
  }
  throw new Error(`unreadable colour ${value}`)
}

const over = ([r, g, b, a]: Rgba, base: Rgba): Rgba => [
  r * a + base[0] * (1 - a),
  g * a + base[1] * (1 - a),
  b * a + base[2] * (1 - a),
  1,
]
const luminance = ([r, g, b]: Rgba) => {
  const [x, y, z] = [r, g, b].map((v) => {
    const c = v / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
  return 0.2126 * x + 0.7152 * y + 0.0722 * z
}
const contrast = (a: Rgba, b: Rgba) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number]
  return (hi + 0.05) / (lo + 0.05)
}

/** Lowest contrast per kind of pair for one preset in one appearance. */
function measure(scheme: Scheme, accent: string) {
  const vars = tokens(scheme, accent)
  const get = (name: string) => color(`var(${name})`, vars)
  // Page, card, and in dark also the raised surface of menus and dialogs.
  const surfaces = [
    '--bg-grouped',
    '--bg-grouped-secondary',
    ...(scheme === 'dark' ? ['--overlay'] : []),
  ].map(get)
  const tint = get('--tint')
  const worst = (fg: Rgba, backgrounds: Rgba[]) => Math.min(...backgrounds.map((bg) => contrast(fg, bg)))
  return {
    onTint: contrast(get('--tint-foreground'), tint),
    text: worst(get('--label-blue'), surfaces),
    // HeroUI's soft fills are 15 % of the accent, 20 % hovered; the selected row is `--selection-tint`.
    soft: worst(
      get('--label-blue-soft'),
      surfaces.flatMap((s) => [
        over([tint[0], tint[1], tint[2], 0.15], s),
        over([tint[0], tint[1], tint[2], 0.2], s),
        over(get('--selection-tint'), s),
      ]),
    ),
    shape: worst(tint, surfaces),
    focus: worst(get('--focus'), surfaces),
  }
}

describe('accent presets', () => {
  it('has the colours of every preset but blue, and no others', () => {
    const presets = brandRules.flatMap((r) => /^\[data-accent='(\w+)'\]$/.exec(r.selector)?.[1] ?? [])
    expect(['blue', ...presets]).toEqual(BRAND_ACCENTS)
  })

  for (const scheme of ['light', 'dark'] as const)
    it.each(BRAND_ACCENTS)(`%s is readable in ${scheme}`, (accent) => {
      const c = measure(scheme, accent)
      expect(c.onTint, 'text on a filled button').toBeGreaterThanOrEqual(4.5)
      expect(c.text, 'link on a page, card or dialog').toBeGreaterThanOrEqual(4.5)
      expect(c.soft, 'text on a soft accent fill').toBeGreaterThanOrEqual(4.5)
      // Not text: a button against what is behind it, and the focus ring (WCAG 1.4.11).
      expect(c.shape, 'button shape').toBeGreaterThanOrEqual(3)
      expect(c.focus, 'focus ring').toBeGreaterThanOrEqual(3)
    })
})

describe('dark blocks written twice', () => {
  it('match in theme.css, brand.css and app.css', () => {
    const pairs: [Rule[], string, string][] = [
      [themeRules, OS_DARK, FORCED_DARK],
      [brandRules, `${PRESET}:not([data-theme='light'])`, `${PRESET}[data-theme='dark']`],
      [appRules, OS_DARK, FORCED_DARK],
    ]
    for (const [rules, os, forced] of pairs)
      expect(declsOf(rules, os, DARK_MEDIA)).toEqual(declsOf(rules, forced))
  })

  it('app.css keeps the blue of a status equal to the default accent', () => {
    for (const [scheme, selector] of [
      ['light', ':root'],
      ['dark', FORCED_DARK],
    ] as const) {
      const vars = tokens(scheme, 'blue')
      const info = declsOf(appRules, selector)
      expect([info['--info'], info['--info-text'], info['--info-text-soft']]).toEqual([
        vars['--tint'],
        vars['--label-blue'],
        vars['--label-blue-soft'],
      ])
    }
  })
})
