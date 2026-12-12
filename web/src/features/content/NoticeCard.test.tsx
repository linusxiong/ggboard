import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { mockApi, renderApp, resetApp } from '@/test/app'

const RULES = Array.from({ length: 12 }, (_, i) => `${i + 1}. 请遵守使用规范，合理使用节点资源。`)
const LONG = `${RULES.join('\n')}\n\n详情见 [使用规范](https://example.com/terms)。`

function notice(id: number, title: string, content: string) {
  return { id, title, content, img_url: '', tags: [], created_at: '2026-12-01T00:00:00Z' }
}

/** jsdom has no layout: give the notice content a height and run the observers by hand. */
function fakeLayout(contentHeight: number) {
  const observers: (() => void)[] = []
  vi.stubGlobal(
    'ResizeObserver',
    class {
      cb: () => void
      constructor(cb: () => void) {
        this.cb = cb
      }
      observe() {
        observers.push(this.cb)
      }
      unobserve() {}
      disconnect() {}
    },
  )
  // The element measured is the one wrapping the rendered Markdown.
  vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function (this: HTMLElement) {
    return this.firstElementChild?.classList.contains('markdown') ? contentHeight : 0
  })
  const rects = !('getClientRects' in Range.prototype)
  if (rects) Object.assign(Range.prototype, { getClientRects: () => [] })
  return {
    resize: () => act(() => observers.forEach((cb) => cb())),
    restore: () => {
      if (rects) Reflect.deleteProperty(Range.prototype, 'getClientRects')
    },
  }
}

async function showMore() {
  return screen.findByRole('button', { name: /展开全文/ }, { timeout: 4000 })
}

describe('notice card', () => {
  afterEach(() => {
    resetApp()
    vi.restoreAllMocks()
  })

  it('collapses a long notice and opens it from the button', async () => {
    mockApi({ 'GET /user/notices': () => [notice(1, '使用规范', LONG)] })
    renderApp('/notices')
    const u = userEvent.setup()

    const button = await showMore()
    const body = document.getElementById(button.getAttribute('aria-controls') ?? '')
    expect(body).toHaveClass('gg-clamp')
    expect(button).toHaveAttribute('aria-expanded', 'false')
    // The height only animates after the reader toggles it.
    expect(body).not.toHaveAttribute('data-animate')

    await u.click(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    expect(body).toHaveAttribute('data-expanded')
    expect(body).toHaveAttribute('data-animate')
    expect(button).toHaveTextContent('收起')
  })

  it('opens when keyboard focus lands on a link the preview cuts off', async () => {
    mockApi({ 'GET /user/notices': () => [notice(1, '使用规范', LONG)] })
    renderApp('/notices')
    const u = userEvent.setup()

    const button = await showMore()
    const link = await screen.findByRole('link', { name: '使用规范' })
    // The browser marks keyboard focus with :focus-visible (jsdom does not); focus from a click, which follows the
    // link, leaves the notice as it is.
    let keyboard = false
    vi.spyOn(link, 'matches').mockImplementation((selector) =>
      selector === ':focus-visible' ? keyboard : Element.prototype.matches.call(link, selector),
    )
    act(() => link.focus())
    expect(button).toHaveAttribute('aria-expanded', 'false')
    act(() => button.focus())
    keyboard = true
    await u.tab({ shift: true })
    expect(document.activeElement).toBe(link)
    expect(button).toHaveAttribute('aria-expanded', 'true')
  })

  it('shows a notice in full when its rendered content fits, whatever its length', async () => {
    // 294 characters: more than the first guess allows, four lines on a wide card.
    const layout = fakeLayout(100)
    mockApi({
      'GET /user/notices': () => [notice(1, '维护通知', '面板将于本周日凌晨进行例行维护。'.repeat(18))],
    })
    renderApp('/notices')

    await showMore()
    await waitFor(() => expect(document.querySelector('.markdown')).not.toBeNull())
    layout.resize()
    expect(screen.queryByRole('button', { name: /展开全文/ })).toBeNull()
    expect(document.querySelector('.gg-clamp')).toBeNull()
    layout.restore()
  })

  it('collapses a short notice whose rendered content is tall', async () => {
    const layout = fakeLayout(600)
    mockApi({ 'GET /user/notices': () => [notice(1, '图片公告', '![](https://example.com/a.png)')] })
    renderApp('/notices')

    await waitFor(() => expect(document.querySelector('.markdown')).not.toBeNull(), { timeout: 4000 })
    expect(screen.queryByRole('button', { name: /展开全文/ })).toBeNull()
    layout.resize()
    expect(await showMore()).toHaveAttribute('aria-expanded', 'false')
    layout.restore()
  })
})
