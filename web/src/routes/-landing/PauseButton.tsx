import { setPaused, usePaused } from '@/components/effects/pause'
import { useT } from '@/i18n'
import { useReducedMotion } from '@/lib/motion'
import { Icon } from './icons'

/**
 * Stops everything on the page that moves by itself (WCAG 2.2.2), remembered for the next visit. Its name says what a
 * press does, so it has no `aria-pressed`: the two together would contradict each other. With reduced motion there is
 * nothing to stop, and no button.
 */
export function PauseButton() {
  const t = useT('landing')
  const paused = usePaused()
  if (useReducedMotion()) return null
  return (
    <button type="button" className="lp-pause" onClick={() => setPaused(!paused)}>
      <Icon name={paused ? 'resume' : 'pause'} />
      {t(paused ? 'motion.play' : 'motion.pause')}
    </button>
  )
}
