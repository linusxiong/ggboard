import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent, { type UserEvent } from '@testing-library/user-event'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { type Dict, loadNamespaces } from '@/i18n'
import type { AdminSettingsResponse, SettingGroupMeta } from '@/lib/api/types'
import { useSiteStore } from '@/stores/site'
import { useUiStore } from '@/stores/ui'
import { SettingsPage } from '../SettingsPage'
import { readBuiltIn } from './builtIn'
import {
  imageTypeOf,
  LANDING_SECTIONS,
  MAX_FEATURES,
  orderSections,
  TEXT_LIMITS,
  validateAppearance,
  withField,
  withoutBlankRows,
} from './model'

const ACCENTS = ['blue', 'indigo', 'purple', 'pink', 'red', 'orange', 'green', 'teal', 'graphite']
const group: SettingGroupMeta = {
  name: 'appearance',
  keys: [
    { key: 'logo', type: 'string', default: '' },
    { key: 'logo_dark', type: 'string', default: '' },
    { key: 'logo_display', type: 'string', default: 'icon_text', options: ['icon_text', 'image'] },
    { key: 'favicon', type: 'string', default: '' },
    { key: 'brand_accent', type: 'string', default: 'blue', options: ACCENTS },
    {
      key: 'landing_hero_effect',
      type: 'string',
      default: 'network',
      options: ['network', 'particles', 'aurora', 'none'],
    },
    {
      key: 'landing_sections',
      type: 'strings',
      default: [...LANDING_SECTIONS],
      options: [...LANDING_SECTIONS],
    },
    { key: 'landing_content', type: 'json', default: {} },
    { key: 'footer_text', type: 'string', default: '' },
    { key: 'footer_links', type: 'json', default: [] },
    { key: 'show_powered_by', type: 'bool', default: true },
    // Newer than this page: must show up anyway.
    { key: 'landing_future', type: 'string', default: '' },
  ],
}
const URL_PATH = `/brand/${'0123456789abcdef'.repeat(2)}.svg`

function json(data: unknown, status = 200) {
  return new Response(JSON.stringify(status < 300 ? { data } : data), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

/** What the fake server holds and what it answers next. */
let stored: Record<string, unknown>
let putAnswer: () => Response | Promise<Response>
let uploadAnswer: () => Response
let puts: Array<Record<string, unknown>>
let uploads: Array<{ type: string | null; body: unknown }>

beforeAll(async () => {
  // jsdom has no Web Animations; the tab list asks for them.
  if (!('getAnimations' in Element.prototype))
    Object.defineProperty(Element.prototype, 'getAnimations', { value: () => [], configurable: true })
  useUiStore.setState({ locale: 'en' })
  await loadNamespaces(['admin-settings', 'common', 'core'], 'en')
})
beforeEach(() => {
  stored = Object.fromEntries(group.keys.map((d) => [d.key, d.default]))
  puts = []
  uploads = []
  putAnswer = () => json(true)
  uploadAnswer = () => json({ url: URL_PATH, content_type: 'image/svg+xml', size: 11, width: 0, height: 0 })
  vi.stubGlobal(
    'fetch',
    vi.fn<typeof fetch>((input, init) => {
      const url = input instanceof Request ? input.url : input.toString()
      const method = init?.method ?? 'GET'
      if (url.includes('/admin/site/assets')) {
        uploads.push({ type: new Headers(init?.headers).get('Content-Type'), body: init?.body })
        return Promise.resolve(uploadAnswer())
      }
      if (url.includes('/admin/settings') && method === 'PUT') {
        const patch = JSON.parse(init?.body as string) as Record<string, unknown>
        puts.push(patch)
        return Promise.resolve(putAnswer()).then((answer) => {
          if (answer.ok) stored = { ...stored, ...patch }
          return answer
        })
      }
      if (url.includes('/admin/settings')) {
        const response: AdminSettingsResponse = {
          site: { app_name: 'Acme' },
          appearance: stored,
          groups: [{ name: 'site', keys: [{ key: 'app_name', type: 'string', default: '' }] }, group],
        }
        return Promise.resolve(json(response))
      }
      if (url.includes('/guest/config'))
        return Promise.resolve(json({ app_name: 'Acme', logo: stored.logo, accent: stored.brand_accent }))
      if (url.includes('/admin/plans')) return Promise.resolve(json([]))
      return Promise.resolve(json({ code: 'not_found', message: 'nope' }, 404))
    }),
  )
})
afterEach(() => {
  vi.unstubAllGlobals()
  delete document.documentElement.dataset.accent
})

async function openPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <SettingsPage
        group="appearance"
        onGroupChange={() => undefined}
        faqLink={<a href="/admin/faq">FAQ</a>}
      />
    </QueryClientProvider>,
  )
  const form = within(await screen.findByRole('form', { name: 'Appearance' }))
  return { form, user: userEvent.setup({ applyAccept: false }) }
}
type Form = Awaited<ReturnType<typeof openPage>>['form']

