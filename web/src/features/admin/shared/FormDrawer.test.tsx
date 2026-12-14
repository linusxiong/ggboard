import { ListBox, Select } from '@heroui/react'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { loadNamespaces } from '@/i18n'
import { useUiStore } from '@/stores/ui'
import { FormDrawer } from './FormDrawer'

if (!('getAnimations' in Element.prototype))
  Object.defineProperty(Element.prototype, 'getAnimations', { configurable: true, value: () => [] })

// FormDrawer puts the caret in the first field on desktop only. The test setup answers every media query with
// false (phone); jsdom 31.1 and later answer matchMedia themselves, with a 1024 px wide window.
const originalMatchMedia = window.matchMedia
beforeAll(async () => {
  useUiStore.setState({ locale: 'zh-CN' })
  await loadNamespaces(['common'])
})
beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: query === '(min-width: 768px)',
    media: query,
    onchange: null,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  }))
})
afterEach(() => {
  window.matchMedia = originalMatchMedia
})

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

function Sheet() {
  return (
    <FormDrawer isOpen onOpenChange={() => {}} title="Edit" onSubmit={() => {}}>
      <label htmlFor="name">Name</label>
      <input id="name" />
      <Select aria-label="Parent">
        <Select.Trigger>
          <Select.Value />
          <Select.Indicator />
        </Select.Trigger>
        <Select.Popover>
          <ListBox>
            <ListBox.Item id="1" textValue="HK01">
              HK01
            </ListBox.Item>
          </ListBox>
        </Select.Popover>
      </Select>
    </FormDrawer>
  )
}

describe('FormDrawer', () => {
  it('puts the caret in the first field once the sheet has opened', async () => {
    render(<Sheet />)
    await waitFor(() => expect(screen.getByLabelText('Name')).toHaveFocus())
  })

  // A popover opened before the delayed autofocus runs lives in a portal outside the sheet's body: the autofocus
  // must not take the focus from it (that closes it).
  it('leaves a popover opened right away alone', async () => {
    const user = userEvent.setup()
    render(<Sheet />)
    const sheet = await screen.findByRole('dialog')
    await user.click(within(sheet).getByRole('button', { name: /Parent/ }))
    expect(await screen.findByRole('option', { name: 'HK01' })).toBeInTheDocument()
    await sleep(200)
    expect(screen.getByRole('option', { name: 'HK01' })).toBeInTheDocument()
    expect(screen.getByLabelText('Name')).not.toHaveFocus()
  })
})
