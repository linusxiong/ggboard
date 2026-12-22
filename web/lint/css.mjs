/**
 * The rules for stylesheets, run by `scripts/lint-css.mjs`. Like the Oxlint rules beside this file, each one stops a
 * mistake recorded in MISTAKES.md from coming back.
 */
import postcss from 'postcss'

const cssRule = (mistakes, check) => ({ mistakes, check })

/** HeroUI variables that take our value on purpose. Any other shared name is an accident. */
const OVERRIDDEN = new Set(
  `accent accent-foreground accent-soft-foreground backdrop background border border-width danger danger-foreground
  danger-soft-foreground default default-foreground disabled-opacity field-background field-border field-border-width
  field-focus field-foreground field-hover field-placeholder field-radius field-shadow fill fill-hover focus foreground
  link muted overlay overlay-foreground overlay-shadow radius segment segment-foreground separator success
  success-foreground success-soft-foreground surface surface-foreground surface-secondary surface-secondary-foreground
  surface-shadow surface-tertiary surface-tertiary-foreground warning warning-foreground warning-soft-foreground
  button-bg button-bg-hover button-bg-pressed button-fg chip-bg chip-fg drawer-enter-duration drawer-enter-ease
  switch-control-bg switch-control-bg-checked switch-control-bg-checked-hover switch-control-bg-hover
  switch-control-bg-pressed switch-thumb-offset`.split(/\s+/),
)

function* parents(node) {
  for (let n = node.parent; n && n.type !== 'root'; n = n.parent) yield n
}

/** Whether `node` only applies when the media query `feature: value` matches. */
const inMedia = (node, query) =>
  [...parents(node)].some((p) => p.type === 'atrule' && p.name === 'media' && p.params.includes(query))

const isAnimation = (decl) => /^(-webkit-)?animation(-|$)/.test(decl.prop)

/**
 * Each check gets the parsed sheets (`{ file, root }`), the names of HeroUI's variables, and
 * `report(file, node, message)`.
 */
export const cssRules = {
  // It stops spinners, cuts off fades, and `!important` in a layer beats every rule after it.
  'no-global-motion-kill': cssRule([304], ({ sheets, report }) => {
    for (const { file, root } of sheets) {
      root.walkRules((r) => {
        if (
          !r.selectors.some((s) => /^\*(::?[\w-]+)?$/.test(s)) ||
          !inMedia(r, 'prefers-reduced-motion: reduce')
        )
          return
        r.each((decl) => {
          if (decl.type === 'decl' && /^(animation|transition)(-|$)/.test(decl.prop)) {
            report(
              file,
              decl,
              'Reduced motion for everything stops spinners too: opt in with `no-preference` instead.',
            )
          }
        })
      })
    }
  }),

  // The minifier writes the default duration out as 0s, and such an animation stays at its start.
  'scroll-animation-duration': cssRule([305], ({ sheets, report }) => {
    for (const { file, root } of sheets) {
      root.walkDecls('animation-timeline', (timeline) => {
        if (/^(auto|none)$/.test(timeline.value)) return
        const siblings = timeline.parent.nodes.filter(
          (n) => n.type === 'decl' && /^animation(-duration)?$/.test(n.prop),
        )
        if (!siblings.some((d) => /(^|[\s,])0*(\.0*)?[1-9][\d.]*m?s\b/.test(d.value))) {
          report(file, timeline, 'Write a duration that is not zero, such as 1ms, in the same rule.')
        }
      })
    }
  }),

  // Motion that starts by itself must be able to stop; only a busy indicator keeps going, slower.
  'no-endless-animation': cssRule([333], ({ sheets, report }) => {
    for (const { file, root } of sheets) {
      root.walkDecls((decl) => {
        if (!isAnimation(decl) || !/\binfinite\b/.test(decl.value)) return
        if (
          decl.value.includes('var(--spin-duration)') ||
          inMedia(decl, 'prefers-reduced-motion: no-preference')
        )
          return
        report(
          file,
          decl,
          'Move it into `prefers-reduced-motion: no-preference`, or use `var(--spin-duration)`.',
        )
      })
    }
  }),

  // Chrome reports the end of it as a layout shift of everything below.
  'no-content-visibility-hidden': cssRule([365], ({ sheets, report }) => {
    for (const { file, root } of sheets) {
      root.walkDecls('content-visibility', (decl) => {
        if (decl.value === 'hidden')
          report(file, decl, 'Showing it again counts as a layout shift: use `display: none`.')
      })
    }
  }),

  // scripts/heroui-css.ts loads each component's CSS with the component; the package's index brings all of them.
  'no-full-heroui-css': cssRule([25], ({ sheets, report }) => {
    for (const { file, root } of sheets) {
      root.walkAtRules('import', (rule) => {
        if (/^(url\()?['"]@heroui\/styles(\/(index\.css|components.*|dist\/.*))?['"]/.test(rule.params)) {
          report(
            file,
            rule,
            'This makes the CSS of every component block the first paint: import the parts (index.css).',
          )
        }
      })
    }
  }),

  // A fieldset is at least as wide as its content, whatever its parent, so a row that scrolls widens the page.
  'fieldset-min-width': cssRule([372], ({ sheets, report }) => {
    let reset = false
    for (const { root } of sheets) {
      root.walkRules((r) => {
        const all = r.selectors.some((s) => /^(:where\()?fieldset\)?$/.test(s))
        reset ||= all && r.some((d) => d.type === 'decl' && d.prop === 'min-width' && d.value === '0')
      })
    }
    if (!reset) report('src/styles/theme.css', null, 'The base layer must set `fieldset { min-width: 0 }`.')
  }),

  // Both sets of variables live in one namespace. A HeroUI update that starts to use one of our names changes colours
  // without any error.
  'no-heroui-name-clash': cssRule([345], ({ sheets, heroui, report }) => {
    for (const { file, root } of sheets) {
      root.walkDecls(/^--/, (decl) => {
        if (heroui.has(decl.prop) && !OVERRIDDEN.has(decl.prop.slice(2))) {
          report(
            file,
            decl,
            `HeroUI has a \`${decl.prop}\` as well: rename ours, or list it in lint/css.mjs if it sets HeroUI's.`,
          )
        }
      })
    }
  }),
}

/** The custom properties a stylesheet declares or reads. */
export const customProperties = (css) =>
  [...css.matchAll(/(--[\w-]+)\s*:|(?:var)?\(\s*(--[\w-]+)/g)].map((m) => m[1] ?? m[2])

/** Runs every rule over `files` (path → CSS). Returns `path:line: message` lines, sorted by path. */
export function checkCss(files, heroui = new Set()) {
  const sheets = Object.entries(files).map(([file, css]) => ({
    file,
    root: postcss.parse(css, { from: file }),
  }))
  const found = []
  for (const [name, { mistakes, check }] of Object.entries(cssRules)) {
    const suffix = `(MISTAKES ${mistakes.map((n) => `#${n}`).join(', ')}) (${name})`
    const report = (file, node, message) =>
      found.push({ file, line: node?.source?.start?.line ?? 1, text: `${message} ${suffix}` })
    check({ sheets, heroui, report })
  }
  return found
    .sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line)
    .map(({ file, line, text }) => `${file}:${line}: ${text}`)
}