/** Pasted instead of typed: every key renders the whole form, which is slow in jsdom. */
async function fill(user: UserEvent, field: HTMLElement, text: string) {
  await user.click(field)
  await user.paste(text)
}
const save = (form: Form) => form.getByRole('button', { name: 'Save' })
const fileInputOf = (form: Form, name: string) =>
  form.getByRole('group', { name }).querySelector<HTMLInputElement>('input[type="file"]')!
const urlOf = (form: Form, name: string) =>
  within(form.getByRole('group', { name })).getByRole('textbox', { name: 'Image URL' })
const sectionNames = (form: Form) =>
  within(form.getByRole('list', { name: 'Home page sections' }))
    .getAllByRole('switch')
    .map((s) => s.closest('li')!.textContent.trim())
/** Everything inside a folded `<details>` is in the document; opening it is what a visitor does first. */
const unfold = (form: Form, title: string) => {
  const details = form
    .getAllByText(title)
    .map((el) => el.closest('details'))
    .find((el) => el !== null)!
  details.open = true
  return within(details)
}

describe('image settings', () => {
  it('uploads a chosen file, fills in its path and saves it with the form', async () => {
    const { form, user } = await openPage()
    expect(form.queryByRole('group', { name: 'Logo for dark appearance' })).toBeNull()
    const file = new File(['<svg></svg>'], 'logo.svg', { type: 'image/svg+xml' })
    await user.upload(fileInputOf(form, 'Logo'), file)

    await waitFor(() => expect(urlOf(form, 'Logo')).toHaveValue(URL_PATH))
    expect(uploads).toEqual([{ type: 'image/svg+xml', body: file }])
    expect(form.getByText('Uploaded. Save the settings to use it')).toBeInTheDocument()
    // Nothing is saved by the upload itself. The settings that depend on a logo are there now.
    expect(puts).toEqual([])
    expect(form.getByRole('group', { name: 'Logo for dark appearance' })).toBeInTheDocument()
    expect(form.getByRole('radiogroup', { name: 'Logo style' })).toBeInTheDocument()

    await user.click(save(form))
    await waitFor(() => expect(puts).toEqual([{ logo: URL_PATH }]))
    await waitFor(() => expect(form.queryByText(/^Uploaded\./)).toBeNull())
    // The window that saved it shows it without a reload.
    await waitFor(() => expect(useSiteStore.getState().logo).toBe(URL_PATH))
  })

  it('keeps what is edited or uploaded while a save is running', async () => {
    const { form, user } = await openPage()
    let finish = () => {}
    putAnswer = () =>
      new Promise((resolve) => {
        finish = () => resolve(json(true))
      })
    const footer = form.getByRole('textbox', { name: 'Footer text' })
    await user.type(footer, 'Acme')
    await user.click(save(form))
    await waitFor(() => expect(puts).toEqual([{ footer_text: 'Acme' }]))
    await user.type(footer, ' Ltd')
    await user.upload(
      fileInputOf(form, 'Logo'),
      new File(['<svg></svg>'], 'a.svg', { type: 'image/svg+xml' }),
    )
    await waitFor(() => expect(urlOf(form, 'Logo')).toHaveValue(URL_PATH))
    finish()

    await waitFor(() => expect(stored.footer_text).toBe('Acme'))
    await waitFor(() => expect(save(form)).toBeEnabled())
    expect(footer).toHaveValue('Acme Ltd')
    expect(urlOf(form, 'Logo')).toHaveValue(URL_PATH)
    putAnswer = () => json(true)
    await user.click(save(form))
    await waitFor(() => expect(puts[1]).toEqual({ footer_text: 'Acme Ltd', logo: URL_PATH }))
  })

  it('takes a dropped file', async () => {
    const { form } = await openPage()
    const zone = form.getByRole('group', { name: 'Site icon' }).querySelector('.gg-dropzone')!
    const file = new File([new Uint8Array([0, 0, 1, 0])], 'favicon.ico', { type: '' })
    fireEvent.dragOver(zone, { dataTransfer: { types: ['Files'], files: [] } })
    expect(zone).toHaveAttribute('data-over')
    fireEvent.drop(zone, { dataTransfer: { types: ['Files'], files: [file] } })
    await waitFor(() => expect(urlOf(form, 'Site icon')).toHaveValue(URL_PATH))
    // No type from the system: the extension says it.
    expect(uploads[0]?.type).toBe('image/x-icon')
    expect(zone).not.toHaveAttribute('data-over')
  })

  it.each([
    ['another type', new File(['hello'], 'notes.txt', { type: 'text/plain' }), /^Only PNG, JPEG/],
    [
      'more than 512 KiB',
      new File([new Uint8Array(512 * 1024 + 1)], 'big.png', { type: 'image/png' }),
      /too large .* the limit is 512/,
    ],
  ])('refuses %s without sending it', async (_, file, message) => {
    const { form, user } = await openPage()
    await user.upload(fileInputOf(form, 'Logo'), file)
    const logo = within(form.getByRole('group', { name: 'Logo' }))
    expect(await logo.findByRole('alert')).toHaveTextContent(message)
    expect(uploads).toEqual([])
    expect(urlOf(form, 'Logo')).toHaveValue('')
  })

  it("shows the server's reason and keeps the old image", async () => {
    stored.logo = 'https://cdn.example.com/old.png'
    uploadAnswer = () =>
      json(
        { code: 'validation_failed', message: 'invalid', errors: { file: ['the bytes are not an image'] } },
        400,
      )
    const { form, user } = await openPage()
    await user.upload(fileInputOf(form, 'Logo'), new File(['x'], 'logo.png', { type: 'image/png' }))
    const logo = within(form.getByRole('group', { name: 'Logo' }))
    expect(await logo.findByRole('alert')).toHaveTextContent('the bytes are not an image')
    expect(urlOf(form, 'Logo')).toHaveValue('https://cdn.example.com/old.png')
    expect(logo.getByRole('button', { name: /^Replace image/ })).toBeEnabled()
  })

  it('removes the image and keeps the focus in the field', async () => {
    stored.logo = 'https://cdn.example.com/old.png'
    const { form, user } = await openPage()
    const logo = within(form.getByRole('group', { name: 'Logo' }))
    await user.click(logo.getByRole('button', { name: /^Remove/ }))
    expect(logo.getByRole('button', { name: /^Choose image/ })).toHaveFocus()
    expect(logo.getByRole('status')).toHaveTextContent('Not set: the built-in icon is used')
    await user.click(save(form))
    await waitFor(() => expect(puts).toEqual([{ logo: '' }]))
  })

  it('checks a pasted address before saving', async () => {
    const { form, user } = await openPage()
    await fill(user, urlOf(form, 'Logo'), 'logo.png')
    await user.click(save(form))
    await waitFor(() => expect(urlOf(form, 'Logo')).toHaveAttribute('aria-invalid', 'true'))
    expect(form.getByText(/^Enter an image address/)).toBeInTheDocument()
    expect(puts).toEqual([])
  })
})

