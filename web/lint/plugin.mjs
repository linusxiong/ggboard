/**
 * This project's own Oxlint rules (`ggboard/*`), loaded by `jsPlugins` in `.oxlintrc.json`. Each one stops a mistake
 * recorded in MISTAKES.md from coming back; the numbers in `rule([…])` are its entries, and `go run ./cmd/gglint`
 * checks that the table in MISTAKES.md lists the same ones. JS plugins get no type information, so the rules go by
 * names. `css.mjs` has the rules for stylesheets.
 */
import { codeRules } from './code.mjs'
import { jsxRules } from './jsx.mjs'

export default {
  meta: { name: 'ggboard' },
  rules: { ...codeRules, ...jsxRules },
}
