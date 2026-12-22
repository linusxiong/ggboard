import fs from 'node:fs'
import path from 'node:path'
import { ancestors, isMethodCall, rule, strings } from './ast.mjs'

const FUNCTIONS = new Set(['ArrowFunctionExpression', 'FunctionDeclaration', 'FunctionExpression'])
/** Route options whose value is split into the route's own chunk. */
const SPLIT = new Set(['component', 'errorComponent', 'notFoundComponent', 'pendingComponent'])

export const codeRules = {
  // jsdom's DOMException is no Error, and one from another realm is not this realm's class.
  'no-instanceof-domexception': rule([29], (_context, report) => ({
    BinaryExpression(node) {
      if (node.operator === 'instanceof' && node.right.name === 'DOMException') {
        report(
          node,
          "Compare the error's `name` instead: jsdom and other realms have a DOMException of their own.",
        )
      }
    },
  })),

  // The factories and the client live in chunks of their own; a route option that imports them statically pulls them,
  // and React Query with them, into the entry of every page.
  'lean-routes': rule(
    [66],
    (context, report) => {
      const allowed = new Set(context.options[0]?.modules)
      const within = (range, node) => range[0] <= node.range[0] && node.range[1] <= range[1]
      const isBarrel = (source) =>
        ['index.ts', 'index.tsx'].some((file) =>
          fs.existsSync(path.join(context.cwd, 'src', source.slice(2), file)),
        )
      return {
        ImportDeclaration(node) {
          const source = node.source.value
          if (source.startsWith('@/') && !allowed.has(source) && isBarrel(source)) {
            report(
              node,
              `'${source}' is an index file and brings everything it exports: import the module itself.`,
            )
          }
        },
        CallExpression(node) {
          const inner = node.callee.type === 'CallExpression' ? node.callee : node
          if (!/^create(File|Root|RootRouteWithContext)/.test(inner.callee.name ?? '')) return
          const options = node.arguments[0]
          if (options?.type !== 'ObjectExpression') return
          const module = context.sourceCode.scopeManager.scopes.find((s) => s.type === 'module')
          const eager = options.properties
            .filter((p) => p.type === 'Property' && !SPLIT.has(p.key.name))
            .map((p) => p.value.range)
          const seen = new Set()
          for (let i = 0; i < eager.length; i++) {
            for (const variable of module?.variables ?? []) {
              const use = variable.references.find(
                (r) => r.isRead() && !r.isTypeReference && within(eager[i], r.identifier),
              )
              if (!use || seen.has(variable)) continue
              seen.add(variable)
              for (const def of variable.defs) {
                if (def.type !== 'ImportBinding') {
                  eager.push(def.node.range) // a helper of this file: what it uses stays in the entry as well
                } else if (!allowed.has(def.parent.source.value)) {
                  report(
                    use.identifier,
                    `Everything but the components stays in the entry of every page, and '${def.parent.source.value}' with it: import() it inside the loader, or list it in .oxlintrc.json once the entry's size is checked.`,
                  )
                }
              }
            }
          }
        },
      }
    },
    [{ type: 'object', properties: { modules: { type: 'array', items: { type: 'string' } } } }],
  ),

  // Clearing drops the queries of views that are still mounted, and they fetch again without a session.
  'no-query-client-clear': rule([105], (_context, report) => ({
    CallExpression(node) {
      if (isMethodCall(node, 'clear') && /queryClient$/i.test(node.callee.object.name ?? '')) {
        report(
          node,
          'Mounted views refetch at once, signed out: use `resetSessionCache` (lib/queryClient.ts).',
        )
      }
    },
  })),

  // Toasts are alerts too, and one of an earlier test may still be on the page: found instead, or found as well.
  'scoped-alert': rule([70], (_context, report) => ({
    CallExpression(node) {
      if (
        node.callee.type === 'MemberExpression' &&
        node.callee.object.name === 'screen' &&
        /^(get|find)ByRole$/.test(node.callee.property.name) &&
        node.arguments[0]?.value === 'alert'
      ) {
        report(
          node,
          'A toast left by another test matches as well: search by text and check its role, or search `within` the form.',
        )
      }
    },
  })),

  // t() warns about a missing key, so probing prints a warning for each one.
  'no-t-probe': rule([186], (context, report) => ({
    BinaryExpression(node) {
      if (!/^[!=]==?$/.test(node.operator)) return
      const text = (n) => context.sourceCode.getText(n)
      for (const [call, key] of [
        [node.left, node.right],
        [node.right, node.left],
      ]) {
        if (call.type !== 'CallExpression' || call.callee.name !== 't') continue
        if (call.arguments.some((arg) => text(arg) === text(key))) {
          report(node, 'Do not ask t() whether a key exists: list the optional keys and test that they do.')
        }
      }
    },
  })),

  // The statistics are counted by the server's calendar day.
  'no-iso-day': rule([235], (_context, report) => ({
    CallExpression(node) {
      if (
        ['slice', 'split', 'substring'].some((name) => isMethodCall(node, name)) &&
        isMethodCall(node.callee.object, 'toISOString')
      ) {
        report(
          node,
          "This is the UTC day, neither the server's nor the user's: take the day from the API, or lib/format.",
        )
      }
    },
  })),

  // The prerendered page is the same for everybody. What a visitor stored must be applied before the first paint.
  'visitor-storage': rule([296], (_context, report) => ({
    Identifier(node) {
      if (node.name === 'localStorage') {
        report(
          node,
          'Use stores/storage.ts. If the value changes what a prerendered page shows, scripts/session-mark.mjs has to apply it as well.',
        )
      }
    },
  })),

  // The browser throws when the pointer is already gone, and then no pointerup ends the drag.
  'guarded-pointer-capture': rule([376], (_context, report) => ({
    CallExpression(node) {
      if (!isMethodCall(node, 'setPointerCapture')) return
      let child = node
      for (const parent of ancestors(node)) {
        if (parent.type === 'TryStatement' && parent.block === child) return
        if (FUNCTIONS.has(parent.type)) break
        child = parent
      }
      report(node, 'It throws when the pointer is gone already: use `capturePointer` (lib/pointer.ts).')
    },
  })),

  // The attribute lifts an element out of React Aria's modal: the dialog no longer covers it.
  'known-top-layer': rule([327], (_context, report) => {
    const check = (node) =>
      report(
        node,
        'An element with this attribute stays usable over an open dialog; only toasts and password managers may.',
      )
    return {
      JSXAttribute(node) {
        if (node.name.name === 'data-react-aria-top-layer') check(node)
      },
      Literal(node) {
        if (node.value === 'data-react-aria-top-layer') check(node)
      },
    }
  }),

  // The operator names the site.
  'brand-name': rule([328], (_context, report) => {
    const check = (node, text) => {
      if (/GG Bond/.test(text))
        report(node, 'Use `useAppName()` (stores/site.ts): the operator can rename the site.')
    }
    return {
      Literal: (node) => check(node, String(node.value)),
      TemplateElement: (node) => check(node, node.value.raw),
      JSXText: (node) => check(node, node.value),
    }
  }),

  // A class with a duration alone animates every property: the initial transition-property is `all`.
  'transition-with-duration': rule([335], (_context, report) => {
    const check = (node, value) => {
      const tokens = strings(value)
        .flatMap((s) => s.split(/\s+/))
        .map((token) => {
          const parts = token.split(/:(?![^[(]*[\])])/)
          return { token, name: parts.pop(), variants: parts }
        })
      const transitions = tokens.filter(
        (c) => /^transition(-|$)/.test(c.name) && c.name !== 'transition-none',
      )
      const alone = tokens.find(
        (c) =>
          /^(duration|ease)-/.test(c.name) &&
          !transitions.some((t) => t.variants.every((v) => c.variants.includes(v))),
      )
      if (alone) {
        report(
          node,
          `\`${alone.token}\` without a \`transition-*\` of the same variant animates every property.`,
        )
      }
    }
    return {
      JSXAttribute(node) {
        if (/class(Name)?$/i.test(String(node.name.name)) && node.value) check(node, node.value)
      },
      CallExpression(node) {
        if (!['cn', 'cx', 'tv'].includes(node.callee.name)) return
        for (const a of ancestors(node)) if (a.type === 'JSXAttribute') return // checked as a whole
        check(node, node.arguments)
      },
    }
  }),

  // Motion that starts by itself has to end within five seconds, or have a pause button; a busy indicator slows down.
  'finite-animation': rule([333], (_context, report) => {
    const check = (node, text) => {
      for (const token of text.split(/\s+/)) {
        const endless = /(^|:)animate-(\[.*infinite.*\]|spin|ping|pulse|bounce)$/.test(token)
        if (endless && !token.includes('var(--spin-duration)') && !token.includes('motion-safe:')) {
          report(
            node,
            `\`${token}\` never stops: use \`var(--spin-duration)\` for a busy indicator, \`motion-safe:\` otherwise.`,
          )
        }
      }
    }
    return {
      Literal: (node) => typeof node.value === 'string' && check(node, node.value),
      TemplateElement: (node) => check(node, node.value.raw),
    }
  }),
}