describe('pickers', () => {
  it('names every accent and saves the chosen one, which this window then uses', async () => {
    const { form, user } = await openPage()
    const accents = within(form.getByRole('radiogroup', { name: 'Accent colour' }))
    expect(accents.getAllByRole('radio')).toHaveLength(ACCENTS.length)
    expect(accents.getByRole('radio', { name: 'Blue' })).toBeChecked()
    await user.click(accents.getByRole('radio', { name: 'Purple' }))
    for (const frame of form.getAllByRole('img', { name: /preview of the Acme home page/ }))
      expect(frame).toHaveAttribute('data-accent', 'purple')
    expect(document.documentElement).not.toHaveAttribute('data-accent')
    await user.click(save(form))
    await waitFor(() => expect(puts).toEqual([{ brand_accent: 'purple' }]))
    await waitFor(() => expect(document.documentElement).toHaveAttribute('data-accent', 'purple'))
  })
})

describe('home page sections', () => {
  it('moves a section with the keyboard, keeps the focus on its button and saves the order', async () => {
    const { form, user } = await openPage()
    form.getByRole('button', { name: 'Move “Plans” up' }).focus()
    await user.keyboard('{Enter}')
    expect(sectionNames(form).slice(0, 3)).toEqual(['Features', 'Plans', 'Routing demo'])
    expect(form.getByRole('button', { name: 'Move “Plans” up' })).toHaveFocus()
    // At the top there is no further up: the focus goes to the other button of the row.
    await user.keyboard('{Enter}')
    expect(form.getByRole('button', { name: 'Move “Plans” up' })).toBeDisabled()
    expect(form.getByRole('button', { name: 'Move “Plans” down' })).toHaveFocus()

    await user.click(save(form))
    await waitFor(() =>
      expect(puts).toEqual([
        { landing_sections: ['plans', 'features', 'routing', 'steps', 'clients', 'faq', 'cta'] },
      ]),
    )
  })

  it('lets the two rows change places after a press, and puts them there at once after a key', async () => {
    const { form, user } = await openPage()
    const list = form.getByRole('list', { name: 'Home page sections' })
    // jsdom has neither layout nor Web Animations: 40 px rows, 8 px apart.
    const box = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: HTMLElement,
    ) {
      const i = [...list.children].indexOf(this)
      return new DOMRect(0, i < 0 ? 0 : i * 48, 300, 40)
    })
    const from: unknown[] = []
    HTMLElement.prototype.animate = function animate(this: HTMLElement, frames) {
      if (this.parentElement === list) from.push((frames as Keyframe[])[0]!.transform)
      return {} as Animation
    }
    try {
      form.getByRole('button', { name: 'Move “Plans” up' }).focus()
      await user.keyboard('{Enter}')
      expect(from).toEqual([])
      await user.click(form.getByRole('button', { name: 'Move “Plans” down' }))
      expect(from).toEqual(['translateY(-48px)', 'translateY(48px)'])
    } finally {
      box.mockRestore()
      Reflect.deleteProperty(HTMLElement.prototype, 'animate')
    }
  })

  it('hides a section in place', async () => {
    const { form, user } = await openPage()
    await user.click(form.getByRole('switch', { name: 'Routing demo' }))
    expect(sectionNames(form)[1]).toBe('Routing demo')
    // Moving past the hidden row changes its place on the page only.
    await user.click(form.getByRole('button', { name: 'Move “Features” down' }))
    expect(sectionNames(form).slice(0, 3)).toEqual(['Routing demo', 'Features', 'Plans'])
    await user.click(save(form))
    await waitFor(() =>
      expect(puts).toEqual([{ landing_sections: ['features', 'plans', 'steps', 'clients', 'faq', 'cta'] }]),
    )
  })

  it('drags a row to another place', async () => {
    const { form } = await openPage()
    const list = form.getByRole('list', { name: 'Home page sections' })
    // jsdom has no layout: 40 px rows, 8 px apart.
    const box = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: HTMLElement,
    ) {
      const i = [...list.children].indexOf(this)
      return new DOMRect(0, i < 0 ? 0 : i * 48, 300, 40)
    })
    const grip = list.children[3]!.querySelector('.gg-sortable__grip')!
    fireEvent.pointerDown(grip, { pointerId: 1, isPrimary: true, button: 0, clientY: 160 })
    fireEvent.pointerMove(window, { pointerId: 1, clientY: 160 - 48 * 2 })
    expect(list.children[3]).toHaveStyle({ transform: 'translateY(-96px)' })
    expect(list.children[2]).toHaveStyle({ transform: 'translateY(48px)' })
    expect(sectionNames(form)[3]).toBe('Steps')
    fireEvent.pointerUp(window, { pointerId: 1, clientY: 160 - 48 * 2 })
    expect(sectionNames(form).slice(0, 4)).toEqual(['Features', 'Steps', 'Routing demo', 'Plans'])
    expect(list.querySelector('[style*="translate"]')).toBeNull()

    // Escape puts it back.
    const first = list.children[0]!.querySelector('.gg-sortable__grip')!
    fireEvent.pointerDown(first, { pointerId: 1, isPrimary: true, button: 0, clientY: 20 })
    fireEvent.pointerMove(window, { pointerId: 1, clientY: 200 })
    expect(list.children[0]).toHaveStyle({ transform: 'translateY(180px)' })
    fireEvent.keyDown(window, { key: 'Escape' })
    expect(sectionNames(form)[0]).toBe('Features')
    expect(list.querySelector('[style*="translate"]')).toBeNull()

    // A pointer that is already gone (jsdom knows only pointer 1) starts no drag that nothing would end.
    fireEvent.pointerDown(first, { pointerId: 2, isPrimary: true, button: 0, clientY: 20 })
    fireEvent.pointerMove(window, { pointerId: 2, clientY: 200 })
    expect(list).not.toHaveAttribute('data-sorting')
    expect(list.querySelector('[style*="translate"]')).toBeNull()
    box.mockRestore()
  })
})

