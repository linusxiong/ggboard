/**
 * From nothing to connected in three steps, played like a short film: it runs once when it comes into view, can be
 * paused, and any step can be picked, which stops it there. The scenes are drawings (landing.css), hidden from
 * assistive technology; the list next to them says the same in words.
 *
 * The bar under the current step is the clock: its CSS animation ending moves on to the next one. `data-hold` stops the
 * clock and the scene where they are: while the film is paused, and while it is off screen (on a phone a step is often
 * picked with the window still below the fold).
 */
import { useEffect, useRef, useState } from 'react'
import { byPointer } from '@/components/effects/enhance'
import { isPaused, onPausedChange } from '@/components/effects/pause'
import { useT } from '@/i18n'
import { useReducedMotion } from '@/lib/motion'
import { Icon } from './icons'
import { Block } from './Block'

const LAST = 2

export function Steps({ registerOpen }: { registerOpen: boolean }) {
  const t = useT('landing')
  const reduced = useReducedMotion()
  const [step, setStep] = useState(0)
  const [film, setFilm] = useState<'idle' | 'playing' | 'held' | 'ended'>('idle')
  const [visible, setVisible] = useState(false)
  /** The scenes move from the first time the film is seen, or a step is picked with a pointer. */
  const [live, setLive] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  const started = useRef(false)
  const keys = [registerOpen ? 'signup' : 'signin', 'choose', 'import'] as const

  useEffect(() => {
    const el = box.current
    if (!el || reduced || typeof IntersectionObserver === 'undefined') return
    const io = new IntersectionObserver(
      (entries) => {
        const now = entries.at(-1)?.isIntersecting ?? false
        setVisible(now)
        if (!now || started.current) return
        started.current = true
        // Not for someone who has paused the page's motion: the play button is there for them.
        if (isPaused()) return
        setLive(true)
        setFilm('playing')
      },
      { threshold: 0.35 },
    )
    io.observe(el)
    return () => io.disconnect()
  }, [reduced])

  // The page's pause button stops the film too. Its own button starts it again, whatever the page does.
  useEffect(
    () =>
      onPausedChange(() => {
        if (isPaused()) setFilm((now) => (now === 'playing' ? 'held' : now))
      }),
    [],
  )

  const show = (next: number, moves: boolean) => {
    started.current = true
    setLive(moves)
    setFilm('idle')
    setStep(next)
  }
  const toggle = () => {
    setLive(true)
    if (film === 'ended') setStep(0)
    setFilm(film === 'playing' ? 'held' : 'playing')
  }
  const advance = () => {
    if (step < LAST) setStep(step + 1)
    else setFilm('ended')
  }
  const label = film === 'playing' ? 'pause' : film === 'ended' ? 'replay' : 'play'

  return (
    <Block id="steps" title={t('steps.title')} raised>
      <div
        className="lp-steps"
        data-reveal=""
        data-live={live ? '' : undefined}
        data-hold={film === 'held' || !visible ? '' : undefined}
      >
        <ol aria-label={t('steps.label')}>
          {keys.map((key, i) => (
            <li key={key} data-on={i === step ? '' : undefined}>
              <button
                type="button"
                aria-current={i === step ? 'step' : undefined}
                onClick={(e) => show(i, byPointer(e))}
              >
                <span className="lp-step-no" aria-hidden="true">
                  {i + 1}
                </span>
                <span className="lp-step-text">
                  <strong>{t(`steps.${key}.title`)}</strong>
                  <span>{t(`steps.${key}.body`)}</span>
                </span>
              </button>
              {i === step && (film === 'playing' || film === 'held') ? (
                <i className="lp-clock" onAnimationEnd={advance} />
              ) : null}
            </li>
          ))}
        </ol>
        <div ref={box} className="lp-film">
          <Scenes step={step} />
          {reduced ? null : (
            <button type="button" className="lp-pause" onClick={toggle}>
              <Icon name={label === 'play' ? 'resume' : label} />
              {t(`steps.${label}`)}
            </button>
          )}
        </div>
      </div>
    </Block>
  )
}

/** Three drawings in one window; the one of the current step is in front. */
function Scenes({ step }: { step: number }) {
  const on = (i: number) => ({
    'data-on': i === step ? '' : undefined,
    'data-past': i < step ? '' : undefined,
  })
  return (
    <div className="lp-window" aria-hidden="true">
      <div className="lp-window-bar">
        <i />
        <i />
        <i />
      </div>
      <div className="lp-scene lp-scene-form" {...on(0)}>
        <b />
        <span className="lp-field">
          <em>name@example.com</em>
        </span>
        <span className="lp-field">
          <em>••••••••••</em>
        </span>
        <span className="lp-submit">
          <Icon name="check" />
        </span>
      </div>
      <div className="lp-scene lp-scene-plans" {...on(1)}>
        {[0, 1, 2].map((i) => (
          <span key={i}>
            <b />
            <i />
            <i />
            <u />
          </span>
        ))}
      </div>
      <div className="lp-scene lp-scene-import" {...on(2)}>
        <span className="lp-orb">
          <Icon name="bolt" />
        </span>
        <span className="lp-nodes">
          {[0, 1, 2, 3].map((i) => (
            <span key={i}>
              <i />
              <b />
              <u />
            </span>
          ))}
        </span>
      </div>
    </div>
  )
}
