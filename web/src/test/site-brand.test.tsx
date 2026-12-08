import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { Logo } from '@/components/Logo'
import { PageShell } from '@/components/PageShell'
import { queryClient } from '@/lib/queryClient'
import { BUILD_BRAND, brandFromDocument, useSiteStore } from '@/stores/site'
import { GUEST_CONFIG, mockApi, renderAt, resetStores, signIn, TEST_USER } from './fe1-helpers'

const LOGO = 'https://cdn.example.com/acme.svg'

function setMeta(name: string, content: string) {
  const meta = document.createElement('meta')
  meta.name = name
  meta.content = content
  document.head.append(meta)
}

describe('site brand (app_name, logo)', () => {
  beforeEach(() => resetStores())
  afterEach(() => {
    queryClient.clear()
    vi.unstubAllGlobals()
    for (const meta of document.head.querySelectorAll('meta[name="application-name"], meta[name="gg-logo"]'))
      meta.remove()
  })

  it('starts from the brand the server wrote into the document', () => {
    expect(brandFromDocument()).toEqual({ name: BUILD_BRAND, logo: '' })
    setMeta('application-name', ' Acme Cloud ')
    setMeta('gg-logo', LOGO)
    expect(brandFromDocument()).toEqual({ name: 'Acme Cloud', logo: LOGO })
    document.head.querySelector('meta[name="gg-logo"]')!.setAttribute('content', 'javascript:alert(1)')
    expect(brandFromDocument().logo).toBe('')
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
    useSiteStore.setState({ name: 'Acme Cloud', logo: '' })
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
    useSiteStore.setState({ name: 'Acme Cloud', logo: '' })
    render(<PageShell title="订单" />)
    await waitFor(() => expect(document.title).toBe('订单 · Acme Cloud'))
  })

  it('shows the logo setting and falls back to the built-in mark when it fails to load', () => {
    useSiteStore.setState({ name: 'Acme Cloud', logo: LOGO })
    const { container } = render(<Logo withText />)
    const img = container.querySelector('img')!
    expect(img).toHaveAttribute('src', LOGO)
    expect(container.querySelector('svg[data-brand-mark]')).toBeNull()
    expect(screen.getByText('Acme Cloud')).toBeInTheDocument()

    fireEvent.error(img)
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('svg[data-brand-mark]')).not.toBeNull()
  })
})
