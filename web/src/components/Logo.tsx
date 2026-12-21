import { useId, useState } from 'react'
import { cx } from '@/lib/cn'
import { useSiteStore } from '@/stores/site'
// Accent presets and the light / dark logo switch: every page renders the logo, so every page has them.
import '@/styles/brand.css'

/** Pixel size of the mark. */
const SIZE = 28

interface LogoProps {
  /** Show the site name (`app_name`) next to the mark; otherwise it is only announced to screen readers. */
  withText?: boolean
  className?: string
}

/**
 * Site brand: the `logo` setting when there is one (`logo_dark` in dark appearance), else the built-in mark (squircle +
 * snout, the same artwork as `public/favicon.svg`), plus the site name. With `logo_display: image` the logo is a
 * word mark that stands alone, up to 160 px wide, and the name is only announced. An image that fails to load falls
 * back: the dark one to the light one, the light one to the built-in mark and the name.
 *
 * Keep the markup in step with `logoTags` in internal/static/html.go: on prerendered pages the Go server swaps every
 * `data-brand-mark` svg for these `<img>` tags, and the page must not change when the app takes over. For a word mark it
 * gives the `<span>` right after the mark the class `sr-only`, so nothing may stand between the mark and the name.
 */
export function Logo({ withText = false, className }: LogoProps) {
  const { name, logo, logoDark, display } = useSiteStore()
  const [broken, setBroken] = useState<readonly string[]>([])
  const light = broken.includes(logo) ? '' : logo
  const dark = light && !broken.includes(logoDark) ? logoDark : ''
  const alone = Boolean(light) && display === 'image'
  const box = alone ? 'h-7 w-auto max-w-40 shrink-0 object-contain' : 'size-7 shrink-0 object-contain'
  const width = alone ? undefined : SIZE
  const failed = (src: string) => () => setBroken((list) => [...list, src])
  return (
    <span className={cx('inline-flex items-center gap-2', className)}>
      {light ? (
        <img
          src={light}
          width={width}
          height={SIZE}
          alt=""
          decoding="async"
          className={cx(box, dark && 'brand-logo-light')}
          onError={failed(light)}
        />
      ) : (
        <BuiltInMark />
      )}
      {dark ? (
        <img
          src={dark}
          width={width}
          height={SIZE}
          alt=""
          decoding="async"
          loading="lazy"
          className={cx(box, 'brand-logo-dark')}
          onError={failed(dark)}
        />
      ) : null}
      {withText && !alone ? (
        <span className="text-headline tracking-tight text-label">{name}</span>
      ) : (
        <span className="sr-only">{name}</span>
      )}
    </span>
  )
}

/** The built-in mark; the settings preview shows it while no logo is set. */
export function BuiltInMark({ size = SIZE }: { size?: typeof SIZE | 16 }) {
  const gradient = useId()
  return (
    <svg
      data-brand-mark=""
      width={size}
      height={size}
      viewBox="0 0 64 64"
      aria-hidden="true"
      focusable="false"
      className="shrink-0"
    >
      <defs>
        <linearGradient id={gradient} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" className="[stop-color:var(--color-logo-blue)]" />
          <stop offset="1" className="[stop-color:var(--color-logo-indigo)]" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="15" fill={`url(#${gradient})`} />
      <ellipse cx="32" cy="34" rx="19" ry="14" className="fill-white" />
      <ellipse cx="25" cy="34" rx="4" ry="5.5" className="fill-logo-blue" />
      <ellipse cx="39" cy="34" rx="4" ry="5.5" className="fill-logo-indigo" />
    </svg>
  )
}
