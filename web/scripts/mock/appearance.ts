/**
 * Dev-only mock of the site appearance endpoints (docs/BRANDING.md), plugged into `server.ts`: the `appearance`
 * settings group with the server's validation (dotted error paths), the image upload with its public `/brand/…` URLs,
 * and the brand part of `/guest/config`. Uploads live in memory. Never part of the bundle.
 *
 *   uploading a file that is no PNG, JPEG, WebP, ICO or SVG by its bytes → 400
 *   uploading more than 512 KiB → 413, a PNG over 4096 px a side → 400, a form or JSON body → 415
 */
import { createHash } from 'node:crypto'
import type { ServerResponse } from 'node:http'

type Json = Record<string, unknown>

export const ACCENTS = ['blue', 'indigo', 'purple', 'pink', 'red', 'orange', 'green', 'teal', 'graphite']
const EFFECTS = ['network', 'particles', 'aurora', 'none']
const SECTIONS = ['features', 'routing', 'plans', 'steps', 'clients', 'faq', 'cta']
const ICONS = 'shield route devices bolt globe lock sparkles gauge server support wallet play'.split(' ')

export const appearanceDefs = [
  { key: 'logo', type: 'string', default: '', image: true },
  { key: 'logo_dark', type: 'string', default: '', image: true },
  { key: 'logo_display', type: 'string', default: 'icon_text', options: ['icon_text', 'image'] },
  { key: 'favicon', type: 'string', default: '', image: true },
  { key: 'brand_accent', type: 'string', default: 'blue', options: ACCENTS },
  { key: 'landing_hero_effect', type: 'string', default: 'network', options: EFFECTS },
  { key: 'landing_sections', type: 'strings', default: SECTIONS, options: SECTIONS, unique: true },
  { key: 'landing_content', type: 'json', default: {} },
  { key: 'footer_text', type: 'string', default: '', max_len: 300, single_line: true },
  { key: 'footer_links', type: 'json', default: [] },
  { key: 'show_powered_by', type: 'bool', default: true },
]

// ---------------------------------------------------------------- uploads

interface Asset {
  type: string
  bytes: Buffer
}
const assets = new Map<string, Asset>()
const EXT: Record<string, string> = {
  'image/png': 'png',
  'image/jpeg': 'jpg',
  'image/webp': 'webp',
  'image/x-icon': 'ico',
  'image/svg+xml': 'svg',
}
const MAX_ASSET = 512 * 1024
const MAX_SIDE = 4096

function sniff(b: Buffer): string | null {
  if (b.subarray(0, 8).equals(Buffer.from('89504e470d0a1a0a', 'hex'))) return 'image/png'
  if (b.subarray(0, 3).equals(Buffer.from('ffd8ff', 'hex'))) return 'image/jpeg'
  if (b.toString('latin1', 0, 4) === 'RIFF' && b.toString('latin1', 8, 12) === 'WEBP') return 'image/webp'
  if (b.subarray(0, 4).equals(Buffer.from('00000100', 'hex'))) return 'image/x-icon'
  return /<svg[\s>]/i.test(b.toString('utf8', 0, 1024)) ? 'image/svg+xml' : null
}

/** `POST /admin/site/assets` → the asset, or why not. */
export function storeAsset(
  bytes: Buffer,
  contentType: string,
): { asset: Json } | { status: number; message: string } {
  if (/^(application\/json|multipart\/|application\/x-www-form)/.test(contentType))
    return { status: 415, message: 'send the image itself as the request body' }
  if (bytes.length > MAX_ASSET) return { status: 413, message: 'the image is larger than 512 KiB' }
  const type = sniff(bytes)
  if (!type) return { status: 400, message: 'not a PNG, JPEG, WebP, ICO or SVG image' }
  const [width, height] = type === 'image/png' ? [bytes.readUInt32BE(16), bytes.readUInt32BE(20)] : [0, 0]
  if (Math.max(width, height) > MAX_SIDE)
    return { status: 400, message: `the image is larger than ${MAX_SIDE} px a side` }
  const url = `/brand/${createHash('sha256').update(bytes).digest('hex').slice(0, 32)}.${EXT[type]}`
  assets.set(url, { type, bytes })
  return { asset: { url, content_type: type, size: bytes.length, width, height } }
}

/** `GET /brand/<hash>.<ext>`; false when the path is not one. */
export function serveAsset(pathname: string, res: ServerResponse): boolean {
  if (!pathname.startsWith('/brand/')) return false
  const asset = assets.get(pathname)
  if (!asset) {
    res.writeHead(404).end()
    return true
  }
  res.writeHead(200, {
    'Content-Type': asset.type,
    'Cache-Control': 'public, max-age=31536000, immutable',
    'X-Content-Type-Options': 'nosniff',
    'Content-Security-Policy': "default-src 'none'; style-src 'unsafe-inline'; sandbox",
  })
  res.end(asset.bytes)
  return true
}

// ---------------------------------------------------------------- validation

