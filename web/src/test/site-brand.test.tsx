import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Logo } from '@/components/Logo'
import { PageShell } from '@/components/PageShell'
import { queryClient } from '@/lib/queryClient'
import { applySiteBrand, BUILD_BRAND, brandFromDocument, useSiteStore } from '@/stores/site'
import { GUEST_CONFIG, mockApi, renderAt, resetStores, signIn, TEST_USER } from './fe1-helpers'

const LOGO = 'https://cdn.example.com/acme.svg'
const LOGO_DARK = '/brand/0123456789abcdef.png'
const PLAIN = { logo: '', logoDark: '', display: 'icon_text', accent: 'blue', favicon: '' } as const

function setMeta(name: string, content: string) {
  const meta = document.createElement('meta')
  meta.name = name
  meta.content = content
  document.head.append(meta)
}

function addIconLinks() {
  document.head.insertAdjacentHTML(
    'beforeend',
    `<link rel="icon" href="/favicon.svg" type="image/svg+xml" />
     <link rel="apple-touch-icon" href="/apple-touch-icon.png" sizes="180x180" />`,
  )
}
/** The attributes of each element (React sets `src` last, so the serialized order differs from the server's). */
const attributes = (elements: Iterable<Element>) =>
  [...elements].map((el) => Object.fromEntries([...el.attributes].map((a) => [a.name, a.value])))
function tags(html: string) {
  const template = document.createElement('template')
  template.innerHTML = html
  return attributes(template.content.children)
}
const iconLink = (rel: string) => document.head.querySelector(`link[rel="${rel}"]`)!

