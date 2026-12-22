import { ancestors, attribute, classes, constant, nameOf, rule } from './ast.mjs'

/** A modal, by the naming of this code base: `EditDialog`, `NodeSheet`, HeroUI's `Modal.Backdrop`. */
const isOverlay = (name) => /^[^.]*(Dialog|Drawer|Modal|Sheet)$/.test(name) || /\.Backdrop$/.test(name)

const COLLECTIONS = new Set(['Dropdown.Menu', 'ListBox', 'Menu', 'SegmentedTabs', 'Tabs', 'Tabs.List'])
const PANELS = new Set(['TabPanel', 'Tabs.Panel'])

const isSpace = (child) =>
  child?.type === 'JSXExpressionContainer' &&
  child.expression.type === 'Literal' &&
  child.expression.value === ' '

export const jsxRules = {
  // Unmounting on close cuts the exit animation off after one frame. (`<FormDrawer isOpen>` reads `useOverlayOpen()`.)
  'overlay-presence': rule([331], (_context, report) => ({
    JSXElement(node) {
      if (!isOverlay(nameOf(node))) return
      if (/\.Backdrop$/.test(nameOf(node)) && constant(attribute(node, 'isOpen')) === true) {
        report(
          node,
          'It is always open, so closing means unmounting without the exit animation: use `useOverlayOpen()`.',
        )
      }
      const { parent } = node
      const conditional =
        (parent.type === 'ConditionalExpression' && parent.test !== node) ||
        (parent.type === 'LogicalExpression' && parent.right === node)
      const kept = [...ancestors(node)].some(
        (a) => a.type === 'JSXElement' && nameOf(a) === 'OverlayPresence',
      )
      if (conditional && !kept) {
        report(node, 'Closing unmounts it without the exit animation: mount it through `<OverlayPresence>`.')
      }
    },
  })),

  // React events bubble through portals: the collection takes the pointer and key events of the dialog.
  'overlay-outside-collection': rule([126], (_context, report) => ({
    JSXElement(node) {
      if (!isOverlay(nameOf(node))) return
      for (const parent of ancestors(node)) {
        if (parent.type !== 'JSXElement') continue
        if (PANELS.has(nameOf(parent))) return
        if (COLLECTIONS.has(nameOf(parent))) {
          report(
            node,
            `<${nameOf(parent)}> gets the events of a dialog inside it, which closes on a click: move it outside.`,
          )
          return
        }
      }
    },
  })),

  // The absolute position does not apply to a table's boxes, so the page scrolls past its end.
  'no-sr-only-table': rule([380], (_context, report) => ({
    JSXElement(node) {
      if (nameOf(node) === 'table' && classes(node).includes('sr-only')) {
        report(
          node,
          'A hidden table still takes space and lets the page scroll past its end: put `sr-only` on a wrapper.',
        )
      }
    },
  })),

  // The name computation trims each element, so the words run together.
  'no-sr-only-space': rule([136], (_context, report) => ({
    JSXElement(node) {
      if (!classes(node).includes('sr-only')) return
      const [first, last] = [node.children[0], node.children.at(-1)]
      if (
        isSpace(first) ||
        isSpace(last) ||
        (first?.type === 'JSXText' && /^ +[^\s]|^ +$/.test(first.value)) ||
        (last?.type === 'JSXText' && /[^\s] +$|^ +$/.test(last.value))
      ) {
        report(
          node,
          'A space at the edge of the element is dropped from the accessible name: write it before the element.',
        )
      }
    },
  })),

  // React Aria treats an empty key as none.
  'no-empty-key': rule([83], (_context, report) => ({
    JSXAttribute(node) {
      if (['id', 'key'].includes(String(node.name.name)) && constant(node) === '') {
        report(node, "An option with an empty key cannot be selected: use a sentinel such as '__empty__'.")
      }
    },
  })),

  // The spinner has no role, and a name on such an element is not allowed.
  'no-spinner-label': rule([190], (_context, report) => ({
    JSXElement(node) {
      const label = attribute(node, 'aria-label') ?? attribute(node, 'aria-labelledby')
      if (nameOf(node) === 'Spinner' && label) {
        report(
          label,
          "HeroUI's Spinner has no role to name: set `aria-hidden`, and `aria-busy` on the container.",
        )
      }
    },
  })),
}