describe('home page texts', () => {
  it('writes texts and cards per language and leaves out what is empty', async () => {
    const faq = [{ q: 'Why?', a: 'Because.' }]
    stored.landing_content = { 'zh-CN': { title: '你好' }, en: { subtitle: 'Old subtitle' } }
    const { form, user } = await openPage()
    // The tab of the administrator's own language is open; the built-in text is the placeholder.
    const title = form.getByRole('textbox', { name: 'Headline' })
    expect(title).toHaveValue('')
    await waitFor(() => expect(title).toHaveAttribute('placeholder', 'Stay connected,'))
    await fill(user, title, 'Hello')
    await user.clear(form.getByRole('textbox', { name: 'Subtitle' }))
    expect(form.getAllByRole('img', { name: /^Light preview/ })[0]).toHaveTextContent('Hello')

    expect(form.getByRole('link', { name: 'FAQ' })).toHaveAttribute('href', '/admin/faq')

    const features = unfold(form, 'Features')
    await user.click(features.getByRole('button', { name: 'Add card' }))
    await fill(user, features.getByRole('textbox', { name: 'Card title' }), 'Fast')
    await fill(user, features.getByRole('textbox', { name: 'Card text' }), 'Really.')
    await user.click(features.getByRole('button', { name: /Icon$/ }))
    await user.click(await screen.findByRole('option', { name: 'Gauge' }))
    await user.click(features.getByRole('button', { name: 'Add card' })) // left empty
    // The questions have a page of their own. What was saved there after this page was opened stays.
    stored.landing_content = { 'zh-CN': { title: '你好' }, en: { subtitle: 'Old subtitle', faq } }

    await user.click(form.getByRole('tab', { name: '简体中文' }))
    expect(form.getByRole('textbox', { name: 'Headline' })).toHaveValue('你好')

    await user.click(save(form))
    const content = {
      'zh-CN': { title: '你好' },
      en: {
        title: 'Hello',
        features: [{ icon: 'gauge', title: 'Fast', body: 'Really.' }],
        faq,
      },
    }
    await waitFor(() => expect(puts).toEqual([{ landing_content: content }]))
    // Saved and read back: nothing is left to save, the card is there.
    await waitFor(() => expect(save(form)).toBeDisabled())
    await user.click(form.getByRole('tab', { name: 'English' }))
    expect(unfold(form, 'Features').getByRole('textbox', { name: 'Card title' })).toHaveValue('Fast')
  })

  it.each(['zh-CN', 'en'] as const)('finds every built-in text of the landing page in %s', async (locale) => {
    const dict = (await (locale === 'en'
      ? import('@/i18n/en/landing.json')
      : import('@/i18n/zh-CN/landing.json'))) as unknown as { default: Dict }
    const usual = readBuiltIn(dict.default)
    expect(Object.keys(usual.texts).sort()).toEqual(Object.keys(TEXT_LIMITS).sort())
    const tooLong = Object.entries(TEXT_LIMITS).filter(([field, max]) => {
      return usual.texts[field as keyof typeof TEXT_LIMITS]!.length > max
    })
    expect(tooLong).toEqual([])
    expect(usual.features).toHaveLength(MAX_FEATURES)
    expect(usual.faq).toHaveLength(5)
    // What the site does not offer is not in the list either, like on the page.
    const other = readBuiltIn(dict.default, { allow_user_rule_profile: false, passkey_enabled: true })
    expect(other.features).toHaveLength(MAX_FEATURES)
    expect(other.features.filter((f, i) => f.body !== usual.features[i]!.body)).toHaveLength(2)
    expect(other.faq).toHaveLength(4)
    // A list to start from is one that can be saved.
    for (const { features, faq } of [usual, other])
      expect(
        validateAppearance(
          'landing_content',
          { [locale]: { features, faq } },
          { required: 'required', link: '', image: '' },
        ),
      ).toEqual({})
  })

  it('starts from the built-in cards, removes and reorders them', async () => {
    const { form, user } = await openPage()
    const features = unfold(form, 'Features')
    await user.click(await features.findByRole('button', { name: 'Start from the built-in content' }))
    const titles = () =>
      features.getAllByRole('textbox', { name: 'Card title' }).map((el) => (el as HTMLInputElement).value)
    const before = titles()
    expect(before.length).toBeGreaterThan(1)
    await user.click(features.getByRole('button', { name: 'Move “Card 1” down' }))
    expect(titles().slice(0, 2)).toEqual([before[1], before[0]])
    await user.click(features.getByRole('button', { name: 'Delete “Card 1”' }))
    expect(titles()).toEqual([before[0], ...before.slice(2)])
    expect(features.getByRole('button', { name: 'Delete “Card 1”' })).toHaveFocus()
  })

  it('shows server problems at their inputs, in the right language and unfolded', async () => {
    stored.landing_content = {
      'zh-CN': { features: [{ icon: 'bolt', title: '快', body: '' }] },
    }
    putAnswer = () =>
      json(
        {
          code: 'validation_failed',
          message: 'invalid',
          errors: {
            'landing_content.zh-CN.features.0.title': ['too long'],
            'landing_content.zh-CN.cta_title': ['no thanks'],
            'landing_content.fr': ['unknown locale'],
            'footer_links.0.url': ['bad address'],
          },
        },
        400,
      )
    const { form, user } = await openPage()
    await fill(user, form.getByRole('textbox', { name: 'Footer text' }), 'Acme')
    expect(form.getByRole('tab', { name: 'English' })).toHaveAttribute('aria-selected', 'true')
    await user.click(form.getByRole('button', { name: 'Add link' }))
    await user.paste('Help')
    await fill(user, form.getByRole('textbox', { name: 'Address' }), 'https://help.example.com')
    await user.click(save(form))

    const card = await form.findByRole('textbox', { name: 'Card title' })
    expect(form.getByRole('tab', { name: '简体中文 (has errors)' })).toHaveAttribute('aria-selected', 'true')
    expect(card).toHaveAccessibleDescription('too long')
    expect(card.closest('details')).toHaveAttribute('open')
    await waitFor(() => expect(card).toHaveFocus())
    expect(form.getByRole('textbox', { name: 'Address' })).toHaveAccessibleDescription('bad address')
    expect(form.getByText('fr: unknown locale')).toBeInTheDocument()

    // Editing one input clears its own message only.
    await fill(user, card, '！')
    expect(form.queryByText('too long')).toBeNull()
    expect(form.getByText('no thanks')).toBeInTheDocument()
    expect(form.getByText('bad address')).toBeInTheDocument()

    // A folded part of the page that is already there opens as well.
    putAnswer = () =>
      json(
        {
          code: 'validation_failed',
          message: 'invalid',
          errors: { 'landing_content.zh-CN.plans_subtitle': ['no line breaks'] },
        },
        400,
      )
    const plans = form.getByRole('textbox', { name: 'Section subtitle', hidden: true })
    expect(plans.closest('details')).not.toHaveAttribute('open')
    await user.click(save(form))
    await waitFor(() => expect(plans).toHaveFocus())
    expect(plans.closest('details')).toHaveAttribute('open')
    // What was wrong the time before is judged anew.
    expect(form.queryByText('no thanks')).toBeNull()
  })
})

