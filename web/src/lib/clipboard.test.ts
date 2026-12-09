import { afterEach, describe, expect, it, vi } from 'vitest'
import { copyText } from './clipboard'

describe('copyText()', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    Reflect.deleteProperty(document, 'execCommand')
    document.body.replaceChildren()
  })

  it('falls back to execCommand and gives focus back to where it was', async () => {
    // An insecure context (a panel served over plain http) has no async clipboard.
    vi.stubGlobal('navigator', { ...navigator, clipboard: undefined })
    const execCommand = vi.fn(() => true)
    Object.defineProperty(document, 'execCommand', { value: execCommand, configurable: true })
    // Browsers move focus into a textarea when it is selected (jsdom does not): model that.
    const select = vi.spyOn(HTMLTextAreaElement.prototype, 'select').mockImplementation(function (
      this: HTMLTextAreaElement,
    ) {
      this.focus()
    })
    const button = document.createElement('button')
    document.body.append(button)
    button.focus()

    await expect(copyText('secret')).resolves.toBe(true)
    expect(execCommand).toHaveBeenCalledWith('copy')
    expect(button).toHaveFocus()
    expect(select).toHaveBeenCalledOnce()
    expect(document.querySelector('textarea')).toBeNull()
  })
})
