/** Helpers for the rules in this folder. */

/** A rule for the MISTAKES.md entries `mistakes`. `create` gets the context and a `report(node, message)`. */
export function rule(mistakes, create, schema = []) {
  const suffix = ` (MISTAKES ${mistakes.map((n) => `#${n}`).join(', ')})`
  return {
    meta: { type: 'problem', docs: { mistakes }, schema },
    create: (context) =>
      create(context, (node, message) => context.report({ node, message: message + suffix })),
  }
}

/** The nodes around `node`, innermost first. */
export function* ancestors(node) {
  for (let n = node.parent; n; n = n.parent) yield n
}

/** `Modal.Backdrop` for `<Modal.Backdrop>`, `div` for `<div>`. */
export function nameOf(element) {
  const read = (n) => (n.type === 'JSXMemberExpression' ? `${read(n.object)}.${read(n.property)}` : n.name)
  return String(read(element.openingElement.name))
}

/** The attribute `name` of a JSX element, without what a spread may add. */
export function attribute(element, name) {
  return element.openingElement.attributes.find(
    (a) => a.type === 'JSXAttribute' && a.name.type === 'JSXIdentifier' && a.name.name === name,
  )
}

/** The value of an attribute that is written as a constant, else undefined. `isOpen` alone is `true`. */
export function constant(attr) {
  const value = attr?.value
  if (attr && !value) return true
  const literal = value?.type === 'JSXExpressionContainer' ? value.expression : value
  return literal?.type === 'Literal' ? literal.value : undefined
}

/** Every string written inside `node`: of `cx('a', on && 'b')`, `a` and `b`. */
export function strings(node) {
  if (!node || typeof node !== 'object') return []
  if (Array.isArray(node)) return node.flatMap(strings)
  if (node.type === 'Literal') return typeof node.value === 'string' ? [node.value] : []
  if (node.type === 'TemplateElement') return [node.value.cooked ?? '']
  if (!node.type) return []
  return Object.entries(node)
    .filter(([key]) => key !== 'parent')
    .flatMap(([, child]) => strings(child))
}

/** The class names an element is written with, whatever the condition. */
export const classes = (element) => {
  const attr = attribute(element, 'className')
  return attr ? strings(attr.value).flatMap((s) => s.split(/\s+/).filter(Boolean)) : []
}

/** `x.name(…)`, also `x?.name(…)`. */
export const isMethodCall = (node, name) =>
  node.type === 'CallExpression' &&
  node.callee.type === 'MemberExpression' &&
  !node.callee.computed &&
  node.callee.property.name === name
