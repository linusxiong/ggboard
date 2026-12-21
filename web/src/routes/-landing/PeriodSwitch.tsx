/**
 * One of several billing periods: native radios with a pill that slides to the chosen one.
 *
 * The pill is a second, coloured copy of the labels under a clip path, so the text changes colour exactly where the
 * pill's edge passes. Until the labels are measured (and without JavaScript) the chosen label has the pill's look itself.
 */
import { useLayoutEffect, useRef } from 'react'
import { useT } from '@/i18n'
import type { PlanPeriod } from '@/lib/api/types'
import { prefersReducedMotion } from '@/lib/motion'

interface PeriodSwitchProps {
  periods: readonly PlanPeriod[]
  value: PlanPeriod
  /** Largest saving a period offers, in whole percent. */
  savings: (period: PlanPeriod) => number | null
  onChange: (period: PlanPeriod, byPointer: boolean) => void
}

export function PeriodSwitch({ periods, value, savings, onChange }: PeriodSwitchProps) {
  const t = useT('landing')
  const row = useRef<HTMLDivElement>(null)
  const pill = useRef<HTMLDivElement>(null)
  const pointer = useRef(false)

  useLayoutEffect(() => {
    const root = row.current
    const over = pill.current
    if (!root || !over) return
    const place = (slide: boolean) => {
      const label = root.querySelector<HTMLElement>('label:has(input:checked)')
      if (!label?.offsetWidth) return
      const left = label.offsetLeft
      const right = root.offsetWidth - left - label.offsetWidth
      over.style.transitionDuration = slide ? '' : '0s'
      over.style.clipPath = `inset(0 ${right}px 0 ${left}px round 999px)`
      root.dataset.measured = ''
      const box = root.parentElement
      // A narrow screen scrolls the row: bring the choice into view without moving the page.
      if (box && box.scrollWidth > box.clientWidth)
        box.scrollTo({
          left: left - (box.clientWidth - label.offsetWidth) / 2,
          behavior: slide && !prefersReducedMotion() ? 'smooth' : 'auto',
        })
    }
    // The first time, the observer does it: measuring here would lay out the page in the middle of its first commit,
    // and a section that is still off screen has no layout yet (`content-visibility`, landing.css).
    let placed = root.dataset.measured !== undefined
    if (placed) place(pointer.current)
    if (typeof ResizeObserver === 'undefined') return
    const size = new ResizeObserver(() => {
      // An observer reports once when it starts: that must not cut the slide short.
      if (!placed) place(false)
      placed = false
    })
    size.observe(root)
    return () => size.disconnect()
  }, [value, periods.length])

  const label = (period: PlanPeriod) => {
    const saving = savings(period)
    return (
      <>
        {t(`period.${period}`)}
        {saving ? <small>-{saving}%</small> : null}
      </>
    )
  }

  return (
    <fieldset
      className="lp-switch"
      data-reveal=""
      onPointerDown={() => {
        pointer.current = true
      }}
      onKeyDown={() => {
        pointer.current = false
      }}
    >
      <legend className="sr-only">{t('plans.period')}</legend>
      <div ref={row} className="lp-switch-row">
        {periods.map((period) => {
          const saving = savings(period)
          return (
            <label key={period}>
              <input
                type="radio"
                name="lp-period"
                value={period}
                checked={period === value}
                onChange={() => onChange(period, pointer.current)}
                aria-label={
                  saving
                    ? `${t(`period.${period}`)} · ${t('plans.upTo', { percent: saving })}`
                    : t(`period.${period}`)
                }
              />
              <span aria-hidden="true">{label(period)}</span>
            </label>
          )
        })}
        <div ref={pill} className="lp-switch-pill" aria-hidden="true">
          {periods.map((period) => (
            <span key={period}>{label(period)}</span>
          ))}
        </div>
      </div>
    </fieldset>
  )
}
