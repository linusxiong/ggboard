import { describe, expect, it } from 'vitest'
import { checkCss, cssRules, customProperties } from './css.mjs'

const RESET = '@layer base { :where(fieldset) { min-width: 0 } }\n'
/** The rules that find something in `css`, which starts on line 2. */
const found = (css, heroui) =>
  checkCss({ 'a.css': RESET + css }, new Set(heroui)).map(
    (line) => /^a\.css:2: .*\(([\w-]+)\)$/.exec(line)?.[1],
  )

const cases = {
  'no-global-motion-kill': {
    valid: [
      '@media (prefers-reduced-motion: reduce) { .skeleton { animation: none } }',
      '@media (prefers-reduced-motion: no-preference) { .x > * { transition: opacity 1s } }',
      '* { box-sizing: border-box }',
    ],
    invalid: [
      '@media (prefers-reduced-motion: reduce) { *, ::before { animation-duration: 0.01ms !important } }',
      '@media (prefers-reduced-motion: reduce) { *::after { transition: none } }',
    ],
  },
  'scroll-animation-duration': {
    valid: [
      '.x { animation: fade 1ms linear both; animation-timeline: scroll(self) }',
      '.x { animation-timeline: auto }',
    ],
    invalid: [
      '.x { animation: fade linear both; animation-timeline: scroll(self) }',
      '.x { animation: fade 0s linear; animation-timeline: view() }',
    ],
  },
  'no-endless-animation': {
    valid: [
      '.x { animation: spin var(--spin-duration) linear infinite }',
      '@media (prefers-reduced-motion: no-preference) { .x { animation: glow 2s infinite } }',
      '.x { animation: glow 2s 2 }',
    ],
    invalid: ['.x { animation: glow 2s infinite }', '.x { animation-iteration-count: infinite }'],
  },
  'no-content-visibility-hidden': {
    valid: ['.x { content-visibility: auto }'],
    invalid: ['.x { content-visibility: hidden }'],
  },
  'no-full-heroui-css': {
    valid: [
      "@import '@heroui/styles/themes/default';",
      "@import '@heroui/styles/base/scrollbar.css' layer(base);",
    ],
    invalid: ["@import '@heroui/styles';", '@import "@heroui/styles/components" layer(components);'],
  },
  'no-heroui-name-clash': {
    valid: [':root { --accent: red; --label: black }'],
    invalid: [':root { --meter-track: red }'],
  },
}

describe('css rules', () => {
  it.each(Object.entries(cases))('%s', (name, { valid, invalid }) => {
    const heroui = customProperties('.a { --accent: 0; color: var(--meter-track) }')
    const run = (list) => list.map((css) => [css, ...found(css, heroui)])
    expect(run(valid)).toEqual(valid.map((css) => [css]))
    expect(run(invalid)).toEqual(invalid.map((css) => [css, name]))
  })

  it('fieldset-min-width: the reset is somewhere', () => {
    expect(checkCss({ 'a.css': '.x { color: red }' })).toHaveLength(1)
    expect(checkCss({ 'a.css': '.x { color: red }', 'b.css': RESET })).toEqual([])
  })

  it('has cases and MISTAKES.md entries for every rule', () => {
    expect(Object.keys(cssRules).sort()).toEqual([...Object.keys(cases), 'fieldset-min-width'].sort())
    for (const { mistakes } of Object.values(cssRules)) expect(mistakes).not.toHaveLength(0)
  })
})
