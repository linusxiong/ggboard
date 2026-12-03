/**
 * Keeps password-manager extensions usable while a modal is open.
 *
 * 1Password, Bitwarden, Proton Pass, Dashlane and others put their autofill button and menu in elements they
 * append to `<body>` (or `<html>`) when a field gets focus. While a HeroUI modal is open, React Aria
 * (`useModalOverlay`) makes everything outside it `inert`, including elements appended later; it treats a press
 * on them as a press outside, which closes a dismissable modal, and its focus scope pulls focus back into the
 * dialog. The extension's menu then shows but cannot be used, so passwords asked for in a dialog (add or remove a
 * passkey, turn 2FA off, set a user's password) cannot be filled. Browser-built-in managers draw outside the page
 * and are not affected.
 *
 * React Aria exempts elements marked `data-react-aria-top-layer` from all three (it is how toasts stay usable), so
 * this marks every element that something other than React adds at the top of the document. Mutation observers
 * are notified in the order they were created: this one, created at startup, marks a node before a modal's
 * observer looks at it. The app's own overlays are React portals and stay unmarked, so modals still hide the page
 * behind them and close on a press on their backdrop.
 */
const MARK = 'data-react-aria-top-layer'

/** React DOM keeps the fiber of every element it creates (and of a root container) in an own property. */
function ownedByReact(el: Element) {
  return Object.keys(el).some((key) => key.startsWith('__reactFiber$') || key.startsWith('__reactContainer$'))
}

function mark(node: Node, doc: Document) {
  if (!(node instanceof Element)) return
  if (node === doc.head || node === doc.body || node.id === 'root' || node.hasAttribute(MARK)) return
  if (ownedByReact(node)) return
  node.setAttribute(MARK, '')
}

/** Starts marking; returns the function that stops it (tests). Call it once, before the first render. */
export function keepPasswordManagersUsable(doc: Document = document): () => void {
  const roots = [doc.documentElement, doc.body].filter((r): r is HTMLElement => r != null)
  for (const root of roots) for (const child of Array.from(root.children)) mark(child, doc)
  const observer = new MutationObserver((changes) => {
    for (const change of changes) for (const node of Array.from(change.addedNodes)) mark(node, doc)
  })
  for (const root of roots) observer.observe(root, { childList: true })
  return () => observer.disconnect()
}
