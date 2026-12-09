/** Copies text; falls back to `execCommand` for insecure contexts / old WebViews. */
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return legacyCopy(text)
  }
}

/**
 * Selecting the hidden field moves focus to it, so focus goes back to where it was (a keyboard user would otherwise
 * land on <body>). Pinned to the top so selecting it never scrolls the page.
 */
function legacyCopy(text: string): boolean {
  const previousFocus = document.activeElement
  const el = document.createElement('textarea')
  el.value = text
  el.setAttribute('readonly', '')
  el.style.cssText = 'position:fixed;inset-block-start:0;opacity:0'
  document.body.append(el)
  el.select()
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    el.remove()
    if (previousFocus instanceof HTMLElement) previousFocus.focus({ preventScroll: true })
  }
}
