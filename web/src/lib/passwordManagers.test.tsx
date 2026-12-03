import { Modal } from '@heroui/react'
import { act, cleanup, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { keepPasswordManagersUsable } from './passwordManagers'

const MARK = 'data-react-aria-top-layer'

function hidden(el: Element) {
  return (el as HTMLElement).inert || el.closest('[aria-hidden="true"]') !== null
}

/** What 1Password / Bitwarden do on focus: append their own element to <body>. */
async function injectExtensionMenu() {
  const menu = document.createElement('com-1password-menu')
  const button = document.createElement('button')
  button.textContent = 'Fill'
  menu.append(button)
  document.body.append(menu)
  await act(async () => {}) // mutation observers run in a microtask
  return { menu, button }
}

function Dialog() {
  const [open, setOpen] = useState(true)
  return open ? (
    <Modal.Backdrop isOpen onOpenChange={setOpen}>
      <Modal.Container>
        <Modal.Dialog aria-label="Remove passkey">
          <form>
            <input type="password" name="password" autoComplete="current-password" aria-label="Password" />
          </form>
        </Modal.Dialog>
      </Modal.Container>
    </Modal.Backdrop>
  ) : (
    <p>closed</p>
  )
}

describe('keepPasswordManagersUsable', () => {
  let stop: () => void
  beforeEach(() => {
    stop = keepPasswordManagersUsable()
  })
  afterEach(() => {
    stop()
    cleanup()
    document.body.replaceChildren()
  })

  it('leaves a password manager menu usable over an open modal', async () => {
    render(<Dialog />)
    const password = await screen.findByLabelText('Password')
    const { menu, button } = await injectExtensionMenu()

    expect(menu).toHaveAttribute(MARK)
    expect(hidden(button)).toBe(false)
    // A press on the menu is not a press outside: the modal stays open.
    act(() => {
      button.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0, pointerId: 1 }))
      button.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0, pointerId: 1 }))
      button.click()
    })
    expect(screen.queryByText('closed')).toBeNull()
    // The modal itself still hides the page behind it, and the app's own nodes are not marked.
    expect(password.closest(`[${MARK}]`)).toBeNull()
    expect(hidden(password)).toBe(false)
  })

  it('does not mark React portals or the app root', async () => {
    const root = document.createElement('div')
    root.id = 'root'
    document.body.append(root)
    render(<Dialog />, { container: root })
    await screen.findByLabelText('Password')
    await act(async () => {})
    expect(document.querySelectorAll(`[${MARK}]`)).toHaveLength(0)
  })

  it('marks extension elements that were there before it started', () => {
    stop()
    const early = document.createElement('protonpass-root')
    document.body.append(early)
    stop = keepPasswordManagersUsable()
    expect(early).toHaveAttribute(MARK)
  })
})
