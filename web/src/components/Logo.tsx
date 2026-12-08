import { useId, useState } from 'react'
import { cx } from '@/lib/cn'
import { useSiteStore } from '@/stores/site'

/** Pixel size of the mark. */
const SIZE = 28

interface LogoProps {
  /** Show the site name (`app_name`) next to the mark; otherwise it is only announced to screen readers. */
  withText?: boolean
  className?: string
}

/**
 * Site brand: the `logo` setting when there is one (an image that fails to load falls back to the built-in mark),
 * else the built-in mark (squircle + snout, the same artwork as `public/favicon.svg`), plus the site name.
 *
 * Keep the custom-logo `<img>` in step with `logoTag` in internal/static/brand.go: on prerendered pages the Go
 * server swaps every `data-brand-mark` svg for that tag, and the page must not change when the app takes over.
 */
export function Logo({ withText = false, className }: LogoProps) {
  const name = useSiteStore((s) => s.name)
  const logo = useSiteStore((s) => s.logo)
  const [broken, setBroken] = useState('')
  return (
    <span className={cx('inline-flex items-center gap-2', className)}>
      {logo && logo !== broken ? (
        <img
          src={logo}
          width={SIZE}
          height={SIZE}
          alt=""
          decoding="async"
          className="size-7 shrink-0 object-contain"
          onError={() => setBroken(logo)}
        />
      ) : (
        <BuiltInMark />
      )}
      {withText ? (
        <span className="text-headline tracking-tight text-label">{name}</span>
      ) : (
        <span className="sr-only">{name}</span>
      )}
    </span>
  )
}

function BuiltInMark() {
  const gradient = useId()
  return (
    <svg
      data-brand-mark=""
      width={SIZE}
      height={SIZE}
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
