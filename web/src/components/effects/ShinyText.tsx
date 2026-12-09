/** A text run with a highlight sweeping across it (CSS only). Original GG Bond component, GPL-3.0. */
import type { CSSProperties, ReactNode } from 'react'
import { cx } from '@/lib/cn'
import './effects.css'

export interface ShinyTextProps {
  text?: string
  children?: ReactNode
  /** Base text colour (any CSS colour; defaults to the inherited label colour). */
  color?: string
  /** Highlight colour. */
  shineColor?: string
  /** Seconds per sweep. */
  speed?: number
  /** Seconds before the first sweep. */
  delay?: number
  /**
   * Sweeps before it rests. Keep `delay + speed × iterations` within 5 s: motion that starts by itself and runs longer
   * next to other content needs a pause control (WCAG 2.2.2).
   */
  iterations?: number
  /** Gradient angle in degrees. */
  angle?: number
  className?: string
  style?: CSSProperties
}

export default function ShinyText({
  text,
  children,
  color = 'currentColor',
  shineColor = 'rgba(255,255,255,0.9)',
  speed = 3,
  delay = 0,
  iterations = 1,
  angle = 110,
  className,
  style,
}: ShinyTextProps) {
  const vars = {
    '--gg-color': color,
    '--gg-shine': shineColor,
    '--gg-speed': `${speed}s`,
    '--gg-delay': `${delay}s`,
    '--gg-iterations': iterations,
    '--gg-angle': `${angle}deg`,
    ...style,
  } as CSSProperties
  return (
    <span className={cx('gg-shine inline-block', className)} style={vars}>
      {text ?? children}
    </span>
  )
}
