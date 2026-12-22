import process from 'node:process'
import { RuleTester } from 'oxlint/plugins-dev'
import { describe, expect, it } from 'vitest'
import plugin from './plugin.mjs'

RuleTester.describe = describe
RuleTester.it = it

const tester = new RuleTester({
  cwd: process.cwd(),
  languageOptions: { sourceType: 'module', parserOptions: { lang: 'tsx' } },
})

/** One line of code per case; every `invalid` one has a single finding. */
const cases = {
  'brand-name': {
    valid: ['const name = useAppName()'],
    invalid: [
      "const name = site || 'GG Bond'",
      'const a = <p>Welcome to GG Bond</p>',
      'const a = `GG Bond ${b}`',
    ],
  },
  'finite-animation': {
    valid: [
      '<i className="animate-[gg-spin_var(--spin-duration)_linear_infinite]" />',
      '<i className="motion-safe:animate-pulse animate-[gg-in_200ms_ease]" />',
    ],
    invalid: ['<i className="size-4 animate-spin" />', "cx('animate-[gg-glow_2s_linear_infinite]')"],
  },
  'guarded-pointer-capture': {
    valid: ['try { el.setPointerCapture(1) } catch { stop() }'],
    invalid: [
      'el?.setPointerCapture?.(1)',
      'try { run() } catch { el.setPointerCapture(1) }',
      'try { on(() => el.setPointerCapture(1)) } catch {}',
    ],
  },
  'known-top-layer': {
    valid: ['<div data-side="top" />'],
    invalid: ['<div data-react-aria-top-layer="" />', "el.setAttribute('data-react-aria-top-layer', '')"],
  },
  'no-empty-key': {
    valid: ['<ListBox.Item id="__empty__" key={item.id} alt="" />'],
    invalid: ['<ListBox.Item id="" />', "<Row key={''} />"],
  },
  'no-instanceof-domexception': {
    valid: ["error.name === 'AbortError'", 'error instanceof ApiError'],
    invalid: ['error instanceof DOMException'],
  },
  'no-iso-day': {
    valid: ['date.toISOString()', 'text.slice(0, 10)'],
    invalid: ['new Date().toISOString().slice(0, 10)', "now.toISOString().split('T')[0]"],
  },
  'no-query-client-clear': {
    valid: ['cache.clear()', 'client.getMutationCache().clear()'],
    invalid: ['queryClient.clear()'],
  },
  'no-spinner-label': {
    valid: ['<Spinner aria-hidden="true" />', '<Button aria-label="Save" />'],
    invalid: ['<Spinner aria-label="Loading" />'],
  },
  'no-sr-only-space': {
    valid: [
      '<p>{label} <span className="sr-only">({unit})</span></p>',
      '<span className="sr-only">\n  {label}\n</span>',
      '<b> x</b>',
    ],
    invalid: [
      '<span className="sr-only"> ({unit})</span>',
      '<span className="sr-only">{label}: </span>',
      `<span className={cx('sr-only')}>{' '}{label}</span>`,
    ],
  },
  'no-sr-only-table': {
    valid: ['<div className="sr-only"><table /></div>'],
    invalid: ['<table className="sr-only" />'],
  },
  'no-t-probe': {
    valid: ["t(key) === 'x'", 'f(key) === key'],
    invalid: ['t(key) === key', "key !== t('ns', key)"],
  },
  'overlay-outside-collection': {
    valid: [
      '<><Tabs><Tabs.List /></Tabs><EditDialog /></>',
      '<Tabs><Tabs.Panel><EditDialog /></Tabs.Panel></Tabs>',
    ],
    invalid: ['<Tabs><Tabs.List /><EditDialog /></Tabs>', '<ListBox><b><Modal.Backdrop /></b></ListBox>'],
  },
  'overlay-presence': {
    valid: [
      '<OverlayPresence value={row}>{(shown, isOpen) => shown.x ? <EditDialog isOpen={isOpen} /> : <B />}</OverlayPresence>',
      '<EditDialog isOpen={open} />',
      'page ? <main><EditDialog isOpen={open} /></main> : null',
      'footer ? <Drawer.Footer>{footer}</Drawer.Footer> : null',
      '<FormDrawer isOpen onOpenChange={close} />',
    ],
    invalid: [
      '<div>{row ? <EditDialog row={row} /> : null}</div>',
      '<div>{open && <NodeSheet />}</div>',
      '<Modal.Backdrop isOpen onOpenChange={close} />',
    ],
  },
  'scoped-alert': {
    valid: ["within(form).getByRole('alert')", "screen.queryByRole('alert')", "screen.getByRole('button')"],
    invalid: ["screen.getByRole('alert')", "await screen.findByRole('alert', undefined, { timeout: 1 })"],
  },
  'transition-with-duration': {
    valid: [
      '<i className="transition-colors duration-150 hover:duration-300" />',
      '<i className="motion-safe:transition-[width] motion-safe:duration-150" />',
      "<i className={cx('transition-opacity', on && 'ease-apple-out')} />",
      "const move = { ease: 'ease-out', duration: 1 }",
    ],
    invalid: [
      '<i className="duration-200" />',
      '<i className="motion-safe:transition-[width] duration-200" />',
      "const c = cx('transition-none ease-apple-out')",
    ],
  },
  'visitor-storage': {
    valid: ['sessionStorage.getItem(key)', 'persistStore(store, key)'],
    invalid: ["localStorage.getItem('gg-x')", "globalThis.localStorage?.setItem('gg-x', 1)"],
  },
}

const route = (options, rest = '') =>
  `import { createFileRoute } from '@tanstack/react-router'\n${rest}\nexport const Route = createFileRoute('/x')({ ${options} })`
const options = [{ modules: ['@tanstack/react-router', '@/lib/guards'] }]

tester.run('lean-routes', plugin.rules['lean-routes'], {
  valid: [
    route('component: Page', "import { Page } from '@/features/x/Page'"),
    route('beforeLoad: requireAdmin', "import { requireAdmin } from '@/lib/guards'"),
    route("loader: async () => (await import('@/lib/api/queries')).x()"),
    route('validateSearch: (s: Search) => s', "import type { Search } from '@/features/x/types'"),
    route('component: Page', "import { q } from '@/lib/api/queries'\nfunction Page() { return q() }"),
  ].map((code) => ({ code, options })),
  invalid: [
    route('loader: () => q()', "import { q } from '@/lib/api/queries'"),
    // Through a helper of the same file.
    route('validateSearch: parse', "import { z } from 'zod'\nconst parse = (s) => z.parse(s)"),
    // An index file, even for the component.
    route('component: Page', "import { q } from '@/lib/api'\nfunction Page() { return q() }"),
  ].map((code) => ({ code, options, errors: 1 })),
})

for (const [name, { valid, invalid }] of Object.entries(cases)) {
  tester.run(name, plugin.rules[name], { valid, invalid: invalid.map((code) => ({ code, errors: 1 })) })
}

describe('plugin', () => {
  it('has cases and MISTAKES.md entries for every rule', () => {
    expect(Object.keys(plugin.rules).sort()).toEqual([...Object.keys(cases), 'lean-routes'].sort())
    for (const { meta } of Object.values(plugin.rules)) expect(meta.docs.mistakes).not.toHaveLength(0)
  })
})