describe('site brand (app_name, logo, accent, icon)', () => {
  beforeEach(() => resetStores())
  afterEach(() => {
    queryClient.clear()
    vi.unstubAllGlobals()
    for (const el of document.head.querySelectorAll(
      'meta[name="application-name"], meta[name^="gg-logo"], link[rel="icon"], link[rel="apple-touch-icon"]',
    ))
      el.remove()
    delete document.documentElement.dataset.accent
  })

  it('starts from the brand the server wrote into the document', () => {
    addIconLinks()
    expect(brandFromDocument()).toEqual({ ...PLAIN, name: BUILD_BRAND })
    setMeta('application-name', ' Acme Cloud ')
    setMeta('gg-logo', LOGO)
    setMeta('gg-logo-dark', LOGO_DARK)
    setMeta('gg-logo-display', 'image')
    document.documentElement.dataset.accent = 'purple'
    iconLink('icon').setAttribute('href', LOGO_DARK)
    expect(brandFromDocument()).toEqual({
      name: 'Acme Cloud',
      logo: LOGO,
      logoDark: LOGO_DARK,
      display: 'image',
      accent: 'purple',
      favicon: LOGO_DARK,
    })
    document.head.querySelector('meta[name="gg-logo"]')!.setAttribute('content', 'javascript:alert(1)')
    document.documentElement.dataset.accent = 'chartreuse'
    expect(brandFromDocument()).toMatchObject({ logo: '', accent: 'blue' })
  })

  it('names the landing page after app_name', async () => {
    mockApi({ 'GET /guest/config': { ...GUEST_CONFIG, app_name: 'Acme Cloud' }, 'GET /guest/plans': [] })
    renderAt('/')
    expect(await screen.findByRole('link', { name: 'Acme Cloud' }, { timeout: 8000 })).toHaveAttribute(
      'href',
      '/',
    )
    expect(screen.getByText(/^© \d{4} Acme Cloud$/)).toBeInTheDocument()
    await waitFor(() => expect(document.title).toMatch(/^Acme Cloud — /))
    expect(screen.queryByText(BUILD_BRAND)).not.toBeInTheDocument()
  })

  it('names the sign-in page after app_name', async () => {
    useSiteStore.setState({ ...PLAIN, name: 'Acme Cloud' })
    mockApi({ 'GET /guest/config': { ...GUEST_CONFIG, app_name: 'Acme Cloud' } })
    renderAt('/login')
    expect(await screen.findByRole('link', { name: 'Acme Cloud' }, { timeout: 8000 })).toHaveAttribute(
      'href',
      '/',
    )
    await waitFor(() => expect(document.title).toMatch(/ · Acme Cloud$/))
  })

  it('names the app shell and page titles after app_name', async () => {
    signIn()
    mockApi({ 'GET /guest/config': { ...GUEST_CONFIG, app_name: 'Acme Cloud' }, 'GET /user/me': TEST_USER })
    renderAt('/dashboard')
    // Sidebar word mark and the mobile header mark (name for screen readers).
    await waitFor(() => expect(screen.getAllByRole('link', { name: 'Acme Cloud' })).toHaveLength(2), {
      timeout: 8000,
    })
    await waitFor(() => expect(document.title).toBe('仪表盘 · Acme Cloud'))
    expect(screen.queryByText(BUILD_BRAND)).not.toBeInTheDocument()
  })

  it('suffixes page titles with app_name', async () => {
    useSiteStore.setState({ ...PLAIN, name: 'Acme Cloud' })
    render(<PageShell title="订单" />)
    await waitFor(() => expect(document.title).toBe('订单 · Acme Cloud'))
  })

  it('brings the accent and the icons of the document in line with a new config', () => {
    addIconLinks()
    applySiteBrand({ app_name: 'Acme Cloud', logo: LOGO, accent: 'teal' })
    expect(document.documentElement.dataset.accent).toBe('teal')
    // No favicon setting: the logo is the tab icon. The built-in file's type goes with it.
    expect(iconLink('icon')).toHaveAttribute('href', LOGO)
    expect(iconLink('icon')).not.toHaveAttribute('type')
    expect(iconLink('apple-touch-icon')).toHaveAttribute('href', LOGO)

    applySiteBrand({ app_name: 'Acme Cloud', logo: LOGO, favicon: LOGO_DARK, accent: 'teal' })
    expect(iconLink('icon')).toHaveAttribute('href', LOGO_DARK)

    // Everything removed again: blue has no attribute, the built-in icons are back.
    applySiteBrand({ app_name: 'Acme Cloud', logo: '', favicon: '', accent: 'blue' })
    expect(document.documentElement).not.toHaveAttribute('data-accent')
    expect(iconLink('icon')).toHaveAttribute('href', '/favicon.svg')
    expect(iconLink('icon')).toHaveAttribute('type', 'image/svg+xml')
    expect(iconLink('apple-touch-icon')).toHaveAttribute('href', '/apple-touch-icon.png')
    expect(useSiteStore.getState()).toEqual({ ...PLAIN, name: 'Acme Cloud' })
  })

  // The exact tags: internal/static writes the same ones into the prerendered pages.
  it('shows the logo setting and falls back to the built-in mark when it fails to load', () => {
    useSiteStore.setState({ ...PLAIN, name: 'Acme Cloud', logo: LOGO })
    const { container } = render(<Logo withText />)
    const img = container.querySelector('img')!
    expect(attributes([img])).toEqual(
      tags(
        `<img src="${LOGO}" width="28" height="28" alt="" decoding="async" class="size-7 shrink-0 object-contain">`,
      ),
    )
    expect(container.querySelector('svg[data-brand-mark]')).toBeNull()
    expect(screen.getByText('Acme Cloud')).not.toHaveClass('sr-only')

    fireEvent.error(img)
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('svg[data-brand-mark]')).not.toBeNull()
  })

  it('renders the dark logo next to the light one, and drops it when it fails to load', () => {
    useSiteStore.setState({ ...PLAIN, name: 'Acme Cloud', logo: LOGO, logoDark: LOGO_DARK })
    const { container } = render(<Logo withText />)
    expect(attributes(container.querySelectorAll('img'))).toEqual(
      tags(
        `<img src="${LOGO}" width="28" height="28" alt="" decoding="async" class="size-7 shrink-0 object-contain brand-logo-light">
         <img src="${LOGO_DARK}" width="28" height="28" alt="" decoding="async" loading="lazy" class="size-7 shrink-0 object-contain brand-logo-dark">`,
      ),
    )

    fireEvent.error(container.querySelector('.brand-logo-dark')!)
    expect(container.querySelectorAll('img')).toHaveLength(1)
    expect(container.querySelector('img')).not.toHaveClass('brand-logo-light')
  })

  it('lets a word mark stand alone, with the site name for screen readers', () => {
    useSiteStore.setState({ ...PLAIN, name: 'Acme Cloud', logo: LOGO, display: 'image' })
    const { container } = render(<Logo withText />)
    expect(attributes(container.querySelectorAll('img'))).toEqual(
      tags(
        `<img src="${LOGO}" height="28" alt="" decoding="async" class="h-7 w-auto max-w-40 shrink-0 object-contain">`,
      ),
    )
    expect(screen.getByText('Acme Cloud')).toHaveClass('sr-only')

    // The built-in mark is no word mark: the name is back.
    fireEvent.error(container.querySelector('img')!)
    expect(screen.getByText('Acme Cloud')).not.toHaveClass('sr-only')
  })
})