describe('footer', () => {
  it('asks for a name and a usable address before saving, and drops empty rows', async () => {
    const { form, user } = await openPage()
    await user.click(form.getByRole('button', { name: 'Add link' })) // stays empty
    await user.click(form.getByRole('button', { name: 'Add link' }))
    await fill(user, form.getAllByRole('textbox', { name: 'Address' })[1]!, 'javascript:alert(1)')
    await user.click(save(form))
    // The empty row is gone, so the problem is at the only row left.
    const address = await form.findByRole('textbox', { name: 'Address' })
    expect(address).toHaveAccessibleDescription(/^Enter an address that starts with/)
    const name = form.getByRole('textbox', { name: 'Name' })
    expect(name).toHaveAccessibleDescription('Required')
    await waitFor(() => expect(name).toHaveFocus())
    expect(puts).toEqual([])

    await fill(user, name, 'Contact')
    await user.clear(address)
    await fill(user, address, 'mailto:hi@example.com')
    await user.keyboard('{Enter}')
    await waitFor(() =>
      expect(puts).toEqual([{ footer_links: [{ label: 'Contact', url: 'mailto:hi@example.com' }] }]),
    )
  })
})

describe('the page', () => {
  it('still shows a setting it does not know', async () => {
    const { form } = await openPage()
    expect(form.getByRole('textbox', { name: 'landing_future' })).toBeInTheDocument()
  })

  it('links to the site from the preview', async () => {
    const { form } = await openPage()
    const link = form.getByRole('link', { name: 'Open the site' })
    expect(link).toHaveAttribute('href', '/')
    expect(link).toHaveAttribute('target', '_blank')
  })
})