type Errors = Record<string, string[]>
const isObject = (v: unknown): v is Json => typeof v === 'object' && v !== null && !Array.isArray(v)

const TEXT: Record<string, number> = {
  eyebrow: 60,
  title: 80,
  highlight: 80,
  subtitle: 300,
  cta_primary: 80,
  cta_secondary: 80,
  features_title: 80,
  plans_title: 80,
  plans_subtitle: 300,
  cta_title: 80,
  cta_body: 300,
}

const isBlank = (v: unknown) => typeof v !== 'string' || v.trim() === ''

/** A field that is absent, `""` or a string within its limit is fine. */
function checkText(v: unknown, max: number, path: string, errors: Errors) {
  if (v === undefined) return
  if (typeof v !== 'string') errors[path] = ['must be a string']
  else if ([...v.trim()].length > max) errors[path] = [`must be at most ${max} characters`]
}

function checkItems(
  v: unknown,
  max: number,
  fields: Record<string, number>,
  path: string,
  errors: Errors,
  extra?: (item: Json, at: string) => void,
) {
  if (v === undefined) return
  if (!Array.isArray(v)) return void (errors[path] = ['must be a list'])
  if (v.length > max) errors[path] = [`must have at most ${max} items`]
  v.forEach((item: unknown, i) => {
    const at = `${path}.${i}`
    if (!isObject(item)) return void (errors[at] = ['must be an object'])
    for (const [field, limit] of Object.entries(fields))
      checkText(item[field], limit, `${at}.${field}`, errors)
    extra?.(item, at)
  })
}

/** Problems of an appearance value, keyed by dotted path; `{}` when it is fine or the key is not ours. */
export function validateAppearance(key: string, v: unknown): Errors {
  const errors: Errors = {}
  if (key === 'logo' || key === 'logo_dark' || key === 'favicon') {
    if (typeof v !== 'string') errors[key] = ['must be a string']
    else if (v.startsWith('/brand/') && !assets.has(v)) errors[key] = ['this uploaded image does not exist']
    else if (v !== '' && !v.startsWith('/brand/') && !/^https?:\/\/[^\s/]+/i.test(v))
      errors[key] = ['must be an http(s) URL or an uploaded image']
  } else if (key === 'landing_sections') {
    if (!Array.isArray(v) || v.some((s) => !SECTIONS.includes(String(s))))
      errors[key] = [`must be a list of: ${SECTIONS.join(', ')}`]
  } else if (key === 'footer_text') {
    if (typeof v === 'string' && /[\r\n]/.test(v)) errors[key] = ['must be one line']
    else checkText(v, 300, key, errors)
  } else if (key === 'footer_links') {
    checkItems(v, 8, { label: 40 }, key, errors, (item, at) => {
      if (isBlank(item.label)) errors[`${at}.label`] = ['required']
      if (!/^(https?:\/\/[^\s/]+|mailto:[^\s@]+@[^\s@]+)/i.test(String(item.url)))
        errors[`${at}.url`] = ['must be an http(s) or mailto: link']
    })
  } else if (key === 'landing_content') {
    if (!isObject(v)) return { [key]: ['must be an object'] }
    for (const [locale, content] of Object.entries(v)) {
      const at = `${key}.${locale}`
      if (locale !== 'zh-CN' && locale !== 'en') errors[at] = ['unknown locale']
      else if (!isObject(content)) errors[at] = ['must be an object']
      else {
        for (const field of Object.keys(content))
          if (!(field in TEXT) && field !== 'features' && field !== 'faq')
            errors[`${at}.${field}`] = ['unknown field']
        for (const [field, max] of Object.entries(TEXT))
          checkText(content[field], max, `${at}.${field}`, errors)
        checkItems(content.features, 6, { title: 80, body: 300 }, `${at}.features`, errors, (item, where) => {
          if (item.icon && !ICONS.some((icon) => icon === item.icon))
            errors[`${where}.icon`] = ['unknown icon']
          if (isBlank(item.title)) errors[`${where}.title`] = ['required']
        })
        checkItems(content.faq, 12, { q: 120, a: 1000 }, `${at}.faq`, errors, (item, where) => {
          for (const part of ['q', 'a']) if (isBlank(item[part])) errors[`${where}.${part}`] = ['required']
        })
      }
    }
  }
  return errors
}

// ---------------------------------------------------------------- guest config

/** The brand part of `GET /guest/config` for the current settings. Without a logo its two companions do not count. */
export const guestBrand = (s: Json): Json => ({
  app_name: s.app_name,
  logo: s.logo,
  logo_dark: s.logo ? s.logo_dark : '',
  logo_display: s.logo ? s.logo_display : 'icon_text',
  favicon: s.favicon,
  accent: s.brand_accent,
  landing: {
    hero_effect: s.landing_hero_effect,
    sections: s.landing_sections,
    content: { 'zh-CN': {}, en: {}, ...(s.landing_content as Json) },
  },
  footer: { text: s.footer_text, links: s.footer_links, powered_by: s.show_powered_by },
})
