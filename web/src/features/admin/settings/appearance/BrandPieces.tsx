/** Presentational pieces of the brand, drawn from the values in the form instead of the saved ones. */
import { useId } from 'react'
import { BuiltInMark } from '@/components/Logo'
import type { HeroEffect, LogoDisplay } from '@/lib/api/types'

/** The header's brand (`components/Logo.tsx`) for a draft: the logo with the name, or a word mark alone. */
export function DraftLogo({
  src,
  name,
  display,
  onError,
}: {
  src: string
  name: string
  display: LogoDisplay
  onError?: () => void
}) {
  const alone = src !== '' && display === 'image'
  return (
    <span className="inline-flex min-w-0 items-center gap-2">
      {src ? (
        <img
          src={src}
          height={28}
          width={alone ? undefined : 28}
          alt=""
          className={alone ? 'h-7 w-auto max-w-40 shrink-0 object-contain' : 'size-7 shrink-0 object-contain'}
          onError={onError}
        />
      ) : (
        <BuiltInMark />
      )}
      {alone ? null : <span className="truncate text-headline tracking-tight text-label">{name}</span>}
    </span>
  )
}

/** A browser tab with its 16 px icon. */
export function DraftTab({ src, name, onError }: { src: string; name: string; onError?: () => void }) {
  return (
    <span className="gg-draft-tab">
      {src ? (
        <img src={src} width={16} height={16} alt="" className="size-4 object-contain" onError={onError} />
      ) : (
        <BuiltInMark size={16} />
      )}
      <span className="truncate">{name}</span>
    </span>
  )
}

const NODES = [
  [16, 22],
  [44, 60],
  [62, 18],
  [88, 44],
  [112, 16],
  [124, 66],
  [148, 34],
  [76, 78],
] as const
const LINKS = [
  [0, 1],
  [0, 2],
  [1, 3],
  [2, 3],
  [2, 4],
  [3, 5],
  [4, 6],
  [5, 6],
  [1, 7],
  [7, 5],
] as const
const DOTS = [
  [12, 20, 1.6],
  [28, 64, 1.1],
  [40, 34, 2.2],
  [58, 74, 1.4],
  [66, 14, 1.1],
  [82, 48, 1.8],
  [96, 26, 1.2],
  [108, 70, 2.2],
  [122, 40, 1.2],
  [134, 16, 1.7],
  [146, 62, 1.3],
  [152, 34, 1],
] as const

/** A still picture of a hero background, in the accent colour (`currentColor`). */
export function EffectArt({ effect }: { effect: HeroEffect }) {
  const id = useId()
  if (effect === 'none') return null
  return (
    <svg
      viewBox="0 0 160 90"
      preserveAspectRatio="xMidYMid slice"
      aria-hidden="true"
      focusable="false"
      className="gg-effect-art"
    >
      {effect === 'network' ? (
        <>
          {LINKS.map(([a, b]) => (
            <line
              key={`${a}-${b}`}
              x1={NODES[a][0]}
              y1={NODES[a][1]}
              x2={NODES[b][0]}
              y2={NODES[b][1]}
              stroke="currentColor"
              strokeWidth="0.6"
              opacity="0.45"
            />
          ))}
          {NODES.map(([x, y]) => (
            <circle key={x} cx={x} cy={y} r="2" fill="currentColor" />
          ))}
        </>
      ) : effect === 'particles' ? (
        DOTS.map(([x, y, r]) => <circle key={x} cx={x} cy={y} r={r} fill="currentColor" />)
      ) : (
        <>
          <defs>
            {[0, 1].map((i) => (
              <radialGradient key={i} id={`${id}-${i}`}>
                <stop offset="0" stopColor="currentColor" stopOpacity={i ? 0.5 : 0.8} />
                <stop offset="1" stopColor="currentColor" stopOpacity="0" />
              </radialGradient>
            ))}
          </defs>
          <ellipse cx="46" cy="26" rx="70" ry="34" fill={`url(#${id}-0)`} />
          <ellipse cx="122" cy="58" rx="64" ry="38" fill={`url(#${id}-1)`} />
        </>
      )}
    </svg>
  )
}