describe('appearance model', () => {
  it('orders shown sections first and keeps the place of hidden ones', () => {
    expect(orderSections(['faq', 'plans'])).toEqual([
      'faq',
      'plans',
      'features',
      'routing',
      'steps',
      'clients',
      'cta',
    ])
    const order = orderSections([...LANDING_SECTIONS])
    expect(
      orderSections(
        LANDING_SECTIONS.filter((s) => s !== 'plans'),
        order,
      ),
    ).toEqual(order)
    // Unknown and repeated names (an older or newer panel wrote them) are left out.
    expect(orderSections(['cta', 'cta', 'nope' as 'cta'])).toHaveLength(LANDING_SECTIONS.length)
  })

  it('drops empty fields, languages and rows', () => {
    expect(withField({ en: { title: 'a' } }, 'en', 'title', '')).toEqual({})
    expect(withField({ en: { title: 'a' } }, 'zh-CN', 'faq', [{ q: '1', a: '2' }])).toEqual({
      en: { title: 'a' },
      'zh-CN': { faq: [{ q: '1', a: '2' }] },
    })
    expect(
      withoutBlankRows('landing_content', { en: { features: [{ icon: 'bolt', title: ' ', body: '' }] } }),
    ).toEqual({})
    expect(
      withoutBlankRows('footer_links', [
        { label: ' ', url: '' },
        { label: 'a', url: '' },
      ]),
    ).toEqual([{ label: 'a', url: '' }])
    expect(withoutBlankRows('custom_json', { a: '' })).toEqual({ a: '' })
  })

  it('checks links and images like the server', () => {
    const msg = { required: 'required', link: 'link', image: 'image' }
    const linkProblem = (url: string) => validateAppearance('footer_links', [{ label: 'a', url }], msg)
    for (const url of ['https://example.com/a?b', 'http://example.com', 'mailto:hi@example.com'])
      expect(linkProblem(url)).toEqual({})
    for (const url of ['', 'example.com', 'https://', 'ftp://example.com', 'https://a b', 'mailto:hi'])
      expect(linkProblem(url)).toEqual({ 'footer_links.0.url': 'link' })
    expect(validateAppearance('logo', '', msg)).toEqual({})
    expect(validateAppearance('logo', 'logo.png', msg)).toEqual({ logo: 'image' })
  })

  it('knows an image by its type, or by its extension when the system gives none', () => {
    const typeOf = (name: string, type: string) => imageTypeOf(new File(['x'], name, { type }))
    expect(typeOf('a.png', 'image/png')).toBe('image/png')
    expect(typeOf('a.ico', 'image/vnd.microsoft.icon')).toBe('image/x-icon')
    expect(typeOf('A.ICO', '')).toBe('image/x-icon')
    expect(typeOf('a.gif', 'image/gif')).toBeNull()
    expect(typeOf('a.txt', '')).toBeNull()
  })
})

