import { useEffect, useState } from 'react'
import type { Plan } from '@/lib/api/types'
import { bootPlans, getGuestPlans } from '@/lib/publicData'
import { isPrerendering } from '@/lib/snapshot'

export interface PlansState {
  /** `undefined` while they load, `null` when they could not be loaded. */
  plans: Plan[] | null | undefined
  retry: () => void
}

/**
 * The public plan list. The server puts it into the page (lib/publicData.ts), so the first render has it and shows no
 * loading state; otherwise it is requested. A prerendered snapshot is taken without plans: it shows the placeholders.
 */
export function usePlans(): PlansState {
  const [plans, setPlans] = useState<PlansState['plans']>(() => (isPrerendering() ? undefined : bootPlans()))
  const [attempt, setAttempt] = useState(0)
  const pending = plans === undefined

  useEffect(() => {
    if (!pending || isPrerendering()) return
    let gone = false
    getGuestPlans().then(
      (list) => !gone && setPlans(list),
      () => !gone && setPlans(null),
    )
    return () => {
      gone = true
    }
  }, [pending, attempt])

  return {
    plans,
    retry: () => {
      setPlans(undefined)
      setAttempt((n) => n + 1)
    },
  }
}