describe('preview colours', () => {
  it('repeats the tokens of theme.css and the default accent', () => {
    const read = (file: string) =>
      readFileSync(path.join(import.meta.dirname, file), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')
    const block = (css: string, selector: string) => {
      const start = css.indexOf(`${selector} {`)
      if (start < 0) throw new Error(`no rule for ${selector}`)
      const body = css.slice(css.indexOf('{', start) + 1, css.indexOf('}', start))
      return Object.fromEntries(
        [...body.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map((m) => [m[1]!, m[2]!.trim()]),
      )
    }
    const own = read('appearance.css')
    const theme = read('../../../../styles/theme.css')
    const site = { light: block(theme, '\n:root'), dark: block(theme, "\n:root[data-theme='dark']") }
    for (const scheme of ['light', 'dark'] as const) {
      const tokens = block(own, `.gg-scheme[data-scheme='${scheme}']`)
      expect(Object.keys(tokens).length).toBeGreaterThan(5)
      for (const [name, value] of Object.entries(tokens))
        expect([scheme, name, value]).toEqual([scheme, name, site[scheme][name]])
    }
    const blue = block(own, "[data-accent='blue']")
    expect(blue).toEqual({
      '--brand': site.light['--tint'],
      '--brand-text': site.light['--label-blue'],
      '--brand-soft': site.light['--label-blue-soft'],
      '--brand-dark': site.dark['--tint'],
      '--brand-text-dark': site.dark['--label-blue'],
      '--brand-soft-dark': site.dark['--label-blue-soft'],
    })
  })
})
